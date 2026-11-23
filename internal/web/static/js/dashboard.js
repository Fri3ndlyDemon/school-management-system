// Tab switching for the dashboard. A tab can be opened directly with /dashboard?tab=attendance
document.addEventListener("DOMContentLoaded", function () {
    var links = document.querySelectorAll(".tab-link");
    var tabs = document.querySelectorAll(".tab-content");

    function show(id) {
        var found = false;
        tabs.forEach(function (t) {
            var on = t.id === id;
            t.classList.toggle("active", on);
            if (on) found = true;
        });
        links.forEach(function (l) {
            l.classList.toggle("active", l.dataset.target === id);
        });
        return found;
    }

    var wanted = new URLSearchParams(window.location.search).get("tab");
    if (!(wanted && show("tab-" + wanted)) && links.length) {
        show(links[0].dataset.target);
    }

    links.forEach(function (link) {
        link.addEventListener("click", function (e) {
            e.preventDefault();
            show(link.dataset.target);
            history.replaceState(null, "", "?tab=" + encodeURIComponent(link.dataset.target.replace("tab-", "")));
        });
    });
});
