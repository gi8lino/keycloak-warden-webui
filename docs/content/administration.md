# Administration

After sign-in, Warden Web UI presents the current state of Warden through its administrative API. It does not edit Warden's rule or destination YAML configuration.

See the [screenshot gallery](screenshots.md) for examples of the administration pages.

## Active bans and history

The **Active bans** dashboard lists ten current decisions per page. Use **Next page** to continue and **Refresh** to return to the beginning. The count describes the displayed page, not the total. This is a live listing: bans added before the current position appear after refreshing. Open a decision to inspect its IP address, state, revision, independent ban sources, and desired state, expiry, revision and acknowledgement status per destination. A pending acknowledgement indicates that Warden has not yet confirmed delivery of the current revision; it is not proof of enforcement by the destination.

The **Delivery history** section groups completed attempts by revision and destination, with the newest attempts first. Expand **Failure details** to inspect a provider error. Pending, retrying, delivered, exhausted, and superseded states are shown alongside acknowledgement and next-retry times when available.

Use **Older history** and **Newer history** to browse pages. Navigation retains the starting revision; **Refresh latest** includes newer revisions and returns to the history section. Current acknowledgement summaries remain separate from historical attempts and include destinations with current progress even if none has ever acknowledged a revision; these show a dash for the acknowledged revision. Current delivery status comes from the separate current-deliveries snapshot, not the bounded history page. If current progress is unavailable, the UI shows **not acknowledged** rather than guessing whether it is retrying. Warden may omit older attempts within a group; the UI labels these omissions. Attempt durations are not available from the API.

## Global ban history and delivery overview

The **Ban history** navigation entry shows effective decision revisions recorded in
Warden's append-only audit journal, including releases and extensions. Filter by exact IP
address or desired state and page through the results. Each event includes its UTC commit
time, cause, and the source reasons recorded at that revision.

The separate **Enforcement** navigation entry displays the current revision of every decision/destination pair, not just active bans. Filter by delivery status or destination to find `retrying` and `exhausted` enforcement deliveries, including release requests that were not accepted. The **Inspect decision** link opens the decision details and delivery history. Enforcement deliveries apply or release bans; notifications inform recipients independently.

Both lists are queried through Warden's authenticated API; WebUI does not retain a second
copy of Warden's audit data. Pagination is bounded and newer revisions can shift the
results until the operator refreshes. Warden's retention cleanup can also remove old
history and fully resolved decisions. A bookmarked decision or timeline may then return
404; a later ban of the same IP uses a new decision ID.

## Incidents and notifications

**Incidents** lists recorded detection rule threshold hits. Filter by rule name or user/admin event kind. Each entry includes the aggregation key, count, threshold and window, event metadata and requested ban expiry if present. Observe-only requests are labelled hypothetical. A decision link appears only when Warden provides a decision reference. Incidents do not imply successful remote enforcement.

**Notifications** lists independent incident, manual-ban, manual-release and ban-expired webhook deliveries, including status, completed attempt count, retry deadline, last error and completion time. Open **View attempts** to inspect completed sends. Occurrence IDs and kinds are shown even if the original incident has expired. Both views use Warden's cursor pagination; **Refresh latest** preserves incident filters and **Older results** loads the next page.

Use **Retry notification** for exhausted deliveries. Warden decides eligibility and verifies the destination identity; a queued request is not an acknowledgement. WebUI supplies the authenticated administrator's local account name, not a browser-provided actor. Earlier attempts remain recorded. Configuration and all delivery state belong to Warden, not the WebUI database.

## Create and release bans

Create a manual ban by entering an IP address, a positive duration (for example `15m` or `1h`), a nonempty reason, and one or more enforcement destinations. Notification recipients are optional. The defaults and available choices come from Warden’s authenticated destination catalog. Unchecking all notification recipients suppresses notifications for that action. The request is sent to Warden's administrator API; Web UI does not write enforcement records directly.

Use **Release ban sources** to release all active sources or only selected enforcement destinations. Unselected destinations retain their sources, expiry, and desired revisions. This can also release a ban that was created automatically. Warden persists the new desired state and handles destination delivery.

## User administration

Open **User administration** to review administrator accounts, local credentials, and external identity mappings and enable or disable accounts. Additional password-based administrators can only be created when local sign-in is available. The first (founder) account cannot be disabled; administrators cannot disable their own account through the UI. Each account has administrator-level access rather than a separate per-role permission set.

For OIDC or trusted proxy mode, eligible external identities without an approved mapping can appear under **Pending sign-ins**. When automatic registration is disabled, you can approve that verified subject by creating a passwordless account or linking an existing enabled account. When enabled, new eligible subjects are normally provisioned automatically; explicitly unlinked identities still require approval. After approval, ask the user to sign in again. Linked identities are scoped to the active provider; unlinking a subject removes its access and invalidates sessions associated with the mapping.

For local accounts, the user menu provides **Preferences** and **Sign out**. Local password changes are offered when local password authentication is available. For recovery scenarios under external authentication, see [Authentication](authentication.md).

## Personalization

Each account can save a theme under **Preferences → Appearance**. See [Themes](themes.md) for built-in palettes and custom theme overrides.
