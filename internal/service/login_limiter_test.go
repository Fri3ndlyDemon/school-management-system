package service

import (
	"testing"
	"time"
)

func TestLoginLimiterBlocksAfterFiveFailuresAndRecovers(t *testing.T) {
	l := NewLoginLimiter()
	now := time.Now()
	l.now = func() time.Time { return now }

	for i := 0; i < 4; i++ {
		l.Fail("1.1.1.1", "a@x.com")
	}
	if blocked, _ := l.Check("1.1.1.1", "a@x.com"); blocked {
		t.Fatal("should not be blocked after 4 failures")
	}
	l.Fail("1.1.1.1", "a@x.com")
	blocked, wait := l.Check("1.1.1.1", "A@X.com ")
	if !blocked || wait <= 0 {
		t.Fatalf("expected a block after 5 failures (email case and spaces must not matter), got blocked=%v wait=%v", blocked, wait)
	}

	// someone else, or the same ip with a different email, is not affected
	if blocked, _ := l.Check("2.2.2.2", "a@x.com"); blocked {
		t.Fatal("a different ip must not be blocked for the same email")
	}
	if blocked, _ := l.Check("1.1.1.1", "b@x.com"); blocked {
		t.Fatal("a different email must not be blocked")
	}

	now = now.Add(16 * time.Minute)
	if blocked, _ := l.Check("1.1.1.1", "a@x.com"); blocked {
		t.Fatal("the block should expire after the lockout")
	}
}

func TestLoginLimiterSuccessResetsCounter(t *testing.T) {
	l := NewLoginLimiter()
	for i := 0; i < 4; i++ {
		l.Fail("1.1.1.1", "a@x.com")
	}
	l.Success("1.1.1.1", "a@x.com")
	l.Fail("1.1.1.1", "a@x.com")
	if blocked, _ := l.Check("1.1.1.1", "a@x.com"); blocked {
		t.Fatal("a successful login should reset the failure count")
	}
}

func TestLoginLimiterBlocksWholeIPAfterManyFailures(t *testing.T) {
	l := NewLoginLimiter()
	for i := 0; i < 30; i++ {
		l.Fail("9.9.9.9", "user"+string(rune('a'+i%26))+string(rune('a'+i/26))+"@x.com")
	}
	if blocked, _ := l.Check("9.9.9.9", "someone-new@x.com"); !blocked {
		t.Fatal("an ip with 30 failures should be blocked even for new emails")
	}
}
