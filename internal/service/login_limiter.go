package service

import (
	"strings"
	"sync"
	"time"
)

// LoginLimiter slows down password guessing. It counts failed logins per (ip, email) pair and per ip,
// and blocks a key for a while once it passes its limit. State lives in memory and resets on restart.
type LoginLimiter struct {
	mu       sync.Mutex
	entries  map[string]*attempt
	maxPair  int
	maxIP    int
	window   time.Duration
	lockout  time.Duration
	now      func() time.Time
	lastSwep time.Time
}

type attempt struct {
	count       int
	first       time.Time
	lockedUntil time.Time
}

func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{
		entries: map[string]*attempt{},
		maxPair: 5,
		maxIP:   30,
		window:  15 * time.Minute,
		lockout: 15 * time.Minute,
		now:     time.Now,
	}
}

func pairKey(ip, email string) string {
	return "p:" + ip + "|" + strings.ToLower(strings.TrimSpace(email))
}
func ipKey(ip string) string { return "i:" + ip }

// Check reports whether a login attempt may proceed, and how long to wait if not.
func (l *LoginLimiter) Check(ip, email string) (blocked bool, wait time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for _, k := range []string{pairKey(ip, email), ipKey(ip)} {
		if a, ok := l.entries[k]; ok && now.Before(a.lockedUntil) {
			if w := a.lockedUntil.Sub(now); w > wait {
				wait = w
			}
			blocked = true
		}
	}
	return
}

func (l *LoginLimiter) Fail(ip, email string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	l.bump(pairKey(ip, email), l.maxPair, now)
	l.bump(ipKey(ip), l.maxIP, now)
}

// Success clears the pair counter after a correct password.
func (l *LoginLimiter) Success(ip, email string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, pairKey(ip, email))
}

func (l *LoginLimiter) bump(key string, max int, now time.Time) {
	a := l.entries[key]
	if a == nil || (now.After(a.lockedUntil) && now.Sub(a.first) > l.window) {
		a = &attempt{first: now}
		l.entries[key] = a
	}
	a.count++
	if a.count >= max {
		a.lockedUntil = now.Add(l.lockout)
		a.count = 0
		a.first = now
	}
}

// sweep drops expired entries now and then so the map cannot grow forever.
func (l *LoginLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSwep) < time.Minute {
		return
	}
	l.lastSwep = now
	for k, a := range l.entries {
		if now.After(a.lockedUntil) && now.Sub(a.first) > l.window {
			delete(l.entries, k)
		}
	}
}
