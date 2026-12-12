(function () {
  "use strict";

  function directBreadcrumbPanels(workspace) {
    return Array.from(workspace.children).filter(function (panel) {
      return panel.matches("[data-layout-panel][data-panel-breadcrumb]") &&
        !panel.hidden &&
        !panel.classList.contains("is-closing");
    });
  }

  function breadcrumbItems(workspace) {
    return directBreadcrumbPanels(workspace).map(function (panel) {
      return {
        label: (panel.dataset.panelBreadcrumb || "").trim(),
        url: (panel.dataset.panelBreadcrumbUrl || "").trim(),
        panel: panel
      };
    }).filter(function (item) {
      return item.label;
    });
  }

  function breadcrumbControl(item, current) {
    const control = !current && item.url
      ? document.createElement("a")
      : document.createElement("button");
    control.textContent = item.label;
    if (control.tagName === "A") {
      control.href = item.url;
      control.setAttribute("hx-get", item.url);
      control.setAttribute("hx-target", "#workspace");
      control.setAttribute("hx-select", "#workspace");
      control.setAttribute("hx-swap", "outerHTML transition:true");
      control.setAttribute("hx-push-url", "true");
      control.dataset.panelNavigation = "replace";
    } else {
      control.type = "button";
      if (!current) {
        control.addEventListener("click", function () {
          document.dispatchEvent(new CustomEvent("panel:navigate", {
            detail: { panel: item.panel }
          }));
        });
      }
    }
    if (current) control.setAttribute("aria-current", "page");
    return control;
  }

  function renderVerticalBreadcrumb(item) {
    const panel = item.panel;
    if (panel.dataset.panelMode !== "breadcrumb") return;
    const existing = panel.querySelector(":scope > .panel-breadcrumb");
    if (existing && existing.textContent === item.label &&
        (existing.getAttribute("href") || "") === item.url) return;

    const control = breadcrumbControl(item, false);
    control.className = "panel-breadcrumb";
    control.setAttribute("aria-label", "Back to " + item.label);
    const label = document.createElement("span");
    label.textContent = item.label;
    control.replaceChildren(label);
    if (existing) existing.replaceWith(control);
    else panel.appendChild(control);
    if (item.url) htmx.process(control);
  }

  function renderBreadcrumbs(shell, mobile) {
    const workspace = shell.querySelector("#workspace");
    if (!workspace) return;
    const trail = workspace.querySelector(":scope > [data-mobile-panel-breadcrumbs]");
    const items = breadcrumbItems(workspace);
    if (!mobile) {
      items.forEach(renderVerticalBreadcrumb);
      if (trail && !trail.hidden) trail.hidden = true;
      return;
    }

    if (!trail) return;
    const signature = items.map(function (item) {
      return item.label + "\u001e" + item.url;
    }).join("\u001f");
    if (trail.breadcrumbSignature === signature) {
      const shouldHide = items.length === 0;
      if (trail.hidden !== shouldHide) trail.hidden = shouldHide;
      return;
    }

    trail.breadcrumbSignature = signature;
    trail.replaceChildren();
    items.forEach(function (item, index) {
      const current = index === items.length - 1;
      const control = breadcrumbControl(item, current);
      trail.appendChild(control);
      if (control.tagName === "A") htmx.process(control);
    });
    trail.hidden = items.length === 0;
  }

  document.addEventListener("panel-layout:complete", function (event) {
    renderBreadcrumbs(event.detail.shell, event.detail.mobile);
  });
})();
