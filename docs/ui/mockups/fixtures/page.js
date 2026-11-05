/* Shared demo-bar / drawer / notification wiring for mockup pages. No build step. */
(function () {
  var body = document.body;

  var chips = Array.prototype.slice.call(document.querySelectorAll("[data-demo-state]"));
  var validStates = chips.map(function (chip) {
    return chip.getAttribute("data-demo-state");
  });
  var demoState = new URLSearchParams(location.search).get("state") || validStates[0] || "normal";
  if (validStates.indexOf(demoState) === -1) demoState = validStates[0] || "normal";

  window.HP_applyState = function (state) {
    document.querySelectorAll("[data-view]").forEach(function (view) {
      view.hidden = view.getAttribute("data-view") !== state;
    });
    chips.forEach(function (chip) {
      chip.setAttribute("aria-pressed", String(chip.getAttribute("data-demo-state") === state));
    });
    var url = new URL(location.href);
    if (state === validStates[0]) url.searchParams.delete("state");
    else url.searchParams.set("state", state);
    history.replaceState(null, "", url);
  };

  chips.forEach(function (chip) {
    chip.addEventListener("click", function () {
      window.HP_applyState(chip.getAttribute("data-demo-state"));
    });
  });
  window.HP_applyState(demoState);

  var demoBar = document.querySelector(".demo-bar");
  var demoToggle = document.querySelector("[data-demo-toggle]");
  if (demoBar && demoToggle) {
    demoToggle.addEventListener("click", function () {
      var open = demoBar.classList.toggle("open");
      demoToggle.setAttribute("aria-expanded", String(open));
    });
    chips.forEach(function (chip) {
      chip.addEventListener("click", function () {
        if (window.matchMedia("(max-width: 600px)").matches) {
          demoBar.classList.remove("open");
          demoToggle.setAttribute("aria-expanded", "false");
        }
      });
    });
  }

  var hide = document.querySelector("[data-demo-hide]");
  if (hide) {
    hide.addEventListener("click", function () {
      body.classList.add("demo-hidden");
    });
  }

  var drawerToggle = document.querySelector("[data-drawer-toggle]");
  function closeDrawer() {
    body.classList.remove("drawer-open");
    if (drawerToggle) drawerToggle.setAttribute("aria-expanded", "false");
  }
  if (drawerToggle) {
    drawerToggle.addEventListener("click", function () {
      var open = body.classList.toggle("drawer-open");
      drawerToggle.setAttribute("aria-expanded", String(open));
    });
  }
  document.querySelectorAll("[data-close-drawer]").forEach(function (node) {
    node.addEventListener("click", closeDrawer);
  });

  var notifPop = document.querySelector(".notif-pop");
  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape") {
      closeDrawer();
      if (notifPop) notifPop.hidden = true;
    }
  });
  if (notifPop) {
    document.querySelectorAll("[data-notif-toggle]").forEach(function (button) {
      button.addEventListener("click", function (event) {
        event.stopPropagation();
        notifPop.hidden = !notifPop.hidden;
      });
    });
    notifPop.addEventListener("click", function (event) {
      event.stopPropagation();
    });
    document.addEventListener("click", function () {
      notifPop.hidden = true;
    });
  }
})();
