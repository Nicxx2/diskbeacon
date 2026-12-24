# DiskBeacon pre-release audit

**First candidate audit · 0.1.0-rc.1 · schema 2**

For the 0.1.0 release scope and outstanding checks, see [qualification evidence](EVIDENCE.md#010-release-scope) and [upgrade steps](GUIDE.md#upgrading-an-earlier-install).

Use the [local trial](GUIDE.md#try-it-locally) or an isolated, backed-up test server. Start with one read-only directory. Confirm the label, available bytes and mount against the host. A green process health check alone cannot tell you whether you chose the right drive.

## What is ready to try?

| Workflow | Scope of this build | Important limit |
| --- | --- | --- |
| Storage alone | Capacity, inode limits, rules, incidents, history and on-demand folder comparisons | The monitor sees its own permissions and filesystem counters. Check writer quotas separately. Scans are bounded estimates. |
| Phone notifications | Optional ntfy on its own, one configured destination, deliberate test and save | Check the actual delivery result. The application cannot confirm receipt on a phone. Reminders, custom templates and a durable delivery queue remain outside this build. |
| Download estimates | The supported qBittorrent and SABnzbd versions work separately and share a budget when mapped together | Unknown writers, post-processing, incorrect path mappings and outside writes can change the outcome. |
| Opt-in protection | Stage supported new descriptors locally, release after a stable fit, selectively hold eligible native downloads | Experimental. Standard restarts are manual. Private recovery requires verified isolated controls and explicit opt-in to restart. The simple Docker bind is observation-only. No claim of perfect protection. |
| Setup and recovery | One local administrator, session retry, stopped backup, offline password reset and private-build rollback | Local HTTP or SSH tunnel. Preserve the project name and state. A new empty volume cannot identify a previous installation. |

Read [the exact client contract](PROTECTION.md) before enabling commands. Use one controller per pool. Leave native free-space safeguards in place. After an interruption review existing holds, receipts, pending actions and the actual client queues. Never re-submit work to find out whether it already started.

## Findings addressed

| Reproduction and location | Impact | Correction and regression |
| --- | --- | --- |
| In a startup JSON volume set `RequireMount` or `Marker` to `null`. The scalar decoder in `storage.go` silently took the zero value. | An intended mount check could disappear. | `input.go` rejects scalar nulls in configuration, retaining compatible empty collections and optional rules. D14 |
| With the service stopped, use the initial code as the replacement password. `account.go` accepted it. | Someone with a copy of the retired code could then sign in as the administrator. This required an operator to choose that exact password. | New accounts retain a one-way setup fingerprint. Recovery checks it across subsequent resets. Older local codes are checked when available. D15 |
| Combine a setup-code request with a stray argument or a second maintenance mode in `cmd/diskbeacon/main.go`. | Parsing stopped early or printed output for the wrong operation. | Reject ambiguous commands before reading secrets or touching state. Suppress the account name on success. D16 |
| Drop the first dashboard response after a successful claim in `web/app.js`. | The browser offered setup a second time, leaving the operator unsure whether the account existed. | Clear private fields, focus **Retry dashboard**, read the session without repeating a write, and offer sign-out. U11 |
| Follow the old reset example with a password containing leading or trailing spaces. | Shell field splitting could change the password. A failed reset could still be followed by a restart. | Preserve input with an empty IFS and stop on failure. Exercise actual recovery and backup restoration in separate named volumes. D17 |
| Keep only licence headings, or remove the licence file from the runtime. The prior check in `scripts/artifacts.py` accepted the headings. | Image recipients had no copy of required notices. Matching labels and loose files alone also could not identify a stale pair. | Validate full notice texts, pinned trust material and image contents. Compare both executables to fresh source builds. D03 |
| Increment a maximum-length tag in `scripts/release.py`. | A valid input produced an unusable suggestion. | Validate the proposed output too. Reject overflow across patch and candidate boundaries. |

See the [measured evidence](EVIDENCE.md#phase-12--final-pre-release-audit), [upgrade instructions](GUIDE.md#upgrading-an-earlier-install) and [security review](SECURITY-ACCESSIBILITY.md). Development tests do not establish independent assurance or accessibility conformance.

### Follow-up checks

| What went wrong | Correction |
| --- | --- |
| Switching tabs could make stale readings appear live. A rules draft could outlast its drive. | Freeze stale navigation and controls together. Refresh the drive list around the current form. Close the editor when its drive disappears. U12 |
| An incomplete client refresh could leave obsolete actions on screen. | Show the new snapshot and its limits. Keep master disable reachable. U13 |
| Jobs after the first 100 were unreachable. A missing pool could hide jobs that needed review. | Page through both queue views, preserve job identity and include uncertain work on the configured drive. U14 |
| A late file choice or read could try to submit after sign-out. | Invalidate unfinished choices when the browser observes a loss of authority. Check again before uploading. U15 |

See the [follow-up evidence](EVIDENCE.md#phase-12-follow-up--final-checks) for the scope of the retest.

### Timing to verify on a real board

The initial account request exceeded a two-second test deadline under QEMU’s default virtual ARM64 CPU. The same test passed with Cortex-A72 and Cortex-A76 emulation and natively on AMD64. The complete Cortex-A72 test suite and the ARM64 Docker setup and recovery flow passed. Password verification and the original test deadline are unchanged. Keep native ARM64 responsiveness open until measured on target hardware.

## Long-term reliability follow-up

A server clock correction can put a saved scan in the future. DiskBeacon hides that result and lets a new scan establish the baseline. The five-second cooldown still applies to recent results. Equal or decreasing timestamps cannot produce comparisons.

At 4,096 exclusions the interface hides unavailable choices. A manual restart that cannot be recorded stops protection. [Clearing unmatched exclusions](PROTECTION.md#when-the-exclusion-list-is-full) is a confirmed, local action with all modes off. An identity seen during either queue reading survives. Disconnected clients and changed identities can lose exclusions. Review the clients before rearming.

Check F08, A28–A29, U16 and R08 in the [reliability evidence](EVIDENCE.md#long-term-reliability). No migration is needed. Retention replay uses an accelerated clock and cannot measure hardware wear or a year of uptime.

## Final reliability checks

Two regressions could surface during a provider outage. A retry could carry an old capacity reading when a drive returned to the same severity. A peer’s secret could change between the queue snapshot and a command on shared storage. See [the final checks](EVIDENCE.md#source-preparation-and-endurance) for the fixes, replay workloads and remaining limits.

## Component and licence review

The [notice file](../THIRD_PARTY_NOTICES.txt) accompanies the source and private binaries and is present at `/THIRD_PARTY_NOTICES.txt` in the container. The offline audit compares top-level licence texts with the actual Go module cache. It checks dependency checksums, the Go toolchain's shared vendor notices and patent grant, and the pinned certificate bundle. Keep complete notices even when only some of an upstream project's code is used.

| Material | Licence evidence | Distribution consideration |
| --- | --- | --- |
| Go 1.26.12, standard library and its vendored x packages | BSD-3-Clause and the Go patent grant | Preserve the Go notices. Toolchain-vendored copies have independent version numbers. |
| go-humanize | MIT | Preserve the copyright and permission notice. |
| google/uuid, bigfft, x/sys, modernc libc, mathutil, memory and sqlite | BSD-3-Clause for the principal module licences | Keep the accompanying upstream texts. Included third-party material has its own terms, including MIT material and SQLite's public-domain dedication. |
| Debian ca-certificates 20250419~deb12u2, Mozilla certificate data | MPL-2.0 for the certificate data | The image copies the builder's bundle unchanged. The notice includes the Mozilla attribution, licence and Debian source locations. Confirm corresponding source availability and distribution obligations at release time. |
| Playwright, axe-core, emulators and disposable download clients | Testing tools outside the runtime | No browser, test scanner, guest root filesystem or third-party client image is bundled for users. Review separately if distribution changes. |

The CycloneDX inventory records the linked modules, primary licence identifiers, Go toolchain, binaries, trust bundle and notice hashes. It is not a full legal analysis of bundled source or a vulnerability scan of all image content. A Go module in the build graph may be absent from the linked binary. The local audit accepts exactly the reviewed runtime module set. A dependency, SDK or builder change needs a fresh review.

## Local publication preparation

Release automation is prepared for [nicxx2/diskbeacon](https://hub.docker.com/r/nicxx2/diskbeacon) and stays disabled without explicit setup. Local tests use fictional events and an in-memory registry. The [audited development revision passed hosted CI](https://github.com/Nicxx2/diskbeacon/actions/runs/51410604234). A read-only check confirmed both approval environments and the live immutable version rule. Recheck those settings and the [hosted checks](RELEASES.md#github-actions-and-docker-hub) on the exact candidate. A fast run on main cannot replace full tag verification. See [RC1 publication evidence](EVIDENCE.md#candidate-verification) for the first upload and the separate platform pull tests. Follow [the setup and recovery procedure](RELEASES.md#github-actions-and-docker-hub).

## Release decision

**Original candidate checklist.** Check the proposed date against the actual release day before tagging. Revalidate any change to the candidate. Original DiskBeacon material is licensed under the [Apache License 2.0](../LICENSE). The source, Linux review bundle and local images include the licence. A successful rehearsal grants no publication authority.

1. **Owner decisions.** Confirm distribution rights and third-party obligations, select supported versions and platforms and decide whether to include experimental controls. GitHub private reporting is enabled. Confirm the form and maintainer notifications before release. Keep sensitive details out of public issues. See [SECURITY.md](../SECURITY.md).
2. **Hardware and recovery.** Run the [physical qualification plan](QUALIFICATION.md#physical-qualification-still-required) on native ARM64 and target NAS hosts. Check sleeping disks, sustained pressure, real mount propagation, interrupted networking and controller power loss in a disposable lab. Verify Portainer and the intended volume driver. Use the published RC1 build as the reference for schema 2 upgrades.
3. **Independent checks.** Obtain a separate security review and hands-on screen-reader, zoom and physical touch testing. Repeat the privacy and [release checklist](RELEASES.md) on the exact candidate. Check the complete image and builder against current vulnerability information and verify licence and source obligations.
4. **Only after explicit approval.** Confirm the exact candidate commit and date, verify signed provenance and actual registry protections, and repeat the install and rollback rehearsal. Pushing code, creating tags, publishing images, promoting a stable image and deploying each need separate approval.

Optional new integrations, forecasts and distributed scheduling can wait. The next useful evidence is a real installation on a disposable target NAS with a second person following the guide.
