import copy
import io
import tarfile
import unittest
from pathlib import Path
from unittest.mock import patch

from scripts.artifacts import MEDIA, NOTICES, ROOT, check_build, check_notices, digest, validate_config, validated_blob


class ArtifactTests(unittest.TestCase):
    def test_project_licence(self):
        from scripts import artifacts
        raw = (ROOT / "LICENSE").read_bytes()
        artifacts.check_project_license(raw)
        for damaged in (b"", raw[:-1], raw.replace(b"Patent License", b"Missing"), raw + b"\n"):
            with self.assertRaises(ValueError):
                artifacts.check_project_license(damaged)
        self.assertIn("!LICENSE", (ROOT / ".dockerignore").read_text().splitlines())
        self.assertIn("COPY --chmod=0444 LICENSE /LICENSE", (ROOT / "Dockerfile").read_text().splitlines())

    def test_notice_text(self):
        body = (ROOT / NOTICES).read_text()
        check_notices(body)
        for damaged in (body.replace("Redistribution", "Missing", 1),
                        body.replace("Permission is hereby granted", "Missing"),
                        body.replace("SQLite Is Public Domain", "Missing"),
                        body.replace("Mozilla Contributors", "Missing"),
                        body.replace("debian-security/pool/updates", "debian/pool"),
                        "\n".join(line for line in body.splitlines() if " · " in line)):
            with self.assertRaises(ValueError):
                check_notices(damaged)

    def test_stale_executable(self):
        def fake_build(args, *, cwd, check, env):
            self.assertEqual((cwd, check, env["GOARCH"], env["CGO_ENABLED"]), (ROOT, True, "arm64", "0"))
            Path(args[args.index("-o")+1]).write_bytes(b"current source")

        with patch("scripts.artifacts.subprocess.run", side_effect=fake_build):
            check_build(b"current source", "arm64")
            with self.assertRaisesRegex(ValueError, "fresh build"):
                check_build(b"previous source", "arm64")

    def test_blob_integrity(self):
        raw = io.BytesIO()
        data = b"fixture layer"
        spec = dict(mediaType=MEDIA + "layer.v1.tar", size=len(data), digest=digest(data))
        with tarfile.open(fileobj=raw, mode="w") as archive:
            for claimed in (data, b"wrong content"):
                item = tarfile.TarInfo("blobs/" + digest(claimed).replace(":", "/"))
                item.size = len(data)
                archive.addfile(item, io.BytesIO(data))
        raw.seek(0)
        with tarfile.open(fileobj=raw) as archive:
            self.assertEqual(validated_blob(archive, spec, "layer.v1.tar"), data)
            for change in (dict(size=0), dict(size=len(data) + 1), dict(mediaType="text"),
                           dict(digest=digest(b"wrong content"))):
                with self.subTest(change=change), self.assertRaises(ValueError):
                    validated_blob(archive, spec | change, "layer.v1.tar")

    def test_platform_label_and_runtime(self):
        spec = dict(os="linux", architecture="arm64", config=dict(
            User="65532:65532", Entrypoint=["/diskbeacon"],
            Labels={"org.opencontainers.image.version": "0.1.0-rc.1", "org.opencontainers.image.licenses": "Apache-2.0"},
            Env=["PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "DISKBEACON_CONTAINER=1"],
            Cmd=["-config", "/config.json", "-listen", "0.0.0.0:8787", "-data", "/data"],
            Healthcheck=dict(Test=["CMD", "/diskbeacon", "-health"])))
        validate_config(spec, "arm64", "0.1.0-rc.1")
        for arch, version in (("amd64", "0.1.0-rc.1"), ("arm64", "0.1.0")):
            with self.assertRaises(ValueError):
                validate_config(spec, arch, version)
        for key, value in (("User", "0"), ("Entrypoint", []), ("Env", []), ("Healthcheck", {}),
                           ("Labels", {}), ("Labels", {"org.opencontainers.image.version": "0.1.0-rc.1"}),
                           ("Cmd", ["-read-only"])):
            with self.subTest(key=key), self.assertRaises(ValueError):
                altered = copy.deepcopy(spec)
                altered["config"][key] = value
                validate_config(altered, "arm64", "0.1.0-rc.1")

    def test_compressed_layers(self):
        import gzip
        from scripts.artifacts import layer_tar
        raw = b"example uncompressed layer"
        expected = digest(raw)
        plain, zipped = MEDIA+"layer.v1.tar", MEDIA+"layer.v1.tar+gzip"
        packed = gzip.compress(raw, mtime=0)
        self.assertEqual(raw, layer_tar(raw, plain, expected))
        self.assertEqual(raw, layer_tar(packed, zipped, expected))
        for data, kind, key in ((packed, zipped, digest(packed)), (packed[:-1], zipped, expected),
                                (packed+packed, zipped, expected), (packed+b"x", zipped, expected),
                                (raw, zipped, expected), (raw, plain, digest(b"other")),
                                (raw, plain+"+zstd", expected), (packed, plain, expected)):
            with self.subTest(kind=kind, size=len(data)), self.assertRaises(ValueError):
                layer_tar(data, kind, key)
