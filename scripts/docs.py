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


BADGES = (
    "https://img.shields.io/docker/pulls/nicxx2/diskbeacon",
    "https://img.shields.io/badge/license-Apache--2.0-blue",
    "https://img.shields.io/github/stars/Nicxx2/diskbeacon",
)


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
    command = ("-pair-code" if '"-setup-volume"' in template else "-data /data/state -setup-code")
    if "docker compose exec diskbeacon /diskbeacon " + command not in markdown:
        raise ValueError("missing setup command")


def hub_template(root):
    template = (root/"compose.hub.yaml").read_text()
    if template.count("    image: " + IMAGE + ":" + PIN + "\n") != 1 or template.count("    pull_policy: missing\n") != 1:
        raise ValueError("Hub template requires a version and pull_policy: missing")
    return template


def banner(version):
    label = "Release candidate" if "-rc." in version else "Release"
    return f"> **{label} {version}**"


def manual_pin(root, yaml):
    """Preserve existing single-drive projects when the public installer changes."""
    tags = re.findall(r"^    image: " + re.escape(IMAGE) + r":(\S+)$", yaml, re.M)
    if len(tags) != 1:
        raise ValueError("Pin a single DiskBeacon image")
    version = release.tag_version("v"+tags[0])
    if version not in dict(release.HEADING.findall((root/"CHANGELOG.md").read_text())):
        raise ValueError("No release notes for the public image")
    if yaml != hub_template(root).replace(PIN, version):
        raise ValueError("Only the Hub version placeholder may differ from compose.yaml")
    return version


def legacy_install(root, pages):
    """Validate the frozen fixed-path installer used for historical release renders."""
    yaml = (pages/"compose.yaml").read_text()
    version = manual_pin(root, yaml)
    for name in ("README.md", "DOCKERHUB.md"):
        page = (pages/name).read_text()
        check_compose(page, yaml)
        if release.rank(version) >= release.rank("0.2.0-rc.1") and pin_downloads(page, version, REPOSITORY) != page:
            raise ValueError(f"{name} must link to the published installers for {version}")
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


def public_install(root):
    """Validate the released two-service profile independently of the next VERSION."""
    version = manual_pin(root, (root/"compose.yaml").read_text())
    if "-rc." in version or release.rank(version) <= release.rank("0.2.0"):
        raise ValueError("The fresh-install stack requires a verified stable version")
    folder = root/"docs/releases"/version
    stack = (folder/"compose.yaml").read_text()
    pin = IMAGE+":"+version
    body = (root/"README.md").read_text()
    if body != (root/"DOCKERHUB.md").read_text():
        raise ValueError("Keep both installation pages identical")
    check_compose(body, stack)
    if (stack.count("    image: "+pin+"\n") != 2 or stack.count("    pull_policy: missing\n") != 2
            or "${" in stack or '"-setup-volume", "/pairing/private"' not in stack):
        raise ValueError("Check both published image pins and the private setup volume")
    if body.count(banner(version)) != 1 or any(term in body for term in (
            "diskbeacon:local", "docker build ", "pull_policy: never", IMAGE+":latest", "DISKBEACON_VERSION", "BEACON_STORAGE")):
        raise ValueError("Review fresh-install label and image")
    lines = body.splitlines()
    for line in ("docker pull "+pin, "docker compose config -q", "docker compose up -d --wait",
                 "docker compose exec diskbeacon /diskbeacon -pair-code"):
        if lines.count(line) != 1:
            raise ValueError("Missing or repeated fresh-install step")
    raw = f"https://raw.githubusercontent.com/{REPOSITORY}/v{version}/"
    ref = f"https://github.com/{REPOSITORY}/blob/v{version}/"
    download = f"https://github.com/{REPOSITORY}/raw/v{version}/docs/releases/{version}/"
    links = re.findall(r"\]\(([^)]+)\)", body)
    for link in links:
        if link != "http://127.0.0.1:18787" and not link.startswith((raw, ref, download)):
            raise ValueError("Review published installation link")
    for name in ("portainer.html", "compose.one-drive.yaml", "compose.two-drives.yaml"):
        if links.count(download+name) != 1 or not (folder/name).is_file():
            raise ValueError("Check manual downloads against the public tag")
    if ref+"docs/GUIDE.md" not in links or raw+"docs/screenshots/overview.png" not in links:
        raise ValueError("Missing guide or screenshot")
    return version, stack


def install_files(root, version):
    """Derive the public profile from the tested local stack. Only change the image and pull policy."""
    release.tag_version("v"+version)
    pin = IMAGE+":"+version
    raw = (root/"compose.portainer.yaml").read_text()
    html = (root/"docs/portainer.html").read_text()
    m = re.search(r"^const template=(.*);$", html, re.M)
    if not m or json.loads(m[1]) != raw or raw.count("    image: diskbeacon:local\n") != 2 or raw.count("    pull_policy: never\n") != 2:
        raise ValueError("Check both local Portainer images against the offline builder")
    if release.rank(version) <= release.rank("0.3.0"):
        html = (root/"tests/fixtures/portainer-0.3.0.html").read_text()
        m = re.search(r"^const template=(.*);$", html, re.M)
        if not m or json.loads(m[1]) != raw:
            raise ValueError("Check archived Portainer images against the offline builder")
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


def pin_downloads(body, version, repository):
    """Keep each installer link on the same release as its image."""
    folder = f"https://github.com/{repository}/raw/v{version}/docs/releases/{version}/"
    # Keep the reviewed instructions in the two public pages. Replacing the
    # whole introduction used to lose setup steps and expose manual YAML.
    if body.count("## Portainer\n") != 1:
        raise ValueError("Check the Portainer heading")
    for name in ("portainer.html", "compose.one-drive.yaml", "compose.two-drives.yaml"):
        url = r"https://github\.com/[^/\s]+/[^/\s]+/raw/[^/\s]+/docs/releases/[^/\s]+/" + re.escape(name) + r"(?=\))"
        body, count = re.subn(url, folder + name, body)
        if count != 1:
            raise ValueError(f"Expected one download link for {name}")
    return body


def release_page(body, version, repository):
    body = pin_downloads(body, version, repository)
    return re.sub(r"^> \*\*(?:Candidate source|Source) .*\n\n", "", body, flags=re.M)


def check_repository(repository):
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9_][a-zA-Z0-9_.-]*", repository):
        raise ValueError("Invalid source repository")


def quickstart(root, version=None):
    """Use one reviewed stack. Only release builds may replace the local pins."""
    local = (root/"compose.quickstart.yaml").read_text()
    # Older profiles use the original instructions. Keep checking both copies
    # against the same stack so editing the new guide cannot change a past pin.
    historical = version is not None and release.rank(version) <= release.rank("0.2.2")
    template = "tests/fixtures/quickstart-0.2.2.md" if historical else "docs/quickstart.md"
    if version and not historical and release.rank(version) <= release.rank("0.3.0"):
        template = "tests/fixtures/quickstart-0.3.0.md"
    page = (root/template).read_text()
    blocks = re.findall(r"^```yaml\n(.*?)^```$", page, re.M | re.S)
    if blocks != [local] or local.count("    image: diskbeacon:local\n") != 2 or local.count("    pull_policy: never\n") != 2:
        raise ValueError("Check the two-service quick start against the local stack")
    intro = page.split("```yaml")[0]
    for warning in ("Already installed?", "Trusted LAN only", "IPv6", "/mnt", "/media", "/srv", "18787", "administrators"):
        if warning not in intro:
            raise ValueError("Missing quick-start prerequisite")
    for step in ("private/setup.txt", "Use file", "15 minutes", "65532:65532", "Monitor selected",
                 "docker compose exec diskbeacon /diskbeacon -pair-code", "Connections"):
        if step not in page:
            raise ValueError("Missing quick-start step")
    if "<details" in intro or page.count("> **Local preview**") != 1:
        raise ValueError("Keep the stack visible and identify the local build")
    shots = re.findall(r"!\[[^\]]+\]\(([^)]+)\)", page)
    gallery = ["overview", "choose-drives", "folders"]
    if not historical:
        gallery.extend(["rules", "phone"])
        for step in ("Decide later", "Low-space warnings", "Choose folders", "Manage shared folders",
                     "Copy full YAML", "same stack", "reader → volumes"):
            if step not in page:
                raise ValueError("Missing drive selection or shared-folder instructions")
    if shots != ["screenshots/"+name+".png" for name in gallery]:
        raise ValueError("Review the quick-start screenshots")
    if page.count("<!-- pinned manual downloads -->") != 1:
        raise ValueError("Keep manual downloads together")
    for link in re.findall(r"\]\(([^)]+)\)", page):
        if link == "http://127.0.0.1:18787":
            continue
        path, _, anchor = link.partition("#")
        asset = (root/"docs"/path).resolve()
        if not asset.is_relative_to(root.resolve()) or not asset.is_file():
            raise ValueError("Missing quick-start link")
        if path in shots and not asset.read_bytes().startswith(b"\x89PNG\r\n\x1a\n"):
            raise ValueError("Invalid quick-start screenshot")
        if anchor and anchor not in {re.sub(r"[^a-z0-9 -]", "", h.lower()).replace(" ", "-")
                                     for h in re.findall(r"^#+ (.+)$", asset.read_text(), re.M)}:
            raise ValueError("Missing quick-start section")
    if version is None:
        return page, local
    release.tag_version("v"+version)
    if release.rank(version) <= release.rank("0.2.0"):
        raise ValueError("The old image cannot use the new setup volume")
    stack = local.removeprefix("# Local development only. Build diskbeacon:local on this endpoint first.\n")
    stack = stack.replace("image: diskbeacon:local", "image: "+IMAGE+":"+version)
    stack = stack.replace("pull_policy: never", "pull_policy: missing")
    return page.replace(local, stack), stack


def render(destination, version, repository, root=ROOT):
    """Stage the matching installer offline. Published pages stay on the verified pin."""
    # Keep the older installer and all of its checks for existing releases.
    if release.rank(version) <= release.rank("0.2.0"):
        return render_legacy(destination, version, repository, root)
    check_repository(repository)
    body, stack = quickstart(root, version)
    ref = f"https://github.com/{repository}/blob/v{version}"
    raw = f"https://raw.githubusercontent.com/{repository}/v{version}"
    folder = f"https://github.com/{repository}/raw/v{version}/docs/releases/{version}"
    files = install_files(root, version)
    body = re.sub(r"^> \*\*Local preview\*\*.*$", banner(version)+" · Fresh installations only.", body, flags=re.M)
    if release.rank(version) >= release.rank("0.3.0-rc.1"):
        badges = " ".join(f'<img src="{url}" alt="{text}">' for url, text in
                          zip(BADGES, ("Docker pulls", "Apache 2.0 licence", "GitHub stars"), strict=True))
        body = body.replace("# DiskBeacon\n", "# DiskBeacon\n\n"+badges+"\n", 1)
    body = body.replace("](TASKER.md)", "]("+ref+"/docs/TASKER.md)")
    body = body.replace("](screenshots/", "]("+raw+"/docs/screenshots/")
    body = body.replace("](../CHANGELOG.md)", "]("+ref+"/CHANGELOG.md)")
    body = re.sub(r"\]\((GUIDE|PROTECTION)\.md", r"]("+ref+r"/docs/\1.md", body)
    body = body.replace("](portainer.html)", "]("+folder+"/portainer.html)")
    manual = ("[One drive]("+folder+"/compose.one-drive.yaml) · [Two drives]("+folder+"/compose.two-drives.yaml)"
              "\n\nTo pull this exact image separately\n\n```sh\ndocker pull "+IMAGE+":"+version+"\n```")
    body = body.replace("<!-- pinned manual downloads -->", manual)
    if any(v in body for v in ("diskbeacon:local", "pull_policy: never", "BEACON_STORAGE", "Local preview")) or (
            any(body.count(folder+"/"+name+")") != 1 for name in files) or
            not all(link.startswith(("https://", "http://127.0.0.1:18787")) for link in re.findall(r"\]\(([^)]+)\)", body))):
        raise ValueError("Review pinned installer links and image")
    check_lengths({"DOCKERHUB.md":body.encode(), "dockerhub-short.txt":(root/"dockerhub-short.txt").read_bytes()})
    files.update({"README.md":body, "DOCKERHUB.md":body, "compose.yaml":stack,
                  "dockerhub-short.txt":(root/"dockerhub-short.txt").read_text()})
    for name, text in files.items():
        (destination/name).write_text(text)


def render_legacy(destination, version, repository, root=ROOT):
    """Produce release-specific copy from the reviewed templates. No remote writes."""
    release.tag_version("v"+version)
    check_repository(repository)
    legacy = root/"tests/fixtures/manual"
    current, _ = legacy_install(root, legacy)
    yaml = hub_template(root).replace(PIN, version)
    ref = f"https://github.com/{repository}/blob/v{version}"
    raw = f"https://raw.githubusercontent.com/{repository}/v{version}"
    pages = {"compose.yaml": yaml, "dockerhub-short.txt": (root/"dockerhub-short.txt").read_text()}
    discovery = release.rank(version) >= release.rank("0.2.0-rc.1")
    if discovery:
        pages.update(install_files(root, version))
    for name in ("README.md", "DOCKERHUB.md"):
        body = (legacy/name).read_text().replace(IMAGE+":"+current, IMAGE+":"+version)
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


def candidate_note(body, candidate, version):
    label = "Candidate source" if "-rc." in candidate else "Source"
    notice = f"> **{label} {candidate}** · The stack below installs the verified stable release.\n\n"
    body = body.replace(banner(version), notice+banner(version), 1)
    if release.rank(candidate) >= release.rank("0.4.0-rc.1") > release.rank(version):
        scope = "Candidate source only" if "-rc." in candidate else "Source package"
        body += f"""
<details>
<summary>Optional Android sounds for ntfy · {scope}</summary>

Group topics by sound, set quiet hours and choose a morning reminder. The experimental Tasker project runs on your phone. In this source package, read `docs/TASKER.md` before importing `extras/ntfy_Sound_Manager.prj.xml`. Test with a spare subscription first.

</details>
"""
    return body


def check(root=ROOT):
    candidate = release.check(root=root)
    quickstart(root)
    if release.rank(candidate)[3] != 0 and release.rank(candidate) >= release.rank("0.2.0-rc.1"):
        installers = install_files(root, candidate)
        if release.rank(candidate) > release.rank("0.2.0"):
            installers["compose.yaml"] = quickstart(root, candidate)[1]
        for name, body in installers.items():
            if (root/"docs/releases"/candidate/name).read_bytes() != body.encode():
                raise ValueError("Regenerate and inspect the release installer")
    discovery_template((root/"docs/GUIDE.md").read_text())
    version, yaml = public_install(root)
    legacy_install(root, root/"tests/fixtures/manual")
    if release.rank(candidate)[3] != 0:
        import tempfile
        if release.rank(version) > release.rank(candidate):
            raise ValueError("Public release is newer than the source")
        with tempfile.TemporaryDirectory() as work:
            folder = Path(work)
            render(folder, version, REPOSITORY, root)
            for name in ("README.md", "DOCKERHUB.md"):
                expected = (folder/name).read_text()
                if version != candidate:
                    expected = candidate_note(expected, candidate, version)
                if expected.encode() != (root/name).read_bytes():
                    raise ValueError("Public pages differ from the stable release render")
            if (folder/"compose.yaml").read_text() != yaml:
                raise ValueError("Check the stable release stack against the templates")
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
    prefix = f"https://raw.githubusercontent.com/{REPOSITORY}/v{version}/"
    if release.rank(version) >= release.rank("0.3.0-rc.1"):
        if tuple(assets[:len(BADGES)]) != BADGES:
            raise ValueError("Check the exact public project badges")
        assets = assets[len(BADGES):]
    if not all(name.startswith(prefix+"docs/screenshots/") for name in assets):
        raise ValueError("Pin screenshots to the public release")
    assets = [name.removeprefix(prefix) for name in assets]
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
