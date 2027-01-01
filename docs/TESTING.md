# Tests that grow with the product

The 0.2.3 sections record the development phases for [0.3.0](GUIDE.md#diskbeacon-030). Check both the [candidate downloads](GUIDE.md#testing-030-rc1) and stable files against the renderer. For D43, run `test_candidate_installation_drift` while the public quick start uses an earlier stable image. Change a single candidate pin, public port or read-only flag. Also remove the source label, put the wrong version on both pages or change both pages together. Each edit must fail validation.

## 0.2.3 setup and recovery

Require U77 and U78 once each. Keep U11, U24–U27, U48, U55 and U61 and all prior dashboard, storage, connection and protection checks. Keep the 114 previous views and add six for a total of 120 per theme and width.

- U77 simulates an account save returning a server error with a JSON body. Check that the proof, username and both passwords clear. Retry must read the session without another claim. Open sign-in help without a request. Reject a login and check that the username remains and the password clears.
- U78 changes the server revision while a selected drive is waiting for confirmation. Close the outdated dialog and preserve the name draft until the user chooses the current name. Check eligible drives first, the three-row preview, remembered drives and no carried selection. Expire the session during completion and check for a clean sign-in screen without a repeated write.
- Test short passwords, interrupted claims, returning account help, stopped and ignored drives, stale names and expired sessions with keyboard navigation, both themes and all three browser engines. Verify that Enter from the name field chooses drives or opens the dashboard. Review rules only on explicit request.

## 0.2.3 download protection

Require U75 and U76 once each in the browser gate. Preserve U13–U17, A33–A37 and the disposable client, mount and transfer profiles. Keep the 108 earlier accessibility views. Add six for a total of 114 in each theme and width.

- U75 shows an automatic hold before a manual hold, a review and a waiting submission. Verify the source order is intact and that the browser never derives permission from display order. Test many holds, mode disclosure, focus after reordering, cancelled restarts, an exact veto token, missing budgets, incomplete checks, degraded state and the exclusion limit.
- U76 checks an incomplete lock record, the client, action and reason on a valid lock, cancelled review, a changed journal ID, a dropped response and refresh without replay. Disable protection during a connection edit. Keep the draft and clear the stop after disarming. Revoke editing and check that private controls disappear.

## 0.2.3 connections and ntfy

Require U73 and U74 exactly once alongside U19, U38, U45, U53, U54 and U60. Retain the 103 earlier accessibility views and check five more for a total of 108. Use synthetic destinations and intercept every connection request.

- U73 exercises a typed server change and silent autofill, cancellation, disabled and muted routes, rule changes during editing, a discovery-only subscription without assigned drives, required replacement and the eight-topic limit. Opening or inspecting a topic must never deliver a message.
- U74 checks explicit removal of missing assignments, validation in closed options, a test with an unknown outcome, changing a tested draft, stale revisions and a lost save reply. Return a missing drive during an edit, lose a saved test reply, disconnect a client in another session and revoke editing. Count requests and inspect their fields to exclude retries, secret echoes and approval reuse.

## 0.2.3 rules and safeguards

Require U71 and U72 exactly once alongside U12, U30, U56, U61 and the earlier warning and protection cases. Keep all 99 earlier accessibility views. Add open Timing, an invalid interval, an invalid threshold and GB mode for 103 views per theme, width and browser.

- U71 rejects missing, fractional, negative, out-of-order and over-capacity entries before sending anything. Collapse Timing over an invalid field, save and verify that it opens with the field focused. Check the timing bounds, unit changes, warning switch, exact combined payload and an unconfirmed reply. Retain the draft without retrying.
- U72 checks scan guidance with warnings off. Refresh capacity, lose a reading, degrade storage and change the revision during editing. Hide stale estimates and prevent an outdated save. Reload explicitly. Block a changed mount and allow correction of oversized GB limits on a verified reading. Check 100% recovery, one second of recovery wait, the longest check interval and read-only access.

## 0.2.3 drive management and recovery

Require U69 and U70 exactly once alongside U29 and the existing discovery, move and identity cases. Preserve the 95 earlier accessibility views. Add long drive selection, stop confirmation, offline reader dialog and changed drive list for 99 views per theme, width and browser.

- U69 uses a long list with a disabled first row. Check Select all, the exact count, reachable controls, scan consent reset and focus after Close. Preserve consent on an unchanged poll. Invalidate the choice on an inventory change even if the old revision returns. Submit only the explicit selection with the current revision. Never repeat an unconfirmed save.
- U70 keeps a name draft through polling. Opening stop or replacement sends no request. Verify the effects of stopping and independent confirmation of the original. Lose reader access during a decision without changing the revision. Check the retry cooldown, a pending check and a fresh review. Focus the matching drive. Simulate a lost reply after selecting a replacement. Verify only one explicit write and clear the dialog on access loss.


## 0.2.3 shared folders

Require U67 and U68 exactly once. Preserve these 95 accessibility views at both widths in each theme and engine. Test the narrowest screen with touch, keyboard, long entries and a denied clipboard. Keep U58 and the earlier scan picker.

- U67 opens the editor on request, preserves a draft across polling and checks edit, add, remove, undo, invalid pasted lines, unsafe paths and overlaps. Check focus after Escape, stale output and the exact request bodies.
- U68 compares the full result with the release template at the running and candidate versions, including zero and eight extras, spaces and the length limit. Verify separate confirmation, custom fallback, removal only, old reader, missing and malformed replies, changed inventory, rollback and late responses. No draft may enter storage or a request.
- S78 and S79 check the authenticated drive handler and simulated mount tables. Require both and F26/share-list under coverage and race detection. Verify revocation, stale revisions, restart, strict reply decoding, read-only state, unsupported binds, hidden mounts and changed source paths.
- Run `python3 -B scripts/mounts.py` for S80 in an isolated Linux mount namespace. Check the real read-only descriptor, writable source, symlink, duplicate bind with a new mount ID and a mixed set. Require this result exactly once.

Render the generated stacks with Docker Compose using synthetic paths. Compare each parsed document with the pinned standard stack after removing only the expected extra reader binds. Verify that every extra is read-only, mirrors the source under `/sources` and disables host path creation. Reopen after a failed update and after reverting the YAML. Confirm that only applied shares reappear.

## 0.2.3 folder reports and scanning

Require U65 and U66 exactly once each alongside the previous results. Keep the 93 earlier accessibility views per width, theme and engine, including a folder with limited detail and a partial report with known sizes.

U65 checks scope and action order, 200 GB in a parent with 4 GB of direct children, deeper descendants, an inconsistent child sum, unsafe integer sizes and changing drive use. Only the complete, consistent example can show 196 GB unlisted. Test skipped entries, text resembling markup, a time limit without skipped entries and a complete zero-byte folder. Partial reports must never show stale changes, an empty result or an unverified zero.

U66 exercises progress before and after the first count, the prior report, changing scope, a second busy drive, cooldown at five seconds, revoked access, read-only mode and cancellation. An explicit cancellation must target only the running drive and use the current revision. Inspecting results and refreshing must never issue a command.

## 0.2.3 overview and activity

Require U63 and U64 exactly once each alongside the previous results. Retain all 91 phase 2 accessibility views, including the expanded activity list and its earlier events.

U63 checks a gap and a rolling range that briefly contains one saved reading. Focus should return to the active range when the chart disappears. Keep the selected reading and comparison only while their timestamp, available bytes and capacity still match. Check that empty or corrected history cannot resurrect a selection.

U64 checks the latest recorded status and time with activity collapsed, including a recovery after a clock correction. Exercise zero, one, five and six events, long text, keyboard and touch, polling, switching drives and read-only access. Keep the current problem visible. Preserve focus when the earlier list disappears. Opening a list must never write or send a request.

## 0.2.3 menus and controls

U62 exercises touch, Enter, Space, polling, nested folders, long names, reduced motion and forced colours. Try both themes at 320, 390, 510, 511, 768, 1280 and 1440 px. The picker and desktop drive list must close the prior drive's details, even for reports with matching timestamps. A new report must close file names without closing unrelated measurement help. Server-wide discovery stays open across drive changes. Opening a section must never cause a write or an external request.

Require U62 exactly once alongside all previous results. Preserve the 89 phase 1 views, including a focused file list open alongside measurement details after a poll. Check each visible menu target, header button and link button at 44 px or larger.

## 0.2.2 usability checks

U61 covers the percentage preview, invalid input, cancelling edits, an empty range, a single reading, hidden locations and update guidance. Require U56 through U61 once each. Retain the 88 original accessibility views for every width, theme and engine.

U60 checks mixed ntfy routes, disabled and missing drives, muted pressure alerts, test acceptance, discovery and outage events. A rule shortcut opens the selected drive without saving or sending anything. Test a muted drive alongside a stopped watch. Preserve the shortcut on the active route and withhold Enable on a disabled one until the missing assignment returns or is removed. Distinguish an unavailable reading from a missing ID and a server-side review.

U59 follows a shared drive from ready to selected, scanning, cooldown, revoked and identity review. An active scan has progress and cancellation, never a setup action. Keep the explicit grant and folder calls checked by U51 and U52.

U58 compares the generated reader fragment byte for byte. Test invalid paths, a long paste, duplicates, overlaps in both directions, denied clipboard access and draft disposal on cancel and changed inventory. Reject unexpected requests and stored paths. Check the transition from no shares to each disabled reader option with a draft open. Clear both fields, hide the generator, retain setup guidance and check access again after recovery.

U57 compares a small shared-folder result with a large drive, a partial selection, 100 groups, stale capacity and an empty report. Show a distribution only when at least two groups have allocated bytes.

U56 opens a muted, critical drive, reviews limits and cancels without saving. Check free bytes, inode pressure, the latched warning boundary, recovery and the selected drive. Keep U18 and F06, F08 and F09 as independent regression tests for the underlying safeguards.

The full verification workflow runs the fixed, discovery and shared-storage idle checks concurrently in separate temporary directories. Wait for all three and fail the run if any one fails. Include the discovery fuzz target and validate the local Portainer stack alongside the ordinary Compose files.

## D41 · Release installation profiles

For the next installer, run `python3 -B -m unittest discover -s tests -p test_docs.py`. The release-copy test renders candidate and stable pages on both sides of 0.2.2. Only newer pages may offer the shared-folder editor. Check that the generated guide links open the right sections, the two image pins match and the private setup route is visible. Reject instructions that lose the same-stack warning, target the web service for reader binds or swap a gallery image.

Capture the embedded application with `BEACON_SCREENSHOTS` set to a new private directory outside the checkout. For U40, keep refresh enabled. The phone chart must retain its selected value and focus through capture. The chart test simulates replacement during scrolling, rejects a second failure and propagates an unrelated timeout. Review every proposed image for private data and stale controls before copying it into the gallery.

Require `test_release_discovery`, `test_stable_discovery_copy` and the existing public quick-start tests. Render a second time from the pinned pages. Check for duplicate instructions, preview labels and stale installation links. Run `scripts/docs.py` against the proposed release. Compare both services, their read-only mounts and the two manual drive examples with the source templates. Verify the setup page rejects a stale or unsafe image reference and renders the right reference for a new stack. Keep the random setup secret off the network and outside the YAML. Compare the candidate files with the actual staged bundle. Use standalone Docker Compose in an isolated Linux guest. Verify registration, new storage with the browser closed, manual selection and loss of a monitored mount. Real Portainer testing remains a separate check.

## Current baseline

Use the [preservation checklist](BASELINE.md) at every phase boundary. It includes the full local test matrix and the D28 procedure for comparing with a trusted 0.1.0 executable.

Use the local setup in [the guide](GUIDE.md#development) and run `python3 -B scripts/check.py` from the project root. This is mandatory for each phase. The checker validates required files and links, release metadata, Python fixtures, Go formatting, verified and tidy modules, vet, coverage, required passing scenario names, the race detector, a built binary version and Chromium with a real ephemeral HTTP server. A missing application or skipped Go test fails the gate. There is no starter success path.

| GitHub event | Required checks |
| --- | --- |
| Pull request or push to `main` | **Fast** · Complete local checker, reproducible source packaging, govulncheck, vet with all lab build tags, private mount lab and all three Compose validations. Use the runner's Chrome or Chromium, installing Chromium if absent |
| Sunday at 03:17 UTC, manual run or release tag push | **Full** · All fast checks plus Chromium, Firefox and WebKit with axe, timed fuzzing, both Linux builds, paired client tests, ordinary and sustained transfers, million-file and idle tests, Docker smoke and both image audits |

Only a tag push can stage a verified release artifact. A manual check on a tag validates its metadata without staging. When changing a client, storage or recovery behaviour, run the affected labs locally before pushing. Use [Actions](https://github.com/Nicxx2/diskbeacon/actions/workflows/ci.yml) to check which steps ran on a specific revision and review [the evidence log](EVIDENCE.md) before updating any status.

On the disposable GitHub runner, verify private user, network and mount namespaces before checkout. If Ubuntu restricts user namespaces, load an in-memory AppArmor profile for a dedicated root-owned copy of `unshare` accessible to the runner group. Keep the system binary and global policy unchanged. All tests run as the ordinary runner user. A failed probe stops the job. For local checks use a compatible Linux test environment as described in the guide.

### 0.2.1 phase 8

| ID | Required result |
| --- | --- |
| S76 | In a temporary setup directory, try a valid prior code with another file created before and after it. Reject a nonempty marker, directory, symlink or multiply linked marker. Preserve the old code on every rejection and rotate with a valid empty marker. |
| D44 | Stage synthetic candidate and stable two-platform layouts offline. Reject a file, nonempty directory or linked destination before writing. Compare two clean runs including the index digest, every checksum, inventory, README, Hub text, YAML and both image pins. |

Require `TestS76PairDirectory` and all seven subcases under coverage and race and `test_release_bundle_isolation` in the Python checker. D44 substitutes only the release metadata check for its fictional versions. Run the existing tag, approval, immutable-version, retry and stable promotion tests too. Compare the full local build with the previous release, then record any remaining independent or physical checks before proposing a release.

### 0.2.1 phase 7

| ID | Required result |
| --- | --- |
| U55 | At 320 pixels with touch and reduced motion, delay a setup file read. Enter a manual code, clear it and finish the read. The field stays empty. Expand the console instructions without sending data. Verify a single primary action, access-only and offline guidance, keyboard selection, long names, a fourth eligible drive, paused and ignored entries, focus across polls, reconnect, removal and session expiry. Lose the reply to **Decide later** and require exactly one server save with no automatic retry. No unexpected requests or automatic choices. |
| D43 | Compare the local quick start and the generated README, Hub page and stack for sample candidate and stable versions. Require one visible complete stack, two identical pins, exact commands, read-only grants, setup file and console fallback, port and prerequisites. Verify versioned images, links, upgrade path, manual downloads and collapsed alternatives. Reject missing assets, stale links, extra blocks, changed ports, weak permissions or missing ownership steps. Compare the candidate and stable stacks with their guide links. Before publication, require both public installation pages to retain the earlier stable image. Once the public pin advances, require the exact verified stack. Keep D05, D41 and D42. |

Require U55 once, `test_one_paste` and `test_quickstart_drift`. After publication check `test_public_quick_start` against the pinned two-service stack and `test_legacy_quick_start` against the frozen manual installer. The repository’s root `compose.yaml` retains the fixed-path profile for existing projects. Verify its image tag matches both services in the public stack. Retain all previous cases. At both widths in each theme check the additional console, unavailable reader, permission-only and empty discovery views for 84 per combination. Run all three engines with axe. Check keyboard, touch, zoom, stale saves and session changes. Record manual screen-reader and device checks separately. Repeat with a new mount while the site is closed, then a populated upgrade in a separate stack.

### 0.2.1 phase 6

| ID | Required result |
| --- | --- |
| C11 | Keep or replace each client credential. Preserve settings after restart and reject replay. |
| C12 | Reject different addresses, accounts, pins, redirects, stale revisions, mixed inputs, expired tests and another session. |
| C13 | Refuse save and disconnect with active modes, holds, staged work and pending or uncertain commands. Keep the controller generation unchanged. |
| C14 | Stall a client check. Reject a duplicate, open the other editor and read the dashboard. Cancel without approval. |
| C15 | Restart with a pending command and a changed mapping. Preserve review and allow removal only after acknowledgement. |
| C16 | Remove the original monitored drive after a successful test. Block reuse, including a save to a different drive. |
| U54 | Verify same-origin requests and redirect refusal. On a phone and desktop test Keep, Replace, changed identity, cancellation, explicit saving and the absence of saved secrets in browser storage. |
| A44 | Test and save edits using the saved credentials on both disposable clients in all eight version and layout combinations. Verify staging and monitor-only polling. |

Run C11–C16 and their subcases in both Go suites. Require U54 exactly once and exercise the six additional keyboard states in all three engines, both widths and both themes. Repeat the [full matrix](BASELINE.md#run-at-each-phase-boundary) including transfer and recovery tests. Reject unexpected commands, stale credentials and skipped or missing evidence.

### 0.2.1 phase 5

| ID | Required result |
| --- | --- |
| N18 | Open the original encrypted topic privately. Keep its credentials on an unchanged route. |
| N19 | Route two drives independently and deliver shared subscriptions exactly once per eligible topic. |
| N20 | Require an explicit accepted test and current revision. Reject credential forwarding, stale edits and ambiguous legacy operations. |
| N21 | Exercise the stopped state, failed transaction, reload, disabled setting and key protection. |
| N22 | Bound the list at eight, reject duplicate effective destinations and validate names and topics before probing. |
| N23 | Isolate a failing destination and stop obsolete retries. |
| N24 | Exercise concurrent checks without blocking a different topic. |
| N25 | Keep the first inventory quiet and route later storage notices independently. |
| N26 | Check cancellation and invalid or expired approval against disposable services. |
| U53 | Review the phone cards, edit filters without typing credentials, add a route, test, disable, enable and confirm removal. |

Run `python3 -B scripts/check.py` with the [full matrix](BASELINE.md#run-at-each-phase-boundary). Repeat N18–N26 under the race detector. Preserve N10–N17 and U19, U38 and U45. Check 74 views per width and theme including the saved and replacement forms. Use only disposable destinations. An accepted test proves server acceptance only.

### 0.2.1 phase 4

| ID | Required result |
| --- | --- |
| F18 | Only opaque parent IDs open a level. Reject malformed, duplicate or overlapping roots. |
| F19 | Compare matching file paths only across complete scans of the same scope in time order. Never save file names. |
| F20 | Test sibling names, hidden entries, private folders, swapped directories, links and the five-level limit with disposable files. |
| F21 | Accept increasing bounded progress. Reject incomplete, repeated, excessive, inconsistent and malformed frames. |
| F22 | Handle missing birth times, multiple denied roots, the encoded request budget and invalid scope requests without broadening access. |
| F23 | On a real read-only bind in the private mount lab, scan three nested roots with shared ancestors, identically named leaves and a hard link. Replace an ancestor with a link during the walk and discard every result. |
| F24 | Fail the SQLite write when selecting folders and when clearing a selection. Retain the drive, time, five-second cooldown and prior complete comparison. Verify the previous choice after restart, then retry explicitly. |
| F25 | Fail a configured drive's scan save. Report the failure and preserve the previous comparison in memory and on disk. Block further scans until recovery. |
| F26 | Lose private state access during a folder list and during an unchanged-scope scan. Discard both late replies. |
| S75 | Restore private choices after restart without scanning or exposing selection tokens. Wait for the original drive’s first capacity reading before changing scope. Block changed scope and clear on revocation. |
| H09 | In both emulated Linux profiles open a nested folder, reject overlap, scan only the selected child and repeat from saved IDs after restart. |
| U52 | Choose across branches, restore choices, retry a failed lookup, compare files and cancel a scan. Keep untrusted labels inert and the broader action explicit. |

Require F24–F26 and every subcase under coverage and race detection. Reject missing or skipped results. Use an isolated reader fixture for F24 and F26, a real temporary tree for F25 and a private SQLite database for all three.

Require F18–F22 and S75 in the coverage and race runs, U52 once with no skipped or duplicated evidence, and 70 unique browser views per engine, width and theme. Require F23 once in the private mount lab. Preserve H01–H08 and the earlier scan, approval, capacity and explorer cases. Run the [entire matrix](BASELINE.md#run-at-each-phase-boundary) including full disks, inode pressure, inaccessible storage, hard links and sparse files. Repeat D40 and the exact local stack in disposable Portainer. Confirm a nested file, repeat the saved scan and verify its earlier size. A changed or missing scope must never trigger a wider scan.

### 0.2.1 phase 3

| ID | Required result |
| --- | --- |
| S73 | Keep the global limit for an unrelated stacked mount. Prove the system shares independently. Reject disabled features, stacks on the share, stale, mismatched and missing children in either table, truncated inventories and invalid private replies. Changing a matched child must invalidate earlier folder choices. |
| S74 | For a local data drive under a shared parent, allow unrelated ambiguity. Reject a private extra mount and an incorrect parent bind. |
| F16 | With a real socket and a synthetic limited inventory, reject stale consent, keep proofs private, separate permission from scanning, enforce cooldown, preserve capacity, discard reports on proof loss and allow revocation while blocked. |
| F17 | Interrupt a walk when the next boundary check fails. Never report that partial result as complete. |
| U51 | Show the reason and a safe next step on the drive. Check the keyboard grant, focus, separate full and selected actions, scope information and unavailable states without passing a path to the server. |

Run S73, S74, F16 and F17 under coverage and race. Require U51 exactly once in the browser and reject absent or duplicate evidence. Keep U29, U42 and U44 for read-only access, the five-second wait and recovery. Exercise all 67 views at both widths in both themes and all three engines.

Repeat [the phase matrix](BASELINE.md#run-at-each-phase-boundary). In H04–H08 bind the actual guest parent into the reader and prove the late mount has not propagated before rebind. In D40 add an unrelated stacked mount, then a new child in a shared tree. Check all shared and selected results, reject old picks, hide previous reports and retain capacity. Repeat with the unchanged quickstart in disposable Portainer. Use synthetic files only. Confirm a stopped upgrade retains a previous scan report.

### 0.2.1 phase 2

| ID | Required result |
| --- | --- |
| S70 | Recreate the reader, web service and both. Preserve a verified original, saved history, warning choices and subscription. Revoke report access on rebind. Exercise a changed instance, boot, cloned disk generation, host mount, missing evidence, replacement, interrupted second write and late response after stop. |
| S77 | Check a reused mount with conflicting, absent and matching generation evidence. Refuse conflicts even after an instance change. Keep legitimate reboot confirmation, earlier monitors and filesystem seal checks. |
| S71 | Accept only canonical positive generation counters and verified partition parents. Check filesystem type, birth time, inode, scope, private reply format and scan request validation. |
| S72 | Reject a delayed inventory from an earlier socket. Suppress excessive requests, automatically refresh on return, expire an old list and clear evidence on disconnect. |
| U50 | Retry from the drive card without posting paths. Open the correct review row by keyboard with multiple choices. Require separate confirmation, hide replacement actions initially and restore focus on Escape. |

Run all S70 cases plus S71, S72 and S77 in coverage and race mode. Require S70 to change only the generation on the same binding, refuse confirmation and start separately in review and after a pause. Check an interrupted replacement save, stale replay, a reopened archive, an unchanged original and a lost counter that returns. Require missing and skipped result controls for each added case. Require U50 exactly once and test missing and repeated output. Add reader offline, review card and focused original drive to the 61 previous views. Check both themes and widths in all three engines. Hit-test dialog text and measure contrast on its actual background if the tool cannot resolve the native dialog surface.

Repeat [the phase matrix](BASELINE.md#run-at-each-phase-boundary). In a disposable standalone Linux guest, deploy the unchanged local preview stack and choose the system drive. Record the private monitor ID in memory only. Recreate just the reader, just the web container and both services. Restart the guest Docker daemon, wait for a new check and compare the monitor and history after each operation without confirming a drive. Require manual review when continuity is unknown. Use S67 for older entries, S56–S64 for moved drives and conflicts, H02 for NFS, H08 for reboot and D37–D38 for late mounts. Never restart a shared Docker daemon.

### 0.2.1 phase 1

| ID | Required result |
| --- | --- |
| S69 | Reject missing, overlapping, public, linked or already locked pairing directories and unsafe files. Leave unrelated data unchanged. |
| U46 | Two racing owners yield one account. No legacy code file or cleartext proof in state. Login survives restart. |
| U47 | Reject expiry, backwards time, excessive attempts, a failed database write, changed or missing proof and detached directories. Check cooldown and renewal. |
| U48 | Use the phone file picker. Reject bad sizes and contents. Reset after expiry, recover a lost successful response without resubmitting and keep the code out of browser storage. |
| U49 | Preserve an unclaimed legacy installation. Rotate a stale file, restore stopped state without the setup volume and refuse damaged account state. |
| D42 | Run the isolated local image with fresh data and setup volumes, offline reader and read-only root. Reject piped code retrieval. Verify interactive access, private file deletion, no log or inspect disclosure and login after restart. |

Run the [phase matrix](BASELINE.md#run-at-each-phase-boundary) with both architectures. Require every U47 subcase in coverage and race, U48 exactly once, all original browser views plus setup file, file help and renewal, and the quick-start policy and Compose checks. Use disposable storage, synthetic credentials and private loopback networking.

For the [Portainer preview](GUIDE.md#one-paste-setup), use clean Linux Docker fixtures with and without Agent. Check that the stack saved by the web editor exactly matches the source. Confirm administrator-only access, health, IPv4 and IPv6 bindings, occupied port rejection and no host directory creation on a missing bind. Test a matching origin and a proxy changing the scheme. Stop and resume the reader. Complete both the touch file flow and the manual console flow. Inspect only file presence and metadata. Never capture the proof. Check the file disappears after claim and no new proof is issued after login. Leave alerts and scans off, then verify the separate controls.

### 0.2.1 phase 0

These are observations of 0.2.0. The socket and database are real. Mount tables, probes and replies from the notification service are synthetic. Browser scenarios use controlled responses. Keep each case when improving the behaviour, including the negative controls.

| ID | Exercise | Expected at this checkpoint |
| --- | --- | --- |
| S67 | `TestS67ReaderRecreation` changes the bind ID and enables system folders with a saved sample, GB rules and an encrypted subscription. Repeat with both services recreated, limited inventory and a changed proof. | A stale token fails. Review hides old readings and rejects stale edits. Confirming the same filesystem restores its ID, sample, rules and subscription without granting scans. A mismatched proof cannot resume. Only the deliberate initial test is delivered. |
| S68 | `TestS68LimitedScope` compares a clean share, an unrelated duplicate, a conflicting child and no share. | The clean and independently verified unrelated cases offer scans. A conflicting child or absent share blocks them. Capacity remains available in all four cases. A grant alone never walks files. |
| F15 | `TestF15EmptyAndInaccessible` opens an empty directory and repeats after denying access to an unprivileged worker. | Empty is complete. Denied is partial with a skip. Neither fabricates files. |
| N17 | `TestN17SavedTopicEdit` opens a saved topic, tries blank credentials, then tests with credentials and cancels. | Filters return without the topic or secret. Blank input makes no request. Cancel leaves the route active without another delivery. |
| U44 | Hold the drive in recovery and vary inventory and scope in the phone view. | **Capacity only** and **Allow folder scans** follow reader capability. Recovery by itself does not hide the permission control. |
| U45 | Reopen ntfy, edit filters, go back and reopen. | The saved filters and server remain. No implicit test, send or save occurs. |

Run `python3 -B scripts/check.py` for both Go suites and the browser. S67 and S68 require all eight named subcases. Missing or duplicate U44 or U45 evidence fails the checker. To reproduce the earlier failure in a disposable copy of the phase 2 source, change the S68 comparison from `row.CanInspect != (tc.name == "clean")` to `row.CanInspect != tc.valid`. Run `go test -count=1 -run '^TestS68LimitedScope$' -v ./internal/beacon`. Only the unrelated case should fail there. The current build requires both safe cases to pass with complete tables, verified parentage, matching nested boundaries and fresh evidence throughout the scan.

For the kernel cross-check, use a fresh, network-isolated [D40 guest](QUALIFICATION.md#h03--drive-management) with disposable ext4 storage. Inside that guest only, stack two small tmpfs mounts at the same unshared test directory. Start with system folder access off, claim a fresh account and monitor the system drive. After its first reading, enable `-system-folders` and recreate only the reader. Compare container IDs and the saved drive ID. Check the next scheduled reading, refresh, confirm the known original and check again. Remove the upper test mount inside the guest, wait out the refresh cooldown and refresh again before the recovery wait ends. Check the scan choice, grant and saved reports independently. Never perform this experiment on an existing installation.

### Additional cases for this implementation

| Area | Required check |
| --- | --- |
| Persistent state | TestStateCannotFollowMonitoredSymlink, TestN02NoRepeatedAlerts, TestD02RejectNewOrFailedMigration |
| Privacy | TestReadOnly, TestLocalHostAndSessionExpiry, TestS05U02HTTP, TestC01RejectRedirectAndHTML |
| First administrator | TestU03ClaimUpgradeRestart, TestU03InvalidAndFailedSetup, TestU03SetupLimit, TestU03CodeDuringInitialWrite and TestU04OfflineRecovery |
| Install material | scripts/docs.py, tests/test_docs.py and scripts/container.py cover D04 and D05 |
| Delivery | TestN02RetryOnlyWhileCurrent and TestC01C02C03N01N03 |
| Planning | TestActiveWritersFirst, TestQ03Q04Q05Q06AllExamples and FuzzBudget |
| Browser | tests/browser.py verifies real login, scanning, rules and service isolation. Require visible controls to have accessible names and let the keyboard bypass navigation only when the dashboard is available. Synthetic snapshots exercise unavailable and long labels, history and responsive layouts |
| Local resources | scripts/idle.py defaults to 900 seconds on four paths. Report separate native-drive results for release qualification |

Additional pending cases include network stalls on a real NFS fixture, user quota exhaustion, host remount with pinned bind, alias changes between restarts, reused client identifiers, incomplete queue pagination during mutation, direct unpack, forced jobs, transfer across mounts, conflicting controllers, suspend/resume and restoring a stale action journal. The corresponding safety features stay gated.

## Phase 1 regressions

These tests protect the first fixes in the 0.2 development cycle. Keep the [original reproductions](BASELINE.md#phase-1-regressions-from-010) and the existing integration tests.

| Case | Required evidence |
| --- | --- |
| FIX01 · N08 and U19 | Reject health alone, HTTP denial, a mismatched topic, duplicate fields, blank receipt ID, expiry, stale retries and disconnect. The web page requires an explicit accepted send. Use only a synthetic endpoint. |
| FIX02 · A39 | Test both client orders. A failed save preserves unrelated holds and staged bytes while retaining the immediate command veto. Success and disconnect still disarm. |
| FIX03 · S16 and S17 | Use real temporary directories. Cover native and pinned layouts, renames, ordinary content changes, replacement at the same or a different path, hidden prior activity, restoration and legacy scan evidence. Keep D28 and S11. |
| FIX04 · Q07 | Vary writer order and bridge three pools. Check an unrelated pool, an unmapped writer and an unknown waiting job. |
| FIX05–FIX07 · U18 | Exercise inherited property names with and without data, empty and incomplete scans, unreadable groups and critical guidance with and without old results, including a partial recovery into the warning range. Retain F06 and F09. |
| Browser evidence | `test_required_browser_results` rejects missing or duplicated success lines from U18, U19, U20 and U24. |

## Phase 2 server settings

| Case | Required checks |
| --- | --- |
| U20 | Default name and explicit override, unchanged private ID, restart, reset, updated configuration, no redundant write. Exercise keyboard, touch, long labels, HTML characters, conflicting tabs, lost replies, retained drafts, a separate rules editor and sign-out in the browser. |
| U21 | Authentication, same origin, strict request shape, invalid Unicode and control characters, the UTF-8 byte boundary, read-only and empty installations. |
| U22 | Reject detached files, failed writes, corrupt profiles and unknown versions. No uncommitted name on the dashboard. |
| U23 | Race 12 edits against a single revision. Accept exactly one. Reject a stale edit after reset. |
| N09 and A40 | Confirm the new ntfy title using a synthetic endpoint. A settings write sends no request, preserves both clients, holds, staged bytes and previously recorded names. |
| D29 | After D28 check both [populated installations](BASELINE.md#d29--server-name-across-upgrades) with current and previous binaries. Preserve schema 2. |
| D30 | Use the real non-root container probe on both images. Verify sign-in, name changes, recreation, password recovery, restoration to a different named volume, reset, log privacy and logout. |

The normal and race runs must independently include every listed Go result. The checker requires the U20 browser result and D29 output exactly once. Keep the original browser and negative tests when adding cases.

## Phase 3 first-run guidance

| Case | Required checks |
| --- | --- |
| U24 | Claim, reload, restart, offline password reset, completion with a new name, replay rejection and privacy. The live browser loses a read and a committed reply. It must keep an in-memory draft across polls, discard it on reload or skip and send exactly one completion. |
| U25 | Confirm or skip without pinning the deployment name. Retain explicit overrides. Exclude previously claimed accounts. |
| U26 | Fail the profile write inside the claim transaction, then fail a completion. Check administrator state, code eligibility, rollback, degraded status and restart. |
| U27 | Reject missing authentication, cross-origin requests, unknown fields, invalid names, duplicates and competing writes. Accept exactly one of eight simultaneous completions. |
| D31 | [First-run progress](BASELINE.md#d31--first-run-progress) on fresh, restored and older installations, both configuration modes and both local test images. |
| Accessibility | Keep the previous 25 views. Add guidance, validation, offline, empty and long drive lists with expanded limits. Check stale drafts, keyboard completion into Rules, expired sessions and urgent protection controls. |

Require all four Go results separately in coverage and race runs, and the U24 and D31 output lines once per checker run. Review both the collapsed and expanded help at phone width.

## Phases 11 to 15

| Case | Required outcome |
| --- | --- |
| S65–S66 | Start with a quiet list. Keep a pending location without an open page. Exercise deferral, restart, a changed reference, restore, stale edits, limited inventories and the 256-record cap. Confirm no automatic monitoring or scans. |
| N16 | Explicit opt-in with zero drives. Require the test send before save. Deliver one path-free summary for two arrivals. No replay on reconnection. |
| F13–F14 | Read nested allocations from the same bounded walk. Include hard links, hidden names, clipped trees and changed totals. Reject unsafe paths, missing parents, duplicates and over-budget replies. Keep new labels out of the database. |
| U41–U43 | Check comparison direction, corrected or expired samples, folder expansion, hostile text, reordering, old snapshots, pending notices and stale edits. Require each result exactly once. |
| A45 | Verify sole and simultaneous writers, both constrained drives and a shared admission counted once. Preserve all earlier oversized, private pause, uncertain state and restart tests. |
| R03, A23 | Check the 128-branch limit on the million-file tree and exact removal of temporary detail at restart. If SAB still reports a processor after completing the previous job, require zero commands and zero dwell credit until clear. Require the complete dwell afterwards. |
| Local qualification | Run the [preservation matrix](BASELINE.md#run-at-each-phase-boundary) and 58 accessibility views per configuration. Require clean archive reproduction and local multi-platform verification. Simulate publishing only. |

## Phase 10 capacity history

Retain the 7-day History field. Require the previous phase gates with both build targets, all idle profiles and the original 55 accessibility states per configuration. R11–R15 run under coverage and race detection.

| Test | Required behaviour |
| --- | --- |
| R11 | Correct the clock to the first saved timestamp and the same value. The later invalid reading must stay gone after restart. |
| R12 | Preserve real daily extremes in chronological order across a leap day and partial overlaps with the detailed week. Exclude expired and future points. Break comparisons after a resize. |
| R13 | Load an older week with no daily records. Replay 400 days including a gap and restart. Bound the chart to 730 points. Check SQLite change counts on 500 idle observations and discard future data after clock correction. |
| R14 | Abort the detailed write after daily aggregation. Reject partial data in memory and on disk. Check invalid values, duplicate times and oversized archives. |
| R15 and S56 | Require a signed-in same-origin read of a visible monitor. Omit extended data by default and for ambiguous, missing, disconnected or stopped drives. Keep a healthy peer visible. |
| U40 | Test all ranges, unevenly spaced points, focus and timestamps across an update, adjacent readings, a single reading, an empty range, resize, drive switching and future samples. Require phone taps in the offline preview. Verify missing and duplicate result rejection. |

Use the dashboard response time for filtering. The optional X-DiskBeacon-History header selects one visible drive ID. The server may return a Trend object for it. Never put credentials or storage paths in this header. Period changes use only dashboard reads. Verify absent Trend separately from an empty Points array.

## Phase 9 drive identity

Run the whole checker, the private mount lab, both guest disk speeds and all previous gates. Use disposable storage only.

| ID | Evidence to require |
| --- | --- |
| S56–S57 | Remove and return one mount between checks. Hide its stale data and reject its old revision. Keep a healthy peer visible. Simulate renumbering and require confirmation. |
| S58–S59 | Move a filesystem during downtime. Refuse paths, stale requests, incomplete inventories, a returned source, changed evidence and a different destination. Verify the saved name, warning choice, limits and history after restart. Archive prior records on replacement. |
| S60–S62 | Block conflicting saved fingerprints. Interrupt the transaction at the second write. Reject invalid reader replies, zero FSID, missing inode or birth time, and unsupported filesystems. |
| S63–S64 | Hold a probe over a lost and restored mount. Reject the late result, stale alert evidence and rule change. Refuse missing evidence on restart and malformed persisted data. |
| U39 | Use the phone interface. Start with a blank destination, invalidate a stale choice, then reconnect once by keyboard using only opaque IDs and the displayed revision. Check the expanded disclosure with a long label in every browser. |
| H08 | After H03 boot the same populated disks again under the same 140-second watchdog. Keep a stale read-only bind and expose the original ext4 filesystem at a new path. Require explicit selection, retained ID, cleared scan access and a second successful restart. Require the exact result in normal and throttled guests. |

## Phase 8 website connections

| Case | Required evidence |
| --- | --- |
| N13–N15 | Deny save on health alone. Cover failed send, redirect, expiry, ticket replay, two sessions, rejection on edit, selected events, repeat suppression, managed drive privacy and removing a watch while an alert waits. |
| S54–S55 | Require sign-in and same origin. Reject unsafe addresses, fields, local credential paths and changed pins. Compare encrypted database and public JSON with synthetic inputs. Restore the matching key and database together. Deny startup if the key disappears. |
| C08–C10 | Show a busy service without publishing old queue data. Reject null fields. Race dashboard reads against repeated save and removal. Reopen with a changed or missing deployment volume and verify suspended approval. |
| A42–A43 | Exercise both clients alone and in both orders. Reject unmarked protection, missing staging paths, active mode edits and unsafe key permissions. Require zero command requests. |
| A44 | Run `python3 -B scripts/clients.py`. Each of the eight version and layout pairs must verify both website connections, then remove each independently. Use disposable clients in the private namespace. The test substitutes the final socket for the namespace’s loopback listeners. Never grant a loopback exception to the website. Retain the full restart, hold and exclusion suite. |
| U38 | Use the actual browser forms with intercepted service replies. Cover default topic server, filter choices, failed publish, change after test, explicit save, editing with no returned secret, removal and stale notices. Require the exact result once. Test the live server and offline preview as well. |

Run all ten portable cases under race and coverage. Keep the four extra editor views in the three-engine suite. Test pass and failure cases with synthetic input only. These checks neither contact a public ntfy topic nor verify delivery to a phone.

## Phase 7.2 NAS and scan scope

| ID | Evidence to require |
| --- | --- |
| S52–S53 | Test NAS roots, custom parents, late children, stale mount tables in either direction, reserved paths, OS alias rejection, separate consent and grant changes. |
| F11–F12 | Reject null, duplicate, malformed and stale selectors. Exercise private names, output validation, bounded lists, one shared walk budget, link deduplication, cancellation and comparisons by scope. |
| U37 | Generate default and custom stacks offline. Reject YAML substitutions and unsafe or overlapping paths. Use the mobile picker. Verify exact requests, no automatic scans, disabled empty submission and a cleared draft on revision changes. Keep the two new accessibility views in both themes and widths. |
| H07 | In the H01 guest select two of three folders on the live drive. Check the linked file counts once and replacement produces no files. Require the exact milestone at both disk speeds. |
| D40 | In an offline Docker guest generate a fresh stack with a disposable ext4 system disk, two data folders and a separate `/volume1`. Verify the all-shared and selected reports, separate NAS capacity, mount boundaries, hidden files, revocation and no automatic enrolment. Repeat the late mount exercise below a custom parent. |

## Phase 7.1 automatic access

| Gate | Required evidence |
| --- | --- |
| S47–S48 | Simulate late arrival, aliases, a missing share, incomplete inventory, a concurrent scan, disappearance before confirmation, persistent failure, reader restart, clock reversal and invalid or linked retry files. Check restart limits without probing a drive. |
| S50–S51 | Accept Linux namespace handles in nsfs entries and isolated cgroup root labels on a Docker host. Reject ancestor components on data volumes. Reject malformed handles and relative roots on data mounts. Never offer namespaces as drives. |
| S49 and F10 | Refuse mixed or stale grants, system and network selections, a direct scan request, unverified identities, silent critical pressure and malformed replies. Verify stop, resume, cancellation, bounded top ten, hard links and symlinks. Check masked local mounts, invalid labels and masked network drives. No implicit file access or external work. |
| U36 | Mobile scan choice is off by default. Change the selection and check that consent clears. Exercise refresh guidance, separate scan permission and a long markup-like file name. Require 46 accessible states per theme and width. Validate all stack options offline. |
| H05–H06 | Boot the H04 guest at both speeds. Mount a disposable ext4 drive after the services start. Require a deliberate reader exit, model the Docker rebind and let the web timer recover. Keep the login. Select, authorise, scan, verify the largest file, revoke and detach. |
| D36 | In both image labs replace a private fixture directory after startup. Require the old view until exit, exactly one policy restart, the same container ID, the new marker and a read-only mount. |

For integrated qualification use a disposable Linux VM with Docker and two synthetic disks. Run a locally built image and the generated stack on loopback. Claim with separate one-use and login secrets. Mount the second disk below a selected share and press Refresh, or leave all browsers closed for the background interval. Check both container IDs, reader restart count and web uptime. Verify the new drive is available and quiet. Grant a manual scan, confirm a known result and remove the drive. Check that the old pinned reader cannot keep stale numbers or filenames visible. Test subsequent drive additions, rate limits and permission failures separately. Never test a reader against real host shares.

## Phase 7 automatic host discovery

| Cases | Required evidence |
| --- | --- |
| S40–S45 | Filter aliases, mount changes, private metadata, malformed replies, stale selection and blocked I/O. Exercise the private socket. Require all cases with coverage and race detection. |
| S46 | In the private mount namespace exercise a real file bind. Reject writable, symlink, device and mount-ID substitutions. Read capacity from the read-only descriptor. |
| U34–U35 | Refuse verifier replay, code reuse and mixed installation modes. Run the exact offline builder HTML with all external requests blocked. Check mobile overflow, stack options, manual copy fallback, first claim against the live process, missing reader and a synthetic selection with limited access. Require the browser completion line once. |
| D35 | Validate the browser template against the stack, check both image architectures, run the two services without host storage, verify owner-only IPC from a read-only volume and reject missing inventory. |
| H04 | In both disposable ARM64 ext4 guests bind the guest PID 1 table and a read-only test mount. Mount the drive after startup and require discovery without enrolment, explicit reader selection and loss of capacity after a host unmount with a pinned bind. |

Run U35 without recording private codes. Validate the preview with `docker compose -f compose.portainer.yaml config -q`. Do not deploy the example for automated tests. Keep all earlier gates. The emulated guest and Docker fixtures deliberately test different boundaries. Portainer and physical storage qualification remain separate.

## Phase 6 per-drive warnings

| Case | Required result |
| --- | --- |
| U30–U33 | Verify per-drive defaults, revision conflicts, duplicate and null fields, authentication, origin, cancellation, stale samples, concurrent sessions, no-op writes and invalid preferences. The browser exercises immediate setup switches, keyboard and touch, stale forms and a committed save with a lost reply. |
| S35–S36 | Keep history, outage and outage recovery while suppressing pressure and false recovery. Require opt-in for new choices and preserve the preference on stop, restart and resume. |
| S37–S39 | Roll back a combined save on a real SQLite trigger failure. Keep the operator's future defaults and the critical latch across restart. Reject detached storage. Allow new valid limits on a smaller verified filesystem. |
| N10–N12 | Recheck a queued delivery after off and on, re-arm a muted low reading after an outage, cancel a real HTTP retry against a loopback fixture and verify a later outage. |
| A41 | Mute and re-enable on a protected critical pool with each client and both. Preserve scan refusal, rules, holds, staged work and controller generation. Require zero client calls. |
| D34, H03 | Check [preference persistence](BASELINE.md#d34--warning-preferences), restoration and a read-only ext4 selection in the ARM64 guest. |

Require each new Go case in both modes. Keep U30 and D34 completion lines unique. Exercise the original 37 states plus quiet monitoring under critical pressure, a missing muted drive, the off switch, editable quiet limits and limit help. Run the entire local matrix after changes.

## Phase 5 drive management

| Case | Required result |
| --- | --- |
| S26–S28 | Explicit multi-selection, local rules, rename and stop survive restarts. Refuse unknown paths, extra fields, stale revisions and batches with one changed drive. Stop and replacement preserve separate records. |
| S29–S31 | An interrupted probe cannot commit late or block unrelated drives. Check expired sessions, concurrent edits, dashboard polling, detached state, corrupt choices, opt-out and explicit deployment precedence. |
| S32 | Run scripts/mounts.py with the existing isolated topology. Check real capacity, symlink refusal, restart, missing child and a new mount at the same path. Only the eligible filesystem label is simulated. |
| S33–S34 | Select 64 drives atomically. Reject excessive counts, invalid names and a mount change while checking. Suppress stale capacity and history. Reconfirm a changed instance only with matching root evidence. |
| A41 | With each client and both armed, explicitly select and stop a separate monitor. No client requests, pool changes, scans or changes to pending work. |
| U29 | Exercise the live page with synthetic drive responses, authenticated setup, keyboard and phone selection, conflicting edits, lost responses, review and focus after resuming. Require all 37 accessibility states including replacement and private session cleanup. |
| D33, H03 | Check [both upgrade modes](BASELINE.md#d33--drive-management), both container probes and the [ARM64 ext4 guest](QUALIFICATION.md#h03--drive-management). |

Keep all new ordinary Go cases under both coverage and the race detector. Require the U29 and D33 completion lines exactly once. Preserve all prior checks.

## Phase 4 storage discovery

| Case | Required result |
| --- | --- |
| S18 | Show only supported roots below the chosen folder. Keep one name for aliases, give configured paths precedence and ignore a missing required mount as proof about its parent. |
| S19, S24 | Reject an incomplete, oversized, malformed or ambiguous mount table. Hide unsafe names, overmounted children and unrelated prefixes. Cap the retained result at 64. Fuzz the parser with FuzzDiscovery. |
| S20, S23 | Coalesce concurrent requests, keep a blocked read away from the dashboard, reject stale evidence and recover on subsequent ticks. Simulate addition, replacement, repeated readings and disappearance with the dashboard closed. |
| S25 | Take the freshness timestamp together with the cached view. A simultaneous update must not look stale. Treat an actual backward clock as uncertain. |
| S21 | Authenticate the inventory and refresh. Reject requests for paths, cross-origin or public access, sensitive scopes and excess refreshes. Do not leak sources or flags. |
| S22 | Run scripts/mounts.py. Exclude real tmpfs mounts. Replay the observed private propagation, removal and replacement topology with only the fixture type simulated. |
| A41 | With either or both mock clients armed, verify zero network requests, unchanged commands, ownership and staging, and no new monitor or scan. |
| U28 | Require a live authenticated browser refresh and simulated phone layouts for populated, limited and stale results. Check escaped names, keyboard focus, loss of session and the opt-out. |
| D32 | [Populated restart](BASELINE.md#d32--optional-discovery) with the flag added and removed in both modes. Check real container metadata on both test images, with no additional permissions. |

Keep S18–S21, S23–S25, A41 and the discovery fuzz seeds in both coverage and race runs. Check U28 and D32 output once each. Keep all 33 accessibility views. In addition to both unchanged idle runs, compare discovery with the same four-drive workload. Exercise the parser separately with 128 synthetic locations.

~~~sh
python3 -B scripts/soak.py --idle --discovery
go test ./internal/beacon -run '^$' -bench '^BenchmarkDiscovery$' -benchmem
GOMAXPROCS=2 go test ./internal/beacon -run '^$' -fuzz '^FuzzDiscovery$' -fuzztime=10s
~~~

## For every change

1. Reproduce the issue or describe the new observable behaviour. Capture a baseline with the same environment and test commands as the final run.
2. Add a focused test that fails for the right reason before a fix. For new work include success, thresholds, failure and cancellation paths. Use temporary data, fake clocks, deterministic samplers and fake HTTP services. Never fill the host filesystem to test a full disk.
3. Run focused tests, the complete checker and relevant integration suites. Wire new regression tests into CI. Check the diff for unexpected generated files, changed dependencies and configuration drift.
4. Keep previously delivered cases runnable. For intentional behaviour changes explain the decision and update affected tests and docs in the same PR. Preserve coverage for unchanged behaviours. Record command, platform, result and evidence. Mark absent evidence “not run” with a reason.

The Go branch checks formatting with `gofmt -l`, verifies modules, runs `go vet ./...`, `go test -count=1 ./...` and `go test -race -count=1 ./...`, then builds `./cmd/diskbeacon`. Use a Linux runner with Go, cgo and a C compiler for race tests. Run `go mod tidy` in a clean checkout and check for unexpected changes to go.mod or go.sum. Keep runtime builds compatible with the selected SQLite driver. Add a package coverage report and track regressions as the code grows. Critical safety branches each need a specific test.

## Public privacy checks

P01 runs at the start of `python3 -B scripts/check.py` and can also run alone with `python3 -B scripts/privacy.py`. It checks common private file types, home paths, private IPv4 addresses, credentials, email patterns and screenshot metadata. In a checkout it scans the index and working sources separately. In a standalone folder it scans the working sources only. Private runtime directories, generated offline readers and local build output are outside the working-source check. Never include these automatically. The Git checks have no such exclusions.

A diagnostic identifies the rule, line and first 12 hexadecimal characters of the SHA-256 digest of the relative UTF-8 path using forward slashes. Compare that identifier with local candidate paths privately. Line zero means the file itself. No matched string or raw path belongs in public logs. Review any new synthetic exceptions narrowly. Only the exact reviewed bytes of the top-level third-party notices receive a contact exception. Keep every other rule active. Any change requires a [fresh attribution review](RELEASES.md#local-source-preparation).

Use `python3 -B -m unittest discover -s tests -p 'test_privacy.py'` for the focused tests. Recheck the gate by inserting a fake token into a disposable source copy. Confirm the full checker stops before other commands and omits the token from output. Before publication follow [the complete review](RELEASES.md#privacy-before-any-push), including the exact Git history, author details, visual inspection and artefacts. A pattern match can be wrong and a clean result can miss personal data.

## Protection checks

The full checker requires the shared-capacity, dry-run, stable-fit and descriptor tests (`TestA01A03A05Shared`, `TestA08DryRunStillSpendsBytes`, `TestA04StableAdmissions`, `TestQ02ProtectionSizes`, `FuzzDescriptors`). It also exercises manual intervention, exclusions, ambiguous responses, incomplete intent, mapping, client state, consent and API access (`TestA01ManualOverride`, `TestA02AmbiguousRestart`, `TestA02IntentOnly`, `TestA01A05Reconcile`, `TestA05Mapping`, `TestA07SABBoundaries`, `TestA05HTTPControl`). Run `go test ./internal/beacon -run '^$' -fuzz FuzzDescriptors -fuzztime=10s` to explore additional inputs.

Run `python3 -B scripts/clients.py` after control changes. This separate Linux AMD64 Docker check requires the pinned images and a working Go toolchain. It runs `TestA06A07A08Offline` against disposable qBittorrent and SABnzbd instances with networking isolated. Never substitute a live service. Verify submissions separately, a shared critical event, holds, explicit restarts, independent pause-only behaviour and continued seeding. Inject a missing drive reading and withhold each test secret during recovery. Confirm both queues honour a fresh stability window and admit exactly one fitting file per decision while retaining earlier holds. Real client states are driven by synthetic metadata and simulated capacity. See [the control contract](PROTECTION.md). A06–A08 remain open for broader fault and version coverage. A paused native job must never be automatically restarted based on its status alone.

### Private recovery checks

Use `python3 -B scripts/check.py` and the complete client, mount and transfer labs. The checker starts a fresh Linux network namespace for each of the coverage and race runs. A34 reads the real namespace-wide TCP accept counter. A direct `go test` on a shared network can legitimately detect other users of that network and veto the positive case. For a focused repeat after fetching dependencies, run the following from the source root.

```sh
python3 -B -c 'from scripts.check import isolated
isolated("go", "test", "-race", "-count=3", "-run=^TestA3[3-6]", "./internal/beacon")'
```

Check that the parent and child can independently own the same loopback port. Repeat with unrelated TCP accepts in the parent and a separate untracked accept in the child. Only the latter should invalidate the hold. A missing tool, blocked namespace, skipped test, missing result or client profile lacking individual or paired recovery evidence fails the gate. The race run distinguishes Go's explicit empty-package reports for the root and command packages from actual skipped tests. Never aim a test at a user's download client.

| ID | Required behaviour |
| --- | --- |
| A33 | Refuse private control on an ordinary connection. A confirmed ordinary hold still waits for an individual restart |
| A34 | Recover one confirmed pause, with the original identity and no competing access. Veto a second native pause, an override during preflight, Keep paused (including a failed SQLite write that must immediately disarm both clients), lost credential, wrong mode, stale clock, lost reply, forced download and restart. A tracked dashboard request permits recovery. An untracked local service inside the same namespace vetoes it. Both coverage and race runs must prove these results |
| A35 | Require literal loopback, the expected IPv4 listener, complete kernel counters and no other API session. Reject wildcard, second listener, missing data and malformed ports |
| A36 | Reserve each required pool atomically and protect peer budgets. On a common pool, keep a prior native pause or an explicit veto on either client and allow its eligible peer to recover. Exercise the supported real pairs and each sole connected client. Issue a second stop in a separate native session and prove no automatic resume despite indistinguishable job evidence |
| A37 | On a private memory-backed volume, repeat the competing 128 MiB allocation with the same SABnzbd job and qBittorrent peer. Require manual recovery in Auto queue, then a confirmed automatic recovery after the stable wait under private control. Verify both real payloads after release |
| A38 | On either client, an unidentified paused row must block admissions and recovery across a shared pool and reset the stability window. Require two complete readings afterwards. A07 rejects ambiguous default categories. A20 rejects inconsistent progress and control of unnamed writers |
| U17 | Hide private recovery on normal clients. Require deliberate opt-in for the intended client. Show the automatic hold and exact Keep paused action at 320px with no manual restart button for that job |

## Local release checks

Use `python3 -B -m unittest discover -s tests -p test_publishing.py`, `actionlint .github/workflows/*.yml` and the complete checker. No real account, upload, tag or Git checkout is required by these tests. The simulated registry returns typed errors and models a write whose response is lost. Verify the same digest on every successful retry. Follow [the release rules](RELEASES.md#github-actions-and-docker-hub) before an authorised hosted run.

For a deeper rehearsal, copy the reviewed source to a fresh temporary directory. Apply synthetic candidate VERSION and matching changelog text there only. Repeat D03 for both local images. Use `scripts/stage.py` with that local audit, an unused output path, matching candidate tag text, a synthetic 40-digit revision and a fictional source repository. Check the SHA256SUMS, read back every layer and validate both Compose examples locally without starting a registry. Never pass a fixture to a live writer.

## Source and endurance checks

Run `python3 -B scripts/check.py` with assertions enabled. It requires the seven untagged cases in `internal/beacon/endurance_test.go`, checks the licence and runs the source validation. Run `python3 -B scripts/mounts.py` separately on an isolated Linux system for R09. Follow the [packaging procedure](RELEASES.md#local-source-preparation) for the clean archive rehearsal. Record failures and repeat with identical limits. Synthetic time and emulation do not establish device endurance.

## Phase 12 pre-release audit

Follow the [pre-release audit](PRE-RELEASE.md) and [offline rehearsal](QUALIFICATION.md). Run the live browser case and all 58 views on both widths and both themes in each of the three browser engines. Run the prior workload suites. The offline checks reject optimised Python for assertion-based drivers. Test version length after incrementing, damaged licence bodies and a stale candidate pair. Before an upgrade try the Linux launcher and verify first login, the sample folder scan and sign-out. Repeat D11 with the previous private package. Use D17 on both platform images.

## Phase 11 security and accessibility

The [review procedure](SECURITY-ACCESSIBILITY.md) gives the browser matrix and manual checklist. The standard checker runs U05–U16 and C05–C07, including the Chromium keyboard and focus suite. Run the separate pinned axe-core audit on Chromium, Firefox and WebKit for UI, authentication and release work. The workflow invokes these independently from the ordinary checker. Record manual checks for unresolved contrast and assistive technology.

## Phase 10 hardware and release checks

Follow the [hardware rehearsal](QUALIFICATION.md) for the full operating procedure and required physical tests. The standard checker requires D07–D10 and D12–D13, vets the guest probe, checks all named Python cases and rejects skipped checks. Run H01 and H02 separately with the documented guest inputs. Require D11 with both actual builds for upgrades. Run the D03 archive audit with the same Go version for both architectures. Treat virtual, host and native-device evidence separately.

## Phase 9 workloads and recovery

Use a disposable Linux AMD64 test host with user and mount namespaces enabled for an unprivileged user, rootless Docker, Python 3.10+ and the normal build prerequisites. Allow at least 2 GiB of spare memory for the million-file test. A tmpfs byte limit does not include all kernel memory for inodes and directory entries. Run the heavy suites sequentially. Do not retry with host privileges if a namespace check fails.

```sh
python3 -B scripts/check.py
python3 -B scripts/mounts.py
python3 -B scripts/clients.py
python3 -B scripts/transfers.py
python3 -B scripts/transfers.py --sustained
python3 -B scripts/soak.py
python3 -B scripts/soak.py --idle
```

- **Authenticated dashboard and files** · R03 builds a real local service on a random loopback port and uses only temporary state. It creates 1,000,000 empty files in 1,010 folders on a private 64 MiB tmpfs. Cancel one scan, complete the next, refresh the dashboard about ten times per second and monitor both drives. On a separate 8 MiB tmpfs, alternate a replacement drive with an identically named marker and a temporary 7.75 MiB allocation. Observe six incidents including the recovery wait, verify all 18 transitions and the complete scan after restart, then check SQLite integrity read-only. Require at least 500 dashboard reads and 18 distinct healthy samples on the scan volume. A stale report, 95th percentile latency of 500 ms or more, sampled RSS of 128 MiB or more or net growth beyond four file descriptors fails the run. The file generator is outside the measured process.
- **Sustained downloads** · R04 repeats the longer joint test on each storage layout with the newer pinned pair. Slow the isolated peers and require two minutes of elapsed transfer time, at least a minute between overlapping progress observations and at least 40 controller cycles per layout. Simulate three failed readings during active transfers on the shared drive or the split working drive. Stage two new descriptors on each outage, require both to wait through recovery, cancel them and check the existing clients finish without another command. Verify a damaged archive was repaired and extracted and both payloads match SHA-256. These are sampler failures. Real mount changes are tested separately, without detaching storage from a running writer.
- **Idle** · The steady test starts a new process with four monitored paths on one unchanged private RAM filesystem. After three seconds of startup, sample its Linux process counters every five seconds for at least 900 seconds. Require CPU below 1% of one core, sampled RSS below 64 MiB, at most four additional open descriptors and zero measured write bytes. The general `python3 -B scripts/idle.py 900` check allows writes on a shared filesystem whose free space can change. Read-call counts refer to process I/O counters, not physical disk access or HDD wakeups.
- **Replay and allocations** · R06 replays ten days on a simulated clock using a separate bounded state filesystem. R07 replays 240 planner cycles and checks publication, ordering and recovery. R08 uses 8,760 hourly samples over a simulated year and checks retention, reopens and database size. The standard checker also runs ten plans with 2,000 active jobs and 32 waiting items. Require at most 6 MiB allocated per plan, including publication. This excludes the HTTP adapters and browser. For timing comparisons run `go test -run '^$' -bench 'Benchmark(BusyPlan|MountInfo)$' -benchmem -benchtime=2s ./internal/beacon`. Compare the same host, mount namespace and Go toolchain.

## Phase 8 transfer lab

Run the expensive checks in sequence on small hosts. In particular, keep the full Go race suite separate from the Docker build and concurrent lab containers. The normal HTTP regression retains its two-second deadline. Only the initial setup request under Go race instrumentation uses a ten-second test client deadline, because the CPU cost of the same password hash rises substantially. Always run both modes. Keep credentials, authentication work and production deadlines unchanged.

Run `python3 -B scripts/transfers.py` from the project root after the paired restart lab. Use a disposable Linux AMD64 Docker engine with local tmpfs volume support. Allow space for the four pinned client images and concurrent temporary volumes. The driver uses two independent profiles at a time and the same image digests as `scripts/clients.py`. It builds the Go probe with `-tags=transferlab`. Fixture scripts stay out of the application. No host paths, inbound ports or external download services are used. The client images supply Python, sabctools, PAR2 and 7-Zip. Each test namespace has only loopback. A missing prerequisite fails the run.

For each of the four version pairs, run on one shared mount and on distinct working and final mounts. The 6.1 GB tmpfs size is a ceiling. The lab writes small synthetic files plus a temporary 128 MiB allocation to simulate another storage user. It never fills the host. Require all seven cases for each profile.

| Scenario | Required evidence |
| --- | --- |
| Partial torrent | A correct existing piece gets credit, the damaged piece does not. The local peer supplies the remaining bytes. Observe progress, one intact final file and a seeding state |
| Plain NZB | The built-in submission requests processing mode 0. Transfer the payload through the local NNTP feed and verify the checksum independently of native filename changes |
| Repair and extraction | Serve a real 7z archive with a missing 256 KiB article and 12 PAR2 recovery blocks of 64 KiB. Check the repair history and extracted bytes |
| Together | Drive both active clients on the same volumes. Trigger a selective hold with the temporary allocation, release it and verify an explicit restart. Start the news feed after torrent progress and require concurrent progress. New submissions to both clients must wait during actual processing |
| Repair alone | Mode 1 repairs the damaged uncompressed file, with no extraction |
| Extraction alone | Mode 2 unpacks a complete archive without recovery data |
| Insufficient parity | Five missing articles exceed 12 recovery blocks. Require native failure and no successful output or extraction |

The harness uses a bounded delay before invoking the real 7-Zip executable so the check can reliably observe the native processing state. Only the lab changes a test job’s native processing mode. It checks every successful final payload against a SHA-256 digest of its generated original. The reported byte counts are sampled increases in allocated space from a per-case baseline. They exclude the pressure allocation and can miss short spikes. Keep the larger production safety margins. These observations cannot establish a compression ratio or guarantee a real volume’s capacity.

## Phase 7 scheduling

The checker requires A15–A22 by test name. After any planner, path or adapter change repeat `python3 -B scripts/clients.py`. It exercises each combination of the two pinned builds per client on a single volume and on separate temporary and final volumes. For each of the eight runs, verify both standalone submissions, a healthy final drive with a critical staging drive in split mode, both client restarts, retained pauses, seeding and no replay. Inspect each native SABnzbd processing mode using the lab-only fixture. Product requests must never change native processing options for an existing job.

Check the dashboard from both mapped drives. Inspect the budget, shortfall and unknown labels and the action history. Exercise aliasing, a crossing of temporary and final paths between clients, and an unavailable path immediately before dispatch. Treat simulated capacity and queue metadata as separate evidence from real transfers, power loss or archives that expand beyond a declared allowance.

## Phase 6 failure and recovery

After storage, connection or command changes, run `python3 -B scripts/mounts.py` and `python3 -B scripts/clients.py` in addition to the complete checker. The former needs Linux with unprivileged user and mount namespaces, util-linux and Go. It mounts temporary RAM filesystems only in a new private namespace. If unavailable, record the gap. Never use a real host drive or escalate to a privileged container. The latter supervises two temporary client processes, stops and starts each in turn, checks the outage and restored pause, and requires a fresh test and save for the changed qBittorrent credential.

The Go suite includes an intentional subprocess exit in the interval between a received request and its response. The parent checks SQLite integrity, pending intent, the unaffected receipt and disarmed state. The disk-full test uses a local page limit. It must never fill a host filesystem. The client fixtures inject a synchronous sampler for manually stepped observations. A13 exercises the actual background sampler. Browser API fixtures cover the restart controls at 320 px alongside the existing live account tests.

## Regression register

IDs are stable. Associate each with a concrete test name or integration script when implemented. An ID in this table alone is not a passing test.

| ID | Scenario and acceptance |
| --- | --- |
| D19 | Accept only a reviewed new annotated release on main. Reject unprotected, forced, deleted, moved, mismatched and out-of-order tags |
| D20 | Match the CLI, authenticated dashboard response and visible footer to VERSION. Test the standalone candidate and stable README with tag-pinned source links, screenshots, icons and unchanged page anchors. Check pinned install copy, both verified platform manifests, revision, layer sizes, digest integrity and deterministic compression, bounded unpacking and rejection of truncated or concatenated streams |
| D21 | Exercise immutable policy, pagination, missing tags, denied reads, interrupted uploads, identical retries, digest conflicts and a competing writer |
| D22 | Require stable-only promotion using the same index, with verified previous pointer and separate approval. Reject conflicting tag listings |
| D23 | Reject missing or additional earlier versions, a disappearing or reassigned stable pointer during promotion, duplicate response fields, contradictory empty repositories and disguised release headings. Require zero affected tag writes |
| D24 | Exercise the workflow's event selection with branch, PR, schedule, manual and release inputs. Reject unknown events. Keep fast and full checks mandatory in their respective runs. Isolate cancellation by event, require full verification for tags and restrict artifact staging to tag pushes |
| D25 | Distinguish Hub and registry authentication, policy, listing, layer and manifest errors. Reject malformed or missing credentials before network access. Inject private response bodies, connection errors and signed upload URLs. Check exact safe messages and zero automatic retries after a refused or uncertain write |
| D26 | Reject a known personal token prefix before sending an organization login. Use synthetic values to verify both login identities, the namespace-scoped metadata route, safe diagnostics and the documented minimum scopes |
| D27 | Pull the verified index once per isolated platform job without credentials. Exercise the workflow shell for both architectures, missing digests, pull and inspection failures, wrong platforms and wrong versions. Block stable promotion until both jobs succeed |
| D28 | Recreate a populated single-drive installation, switch a stopped copy to reordered JSON with a missing second drive, then reopen both independently twice. Preserve authentication, thresholds, history, folder results and exactly one outage incident. Reject a wrong prior version and any unexpected integrations |
| P03 | Keep credentials scoped to protected writer steps. Validate pinned workflow actions, environment switches, no branch or PR writer and no cross-host redirects |
| N05 | A 503 followed by a missing drive and a second critical incident must send only the new reading on retry |
| N06 | 5,120 queued updates across 64 drives retain one pending item per drive. Reconnecting invalidates older work |
| N07 | 2,000 simulated failures with HTTP 429, 503, 403, 500 and lost responses. Require bounded attempts and successful recovery |
| A30 | Change or remove the other writer’s secret immediately before dispatch. Cancel the action and verify zero client writes. Check both directions across temporary and final paths and allow independent drives |
| A31 | Race two authenticated cancellations. Exactly one succeeds, the other reports a conflict. Persist no waiting receipt |
| A32 | Both clients accept a pause then drop the response. Persist uncertainty across restart and never resend automatically |
| R09 | Repeat critical incidents and recovery for 1,096 days with monthly reopens, bounded history, no duplicate alerts and an intact database |
| R10 | Run 1,000 pairs of new arrivals. Require fresh stability and at most one action per plan |
| D18 | Check exact project licence bytes in source and runtime, certificate source and digest, image licence label and component inventory |
| P02 | Reject unexpected, missing, duplicate and private paths. Verify reproducible archives, read-only CI, pinned actions and issue templates |
| N04 | Missing drive returns full, including a restart or an interrupted recovery. Alert once for fresh pressure |
| S10 | Real unmount propagation and replacement. A pinned private bind retains visible capacity but cannot approve a job |
| S11 | Keep protected device identity across restarts without pinning a transient container mount ID |
| S12 | Inside the private mount namespace, verify a bounded 8 MiB tmpfs with 64 inodes, trigger real byte and inode exhaustion separately, then check critical holds, blocked starts and recovery delay for both queues |
| S13 | TestS13LateReader rejects a response that wins the timer race after a simulated suspend |
| S14 | TestS14MissedRecovery enforces the full recovery period after an overdue check or a clock rollback |
| S15 | TestS15ConcurrentDashboard publishes a fresh reading during dashboard collection without a false stale state |
| F05 | Cancel an empty scan and timestamp an interrupted open for the cooldown |
| F06 | A partial scan preserves the last completed comparison and cannot bypass the retry delay |
| F07 | Replace the configured root during a scan. The old descriptor cannot establish a complete result |
| F08 | Correct the clock after a restart. Hide future results, scan immediately, persist a new baseline and apply the usual cooldown. Only compare strictly increasing timestamps |
| F09 | Require refusal to scan at 5% available space, 2% free inodes and exhaustion. Keep the actual directory identity for F06 and F08, with deterministic available space and inode counts. In the browser, verify the live scan on a private 8 MiB tmpfs with 128 inodes and confirm the scan action disappears on a simulated critical reading |
| U11 | Drop the initial dashboard, the read after setup, and a login request. Clear fields, focus retry and fetch actual session state. Require exactly one setup submission |
| U12 | Disconnect during a rules edit. Keep sign-out available and disable stale navigation. Recover with the correct status, drive reading and draft. Remove the drive and verify the editor closes |
| U13 | Return an incomplete dashboard during client checks. Discard obsolete job actions, avoid a false storage-only report, preserve master disable and recover the list |
| U14 | Reach job 101 in both estimates and decisions. Check exact action token, long labels, keyboard focus, page bounds after shrinkage, drive changes and missing demand |
| U15 | Accept a selection after a normal poll. Refuse a late choice after observed disarm, removed receipt or sign-out and a late read after sign-out. Count intercepted uploads |
| U16 | At 4,096 exclusions hide unavailable controls. Check the armed and pending states, cancellation and one keyboard-confirmed cleanup request |
| D14 | Reject null scalar volume settings including mixed case. Preserve null collections and a default rule pointer |
| D15 | Reject known setup codes on offline password reset. Verify generated, external, retired, old schema-2 and repeat reset cases. Preserve the prior password on rejection |
| D16 | Reject positional arguments, repeated data paths and mixed maintenance flags without printing a code. Exercise the exact documented reset pipe with spaces and a simulated failure |
| D17 | Back up the entire stopped named-volume state, reset over stdin, require new login and old password rejection. Restore to a new volume, require the original login and reject the later password |
| D07 | Refuse a missing, empty, foreign or unversioned database and orphaned key. Preserve the evidence |
| D08 | Replace the lock file, directory or database with the server open. Prevent a second controller on the original directory and reject further journal writes |
| D09 | Detect live truncation during an unchanged poll, including a path with spaces, percent characters and Unicode |
| D10 | Verify the rollback journal, synchronous EXTRA and busy timeout again after reconnecting |
| D11 | Cold backup, positive upgrade, missed polling window, settings change, restored prior binary and identity rejection |
| D12 | Lose the lock between polls, request a targeted pause, require zero commands and disarm. Replacing the lock cannot silently clear the fault |
| D13 | Reject damage to an otherwise unused SQLite page at startup without rewriting the damaged file |
| H02 | Actual loopback NFSv4 hard mount inside an ARM64 guest. Stop nfsd, retain last good capacity, keep local polling alive, recover through dwell, shut down during a second outage, restart and validate both filesystems |
| H01 | Abrupt ARM64 virtual guest interruption, ext4 recovery, quota exhaustion, stop on failed writes, restart, persistence and filesystem consistency |
| D06 | SQLite page limit reached while recording intent. No command, no phantom pending record on restart |
| A09 | Client disarm, removed or replaced job must invalidate the old hold |
| A10 | Missing credentials on boot, failed peer on a shared device, independent opt-in, lost mapping and unverified peers |
| A11 | Restart without file data, duplicate attachment, wrong file, stale cancellation, corrupt state and failed writes |
| A12 | Abrupt process exit after submission dispatch. No retry or rearming, other waiting items recoverable |
| A13 | Detach after a poll but before a command. Require another observation and recheck all aliases |
| A14 | Unknown external writer may point at a different drive. Block new admissions across queues |
| A15 | Monitor projection keeps all demands on separate pools and adds aliases |
| A16 | Split example, legacy mappings, marker checks, path validation and per-job allowance limits |
| A17 | Atomic exact-fit and one-byte shortage, dry run, blocked and unmanaged writers, waiting order, stale, pinned, dwell and shared routes |
| A18 | Repair and unpack modes, missing allowance, unsupported mode and integer overflow |
| A19 | Count confirmed bypasses only. Preserve unrelated work, FIFO and expiry of the two-minute preference |
| A20 | Partial and fast-finishing torrents, full final copy, state, temp preference, mismatched API and malformed sizes |
| A21 | Unknown demand cannot lose a staging check. Recheck both mounts after journalling and reject overlapping independence |
| A22 | Device changes and pool merges invalidate a pending stability window |
| A23 | Offline full payload, partial torrent, NNTP, PAR2, 7z, concurrent transfers, selective hold, post-processing and failed recovery. Separate tagged transfer lab |
| A24 | Active SABnzbd processing invalidates admission and restart timers across both shared and distinct devices. Require fresh dwell on return |
| A25 | Bounded additional reads during a new torrent’s initial verification. Preserve cancellation and reject extension for a different hash, a seed or a previous job |
| A26 | TestA26InFlightPreflight never accepts the result of a check started before the refresh request |
| A27 | TestA27EmptyPlan keeps waiting items visible and cancellable when the planner has no matching rows |
| A28 | Save the last exclusion across restart. Keep holds and scheduling intact. Keep an existing pause on a failed exclusion write. Reject stale actions, unverified clients, failed writes and ambiguous state |
| A29 | Disarm on an unrecordable manual override. Retain paused and seeding identities seen in either queue reading. Verify that a full list with 4,096 live matches cannot be cleared. Abort on missing fields, interruptions and credential rotation. Verify both real clients in every isolated profile |
| P01 | Check private filenames, staged and committed blobs, credentials, personal contact patterns, image metadata and redacted diagnostics. An unreadable or ambiguous snapshot must fail |
| P04 | Detect synthetic Docker Hub personal and organisation access tokens in prose, shell, code, filenames and simulated index and commit blobs. Require redacted diagnostics and no output ZIP |
| P05 | Accept exact reviewed upstream notices only at their original path. Reject extra contacts before the patent supplement, copied exceptions, edited or removed contacts and even whitespace drift |
| S01 | Valid config, no drives, duplicate IDs, invalid interval and relative or disallowed paths. No implicit root monitoring |
| S02 | Available vs total free including reserved blocks, empty, zero available, zero capacity, huge values, overflow and percentage rounding. Use integer comparisons at boundaries |
| S03 | Healthy, exactly warning, exactly critical and nearby values. A missing, replaced, unreadable or timed-out target never turns into a healthy reading |
| S04 | Inject time. A stale sample shows age and last good reading, never a current green state. A blocked sampler cannot starve the others or spawn unlimited workers |
| S05 | Page refresh, health checks and repeated API calls use the cached sample. One configured interval gives at most one scheduled check per target. Clean shutdown cancels work |
| S06 | Missing bind source, fallback directory, read-only monitor, quota, wrong device, two aliases, network mount loss, remount and pinned bind. Report when identity cannot be known |
| S07 | Warning, critical escalation, jitter near thresholds, stable recovery and restart mid-dwell. No alert storm or early clear |
| S08 | Edit a single drive, validate units and order on the server, cancel, save, reload and restart. Other rules remain unchanged |
| S09 | State full, locked, corrupt or read-only. Surface degraded state, bound retries, never allow a new write to an external client with an unreliable journal |
| U01 | Real rendered page at 320, 390, 768 and 1440 px, keyboard, light/dark, long labels, empty and stale states. Tap Drive rules at 320, 390, 510 and 511 px and verify a touch can start a simulated folder scan. With no services visible, assert no provider names, service requests or hidden credential forms |
| U02 | Validate authentication, authorisation, setup, session expiry, CSRF, safe display of untrusted labels, and diagnostic redaction. Default health returns no sensitive details |
| U03 | Require server proof, validate username and password, limit attempts, race two setup requests, preserve schema 1 settings on activation and refuse missing schema 2 accounts. No key-only sign-in, plaintext password storage, post-setup code retrieval or session before commit |
| U04 | Replace a password only on an existing claimed, stopped instance through local stdin. Refuse weak input, empty state and concurrent operation. Verify a fresh salt, old login rejection, new login and no setup replay |
| U05 | Verify request markers, origin, fetch metadata, rejection of duplicate headers, cookie scope and logout |
| U06 | Refuse duplicate or ambiguous JSON keys, invalid raw UTF-8 and a null document. Allow the same keys in separate objects |
| U07 | Test landmarks, forms, names, errors and repeated controls in the full browser matrix |
| U08 | Restore keyboard focus during polling, preserve open disclosures and avoid unchanged live announcements. Verify focus reaches form errors and folder sort state is exposed |
| U09 | Verify normal text, field, history and focus contrast, forced colors and custom spacing at desktop and phone sizes |
| U10 | Remove private state on expiry, test delayed replies and failed logout, retry after reload and invalidate two views sharing a real cookie |
| C01 | Add connection, failed login, unexpected response, timeout, invalid certificate, insufficient capability, successful test then save. No settings unlocked for an unverified endpoint |
| C02 | Editing credentials invalidates verification. No stale asynchronous response re-enables settings. Disable, disconnect, outage and reconnect affect the selected service only |
| C03 | Test calls do not change queues. Verify no secrets in HTML, logs, URLs in error reports, exports or redirects. Reject unintended destinations |
| C04 | Read-only library root mapping, missing destination and service isolation. No Radarr or Sonarr writes |
| C05 | Require direct bounded credentials, reject symlinks, extra hard links, embedded nulls and excess data |
| C06 | A failed credential read during retest invalidates the earlier verification. Require a new successful test before saving |
| C07 | Reject credentials inside monitored paths and never wait for a pipe writer |
| N01 | Two servers share a topic and identical drive labels. Titles, templates, preview, scope and recovery remain distinct |
| N02 | Retry, timeout, rate limit, invalid token, escalation, cooldown and restart deduplication. Never send an obsolete warning after recovery |
| N03 | Deliberate test delivery to a fake receiver. Preview makes zero sends. A broken receiver cannot delay disk sampling |
| F01 | No traversal until requested. Bound depth, root, I/O, workers and memory. Cancel, load spike, denied paths and partial scan leave monitoring alive |
| F02 | Symlink loop, path swap, nested mount, hard links and sparse files. No directory escape, file-body reads, accidental duplication or writes |
| F03 | Size sorting, stable drill-down, skipped counts, exclusion, stale and incomplete snapshots. UI labels estimates honestly |
| F04 | Baseline unavailable, comparison interval, rename, growth, negative change, cancellation, retention and restart. No false 24-hour claim |
| Q01 | Supported qBittorrent versions, selected bytes, known preallocation, partial, force-start, checking and seeding states. Monitoring makes no mutations |
| Q02 | SABnzbd incomplete, repair, unpack, extracted destination, post-processing, unknown expansion and global pause. Separate and shared volumes |
| Q03 | 100 GB shared example, exact fit, one byte over budget, reserve, concurrent client arrivals. Assert no double spending |
| Q04 | Multi-pool allocation is atomic. No leaked budget after a failed fit. Existing commitments charged once. Unrelated drives continue |
| Q05 | Unknown demand, stale sample, unsupported action, unverifiable mapping or missing volume. No speculative start. Explain each decision |
| Q06 | Replay identical input deterministically. Include arrivals five minutes later, completions, restarts, user priority, recovery and an oversized job that still cannot fit |
| A01 | Manual pause before monitoring, manual intervention during hold, keep-paused override, disconnect and re-add. Never resume unowned work |
| A02 | Crash before send, after send, after confirmation, duplicate delivery, lost response and stale journal. Reconcile conservatively |
| A03 | At critical, hold affected active downloads and eligible new arrivals only. Never stop seeders or excluded jobs. Do not pause all |
| A04 | Confirm recovery dwell, restart resets timer, recheck fit after each admission, pause-only stays paused and loss of capacity cancels the next start |
| A05 | Simultaneous events, overlapping polls and rule changes. No duplicate command, race, stale action or bypass of master disable |
| A06 | Real isolated qBittorrent single-job transitions, supported versions and unaffected seeding. No external peers required |
| A07 | Real isolated SABnzbd per-job transitions and noninterruptible stages. Test with local synthetic data and no outside providers |
| A08 | Both clients on one pool plus another pool. Restart either client, add jobs during a hold, lose the mount and restore it. Only verified owned work resumes |
| D01 | Compose validation, temporary read-only targets, non-root, no new privileges, startup with bad config, health, signal shutdown and persistent data permissions |
| D02 | Upgrade a populated prior state, rollback with backup, interrupted migration, duplicate start and schema mismatch. Preserve settings, incidents and holds |
| D03 | Release dry run, previous tag, notes, image labels, platform manifests, fresh deployment and upgrade on supported architectures. No publish from PR or dev |
| D04 | Resolve both Compose examples. Refuse an unset storage path, check read-only bindings, use the actual single-volume command and create and recreate an isolated non-root container with the same fresh named volume. Verify code persistence and absence from logs, then create the administrator, recreate the container, sign in, check live capacity and sign out via a temporary loopback probe |
| D05 | Require identical pinned compose.yaml, README and Docker Hub YAML, matching published image and pull, correct setup commands, nonempty local screenshots, no secret assignments in the example and a one-line short description. Reject a local, floating, dev or unrecorded tag, drift in storage or port settings and one byte past either Hub limit |
| R01 | Idle sampling cost, repeated page refreshes and many drives. Confirm no directory traversal, no content reads and no write amplification |
| R02 | Large synthetic tree, rate limits, cancellation and repeated scans. No unbounded memory, ignored cancellation or permanent interference with polling |
| R03 | Real process, concurrent dashboard requests, million-file tree, repeated critical and replacement faults, restart and resource budgets. Longer hardware soaks and network retries remain open |
| R04 | Both active clients on single and split mounts, injected sampler outages, pending work, recovery and payload integrity |
| R05 | Exclude expired and future chart points and allow history to progress after a clock correction |
| R06 | 172,800 samples, 960 incident transitions, daily database restarts, bounded history and SQLite integrity |
| R07 | Repeated joint plans for 128 active and 32 waiting jobs across six states, plus an allocation budget on the 2,032-job benchmark |
| R08 | Replay 365 days of changes. Check 13 reopens, 168 hourly points, 200 incidents, no rearming, SQLite integrity and a sampled database size of at most 1 MiB |

## Machine-readable policy examples

[admission.json](../tests/fixtures/admission.json) uses decimal GB for readability. Each pool array is `[free, reserve, outside_buffer, committed_extra]`. A job is `[id, demand_by_pool, expected]` in decision order. `null` means unknown. `fit` consumes simulated budget, `hold` consumes none and `review` cannot be decided safely. `remaining` is the expected final budget per pool. This data assumes opt-in and eligible jobs. It does not confer ownership or authorise a command.

P4c must feed **all** examples to the production Go planner, converting inputs to bytes and comparing decisions plus final budgets. Add one-byte boundaries, order changes and property tests for nonnegative budgets, determinism, aliasing and atomicity. The Python arithmetic check only catches inconsistent example data.

## Evidence and resource budgets

Suggested targets for an initial Linux measurement with four local volumes, 30-second checks, no open browser, no scans and no clients are under 1% of one CPU core on average and under 64 MiB RSS after warm-up. These are engineering targets, not measured claims. Report hardware, OS, architecture, tool versions, sample count, elapsed time, RSS, CPU, filesystem calls and bytes written. Measure at least 15 minutes after warm-up for a baseline. Use short deterministic CI tests to guard the hot path and a longer run for release candidates.

Compare the same workload before and after performance-sensitive changes. Investigate sustained regressions and explain accepted tradeoffs. Check normal, degraded, active-scanning and busy-queue modes separately. Distinguish an emulated run from native hardware. A cross-compile only proves the binary builds.

## 0.4.0 additional regressions

Repeat the existing baseline at each boundary. Exercise a closed console, a rotated code and an expired claim. Try the folder manager from two drives, invalid input, lost access and denied clipboard access. Test mixed rules, stale revisions, failure in the last write and a disappearing target. Test a new topic, a replacement and cancellation. Check keyboard navigation and narrow screens. Test the optional Android project with synthetic broadcasts and an empty installation only.

For the stable build, render and compare all four pinned installer files for 0.3.0, 0.4.0-rc.1 and 0.4.0. Check that the public stack remains on the last verified version during review. Exercise upgrades from 0.3.0 with a paused process, restart and restore of a stopped backup on both Linux architectures. Record emulation separately from hardware results.
