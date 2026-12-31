import { expect } from "@playwright/test";
import {
  localPassword,
  providerPassword,
  setupToken,
  test,
} from "./fixtures.mjs";

test.describe.configure({ mode: "parallel", timeout: 180_000 });

// Provision the founder through the public first-run form in every mode.
async function setup(page, url) {
  await page.goto(url + "/setup");
  await page.getByLabel("Setup token").fill(setupToken);
  await page.getByLabel("Username").fill("founder");
  await page.locator("#setup-password").fill(localPassword);
  await page.getByLabel("Confirm password").fill(localPassword);
  await page.getByRole("button", { name: "Create administrator" }).click();
}

// Assert the session or proxy identity actually maps to the named local account.
async function expectFounder(page, url, mode = "Local authentication") {
  const response = await page.goto(url + "/admin/users");
  expect(response.status()).toBe(200);
  await expect(
    page.locator("summary:visible").filter({ hasText: "founder" }),
  ).toBeVisible();
  await expect(
    page
      .getByRole("table", { name: "Administrators" })
      .getByRole("row", { name: /founder/ }),
  ).toContainText("Initial administrator");
  await expect(page.getByText(mode, { exact: true })).toBeVisible();
  await page.goto(url + "/");
  await expect(page.getByText(mode, { exact: true })).toHaveCount(0);
  await page.goto(url + "/admin/users");
}

test("local password login, rejection, and logout", async ({ lab, page }) => {
  await lab.start("local");
  await setup(page, lab.url);
  await expectFounder(page, lab.url);
  const add = page.getByRole("link", { name: "New user" });
  await expect(add).toBeVisible();
  await add.click();
  const dialog = page.getByRole("dialog", { name: "New user" });
  await expect(dialog.getByLabel("Username")).toBeVisible();
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(dialog).toBeHidden();
  await expect(add).toBeFocused();
  await page.locator("summary:visible").filter({ hasText: "founder" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await page.goto(lab.url + "/admin/users");
  await expect(page).toHaveURL(lab.url + "/login");

  await page.getByLabel("Username").fill("founder");
  await page.getByLabel("Password").fill("wrong-password");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("alert")).toContainText(
    "Invalid username or password",
  );
  await page.getByLabel("Username").fill("founder");
  await page.getByLabel("Password").fill(localPassword);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expectFounder(page, lab.url);
});

test("trusted proxy requires the linked identity and administrator group", async ({
  lab,
  page,
}) => {
  await lab.start("proxy", [
    "--trusted-proxy-cidrs=127.0.0.1/32",
    "--local-login=true",
  ]);
  await setup(page, lab.url);
  const upstream = await lab.proxy("upstream-user", "warden-admins");
  expect((await page.goto(upstream + "/admin/users")).status()).toBe(403);

  await page.goto(lab.url + "/auth/local");
  await page.getByLabel("Username").fill("founder");
  await page.getByLabel("Password").fill(localPassword);
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.goto(lab.url + "/admin/users");
  const founderRow = page
    .getByRole("table", { name: "Pending sign-ins" })
    .getByRole("row", { name: /upstream-user/ });
  await founderRow
    .getByRole("combobox", { name: "Existing account for upstream-user" })
    .selectOption("founder");
  await founderRow.getByRole("button", { name: "Link account" }).click();
  await expect(page.getByText("No sign-ins awaiting approval.")).toBeVisible();
  await page.context().clearCookies();
  await expectFounder(page, upstream, "Trusted proxy authentication");

  const wrongGroup = await lab.proxy("upstream-user", "readers");
  await page.setExtraHTTPHeaders({ "X-Forwarded-Groups": "warden-admins" });
  expect((await page.goto(wrongGroup + "/admin/users")).status()).toBe(403);
  const unlinked = await lab.proxy("unknown", "warden-admins");
  expect((await page.goto(unlinked + "/admin/users")).status()).toBe(403);

  // Exercise browser form submissions at the configured origin with trusted loopback headers.
  await page.setExtraHTTPHeaders({
    "X-Forwarded-User": "upstream-user",
    "X-Forwarded-Groups": "warden-admins",
  });
  await page.goto(lab.url + "/admin/users");
  const identities = page.getByRole("table", {
    name: "Trusted proxy identities",
  });
  const pending = page.getByRole("table", { name: "Pending sign-ins" });
  await expect(
    identities.getByRole("row", { name: /upstream-user/ }),
  ).toContainText("founder");
  await expect(page.getByRole("link", { name: "New user" })).toBeVisible();
  const pendingRow = pending.getByRole("row", { name: /unknown/ });
  await pendingRow
    .getByRole("textbox", { name: "New account for unknown" })
    .fill("operator");
  await pendingRow.getByRole("button", { name: "Approve sign-in" }).click();
  await expect(
    page
      .getByRole("table", { name: "Administrators" })
      .getByRole("row", { name: /operator/ }),
  ).toContainText("No local password");
  await expect(identities.getByRole("row", { name: /unknown/ })).toContainText(
    "operator",
  );
  await expect(page.getByText("No sign-ins awaiting approval.")).toBeVisible();

  await identities
    .getByRole("row", { name: /unknown/ })
    .getByRole("button", { name: "Unlink" })
    .click();
  await expect(identities.getByRole("row", { name: /unknown/ })).toHaveCount(0);
});

test("OIDC authorization code login via Keycloak", async ({
  lab,
  page,
  browser,
}) => {
  const issuer = await lab.keycloak();
  await lab.start("oidc", [
    "--oidc-issuer=" + issuer,
    "--oidc-client-id=webui",
    "--oidc-client-secret=e2e-client-secret",
    "--oidc-session-secret=e2e-only-oidc-state-secret-32-characters",
    "--allow-user-registration=true",
    "--oidc-group-claim=groups",
  ]);
  await setup(page, lab.url);
  await page.getByRole("link", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL(
    new RegExp("/realms/warden-test/protocol/openid-connect/auth"),
  );
  expect(new URL(page.url()).searchParams.get("code_challenge_method")).toBe(
    "S256",
  );
  await keycloakLogin(page, "operator");
  await expect(page).toHaveURL(lab.url + "/");
  expect((await page.goto(lab.url + "/admin/users")).status()).toBe(200);
  await expect(
    page
      .getByRole("table", { name: "Administrators" })
      .getByRole("row", { name: /operator/ }),
  ).toContainText("No local password");
  await expect(
    page.getByText("OIDC authentication", { exact: true }),
  ).toBeVisible();

  await page.locator("summary:visible").filter({ hasText: "operator" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(
    page.getByRole("link", { name: "Continue", exact: true }),
  ).toBeVisible();
  expect(
    (
      await page.request.get(lab.url + "/admin/users", { maxRedirects: 0 })
    ).status(),
  ).toBe(303);

  const outsider = await browser.newContext();
  try {
    const denied = await outsider.newPage();
    await denied.goto(lab.url + "/admin/users");
    await keycloakLogin(denied, "visitor");
    await expect(
      denied.getByText(
        "OIDC authentication failed or administrator group missing.",
      ),
    ).toBeVisible();
    expect(
      (
        await outsider.request.get(lab.url + "/admin/users", {
          maxRedirects: 0,
        })
      ).status(),
    ).toBe(303);
  } finally {
    await outsider.close();
  }
});

// Use Keycloak's hosted login form so discovery, code exchange and token verification run normally.
async function keycloakLogin(page, username) {
  await page.locator("#username").fill(username);
  await page.locator("#password").fill(providerPassword);
  await page.locator("#kc-login").click();
}

test("proxy automatic registration and independent recovery login", async ({
  lab,
  page,
}) => {
  await lab.start("proxy", [
    "--trusted-proxy-cidrs=127.0.0.1/32",
    "--allow-user-registration=true",
    "--local-login=true",
  ]);
  await setup(page, lab.url);
  await page.context().clearCookies();

  // No trusted identity is available on the recovery URL.
  await page.goto(lab.url + "/auth/local");
  await page.getByLabel("Username").fill("founder");
  await page.getByLabel("Password").fill(localPassword);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expectFounder(page, lab.url, "Trusted proxy authentication");
  await expect(page.getByRole("link", { name: "New user" })).toBeVisible();
  await expect(
    page.getByText("Automatic registration: Enabled", { exact: false }),
  ).toBeVisible();
  await page.context().clearCookies();

  // An eligible external identity creates a passwordless account, not a local login.
  await page.setExtraHTTPHeaders({
    "X-Forwarded-User": "external-operator",
    "X-Forwarded-Groups": "warden-admins",
  });
  expect((await page.goto(lab.url + "/admin/users")).status()).toBe(200);
  await expect(
    page
      .getByRole("table", { name: "Administrators" })
      .getByRole("row", { name: /external-operator/ }),
  ).toContainText("No local password");
  await page.goto(lab.url + "/admin/users");
  await expect(
    page
      .getByRole("table", { name: "Administrators" })
      .getByRole("row", { name: /external-operator/ }),
  ).toHaveCount(1);

  await page.setExtraHTTPHeaders({});
  await page.goto(lab.url + "/auth/local");
  await page.getByLabel("Username").fill("external-operator");
  await page.getByLabel("Password").fill(localPassword);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("alert")).toContainText(
    "Invalid username or password",
  );
});

test("trusted proxy registration without administrator groups", async ({
  lab,
  page,
}) => {
  await lab.start("proxy", [
    "--trusted-proxy-cidrs=127.0.0.1/32",
    "--admin-groups=",
    "--allow-user-registration=true",
  ]);
  await setup(page, lab.url);
  await page.setExtraHTTPHeaders({ "X-Forwarded-User": "external-operator" });
  expect((await page.goto(lab.url + "/admin/users")).status()).toBe(200);
  await expect(
    page
      .getByRole("table", { name: "Administrators" })
      .getByRole("row", { name: /external-operator/ }),
  ).toContainText("No local password");
});
