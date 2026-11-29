function isoDate(date) {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
}

document.addEventListener("calendar-select", (event) => {
  if (!event.target.closest?.("[data-log-range-calendar]")) return;
  const selected = event.detail?.selected;
  const from = selected?.from instanceof Date ? selected.from : null;
  const to = selected?.to instanceof Date ? selected.to : null;
  const archiveForm = event.target
    .closest("[data-slot=popover-content]")
    ?.querySelector("[data-archive-range-done]")?.form;
  if (archiveForm) {
    setArchiveDays(archiveForm, from, to);
    return;
  }
  const form = event.target.closest("form");
  if (!(form instanceof HTMLFormElement)) return;
  form.elements.from.value = from ? isoDate(from) : "";
  form.elements.to.value = to ? isoDate(to) : "";
  form.querySelector("button[type=submit]").disabled = !from;
});

function setArchiveDays(form, from, to) {
  form.dataset.fromDay = from ? isoDate(from) : "";
  form.dataset.toDay = to ? isoDate(to) : form.dataset.fromDay;
  if (form.id === "archive-search-range-draft") {
    document
      .getElementById(form.dataset.archiveRange)
      .querySelector("[data-archive-range-done]").disabled = !from;
    return;
  }
  const trigger = document.getElementById(form.dataset.archiveRange + "-trigger");
  if (from) {
    document.getElementById("archive-range-error").hidden = true;
    trigger.removeAttribute("aria-invalid");
    trigger.removeAttribute("aria-describedby");
  }
  const croatian = document.documentElement.lang === "hr";
  const format = new Intl.DateTimeFormat(croatian ? "hr-HR" : "en-GB", {
    day: "numeric",
    month: croatian ? "numeric" : "short",
    year: "numeric",
  });
  let label = from ? format.format(from) : trigger.title;
  if (to && form.dataset.fromDay !== form.dataset.toDay) label += ` – ${format.format(to)}`;
  trigger.querySelector("span").textContent = label;
}

window.templ.lifecycle.register("#archive-search-form", {
  init(form) {
    if (!form.elements.from.value || !form.elements.to.value) return;
    const from = new Date(Number(form.elements.from.value) * 1000);
    const to = new Date(Number(form.elements.to.value) * 1000);
    restoreArchiveRange(form, from, to);
  },
});

function restoreArchiveRange(form, from, to) {
  const fromClock = from ? localDateTime(from).split("T")[1] : "";
  const toClock = to ? localDateTime(to).split("T")[1] : "";
  const fromInput = form.elements[form.dataset.archiveRange + "-from-time"];
  const toInput = form.elements[form.dataset.archiveRange + "-to-time"];
  fromInput.value = fromClock === "00:00:00" ? "" : fromClock;
  toInput.value = toClock === "00:00:00" ? "" : toClock;
  toInput.closest("details").open = Boolean(fromInput.value || toInput.value);
  // The calendar includes the last day; the URL excludes its end instant.
  if (to && !toInput.value) to.setTime(to.getTime() - 1000);
  from?.setHours(0, 0, 0, 0);
  to?.setHours(0, 0, 0, 0);
  setArchiveDays(form, from, to);
  const calendar = document.getElementById(form.dataset.archiveRange + "-calendar");
  window.templ.calendar.setMonth(calendar, from || new Date());
  window.templ.calendar.setSelected(calendar, from ? { from, to } : undefined);
}

function presetRange(preset) {
  const now = new Date();
  return [new Date(now.getTime() - Number(preset) * 60_000), now];
}

function resetSearchRange(form) {
  const field = document.getElementById("log-search-range-field");
  let range = new URLSearchParams(field.dataset.initialRange);
  const archive = form.id === "archive-search-form";
  if (archive && form.elements.from.value && form.elements.to.value) {
    range = new URLSearchParams({
      fromAt: new Date(Number(form.elements.from.value) * 1000).toISOString(),
      toAt: new Date(Number(form.elements.to.value) * 1000).toISOString(),
    });
  }
  const toolbar = document.getElementById(archive ? "archive-range-trigger" : "log-range-trigger");
  if (!range.size && !new URLSearchParams(location.search).has(archive ? "text" : "search")) {
    range.set("preset", "1440");
    setSearchRange(range, field.dataset.defaultLabel);
  } else {
    setSearchRange(range, range.size ? toolbar.querySelector("span").textContent : toolbar.title);
  }
}

function setSearchRange(range, label) {
  document.getElementById("log-search-range-field").dataset.range = range.toString();
  document.querySelector("#log-search-range-trigger span").textContent = label;
  document.querySelector("[data-clear-search-range]").hidden = !range.size;
  const hint = document.getElementById("archive-search-range-hint");
  if (hint) {
    hint.hidden = !!range.size;
    document.querySelector(
      '#log-search-dialog button[form="archive-search-form"][type=submit]',
    ).disabled = !range.size;
  }
}

function stageSearchTimes(from, to) {
  const format = new Intl.DateTimeFormat(document.documentElement.lang, {
    dateStyle: "short",
    timeStyle: "short",
  });
  setSearchRange(
    new URLSearchParams({ fromAt: from.toISOString(), toAt: to.toISOString() }),
    format.formatRange(from, to),
  );
  window.templ.popover.close("log-search-range");
}

function searchRange() {
  return new URLSearchParams(document.getElementById("log-search-range-field").dataset.range);
}

function searchBounds(range) {
  if (range.has("preset")) return presetRange(range.get("preset"));
  if (range.has("fromAt")) return [new Date(range.get("fromAt")), new Date(range.get("toAt"))];
  if (!range.has("from")) return null;
  const from = range.get("from");
  const to = range.get("to") || from;
  // The log endpoint interprets both inclusive calendar dates with the URL's offset.
  const offset = Number(range.get("offset")) * 60_000;
  return [new Date(Date.parse(from) + offset), new Date(Date.parse(to) + offset + 86_400_000)];
}

function populateSearchRangePicker(popup) {
  const range = searchRange();
  const bounds = searchBounds(range);
  const archive = document.getElementById("archive-search-range-draft");
  if (archive) {
    setArchiveRange(archive, ...(bounds || []));
    return;
  }
  const dates = popup.querySelector("#log-search-range-form");
  const fromDay = range.get("from") || (bounds ? isoDate(bounds[0]) : "");
  const toDay = range.get("to") || (bounds ? isoDate(new Date(bounds[1].getTime() - 1)) : "");
  dates.elements.from.value = fromDay;
  dates.elements.to.value = toDay;
  dates.querySelector("[type=submit]").disabled = !fromDay;
  const from = fromDay ? new Date(fromDay + "T00:00") : undefined;
  const to = toDay ? new Date(toDay + "T00:00") : undefined;
  const calendar = popup.querySelector("#log-search-range-calendar");
  window.templ.calendar.setMonth(calendar, from || new Date());
  window.templ.calendar.setSelected(calendar, from ? { from, to } : undefined);
  popup.querySelector("[data-log-time-from]").value = bounds ? localDateTime(bounds[0]) : "";
  popup.querySelector("[data-log-time-to]").value = bounds ? localDateTime(bounds[1]) : "";
}

function applySearchRange(form) {
  const range = searchRange();
  const bounds = searchBounds(range);
  if (form.id === "archive-search-form") {
    setArchiveRange(form, ...(bounds || []));
    return;
  }
  if (range.has("preset")) {
    range.delete("preset");
    range.set("fromAt", bounds[0].toISOString());
    range.set("toAt", bounds[1].toISOString());
  }
  const fields = form.querySelector("#log-search-bounds");
  fields.replaceChildren();
  for (const [name, value] of range) {
    const input = document.createElement("input");
    input.type = "hidden";
    input.name = name;
    input.value = value;
    fields.append(input);
  }
}

function setArchiveRange(form, from, to) {
  form.elements.from.value = from ? String(Math.floor(from.getTime() / 1000)) : "";
  form.elements.to.value = to ? String(Math.floor(to.getTime() / 1000)) : "";
  restoreArchiveRange(form, from, to);
}

function archiveUnixSeconds(day, clock, previous) {
  const date = new Date(`${day}T${clock}`);
  // A repeated local hour can refer to two instants. Keep the original one
  // when a shared search is submitted again without changing that boundary.
  if (previous && localDateTime(new Date(Number(previous) * 1000)) === localDateTime(date)) {
    return Number(previous);
  }
  return date.getTime() / 1000;
}

document.addEventListener(
  "submit",
  (event) => {
    const form = event.target;
    if (
      !(form instanceof HTMLFormElement) ||
      !form.matches("#log-range-form, #log-search-range-form")
    )
      return;
    form.elements.offset.value = String(new Date().getTimezoneOffset());
    if (!form.elements.from.value) event.preventDefault();
    if (form.id === "log-search-range-form") {
      event.preventDefault();
      if (!form.elements.from.value) return;
      const from = form.elements.from.value;
      const to = form.elements.to.value || from;
      const format = new Intl.DateTimeFormat(document.documentElement.lang, {
        dateStyle: "medium",
      });
      setSearchRange(
        new URLSearchParams({ from, to, offset: form.elements.offset.value }),
        format.formatRange(new Date(from + "T00:00"), new Date(to + "T00:00")),
      );
      window.templ.popover.close("log-search-range");
    }
  },
  true,
);

function localDateTime(date) {
  const parts = [date.getHours(), date.getMinutes(), date.getSeconds()];
  return `${isoDate(date)}T${parts.map((part) => String(part).padStart(2, "0")).join(":")}`;
}

document.addEventListener("focusin", (event) => {
  const form = event.target.closest("#log-time-range-form");
  if (!form || form.dataset.initialized) return;
  form.dataset.initialized = "true";
  for (const [name, selector] of [
    ["fromAt", "[data-log-time-from]"],
    ["toAt", "[data-log-time-to]"],
  ]) {
    if (form.elements[name].value) {
      form.querySelector(selector).value = localDateTime(new Date(form.elements[name].value));
    }
  }
});

document.addEventListener("click", (event) => {
  if (event.target.closest("[data-clear-search-range]")) {
    setSearchRange(
      new URLSearchParams(),
      document.getElementById("log-search-range-trigger").title,
    );
    window.templ.popover.close("log-search-range");
    document.getElementById("log-search-input").focus();
    return;
  }
  const done = event.target.closest("[data-archive-range-done]");
  if (done) {
    const form = done.form;
    if (form.id === "archive-search-form") window.templ.popover.close("archive-range");
    form.requestSubmit();
    return;
  }
  if (event.target.closest("[data-archive-clear-text]")) {
    const form = document.getElementById("archive-search-form");
    form.elements.text.value = "";
    form.requestSubmit();
    return;
  }
  const instance = event.target.closest("[data-archive-instance], [data-archive-all-instances]");
  if (instance) {
    const form = document.getElementById("archive-search-form");
    const field = form.elements.instance;
    field.disabled = instance.hasAttribute("data-archive-all-instances");
    field.value = instance.value;
    window.templ.popover.close("archive-instance-picker");
    form.requestSubmit();
    return;
  }
  const preset = event.target.closest("[data-log-range-preset]");
  if (!preset) return;
  if (preset.closest("#log-search-range")) {
    setSearchRange(
      new URLSearchParams({ preset: preset.dataset.logRangePreset }),
      preset.textContent.trim(),
    );
    window.templ.popover.close("log-search-range");
    return;
  }
  if (preset.closest("#archive-range")) {
    const form = document.getElementById("archive-search-form");
    setArchiveRange(form, ...presetRange(preset.dataset.logRangePreset));
    window.templ.popover.close("archive-range");
    form.requestSubmit();
    return;
  }
  const form = preset.form;
  form.dataset.rangePreset = preset.dataset.logRangePreset;
  form.requestSubmit();
  delete form.dataset.rangePreset;
});

function filterArchiveInstances(input) {
  const popup = input.closest("#archive-instance-picker");
  const query = input.value.trim().toLocaleLowerCase();
  let matches = 0;
  for (const option of popup.querySelectorAll("[data-archive-instance]")) {
    option.hidden = !option.textContent.trim().toLocaleLowerCase().includes(query);
    if (!option.hidden) matches++;
  }
  popup.querySelector("[data-archive-no-instances]").hidden = matches > 0;
}

document.addEventListener("input", (event) => {
  if (event.target.id === "archive-instance-name") filterArchiveInstances(event.target);
});

document.addEventListener("popover-open-change", (event) => {
  if (!event.detail.open) return;
  const picker = event.target.querySelector("#log-search-range");
  if (picker) populateSearchRangePicker(picker);
  const input = event.target.querySelector("#archive-instance-name");
  if (input && input.value) {
    input.value = "";
    filterArchiveInstances(input);
  }
});

document.addEventListener("keydown", (event) => {
  if (event.key !== "Enter" || event.isComposing || event.target.id !== "archive-instance-name")
    return;
  event.preventDefault();
  event.target
    .closest("#archive-instance-picker")
    .querySelector("[data-archive-instance]:not([hidden])")
    ?.click();
});

document.addEventListener(
  "submit",
  (event) => {
    const form = event.target;
    if (!(form instanceof HTMLFormElement)) return;
    const archiveDialogSearch =
      form.id === "archive-search-form" && event.submitter?.closest("#log-search-dialog");
    if (archiveDialogSearch && !searchRange().size) {
      event.preventDefault();
      return;
    }
    if (form.id === "log-search-form" || archiveDialogSearch) {
      applySearchRange(form);
    }
    if (form.dataset.archiveRange) {
      const draft = form.id === "archive-search-range-draft";
      if (draft) event.preventDefault();
      else {
        form.elements.text.defaultValue = form.elements.text.value;
        window.templ.dialog.close("log-search-dialog");
      }
      if (!form.dataset.fromDay) {
        // Editing another filter on the waiting screen keeps the archive idle.
        if (!draft && !form.elements.from.value && !form.elements.to.value) {
          form.elements.from.disabled = form.elements.to.disabled = true;
          return;
        }
        event.preventDefault();
        event.stopPropagation();
        if (draft) return;
        const trigger = document.getElementById("archive-range-trigger");
        const warning = document.getElementById("archive-range-error");
        warning.hidden = false;
        const toggle = form.querySelector(".log-panel-toggle");
        if (!trigger.getClientRects().length && toggle)
          toggle.setAttribute("aria-expanded", "true");
        trigger.setAttribute("aria-invalid", "true");
        trigger.setAttribute("aria-describedby", warning.id);
        trigger.focus();
        return;
      }
      const toInput = form.elements[form.dataset.archiveRange + "-to-time"];
      const from = archiveUnixSeconds(
        form.dataset.fromDay,
        form.elements[form.dataset.archiveRange + "-from-time"].value || "00:00",
        form.elements.from.value,
      );
      const to = archiveUnixSeconds(
        form.dataset.toDay,
        toInput.value || "24:00",
        form.elements.to.value,
      );
      if (!(from < to)) {
        event.preventDefault();
        event.stopPropagation();
        window.templ.popover.open(form.dataset.archiveRange);
        toInput.closest("details").open = true;
        toInput.setCustomValidity(window.svarogI18n("logs.invalid_range"));
        toInput.reportValidity();
        toInput.setCustomValidity("");
        return;
      }
      form.elements.from.value = String(from);
      form.elements.to.value = String(to);
      form.elements.from.disabled = form.elements.to.disabled = false;
      if (draft) stageSearchTimes(new Date(from * 1000), new Date(to * 1000));
      return;
    }
    if (!form.matches("#log-time-range-form, #log-search-time-range-form")) return;
    const preset = form.dataset.rangePreset;
    const toInput = form.querySelector("[data-log-time-to]");
    let from, to;
    if (preset) {
      [from, to] = presetRange(preset);
    } else {
      from = new Date(form.querySelector("[data-log-time-from]").value);
      to = new Date(toInput.value);
    }
    if (!(from < to)) {
      event.preventDefault();
      toInput.closest("details").open = true;
      toInput.setCustomValidity(window.svarogI18n("logs.invalid_range", "Invalid time range"));
      toInput.reportValidity();
      // A bad custom range should not prevent selecting a preset.
      toInput.setCustomValidity("");
      return;
    }
    form.elements.fromAt.value = from.toISOString();
    form.elements.toAt.value = to.toISOString();
    if (form.id === "log-search-time-range-form") {
      event.preventDefault();
      stageSearchTimes(from, to);
    }
  },
  true,
);
