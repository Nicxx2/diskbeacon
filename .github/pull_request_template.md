## What changes for the operator?

Describe the behaviour before and after. Link the roadmap slice or issue.

## Public privacy review

- [ ] Completed the [local pre-push review](../docs/RELEASES.md#privacy-before-any-push) before sharing. Checked the staged files, outgoing history, identities, screenshots, logs and artefacts. No raw scanner reports or sensitive examples in this PR.

## Evidence

- [ ] Added or updated tests. Include regression IDs and the original failure for fixes.
- [ ] Ran `python3 scripts/check.py` and the relevant integration and UI checks.
- [ ] Recorded commands, results, environment and anything still unverified below.
- [ ] Checked storage-only mode, existing settings and upgrade impact.
- [ ] Checked I/O, idle cost, data access, secrets and failure behaviour where applicable.
- [ ] Updated user docs and Unreleased entries for visible changes.
- [ ] Checked README screenshots and captions against this UI, both Compose snippets against compose.yaml, Docker Hub description limits and any migration notes.

| Check | Result and evidence |
| --- | --- |
| Baseline and final | |
| Affected scenarios | |
| Containers and architectures | |
| Skips, risks and follow-up | |

- [ ] Kept earlier regression IDs, added a reproduction and checked safety on failure and restart.
- [ ] Confirmed this change grants no additional control after upgrade.

## Release impact

State none, patch, minor or breaking. Describe migration and rollback if needed. No tag or publication is implied by this PR.
