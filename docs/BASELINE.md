# What must keep working

**0.2.1 phase 8 · Local rehearsal.** Repeat [S76 and D44](TESTING.md#021-phase-8) and the earlier matrix. Compare the working tree with the last shipped version and the reviewed main revision. Verify hashes across the extracted archive, application binaries and local runtime images. Exercise installation, populated upgrades, rollback, protection and recovery. Separate emulation, offline registry fixtures and automated reviews from live or physical evidence.

**0.2.1 phase 7 · First visit.** Repeat [U55 and D43](TESTING.md#021-phase-7), all previous checks and each Portainer route. Rehearse a trusted Linux install with the unmodified stack. Inspect setup and drive selection on a narrow phone layout. Compare the rendered stack and both manual installers to the tested files. Confirm a fresh start never takes over an existing volume and no secret appears in setup examples.

**0.2.1 phase 6 · Website clients.** Repeat the [client edit checks](TESTING.md#021-phase-6) and the earlier matrix. Start with both encrypted connections saved. Verify keep, replacement, cancellation, stale sessions and unavailable peers. Confirm no download commands during editing, rejected writes leave live decisions intact and unresolved work remains reviewable after restart.

**0.2.1 phase 5 · Website topics.** Repeat the [topic checks](TESTING.md#021-phase-5) and the earlier matrix. Start with a single saved encrypted topic and no phone traffic. Keep filters and server-managed installations intact. Exercise separate, shared and overlapping subscriptions, restart, stale edits, disabled topics, failed saves and cancellation. Check labels and message privacy on a phone layout.

**0.2.1 phase 4 · Folder explorer.** Repeat the [explorer checks](TESTING.md#021-phase-4) and the entire earlier matrix. Cover a saved selection before and after restart, revoked access, an empty or replaced folder, stale evidence, progress and matching file changes. Confirm the same development stack works in Portainer. Compare the earlier manual scan summary and stopped backup independently of the ephemeral host scan.

**0.2.1 phase 3 · Scan access.** Repeat the [scope and website checks](TESTING.md#021-phase-3). Confirm unchanged YAML, no automatic scans, a safe limited view, conflicts on both sides, a missing share, cooldown, denied reads, interrupted scans and a populated prior scan after restart. Run the entire previous matrix.

**0.2.1 phase 2 · Reader continuity.** Repeat the [reader checks](TESTING.md#021-phase-2). Compare the same monitor ID, historical point, rule values, alert choices and scan access before and after the reader, web service and daemon restart. Test a legacy selection without generation evidence. With an unchanged binding, change only the device generation and verify both review actions. Repeat after stopping monitoring. Check history isolation on restart, a failed save, a missing counter and its return. Check rejection of a clone, a late reply, a lost permission and an interrupted save. Keep the previous S67 fixture and the updated scan capability expectation.

**0.2.1 phase 1 · Fresh stack.** Repeat the [private setup checks](TESTING.md#021-phase-1) and the existing profile tests. Confirm that older file and verifier installs still work and the public YAML has not changed. Keep the state backup separate from the disposable setup volume. Confirm restoration without that volume. Test the literal local YAML in standalone Portainer with administrator access only. Record file and console paths separately. Verify that an occupied port or a missing bind cannot silently alter a running install.

**0.2.1 phase 0 · Preservation.** Compare against 0.2.0 as well as the original 0.1.0 upgrade fixtures. Keep separate stopped copies of populated state, including private keys, outside source and packages. Verify [S67, S68, F15, N17, U44 and U45](TESTING.md#021-phase-0). A recreated bind can change while the underlying filesystem stays the same. Keep a changed proof, an unsafe nested mount and an unreadable directory as independent negative controls. Use the same synthetic drive, alert choices and customer-visible recovery state when comparing results.

**Phase 10 · Capacity history.** Preserve [R11–R15 and U40](TESTING.md#phase-10-capacity-history) alongside the original week, incidents and identity rules. Use the same state and no schema rewrite. Compare a populated prior install, a stopped backup, annual retention and idle write counts. Check that long views appear only for a requested visible drive and never trigger a probe or a command.

**Phase 9 · Drive identity.** Keep the [identity checks](TESTING.md#phase-9-drive-identity) and the [website connection checks](TESTING.md#phase-8-website-connections). Exercise existing choices without a fingerprint, stopped monitors and a failed rebind. Keep deployment IDs separate. Preserve the encrypted connection store and its key. Back up stopped state before upgrading and roll back using that matching copy.

**Phase 7.2 · NAS and scan scope.** Preserve the [selection checks](TESTING.md#phase-72-nas-and-scan-scope), the default stack and the separation between capacity, shared system folders and data drives. Changing a share must never widen an active grant. Use a stopped backup before upgrading a preview.

**Phase 7.1 · Private refresh and folder permissions.** Require the [automatic access checks](TESTING.md#phase-71-automatic-access). The plain reader remains capacity-only. Existing host choices default to no scans. A stopped, replaced or reconfirmed drive must never inherit an active grant. Use a matching stopped backup for rollback after saving a new permission.

**D35 · Automatic profile.** Keep the isolated reader opt-in for fresh stacks. Keep the two volumes separate. A missing inventory must leave an authenticated, usable empty dashboard with an explanation. Re-run D28–D34 on their original modes. Confirm a stored administrator always takes precedence over a fresh installer verifier.

Phase 0 of the 0.2 development cycle freezes the behaviour of the [0.1.0 release](EVIDENCE.md#010-release-scope). It adds test coverage and records known defects. Only change the behaviour of an existing installation when the approved phase requires it.

Use the signed-off source for the current phase and compare with the original stable runtime. The reference tag is `v0.1.0` at `ee765116dd3f1b799d42dd7ef5556c6a46b93a2e`. The starting source at `ff2481db6cd58ac0152a5e3bd24ddf976443ff47` also contains the published installation examples. Keep those examples usable with the published image until a replacement ships.

## Preservation checklist

Review this table with the [test matrix](TESTING.md) each phase. Add every new regression to the relevant gate and to future reviews.

| Area | Check before moving on | Starting evidence |
| --- | --- | --- |
| Installation | Start with storage alone. Preserve `-single-volume`, JSON, the named state volume and both [one-drive](releases/0.1.0/compose.one-drive.yaml) and [two-drive](releases/0.1.0/compose.two-drives.yaml) examples. | D01, D04, D05, D14–D17, D28 |
| Administrator and state | One claim only. Require sign-in after restart. Keep account recovery, schema checks and exclusive access. Reject detached, full, foreign or damaged state. Restore a stopped backup independently. | U03–U06, D02, D06–D13, D28 |
| Capacity and alerts | Preserve user limits per drive, equality at thresholds, recovery dwell, inode pressure, chart history, incident history and behaviour during clock changes. Keep healthy drives responsive during outages. | S01–S15, R01, R03, R05–R10, H01, H02 |
| Folder analysis | Read metadata on approved paths only. Keep cancellation, bounded work, scan cooldown, comparable results, mount boundaries and critical-space refusal. | F01–F09, D28 |
| Connections | Keep new installations free of external traffic. Preserve opt-in, separate tests and approval, endpoint restrictions, credential isolation, stale retry suppression and bounded pending alerts. | C01–C07, N01–N07, U05–U16 |
| Downloads | Test each client alone and together, including split staging and final drives, aliases, partial queues, processing and simultaneous demand. Protect manual pauses, exclusions and seeds. Require evidence before every command and after restarts. | Q01–Q06, A01–A38, R04, R07, R09–R10 |
| Interface | Check keyboard and touch, both themes, small screens, long labels, lost connections, duplicate submissions and private data after sign-out. | Browser suite, U01–U16, accessibility suite |
| Distribution | Check source scope, licences, privacy, image contents, version history, approvals, immutable versions and candidate isolation. Keep all publication rehearsals offline. | P01–P05, D03, D18–D27 |

## D28 · A populated installation for every run

The checker creates an administrator and real schema-2 state with the build under test. It uses a private 8 MiB temporary filesystem and a loopback-only network. The first installation uses `-single-volume`. A second stopped copy switches to JSON with an unavailable drive listed first. Both must retain the original drive's settings, history and scan after two restarts. The second must retain exactly one outage incident. Neither may activate integrations.

For a cross-version comparison, build the trusted stable tag separately. Confirm the revision before building it. Run these commands from the working source with paths to local binaries.

```sh
python3 -B scripts/baseline.py --previous "$STABLE_AMD64" --current "$CURRENT_AMD64"
python3 -B scripts/baseline.py --previous "$STABLE_ARM64" --current "$CURRENT_ARM64" --emulator "$QEMU_AARCH64"
```

The previous executable must report `0.1.0`. A version string alone cannot prove provenance. Generate fresh fixtures for every run so neither state nor secrets enter source control. Comparing identical executables establishes a restart baseline. For different builds also run [D11](QUALIFICATION.md#d11--upgrade-and-rollback) against the last release, including restoration, changed-marker rejection and process suspension. Before the first runtime change, use RC1 and 0.1.0 for that distinct-build rehearsal.

## D29 · Server name across upgrades

The same [baseline rehearsal](../scripts/baseline.py) now opens both populated copies again. Verify the configured name before any user edit. Rename in a signed-in session, restart, sign in again and reset to the configured name. Compare saved drive limits, history, incidents and folder results at each step. Check the integrity and schema of both the reference state and the upgraded copy. Verify the server name after container recreation and restore on both platforms in D30. Preserve all [server settings cases](TESTING.md#phase-2-server-settings) in later phases.

### Explorer privacy on restart

D28 compares all original saved fields exactly. With the new binary on both sides, also verify the live sample file and allocated bytes before switching configurations. Require the transient file list and nested rows to disappear at restart. F13 independently checks the serialized snapshot. Repeat the migration from 0.1.0 on both targets.

## D31 · First-run progress

On both populated copies in D28, verify that a fresh claim made with the development binary survives the restart with its pending step. Finish without a name and check that the deployment name remains authoritative. After the second restart the step must stay complete. With a trusted 0.1.0 account the step must never appear. Keep the original D28 snapshots identical throughout. In the D30 container lab, finish after recreation without losing the existing override. Confirm that offline password recovery and restoration of a completed backup do not reopen the guide.

## D32 · Optional discovery

Verify discovery is absent before opt-in. Start each stopped copy with an empty private discovery scope. Require a completed, successful empty list and identical readings, history, rules, scans, incidents and connection state. Remove the flag and confirm the field disappears on the next launch. Run the tests on both architecture builds and the separate container probe. Preserve the [discovery checks](TESTING.md#phase-4-storage-discovery) and the additional opt-in idle measurement.

## D33 · Drive management

Keep the previous D28–D32 assertions. With discovery disabled, check that the dashboard omits management. With an empty scope require a valid revision and zero selections in both populated modes. Test the same absence and opt-in during both Docker image rehearsals, reject unauthenticated edits and reject a submitted path. Exercise active selections separately with [H03](QUALIFICATION.md#h03--drive-management).

## D34 · Warning preferences

After D29, verify that both populated installations retain enabled warnings. Mute one drive, restart, verify its choice, turn it back on and compare the prior snapshots. On both platform images, require authentication and a new revision after muting, reject a replay and confirm the preference on recreation, recovery and restoration. Exercise [H03](QUALIFICATION.md#h03--drive-management) on a new web selection with warnings off, then enable and restart.

## Website connection preservation

Preserve [Phase 8](TESTING.md#phase-8-website-connections) in addition to the deployment-managed connection tests. Verify existing server-managed approvals, a storage-only restart with no credential file created, encrypted website settings after restart and stopped backup of the whole private directory. An interrupted or failed change must not enable an untested service, erase unrelated work or silently remap a controlled drive. Keep the previous browser and client safety scenarios.

## Run at each phase boundary

Preserve [U56–U61](TESTING.md#022-usability-checks) alongside earlier views. Include a large drive with a small shared tree, a disabled warning preference, a web-selected drive on a mixed alert route and a returning owner. Verify that displaying guidance never changes a grant, starts a scan, sends a test, contacts a client or writes a rule.

1. Record the starting revision or source manifest, tool versions and baseline checker result. List affected rows above. Start each bug fix with a failing test. For source-only archives inside an unrelated Git worktree, use `GOFLAGS=-buildvcs=false` as in the container build. Never create a repository for the checks.
2. Run `python3 -B scripts/check.py` again on the final source. Keep the race and coverage runs separate. Require the named scenarios, D28, privacy, version, documentation and real browser checks. Test the stable fixtures above and keep an independent backup for D11.
3. Run the [workload and recovery labs](TESTING.md#phase-9-workloads-and-recovery) using disposable storage and the pinned clients. Include both transfer modes and both 900-second idle measurements (`scripts/soak.py --idle` and `scripts/idle.py 900`). Record peak memory, single-core CPU, filesystem writes, descriptors, scan latency and database size. Compare only like workloads.
4. Repeat the [three-engine accessibility suite](SECURITY-ACCESSIBILITY.md#reproduce-locally), tagged vet, actionlint, Go source and binary vulnerability checks, fuzz tests and allocation benchmarks. Keep any unresolved manual checks visible.
5. Use the [hardware rehearsal](QUALIFICATION.md) for H01 and H02 with normal and throttled disks, both Linux builds, D01, D03 and D04. Validate all Compose variants, including missing-version rejection. Compare runtime bytes, labels, notices, package inventory and checksums. Use only local images and synthetic registry responses. A dry run cannot authorise publication.
6. Check the complete diff, including new files, links and screenshots. Verify the source archive against the inventory, rerun the checker from the extracted copy and reproduce the archive byte for byte. Record first failures and reruns. Identify simulated, emulated, native and blocked checks separately. Stop for phase review.

### Constrained Docker storage

The VFS driver copies image layers when creating containers. A RAM-backed download volume alone cannot prevent that overhead. Confirm headroom for the writable layers before starting. If two parallel labs cannot fit, run the same ten profiles sequentially with the existing verifier. Keep both clients, concurrent transfers within each profile, all timeouts and all assertions. Run the race detector separately. Never prune other projects' images or volumes to make room.

```sh
PYTHONPATH=scripts python3 -B -u - <<'PY'
from transfers import QB, QB_NEW, SAB, SAB_NEW, verify

for q in (QB, QB_NEW):
    for s in (SAB, SAB_NEW):
        for split in (False, True):
            verify([(q, s, split, False)])
for split in (False, True):
    verify([(QB_NEW, SAB_NEW, split, True)])
PY
```

## Phase 1 regressions from 0.1.0

These seven cases failed against 0.1.0 and are now mandatory in the development checker. Preserve the [additional cases](TESTING.md#phase-1-regressions) alongside the original suite.

| ID | Trigger | Required result |
| --- | --- | --- |
| FIX01 | ntfy health succeeds, then the test message is refused or unconfirmed. | Require confirmed delivery before a new save can report alerts enabled. Invalidate stale test evidence. |
| FIX02 | Saving the second client fails after its test expires while the first is active. | Preserve unaffected settings and holds. Keep immediate safety vetoes when evidence changes. Verify both client orders. |
| FIX03 | Reuse an unmarked drive ID for different storage after restart. | Quarantine ambiguous evidence. Prevent history, incident suppression or trust from silently transferring. Keep unchanged existing installations working. |
| FIX04 | Reverse the order of a known active writer and an unknown active writer sharing capacity in the read-only plan. | Show consistent uncertainty for the affected pool. Retain the command safeguards and isolate unrelated pools. |
| FIX05 | Use a valid drive ID such as `constructor` or `toString` with no scan data. | Render the empty state without treating inherited object properties as scan data. |
| FIX06 | A scan cannot read a child directory and finds no allocated files elsewhere. | Distinguish incomplete coverage from an empty folder. Keep the last comparable result. |
| FIX07 | A critical drive has no scan yet. | Explain why scanning is unavailable and how it can recover. Preserve server-side refusal. |
