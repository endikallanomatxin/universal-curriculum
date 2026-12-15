(function () {
  "use strict";

  function closeProgressOptions(event) {
    const options = document.querySelector(".progress-options[open]");
    if (!options) return;
    if (event.type === "keydown") {
      if (event.key !== "Escape") return;
      options.querySelector("summary").focus();
    } else if (options.contains(event.target)) return;
    options.open = false;
  }

  document.addEventListener("click", closeProgressOptions);
  document.addEventListener("keydown", closeProgressOptions);
  document.addEventListener("click", function (event) {
    const action = event.target.closest(".progress-options__menu button[aria-controls]");
    if (action) {
      const options = action.closest("details");
      options.open = false;
      options.querySelector("summary").focus();
      document.getElementById(action.getAttribute("aria-controls")).showModal();
      return;
    }
    const cancel = event.target.closest('.progress-confirmation button[type="button"]');
    if (cancel) cancel.closest("dialog").close();
  });

  function renderMath(root) {
    if (!window.katex) return;
    const pending = "[data-unit-math]:not([data-math-rendered])";
    const formulas = Array.from(root.querySelectorAll(pending));
    if (root.matches && root.matches(pending)) formulas.unshift(root);
    formulas.forEach(function (formula) {
      if (formula.closest("[data-view-switcher-panel][hidden]")) return;
      window.katex.render(formula.textContent, formula, {
        displayMode: formula.dataset.unitMath === "display",
        throwOnError: false,
        strict: "warn"
      });
      formula.dataset.mathRendered = "true";
    });
  }

  function highlightCode(root) {
    if (!window.hljs) return;
    root.querySelectorAll(".unit-content__body pre code:not([data-highlighted])").forEach(function (code) {
      const languageClass = Array.from(code.classList).find(function (className) {
        return className.indexOf("language-") === 0;
      });
      if (languageClass) {
        const language = languageClass.slice("language-".length);
        const label = document.createElement("span");
        label.className = "unit-content__code-language";
        label.textContent = language;
        code.parentElement.prepend(label);
        code.parentElement.classList.add("unit-content__code-block--labelled");
      }
      window.hljs.highlightElement(code);
    });
  }

  function enhanceContent(root) {
    renderMath(root);
    highlightCode(root);
  }

  document.addEventListener("view-switcher:change", function (event) {
    enhanceContent(event.target);
  });

  window.addEventListener("message", function (event) {
    if (!event.data || event.data.type !== "unit-visualization-height") return;
    document.querySelectorAll(".unit-visualization").forEach(function (frame) {
      if (frame.contentWindow !== event.source) return;
      const requestedHeight = Number(event.data.height);
      if (!Number.isFinite(requestedHeight) || requestedHeight <= 0) return;
      const height = Math.max(1, Math.min(12000, Math.ceil(requestedHeight)));
      frame.style.height = height + "px";
    });
  });

  document.addEventListener("DOMContentLoaded", function () { enhanceContent(document); });
  document.addEventListener("htmx:load", function (event) {
    enhanceContent(event.detail.elt || document);
  });
})();
