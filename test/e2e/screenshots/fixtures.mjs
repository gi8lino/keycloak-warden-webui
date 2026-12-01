// Fixed fictional data for documentation, using only documentation IP ranges.
export const decisionID = "018f1234-5678-7000-8000-000000000105";
const secondID = "018f1234-5678-7000-8000-000000000106";
const releasedID = "018f1234-5678-7000-8000-000000000107";
const at = "2026-11-24T12:00:00Z";
const last = "2026-11-24T12:00:10Z";
const next = "2026-11-24T12:00:30Z";
const expiresAt = "2026-11-24T13:00:00Z";
const startedAt = "2026-11-24T08:00:00Z";
const automatic = {
  kind: "automatic", destination: "cloudflare.edge",
  expiresAt: "2026-11-24T12:12:00Z",
  reason: "brute-force",
};
const manual = { kind: "manual", destination: "cloudflare.edge", expiresAt, reason: "Security investigation" };

// Populate the shared loopback API fixture without contacting a real Warden instance.
export function populate(lab) {
  const decision = {
    id: decisionID,
    ipAddress: "203.0.113.42",
    revision: 2,
    state: "banned",
    expiresAt,
  };
  const second = {
    id: secondID,
    ipAddress: "198.51.100.17",
    revision: 1,
    state: "banned",
    expiresAt,
  };
  const released = {
    id: releasedID,
    ipAddress: "192.0.2.81",
    revision: 2,
    state: "unbanned",
    expiresAt: "0001-01-01T00:00:00Z",
  };
  const delivered = {
    destination: "cloudflare.edge",
    revision: 2,
    desiredState: "banned",
    status: "delivered",
    acknowledgedAt: last,
    attempts: [{ number: 1, at: last, outcome: "succeeded" }],
  };
  const retrying = {
    destination: "webhook.firewall",
    revision: 2,
    desiredState: "banned",
    status: "retrying",
    nextAttemptAt: next,
    attempts: [
      {
        number: 1,
        at: last,
        outcome: "failed",
        error: "webhook HTTP 503: Service Unavailable",
      },
    ],
  };
  const record = {
    decision,
    sources: [automatic, manual],
    deliveries: [{ destination: "cloudflare.edge", desiredRevision: 2, state: "banned", acknowledgedRevision: 2 }],
    currentDeliveries: [delivered, retrying],
    deliveryHistory: [delivered, retrying],
    historyPage: 1,
  };

  lab.setActiveBans([
    record,
    {
      decision: second,
      sources: [manual],
      deliveries: [{ destination: "cloudflare.edge", desiredRevision: 1, state: "banned", acknowledgedRevision: 1 }],
    },
  ]);
  lab.setHistoryPages([record]);

  lab.setDecisionRevisions({
    page: 1,
    items: [
      revision(released, "release", at, []),
      revision(decision, "manual", "2026-11-24T11:59:00Z", [automatic, manual]),
      revision(second, "manual", "2026-11-24T11:58:00Z", [manual]),
      revision(
        { ...decision, revision: 1, expiresAt: automatic.expiresAt },
        "automatic",
        "2026-11-24T11:57:00Z",
        [automatic],
      ),
    ],
  });

  lab.setDeliveryHealth([
    {
      destination: "cloudflare.edge",
      pending: 0,
      retrying: 0,
      exhausted: 1,
      failedUnbans: 1,
      exhaustedUnbans: 1,
      delivered: 2,
    },
    {
      destination: "webhook.firewall",
      pending: 1,
      retrying: 1,
      exhausted: 0,
      failedUnbans: 0,
      exhaustedUnbans: 0,
      delivered: 1,
    },
  ]);
  lab.setDeliveryOverview({
    page: 1,
    items: [
      {
        ...overview(released, "cloudflare.edge", "exhausted", 1, 3),
        lastError: "Cloudflare HTTP 503: Service Unavailable",
        lastAttemptAt: last,
      },
      overview(released, "webhook.firewall", "delivered", 2, 1),
      overview(decision, "cloudflare.edge", "delivered", 2, 1),
      {
        ...overview(decision, "webhook.firewall", "retrying", 0, 1),
        nextAttemptAt: next,
        lastError: retrying.attempts[0].error,
      },
      overview(second, "cloudflare.edge", "delivered", 1, 1),
      overview(second, "webhook.firewall", "pending", 0, 0),
    ],
  });

  lab.setIncidents({
    items: [
      {
        ...incident(103, "role-changes"),
        eventKind: "admin",
        operationType: "CREATE",
        resourceType: "REALM_ROLE_MAPPING",
        groupBy: "realm",
        groupKey: "production",
        count: 1,
        threshold: 1,
        window: "1m",
      },
      {
        ...incident(102, "distributed-attack"),
        eventKind: "user",
        eventType: "LOGIN_ERROR",
        groupBy: "user-id",
        groupKey: "demo-account",
        identityRealm: "production",
        distinct: "ip",
        count: 10,
        threshold: 10,
        window: "5m",
      },
      {
        ...incident(101, "brute-force"),
        eventKind: "user",
        eventType: "LOGIN_ERROR",
        groupBy: "ip",
        groupKey: decision.ipAddress,
        at: "2026-11-24T11:57:00Z",
        eventAt: "2026-11-24T11:57:00Z",
        ipAddress: decision.ipAddress,
        count: 5,
        threshold: 5,
        window: "1m",
        banUntil: automatic.expiresAt,
        effectiveBanUntil: automatic.expiresAt,
        decisionId: decision.id,
        decisionRevision: 1,
      },
    ],
  });

  lab.setNotifications({
    items: [
      {
        id: "018f1234-5678-7000-8000-000000000203",
        kind: "incident",
        occurrenceId: "018f1234-5678-7000-8000-000000000103",
        destination: "msteams-operations",
        status: "exhausted",
        attempts: 3,
        lastAttemptAt: last,
        completedAt: last,
        lastError: "webhook HTTP 503: Service Unavailable",
      },
      {
        id: "018f1234-5678-7000-8000-000000000202",
        kind: "incident",
        occurrenceId: "018f1234-5678-7000-8000-000000000102",
        destination: "slack-security",
        status: "retrying",
        attempts: 1,
        lastAttemptAt: last,
        nextAt: next,
        lastError: "webhook HTTP 429: Too Many Requests",
      },
      {
        id: "018f1234-5678-7000-8000-000000000201",
        kind: "incident",
        occurrenceId: "018f1234-5678-7000-8000-000000000101",
        destination: "slack-security",
        status: "delivered",
        attempts: 1,
        lastAttemptAt: last,
        completedAt: last,
      },
    ],
  });
  lab.setNotificationAttempts({
    items: [
      {
        number: 3,
        completedAt: last,
        error: "webhook HTTP 503: Service Unavailable",
      },
      {
        number: 2,
        completedAt: at,
        error: "webhook HTTP 503: Service Unavailable",
      },
      {
        number: 1,
        completedAt: "2026-11-24T11:59:30Z",
        error: "webhook HTTP 503: Service Unavailable",
      },
    ],
  });

  const task = {
    running: false,
    lastAttemptAt: startedAt,
    lastSuccessAt: startedAt,
  };
  const maintenance = {
    state: "idle",
    startedAt,
    pruneInterval: "24h0m0s",
    optimizeInterval: "24h0m0s",
    observationRetention: "24h0m0s",
    incidentRetention: "720h0m0s",
    prune: task,
    optimize: task,
  };
  lab.setMaintenance(maintenance);
  lab.setWorkers({
    enforcement: {
      state: "idle",
      startedAt,
      activeBans: 2,
      pendingDeliveries: 1,
      retryingDeliveries: 1,
      exhaustedDeliveries: 1,
      nextDeadline: next,
      lastAttemptAt: last,
    },
    notifications: {
      runtime: { state: "idle", startedAt },
      delivered: 1,
      pendingDeliveries: 0,
      retryingDeliveries: 1,
      exhaustedDeliveries: 1,
      nextDeadline: next,
      lastAttemptAt: last,
    },
    maintenance,
  });
}

function revision(decision, cause, changedAt, sources) {
  return {
    decisionId: decision.id,
    ipAddress: decision.ipAddress,
    revision: decision.revision,
    state: decision.state,
    expiresAt: decision.expiresAt,
    cause,
    changedAt,
    sources,
  };
}

function overview(
  decision,
  destination,
  status,
  acknowledgedRevision,
  attemptCount,
) {
  return {
    decisionId: decision.id,
    ipAddress: decision.ipAddress,
    revision: decision.revision,
    desiredState: decision.state,
    destination,
    status,
    acknowledgedRevision,
    attemptCount,
    changedAt: at,
  };
}

function incident(id, rule) {
  return {
    id: `018f1234-5678-7000-8000-${String(id).padStart(12, "0")}`,
    rule,
    realmId: "production",
    source: "keycloak",
    eventId: `demo-${id}`,
    at,
    eventAt: at,
  };
}
