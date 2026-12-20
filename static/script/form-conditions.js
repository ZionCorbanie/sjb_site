(function () {
  "use strict";

  var form = document.getElementById("public-form");
  if (!form) {
    return;
  }

  var fieldElements = Array.prototype.slice.call(form.querySelectorAll("[data-field-id]"));

  function readConditions(wrapper) {
    var input = wrapper.querySelector(".form-field-conditions");
    if (!input) {
      return [];
    }
    try {
      var parsed = JSON.parse(input.value || "[]");
      return Array.isArray(parsed) ? parsed : [];
    } catch (error) {
      return [];
    }
  }

  function collectValues(wrapper) {
    var fieldID = wrapper.getAttribute("data-field-id");
    var fieldType = wrapper.getAttribute("data-field-type");
    var values = [];
    if (fieldType === "short_text" || fieldType === "long_text") {
      var textInput = wrapper.querySelector('[name="field_' + CSS.escape(fieldID) + '"]');
      if (textInput && textInput.value.trim() !== "") {
        values.push(textInput.value.trim());
      }
      return values;
    }
    var checked = wrapper.querySelectorAll('input[name="field_' + CSS.escape(fieldID) + '"]:checked');
    Array.prototype.forEach.call(checked, function (input) {
      values.push(input.value);
    });
    return values;
  }

  function conditionMatches(condition, answers) {
    var values = answers[condition.field_id] || [];
    var answered = values.some(function (value) { return String(value).trim() !== ""; });
    switch (condition.operator) {
      case "answered":
        return answered;
      case "not_answered":
        return !answered;
      case "equals":
      case "contains":
        return values.indexOf(condition.value) !== -1;
      case "not_equals":
      case "not_contains":
        return values.indexOf(condition.value) === -1;
      default:
        return false;
    }
  }

  function updateVisibility() {
    var answers = {};
    fieldElements.forEach(function (wrapper) {
      var conditions = readConditions(wrapper);
      var visible = conditions.every(function (condition) {
        return conditionMatches(condition, answers);
      });
      wrapper.classList.toggle("hidden", !visible);
      if (visible) {
        var fieldID = wrapper.getAttribute("data-field-id");
        var values = collectValues(wrapper);
        if (values.length > 0) {
          answers[fieldID] = values;
        }
      }
    });
  }

  form.addEventListener("input", updateVisibility);
  form.addEventListener("change", updateVisibility);
  updateVisibility();
})();
