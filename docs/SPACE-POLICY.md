# Space policy · selective download protection

This is a design contract for P4 and P5. P4 produces decisions only. P5 introduces verified writes one client at a time. Never use a real server as a test environment.

## Gates established during review

See [the supported control profile](PROTECTION.md) for what has passed the isolated lab. Read-only projections cannot authorise an action. Automatic release applies to unsubmitted metadata held locally. The two tested APIs lack an actor-specific pause revision. Normal native holds need explicit manual restarts. The [private recovery option](PROTECTION.md#private-automatic-recovery) requires isolated headless clients under exclusive control. A confirmed pause alone never grants restart authority.

- Only one automation controller may be responsible for a shared capacity pool across hosts. A process-local lock cannot coordinate other machines. Unknown active writers invalidate affected projections. Waiting unknown jobs consume no budget.
- Different mounts may consume the same pool while requiring a full copy. Check incomplete, final, repair, extraction, temporary copies and imports independently. A positive client free-space result can refer to an ancestor or a default destination.
- A positive HTTP result or returned job ID is insufficient proof. Re-observe the exact job. Re-reading a paused state cannot prove that a later unobserved manual pause did not supersede the action. If ownership or seeding safety cannot be established, leave the capability disabled.
- Controlled intake requires an explicit association with an authorised submission workflow. A stopped job, tag or queue position alone cannot confer control. Client-native safeguards remain active.
- Account for sampling and action latency, current write rates and sudden external work. Reset dwell on bad data, suspension, configuration changes and restart. Disable all writes after state restoration pending explicit reconciliation.

## State and writer limits

A positive free-block count cannot prove that the writer has remaining user, group or project quota. The ARM64 guest in [H01](QUALIFICATION.md) reproduced EDQUOT while the same filesystem still showed free space. Unverifiable limits require monitor mode. Keep client safeguards active. A buffer cannot prove equivalent capacity. State storage failure is independent of working and final storage. No automation may continue through an unavailable action journal.

## Slow and interrupted storage

A capacity check started before the decision cannot satisfy its final storage refresh. Request a later sample from the existing per-target worker and require successful completion within the deadline. Reject a result that arrives too late even when the response and timer become ready together. Invalidate recovery on elapsed or wall clock gaps beyond two poll intervals and on backward clock jumps. Require a new recovery period after an overdue check. Do not retain route calculations across controller decisions. An unavailable or recovering shared working drive blocks both queues.

## Transfer and processing evidence

A verified SABnzbd queue can be empty during post-processing. Treat any positive `ppslots` count or processing history status as an active writer. Stop commands if the count is missing, negative or malformed. Complete a fresh stability window after processing. An initial qBittorrent integrity check is never evidence of a finished or resumable job. Only bounded observations may extend a new submission check. Never repeat the mutation. Check these rules against the [offline transfer scenarios](TESTING.md#phase-8-transfer-lab).

## Phase 6 recovery

Never treat an inert receipt as authority to submit a job. Atomically consume it with the pending intent. Require a deliberate file selection, exact fingerprint and verified connection to reactivate an interrupted wait. A live sampler must recheck the selected device before a command, including after a recent poll. Drop old hold permissions when the control session ends or the job disappears. A shared, stale or unknown mapping cannot use the [independent drive exception](PROTECTION.md#when-two-clients-are-on-separate-disks).

## The 100 GB example

A filesystem reports 100 GB available. A 20 GB safety reserve leaves 80 GB. A 150 GB job waits. A 30 GB job fits, then a 15 GB job fits. A subsequent 40 GB arrival waits because only 35 GB of budget remains. A smaller 5 GB arrival may still fit. The drive can be above its critical limit and still lack room for an individual job.

If free space falls to 14 GB, the critical rule takes priority. Watch for further arrivals. When the disk recovers, wait for the full dwell period, then re-plan with **current** sizes. Never resume the whole queue. Even after recovery, the 150 GB job needs at least 170 GB free with this reserve and no other commitments or overhead.

## Compute one plan

1. Take a timestamped snapshot of each verified volume and client. Group bind aliases by backing capacity pool. Account for quotas and shared pools conservatively. Uncertain pool identity, unverified paths, unsupported semantics or missing estimates cannot justify new admissions. Do not mix stale client data with a fresh disk reading.
2. Build the baseline per volume from current available bytes, the configured reserve, a buffer for outside writers and all **additional** demand already committed. Use checked integers, never rounded display sizes. Treat GB as 1,000,000,000 bytes. Label GiB explicitly if offered. Use the critical threshold as the default reserve. Never allow the effective reserve to fall below the critical threshold.
3. For each job estimate the peak *additional* bytes required on each volume. Account for already-written data, proven physical preallocation, partial files, selected torrent files, SABnzbd repair and temporary unpack output, moves across devices and imports. Count concurrent copies until they can be released. A same-filesystem rename may cost little. Do not assume a rename, hard link, shared extent, sparse allocation or compression ratio without reliable evidence. If a credible upper bound is unavailable, explain the uncertainty and leave the job in review.
4. Subtract commitments once. Do not subtract an active job's remaining demand as a commitment and then charge it again as a candidate. Include unmanaged active writers when they can be quantified. If they cannot be bounded, degrade the guarantee. Never treat a pause request as freed capacity until the client confirms it. Pausing does not reclaim bytes already on disk.
5. Under a single decision lock, consider eligible jobs in deterministic order. Respect client scheduling, user priority, existing progress and queue order. Skip an oversized job and continue checking the rest. Reserve the complete demand vector across all required pools atomically or reserve nothing. No double booking between clients. Periodically re-evaluate long-held jobs and display why they still wait. Age cannot override safety. Track every short pool and count only confirmed subsequent admissions sharing at least one of them. Count each admission once. After three, reserve priority for up to two minutes only on pools that remain short. Skip that preference entirely if any part exceeds its pool’s ceiling.
6. If commitments no longer fit, first prevent additional starts under control, then consider holding the minimum affected eligible work according to the policy. At or below critical, hold all eligible active download writers that depend on the affected volume. Do not stop a seeder or interrupt a client stage that cannot safely be paused. Show residual risk if intervention is incomplete.
7. Refresh state before issuing an action and reconcile afterwards. Serialize competing plans. Replace stale plans and discard obsolete reservations. Recompute from observations after restart. Event bursts should coalesce. Keep polling while held, including jobs arriving five minutes later.

The [current private profile](PROTECTION.md#working-on-an-ssd-and-finishing-on-another-drive) requires two explicit non-overlapping roots for split storage and merges device aliases. Use the maximum recovery delay and fresh observations on every required pool. Only confirmed later submissions on a constrained pool count toward bounded queue preference. Never use estimates to interrupt active post-processing. Never adopt an existing native pause. For private recovery, reserve the entire route before considering later jobs.

Per-volume budget for a new job

```text
available_for_new_work = max(0, free - reserve - outside_buffer - committed_extra)
admit only if every required volume is verified, permitted and can cover its extra demand
```

An exact budget fit is permitted for the predictive calculation. The instantaneous critical rule applies independently at the next observed boundary. Build a realistic positive outside buffer for production. The sample vectors set this to zero except where named.

## Who may act?

| Situation | Required result |
| --- | --- |
| No connection, disabled or monitor only | No commands. Continue local monitoring |
| Dry run | Show “Would hold” or “Would resume”. No calls that change client state |
| Pause only | Hold eligible jobs. Leave recovery to the operator |
| Auto queue | Pause eligible jobs and automatically submit new staged files. Confirm native restarts |
| Auto pause & resume | Require private control. Only resume a verified, still-owned hold after fresh checks |
| Manually stopped, scheduled, excluded, force-started, seeding or unmanaged job | Leave it alone. Account for relevant demand or flag the uncertainty |
| Missing mount with strong prior mapping | Block starts. An opted-in protective hold of a positively identified running download may be allowed. Never act on guessed mappings |
| Unknown client capability, stale observation, failed state store or lost ownership | Suspend uncertain commands and alert. Never infer that a job should resume |
| Global pause, client offline or credentials revoked | No override. Reconcile completely before reconsidering actions |
| Disabled or removed integration | Cancel queued actions. Explain any existing holds and allow manual recovery. Never bulk-resume on disconnect |

A job initially paused by the user or a different service is never automatically adopted. Client-side start-paused admission requires a separate explicit opt-in mechanism that establishes which jobs belong to DiskBeacon. A paused flag alone is insufficient.

## Persist intent and prove ownership

Revalidate the target and all observed peers sharing either pool after recording intent. Cancel before dispatch if credentials differ, a required peer is unavailable or the route has changed. A failed cancellation write leaves uncertain state and disables control. There is no atomic transaction with a client. Never retry a command merely because no reply arrived.

For every command persist server, client identity and generation, stable job ID and fingerprint, observed prior state, affected pools, reason, rule revision, timestamp and an idempotency key before issuing it. Confirm the transition with the client. Only record a confirmed owned hold if proof is adequate. Timeout, crash between request and confirmation, duplicate delivery or ambiguous user activity requires reconciliation, never a blind retry.

Before a resume verify the same client and job, current owned hold, unchanged identity, no user override, supported client state and queue schedule, successful fresh samples on every volume and a new successful plan. A manual intervention, re-added job or changed mapping invalidates ownership. If the client cannot distinguish a later manual pause reliably, disable automatic resume for that case and explain the limitation. Support an explicit “Keep paused” override. Do not claim exactly-once control across an external client API.

Low-space holds require all affected volumes at or above recovery continuously for the configured dwell. A bad sample, stale interval or restart resets the timer. A predictive size hold above the critical floor needs stable fit for its own dwell, without requiring an unrelated warning to fire. Manual, disabled or unowned jobs never auto-resume. Use a monotonic clock for live dwell and UTC for audit events.

## Capability checks before enabling writes

- qBittorrent · Detect the Web API version and supported per-torrent state transitions. Test paused/stopped semantics for each supported version, hash targeting, seeding, partial selection, path mapping and force-start handling. Never target “all”.
- SABnzbd · Prove single-job pause and resume by job identity, global pause handling, staging and destination accounting, repair and unpack behaviour. Do not assume a paused download stops extraction already running. A global pause is not a substitute for individual control.
- Begin with fixtures, then disposable pinned client versions and synthetic local files or isolated test servers. Verify actual transitions, client restart and removal. Maintain a version/capability table with observed limits. Unsupported versions stay monitor-only.
- Polling is best effort. A client can start a job before DiskBeacon observes it. Show this gap. Consider client-native limits or an explicitly supported held intake for stricter guarantees.

Reference starting points · [qBittorrent Web API](https://github.com/qbittorrent/qBittorrent/wiki/WebUI-API-%28qBittorrent-5.0%29) · [SABnzbd API](https://sabnzbd.org/wiki/advanced/api) · [ntfy publishing](https://docs.ntfy.sh/publish/). Recheck the version actually under test.
