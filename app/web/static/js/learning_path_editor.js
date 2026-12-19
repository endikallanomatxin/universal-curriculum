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
