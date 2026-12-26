"""Negative controls for the D05 documentation checks."""
import unittest
from scripts.docs import check_compose, check_lengths
import subprocess
import sys


class DocumentationTests(unittest.TestCase):
    def test_release_discovery(self):
        """One version must survive every first-run route, including the offline copy."""
        import json
        import re
        import tempfile
        from pathlib import Path
        from scripts import docs
        v = "0.2.0-rc.1"
        with tempfile.TemporaryDirectory() as work:
            folder = Path(work)
            docs.render(folder, v, "example/local")
            setup = (folder/"portainer.html").read_text()
            self.assertIn("connect-src 'none'", setup)
            self.assertIn("crypto.getRandomValues(new Uint8Array(32))", setup)
            self.assertNotIn("diskbeacon:local", setup)
            stack = json.loads(re.search(r"^const template=(.*);$", setup, re.M)[1])
            self.assertEqual(stack.count("    image: nicxx2/diskbeacon:"+v+"\n"), 2)
            self.assertEqual(stack.count("    pull_policy: missing\n"), 2)
            self.assertIn("network_mode: none", stack)
            self.assertNotIn("privileged:", stack)
            self.assertNotIn("docker.sock", stack)
            self.assertEqual(stack.split("services:\n",1)[1],
                (docs.ROOT/"compose.portainer.yaml").read_text().split("services:\n",1)[1]
                .replace("diskbeacon:local", "nicxx2/diskbeacon:"+v).replace("pull_policy: never", "pull_policy: missing"))
            for name in ("portainer.html", "compose.one-drive.yaml", "compose.two-drives.yaml"):
                data = (folder/name).read_bytes()
                if v == docs.release.check():
                    self.assertEqual(data, (docs.ROOT/"docs/releases"/v/name).read_bytes())
                self.assertNotIn(b"diskbeacon:0.1.0", data)
                self.assertIn(b"nicxx2/diskbeacon:0.2.0-rc.1", data)
                for page in ("README.md", "DOCKERHUB.md"):
                    text = (folder/page).read_text()
                    self.assertIn("https://github.com/example/local/raw/v"+v+"/docs/releases/"+v+"/"+name, text)
                    self.assertIn("Connections", text)
                    self.assertNotIn("/docs/releases/0.1.0/", text)
                    self.assertNotIn("unreleased 0.2", text)
            # Even one mismatched service must block a release, including a
            # builder and Compose edited together to agree on a floating tag.
            local = (docs.ROOT/"compose.portainer.yaml").read_text()
            page = (docs.ROOT/"docs/portainer.html").read_text()
            damaged = local.replace("image: diskbeacon:local", "image: diskbeacon:latest", 1)
            (folder/"docs").mkdir()
            (folder/"compose.portainer.yaml").write_text(damaged)
            for template in (page, re.sub(r"^const template=(.*);$",
                    lambda _: "const template="+json.dumps(damaged)+";", page, flags=re.M)):
                (folder/"docs/portainer.html").write_text(template)
                with self.assertRaisesRegex(ValueError, "both local Portainer images"):
                    docs.install_files(folder, v)
            for unsafe in ("latest", "0.2.0-dev", "0.2.0\n", "0.2.0:extra", "0.2.0-rc.0"):
                with self.assertRaises(ValueError):
                    docs.install_files(docs.ROOT, unsafe)

    def test_stable_discovery_copy(self):
        """Stable installers and docs must agree even before the public pin advances."""
        import tempfile
        from pathlib import Path
        from scripts import docs
        for v in ("0.2.0", "0.2.1"):
            with self.subTest(version=v), tempfile.TemporaryDirectory() as work:
                root = Path(work)
                docs.render(root, v, "example/local")
                page = (root/"portainer.html").read_text()
                self.assertNotIn("Local preview", page)
                self.assertNotIn("via a proxy", page)
                self.assertIn("<small>"+v+"</small>", page)
                for name in ("README.md", "DOCKERHUB.md"):
                    body = (root/name).read_text()
                    self.assertNotIn("0.2 candidate", body)
                    self.assertNotIn("Candidate source", body)
                    self.assertNotIn("Source 0.2.0", body)
                    self.assertNotIn("Use HTTPS on shared networks", body)
                    self.assertEqual(body.count("Download the offline setup page"), 1)
                    start, manual = body.split("\n## Docker Compose\n")
                    self.assertIn("Copy stack YAML", start)
                    self.assertIn("Copy setup code", start)
                    self.assertIn("18787", start)
                    self.assertNotIn("BEACON_STORAGE", start)
                    self.assertNotIn("```yaml", start)
                    self.assertIn("BEACON_STORAGE", manual)
                    self.assertIn("Manual setup", manual.split("```yaml")[0])
                    self.assertEqual(body.count("/portainer.html)"), 1)
                    if name == "README.md":
                        before, after = manual.split("```yaml")
                        self.assertGreater(before.rfind("<details>"), before.rfind("</details>"))
                        self.assertIn("</details>", after.split("```\n", 1)[1])
                    for file in ("portainer.html", "compose.one-drive.yaml", "compose.two-drives.yaml"):
                        self.assertIn("/raw/v"+v+"/docs/releases/"+v+"/"+file, body)
                    self.assertEqual(body, docs.release_page(body, v, "example/local"))
                for file, body in docs.install_files(docs.ROOT, v).items():
                    self.assertEqual(body.encode(), (root/file).read_bytes())
                    if v == docs.release.check():
                        self.assertEqual(body.encode(), (docs.ROOT/"docs/releases"/v/file).read_bytes())

    def test_portainer_profile(self):
        import json
        import re
        from scripts.docs import ROOT
        raw = (ROOT/"compose.portainer.yaml").read_text()
        html = (ROOT/"docs/portainer.html").read_text()
        self.assertEqual(json.loads(re.search(r"^const template=(.*);$", html, re.M)[1]), raw)
        self.assertIn("connect-src 'none'", html)
        self.assertIn("crypto.getRandomValues(new Uint8Array(32))", html)
        self.assertNotRegex(html, r"localStorage|sessionStorage|document\.cookie|<script[^>]+src=")
        reader, app = raw.split("\n  diskbeacon:\n")
        self.assertNotRegex(raw, r"(?m)^\s*(?:pid|privileged|devices|cap_add|build|env_file):|docker\.sock|rshared|rslave")
        self.assertEqual(re.findall(r"^ +source: (.+)$", reader, re.M),
                         ["/proc/1/mountinfo","/etc/os-release","/mnt","/media","/srv"])
        self.assertEqual(re.findall(r"^ +target: (.+)$", reader, re.M),
                         ["/inventory","/sources/system","/sources/mnt","/sources/media","/sources/srv"])
        self.assertEqual(reader.count("type: bind"), 5)
        self.assertEqual(reader.count("read_only: true"), 6)
        self.assertEqual(reader.count("create_host_path: false"), 5)
        self.assertIn("network_mode: none", reader)
        self.assertIn('command: ["-host-reader", "-refresh-mounts", "-folder-insights"]', reader)
        self.assertIn("restart: unless-stopped", reader)
        self.assertNotIn("-folder-insights",app)
        self.assertNotIn("-refresh-mounts",app)
        self.assertNotIn("ports:",reader)
        self.assertNotIn("diskbeacon_state", reader)
        self.assertNotIn("type: bind",app)
        self.assertIn('ports: ["127.0.0.1:18787:8787"]', app)
        self.assertIn('command: ["-host-discovery",',app)
        self.assertIn("target: /reader\n        read_only: true",app)
        for part in (reader, app):
            for line in ('user: "65532:65532"', 'image: diskbeacon:local', 'pull_policy: never',
                         'cap_drop: [ALL]', 'security_opt: ["no-new-privileges:true"]', 'read_only: true'):
                self.assertIn("    "+line, part.splitlines())

    def test_discovery_guide(self):
        from scripts import docs
        guide = (docs.ROOT/"docs/GUIDE.md").read_text()
        example = docs.discovery_template(guide)
        for old, new in (("diskbeacon:local", "diskbeacon:latest"), ("source: /srv/disks", "source: /"),
                         ("read_only: true", "read_only: false"), ("cap_drop: [ALL]", "privileged: true"),
                         ("create_host_path: false", "create_host_path: true"),
                         ('"-discover-root", "/storage"', '"-discover-root", "/"'),
                         ("- state:/data", "- /var/run/docker.sock:/var/run/docker.sock")):
            with self.assertRaises(ValueError):
                docs.discovery_template(guide.replace(example, example.replace(old, new)))

    def test_build_and_setup(self):
        from scripts.docs import ROOT
        build = 'docker build --label "org.opencontainers.image.version=$(cat VERSION)" -t diskbeacon:local .'
        self.assertEqual((ROOT/"docs/GUIDE.md").read_text().splitlines().count(build), 1)
        for path in ("README.md","DOCKERHUB.md"):
            page = (ROOT/path).read_text().splitlines()
            self.assertNotIn(build, page)
            self.assertEqual(page.count("docker compose pull diskbeacon"), 1)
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

    def test_public_quick_start(self):
        from scripts import docs
        from pathlib import Path
        import tempfile
        import shutil
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            for name in ("README.md", "DOCKERHUB.md", "compose.yaml", "compose.hub.yaml", "CHANGELOG.md"):
                shutil.copyfile(docs.ROOT/name, root/name)
            version, yaml = docs.public_install(root)
            image = "nicxx2/diskbeacon:" + version
            self.assertIn("image: "+image+"\n", yaml)
            self.assertIn("pull_policy: missing", yaml)
            self.assertNotIn("DISKBEACON_VERSION", yaml)
            self.assertIn("BEACON_STORAGE:?", yaml)
            for file in ("README.md", "DOCKERHUB.md"):
                original = (root/file).read_text()
                check_compose(original, yaml)
                for bad in (original.replace(image, "diskbeacon:local"),
                            original.replace("/portainer.html)", "/missing.html)"),
                            original.replace(f"/raw/v{version}/", "/raw/main/"),
                            original.replace("docker pull "+image, "docker pull nicxx2/diskbeacon"),
                            original.replace("create_host_path: false", "create_host_path: true"),
                            original.replace("docker compose pull diskbeacon", "docker compose build"),
                            original.replace("BEACON_STORAGE=/srv/archive", "STORAGE=/srv/archive"),
                            original.replace("127.0.0.1:8787:8787", "8787:8787")):
                    with self.subTest(page=file), self.assertRaises(ValueError):
                        (root/file).write_text(bad)
                        docs.public_install(root)
                (root/file).write_text(original)
            hub = root/"DOCKERHUB.md"
            body = hub.read_text()
            for wrong in ("../", "https://raw.githubusercontent.com/example/local/v0.0.1/"):
                hub.write_text(body.replace(f"https://raw.githubusercontent.com/{docs.REPOSITORY}/v{version}/", wrong))
                with self.assertRaises(ValueError):
                    docs.public_install(root)
            hub.write_text(body)
            for bad in ("latest", "v"+version, "0.1.0-dev", "999.0.0"):
                with self.subTest(tag=bad), self.assertRaises(ValueError):
                    (root/"compose.yaml").write_text(yaml.replace(image, "nicxx2/diskbeacon:"+bad))
                    docs.public_install(root)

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
