(function () {
    "use strict";

    // teacher exam question builder
    var builderForm = document.getElementById("exam-builder-form");
    var container = document.getElementById("questions-container");
    var countInput = document.getElementById("question-count");
    var addMcqBtn = document.getElementById("add-mcq-btn");
    var addDescBtn = document.getElementById("add-desc-btn");

    if (builderForm && container && countInput) {
        function addOptionRow(optList, idx, optIdx) {
            var row = document.createElement("div");
            row.className = "roster-row";

            var radio = document.createElement("input");
            radio.type = "radio";
            radio.name = "q_" + idx + "_correct";
            radio.value = String(optIdx);
            radio.required = true;
            radio.style.width = "auto";
            radio.title = "Mark as correct answer";

            var text = document.createElement("input");
            text.type = "text";
            text.name = "q_" + idx + "_option";
            text.placeholder = "Option " + (optIdx + 1);
            text.required = true;

            row.appendChild(radio);
            row.appendChild(text);
            optList.appendChild(row);
        }

        function syncQuestions() {
            var cards = container.querySelectorAll(".mini-form");
            countInput.value = String(cards.length);

            cards.forEach(function (card, i) {
                var kindInput = card.querySelector('input[type="hidden"]');
                var kind = kindInput ? kindInput.value : "mcq";
                var title = card.querySelector("strong");
                if (title) {
                    title.textContent = "Question #" + (i + 1) + " (" + (kind === "mcq" ? "Multiple Choice" : "Descriptive") + ")";
                }
            });
        }

        function addQuestion(kind) {
            var idx = container.querySelectorAll(".mini-form").length;

            var card = document.createElement("div");
            card.className = "mini-form";

            var header = document.createElement("div");
            header.className = "roster-row";
            var title = document.createElement("strong");
            title.textContent = "Question #" + (idx + 1) + " (" + (kind === "mcq" ? "Multiple Choice" : "Descriptive") + ")";
            var removeBtn = document.createElement("button");
            removeBtn.type = "button";
            removeBtn.className = "small danger";
            removeBtn.textContent = "Remove";
            removeBtn.addEventListener("click", function () {
                card.remove();
                syncQuestions();
            });
            header.appendChild(title);
            header.appendChild(removeBtn);
            card.appendChild(header);

            var kindHidden = document.createElement("input");
            kindHidden.type = "hidden";
            kindHidden.name = "q_" + idx + "_kind";
            kindHidden.value = kind;
            card.appendChild(kindHidden);

            var promptLabel = document.createElement("label");
            promptLabel.textContent = "Question Prompt";
            var promptArea = document.createElement("textarea");
            promptArea.name = "q_" + idx + "_prompt";
            promptArea.rows = 2;
            promptArea.required = true;
            promptLabel.appendChild(promptArea);
            card.appendChild(promptLabel);

            var marksLabel = document.createElement("label");
            marksLabel.textContent = "Marks";
            var marksInput = document.createElement("input");
            marksInput.type = "number";
            marksInput.name = "q_" + idx + "_marks";
            marksInput.min = "0.5";
            marksInput.step = "0.5";
            marksInput.required = true;
            marksLabel.appendChild(marksInput);
            card.appendChild(marksLabel);

            if (kind === "mcq") {
                var hint = document.createElement("p");
                hint.className = "muted";
                hint.textContent = "Select the radio button next to the single correct option:";
                card.appendChild(hint);

                var optList = document.createElement("div");
                var optCounter = 0;
                for (var k = 0; k < 4; k++) {
                    addOptionRow(optList, idx, optCounter++);
                }
                card.appendChild(optList);

                var moreOptBtn = document.createElement("button");
                moreOptBtn.type = "button";
                moreOptBtn.className = "small";
                moreOptBtn.textContent = "+ Add Option";
                moreOptBtn.addEventListener("click", function () {
                    addOptionRow(optList, idx, optCounter++);
                });
                card.appendChild(moreOptBtn);
            }

            container.appendChild(card);
            syncQuestions();
        }

        if (addMcqBtn) {
            addMcqBtn.addEventListener("click", function () { addQuestion("mcq"); });
        }
        if (addDescBtn) {
            addDescBtn.addEventListener("click", function () { addQuestion("descriptive"); });
        }
    }

    // student countdown timer & auto submit on end time
    var timerEl = document.getElementById("exam-timer");
    var takeForm = document.getElementById("exam-take-form");
    var closedBanner = document.getElementById("exam-closed-banner");

    if (timerEl && takeForm) {
        var endsAtMs = Number(timerEl.dataset.endsAtMs);
        var submitted = false;

        function formatClock(ms) {
            if (ms <= 0) return "00:00";
            var totalSec = Math.floor(ms / 1000);
            var h = Math.floor(totalSec / 3600);
            var m = Math.floor((totalSec % 3600) / 60);
            var s = totalSec % 60;
            var mm = String(m).padStart(2, "0");
            var ss = String(s).padStart(2, "0");
            return h > 0 ? h + ":" + mm + ":" + ss : mm + ":" + ss;
        }

        function triggerAutoSubmit() {
            if (submitted) return;
            submitted = true;
            timerEl.textContent = "00:00";
            if (closedBanner) closedBanner.hidden = false;

            var autoInput = takeForm.querySelector('input[name="auto_submit"]');
            if (autoInput) autoInput.value = "1";

            var submitBtn = document.getElementById("exam-submit-btn");
            if (submitBtn) submitBtn.disabled = true;

            takeForm.submit();
        }

        function tick() {
            var remaining = endsAtMs - Date.now();
            timerEl.textContent = formatClock(remaining);
            if (remaining <= 60000 && remaining > 0) {
                timerEl.classList.add("urgent");
            }
            if (remaining <= 0) {
                clearInterval(interval);
                triggerAutoSubmit();
            }
        }

        tick();
        var interval = setInterval(tick, 500);
    }
})();