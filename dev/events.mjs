import { createHmac, randomUUID } from "node:crypto";

const snitchSecret = "development-snitch-secret";

// Send the exact schema-v2 body authenticated by Snitch's timestamped HMAC.
export async function sendEvent(warden, kind, payload) {
  const now = new Date();
  const timestamp = String(Math.floor(now.getTime() / 1000));
  const body = JSON.stringify({
    schemaVersion: 2,
    id: randomUUID(),
    source: "keycloak",
    kind,
    timestamp: now.toISOString(),
    [kind]: payload,
  });
  const signature = createHmac("sha256", snitchSecret)
    .update(`${timestamp}.${body}`)
    .digest("hex");
  const response = await fetch(`${warden}/events`, {
    method: "POST",
    redirect: "error",
    headers: {
      "Content-Type": "application/json",
      "X-Snitch-Timestamp": timestamp,
      "X-Snitch-Signature": `v1=${signature}`,
    },
    body,
    signal: AbortSignal.timeout(10_000),
  });
  if (response.status !== 204)
    throw new Error(
      `POST /events returned ${response.status}: ${await response.text()}`,
    );
}
