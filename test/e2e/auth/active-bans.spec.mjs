import { expect } from "@playwright/test";
import { localPassword, setupToken, test } from "./fixtures.mjs";

test("active bans load bounded pages and refresh the live list", async ({ lab, page }) => {
  lab.setActiveBans(Array.from({ length: 12 }, (_, index) => ({
    decision: {
      id: `018f1234-5678-7000-8000-${String(index + 1).padStart(12, "0")}`,
      ipAddress: `203.0.113.${index + 1}`,
      revision: 1,
      state: "banned",
      expiresAt: "2030-01-01T00:00:00Z",
    },
  })));
  await lab.start("local");
  await page.goto(lab.url + "/setup");
  await page.getByLabel("Setup token").fill(setupToken);
  await page.getByLabel("Username").fill("founder");
  await page.locator("#setup-password").fill(localPassword);
  await page.getByLabel("Confirm password").fill(localPassword);
  await page.getByRole("button", { name: "Create administrator" }).click();

  await expect(page.locator("tbody tr")).toHaveCount(10);
  await expect(page.getByText("10 on this page")).toBeVisible();
  await page.getByRole("link", { name: "Next page", exact: true }).click();
  await expect(page.locator("tbody tr")).toHaveCount(2);
  await expect(page.getByRole("link", { name: "Next page", exact: true })).toHaveCount(0);
  await page.getByRole("link", { name: "Refresh latest active bans" }).click();
  await expect(page.locator("tbody tr")).toHaveCount(10);
});
