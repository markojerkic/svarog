import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

async function loadRangeScripts(page: Page) {
  await page.addScriptTag({ path: "internal/server/ui/components/baseui/lifecycle.js" });
  await page.addScriptTag({ path: "internal/server/ui/assets/js/log-range.js" });
}

for (const [zone, expected] of [
  ["Europe/Zagreb", "07:55"],
  ["America/New_York", "01:55"],
] as const) {
  test.describe(zone, () => {
    test.use({ timezoneId: zone });

    test("renders the same shared range in the viewer's local time", async ({ page }) => {
      const from = Date.parse("2026-11-28T06:55:00Z") / 1000;
      const to = from + 86400;
      await page.setContent(
        `<html lang="en-GB"><span data-range-from="${from}" data-range-to="${to}"></span></html>`,
      );
      await loadRangeScripts(page);
      await expect(page.locator("span")).toContainText(expected);
    });
  });
}

test.describe("Zagreb clock changes", () => {
  test.use({ timezoneId: "Europe/Zagreb" });

  test("the last 24 hours covers 86400 seconds across the autumn clock change", async ({
    page,
  }) => {
    const now = new Date("2026-10-25T12:00:00Z");
    await page.clock.setFixedTime(now);
    await page.setContent(`<form id="log-time-range-form">
      <input type="hidden" name="from"><input type="hidden" name="to">
      <button type="button" data-log-range-preset="1440">Last 24 hours</button>
    </form>`);
    await loadRangeScripts(page);
    await page
      .locator("form")
      .evaluate((form) => form.addEventListener("submit", (e) => e.preventDefault()));
    await page.getByRole("button").click();
    await expect(page.locator("[name=from]")).toHaveValue(String(now.getTime() / 1000 - 86400));
    await expect(page.locator("[name=to]")).toHaveValue(String(now.getTime() / 1000));
  });

  for (const [day, startUTC, endUTC] of [
    ["2026-03-29", "2026-03-28T23:00Z", "2026-03-29T22:00Z"],
    ["2026-10-25", "2026-10-24T22:00Z", "2026-10-25T23:00Z"],
  ] as const) {
    test(`calendar day ${day} uses both local midnights`, async ({ page }) => {
      await page.setContent(`<form data-log-date-form>
        <input type="hidden" name="from"><input type="hidden" name="to">
        <div data-log-range-calendar></div><button type="submit">Apply</button>
      </form>`);
      await loadRangeScripts(page);
      await page.locator("[data-log-range-calendar]").evaluate((calendar, day) => {
        const date = new Date(day + "T00:00");
        calendar.dispatchEvent(
          new CustomEvent("calendar-select", {
            bubbles: true,
            detail: { selected: { from: date, to: date } },
          }),
        );
      }, day);
      await expect(page.locator("[name=from]")).toHaveValue(String(Date.parse(startUTC) / 1000));
      await expect(page.locator("[name=to]")).toHaveValue(String(Date.parse(endUTC) / 1000));
    });
  }

  test("submitting an unchanged repeated hour preserves its instant and fractional seconds", async ({
    page,
  }) => {
    const from = String(Date.parse("2026-10-25T01:15:00Z") / 1000) + ".999999999";
    const to = String(Date.parse("2026-10-25T01:20:00Z") / 1000);
    await page.setContent(`<form id="log-time-range-form">
      <input type="hidden" name="from" value="${from}"><input type="hidden" name="to" value="${to}">
      <details open>
        <input type="datetime-local" step="1" data-log-time-from value="2026-10-25T02:15:00">
        <input type="datetime-local" step="1" data-log-time-to value="2026-10-25T02:20:00">
        <button type="submit">Apply</button>
      </details>
    </form>`);
    await loadRangeScripts(page);
    await page
      .locator("form")
      .evaluate((form) => form.addEventListener("submit", (e) => e.preventDefault()));
    await page.getByRole("button", { name: "Apply" }).click();
    await expect(page.locator("[name=from]")).toHaveValue(from);
    await expect(page.locator("[name=to]")).toHaveValue(to);
  });
});
