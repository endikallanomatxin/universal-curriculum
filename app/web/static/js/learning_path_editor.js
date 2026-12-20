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
      syncInterval(row.querySelector(".goal-interval"));
      row.querySelector("textarea").focus();
      showPreview(form);
    }
    if (event.target.closest("[data-remove-goal]")) {
      event.target.closest("fieldset").remove();
      form.querySelector("[data-add-goal]").focus();
      form.dispatchEvent(new CustomEvent("unit-picker:change", { bubbles: true }));
    }
  });

  // The server resolves persisted targets independently. Reuse similarity
  // scores while weights change and request only new descriptions.
  const previews = new WeakMap();

  function renderWeights(list, targets, names) {
    const rows = document.createDocumentFragment();
    const sorted = [...targets].sort((a, b) => b[1].weight - a[1].weight || Number(a[0]) - Number(b[0]));
    for (const [id, { weight, source }] of sorted) {
      const row = document.createElement("li");
      const title = document.createElement("span");
      title.textContent = names.get(id) || "#" + id;
      if (source) {
        const origin = document.createElement("small");
        origin.textContent = source;
        title.append(origin);
      }
      const bar = document.createElement("span");
      bar.className = "target-weights__bar";
      bar.style.setProperty("--weight", String(weight));
      const value = document.createElement("strong");
      value.textContent = Number(weight.toPrecision(4));
      row.append(title, bar, value);
      rows.append(row);
    }
    list.replaceChildren(rows);
  }

  function showPreview(form) {
    const state = previews.get(form);
    if (!state) return;
    const { output, scores, names } = state;
    const targets = new Map();
    for (const input of form.querySelectorAll('[name^="weight_"]')) {
      if (input.validity.valid && input.valueAsNumber > 0) {
        targets.set(input.name.slice(7), { weight: input.valueAsNumber, source: "Manual" });
      }
    }
    let pending = false;
    let unavailable = false;
    for (const row of form.querySelectorAll(".semantic-goal")) {
      const text = row.querySelector("textarea").value.trim();
      const threshold = row.querySelector("[name=threshold]").valueAsNumber;
      const saturation = row.querySelector("[name=saturation]").valueAsNumber;
      const goalWeight = row.querySelector("[name=gain]").valueAsNumber;
      const matches = new Map();
      let status = "";
      if (!text) {
        status = "Enter a description to find units.";
      } else if (row.querySelector(":invalid")) {
        status = "Check the goal settings.";
      } else if (!scores.has(text)) {
        if (output.dataset.embeddingsEnabled !== "true" || state.failed.has(text)) {
          status = "Matches unavailable. Try editing the description again.";
          unavailable = true;
        } else {
          status = "Finding matching units…";
          pending = true;
        }
      } else {
        for (const [id, similarity] of Object.entries(scores.get(text))) {
          if (similarity <= threshold || goalWeight === 0) continue;
          const weight = goalWeight * Math.min(1, (similarity - threshold) / (saturation - threshold));
          matches.set(id, { weight });
          const previous = targets.get(id);
          const source = previous && previous.source !== "Semantic" ? "Manual + semantic" : "Semantic";
          targets.set(id, { weight: Math.max(previous?.weight || 0, weight), source });
        }
        if (!matches.size) status = goalWeight === 0 ? "Weight is zero." : "No matches. Try lowering the threshold.";
      }
      row.querySelector("[data-match-count]").textContent = "(" + matches.size + ")";
      row.querySelector("[data-match-status]").textContent = status;
      renderWeights(row.querySelector(".target-weights"), matches, names);
    }
    output.querySelector("[data-target-count]").textContent = String(targets.size);
    output.querySelector("[data-target-status]").textContent = unavailable ? "Some semantic matches are unavailable."
      : pending ? "Finding matching units…" : targets.size ? "Each unit keeps its highest weight."
      : "No target units yet.";
    renderWeights(output.querySelector(".target-weights"), targets, names);
  }

  function updateDescriptions(form, delay) {
    const state = previews.get(form);
    if (!state) return;
    const texts = new Set(Array.from(form.querySelectorAll("[name=description]"), el => el.value.trim()).filter(Boolean));
    for (const [text, request] of state.requests) {
      if (texts.has(text)) continue;
      clearTimeout(request.timer);
      request.controller.abort();
      state.requests.delete(text);
    }
    for (const text of state.scores.keys()) {
      if (!texts.has(text)) state.scores.delete(text);
    }
    for (const text of texts) {
      if (state.output.dataset.embeddingsEnabled !== "true" || state.scores.has(text) || state.requests.has(text)) continue;
      state.failed.delete(text);
      const controller = new AbortController();
      const timer = setTimeout(async () => {
        const body = new URLSearchParams({ description: text, csrf_token: form.elements.csrf_token.value });
        try {
          const response = await fetch("/learn/goals/preview", { method: "POST", body, signal: controller.signal });
          if (!response.ok) throw new Error();
          const scores = await response.json();
          if (!controller.signal.aborted) state.scores.set(text, scores);
        } catch {
          if (!controller.signal.aborted) state.failed.add(text);
        } finally {
          if (!controller.signal.aborted) {
            state.requests.delete(text);
            showPreview(form);
          }
        }
      }, delay);
      state.requests.set(text, { controller, timer });
    }
    showPreview(form);
  }

  document.addEventListener("unit-picker:ready", event => {
    const form = event.target;
    if (!form.matches("[data-learning-path-form]")) return;
    const output = form.querySelector("[data-goal-preview]");
    const scores = JSON.parse(output.querySelector("[data-goal-scores]").textContent);
    previews.set(form, {
      output, scores: new Map(Object.entries(scores || {})), requests: new Map(), failed: new Set(),
      names: new Map(Array.from(form.querySelectorAll("[data-unit-id]"), el => [el.dataset.unitId, el.dataset.unitName]))
    });
    form.querySelectorAll(".goal-interval").forEach(interval => syncInterval(interval));
    updateDescriptions(form, 0);
  });

  function syncInterval(interval) {
    const low = interval.querySelector("[name=threshold]");
    const high = interval.querySelector("[name=saturation]");
    const invalid = low.valueAsNumber >= high.valueAsNumber;
    high.setCustomValidity(invalid ? "Saturation must be greater than threshold." : "");
    const hint = interval.querySelector("p");
    if (invalid) {
      hint.dataset.original ??= hint.textContent;
      hint.textContent = high.validationMessage;
    } else if (hint.dataset.original) {
      hint.textContent = hint.dataset.original;
    }
    for (const field of [low, high]) {
      const slider = interval.querySelector("[data-goal-slider=" + field.name + "]");
      if (field.value) slider.value = field.value;
      interval.style.setProperty("--" + field.name, slider.value);
    }
  }

  function adjustInterval(interval, slider) {
    const lower = slider.dataset.goalSlider === "threshold";
    const other = interval.querySelector(lower ? "[name=saturation]" : "[name=threshold]");
    const limit = other.valueAsNumber;
    if (Number.isFinite(limit)) {
      if (lower && slider.valueAsNumber >= limit) slider.value = (Math.ceil(limit * 1000) - 1) / 1000;
      if (!lower && slider.valueAsNumber <= limit) slider.value = (Math.floor(limit * 1000) + 1) / 1000;
    }
    const field = interval.querySelector("[name=" + slider.dataset.goalSlider + "]");
    field.value = slider.value;
    field.dispatchEvent(new Event("input", { bubbles: true }));
  }

  document.addEventListener("input", function (event) {
    const form = event.target.closest("[data-learning-path-form]");
    if (!form) return;
    const interval = event.target.closest(".goal-interval");
    if (interval) {
      if (event.target.type === "range") return adjustInterval(interval, event.target);
      syncInterval(interval);
      showPreview(form);
      return;
    }
    const control = event.target.closest(".goal-control");
    if (control) {
      const slider = control.querySelector("[data-goal-slider]");
      if (event.target === slider) {
        const number = control.querySelector('input[type="number"]');
        number.value = slider.value;
        number.dispatchEvent(new Event("input", { bubbles: true }));
        return;
      }
      if (event.target.validity.valid) slider.value = event.target.value;
    }
    if (event.target.name === "description") updateDescriptions(form, 500);
    else if (control) showPreview(form);
  });
  document.addEventListener("unit-picker:change", event => {
    if (event.target.matches("[data-learning-path-form]")) updateDescriptions(event.target, 0);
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
    const form = event.detail.elt;
    if (form === dirtyForm) clearDirty();
    const state = previews.get(form);
    if (!state) return;
    for (const request of state.requests.values()) {
      clearTimeout(request.timer);
      request.controller.abort();
    }
    previews.delete(form);
  });
})();
