# DiskBeacon · interface guide

The application in [the embedded UI](internal/beacon/web/index.html) is the implemented design. The standalone review page is generated from it by [the offline generator](scripts/offline.py). Production uses real filesystem readings independent of scan totals. Rules are available without integrations. Recovery can equal capacity. Amber or coral state labels distinguish pressure. The original simulated prototype below is preserved as a historical visual reference.

Open [preview.html](docs/preview.html) locally to explore the intended layout. The sample servers are fictional. The server switcher, synthetic scan results, resource figures and recovery button illustrate future states. Production must show only measured data and implemented controls. Product and safety rules override sample values.

## First visit

Keep account creation and the optional server step separate. Use the same step indicator and disclosure controls for both. Returning owners see sign-in help on demand. A lost reply leads to a session check. Never present an uncertain claim as a confirmed account or ask the user to start over.

Summarise how many drives are visible and ready. Keep a single route into drive selection and use the warning summary to reveal switches and rule review. If the setup revision changes, put the recovery action beside the name. Close an outdated drive picker without applying it.

Give each screen one obvious next action. On a phone, keep **Use file** beside the private code field. Show the fallback command only when someone needs it. Keep errors close to the fields. Announce a successful file selection without showing its contents.

Show up to three detected drives under the server name, with eligible choices first. Use **Choose drives** and a quieter **Decide later** when there are drives ready to select. Otherwise lead with **Open dashboard**. Show access or reader guidance inline. A refresh must preserve the server name draft, keyboard focus and the user's choices. Avoid permanently visible help text when an accessible disclosure works.

## Progressive disclosure

Keep **Choose folders** for scanning inside current shares. Under **Include more folders**, let owners prepare separate reader entries or explicitly open **Manage shared folders**. Show verified extra system folders as editable rows with Remove and Undo. Summarise removals and additions before copying. Keep full YAML behind a separate confirmation of the standard stack. Show the backup, update and undo steps beside the result.

Group the next scan’s scope, action and folder picker above the last report. During a scan, keep progress and Cancel above the previous report while access is valid. Label the report separately with its own time and scope. Explain incomplete coverage and limited detail beside the totals. Reserve the Change column for comparable scans. In an expanded folder, show unlisted bytes once, below the immediate children.

Keep the gauge, current problem and chart controls visible. Put sampling details in **How this drive is measured**. **Recent activity** starts closed with the latest recorded status and local date and time. Open it for the five newest events and expand **Earlier activity** for the rest. If there are no events, show a short message with no chevron.

Use a full-width native summary at least 44 px high. A right-facing chevron points down when open. Put it at the end of the row, except in folder trees where it sits beside the name. Reserve the same space for rows without children so the sizes line up. Use a second line for a location, host or current selection. Keep the focus outline visible and respect reduced motion and forced colours.

Restore open sections and keyboard focus on a routine refresh. Keep **Other storage** independent of the selected drive. When switching drives, close the previous drive's details. When a report changes, close its file list and branches without disturbing unrelated help.

Keep one primary scan action. Label its scope explicitly. After a selection, keep the broader action inside a disclosure that explains the effect of replacing the selection. In the phone picker, separate checking a folder from opening it. Indicate selections inside closed folders and preserve them when going back. Keep the count visible, restore focus to the opened row and clear private names when leaving. Use an entry count during longer scans. A percentage would require knowing the total in advance.

Keep **What’s using space?** between capacity and recent activity. Offer **Allow scans** only when permission is available. Keep the two scan choices together and the scope explanation under **What’s included?**. Show an actionable reason when access is blocked. Refer to the existing card action for reader or identity recovery. Keep permission changes separate from scanning. Preserve keyboard focus when switching from permission to scan controls.

When a monitored drive loses its reading, show one relevant action on its card. Use **Retry reader** when the reader is offline and **Refresh storage** for an unavailable list or mount. **Review drive** opens the matching row and focuses its summary. Keep **Monitor as new** inside the replacement disclosure. Escape returns to the card when it still exists. Keep low space and recovery dwell separate from identity review.

In the fresh local profile, keep the setup code masked and offer **Use file** alongside it. Show the 15-minute limit immediately. Put Portainer steps and the manual fallback inside the existing help disclosure. A failed or expired claim must never display a secret. Give an expired claim one clear action to check again after renewal. Explain the scope of any draft discarded during first-run setup.

Keep one arrival message beside **Manage drives** when there are new eligible locations. Put **Remind tomorrow** beside the affected entry. Keep the monitor action explicit. Show drill-down arrows only where a scan recorded children. Keep totals visible when a folder opens, preserve focus through refreshes and close old branches after a new scan.

## Inspect a reading

Place **Compare readings** below the existing chart. Jump to the earliest recorded low or high in this range. Use **Compare from here** to hold one point while inspecting another. Include direction, units and the reference time in text.

Keep history inside the existing Capacity card, with seven days selected on entry. Use a single row of four range buttons. Show the difference between the first and last saved readings for short ranges and the recorded low for longer views. Put the value and local timestamp below the plot so a finger cannot cover them. Offer adjacent readings on selection for crowded points. Keep the selected timestamp across dashboard updates, including keyboard focus. A single reading needs text only. Keep the current gauge separate.

## A drive returns

Keep the normal drive card unchanged. In **Manage drives** show **Did this drive move?** inside the missing drive only when a compatible location is available to check. Leave the choice blank. Keep the saved name and full selection readable on a phone. Require **Confirm and reconnect** and explain that a clone can look identical. In a changed location keep **Monitor as new** behind a separate question. Clear the selection after a stale revision. Never replay a lost response.

## Automatic discovery in setup

Keep NAS paths and system folder access in a single optional disclosure in the offline builder. Name the scan boundary on the primary action and in the result. Put **Choose folders** in **What’s using space?**. Keep the list empty until requested. Show a selection count and clear the list when storage changes.

The offline stack builder keeps network exposure and storage shares visible before copying. Keep the private code and YAML collapsed. Explain how to keep the code tab available until setup ends. On the authenticated server step, show a small preview and one **Choose drives** action. Keep the full list and detailed guidance in **Manage drives**. **Select all** includes only eligible choices. Keep **Needs access** separate and explain how to restore access. A missing reader gets guidance and retry, never a fictional empty drive.

Show **Allow folder scans** only when every selected drive supports it. Clear that choice on any selection change. The same permission belongs inside the expanded monitored drive. Keep large file names under a disclosure on the resulting report. Explain temporary access refreshes without asking the administrator to redeploy. Keep the first visit usable during a reader outage.

## First visit

When setup or sign-in has an uncertain result, clear credentials and offer **Retry dashboard** and **Sign out**. Focus the retry button. A retry only reads the current session. Use the server's reply to show setup, sign-in or the dashboard. Never repeat an account submission automatically.

Show an account form before any private dashboard data. Keep the keyboard skip link with its dashboard destination, hidden during setup and sign-in. Explain the one-time setup code and put retrieval instructions under a disclosure. Allow password-manager paste, ask for confirmation, and give specific validation feedback. Returning users see only a username and password. Never include a server name, drive details, active connection or password in the signed-out screen. The explicit local stateless mode skips sign-in.

### First-run guidance in 0.2 development

Keep setup to two steps. The first proves ownership and creates the administrator. The second shows the configured server name, monitored drives, current availability and an optional shortcut to Rules. Use the current configuration without inventing a hostname or implying that all host disks are visible. A changed name can be discarded. Keep sign-out available even when offline. Returning administrators go straight to their dashboard once guidance is complete.

Keep the primary action clear at phone width. Use short, keyboard-accessible disclosures for examples and explanations. Include a text label with a help symbol. Keep safety information, validation errors and connection state visible. Reveal the server pencil on pointer hover or keyboard focus and keep it visible on touch screens. The server name itself remains a button.

### Discovering storage in 0.2 development

Show a short summary during first use only when the operator enables discovery. Keep the existing drive rail and safety messages in place. Put other locations under a single disclosure in Overview. With no monitors, show the list directly and say monitoring is off. Keep the folder boundary explanation in keyboard-accessible help next to Refresh.

Use relative names with bidirectional isolation and the filesystem type. Do not infer a device model, capacity, health or permission from a mount. Show a failed or incomplete check and label earlier results. Preserve focus and disclosures across updates and clear all private information on sign-out.

Use one **Manage drives** dialog in setup and on Overview. Keep the same interaction on a phone. Use checkboxes with an optional Select all, one primary action and contextual help. Show editing controls inside a drive disclosure. Keep stopped, ignored and deployment-managed drives folded. Make identity warnings prominent and use a separate disclosure for replacement. Never retarget drafts after a refresh. On interruption, read back and ask for review before repeating a change.

Keep **Close** above the list and **Monitor selected** with its count below it. Only show the latter for a valid selection. Keep the list scrollable and let the whole dialog scroll on short screens. Place **Save name** beside the name when space permits. Keep **Confirm stop** inside its own section with the consequences. On reader failure, keep the explanation and retry outside the inactive list. When the inventory changes, require a fresh review and return focus to the matching identity row if it still exists.

### Low-space warnings

Place the unit beside its label and align each GB estimate with its percentage. Keep the three thresholds visible together. Summarise the check interval and recovery wait in **Timing**. Open the section and focus the first invalid field on save. Keep explanatory examples under **How do limits work?**. Suppress stale estimates and require a fresh review when the drive or rule revision changes.

Keep one labelled switch in Rules. A quiet drive shows available capacity, age and history with a neutral Monitoring label. Do not mark the drive healthy or count suppressed space pressure as an outage. Keep the reason for a blocked scan visible. Show the current limits and timing when enabled. When off, offer a small **Edit limits and timing** action and preserve any changed fields for review. In setup, use the existing optional disclosure and explain that each switch saves immediately. Changing warnings must leave an unsaved server name alone.

## The first screen

Lead with the drive requiring attention. Keep the current selection stable while the operator is working. The first question is “How much free space is left?” The next is “What needs attention?”

| Area | Desktop | Phone |
| --- | --- | --- |
| Header | DiskBeacon, Overview, Rules, Connections and the server label | Wrap navigation below the label. Hide a single-choice selector |
| Drives | Left rail with name, state, free space and a thin capacity bar | Native drive selector above the detail view |
| Selected drive | Large available figure, usage gauge, path, status, last check and next useful action | Stack the details. Keep free space and status visible without horizontal scrolling |
| Below | Local incidents, then optional folder growth and verified services for this drive | Stacked sections with expandable rows |
| Cost | Poll interval and actual scan state. Show resource measurements only when available | Compact text with a timestamp |

**Client edits in the local preview.** Show the existing address, username where applicable and drive mapping. A small **Keep** or **Replace** choice identifies the saved password or API key. Show a blank credential field only when needed. Changing the server or username clears any typed replacement, selects Replace and explains why. Keep the same test and save actions on mobile and desktop.

**Website topics in the local preview.** Give each destination a compact card with its name, host, delivery state and alert types. Expand longer drive lists in place. Keep the last test result separate from the current state. Use the same words for muted or disabled alerts when editing. Keep saved credentials on the server. Separate sending a test from changing delivery. Put removal inside the editor with confirmation. Show private fields only for a new or replacement destination. Explain when changing the server clears those fields.

**Connection forms in 0.2.** Keep the storage-only view quiet. Show just the chosen service. Present the ntfy topic first, with the server name and drive and event counts visible on collapsible options. Show a single next action after each test. Keep Change available, lock the tested fields, and use an inline error on failure. Show advanced client settings only when deployment mounts are eligible. Retain Edit and Disconnect during a slow check. Clear old notices when navigating.

**P1a** has a real overview, drive selection and honest empty, error and stale states. Omit unfinished nav, buttons, placeholder charts, sample events and resource numbers. Add Rules with editable rules. Add Connections only when there is a working adapter. A healthy install stays quiet.

Use a neutral off-white or dark slate background, a deep navy summary, mint/teal highlights, amber warnings and coral critical states. Use text and shape alongside colour. Use system fonts, tabular figures and short labels. Respect system colour scheme and reduced motion. Provide focus indication, clear errors, accessible labels and touch targets around 44 px. Keep decorative overlays out of pointer hit testing. Check 320, 390, 768 and 1440 px, keyboard only, long names and large numeric values.

## States and flows

**Download protection in the local preview.** Put the stop, uncertain commands and held downloads ahead of routine connections. Keep existing holds separate from new submissions. Present the current client mode as a disclosure and keep automatic recovery opt-in. Show ordinary progress under **Other downloads** on busy pages. During connection edits keep a live stop available without replacing the form. Preserve the controller’s order and the exact job identifiers when sorting the display.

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
