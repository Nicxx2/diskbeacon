"""D05. Verify reader-facing installation material offline."""
from pathlib import Path
import json
import re

if __package__:
    from . import release
    from .registry import IMAGE
else:
    import release
    from registry import IMAGE

REPOSITORY = "Nicxx2/diskbeacon"
PIN = "${DISKBEACON_VERSION:?Set DISKBEACON_VERSION to a published version}"

ROOT = Path(__file__).resolve().parents[1]
# Use UTF-8 bytes including trailing newlines, stricter than character counts.
LIMITS = {"dockerhub-short.txt": 100, "DOCKERHUB.md": 25_000}


def check_lengths(files):
    for name, limit in LIMITS.items():
        raw = files[name]
        if not raw.strip() or len(raw) > limit:
            raise ValueError(f"{name} must be 1 to {limit} bytes, found {len(raw)}")
        if name.endswith(".txt") and len(raw.splitlines()) != 1:
            raise ValueError("Docker Hub short description must fit on one line")


def check_compose(markdown, template):
    blocks = re.findall(r"^```yaml\n(.*?)^```$", markdown, re.M | re.S)
    if blocks != [template]:
        raise ValueError("copy the complete compose.yaml verbatim in one YAML block")
    if "docker compose exec diskbeacon /diskbeacon -data /data/state -setup-code" not in markdown:
        raise ValueError("missing setup command")


def hub_template(root):
    template = (root/"compose.hub.yaml").read_text()
    if template.count("    image: " + IMAGE + ":" + PIN + "\n") != 1 or template.count("    pull_policy: missing\n") != 1:
        raise ValueError("Hub template requires a version and pull_policy: missing")
    return template


def banner(version):
    label = "Release candidate" if "-rc." in version else "Release"
    return f"> **{label} {version}**"


def public_install(root):
    """The public pin stays on the last verified image during release preparation."""
    yaml = (root/"compose.yaml").read_text()
    tags = re.findall(r"^    image: " + re.escape(IMAGE) + r":(\S+)$", yaml, re.M)
    if len(tags) != 1:
        raise ValueError("Pin a single DiskBeacon image")
    version = release.tag_version("v"+tags[0])
    if version not in dict(release.HEADING.findall((root/"CHANGELOG.md").read_text())):
        raise ValueError("No release notes for the public image")
    if yaml != hub_template(root).replace(PIN, version):
        raise ValueError("Only the Hub version placeholder may differ from compose.yaml")
    for name in ("README.md", "DOCKERHUB.md"):
        page = (root/name).read_text()
        check_compose(page, yaml)
        lines = page.splitlines()
        for line in (f"docker pull {IMAGE}:{version}", "BEACON_STORAGE=/srv/archive",
                     "docker compose config -q", "docker compose pull diskbeacon", "docker compose up -d --wait",
                     "docker compose exec diskbeacon /diskbeacon -data /data/state -setup-code"):
            if lines.count(line) != 1:
                raise ValueError(f"{name} missing or repeated quick-start step: {line}")
        if page.count(banner(version)) != 1 or any(term in page for term in (
                "diskbeacon:local", "docker build ", "pull_policy: never", IMAGE+":latest", "DISKBEACON_VERSION")):
            raise ValueError(f"Review {name} image and version")
        if name == "DOCKERHUB.md":
            links = re.findall(r"\]\(([^)]+)\)", page)
            raw = f"https://raw.githubusercontent.com/{REPOSITORY}/v{version}"
            ref = f"https://github.com/{REPOSITORY}/blob/v{version}"
            if raw+"/docs/screenshots/overview.png" not in links or ref+"/docs/GUIDE.md" not in links:
                raise ValueError("Missing versioned Hub screenshot or guide")
            for link in links:
                if (not link.startswith(("https://", "http://127.0.0.1:8787"))
                        or ("raw.githubusercontent.com/" in link and not link.startswith(raw+"/"))
                        or ("/blob/" in link and not link.startswith(ref+"/"))):
                    raise ValueError("Review Hub screenshot and documentation links")
    return version, yaml


def install_files(root, version):
    """Derive the public profile from the tested local stack. Only change the image and pull policy."""
    release.tag_version("v"+version)
    pin = IMAGE+":"+version
    raw = (root/"compose.portainer.yaml").read_text()
    html = (root/"docs/portainer.html").read_text()
    m = re.search(r"^const template=(.*);$", html, re.M)
    if not m or json.loads(m[1]) != raw or raw.count("    image: diskbeacon:local\n") != 2 or raw.count("    pull_policy: never\n") != 2:
        raise ValueError("Check both local Portainer images against the offline builder")
    source = raw.replace("development build", version).replace("diskbeacon:local", pin)
    source = source.replace("pull_policy: never", "pull_policy: missing")
    page = html[:m.start(1)] + json.dumps(source) + html[m.end(1):]
    page = page.replace("<b>diskbeacon:local</b> already built", "<b>"+pin+"</b> after verifying the tag on Docker Hub")
    page = page.replace("<small>Local preview</small>", f"<small>{version}</small>")
    if "diskbeacon:local" in page or "pull_policy: never" in page or page.count(pin) != 4:
        raise ValueError("Check the release builder and its two image pins")
    files = {"portainer.html": page}
    for name in ("compose.one-drive.yaml", "compose.two-drives.yaml"):
        old = (root/"docs/releases/0.1.0"/name).read_text()
        if old.count("    image: "+IMAGE+":0.1.0\n") != 1:
            raise ValueError("Check the one-file Compose example")
        files[name] = old.replace(IMAGE+":0.1.0", pin)
    return files


def release_page(body, version, repository):
    """Keep the live quick start usable while preparing the next release offline."""
    folder = f"https://github.com/{repository}/raw/v{version}/docs/releases/{version}/"
    body, count = re.subn(r"https://github\.com/[^/]+/[^/]+/raw/[^/]+/docs/releases/[^/]+/(compose\.(?:one-drive|two-drives)\.yaml)",
                          lambda m: folder+m[1], body)
    if count != 2 or "## Portainer\n" not in body:
        raise ValueError("Check the two download links and Portainer section")
    body = re.sub(r"download one of the \*\*[^*]+\*\* examples", f"download one of the **{version}** examples", body)
    body = re.sub(r"^> \*\*(?:Candidate source|Source) .*\n\n", "", body, flags=re.M)
    intro = f"""**New Linux stack?** [Download the offline setup page]({folder}portainer.html). Open the saved file in your browser and keep it open until you finish.

1. To open DiskBeacon on your phone, choose **On my trusted home network**. This publishes unencrypted HTTP on all interfaces. On shared networks, keep the default and use an SSH tunnel.
2. Share only existing, trusted storage folders. For system capacity alone, uncheck all three. Choose **Copy stack YAML**, paste into **Stacks → Add stack → Web editor** and deploy.
3. Open DiskBeacon on port **18787**. Copy the private code from the same setup page, create your account and select drives. Warnings are optional. New mounts under shared folders can appear automatically.
4. Use **Connections** for ntfy, qBittorrent or SABnzbd. Download control requires separately verified mappings. The setup page never grants those rights.

For upgrades keep your project, state and configuration. Back up while stopped. Use the existing installation method.

### Alternative · Manual single-drive stack

Use the following steps only for the single-drive Compose example. Skip them if you used the offline setup page.

"""
    # A pinned public page may already contain the previous release's setup steps.
    heading = "## Portainer\n\n"
    if body.count(heading) != 1:
        raise ValueError("Check the Portainer heading")
    before, after = body.split(heading)
    if after.startswith("**New Linux stack?**"):
        end = "Skip them if you used the offline setup page.\n\n"
        if after.count(end) != 1:
            raise ValueError("Check the end of the Portainer installation steps")
        after = after.split(end, 1)[1]
    body = before + heading + intro + after
    body = re.sub(r"^You can use ntfy even if .*", "Choose **Connections → Add connection → ntfy**. Select drives and events, test the connection, send one test notification and save.", body, flags=re.M)
    body = body.replace("For custom layouts or notifications,", "For deployment-managed connections or custom layouts,")
    return body


def render(destination, version, repository, root=ROOT):
    """Produce release-specific copy from the reviewed templates. No remote writes."""
    release.tag_version("v"+version)
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9_][a-zA-Z0-9_.-]*", repository):
        raise ValueError("Invalid source repository")
    current, _ = public_install(root)
    yaml = hub_template(root).replace(PIN, version)
    ref = f"https://github.com/{repository}/blob/v{version}"
    raw = f"https://raw.githubusercontent.com/{repository}/v{version}"
    pages = {"compose.yaml": yaml, "dockerhub-short.txt": (root/"dockerhub-short.txt").read_text()}
    discovery = release.rank(version) >= release.rank("0.2.0-rc.1")
    if discovery:
        pages.update(install_files(root, version))
    for name in ("README.md", "DOCKERHUB.md"):
        body = (root/name).read_text().replace(IMAGE+":"+current, IMAGE+":"+version)
        body = body.replace(banner(current), banner(version))
        if discovery:
            body = release_page(body, version, repository)
        if name == "DOCKERHUB.md":
            body = body.replace(f"https://raw.githubusercontent.com/{REPOSITORY}/v{current}/", raw+"/")
            body = body.replace(f"https://github.com/{REPOSITORY}/blob/v{current}/", ref+"/")
            body = body.replace(f"](https://github.com/{REPOSITORY})", f"](https://github.com/{repository})")
        else:
            # The standalone README ships without the source tree. Pin local
            # assets and documents to the tag, keeping fragments and URLs intact.
            def pinned(match):
                prefix, path = match.groups()
                base = raw if path.endswith((".png", ".svg")) else ref
                return f"{prefix}{base}/{path}"

            body = re.sub(r'(\]\(|(?:src|href)=")(?!https?://|#)([^"\s)]+)', pinned, body)
        check_compose(body, yaml)
        pages[name] = body
    check_lengths({k: pages[k].encode() for k in LIMITS})
    for name, body in pages.items():
        (destination/name).write_text(body)


def discovery_template(guide):
    examples = [block for block in re.findall(r"^```yaml\n(.*?)^```$", guide, re.M | re.S)
                if "-discover-root" in block]
    if len(examples) != 1:
        raise ValueError("Provide one local discovery example")
    example = examples[0]
    for line in ('image: diskbeacon:local', 'pull_policy: never', 'user: "65532:65532"',
                 'cap_drop: [ALL]', 'security_opt: ["no-new-privileges:true"]',
                 'ports: ["127.0.0.1:8787:8787"]', 'source: /srv/disks', 'target: /storage',
                 'create_host_path: false', '- state:/data', '{"Server":"Home NAS","Volumes":[]}'):
        if [s.strip() for s in example.splitlines()].count(line) != 1:
            raise ValueError("Review private discovery example")
    if (example.count("read_only: true") != 2 or example.count("type: bind") != 1 or
            '"-discover-root", "/storage"]' not in example or
            any(term in example for term in ("privileged:", "docker.sock", "cap_add:", "propagation:", "pid:"))):
        raise ValueError("Review discovery permissions")
    return example


def check(root=ROOT):
    candidate = release.check(root=root)
    if release.rank(candidate)[3] != 0 and release.rank(candidate) >= release.rank("0.2.0-rc.1"):
        for name, body in install_files(root, candidate).items():
            if (root/"docs/releases"/candidate/name).read_bytes() != body.encode():
                raise ValueError("Regenerate and inspect the release installer")
    discovery_template((root/"docs/GUIDE.md").read_text())
    _, yaml = public_install(root)
    files = {name: (root / name).read_bytes() for name in LIMITS}
    check_lengths(files)
    env = (root / ".env.example").read_text()
    if not re.search(r"^BEACON_STORAGE=/[^/\n]", env, re.M):
        raise ValueError("provide a non-root sample storage path")
    if re.search(r"(?:PASSWORD|SECRET|TOKEN|ADMIN_KEY)\s*[:=]", env + yaml, re.I):
        raise ValueError("keep passwords and codes out of Compose and .env")
    readme = (root / "README.md").read_text()
    assets = re.findall(r'<img\b[^>]*\bsrc="([^"]+)"', readme)
    assets += re.findall(r"!\[[^\]]+\]\(([^)]+)\)", readme)
    for name in assets:
        path = (root / name).resolve()
        if not path.is_relative_to(root.resolve()) or not path.is_file():
            raise ValueError(f"missing local README image {name}")
        if path.suffix == ".png" and not path.read_bytes().startswith(b"\x89PNG\r\n\x1a\n"):
            raise ValueError(f"invalid PNG {name}")
    if len({s for s in assets if s.startswith("docs/screenshots/")}) < 2:
        raise ValueError("include the dashboard and a second product screenshot")
    print("Compose examples and README images passed.", *(
        f"{name} {len(files[name])}/{limit} bytes." for name, limit in LIMITS.items()))


if __name__ == "__main__":
    check()
