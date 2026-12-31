import { expect } from "@playwright/test";
import { localPassword, setupToken, test } from "./fixtures.mjs";

test("manual ban validates addresses and durations before sending", async ({
  lab,
  page,
}) => {
  await lab.start("local");
  await page.goto(lab.url + "/setup");
  await page.getByLabel("Setup token").fill(setupToken);
  await page.getByLabel("Username").fill("founder");
  await page.locator("#setup-password").fill(localPassword);
  await page.getByLabel("Confirm password").fill(localPassword);
  await page.getByRole("button", { name: "Create administrator" }).click();
  await expect(
    page.getByRole("heading", { name: "Bans", exact: true }),
  ).toBeVisible();

  const addBan = page.locator("#page-heading").getByRole("link", { name: "Add ban" });
  const dialog = page.getByRole("dialog", { name: "Add ban" });
  await expect(page.locator("#create-ban")).toBeHidden();
  await addBan.click();
  await expect(dialog).toBeVisible();
  await expect(page.locator("#ban-ip")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(addBan).toBeFocused();
  await addBan.click();
  await test.step("enforcement choices use capability rather than provider type", async () => {
    const future = page.locator(
      'input[name="destinations"][value="future-blocker"]',
    );
    await expect(future).toBeVisible();
    await expect(future).not.toBeChecked();
    await expect(future.locator("..")).toContainText("future-provider");
    await future.check();
    await expect(future).toBeChecked();
    await future.uncheck();
    await expect(
      page.locator('input[name="destinations"][value="edge"]'),
    ).toBeChecked();
    await expect(
      page.locator('input[name="notify"][value="ops"]'),
    ).toBeVisible();
    await expect(
      page.locator('input[name="destinations"][value="ops"]'),
    ).toHaveCount(0);
  });

  let submissions = 0;
  await page.route("**/bans", async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    submissions++;
    await route.fulfill({ status: 303, headers: { location: "/" } });
  });
  const ip = page.locator("#ban-ip");
  const duration = page.locator("#ban-duration");
  await page.getByLabel("Reason", { exact: true }).fill("test");

  await test.step("invalid IP shows an accessible error and blocks submission", async () => {
    await ip.fill("999.2.3.4");
    await page.getByRole("button", { name: "Add ban" }).click();
    await expect(ip).toHaveAttribute("aria-invalid", "true");
    await expect(page.locator("#ban-ip-error")).toBeVisible();
    await expect(ip).toHaveCSS("border-top-color", "rgb(185, 28, 28)");
    await expect(page.locator("#page-loading")).toBeHidden();
    expect(submissions).toBe(0);
    expect(
      await ip.evaluate((field) => {
        field.dispatchEvent(new Event("invalid"));
        return field
          .getAnimations()
          .some((animation) => animation.id === "validation-shake");
      }),
    ).toBe(true);
    await page.screenshot({ path: "build/ban-validation.png" });
  });

  await test.step("IPv6 is accepted and CIDR notation is rejected", async () => {
    await ip.fill("2001:db8::1");
    await expect(ip).toHaveAttribute("aria-invalid", "false");
    await ip.fill("203.0.113.1/24");
    await expect(ip).toHaveAttribute("aria-invalid", "true");
    await ip.fill("203.0.113.1");
  });

  await test.step("invalid and overflowing durations block submission", async () => {
    await duration.fill("1d");
    await page.getByRole("button", { name: "Add ban" }).click();
    await expect(duration).toHaveAttribute("aria-invalid", "true");
    await expect(page.locator("#ban-duration-error")).toBeVisible();
    await duration.fill("0s");
    expect(await duration.evaluate((field) => field.validity.valid)).toBe(
      false,
    );
    await duration.fill("9223372036854775808ns");
    expect(await duration.evaluate((field) => field.validity.valid)).toBe(
      false,
    );
    await duration.fill("-1h");
    expect(await duration.evaluate((field) => field.validity.valid)).toBe(
      false,
    );
    expect(submissions).toBe(0);
  });

  await test.step("unspecified and multicast addresses are rejected", async () => {
    for (const value of [
      "0.0.0.0",
      "224.0.0.1",
      "::",
      "ff02::1",
      "::ffff:224.0.0.1",
      "::ffff:0.0.0.0",
    ]) {
      await ip.fill(value);
      expect(await ip.evaluate((field) => field.validity.valid), value).toBe(
        false,
      );
    }
    await ip.fill("::ffff:203.0.113.1");
    expect(await ip.evaluate((field) => field.validity.valid)).toBe(true);
  });

  await test.step("duration limits match the backend", async () => {
    await duration.fill("1ns");
    expect(await duration.evaluate((field) => field.validity.valid)).toBe(
      false,
    );
    await duration.fill("721h");
    expect(await duration.evaluate((field) => field.validity.valid)).toBe(
      false,
    );
    await duration.fill("1s");
    expect(await duration.evaluate((field) => field.validity.valid)).toBe(true);
    await duration.fill("720h");
    expect(await duration.evaluate((field) => field.validity.valid)).toBe(true);
    await duration.fill("-1h");
  });

  await test.step("reduced motion suppresses shaking", async () => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await duration.evaluate((field) =>
      field.getAnimations().forEach((animation) => animation.cancel()),
    );
    await duration.blur();
    expect(
      await duration.evaluate(
        (field) =>
          field
            .getAnimations()
            .filter((animation) => animation.id === "validation-shake").length,
      ),
    ).toBe(0);
  });

  await test.step("correcting the fields clears errors and permits submission", async () => {
    await duration.fill("1h30m");
    await expect(duration).toHaveAttribute("aria-invalid", "false");
    await expect(page.locator("#ban-duration-error")).toBeHidden();
    await page.getByRole("button", { name: "Add ban" }).click();
    await expect.poll(() => submissions).toBe(1);
  });
});
