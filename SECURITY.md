# Reporting a security issue

Report issues against the exact DiskBeacon image version or source revision you use. Include the image digest if available. Use [GitHub’s private vulnerability reporting form](https://github.com/Nicxx2/diskbeacon/security/advisories/new) for confidential reports.

## Report privately

If you find a way to access another administrator’s data, escape a configured folder, expose a credential or send an unauthorised download command, keep the details private.

1. If the official project page offers **Security → Report a vulnerability**, use that private form. Otherwise use a verified private channel to the maintainer. If neither exists, request a private contact without disclosing details.
2. Include the version, installation method, affected feature, expected behaviour and impact. Use the smallest reproduction possible on disposable data you control.
3. Replace real addresses, paths, topic names and jobs with fictional values. Never send a setup code, password, cookie, secret file, database, backup, torrent or NZB. A full compose configuration or terminal recording can disclose these too.

Please keep reports out of public issues, discussions and pull requests. Wait for a coordinated fix before posting reproduction details.

## If you suspect exposure

- Restrict access to the dashboard. Use **Disable all** if you suspect unintended download actions, then inspect each client. An already dispatched command cannot be recalled.
- Rotate exposed credentials at the affected service. Retest and save connections only after you verify the endpoint and queue. Reset an exposed administrator password using the [stopped-service procedure](docs/GUIDE.md#password-recovery).
- Preserve local evidence privately. If the wrong state volume is mounted, stop and inspect it before creating an account or restoring a backup.

## Deployment boundaries

Use the default loopback binding and authenticated dashboard. Use an SSH tunnel or a trusted HTTPS endpoint for remote access. The health endpoint is only a process check. Keep state, configuration and secrets separate from monitored storage. Use one controller for any shared storage budget. See [the security review](docs/SECURITY-ACCESSIBILITY.md) and [download protection limits](docs/PROTECTION.md).
