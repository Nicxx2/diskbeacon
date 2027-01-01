# Releases and rollback

## 0.4.0 release review

Run `python3 -B scripts/release.py --tag v0.4.0 --previous v0.4.0-rc.1`. Compare the application, dependencies, Dockerfile and workflows against the [reviewed candidate](EVIDENCE.md#040-release-candidate). Check the [0.4.0 stack](releases/0.4.0/compose.yaml) and [upgrade steps](GUIDE.md#upgrading-an-earlier-install). Verify both platform pulls before approving promotion. Confirm the published index and both manifests again before updating the public install instructions.

## 0.4.0 candidate review

Check `python3 -B scripts/release.py --tag v0.4.0-rc.1 --previous v0.3.0` and compare the [candidate stack](releases/0.4.0-rc.1/compose.yaml) with both 0.3.0 services. Keep the public installer on 0.3.0. Follow the [candidate guide](GUIDE.md#testing-040-rc1) and the [regression matrix](BASELINE.md#run-at-each-phase-boundary). Verify the [Android project](TASKER.md) independently before calling it tested on a phone. Local checks create no Git tag and do not authorize any publication.

## Development convention

`VERSION` is the sole source of the application version. Feed it into builds, the UI, version endpoint and image labels. Include the commit ID separately. Keep changes under `## [Unreleased]` in [CHANGELOG.md](../CHANGELOG.md) while work continues. Do not tag every merge or set a public release number for an unfinished phase.

| State | VERSION | Git tag | Docker Hub tag | latest |
| --- | --- | --- | --- | --- |
| Work in progress | 0.1.0-dev | None | None by default | Never |
| Release candidate | 0.1.0-rc.1 | v0.1.0-rc.1 | 0.1.0-rc.1 | Never |
| First approved non-prerelease | 0.1.0 | v0.1.0 | 0.1.0 | Only after explicit promotion |
| Compatible fix | 0.1.1 | v0.1.1 | 0.1.1 | Same policy |
| Compatible feature | 0.2.0 | v0.2.0 | 0.2.0 | Same policy |

See the [published tags](https://hub.docker.com/r/nicxx2/diskbeacon/tags), [0.4.0 digests](EVIDENCE.md#040-release), [0.3.0 digests](EVIDENCE.md#030-release), [0.2.2 digests](EVIDENCE.md#022-release), [0.2.1 digests](EVIDENCE.md#021-release), [0.2.0 digests](EVIDENCE.md#020-release) and [0.1.0 digests](EVIDENCE.md#010-release-scope). Check the registry for the available version tags before installing. Use exactly one lowercase `v` for Git, none for images or VERSION. Use numeric versions without leading zeros. Project prereleases use `-rc.N` starting at 1. No build suffixes. Keep a single forward-moving release line initially.

Use patch for compatible fixes and minor for features. Before 1.0, advance the minor for a breaking change and flag required migration prominently. From 1.0, increment major for incompatible API, configuration, defaults or data changes. Reset lower components. Document compatibility for Compose, environment variables, API responses, stored state and automation policies.

## 0.3.0 release review

Check `python3 -B scripts/release.py --tag v0.3.0 --previous v0.3.0-rc.1`. Compare the application, build inputs and workflows with the [reviewed candidate](EVIDENCE.md#030-release-candidate). Verify the [stable installer](releases/0.3.0/compose.yaml) and its three alternative downloads against the staged files. Confirm both public platform pulls and the previous stable digest before requesting a separate promotion. Keep the public installer on the verified version until both platforms pass.

## 0.3.0 candidate review

Run `python3 -B scripts/release.py --tag v0.3.0-rc.1 --previous v0.2.2` locally. Compare the [candidate installer](releases/0.3.0-rc.1/compose.yaml) and alternative downloads with the staged files. Follow the [candidate test guide](GUIDE.md#testing-030-rc1) and [installation checks](TESTING.md#d41--release-installation-profiles). Verify the private setup file, an interrupted setup, new and existing drives, restricted scan scope, shared-folder edits, saved ntfy routes, upgrades and backup rollback. Keep the public installer on 0.2.2. A candidate is never eligible for `latest`.

## 0.2.2 release review

Check the stable proposal with `python3 -B scripts/release.py --tag v0.2.2 --previous v0.2.2-rc.1`. Compare the runtime, deployment templates and build inputs with the [verified candidate](EVIDENCE.md#022-release-candidate). Check the [Portainer stack](releases/0.2.2/compose.yaml) against the rendered installation pages. Verify both public pulls before updating the quick start. Confirm the previous stable digest before requesting a separate promotion.

## 0.2.2 candidate review

Run `python3 -B scripts/release.py --tag v0.2.2-rc.1 --previous v0.2.1` locally. Check the [candidate installer and upgrades](GUIDE.md#testing-022-rc1) and [scan and alert scenarios](TESTING.md#022-usability-checks). Keep the public installer on 0.2.1 until a stable replacement passes verification on both platforms. Candidates are ineligible for `latest`.

## 0.2.1 release review

Check the stable proposal with `python3 -B scripts/release.py --tag v0.2.1 --previous v0.2.1-rc.1`. Compare the runtime source, deployment templates and build inputs with [the verified candidate](EVIDENCE.md#021-release-candidate). Confirm the [pasteable stack](releases/0.2.1/compose.yaml) matches the staged README. Verify both public platforms before changing the main quick start. Confirm the previous stable digest before requesting a separate promotion.

## 0.2.1 candidate review

Run `python3 -B scripts/release.py --tag v0.2.1-rc.1 --previous v0.2.0` to check the proposed name locally. Review [the candidate notes](GUIDE.md#testing-021-rc1). Keep public instructions on the last verified stable image. Verify the candidate’s two matching service pins, private first-run setup, populated upgrades and stopped rollback. A candidate is never eligible for stable promotion.

## 0.2 release review

For the stable build use `python3 -B scripts/release.py --tag v0.2.0 --previous v0.2.0-rc.1`. Compare the application with the [verified candidate](https://github.com/Nicxx2/diskbeacon/actions/runs/51964839790). This checks the proposed tag without creating it. Reproduce the reviewed source archive and both Linux binaries. Validate local image contents, startup, upgrades, restoration and the offline Portainer example. Require the development tag refusal and synthetic registry tests. Never push these local archives or publish their checksums as a hosted release.

Before sharing source or tagging a release, review the actual outgoing diff and history, protection rules, registry permissions, real hardware limitations and independent review results. Rebuild from the approved release commit. Keep the public Compose examples pinned until the exact published image has passed both public platform checks. Candidate tags may never update `latest`.

## Local source preparation

Check Docker Hub credentials in prose, paths and examples as well as environment files. The email allowance for dependency notices is bound to the exact reviewed bytes. On any change, compare every notice and contact with the pinned upstream files, review any additional material and then update `REVIEWED_NOTICES` in `scripts/privacy.py` by hand. Recheck P04, P05 and D03. Verify the archive from a fresh extraction with `python3 -B scripts/check.py` and compare a second build with the original using `cmp`. Neither the archive nor a successful local check authorises publication.

DiskBeacon’s original code uses the [Apache License 2.0](../LICENSE). Preserve copyright and licence notices, identify modified files on redistribution as required, retain [dependency notices](../THIRD_PARTY_NOTICES.txt) and verify access to corresponding certificate sources. Verify the runtime licence, SBOM, certificate digest and image labels with D03 and D18. Before public intake, configure and test the private reporting channel described in [SECURITY.md](../SECURITY.md).

Run the full checker from a reviewed working copy. Verify every change to `scripts/source-files.txt` manually. Then run `python3 -B scripts/source.py --output ../DiskBeacon-source.zip` with a fresh destination. Using the pinned Go toolchain and modules, the script verifies third-party notices, compares the exact source inventory, scans the bytes it archives and refuses an existing output. Extract into a clean directory, compare contents, repeat the checker and record the SHA-256. Do not import binaries, review HTML exports, generated reports, local data or a private working directory. This step makes no commits and uploads nothing.

## Privacy before any push

Run these checks privately on the exact candidate. Keep scanner reports local and redacted. Repeat after any change. An unresolved finding, an unavailable required check or unexpected history blocks publication. Separate owner approval is required for each external action.

1. **Select files deliberately.** Run `python3 -B scripts/privacy.py` on the working copy. Review hidden files and `git status --short --untracked-files=all` locally. Use explicit paths when authorised to stage. Check `git diff --cached --name-status` and `git diff --cached` privately, then run `python3 -B scripts/privacy.py --staged` on the index. Check ignore rules, tracked secrets and unexpected binaries. The local script checks common patterns and image metadata. It cannot recognise arbitrary people, inspect pixels or cover Git history.
2. **Check the outgoing history.** Confirm the intended public repository and exact refs. Review every reachable outgoing commit from the last verified public base, including merges and files added then deleted. For the first push, review the entire ancestry. Verify author, committer, tagger, email, signature, messages, trailers, branch and tag names. Review public attribution with the owner when unclear. Use `python3 -B scripts/privacy.py --commit FULL_COMMIT_ID` for each outgoing commit tree. Require a separate local history scan with a trusted, current secret scanner such as Gitleaks. For example, use `gitleaks git --redact=100 --log-opts="--all" .` with complete local history and ensure the exact candidate commits are covered. Review scanner exclusions. Review tag objects and any LFS payloads separately. No partial or shallow history sign-off.
3. **Inspect supporting material.** Read rendered docs, example configurations, URL parameters, test fixtures, CI logs and release notes. Visually inspect every screenshot, including browser chrome, notifications and path labels. Check image metadata, archive contents, binary build paths, Docker build context, layers, labels, SBOM and provenance before sharing. Only use synthetic credentials, hosts, storage and jobs. Retain legally required notices.
4. **Resolve before sharing.** Remove sensitive material from all outgoing versions, including history, with the appropriate permission. A later deletion or ignore rule leaves earlier commits readable. Treat an already exposed secret as compromised. Alert the owner privately, arrange rotation and coordinate cleanup. Record only the reviewed revision, scope, redacted outcome and any open blockers. Verify that the approved refs still point to those exact revisions before pushing.

## Local rehearsal

Read [the Phase 12 audit](PRE-RELEASE.md). Verify D14–D17 and U11–U16. Require a reproducible build against the current source as well as consistent image labels and version output. Keep full licence texts in the image and beside distributed binaries. Check the [backup and recovery instructions](GUIDE.md#backup-and-recovery) with the actual installation method. Never promote a build with missing evidence.

Use `python3 -B scripts/release.py --suggest candidate` on a development build. Use `--suggest final` to see the base release, or `--suggest patch`, `feature` or `breaking` on a stable version. Suggestions are read-only. They never alter VERSION or grant publication authority. After a candidate, prepare the next candidate or final with a higher rank. Preserve the same development version between unreleased phases.

Use the [local rehearsal procedures](QUALIFICATION.md) to check a stopped backup, native and emulated binaries, two image archives and the local OCI index. Run metadata fixtures with `python3 -B -m unittest discover -s tests -p test_release.py`. A supplied previous tag must match the immediately preceding changelog entry. Each newer version must be dated on or after the one it follows. Docker version strings must fit 128 characters. The checker cannot detect an omitted remote release.

Before any publication, review dependency licences, produce checksums, an SBOM and provenance, verify the registry’s immutable version-tag settings and compare the multi-platform index digest promoted to latest. Never mark a cross-compiled binary as native runtime evidence.

Review the [security and accessibility findings](SECURITY-ACCESSIBILITY.md) on the candidate build. Require the three-engine suite, direct file and session tests, independent security review and hands-on assistive technology results. Keep credentials and test-only browser dependencies outside the release. Retain all [hardware gates](QUALIFICATION.md).

## Preparing installation files from 0.2 onwards

Keep the current development guide in [quickstart.md](quickstart.md). For the two-service profiles through 0.2.2, the renderer uses the earlier copy in `tests/fixtures/quickstart-0.2.2.md`. Both versions must match the reviewed local stack. The original published tags remain the reference for their screenshots and instructions.

Before a version change, render the proposed candidate and stable profiles in private directories outside the source tree. Check the setup and upgrade steps against the running UI, including a custom stack that can use only reader entries. Keep both development image references local. A full YAML template with a numbered image can switch a local build back to an older release.

For versions after 0.2.0, `scripts.docs.render` stages the [one-stack example](quickstart.md) for fresh installations. Check that the README and Hub copy match, that their one visible YAML block equals the generated `compose.yaml`, and that both image pins, setup route and linked downloads use the exact tag. Retain the older fixed-path examples and the offline builder as alternatives. Never paste the new stack over a running installation. Keep the public pages and their verified installation checks on the old profile until the replacement passes both platform checks.

Before tagging, render `scripts.docs.install_files` for the intended release version. Review the new offline Portainer page and both single-file examples in `docs/releases/<version>/`. Preserve the historical files. The reviewed local stack and original manual samples supply the templates. Update the inventory, source banner, guide and tests together. The release renderer includes the three files with the version-specific README, Hub text and Compose file. Verify their bytes, links, YAML and checksums from the exact published revision before using them on a public page. A prepared download does not mean an image is available. Keep the local builder for offline images.

## Prepare a release PR

1. Confirm scope and proposed number. Fetch and inspect the actual remote tags and registry versions. Check pending releases and the last known good digest. Never reuse or move a released version.
2. Set VERSION and add a section immediately below Unreleased. Format it as `## [0.1.0] - YYYY-MM-DD` using the real release date and at least one bullet. Include changes, known limits, breaking changes, security impact and migration or rollback steps. Retain all prior version sections in descending order. For local preparation, use the day the candidate was built. If the release date changes, update the heading and repeat verification on the final revision. Refresh the source README banner and recapture any screenshots showing the old version.
3. Run `python3 scripts/check.py`. In a release checkout, validate the proposed metadata, for example `python3 scripts/release.py --tag v0.1.1 --previous v0.1.0`. Omit `--previous` for the first release. A development VERSION must fail tag validation. The read-only CI workflow also checks the name of a pushed tag against that checkout. It can flag a bad tag after creation. It cannot prevent its creation or delete it. Run the preflight before tagging. The checker validates local text and the provided ordering only. It never reads remote state, creates tags or pushes.
4. Require passing CI, review, fresh-install and previous-release upgrade checks. Build candidate images without publishing. Check health, non-root permissions, read-only targets and migration safety. Exercise Linux AMD64 and ARM64, marking each native, emulated or build-only. Record limitations. Seek actual runtime evidence for each supported architecture.
5. Check the exact release commit, source version, changelog, binary output, labels and manifests for consistency. Identify the previous image digest, state backup and a tested recovery path.

## Publication is a separate operation

Only publish when the owner explicitly requests that release. A preparation request is not publication approval. Use an annotated, preferably signed Git tag on the reviewed main commit. Protect release tags and environment credentials. The release workflow must verify the exact tag, commit, main ancestry, CI status, version, previous history and absence of conflicting remote versions before writing. Serialize releases. Never publish from PRs, branch pushes or a development version.

Use minimally scoped registry access in a protected release job. Build once per platform, verify both candidates and publish one multi-platform index. Record immutable digests. Verify a fresh pull of the exact version and both platform entries. Create accurate release notes. Promote `latest` only to the same verified index digest of the newest approved non-prerelease, never for a candidate, older rerun, failed platform or partial release. Do not rebuild on promotion. A partial failure requires inspection of existing digests and recovery of the original release, never overwriting an existing version with different bytes.

The single-file examples and image inventory in `docs/releases/0.1.0/` belong to that specific release. Preserve the originals. Before replacing quick-start links, test the new version with one drive, two drives, a third mount, a missing path and an existing account. Check read-only binds, the helper digest and isolation, saved rules and history. Verify the public downloads against the reviewed files and compare the inventory with the release artifact. Use the same versioned links on GitHub and Docker Hub.

After release, start the next development version in a separate reviewed change. Do not rewrite published changelog sections to describe later fixes.

## GitHub Actions and Docker Hub

Stage in a fresh directory for each run. The upload includes the whole directory, so [D44](TESTING.md#021-phase-8) rejects a linked or nonempty destination. Keep the previous verified bundle intact for retries. Before approving publication, check the index, both architectures, checksums and installation pages against this run.

The [verification workflow](../.github/workflows/ci.yml) and [release workflow](../.github/workflows/release.yml) are separate. **Publishing is disabled by default.** Saving credentials alone does not enable writes. Leave all three repository variables below absent during preparation. The target is [nicxx2/diskbeacon](https://hub.docker.com/r/nicxx2/diskbeacon). An empty repository, a successful test or a tag in an unconfigured project does not enable writes.

| Event | Behaviour |
| --- | --- |
| Pull request or push to main | Run [fast checks](TESTING.md#current-baseline) with read-only access and no registry credentials |
| Sunday at 03:17 UTC or manual **DiskBeacon CI** run | Run the full suite without publishing, even if a tag is selected manually |
| Tag push | The release workflow calls verification once for the exact tag. Require matching metadata and the full suite before preparing a versioned bundle |
| Approved, protected new release tag with publishing enabled | Check the exact commit, release history and registry policy, publish the verified version and pull both platforms |
| Approved stable promotion with the separate option enabled | Point `latest` to the verified stable index by digest, then read both tags back |
| Release candidate, failed check, unprotected tag, forced move or deletion | Never promote. Only an eligible candidate can publish its own version |

For an extra rehearsal, select **Actions → DiskBeacon CI → Run workflow** on the reviewed branch. A normal push cannot cancel that run or the weekly checks. The release workflow always repeats the full suite on its own checkout before either approval. A green branch check alone cannot publish an image.

### One-time setup after owner approval

1. Complete [the privacy review](#privacy-before-any-push) before any repository import. Use the reviewed source ZIP. Review the final tag commit, workflow pins, release rights, changelog, security contact and hardware support. Seek independent review of workflows, packaging, release scripts and credentials. If the repository is already configured, inspect the existing rules before making changes.
2. Protect `main` and the `v*` tag namespace. Permit only designated release maintainers to create annotated tags on reviewed main history. Block tag changes and deletion. Keep a single publishing workflow and a single registry writer. Restrict changes to Actions settings and the release environments. The GitHub protected-ref flag alone cannot establish that the rules are strong enough.
3. In Docker Hub, verify **Specific tags are immutable** on the public image repository. Require this single [RE2 rule](https://docs.docker.com/docker-hub/repos/manage/hub-images/immutable-tags/). All-tags immutability would also freeze `latest`.

```text
^[0-9]+\.[0-9]+\.[0-9]+(-rc\.[1-9][0-9]*)?$
```

4. Create two protected GitHub environments named `dockerhub-version` and `dockerhub-latest`. Select **Tags** matching `v*` only, with no branches. Disable administrator bypass. Require a separate approval for each operation. In a solo project, select the owner as required reviewer and leave **Prevent self-review** off so the owner can approve a run they started. This gives one person two manual checkpoints. For independent approval, add a second trusted reviewer and enable **Prevent self-review**. If the required approval controls are unavailable, leave the corresponding switch unset.
5. The publisher signs in to both Docker Hub and the registry as the **`nicxx2` organization**. For each enabled environment, generate a separate expiring [organization access token](https://docs.docker.com/security/access-tokens/organization-access-tokens/) in Docker Home under **nicxx2 → Identity & auth → Access tokens**. A personal token requires the individual Docker ID and cannot be paired with this organization login.
   - Add only the `diskbeacon` repository. Grant **Image Push** (includes pull), **Repository Read** for the immutable tag policy and **Tag Read** for the empty repository check. See [Docker's scope reference](https://docs.docker.com/security/access-tokens/reference/). Leave delete, admin and organization-wide access off.
   - Save only the token value in the corresponding GitHub **environment secret** named `DOCKERHUB_TOKEN`. Candidates need only `dockerhub-version`. Configure a distinct token for `dockerhub-latest` before an approved stable promotion. Never place tokens in chat, workflows, repository variables, Compose or source. PR verification needs no Docker Hub secret.
   - If organization tokens are unavailable, stop and review the login design. Enabling OIDC in Docker alone cannot change an existing tagged workflow. Keep the existing tag and verified build.
6. Only once publishing is authorised, configure these **repository variables**. Keep the toggles absent until their individual checks and approvals are complete.

| Variable | Value | Effect |
| --- | --- | --- |
| `DISKBEACON_RELEASE_REPOSITORY` | `Nicxx2/diskbeacon` with exact GitHub casing | Binds jobs to the approved source |
| `DISKBEACON_RELEASE_TARGET` | `nicxx2/diskbeacon` | Enables the version job together with the source binding and environment approval |
| `DISKBEACON_PROMOTE_STABLE` | `approved` | Allows a separate approval for stable promotion. Leave unset for candidates and the first rehearsal |

### Before and after a release

- Treat approval as permission to execute the tagged workflow with its environment secret. Check the commit, workflow and scripts before each approval. The two organization tokens allow separate revocation. Neither limits the holder to a single tag. Only approve runs from trusted code.
- First run the hosted checks without credentials. Verify the runner supports isolated subordinate user and mount namespaces, Docker, the expected OCI export and the fixed client versions. An unavailable test blocks release. Keep all isolation checks intact.
- Use `python3 -B scripts/release.py --suggest candidate` locally. Set VERSION and the actual release notes by review. Use one protected, annotated Git tag such as `v0.1.0-rc.1` for the corresponding Docker tag `0.1.0-rc.1`. Never push a tag as a test. Authorise one version at a time. GitHub concurrency can replace pending runs. The shared release group does not cancel an active write.
- Review the verified artifact in the tag run before approval. It contains the OCI layout, checksums, CycloneDX inventory and version-specific installation copy. The index records the source commit and version. This is digest verification. Independent signed provenance remains a separate release requirement.
- Only a push creating a new protected tag can reach a writer. Actions verifies the exact commit, annotated tag and main ancestry on a full checkout. Every prior Git release tag must match the changelog and Docker version list, including candidates. Use this repository exclusively for DiskBeacon and retain all version tags. An abandoned release tag needs investigation before another release can proceed.
- The protected job checks [Docker Hub repository metadata](https://docs.docker.com/reference/api/hub/latest/operations/GetRepository/) and the [immutable settings](https://docs.docker.com/reference/api/hub/latest/schemas/immutable_tags_settings/) before writing. The first upload requires both Hub and the registry to report no tags. Immediately before a tag write, recheck policy, history, target and the stable version behind any existing `latest`. Conflicting or ambiguous responses stop the operation.
- Both platforms are built and verified once. Only content-addressed blobs and platform manifests precede the versioned index. After publishing, both architectures must pull from the public index by digest. Never promote a partial release, candidate or older delayed run. Before approving `latest`, record the old digest and review the new one. The registry offers no cross-system transaction. Prevent other writers, including manual edits to `latest`.
- After confirming an approved candidate or stable image on both platforms, check the rendered `README.md`, `DOCKERHUB.md`, short description, screenshots and `compose.yaml` in the artifact. Verify the links, use the copyable instructions on a disposable install and review the Hub rendering. Keep the public quick start pinned to an available version while preparing the next release. After verification, use the rendered pages and the matching `docs/releases/<version>/compose.yaml` for fresh installations. Check the pull command, banner and versioned links. Bump only the image tag in the repository’s single-drive `compose.yaml` to preserve existing deployments. Run `python3 -B scripts/docs.py` and the disposable smoke test. Descriptions and release notes are separate manual publication steps. No description update can rebuild or retag an image.

### Interrupted uploads and retries

If publication succeeded and a public pull failed, check the tag against the verified index digest first. A classic Docker image store can associate that digest with only one platform at a time. RC1 pulled both platforms on a single runner and reported `cannot overwrite digest` on the second pull. Keep the published version in place. Check each architecture on a fresh runner using the original index. Rerunning the tagged RC1 job repeats the original loop.

For subsequent releases the public pull matrix uses two separate hosted runners with no publishing credentials. Each checks the platform and version label. For a failed pull rerun only that matrix job after investigating the failure. Both checks must succeed before a stable promotion can request approval.

Stop and inspect the protected run, exact commit and registry digests before retrying. Keep the original artifact, checksums and verified digest privately beyond the 30-day artifact window. Prefer rerunning only failed jobs in the same run. A new build can have a different digest.

For a failed version job, compare the tag object and commit, the Actions ZIP digest and the OCI index digest with the original verification results. The ZIP and index have different digests. Check the registry for the candidate, both platforms and `latest`. If a retry is authorised, use **Re-run jobs → Re-run failed jobs** when only the version job failed. Review only `dockerhub-version` for a candidate. [GitHub reuses the original commit and successful job outputs](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs). Changing a script on main cannot repair an already tagged workflow. Keep the original tag in place.

The original RC1 publisher reports a generic failure. That message alone cannot identify a bad token. Later tooling identifies the operation and HTTP status where available. For authentication failures, verify that the environment secret contains only an active organization access token issued by `nicxx2` with the three repository scopes above. A masked value in a log shows only that a value was supplied. Never share credentials, raw responses or upload URLs. For timeouts, check whether the write took effect before deciding on a retry.

| Finding | Safe action |
| --- | --- |
| No version exists and both registry reads confirm absence | Retry with the verified bytes. Existing content-addressed blobs can be reused |
| Version already has the verified digest | Verify the two platform manifests and pull again. Skip the version write |
| Policy, identity, network or digest check failed | Stop and investigate. A denied or ambiguous lookup is never permission to publish |
| Version differs, artifact expired or original digest is lost | Never overwrite the tag. Recover the reviewed artifact or prepare a new version |
| Stable promotion interrupted | Check the previous and current digests. A matching `latest` is a no-op. A newer release, unknown pointer or conflicting lookup blocks promotion |

Disable future publishing by removing the target variable and suspending approvals. Revoke compromised credentials. Already dispatched registry writes can still finish.

## Recovery

Disable automation, preserve the current journal and back up application state before changes. Pin the last known good image by digest. Restore a compatible state backup if schema downgrade is unsafe. Verify the dashboard, configuration, mount identities and all outstanding holds in monitor-only mode before returning to automation. Avoid replaying an old journal into live clients. Issue a new patch release for a corrective build.

Reference material · [Semantic Versioning](https://semver.org/) · [Docker multi-platform builds](https://docs.docker.com/build/building/multi-platform/) · [GitHub Actions security guidance](https://docs.github.com/en/actions/reference/security/secure-use).
