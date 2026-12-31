import { expect } from "@playwright/test";
import { copyFile, mkdir } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { localPassword, setupToken, test } from "../auth/fixtures.mjs";
import { decisionID, populate } from "./fixtures.mjs";

const destination = fileURLToPath(
  new URL("../../../docs/assets/screenshots/", import.meta.url),
);

test.use({
  browserName: "chromium",
  viewport: { width: 1440, height: 1000 },
  deviceScaleFactor: 1,
  locale: "en-US",
  timezoneId: "UTC",
  reducedMotion: "reduce",
});

test.skip(
  process.env.WARDEN_SCREENSHOTS !== "1",
  "Run make screenshots to update documentation assets.",
);

test("capture documentation screenshots", async ({ lab, page }, testInfo) => {
  test.setTimeout(120_000);

  populate(lab);
  await lab.start("local");
  await page.goto(lab.url + "/setup");
  await page.getByLabel("Setup token").fill(setupToken);
  await page.getByLabel("Username").fill("admin");
  await page.locator("#setup-password").fill(localPassword);
  await page.getByLabel("Confirm password").fill(localPassword);
  await page.getByRole("button", { name: "Create administrator" }).click();
  await expect(
    page.getByRole("heading", { name: "Bans", exact: true }),
  ).toBeVisible();

  const files = [];
  for (const theme of ["Light", "Dark"]) {
    await openPage(page, lab, "/preferences", "Preferences", "Appearance");
    const selector = page.locator('select[name="theme"]');
    await selector.selectOption(theme);
    const [saved] = await Promise.all([
      page.waitForResponse(
        (response) =>
          response.url() === lab.url + "/preferences/theme" &&
          response.request().method() === "POST",
      ),
      page.getByRole("button", { name: "Save theme" }).click(),
    ]);
    expect(saved.status()).toBe(303);
    await openPage(page, lab, "/preferences", "Preferences", "Appearance");
    await expect(selector).toHaveValue(theme);
    await expect(page.locator("html")).toHaveCSS(
      "color-scheme",
      theme.toLowerCase(),
    );

    const captures = [
      ["dashboard", "/", "Bans", "203.0.113.42"],
      ["review", "/", "Bans", "203.0.113.42"],
      ["ban-history", "/ban-history", "Ban history", "192.0.2.81"],
      [
        "decision-details",
        `/bans/${decisionID}`,
        "203.0.113.42",
        "Active sources",
      ],
      [
        "delivery-history",
        `/bans/${decisionID}?delivery-page=1#delivery-history`,
        "203.0.113.42",
        "firewall",
        "#delivery-history",
      ],
      ["incidents", "/incidents", "Incidents", "distributed-attack"],
      ["deliveries", "/deliveries/overview", "Deliveries", "edge"],
      [
        "delivery-status",
        "/deliveries",
        "Enforcement",
        "exhausted",
        "section:has(table)",
      ],
      [
        "notifications",
        "/notifications",
        "Notifications",
        "msteams-operations",
      ],
      ["maintenance", "/system", "System", "Background workers"],
      [
        "maintenance-tasks",
        "/system/maintenance",
        "System",
        "24h0m0s",
        "section:has(h2:text-is('Scheduled tasks'))",
      ],
      ["preferences", "/preferences", "Preferences", "Appearance"],
    ];

    for (const [name, route, heading, content, section] of captures) {
      await openPage(page, lab, route, heading, content);
      await expect(page.locator("html")).toHaveCSS(
        "color-scheme",
        theme.toLowerCase(),
      );
      if (name === "review") {
        await page.locator("[data-review-link]").first().click();
        await expect(page.locator("#review-modal [data-review]")).toContainText(
          "History",
        );
      }
      if (section) {
        await page.locator(section).evaluate((element) => {
          element.scrollIntoView({ block: "start", behavior: "instant" });
        });
      }
      // Capture the real fixed-shell viewport; fullPage would not expand its scrollable main area.
      await page.evaluate(async () => {
        await document.fonts.ready;
      });
      await page.mouse.move(0, 0);
      const relative = path.join(theme.toLowerCase(), `${name}.png`);
      const staged = testInfo.outputPath(relative);
      await mkdir(path.dirname(staged), { recursive: true });
      await page.screenshot({
        path: staged,
        animations: "disabled",
        caret: "hide",
      });
      files.push({ staged, target: path.join(destination, relative) });
    }
  }

  // Publish only once every page and both themes have been captured successfully.
  for (const { staged, target } of files) {
    await mkdir(path.dirname(target), { recursive: true });
    await copyFile(staged, target);
  }
});

// Fail instead of capturing login pages, errors, empty fixtures or loading skeletons.
async function openPage(page, lab, route, heading, content) {
  const response = await page.goto(lab.url + route);
  expect(response.status()).toBe(200);
  await expect(page.locator("#page-heading h1")).toHaveText(heading);
  const main = page.locator("#page-content");
  await expect(main).toBeVisible();
  await expect(main).toContainText(content);
  await page.locator("#main-content").evaluate((element) => {
    element.scrollTop = 0;
  });
}
