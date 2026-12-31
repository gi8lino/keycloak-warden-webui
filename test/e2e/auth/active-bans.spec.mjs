import { expect } from "@playwright/test";
import { localPassword, setupToken, test } from "./fixtures.mjs";

test("active bans load bounded pages and refresh the live list", async ({
  lab,
  page,
}) => {
  lab.setActiveBans(
    Array.from({ length: 22 }, (_, index) => ({
      sources: [
        {
          destination: index ? "edge" : "firewall",
          kind: "manual",
          reason: index ? "Review" : "Investigation",
        },
      ],
      decision: {
        id: `018f1234-5678-7000-8000-${String(index + 1).padStart(12, "0")}`,
        ipAddress: `203.0.113.${index + 1}`,
        revision: 1,
        state: "banned",
        expiresAt: "2030-01-01T00:00:00Z",
      },
    })),
  );
  await lab.start("local");
  await page.goto(lab.url + "/setup");
  await page.getByLabel("Setup token").fill(setupToken);
  await page.getByLabel("Username").fill("founder");
  await page.locator("#setup-password").fill(localPassword);
  await page.getByLabel("Confirm password").fill(localPassword);
  await page.getByRole("button", { name: "Create administrator" }).click();

  await expect(page.locator("tbody tr")).toHaveCount(20);
  await page.getByRole("button", { name: /Quick search/ }).click();
  const dialog = page.getByRole("dialog", { name: "Quick search" });
  await dialog.getByRole("searchbox").fill("config");
  await expect(dialog.getByRole("link")).toHaveCount(1);
  await expect(dialog.getByRole("link")).toHaveText("Configuration");
  await page.keyboard.press("ArrowDown");
  await expect(dialog.getByRole("link")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();

  await page.getByRole("link", { name: "Next page", exact: true }).click();
  await expect(page.locator("tbody tr")).toHaveCount(2);
  await expect(
    page.getByRole("link", { name: "Next page", exact: true }),
  ).toHaveCount(0);
  await page.getByRole("link", { name: "First page" }).click();
  await expect(page.locator("tbody tr")).toHaveCount(20);
  await expect(page.getByRole("link", { name: "First page" })).toHaveCount(0);
  await expect(page.locator("tbody tr")).toHaveCount(20);
});
