# Roadmap

## Development status

### 0.4.0 release

[DiskBeacon 0.4.0 is available for Linux AMD64 and ARM64](docs/EVIDENCE.md#040-release). Use the [Portainer stack](README.md#portainer) for a fresh installation or [upgrade your existing stack](docs/GUIDE.md#upgrading-an-earlier-install) to preserve settings and history. The [optional Android project](docs/TASKER.md) is experimental and still needs device testing.

### 0.3.0 release

[DiskBeacon 0.3.0 is available for Linux AMD64 and ARM64](docs/EVIDENCE.md#030-release). For a new installation, use the [Portainer stack](README.md#portainer). For an existing installation, [upgrade in place](docs/GUIDE.md#upgrading-an-earlier-install) to keep your settings and history.

### 0.2.3 usability plan

This plan started under the working name 0.2.3. The shared-folder editor and full Compose export bring it to [0.3.0](docs/GUIDE.md#diskbeacon-030) under the [release policy](docs/RELEASES.md#development-convention). See the [candidate results](docs/EVIDENCE.md#030-release-candidate) and [verified installation instructions](README.md#portainer).

| Phase | Goal | What to verify |
| --- | --- | --- |
| 0 | Preserve the starting point | Check storage, verify a local source backup, compare the released tag, capture synthetic reference screens and record the full baseline. |
| 1 | Consistent menus and controls | Use consistent expand and collapse controls with clear labels, touch targets, focus and readable status text in both themes. |
| 2 | Overview, capacity and activity | Keep the gauge, chart controls and current problems visible. Collapse recent activity to the latest event and time. Preserve chart selection through refreshes and gaps. |
| 3 | Folder reports and scanning | Show scope and controls above results. Explain missing detail next to totals. Distinguish partial scans from empty ones and keep cancellation and prior reports available. |
| 3.1 | Manage shared folders and prepare Compose YAML | Distinguish scan selection from changes to Docker access. Review additions, edits and removals before copying. After a stack update or restart, rebuild the list from verified shares. |
| 4 | Drive selection and recovery | Distinguish closing from applying a selection. Separate renaming, stopping, reconnecting and replacing a drive. Keep identity checks and lost-reader guidance visible. |
| 5 | Rules and safeguards | Keep thresholds and unit previews visible. Summarise timing, reveal invalid fields and explain scan limits on quiet drives. |
| 6 | Connections and ntfy | Distinguish enabled, muted and disabled routes. Keep per-drive choices, test, save and private credential replacement separate. Preserve monitor-only client defaults. |
| 7 | Download protection | Prioritise held jobs, uncertain decisions and Disable all. Keep manual pauses, seeding, exclusions and shared capacity protected. |
| 8 | Setup and recovery guidance | Keep two-step setup, clear drive availability and one relevant action per problem. Exercise stale sessions, interrupted saves and returning owners. |
| 9 | Whole-product review | Compare usability, privacy, compatibility and resource use with the baseline. Rehearse populated upgrades and rollback. |
| 10 | Prepare release material locally | Verify guides, screenshots, offline preview, installer variants, archive and image contents. Keep source publication, release tags and image promotion subject to separate approvals. |

For folder management, count only verified applied mappings as shared. Keep typed paths private to the open dialog. Clear them on close or loss of access. Reuse an existing share through the picker when possible. Offer a complete, version-matched two-service template only for a supported standard stack with its settings confirmed. Preserve read-only boundaries, ports and state volumes. When configuration is uncertain, retain the extra-entry helper and give manual guidance. Test repeat edits, invalid or overlapping paths, missing binds, failed clipboard access and configuration drift.

Every phase repeats the [preservation checklist](docs/BASELINE.md#run-at-each-phase-boundary) and all earlier tests. Record blocked checks separately from passes. Keep [release qualification](docs/QUALIFICATION.md) distinct from local emulation.

### 0.2.2 release

[0.2.2 is published for Linux AMD64 and ARM64](docs/EVIDENCE.md#022-release). See the [setup and upgrade guide](docs/GUIDE.md#diskbeacon-022), [scan and alert improvements](docs/GUIDE.md#scans-and-alerts-in-022) and [usability tests](docs/TESTING.md#022-usability-checks).

### 0.2.1 development plan

[0.2.1 is published for Linux AMD64 and ARM64](docs/EVIDENCE.md#021-release). See [0.2.1 setup and upgrades](docs/GUIDE.md#diskbeacon-021) and the [release policy](docs/RELEASES.md). Each phase preserves the [full baseline](docs/BASELINE.md#run-at-each-phase-boundary) and adds permanent tests. Phase 8 reviews the local changes. Keep publication and any hardware or independent review decisions separate.

| Phase | Goal | Evidence needed |
| --- | --- | --- |
| 0 | Reproduce and preserve the existing behaviour | [Reader, scan and saved-topic tests](docs/TESTING.md#021-phase-0) on disposable data |
| 1 | [One standard Linux stack](docs/GUIDE.md#one-paste-setup), then setup in the website | [Private claim and Portainer checks](docs/TESTING.md#021-phase-1). The file flow needs Browse. Direct Docker has a manual console fallback. |
| 2 | [Recover after reader changes](docs/GUIDE.md#after-a-reader-restart) | [Continuity and review checks](docs/TESTING.md#021-phase-2). A replacement inherits no authority or history. |
| 3 | Explain file access and narrow the scan blocker | [Scan access checks](docs/TESTING.md#021-phase-3) cover independent shares, missing access, incomplete evidence and recovery. |
| 4 | Explore files and folders comfortably on a phone | [Explorer checks](docs/TESTING.md#021-phase-4) cover nested selection, saved scope, progress and growth within explicit read-only grants. |
| 5 | Edit saved ntfy destinations and route alerts by drive | [Topic checks](docs/TESTING.md#021-phase-5) cover private edits, drive filters, explicit tests, duplicate prevention and independent retries. |
| 6 | Simplify qBittorrent and SABnzbd edits | [Client edit checks](docs/TESTING.md#021-phase-6) cover credential reuse, replacement, independent checks and command review across restarts. |
| 7 | Simplify phone layouts and the public instructions | [Setup and documentation checks](docs/TESTING.md#021-phase-7) cover the [one-stack preview](docs/quickstart.md), phone layouts, access guidance, upgrade links and private setup. |
| 8 | Review the complete change and rehearse release locally | [Setup volume and packaging checks](docs/TESTING.md#021-phase-8) supplement the full matrix. Record exact builds, unresolved results and external checks before a release decision. |

### 0.2 development cycle

| Phase | Scope | Review evidence |
| --- | --- | --- |
| 0 | Preserve existing behaviour and reproduce upgrade scenarios | [Preservation checklist](docs/BASELINE.md) |
| 1 | Fix seven verified regressions | [Reproductions](docs/BASELINE.md#phase-1-regressions-from-010) |
| 2 | Persist an editable server name in private state and preserve deployment defaults | [Server settings tests](docs/TESTING.md#phase-2-server-settings) |
| 3 | Guide new administrators through a server name and existing storage, with optional rule review | [First-run tests](docs/TESTING.md#phase-3-first-run-guidance) |
| 4 | Discover mounted filesystem roots under an optional, operator-defined directory. Show a private list, with no automatic monitoring | [Discovery checks](docs/TESTING.md#phase-4-storage-discovery) |
| 5 | Choose visible drives in the website, rename, stop, resume or ignore them, and protect history across mount changes | [Drive management checks](docs/TESTING.md#phase-5-drive-management) |
| 6 | Control low-space warnings per drive during setup or in Rules, independently of monitoring and protection | [Warning checks](docs/TESTING.md#phase-6-per-drive-warnings) |
| 7 | Discover eligible Linux mounts in a fresh Portainer stack with an isolated reader and offline first-run setup | [Host checks](docs/TESTING.md#phase-7-automatic-host-discovery) |
| 7.1 | Refresh private reader mounts after a late addition. Choose read-only local folder reports on the website | [Access checks](docs/TESTING.md#phase-71-automatic-access) |
| 7.2 | Add NAS locations in the offline builder and choose scan scope on the website | [Scope checks](docs/TESTING.md#phase-72-nas-and-scan-scope) |
| 8 | Set up ntfy, qBittorrent and SABnzbd in the website with explicit tests and monitor-only defaults | [Connection checks](docs/TESTING.md#phase-8-website-connections) |
| 9 | Verify continuity across disconnects, confirm a moved filesystem and separate replacement drives from old records | [Drive identity checks](docs/TESTING.md#phase-9-drive-identity) |
| 10 | Inspect saved capacity by touch, mouse or keyboard. Keep the detailed week and up to 365 days of recorded daily lows and highs | [Capacity history checks](docs/TESTING.md#phase-10-capacity-history) |
| 11 | Compare readings, expand folder reports and review new storage found since setup | [Interaction and privacy checks](docs/TESTING.md#phases-11-to-15) |
| 12 | Share waiting priority across both constrained storage pools | [Admission policy](docs/PROTECTION.md) |
| 13 | Mobile layout, focus, contrast and keyboard review | [Accessibility matrix](docs/SECURITY-ACCESSIBILITY.md) |
| 14 | Full regression, security, upgrades and workload review | [Preservation checklist](docs/BASELINE.md) |
| 15 | Reproducible local packaging and offline Docker release rehearsal | [Release gates](docs/RELEASES.md) |

[0.2.0 is published for Linux AMD64 and ARM64](docs/EVIDENCE.md#020-release). Choose [Portainer with drive discovery](docs/GUIDE.md#automatic-discovery-in-portainer) for a fresh stack or [upgrade an existing installation](docs/GUIDE.md#upgrading-an-earlier-install).

### 0.1 milestones

The stable 0.1.0 release is available on [Docker Hub](https://hub.docker.com/r/nicxx2/diskbeacon/tags). Start the next development cycle with the [preservation checklist and open regressions](docs/BASELINE.md). The original checklist below describes the full requirements. An open box can contain working code with remaining acceptance checks. See [the evidence log](docs/EVIDENCE.md) and [current feature scope](README.md). No phase completion implies a public release or authority to write to a remote service.

| Phase | Current capability | Open gate |
| --- | --- | --- |
| P1a | Live Linux readings, cached access, inode pressure, labelled unverified capacity, sample config and embedded UI | Resource, writer and mount verification on target hardware |
| P1b | Non-root image and Compose, identity, marker and timeout checks, isolated AMD64 smoke | Host remount, independent quota and ARM64 runtime evidence |
| P1c | One-time setup, password sessions and offline recovery, SQLite schema, persistent rules, recovery dwell and incident history | Prior-release upgrade, restore and state-full testing on representative systems |
| P2 | Config-approved endpoints, ntfy health, deliberate test and save, incident delivery and retry | Custom templates, routing, reminders and multi-server receiving tests |
| P3 | Cancellable top-level allocated-size scans, comparable folder deltas, capacity chart | Exclusions, drill-down, physical storage benchmarks and idle scheduling |
| P4 | Pinned offline clients, shared planning, eight policy fixtures and dry-run decisions | Additional versions, native quota verification and measured processing peaks |
| P5 | Opt-in individual holds, automatic staged submissions and confirmed manual restarts | Native pause provenance, cross-host ownership and sustained hardware testing |
| Phase 6 | Recovery receipts, per-drive isolation, incident fixes, real process restarts and private mount-loss lab | Target NAS, power loss and long-running faults |
| Phase 7 | Joint admission across temporary and final drives, per-job processing allowances, bounded queue preference and four version pairs | Physical archive growth, device quotas and native ARM64 runtime evidence |
| Phase 8 | Offline payload transfers, PAR2 repair, 7z extraction, shared pressure and bounded exhaustion | Physical devices, larger transfers, network loss and sustained resource measurements |
| Phase 9 | Sustained queue tests, independent volume recovery, scan continuity and bounded history | Native ARM64, physical drives, slow networks and multi-hour measurements |
| Phase 10 | Verified local images, emulated ARM64 guest, abrupt shutdown, quotas and backup rehearsal | Physical device evidence and final release review |
| Phase 11 | Local security, sessions and automated accessibility checks | Independent review and assistive devices |
| Phase 12 | Pre-release audit, build matching and recovery drills | Public release approval |
| Phase 13 | Apache 2.0, contribution guidance and reproducible source inventory | Private reporting setup before publication |
| Phase 14 | Alert backlog, shared writer validation and multi-year recovery simulations | Physical storage and longer real-time measurements |
| Phase 15 | Local Docker Hub preparation, digest checks and simulated publishing | Hosted checks, approval gates, registry confirmation and separate publication decisions |
| Deferred | Optional library integrations and external releases | Keep independent of core protection |

The paired offline lab passed separate and shared control checks on AMD64. Automatic starts apply to pending files supplied through DiskBeacon. Normal client holds require individual confirmation because the clients expose no reliable pause owner. The [private option](docs/PROTECTION.md#private-automatic-recovery) has a narrower, exclusive deployment contract. Phase 6 covers the reliability and recovery work requested after the original plan. Real client restarts and Linux unmounts were exercised separately. The in-flight crash test uses a local receiver. Phase 7 extends scheduling across both paths. Check the [supported layouts](docs/PROTECTION.md) before arming.

## P1 · Useful without integrations

- [ ] **P1a · Read-only dashboard. Start here.** Build a small Go service on Linux. Accept a server label and allowlisted volume IDs, names and read-only paths from validated configuration. Sample available capacity via an injectable filesystem reader and clock. Cache observations, expose a minimal redacted health route and render an embedded responsive overview with selection, last check, thresholds and honest error states. Supply a local quick start and tests for S01–S05, U01 and R01. Add Go CI and run the complete checker. No database or service settings needed yet.
- [ ] **P1b · Container and mount reliability.** Add a non-root multi-stage image and Compose example, with read-only targets and explicit mount validation. Document real container visibility, identity limits and troubleshooting. Test missing paths, aliases, host remount behaviour and restart with fixtures and an isolated runner. Cover S06 and D01. Build both architectures and report runtime evidence separately.
- [ ] **P1c · Persistent rules.** Secure setup and authentication before edits. Add SQLite, schema migrations, per-drive rules, recovery dwell and a bounded local incident history. Handle disk-full and read-only state safely. Cover S07–S09, U02 and D02. Provide upgrade, backup and restore instructions.

**Milestone** · A storage-only user can deploy, read the dashboard on a phone, set limits, observe a warning and see recovery after restart. Consider a first preview only after isolated deployment checks.

## P2 · Optional connections and ntfy

- [ ] **P2a** · Connection picker, scoped validation, test/verify/save lifecycle, secret handling and disconnect. First real provider is ntfy. Cover C01–C03 with an isolated endpoint.
- [ ] **P2b** · Custom server identity, templates, preview, deliberate test send, event routing, deduplication, quiet reminders, recovery and delivery status. Prove N01–N03 across two instances sharing one topic. No media-client references on either dashboard.

## P3 · Understand growth

- [ ] **P3a** · Cancellable metadata-only scans, largest folders, bounded drill-down, partial results and exclusions. Cover F01–F03. Preserve cheap normal checks during a scan.
- [ ] **P3b** · Comparable snapshots, growth over time, retention and optional idle scheduling. Cover F04 and R02. Publish measured costs and known accuracy limits.

## P4 · Predict before controlling

- [ ] **P4a** · Version-aware read-only qBittorrent adapter, path mapping, state and demand estimates. Verify Q01 with isolated clients.
- [ ] **P4b** · Read-only SABnzbd adapter, staged space model and shared volume identity. Verify Q02.
- [ ] **P4c** · Deterministic combined planner and dry-run explanations. Consume every [policy example](tests/fixtures/admission.json) in real Go tests. Cover Q03–Q06 with no mutation capability. Show the difference between observed and planned work.

## P5 · Selective control

- [ ] **P5a** · Durable action journal, concurrency, manual override and restart reconciliation. Test with simulated faults first. Cover A01–A05.
- [ ] **P5b** · qBittorrent opt-in holds followed by opt-in owned resumes. Prove A06 against supported disposable clients. Verify seeding, forced jobs, new arrivals and loss of ownership.
- [ ] **P5c** · SABnzbd per-job protection and combined testing across both clients. Prove A07–A08, including unsupported stages, competing jobs and recovery after restart. Keep uncertain capabilities disabled.

## Phase 6 · Reliability and recovery

- [x] Reproduce the missing-return alert, invalid retained holds, private bind hazard, loss of a configured client, stale admission and full state store. Require regression coverage.
- [x] Keep queue receipts separate from permissions. Test ambiguous delivery across abrupt process exit, recovery of other items and cancellation.
- [x] Verify client restarts and distinct, shared and unknown devices in the isolated labs. See [the limits](docs/EVIDENCE.md).
- [ ] Qualify on physical NAS and ARM64, including a network filesystem and power-loss faults. Keep the release gate open.

## Phase 7 · Intelligent download protection

- [x] Reserve working and output space together. Recheck each pool and include every alias in read-only estimates. Cover split paths, shared storage, late mount loss and changed mappings in A15–A22.
- [x] Add conservative planning for trusted SABnzbd processing estimates. Keep unbounded writers and active processing outside automatic starts. Limit how long later jobs defer an older fit.
- [x] Run each pinned client separately and together in each supported pairing and layout. Cover per-job holds, restarts, retained pauses and an active seeder.
- [ ] Measure full synthetic transfers and archive processing on physical storage, including peak usage and concurrent quota pressure. Continue to require separate approval for deployment.

## Phase 8 · Transfer integrity and processing

- [x] Reproduce post-processing evidence gaps and delayed verification. Preserve A01–A22 and add A24–A25 with the normal checker.
- [x] Trigger real ENOSPC for both bytes and inodes on an isolated small RAM disk. Check joint holds, blocked starts and recovery in S12.
- [x] Verify A23 across all eight pinned version and layout combinations. See [Phase 8 evidence](docs/EVIDENCE.md#phase-8--transfer-integrity-repair-and-extraction). Require file integrity, overlapping progress, isolated repair and extraction, an unrecoverable sample and no premature admission.
- [ ] Qualify sustained transfers, repair peaks, slow storage, user quotas and network interruptions on representative hardware. Keep this release gate open.

## Phase 9 · Workload and recovery checks

- [x] Reject late and already-running samples at preflight. Cover clock changes and concurrent dashboard reads. Preserve cancellation and completed folder comparisons.
- [x] Rehearse ten days of capacity changes and incident churn with daily restarts. Check bounded retention, SQLite integrity and unchanged readings.
- [x] Measure and bound a joint decision with 2,032 jobs. Keep the route calculation local to one decision.
- [x] Verify sustained real transfers during injected outages and repeat the earlier eight-profile matrix. Run the million-file workload and 15-minute steady check. See [the evidence log](docs/EVIDENCE.md#phase-9--sustained-workloads-and-storage-recovery).
- [ ] Qualify sustained writes, sleep and wake, actual network disconnection, power loss and quota behaviour on representative hardware. Keep this release gate open.

## Phase 10 · Hardware and release rehearsal

- [x] Reproduce incomplete local state and lock replacement. Require durable commits after reconnect, fail closed on detected state loss and preserve the existing schema.
- [x] Exercise abrupt guest interruption, writer and state quota failures, a loopback NFSv4 server outage, clean recovery and filesystem checks in emulated ARM64 Linux. See the [rehearsal procedure](docs/QUALIFICATION.md).
- [x] Compare both private Docker images to the compiled binaries. Exercise setup, storage and recreated login natively on AMD64 and under emulation on ARM64. Rehearse a private upgrade and rollback on each architecture.
- [ ] Native ARM64 and physical NAS qualification, actual network disconnection, power-loss behaviour, sleeping media, multi-hour workloads and vendor container storage remain open.
- [ ] Independent security and accessibility reviews, distribution rights, released-version upgrade, signed provenance and separate publication decisions remain open.

## Phase 11 · Security and accessibility

- [x] Reproduce and correct credential read, provider retest, input ambiguity and browser session problems. Keep earlier protection and recovery cases mandatory.
- [x] Review setup, login, storage, rules, both clients and uncertain sign-out. Verify landmarks, color contrast, keyboard focus, reflow and a second signed-in tab. See [the review](docs/SECURITY-ACCESSIBILITY.md).
- [x] Check Chromium, Firefox and WebKit with local fixtures and a verified accessibility library. Keep production independent of test tools.
- [ ] Independent security assessment, real screen-reader sessions and physical device checks remain open. See [the evidence log](docs/EVIDENCE.md).

## Phase 12 · Final pre-release audit

- [x] Reproduce and correct first-run retry, configuration, maintenance command and reset issues. Exercise real first login and the previous private version. See [the audit](docs/PRE-RELEASE.md).
- [x] Require complete dependency texts, notices in Docker, the reviewed certificate bundle and fresh-build comparisons. Add a stopped Docker recovery rehearsal and validate the printed reset instructions.
- [x] Verify offline recovery during edits, partial connection checks, long queues and sign-out while choosing a file. Keep U12–U15 in the local checker.
- [x] Handle backwards scan timestamps and full exclusion lists. Require F08, A28–A29, U16 and the R08 simulated year in their respective checks.
- [ ] Continue the [remaining qualification work](docs/EVIDENCE.md#remaining-release-gates). Track hardware and independent reviews separately from automated release results.

## Phase 13 · Source preparation

- [x] Apply Apache 2.0, preserve dependency notices and add contribution and private reporting guidance. Verify D18 and P02, including altered licences, unreviewed files and repeatable packaging.
- [ ] Before an authorised public launch, verify contributor rights and the private reporting channel. Recheck the actual outgoing history and author metadata.

## Phase 14 · Endurance and recovery

- [x] Reproduce stale notification retries and last-moment shared credential changes. Exercise reconnects, simultaneous tabs, lost replies and repeated arrivals. Require N05–N07, A30–A32 and R10 in the full checker.
- [x] Add simulated three-year recovery to the isolated mount lab. Track R09 and [verification results](docs/EVIDENCE.md#source-preparation-and-endurance). Keep hardware claims separate.
- [ ] Measure native ARM64 and target NAS behaviour under physical storage faults before claiming support.

## Phase 15 · Local Docker Hub preparation

- [x] Prepare protected workflows for nicxx2/diskbeacon. Keep a working local installation and generate version-pinned release copy. Cover D19–D22 and P03 in the checker.
- [x] Verify hosted CI on the initial public source, both tag-only environments and the live version immutability rule. Recheck controls before every release.
- [x] Confirm RC1 publication with the organization credential and verify both public pulls separately. Stable promotion needs separate review. See [the release procedure](docs/RELEASES.md#github-actions-and-docker-hub).

## Phase 16 · Private automatic recovery

- [x] Add an explicit per-client option for exclusive headless installations. Keep Auto queue and Pause only on manual recovery for normal client connections. Require a live, session-only hold, no outside access and fresh multi-drive evidence. Preserve Keep paused and Disable all.
- [ ] Qualify the isolated deployment under sustained real incoming traffic on physical Linux hardware. Shared native access remains unsupported while armed. Neither pinned API offers a conditional restart.

## Local source review

- [x] Reject Docker Hub token leaks and unreviewed changes to dependency contacts. Isolate recovery checks from other services on the runner. See [P04, P05 and A34](docs/TESTING.md).
- [x] Verify private namespaces on the hosted runner in [CI for ef483e2](https://github.com/Nicxx2/diskbeacon/actions/runs/51385559215). Rerun CI for each new revision.

## First release candidate

- [x] Prepare `0.1.0-rc.1` locally against the audited development source. Keep schema 2 and monitor-only defaults. Verify the dashboard version, upgrade path, recovery and release installation material. See [candidate evidence](docs/EVIDENCE.md#candidate-verification).
- [x] Test fast and full CI routing locally, including tag-only artifact preparation. See [D24](docs/TESTING.md). Check hosted results separately for each event.
- [x] Verify separate public AMD64 and ARM64 pulls in the [0.1.0 release workflow](https://github.com/Nicxx2/diskbeacon/actions/runs/51556129808). The RC1 post-publication job failed after the upload, as recorded in [D27](docs/EVIDENCE.md#candidate-verification). See the [0.1.0 release scope](docs/EVIDENCE.md#010-release-scope) and [open checks](docs/PRE-RELEASE.md#release-decision).

## Deferred integrations and release readiness

- [ ] **Optional adapters** · Optional read-only Radarr and Sonarr root-folder mapping and missing-destination notices. Cover C04. Keep this independent of core protection.
- [ ] **Release review** · Review operating costs, API compatibility, migrations, failure recovery, accessibility, public docs, licences, multi-platform images and release rehearsal. Cover D03, R03 and the [release checklist](docs/RELEASES.md). Run applicable release checks before **each** release, including early previews.

Later ideas for separate review include a multi-server view, growth forecasts and routing suggestions. No automatic deletion or movement of files. Do not let future ideas delay a useful storage monitor.

## Completion log

For each completed slice append its local build, commands, results, verified platforms, outstanding limitations and next open item. Include a PR or commit only if one exists. Keep the checklist honest. An implementation with outstanding mandatory evidence remains open with a brief progress note.
