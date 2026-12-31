import { expect } from "@playwright/test";
import { localPassword, setupToken, test } from "./fixtures.mjs";

async function signIn(lab, page) {
  await lab.start("local");
  await page.goto(lab.url + "/setup");
  await page.getByLabel("Setup token").fill(setupToken);
  await page.getByLabel("Username").fill("founder");
  await page.locator("#setup-password").fill(localPassword);
  await page.getByLabel("Confirm password").fill(localPassword);
  await page.getByRole("button", { name: "Create administrator" }).click();
}

test("ban history shows recorded releases and source snapshots", async ({
  lab,
  page,
}) => {
  lab.setDecisionRevisions({
    page: 1,
    items: [
      {
        decisionId: "018f1234-5678-7000-8000-000000000101",
        ipAddress: "203.0.113.42",
        revision: 2,
        state: "unbanned",
        changedAt: "2026-11-24T13:00:00Z",
        sources: [],
      },
      {
        decisionId: "018f1234-5678-7000-8000-000000000101",
        ipAddress: "203.0.113.42",
        revision: 1,
        state: "banned",
        changedAt: "2026-11-24T12:00:00Z",
        sources: [
          {
            kind: "manual",
            reason: "investigation",
            expiresAt: "2026-11-25T12:00:00Z",
          },
        ],
      },
    ],
  });
  await signIn(lab, page);
  await page.goto(lab.url + "/ban-history");
  await expect(
    page.getByRole("heading", { name: "Ban history" }),
  ).toBeVisible();
  await expect(page.locator("#history-ip")).toBeVisible();
  const clear = page.getByRole("link", { name: "Clear filters" });
  await expect(clear).toHaveAttribute("href", "/ban-history");
  await expect(clear.locator("svg")).toHaveCount(1);
  await expect(page.locator("table")).toContainText("investigation");
  await expect(page.locator("table")).toContainText("unbanned");
  const inspect = page.getByRole("link", { name: "Inspect decision" }).first();
  await expect(inspect).toHaveAttribute(
    "href",
    /\/bans\/018f1234-5678-7000-8000-000000000101$/,
  );
  await expect(inspect.locator("svg")).toHaveCount(1);
  await expect(
    page.getByRole("button", { name: "Apply filters" }),
  ).toBeVisible();
});

test("deliveries highlights exhausted release with a safe provider error", async ({
  lab,
  page,
}) => {
  lab.setDeliveryHealth([
    {
      destination: "edge",
      pending: 0,
      retrying: 0,
      exhausted: 1,
      failedUnbans: 1,
      exhaustedUnbans: 1,
      delivered: 3,
    },
  ]);
  lab.setDeliveryOverview({
    page: 1,
    items: [
      {
        decisionId: "018f1234-5678-7000-8000-000000000101",
        ipAddress: "203.0.113.43",
        revision: 4,
        desiredState: "unbanned",
        destination: "edge",
        status: "exhausted",
        acknowledgedRevision: 3,
        attemptCount: 3,
        lastError: "<script>alert(1)</script>",
      },
    ],
  });
  await signIn(lab, page);
  await page.goto(lab.url + "/deliveries");
  await expect(
    page.getByRole("heading", { name: "Enforcement", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText("Release retries exhausted.", { exact: false }),
  ).toBeVisible();
  await page
    .getByRole("navigation", { name: "Delivery views" })
    .getByRole("link", { name: "Overview" })
    .click();
  await expect(page.getByText("1 failed release", { exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Review exhausted deliveries" })).toHaveAttribute(
    "href",
    "/deliveries?status=exhausted",
  );
  const health = page.getByRole("region", { name: "Destination health" });
  await expect(
    health.locator(".health-table").first().getByRole("row").filter({ hasText: "edge" }),
  ).toContainText("1");
  await health.getByRole("link", { name: "edge" }).click();
  await expect(page).toHaveURL(/deliveries\?destination=edge$/);
  const destination = page.getByRole("combobox", { name: "Destination" });
  await expect(destination).toHaveValue("edge");
  const status = page.locator("#deliveries-status");
  await status.selectOption("exhausted");
  await expect(page.getByRole("button", { name: "Apply filters" })).toHaveCount(
    0,
  );
  await expect(page).toHaveURL(/status=exhausted&destination=edge$/);
  await expect(status).toHaveValue("exhausted");
  await page.getByRole("button", { name: "Clear destination" }).click();
  await expect(page).toHaveURL(/deliveries\?status=exhausted$/);
  await expect(destination).toHaveValue("");
  await page.getByRole("button", { name: "Clear status" }).click();
  await expect(page).toHaveURL(/deliveries\??$/);
  await expect(status).toHaveValue("");
  const deliveries = page.locator("table").last();
  await expect(deliveries).toContainText("edge");
  await expect(deliveries).toContainText("exhausted");
  await expect(deliveries).toContainText("unbanned");
  await expect(
    page.getByRole("button", { name: "Retry delivery" }),
  ).toBeVisible();
  await page.getByText("Last provider error").click();
  await expect(deliveries).toContainText("<script>alert(1)</script>");
  expect(await deliveries.locator("script").count()).toBe(0);
  const refresh = page.getByRole("link", {
    name: "Refresh latest enforcement deliveries",
  });
  await expect(refresh).toHaveAttribute("href", /\/deliveries\?page=1$/);
  await expect(refresh.locator("svg")).toHaveCount(1);
  const inspect = page.getByRole("link", { name: "203.0.113.43" });
  await expect(inspect).toHaveAttribute(
    "href",
    /\/bans\/018f1234-5678-7000-8000-000000000101#current-deliveries$/,
  );
});

test("incidents show administrative rule hits and hypothetical bans", async ({
  lab,
  page,
}) => {
  lab.setIncidents({
    nextBeforeId: "018f1234-5678-7000-8000-000000000008",
    items: [
      {
        id: "018f1234-5678-7000-8000-000000000009",
        rule: "role-changes",
        eventKind: "admin",
        operationType: "CREATE",
        resourceType: "REALM_ROLE_MAPPING",
        realmId: "hq",
        groupBy: "realm",
        groupKey: "hq",
        count: 1,
        threshold: 1,
        window: "1m",
      },
      {
        id: "018f1234-5678-7000-8000-000000000008",
        rule: "brute-force",
        eventKind: "user",
        eventType: "LOGIN_ERROR",
        realmId: "hq",
        groupBy: "ip",
        groupKey: "203.0.113.42",
        count: 5,
        threshold: 5,
        window: "1m",
        observeOnly: true,
        banUntil: "2026-11-27T12:15:00Z",
      },
    ],
  });
  await signIn(lab, page);
  await page.goto(lab.url + "/incidents");
  await expect(
    page.getByRole("heading", { name: "Incidents", level: 1 }),
  ).toBeVisible();
  await expect(page.getByRole("link", { name: /^Refresh latest/ })).toHaveCount(
    1,
  );
  await expect(
    page.getByRole("link", { name: "Refresh latest incidents" }),
  ).toHaveAttribute("href", "/incidents");
  await expect(page.locator("table")).toContainText(
    "CREATE REALM_ROLE_MAPPING",
  );
  await expect(page.locator("table")).toContainText("Hypothetical ban");
  await expect(page.getByRole("link", { name: "Next page" })).toHaveAttribute(
    "href",
    "/incidents?before-id=018f1234-5678-7000-8000-000000000008",
  );
});

test("notification deliveries expose failed sends safely", async ({
  lab,
  page,
}) => {
  lab.setNotifications({
    items: [
      {
        id: "018f1234-5678-7000-8000-000000000007",
        kind: "incident",
        occurrenceId: "018f1234-5678-7000-8000-000000000009",
        destination: "slack-security",
        status: "exhausted",
        attempts: 3,
        lastError: "<script>alert(1)</script>",
      },
    ],
  });
  lab.setNotificationAttempts({
    items: [
      {
        number: 3,
        completedAt: "2026-11-27T12:00:00Z",
        error: "receiver unavailable",
      },
    ],
  });
  await signIn(lab, page);
  await page.getByRole("link", { name: "Deliveries", exact: true }).first().click();
  await page
    .getByRole("navigation", { name: "Delivery views" })
    .getByRole("link", { name: "Notifications", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Notifications" }),
  ).toBeVisible();
  await expect(page.getByRole("link", { name: /^Refresh latest/ })).toHaveCount(
    1,
  );
  await expect(
    page.getByRole("link", { name: "Refresh latest notification deliveries" }),
  ).toHaveAttribute("href", "/notifications");
  await expect(
    page.getByRole("button", { name: "Retry notification" }),
  ).toBeVisible();
  await page.getByText("Last provider error").click();
  await expect(page.locator("table")).toContainText(
    "<script>alert(1)</script>",
  );
  expect(await page.locator("table script").count()).toBe(0);
  await page.getByRole("link", { name: "View attempts" }).click();
  await expect(
    page.getByRole("heading", { name: "Notification attempts" }),
  ).toBeVisible();
  await expect(page.getByRole("link", { name: /^Refresh latest/ })).toHaveCount(
    1,
  );
  await expect(
    page.getByRole("link", { name: "Refresh latest notification attempts" }),
  ).toHaveAttribute(
    "href",
    "/notifications/018f1234-5678-7000-8000-000000000007/attempts",
  );
  await expect(page.locator("table")).toContainText("receiver unavailable");
});

test("ban filters and activity pages retain the selected Keycloak decision", async ({
  lab,
  page,
}) => {
  const id = "018f1234-5678-7000-8000-000000000101";
  const decision = {
    id,
    ipAddress: "203.0.113.42",
    state: "banned",
    revision: 1,
  };
  const summary = {
    decision,
    state: "active",
    enforcement: "retrying",
    incident: {
      realmId: "hq",
      rule: "brute-force",
      eventType: "LOGIN_ERROR",
      clientId: "portal",
      userId: "operator-42",
      count: 5,
      threshold: 5,
      window: "1m",
    },
  };
  const first = { items: [summary], page: 1 };
  lab.managementReads.set("/bans?page=1&state=overview", first);
  lab.managementReads.set("/bans?page=1&q=portal&state=overview", first);
  lab.managementReads.set("/bans?page=1&q=portal&state=all", {
    ...first,
    nextPage: 2,
  });
  lab.managementReads.set("/bans?page=2&q=portal&state=all", {
    ...first,
    page: 2,
  });
  lab.managementReads.set("/bans/" + id, summary);
  lab.setHistoryPages([{ decision }]);
  const event = {
    kind: "incident",
    action: "brute-force",
    decisionId: id,
    ipAddress: decision.ipAddress,
    detail: "LOGIN_ERROR · hq",
  };
  lab.managementReads.set("/reviews/" + id + "?page=1", {
    ban: summary,
    timeline: { items: [event], page: 1, nextPage: 2 },
  });
  lab.managementReads.set("/reviews/" + id + "?page=2", {
    ban: summary,
    timeline: {
      items: [
        { kind: "notification", action: "delivered", destination: "audit" },
      ],
      page: 2,
    },
  });
  await signIn(lab, page);
  await page.locator("#search-ban").fill("portal");
  await page.locator("#search-ban").press("Enter");
  await expect(page).toHaveURL(/q=portal$/);
  await page.locator("#state").selectOption("all");
  await page.getByRole("link", { name: "Next page" }).click();
  await expect(page.locator("#search-ban")).toHaveValue("portal");
  await expect(page.locator("#state")).toHaveValue("all");
  await expect(
    page.getByRole("link", { name: "View deliveries for " + decision.ipAddress }),
  ).toHaveAttribute("href", "/bans/" + id + "#current-deliveries");
  await page.getByRole("link", { name: decision.ipAddress, exact: true }).click();
  const review = page.getByRole("dialog", { name: "Record details" });
  await expect(review).toContainText("operator-42");
  await expect(review).toContainText("LOGIN_ERROR");
  await review.getByRole("button", { name: "Release ban" }).click();
  await expect(review.getByText("Release scope")).toBeVisible();
  await page.keyboard.press("Escape");
  await review.getByRole("button", { name: "History" }).click();
  await review.getByRole("button", { name: "Notifications" }).click();
  await expect(review.locator("[data-empty]")).toBeVisible();
  await review.getByRole("button", { name: "Incidents" }).click();
  await review.locator("summary").click();
  await expect(review.locator(".review-info")).toContainText("LOGIN_ERROR");
  await review.getByRole("button", { name: "All", exact: true }).click();
  await review.getByRole("link", { name: "Next page" }).click();
  await expect(review.locator("[data-category=notifications]")).toContainText("audit");
  await page.keyboard.press("Escape");
  await expect(review).toBeHidden();
  await expect(page.locator("#search-ban")).toHaveValue("portal");
  await expect(page).toHaveURL(/page=2/);
});

test("Configuration shows rule routing and manual defaults without edit controls", async ({
  lab,
  page,
}) => {
  lab.managementReads.set("/configuration", {
    rules: [
      {
        name: "admin-audit",
        kind: "admin",
        operations: ["CREATE", "UPDATE"],
        resources: ["USER"],
        successOnly: true,
        groupBy: "realm",
        threshold: 1,
        window: "1m",
        notify: ["audit"],
      },
    ],
    destinations: {
      observeOnly: true,
      items: [
        { name: "edge", role: "enforcement", provider: "cloudflare" },
        { name: "audit", role: "notification", provider: "webhook" },
      ],
      defaults: { destinations: ["edge"], notify: [] },
    },
  });

  await signIn(lab, page);
  await page
    .getByRole("link", { name: "Configuration", exact: true })
    .first()
    .click();

  const main = page.getByRole("main");
  await expect(main).toContainText("Observe only");
  const rule = main.getByRole("row").filter({ hasText: "admin-audit" });
  await expect(rule).toContainText("CREATE, UPDATE");
  await expect(rule).toContainText("Success only");
  await expect(rule).toContainText("audit");
  await expect(
    main.getByRole("row").filter({ hasText: "cloudflare" }),
  ).toContainText("Yes");
  await expect(
    main.getByRole("row").filter({ hasText: "webhook" }),
  ).toContainText("No");
  await expect(main.locator("table :is(input, select, button)")).toHaveCount(0);
});

test("maintenance confirmation keeps the selected operation", async ({ lab, page }) => {
  await signIn(lab, page);
  await page.goto(lab.url + "/system");
  await page.getByRole("link", { name: "Manage tasks" }).click();
  await expect(page).toHaveURL(/system\/maintenance$/);
  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: "Run database cleanup" }).click();
  await expect(dialog).toContainText("Remove expired observations");
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await page.getByRole("button", { name: "Run SQLite optimization" }).click();
  await expect(dialog).toContainText("Refresh SQLite query statistics");
  await page.route("**/system/optimize", (route) => route.fulfill({ status: 204 }));
  const submitted = page.waitForRequest((request) =>
    request.method() === "POST" && request.url().endsWith("/system/optimize"),
  );
  await dialog.getByRole("button", { name: "Run now" }).click();
  await submitted;
});
