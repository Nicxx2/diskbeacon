# DiskBeacon · product specification

This document describes target behaviour. See [current scope](README.md) and [verification](docs/EVIDENCE.md) for what exists.

## Local first claim

The [development stack](compose.quickstart.yaml) requires independent administrator proof before any private dashboard data is available. The website may accept a private file or a manually copied console value. It may never fetch that file. Keep the pairing directory out of the reader, database and backups. Expire proof after 15 minutes or one use. Restarting an unclaimed service rotates it. An existing account always takes precedence. Preserve the legacy code file and offline verifier on their original profiles.

### Setup choices

The [one-stack installation](docs/quickstart.md) targets a fresh Linux installation on a trusted network. Preserve explicitly configured installations. Offer currently eligible drives without selecting any. Continue without a drive if access is limited or the reader is offline. Manage drives remains available after setup. Server names, warnings, scan consent and optional connections are independent decisions. A website choice cannot reveal storage outside the reader’s read-only mappings.

A private setup file selected in the browser may populate the claim field only while the same request and screen are current. Subsequent manual edits, including clearing the field, take precedence. Clear private setup details and server drafts when the session ends.

## Storage review in the 0.2 development build

Keep a private, bounded list of previously available locations. The initial inventory establishes a quiet baseline. Later arrivals allow an explicit choice in Manage drives. Never infer identity from that list. A saved reminder cannot alter permissions. Offer a separate opt-in ntfy event. Use existing read permissions for a bounded, in-memory folder explorer. Keep nested labels out of persistent reports. A selected branch cannot invoke a filesystem operation.

## Capacity history in the 0.2 development build

Offer 24 hours, seven days, 30 days and one year inside Capacity. Record actual changed observations at least 15 minutes apart. For longer ranges retain up to two time-stamped extrema per UTC day for today and the preceding 364 days. Never turn these samples into a claim of continuous availability, precise incident timing or a forecast. A history selection cannot affect live capacity, drive trust, alerts or download admission. Keep the detailed weekly API and the existing schema.

## Drive identity in the 0.2 development build

In the local 0.2.1 preview, distinguish a new container bind from a changed host mount. A replacement socket invalidates the inventory span. Recheck only previously selected monitors after a fresh list. Automatic rebinding requires a matching host mount and filesystem root, kernel boot, block device generation and unchanged reader evidence around a pinned read. Keep these private. A missing or ambiguous comparison requires review. If the boot and mount hint is unchanged, reject confirmation when saved generation evidence conflicts with a fresh reading. Allow a replacement to start separately even when every other mount field matches. If the only change is missing evidence, keep the original binding until a retry. Origins can legitimately differ after a reboot or a mount change. Never grant scans while rebinding. Discard old reports and persist the new binding atomically before switching workers.

Keep a website monitor tied to a verified filesystem root. Bind a reading to the uninterrupted visibility of that mount. After a gap show no previous capacity until a fresh check succeeds. On changed evidence, offer confirmation of the original or a fresh monitor. Permit an explicit move between visible locations only with sufficient matching evidence and no known conflicting monitor. Preserve consent boundaries across restarts. A filesystem comparison cannot establish the identity of physical hardware. Keep deployment-defined volumes and download routes under their own binding rules.

## Additional safety requirements

- Allow optional trusted NAS paths when generating a stack. Keep host root out of the reader. A system scan covers only explicitly shared data on the system filesystem. A data scan covers one verified local drive or selected top-level folders. Do not widen a stale selection. Reject hidden submount changes and compare only like scopes.

- Keep automatic access inside the initial Linux shares. Recheck a missing private bind before a throttled reader-only refresh. Never request elevation, change the container configuration or auto-enrol a new drive. Require explicit permission and a separate action for on-demand local folder totals and largest files. Accept only current opaque selectors. Never transfer scan permission to a replacement.

- Offer an optional Portainer installation with a networkless reader, a copyable local stack and an offline setup proof. Show eligible host filesystems after authentication. Distinguish inventory, verified capacity, folder access and client permissions. Capacity requires deliberate selection. Never infer drive hardware, independent pools or permanent ownership from mount names. Preserve an empty dashboard and allow setup without a reader response.

- Let an administrator monitor space without pressure notifications. Keep the actual storage state available to scan and download safety checks. Hide muted pressure in the attention count, preserve outage visibility and keep old incidents. Turning warnings on during an active low reading should alert once after fresh evidence. Start new website additions quiet and preserve prior behaviour for every existing monitor.

- With optional discovery enabled, authenticated administrators can select visible filesystem roots for local monitoring. Selection requires current mount evidence and a matching inventory revision. Keep web-managed monitors outside configured volume IDs and all client, scan and notification permissions. Unknown or changed identity hides previous readings and blocks rule edits. Stop preserves private data. Reuse requires confirmation and matching evidence. A replacement gets a new identity and default rules.

- Resolve a lost setup response with a fresh session read. Never retry account creation automatically. Reject positional CLI arguments, multiple state directories, mixed maintenance operations and null scalar configuration fields. Prevent offline password resets from reusing a known one-time setup code. Keep prior schema-2 accounts readable and never recreate missing proof during recovery.

- Keep setup and login private. Check the browser origin, isolate the session cookie to the API, and remove private labels, history and test results on sign-out. Explicitly warn when revocation is unconfirmed. Reject duplicate JSON fields and indirect credentials. Retesting a connection requires fresh approval even if a credential read fails.
- Require a dedicated local state directory with directory and file locking. Refuse incomplete or unknown state, verify database integrity on startup, and check directory, lock and database identity during operation. Treat observed loss or truncation as degraded until reviewed and restarted. Require durable rollback journal commits on all connections. A completely new empty volume cannot identify a previous installation on another mount.

- Monitor available inodes where meaningful. A zero-byte or inode limit may independently prevent writing. Treat unknown counts explicitly. Current inode limits are 5% warning, 2% critical and 7% recovery.
- Track available space independently of folder estimates. Bound history by time and count. Normal checks read no file contents. A timed-out filesystem call retains its single worker slot until it returns. Discard its result. The final storage check for a controlled command must begin after the refresh request. An overdue sample or clock rollback restarts the required recovery period.
- A wall clock correction cannot extend a folder scan cooldown. Hide future results. Only compare two complete scans of the same storage in strictly increasing time order.
- Preserve exclusions across restarts. Never use time or queue position to evict a user decision. At the limit, offer confirmed cleanup only with protection disabled. Preserve identities seen in either of two fresh checks per saved client. Any incomplete observation or approval change blocks cleanup.
- Keep state separate from monitored storage, including indirect paths. A read-only Docker bind cannot verify the writer or prove the current host mount. A mount root and operator marker are additional evidence only.
- Restrict automation to one designated controller per shared capacity pool. Merged branch space, snapshots, quotas, hidden writers and separate mount points require conservative planning. Require explicit proof for any ownership claim.
- Download protection is optional. Standalone monitoring, scanning, incidents and alerts must work with zero client connections. Explicitly opt in to an endpoint after testing. No automatic external actions during installation.

- The Docker quick start takes one existing folder as a read-only bind. The default UI requires local proof to create a single administrator. No default password or password environment variable. One-time code possession authorises initial setup only. Use username and password thereafter. Local password recovery requires the private state directory and a stopped instance. A key-only database becomes schema 2 when the administrator is created.

## The promise

An operator opens one local page, sees how much room each drive has left and learns what changed before a full disk brings services down. They can choose to receive a phone alert or let DiskBeacon hold downloads that will not fit. Someone running backups or a small VPS gets a complete product without a media server.

**Agreed scope** covers storage-first monitoring, a clean configurable web UI, self-hosted Docker deployment, per-server ntfy notifications, low-overhead folder analysis and optional selective download control. **Proposed engineering choices** below give Codex a starting point. Record changes to these defaults and keep user-facing promises intact.

## 1 · Storage without integrations

- One instance per Linux server. Give it a stable internal ID and an editable display name. Example names are Home NAS, Backup NAS and VPS. A shared ntfy topic must still identify the source. A central controller is optional future work.
- Show configured, visible filesystems. In Docker, the operator grants selected folders as read-only binds, one per storage target. Identify and group aliases of the same volume. Display the label, monitored path, capacity, used, available, percent, last good check, freshness and health. Never claim access to every physical drive. SMART diagnostics are outside the initial scope.
- Clearly separate missing, permission denied, timed out, stale, unexpected identity and unknown states from full storage. Show the previous sample and its age where available. Never fall back to a parent filesystem. A bind may remain pinned after a host unmount. If host identity cannot be verified, show that limitation and block automated starts. Offer an optional operator-managed marker or trusted mount inventory later. DiskBeacon never writes a marker to a monitored tree.
- Use writer-available bytes where known. Distinguish filesystem reserve, quota and bytes available to the monitoring identity. The read-only bind is intentional and does not prove the host writer sees a read-only filesystem. Use reliable writer-side evidence or indicate unknown. Warn if write access is lost when that can be detected safely.
- Per volume, configure warning, critical, recovery and polling. Offer absolute GB or percentage of capacity in a clearly labelled unit. Use one unit per rule set initially. Validate on both server and client. Reject negative, zero, non-finite, impossible, inverted and overflowing values. Present meaningful defaults for small disks as well as large ones.
- Suggested start is 10% warning, 5% critical, 12% recovery, 30-second checks and five minutes of continuously healthy samples before clearing. Use `critical < warning < recovery` and recovery no higher than capacity. Trigger at or below warning or critical. Clear at or above recovery after the dwell. Raw readings stay visible during recovery. Missing samples break the dwell. Notify on an escalation immediately. No repeated warning while the same incident remains open.
- Keep a bounded local incident history. Show what happened, when, the observed free space, which rule fired, actions taken and whether an alert was delivered. A local warning stays visible if notifications fail. Monitoring is useful without any outbound network access.

## 2 · Connections and ntfy

The local preview supports [private edits](docs/TESTING.md#021-phase-6) for website qBittorrent and SABnzbd connections. An existing credential can be reused only for the same verified server and account. Require the previous binding, validate the proposed mapping separately and keep the original service active until an explicit save. Replacing a credential never transfers control rights. Refuse changes during active protection, outstanding holds, queued submissions or unresolved commands. Preserve command review when a mapping is lost.

The local preview supports up to eight named website ntfy destinations. Each has a stable ID, an edit revision, its own drive and event filters, an enabled state and an independent delivery worker when active. The original encrypted entry remains valid. An unchanged edit keeps its private values on the server. Replacing the destination requires fresh values. Sending a test from a saved card never saves or enables a connection. Recheck uniqueness and drive binding on save. Cancel obsolete work and leave other destinations intact. See [topic checks](docs/TESTING.md#021-phase-5).

**0.2 Phase 8 scope.** The signed-in website can configure one ntfy, qBittorrent and SABnzbd service each. A service already supplied by deployment keeps its existing approval path. Support per-drive and per-event ntfy subscriptions for low space, critical space, unavailable and recovery, with the current server name. Templates, periodic reminders and extra event classes below remain future work. Preserve the existing storage permissions and require separate protection consent. A successful test never enables downloads or notifications by itself.

- The empty Connections page contains a short explanation and **Add connection**. Only this picker lists available services. Show only implemented adapters. Start with connection details and a **Test connection** action. Validate the endpoint, credentials and actual supported capabilities. A simple HTTP success or login page is insufficient.
- After verification show only the applicable settings and preview. Editing endpoint, credentials or identity invalidates the test. Save is explicit. Never enable writes as a side effect of testing. Support edit, retest, disable and disconnect. On loss of connectivity, show degraded status for that saved service, suspend its writes and leave storage monitoring running.
- ntfy works with an operator-supplied server, topic and optional authentication. Distinguish server reachability from permission to publish to a topic. For a required live test, make **Send test notification** a separate, clearly labelled action. An operator can customise the prefix, title, body, severity, thresholds, selected events, reminders and recovery notices. Use a short allowlist of template fields. Reject unsafe headers and unknown fields. Default to privacy-friendly messages without paths or job titles.
- Provide event types for warning, critical, missing, restored, recovered, service failure and optional hold/resume summaries. Deduplicate by server, volume, event state and destination, including across restart. Use bounded retries and backoff. Suppress stale events on recovery. Show the last delivery result. Sending a message must never block a disk check.

Example notifications on one topic, using synthetic data

> **[HOME] Data NVMe · Low space**
>
> 14 GB free of 1 TB. Critical limit 20 GB. Backups grew by 124 GB since the previous scan.

> **[BACKUP] Archive · Drive unavailable**
>
> Last verified 14 minutes ago. Check the mount before starting new writes.

> **[HOME] Data NVMe · Recovered**
>
> 170 GB free for 5 minutes. Two downloads resumed. One still needs more room.

Only include folder growth and actions when backed by actual observations.

## 3 · What is taking up space?

For the 0.2.1 explorer, list only immediate eligible directories on explicit request. A selector contains a parent-bound chain of up to five opaque IDs. A choice includes eligible descendants. Reject duplicate and overlapping roots. Reopen each chain beneath the same verified read-only root without links or mount crossings before, during and after work. Keep one bounded walk and one hard-link ledger across choices. Persist only the verified scope and opaque selection with the existing drive record. Never start a scan on grant, refresh or restart. A failed saved choice must never fall back to all folders. Revocation cancels the walk, discards results and clears the preference.

Compare matching displayed paths in complete reports with the same drive, selected roots and boundary. Keep nested details, file names and entry counts for in-progress scans in memory. Report partial coverage explicitly. Private progress messages are bounded, increasing counts and carry no names.

In the 0.2.1 preview, show the selected drive’s scan status even when it cannot be scanned. An administrator may enable on-demand scans within verified shares. Distinguish an unrelated ambiguous location from a missing or conflicting boundary inside the requested tree. The latter blocks access. Preserve global inventory limits for moves, refresh and notifications. Keep the system file capacity-only, reject truncated evidence and discard obsolete reports.

- Default to an on-demand scan. Keep capacity sampling independent. Optional scheduled or idle scans need explicit limits, cooldown and a documented idle signal. If the idle signal is unavailable, stay on demand.
- Show largest folders and biggest increases separately. Report snapshot timestamps, partial results, exclusions and unreadable counts. Provide bounded drill-down within allowed roots. Recheck the configured root at scan completion. Use comparable completed snapshots for differences. A cancelled, partial or failed scan must not replace the previous complete baseline. Only label a comparison “24h” when the sample ages justify it.
- Read file metadata only. Avoid following symlinks or crossing mount boundaries. Guard against path replacement while walking. Track allocated and logical sizes separately when useful. Handle hard links, sparse files and shared extents honestly. Fall back to an estimate or incomplete result when accounting is uncertain. Explain why folder totals can differ from filesystem usage.
- One worker by default, cancellable, with limits on rate, elapsed time, memory, retained entries and scan frequency. Pause or cancel during pressure. Never auto-delete, relocate, truncate or clean files. No whole-disk scans triggered by reloads or alerts.

## 4 · Optional download protection

The [current private control profile](docs/PROTECTION.md) supports automatic submission of new work held inside DiskBeacon and selective client pauses. Neither pinned client can prove who last paused a job. Standard native holds require individual confirmation. The experimental private option adds session-only recovery under [exclusive control](docs/PROTECTION.md#private-automatic-recovery), with a separate per-client opt-in and explicit veto. It cannot safely cover concurrent native control paths. The wider target below remains subject to those safety constraints. A private receipt can survive a restart, with no descriptor data or permission to submit it. Require fresh evidence before acting and suspend unverified container mounts. Shared failures must block new starts. Only explicitly independent, verified devices may isolate an outage.

- For separate roots budget the remaining working copy and full output, adding all alias demands. Charge explicit per-job working and output allowances for supported SABnzbd processing only. Never infer archive expansion. Unknown workers and active post-processing prevent starts. A change to either drive invalidates recovery. The bounded queue preference and exact supported combinations are described in [the protection guide](docs/PROTECTION.md).
- Support independent qBittorrent and SABnzbd connections on the same or different storage. Map their paths explicitly into monitored volumes. Include incomplete, completed, temporary, repair, unpack and destination space. Explain unsupported mappings. Never infer identity from path strings alone.
- Modes are monitor only, dry run, pause with manual resume, and pause with automatic resume. Keep manual and automatic modes opt-in per client and scope. Provide a master disable, per-job exclusion and a clear audit trail. Respect user-paused jobs, client-wide pauses, schedules, protected jobs and seeding.
- Treat SABnzbd’s post-processing count and visible history statuses independently. Missing counts cannot prove idleness. Keep all admissions and manual restarts blocked during processing and start fresh recovery checks afterwards. Extend verification of a new torrent only for its own initial data check, within the original action deadline.
- Keep evaluating newly arriving jobs while low. Prefer jobs that fit without starving the entire queue. Re-evaluate on progress, completion, reconnect, configuration changes and restart. Explain holds with the bytes needed, available budget and next check. Follow [the space policy](docs/SPACE-POLICY.md) for all decisions.
- No promise of perfect protection. Polling has a delay. A torrent may start before observation, extraction may use extra room, and other processes can write at any time. Show the last successful check and protection gaps. Preserve client-native safeguards. Require a supported start-paused workflow for strict admission control.
- Optional Radarr and Sonarr connections can later show root folders, import destinations and missing-library warnings. Default to read only. Automatic moves, rerouting and library edits are separate future decisions.

## 5 · Deployment and trust

Proposed design is a single Go binary with embedded local UI assets, a small HTTP API and SQLite in a persistent writable `/data` directory once settings are editable. Use explicit interfaces for clock, filesystem samples, persistence, notification delivery and client state. Keep the planner free of I/O. Use schema migrations, bounded retention, atomic writes and a documented backup/restore procedure. A state or journal write failure disables automation and surfaces a visible warning.

Target Linux AMD64 and ARM64, including Debian, OpenMediaVault and Compose stacks managed in Portainer. Provide one Compose example with read-only mounts, no automatic host-path creation, a non-root runtime, a read-only container filesystem, dropped capabilities, no Docker socket and an explicit state volume. Bind the host port to loopback by default. Keep health checks cheap and redacted. Document remote access separately. Avoid hard-coded paths, secrets, host-specific defaults and external runtime services.

Before allowing remote access or mutable settings, implement authentication and authorisation, safe session and CSRF handling, output escaping, bounded requests and a controlled setup path. Validate outbound destinations against explicitly configured services, support private LAN endpoints deliberately, verify TLS by default and prevent credentials from following redirects. Use secret files or supported secret references and redact everywhere. No credentials in example files, URLs rendered to the browser or exported logs.

## Open choices

DiskBeacon’s original work uses [Apache License 2.0](LICENSE). Retain [third-party notices](THIRD_PARTY_NOTICES.txt). The owner decides visibility, public support commitments and publication timing. Benchmark limits are provisional. Confirm client versions and their real capabilities before claiming support. Cross-host aggregation, forecasts, additional notification providers and alternate-disk routing are ideas for later review.
