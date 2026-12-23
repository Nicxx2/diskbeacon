# Contributing to DiskBeacon

A good change starts with a small example. A full temporary drive and an empty final drive make a useful test. Your real server configuration should stay on your machine.

## Start with the behaviour

- For a bug, describe what you saw, what you expected and how to reproduce it with fictional names and empty files. For an idea, explain who needs it and what they would do on a phone.
- Report security concerns through [the private process](SECURITY.md). Keep issue examples free of paths, credentials, personal metadata and real download details.
- Keep the storage dashboard useful on its own. Additional services require explicit selection and verification. Preserve manual pauses and seeding. Never automate deletion or movement of monitored files.

## Make and verify a change

Read [AGENTS.md](AGENTS.md) and [the test register](docs/TESTING.md). Use the [Linux development setup](docs/GUIDE.md#development). Run the baseline before editing. A small change should have a focused test that fails first, a passing example and an error case.

```sh
python3 -B scripts/check.py
```

Record what ran, what failed and anything you could not verify. Run the additional storage, client, browser or container checks for the area you touched. Keep tests isolated. Never provide a live client password to a test. Use synthetic data for every screenshot.

Update the user guide and **Unreleased** entries for visible changes. Keep the current development version until a release is approved. If you add or remove a source file, review that exact path in `scripts/source-files.txt`. Run the [privacy checklist](docs/RELEASES.md#privacy-before-any-push) before sharing.

## What to include for review

Explain the impact on existing installs, state, disk activity and failure recovery. Reference the regression IDs and mention upgrade steps. Include narrow and wide screenshots for visual changes. Keep generated binaries and local configuration out of the source tree.

Submit only material you have the right to contribute. Contributions to DiskBeacon are under [Apache License 2.0](LICENSE) unless expressly agreed otherwise. Retain all [third-party notices](THIRD_PARTY_NOTICES.txt) and explain any new dependency.
