(function () {
  "use strict";

  function closest(target, selector) {
    return target && target.closest ? target.closest(selector) : null;
  }

  function setVisible(element, visible) {
    if (!element) {
      return;
    }
    if (visible) {
      element.style.removeProperty("display");
    } else {
      element.style.display = "none";
    }
  }

  function isVisible(element) {
    return Boolean(element) && element.style.display !== "none";
  }

  function closeMediaViewer() {
    var viewer = document.getElementById("media-viewer");
    if (viewer) {
      viewer.innerHTML = "";
    }
  }

  function navigateMediaViewer(selector) {
    var viewer = document.getElementById("media-viewer");
    if (!viewer) {
      return false;
    }
    var control = viewer.querySelector(selector);
    if (!control || control.disabled) {
      return false;
    }
    control.click();
    return true;
  }

  function mediaViewerIsOpen() {
    var viewer = document.getElementById("media-viewer");
    return Boolean(viewer && viewer.querySelector("[data-media-viewer]"));
  }

  function setExpanded(element, expanded) {
    if (element) {
      element.setAttribute("aria-expanded", expanded ? "true" : "false");
    }
  }
  var activeNotificationToggle = null;

  function positionNotificationPopup(toggle) {
    var popup = document.getElementById("notification-popup");
    if (!popup) {
      return;
    }
    var anchor = toggle || activeNotificationToggle || document.querySelector("[data-notification-toggle]");
    var margin = 8;
    if (!anchor) {
      popup.style.left = "auto";
      popup.style.right = "1rem";
      popup.style.top = "5rem";
      return;
    }
    var rect = anchor.getBoundingClientRect();
    var width = popup.offsetWidth || 320;
    var left = rect.right - width;
    if (left < margin) {
      left = margin;
    }
    var maxLeft = window.innerWidth - width - margin;
    if (left > maxLeft) {
      left = maxLeft;
    }
    popup.style.left = Math.round(left) + "px";
    popup.style.right = "auto";
    popup.style.top = Math.round(rect.bottom + margin) + "px";
  }

  function setNotificationPopupOpen(open, toggle) {
    var popup = document.getElementById("notification-popup");
    if (!popup) {
      return;
    }
    var overlay = document.getElementById("notification-overlay");
    if (open) {
      if (toggle) {
        activeNotificationToggle = toggle;
      }
      popup.classList.remove("hidden");
      if (overlay) {
        overlay.classList.remove("hidden");
      }
      positionNotificationPopup(activeNotificationToggle);
    } else {
      popup.classList.add("hidden");
      if (overlay) {
        overlay.classList.add("hidden");
      }
      activeNotificationToggle = null;
    }
    document.querySelectorAll("[data-notification-toggle]").forEach(function (item) {
      setExpanded(item, open);
    });
  }

  function closeNotificationPopup() {
    setNotificationPopupOpen(false);
  }

  function closeDropdown(dropdown) {
    if (!dropdown) {
      return;
    }
    setVisible(dropdown.querySelector("[data-dropdown-panel]"), false);
    setExpanded(dropdown.querySelector("[data-dropdown-toggle]"), false);
  }

  function toggleCollapsible(container) {
    if (!container) {
      return;
    }
    var panel = container.querySelector("[data-collapsible-panel]");
    var open = !isVisible(panel);
    setVisible(panel, open);
    setExpanded(container.querySelector("[data-collapsible-toggle]"), open);

    var icon = container.querySelector("[data-collapsible-icon]");
    if (icon) {
      var openClass = icon.getAttribute("data-icon-open-class") || "rotate-90";
      var closedClass = icon.getAttribute("data-icon-closed-class");
      if (openClass) {
        icon.classList.toggle(openClass, open);
      }
      if (closedClass) {
        icon.classList.toggle(closedClass, !open);
      }
    }
  }

  function setMobileNav(root, open) {
    if (!root) {
      return;
    }
    var drawer = root.querySelector("[data-nav-drawer]");
    var overlay = root.querySelector("[data-nav-overlay]");
    var navOpen = root.querySelector("[data-nav-open]");
    var state = open ? "true" : "false";
    if (drawer) {
      drawer.setAttribute("data-open", state);
      drawer.setAttribute("aria-hidden", open ? "false" : "true");
    }
    if (overlay) {
      overlay.setAttribute("data-open", state);
      overlay.setAttribute("aria-hidden", open ? "false" : "true");
      overlay.tabIndex = open ? 0 : -1;
    }
    setExpanded(navOpen, open);
  }

  function syncPollOptions(container) {
    var list = container.querySelector("[data-poll-option-list]");
    if (!list) {
      return;
    }
    var rows = list.querySelectorAll("[data-poll-option-row]");
    rows.forEach(function (row, index) {
      var input = row.querySelector('input[name="option"]');
      if (input) {
        input.id = "poll-option-input-" + index;
        input.setAttribute("aria-label", "Antwoord " + (index + 1));
        input.placeholder = "Antwoord " + (index + 1);
      }
      setVisible(row.querySelector("[data-poll-option-remove]"), rows.length > 1);
    });
  }

  document.addEventListener(
    "click",
    function (event) {
      var popup = document.getElementById("notification-popup");
      if (!popup || popup.classList.contains("hidden")) {
        return;
      }
      if (closest(event.target, "[data-notification-close]")) {
        event.preventDefault();
        event.stopPropagation();
        closeNotificationPopup();
        return;
      }
      if (closest(event.target, "[data-notification-toggle]")) {
        event.preventDefault();
        event.stopPropagation();
        closeNotificationPopup();
        return;
      }
      if (!popup.contains(event.target)) {
        closeNotificationPopup();
      }
    },
    true
  );

  document.addEventListener("htmx:afterSwap", function (event) {
    var elt = event.target;
    var detailTarget = event.detail && event.detail.target;
    if ((elt && elt.id === "notification-popup") || (detailTarget && detailTarget.id === "notification-popup")) {
      setNotificationPopupOpen(true, activeNotificationToggle);
    }
  });

  document.addEventListener("click", function (event) {
    var notificationToggle = closest(event.target, "[data-notification-toggle]");
    if (notificationToggle) {
      setNotificationPopupOpen(true, notificationToggle);
      return;
    }

    var mediaClose = closest(event.target, "[data-media-close]");
    if (mediaClose) {
      closeMediaViewer();
      return;
    }

    var navOpen = closest(event.target, "[data-nav-open]");
    if (navOpen) {
      setMobileNav(closest(navOpen, "[data-nav]"), true);
      return;
    }

    var navClose = closest(event.target, "[data-nav-close]");
    if (navClose) {
      setMobileNav(closest(navClose, "[data-nav]"), false);
      return;
    }

    var dropdownToggle = closest(event.target, "[data-dropdown-toggle]");
    if (dropdownToggle) {
      var dropdown = closest(dropdownToggle, "[data-dropdown]");
      if (dropdown) {
        var panel = dropdown.querySelector("[data-dropdown-panel]");
        var open = !isVisible(panel);
        setVisible(panel, open);
        setExpanded(dropdownToggle, open);
      }
    }
    document.querySelectorAll("[data-dropdown]").forEach(function (item) {
      if (!item.contains(event.target)) {
        closeDropdown(item);
      }
    });

    var collapsibleToggle = closest(event.target, "[data-collapsible-toggle]");
    if (collapsibleToggle) {
      toggleCollapsible(closest(collapsibleToggle, "[data-collapsible]"));
      return;
    }

    var addOption = closest(event.target, "[data-poll-option-add]");
    if (addOption) {
      var pollContainer = closest(addOption, "[data-poll-options]");
      var list = pollContainer && pollContainer.querySelector("[data-poll-option-list]");
      var template = pollContainer && pollContainer.querySelector("[data-poll-option-template]");
      if (list && template) {
        var row = template.content.firstElementChild.cloneNode(true);
        list.appendChild(row);
        syncPollOptions(pollContainer);
        var input = row.querySelector('input[name="option"]');
        if (input) {
          input.focus();
        }
      }
      return;
    }

    var removeOption = closest(event.target, "[data-poll-option-remove]");
    if (removeOption) {
      var optionsContainer = closest(removeOption, "[data-poll-options]");
      var optionList = optionsContainer && optionsContainer.querySelector("[data-poll-option-list]");
      var rows = optionList ? optionList.querySelectorAll("[data-poll-option-row]") : [];
      if (rows.length > 1) {
        var optionRow = closest(removeOption, "[data-poll-option-row]");
        if (optionRow) {
          optionRow.remove();
        }
        syncPollOptions(optionsContainer);
      }
    }
  });

  document.addEventListener("change", function (event) {
    var uploadInput = closest(event.target, "[data-media-upload-input]");
    if (uploadInput) {
      if (uploadInput.files && uploadInput.files.length > 0) {
        var uploadForm = uploadInput.form || closest(uploadInput, "form");
        if (uploadForm) {
          if (uploadForm.requestSubmit) {
            uploadForm.requestSubmit();
          } else {
            uploadForm.submit();
          }
        }
      }
      return;
    }

    var previewInput = closest(event.target, "[data-image-preview-input]");
    if (previewInput && previewInput.files && previewInput.files.length) {
      var preview = document.getElementById(previewInput.getAttribute("data-image-preview-input"));
      if (preview) {
        preview.src = URL.createObjectURL(previewInput.files[0]);
      }
    }

    var groupTypeSelect = closest(event.target, "[data-group-type-select]");
    if (groupTypeSelect) {
      var form = closest(groupTypeSelect, "form") || document;
      setVisible(form.querySelector("[data-group-parent-field]"), groupTypeSelect.value !== "overkoepelend");
      setVisible(form.querySelector("[data-group-address-field]"), groupTypeSelect.value === "huis");
      var hiddenCheckbox = form.querySelector("[data-group-hidden]");
      if (hiddenCheckbox) {
        var isExtra = groupTypeSelect.value === "extra";
        if (isExtra) {
          if (!hiddenCheckbox.checked) {
            hiddenCheckbox.dataset.autoChecked = "1";
          }
          hiddenCheckbox.checked = true;
          hiddenCheckbox.disabled = true;
        } else {
          hiddenCheckbox.disabled = false;
          if (hiddenCheckbox.dataset.autoChecked === "1") {
            hiddenCheckbox.checked = false;
            delete hiddenCheckbox.dataset.autoChecked;
          }
        }
      }
    }
  });

  document.addEventListener("submit", function (event) {
    var renameForm = closest(event.target, "[data-media-rename-form]");
    if (!renameForm) {
      return;
    }
    var currentName = renameForm.getAttribute("data-current-name") || "";
    var nextName = window.prompt("Nieuwe bestandsnaam:", currentName);
    if (nextName === null) {
      event.preventDefault();
      return;
    }
    nextName = nextName.trim();
    if (!nextName || nextName === currentName) {
      event.preventDefault();
      return;
    }
    var input = renameForm.querySelector('input[name="new_name"]');
    if (!input) {
      event.preventDefault();
      return;
    }
    input.value = nextName;
  });

  document.addEventListener("mouseover", function (event) {
    var toggle = closest(event.target, "[data-dropdown-toggle]");
    if (!toggle) {
      return;
    }
    var dropdown = closest(toggle, "[data-dropdown]");
    if (!dropdown) {
      return;
    }
    setVisible(dropdown.querySelector("[data-dropdown-panel]"), true);
    setExpanded(toggle, true);
  });

  document.addEventListener("mouseout", function (event) {
    var dropdown = closest(event.target, "[data-dropdown]");
    if (!dropdown) {
      return;
    }
    if (event.relatedTarget && dropdown.contains(event.relatedTarget)) {
      return;
    }
    closeDropdown(dropdown);
  });

  document.addEventListener("focusout", function (event) {
    var dropdown = closest(event.target, "[data-dropdown]");
    if (!dropdown) {
      return;
    }
    if (event.relatedTarget && dropdown.contains(event.relatedTarget)) {
      return;
    }
    closeDropdown(dropdown);
  });

  document.addEventListener("keydown", function (event) {
    if (mediaViewerIsOpen()) {
      var target = event.target;
      var editable = Boolean(target && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName || "")));
      if (!editable && event.key === "ArrowLeft" && navigateMediaViewer("[data-media-prev]")) {
        event.preventDefault();
        return;
      }
      if (!editable && event.key === "ArrowRight" && navigateMediaViewer("[data-media-next]")) {
        event.preventDefault();
        return;
      }
      if (event.key === "Escape") {
        event.preventDefault();
        closeMediaViewer();
        return;
      }
    }
    if (event.key !== "Escape") {
      return;
    }
    document.querySelectorAll("[data-dropdown]").forEach(closeDropdown);
    document.querySelectorAll("[data-nav]").forEach(function (root) {
      setMobileNav(root, false);
    });
    closeNotificationPopup();
  });

  window.addEventListener("resize", function () {
    var popup = document.getElementById("notification-popup");
    if (popup && !popup.classList.contains("hidden")) {
      positionNotificationPopup(activeNotificationToggle);
    }
  });

  window.addEventListener("pageshow", function (event) {
    if (event.persisted && window.location.pathname === "/") {
      window.location.reload();
      return;
    }
    if (window.htmx && typeof window.htmx.trigger === "function") {
      window.htmx.trigger(document.body, "notificationsChanged");
    }
  });
})();
