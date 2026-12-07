# What changed

## Fixed
- Schedule creation failed because `room` was never saved (NOT NULL column). Room is now in the form, handler, service and insert.
- Removed the public `/api/auth/register` route (anyone could create an admin). First admin comes from `ADMIN_*` in `.env`.
- Chat is rendered with `html/template` (it was `text/template`) and assignment broadcasts are plain text, which removes the stored XSS.
- `attendance.js` now loads (it lives in `static/js/`, matching the URL used by the page).
- Logout added. It clears the cookie.
- Student tabs on the dashboard now get their data (they were always empty). `/student/dashboard` is gone, there is one dashboard.
- `proxy_pool` is no longer read by student queries (arrays do not scan into `[]int32` through `database/sql`).
- Dead per-page routes (`/admin/*`, `/teacher/*`, `/student/*`) removed. They rendered blank pages.
- Teacher identity comes from the login token, never from the form. Course ownership and enrollment are checked.
- Errors shown to users are friendly messages; internal errors are logged only.
- Migrations are tracked in `schema_migrations`, so they run once.

## Built
- Notification service, real proxy engine (leaves saved, proxies assigned), cron scheduler.
- Admin: courses, enrollments, lists, dropdowns instead of typing IDs.
- Teacher: class-list attendance, exam results, my schedule and proxy duties.
- Student: assignments, timetable with substitutes, attendance percentage over all records.
- Notifications panel, change password, shared stylesheet.

## Added later: resources
- New migration `005_resources.sql`, `resource_repository.go`, `resource_service.go`, `resource_handler.go`.
- New templates: `teacher/resources.html`, `student/resources.html`, `admin/resources.html`, `shared/resource_item.html`.
- Changed to wire it in: `cmd/server/main.go`, `dashboard_handler.go`, `templates/dashboard.html`, `static/js/dashboard.js`.
- `render.go` now registers each template under its path, which fixes the "same file name in two folders" problem (the broken Chat page). `auth_handler.go` uses `auth/login.html` because of it.

## Added in the second update
- Admin: edit users, deactivate/reactivate (ends the session), reset passwords with forced change at next login,
  edit/delete courses, delete schedule slots, leaves and resources, CSV import of users and enrollments.
- Teachers and students: assignment submissions (text and/or file), grading with feedback, marks shown to students.
- Attendance reports by course (teacher, admin) and by student (admin) with CSV export.
- Login throttling, security headers, `/healthz`, new `internal/app` package that builds the whole app (used by main.go and the tests).
- Tests: unit tests plus an end-to-end test (needs `TEST_DATABASE_URL`, see README).
- Deployment: Dockerfile, docker-compose.yml, `scripts/backup.sh`.
- Migration `006_admin_tools_submissions.sql`. Existing users stay active and are not forced to change their password.

## Added in the third update (attendance)
- Students: attendance per course (present, absent, recorded, percentage) and a banner when a course is below the limit.
- Teachers: a list of previous days with saved attendance (click one to reopen and correct it).
- Notifications: students are told when they are marked absent, and warned (once a week per course) when attendance drops below the limit.
- Teachers and admins: "Below the Attendance Limit" list on the Reports tab; low rows are highlighted in reports.
- No database migration needed.

## Files to delete from your repo
- `internal/web/handler/student_handler.go`
- `internal/web/static/attendance.js` (moved to `internal/web/static/js/attendance.js`)
- every file in `internal/web/templates/student/` that is not in this package
- `internal/web/templates/dashboard.html` is replaced, `internal/web/templates/auth/login.html` is replaced

## Keep your own
- `go.mod`, `go.sum` (run `go mod tidy`), `.env`, `.gitignore`, `001`-`003` migrations (included unchanged for reference)
