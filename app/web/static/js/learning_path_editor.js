(function () {
  "use strict";

  let dirtyForm;
  let editCount = 0;
  const saves = new WeakMap();
  const discardPrompt = "Leave this editor? You have unsaved learning path changes.";

  function warnBeforeUnload(event) {
    event.preventDefault();
    event.returnValue = true;
  }

  function clearDirty() {
    dirtyForm = undefined;
    window.removeEventListener("beforeunload", warnBeforeUnload);
  }

  function markDirty(event) {
    const form = event.target.closest("[data-learning-path-form]");
    if (!form || (event.type === "input" && !event.target.name)) return;
    dirtyForm = form;
    editCount += 1;
    window.addEventListener("beforeunload", warnBeforeUnload);
  }

  document.addEventListener("input", markDirty, true);
  document.addEventListener("unit-picker:change", markDirty, true);

  document.addEventListener("click", function (event) {
    const form = event.target.closest("[data-learning-path-form]");
    if (!form) return;
    if (event.target.closest("[data-add-goal]")) {
      const row = form.querySelector("[data-goal-template]").content.firstElementChild.cloneNode(true);
      form.querySelector("[data-goals]").append(row);
      row.querySelector("textarea").focus();
    }
    if (event.target.closest("[data-remove-goal]")) {
      event.target.closest("fieldset").remove();
      form.querySelector("[data-add-goal]").focus();
      form.dispatchEvent(new CustomEvent("unit-picker:change", { bubbles: true }));
    }
  });

  // Preview only. The server independently resolves all persisted targets.
  const previews = new WeakMap();

  function showPreview(form) {
    const output = form.querySelector("[data-goal-preview]");
    const scores = previews.get(form);
    if (!scores || !output) return;
    const weights = new Map();
    for (const input of form.querySelectorAll('[name^="weight_"]')) {
      if (input.valueAsNumber > 0) weights.set(input.name.slice(7), input.valueAsNumber);
    }
    for (const row of form.querySelectorAll(".semantic-goal")) {
      const matches = scores.get(row.querySelector("textarea").value.trim());
      if (!matches) {
        output.textContent = "Preview again after changing a description.";
        return;
      }
      const threshold = row.querySelector("[name=threshold]").valueAsNumber;
      const gain = row.querySelector("[name=gain]").valueAsNumber;
      for (const [id, similarity] of Object.entries(matches)) {
        const weight = gain * ((similarity - threshold) / (1 - threshold));
        if (weight > (weights.get(id) || 0)) weights.set(id, weight);
      }
    }
    const names = new Map(Array.from(form.querySelectorAll("[data-unit-id]"), el => [el.dataset.unitId, el.dataset.unitName]));
    output.textContent = weights.size + " matching targets";
    const list = document.createElement("ol");
    for (const [id, weight] of [...weights].sort((a, b) => b[1] - a[1])) {
      const item = document.createElement("li");
      item.textContent = (names.get(id) || "#" + id) + " · " + Number(weight.toPrecision(4));
      list.append(item);
    }
    output.append(list);
  }

  document.addEventListener("input", function (event) {
    const form = event.target.closest("[data-learning-path-form]");
    if (!form) return;
    if (event.target.matches("[data-threshold-slider]")) {
      const number = event.target.closest("fieldset").querySelector("[name=threshold]");
      number.value = event.target.value;
      number.dispatchEvent(new Event("input", { bubbles: true }));
      return;
    }
    if (event.target.name === "threshold") {
      event.target.closest("fieldset").querySelector("[data-threshold-slider]").value = event.target.value;
    }
    if (event.target.name) showPreview(form);
  });
  document.addEventListener("unit-picker:change", event => {
    if (event.target.matches("[data-learning-path-form]")) showPreview(event.target);
  });

  document.addEventListener("click", async function (event) {
    const button = event.target.closest("[data-preview-goals]");
    if (!button) return;
    const form = button.form;
    const output = form.querySelector("[data-goal-preview]");
    const scores = new Map();
    previews.delete(form);
    button.disabled = true;
    output.textContent = "Finding matching units…";
    try {
      for (const field of form.querySelectorAll("[name=description]")) {
        if (!field.reportValidity()) { output.textContent = ""; return; }
        const description = field.value.trim();
        const body = new URLSearchParams({ description, csrf_token: form.elements.csrf_token.value });
        const response = await fetch("/learn/goals/preview", { method: "POST", body });
        if (!response.ok) throw new Error();
        scores.set(description, await response.json());
      }
      previews.set(form, scores);
      showPreview(form);
    } catch {
      output.textContent = "Unable to preview matches. Try again.";
    } finally {
      button.disabled = false;
    }
  });

  // The close control starts a panel animation before it sends its request.
  document.addEventListener("click", function (event) {
    const close = event.target.closest('[data-panel-navigation="close"]');
    const panel = dirtyForm && dirtyForm.closest("#learning-path-editor-panel");
    if (close && panel && panel.contains(close) && !window.confirm(discardPrompt)) {
      event.preventDefault();
      event.stopImmediatePropagation();
    }
  }, true);

  document.addEventListener("htmx:beforeRequest", function (event) {
    const { elt, target, xhr } = event.detail;
    if (elt.matches("[data-learning-path-form]")) {
      if (document.querySelector("#learning-path-save-status[data-learning-path-conflict]")) {
        event.preventDefault();
      } else {
        saves.set(xhr, { form: elt, editCount: editCount });
      }
      return;
    }
    if (dirtyForm && target?.contains(dirtyForm) && elt.getAttribute("hx-trigger") !== "panel-close" &&
        !window.confirm(discardPrompt)) {
      event.preventDefault();
      event.stopImmediatePropagation();
    }
  }, true);

  document.addEventListener("htmx:afterSwap", function (event) {
    if (event.target.id !== "learning-path-save-status" || !event.target.hasAttribute("data-save-confirmed")) return;
    const save = saves.get(event.detail.xhr);
    if (save && save.form === dirtyForm && save.editCount === editCount) clearDirty();
  });

  document.addEventListener("htmx:beforeCleanupElement", function (event) {
    if (event.detail.elt === dirtyForm) clearDirty();
  });
})();
