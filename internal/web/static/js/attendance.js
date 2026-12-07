// Loads the class list for the attendance and exam-result forms.
(function () {
    "use strict";

    async function fetchRoster(courseId, date) {
        var url = "/api/teacher/roster?course_id=" + encodeURIComponent(courseId);
        if (date) url += "&date=" + encodeURIComponent(date);

        var res = await fetch(url, { credentials: "same-origin" });
        if (res.redirected) {
            window.location.href = "/login";
            return [];
        }
        if (!res.ok) throw new Error((await res.text()).trim() || "Could not load the class list.");
        return res.json();
    }

    function setupAttendance() {
        var form = document.getElementById("att-form");
        if (!form) return;

        var course = document.getElementById("att-course");
        var date = document.getElementById("att-date");
        var box = document.getElementById("att-roster");
        var submit = document.getElementById("att-submit");

        function message(text, isError) {
            box.replaceChildren();
            var p = document.createElement("p");
            p.className = isError ? "alert error" : "muted";
            p.textContent = text;
            box.appendChild(p);
            submit.disabled = true;
        }

        function radio(name, value, checked) {
            var label = document.createElement("label");
            var input = document.createElement("input");
            input.type = "radio";
            input.name = name;
            input.value = value;
            input.checked = checked;
            label.appendChild(input);
            label.appendChild(document.createTextNode(" " + value));
            return label;
        }

        function render(students) {
            box.replaceChildren();
            if (!students.length) {
                message("No students are enrolled in this course.", false);
                return;
            }

            var tools = document.createElement("div");
            tools.className = "roster-tools";
            var allPresent = document.createElement("button");
            allPresent.type = "button";
            allPresent.className = "small";
            allPresent.textContent = "Mark all present";
            allPresent.addEventListener("click", function () {
                box.querySelectorAll('input[value="Present"]').forEach(function (r) { r.checked = true; });
            });
            tools.appendChild(allPresent);
            box.appendChild(tools);

            students.forEach(function (s) {
                var row = document.createElement("div");
                row.className = "roster-row";

                var name = document.createElement("span");
                name.textContent = s.name;

                var choices = document.createElement("div");
                choices.className = "choices";
                var field = "status_" + s.id;
                choices.appendChild(radio(field, "Present", s.status !== "Absent"));
                choices.appendChild(radio(field, "Absent", s.status === "Absent"));

                row.appendChild(name);
                row.appendChild(choices);
                box.appendChild(row);
            });
            submit.disabled = false;
        }

        async function load() {
            if (!course.value || !date.value) return;
            message("Loading class list...", false);
            try {
                render(await fetchRoster(course.value, date.value));
            } catch (err) {
                message(err.message, true);
            }
        }

        var historyBox = document.getElementById("att-history");

        function markActiveDay() {
            if (!historyBox) return;
            historyBox.querySelectorAll(".history-item").forEach(function (b) {
                b.classList.toggle("active", b.dataset.date === date.value);
            });
        }

        function renderHistory(days) {
            historyBox.replaceChildren();
            historyBox.hidden = false;

            var title = document.createElement("h4");
            title.textContent = "Previous days (click one to open or correct it)";
            historyBox.appendChild(title);

            if (!days.length) {
                var none = document.createElement("p");
                none.className = "muted";
                none.textContent = "No attendance has been saved for this course yet.";
                historyBox.appendChild(none);
                return;
            }
            var list = document.createElement("div");
            list.className = "history-list";
            days.forEach(function (d) {
                var b = document.createElement("button");
                b.type = "button";
                b.className = "history-item";
                b.dataset.date = d.date;
                b.textContent = d.date + " \u00b7 " + d.present + " present, " + d.absent + " absent";
                b.addEventListener("click", function () {
                    date.value = d.date;
                    markActiveDay();
                    load();
                });
                list.appendChild(b);
            });
            historyBox.appendChild(list);
            markActiveDay();
        }

        async function loadHistory() {
            if (!historyBox || !course.value) return;
            try {
                var res = await fetch("/api/teacher/attendance/dates?course_id=" + encodeURIComponent(course.value), { credentials: "same-origin" });
                if (res.redirected) {
                    window.location.href = "/login";
                    return;
                }
                if (!res.ok) throw new Error((await res.text()).trim() || "Could not load previous days.");
                renderHistory(await res.json());
            } catch (err) {
                historyBox.hidden = false;
                historyBox.textContent = err.message;
            }
        }

        course.addEventListener("change", function () {
            load();
            loadHistory();
        });
        date.addEventListener("change", function () {
            markActiveDay();
            load();
        });
    }

    function setupResults() {
        var course = document.getElementById("res-course");
        var student = document.getElementById("res-student");
        if (!course || !student) return;

        course.addEventListener("change", async function () {
            student.replaceChildren();
            student.disabled = true;
            try {
                var students = await fetchRoster(course.value, "");
                var first = document.createElement("option");
                first.value = "";
                first.disabled = true;
                first.selected = true;
                first.textContent = students.length ? "Select student" : "No students enrolled";
                student.appendChild(first);
                students.forEach(function (s) {
                    var opt = document.createElement("option");
                    opt.value = s.id;
                    opt.textContent = s.name;
                    student.appendChild(opt);
                });
                student.disabled = !students.length;
            } catch (err) {
                var opt = document.createElement("option");
                opt.value = "";
                opt.textContent = err.message;
                student.appendChild(opt);
            }
        });
    }

    document.addEventListener("DOMContentLoaded", function () {
        setupAttendance();
        setupResults();
    });
})();
