"""Negative controls for the D05 documentation checks."""
import unittest
from scripts.docs import check_compose, check_lengths
import subprocess
import sys


class DocumentationTests(unittest.TestCase):
    def test_build_and_setup(self):
        from scripts.docs import ROOT
        build = 'docker build --label "org.opencontainers.image.version=$(cat VERSION)" -t diskbeacon:local .'
        for path in ("README.md","DOCKERHUB.md"):
            page = (ROOT/path).read_text().splitlines()
            self.assertEqual(page.count(build), 1)
            self.assertEqual(page.count("docker compose up -d --wait"), 1)
        dockerfile = (ROOT/"Dockerfile").read_text()
        self.assertIn("COPY --chmod=0444 THIRD_PARTY_NOTICES.txt /THIRD_PARTY_NOTICES.txt", dockerfile)
        self.assertIn("COPY --chmod=0444 LICENSE /LICENSE", dockerfile)
        self.assertIn("org.opencontainers.image.licenses=\"Apache-2.0\"", dockerfile)
        allowed = {"!LICENSE", "!VERSION", "!version.go", "!go.mod", "!go.sum", "!THIRD_PARTY_NOTICES.txt",
                   "!cmd/", "!cmd/**", "!internal/", "!internal/**"}
        rules = (ROOT/".dockerignore").read_text().splitlines()
        self.assertEqual(rules[0], "**")
        self.assertEqual(set(rules[1:]), allowed)

    def test_optimized_checks_refused(self):
        for script in ("scripts/clients.py","tests/browser.py","scripts/check.py"):
            # Import only. Never invoke a client lab for a negative control.
            command = "import runpy,sys; d=runpy.run_path(sys.argv[1])"
            result = subprocess.run([sys.executable,"-B","-O","-c",command,script],
                                    capture_output=True,text=True,timeout=10)
            self.assertNotEqual(result.returncode,0)
            self.assertIn("assertions enabled",result.stderr)

    def test_reset_instructions(self):
        from scripts.docs import ROOT
        import re
        import tempfile
        from pathlib import Path
        guide = (ROOT / "docs/GUIDE.md").read_text()
        block, = re.findall(r"^```bash\n(.*?)^```$", guide.split("## Password recovery")[1].split("## Reading")[0], re.S|re.M)
        # No Docker process or network. A shell function checks exactly
        # what the documented pipe received and which steps ran.
        stub = r"""
docker() {
    case "$*" in
      "compose stop diskbeacon") printf 'stop\n' ;;
      "compose run --rm --no-deps -T diskbeacon -data /data/state -reset-password-stdin")
        IFS= read -r value
        printf 'reset\n'
        test "$value" = "$EXPECTED" && test "$FAIL" = 0 ;;
      "compose start diskbeacon") printf 'start\n' ;;
      *) return 3 ;;
    esac
}
"""
        with tempfile.TemporaryDirectory() as work:
            for failure in ("0","1"):
                sample = r"  example $value\with spaces  "
                # An empty PATH also prevents a real client invocation on drift.
                result = subprocess.run(["/bin/bash","--noprofile","--norc","-c",stub+block],
                                        env=dict(PATH=work, EXPECTED=sample, FAIL=failure),
                                        input=sample+"\n", text=True, capture_output=True, timeout=5)
                self.assertEqual(result.returncode == 0, failure=="0")
                self.assertEqual(result.stdout.split(), ["stop","reset"]+(["start"] if failure=="0" else []))
                self.assertNotIn(sample,result.stderr+result.stdout)

    def test_limit_counts_utf8_bytes(self):
        full = "📸".encode() * 6250
        files = {"DOCKERHUB.md": full, "dockerhub-short.txt": b"a" * 100}
        check_lengths(files)
        for key in files:
            with self.subTest(key=key), self.assertRaises(ValueError):
                check_lengths({**files, key: files[key] + b"\n"})
        with self.assertRaises(ValueError):
            check_lengths({**files, "dockerhub-short.txt": b"two\nlines\n"})

    def test_drift_or_ambiguous_yaml(self):
        template = "read_only: true\n"
        example = ("```yaml\n" + template + "```\n"
                   "docker compose exec diskbeacon /diskbeacon -data /data/state -setup-code\n")
        check_compose(example, template)
        for bad in (example.replace("true", "false"), example * 2, example.replace("-setup-code", ""), ""):
            with self.assertRaises(ValueError):
                check_compose(bad, template)
