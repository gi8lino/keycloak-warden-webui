import { expect } from "@playwright/test";
import { localPassword, setupToken, test } from "./fixtures.mjs";

// Verify real overflow keeps the shell stationary at desktop and mobile sizes.
async function checkScrolling(page, width, height) {
  await page.setViewportSize({ width, height });
  await page.locator("#page-content").evaluate((element) => {
    const filler = document.createElement("div");
    filler.textContent = "Long page content ".repeat(3000);
    element.append(filler);
  });
  const heading = await page.locator("#page-heading").boundingBox();
  const footer = await page.locator("footer").boundingBox();
  const sidebar =
    width >= 768 ? await page.locator("aside").boundingBox() : null;

  await page.locator("#main-content").evaluate((element) => {
    element.scrollTop = element.scrollHeight;
  });
  expect(
    await page
      .locator("#main-content")
      .evaluate((element) => element.scrollTop),
  ).toBeGreaterThan(0);
  expect(await page.evaluate(() => window.scrollY)).toBe(0);
  expect(await page.locator("#page-heading").boundingBox()).toEqual(heading);
  expect(await page.locator("footer").boundingBox()).toEqual(footer);
  expect(footer.y + footer.height).toBeLessThanOrEqual(height);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(
    width,
  );
  if (sidebar)
    expect(await page.locator("aside").boundingBox()).toEqual(sidebar);
}

test("fixed shell, version footer, and custom 404", async ({ lab, page }) => {
  await lab.start("local");
  await page.goto(lab.url + "/setup");
  await expect(page.locator("footer")).toContainText(/Version \S+/);
  await checkScrolling(page, 1280, 800);
  await page.screenshot({ path: "build/layout-desktop.png" });

  await page.reload();
  await checkScrolling(page, 390, 844);
  await page.screenshot({ path: "build/layout-mobile.png" });

  const response = await page.goto(lab.url + "/missing");
  expect(response.status()).toBe(404);
  await expect(
    page.getByRole("heading", { name: "Page not found" }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Back to Warden" }),
  ).toHaveAttribute("href", "/");
  await expect(page.locator("footer")).toBeInViewport();
  expect(
    (await page.locator("footer").boundingBox()).y +
      (await page.locator("footer").boundingBox()).height,
  ).toBeLessThanOrEqual(844);
  await page.screenshot({ path: "build/layout-not-found.png" });
});

// Compare actual rendered geometry, not just the presence of utility classes.
async function checkPageStart(page, url, title, cardTitle) {
  expect((await page.goto(url)).status()).toBe(200);
  const heading = page.locator("#page-heading h1");
  const description = page.locator("#page-heading header p");
  const card = page.locator("#page-content > :first-child");
  const cardHeading = card.locator("h2").first();
  await expect(heading).toHaveText(title);
  await expect(description).not.toBeEmpty();
  await expect(card).toHaveJSProperty("tagName", "SECTION");
  await expect(card).toHaveCSS("border-top-width", "1px");
  await expect(cardHeading).toHaveText(cardTitle);

  const titleBox = await heading.boundingBox();
  const descriptionBox = await description.boundingBox();
  const cardBox = await card.boundingBox();
  const cardHeadingBox = await cardHeading.boundingBox();
  expect(cardBox.x).toBe(titleBox.x);
  expect(descriptionBox.x).toBe(titleBox.x);
  expect(cardBox.y - descriptionBox.y - descriptionBox.height).toBe(16);
  expect(cardHeadingBox.x - cardBox.x).toBe(33);
  expect(cardHeadingBox.y - cardBox.y).toBe(33);
  return { titleX: titleBox.x, titleY: titleBox.y, cardY: cardBox.y };
}

test("operations pages share the same heading and first card", async ({
  lab,
  page,
}) => {
  const task = { running: false };
  const maintenance = {
    state: "idle",
    pruneInterval: "24h",
    optimizeInterval: "24h",
    observationRetention: "24h",
    incidentRetention: "720h",
    prune: task,
    optimize: task,
  };
  lab.setMaintenance(maintenance);
  lab.setWorkers({
    enforcement: { state: "idle" },
    notifications: { runtime: { state: "idle" } },
    maintenance,
  });
  await lab.start("local");
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(lab.url + "/setup");
  await page.getByLabel("Setup token").fill(setupToken);
  await page.getByLabel("Username").fill("founder");
  await page.locator("#setup-password").fill(localPassword);
  await page.getByLabel("Confirm password").fill(localPassword);
  await page.getByRole("button", { name: "Create administrator" }).click();

  const baseline = await checkPageStart(
    page,
    lab.url + "/",
    "Active bans",
    "Current bans",
  );
  await expect(
    page
      .locator("#page-content > section")
      .first()
      .getByRole("link", { name: "View incidents" }),
  ).toHaveAttribute("href", "/incidents");
  expect(
    await checkPageStart(
      page,
      lab.url + "/ban-history",
      "Ban history",
      "Decision revisions",
    ),
  ).toEqual(baseline);
  expect(
    await checkPageStart(
      page,
      lab.url + "/deliveries",
      "Enforcement",
      "Destination health",
    ),
  ).toEqual(baseline);
  expect(
    await checkPageStart(
      page,
      lab.url + "/incidents",
      "Incidents",
      "Detection incidents",
    ),
  ).toEqual(baseline);
  expect(
    await checkPageStart(
      page,
      lab.url + "/notifications",
      "Notifications",
      "Notification deliveries",
    ),
  ).toEqual(baseline);
  expect(
    await checkPageStart(
      page,
      lab.url + "/maintenance",
      "Database maintenance",
      "Background workers",
    ),
  ).toEqual(baseline);
  const workers = page.getByRole("region", { name: "Background workers" });
  await expect(
    workers.getByRole("heading", { name: "Enforcement" }),
  ).toBeVisible();
  await expect(
    workers.getByRole("heading", { name: "Notifications" }),
  ).toBeVisible();
  await expect(
    workers.getByRole("heading", { name: "Maintenance", exact: true }),
  ).toBeVisible();
  expect(
    await checkPageStart(
      page,
      lab.url + "/admin/users",
      "User administration",
      "Administrators",
    ),
  ).toEqual(baseline);
  await expect(
    page.locator("#page-heading").getByText("Local authentication"),
  ).toHaveCount(0);
  await expect(
    page
      .getByRole("region", { name: "Administrators" })
      .getByText("Local authentication", { exact: true }),
  ).toBeVisible();
  expect(
    await checkPageStart(
      page,
      lab.url + "/preferences",
      "Preferences",
      "Appearance",
    ),
  ).toEqual(baseline);
});
