"""Release verified DiskBeacon images only from explicitly enabled, protected tag jobs."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess

if __package__:
    from . import registry, release
    from .artifacts import MACHINES, MEDIA, digest, require
else:
    import registry
    import release
    from artifacts import MACHINES, MEDIA, digest, require

ID = re.compile(r"sha256:[0-9a-f]{64}")
REV = re.compile(r"[0-9a-f]{40}")


def load(layout, expected, revision, version):
    """Check all content reachable from the digest supplied by the verification job."""
    raw = (layout/"index.json").read_bytes()
    require(digest(raw) == expected and REV.fullmatch(revision), "Wrong release input")
    index = json.loads(raw)
    require(index["mediaType"] == registry.INDEX and index["schemaVersion"] == 2 and
            index["annotations"]["org.opencontainers.image.revision"] == revision and
            index["annotations"]["org.opencontainers.image.version"] == version,
            "Release provenance mismatch")

    def read(desc, media):
        key = desc["digest"]
        require(ID.fullmatch(key) and desc["mediaType"] == media and 0 < desc["size"] < 32 << 20,
                "Invalid release descriptor")
        f = layout/"blobs/sha256"/key[7:]
        require(not f.is_symlink() and f.stat().st_size == desc["size"], "Unexpected blob size")
        data = f.read_bytes()
        require(digest(data) == key, "Release blob checksum mismatch")
        return data

    manifests, blobs = {}, {}
    seen = set()
    for item in index["manifests"]:
        arch = item["platform"]["architecture"]
        require(arch in MACHINES and arch not in seen and item["platform"]["os"] == "linux",
                "Duplicate or unsupported platform")
        seen.add(arch)
        data = read(item, registry.MANIFEST)
        manifests[item["digest"]] = data
        image = json.loads(data)
        require(image["schemaVersion"] == 2 and image["mediaType"] == registry.MANIFEST and
                image["layers"], "Invalid platform manifest")
        config = image["config"]
        config_data = read(config, MEDIA + "config.v1+json")
        meta = json.loads(config_data)
        require(meta["architecture"] == arch and meta["os"] == "linux" and
                meta["config"]["Labels"]["org.opencontainers.image.version"] == version,
                "Platform or version mismatch")
        blobs[config["digest"]] = config_data
        for layer in image["layers"]:
            blobs[layer["digest"]] = read(layer, MEDIA + "layer.v1.tar+gzip")
    require(seen == set(MACHINES), "Missing release platform")
    return raw, manifests, blobs


def check_state(hub, version, history, expected):
    hub.check_policy()
    tags = hub.tags()
    # This dedicated repository must contain exactly the reviewed release history.
    require(tags - {version, "latest"} == history, "Review registry history and Git tags")
    current = hub.resolve(version)
    require((version in tags) == (current is not None), "Inconsistent version lookup")
    require(current is None or current == expected, "Existing version has different bytes")
    old = hub.resolve("latest")
    require(("latest" in tags) == (old is not None), "Inconsistent latest lookup")
    if old is not None and (current is None or old != current):
        stable = (v for v in history if release.rank(v)[3] == 2)
        require(any(hub.resolve(v) == old for v in sorted(stable, key=release.rank, reverse=True)),
                "Unrecognised latest digest")
    if old is not None and old == current:
        require(release.rank(version)[3] == 2, "Candidate referenced by latest")
    return current, old


def verify(hub, tag, expected, manifests):
    require(hub.resolve(tag) == expected, "Index verification failed")
    for key in manifests:
        require(hub.resolve(key) == key, "Platform verification failed")


def publish(hub, layout, expected, revision, version, history, mode):
    release.tag_version("v"+version)
    history = frozenset(history)
    require(all(release.rank(release.tag_version("v"+v)) < release.rank(version) for v in history),
            "Version regression")
    require(mode in ("version", "latest"), "Unknown operation")
    require(mode == "version" or release.rank(version)[3] == 2, "Only stable releases can be promoted")
    raw, manifests, blobs = load(layout, expected, revision, version)
    current, old = check_state(hub, version, history, expected)
    if mode == "version":
        if current is None:
            # Only content-addressed writes until every platform is readable.
            for key, data in blobs.items():
                hub.blob(key, data)
            for key, data in manifests.items():
                hub.put(key, data, registry.MANIFEST)
                require(hub.resolve(key) == key, "Unconfirmed release platform")
            current, pointer = check_state(hub, version, history, expected)
            require(pointer == old, "Concurrent promotion detected")
            if current is None:
                hub.put(version, raw, registry.INDEX)
        verify(hub, version, expected, manifests)
        return

    require(current == expected, "Publish and verify this version first")
    verify(hub, version, expected, manifests)
    if old == expected:
        return
    print("Prior latest digest", old or "absent", flush=True)
    again, pointer = check_state(hub, version, history, expected)
    require(again == expected and pointer == old, "Concurrent promotion detected")
    hub.put("latest", raw, registry.INDEX)
    verify(hub, "latest", expected, manifests)
    verify(hub, version, expected, manifests)


def git(*args):
    return subprocess.check_output(["git", *args], text=True, timeout=30,
                                   stderr=subprocess.DEVNULL).strip()


def context(env, mode):
    ref = env["GITHUB_REF"]
    sha = env["GITHUB_SHA"]
    repo = env["GITHUB_REPOSITORY"]
    require(env["GITHUB_ACTIONS"] == "true" and env["GITHUB_EVENT_NAME"] == "push" and
            env["GITHUB_REF_PROTECTED"] == "true" and ref.startswith("refs/tags/v") and
            env["ALLOWED_REPOSITORY"] == repo and repo and env["RELEASE_TARGET"] == registry.IMAGE
            and REV.fullmatch(sha), "Protected tag context required")
    if mode == "latest":
        require(env["PROMOTE_STABLE"] == "approved", "Promotion disabled")
    event = json.loads(Path(env["GITHUB_EVENT_PATH"]).read_text())
    require(event["created"] is True and event["forced"] is False and event["deleted"] is False
            and event["ref"] == ref, "Expected a new protected tag")
    tag = ref.removeprefix("refs/tags/")
    version = release.tag_version(tag)
    require(git("cat-file", "-t", ref) == "tag" and git("rev-parse", ref+"^{commit}") == sha
            and git("rev-parse", "HEAD") == sha and
            git("merge-base", sha, "refs/remotes/origin/main") == sha, "Tag or main ancestry mismatch")
    tags = git("tag", "--list", "v*").splitlines()
    require(tag in tags, "Tag no longer present")
    previous = max((release.tag_version(t) for t in tags if t != tag), key=release.rank, default=None)
    require(release.check(tag=tag, previous="v"+previous if previous else None) == version,
            "Release metadata mismatch")
    history = release.HEADING.findall((release.ROOT/"CHANGELOG.md").read_text())
    require([v for v, _ in history] == sorted((t[1:] for t in tags), key=release.rank, reverse=True),
            "Git release history and changelog disagree")
    return sha, version, frozenset(v for v, _ in history if v != version)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=["version", "latest"])
    parser.add_argument("layout", type=Path)
    args = parser.parse_args()
    credential = os.environ.pop("DOCKERHUB_TOKEN", "")
    revision, version, history = context(os.environ, args.mode)
    expected = os.environ["VERIFIED_INDEX"]
    load(args.layout, expected, revision, version)
    publish(registry.Registry(credential), args.layout, expected, revision, version, history, args.mode)
    print("Verified", args.mode, registry.IMAGE, version, expected)


def failure_message(error):
    # Keep server replies, signed URLs and credentials out of Actions logs.
    # A prefix match would also allow untrusted text after the approved phrase.
    if type(error) is registry.RegistryFailure:
        return str(error)
    if type(error) is ValueError and str(error) in {
        "Review registry history and Git tags", "Existing version has different bytes",
        "Tag or main ancestry mismatch", "Release metadata mismatch", "Untrusted upload location",
        "Repository or tag protection differs from the reviewed policy", "Unrecognised latest digest",
        "Git release history and changelog disagree", "Protected tag context required",
        "Missing protected credential", "Invalid protected credential format",
        "Use a Docker organization access token for nicxx2",
        "Expected a new protected tag", "Tag no longer present", "Promotion disabled",
        "Only stable releases can be promoted", "Wrong release input", "Release provenance mismatch",
        "Ambiguous empty repository", "Inconsistent version lookup", "Inconsistent latest lookup",
        "Blob upload refused", "Unconfirmed blob upload", "Cannot verify registry blob",
        "Unconfirmed manifest upload", "Unconfirmed release platform", "Cannot verify registry manifest",
        "Invalid upload location", "Index verification failed", "Platform verification failed",
    }:
        return str(error)
    return "Check release inputs, repository policy and verified digests before retrying"


if __name__ == "__main__":
    try:
        main()
    except Exception as error:
        raise SystemExit("Release stopped. " + failure_message(error)) from None
