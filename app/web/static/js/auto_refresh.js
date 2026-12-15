(function () {
  "use strict";

  let session;
  let timer;
  let lastInteraction = -Infinity;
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

  // Milliseconds. A shorter decay time slows polling sooner.
  const initialDelay = 2_000;
  const maximumDelay = 2 * 60 * 60 * 1000;
  const decayTime = 40_000;

  function delaySince(start) {
    const idle = performance.now() - start;
    return Math.min(maximumDelay, initialDelay * (1 + idle / decayTime) ** 1.5);
  }

  function describe(button) {
    if (!session) {
      button.title = button.dataset.autoRefresh === "list" ? "Auto-refresh and follow your proposals" : "Auto-refresh";
      return;
    }
    const scope = session.scope === "list" ? "Following your proposals" :
      session.scope === "unit" ? "Following this unit" : "Following this proposal";
    const seconds = Math.ceil((session.due - performance.now()) / 1000);
    const remaining = seconds >= 3600 ? Math.ceil(seconds / 3600) + " h" :
      seconds >= 60 ? Math.ceil(seconds / 60) + " min" : seconds + " s";
    const action = session.failures ? "Retry in " : "Next check in ";
    button.title = scope + " · " + (session.paused ? "Paused" : seconds > 0 ? action + remaining : "Checking…");
  }

  function updateButtons(delay = 0, changed = false) {
    document.querySelectorAll("[data-auto-refresh]").forEach(function (button) {
      button.setAttribute("aria-pressed", String(Boolean(session)));
      button.classList.toggle("is-checking", Boolean(session && !delay && !session.paused));
      describe(button);
      const ring = button.querySelector("circle");
      ring.getAnimations().forEach(animation => animation.cancel());
      if (!session || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
      if (delay && !session.paused) {
        ring.animate([{strokeDashoffset: "1"}, {strokeDashoffset: "0"}], {duration: delay, fill: "forwards"});
      }
      if (changed) button.animate([{boxShadow: "0 0 0 4px var(--color-muted)"}, {boxShadow: "none"}], 550);
    });
  }

  function schedule(delay, paused = false, changed = false) {
    clearTimeout(timer);
    session.due = performance.now() + delay;
    session.paused = paused;
    updateButtons(delay, changed);
    if (!document.hidden) timer = setTimeout(check, delay);
  }

  function follow(scope) {
    clearTimeout(timer);
    if (refresh) refresh.cancelled = true;
    lastInteraction = -Infinity;
    session = scope ? {scope, url: location.href, start: performance.now()} : null;
    if (session) schedule(0);
    else updateButtons();
  }

  function manualNavigation() {
    if (!session) return;
    const params = new URLSearchParams(location.search);
    if (location.pathname !== "/curriculum-modification" || !document.querySelector("#workspace [data-auto-refresh]")) {
      follow(null);
    } else if (params.has("content")) {
      follow("unit");
    } else {
      follow(params.has("proposal") || params.has("review-proposal") ? "proposal" : "list");
    }
  }

  for (const name of ["pointerover", "focusin"]) {
    document.addEventListener(name, function (event) {
      const button = event.target.closest("[data-auto-refresh]");
      if (button) describe(button);
    });
  }

  for (const name of ["wheel", "touchmove", "keydown", "pointerdown"]) {
    document.addEventListener(name, function (event) {
      if (event.target.closest("#workspace") && !event.target.closest("[data-auto-refresh]")) lastInteraction = performance.now();
    }, {passive: true});
  }

  function canRefresh(workspace) {
    const metadata = workspace && workspace.querySelector("[data-proposal-metadata]");
    return session && session.url === location.href && !document.hidden &&
      workspace && workspace.querySelector("[data-auto-refresh]") &&
      !pendingMetadata.has(metadata) &&
      !workspace.querySelector("#proposal-metadata-save-status.is-error, form :is(input, textarea, select):focus") &&
      !Array.from(workspace.querySelectorAll("[data-inline-editor], [data-merge-editor], .ui-pane--form:has(form)"))
        .some(function (editor) { return !editor.closest("[hidden]"); });
  }

  document.addEventListener("click", function (event) {
    const button = event.target.closest("[data-auto-refresh]");
    if (!button || !window.htmx) return;
    follow(session ? null : button.dataset.autoRefresh);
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
      refresh.xhr.timeout = 30000;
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
    if (refresh.cancelled || !canRefresh(refresh.workspace) || !refresh.workspace.isConnected ||
        (responseURL && responseURL !== session.url.split("#")[0])) {
      refresh.cancelled = true;
      event.preventDefault();
      return;
    }
    if (!event.detail.shouldSwap) return;
    refresh.location = refresh.xhr.getResponseHeader("X-Proposal-Location");
    if (refresh.location && performance.now() - lastInteraction < 5000) {
      refresh.cancelled = true;
      event.preventDefault();
      return;
    }
    if (!refresh.xhr.getResponseHeader("X-Proposal-Version")) {
      event.preventDefault();
      return;
    }
    const incoming = workspaceFromResponse(event.detail.serverResponse);
    if (!incoming || renderedWorkspaces.get(refresh.workspace) === incoming.outerHTML) {
      event.preventDefault();
      return;
    }
    event.detail.backgroundRefresh = true;
    refresh.markup = incoming.outerHTML;
    refresh.units = changedUnits(refresh.location ? null : refresh.workspace, incoming);
    refresh.panes = Array.from(refresh.workspace.children).filter(function (pane) {
      return pane.hasAttribute("aria-labelledby");
    }).map(function (pane) {
      return [pane.getAttribute("aria-labelledby"), pane.scrollTop];
    });
    refresh.focusLabel = document.activeElement.matches("[data-auto-refresh]")
      ? document.activeElement.closest("[aria-labelledby]").getAttribute("aria-labelledby") : undefined;
    refresh.disclosures = [...refresh.workspace.querySelectorAll(".active-proposals details[id]")]
      .map(details => [details.id, details.open]);
    refresh.views = Array.from(refresh.workspace.querySelectorAll(
      ".unit-content [data-view-switcher-trigger][aria-selected='true']"
    )).map(function (button) { return button.dataset.viewSwitcherTrigger; });
  }, {capture: true});

  document.addEventListener("htmx:afterSwap", function (event) {
    if (event.detail.target.id !== "workspace") return;
    if (refresh && refresh.xhr === event.detail.xhr) {
      if (refresh.location) {
        history.replaceState(history.state, "", refresh.location);
        session.url = location.href;
        if (session.scope !== "list") session.scope = location.search ? "proposal" : "list";
      }
      return;
    }
    const incoming = workspaceFromResponse(event.detail.xhr.responseText);
    if (incoming) {
      renderedWorkspaces.set(document.getElementById("workspace"), incoming.outerHTML);
    }
  });

  document.addEventListener("htmx:afterSettle", function (event) {
    if (!refresh || refresh.xhr !== event.detail.xhr || !refresh.panes) {
      if (session && event.detail.target.id === "workspace") manualNavigation();
      return;
    }
    const workspace = document.getElementById("workspace");
    renderedWorkspaces.set(workspace, refresh.markup);
    for (const [id, open] of refresh.disclosures) {
      const details = workspace.querySelector("#" + CSS.escape(id));
      if (details) details.open = open;
    }
    refresh.views.forEach(function (value) {
      const button = workspace.querySelector('.unit-content [data-view-switcher-trigger="' + CSS.escape(value) + '"]');
      if (button && button.getAttribute("aria-selected") !== "true") button.click();
    });
    refresh.panes.forEach(function ([label, scrollTop]) {
      const pane = workspace.querySelector('[aria-labelledby="' + CSS.escape(label) + '"]');
      if (!pane) return;
      if (!refresh.location || label === "proposal-index-title") pane.scrollTop = scrollTop;
      if (label === refresh.focusLabel) {
        const button = pane.querySelector("[data-auto-refresh]");
        if (button) button.focus({preventScroll: true});
      }
    });
    showChanges(workspace, refresh.units);
    refresh.panes = undefined;
    if (refresh.finished) finish(refresh);
  });

  function changedUnits(previous, incoming) {
    function changes(root) {
      const result = new Map();
      root?.querySelectorAll("[data-change-version]").forEach(function (item) {
        const ids = [...item.querySelectorAll(".proposal-change__unit-link")]
          .map(link => new URL(link.href, location.href).searchParams.get("unit"));
        result.set(item.dataset.changeVersion + item.textContent, ids);
      });
      return result;
    }
    const before = changes(previous), after = changes(incoming);
    const ids = new Set();
    for (const [key, units] of [...before, ...after]) {
      if (!before.has(key) || !after.has(key)) units.forEach(id => ids.add(id));
    }
    return ids;
  }

  function showChanges(workspace, ids) {
    if (!ids.size || !session || session.scope === "unit") return;
    const nodes = [...workspace.querySelectorAll("[data-curriculum-node]")].filter(node => ids.has(node.dataset.unitId));
    nodes.forEach(node => node.classList.add("is-recent-change"));
    const target = nodes.at(-1);
    if (!target || performance.now() - lastInteraction < 5000) return;
    requestAnimationFrame(function () {
      const pane = target.closest(".ui-pane");
      if (!pane || !target.offsetWidth || performance.now() - lastInteraction < 5000) return;
      const row = target.getBoundingClientRect(), box = pane.getBoundingClientRect();
      if (row.top < box.top || row.bottom > box.bottom) {
        pane.scrollBy({top: row.top - box.top - (box.height - row.height) / 2,
          behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth"});
      }
    });
  }

  function finish(current) {
    if (refresh !== current) return;
    refresh = undefined;
    if (!session) return;
    if (current.cancelled || session !== current.session) {
      schedule(session !== current.session ? 0 : 1000, true);
      return;
    }
    const xhr = current.xhr;
    const version = xhr?.getResponseHeader("X-Proposal-Version");
    const success = version && (xhr.status === 200 || xhr.status === 204);
    const changed = success && session.version && session.version !== version;
    if (success) {
      session.version = version;
      session.activity = xhr.getResponseHeader("X-Proposal-Activity");
      session.failures = 0;
      if (changed) session.start = performance.now();
    } else {
      session.failures = (session.failures || 0) + 1;
    }
    const delay = success ? delaySince(session.start) : Math.min(60000, 2000 * 2 ** session.failures);
    schedule(delay, false, changed);
  }

  function check() {
    if (!session || document.hidden) return;
    if (session.url !== location.href) return manualNavigation();
    const workspace = document.getElementById("workspace");
    if (refresh || requests.size || !canRefresh(workspace) ||
        (session.scope === "list" && performance.now() - lastInteraction < 5000)) {
      schedule(1000, true);
      return;
    }
    session.paused = false;
    updateButtons();
    const current = refresh = {workspace, session};
    const headers = {"X-Proposal-Refresh": session.scope};
    if (session.version) headers["X-Proposal-Version"] = session.version;
    if (session.activity) headers["X-Proposal-Activity"] = session.activity;
    window.htmx.ajax("GET", location.pathname + location.search, {
      source: workspace.querySelector("[data-auto-refresh]"),
      target: workspace,
      headers,
      select: "#workspace",
      swap: "outerHTML settle:0 show:none"
    }).catch(function () {
      // The next check backs off on transport errors.
    }).finally(function () {
      current.finished = true;
      if (!current.panes) finish(current);
    });
  }

  window.addEventListener("popstate", () => follow(null));
  document.addEventListener("visibilitychange", function () {
    if (!session) return;
    if (refresh) refresh.cancelled = true;
    schedule(0, document.hidden);
  });
})();
