# Security and accessibility review

## Inspecting capacity history in 0.2

Request longer history only for the selected drive. Keep drive IDs out of URLs and the cursor out of persistent browser storage. Clear the selection when a drive loses access, the session ends or the user changes views. A verified drive and the usual dashboard filters are required for an extended series.

Run the existing [accessibility checks](#reproduce-locally) with the selected reading and short history states at both widths in both themes. Require touch and keyboard access, a readable timestamp below the plot, control names, a visible focus ring and retention of keyboard focus during dashboard refreshes. Include the slider and adjacent controls in hands-on assistive technology testing.

**Original review · 0.1.0-dev · schema 2**

DiskBeacon runs a single administrator account on a local HTTP server. This review covered the application source, configuration, local browser UI, deployment examples and simulated failures. The tests used synthetic data and disposable services. No user storage, live accounts or public repositories were involved.

## Before updating

1. Stop the service and back up state, deployment files and credentials together. Keep the same original state volume. Follow the [upgrade and rollback guide](GUIDE.md#upgrading-an-earlier-install).
2. Keep the dashboard on loopback or use the documented SSH tunnel. Use one trusted hostname per service where possible. Browsers can send a cookie to a different port on the same host. On a shared machine, use a dedicated browser profile and avoid untrusted local services.
3. Check that the setup file and every provider credential are separate, directly readable **regular files** outside monitored paths. A symlink in the path, a second hard link, a named pipe or a world-writable file is refused. Use a private local directory, owner-only permissions where possible and a read-only bind for each secret. Keep the file accessible to the application UID. A managed secret supplied through a symlink needs a direct file mount.
4. Save configuration as one UTF-8 JSON object, with each field given once. The limit is 128 KiB. Check the [provider examples](GUIDE.md#optional-connections). Retest after changing credentials. Never remove state or loosen file permissions to get past a failed check.

No password change or schema migration is required. Existing in-memory sessions end on service restart. Protection starts disarmed. A failed sign-out now hides the dashboard and offers **Retry sign out**. Until the server confirms, assume the old session may still be valid. Retry while connected. Clear site cookies on a shared browser before leaving it. Restarting a stopped or isolated deployment invalidates all in-memory sessions, including any copies of the old cookie.

## Security findings

| Priority | Observed condition | Correction and evidence |
| --- | --- | --- |
| High | An expired session could leave a verified connection picker and private display state in memory. A failed logout kept the dashboard visible. | `web/app.js` clears the private view immediately, retires outstanding reads and offers a retry. The browser shares a one-bit pending flag across tabs when local storage is available. Tests cover a delayed read, failed logout, reload, retry, expiry and a second real tab. U10 |
| High | A failed credential read during a new connection test left the earlier approval available when the original file returned. | `providers.go` drops the old approval and client cookies before reading credentials for a retest. Saving needs a fresh successful test. No test sends a notification or changes a queue by itself. C06 |
| High | Provider and setup reads followed indirect paths. A named pipe could hold up credential checking. Configuration size was checked only after reading the file. | `input.go` bounds reads, checks the opened file and opens nonblocking. Credentials use Linux no-symlink resolution. `app.go` and `storage.go` reject credentials under a configured monitored root. C05, C07 |
| Medium | Repeated fields, including differences in case or JSON escaping, could change which setting or action the Go decoder selected. | `storage.go` and `input.go` accept one UTF-8 object with distinct fields. They preserve legitimate repeated field names in separate volume objects. U06 |
| Medium | Origin checking accepted values containing a path, extra origin headers or the wrong scheme. The session cookie was sent to every path on the host. | `http.go` requires one request marker, validates supplied browser metadata against the actual origin and scopes the HTTP-only Strict cookie to `/api/`. Cookie expiry uses the same path. U05 |

These priorities reflect impact in the intended home-server deployment. The request tests exercised local handlers with deliberate test headers. They establish stricter input checks. They do not establish that a normal browser could previously bypass every other protection.

### Shared folder review for 0.3

A signed-in owner can explicitly request the existing extra read-only locations on a monitored system drive with current scan permission. This discloses their exact host paths to the owner, including parent names hidden by short display labels. Keep the connection private. The request sends only an action, a drive ID and a revision. The reader verifies mirrored binds and excludes unshared host paths. Any ambiguous mapping prevents review. Only the owner can verify external Compose settings.

The browser discards proposals on close, access loss or a changed inventory. A clipboard, backup or exported YAML can retain paths outside DiskBeacon. Keep all three private. Review on-disk links, contents, mount points and permissions before sharing. A read-only mapping protects against writes but still grants read access.


### Boundaries that still matter

- The HTTP listener has no TLS termination. The API accepts local non-browser clients with the request marker and proper authorization. Browser requests with an Origin must match the request scheme, hostname and port. The app does not infer a trusted origin from forwarding headers. A TLS-terminating reverse proxy sending plain HTTP to the app with an HTTPS Origin is outside this tested configuration.
- Session cookies are HTTP-only and same-site Strict. They use Secure when the request reaches the handler over TLS. The built-in HTTP listener therefore depends on the trusted local transport. The API path narrows cookie delivery. It cannot isolate untrusted services on the same host. Do not expose this service directly to the internet.
- Browser storage can be disabled. In that case the current tab still conceals its data, while reload protection and cross-tab notification may be unavailable. A failed request cannot prove remote revocation. Sign-out ends dashboard access. Background monitoring and already authorised work have a separate lifecycle. Use **Disable all** to turn off protection.
- File checks cannot prove the identity of a remote filesystem or discover every alias created by the host. O_NONBLOCK prevents waiting for a pipe writer. A failed network filesystem can still block a regular-file operation. Keep secrets and SQLite local and separate from monitored data. Protect backups against users with access to the host or Docker engine.
- Server-managed endpoints are trusted deployment configuration. Only the server reads mounted credential files. The review retained redirect refusal, bounded responses, notification retry limits, protection receipts, manual-pause safeguards and monitoring-only defaults. Use trusted descriptors only. No queue control can guarantee disk capacity.

## Website credentials in the 0.2 development build

The signed-in administrator may explicitly send new credentials to a selected service. Use HTTPS between the browser, DiskBeacon and the service. LAN HTTP is unencrypted. A trusted address is essential. The web editor restricts HTTP to private addresses and pins the tested IP. It validates resolved addresses again at each new dial, connects directly without an environment proxy, preserves TLS hostname validation and refuses redirects. Do not rely on these checks as a network firewall. Limit service egress where possible. Operators who need a dedicated loopback listener must configure it outside the website.

The browser receives no saved tokens, passwords or topics. A draft can remain in process memory for five minutes. Save binds a tested draft to a session and a revision. The application stores all website settings together as authenticated ciphertext using AES-GCM with random nonces and a separate, local mode-0600 key. The key protects against disclosure of the database alone. A full backup or a compromised application account can expose credentials. Keep backups private, rotate compromised tokens at their providers and keep the original state directory intact. Removing an entry cannot erase old backups.

The local preview restricts browser API requests to the same origin and rejects redirects. For website download clients, reuse is bound to the existing service, endpoint, username, HTTP pin and original mapping. A changed address or username clears a typed replacement. The server independently checks these restrictions and refuses a saved credential when the original drive is no longer monitored. Each service can have one test in progress. A blocked service does not hold the settings lock during DNS or network access.

## Accessibility findings

| Area | Observed condition | Correction and evidence |
| --- | --- | --- |
| Page structure | Setup and login lacked a visible main landmark. | Each signed-in or signed-out view has one visible main landmark. User labels, setup help, password-manager attributes and the signed-in skip link remain available. U01, U07 |
| Keyboard navigation | Five-second updates displaced focus from expanded disclosures. A replaced control could lose focus or match a different kind of button. | Restore the specific control or disclosure, preserve the expanded state, and focus the destination when the old control disappears. Move focus to a failed settings submission. U08 |
| Repeated actions | A queue with two clients or multiple jobs repeated buttons with little context. Sorting used only a visible arrow. | Groups and button descriptions name the job, client or connection. The folder sort exposes its pressed state. The chart describes its start, end, low and high readings. U08 |
| Status announcements | The current status was rewritten every poll even when unchanged. | Announce changes without replacing an unchanged status text node. Preserve the last reading and mark the panel unavailable on connection loss. U08 |
| Contrast | Pale input borders and the light history line fell below 3 to 1. The original focus ring and stale label had too little margin against the brightest part of the patterned background. | Stronger borders, a theme-aware line, a white focus indicator on the dark panel, a lighter critical label and forced-colors support. U09 |

### How the interface was measured

Phase 12 added an interrupted session check with keyboard focus on **Retry dashboard**. The follow-ups cover offline editing, incomplete connections, the last page of a long queue and a full exclusion list. Testing 20 views, two themes, two widths and three browser engines gives 240 combinations. See the [pre-release review](PRE-RELEASE.md).

The file picker has a separate consent check. A normal refresh may occur during a choice. Leaving the view, signing out, losing contact or observing that the client or receipt no longer qualifies invalidates that choice even if the state later recovers. The browser checks again after reading the file. The server still validates submissions independently. A change that happens entirely between observations can go unseen.

The suite uses the actual embedded assets and an intercepted local API fixture. The Phase 11 suite checked 15 views in two color schemes at 320 and 1280 CSS pixels per browser. The views include setup, sign-in, storage, expanded storage help, rules, a rejected save, storage-only connections, the picker, a verified connection, paired protection, expanded protection help, stale storage, no drives, read-only mode and unconfirmed sign-out.

The scanner runs the WCAG A and AA tags supported by axe-core 4.10.3 through WCAG 2.2 plus best-practice rules. Automated tools can leave contrast unresolved over gradients. Additional assertions calculate relative luminance from rendered CSS with a conservative bright bound for the gradient and dot overlay. The threshold is 4.5 to 1 for normal text and 3 to 1 for input boundaries, the history line and the tested focus ring. Unexplained incomplete rules or affected elements outside that panel fail the test. The tests also exercise forced colors and modified spacing. Pixel widths and simulated preferences cannot establish physical touch ergonomics or a screen reader's spoken output.

### Development checks for 0.2

The matrix includes 120 views per width and theme. Test password correction, interrupted registration, returning sign-in help, remembered drives, changed server settings and an expired session. Verify that stale picks clear and keyboard focus reaches the recovery action.

Verify mode choices, automatic holds, the uncertain command, action history, monitoring alone and expanded queue decisions. Confirm each button is identified by its client or job. Keep visible focus and a reachable stop on a long queue. Test keyboard navigation and a change of state while editing a connection.

Verify expanded topic drives, a topic needing review, the muted editor, a changed notification server and a stale edit. Preserve disclosure focus during polling. Check state labels without relying on colour and confirm stale secrets and save controls are gone.

Check Timing with Enter and Space, focus on invalid fields after opening a collapsed section, and the change to GB from percentage estimates. Check drive selection on a long list, the stop confirmation, an offline reader and the changed list. Hit-test each line of reader and list status text and measure contrast on its own opaque background. Check all editable share fields and the full YAML review. Measure text on the actual dialog and field surfaces, including help and rollback instructions. Check partial reports, omitted details and focus on Cancel scan during a refresh. Check recent and earlier activity by keyboard, including focus after a refresh removes the earlier list. Check a focused file list open alongside measurement details after a refresh, plus the 88 earlier views covering invalid and valid folder entries, returning owners, muted topics, console help, reader outage, access-only and empty states. Navigate from private proof to drive selection by keyboard. Confirm one primary action and a way to continue with no drives. Test a late file read after clearing the field. Check that polling keeps the name draft and focus, and expiration clears both private data and disclosures. Use synthetic data for every screenshot. Verify the spoken result separately with a screen reader.

For saved client edits, check Keep, Replace and a changed server for each download client. Use the arrow keys to select Replace and confirm the password or API key input appears. Preserve all four saved topic views and the original 70 views, including the nested picker, saved selection and scan progress. Open a child with Enter, toggle it with Space, go back, verify focus, press Escape and check that no folder name remains. Confirm the broader action stays separate and cancellation is available during a scan. Check sharing instructions, permission and coverage. Verify permission alone never starts a scan, focus moves to the eligible action and the picker closes on scope loss. Check reader offline, the drive review card and keyboard focus on the matching original drive. Hit-test each line of the review instructions and measure its contrast against the modal surface. Verify private file selection, the help disclosure and renewal with an expired code. Keep owner files, passwords and console output out of captures. Check new storage inside the native drive dialog with direct contrast and visibility checks on its hint. Use the keyboard to compare a high and low, expand nested folders, poll and confirm that focus remains on the same row. Check the moved-drive form with a long destination. Confirm the full choice stays readable, the original is named and the button remains disabled until a location is selected. Check the ntfy form, its expanded options and both download client editors. No stale toast may cover an input or button. Check the folder picker with keyboard and touch, long names, no choices and a selection invalidated during refresh. Check the offline NAS fields, failed validation, text contrast and widths separately. Verify the optional scan checkbox by keyboard, the consent reset after a selection change and a long untrusted file name at mobile width. For incomplete native dialog contrast findings, hit-test every rendered line and measure its foreground against the opaque dialog. Check both additional host setup and drive selection states. Verify the limited access disclosure with touch and keyboard. Test the separate offline builder without network access, with clipboard permission denied and at 320 pixels. Never capture the private setup code. Verify the warning switch with Space, disabled and expanded settings, low-space scan refusal and a missing drive with warnings muted. Exercise selection, rename, stopped and ignored choices and the replacement disclosure. Check the title, Close button, draft, private session cleanup and text contrast on the active modal surface. Keep the original 25 cases and five [first-run cases](TESTING.md#phase-3-first-run-guidance). Check the discovery summary, expanded storage help and stale list with a long untrusted name. Confirm that refresh does not steal focus or submit a path. Verify the first-run disclosures, drive status and validation without exposing private data after logout. Verify the name editor at 320 and 1280 pixels in both themes with Chromium, Firefox and WebKit. Test closing with Escape, recovering a draft while offline and clearing the dialog when a session ends.

Axe 4.10.3 may report that the dashboard behind a native modal partly obscures its text. The harness still runs every axe rule. For help and validation text in the server and sharing dialogs it also checks that a modal is active, the background is opaque, the text is unobstructed at multiple points on every line and the measured contrast is at least 4.5 to 1. The input and read-only YAML fields must show actual values, pass nine visibility checks each and meet the same contrast ratio on their own backgrounds. Only the specific incomplete contrast result on a measured element can rely on this evidence. Any violation or other unresolved result outside the separately checked gradient fails the run.

### Reproduce locally

Use the [development prerequisites](GUIDE.md#development). Run these commands from the source directory in an isolated Linux test environment with browser runtime libraries available. The basic checker includes the live Chromium test and a separate behavioral and color check. The three-engine audit additionally uses the official Playwright Firefox and WebKit builds and a pinned test-only JavaScript library. The application does not download this library.

```sh
set -eu
python3 -B scripts/check.py
python3 -B -m playwright install chromium firefox webkit
work=$(mktemp -d)
npm pack axe-core@4.10.3 --ignore-scripts --silent --pack-destination "$work"
tar -xOf "$work/axe-core-4.10.3.tgz" package/axe.min.js > "$work/axe.min.js"
for engine in chromium firefox webkit; do
  python3 -B tests/accessibility.py --browser "$engine" --axe "$work/axe.min.js"
done
go vet -tags='transferlab,clientlab,mountlab' ./...
govulncheck ./...
```

The test verifies the script SHA-256 before using it. Update the digest only after reviewing a new version. Run the [regression matrix](TESTING.md) and [hardware rehearsal](QUALIFICATION.md) as applicable. A missing browser, mismatched digest, timeout or unresolved unexpected result is a failed check. Retain the report for the exact build.

## Independent review still required

- Have a separate reviewer inspect the trust boundaries, credential handling, session lifetime, recovery authority, storage consent and dependency inventory. Confirm the deployment's browser origin, local permissions, host mounts and network exposure. Validate the public privacy and release checklists independently before distribution.
- Use NVDA or another desktop screen reader and VoiceOver or TalkBack on a physical phone. Walk through setup, reading a critical drive, changing limits, understanding a held job, cancelling an action, expiry and failed sign-out. Verify announcements once, focus visibility, error recovery, 200% and 400% zoom and narrow reflow. Include someone who relies on those tools.
- Keep the physical NAS, native ARM64 and power-loss gates open. See [the evidence log](EVIDENCE.md) and [release process](RELEASES.md). This local review provides development evidence only. It does not certify conformance or authorise a release.
