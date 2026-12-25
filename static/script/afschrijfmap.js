(function () {
  "use strict";

  var storageKey = "sjb-afschrijfmap-objecten-ingeklapt";

  function savedCollapsed() {
    try {
      return window.localStorage.getItem(storageKey) === "1";
    } catch (error) {
      return false;
    }
  }

  function storeCollapsed(collapsed) {
    try {
      window.localStorage.setItem(storageKey, collapsed ? "1" : "0");
    } catch (error) {
      // localStorage kan uit staan; de toggle werkt dan nog steeds binnen de pagina.
    }
  }

  function updateGrid(grid, collapsed) {
    if (!grid) {
      return;
    }
    grid.setAttribute("data-collapsed", collapsed ? "true" : "false");
    var button = grid.querySelector("[data-schedule-toggle]");
    if (button) {
      button.setAttribute("aria-expanded", collapsed ? "false" : "true");
      button.setAttribute("aria-label", collapsed ? "Objecten uitklappen" : "Objecten inklappen");
      button.setAttribute("title", collapsed ? "Objecten uitklappen" : "Objecten inklappen");
    }
  }

  function applyStoredState(root) {
    var collapsed = savedCollapsed();
    var scope = root && root.querySelectorAll ? root : document;
    scope.querySelectorAll("[data-schedule-grid]").forEach(function (grid) {
      updateGrid(grid, collapsed);
    });
  }

  document.addEventListener("click", function (event) {
    var target = event.target;
    if (!target || !target.closest) {
      return;
    }
    var toggle = target.closest("[data-schedule-toggle]");
    if (toggle) {
      var grid = toggle.closest("[data-schedule-grid]");
      if (grid) {
        event.preventDefault();
        var collapsed = grid.getAttribute("data-collapsed") !== "true";
        storeCollapsed(collapsed);
        updateGrid(grid, collapsed);
      }
      return;
    }
    var shortLabel = target.closest("[data-schedule-short]");
    if (shortLabel) {
      var shortGrid = shortLabel.closest("[data-schedule-grid]");
      if (shortGrid && shortGrid.getAttribute("data-collapsed") === "true") {
        event.preventDefault();
        storeCollapsed(false);
        updateGrid(shortGrid, false);
      }
    }
  });

  document.addEventListener("DOMContentLoaded", function () {
    applyStoredState(document);
  });

  document.addEventListener("htmx:afterSwap", function () {
    applyStoredState(document);
  });
})();
