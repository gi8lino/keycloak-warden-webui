# Administration

Manage IP bans and administrator accounts in the Web UI. Review [rules and destinations](operations.md#read-only-configuration) under **Configuration**. To change them, edit Warden’s YAML configuration.

## Bans

**Bans** lists active, expired and released bans alongside recorded events. A recorded event has no retained ban. Search by address, rule, realm, client or user. Source, destination and delivery filters apply to bans. Warden filters before paging.

Select the paper plane icon at the end of a ban row to open its current deliveries and revision history. Expand a destination to compare its desired and acknowledged revisions. **History** combines decision changes, enforcement attempts, notifications and incidents. Use **Revisions** to inspect superseded deliveries and individual attempts. The destination selector filters the current page. A dash indicates unavailable data. Recorded events without a retained ban have no delivery shortcut.

Select a row to see the rule, Keycloak context, destinations and timeline. Left and right arrows move between records on the current page. Escape closes the review without changing your search or scroll position. Warden groups events by their stored relationship, so a separate observation of the same address stays separate.

**Overview** shows the latest incident, active sources and current delivery state. Select **Release ban** to remove all sources or choose destinations. For an expired or released ban, **Ban again** opens a manual ban form for the same IP. Releasing an address leaves Keycloak accounts unchanged.

**History** lists decisions, source changes, enforcement attempts, notifications and incidents by UTC date. Filters apply to the current page. Expand an event to see the details Warden retained. Select **Retry** to queue an exhausted delivery for its current revision.

## Global ban history and delivery overview

Open `/ban-history` to see changes such as extensions and releases. Filter by exact IP address or desired state. Each revision shows the UTC commit time, cause and source reasons at the time of the change.

**Deliveries → Enforcement** shows the current revision for each decision and destination. Choose a status or destination to apply the filter immediately. Select a row to open its delivery history. A warning appears beside releases that exhausted their retries.

**Deliveries → Overview** shows current enforcement revisions and retained notifications. The totals cover all destinations. Expand either queue to see its next deadline and last attempt. Select a nonzero status count to view matching deliveries. Expand **Release failures** to inspect failed releases. Failed release counts open all deliveries for that destination. Exhausted release counts open all exhausted deliveries for that destination.

The Web UI reads both lists directly from Warden. New revisions can move results between pages. After cleanup removes a resolved decision, bookmarked links to it return 404. A later ban on the same IP gets a new decision ID.

## Incidents and notifications

The `/incidents` report shows when a rule reached its threshold. Filter by rule name or event kind (user or admin). Each incident shows the event, grouping key, count, threshold, time window and any requested ban expiry. Observe-only bans appear as hypothetical. If the incident links to a decision, open it to check whether the destination accepted the ban.

Open **Deliveries → Notifications** to check webhook deliveries for incidents, manual bans, releases and expirations. **View attempts** shows completed sends. Use the occurrence ID to identify a notification after the incident expires.

For an exhausted delivery, select **Retry notification**. Warden checks that the destination still matches and queues another attempt. Check the result in the attempt history.

## Create and release bans

On **Bans**, select **Add ban** in the upper right. In the dialog, enter an IP address, duration (such as `15m` or `1h`) and reason. Choose at least one enforcement destination. Clear the notification recipients to skip notifications for this action.

Use **Release ban sources** to release all active sources or only those at selected destinations. This also works for automatic bans. Other destinations keep their existing expiry and sources.

## User administration

All accounts have administrator access. Open **Users** to search by name or username, review linked identities or disable an account. Choose **New user** to create a local administrator. You cannot disable the first administrator or your own account. Creating a password-based account requires local sign-in.

For OIDC or trusted proxy sign-in, check **Pending sign-ins** for identities awaiting approval. Approve an identity by creating a passwordless account or linking it to an enabled account. Ask the user to sign in again.

Automatic registration creates accounts for eligible users. An identity you explicitly unlinked still needs approval. Links apply only to the active provider. Unlinking removes access through that identity and invalidates its sessions.

For local accounts, the user menu provides **Preferences** and **Sign out**. Local password changes are offered when local password authentication is available. For recovery scenarios under external authentication, see [Authentication](authentication.md).

## Personalization

Each account can save a theme under **Preferences → Appearance**. See [Themes](themes.md) for built-in palettes and custom theme overrides.
