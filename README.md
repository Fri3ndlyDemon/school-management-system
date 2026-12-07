# School Management System

A Go and PostgreSQL web application with `admin`, `teacher`, and `student` roles, cookie-based sessions, server-rendered pages, automatic substitute/proxy teacher scheduling, assignments with submissions and grading, online exams with live timers and auto-submission, attendance tracking, exam results with letter grades and GPA averages, course resources, notifications, and role-scoped chat channels.

## Quick Start

1. Create a PostgreSQL database.
2. Copy `.env.example` to `.env` and configure `DATABASE_URL`, a random `JWT_SECRET`, and initial `ADMIN_EMAIL` and `ADMIN_PASSWORD`.
3. Run `go mod tidy`.
4. Run from the repository root (templates, static files, and migrations are loaded relative to the working directory):

```bash
go run ./cmd/server
```

Database migrations in `internal/database/migrations` run automatically once each on startup. Sign in at `/login` with the admin account to begin setup.

## Initial Setup Order (Admin)

1. **Users**: Create teacher and student accounts one by one or via CSV. New users get a temporary password and must choose a new one at first login.
2. **Courses**: Create courses and assign a teacher to each.
3. **Enrollments**: Enroll students one by one or via CSV.
4. **Schedule**: Add class slots (course, teacher, day, time, room) and choose substitute teachers.
5. **Leaves**: Log teacher leaves to automatically assign available proxies for affected classes from today onward and notify assigned proxies (or notify admins if none are free).

A background scheduler runs proxy assignment at startup and daily at `06:00` server time for today and the next 7 days so new schedules or updated substitute pools are picked up automatically.

## Features & Capabilities by Role

- **Admin**: Manage users (create, edit, deactivate/reactivate, reset passwords with forced change on next login) and import users via CSV; create, edit, and delete courses and manage or CSV-import enrollments; manage schedules, leaves, and official announcements; view and export attendance reports by course and student, including students with insufficient attendance; and delete any shared resource.
- **Teacher**: Build and publish online exams (combining multiple-choice and descriptive questions) and review student submissions; create and delete assignments, review submissions, and grade with feedback; record and amend historical attendance from class rosters with automatic absence notifications and low-attendance warnings; enter exam results with automatic letter grading; share course files or links; view and export course attendance reports; and view schedules and proxy duties.
- **Student**: View assignments, submit text and/or files (with resubmission until graded), and see marks and feedback; filter online exams by course, join live exams with a countdown timer, and auto-submit on expiry; view timetables with substitute teachers, track overall and per-course attendance with low-attendance banners, view published exam results with GPA per entry and average GPA, and access course resources.
- **All Roles**: Receive notifications, change passwords, and use chat channels (`General` for everyone; `Official` and `Updates` for teachers and admins only).

### CSV Formats

- **Users**: `name, email, temporary password, role` (role is `teacher`, `student`, or `admin`).
- **Enrollments**: `student email, course code`.

Header rows are optional. Up to 1,000 rows and 2 MB per file. Invalid rows are skipped and initial errors are shown.

## Attendance & Grading Rules

- Statuses are `Present` and `Absent`.
- Students are notified once per class day when marked `Absent`.
- Once at least 4 classes are recorded in a course, attendance below 75% counts as low: the student gets a warning at most once per week per course with a banner and highlighted row on the Attendance tab, and teachers and admins see the student under **Insufficient Attendance** on the Reports tab.
- Letter grades and GPA values (`A+` = 4.00, `A` = 3.75, `A-` = 3.50, `B+` = 3.25, `B` = 3.00, `B-` = 2.75, `C+` = 2.50, `C` = 2.25, `D` = 2.00, `F` = 0.00) are computed server-side.

## File Storage & Security

- Uploaded resources and assignment submissions are stored under `uploads/` with random names, served as attachment downloads, and require authentication.
- Uploads are capped at 10 MB and limited to `pdf`, `doc`, `docx`, `ppt`, `pptx`, `xls`, `xlsx`, `txt`, `png`, `jpg`, and `zip`. Keep `uploads/` and `backups/` out of version control.
- Passwords use `bcrypt`, and login cookies are `HttpOnly` and `SameSite=Lax`. Set `COOKIE_SECURE=true` behind HTTPS (which requires a `JWT_SECRET` of at least 32 characters).
- Deactivating a user ends their session on their next request.
- Login rate limiting blocks a client for 15 minutes after 5 failed attempts for an IP + email pair or 30 failed attempts from one IP (in-memory; resets on restart). Set `TRUST_PROXY=true` behind a reverse proxy.
- Responses set `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, and `Cache-Control: no-store` on HTML pages alongside dynamic template re-parsing for live edits.