(function () {
  "use strict";

  function normalized(value) {
    return value.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLocaleLowerCase();
  }

  async function publishedMatches(query, signal) {
    const params = new URLSearchParams({ query, limit: "100" });
    const response = await fetch("/api/units?" + params, { signal, credentials: "omit" });
    if (!response.ok) throw new Error("Search unavailable");
    return response.json();
  }

  document.addEventListener("click", async function (event) {
    const button = event.target.closest("[data-related-units]");
    if (!button) return;
    const field = button.form.elements.namedItem("name");
    const query = field.value.trim();
    if (!query) return field.focus();
    const results = button.form.querySelector("[data-related-results]");
    results.textContent = "Searching…";
    button.disabled = true;
    try {
      const { units } = await publishedMatches(query);
      results.textContent = units.length ? "Review possible duplicates or prerequisites" : "No published matches.";
      for (const unit of units.slice(0, 8)) {
        const link = document.createElement("a");
        link.href = "/learn?path=all&unit=" + unit.id + "&content=" + unit.id;
        link.target = "_blank";
        link.rel = "noopener";
        link.textContent = unit.name + " ↗";
        results.append(document.createElement("br"), link);
      }
    } catch {
      results.textContent = "Search unavailable. Try again.";
    } finally {
      button.disabled = false;
      if (field.value.trim() !== query) results.replaceChildren();
    }
  });

  function initializeSearch(input, results, available = () => true) {
    let options;
    let matches = [];
    let active = -1;
    const hybrid = input.hasAttribute("data-hybrid-search");
    const hits = new Map();
    let message = "";
    let timer, pending;
    input.setAttribute("role", "combobox");
    input.setAttribute("aria-autocomplete", "list");
    results.setAttribute("role", "listbox");
    results.tabIndex = -1;
    results.setAttribute("aria-label", input.getAttribute("aria-label") || input.labels[0]?.textContent || "Units");

    function highlight(index) {
      if (active >= 0) matches[active].setAttribute("aria-selected", "false");
      active = index;
      if (active < 0) {
        input.removeAttribute("aria-activedescendant");
        return;
      }
      const option = matches[active];
      option.setAttribute("aria-selected", "true");
      input.setAttribute("aria-activedescendant", option.id);
      option.scrollIntoView({ block: "nearest", inline: "nearest" });
    }

    function close() {
      highlight(-1);
      matches = [];
      results.hidden = true;
      input.setAttribute("aria-expanded", "false");
    }

    function filter() {
      const query = normalized(input.value.trim());
      if (!query) {
        hits.clear();
        message = "";
      }
      const selected = matches[active];
      highlight(-1);
      matches = [];
      if (!options) {
        options = Array.from(results.querySelectorAll("[data-unit-name]"), function (option, index) {
          option.id = results.id + "-option-" + index;
          option.tabIndex = -1;
          option.setAttribute("role", "option");
          option.setAttribute("aria-selected", "false");
          return { option: option, name: normalized(option.dataset.unitName) };
        });
      }
      const empty = results.querySelector("[data-unit-picker-empty], [data-graph-search-empty]");
      const order = new Map();
      for (const { option, name } of options) {
        const hit = hits.get(option.dataset.unitId);
        const title = name.includes(query);
        const hidden = !available(option) || (!title && !hit);
        if (option.hidden !== hidden) option.hidden = hidden;
        if (hidden) continue;
        matches.push(option);
        if (!hybrid) continue;

        // Local title matches stay ahead of remote results even when accents differ.
        let group = 0;
        if (query && name !== query) {
          if (name.startsWith(query)) group = 1;
          else if (title) group = 2;
          else group = hit.match === "content" ? 3 : 4;
        }
        order.set(option, { group, rank: hit?.rank ?? Infinity });
      }
      if (hybrid) {
        matches.sort((a, b) => order.get(a).group - order.get(b).group || order.get(a).rank - order.get(b).rank);
        results.querySelectorAll(".search-control__reason").forEach(header => header.remove());
        const labels = { 3: "In content", 4: "Related by meaning" };
        let previous;
        for (const option of matches) {
          const label = labels[order.get(option).group];
          if (label && label !== previous) {
            const header = document.createElement("div");
            header.className = "search-control__reason";
            header.setAttribute("aria-hidden", "true");
            header.textContent = label;
            results.append(header);
          }
          if (label) option.setAttribute("aria-label", option.dataset.unitName + ", " + label);
          else option.removeAttribute("aria-label");
          results.append(option);
          previous = label;
        }
        if (empty) {
          empty.setAttribute("role", "status");
          empty.textContent = message || "No matching units.";
        }
      }
      if (empty) empty.hidden = matches.length > 0 && !message;
      results.hidden = false;
      input.setAttribute("aria-expanded", "true");
      if (selected && matches.includes(selected)) highlight(matches.indexOf(selected));
      else results.scrollTop = 0;
    }

    input.addEventListener("focus", filter);
    input.addEventListener("input", function () {
      highlight(-1);
      hits.clear();
      clearTimeout(timer);
      pending?.abort();
      const query = input.value.trim();
      const length = Array.from(query).length;
      const search = hybrid && length >= 3 && length <= 200;
      message = search ? "Searching content and related units…" : "";
      filter();
      if (!search) return;
      pending = new AbortController();
      const signal = pending.signal;
      timer = setTimeout(async () => {
        if (!input.isConnected || input.value.trim() !== query) return;
        try {
          const result = await publishedMatches(query, signal);
          if (signal.aborted || input.value.trim() !== query) return;
          result.units.forEach((unit, rank) => hits.set(String(unit.id), { rank, match: unit.match }));
          message = result.semantic_search ? "" : "Text search only. Semantic search is unavailable.";
        } catch {
          if (signal.aborted || input.value.trim() !== query) return;
          message = "Search unavailable. Matching titles only.";
        }
        if (!results.hidden) filter();
      }, 400);
    });
    input.addEventListener("click", function () {
      if (results.hidden) filter();
    });
    input.addEventListener("blur", close);
    input.addEventListener("keydown", function (event) {
      // Hide the scrollable list before the browser chooses the next tab stop.
      if (event.key === "Tab") return close();
      if (event.isComposing || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return;
      switch (event.key) {
        case "ArrowDown":
          event.preventDefault();
          if (results.hidden) filter();
          if (active + 1 < matches.length) highlight(active + 1);
          break;
        case "ArrowUp":
          event.preventDefault();
          if (active >= 0) highlight(active - 1);
          break;
        case "Escape":
          event.preventDefault();
          close();
          break;
        case "Enter":
          event.preventDefault();
          if (active >= 0 && !event.repeat) matches[active].click();
          break;
      }
    });

    // Keep focus on the input until the link or button receives its click.
    results.addEventListener("mousedown", function (event) {
      if (event.button === 0 && event.target.closest("[role=option]")) event.preventDefault();
    });
    results.addEventListener("click", function (event) {
      if (event.target.closest("[role=option]")) close();
    });
    results.addEventListener("htmx:afterSwap", function () {
      options = null;
      if (!results.hidden) filter();
    });
    return { close: close };
  }

  function initializeGraphSearch(search) {
    if (search.graphSearchInitialized) return;
    search.graphSearchInitialized = true;
    initializeSearch(search.querySelector("[data-graph-search-input]"),
      search.querySelector("[data-graph-search-results]"));
  }

  function initializeUnitPicker(picker) {
    if (picker.unitPickerInitialized) return;
    picker.unitPickerInitialized = true;
    const input = picker.querySelector("[data-unit-picker-input]");
    const results = picker.querySelector("[data-unit-picker-results]");
    const current = picker.querySelector("[data-unit-picker-current]");
    const count = picker.querySelector("[data-unit-picker-count]");
    const unitIcon = picker.querySelector("[data-unit-picker-icon]");
    const trigger = picker.querySelector("[data-inline-editor-trigger]");
    let selectedIDs = new Set();
    let selectedNames = new Map();
    const weights = new Map((picker.dataset.unitPickerWeights || "").split(",").map(pair => pair.split(":")));
    let excludedIDs = new Set();
    if (!input || !results || !current) return;

    const search = initializeSearch(input, results, function (option) {
      return option.dataset.unitRetired !== "true" &&
        !selectedIDs.has(option.dataset.unitId) && !excludedIDs.has(option.dataset.unitId);
    });

    function finishSelection() {
      input.value = "";
      if (trigger) {
        if (trigger.getAttribute("aria-expanded") === "true") trigger.click();
        trigger.focus({ preventScroll: true });
      } else {
        input.focus();
      }
    }

    if (trigger) {
      input.addEventListener("keydown", event => {
        if (event.key === "Escape" && !event.isComposing) finishSelection();
      });
      trigger.addEventListener("click", () => {
        if (trigger.getAttribute("aria-expanded") === "false") input.value = "";
      });
    }

    function renderSelection() {
      current.replaceChildren();
      selectedIDs.forEach(function (id) {
        const row = document.createElement("div");
        const title = document.createElement("strong");
        const remove = document.createElement("button");
        row.className = "selection-list__row";
        title.textContent = selectedNames.get(id) || "Selected unit";
        remove.type = "button";
        if (current.dataset.unitPickerRemoveStyle === "icon") {
          remove.className = "icon-button";
          remove.title = "Remove " + title.textContent;
          remove.setAttribute("aria-label", remove.title);
          const icon = document.createElement("span");
          icon.className = "material-symbols-rounded";
          icon.setAttribute("aria-hidden", "true");
          icon.textContent = "close";
          remove.append(icon);
        } else {
          remove.className = "secondary-button";
          remove.textContent = "Remove";
        }
        remove.addEventListener("click", function () {
          if (selectedIDs.size === 1 && picker.dataset.unitPickerRequiredMessage) {
            input.setCustomValidity(picker.dataset.unitPickerRequiredMessage);
            input.reportValidity();
            input.setCustomValidity("");
            return;
          }
          const event = new CustomEvent("unit-picker:remove", {
            bubbles: true,
            cancelable: true,
            detail: { id: id, name: selectedNames.get(id) || "" }
          });
          if (!picker.dispatchEvent(event)) return;
          selectedIDs.delete(id);
          selectedNames.delete(id);
          renderSelection();
          finishSelection();
          notifyChange();
        });
        if (unitIcon) row.append(unitIcon.content.cloneNode(true));
        row.append(title);
        if (picker.hasAttribute("data-unit-picker-weights")) {
          const control = picker.querySelector("[data-weight-control]").content.firstElementChild.cloneNode(true);
          const weight = control.querySelector('input[type="number"]');
          const slider = control.querySelector("[data-goal-slider]");
          weight.name = "weight_" + id;
          slider.setAttribute("aria-label", "Adjust weight for " + title.textContent);
          weight.setAttribute("aria-label", "Weight for " + title.textContent);
          slider.value = weight.value = weights.get(id) ?? "1";
          weight.addEventListener("input", () => weights.set(id, weight.value));
          row.append(control);
        }
        row.append(remove);
        if (picker.dataset.unitPickerInputName) {
          const hiddenInput = document.createElement("input");
          hiddenInput.type = "hidden";
          hiddenInput.name = picker.dataset.unitPickerInputName;
          hiddenInput.value = id;
          row.append(hiddenInput);
        }
        current.append(row);
      });
      if (!current.children.length) {
        const message = document.createElement("p");
        message.className = "empty-message";
        message.textContent = picker.dataset.unitPickerEmptySelection || "No units selected.";
        current.append(message);
      }
      if (count) count.textContent = selectedIDs.size + " selected";
    }

    function notifyChange() {
      picker.dispatchEvent(new CustomEvent("unit-picker:change", { bubbles: true }));
    }

    function configure(configuration) {
      selectedIDs = new Set(configuration.selectedIDs || []);
      selectedNames = new Map();
      excludedIDs = new Set(configuration.excludedIDs || []);
      results.querySelectorAll("[data-unit-picker-option]").forEach(function (option) {
        if (selectedIDs.has(option.dataset.unitId)) selectedNames.set(option.dataset.unitId, option.dataset.unitName);
      });
      input.value = "";
      search.close();
      renderSelection();
    }

    results.addEventListener("click", function (clickEvent) {
      const option = clickEvent.target.closest("[data-unit-picker-option]");
      if (!option || !results.contains(option)) return;
      const event = new CustomEvent("unit-picker:add", {
        bubbles: true,
        cancelable: true,
        detail: { id: option.dataset.unitId, name: option.dataset.unitName }
      });
      if (!picker.dispatchEvent(event)) return;
      selectedIDs.add(option.dataset.unitId);
      selectedNames.set(option.dataset.unitId, option.dataset.unitName);
      renderSelection();
      finishSelection();
      notifyChange();
    });
    const form = picker.closest("form");
    if (form && picker.dataset.unitPickerRequiredMessage) {
      form.addEventListener("submit", function (event) {
        if (selectedIDs.size) return;
        event.preventDefault();
        input.setCustomValidity(picker.dataset.unitPickerRequiredMessage);
        input.reportValidity();
        input.setCustomValidity("");
      });
    }
    picker.unitPicker = { configure: configure };
    configure({
      selectedIDs: (picker.dataset.unitPickerSelectedIds || "").split(",").filter(Boolean),
      excludedIDs: []
    });
    picker.dispatchEvent(new CustomEvent("unit-picker:ready", { bubbles: true }));
  }

  function initializeAll(root) {
    if (root.matches && root.matches("[data-graph-search]")) initializeGraphSearch(root);
    root.querySelectorAll("[data-graph-search]").forEach(initializeGraphSearch);
    if (root.matches && root.matches("[data-unit-picker]")) initializeUnitPicker(root);
    root.querySelectorAll("[data-unit-picker]").forEach(initializeUnitPicker);
  }

  document.addEventListener("DOMContentLoaded", function () { initializeAll(document); });
  document.addEventListener("htmx:load", function (event) { initializeAll(event.detail.elt || document); });
})();
