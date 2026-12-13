(function () {
  "use strict";

  let enabledURL;
  let refresh;
  const renderedWorkspaces = new WeakMap();
  const pendingMetadata = new WeakMap();
  const metadataRequests = new WeakMap();
  const requests = new Set();
  const initialWorkspace = document.getElementById("workspace");
  if (initialWorkspace) renderedWorkspaces.set(initialWorkspace, initialWorkspace.outerHTML);

  function workspaceFromResponse(response) {
    return new DOMParser().parseFromString(response, "text/html").getElementById("workspace");
  }

  function updateButtons() {
    if (enabledURL !== window.location.href) enabledURL = undefined;
    document.querySelectorAll("[data-auto-refresh]").forEach(function (button) {
      button.setAttribute("aria-pressed", String(Boolean(enabledURL)));
    });
  }

  function canRefresh(workspace) {
    const metadata = workspace && workspace.querySelector("[data-proposal-metadata]");
    return enabledURL === window.location.href && !document.hidden &&
      workspace && workspace.querySelector("[data-auto-refresh]") &&
      !pendingMetadata.has(metadata) &&
      !workspace.querySelector("#proposal-metadata-save-status.is-error, form :is(input, textarea, select):focus") &&
      !Array.from(workspace.querySelectorAll("[data-inline-editor], [data-merge-editor], .ui-pane--form:has(form)"))
        .some(function (editor) { return !editor.closest("[hidden]"); });
  }

  document.addEventListener("click", function (event) {
    const button = event.target.closest("[data-auto-refresh]");
    if (!button || !window.htmx) return;
    enabledURL = enabledURL === window.location.href ? undefined : window.location.href;
    if (refresh) refresh.cancelled = true;
    updateButtons();
  });

  document.addEventListener("htmx:beforeRequest", function (event) {
    const form = event.detail.elt;
    if (pendingMetadata.has(form)) {
      metadataRequests.set(event.detail.xhr, pendingMetadata.get(form));
    }
    if (!refresh || !event.detail.elt.matches("[data-auto-refresh]")) {
      requests.add(event.detail.xhr);
      if (refresh) refresh.cancelled = true;
    } else {
      refresh.xhr = event.detail.xhr;
    }
  });

  document.addEventListener("htmx:afterRequest", function (event) {
    requests.delete(event.detail.xhr);
    if (event.detail.successful && metadataRequests.has(event.detail.xhr) &&
        metadataRequests.get(event.detail.xhr) === pendingMetadata.get(event.detail.elt)) {
      pendingMetadata.delete(event.detail.elt);
    }
  });

  document.addEventListener("submit", function () {
    if (refresh) refresh.cancelled = true;
  });

  document.addEventListener("input", function (event) {
    const metadata = event.target.closest("[data-proposal-metadata]");
    if (metadata) pendingMetadata.set(metadata, {});
    if (refresh && event.target.closest("#workspace")) refresh.cancelled = true;
  });

  document.addEventListener("htmx:beforeSwap", function (event) {
    if (!refresh || refresh.xhr !== event.detail.xhr) return;
    const responseURL = event.detail.xhr.responseURL;
    if (refresh.cancelled || !canRefresh(refresh.workspace) ||
        (responseURL && responseURL !== enabledURL.split("#")[0])) {
      event.preventDefault();
      return;
    }
    if (!event.detail.shouldSwap) return;
    const incoming = workspaceFromResponse(event.detail.serverResponse);
    if (!incoming || renderedWorkspaces.get(refresh.workspace) === incoming.outerHTML) {
      event.preventDefault();
      return;
    }
    event.detail.backgroundRefresh = true;
    refresh.markup = incoming.outerHTML;
    refresh.panes = Array.from(refresh.workspace.children).filter(function (pane) {
      return pane.hasAttribute("aria-labelledby");
    }).map(function (pane) {
      return [pane.getAttribute("aria-labelledby"), pane.scrollTop];
    });
    refresh.focusLabel = document.activeElement.matches("[data-auto-refresh]")
      ? document.activeElement.closest("[aria-labelledby]").getAttribute("aria-labelledby") : undefined;
    refresh.archiveOpen = refresh.workspace.querySelector("#decision-archive")?.open;
    refresh.views = Array.from(refresh.workspace.querySelectorAll(
      ".unit-content [data-view-switcher-trigger][aria-selected='true']"
    )).map(function (button) { return button.dataset.viewSwitcherTrigger; });
  }, {capture: true});

  document.addEventListener("htmx:afterSwap", function (event) {
    if (event.detail.target.id !== "workspace") return;
    const incoming = workspaceFromResponse(event.detail.xhr.responseText);
    if (incoming) {
      renderedWorkspaces.set(document.getElementById("workspace"), incoming.outerHTML);
    }
  });

  document.addEventListener("htmx:afterSettle", function (event) {
    updateButtons();
    if (!refresh || refresh.xhr !== event.detail.xhr || !refresh.panes) return;
    const workspace = document.getElementById("workspace");
    renderedWorkspaces.set(workspace, refresh.markup);
    const archive = workspace.querySelector("#decision-archive");
    if (archive && refresh.archiveOpen !== undefined) archive.open = refresh.archiveOpen;
    refresh.views.forEach(function (value) {
      const button = workspace.querySelector('.unit-content [data-view-switcher-trigger="' + CSS.escape(value) + '"]');
      if (button && button.getAttribute("aria-selected") !== "true") button.click();
    });
    refresh.panes.forEach(function ([label, scrollTop]) {
      const pane = workspace.querySelector('[aria-labelledby="' + CSS.escape(label) + '"]');
      if (!pane) return;
      pane.scrollTop = scrollTop;
      if (label === refresh.focusLabel) {
        const button = pane.querySelector("[data-auto-refresh]");
        if (button) button.focus({preventScroll: true});
      }
    });
    refresh.panes = undefined;
    if (refresh.finished) refresh = undefined;
  });

  window.addEventListener("popstate", updateButtons);
  window.setInterval(function () {
    const workspace = document.getElementById("workspace");
    if (refresh || requests.size || !canRefresh(workspace)) return;
    const current = refresh = {workspace: workspace};
    window.htmx.ajax("GET", window.location.pathname + window.location.search, {
      source: workspace.querySelector("[data-auto-refresh]"),
      target: workspace,
      select: "#workspace",
      swap: "outerHTML settle:0 show:none"
    }).catch(function () {
      // Try again on the next interval after a failed request.
    }).finally(function () {
      current.finished = true;
      if (refresh === current && !current.panes) refresh = undefined;
    });
  }, 5000);
})();
