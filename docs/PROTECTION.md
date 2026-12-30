# Download protection · control contract

The dashboard starts with storage alone. Saving a connection grants observation only. The operator must explicitly map a dedicated download tree, authorise a buffer and enable a mode per client. Changing settings, disconnecting, losing state or restarting cannot silently grant authority.

A confirmed move in **Manage drives** restores storage monitoring only. The reader's filesystem evidence cannot prove where a downloader writes. A moved or replaced deployment drive requires a separate check of its marker, writer paths and shared pools. Never move a client mapping, command or recovery permission with a website monitor.

**Website connections in 0.2** · [Add clients in the browser](GUIDE.md#website-setup-in-02). A successful test reads a queue. The selected drive and client path describe a mapping and cannot grant write authority. Only marked, explicitly mounted deployment volumes qualify. Missing peers, disconnected observations and incomplete mappings block admission. Changes to the deployment path, marker or mount requirement suspend the web approval for review. Review holds, disable protection and resolve pending work before changing a website client. No independent-pool exception or private recovery flag is available in this editor.

**Client edits since 0.2.1** · Keeping a credential allows a queue test for the same verified endpoint and account. A test never changes the active configuration or sends a queue command. Save and disconnect are refused while the controller is busy, a mode is enabled, work is staged or held, or a command awaits review. After a restart, review remains available even when no active mapping survives. Check the real client before acknowledging any uncertain command. Review never replays it.

**Server-managed connections in 0.2** · If a second client fails validation, the active client keeps its settings, holds and staged work. A pending command can still be interrupted and the stability wait restarts. Saving a download connection or disconnecting a configured client disarms protection across both clients and discards private waiting copies. Check existing jobs in the client before opting in again.

The dashboard marks uncertain estimates for review across all pools linked by active writers. A writer with no known destination makes every pool uncertain. An unknown waiting job cannot spend space. These estimates never authorise a client command.

## 0.3 · Reading queue decisions

In **Connections**, expand a client’s current mode to review its options. When protection is active, the stop and any uncertain command appear above the saved connections. The job list shows up to 100 decisions per page. Automatic holds come first so their **Keep paused** control is easy to find. **Other downloads** groups routine decisions. Presentation order has no effect on scheduling or shared capacity.

If connection checks are incomplete, new submissions and manual restarts wait. Check the client directly after a lost reply. DiskBeacon refreshes the dashboard without repeating the command. An uncertain command requires review of the specific journal entry. **Disable all** remains available while editing a connection. It cannot recall a request that already reached a client.

## Boundaries

1. **One controller per pool.** Explicitly verify the final root and any separate temporary root on marked mounts. Clients may see different absolute paths. Only same-device aliases can be merged automatically. A hidden pool spanning devices, unbounded outside writers or non-equivalent quotas requires monitor mode. Use client-native limits too.
2. **Control what can be proved.** qBittorrent 5.0.4 Web API 2.11.2 and SABnzbd 4.5.3 accept a second stop or pause on the same job. The resulting stopped state has no actor or revision. A pause that predates DiskBeacon’s control is never eligible for automatic recovery. Automatic admission instead accepts private copies of trusted new descriptors. They remain outside the clients until they fit. Other submitted jobs can be held after observation. Standard connections require individual confirmation. See [private automatic recovery](#private-automatic-recovery) for dedicated clients.
3. **Consent and cancellation.** Arm per client, offer a master stop and exclude individual jobs. Serialize decisions and mode changes. Recheck storage and the exact client queues before dispatch. A request already delivered to a client cannot be recalled. Record intent before the request, verify the specific job afterwards and latch uncertainty on errors. Never retry a mutation automatically.
4. **Recovery.** Require sustained healthy capacity and an unchanged fit. Charge ongoing work first. A blocked candidate leaves room for smaller candidates. Preserve the journal across restarts but never reconstruct live control authority from a database backup. Require explicit reconciliation for unfinished commands. No global command, deletion, force-start or seeder control.

### When a queue reading is incomplete

If a client omits a job identity, DiskBeacon suspends new starts and restarts on the affected storage, including jobs from the other client. This applies even to a paused row. Capacity must stay safe through a fresh recovery window after complete readings return. A known active writer can still be paused when the protection rules allow it.

For qBittorrent, remaining bytes smaller than the selected size minus completed bytes mean the demand is unknown. For SABnzbd, a missing, null or duplicate default directory setting cannot prove the output path. Check the default `*` category and use one explicit empty directory setting for the configured root. Keep an unsupported layout in monitor mode.

## Try it safely

**Experimental controls.** Use disposable clients first. The pinned versions below document compatibility checks. Review their security and your deployment before connecting a service. Do not downgrade a production server to use these controls.

| Client | Verified in isolation | Leave in monitor mode when… |
| --- | --- | --- |
| qBittorrent 5.0.4 · Web API 2.11.2 or 5.1.4 · Web API 2.11.4 | Add a v1 torrent, read back its hash, stop and start one torrent, keep a separate seed running | Unmapped temporary storage, automatic torrent management for the job, scheduling, uncertain metadata, unsupported version or unresolved mapping |
| SABnzbd 4.5.3 or 4.5.5 | Add an NZB, verify its NZO ID, pause and restart that one job | Relative or unmapped roots, direct unpack, schedules, scripts, unknown destinations, priority overrides, unsupported version or unresolved mapping |

1. Keep the existing storage mount read-only. Use [the configuration-file setup](GUIDE.md#docker-with-a-configuration-file). The [example profile](../protection.example.json) is a starting point for the two clients. Remove the unused provider for one client. Use a separate marked volume for an independent drive. Keep the original volume ID on an existing installation.
2. **Verify the mapping yourself.** If the host’s `/srv/beacon-mounts/data` is `/storage/data` to DiskBeacon and `/downloads` inside both clients, use `/storage/data` for `Path` and `/downloads` for each `Prefix`. Check the same unique, operator-managed regular marker file already exists at that root. Set `Marker` to its filename and `RequireMount` to true. A marker’s presence and device number are evidence only. They cannot detect every host unmount, pool, symlink, nested mount, quota or different writer permission. Never use `/` as the mapped prefix.
3. For the single-root example, disable qBittorrent’s separate incomplete directory. For separate paths use [the two-drive setup](#working-on-an-ssd-and-finishing-on-another-drive). The controlled submission requests manual location management under `Prefix`. For SABnzbd use absolute incomplete and complete directories under `Prefix`, for example `/downloads/incomplete` and `/downloads/complete`. Use the default category `*` with no directory override, script, schedule or direct unpack. Controlled NZBs request processing mode 0, with no repair or extraction. Actual post-processing and unbounded active writers prevent new admissions. Never treat a download hold as an interruption of ongoing post-processing.
4. Set a positive `BufferGB` **on every connected download provider** and a drive check interval of 5–30 seconds. Use a buffer large enough for competing writes, write rate, polling and API latency. The example uses 8 decimal GB. Leaving the field out keeps legacy monitoring. If a connected peer lacks a verified mapping, protection suspends commands. Use HTTPS on a trusted network. Mount the actual password and API key separately as read-only files in the DiskBeacon service. Keep them out of source, logs and URLs.
5. Under **Connections → Add connection**, test and save each client. Changing any provider field or secret requires testing and saving again. Check the dashboard and select **Dry run** on each client first. Use **Pause only** to opt into individual holds or **Auto queue** to enable the same holds plus new submissions. The application cannot enforce exclusivity across hosts.
6. In **Auto queue**, use **Queue .torrent when safe** or **Queue .nzb when safe**. Only use trusted descriptors for material you are authorised to download. A descriptor can cause the receiving client to contact third parties. Keep the original. The private queue holds up to 32 files, 1 MiB per file and 8 MiB total in memory. It accepts a conservative subset of v1 torrents and plain NZB XML. No magnets, URLs or compressed NZBs. You can cancel a waiting submission before it is sent.
7. For existing jobs use **Exclude** or **Keep paused** to give up control of that job. **Resume now** requires a confirmed hold in the current session, your explicit click, steady recovery and a fresh fit. Check for manual overrides first. Resuming in the native client instead relinquishes control once detected. An exclusion is stored against the observed job incarnation. It is not a permanent ban on a title.
8. **Disable all** stops future commands. It leaves client jobs as they are and discards private waiting copies. Switching modes discards pending copies for that client. Saving or disconnecting a download client, an ambiguous command or restarting DiskBeacon disarms both clients. Recheck the clients before rearming or resubmitting. A restart drops the files and live hold permissions. Inert receipts remain for items still waiting. The private state retains up to 100 audit records and 4,096 exclusions. The browser does not need to stay open.

### Private automatic recovery

**Most installations should use Auto queue.** Use **Auto pause & resume** only with dedicated headless clients whose only control path is DiskBeacon. This experimental option is off by default. It introduces no new listener or client proxy. There is no automatic conversion of earlier pauses on upgrade.

| Choice | Can pause eligible active downloads | Can start files queued here | Can restart an existing download |
| --- | --- | --- | --- |
| Monitor only | No | No | No |
| Dry run | Preview only | No | No |
| Pause only | Yes | No | Only after an individual confirmation |
| Auto queue | Yes | Yes, after a stable fit | Only after an individual confirmation |
| Auto pause & resume | Yes | Yes, after a stable fit | Automatically for a new, continuously verified DiskBeacon hold in this session |

#### Before you enable it

1. Dedicate a **private Linux network namespace** to DiskBeacon and the controlled client or clients. Use qBittorrent **nox** and/or headless SABnzbd. Bind each native API to **127.0.0.1 only** on a different port, with authentication enabled even on loopback. Keep the port private. Do not use host networking, wildcard binds, a reverse proxy, forwarded client ports, native GUI controls, schedules, scripts, other API users or additional containers capable of changing the queue. An ordinary Docker bridge connecting separate containers does not make their loopback addresses the same. In Compose, a dedicated client can share the DiskBeacon network namespace with `network_mode: "service:diskbeacon"`. Review its other network needs first. Do not change networking on an existing installation without a backup and a migration plan.
2. Keep the marked mounts, explicit path mappings, verification and drive buffers described above. In the corresponding **provider** object, set `"PrivateRecovery": true` and a literal loopback URL such as `"URL": "http://127.0.0.1:9191"` for qBittorrent or `"URL": "http://127.0.0.1:9292"` for SABnzbd. Use a port from 1024 through 65535. Keep the secret in its own protected file. Each connection is independent. A change to this configuration requires testing and saving that client again.
3. Restart, test, save and try **Dry run**. Then select **Auto pause & resume** for each eligible client you intend to arm. The confirmation grants permission for new holds only. All other clients stay in their selected modes. A failed isolation check leaves this mode unavailable. Never relax host security or give the container additional privileges to make it work.
4. Use **Keep paused** on a held job to prevent a restart, or **Exclude** on an active job. Use **Disable all** before accessing either native UI or handing the queue to another tool. Verify any in-flight action first. While private recovery is armed, a failed exclusion write disables protection and requires manual review. Check that the job is still paused before you rearm. To leave this setup, switch modes, remove the opt-in from the configuration and test and save again.

#### What can restart

An example with 50 GB of usable space and two 35 GB holds allows just one to recover. DiskBeacon reserves all affected pools, verifies the chosen job and both queues again, issues one targeted command, then reads the result. A job that cannot fit leaves room for smaller jobs. Normal recovery thresholds, dwell times, client schedules, seeding protection, unknown stages and processing barriers still apply.

DiskBeacon must have observed the exact active download, recorded its own pause and verified the stopped job. The permission is held only in memory. It is bound to the private API listener, job identity and paused snapshot, drive identities, route, credentials and rules. A lost response stops control for review. A restart, disarm, clock reversal, long control gap, missing identity, unverified reading or changed job can revoke permission. The service never adopts an existing pause or reconstructs permission from the journal.

**Why isolation matters.** Both clients can acknowledge a second pause without changing visible job state. Their APIs offer no atomic “resume only if I still own this pause” command. A private endpoint is an operator requirement. DiskBeacon cannot establish that every control channel has been isolated. If anyone can pause from another UI, a script or an external service, leave private recovery off.

As an additional safeguard, DiskBeacon checks the Linux loopback listener and open connections and compares TCP passive opens in the network namespace with its own API and dashboard connections. Another connection can revoke permission even after it closes. These counters do not identify the actor. Unrelated incoming TCP traffic, including peers, can also cause a safe fallback to manual recovery. A quiet dedicated namespace works best. A simultaneous command outside the supported setup can still race a final check. No polling scheme eliminates that race. No command already delivered can be recalled.

### When the exclusion list is full

The list holds **4,096 job identities** across both clients. DiskBeacon keeps these decisions across restarts. Age alone never removes them. At capacity, **Exclude** and **Keep paused** disappear and existing pauses stay in place. A manually restarted job that cannot be recorded as an exclusion turns protection off before another command. Review the client before rearming.

1. Check your saved queues. Make sure both clients are connected with their original settings if you use both. Keep the original descriptor files for waiting items.
2. Under **Connections**, choose **Disable all** if needed. This drops active control permissions and leaves receipts for waiting files. Check any uncertain action first.
3. Choose **Clear unmatched exclusions** only if you accept that a disconnected client, a changed job identity or changed connection settings can leave an exclusion unmatched. A job whose exclusion is cleared may come under control the next time you enable protection.

This action updates DiskBeacon's private records only. It reads each saved download queue twice and keeps exact matches seen in either reading, including paused and seeding jobs. It makes no client changes. If a saved queue is unavailable, processing is in progress, approval changes or a reading lacks job identity fields, the list stays intact. If a saved client is configured for monitoring only without a storage buffer, its queue cannot be validated for cleanup. If every entry still matches, leave protection off for any work you cannot safely manage. Check again after those jobs have left the queues.

### Working on an SSD and finishing on another drive

Start with the [split configuration](../protection.split.example.json). Remove either provider to run the other alone. Each volume needs a marker and fresh readings. In Docker, make both drives visible as verified children under the dedicated read-only parent described below. Keep the state directory on a separate writable path.

| Setting | What to put there |
| --- | --- |
| `Volume` and `Prefix` | Final monitored ID and final path as seen by this client, e.g. `data` and `/downloads` |
| `TempVolume` and `TempPrefix` | Working monitored ID and temporary path as seen by this client, e.g. `work` and `/stage`. Supply both fields or omit both |
| `BufferGB` | Additional margin for other writers on **each** affected pool. Shared aliases use the largest margin once |

Use separate, non-overlapping client roots. Set qBittorrent’s incomplete path to the exact `TempPrefix`. Individual download and save paths must stay under their mapped roots. Use manual torrent management. For SABnzbd use absolute paths such as `/stage/incomplete` and `/downloads/complete`. The app reads these settings. It never rewrites the global client preferences.

**Example** · A partial torrent has 1 GB left and 12 GB in total. Budget 1 GB for the SSD and 12 GB for a potential final copy. If the paths are on one filesystem, budget all 13 GB against its single free reading. Preallocation and a possible cheap rename earn no credit. For a new 75 GB torrent with separate paths, each needs 75 GB. A shortfall on either side keeps the entire request waiting.

**Existing SABnzbd jobs** · With no allowances configured, jobs requesting repair or unpacking have unknown demand. Only supply conservative limits for trusted workloads you understand. For example, adding `"RepairGB": 4` and `"UnpackGB": 20` inside the SABnzbd provider reserves an additional 4 GB of working space per repair and 20 GB of destination space per unpack. The base estimate still includes the remaining download and a complete output copy. A repair-only job uses just the repair allowance. Unpacking requires both. An allowance is a planning assumption, never a limit enforced by SABnzbd. An archive can exceed it. Keep native limits, local monitoring and enough margin for temporary files.

Modes 0, 1 and 2 mean no processing, repair, and repair plus extraction. Mode 3, scripts, direct unpack, non-default routing and unsupported stages remain unbounded or blocked. New NZBs supplied through DiskBeacon always request mode 0. Active post-processing suspends new starts. A download pause cannot stop an ongoing extraction.

**Why does an empty queue still say “processing files”?** SABnzbd can move a download into a separate processing queue before it finishes writing. DiskBeacon checks the active processing count as well as history statuses. Either signal blocks new starts and restarts on both clients. A missing or invalid count blocks commands. Wait for processing to finish, check the actual free space and allow a fresh recovery interval. DiskBeacon never invokes an extractor or repairs files itself.

**Which file goes first?** DiskBeacon considers active writers first, then eligible private recoveries, then private submissions in arrival order across both clients. A blocked file spends nothing. After three confirmed later starts on any of its constrained drives, a file that could otherwise fit gets up to two minutes for competing commitments to drain. One admission counts once even when both temporary and final space are short. A drive with enough capacity stays open to other work. This never pauses another download for fairness. An oversized file that exceeds the drive’s entire current budget cannot block smaller files. Independent drives continue. The window expires even if the older file still cannot fit. Restarting or disarming clears that preference.

Every required pool must pass its recovery threshold and supply a new observation. The longest configured wait applies. Changing either device restarts the wait. The service rechecks both queues and refreshes each affected drive before any command. The device identities and readings are checked again after recording the intent.

### If the app or a client restarts

**Keep the originals.** DiskBeacon saves a private receipt for each waiting item, including its content fingerprint, connection fingerprint, estimated bytes and time. The 32-item limit includes receipts. No title, path, tracker credentials or file contents go into this record. After a restart or disarm, **Needs file** means nothing can start from that receipt.

1. Inspect both native queues and any unconfirmed commands. A client can take time to restore a queue and recheck files. Never add a second copy to resolve a timeout.
2. Open **Connections**, verify the intended client, then choose **Auto queue** deliberately. A changed credential or endpoint requires a new test and save. Select **Reattach original** on the matching receipt. DiskBeacon checks the exact file bytes and current connection, then starts a new waiting period. A renamed NZB can change the name supplied to the client. Keep its original filename.
3. **Forget receipt** removes only the local reminder. Use it after checking the actual client if the original is gone, the connection changed or the job was handled elsewhere. **Cancel submission** also removes the matching receipt. Changing modes and disabling protection leave reminders, never automatic permissions.

A submission consumes its receipt in the same SQLite transaction as its pending action. If a response is lost, the action needs review. Other receipts remain available. A confirmed pause remains in the native client. After a restart, a missing job, loss of eligibility or a control session ending, check that client directly. DiskBeacon never infers who last paused a job.

### Protecting a Docker mount

**The one-drive quick start is for monitoring.** A direct bind can still return plausible free space after the source drive disappears. The packaged image blocks commands on such a reading. Leave the container detection setting unchanged.

For an isolated Linux test, use a dedicated parent directory containing only the intended test mount. For example, the host mounts a real test filesystem at `/srv/beacon-mounts/data` under an existing shared parent. The client sees that filesystem as `/downloads`. The private marker file must be at the root of the child. In the configuration-file setup, replace the storage bind with this entry under `services.diskbeacon.volumes`. Keep `Path` as `/storage/data` and keep the configuration, credential and state mounts.

```yaml
      - type: bind
        source: /srv/beacon-mounts
        target: /storage
        read_only: true
        bind:
          create_host_path: false
          propagation: rslave
```

Verify the parent is dedicated, host propagation is supported and the child stays read-only, including after mount changes. Never expose a broad parent, grant privileges or weaken host policy to make the check pass. Use monitor mode if these requirements cannot be met. The process checks Linux mount IDs and the parent’s propagation relationship, the marker, the observed device and fresh readings before acting. A direct bind, a fallback directory and a replacement drive must fail this check. A custom build running in a container must also set `DISKBEACON_CONTAINER=1`. Filesystem identifiers are evidence, not proof of the physical disk or the writer’s quota. New samples narrow the race window but cannot make the filesystem and a remote API atomic.

### When two clients are on separate disks

The default is conservative. If a saved peer is unavailable, commands stop on a shared or uncertain pool. To allow continued protection on independent drives, set `"Independent": true` in **both** provider objects and test and save each again. Use only for dedicated, non-overlapping storage with no shared quota, staging, imports or hidden writers. Both mappings must have been observed successfully. Every temporary and final device must stay fresh and separate from the other client’s devices. One missing client then suspends its own queue. A new session starts without that evidence. Never set this option for two directories sharing a disk. Unknown active destinations or post-processing block new admissions across queues.

### Read-only credentials in Docker Compose

For the example profile add these entries under `services.diskbeacon.volumes` alongside the existing mounts. Keep only the entries for your test clients. Each host file contains one credential, readable only by the intended account. Use a private `credentials` directory outside the monitored drive. Recreate the container after rotating mounted files and retest the connection. Set the addresses and qBittorrent username in the JSON before testing.

```yaml
      - type: bind
        source: ./credentials/qb-password
        target: /run/secrets/qb
        read_only: true
        bind:
          create_host_path: false
      - type: bind
        source: ./credentials/sab-api-key
        target: /run/secrets/sab
        read_only: true
        bind:
          create_host_path: false
```

Use `docker compose -f compose.config.yaml config -q` for the dedicated file, or `docker compose config -q` for the converted quick start. Compose validation cannot verify the storage identity or file permissions.

## What happens at a low-space check?

**Changing a client password or API key?** Disable protection before rotating it. DiskBeacon rechecks credentials for every observed writer sharing a temporary or final drive immediately before a command. If one disappears or changes, the command is cancelled. Retest the affected connection and check both queues. A command already sent can still take effect. A lost reply requires review even after restarting DiskBeacon.

DiskBeacon queries active protection clients roughly five seconds after each cycle and still uses the drive’s own sampling interval. An API failure delays that client’s next automatic probe by one minute. Before any proposed command the running service asks the drive sampler for a new reading and checks both queues again. A check already in progress cannot satisfy that request. Each affected alias must finish a check begun after the request. A stalled worker cannot create extra polling workers. If the check times out, the command waits for new evidence. One controller checks all saved download peers and groups same-device aliases. The smallest free reading, largest critical reserve and largest outside buffer apply on a shared pool. The queue first charges excluded and unmanaged active commitments. Then it considers eligible jobs in observed priority order, with deterministic ties. A dry-run peer continues to consume space. A proposed hold cannot free budget for a new submission in that cycle.

Example with 100 GB available, a 12 GB reserve and 8 GB of extra buffer gives 80 GB for work. A 150 GB request waits. An active 30 GB torrent and an estimated 15 GB NZB leave 35 GB. A further 40 GB waits while 5 GB can still fit. The controller checks again before issuing **one** command, then verifies it before considering further work. Each observation can change the next decision.

Single-root torrent demand uses selected bytes left. A separate temporary path adds a full final copy. Preallocated space receives no speculative credit. For a simple NZB the queue estimate rounds the remaining MiB upward, then adds a full output copy. Staged NZBs initially reserve twice the declared segment sizes. Metadata and actual peak usage can differ. The app defers unbounded stages. Critical space or inode pressure takes precedence over predictive limits. Forced jobs, seeders, externally paused jobs, unverified paths and unsafe stages are outside automatic control. Rapidly finishing torrents may be left running to avoid racing a seeding transition.

New submissions require a fresh healthy sample at or above recovery, the configured stable fit period and a subsequent reading. After an incident the drive itself must also finish its recovery delay. A gap or bad reading resets the fit check. Polling, shared devices and a client’s non-atomic APIs leave a race window. A job added directly to a client may begin writing before observation. Keep native limits, preserve free space and monitor unavailable or stale states.

## When a partial file already exists

qBittorrent verifies local pieces before requesting replacements. DiskBeacon gives a newly submitted torrent additional read-only checks when its exact hash reports `checkingDL` or `checkingResumeData`. It makes up to 12 observations spaced at least 450 milliseconds apart, inside the existing command deadline. A different hash, a seeding torrent or an existing job transition cannot extend confirmation. Long checks can still require manual review. Check the native client before considering resubmission.

The [offline transfer lab](TESTING.md#phase-8-transfer-lab) checks damaged and clean payloads, real repair, extraction, pressure and both supported drive layouts. Client-native recovery and deletion preferences remain yours. Keep copies of your originals.

## If anything looks wrong

- **No controls** · Verify the connection was saved after configuring the buffer and marker. A clean install has no queue controls. Use the [setup guide](GUIDE.md#optional-connections) to review file permissions and endpoint approval.
- **Unverified or incomplete evidence** · Check both client versions and settings, paths, queue completeness and drive readings. A shared budget stops when a connected peer cannot be verified. See the separate-drive exception above. No operation overrides a global pause.
- **Uncertain command** · Stop and check the actual client, timestamps and affected job in the action history. A timeout may mean the client already applied the command. Do not resubmit blindly. Acknowledge only after reconciling. This clears the lock and leaves all automation off. A failed state write also requires fixing local storage and restarting.
- **Rollback** · Disable protection, review any outstanding holds and stop the app. Restore the earlier binary, matching pre-change configuration and private state backup together. Earlier builds reject the new provider field. No schema change is required for protection. Restoring settings never arms queue writes.

See [test evidence](EVIDENCE.md) and [the safety policy](SPACE-POLICY.md) for what was verified and what remains open.
