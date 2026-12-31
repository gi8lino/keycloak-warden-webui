import { expect } from "@playwright/test";
import { localPassword, setupToken, test } from "./fixtures.mjs";

test("decision delivery history shows attempts and navigates pinned pages", async ({
  lab,
  page,
}) => {
  const decision = {
    id: "018f1234-5678-7000-8000-000000000104",
    ipAddress: "203.0.113.42",
    revision: 3,
    state: "unbanned",
  };
  const deliveries = [
    {
      destination: "slack",
      desiredRevision: 3,
      state: "unbanned",
      acknowledgedRevision: 2,
    },
  ];
  const currentDeliveries = [
    {
      destination: "slack",
      revision: 3,
      desiredState: "unbanned",
      status: "retrying",
      nextAttemptAt: "2026-11-24T12:15:00Z",
    },
    {
      destination: "other",
      revision: 3,
      desiredState: "unbanned",
      status: "exhausted",
    },
  ];
  lab.setHistoryPages([
    {
      decision,
      deliveries,
      currentDeliveries,
      sources: [],
      historyPage: 1,
      historyNextPage: 2,
      deliveryHistory: [
        {
          destination: "slack",
          revision: 3,
          desiredState: "unbanned",
          status: "retrying",
          nextAttemptAt: "2026-11-24T12:15:00Z",
          attempts: [
            {
              number: 1,
              at: "2026-11-24T12:00:00Z",
              outcome: "failed",
              error: "Slack: not_authed",
            },
            {
              number: 2,
              at: "2026-11-24T12:05:00Z",
              outcome: "failed",
              error: "<script>unsafe()</script>",
            },
          ],
        },
        {
          destination: "other",
          revision: 3,
          desiredState: "unbanned",
          status: "exhausted",
          attempts: [],
        },
      ],
    },
    {
      // Current state must come from the separate latest response, not this page.
      decision,
      deliveries,
      sources: [],
      historyPage: 2,
      deliveryHistory: [
        {
          destination: "slack",
          revision: 2,
          desiredState: "banned",
          status: "delivered",
          acknowledgedAt: "2026-11-24T11:00:00Z",
          attemptsTruncated: true,
          attempts: [
            { number: 4, at: "2026-11-24T11:00:00Z", outcome: "succeeded" },
          ],
        },
      ],
    },
  ]);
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

  await page.goto(lab.url + "/bans/018f1234-5678-7000-8000-000000000104");
  const history = page.locator("#delivery-history");
  await expect(page.getByRole("heading", { name: "History", exact: true })).toBeVisible();
  await expect(history).toBeVisible();
  await expect(history.getByRole("table")).toHaveCount(0);

  const current = page.locator("#current-deliveries");
  const unacknowledged = current.locator('[data-delivery-destination="other"]');
  await expect(
    page.getByRole("region", { name: "Decision summary" }),
  ).toContainText(/Revision\s*3/);
  await expect(page.locator("#sources")).toHaveCount(0);
  await expect(unacknowledged).toContainText("exhausted");
  await expect(current.getByRole("button", { name: "Retry release" })).toBeVisible();
  const slack = current.locator('[data-delivery-destination="slack"]');
  await expect(slack.locator(".attempt-count")).toHaveText("2");
  await slack.locator("summary").click();
  await slack.getByRole("link", { name: "View delivery history" }).click();
  const filter = page.getByLabel("Filter history by destination");
  await expect(filter).toHaveValue("slack");
  await expect(history.getByText("exhausted")).toBeHidden();
  await expect(history.getByText("retrying")).toBeVisible();
  await filter.selectOption("");
  await expect(history.getByText("exhausted")).toBeVisible();

  const attempts = history.locator('[data-history-target="slack"]');
  await attempts.locator("summary").click();
  await expect(attempts.getByRole("listitem").first()).toContainText("Attempt 2");
  await expect(attempts).toContainText("<script>unsafe()</script>");
  await expect(attempts.locator("script")).toHaveCount(0);
  await attempts.locator("summary").press("Enter");
  await expect(attempts.locator(".attempt-body")).toBeHidden();
  await page.screenshot({ path: "build/delivery-history-desktop.png" });

  await history.getByRole("link", { name: "Next page" }).click();
  await expect(page).toHaveURL(/delivery-page=2&through=3/);
  await expect(history).toContainText("Revision 2");
  // Historical pagination must not replace the latest current delivery state.
  await expect(unacknowledged).toContainText("exhausted");
  await expect(history).toContainText(
    "Older attempts in this group were omitted",
  );
  await expect(history.getByRole("link", { name: "Next page" })).toHaveCount(0);
  expect(lab.historyRequests).toContain(
    "?history-page=2&history-through-revision=3",
  );

  await page.setViewportSize({ width: 390, height: 844 });
  await expect(history).toBeVisible();
  await expect(current).toBeVisible();
  await history.getByRole("link", { name: "Previous page" }).click();
  await expect(history).toContainText("Revision 3");
  await history
    .getByRole("link", { name: "Refresh latest delivery history" })
    .click();
  await expect(page).toHaveURL(
    /\/bans\/018f1234-5678-7000-8000-000000000104\?delivery-page=1#delivery-history$/,
  );
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(
    390,
  );
  await page.screenshot({ path: "build/delivery-history-mobile.png" });
});
