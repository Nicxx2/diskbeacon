"""D03 offline rehearsal. Inspect trusted single-image Docker OCI archives without executing them."""
import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import zlib

ROOT = Path(__file__).resolve().parents[1]
MEDIA = "application/vnd.oci.image."
CA = "etc/ssl/certs/ca-certificates.crt"
NOTICES = "THIRD_PARTY_NOTICES.txt"
PROJECT_LICENSE = "Apache-2.0"
LICENSE_HASH = "sha256:cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30"
# Review both values when updating the pinned builder. The supplement is
# the toolchain patent grant, vendor versions and Mozilla data attribution.
CA_HASH = "sha256:e9c7b63ee2623386e9b0a3ee32f499d01a8ea23dc83b8383ddff9f8e749543b7"
SUPPLEMENT = "sha256:c9b10c456f0bf8a21d00b6cfe8bfd192349fdb24c8618f26680b532eb30ee79e"
LICENSES = {
    "github.com/dustin/go-humanize": "MIT",
    "github.com/google/uuid": "BSD-3-Clause",
    "github.com/remyoudompheng/bigfft": "BSD-3-Clause",
    "golang.org/x/sys": "BSD-3-Clause",
    "modernc.org/libc": "BSD-3-Clause",
    "modernc.org/mathutil": "BSD-3-Clause",
    "modernc.org/memory": "BSD-3-Clause",
    "modernc.org/sqlite": "BSD-3-Clause",
}
MACHINES = {"amd64": 62, "arm64": 183}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def digest(data):
    return "sha256:" + hashlib.sha256(data).hexdigest()


def hashes(value):
    return [{"alg": "SHA-256", "content": value.removeprefix("sha256:")}]


def license_id(code):
    return [{"license": {"id": code}}]


def check_project_license(data):
    require(digest(data) == LICENSE_HASH, "Missing or changed Apache 2.0 licence")


def check_notices(text):
    """Verify full top-level licence files, including bundled third-party notices."""
    settings = json.loads(subprocess.check_output(["go", "env", "-json", "GOROOT", "GOVERSION"], cwd=ROOT))
    go = Path(settings["GOROOT"])
    version = settings["GOVERSION"].removeprefix("go")
    marker = f"Go {version} · PATENTS"
    prefix, sep, rest = text.partition(marker)
    require(sep and digest((sep+rest).encode()) == SUPPLEMENT and (go/"PATENTS").read_text().strip() in rest,
            "Review toolchain and trust bundle attribution")
    require(prefix.startswith(f"Go {version} · LICENSE\n\n"+(go/"LICENSE").read_text().rstrip()),
            "Missing Go licence text")
    vendor = go/"src/vendor"
    for line in (vendor/"modules.txt").read_text().splitlines():
        if line.startswith("# "):
            folder = vendor/line.split()[1]
            require(line[2:] in rest and (folder/"LICENSE").read_text().rstrip() in prefix
                    and (folder/"PATENTS").read_text().rstrip() in rest, "Review Go vendored notices")
    fmt = "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}"
    rows = subprocess.check_output(["go","list","-deps","-f",fmt,"./cmd/diskbeacon"],cwd=ROOT,
                                   env=dict(os.environ,GOOS="linux",GOARCH="amd64",CGO_ENABLED="0"),text=True)
    modules_seen = set()
    count = 0
    for row in sorted(set(rows.splitlines()) - {""}):
        name, tag, directory = row.split(" ", 2)
        modules_seen.add(name)
        paths = sorted(Path(directory).glob("LICENSE*"))
        require(paths and any(p.name == "LICENSE" for p in paths), "Missing module licence")
        for path in paths:
            body = path.read_text().rstrip()
            require(body and f"{name} {tag} · {path.name}\n\n{body}\n" in prefix,
                    f"Missing or incomplete notice for {name} {tag} {path.name}")
            count += 1
    require(modules_seen == LICENSES.keys(), "Review runtime dependencies and licence identifiers")
    print("Go licence, patent grant, bundled notices and", count, "module licence files verified")


def check_build(data, arch):
    # Image labels and matching loose binaries could both be stale. Rebuild
    # the exact source with its embedded VERSION before accepting the pair.
    with tempfile.TemporaryDirectory() as work:
        target = Path(work)/"diskbeacon"
        subprocess.run(["go","build","-buildvcs=false","-trimpath","-ldflags=-s -w","-o",target,
                        "./cmd/diskbeacon"],cwd=ROOT,check=True,
                       env=dict(os.environ,GOFLAGS="",GOOS="linux",GOARCH=arch,CGO_ENABLED="0"))
        require(data == target.read_bytes(), "Executable differs from a fresh build of this source")


def validate_config(config, arch, version):
    require(config.get("architecture") == arch and config.get("os") == "linux", "Unexpected image platform")
    runtime = config["config"]
    require(runtime.get("Labels") == {"org.opencontainers.image.version": version,
                                     "org.opencontainers.image.licenses": PROJECT_LICENSE},
            "Version or licence label drift")
    require(runtime.get("User") == "65532:65532" and runtime.get("Entrypoint") == ["/diskbeacon"]
            and runtime.get("Healthcheck", {}).get("Test") == ["CMD", "/diskbeacon", "-health"],
            "Unexpected user, executable or health check")
    require(runtime.get("Env") == ["PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
                                   "DISKBEACON_CONTAINER=1"], "Unexpected runtime environment")
    require(runtime.get("Cmd") == ["-config", "/config.json", "-listen", "0.0.0.0:8787", "-data", "/data"],
            "Unexpected default command")


def validated_blob(archive, desc, media):
    require(desc["mediaType"] == MEDIA + media and 0 < desc["size"] < 32 << 20, "Unexpected OCI descriptor")
    name = "blobs/" + desc["digest"].replace(":", "/")
    item = archive.getmember(name)
    require(item.isreg() and item.size == desc["size"], "Bad blob length or type")
    data = archive.extractfile(item).read()
    require(digest(data) == desc["digest"], "OCI blob checksum mismatch")
    return data


def layer_tar(data, media, expected):
    """Check the uncompressed diff ID, including on compressed containerd exports."""
    if media == MEDIA + "layer.v1.tar+gzip":
        decoder = zlib.decompressobj(16 + zlib.MAX_WBITS)
        try:
            data = decoder.decompress(data, 32 << 20)
        except zlib.error as error:
            raise ValueError("Invalid gzip layer") from error
        require(decoder.eof and not decoder.unused_data and not decoder.unconsumed_tail,
                "Incomplete, oversized or concatenated layer")
    else:
        require(media == MEDIA + "layer.v1.tar", "Unexpected layer format")
    require(0 < len(data) < 32 << 20 and digest(data) == expected, "Unexpected layer identity or order")
    return data


def image(source, arch, version, binary, blobs):
    with tarfile.open(source, "r:") as archive:
        require(len(archive.getnames()) == len(set(archive.getnames())), "Duplicate archive names")
        root = archive.getmember("index.json")
        require(root.isreg() and root.size < 65536, "Invalid archive index")
        index = json.load(archive.extractfile(root))
        require(index["schemaVersion"] == 2 and index["mediaType"] == MEDIA + "index.v1+json",
                "Expected OCI image index")

        def blob(desc, media):
            data = validated_blob(archive, desc, media)
            blobs[desc["digest"]] = data
            return data

        desc, = index["manifests"]
        if desc["mediaType"] == MEDIA + "index.v1+json":
            nested = json.loads(validated_blob(archive, desc, "index.v1+json"))
            require(nested["schemaVersion"] == 2 and nested["mediaType"] == MEDIA + "index.v1+json",
                    "Unexpected platform index")
            desc, = nested["manifests"]
        if "platform" in desc:
            require(desc["platform"]["os"] == "linux" and desc["platform"]["architecture"] == arch,
                    "Unexpected image platform")
        manifest = json.loads(blob(desc, "manifest.v1+json"))
        require(manifest["schemaVersion"] == 2 and manifest["mediaType"] == MEDIA + "manifest.v1+json",
                "Invalid image manifest")
        config = json.loads(blob(manifest["config"], "config.v1+json"))
        validate_config(config, arch, version)
        diff_ids = config["rootfs"]["diff_ids"]
        require(len(diff_ids) == len(manifest["layers"]), "Unexpected layer count")
        dirs = {"data", "data/state", "pairing", "pairing/private", "etc", "etc/ssl", "etc/ssl/certs"}
        allowed = {"data/state/.keep", "pairing/private/.keep", CA, NOTICES, "LICENSE", "diskbeacon"}
        found = {}
        for layer, expected in zip(manifest["layers"], diff_ids):
            kind = "layer.v1.tar+gzip" if layer["mediaType"] == MEDIA + "layer.v1.tar+gzip" else "layer.v1.tar"
            raw = layer_tar(blob(layer, kind), layer["mediaType"], expected)
            with tarfile.open(fileobj=io.BytesIO(raw), mode="r:") as files:
                for item in files:
                    name = item.name
                    require((item.isdir() and name in dirs) or (item.isreg() and name in allowed),
                            "Unexpected path, link or file type in image layer")
                    require(name not in found and item.size < 32 << 20, "Duplicate or oversized image entry")
                    found[name] = files.extractfile(item).read() if item.isreg() else None
                    if name in ("data/state", "pairing/private"):
                        require(item.mode == 0o700 and item.uid == item.gid == 65532, "State permissions")
                    if name == "diskbeacon":
                        require(item.mode == 0o755 and item.uid == 0, "Executable permissions")
                    if name in (NOTICES, "LICENSE"):
                        require(item.mode == 0o444 and item.uid == item.gid == 0, "Notice permissions")
        require(set(found) == dirs | allowed and found["data/state/.keep"] == found["pairing/private/.keep"] == b"" and found[CA],
                "Incomplete runtime image")
        require(found["diskbeacon"] == binary, "Image differs from built executable")
        require(digest(found[CA]) == CA_HASH, "Unreviewed runtime CA bundle")
        require(found[NOTICES] == (ROOT/NOTICES).read_bytes(), "Runtime notice mismatch")
        check_project_license(found["LICENSE"])
        return dict(mediaType=desc["mediaType"], size=desc["size"], digest=desc["digest"],
                    platform=dict(os="linux", architecture=arch)), digest(found[CA])


def modules(path, arch):
    info = json.loads(subprocess.check_output(["go", "version", "-m", "-json", path]))
    settings = {s["Key"]: s["Value"] for s in info["Settings"]}
    require(info["Path"] == "diskbeacon/cmd/diskbeacon" and settings["GOOS"] == "linux"
            and settings["GOARCH"] == arch and settings["CGO_ENABLED"] == "0"
            and settings["-trimpath"] == "true" and not any(k.startswith("vcs") for k in settings),
            "Unexpected Go build settings")
    sums = (ROOT / "go.sum").read_text().splitlines()
    notices = (ROOT / "THIRD_PARTY_NOTICES.txt").read_text()
    components = []
    require("Go " + info["GoVersion"].removeprefix("go") + " · LICENSE" in notices,
            "Check Go toolchain attribution")
    for dep in info["Deps"]:
        name, version = dep["Path"], dep["Version"]
        require("Replace" not in dep and f"{name} {version} {dep['Sum']}" in sums
                and f"{name} {version} · LICENSE" in notices, "Check dependency sums and attribution")
        components.append(dict(type="library", name=name, version=version, purl=f"pkg:golang/{name}@{version}",
                               licenses=license_id(LICENSES[name])))
    require({item["name"] for item in components} == LICENSES.keys(), "Unexpected linked module set")
    return info["GoVersion"], components


def audit(paths, binaries, output):
    version = (ROOT / "VERSION").read_text().strip()
    check_project_license((ROOT / "LICENSE").read_bytes())
    check_notices((ROOT/NOTICES).read_text())
    blobs, manifests, files = {}, [], []
    expected = None
    for arch in MACHINES:
        path = binaries / ("diskbeacon-linux-" + arch)
        data = path.read_bytes()
        require(data[:6] == b"\x7fELF\x02\x01" and int.from_bytes(data[18:20], "little") == MACHINES[arch],
                "Wrong Linux executable architecture")
        descriptor, ca = image(paths[arch], arch, version, data, blobs)
        check_build(data, arch)
        toolchain, deps = modules(path, arch)
        if expected is not None:
            require(expected == (ca, toolchain, deps), "Platform dependencies differ")
        expected = ca, toolchain, deps
        files.append(dict(type="file", name=path.name, hashes=hashes(digest(data))))
        manifests.append(descriptor)
    index = json.dumps(dict(schemaVersion=2, mediaType=MEDIA + "index.v1+json", manifests=manifests),
                       sort_keys=True, separators=(",", ":")).encode()
    report = dict(bomFormat="CycloneDX", specVersion="1.5", version=1,
                  metadata=dict(component=dict(type="application", name="DiskBeacon", version=version,
                                               licenses=license_id(PROJECT_LICENSE))),
                  components=[*deps, *files, dict(type="file", name=CA, hashes=hashes(ca),
                                                  licenses=license_id("MPL-2.0")),
                              dict(type="file", name=NOTICES, hashes=hashes(digest((ROOT/NOTICES).read_bytes()))),
                              dict(type="file", name="LICENSE", hashes=hashes(LICENSE_HASH)),
                              dict(type="framework", name="Go", version=toolchain, licenses=license_id("BSD-3-Clause"))])
    output.mkdir(mode=0o700, exist_ok=False)
    layout = output / "oci"
    (layout / "blobs/sha256").mkdir(parents=True)
    for key, data in blobs.items():
        (layout / "blobs/sha256" / key[7:]).write_bytes(data)
    (layout / "oci-layout").write_text('{"imageLayoutVersion":"1.0.0"}\n')
    (layout / "index.json").write_bytes(index)
    (output / "sbom.cdx.json").write_text(json.dumps(report, indent=2) + "\n")
    (output / "SHA256SUMS").write_text("".join(
        f"{digest(f.read_bytes())[7:]}  {f.relative_to(output)}\n" for f in sorted(output.rglob("*")) if f.is_file()))
    print("Two local images, layer and binary hashes, labels and", len(deps), "Go dependencies passed")
    print("Offline OCI index", digest(index))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for arch in MACHINES:
        parser.add_argument("--" + arch, required=True, type=Path)
    parser.add_argument("--binaries", type=Path, default=ROOT / "bin")
    parser.add_argument("--output", required=True, type=Path, help="New private output directory")
    args = parser.parse_args()
    audit(vars(args), args.binaries, args.output)
