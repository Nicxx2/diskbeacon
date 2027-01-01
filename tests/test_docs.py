"""Negative controls for the D05 documentation checks."""
import unittest
from scripts.docs import check_compose, check_lengths
import subprocess
import sys


class DocumentationTests(unittest.TestCase):
    def test_chart_capture_refresh(self):
        """A single detached chart may be recaptured. Other failures must surface."""
        from unittest.mock import Mock, patch
        import browser
        detached = browser.BrowserError("Locator.screenshot: Element is not attached to the DOM\nCall log:")
        failed = browser.BrowserError("Locator.screenshot: Timeout exceeded")
        page = Mock()
        shot = page.locator.return_value.screenshot
        focus, reading = Mock(), Mock()
        with patch.object(browser, "OUT", "captures"), patch.object(browser, "expect") as check:
            shot.side_effect = [detached, None]
            browser.capture_chart(page, "history", focus, reading, "84 GB")
            self.assertEqual(shot.call_count, 2)
            self.assertEqual(check.return_value.to_be_focused.call_count, 3)
            self.assertEqual(check.return_value.to_have_text.call_count, 3)
            for errors in ([failed], [detached, detached]):
                shot.reset_mock()
                shot.side_effect = errors
                with self.assertRaises(browser.BrowserError):
                    browser.capture_chart(page, "history", focus, reading, "84 GB")
                self.assertEqual(shot.call_count, len(errors))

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
                # Exercise the historical profile even for a hypothetical new pin.
                render = docs.render if v == "0.2.0" else docs.render_legacy
                render(root, v, "example/local")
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

    def test_one_paste(self):
        """D43. Inspect what a new user will actually copy, including candidate pins."""
        from scripts import docs
        from pathlib import Path
        import re
        import tempfile
        raw = (docs.ROOT/"compose.quickstart.yaml").read_text()
        local, stack = docs.quickstart(docs.ROOT)
        self.assertEqual(raw, stack)
        self.assertIn("```yaml\n"+stack+"```", local)
        guide = (docs.ROOT/"docs/GUIDE.md").read_text()
        first_run = guide.split("## First-run guide in 0.2\n", 1)[1].split("### Low-space warnings", 1)[0]
        self.assertNotIn("and a startup drive", guide)
        for phrase in ("Include more folders", "Review limits", "reader → volumes", "state volume"):
            self.assertIn(phrase, guide)
        for phrase in ("shared folders only", "Scan protection stays on", "existing stack", "ntfy"):
            self.assertIn(phrase, local)
        for page in ("README.md", "DOCKERHUB.md"):
            text = (docs.ROOT/page).read_text()
            self.assertIn("Scan protection stays on", text)
            self.assertIn("shared folders only", text)
        for option in ("private/setup.txt", "Use file", "/diskbeacon -pair-code", "Copy setup code", "-setup-code"):
            self.assertIn(option, first_run)
        self.assertNotIn("a drive configured at startup", first_run)
        current = docs.release.check()
        versions = ("0.2.1-rc.1", "0.2.1", "0.2.2-rc.1", "0.2.2", "1.2.3-rc.2", "1.2.3")
        if current not in versions and not current.endswith("-dev"):
            versions += (current,)
        for version in versions:
            with self.subTest(version=version), tempfile.TemporaryDirectory() as work:
                root = Path(work)
                docs.render(root, version, "example/local")
                yaml = (root/"compose.yaml").read_text()
                image = "nicxx2/diskbeacon:"+version
                self.assertEqual(yaml, raw.split("\n", 1)[1].replace("diskbeacon:local", image)
                                 .replace("pull_policy: never", "pull_policy: missing"))
                self.assertEqual(yaml.count("image: "+image+"\n"), 2)
                self.assertNotRegex(yaml, r"\$|BEACON_|setup-sha256|privileged|docker\.sock|:latest")
                self.assertIn("diskbeacon_state:/data", yaml)
                if version == current:
                    path = "releases/"+version+"/compose.yaml"
                    self.assertIn("]("+path+")", guide)
                    self.assertEqual((docs.ROOT/"docs"/path).read_bytes(), yaml.encode())
                    stable, public_yaml = docs.public_install(docs.ROOT)
                    if stable == version:
                        self.assertNotIn("-rc.", version)
                        self.assertEqual(public_yaml, yaml)
                    else:
                        self.assertLess(docs.release.rank(stable), docs.release.rank(version))
                        label = "Candidate source" if "-rc." in version else "Source"
                        for page in ("README.md", "DOCKERHUB.md"):
                            public = (docs.ROOT/page).read_text()
                            self.assertIn("**"+label+" "+version+"**", public)
                            self.assertNotIn(image, public)
                html = (root/"portainer.html").read_text()
                self.assertIn("<small>"+version+"</small>", html)
                self.assertEqual((root/"README.md").read_bytes(), (root/"DOCKERHUB.md").read_bytes())
                for name in ("README.md","DOCKERHUB.md"):
                    body = (root/name).read_text()
                    self.assertLessEqual(len(body.encode()), 25000)
                    self.assertIn(docs.banner(version),body)
                    self.assertNotRegex(body, r"BEACON_STORAGE|:latest|diskbeacon:local|Local preview|docker build ")
                    self.assertEqual(re.findall(r"^```yaml\n(.*?)^```$", body, re.M | re.S), [yaml])
                    before, after = body.split("```yaml")
                    self.assertNotIn("<details", before)
                    self.assertIn("Trusted LAN only",before)
                    self.assertIn("Already installed?",before)
                    self.assertIn("18787",before)
                    self.assertIn("private/setup.txt",after)
                    for text in ("Monitor selected", "Decide later", "Open dashboard", "What’s using space?", "Manage drives"):
                        self.assertIn(text, after)
                    self.assertNotIn("<!-- pinned",body)
                    self.assertIn("screenshots/folders.png",after)
                    self.assertEqual(body, docs.release_page(body,version,"example/local"))
                    self.assertEqual(body.count("Download the offline setup page"),1)
                    self.assertEqual(body.splitlines().count("docker pull "+image),1)
                    self.assertEqual(after.count("<details>"),after.count("</details>"))
                    for extra in ("Copy stack YAML","Copy setup code","Manual setup","docker compose exec"):
                        part = after.split(extra)
                        self.assertEqual(len(part),2)
                        self.assertGreater(part[0].rfind("<details>"),part[0].rfind("</details>"))
                    raw_base = "https://raw.githubusercontent.com/example/local/v"+version+"/"
                    ref = "https://github.com/example/local/blob/v"+version+"/"
                    self.assertIn(raw_base+"docs/screenshots/overview.png",before)
                    self.assertIn(raw_base+"docs/screenshots/choose-drives.png",after)
                    self.assertIn(ref+"docs/GUIDE.md#upgrading-an-earlier-install",before)
                    downloads = "https://github.com/example/local/raw/v"+version+"/docs/releases/"+version+"/"
                    for file, text in docs.install_files(docs.ROOT, version).items():
                        self.assertEqual((root/file).read_text(),text)
                        if version == docs.release.check():
                            shipped = docs.ROOT/"docs/releases"/version/file
                            self.assertEqual(shipped.read_bytes(), (root/file).read_bytes())
                        self.assertEqual(body.count(downloads+file+")"),1)
                    for link in re.findall(r"\]\(([^)]+)\)",body):
                        if link == "http://127.0.0.1:18787":
                            continue
                        self.assertTrue(link.startswith((raw_base,ref,downloads)),link)
                        if not link.startswith(downloads):
                            path = link.removeprefix(raw_base).removeprefix(ref).split("#")[0]
                            self.assertTrue((docs.ROOT/path).is_file(),path)
        with self.assertRaises(ValueError):
            docs.quickstart(docs.ROOT, "0.2.0")
        for version, repo in (("latest","example/local"),("0.2.1","../other"),("0.2.1","example/local?secret")):
            with tempfile.TemporaryDirectory() as work, self.assertRaises(ValueError):
                docs.render(Path(work),version,repo)

    def test_installation_copy_by_version(self):
        """D41. Only offer the shared-folder editor on versions with that UI."""
        import tempfile
        from pathlib import Path
        from scripts import docs
        for version in ("0.2.2-rc.1", "0.2.2", "0.2.3-rc.1", "0.2.3", "0.3.0-rc.1", "0.3.0", "0.4.0-rc.1", "0.4.0"):
            with self.subTest(version=version), tempfile.TemporaryDirectory() as work:
                root = Path(work)
                docs.render(root, version, "example/local")
                body = (root/"README.md").read_text()
                self.assertEqual(body, (root/"DOCKERHUB.md").read_text())
                docs.check_compose(body, (root/"compose.yaml").read_text())
                self.assertEqual(body.count("    image: nicxx2/diskbeacon:"+version+"\n"), 2)
                if version in ("0.3.0-rc.1", "0.3.0", "0.4.0-rc.1", "0.4.0"):
                    for name in ("compose.yaml", "compose.one-drive.yaml", "compose.two-drives.yaml", "portainer.html"):
                        shipped = docs.ROOT/"docs/releases"/version/name
                        self.assertEqual(shipped.read_bytes(), (root/name).read_bytes())
                self.assertNotIn(":latest", body)
                if docs.release.rank(version) <= docs.release.rank("0.2.2"):
                    self.assertNotIn("Manage shared folders", body)
                    self.assertNotIn("Copy full YAML", body)
                    continue
                first, steps = body.split("```yaml")
                self.assertIn("back up", first)
                self.assertIn("same stack", steps)
                self.assertIn("Low-space warnings", steps)
                self.assertIn("Recent activity", steps)
                self.assertIn("Choose folders", steps)
                self.assertIn("Manage shared folders", steps)
                self.assertIn("Copy full YAML", steps)
                self.assertIn("reader → volumes", steps)
                self.assertIn("docs/GUIDE.md#manage-shared-folders", steps)
                self.assertIn("screenshots/rules.png", steps)
                self.assertIn("screenshots/phone.png", steps)

    def test_sound_project_guide(self):
        import tempfile
        from pathlib import Path
        from scripts import docs
        for version in ("0.3.0", "0.4.0-rc.1", "0.4.0"):
            with tempfile.TemporaryDirectory() as work:
                root = Path(work)
                docs.render(root, version, "example/local")
                body = (root/"README.md").read_text()
                self.assertEqual(body, (root/"DOCKERHUB.md").read_text())
                for url in docs.BADGES:
                    self.assertEqual(body.count(url), 1)
                for phrase in ("-pair-code-wait", "Apply to other drives", "Download YAML", "docs/TASKER.md"):
                    self.assertEqual(phrase in body, version != "0.3.0")

    def test_optional_project_source_label(self):
        from scripts import docs
        for source, scope in (("0.4.0-rc.1", "Candidate source only"), ("0.4.0", "Source package")):
            page = docs.candidate_note(docs.banner("0.3.0"), source, "0.3.0")
            self.assertIn(f"Optional Android sounds for ntfy · {scope}</summary>", page)
            self.assertEqual("Candidate source" in page, "-rc." in source)

    def test_candidate_installation_drift(self):
        """A candidate and the earlier public stack must both stay reproducible."""
        import shutil
        import tempfile
        from pathlib import Path
        from scripts import docs
        candidate, stable = "0.3.0-rc.1", "0.2.2"
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            for name in (".env.example", "compose.portainer.yaml", "compose.quickstart.yaml",
                         "compose.hub.yaml", "dockerhub-short.txt", "tests/fixtures/quickstart-0.2.2.md",
                         "tests/fixtures/quickstart-0.3.0.md", "tests/fixtures/portainer-0.3.0.html", "docs/TASKER.md",
                         "docs/GUIDE.md", "docs/PROTECTION.md", "docs/quickstart.md", "docs/portainer.html"):
                (root/name).parent.mkdir(exist_ok=True, parents=True)
                shutil.copyfile(docs.ROOT/name, root/name)
            for name in ("tests/fixtures/manual", "docs/releases/0.1.0", "docs/screenshots"):
                shutil.copytree(docs.ROOT/name, root/name)
            (root/"VERSION").write_text(candidate+"\n")
            history = (docs.ROOT/"CHANGELOG.md").read_text().split("## [0.2.2] - ", 1)[1]
            (root/"CHANGELOG.md").write_text(
                "## [Unreleased]\n\n## ["+candidate+"] - 2026-12-30\n\n- Test\n\n## [0.2.2] - "+history)
            for v in (candidate, stable):
                folder = root/"docs/releases"/v
                folder.mkdir()
                docs.render(folder, v, docs.REPOSITORY, root)
            (root/"compose.yaml").write_text(docs.hub_template(root).replace(docs.PIN, stable))
            label = "> **Candidate source "+candidate+"** · The stack below installs the verified stable release.\n\n"
            public = (root/"docs/releases"/stable/"README.md").read_text()
            body = public.replace(docs.banner(stable), label+docs.banner(stable))
            for name in ("README.md", "DOCKERHUB.md"):
                (root/name).write_text(body)
            docs.check(root)
            stack = root/"docs/releases"/candidate/"compose.yaml"
            original = stack.read_text()
            for old, new in ((candidate, stable), ("18787:8787", "8800:8787"), ("read_only: true", "read_only: false")):
                self.assertIn(old, original)
                stack.write_text(original.replace(old, new, 1))
                with self.subTest(field=old), self.assertRaises(ValueError):
                    docs.check(root)
            stack.write_text(original)
            for old, new in ((label, ""), (candidate, "0.3.0-rc.2"),
                             ("## Portainer", "## Portainer\n\nUse the candidate for every install.")):
                for name in ("README.md", "DOCKERHUB.md"):
                    (root/name).write_text(body.replace(old, new))
                with self.subTest(field=old), self.assertRaises(ValueError):
                    docs.check(root)

    def test_quickstart_drift(self):
        from scripts import docs
        from pathlib import Path
        import tempfile
        import shutil
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            (root/"docs").mkdir()
            for file in ("compose.quickstart.yaml", "CHANGELOG.md", "docs/GUIDE.md", "docs/PROTECTION.md",
                         "docs/quickstart.md", "docs/portainer.html", "docs/TASKER.md"):
                shutil.copyfile(docs.ROOT/file, root/file)
            shutil.copytree(docs.ROOT/"docs/screenshots", root/"docs/screenshots")
            page = root/"docs/quickstart.md"
            body, _ = docs.quickstart(root)
            for old, new in (("read_only: true","read_only: false"),("18787:8787","8787:8787"),
                             ("diskbeacon:local\n","diskbeacon:latest\n"),("private/setup.txt","settings"),
                             ("Trusted LAN only",""),("choose-drives.png","missing.png"),
                             ("upgrading-an-earlier-install","no-such-section"),("GUIDE.md","../missing"),
                             ("```yaml","<details>\n```yaml"),("Use file","Paste"),
                             ("Copy full YAML","Deploy"),("same stack","new stack"),
                             ("reader → volumes","diskbeacon → volumes"),("rules.png","folders.png")):
                self.assertIn(old,body)
                page.write_text(body.replace(old,new,1))
                with self.subTest(change=old), self.assertRaises(ValueError):
                    docs.quickstart(root)
            page.write_text(body)
            shot=root/"docs/screenshots/choose-drives.png"
            original=shot.read_bytes()
            shot.write_bytes(b"corrupt")
            with self.assertRaises(ValueError):
                docs.quickstart(root)
            shot.write_bytes(original)
            page.write_text(body+body)
            with self.assertRaises(ValueError):
                docs.quickstart(root)

    def test_portainer_quickstart(self):
        from scripts.docs import ROOT
        raw = (ROOT/"compose.quickstart.yaml").read_text()
        header, stack = raw.split("services:\n", 1)
        self.assertIn("trusted LAN", header)
        self.assertIn("all interfaces", header)
        # Freeze every grant relative to the independently checked private profile.
        original = (ROOT/"compose.portainer.yaml").read_text().split("services:\n", 1)[1]
        expected = (original.replace('"-folder-insights"]', '"-folder-insights", "-system-folders"]')
                    .replace('"-host-discovery",', '"-host-discovery", "-setup-volume", "/pairing/private",')
                    .replace("127.0.0.1:18787", "18787")
                    .replace("diskbeacon_state:/data", "diskbeacon_state:/data\n      - setup:/pairing"))
        self.assertEqual(stack, expected + "  setup:\n")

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
            self.assertEqual(page.count("docker compose exec diskbeacon /diskbeacon -pair-code"), 1)
            self.assertEqual(page.count("docker compose up -d --wait"), 1)
            page = (ROOT/"tests/fixtures/manual"/path).read_text().splitlines()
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
        version, yaml = docs.public_install(docs.ROOT)
        image = "nicxx2/diskbeacon:"+version
        self.assertEqual(yaml.count("image: "+image+"\n"), 2)
        self.assertNotIn("${", yaml)
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            for name in ("compose.yaml", "compose.hub.yaml", "CHANGELOG.md"):
                shutil.copyfile(docs.ROOT/name, root/name)
            release = "docs/releases/"+version
            shutil.copytree(docs.ROOT/release, root/release)
            pages = [root/name for name in ("README.md", "DOCKERHUB.md")]
            original = (docs.ROOT/"README.md").read_text()
            for page in pages:
                page.write_text(original)
                check_compose(original, yaml)
            self.assertEqual(docs.public_install(root), (version, yaml))
            for page in pages:
                with self.assertRaises(ValueError):
                    page.write_text(original+"drift")
                    docs.public_install(root)
                page.write_text(original)
            for before, after in ((image, "diskbeacon:local"), ("/portainer.html)", "/missing.html)"),
                                  ("/raw/v"+version+"/", "/raw/main/"), ("/v"+version+"/docs/screenshots/", "/main/docs/screenshots/"),
                                  ("docker pull "+image, "docker pull nicxx2/diskbeacon"), ("create_host_path: false", "create_host_path: true"),
                                  ("-pair-code", "-setup-code"), ("18787:8787", "8787:8787"), ("-setup-volume", "-setup-sha256")):
                with self.subTest(before=before):
                    self.assertIn(before, original)
                    for page in pages:
                        page.write_text(original.replace(before, after))
                    with self.assertRaises(ValueError):
                        docs.public_install(root)
            for page in pages:
                page.write_text(original)
            for bad in ("latest", "v"+version, "0.1.0-dev", "999.0.0", "0.2.1-rc.1"):
                with self.subTest(tag=bad), self.assertRaises(ValueError):
                    (root/release/"compose.yaml").write_text(yaml.replace(image, "nicxx2/diskbeacon:"+bad, 1))
                    docs.public_install(root)

    def test_legacy_quick_start(self):
        from scripts import docs
        from pathlib import Path
        import tempfile
        import shutil
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            for name in ("README.md", "DOCKERHUB.md", "compose.yaml", "compose.hub.yaml", "CHANGELOG.md"):
                source = docs.ROOT if name in ("compose.hub.yaml", "CHANGELOG.md") else docs.ROOT/"tests/fixtures/manual"
                shutil.copyfile(source/name, root/name)
            version, yaml = docs.legacy_install(root, root)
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
                        docs.legacy_install(root, root)
                (root/file).write_text(original)
            hub = root/"DOCKERHUB.md"
            body = hub.read_text()
            for wrong in ("../", "https://raw.githubusercontent.com/example/local/v0.0.1/"):
                hub.write_text(body.replace(f"https://raw.githubusercontent.com/{docs.REPOSITORY}/v{version}/", wrong))
                with self.assertRaises(ValueError):
                    docs.legacy_install(root, root)
            hub.write_text(body)
            for bad in ("latest", "v"+version, "0.1.0-dev", "999.0.0"):
                with self.subTest(tag=bad), self.assertRaises(ValueError):
                    (root/"compose.yaml").write_text(yaml.replace(image, "nicxx2/diskbeacon:"+bad))
                    docs.legacy_install(root, root)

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
