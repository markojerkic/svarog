function isoDate(date) {
  return `${String(date.getFullYear()).padStart(4, "0")}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
}

function unixMillis(date) {
  return String(date.getTime());
}

function fromMillis(value) {
  return new Date(Number(value));
}

function formRange(form) {
  return new URLSearchParams({
    from: form.elements.from.value,
    to: form.elements.to.value,
    unit: "ms",
  });
}

function rangeLabel(from, to) {
  const midnight = (date) =>
    date.getHours() === 0 &&
    date.getMinutes() === 0 &&
    date.getSeconds() === 0 &&
    date.getMilliseconds() === 0;
  const wholeDays = to > from && midnight(from) && midnight(to);
  const locale = document.documentElement.lang || undefined;
  const subsecond = to - from < 1000;
  const changesOffset = from.getTimezoneOffset() !== to.getTimezoneOffset();
  if (!wholeDays && (subsecond || changesOffset)) {
    const exact = new Intl.DateTimeFormat(locale, {
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "numeric",
      minute: "2-digit",
      second: "2-digit",
      fractionalSecondDigits: subsecond ? 3 : undefined,
      timeZoneName: changesOffset ? "shortOffset" : undefined,
    });
    // During a repeated hour the end can appear earlier on the local clock.
    if (changesOffset) return exact.format(from) + " – " + exact.format(to);
    return exact.formatRange(from, to);
  }
  const format = new Intl.DateTimeFormat(
    locale,
    wholeDays ? { dateStyle: "medium" } : { dateStyle: "short", timeStyle: "medium" },
  );
  return format.formatRange(from, wholeDays ? new Date(to.getTime() - 1) : to);
}

window.templ.lifecycle.register("[data-range-from][data-range-to]", {
  init(label) {
    label.textContent = rangeLabel(
      fromMillis(label.dataset.rangeFrom),
      fromMillis(label.dataset.rangeTo),
    );
  },
});

// Calendar days are inclusive. Resolve each local midnight independently on DST changes.
function setLogDays(form, from, to) {
  form.elements.from.value = from ? unixMillis(new Date(isoDate(from) + "T00:00")) : "";
  form.elements.to.value = from ? unixMillis(new Date(isoDate(to || from) + "T24:00")) : "";
  form.querySelector("[type=submit]").disabled = !from;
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
  setLogDays(form, from, to);
});

function setArchiveDays(form, from, to, label) {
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
  trigger.querySelector("span").textContent =
    label || (from ? rangeLabel(from, new Date(form.dataset.toDay + "T24:00")) : trigger.title);
}

window.templ.lifecycle.register("#archive-search-form", {
  init(form) {
    if (!form.elements.from.value || !form.elements.to.value) return;
    const from = fromMillis(form.elements.from.value);
    const to = fromMillis(form.elements.to.value);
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
  const label = from && to ? rangeLabel(from, to) : "";
  // The calendar includes the last day; the URL excludes its end instant.
  if (to && !toInput.value) to.setTime(to.getTime() - 1);
  from?.setHours(0, 0, 0, 0);
  to?.setHours(0, 0, 0, 0);
  setArchiveDays(form, from, to, label);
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
    range = formRange(form);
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

function stageSearchRange(range) {
  setSearchRange(range, rangeLabel(...searchBounds(range)));
  window.templ.popover.close("log-search-range");
}

function searchRange() {
  return new URLSearchParams(document.getElementById("log-search-range-field").dataset.range);
}

function searchBounds(range) {
  if (range.has("preset")) return presetRange(range.get("preset"));
  const from = range.get("from");
  const to = range.get("to");
  return from && to ? [fromMillis(from), fromMillis(to)] : null;
}

function populateLogRangePicker(popup, range) {
  const bounds = searchBounds(range);
  const [from, to] = bounds || [];
  const lastDay = to && new Date(to.getTime() - 1);
  const dates = popup.querySelector("[data-log-date-form]");
  setLogDays(dates, from, lastDay);
  const calendar = popup.querySelector("[data-log-range-calendar]");
  const first = from && new Date(isoDate(from) + "T00:00");
  const last = lastDay && new Date(isoDate(lastDay) + "T00:00");
  window.templ.calendar.setMonth(calendar, first || new Date());
  window.templ.calendar.setSelected(calendar, first ? { from: first, to: last } : undefined);
  populateTimeInputs(popup.querySelector("[data-log-time-from]").form, from, to);
}

function populateTimeInputs(times, from, to) {
  times.elements.from.value = from ? unixMillis(from) : "";
  times.elements.to.value = to ? unixMillis(to) : "";
  times.querySelector("[data-log-time-from]").value = from ? localDateTime(from) : "";
  times.querySelector("[data-log-time-to]").value = to ? localDateTime(to) : "";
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
    range.set("unit", "ms");
    range.set("from", unixMillis(bounds[0]));
    range.set("to", unixMillis(bounds[1]));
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
  form.elements.from.value = from ? unixMillis(from) : "";
  form.elements.to.value = to ? unixMillis(to) : "";
  restoreArchiveRange(form, from, to);
}

function localUnixMillis(value, previous, explicitClock = true) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const wallTime = localDateTime(date);
  // A wall-clock time skipped by a spring DST change is not a selectable instant.
  if (explicitClock && wallTime.slice(0, 16) !== value.slice(0, 16)) return "";
  // Preserve the original instant for an unchanged field, including a repeated local hour.
  if (previous && localDateTime(fromMillis(previous)) === wallTime) return previous;
  return unixMillis(date);
}

document.addEventListener(
  "submit",
  (event) => {
    const form = event.target;
    if (!form.matches("[data-log-date-form]")) return;
    if (!form.elements.from.value) {
      event.preventDefault();
      return;
    }
    if (form.id === "log-search-range-form") {
      event.preventDefault();
      stageSearchRange(formRange(form));
    }
  },
  true,
);

function localDateTime(date) {
  const parts = [date.getHours(), date.getMinutes(), date.getSeconds()];
  const millis = date.getMilliseconds();
  const fraction = millis ? "." + String(millis).padStart(3, "0") : "";
  return `${isoDate(date)}T${parts.map((part) => String(part).padStart(2, "0")).join(":")}${fraction}`;
}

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
  const performanceForm = event.target.querySelector("#performance-range-form");
  if (performanceForm) {
    // Use the last chart refresh, leaving edits alone while the picker is open.
    const bounds = document.querySelector("[data-performance-from]")?.dataset;
    if (bounds) {
      populateTimeInputs(
        performanceForm,
        fromMillis(bounds.performanceFrom),
        fromMillis(bounds.performanceTo),
      );
    }
    return;
  }
  const picker = event.target.querySelector("#log-range, #log-search-range");
  if (picker) {
    const inSearch = picker.id === "log-search-range";
    const range = inSearch
      ? searchRange()
      : formRange(document.getElementById("log-time-range-form"));
    const archive = document.getElementById("archive-search-range-draft");
    if (archive) setArchiveRange(archive, ...(searchBounds(range) || []));
    else populateLogRangePicker(picker, range);
  }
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
          form.elements.unit.disabled = true;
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
      const fromInput = form.elements[form.dataset.archiveRange + "-from-time"];
      const toInput = form.elements[form.dataset.archiveRange + "-to-time"];
      const from = localUnixMillis(
        form.dataset.fromDay + "T" + (fromInput.value || "00:00"),
        form.elements.from.value,
        Boolean(fromInput.value),
      );
      const to = localUnixMillis(
        form.dataset.toDay + "T" + (toInput.value || "24:00"),
        form.elements.to.value,
        Boolean(toInput.value),
      );
      if (!from || !to || !(Number(from) < Number(to))) {
        event.preventDefault();
        event.stopPropagation();
        window.templ.popover.open(form.dataset.archiveRange);
        toInput.closest("details").open = true;
        toInput.setCustomValidity(window.svarogI18n("logs.invalid_range"));
        toInput.reportValidity();
        toInput.setCustomValidity("");
        return;
      }
      form.elements.from.value = from;
      form.elements.to.value = to;
      form.elements.from.disabled = form.elements.to.disabled = false;
      if (draft) stageSearchRange(formRange(form));
      else {
        form.elements.unit.disabled = false;
        document.querySelector("#archive-range-trigger span").textContent = rangeLabel(
          fromMillis(from),
          fromMillis(to),
        );
      }
      return;
    }
    if (!form.matches("#log-time-range-form, #log-search-time-range-form, #performance-range-form"))
      return;
    const preset = form.dataset.rangePreset;
    const toInput = form.querySelector("[data-log-time-to]");
    let from, to;
    if (preset) {
      [from, to] = presetRange(preset).map(unixMillis);
    } else {
      from = localUnixMillis(
        form.querySelector("[data-log-time-from]").value,
        form.elements.from.value,
      );
      to = localUnixMillis(toInput.value, form.elements.to.value);
    }
    if (!from || !to || !(Number(from) < Number(to))) {
      event.preventDefault();
      event.stopPropagation();
      const details = toInput.closest("details");
      if (details) details.open = true;
      toInput.setCustomValidity(window.svarogI18n("logs.invalid_range", "Invalid time range"));
      toInput.reportValidity();
      // A bad custom range should not prevent selecting a preset.
      toInput.setCustomValidity("");
      return;
    }
    form.elements.from.value = from;
    form.elements.to.value = to;
    if (form.id === "log-search-time-range-form") {
      event.preventDefault();
      stageSearchRange(formRange(form));
    }
  },
  true,
);
