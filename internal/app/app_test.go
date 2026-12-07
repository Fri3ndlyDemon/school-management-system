package app_test

// End-to-end test of the whole application against a real PostgreSQL database.
//
// It needs TEST_DATABASE_URL pointing at an EMPTY, THROWAWAY database whose name ends in "_test"
// (the test wipes the public schema first). Without it the test is skipped.
//
//   createdb school_test
//   TEST_DATABASE_URL="postgres://postgres:pw@localhost:5432/school_test?sslmode=disable" go test ./internal/app

import (
	"bytes"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"school-management-system/internal/app"
	"school-management-system/internal/config"
	"school-management-system/internal/database"
)

// ---------- tiny http client with a cookie jar that does not follow redirects ----------

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T, base string) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: base, http: &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *client) do(req *http.Request) *http.Response {
	c.t.Helper()
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	return resp
}

func (c *client) get(path string) *http.Response {
	c.t.Helper()
	req, _ := http.NewRequest("GET", c.base+path, nil)
	return c.do(req)
}

func (c *client) post(path string, v url.Values) *http.Response {
	c.t.Helper()
	req, _ := http.NewRequest("POST", c.base+path, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(req)
}

func (c *client) multipart(path string, fields map[string]string, fileField, fileName string, content []byte) *http.Response {
	c.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		w.WriteField(k, v)
	}
	if fileField != "" {
		fw, _ := w.CreateFormFile(fileField, fileName)
		fw.Write(content)
	}
	w.Close()
	req, _ := http.NewRequest("POST", c.base+path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return c.do(req)
}

func body(r *http.Response) string {
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	return string(b)
}

// flash returns the ok and err messages carried by a redirect.
func flash(r *http.Response) (ok, errMsg string) {
	r.Body.Close()
	u, err := url.Parse(r.Header.Get("Location"))
	if err != nil {
		return "", ""
	}
	return u.Query().Get("ok"), u.Query().Get("err")
}

func vals(kv ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Add(kv[i], kv[i+1])
	}
	return v
}

// ---------- test environment ----------

type env struct {
	t    *testing.T
	db   *sql.DB
	srv  *httptest.Server
	app  *app.App
	root string
}

func setup(t *testing.T) *env {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping the end-to-end test")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(strings.TrimPrefix(u.Path, "/"), "_test") {
		t.Fatalf("refusing to run: the test database name must end in _test (it gets wiped), got %q", u.Path)
	}

	db, err := database.ConnectDB(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}
	if err := database.RunMigrations(db, "../database/migrations"); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{JWTSecret: "integration-test-secret-integration-test"}
	root := t.TempDir()
	a, err := app.New(db, cfg, app.Options{TemplatesDir: "../web/templates", StaticDir: "../web/static", UploadsDir: root})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Users.EnsureAdmin("Root Admin", "admin@t.test", "adminpass1"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.Handler)
	t.Cleanup(srv.Close)
	return &env{t: t, db: db, srv: srv, app: a, root: root}
}

func (e *env) id(query string, args ...any) int {
	e.t.Helper()
	var id int
	if err := e.db.QueryRow(query, args...).Scan(&id); err != nil {
		e.t.Fatalf("%s: %v", query, err)
	}
	return id
}

func (e *env) userID(email string) int { return e.id(`SELECT id FROM users WHERE email = $1`, email) }

func (e *env) login(email, password string) (*client, *http.Response) {
	c := newClient(e.t, e.srv.URL)
	return c, c.post("/api/auth/login", vals("email", email, "password", password))
}

// signedIn logs in and returns a client that is ready to use.
func (e *env) signedIn(email, password string) *client {
	e.t.Helper()
	c, resp := e.login(email, password)
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/dashboard" {
		e.t.Fatalf("login for %s failed: %d -> %s", email, resp.StatusCode, resp.Header.Get("Location"))
	}
	return c
}

// newUser creates the account as admin, signs in with the temporary password and sets a real one.
func (e *env) newUser(admin *client, name, email, role string) *client {
	e.t.Helper()
	r := admin.post("/api/admin/onboarding", vals("name", name, "email", email, "password", "temp-pass-1", "role", role))
	if ok, errMsg := flash(r); ok == "" {
		e.t.Fatalf("onboarding %s failed: %s", email, errMsg)
	}
	c := e.signedIn(email, "temp-pass-1")
	r = c.post("/api/account/password", vals("forced", "1", "current_password", "temp-pass-1", "new_password", "my-new-pass-1", "confirm_password", "my-new-pass-1"))
	r.Body.Close()
	if r.Header.Get("Location") == "" || !strings.HasPrefix(r.Header.Get("Location"), "/dashboard") {
		e.t.Fatalf("password change for %s failed: %s", email, r.Header.Get("Location"))
	}
	return e.signedIn(email, "my-new-pass-1")
}

func mustContain(t *testing.T, haystack, needle, what string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Errorf("%s: expected to find %q", what, needle)
	}
}

func mustNotContain(t *testing.T, haystack, needle, what string) {
	t.Helper()
	if strings.Contains(haystack, needle) {
		t.Errorf("%s: did not expect to find %q", what, needle)
	}
}

func wantOK(t *testing.T, r *http.Response, what string) {
	t.Helper()
	ok, errMsg := flash(r)
	if ok == "" {
		t.Errorf("%s: expected success, got error %q", what, errMsg)
	}
}

func wantErr(t *testing.T, r *http.Response, contains, what string) {
	t.Helper()
	ok, errMsg := flash(r)
	if errMsg == "" {
		t.Errorf("%s: expected an error, got success %q", what, ok)
		return
	}
	if !strings.Contains(strings.ToLower(errMsg), strings.ToLower(contains)) {
		t.Errorf("%s: error %q does not mention %q", what, errMsg, contains)
	}
}

func status(t *testing.T, r *http.Response, want int, what string) {
	t.Helper()
	r.Body.Close()
	if r.StatusCode != want {
		t.Errorf("%s: status %d, want %d", what, r.StatusCode, want)
	}
}

// ---------- the test ----------

func TestEndToEnd(t *testing.T) {
	e := setup(t)
	today := time.Now().Format("2006-01-02")
	weekday := time.Now().Weekday().String()
	nextWeek := time.Now().AddDate(0, 0, 7).Format("2006-01-02")
	var chem string // id of the Chemistry course, filled in once it exists (sequences skip numbers after failed inserts)

	t.Run("public pages and security basics", func(t *testing.T) {
		c := newClient(t, e.srv.URL)
		r := c.get("/healthz")
		status(t, r, 200, "healthz")
		r = c.get("/login")
		if r.Header.Get("X-Frame-Options") != "DENY" || r.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Error("security headers are missing")
		}
		status(t, r, 200, "login page")
		r = c.get("/static/css/style.css")
		status(t, r, 200, "stylesheet")
		r = c.get("/static/js/attendance.js")
		status(t, r, 200, "attendance.js")
		r = c.get("/dashboard")
		if r.StatusCode != 303 || r.Header.Get("Location") != "/login" {
			t.Errorf("dashboard without login should redirect to /login, got %d %s", r.StatusCode, r.Header.Get("Location"))
		}
		r.Body.Close()
		r = c.post("/api/auth/register", vals("role", "admin"))
		if r.StatusCode != 404 && r.StatusCode != 405 {
			t.Errorf("the public register route must be gone, got %d", r.StatusCode)
		}
		r.Body.Close()
	})

	admin := e.signedIn("admin@t.test", "adminpass1")

	t.Run("temporary passwords must be changed before using the app", func(t *testing.T) {
		r := admin.post("/api/admin/onboarding", vals("name", "Temp User", "email", "temp@t.test", "password", "temp-pass-1", "role", "student"))
		wantOK(t, r, "onboard")
		c := e.signedIn("temp@t.test", "temp-pass-1")
		r = c.get("/dashboard")
		if r.Header.Get("Location") != "/change-password" {
			t.Errorf("expected a redirect to /change-password, got %q", r.Header.Get("Location"))
		}
		r.Body.Close()
		r = c.get("/change-password")
		status(t, r, 200, "change-password page")

		r = c.post("/api/account/password", vals("forced", "1", "current_password", "temp-pass-1", "new_password", "temp-pass-1", "confirm_password", "temp-pass-1"))
		if !strings.Contains(r.Header.Get("Location"), "/change-password?err=") {
			t.Errorf("reusing the temporary password should be rejected, got %q", r.Header.Get("Location"))
		}
		r.Body.Close()
		r = c.post("/api/account/password", vals("forced", "1", "current_password", "temp-pass-1", "new_password", "brand-new-pass", "confirm_password", "brand-new-pass"))
		if !strings.HasPrefix(r.Header.Get("Location"), "/dashboard") {
			t.Errorf("a valid change should lead to the dashboard, got %q", r.Header.Get("Location"))
		}
		r.Body.Close()
		r = c.get("/dashboard")
		status(t, r, 200, "dashboard after the change")
	})

	// ----- people -----
	t1 := e.newUser(admin, "Teacher One", "t1@t.test", "teacher")
	t2 := e.newUser(admin, "Teacher Two", "t2@t.test", "teacher")
	t3 := e.newUser(admin, "Teacher Three", "t3@t.test", "teacher")
	s1 := e.newUser(admin, "Student One", "s1@t.test", "student")
	s2 := e.newUser(admin, "Student Two", "s2@t.test", "student")
	s3 := e.newUser(admin, "Student Three", "s3@t.test", "student")
	id := map[string]int{
		"t1": e.userID("t1@t.test"), "t2": e.userID("t2@t.test"), "t3": e.userID("t3@t.test"),
		"s1": e.userID("s1@t.test"), "s2": e.userID("s2@t.test"), "s3": e.userID("s3@t.test"),
	}

	t.Run("role guards", func(t *testing.T) {
		r := s1.post("/api/admin/onboarding", vals("name", "x", "email", "x@t.test", "password", "password1", "role", "admin"))
		status(t, r, 403, "student creating a user")
		r = t1.post("/api/admin/courses", vals("title", "x", "code", "X"))
		status(t, r, 403, "teacher creating a course")
		r = s1.get("/api/teacher/roster?course_id=1")
		status(t, r, 403, "student calling a teacher api")
		r = s1.post("/api/teacher/assignments", vals("course_id", "1"))
		status(t, r, 403, "student posting an assignment")
		r = t1.post("/api/student/submissions", vals("assignment_id", "1"))
		status(t, r, 403, "teacher submitting work")
	})

	// ----- courses, enrollments, schedule -----
	t.Run("courses and enrollments", func(t *testing.T) {
		wantOK(t, admin.post("/api/admin/courses", vals("title", "Physics", "code", "phy101", "teacher_id", fmt.Sprint(id["t1"]))), "course")
		wantErr(t, admin.post("/api/admin/courses", vals("title", "Again", "code", "PHY101")), "already exists", "duplicate code")
		wantOK(t, admin.post("/api/admin/courses", vals("title", "Chemistry", "code", "CHM101", "teacher_id", fmt.Sprint(id["t2"]))), "second course")
		chem = fmt.Sprint(e.id(`SELECT id FROM courses WHERE code = 'CHM101'`))
		for _, s := range []string{"s1", "s2"} {
			wantOK(t, admin.post("/api/admin/enrollments", vals("student_id", fmt.Sprint(id[s]), "course_id", "1")), "enroll "+s)
		}
		wantErr(t, admin.post("/api/admin/enrollments", vals("student_id", fmt.Sprint(id["s1"]), "course_id", "1")), "already enrolled", "duplicate enrollment")
		wantErr(t, admin.post("/api/admin/enrollments", vals("student_id", fmt.Sprint(id["t1"]), "course_id", "1")), "not found", "a teacher cannot be enrolled")
	})

	t.Run("schedule rules", func(t *testing.T) {
		pool := []string{"proxy_pool", fmt.Sprint(id["t2"]), "proxy_pool", fmt.Sprint(id["t3"])}
		form := append([]string{"course_id", "1", "teacher_id", fmt.Sprint(id["t1"]), "day_of_week", weekday, "start_time", "09:00", "end_time", "10:00", "room", "R1"}, pool...)
		wantOK(t, admin.post("/api/admin/schedules", vals(form...)), "schedule")
		wantErr(t, admin.post("/api/admin/schedules", vals("course_id", "1", "teacher_id", fmt.Sprint(id["t1"]), "day_of_week", weekday, "start_time", "09:30", "end_time", "10:30", "room", "R2")), "already has a class", "teacher clash")
		wantErr(t, admin.post("/api/admin/schedules", vals("course_id", chem, "teacher_id", fmt.Sprint(id["t3"]), "day_of_week", weekday, "start_time", "09:30", "end_time", "10:30", "room", "r1")), "room", "room clash")
		wantErr(t, admin.post("/api/admin/schedules", vals("course_id", "1", "teacher_id", fmt.Sprint(id["t1"]), "day_of_week", weekday, "start_time", "11:00", "end_time", "10:00", "room", "R3")), "after start", "time order")
		wantErr(t, admin.post("/api/admin/schedules", vals("course_id", "1", "teacher_id", fmt.Sprint(id["s1"]), "day_of_week", weekday, "start_time", "12:00", "end_time", "13:00", "room", "R3")), "teacher", "primary must be a teacher")
		// teacher two is busy at the same time as the first slot, so he cannot be chosen as a proxy
		wantOK(t, admin.post("/api/admin/schedules", vals("course_id", chem, "teacher_id", fmt.Sprint(id["t2"]), "day_of_week", weekday, "start_time", "09:00", "end_time", "10:00", "room", "R9")), "t2 own slot")
	})

	t.Run("leave assigns the first free proxy and notifies", func(t *testing.T) {
		wantErr(t, admin.post("/api/admin/leaves", vals("teacher_id", fmt.Sprint(id["s1"]), "start_date", today, "end_date", today)), "not a teacher", "leave for a student")
		wantErr(t, admin.post("/api/admin/leaves", vals("teacher_id", fmt.Sprint(id["t1"]), "start_date", today, "end_date", "2000-01-01")), "before", "bad range")
		wantOK(t, admin.post("/api/admin/leaves", vals("teacher_id", fmt.Sprint(id["t1"]), "start_date", today, "end_date", today, "reason", "sick")), "leave")

		proxy := e.id(`SELECT proxy_teacher_id FROM proxy_assignments WHERE date = CURRENT_DATE`)
		if proxy != id["t3"] {
			t.Fatalf("expected teacher three (teacher two is busy), got user %d", proxy)
		}
		n := e.id(`SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND message LIKE 'You are covering%'`, id["t3"])
		if n != 1 {
			t.Errorf("the proxy should get exactly one notification, got %d", n)
		}
		// running it again must not duplicate anything
		if _, _, err := e.app.Proxy.AssignProxiesForDay(time.Now()); err != nil {
			t.Fatal(err)
		}
		if c := e.id(`SELECT COUNT(*) FROM proxy_assignments`); c != 1 {
			t.Errorf("assignment must be idempotent, found %d rows", c)
		}
		page := body(s1.get("/dashboard"))
		mustContain(t, page, "Teacher Three", "student sees the substitute")
	})

	t.Run("an uncovered class alerts the admin once a day", func(t *testing.T) {
		if _, err := e.db.Exec(`UPDATE schedules SET proxy_pool = '{}' WHERE course_id = 1`); err != nil {
			t.Fatal(err)
		}
		if _, err := e.db.Exec(`DELETE FROM proxy_assignments`); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 3; i++ {
			if _, _, err := e.app.Proxy.AssignProxiesForDay(time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		if n := e.id(`SELECT COUNT(*) FROM notifications WHERE message LIKE 'No proxy%' AND user_id = 1`); n != 1 {
			t.Errorf("the admin should be told exactly once, got %d", n)
		}
		// put the pool back and let the daily job fix it
		if _, err := e.db.Exec(`UPDATE schedules SET proxy_pool = ARRAY[$1::int, $2::int] WHERE course_id = 1`, id["t2"], id["t3"]); err != nil {
			t.Fatal(err)
		}
		if a, _, err := e.app.Proxy.AssignProxiesForDay(time.Now()); err != nil || a != 1 {
			t.Fatalf("the cron job should now assign a proxy, assigned=%d err=%v", a, err)
		}
	})

	t.Run("attendance by a proxy teacher, with access rules", func(t *testing.T) {
		r := t3.get(fmt.Sprintf("/api/teacher/roster?course_id=1&date=%s", today))
		b := body(r)
		mustContain(t, b, "Student One", "proxy sees the roster")
		r = t2.get("/api/teacher/roster?course_id=1")
		status(t, r, 400, "unrelated teacher asking for a roster")

		wantOK(t, t3.post("/api/teacher/attendance", vals("course_id", "1", "date", today,
			fmt.Sprintf("status_%d", id["s1"]), "Present", fmt.Sprintf("status_%d", id["s2"]), "Absent")), "mark attendance")
		wantErr(t, t3.post("/api/teacher/attendance", vals("course_id", "1", "date", "2999-01-01", fmt.Sprintf("status_%d", id["s1"]), "Present")), "future", "future date")
		wantErr(t, t3.post("/api/teacher/attendance", vals("course_id", "1", "date", today, fmt.Sprintf("status_%d", id["s1"]), "Late")), "present or absent", "bad status")
		wantErr(t, t2.post("/api/teacher/attendance", vals("course_id", "1", "date", today, fmt.Sprintf("status_%d", id["s1"]), "Present")), "not assigned", "unrelated teacher")
		// a student who is not enrolled is silently skipped
		wantOK(t, t3.post("/api/teacher/attendance", vals("course_id", "1", "date", today, fmt.Sprintf("status_%d", id["s3"]), "Present")), "outsider")
		if n := e.id(`SELECT COUNT(*) FROM attendance WHERE student_id = $1`, id["s3"]); n != 0 {
			t.Errorf("attendance must not be saved for a student who is not enrolled")
		}
		page := body(s1.get("/dashboard"))
		mustContain(t, page, "100.0%", "student attendance percentage")
	})

	t.Run("attendance reports and csv export", func(t *testing.T) {
		wantOK(t, admin.post("/api/admin/onboarding", vals("name", "=SUM(1)", "email", "evil@t.test", "password", "temp-pass-1", "role", "student")), "formula-named student")
		wantOK(t, admin.post("/api/admin/enrollments", vals("student_id", fmt.Sprint(e.userID("evil@t.test")), "course_id", "1")), "enroll evil")

		page := body(t1.get(fmt.Sprintf("/dashboard?tab=reports&rc=1&rf=%s&rt=%s", today, today)))
		mustContain(t, page, "Student One", "teacher report page")
		mustContain(t, page, "attendance.csv", "csv link")

		r := t1.get(fmt.Sprintf("/api/reports/attendance.csv?course_id=1&from=%s&to=%s", today, today))
		if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/csv") {
			t.Fatalf("csv export failed: %d %s", r.StatusCode, r.Header.Get("Content-Type"))
		}
		rows, err := csv.NewReader(strings.NewReader(body(r))).ReadAll()
		if err != nil || len(rows) < 4 {
			t.Fatalf("csv unreadable: %v %v", rows, err)
		}
		found, safe := false, false
		for _, row := range rows {
			if row[0] == "Student One" && row[1] == "1" && row[4] == "100.0" {
				found = true
			}
			if row[0] == "'=SUM(1)" {
				safe = true
			}
		}
		if !found {
			t.Errorf("csv is missing the expected row: %v", rows)
		}
		if !safe {
			t.Errorf("a name starting with = must be neutralised in the csv: %v", rows)
		}

		r = t2.get("/api/reports/attendance.csv?course_id=1")
		status(t, r, 400, "other teacher's report")
		r = admin.get(fmt.Sprintf("/api/admin/reports/student.csv?student_id=%d&from=%s&to=%s", id["s2"], today, today))
		b := body(r)
		mustContain(t, b, "PHY101", "admin student report")
		mustContain(t, b, "0.0", "absent student has 0%")
		r = t1.get("/api/admin/reports/student.csv?student_id=1")
		status(t, r, 403, "teacher on the admin report")
	})

	t.Run("absence notices, attendance history and low-attendance warnings", func(t *testing.T) {
		count := func(userID int, like string) int {
			return e.id(`SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND message LIKE $2`, userID, like)
		}
		s1k, s2k := fmt.Sprintf("status_%d", id["s1"]), fmt.Sprintf("status_%d", id["s2"])
		save := func(c *client, date string, kv ...string) {
			t.Helper()
			form := append([]string{"course_id", "1", "date", date}, kv...)
			wantOK(t, c.post("/api/teacher/attendance", vals(form...)), "save attendance for "+date)
		}

		// student two was marked absent today earlier in this test, student one was present
		if n := count(id["s2"], "You were marked absent in PHY101 on "+today+".%"); n != 1 {
			t.Errorf("the absent student should have exactly one notice, got %d", n)
		}
		if n := count(id["s1"], "You were marked absent%"); n != 0 {
			t.Errorf("a present student must not be told they were absent, got %d", n)
		}

		// saving the same marks again must not notify twice
		save(t3, today, s1k, "Present", s2k, "Absent")
		if n := count(id["s2"], "You were marked absent%"); n != 1 {
			t.Errorf("re-saving must not notify again, got %d", n)
		}
		// Present -> Absent notifies, Absent -> Present does not
		save(t3, today, s1k, "Absent")
		if n := count(id["s1"], "You were marked absent%"); n != 1 {
			t.Errorf("a change to absent should notify, got %d", n)
		}
		save(t3, today, s1k, "Present")
		if n := count(id["s1"], "You were marked absent%"); n != 1 {
			t.Errorf("changing back to present must not notify, got %d", n)
		}

		// browsing previous days
		r := t1.get("/api/teacher/attendance/dates?course_id=1")
		var days []map[string]any
		if err := json.NewDecoder(r.Body).Decode(&days); err != nil || len(days) != 1 {
			t.Fatalf("expected one saved day, got %v (%v)", days, err)
		}
		r.Body.Close()
		if days[0]["date"] != today || days[0]["present"].(float64) != 1 || days[0]["absent"].(float64) != 1 {
			t.Errorf("unexpected day summary: %v", days[0])
		}
		status(t, t2.get("/api/teacher/attendance/dates?course_id=1"), 400, "unrelated teacher on the history")
		status(t, s1.get("/api/teacher/attendance/dates?course_id=1"), 403, "student on the history")

		// three earlier absences make four records at 0%, which crosses the limit
		for i := 1; i <= 3; i++ {
			save(t1, time.Now().AddDate(0, 0, -i).Format("2006-01-02"), s2k, "Absent")
		}
		if n := count(id["s2"], "Low attendance in PHY101:%"); n != 1 {
			t.Errorf("one low-attendance warning expected, got %d", n)
		}
		// more absences within the week do not repeat the warning
		save(t1, time.Now().AddDate(0, 0, -4).Format("2006-01-02"), s2k, "Absent")
		if n := count(id["s2"], "Low attendance in PHY101:%"); n != 1 {
			t.Errorf("the warning must not repeat within a week, got %d", n)
		}
		if n := count(id["s1"], "Low attendance%"); n != 0 {
			t.Errorf("a student with good attendance must not be warned")
		}

		// what the student sees
		page := body(s2.get("/dashboard"))
		mustContain(t, page, "below the 75% limit", "student warning banner")
		mustContain(t, page, "By course", "per-course table")
		mustContain(t, page, `class="low"`, "low row highlighted")
		mustNotContain(t, body(s1.get("/dashboard")), "below the 75% limit", "no banner for a student in good standing")

		// what teachers and admins see
		for name, c := range map[string]*client{"teacher": t1, "admin": admin} {
			mustContain(t, body(c.get("/dashboard?tab=reports")), "Student Two (PHY101)", name+" low-attendance list")
		}
		mustNotContain(t, body(t2.get("/dashboard?tab=reports")), "Student Two (PHY101)", "another teacher must not see other courses' students")

		// the history now lists every saved day
		r = t1.get("/api/teacher/attendance/dates?course_id=1")
		days = nil
		json.NewDecoder(r.Body).Decode(&days)
		r.Body.Close()
		if len(days) != 5 {
			t.Errorf("expected 5 saved days, got %d", len(days))
		}
	})

	t.Run("assignments, submissions and grading", func(t *testing.T) {
		wantErr(t, t1.post("/api/teacher/assignments", vals("course_id", "1", "title", "Old", "due_date", "2000-01-01", "max_marks", "20")), "past", "past due date")
		wantErr(t, t1.post("/api/teacher/assignments", vals("course_id", "1", "title", "Bad", "due_date", nextWeek, "max_marks", "0")), "maximum marks", "zero marks")
		wantErr(t, t2.post("/api/teacher/assignments", vals("course_id", "1", "title", "Not mine", "due_date", nextWeek, "max_marks", "10")), "not assigned", "unrelated teacher")
		wantOK(t, t1.post("/api/teacher/assignments", vals("course_id", "1", "title", "Essay <b>1</b>", "description", "Write 200 words", "due_date", nextWeek, "max_marks", "20")), "assignment")
		aid := e.id(`SELECT id FROM assignments WHERE title LIKE 'Essay%'`)

		page := body(s1.get("/dashboard"))
		mustContain(t, page, "Essay &lt;b&gt;1&lt;/b&gt;", "student sees the escaped title")
		mustNotContain(t, page, "<b>1</b>", "no raw html from users")

		// submitting
		sub := func(c *client, fields map[string]string, file string, content []byte) *http.Response {
			fields["assignment_id"] = fmt.Sprint(aid)
			if file == "" {
				return c.multipart("/api/student/submissions", fields, "", "", nil)
			}
			return c.multipart("/api/student/submissions", fields, "file", file, content)
		}
		wantErr(t, sub(s1, map[string]string{"answer": ""}, "", nil), "write an answer", "empty submission")
		wantErr(t, sub(s3, map[string]string{"answer": "hi"}, "", nil), "not found", "not enrolled")
		wantErr(t, sub(s1, map[string]string{"answer": "x"}, "virus.exe", []byte("MZ")), "not allowed", "bad file type")
		wantOK(t, sub(s1, map[string]string{"answer": "first try"}, "", nil), "text submission")
		wantOK(t, sub(s1, map[string]string{"answer": "second try"}, "essay.pdf", []byte("%PDF-fake")), "resubmission with a file")
		if n := e.id(`SELECT COUNT(*) FROM submissions WHERE student_id = $1`, id["s1"]); n != 1 {
			t.Errorf("resubmitting must replace the submission, found %d", n)
		}
		files, _ := filepath.Glob(filepath.Join(e.root, "submissions", "*"))
		if len(files) != 1 {
			t.Errorf("one stored file expected, found %d", len(files))
		}
		// resubmitting text only keeps the earlier file
		wantOK(t, sub(s1, map[string]string{"answer": "third try"}, "", nil), "text-only resubmission")
		if n := e.id(`SELECT COUNT(*) FROM submissions WHERE stored_name IS NOT NULL AND student_id = $1`, id["s1"]); n != 1 {
			t.Errorf("the earlier file should be kept")
		}
		wantOK(t, sub(s2, map[string]string{"answer": "mine"}, "", nil), "second student")

		// the teacher's review page
		rp := body(t1.get(fmt.Sprintf("/teacher/assignments/%d/submissions", aid)))
		mustContain(t, rp, "third try", "teacher sees the answer")
		mustContain(t, rp, "essay.pdf", "teacher sees the file")
		mustContain(t, rp, "Not submitted", "enrolled student without work is listed")
		r := t2.get(fmt.Sprintf("/teacher/assignments/%d/submissions", aid))
		status(t, r, 404, "unrelated teacher on the review page")
		r = s1.get(fmt.Sprintf("/teacher/assignments/%d/submissions", aid))
		status(t, r, 403, "student on the review page")

		// downloads
		subID := e.id(`SELECT id FROM submissions WHERE student_id = $1`, id["s1"])
		dl := func(c *client) *http.Response { return c.get(fmt.Sprintf("/submissions/%d/download", subID)) }
		r = dl(s1)
		if r.StatusCode != 200 || !strings.Contains(r.Header.Get("Content-Disposition"), "attachment") || r.Header.Get("Content-Type") != "application/octet-stream" {
			t.Errorf("owner download wrong: %d %v", r.StatusCode, r.Header)
		}
		mustContain(t, body(r), "%PDF-fake", "file content")
		status(t, dl(t1), 200, "teacher download")
		status(t, dl(admin), 200, "admin download")
		status(t, dl(s2), 404, "another student must not download it")
		status(t, dl(t2), 404, "unrelated teacher must not download it")

		// grading
		grade := func(c *client, marks, fb string) *http.Response {
			return c.post("/api/teacher/submissions/grade", vals("submission_id", fmt.Sprint(subID), "marks", marks, "feedback", fb))
		}
		r = grade(t1, "25", "")
		if !strings.Contains(r.Header.Get("Location"), "err=") {
			t.Errorf("marks over the maximum must be rejected: %s", r.Header.Get("Location"))
		}
		r.Body.Close()
		r = grade(t2, "10", "")
		if !strings.Contains(r.Header.Get("Location"), "err=") {
			t.Errorf("an unrelated teacher must not grade: %s", r.Header.Get("Location"))
		}
		r.Body.Close()
		r = grade(t1, "18", "Nice work")
		if !strings.Contains(r.Header.Get("Location"), "ok=") {
			t.Errorf("grading failed: %s", r.Header.Get("Location"))
		}
		r.Body.Close()
		page = body(s1.get("/dashboard"))
		mustContain(t, page, "Graded: 18 / 20", "student sees the mark")
		mustContain(t, page, "Nice work", "student sees the feedback")
		wantErr(t, sub(s1, map[string]string{"answer": "late change"}, "", nil), "already been graded", "no edits after grading")
		if n := e.id(`SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND message LIKE '%graded%'`, id["s1"]); n != 1 {
			t.Errorf("the student should be told about the grade")
		}
		if n := e.id(`SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND message LIKE '%submitted%'`, id["t1"]); n < 1 {
			t.Errorf("the teacher should be told about submissions")
		}

		// deleting the assignment removes everything, including the files
		wantErr(t, t2.post("/api/teacher/assignments/delete", vals("assignment_id", fmt.Sprint(aid))), "someone else", "other teacher deleting")
		wantOK(t, t1.post("/api/teacher/assignments/delete", vals("assignment_id", fmt.Sprint(aid))), "delete assignment")
		if n := e.id(`SELECT COUNT(*) FROM submissions`); n != 0 {
			t.Errorf("submissions should be gone")
		}
		files, _ = filepath.Glob(filepath.Join(e.root, "submissions", "*"))
		if len(files) != 0 {
			t.Errorf("submitted files should be removed from disk, found %d", len(files))
		}
	})

	t.Run("exam results", func(t *testing.T) {
		wantOK(t, t1.post("/api/teacher/results", vals("course_id", "1", "student_id", fmt.Sprint(id["s1"]), "exam_title", "Midterm", "score", "87.5", "max_score", "100")), "result")
		wantErr(t, t1.post("/api/teacher/results", vals("course_id", "1", "student_id", fmt.Sprint(id["s1"]), "exam_title", "Bad", "score", "101", "max_score", "100")), "between", "score above max")
		wantErr(t, t1.post("/api/teacher/results", vals("course_id", "1", "student_id", fmt.Sprint(id["s3"]), "exam_title", "X", "score", "5", "max_score", "100")), "not enrolled", "not enrolled")
		page := body(s1.get("/dashboard"))
		mustContain(t, page, "87.5", "result shown")
	})

	t.Run("resources", func(t *testing.T) {
		wantOK(t, t1.multipart("/api/teacher/resources", map[string]string{"course_id": "1", "title": "Slides", "kind": "file"}, "file", "slides.pdf", []byte("%PDF-slides")), "upload")
		wantOK(t, t1.multipart("/api/teacher/resources", map[string]string{"course_id": "1", "title": "Khan", "kind": "link", "link_url": "https://example.org/x"}, "", "", nil), "link")
		wantErr(t, t1.multipart("/api/teacher/resources", map[string]string{"course_id": "1", "title": "Evil", "kind": "link", "link_url": "javascript:alert(1)"}, "", "", nil), "http", "javascript link")
		rid := e.id(`SELECT id FROM resources WHERE kind = 'file'`)
		status(t, s1.get(fmt.Sprintf("/resources/%d/download", rid)), 200, "enrolled student")
		status(t, s3.get(fmt.Sprintf("/resources/%d/download", rid)), 404, "unenrolled student")
		wantOK(t, admin.post("/api/admin/resources/delete", vals("resource_id", fmt.Sprint(rid))), "admin deletes a resource")
		status(t, s1.get(fmt.Sprintf("/resources/%d/download", rid)), 404, "after deletion")
	})

	t.Run("chat rules and escaping", func(t *testing.T) {
		r := s1.post("/channels/message", vals("channel", "general", "content", "hi <img src=x onerror=alert(1)>"))
		r.Body.Close()
		page := body(s1.get("/channels?channel=general"))
		mustContain(t, page, "&lt;img", "chat is escaped")
		mustNotContain(t, page, "<img src=x", "no raw html in chat")
		r = s1.post("/channels/message", vals("channel", "official", "content", "hello"))
		if !strings.Contains(r.Header.Get("Location"), "err=") {
			t.Errorf("students must not post in the official channel")
		}
		r.Body.Close()
		wantOK(t, admin.post("/api/admin/announce", vals("content", "School closed on Friday")), "announcement")
		mustContain(t, body(s1.get("/channels?channel=official")), "School closed on Friday", "announcement visible")
	})

	t.Run("editing and deleting things", func(t *testing.T) {
		wantOK(t, admin.post("/api/admin/users/update", vals("user_id", fmt.Sprint(id["s3"]), "name", "Student Three Renamed", "email", "s3@t.test")), "rename a user")
		wantErr(t, admin.post("/api/admin/users/update", vals("user_id", fmt.Sprint(id["s3"]), "name", "X", "email", "s1@t.test")), "already has that email", "duplicate email")
		wantOK(t, admin.post("/api/admin/courses/update", vals("course_id", chem, "title", "Chemistry II", "code", "chm102", "teacher_id", fmt.Sprint(id["t2"]))), "edit a course")
		mustContain(t, body(admin.get("/dashboard")), "CHM102", "edited code shown in upper case")

		wantErr(t, admin.post("/api/admin/courses/delete", vals("course_id", "1")), "can't be deleted", "course with history")
		wantOK(t, admin.post("/api/admin/courses", vals("title", "Scratch", "code", "TMP1")), "scratch course")
		scratch := e.id(`SELECT id FROM courses WHERE code = 'TMP1'`)
		wantOK(t, admin.post("/api/admin/courses/delete", vals("course_id", fmt.Sprint(scratch))), "delete an empty course")

		// removing a leave also removes the proxy assignments it caused
		if n := e.id(`SELECT COUNT(*) FROM proxy_assignments`); n != 1 {
			t.Fatalf("expected one proxy assignment before deleting the leave, got %d", n)
		}
		leave := e.id(`SELECT id FROM leaves`)
		wantOK(t, admin.post("/api/admin/leaves/delete", vals("leave_id", fmt.Sprint(leave))), "delete leave")
		if n := e.id(`SELECT COUNT(*) FROM proxy_assignments`); n != 0 {
			t.Errorf("deleting the leave should remove upcoming proxy assignments, %d left", n)
		}
		slot := e.id(`SELECT id FROM schedules WHERE course_id = $1`, chem)
		wantOK(t, admin.post("/api/admin/schedules/delete", vals("schedule_id", fmt.Sprint(slot))), "delete slot")
		wantErr(t, admin.post("/api/admin/schedules/delete", vals("schedule_id", fmt.Sprint(slot))), "no longer exists", "deleting twice")
	})

	t.Run("deactivating and reactivating accounts", func(t *testing.T) {
		wantErr(t, admin.post("/api/admin/users/active", vals("user_id", "1", "active", "0")), "your own account", "self deactivation")
		wantOK(t, admin.post("/api/admin/users/active", vals("user_id", fmt.Sprint(id["s3"]), "active", "0")), "deactivate")

		// the open session is cut off immediately
		r := s3.get("/dashboard")
		if !strings.HasPrefix(r.Header.Get("Location"), "/login?error=disabled") {
			t.Errorf("a deactivated user's session must end, got %q", r.Header.Get("Location"))
		}
		r.Body.Close()
		_, r = e.login("s3@t.test", "my-new-pass-1")
		if r.Header.Get("Location") != "/login?error=disabled" {
			t.Errorf("a deactivated user cannot log in, got %q", r.Header.Get("Location"))
		}
		r.Body.Close()
		// and they vanish from dropdowns
		mustNotContain(t, body(admin.get("/dashboard")), `Student Three Renamed (s3@t.test)</option>`, "deactivated users are not offered in dropdowns")

		wantOK(t, admin.post("/api/admin/users/active", vals("user_id", fmt.Sprint(id["s3"]), "active", "1")), "reactivate")
		e.signedIn("s3@t.test", "my-new-pass-1")

		// the last active admin cannot be removed
		wantOK(t, admin.post("/api/admin/onboarding", vals("name", "Second Admin", "email", "admin2@t.test", "password", "temp-pass-1", "role", "admin")), "second admin")
		a2 := e.id(`SELECT id FROM users WHERE email = 'admin2@t.test'`)
		wantOK(t, admin.post("/api/admin/users/active", vals("user_id", fmt.Sprint(a2), "active", "0")), "deactivate the second admin")
		if _, err := e.db.Exec(`UPDATE users SET is_active = TRUE WHERE id = $1`, a2); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("admin password reset", func(t *testing.T) {
		wantErr(t, admin.post("/api/admin/users/reset-password", vals("user_id", fmt.Sprint(id["s2"]), "temp_password", "short")), "at least", "short temp password")
		wantOK(t, admin.post("/api/admin/users/reset-password", vals("user_id", fmt.Sprint(id["s2"]), "temp_password", "reset-temp-1")), "reset")
		_, r := e.login("s2@t.test", "my-new-pass-1")
		if r.Header.Get("Location") != "/login?error=1" {
			t.Errorf("the old password must stop working, got %q", r.Header.Get("Location"))
		}
		r.Body.Close()
		c := e.signedIn("s2@t.test", "reset-temp-1")
		r = c.get("/dashboard")
		if r.Header.Get("Location") != "/change-password" {
			t.Errorf("after a reset the user must choose a new password, got %q", r.Header.Get("Location"))
		}
		r.Body.Close()
	})

	t.Run("csv imports", func(t *testing.T) {
		users := "name,email,password,role\nImp One,imp1@t.test,import-pass-1,student\nImp Two,imp2@t.test,import-pass-1,student\nBad Row,not-an-email,import-pass-1,student\nShort,imp3@t.test,x,student\nDup,imp1@t.test,import-pass-1,student\n"
		r := admin.multipart("/api/admin/import/users", map[string]string{}, "csv_file", "users.csv", []byte(users))
		ok, _ := flash(r)
		mustContain(t, ok, "Imported 2 users", "import summary")
		mustContain(t, ok, "skipped 3", "import summary")
		mustContain(t, ok, "row 3", "import problem list")

		enr := "student_email,course_code\nimp1@t.test,PHY101\nimp2@t.test,phy101\nghost@t.test,PHY101\nimp1@t.test,PHY101\n"
		r = admin.multipart("/api/admin/import/enrollments", map[string]string{}, "csv_file", "enr.csv", []byte(enr))
		ok, _ = flash(r)
		mustContain(t, ok, "Imported 2 enrollments", "enrollment summary")
		wantErr(t, admin.multipart("/api/admin/import/users", map[string]string{}, "csv_file", "empty.csv", []byte("name,email,password,role\n")), "no rows", "empty csv")
		r = s1.multipart("/api/admin/import/users", map[string]string{}, "csv_file", "u.csv", []byte(users))
		status(t, r, 403, "student importing users")
	})

	t.Run("login throttling", func(t *testing.T) {
		wantOK(t, admin.post("/api/admin/onboarding", vals("name", "Lock Me", "email", "lock@t.test", "password", "temp-pass-1", "role", "student")), "user to lock")
		for i := 0; i < 5; i++ {
			_, r := e.login("lock@t.test", "wrong-password")
			if r.Header.Get("Location") != "/login?error=1" {
				t.Fatalf("attempt %d: expected a normal failure, got %q", i+1, r.Header.Get("Location"))
			}
			r.Body.Close()
		}
		_, r := e.login("lock@t.test", "temp-pass-1") // even the right password is refused while locked
		if !strings.HasPrefix(r.Header.Get("Location"), "/login?error=locked") {
			t.Errorf("expected the account to be locked, got %q", r.Header.Get("Location"))
		}
		r.Body.Close()
		// someone else on the same machine is still fine until the per-address limit
		e.signedIn("t1@t.test", "my-new-pass-1")
	})
}
