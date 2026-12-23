# Security and accessibility review

**Private development build · 0.1.0-dev · schema 2**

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

### Boundaries that still matter

- The HTTP listener has no TLS termination. The API accepts local non-browser clients with the request marker and proper authorization. Browser requests with an Origin must match the request scheme, hostname and port. The app does not infer a trusted origin from forwarding headers. A TLS-terminating reverse proxy sending plain HTTP to the app with an HTTPS Origin is outside this tested configuration.
- Session cookies are HTTP-only and same-site Strict. They use Secure when the request reaches the handler over TLS. The built-in HTTP listener therefore depends on the trusted local transport. The API path narrows cookie delivery. It cannot isolate untrusted services on the same host. Do not expose this service directly to the internet.
- Browser storage can be disabled. In that case the current tab still conceals its data, while reload protection and cross-tab notification may be unavailable. A failed request cannot prove remote revocation. Sign-out ends dashboard access. Background monitoring and already authorised work have a separate lifecycle. Use **Disable all** to turn off protection.
- File checks cannot prove the identity of a remote filesystem or discover every alias created by the host. O_NONBLOCK prevents waiting for a pipe writer. A failed network filesystem can still block a regular-file operation. Keep secrets and SQLite local and separate from monitored data. Protect backups against users with access to the host or Docker engine.
- Provider endpoints are trusted deployment configuration. Only the server reads credentials. The review retained redirect refusal, bounded responses, notification retry limits, protection receipts, manual-pause safeguards and monitoring-only defaults. Use trusted descriptors only. No queue control can guarantee disk capacity.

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
