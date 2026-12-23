"""P01. All examples are constructed, synthetic and local."""
from contextlib import redirect_stderr, redirect_stdout
import io
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from scripts import privacy


class PublicPrivacy(unittest.TestCase):
    def scan(self, name, content):
        return list(privacy.findings(name, content.encode()))

    def test_examples_and_attribution(self):
        self.assertFalse(self.scan(".env.example", "BEACON_STORAGE=/srv/archive"))
        self.assertFalse(self.scan("sample.txt", "fixture@" + "sample.invalid"))
        contact = "example@" + "example.org"
        self.assertIn((1, "email address"), self.scan("THIRD_PARTY_NOTICES.txt", contact))
        self.assertTrue(self.scan("README.md", contact))
        self.assertTrue(self.scan("THIRD_PARTY_NOTICES.txt", "ghp_" + "Z"*36))

    def test_exact_notice_contacts(self):
        name = "THIRD_PARTY_NOTICES.txt"
        data = (privacy.ROOT / name).read_bytes()
        self.assertFalse(list(privacy.findings(name, data)))
        self.assertIn("email address", {reason for _, reason in privacy.findings("copy.txt", data)})
        marker = b" \xc2\xb7 PATENTS"
        self.assertIn(marker, data)
        addition = b"example@" + b"example.org\n"
        for altered in (addition + data, data + addition, data.replace(marker, addition+marker, 1),
                        data.replace(b"@", b"x"), data + b"\n"):
            self.assertIn((0, "unreviewed third-party notices"), list(privacy.findings(name, altered)))

    def test_docker_tokens(self):
        clean = (privacy.ROOT / "docs/screenshots/setup.png").read_bytes()
        for kind in ("pat", "oat"):
            prefix = "dckr_" + kind + "_"
            sample = prefix + "xZ-0_"*7
            self.assertFalse(self.scan("README.md", "Prefix only " + prefix))
            for name, body in (("README.md", "Example " + sample + "."),
                               ("test.sh", "echo '" + sample + "' | command"),
                               ("demo.go", 'var key = "' + sample + '"'),
                               ("guide.md", "x_" + sample.upper()), ("short.txt", prefix + "-1")):
                self.assertIn((1, "Docker Hub access token"), self.scan(name, body))
            path = "docs/screenshots/" + sample + ".png"
            self.assertIn((0, "Docker Hub access token"), list(privacy.findings(path, clean)))
            out = io.StringIO()
            with redirect_stderr(out), redirect_stdout(out):
                result = privacy.check([(path, clean), ("notes.txt", ("demo\n" + sample).encode())])
            self.assertEqual(result, 1)
            self.assertIn("line 2", out.getvalue())
            self.assertNotIn(prefix, out.getvalue())
            self.assertNotIn("notes.txt", out.getvalue())

    def test_private_blob_rejection(self):
        name = "THIRD_PARTY_NOTICES.txt"
        modified = (privacy.ROOT / name).read_bytes() + b"example@" + b"example.org\n"
        oid = "a"*40
        for commit, header in ((None, f"100644 {oid} 0"), ("b"*40, f"100644 blob {oid}")):
            for path, data in ((name, modified), ("README.md", b"sample dckr_" + b"pat_" + b"z"*36),
                               ("script", b"echo dckr_" + b"oat_" + b"x"*36)):
                listing = (header + "\t" + path + "\0").encode()
                out = io.StringIO()
                with patch.object(privacy, "git", side_effect=[listing, str(len(data)).encode(), data]), \
                        redirect_stderr(out), redirect_stdout(out):
                    self.assertEqual(privacy.check(privacy.git_files(commit)), 1)
                self.assertNotIn("dckr_", out.getvalue())
                self.assertNotIn("example.org", out.getvalue())

    def test_private_paths_and_literals(self):
        for name in (".env", ".env.local", "src/.env.prod", "credentials/test",
                     "bin/file", "test.key", "state.db-wal", "jobs/a.nzb",
                     "a.torrent", "DiskBeacon-Codex-Prompt.txt", "backup.zip"):
            with self.subTest(name=name):
                self.assertTrue(self.scan(name, ""))
        sample = "fake-value-for-a-test"
        for text in ("password=" + sample, "QBIT_API_KEY=" + sample,
                     '{"to' + 'ken":' + '"' + sample + '"}', "Bearer " + sample,
                     "-----BEGIN " + "OPENSSH PRIVATE KEY-----",
                     "https://demo:" + sample + "@example.invalid",
                     "https://example.invalid/?api" + "key=" + sample,
                     "/home" + "/fake/path", "C:\\Users" + "\\sample\\demo",
                     "192.168." + "9.10", "10.0." + "0.1", "172.20." + "1.1",
                     "github_pat_" + "a"*42):
            self.assertTrue(self.scan("config.txt", text))
        self.assertTrue(self.scan("tests/browser.py", 'sec' + 'ret=' + '"' + sample + '"'))

    def test_nested_private_files(self):
        for name in ("tools/.venv/file", "test/.aws/config", "sample/.docker/config.json",
                     "notes/.config/file", "docs/.git/config", "sample/__pycache__/file.pyc",
                     "sub/.env.example", "nested/.netrc", "local/session.db-shm"):
            with self.subTest(path=name):
                self.assertTrue(self.scan(name, ""))
        self.assertIn(".venv/", (privacy.ROOT / ".gitignore").read_text().splitlines())

    def test_diagnostics_never_echo_content_or_filenames(self):
        out = io.StringIO()
        with redirect_stderr(out), redirect_stdout(out):
            result = privacy.check([("sensitive-name.txt", b"info\n" + b"api_key=" + b"private-example")])
        self.assertNotEqual(result, 0)
        self.assertIn("line 2", out.getvalue())
        for part in ("sensitive-name", "private-example", "api_key"):
            self.assertNotIn(part, out.getvalue())

    def test_image_metadata_and_unknown_binary(self):
        name = "docs/screenshots/setup.png"
        clean = (privacy.ROOT / name).read_bytes()
        self.assertFalse(list(privacy.findings(name, clean)))
        for data in (clean+b"trailing", clean.replace(b"IDAT", b"eXIf", 1), b""):
            self.assertTrue(list(privacy.findings(name, data)))
        self.assertTrue(list(privacy.findings("unknown", b"\xff")))

    def test_working_copy_does_not_follow_links(self):
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            (root / "link").symlink_to(root / "absent")
            with self.assertRaises(ValueError):
                list(privacy.working_files(root))

    def test_index_and_commit_use_object_contents(self):
        # No repository is created. Simulate the NUL-delimited output of Git.
        oid = "a"*40
        secret = b"ghp_" + b"x"*36
        for commit, header in ((None, f"100644 {oid} 0"), ("b"*40, f"100644 blob {oid}")):
            entries = (header + "\tnested/file with spaces.md\0").encode()
            with patch.object(privacy, "git", side_effect=[entries, b"40", secret]) as git:
                files = list(privacy.git_files(commit))
                git.assert_called_with("cat-file", "blob", oid)
                self.assertEqual(files, [("nested/file with spaces.md", secret)])
                self.assertTrue(list(privacy.findings(*files[0])))
        for listing in (b"", b"120000 abc 0\tlink\0", b"100644 abc 1\tconflict\0"):
            with patch.object(privacy, "git", return_value=listing):
                with self.assertRaises(ValueError):
                    list(privacy.git_files())
        with self.assertRaises(ValueError):
            list(privacy.git_files("main"))
        self.assertNotEqual(privacy.check([]), 0)
