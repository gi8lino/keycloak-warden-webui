import { sendEvent } from "./events.mjs";

const warden = `http://127.0.0.1:${process.env.DEV_WARDEN_PORT}`;
const token =
  process.env.WARDEN_WEBUI__WARDEN_ADMIN_TOKEN || "development-admin-token";
const samples = [
  ["Repeated login failures", "1h", ["receiver"]],
  ["Suspicious password reset", "4h", ["secondary"]],
  ["Credential stuffing", "12h", ["receiver", "secondary"]],
  ["Account review", "24h", ["receiver"]],
];

async function request(path, body) {
  const response = await fetch(warden + path, {
    method: body ? "POST" : "GET",
    redirect: "error",
    headers: {
      Authorization: `Bearer ${token}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(10_000),
  });
  if (!response.ok)
    throw new Error(
      `${path} returned ${response.status}: ${await response.text()}`,
    );
  return response.json();
}

async function activeAddresses() {
  const addresses = new Set();
  let number = 1;
  do {
    const page = await request("/bans?page=" + number);
    for (const { decision } of page.items) addresses.add(decision.ipAddress);
    number = page.nextPage;
  } while (number);
  return addresses;
}

async function seed() {
  const active = await activeAddresses();
  let created = 0;
  for (let i = 1; i <= 45; i++) {
    const ipAddress = `203.0.113.${i}`;
    if (active.has(ipAddress)) continue;

    // Two failed logins trigger the development brute-force rule.
    if (i % 2 === 1) {
      const login = {
        type: "LOGIN_ERROR",
        realmId: "demo",
        clientId: "portal",
        userId: `demo-${i}`,
        ipAddress,
        error: "invalid_user_credentials",
      };
      await sendEvent(warden, "user", login);
      await sendEvent(warden, "user", login);
    }
    const [reason, duration, destinations] = samples[(i - 1) % samples.length];
    await request("/bans", {
      ipAddress,
      reason,
      duration,
      destinations,
      notify: ["audit"],
    });
    created++;
  }
  console.log(
    `Added ${created} sample bans. Refresh Bans to browse the results.`,
  );
}

await seed().catch((error) => {
  console.error(error.message);
  process.exitCode = 1;
});
