import { expect, test } from "@playwright/test";
import { sendEvent } from "../../../dev/events.mjs";

const warden = `http://127.0.0.1:${process.env.E2E_WARDEN_PORT || 18081}`;
const webui = `http://127.0.0.1:${process.env.E2E_WEBUI_PORT || 18092}`;
const adminToken = "development-admin-token";
const setupToken = "development-setup-token-0123456789abcdef";
const ip = "203.0.113.42";

// Read authoritative Warden state while its asynchronous workers finish delivery.
async function readAPI(path) {
  const response = await fetch(warden + path, {
    headers: { Authorization: `Bearer ${adminToken}` },
    signal: AbortSignal.timeout(10_000),
  });
  const body = await response.text();
  expect(response.status, `GET ${path}: ${body}`).toBe(200);
  return JSON.parse(body);
}

test("real Warden incidents, notifications, retry and worker status", async ({
  page,
}) => {
  test.setTimeout(180_000);

  // Check the paginated API contract before bootstrapping the browser session.
  const initial = await readAPI("/bans?page=1");
  expect(
    initial,
    "GET /bans must return a page; check E2E_WARDEN_IMAGE against go.mod",
  ).toHaveProperty("items");
  expect(initial.items ?? []).toEqual([]);

  await page.goto(`${webui}/setup`);
  await page.getByLabel("Setup token").fill(setupToken);
  await page.getByLabel("Username").fill("founder");
  await page.locator("#setup-password").fill("test-local-password");
  await page.getByLabel("Confirm password").fill("test-local-password");
  await page.getByRole("button", { name: "Create administrator" }).click();
  await expect(page.getByRole("heading", { name: "Bans" })).toBeVisible();
  await expect(page.getByText("No records match these filters.")).toBeVisible();

  const login = {
    type: "LOGIN_ERROR",
    realmId: "warden-e2e",
    clientId: "webui-e2e",
    userId: "test-user",
    ipAddress: ip,
    error: "invalid_user_credentials",
  };
  await sendEvent(warden, "user", login);
  await sendEvent(warden, "user", login);
  await sendEvent(warden, "admin", {
    realmId: "warden-e2e",
    operationType: "CREATE",
    resourceType: "USER",
    resourcePath: "users/test-user",
    actor: {
      realmId: "master",
      clientId: "admin-cli",
      userId: "test-admin",
      ipAddress: "203.0.113.43",
    },
    error: "",
  });

  const incidents = await readAPI("/incidents");
  const userIncident = incidents.items.find(
    (item) => item.rule === "brute-force",
  );
  const adminIncident = incidents.items.find(
    (item) => item.rule === "admin-audit",
  );
  expect(userIncident).toMatchObject({ count: 2, threshold: 2, groupKey: ip });
  expect(userIncident.decisionId).toBeTruthy();
  expect(adminIncident).toMatchObject({
    eventKind: "admin",
    operationType: "CREATE",
    resourceType: "USER",
  });
  expect(adminIncident.banUntil).toBeUndefined();

  await page.goto(webui + "/");
  const review = page.getByRole("dialog", { name: "Record details" });
  await page.locator("tr").filter({ hasText: "admin-audit" }).click();
  await expect(review).toContainText("CREATE USER");
  await expect(review).toContainText("Recorded");
  await page.keyboard.press("Escape");
  await page.getByRole("link", { name: ip, exact: true }).click();
  await expect(review).toContainText("LOGIN_ERROR");
  await expect(review).toContainText("test-user");
  await page.keyboard.press("Escape");

  await expect
    .poll(
      async () => {
        const { items } = await readAPI("/notifications");
        return items
          .map(
            ({ occurrenceId, destination, status }) =>
              `${occurrenceId}:${destination}:${status}`,
          )
          .sort();
      },
      { timeout: 30_000 },
    )
    .toEqual(
      [
        `${userIncident.id}:audit:delivered`,
        `${adminIncident.id}:audit:delivered`,
        `${adminIncident.id}:rejected:exhausted`,
      ].sort(),
    );
  await expect
    .poll(
      async () => {
        const { items } = await readAPI("/deliveries");
        return items.some(
          (item) =>
            item.decisionId === userIncident.decisionId &&
            item.status === "delivered",
        );
      },
      { timeout: 30_000 },
    )
    .toBe(true);

  const { items } = await readAPI("/notifications");
  const rejected = items.find((item) => item.destination === "rejected");
  expect(rejected.attempts).toBe(1);
  expect(rejected.lastError).toBeTruthy();

  await page.goto(`${webui}/notifications`);
  const row = page
    .getByRole("row")
    .filter({ has: page.getByRole("cell", { name: "rejected", exact: true }) });
  await expect(row).toContainText(/exhausted/i);
  await row.getByText("Last provider error").click();
  await expect(row).toContainText(rejected.lastError);
  await row.getByRole("button", { name: "Retry notification" }).click();
  await expect(
    page.getByText(
      "Notification retry queued. Delivery has not yet been acknowledged.",
    ),
  ).toBeVisible();
  await expect
    .poll(
      async () => {
        const { items } = await readAPI(
          `/notifications/${rejected.id}/attempts`,
        );
        return items.map((item) => item.number);
      },
      { timeout: 30_000 },
    )
    .toEqual([2, 1]);

  await page.goto(`${webui}/notifications`);
  await row.getByRole("link", { name: "View attempts" }).click();
  await expect(
    page.getByRole("heading", { name: "Notification attempts" }),
  ).toBeVisible();
  await expect(page.locator("tbody tr")).toHaveCount(2);
  await expect(page.locator("tbody")).toContainText("Failed");

  await page.goto(`${webui}/configuration`);
  await expect(
    page.getByRole("row").filter({ hasText: "brute-force" }),
  ).toContainText("LOGIN_ERROR");
  await expect(
    page.getByRole("row").filter({ hasText: "admin-audit" }),
  ).toContainText("CREATE");

  await page.goto(`${webui}/system`);
  await expect(
    page.getByRole("heading", { name: "Enforcement", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Notifications", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Maintenance", exact: true }),
  ).toBeVisible();
  await expect(page.getByText("Not configured", { exact: true })).toHaveCount(
    0,
  );

  await page.goto(webui);
  await expect(page.getByRole("table")).toContainText(ip);
  await expect(
    page.getByRole("columnheader", {
      name: "Deliveries",
    }),
  ).toBeVisible();
  await page.getByRole("link", { name: "View deliveries for " + ip }).click();
  await expect(page).toHaveURL(webui + "/bans/" + userIncident.decisionId + "#current-deliveries");

  await page.locator(".incident-summary summary").click();
  await expect(page.locator(".keycloak-context")).toContainText("webui-e2e");
  await expect(page.locator(".keycloak-context")).toContainText("test-user");
  const activity = page.locator("#activity");
  await activity.getByRole("button", { name: "Incidents" }).click();
  await expect(activity.locator("[data-category=incidents]").first()).toContainText("brute-force");
  await expect(activity.locator("[data-category=enforcement]:visible")).toHaveCount(0);
  await activity.getByRole("button", { name: "All", exact: true }).click();
  await page.getByRole("link", { name: "Release ban" }).click();
  await page.locator('input[name="scope"][value="all"]').check();
  await page.locator('input[name="notify"][value="audit"]').uncheck();
  await page.getByRole("button", { name: "Release ban sources" }).click();
  await expect(page.getByRole("heading", { name: "Bans" })).toBeVisible();
  await expect(page.locator("tbody tr").filter({ hasText: ip })).toContainText(
    /released/i,
  );
  expect((await readAPI("/bans")).items ?? []).toEqual([]);
  await expect
    .poll(
      async () => {
        const { items } = await readAPI("/deliveries");
        return items.some(
          (item) =>
            item.decisionId === userIncident.decisionId &&
            item.desiredState === "unbanned" &&
            item.status === "delivered",
        );
      },
      { timeout: 30_000 },
    )
    .toBe(true);

  await test.step("manual routing preserves independent destination state and notification selection", async () => {
    const manualIP = "203.0.113.44";
    await page.getByRole("link", { name: "Add ban" }).click();
    const form = page.locator("#create-ban");
    await form.locator("#ban-ip").fill(manualIP);
    await form.locator("#ban-duration").fill("1h");
    await form
      .getByLabel("Reason", { exact: true })
      .fill("Scoped routing test");
    await expect(
      form.locator('input[name="destinations"][value="receiver"]'),
    ).toBeChecked();
    await expect(
      form.locator('input[name="destinations"][value="secondary"]'),
    ).not.toBeChecked();
    await form.locator('input[name="destinations"][value="secondary"]').check();
    await expect(
      form.locator('input[name="notify"][value="audit"]'),
    ).toBeChecked();
    await expect(
      form.locator('input[name="notify"][value="rejected"]'),
    ).not.toBeChecked();
    await form.getByRole("button", { name: "Add ban" }).click();
    await expect(page.getByText("Manual ban recorded.")).toBeVisible();

    const { items: activeBans } = await readAPI("/bans");
    const summary = activeBans.find(
      (item) => item.decision.ipAddress === manualIP,
    );
    expect(summary).toBeDefined();
    const record = await readAPI(`/bans/${summary.decision.id}`);
    expect(record.sources.map((source) => source.destination).sort()).toEqual([
      "receiver",
      "secondary",
    ]);
    const id = record.decision.id;
    const secondary = record.deliveries.find(
      (delivery) => delivery.destination === "secondary",
    );
    expect(secondary.state).toBe("banned");

    await expect
      .poll(
        async () => {
          const { items } = await readAPI("/notifications");
          return items
            .filter((item) => item.kind === "manual-ban")
            .map(({ destination, status }) => `${destination}:${status}`);
        },
        { timeout: 30_000 },
      )
      .toEqual(["audit:delivered"]);

    await page.goto(`${webui}/bans/${id}`);
    await expect(page.locator(".keycloak-context")).toHaveCount(0);
    await page.getByRole("link", { name: "Release ban" }).click();
    await expect(
      page.locator('input[name="destinations"][value="receiver"]'),
    ).toBeChecked();
    await expect(
      page.locator('input[name="destinations"][value="secondary"]'),
    ).toBeChecked();
    await page.locator('input[name="scope"][value="selected"]').check();
    await page
      .locator('input[name="destinations"][value="secondary"]')
      .uncheck();
    await page.locator('input[name="notify"][value="audit"]').uncheck();
    await page.getByRole("button", { name: "Release ban sources" }).click();
    await expect(page.getByText("Ban sources released.")).toBeVisible();

    const remaining = await readAPI(`/bans/${id}`);
    expect(remaining.decision.state).toBe("banned");
    expect(remaining.sources.map((source) => source.destination)).toEqual([
      "secondary",
    ]);
    expect(
      remaining.deliveries.find(
        (delivery) => delivery.destination === "receiver",
      ),
    ).toMatchObject({ state: "unbanned" });
    expect(
      remaining.deliveries.find(
        (delivery) => delivery.destination === "secondary",
      ),
    ).toMatchObject({
      state: "banned",
      desiredRevision: secondary.desiredRevision,
      expiresAt: secondary.expiresAt,
    });
    expect(
      (await readAPI("/notifications")).items.filter(
        (item) => item.kind === "manual-release",
      ),
    ).toEqual([]);
    await expect
      .poll(
        async () => {
          const { items } = await readAPI("/deliveries");
          return items.some(
            (item) =>
              item.decisionId === id &&
              item.destination === "receiver" &&
              item.desiredState === "unbanned" &&
              item.status === "delivered",
          );
        },
        { timeout: 30_000 },
      )
      .toBe(true);

    await page.goto(`${webui}/bans/${id}`);
    await expect(page.locator(".keycloak-context")).toHaveCount(0);
    await page.getByRole("link", { name: "Release ban" }).click();
    await expect(
      page.locator('input[name="destinations"][value="receiver"]'),
    ).toHaveCount(0);
    await expect(
      page.locator('input[name="destinations"][value="secondary"]'),
    ).toBeChecked();
    await page.locator('input[name="scope"][value="all"]').check();
    await expect(
      page.locator('input[name="notify"][value="audit"]'),
    ).toBeChecked();
    await page.getByRole("button", { name: "Release ban sources" }).click();
    await expect(page.getByText("Ban sources released.")).toBeVisible();
    expect((await readAPI(`/bans/${id}`)).decision.state).toBe("unbanned");
    await expect
      .poll(
        async () => {
          const { items } = await readAPI("/notifications");
          return items
            .filter((item) => item.kind === "manual-release")
            .map(({ destination, status }) => `${destination}:${status}`);
        },
        { timeout: 30_000 },
      )
      .toEqual(["audit:delivered"]);
    await expect
      .poll(
        async () => {
          const { items } = await readAPI("/deliveries");
          return items.some(
            (item) =>
              item.decisionId === id &&
              item.destination === "secondary" &&
              item.desiredState === "unbanned" &&
              item.status === "delivered",
          );
        },
        { timeout: 30_000 },
      )
      .toBe(true);
  });
});
