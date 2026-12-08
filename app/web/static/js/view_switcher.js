(function () {
  "use strict";

  function switcherElements(switcher, selector) {
    return Array.from(switcher.querySelectorAll(selector)).filter(function (element) {
      return element.closest("[data-view-switcher]") === switcher;
    });
  }

  document.addEventListener("click", function (event) {
    const trigger = event.target.closest("[data-view-switcher-trigger]");
    if (!trigger) return;
    const switcher = trigger.closest("[data-view-switcher]");
    const group = trigger.closest('[role="tablist"]');
    if (!switcher || !group) return;

    group.querySelectorAll("[data-view-switcher-trigger]").forEach(function (button) {
      const selected = button === trigger;
      button.setAttribute("aria-selected", String(selected));
      button.tabIndex = selected ? 0 : -1;
    });

    const selectedValues = switcherElements(switcher, '[data-view-switcher-trigger][aria-selected="true"]')
      .map(function (button) { return button.dataset.viewSwitcherTrigger; });
    switcherElements(switcher, "[data-view-switcher-panel]").forEach(function (panel) {
      const values = panel.dataset.viewSwitcherPanel.split(/\s+/);
      panel.hidden = !selectedValues.every(function (value) { return values.includes(value); });
    });

    switcher.dispatchEvent(new CustomEvent("view-switcher:change", {
      bubbles: true,
      detail: { value: trigger.dataset.viewSwitcherTrigger }
    }));
  });

  document.addEventListener("keydown", function (event) {
    const trigger = event.target.closest("[data-view-switcher-trigger]");
    if (!trigger || !["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
    const group = trigger.closest('[role="tablist"]');
    if (!group) return;
    const triggers = Array.from(group.querySelectorAll("[data-view-switcher-trigger]"));
    const current = triggers.indexOf(trigger);
    let next = event.key === "Home" ? 0 : event.key === "End" ? triggers.length - 1 :
      (current + (event.key === "ArrowRight" ? 1 : -1) + triggers.length) % triggers.length;
    event.preventDefault();
    triggers[next].focus();
    triggers[next].click();
  });
})();
