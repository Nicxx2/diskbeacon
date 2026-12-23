"""Local packaging checks. No repositories, remotes or real secrets."""
import contextlib
import io
import json
from pathlib import Path
import socket
import sys
import tempfile
import unittest
from unittest.mock import patch
from zipfile import ZipFile

from scripts import check, privacy, source


def inventory():
    return dict(privacy.working_files(privacy.ROOT))


def relist(files):
    files[source.MANIFEST] = ("\n".join(sorted(files)) + "\n").encode()
    return files


class SourceTests(unittest.TestCase):
    def test_exact_source(self):
        files = inventory()
        with tempfile.TemporaryDirectory() as work:
            a, b = Path(work)/"one.zip", Path(work)/"two.zip"
            source.package(files, a)
            source.package(dict(reversed(list(files.items()))), b)
            self.assertEqual(a.read_bytes(), b.read_bytes())
            with self.assertRaises(FileExistsError):
                source.package(files, b)
            with ZipFile(a) as z:
                self.assertEqual(z.namelist(), ["DiskBeacon/"+n for n in sorted(files)])
                self.assertEqual(z.getinfo("DiskBeacon/try-local.sh").external_attr >> 16, 0o100755)
                for name in ("LICENSE", ".env.example", ".github/workflows/ci.yml", "SECURITY.md"):
                    self.assertIn("DiskBeacon/"+name, z.namelist())
                self.assertFalse(any(n.startswith("DiskBeacon/bin/") for n in z.namelist()))

    def test_unreviewed_or_unsafe_source(self):
        base = inventory()
        removed = dict(base)
        removed.pop("README.md")
        cases = [base | {"unexpected.txt": b"data"}, removed,
                 base | {source.MANIFEST: base[source.MANIFEST]+b"README.md\n"}]
        for name in ("../escape", "/absolute", "a//b", "README.MD", "bin/utility", ".env",
                     "data/sample", "sub/.docker/config.json", "DiskBeacon-Codex-Prompt.txt"):
            cases.append(relist(base | {name: b"data"}))
        cases.append(base | {"LICENSE": b"shortened"})
        cases.append(base | {"THIRD_PARTY_NOTICES.txt": b"abridged"})
        cases.append(base | {"README.md": b"ghp_" + b"A"*36})
        with tempfile.TemporaryDirectory() as work, contextlib.redirect_stderr(io.StringIO()):
            target = Path(work)/"bad.zip"
            for files in cases:
                with self.assertRaises(ValueError):
                    source.package(files, target)
                self.assertFalse(target.exists())

    def test_private_source_never_archived(self):
        base = inventory()
        name = "THIRD_PARTY_NOTICES.txt"
        prefix, marker, _ = base[name].partition(b" \xc2\xb7 PATENTS")
        self.assertTrue(marker)
        before = prefix.rsplit(b"\n", 1)[0] + b"\n"
        added = before + b"example@" + b"example.org\n" + base[name][len(before):]
        with tempfile.TemporaryDirectory() as work, contextlib.redirect_stderr(io.StringIO()):
            for change in ({name: added}, {"README.md": b"demo dckr_" + b"pat_" + b"x"*32},
                           {"try-local.sh": b"echo dckr_" + b"oat_" + b"y"*32}):
                with self.subTest(path=next(iter(change))):
                    target = Path(work)/(next(iter(change)) + ".zip")
                    with self.assertRaisesRegex(ValueError, "Privacy review"):
                        source.package(base | change, target)
                    self.assertFalse(target.exists())

    def test_verification_workflow(self):
        text = (privacy.ROOT/".github/workflows/ci.yml").read_text()
        self.assertIn("permissions:\n  contents: read", text)
        self.assertIn("persist-credentials: false", text)
        self.assertNotRegex(text, r"pull_request_target|secrets\.|: write|docker\s+(login|push)")
        for line in text.splitlines():
            if "uses:" in line:
                self.assertRegex(line, r"@[0-9a-f]{40}(?:\s|$)")
        for script in ("check", "source", "clients", "mounts", "transfers", "soak", "artifacts"):
            self.assertIn(f"scripts/{script}.py", text)
        # A34 and the mount labs need private namespaces even on restricted runners.
        self.assertNotRegex(text, r"sysctl\s|/proc/sys/|aa-disable|sudo\s+(?:python|go|unshare)")
        setup = text.split("- name: Check out source", 1)[0]
        self.assertIn("profile diskbeacon-ci /opt/diskbeacon-ci/bin/unshare ", setup)
        self.assertIn("userns,", setup)
        self.assertIn('echo "/opt/diskbeacon-ci/bin" >> "$GITHUB_PATH"', setup)
        self.assertIn("unshare --user --map-root-user --net --mount --propagation private true", setup)
        for template in ("bug_report", "feature_request"):
            item = (privacy.ROOT/f".github/ISSUE_TEMPLATE/{template}.md").read_text()
            self.assertTrue(item.startswith("---\nname: "))
            self.assertIn("SECURITY.md", item)

    def test_isolated_test_network(self):
        # A listener outside the test must not own the same port inside it.
        with socket.socket() as service:
            service.bind(("127.0.0.1", 0))
            service.listen()
            port = str(service.getsockname()[1])
            probe = """import os, socket, sys
with socket.socket() as inner:
    inner.bind(("127.0.0.1", int(sys.argv[1])))
    inner.listen()
    with socket.create_connection(inner.getsockname(), 2):
        inner.accept()[0].close()
print(os.readlink("/proc/self/ns/net"))
print(*[name for _, name in socket.if_nameindex()])
"""
            with contextlib.redirect_stdout(io.StringIO()):
                result = check.isolated(sys.executable, "-B", "-c", probe, port, capture=True)
            namespace, interfaces = result.splitlines()
            self.assertNotEqual(namespace, str(Path("/proc/self/ns/net").readlink()))
            self.assertEqual(interfaces, "lo")

    def test_required_isolated_results(self):
        case = "TestA34PrivateCycle/untracked"
        passed = json.dumps({"Action": "pass", "Test": case})
        skipped = json.dumps({"Action": "skip", "Test": case})
        with patch.object(check, "isolated") as runner, contextlib.redirect_stdout(io.StringIO()):
            runner.return_value = passed
            check.check_go_suites({case})
            self.assertEqual(runner.call_count, 2)
            for index, mode in enumerate(("-cover", "-race")):
                self.assertIn(mode, runner.call_args_list[index].args)
                for bad in ("", skipped):
                    results = [passed, passed]
                    results[index] = bad
                    runner.side_effect = results
                    with self.assertRaisesRegex(ValueError, mode + " .*" + case):
                        check.check_go_suites({case})

    def test_empty_go_packages(self):
        case = "TestA34PrivateCycle"
        passed = json.dumps({"Action": "pass", "Test": case})
        with patch.object(check, "isolated") as runner, contextlib.redirect_stdout(io.StringIO()):
            for package in ("diskbeacon", "diskbeacon/cmd/diskbeacon", "diskbeacon/internal/beacon"):
                empty = json.dumps({"Action": "output", "Package": package,
                                    "Output": f"?   \t{package}\t[no test files]\n"})
                skip = {"Action": "skip", "Package": package}
                diagnostic = "\n".join([empty, json.dumps(skip)])
                invalid = [json.dumps(skip), empty + "\n" + json.dumps(skip | {"Test": "TestOther"})]
                if package == "diskbeacon/internal/beacon":
                    invalid.append(diagnostic)
                else:
                    runner.side_effect = [passed, passed + "\n" + diagnostic]
                    check.check_go_suites({case})
                for evidence in invalid:
                    runner.side_effect = [passed, passed + "\n" + evidence]
                    with self.assertRaisesRegex(ValueError, "skipped"):
                        check.check_go_suites({case})
