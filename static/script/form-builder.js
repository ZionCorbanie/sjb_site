(function () {
  "use strict";

  var FIELD_TYPES = [
    ["text_block", "Tekstblok"],
    ["short_text", "Korte open vraag"],
    ["long_text", "Lange open vraag"],
    ["radio", "Radio-select (één keuze)"],
    ["multi_select", "Multiple select (meerdere keuzes)"]
  ];
  var TYPE_LABELS = {};
  FIELD_TYPES.forEach(function (item) { TYPE_LABELS[item[0]] = item[1]; });

  var INPUT_CLASS = "mt-1 block w-full rounded-md bg-white px-3 py-1.5 text-base text-gray-900 outline-1 -outline-offset-1 outline-gray-300 placeholder:text-gray-400 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600 sm:text-sm/6";
  var BUTTON_CLASS = "inline-flex cursor-pointer items-center justify-center gap-2 rounded-md bg-red-600 px-3 py-1.5 text-sm/6 font-semibold text-white shadow-xs transition-colors hover:bg-red-500 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-red-600";

  var container = document.querySelector("[data-form-builder]");
  var schemaField = document.getElementById("form-schema-json");
  if (!container || !schemaField) {
    return;
  }

  var state = { fields: [] };
  try {
    var parsed = JSON.parse(schemaField.value || "{}");
    if (parsed && Array.isArray(parsed.fields)) {
      state.fields = parsed.fields;
    }
  } catch (error) {
    state.fields = [];
  }

  function uid(prefix) {
    if (window.crypto && typeof window.crypto.randomUUID === "function") {
      return prefix + window.crypto.randomUUID();
    }
    var fallback = "";
    for (var i = 0; i < 24; i++) {
      fallback += Math.floor(Math.random() * 16).toString(16);
    }
    return prefix + fallback;
  }

  function el(tag, attrs, children) {
    var node = document.createElement(tag);
    if (attrs) {
      Object.keys(attrs).forEach(function (key) {
        var value = attrs[key];
        if (value === undefined || value === null || value === false) {
          return;
        }
        if (key === "className") {
          node.className = value;
        } else if (key === "text") {
          node.textContent = value;
        } else if (key.indexOf("on") === 0 && typeof value === "function") {
          node.addEventListener(key.slice(2).toLowerCase(), value);
        } else if (value === true) {
          node.setAttribute(key, "");
        } else {
          node.setAttribute(key, value);
        }
      });
    }
    (children || []).forEach(function (child) {
      if (child === null || child === undefined) {
        return;
      }
      if (typeof child === "string") {
        node.appendChild(document.createTextNode(child));
      } else {
        node.appendChild(child);
      }
    });
    return node;
  }

  function syncSchema() {
    schemaField.value = JSON.stringify(state);
  }

  function defaultOperator(fieldType) {
    if (fieldType === "multi_select") {
      return "contains";
    }
    return "equals";
  }

  function operatorOptions(fieldType) {
    if (fieldType === "multi_select") {
      return [
        ["contains", "bevat"],
        ["not_contains", "bevat niet"],
        ["answered", "is ingevuld"],
        ["not_answered", "is niet ingevuld"]
      ];
    }
    return [
      ["equals", "is gelijk aan"],
      ["not_equals", "is niet gelijk aan"],
      ["answered", "is ingevuld"],
      ["not_answered", "is niet ingevuld"]
    ];
  }

  function defaultConditionValue(refField, operator) {
    if (!refField || operator === "answered" || operator === "not_answered") {
      return "";
    }
    if ((refField.type === "radio" || refField.type === "multi_select") && refField.options && refField.options.length > 0) {
      return refField.options[0].id;
    }
    return "";
  }

  function addField(type) {
    var field = {
      id: uid("f_"),
      type: type,
      label: type === "text_block" ? "Tekstblok" : "Nieuwe vraag",
      description: "",
      required: false,
      options: [],
      conditions: []
    };
    if (type === "radio" || type === "multi_select") {
      field.options = [
        { id: uid("o_"), label: "Optie 1" },
        { id: uid("o_"), label: "Optie 2" }
      ];
    }
    state.fields.push(field);
    render();
  }

  function findField(fieldID) {
    for (var i = 0; i < state.fields.length; i++) {
      if (state.fields[i].id === fieldID) {
        return state.fields[i];
      }
    }
    return null;
  }

  function previousAnswerableFields(index) {
    return state.fields.slice(0, index).filter(function (field) {
      return field.type !== "text_block";
    });
  }

  function renderFieldCard(field, index) {
    var card = el("div", { className: "space-y-4 rounded-md border border-stone-200 bg-stone-50 p-4" });

    var header = el("div", { className: "flex flex-wrap items-center justify-between gap-2" }, [
      el("span", { className: "text-sm font-medium text-neutral-900", text: (index + 1) + ". " + (TYPE_LABELS[field.type] || "Veld") })
    ]);
    var actions = el("div", { className: "flex flex-wrap items-center gap-3 text-xs" });
    actions.appendChild(el("button", {
      type: "button",
      className: "cursor-pointer text-neutral-600 hover:text-red-700 hover:underline",
      text: "Omhoog",
      disabled: index === 0,
      onClick: function () {
        var temp = state.fields[index - 1];
        state.fields[index - 1] = state.fields[index];
        state.fields[index] = temp;
        render();
      }
    }));
    actions.appendChild(el("button", {
      type: "button",
      className: "cursor-pointer text-neutral-600 hover:text-red-700 hover:underline",
      text: "Omlaag",
      disabled: index === state.fields.length - 1,
      onClick: function () {
        var temp = state.fields[index + 1];
        state.fields[index + 1] = state.fields[index];
        state.fields[index] = temp;
        render();
      }
    }));
    actions.appendChild(el("button", {
      type: "button",
      className: "cursor-pointer text-red-600 hover:text-red-700 hover:underline",
      text: "Verwijderen",
      onClick: function () {
        if (window.confirm("Weet je zeker dat je dit veld wilt verwijderen?")) {
          state.fields.splice(index, 1);
          render();
        }
      }
    }));
    header.appendChild(actions);
    card.appendChild(header);

    var grid = el("div", { className: "grid gap-4 sm:grid-cols-2" });
    var typeWrap = el("div", {}, [
      el("label", { className: "block text-sm/6 font-medium text-gray-900", text: "Type" }),
      (function () {
        var select = el("select", { className: INPUT_CLASS });
        FIELD_TYPES.forEach(function (item) {
          var option = el("option", { value: item[0], text: item[1] });
          if (field.type === item[0]) {
            option.selected = true;
          }
          select.appendChild(option);
        });
        select.addEventListener("change", function () {
          field.type = select.value;
          field.required = false;
          if (field.type === "radio" || field.type === "multi_select") {
            if (!field.options || field.options.length === 0) {
              field.options = [
                { id: uid("o_"), label: "Optie 1" },
                { id: uid("o_"), label: "Optie 2" }
              ];
            }
          } else {
            field.options = [];
          }
          field.conditions = [];
          render();
        });
        return select;
      })()
    ]);
    grid.appendChild(typeWrap);

    var labelWrap = el("div", {}, [
      el("label", { className: "block text-sm/6 font-medium text-gray-900", text: "Label" }),
      (function () {
        var input = el("input", { type: "text", maxlength: "255", value: field.label, className: INPUT_CLASS });
        input.addEventListener("input", function () {
          field.label = input.value;
          syncSchema();
        });
        return input;
      })()
    ]);
    grid.appendChild(labelWrap);
    card.appendChild(grid);

    var descriptionWrap = el("div", {}, [
      el("label", { className: "block text-sm/6 font-medium text-gray-900", text: "Uitleg (optioneel)" }),
      (function () {
        var textarea = el("textarea", { rows: "2", maxlength: "2048", className: INPUT_CLASS });
        textarea.value = field.description || "";
        textarea.addEventListener("input", function () {
          field.description = textarea.value;
          syncSchema();
        });
        return textarea;
      })()
    ]);
    card.appendChild(descriptionWrap);

    if (field.type !== "text_block") {
      var requiredLabel = el("label", { className: "inline-flex cursor-pointer items-center gap-2 text-sm text-neutral-900" });
      var requiredInput = el("input", { type: "checkbox", className: "size-4 rounded border-gray-300 text-red-600 focus:ring-red-600" });
      requiredInput.checked = !!field.required;
      requiredInput.addEventListener("change", function () {
        field.required = requiredInput.checked;
        syncSchema();
      });
      requiredLabel.appendChild(requiredInput);
      requiredLabel.appendChild(el("span", { text: "Verplicht" }));
      card.appendChild(requiredLabel);
    }

    if (field.type === "radio" || field.type === "multi_select") {
      var optionsWrap = el("div", { className: "space-y-2" });
      optionsWrap.appendChild(el("span", { className: "block text-sm/6 font-medium text-gray-900", text: "Keuzeopties" }));
      (field.options || []).forEach(function (option, optionIndex) {
        var row = el("div", { className: "flex items-center gap-2" });
        var optionInput = el("input", { type: "text", maxlength: "255", value: option.label, className: INPUT_CLASS });
        optionInput.addEventListener("input", function () {
          option.label = optionInput.value;
          syncSchema();
        });
        row.appendChild(optionInput);
        row.appendChild(el("button", {
          type: "button",
          className: "shrink-0 cursor-pointer text-xs text-red-600 hover:text-red-700 hover:underline",
          text: "Verwijderen",
          onClick: function () {
            if (field.options.length <= 1) {
              window.alert("Een keuzevraag moet minimaal één optie hebben.");
              return;
            }
            field.options.splice(optionIndex, 1);
            render();
          }
        }));
        optionsWrap.appendChild(row);
      });
      optionsWrap.appendChild(el("button", {
        type: "button",
        className: "cursor-pointer text-sm text-neutral-600 hover:text-red-700 hover:underline",
        text: "Optie toevoegen",
        onClick: function () {
          field.options = field.options || [];
          field.options.push({ id: uid("o_"), label: "Optie " + (field.options.length + 1) });
          render();
        }
      }));
      card.appendChild(optionsWrap);
    }

    var availableTargets = previousAnswerableFields(index);
    var conditionsWrap = el("div", { className: "space-y-2 border-t border-stone-200 pt-3" });
    conditionsWrap.appendChild(el("span", { className: "block text-sm/6 font-medium text-gray-900", text: "Voorwaarden (optioneel)" }));
    conditionsWrap.appendChild(el("p", { className: "text-xs text-neutral-500", text: "Toon dit veld alleen als aan alle onderstaande voorwaarden is voldaan." }));

    if (availableTargets.length === 0) {
      conditionsWrap.appendChild(el("p", { className: "text-xs text-neutral-500", text: "Voeg eerst een eerdere vraag toe om een voorwaarde in te stellen." }));
    } else {
      field.conditions = field.conditions || [];
      field.conditions.forEach(function (condition, conditionIndex) {
        var refField = findField(condition.field_id);
        if (!refField || refField.type === "text_block") {
          return;
        }
        var row = el("div", { className: "flex flex-wrap items-start gap-2" });
        var targetSelect = el("select", { className: INPUT_CLASS + " sm:w-48" });
        availableTargets.forEach(function (target) {
          var option = el("option", { value: target.id, text: target.label || "Vraag" });
          if (target.id === condition.field_id) {
            option.selected = true;
          }
          targetSelect.appendChild(option);
        });
        targetSelect.addEventListener("change", function () {
          condition.field_id = targetSelect.value;
          var newRef = findField(condition.field_id);
          condition.operator = defaultOperator(newRef ? newRef.type : "short_text");
          condition.value = defaultConditionValue(newRef, condition.operator);
          render();
        });
        row.appendChild(targetSelect);

        var operatorSelect = el("select", { className: INPUT_CLASS + " sm:w-40" });
        operatorOptions(refField.type).forEach(function (item) {
          var option = el("option", { value: item[0], text: item[1] });
          if (item[0] === condition.operator) {
            option.selected = true;
          }
          operatorSelect.appendChild(option);
        });
        operatorSelect.addEventListener("change", function () {
          condition.operator = operatorSelect.value;
          condition.value = defaultConditionValue(refField, condition.operator);
          render();
        });
        row.appendChild(operatorSelect);

        if (condition.operator !== "answered" && condition.operator !== "not_answered") {
          if (refField.type === "radio" || refField.type === "multi_select") {
            var valueSelect = el("select", { className: INPUT_CLASS + " sm:w-48" });
            (refField.options || []).forEach(function (option) {
              var optionNode = el("option", { value: option.id, text: option.label });
              if (option.id === condition.value) {
                optionNode.selected = true;
              }
              valueSelect.appendChild(optionNode);
            });
            valueSelect.addEventListener("change", function () {
              condition.value = valueSelect.value;
              syncSchema();
            });
            row.appendChild(valueSelect);
          } else {
            var valueInput = el("input", { type: "text", maxlength: "500", value: condition.value || "", className: INPUT_CLASS + " sm:w-48" });
            valueInput.addEventListener("input", function () {
              condition.value = valueInput.value;
              syncSchema();
            });
            row.appendChild(valueInput);
          }
        }

        row.appendChild(el("button", {
          type: "button",
          className: "cursor-pointer text-xs text-red-600 hover:text-red-700 hover:underline",
          text: "Verwijderen",
          onClick: function () {
            field.conditions.splice(conditionIndex, 1);
            render();
          }
        }));
        conditionsWrap.appendChild(row);
      });

      conditionsWrap.appendChild(el("button", {
        type: "button",
        className: "cursor-pointer text-sm text-neutral-600 hover:text-red-700 hover:underline",
        text: "Voorwaarde toevoegen",
        onClick: function () {
          var target = availableTargets[0];
          var operator = defaultOperator(target.type);
          field.conditions = field.conditions || [];
          field.conditions.push({
            field_id: target.id,
            operator: operator,
            value: defaultConditionValue(target, operator)
          });
          render();
        }
      }));
    }
    card.appendChild(conditionsWrap);

    return card;
  }

  function render() {
    container.replaceChildren();
    if (state.fields.length === 0) {
      container.appendChild(el("p", { className: "py-4 text-sm text-neutral-500", text: "Nog geen vragen. Voeg hieronder een tekstblok of vraag toe." }));
    } else {
      var list = el("div", { className: "space-y-4" });
      state.fields.forEach(function (field, index) {
        list.appendChild(renderFieldCard(field, index));
      });
      container.appendChild(list);
    }

    var addWrap = el("div", { className: "mt-4 flex flex-wrap gap-2 border-t border-stone-200 pt-4" });
    addWrap.appendChild(el("span", { className: "w-full text-sm font-medium text-neutral-700", text: "Veld toevoegen:" }));
    FIELD_TYPES.forEach(function (item) {
      addWrap.appendChild(el("button", {
        type: "button",
        className: "cursor-pointer rounded-md border border-stone-300 bg-white px-3 py-1.5 text-xs font-medium text-neutral-700 hover:border-red-600 hover:text-red-700",
        text: item[1],
        onClick: function () { addField(item[0]); }
      }));
    });
    container.appendChild(addWrap);
  }

  var form = document.getElementById("form-editor-form");
  if (form) {
    form.addEventListener("submit", syncSchema);
  }
  render();
})();
