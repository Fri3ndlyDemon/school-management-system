# School Management System

Go + PostgreSQL web app with three roles (admin, teacher, student): cookie login, server-rendered pages,
automatic proxy-teacher assignment, assignments with submissions and grading, attendance reports,
resources, notifications and chat channels.

## Run it

1. Create a PostgreSQL database.
2. Copy `.env.example` to `.env` and fill it in (database URL, a long random `JWT_SECRET`,
   and `ADMIN_EMAIL` / `ADMIN_PASSWORD` for the first admin).
3. `go mod tidy`
4. Run from the project root (templates and static files are loaded by relative path):

       go run ./cmd/server

Migrations in `internal/database/migrations` run automatically on startup, once each.
Log in at `/login` with the admin account, then follow the setup order below.

## First-time setup order (as admin)

1. **Users**: create teachers and students (one by one, or import a CSV). New accounts get a temporary
   password and must choose their own at first login.
2. **Courses**: create courses and pick a teacher for each.
3. **Enrollments**: enroll students (one by one, or import a CSV).
4. **Schedule**: add class slots (course, teacher, day, time, room) and tick the proxy teachers.
   Proxies are tried in the order shown. Teacher and room clashes are rejected.
5. **Leaves**: when a teacher is away, log the leave. Proxies are assigned straight away for every
   affected class from today, and the proxy gets a notification. If nobody is free, admins are told.

The cron scheduler repeats the proxy assignment at startup and every day at 06:00 server time
for today and the next 7 days, so new schedules or changed proxy pools are picked up.

## What each role can do

- **Admin**: create, edit, deactivate and reactivate users; reset a forgotten password (the user must pick a new
  one at next login); import users and enrollments from CSV; create, edit and delete courses (a course with
  attendance, results, assignments or resources can't be deleted); enrollments, schedule slots, leaves
  (deleting a leave removes the proxy assignments it caused); official announcements; attendance reports by
  course and by student with CSV export; delete any shared resource.
- **Teacher**: post assignments with maximum marks, review submissions and grade them with feedback,
  delete their assignments; take attendance from a class list and reopen any earlier day to correct it;
  enter exam results; share files or links; attendance report and CSV for their courses, plus a list of
  their students who are below the attendance limit; see their schedule and proxy duties.
- **Student**: see assignments, submit text and/or a file (resubmit until it is graded), see marks and
  feedback; timetable with substitute teachers; attendance overall and per course, with a warning when a course
  is below the limit; results; course resources.
- **Everyone**: notifications, change password, chat channels (General: everyone; Official and Updates:
  teachers and admins only).

### CSV formats

- Users: `name,email,temporary password,role` (role is `teacher`, `student` or `admin`).
- Enrollments: `student email,course code`.

A header row is optional. Up to 1000 rows and 2 MB per file. Rows that fail are skipped and the first
few problems are shown.

## Attendance rules

- Statuses are Present and Absent.
- A student is told when they are marked absent (once per class day; correcting a mark back to present does not notify).
- Attendance below 75% in a course, once at least 4 classes are recorded, counts as low. The student gets one
  warning per course per week, sees a banner and a highlighted row on their Attendance tab, and the course
  teacher and admins see the student in "Below the Attendance Limit" on the Reports tab.
- Change the 75% and the 4 in `internal/models/views.go` (`LowAttendancePercent`, `MinRecordsForWarning`).

## Files and storage

Uploads (resources and submissions) live in `uploads/`, under random names, and are only served after a login
check. Uploads are limited to 10 MB and to pdf, doc, docx, ppt, pptx, xls, xlsx, txt, png, jpg and zip.
Downloads are always sent as attachments. Keep `uploads/` and `backups/` out of git.

## Security notes

- Passwords are hashed with bcrypt. The login cookie is HttpOnly and SameSite=Lax; set `COOKIE_SECURE=true`
  behind HTTPS (then `JWT_SECRET` must be at least 32 characters or the server refuses to start).
- Deactivating a user ends their session on their next request.
- Login throttling: 5 wrong passwords for one address and email, or 30 from one address, blocks that
  address for 15 minutes. The counters are in memory and reset on restart. Behind a reverse proxy set
  `TRUST_PROXY=true` so the real client address is used.
- Responses carry `X-Content-Type-Options`, `X-Frame-Options` and `Referrer-Policy` headers.
- Letter grades come from one function, `letterGrade` in `internal/service/teacher_service.go`.

## Tests

Pure-logic tests run anywhere:

    go test ./...

The end-to-end test starts the whole app against a real database. Point it at an **empty, throwaway** database
whose name ends in `_test` (the test wipes it first):

    createdb school_test
    TEST_DATABASE_URL="postgres://USER:PASSWORD@localhost:5432/school_test?sslmode=disable" go test ./internal/app

Without `TEST_DATABASE_URL` that test is skipped.

## Deploying

**With Docker** (not tested by the author; check it on your machine):

1. Put `DB_PASSWORD` (letters and digits only), `JWT_SECRET`, `ADMIN_EMAIL` and `ADMIN_PASSWORD` in `.env`.
2. `docker compose up -d --build`. The app listens on port 8080; data lives in the `pgdata` and `uploads` volumes.
3. Check `http://localhost:8080/healthz`.

**HTTPS**: put a reverse proxy in front, for example Caddy with this `Caddyfile`
(it gets and renews certificates automatically):

    school.example.com {
        reverse_proxy app:8080
    }

Then set `COOKIE_SECURE=true` and `TRUST_PROXY=true`, and stop publishing port 8080 publicly.

**Backups**: `scripts/backup.sh` saves a gzip of the database and a tarball of `uploads/`, and deletes
backups older than 14 days. Schedule it with cron, for example `0 2 * * * cd /path/to/app && ./scripts/backup.sh`.
With Docker, use `docker compose exec -T db pg_dump -U school school | gzip > db.sql.gz` and back up the
`uploads` volume. To restore: `gunzip -c db-XXXX.sql.gz | psql "$DATABASE_URL"` into an empty database, and
unpack the uploads tarball. Copy backups to another machine; a backup on the same disk is not a backup.

## Not included yet

Parent accounts, PDF report cards, email or SMS notifications, search and pagination on long lists, fee
tracking, an events calendar, an audit log, editing an assignment after posting (delete and repost instead),
and editing a schedule slot (delete and add again).
