# Changelog

## [Unreleased]

## [0.4.0] - 2027-01-01

- Copy the setup code from a private Portainer console that stays open. Logs explain where to find it and keep the code private.
- Open server shared folders from multiple drives, see why a path is blocked and download the complete YAML if copying fails.
- Apply limits to selected drives in one save. Choose whether to include timing and the warning switch. A stale selection or failed write leaves every drive unchanged.
- Check a newly typed ntfy topic with the eye button. The experimental [Tasker project](docs/TASKER.md) supports separate sounds, quiet hours and morning reminders on Android.
- [Upgrade both services together](docs/GUIDE.md#upgrading-an-earlier-install) after backing up stopped state, keys and configuration. Database schema 2 and the named volumes stay the same. To roll back, restore the matching backup and both previous images.

## [0.4.0-rc.1] - 2027-01-01

Local candidate for testing. No stable image change.

- Keep the private Portainer setup console open while copying the setup code. Logs explain how to find it.
- Find server shares from multiple drives, see why a folder is blocked and download a verified full stack when copying is unavailable.
- Apply warning limits to selected drives in one save. Choose whether to include timing and the warning switch. A failed validation or write leaves the group unchanged.
- Show a newly typed ntfy topic on demand. Try [optional Android sounds](docs/TASKER.md) with separate topic groups and quiet hours.
- Keep the [verified stable installer](README.md#portainer) for existing users. The candidate uses the same named volumes and database schema. Back up stopped state, keys and configuration before changing images. Restore the matching backup and previous images together to roll back.

## [0.3.0] - 2026-12-31

- Review, edit and remove extra system folders in the dashboard. Copy the full Portainer YAML for a matching standard stack, or copy reader entries for a custom installation. New folders need a read-only share and a stack update.
- See how much of a folder total is outside the visible results. Keep the last report open while scanning and expand **Recent activity** when you need the details.
- Review warning limits, ntfy destinations and download decisions with clearer controls. An interrupted save or sign-in needs an explicit retry.
- For a fresh Linux installation, check image availability and use the [0.3.0 Portainer stack](docs/releases/0.3.0/compose.yaml). To [upgrade](docs/GUIDE.md#upgrading-an-earlier-install), back up the stopped stack and keys, keep your settings and change only the image versions. Update both services together when using the reader. SQLite stays at schema 2. Restore the matching backup, configuration and previous images together to roll back.

## [0.3.0-rc.1] - 2026-12-30

First 0.3 candidate for testing. The [public installer](README.md#portainer) stays on 0.2.2. See the [candidate guide](docs/GUIDE.md#testing-030-rc1) for a separate test installation.

- See which drives are ready during setup. Choose drives now or decide later. Find optional rule review under **Low-space warnings** and sign-in help under **Can’t sign in?**
- Retry an interrupted sign-in or account setup without sending your details twice. Stale drive selections close when setup changes in another tab.
- Find held downloads and uncertain commands first in **Connections**. **Disable all** stays available during edits. Open a client’s current mode to see the other choices.
- Incomplete checks hide unverified budgets and restart controls. If a command reply is lost, check the client before trying again.
- See which ntfy alerts are enabled, disabled or muted by drive rules. Review the drives and events for each topic and send a test without changing its settings.
- Changing the ntfy server clears any topic and token you just entered. Reopen an outdated edit before saving if a drive returns or a connection changes.
- See GB estimates below each percentage and check the timing at a glance. **Save rules** opens any section with an invalid entry and focuses the field.
- With warnings off, see the scan pause and restart limits. Review or change them without turning alerts on. Unsaved changes stay visible if a save cannot be confirmed.
- **Manage drives** now counts only available selections. **Close** discards your picks. **Monitor selected** applies them.
- Confirm a stop separately from renaming or replacing a drive. Retry the storage reader and review changed drives without leaving the dialog.
- Review the system drive’s extra shared folders, edit the list and copy changes for Portainer. Confirm a matching standard stack to copy the full YAML. Custom setups get instructions for the reader alone.
- Start or cancel a scan above the results. Keep reading the last report while a new scan runs.
- See how much of a folder’s total is missing from its visible rows. Partial scans and saved detail limits now appear beside the totals.
- See the latest event and time at a glance. Expand **Recent activity** for details. Current drive problems stay visible at the top.
- Keep a selected reading and comparison when a refresh briefly leaves one point on the chart.
- Expand sections with a consistent arrow and larger tap targets. Drive and notification summaries put status below the label. Folder sizes stay aligned as you explore.
- Keep open sections and keyboard focus during refreshes. Switching drives or receiving a new scan closes the previous file list.

**Storage access.** The website prepares YAML for review. Only an administrator updating the stack can share more folders. Check paths before granting read-only access. Folder scans cover shared locations only.

**Upgrades.** SQLite stays at schema 2. Disable download protection, stop the stack and [back up the volume and keys](docs/GUIDE.md#backup-and-recovery). Keep the same project, volumes, drive IDs, mounts and setup method. Update both images together if using the reader. To roll back, stop the candidate and restore the matching backup, previous configuration and images together.

## [0.2.2] - 2026-12-29

- Preview percentage limits in GB. Review why a scan paused even when low-space alerts are off.
- See which folders a report covers and when you can scan again. The website can prepare read-only entries for extra data folders. Adding them still requires a stack update.
- See which drives can send ntfy alerts when another drive on the same topic is missing. Check saved settings and history after an update.
- For a fresh install, check image availability and use the [Portainer stack](docs/releases/0.2.2/compose.yaml). To [upgrade](docs/GUIDE.md#upgrading-an-earlier-install), back up the stopped stack and keys, keep the same volumes and update both images together if using the reader. SQLite stays at schema 2.

## [0.2.2-rc.1] - 2026-12-29

- Show the storage amounts that percentage limits represent while editing drive rules.
- Explain paused scans and let the owner review limits without turning on alerts.
- Separate reported folder sizes from overall drive usage. Show when scans are ready and help Portainer users add read-only shares to their existing standard stack.
- Show how to enable reader scans before offering extra folder shares.
- Keep muted warning links visible when another drive goes missing from an ntfy topic. Offer Enable once all assigned drives are monitored again.
- Check your settings after an update, even if your account still works. [Testing and upgrade notes](docs/GUIDE.md#testing-022-rc1) cover stopped backups and rollback. SQLite stays at schema 2.

## [0.2.1] - 2026-12-28

- For a fresh installation, paste the [Portainer stack](docs/releases/0.2.1/compose.yaml) once. Claim the first account with a private file or interactive console code. Choose drives and optional warnings in the browser. Review the shared folders and use a trusted network.
- Recover eligible local drives after a reader restart. When the evidence changes, review the original drive or monitor a replacement separately. Folder access requires consent. The system drive shows only eligible shared folders.
- See scan progress, open subfolders, select several locations and compare completed scans. A failed save keeps the last saved selection. Uncertain mount identity hides stale results.
- Route ntfy alerts to up to eight named topics, test saved destinations and edit drive choices without retyping private values. Keep or replace qBittorrent and SABnzbd credentials. Changing the server or account requires new credentials.
- **Upgrading from 0.2.0 or 0.2.1-rc.1?** [Back up the stopped installation and keys](docs/GUIDE.md#upgrading-an-earlier-install). Keep your existing project, mounts, volume and drive IDs. Change the image version on both services if using the reader. SQLite stays at schema 2. Restore the matching stopped backup, configuration and old image together to roll back.
- The application matches [the verified candidate](docs/EVIDENCE.md#021-release-candidate) apart from the version.

## [0.2.1-rc.1] - 2026-12-28

This release candidate is for testing. Check [Docker Hub tags](https://hub.docker.com/r/nicxx2/diskbeacon/tags) before pulling it. The stable installation remains on 0.2.0.

### Setup and drive monitoring

- Start a fresh Linux installation with one Portainer stack. Claim the first account with a short-lived private setup file or console code. Choose a server name, drives and optional warnings on the website, or decide later. Existing installations keep their configuration and state.
- See available drives first and get guidance when the reader is offline or a location needs access. Drive choices save independently of the server name.
- Recheck selected drives when the reader returns. Eligible local ext4 and XFS mounts can recover automatically after a Docker bind changes. **Review drive** opens the affected monitor when identity needs confirmation.
- Keep a replacement separate when its mount details match the original but its device generation changed. **Monitor as new** starts fresh. If the identity check alone becomes unavailable, retry without losing the saved settings.

### Files and connections

- Find **What’s using space?** on Overview. Allow scans of eligible drives or shared folders, open subfolders and save several choices. See progress during long scans and size changes for matching files in two complete reports.
- Keep the last saved selection and comparison after a failed save. Show an incomplete report with its time and drive ID, and pause scans until the private store is available again.
- Give ntfy destinations display names and choose drives and events for each. Test a saved topic, pause it or edit alert choices without retyping private details. Existing website alerts keep their settings.
- Edit qBittorrent and SABnzbd connections with **Keep** or **Replace**, test and save. Changing the server or account requires fresh credentials. A slow test leaves other connections available.

### Safety and upgrades

- Verify each scan’s mount boundaries independently. Unrelated hidden locations no longer block a verified share. Conflicts stop scans. Reports expire when the mount becomes uncertain. A changed binding requires fresh scan consent. Turning scans off clears the saved selection and report.
- Keep command review available after a restart or mapping change. Block client changes while a download decision or command is unresolved.
- Preserve unexpected files in the private setup volume. Ignore late setup file reads after clearing a code. Reject a reused release output folder that still contains files.
- **Upgrading from 0.2.0?** [Back up the stopped installation](docs/GUIDE.md#upgrading-an-earlier-install) including keys. Keep the existing stack, mounts and IDs. Update both image versions together if using the reader. SQLite stays at schema 2. Earlier builds may reject new settings. Restore the matching stopped backup, configuration and previous image together to roll back.

## [0.2.0] - 2026-12-26

### Set up storage from your browser

- Start a [new Portainer stack](docs/GUIDE.md#automatic-discovery-in-portainer) with one copy and paste. Name your server, select mounted drives and choose warnings for each one. Review new storage under shared locations, even if the dashboard was closed.
- Explore large folders and files in a scan. Compare points on the free-space graph, with up to a year of recorded daily highs and lows.
- Set up ntfy, qBittorrent or SABnzbd in **Connections**. New download connections start in monitor-only mode. Control requires verified mappings and separate approval. See [download protection](docs/PROTECTION.md) for shared space and manual pauses.
- **Upgrading from 0.1.0 or RC1?** Disable protection, let pending commands finish and [back up stopped state](docs/GUIDE.md#upgrading-an-earlier-install) including keys. Keep your existing project, volumes, drive IDs, mounts and settings. Verify unmarked drives before the first start. Change only the image version, on both services if using the reader. To roll back, restore your matching backup and previous image. SQLite stays at schema 2.
- The application matches RC1 apart from its version. This release updates the setup page and installation guide. Host discovery requires the separate Linux reader. Folder scans cover shared local data only. Network shares are capacity-only.

## [0.2.0-rc.1] - 2026-12-26

This is a release candidate. Keep a stopped backup of the entire private state directory, including connection keys, plus your current configuration and image. Keep the project, state volume, drive IDs and paths on upgrade. Check unmarked drives before the first start. No new database schema is required. Roll back with the previous image and its matching backup.

### Installation

- Prepare [one-drive](docs/releases/0.2.0-rc.1/compose.one-drive.yaml) and [two-drive](docs/releases/0.2.0-rc.1/compose.two-drives.yaml) examples and a version-pinned [offline Portainer builder](docs/releases/0.2.0-rc.1/portainer.html). Verify the image is published before using these files. Existing stacks retain their settings.
- Host discovery needs the separate read-only reader on standalone Linux. New mounts outside the shared locations need a stack change. System scans cover shared data only. Remote shares support capacity monitoring only. No discovered drive grants permission to control a download.
- Back up website credentials with the encryption key. Discovery notices identify locations for review and cannot prove drive identity. Physical hardware and independent security and accessibility reviews remain open.

### Added

- Review new storage from Overview even after the browser was closed. Monitor, ignore or defer it for 24 hours. An optional website ntfy alert announces new locations without including their names.
- Expand a folder in the latest scan to see saved subfolders and large files. Nested detail stays in memory. Compare any two saved chart readings and jump to a recorded low or high.
- Explore [available space over time](docs/GUIDE.md#capacity-history-in-02). Tap, click or use the keyboard to inspect a saved reading. Compare a day or week of changes and up to 365 days of recorded lows and highs. The longer record grows after upgrading.

- [Reconnect a moved drive](docs/GUIDE.md#reconnecting-a-drive) from Manage drives when the original filesystem can be checked. Keep its saved name, rules and history after confirmation. A replacement starts quietly with its own records. A brief disconnect can no longer bring back an old capacity reading.

- Set up [optional connections in the website](docs/GUIDE.md#website-setup-in-02). Pick ntfy drives and events, send a test, and connect qBittorrent or SABnzbd individually or together. Keep server-managed entries and manual pauses. Saving a download client starts in monitor-only mode.

- Add [NAS and custom storage locations](docs/GUIDE.md#nas-and-custom-locations) to the offline stack builder. Scan a local data drive, all shared data on the system drive or selected folders. A changed selection requires review. Network drives stay capacity-only.
- Recognise Docker network and cgroup namespaces without losing the drive list. Pick up newly mounted storage under shared folders in the development stack. Docker can refresh the reader while the dashboard stays online. Enable optional [manual folder scans](docs/GUIDE.md#adding-drives-after-setup) per local data drive to see large folders and the ten largest measured files.

- Start a fresh [Portainer stack](docs/GUIDE.md#automatic-discovery-in-portainer) with an offline browser setup page. Choose eligible mounted filesystems on the website without typing drive paths. An isolated reader checks the system drive and shared storage. Drives that need more access remain visible for review.
- Choose [low-space warnings](docs/GUIDE.md#low-space-warnings) separately for each drive during setup or in Rules. A drive added through the website starts with capacity and history. Existing drives keep their warnings. Outages, scan safety and download protection remain independent.
- Choose drives during setup or from **Overview → Manage drives** in installations with discovery enabled. Monitor several at once, rename them or stop and resume with saved rules and history. Ignore other drives until needed. Changed mounts need review. Drive selection alone starts local capacity monitoring. Add alerts and folder access separately.
- Optionally [discover storage](docs/GUIDE.md#storage-discovery-in-02) under a dedicated folder. Review other visible mounts in Overview and refresh the list without scanning files. Existing installations remain unchanged. Monitoring starts only after an administrator chooses a drive or configures it at startup.
- After account creation, review your server name and monitored storage in one optional step. Open the dashboard or review existing drive rules. Interrupted setup resumes after sign-in. Returning installations keep their usual dashboard.
- Select the server name in the dashboard to rename it without editing Compose or restarting. Restore the configured name at any time. Existing installations keep their configured name until an administrator changes it.

### Fixes

- Count smaller downloads that pass an older job on either constrained drive. A single start counts once even if it uses both. Oversized files leave the queue open.
- Discard invalid future readings after a clock correction, including when free space matches the earlier reading. The corrected history now survives a restart.

- Correct GB limits on a resized, verified drive even when the previous recovery limit now exceeds capacity. Reject outdated website edits and keep the original rules if a combined save fails.
- Require an accepted ntfy test message for new alert connections. A failed retry clears the earlier test result.
- Keep active protection, existing holds and staged files when a second download connection fails validation. A successful client change still disarms protection.
- Check unmarked drive identity across restarts. Hide previous readings and block scans and rule changes when storage no longer matches. [Check the original paths before upgrading](docs/GUIDE.md#upgrading-an-earlier-install).
- Show shared download estimates as uncertain for all affected active writers, regardless of client order.
- Support drive IDs such as `constructor` in charts and folder results. Explain incomplete scans and why a critical drive cannot start a scan.

### Development checks

- Exercise populated single-drive and multi-drive installations on private temporary storage. Check sign-in, saved thresholds, folder results, capacity history and a disconnected drive across restarts.

## [0.1.0] - 2026-12-24

### DiskBeacon for Linux

- Monitor available space, inodes and folder growth. Add ntfy alerts independently of download clients. The one-drive Docker configuration is read-only for monitored storage.
- qBittorrent and SABnzbd controls remain optional and experimental. Keep client safeguards enabled and start with a dry run. [Automatic recovery](docs/PROTECTION.md#private-automatic-recovery) requires dedicated clients and exclusive control.
- **Upgrade from 0.1.0-rc.1** with the same project, account, configuration, state volume and schema 2 database. No migration or password reset is required. Disable protection and back up the stopped service first. Sign in again after restarting, verify mounts and queues, then review holds before rearming.
- **Rollback** uses the original version and an independent restore of the [matching stopped backup](docs/GUIDE.md#backup-and-recovery). Do not point an older build at live state.
- **Qualification limits** include emulated ARM64, pending physical NAS and Portainer testing, independent security and hands-on accessibility reviews, and signed build provenance. Keep the dashboard on loopback or use a trusted tunnel. See [hardware testing](docs/QUALIFICATION.md) and [security and accessibility](docs/SECURITY-ACCESSIBILITY.md).

### Installation and release tooling

- Start with a published Docker image in Compose, Portainer and both quick starts. Set only the storage path. The local build instructions moved to the setup guide.
- Distinguish Docker Hub sign-in, registry authentication, policy checks and upload failures in release logs. Keep server text and credentials private.
- Correct the Docker Hub organization login instructions and catch personal tokens with the known prefix before contacting Docker.
- Check public AMD64 and ARM64 pulls on separate runners. Both must match the verified index, platform and version before stable promotion.

## [0.1.0-rc.1] - 2026-12-23

### First release candidate

- Start with a read-only storage dashboard, capacity and inode alerts, folder comparisons and optional ntfy notifications. No download client is required.
- Try shared or separate download budgets with qBittorrent and SABnzbd. Control stays off by default. Ordinary native pauses still need individual confirmation to restart. Automatic recovery is experimental and requires [exclusive control](docs/PROTECTION.md#private-automatic-recovery).
- **Before upgrading from the audited development build**, disable protection and back up the stopped service. Keep the same configuration, volume and schema 2 database. This candidate adds no new migration or credential requirement. Older builds have [additional compatibility checks](docs/GUIDE.md#upgrading-an-earlier-install).
- **Rollback** by restoring the prior build with a separate copy of its matching [stopped backup](docs/GUIDE.md#backup-and-recovery). Check drives and outstanding holds before rearming.
- **Limits** include observation-only Docker binds in the quick start, unverified native ARM64 and physical NAS behaviour, and outstanding independent security and accessibility reviews. Keep the dashboard on loopback or use a trusted tunnel. See [the release checklist](docs/PRE-RELEASE.md#release-decision).

### Protection and release checks

- Shorten feedback on pushes and pull requests. Weekly, manual and release checks retain the full browser, download, endurance and Docker suites.
- Pin the standalone README’s guides and screenshots to the matching Git tag. Check the version shown in the dashboard against the build.

- Block new starts and restarts on shared storage when either queue has incomplete job identities. Recheck capacity after recovery. Treat inconsistent torrent progress as unknown and reject ambiguous SABnzbd default paths.
- Check every prior release tag and recheck the stable image behind `latest` before promotion. Reject conflicting registry replies and ambiguous changelog headings. Clarified the two approvals for solo maintainers.

- Fixed the Ubuntu 24.04 CI setup for private network and mount tests. Browser scans now use their own test filesystem so low space on the runner cannot hide the scan control. The application, configuration and database are unchanged.

- Separate **Auto queue** from experimental **Auto pause & resume** for isolated, exclusively controlled headless clients. Added session-only recovery checks, per-job overrides and regression coverage for repeated manual pauses. Existing configurations stay manual for native restarts. See [the setup and limitations](docs/PROTECTION.md#private-automatic-recovery).

### Added

- Optional [Docker Hub Compose template](compose.hub.yaml) for nicxx2/diskbeacon. The local quick start still builds from source.
- Disabled-by-default tag publishing with separate stable promotion, verified two-platform image artifacts, release-specific installation copy and simulated registry tests. No release has been published by this change.

- Apache License 2.0 for DiskBeacon, contribution and private reporting guides, issue templates and a reproducible source-only archive check. The local image includes the licence and the inventory records it.
- Regression tests for long alert outages, concurrent tabs, lost replies, repeated arrivals on shared drives and three simulated years of restarts and recovery.

- An explicit **Clear unmatched exclusions** action when the list is full and protection is off. DiskBeacon checks each saved queue twice before updating local records. The test suite now replays a year of hourly storage changes and 13 application reopens.

- Page through download estimates and protection decisions in groups of 100. The dashboard keeps your place during updates and moves back if the queue shrinks.

- Phase 12 [pre-release audit](docs/PRE-RELEASE.md), private Docker backup and restore instructions and a fresh-build comparison for both Linux architectures. The image now includes third-party notices and the offline inventory records primary licence identifiers.

- Phase 11 security and accessibility review with browser checks for Chromium, Firefox and WebKit. New regressions cover credential paths, approval expiry, request validation, sign-out across tabs, keyboard focus and contrast.

- Phase 10 private hardware rehearsal with ARM64 guest interruption, ext4 quota limits on two virtual disks, NFSv4 outage and recovery, process suspension, previous-build upgrade and backup rollback. New checks compare both local Docker images with their standalone Linux binaries and create a local OCI layout and component inventory.

- Phase 9 tests cover a million-file scan during repeated storage faults, sustained paired downloads during lost readings, a 15-minute idle budget, ten simulated days of SQLite history and a busy-queue allocation check.
- Phase 8 offline transfer lab with a local BitTorrent peer, synthetic NNTP articles, real PAR2 recovery and 7-Zip extraction. Test partial files, competing writes, concurrent progress, cancelled waiting items and damage beyond repair.
- A processing notice explains why a client can be waiting when its download queue is empty.

- Phase 7 plans temporary and final drives together for qBittorrent and SABnzbd. See the [split profile](protection.split.example.json). Drive-level budgets identify the shortfall. After three confirmed bypasses an older job can receive two minutes of priority on a busy drive.
- Optional per-job repair and unpack estimates for trusted SABnzbd queues. Added pinned qBittorrent 5.1.4 and SABnzbd 4.5.5 lab profiles and all mixed-version pairs.
- Phase 6 recovery receipts, explicit reattachment, verified independent drive controls and Docker mount checks. See [the protection upgrade guide](docs/PROTECTION.md) before enabling commands. Direct Docker binds stay observation-only.
- Restart checks using both isolated clients, abrupt process exit, SQLite page exhaustion and Linux mount detachment in private namespaces.
- Local privacy checks and a mandatory review of outgoing files, Git history, identities and release artefacts before public sharing.
- Opt-in protection for qBittorrent 5.0.4 and SABnzbd 4.5.3 together or separately. Shared capacity planning, dry run, individual holds, exclusions and master disable.
- Automatic admission for trusted pending descriptors, individual confirmed restarts, bounded SQLite action history and manual review after ambiguous commands.
- Paired offline client tests with synthetic jobs and a real seeder, descriptor fuzzing and a browser demonstration.
- First-run setup with local proof, a single administrator, salted password verification and a stopped-server recovery command.
- One-drive Docker and Portainer setup with a private named volume, optional display names and a single required storage path.
- Screenshot gallery, administration guide and Docker Hub drafts. Automated checks compare Compose examples and enforce both description limits.
- Linux storage dashboard with embedded local assets, responsive light and dark themes, inode checks, reserve accounting, last-good readings, identity and timeout controls.
- Private administrator sessions, loopback-only stateless mode, per-volume rules, SQLite incidents and bounded capacity history.
- On-demand metadata analysis with cancellation, partial results and comparable folder changes.
- Optional ntfy alerts and experimental read-only client estimates. Client commands are off by default.
- Local Docker build, Compose example, private trial launcher and an offline review page generator.
- Regression checks for storage safety, HTTP sessions, UI behaviour, the admission planner, release numbering and state recovery.

### Changed

- Reject scalar JSON nulls in startup configuration. Omit unused properties or supply explicit values. Use only one maintenance operation and one state directory per invocation. New accounts retain a one-way fingerprint of their random setup code to prevent its reuse during recovery. Schema 2 stays compatible. Read the [upgrade notes](docs/GUIDE.md#upgrading-an-earlier-install) before switching builds.

- [Check existing credentials before upgrading](docs/GUIDE.md#upgrading-an-earlier-install). Setup and provider files must be direct regular files outside monitored paths. Configuration and request objects require distinct fields. Browser origins must match the HTTP listener.

- Calculate each client route once per decision, size result lists for active jobs and reuse the mount escape decoder. Keep fresh storage checks on every command.
- The earlier login key now works only for initial account creation. Setup upgrades SQLite to schema 2. Back up state before upgrading and keep the original mounts using [compose.config.yaml](compose.config.yaml). See [upgrade and rollback instructions](docs/GUIDE.md#upgrading-an-earlier-install).

### Fixed

- Keep scan baseline tests independent of runner free space. Verify that critical byte or inode readings still block scans.
- Block Docker Hub personal and organisation tokens in public source and reject changes to the reviewed third-party notices pending a fresh attribution review.
- Run private recovery tests on isolated loopback in both coverage and race checks. Unrelated traffic on the runner can no longer invalidate these checks. The application still withholds automatic recovery on unexplained access.

- Replace pending ntfy notifications per drive and invalidate older retries when a new incident arrives or the saved connection changes.
- Cancel a pending command if another client sharing temporary or final storage loses its approved credentials before dispatch.
- Reject nested private paths in the source checks and provide the matching Debian security archive link and checksum for the certificate source.

- A backwards clock adjustment could block folder scans for hours. Hide results dated in the future, accept a fresh scan and compare only strictly increasing timestamps. Keep the usual five-second cooldown.
- Hide **Exclude** and **Keep paused** when all 4,096 exclusions are used. A stale click now explains the limit. A manual restart that cannot be recorded disarms protection without sending a command. Never remove an exclusion automatically.

- Keep the dashboard locked while disconnected. Refresh status and drive readings around an open form. Close the rules editor if the selected drive disappears so another drive cannot receive the draft.
- Refresh queue decisions during incomplete connection checks. Keep **Disable all** available for active modes and show jobs with unknown space requirements on their configured drives.
- Discard unfinished file choices on sign-out, connection loss, observed disarm or receipt removal. A delayed file read can no longer submit after sign-out.

- Recover an interrupted first sign-in with a read-only dashboard retry. Preserve spaces in the offline reset example, refuse known setup codes as reset passwords and prevent ambiguous commands from disclosing a code or modifying an account.
- Require complete third-party texts and the reviewed CA bundle in both images. Reject stale binaries, oversized proposed version tags and disabled test assertions. Check that the README and Docker Hub build instructions supply the version label.

- A failed connection retest could leave a previous approval usable. A linked or special file could redirect or stall a credential read. Retests now clear previous approval first. Local reads are bounded.
- Sign-out hides private data immediately and reports an unconfirmed reply with a retry. Late dashboard results cannot restore a signed-out view. The HTTP-only cookie is scoped to the API.
- Keyboard focus survives dashboard refreshes. Setup and login expose a main landmark. Buttons identify the relevant client or job. Folder sorting, status announcements, field borders, critical text and chart contrast are clearer.

- The keyboard shortcut to skip navigation now appears only when the dashboard is available. Setup and sign-in no longer offer an unreachable destination.
- On narrow phones the decorative background could intercept taps on Scan folders and Drive rules. Both controls now receive taps directly.

- A virtual machine could lose an acknowledged settings change on abrupt shutdown. SQLite now syncs the journal directory on commit. Reopened connections retain the durability and timeout settings.
- A missing or empty database alongside existing state could reopen first-run setup. Startup now checks integrity and refuses incomplete installations. Replacing the lock file no longer admits a second process. State replacement or truncation stops further writes once observed.
- The release rehearsal rejects a mismatched supplied predecessor, dates out of order and version strings that exceed the Docker tag length.

- A preflight request could accept an older read still in flight. DiskBeacon now waits for a check started after the request. Delayed responses cannot replace good data after a timeout. A stale gap or backward clock jump requires a fresh recovery wait. A sample received during dashboard refresh no longer appears stale.
- Interrupted folder scans keep the last completed comparison. Check for replacement of the root before accepting a result, honour cancellation and apply the retry delay to failed opens.
- Keep expired and future capacity points off the dashboard. Resume history after a clock correction.
- Separate the instrumented setup request from the two-second normal HTTP test budget. Keep the same password work, API assertions and production limits.

- A positive SABnzbd processing count now blocks admissions and restarts even if the visible history appears complete. Incomplete evidence blocks commands. Recovery timing restarts after processing.
- Allow a bounded extra read-back period when a newly submitted torrent checks existing data. Confirmation still requires the correct job and a verified state. No mutation is retried.

- Read-only estimates retain secondary destinations and add demands on a shared filesystem. Unknown job sizes keep every mount check. Storage route changes invalidate earlier recovery waits. The offline client test now waits for an observed seeder before admission checks.

- A missing drive returning critically full could suppress its alert. Losing a saved credential at startup could omit a writer from the shared budget.
- Invalidate old holds, block unverified destinations and require new samples before a live command.
- Count paused SABnzbd slots using the matched count, reserve the full possible copy of a partial NZB and charge live peers for work that a dry run can only simulate pausing.
- A code request during the first SQLite write now waits up to two seconds for the lock on each read.
- Suppressed duplicate incident notifications during recovery jitter.
- Refused indirect state paths that could place writable files inside a monitored directory.
