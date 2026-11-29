// Loaded once by BaseLayout; delegated handlers also work after HTMX navigation.
window.templ.lifecycle.register("#log-search-trigger", {
  init(trigger) {
    const shortcut = trigger.querySelector("kbd");
    if (!shortcut) return;
    const isMac = /Mac|iPhone|iPad/.test(navigator.platform);
    shortcut.textContent = isMac ? "⌘ K" : "Ctrl K";
  },
});

document.addEventListener("click", (event) => {
  const toggle = event.target.closest(".log-panel-toggle");
  if (toggle) {
    toggle.setAttribute("aria-expanded", String(toggle.getAttribute("aria-expanded") !== "true"));
  }
});

document.addEventListener("keydown", (event) => {
  if (
    event.defaultPrevented ||
    event.isComposing ||
    event.repeat ||
    !(event.ctrlKey || event.metaKey) ||
    event.altKey ||
    event.shiftKey ||
    event.key.toLowerCase() !== "k"
  ) {
    return;
  }
  if (
    event.target.closest?.(
      "input, textarea, select, [contenteditable]:not([contenteditable='false']), [role='textbox']",
    ) ||
    document.querySelector('[role="dialog"][data-open], [role="alertdialog"][data-open]')
  ) {
    return;
  }

  const trigger = document.getElementById("log-search-trigger");
  if (!trigger) return;
  if (!trigger.getClientRects().length) {
    const toggle = document.querySelector('.log-panel-toggle[aria-expanded="false"]');
    if (!toggle?.getClientRects().length) return;
    toggle.click();
  }
  event.preventDefault();
  trigger.click();
});

// Dialogs normally keep the virtual keyboard closed on touch. Search should
// focus its input immediately without changing other dialogs' focus behavior.
document.addEventListener("focusin", (event) => {
  if (event.target.id === "log-search-dialog") {
    event.target.querySelector("#log-search-input").focus();
  }
});

document.addEventListener("dialog-open-change", (event) => {
  if (event.target.id !== "log-search-dialog") return;
  const input = event.target.querySelector("#log-search-input");
  if (event.detail.open) {
    resetSearchRange(input.form);
    input.value = input.defaultValue;
  } else if (input.form) {
    input.value = input.defaultValue;
    window.htmx.trigger(input.form, "htmx:abort");
  }
});

document.addEventListener("htmx:before:response", (event) => {
  const { sourceElement, response } = event.detail.ctx;
  if (
    sourceElement.matches("[data-log-page], #archive-search-older") &&
    !sourceElement.isConnected
  ) {
    event.preventDefault();
    return;
  }
  if (
    sourceElement.matches(
      "#log-search-form, [data-log-instance-form], #log-range-form, #log-time-range-form, [data-log-instance-filter], [data-log-context], [data-log-page]",
    ) &&
    response.status >= 400
  ) {
    event.preventDefault();
    // HTMX dispatches HX-Trigger in its finally handler, even when cancelled.
    // Let the server's validation toast explain the error without a second toast.
    let hasToast = false;
    try {
      hasToast = !!JSON.parse(response.headers.get("HX-Trigger") || "{}").toast;
    } catch {}
    if (!hasToast) {
      showToast(window.svarogI18n("logs.load_failed", "Could not load logs. Try again."), "error");
    }
  }
});

document.addEventListener("htmx:error", (event) => {
  const { ctx, error } = event.detail;
  if (
    ctx.sourceElement.matches(
      "#log-search-form, [data-log-instance-form], #log-range-form, #log-time-range-form, [data-log-instance-filter], [data-log-context], [data-log-page], #archive-search-form, #archive-search-older",
    ) &&
    error.name !== "AbortError"
  ) {
    showToast(window.svarogI18n("logs.load_failed", "Could not load logs. Try again."), "error");
  }
});
