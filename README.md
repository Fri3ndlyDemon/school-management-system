# School Management System

Go + PostgreSQL web app with three roles (admin, teacher, student), JWT cookie login,
server-rendered pages, automatic proxy-teacher assignment, notifications and chat channels.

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

1. **Users**: create teachers and students.
2. **Courses**: create courses and pick a teacher for each.
3. **Enrollments**: enroll students into courses.
4. **Schedule**: add class slots (course, teacher, day, time, room) and tick the proxy teachers.
   Proxies are tried in the order shown. Teacher and room clashes are rejected.
5. **Leaves**: when a teacher is away, log the leave. Proxies are assigned straight away for
   every affected class from today, and the proxy gets a notification. If nobody is free, admins are told.

The cron scheduler repeats the proxy assignment at startup and every day at 06:00 server time
for today and the next 7 days, so new schedules or changed proxy pools are picked up.

## What each role can do

- **Admin**: users, courses, enrollments, schedule, leaves and proxy overview, official announcements,
  read-only list of all shared resources.
- **Teacher**: post assignments (students are notified and it is posted in the Updates channel),
  take attendance from a class list, enter exam results, share files or links with a course
  (Resources tab), see own schedule and proxy duties.
- **Student**: assignments, timetable with substitute teachers, attendance, results, course resources, notifications.
- **Everyone**: notifications, change password, chat channels
  (General: everyone; Official and Updates: teachers and admins only).

## Resources

Teachers can upload a file (max 10 MB: pdf, doc, docx, ppt, pptx, xls, xlsx, txt, png, jpg, zip) or share a web link.
Files are stored in `uploads/resources/` under random names and are only served through a login check:
the uploader, a teacher covering that course today, enrolled students, and admins. Everyone else gets a 404.
Downloads are always sent as attachments. Add `uploads/` to `.gitignore` and include it in your backups.

## Notes

- Letter grades come from one function, `letterGrade` in `internal/service/teacher_service.go`.
- The login cookie is HttpOnly and SameSite=Lax. Set `COOKIE_SECURE=true` behind HTTPS.
- Template files are registered by their path (for example `student/channels.html`), so two files with the same name in different folders can no longer override each other.
- Not included yet: assignment submissions, editing or deactivating users, password reset by email, automated tests.
