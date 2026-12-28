"""Convert the verified D03 layout to an OCI distribution index offline."""
import argparse
import gzip
import json
from pathlib import Path

if __package__:
    from . import docs, publish, release
    from .artifacts import MEDIA, digest, layer_tar, require
else:
    import docs
    import publish
    import release
    from artifacts import MEDIA, digest, layer_tar, require


def encode(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":")).encode()


def stage(source, dest, version, revision):
    """Compress once. Preserve all config and uncompressed filesystem bytes."""
    require(publish.REV.fullmatch(revision), "Invalid revision")
    release.tag_version("v"+version)
    target = dest/"blobs/sha256"
    target.mkdir(parents=True, exist_ok=False)

    def read(desc, media):
        key = desc["digest"]
        require(publish.ID.fullmatch(key) and desc["mediaType"] == MEDIA+media,
                "Invalid input descriptor")
        raw = (source/"blobs/sha256"/key[7:]).read_bytes()
        require(len(raw) == desc["size"] and digest(raw) == key, "Input digest mismatch")
        return raw

    def store(desc, raw):
        key = digest(raw)
        (target/key[7:]).write_bytes(raw)
        desc.update(size=len(raw), digest=key)

    index = json.loads((source/"index.json").read_bytes())
    for item in index["manifests"]:
        image = json.loads(read(item, "manifest.v1+json"))
        config = read(image["config"], "config.v1+json")
        store(image["config"], config)
        diff_ids = json.loads(config)["rootfs"]["diff_ids"]
        require(len(diff_ids) == len(image["layers"]), "Unexpected layer count")
        for layer, diff in zip(image["layers"], diff_ids):
            raw = layer_tar(read(layer, layer["mediaType"].removeprefix(MEDIA)), layer["mediaType"], diff)
            compressed = gzip.compress(raw, compresslevel=6, mtime=0)
            require(gzip.decompress(compressed) == raw, "Layer compression error")
            store(layer, compressed)
            layer["mediaType"] = MEDIA+"layer.v1.tar+gzip"
        store(item, encode(image))
    index["annotations"] = {"org.opencontainers.image.revision": revision,
                            "org.opencontainers.image.version": version}
    raw = encode(index)
    (dest/"index.json").write_bytes(raw)
    (dest/"oci-layout").write_text('{"imageLayoutVersion":"1.0.0"}\n')
    key = digest(raw)
    publish.load(dest, key, revision, version)
    return key


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("audit", type=Path)
    parser.add_argument("dest", type=Path)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--repository", required=True)
    args = parser.parse_args(argv)
    version = release.check(tag=args.tag)
    # The upload includes the entire directory. Never sign off on leftovers
    # from a previous attempt or follow an output link.
    dest = args.dest
    require(not dest.is_symlink() and (not dest.exists() or dest.is_dir() and not any(dest.iterdir())),
            "Use a new or empty release staging directory")
    key = stage(args.audit/"oci", args.dest/"oci", version, args.revision)
    (args.dest/"sbom.cdx.json").write_bytes((args.audit/"sbom.cdx.json").read_bytes())
    docs.render(args.dest, version, args.repository)
    (args.dest/"SHA256SUMS").write_text("".join(
        f"{digest(f.read_bytes())[7:]}  {f.relative_to(args.dest)}\n"
        for f in sorted(args.dest.rglob("*")) if f.is_file()))
    print(key)


if __name__ == "__main__":
    main()
