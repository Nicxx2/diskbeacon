"""Local packaging checks. No repositories, remotes or real secrets."""
import contextlib
import io
import json
from pathlib import Path
import re
import socket
import subprocess
import sys
import tempfile
import textwrap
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

    def test_ci_events(self):
        ci = (privacy.ROOT/".github/workflows/ci.yml").read_text()
        triggers = ci.split("\npermissions:", 1)[0]
        self.assertIn("\n  push:\n    branches: [main]\n", triggers)
        self.assertNotIn("tags:", triggers)
        self.assertIn("\n  pull_request:\n", triggers)
        self.assertIn("\n  workflow_dispatch:\n", triggers)
        self.assertIn("\n  schedule:\n    - cron: '17 3 * * 0'", triggers)
        self.assertIn("${{ github.workflow }}-${{ github.event_name }}-${{ github.ref }}", ci)
        self.assertIn("cancel-in-progress: ${{ github.event_name == 'pull_request' || "
                      "(github.event_name == 'push' && github.ref_type == 'branch') }}", ci)
        # Execute the workflow's actual routing step with synthetic runner metadata.
        step = next(s for s in ci.split("      - name: ") if "\n        id: scope\n" in s)
        script = textwrap.dedent(step.split("        run: |\n", 1)[1])
        for event, ref, expected in (
            ("push", "branch", "fast"), ("pull_request", "branch", "fast"),
            ("schedule", "branch", "full"), ("workflow_dispatch", "branch", "full"),
            ("workflow_dispatch", "tag", "full"), ("push", "tag", "full"),
            ("push", "", None), ("schedule", "tag", None), ("unknown", "branch", None),
        ):
            with self.subTest(event=event, ref=ref), tempfile.TemporaryDirectory() as work:
                output = Path(work)/"output"
                result = subprocess.run(["bash", "-euo", "pipefail", "-c", script], cwd=work,
                    env={"GITHUB_EVENT_NAME": event, "GITHUB_REF_TYPE": ref,
                         "GITHUB_OUTPUT": str(output), "GITHUB_STEP_SUMMARY": str(Path(work)/"summary")},
                    capture_output=True)
                if expected:
                    self.assertEqual(result.returncode, 0)
                    self.assertEqual(output.read_text().splitlines(), ["mode=" + expected])
                else:
                    self.assertNotEqual(result.returncode, 0)
                    self.assertFalse(output.exists())

    def test_ci_gates(self):
        ci = (privacy.ROOT/".github/workflows/ci.yml").read_text()
        steps = re.split(r"^      - name: ", ci, flags=re.M)[1:]
        self.assertNotIn("continue-on-error", ci)

        def guarded_by(command, condition=None):
            matches = [s for s in steps if command in s]
            self.assertEqual(len(matches), 1, command)
            self.assertEqual(re.findall(r"^        if: (.+)$", matches[0], re.M),
                             [condition] if condition else [], command)

        for command in ("id: scope", "unshare --user --map-root-user --net",
                        "pip install playwright==", "scripts/check.py", "scripts/source.py",
                        "/bin/govulncheck", "go vet -tags=", "scripts/mounts.py",
                        "docker compose config -q", "compose.config.yaml config -q",
                        "compose.hub.yaml config -q", "compose.portainer.yaml config -q",
                        "compose.quickstart.yaml config -q", "Missing Hub version must fail"):
            guarded_by(command)
        for command in ("--with-deps chromium firefox webkit", "tests/accessibility.py --browser",
                        "for engine in chromium firefox webkit", "-fuzz FuzzBudget", "-fuzz FuzzDescriptors", "-fuzz FuzzDiscovery",
                        "tests/testdata/diskguest.go", "go build -buildvcs=false", "scripts/clients.py",
                        "scripts/transfers.py\n", "scripts/transfers.py --sustained",
                        "scripts/soak.py\n", "scripts/soak.py --idle", "scripts/soak.py --idle --discovery",
                        "scripts/idle.py 900", "docker build ",
                        "docker image save ", "scripts/container.py", "scripts/artifacts.py"):
            guarded_by(command, "steps.scope.outputs.mode == 'full'")
        guarded_by("command -v google-chrome", "steps.scope.outputs.mode == 'fast'")
        guarded_by("scripts/release.py --tag", "github.ref_type == 'tag'")
        idle = next(s for s in steps if "scripts/idle.py 900" in s)
        self.assertIn('for job in "$fixed" "$discovery" "$shared"', idle)
        self.assertIn('wait "$job" || failed=1', idle)
        self.assertIn('exit "$failed"', idle)
        # Match each process to its own saved PID and keep all waits mandatory.
        lines = [s.strip() for s in idle.split("run: |", 1)[1].splitlines()
                 if s.strip() and not s.strip().startswith("#")]
        self.assertEqual(lines, [
            "python3 -B scripts/soak.py --idle &", "fixed=$!",
            "python3 -B scripts/soak.py --idle --discovery &", "discovery=$!",
            "python3 -B scripts/idle.py 900 &", "shared=$!", "failed=0",
            'for job in "$fixed" "$discovery" "$shared"; do',
            'wait "$job" || failed=1', "done", 'exit "$failed"'])
        tag_check = next(s for s in steps if "scripts/release.py --tag" in s)
        self.assertIn("CI_MODE: ${{ steps.scope.outputs.mode }}", tag_check)
        self.assertLess(tag_check.index('test "$CI_MODE" = full'), tag_check.index("scripts/release.py"))
        guarded_by("scripts/stage.py", "github.event_name == 'push' && github.ref_type == 'tag'")
        guarded_by("actions/upload-artifact@", "steps.stage.outputs.bundle != ''")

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

    def test_required_browser_results(self):
        results = ["U18 drive identities, partial scans and critical guidance passed",
                   "U19 explicit ntfy send and failed resend passed",
                   "U20 server settings, conflicting edits and logout passed",
                   "U24 first-run guidance, interruption and private skip passed",
                   "U28 scoped discovery, refresh and stale inventory passed",
                   "U29 drive selection, stale edits and local monitoring passed",
                   "U30 warning preference, stale draft and interrupted reply passed",
                   "U35 offline Portainer setup, host choices and access guidance passed",
                   "U36 private refresh and explicit folder choices passed",
                   "U37 NAS stack and scoped folder selection passed",
                   "U38 website alerts and both download clients passed",
                   "U39 confirmed drive move and stale selection passed",
                   "U40 history range, cursor and isolation passed",
                   "U41 comparison anchors and extrema passed",
                   "U42 bounded snapshot explorer passed",
                   "U43 persistent arrival and deferral passed",
                   "U44 system share availability during recovery passed",
                   "U45 saved topic edit and cancellation passed",
                   "U48 private setup file and renewal passed",
                   "U50 reader retry and focused drive review passed",
                   "U51 explicit scan access and scope guidance passed",
                   "U52 nested choices, saved scans and progress passed",
                   "U53 private topic controls and drive routing passed",
                   "U54 saved client credentials and identity changes passed",
                   "U55 private setup and guided drive choices passed",
                   "U56 scan pressure, muted limits and recovery passed",
                   "U57 scoped allocation and incomplete reports passed",
                   "U58 private read-only share instructions passed",
                   "U59 ready, running and stopped scans passed",
                   "U60 effective topic routes and rule links passed",
                   "U61 rule preview, history and returning owners passed",
                   "U62 scoped menus, keyboard and touch passed",
                   "U63 history gaps and single reading continuity passed",
                   "U64 per-drive activity disclosure and privacy passed",
                   "U65 scan scope, partial totals and omitted detail passed",
                   "U66 prior report, changing scope and safe cancellation passed",
                   "U67 verified shares, local edits and removals passed",
                   "U68 standard stack, custom fallback and stale share drafts passed",
                   "U69 explicit monitoring, eligible selections and stale consent passed",
                   "U70 separated stop, original drive and reader recovery passed",
                   "U71 rule bounds, collapsed timing and unconfirmed save passed",
                   "U72 quiet safeguards, capacity refresh and stale drafts passed",
                   "U73 private replacements, route status and topic boundaries passed",
                   "U74 explicit sends, stale tests and lost save replies passed",
                   "U75 priority jobs, explicit modes and incomplete readings passed",
                   "U76 uncertain command review, reply loss and emergency stop passed",
                   "U77 uncertain account creation and returning sign-in passed",
                   "U78 stale setup choices and session loss passed"]
        check.check_browser_results("\n".join(results))
        for line in results:
            missing = [other for other in results if other != line]
            for incomplete in ([line], missing, results + [line], missing + [line + " skipped"]):
                with self.assertRaisesRegex(ValueError, "Missing browser regression"):
                    check.check_browser_results("\n".join(incomplete))

    def test_required_isolated_results(self):
        for case in ("TestC11ClientEdit", "TestC12ClientIdentity", "TestC12ClientIdentity/qb", "TestC12ClientIdentity/sab",
                     "TestC13ClientProtection", "TestC13ClientProtection/busy", "TestC13ClientProtection/mode", "TestC13ClientProtection/held",
                     "TestC13ClientProtection/waiting", "TestC13ClientProtection/Pending", "TestC13ClientProtection/Uncertain",
                     "TestC14ClientIsolation", "TestC15ClientReview", "TestC16ClientWatchRemoved",
                     "TestS76PairDirectory", "TestS76PairDirectory/extra-first", "TestS76PairDirectory/extra-last",
                     "TestS76PairDirectory/marker-data", "TestS76PairDirectory/marker-link",
                     "TestS76PairDirectory/marker-dir", "TestS76PairDirectory/marker-hardlink",
                     "TestS76PairDirectory/empty-marker", "TestS77OriginReview",
                     "TestS70ReaderContinuity/generation", "TestS70ReaderContinuity/generation-paused",
                     "TestS70ReaderContinuity/generation-save", "TestS70ReaderContinuity/counter-lost",
                     "TestS70ReaderContinuity/unchanged",
                     "TestA34PrivateCycle/untracked", "TestF24ScanChoiceWriteFailure/select",
                     "TestF24ScanChoiceWriteFailure/clear", "TestF25ScanBaselineWriteFailure",
                     "TestF26ScanStateDetachment/inspect", "TestF26ScanStateDetachment/folder-list",
                     "TestF26ScanStateDetachment/share-list", "TestS78ShareReview", "TestS79ShareBoundaries"):
            with self.subTest(case=case):
                self.assert_required_result(case)

    def assert_required_result(self, case):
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
