(function () {
  "use strict";

  function modesFor(panel, breadcrumbWidth) {
    const modes = (panel.dataset.panelModes || "").trim().split(/\s+/).map(function (entry) {
      const parts = entry.split(":");
      return { name: parts[0], width: parts[0] === "breadcrumb" ? breadcrumbWidth : Number(parts[1]) };
    }).filter(function (mode) {
      return mode.name && Number.isFinite(mode.width) && mode.width >= 0;
    });
    const childrenRequiredWidth = Number(panel.dataset.panelChildrenRequiredWidth);
    if (Number.isFinite(childrenRequiredWidth) && !modes.some(function (mode) {
      return mode.width === childrenRequiredWidth;
    })) {
      modes.push({ name: "children-required", width: childrenRequiredWidth });
    }
    const childrenDesiredWidth = Number(panel.dataset.panelChildrenDesiredWidth);
    if (Number.isFinite(childrenDesiredWidth) && !modes.some(function (mode) {
      return mode.width === childrenDesiredWidth;
    })) {
      modes.push({ name: "children-desired", width: childrenDesiredWidth });
    }
    return modes.sort(function (a, b) {
      return a.width - b.width;
    });
  }

  function ownRequiredWidth(definition) {
    const requiredMode = definition.panel.dataset.panelRequiredMode;
    const mode = definition.modes.find(function (candidate) {
      return candidate.name === requiredMode;
    });
    const childrenRequiredWidth = Number(definition.panel.dataset.panelChildrenRequiredWidth);
    return Math.max(
      mode ? mode.width : definition.modes[0].width,
      Number.isFinite(childrenRequiredWidth) ? childrenRequiredWidth : 0
    );
  }

  function ownDesiredWidth(definition) {
    const ownMaximum = definition.modes[definition.modes.length - 1].width;
    const childrenDesiredWidth = Number(definition.panel.dataset.panelChildrenDesiredWidth);
    return Math.max(
      ownMaximum,
      Number.isFinite(childrenDesiredWidth) ? childrenDesiredWidth : 0
    );
  }

  function visiblePanels(group) {
    return Array.from(group.children).filter(function (child) {
      return child.matches("[data-layout-panel]") &&
        !child.hidden &&
        (!child.classList.contains("is-closing") || child.panelPreserveLayoutWhileClosing);
    });
  }

  function allocationOrder(definitions) {
    return definitions.map(function (_, index) {
      return index;
    }).reverse();
  }

  function isStructuralPaneMode(mode) {
    return mode === "compact" || mode === "mobile" ||
      mode === "breadcrumb" || mode === "collapsed";
  }

  function reservePanePadding(definition) {
    if (!definition.panel.matches(".ui-pane")) return;
    definition.modes.forEach(function (mode) {
      if (!isStructuralPaneMode(mode.name)) mode.width += 4;
    });
  }

  function usesSharedPanePadding(definition, selection) {
    const mode = definition.modes[selection].name;
    return definition.panel.matches(".ui-pane") &&
      !isStructuralPaneMode(mode);
  }

  function selectModeAtWidth(definition, width) {
    let selection = 0;
    definition.modes.forEach(function (mode, index) {
      if (mode.width <= width) selection = index;
    });
    return selection;
  }

  function roundedWidth(width) {
    return Math.round(width * 1000) / 1000;
  }

  function transitionToken(value) {
    return String(value || "").toLowerCase().replace(/[^a-z0-9_-]+/g, "-").replace(/^-+|-+$/g, "");
  }

  function contentTransitionState(mode) {
    return mode === "breadcrumb" || mode === "collapsed" ? mode : "content";
  }

  function setPanelContentTransition(panel, mode) {
    const inner = Array.from(panel.children).find(function (child) {
      return child.matches(".ui-pane__inner");
    });
    if (!inner) return;
    if (panel.panelContentTransitionSuppressed) {
      inner.style.removeProperty("view-transition-name");
      return;
    }
    const key = transitionToken(
      panel.dataset.panelTransitionKey || panel.id || panel.getAttribute("aria-labelledby")
    );
    if (!key) {
      inner.style.removeProperty("view-transition-name");
      return;
    }
    inner.style.viewTransitionName = "pane-content-" + key + "-" + contentTransitionState(mode);
  }

  function setPanelSurfaceTransition(panel) {
    if (!panel.parentElement || !panel.parentElement.matches(".pane-stack")) return;
    const key = transitionToken(
      panel.dataset.panelTransitionKey || panel.id || panel.getAttribute("aria-labelledby")
    );
    if (!key) return;
    panel.style.viewTransitionName = "pane-surface-" + key;
    panel.style.viewTransitionClass = "panel-surface";
  }

  function setPanelGeometry(panel, width, mode) {
    const widthValue = roundedWidth(width) + "rem";
    let changed = false;
    if (panel.style.getPropertyValue("--panel-width") !== widthValue) {
      panel.style.setProperty("--panel-width", widthValue);
      changed = true;
    }
    if (panel.dataset.panelMode !== mode) {
      panel.dataset.panelMode = mode;
      changed = true;
    }
    setPanelSurfaceTransition(panel);
    setPanelContentTransition(panel, mode);
    return changed;
  }

  function setGroupValue(group, name, value) {
    const stringValue = String(roundedWidth(value));
    if (group.dataset[name] === stringValue) return false;
    group.dataset[name] = stringValue;
    return true;
  }

  function setGroupPanePadding(group, padding) {
    const property = "--pane-padding-inline";
    const value = roundedWidth(padding) + "rem";
    if (group.style.getPropertyValue(property) === value) return false;
    group.style.setProperty(property, value);
    return true;
  }

  function layoutMobileGroup(group, definitions, available) {
    const activeIndex = definitions.length - 1;
    let changed = false;
    definitions.forEach(function (definition, index) {
      const width = index === activeIndex ? available : 0;
      const selection = selectModeAtWidth(definition, width);
      changed = setPanelGeometry(
        definition.panel,
        width,
        definition.modes[selection].name
      ) || changed;
    });
    const activeDefinition = definitions[activeIndex];
    changed = setGroupValue(
      group,
      "panelChildrenRequiredWidth",
      ownRequiredWidth(activeDefinition)
    ) || changed;
    changed = setGroupValue(
      group,
      "panelChildrenDesiredWidth",
      ownDesiredWidth(activeDefinition)
    ) || changed;
    if (changed) group.dispatchEvent(new CustomEvent("panel-layout", { bubbles: true }));
  }

  function layoutGroup(group, mobile, breadcrumbWidth) {
    const panels = visiblePanels(group);
    if (!panels.length) return;

    const rootFontSize = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
    const available = group.clientWidth / rootFontSize;
    const definitions = panels.map(function (panel) {
      return { panel: panel, modes: modesFor(panel, breadcrumbWidth) };
    }).filter(function (definition) {
      return definition.modes.length > 0;
    });
    if (!definitions.length) return;
    if (mobile) {
      layoutMobileGroup(group, definitions, available);
      return;
    }
    definitions.forEach(reservePanePadding);
    definitions.forEach(function (definition, index) {
      // Only the active pane may use the narrow mobile fallback. Keep
      // earlier panes as breadcrumbs until their content fits comfortably.
      if (index < definitions.length - 1 && definition.modes.some(mode => mode.name === "breadcrumb")) {
        definition.modes = definition.modes.filter(mode => mode.name !== "mobile");
        definition.secondary = true;
      }
      const visibleModes = definition.modes.filter(function (mode) { return mode.width > 0; });
      if (visibleModes.length) definition.modes = visibleModes;
    });

    const selections = definitions.map(function () { return 0; });
    const allocation = allocationOrder(definitions);
    let used = definitions.reduce(function (total, definition) {
      return total + definition.modes[0].width;
    }, 0);

    let requiredSpaceExhausted = false;
    for (let allocationIndex = 0; allocationIndex < allocation.length; allocationIndex += 1) {
      if (requiredSpaceExhausted) break;
      const index = allocation[allocationIndex];
      const definition = definitions[index];
      if (definition.secondary) continue;
      const requiredWidth = ownRequiredWidth(definition);
      for (let modeIndex = 1; modeIndex < definition.modes.length; modeIndex += 1) {
        const mode = definition.modes[modeIndex];
        if (mode.width > requiredWidth) break;
        const increase = mode.width - definition.modes[selections[index]].width;
        if (used + increase > available) {
          requiredSpaceExhausted = true;
          break;
        }
        selections[index] = modeIndex;
        used += increase;
      }
    }

    let higherPriorityPanelWantsSpace = false;
    for (let allocationIndex = 0; allocationIndex < allocation.length; allocationIndex += 1) {
      if (requiredSpaceExhausted || higherPriorityPanelWantsSpace) break;
      const index = allocation[allocationIndex];
      const definition = definitions[index];
      // Give each context pane room for content before widening any of them.
      const desiredWidth = definition.secondary ? definition.modes[1].width : ownDesiredWidth(definition);
      for (let modeIndex = selections[index] + 1; modeIndex < definition.modes.length; modeIndex += 1) {
        if (definition.modes[modeIndex].width > desiredWidth) break;
        const increase = definition.modes[modeIndex].width - definition.modes[selections[index]].width;
        if (used + increase > available) {
          for (let donorIndex = 0; donorIndex < index && used + increase > available; donorIndex += 1) {
            const donor = definitions[donorIndex];
            while (selections[donorIndex] > 0 && used + increase > available) {
              const lowerMode = donor.modes[selections[donorIndex] - 1];
              if (lowerMode.width === 0) break;
              const reduction = donor.modes[selections[donorIndex]].width - lowerMode.width;
              selections[donorIndex] -= 1;
              used -= reduction;
            }
          }
          if (used + increase > available) {
            higherPriorityPanelWantsSpace = true;
            break;
          }
        }
        selections[index] = modeIndex;
        used += increase;
      }
    }

    let spare = Math.max(0, available - used);
    const contentPanelCount = definitions.filter(function (definition, index) {
      return usesSharedPanePadding(definition, selections[index]);
    }).length;
    const minimumPadding = 2;
    const maximumPadding = 6;
    const underPressure = requiredSpaceExhausted || higherPriorityPanelWantsSpace;
    const padding = contentPanelCount === 0 || underPressure
      ? minimumPadding
      : Math.min(maximumPadding, minimumPadding + spare / (2 * contentPanelCount));
    const additionalPadding = padding - minimumPadding;
    const widths = definitions.map(function (definition, index) {
      const paddingWidth = usesSharedPanePadding(definition, selections[index])
        ? 2 * additionalPadding
        : 0;
      return definition.modes[selections[index]].width + paddingWidth;
    });
    spare = Math.max(0, spare - 2 * additionalPadding * contentPanelCount);
    for (let allocationIndex = 0; allocationIndex < allocation.length && spare > 0; allocationIndex += 1) {
      const index = allocation[allocationIndex];
      const definition = definitions[index];
      const panel = definition.panel;
      let maximum = definition.modes[definition.modes.length - 1].width;
      if (panel.hasAttribute("data-panel-fill")) maximum = Infinity;
      const capacity = Number.isFinite(maximum) ? Math.max(0, maximum - widths[index]) : spare;
      const addition = Math.min(spare, capacity);
      widths[index] += addition;
      spare -= addition;
      definition.modes.forEach(function (mode, modeIndex) {
        if (mode.width <= widths[index]) selections[index] = modeIndex;
      });
    }

    let changed = false;
    definitions.forEach(function (definition, index) {
      changed = setPanelGeometry(
        definition.panel,
        widths[index],
        definition.modes[selections[index]].name
      ) || changed;
    });
    if (contentPanelCount > 0) {
      changed = setGroupPanePadding(group, padding) || changed;
    }
    changed = setGroupValue(group, "panelChildrenRequiredWidth", definitions.reduce(function (total, definition) {
      return total + ownRequiredWidth(definition);
    }, 0)) || changed;
    changed = setGroupValue(group, "panelChildrenDesiredWidth", definitions.reduce(function (total, definition) {
      return total + ownDesiredWidth(definition);
    }, 0)) || changed;
    if (changed) group.dispatchEvent(new CustomEvent("panel-layout", { bubbles: true }));
  }

  function layoutFrom(root) {
    const style = getComputedStyle(document.documentElement);
    const mobile = style.getPropertyValue("--mobile-panel-composition").trim() === "1";
    const rem = parseFloat(style.fontSize);
    const breadcrumbWidth = parseFloat(style.getPropertyValue("--panel-breadcrumb-width")) / rem || 2.5;
    const groups = [];
    if (root.matches && root.matches("[data-panel-group]")) groups.push(root);
    root.querySelectorAll("[data-panel-group]").forEach(function (group) { groups.push(group); });
    groups.slice().reverse().forEach(function (group) { layoutGroup(group, mobile, breadcrumbWidth); });
    groups.forEach(function (group) { layoutGroup(group, mobile, breadcrumbWidth); });
    document.dispatchEvent(new CustomEvent("panel-layout:complete", {
      detail: { shell: root, mobile: mobile }
    }));
  }

  function scheduleLayout(shell) {
    if (shell.panelLayoutFrame) return;
    shell.panelLayoutFrame = window.requestAnimationFrame(function () {
      shell.panelLayoutFrame = null;
      layoutFrom(shell);
    });
  }

  function initializePanelLayout() {
    const shell = document.querySelector("#app-shell");
    if (!shell) return;
    const initialLayout = !shell.panelLayoutInitialized;
    const settlingLayout = shell.classList.contains("is-panel-layout-settling");
    if (initialLayout) shell.classList.add("is-initial-panel-layout");
    if (shell.panelLayoutObserver) shell.panelLayoutObserver.disconnect();

    const resizeObserver = new ResizeObserver(function () { scheduleLayout(shell); });
    shell.querySelectorAll("[data-panel-group]").forEach(function (group) {
      resizeObserver.observe(group);
      if (!group.panelLayoutScrollInitialized) {
        group.panelLayoutScrollInitialized = true;
        group.addEventListener("scroll", function () {
          if (group.panelLayoutScrollFrame) return;
          group.panelLayoutScrollFrame = window.requestAnimationFrame(function () {
            group.panelLayoutScrollFrame = null;
            scheduleLayout(shell);
          });
        }, { passive: true });
      }
    });
    resizeObserver.observe(shell);
    shell.panelLayoutObserver = resizeObserver;

    if (!shell.panelVisibilityObserver) {
      shell.panelVisibilityObserver = new MutationObserver(function () { scheduleLayout(shell); });
      shell.panelVisibilityObserver.observe(shell, {
        attributes: true,
        attributeFilter: ["hidden", "data-panel-breadcrumb"],
        subtree: true
      });
    }
    layoutFrom(shell);
    if (initialLayout || settlingLayout) {
      void shell.offsetWidth;
      layoutFrom(shell);
      void shell.offsetWidth;
    }
    if (initialLayout) {
      shell.classList.remove("is-initial-panel-layout");
      shell.panelLayoutInitialized = true;
    }
    if (settlingLayout) shell.classList.remove("is-panel-layout-settling");
    shell.setAttribute("data-panel-layout-ready", "");
  }

  function beginSettlement() {
    const shell = document.querySelector("#app-shell");
    if (shell) shell.classList.add("is-panel-layout-settling");
  }

  function cancelSettlement() {
    const shell = document.querySelector("#app-shell");
    if (shell) shell.classList.remove("is-panel-layout-settling");
  }

  function settle() {
    beginSettlement();
    initializePanelLayout();
  }

  if (document.querySelector("#app-shell")) {
    initializePanelLayout();
  } else {
    document.addEventListener("DOMContentLoaded", initializePanelLayout);
  }
  document.addEventListener("htmx:afterSwap", initializePanelLayout);
  window.panelLayout = {
    refresh: initializePanelLayout,
    beginSettlement: beginSettlement,
    cancelSettlement: cancelSettlement,
    settle: settle
  };
})();
