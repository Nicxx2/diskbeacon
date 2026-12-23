# DiskBeacon · interface guide

The application in [the embedded UI](internal/beacon/web/index.html) is the implemented design. The standalone review page is generated from it by [the offline generator](scripts/offline.py). Production uses real filesystem readings independent of scan totals. Rules are available without integrations. Recovery can equal capacity. Amber or coral state labels distinguish pressure. The original simulated prototype below is preserved as a historical visual reference.

Open [preview.html](docs/preview.html) locally to explore the intended layout. The sample servers are fictional. The server switcher, synthetic scan results, resource figures and recovery button illustrate future states. Production must show only measured data and implemented controls. Product and safety rules override sample values.

## First visit

When setup or sign-in has an uncertain result, clear credentials and offer **Retry dashboard** and **Sign out**. Focus the retry button. A retry only reads the current session. Use the server's reply to show setup, sign-in or the dashboard. Never repeat an account submission automatically.

Show an account form before any private dashboard data. Keep the keyboard skip link with its dashboard destination, hidden during setup and sign-in. Explain the one-time setup code and put retrieval instructions under a disclosure. Allow password-manager paste, ask for confirmation, and give specific validation feedback. Returning users see only a username and password. Never include a server name, drive details, active connection or password in the signed-out screen. The explicit local stateless mode skips sign-in.

## The first screen

Lead with the drive requiring attention. Keep the current selection stable while the operator is working. The first question is “How much free space is left?” The next is “What needs attention?”

| Area | Desktop | Phone |
| --- | --- | --- |
| Header | DiskBeacon, Overview, Rules, Connections and the server label | Wrap navigation below the label. Hide a single-choice selector |
| Drives | Left rail with name, state, free space and a thin capacity bar | Native drive selector above the detail view |
| Selected drive | Large available figure, usage gauge, path, status, last check and next useful action | Stack the details. Keep free space and status visible without horizontal scrolling |
| Below | Local incidents, then optional folder growth and verified services for this drive | Stacked sections with expandable rows |
| Cost | Poll interval and actual scan state. Show resource measurements only when available | Compact text with a timestamp |

**P1a** has a real overview, drive selection and honest empty, error and stale states. Omit unfinished nav, buttons, placeholder charts, sample events and resource numbers. Add Rules with editable rules. Add Connections only when there is a working adapter. A healthy install stays quiet.

Use a neutral off-white or dark slate background, a deep navy summary, mint/teal highlights, amber warnings and coral critical states. Use text and shape alongside colour. Use system fonts, tabular figures and short labels. Respect system colour scheme and reduced motion. Provide focus indication, clear errors, accessible labels and touch targets around 44 px. Keep decorative overlays out of pointer hit testing. Check 320, 390, 768 and 1440 px, keyboard only, long names and large numeric values.

## States and flows

- Announce status changes once. Preserve focus and expansion across polling, identify repeated actions by their client or job, expose the active folder sort and focus a failed settings submission. Keep keyboard focus distinct on both light cards and the gradient. A lost sign-out reply must hide private data, explain the uncertainty and leave a keyboard-accessible retry.
- Freeze stale readings and navigation together on loss of contact. Keep sign-out available. Refresh the status and drive list around the current editor. A draft belongs to one drive and must close if that drive disappears.
- Present large queues in pages of 100. Focus the new range on keyboard navigation. Restore focus by job token after updates and move back into range when the queue shrinks. Keep **Disable all** reachable during a partial client check.
- At the exclusion limit, hide actions that would require another slot. Explain the limit in Connections and show cleanup only with protection off and no pending check, degraded state or unresolved action. Require confirmation and explain what can become eligible on rearming.
- **No drives** · Explain how to map a read-only directory. Never substitute the application filesystem. For unknown capacity show “Unavailable” and a reason. Keep the last reading visually distinct from a current sample.
- **Rules** · Show the selected drive, unit, warning, critical, recovery, dwell and interval. Validate before saving, show the error beside the field and preserve edits after a failed save. Separate the scan schedule from capacity checks. Offer sensible defaults, per-drive overrides and cancel.
- **Connections** · In storage-only mode show “Storage only” and “Add connection”. Selecting a provider reveals endpoint and credential inputs. A failed check shows the reason and Retry. A verified connection reveals relevant settings. Save explicitly. A newly connected client starts in monitor-only mode.
- **Alerts** · Preview server prefix, drive, event, free space, threshold and optional actions. Show separately whether the destination has accepted a test message. Never expose the token after save.
- **Growth** · Start with “Scan now” and impact controls. Show time, progress, cancel, completeness, largest folders, change since last comparable scan and drill-down. Never suggest deleting files.
- **Recovery** · Surface Needs file on restart with a private short reference, size and time. Require a new queue-enabled mode for reattachment. Separate forgetting a receipt from changing a client job. Explain blocked container mounts alongside capacity.
- **Protection** · Show “Monitor only”, “Dry run”, “Pause only” or “Auto queue” prominently. Show “Auto pause & resume” only for explicitly configured private clients. Explain future recovery on each eligible hold and keep the veto visible. Clearly distinguish new staged files from jobs already in a client. Keep existing holds manual. Put control on Connections and link to it from the affected drive. Separate predicted, requested, verified and failed actions. Explain holds with arithmetic. Show a processing notice even when the download queue is empty, with the same explanation on affected jobs. Link both working and output drives to the same decision view. Label each stage with its drive, required bytes, current budget and any shortfall in text. Show one combined line for aliases. Keep unknown estimates distinct from zero. Include history, a disable control and a way to leave a job paused manually. Never show mock actions as real actions.

Example using a 100 GB reading and a 20 GB reserve

| Job | Status | Explanation |
| --- | --- | --- |
| 150 GB transfer | Waiting for space | 80 GB available for new work before other admissions |
| 30 GB transfer | Eligible | 50 GB of budget remains |
| 15 GB transfer | Eligible | 35 GB of budget remains |
| Manual pause | Left alone | Paused by the operator |

In a real UI, label each decision with its time. Refresh the displayed budget after each decision. Never imply that a held job automatically starts at the recovery threshold if it still cannot fit.

## Preview walkthrough

1. Inspect growth on the first drive. Switch drives and compare the rules.
2. In Connections add qBittorrent. Try the offline address, return to the demo address and test again. Select automatic mode, save, return to Overview and simulate recovery. Open “Try a capacity example” to test five example sizes with the free-space slider.
3. Add ntfy and change the server prefix. Preview the message. Switch servers to check isolation. Disconnect to return to storage-only mode.

The preview implements a simplified visual flow. It has no network access, production validation, saved credentials, real storage, live scheduler or persistence. Reload to reset.
