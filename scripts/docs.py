"""D05. Verify reader-facing installation material offline."""
from pathlib import Path
import re

if __package__:
    from . import release
    from .registry import IMAGE
else:
    import release
    from registry import IMAGE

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
    local = (root / "compose.yaml").read_text()
    expected = local.replace("image: diskbeacon:local", "image: " + IMAGE + ":" + PIN).replace(
        "pull_policy: never", "pull_policy: missing")
    if (expected.count(IMAGE+":"+PIN) != 1 or expected.count("pull_policy: missing") != 1
            or (root/"compose.hub.yaml").read_text() != expected):
        raise ValueError("Hub template drift. Only the image and pull policy may change")
    return expected


def render(destination, version, repository, root=ROOT):
    """Produce release-specific copy from the reviewed templates. No remote writes."""
    release.tag_version("v"+version)
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9_][a-zA-Z0-9_.-]*", repository):
        raise ValueError("Invalid source repository")
    local = (root/"compose.yaml").read_text()
    yaml = hub_template(root).replace(PIN, version)
    label = "Release candidate" if "-rc." in version else "Release"
    ref = f"https://github.com/{repository}/blob/v{version}"
    raw = f"https://raw.githubusercontent.com/{repository}/v{version}"
    install = (f"**{label} {version}** · Linux AMD64 and ARM64 · "
               f"[{IMAGE}](https://hub.docker.com/r/{IMAGE})\n\n"
               "Use a recent Docker Compose v2. Save the example below as `compose.yaml`.")
    pages = {"compose.yaml": yaml, "dockerhub-short.txt": (root/"dockerhub-short.txt").read_text()}
    for name in ("README.md", "DOCKERHUB.md"):
        source = (root/name).read_text()
        check_compose(source, local)
        body, count = re.subn(r"<!-- source-start -->.*?<!-- source-end -->", install, source, flags=re.S)
        body = body.replace(local, yaml).replace("Use the supplied `compose.yaml` or copy it here.\n\n", "")
        body = body.replace("Build `diskbeacon:local` on the same Docker engine first. ", "")
        body = body.replace(" Leave automatic image pulling off for this private build.", "")
        if count != 1 or any(term in body for term in ("diskbeacon:local", "docker build ", "pull_policy: never")):
            raise ValueError("Review release install copy")
        if name == "DOCKERHUB.md":
            body = body.replace("## Quick start with Docker Compose",
                                f"![DiskBeacon dashboard]({raw}/docs/screenshots/overview.png)\n\n"
                                f"[Setup and upgrades]({ref}/docs/GUIDE.md) · "
                                f"[Download protection]({ref}/docs/PROTECTION.md)\n\n"
                                "## Quick start with Docker Compose")
        else:
            body, banners = re.subn(r"^> \*\*[^*\n]+ · Build from source\*\*", f"> **{label} {version}**",
                                     body, flags=re.M)
            if banners != 1:
                raise ValueError("Review release README version banner")
            body = body.replace("Docker Hub draft", "Docker Hub")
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


def check(root=ROOT):
    hub_template(root)
    files = {name: (root / name).read_bytes() for name in LIMITS}
    check_lengths(files)
    yaml = (root / "compose.yaml").read_text()
    for name in ("README.md", "DOCKERHUB.md"):
        try:
            check_compose((root / name).read_text(), yaml)
        except ValueError as error:
            raise ValueError(f"{name} {error}") from error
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
