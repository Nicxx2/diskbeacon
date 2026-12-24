"""D19–D23. No remote services, real credentials or repository needed."""
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from scripts import publish as pub
from scripts import registry as reg
from scripts.artifacts import MEDIA, digest

REV = "7"*40
OLD = digest(b"previous")
VERSION = "1.2.3"


def bundle(path, version=VERSION):
    blobs = path / "blobs/sha256"
    blobs.mkdir(parents=True)

    def store(data, kind):
        d = digest(data)
        (blobs/d[7:]).write_bytes(data)
        return dict(mediaType=MEDIA+kind, digest=d, size=len(data))

    platforms = []
    for arch in ("amd64", "arm64"):
        config = store(json.dumps(dict(architecture=arch, os="linux", config={"Labels": {
            "org.opencontainers.image.version": version}})).encode(), "config.v1+json")
        manifest = {"schemaVersion": 2, "mediaType": MEDIA+"manifest.v1+json",
                    "config": config, "layers": [store(b"payload", "layer.v1.tar+gzip")]}
        platforms.append(store(json.dumps(manifest).encode(), "manifest.v1+json") |
                         dict(platform=dict(os="linux", architecture=arch)))
    index = json.dumps(dict(schemaVersion=2, mediaType=MEDIA+"index.v1+json", manifests=platforms,
                            annotations={"org.opencontainers.image.revision": REV,
                                         "org.opencontainers.image.version": version})).encode()
    (path/"index.json").write_bytes(index)
    return index


class MemoryHub:
    def __init__(self):
        self.refs = {}
        self.writes = []
        self.policy = True
        self.fail = None
        self.listed = None

    def check_policy(self):
        if not self.policy:
            raise ValueError("policy")

    def tags(self):
        return {t for t in self.refs if ":" not in t} if self.listed is None else self.listed

    def resolve(self, tag):
        if self.fail == "denied":
            raise ValueError("denied")
        return self.refs.get(tag)

    def blob(self, d, data):
        if self.fail == "blob":
            raise TimeoutError
        assert digest(data) == d

    def put(self, ref, data, kind):
        if ref.startswith("sha256:"):
            assert ref == digest(data)
            if self.fail == "platform":
                raise TimeoutError
        self.writes.append(ref)
        self.refs[ref] = digest(data)
        if self.fail == ref:
            raise TimeoutError


class Publication(unittest.TestCase):
    def setUp(self):
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.path = Path(work.name)
        self.index = bundle(self.path)
        self.d = digest(self.index)
        self.hub = MemoryHub()

    def send(self, mode="version", version=VERSION, history=()):
        pub.publish(self.hub, self.path, self.d, REV, version, history, mode)

    def test_release_sequence(self):
        self.send()
        self.assertEqual(self.hub.writes[-1], VERSION)
        self.assertEqual(len(self.hub.writes), 3)
        self.send()
        self.assertEqual(len(self.hub.writes), 3)
        self.send("latest")
        self.send("latest")
        self.assertEqual(self.hub.writes.count("latest"), 1)
        self.assertEqual(self.hub.refs["latest"], self.d)
        self.hub.refs[VERSION] = OLD
        with self.assertRaises(ValueError):
            self.send()
        self.assertEqual(len(self.hub.writes), 4)

    def test_lost_reply_and_partial(self):
        for failure in ("denied", "blob", "platform", VERSION):
            with self.subTest(failure=failure):
                self.hub = MemoryHub()
                self.hub.fail = failure
                with self.assertRaises((ValueError, TimeoutError)):
                    self.send()
                self.assertNotIn("latest", self.hub.writes)
                self.assertEqual(self.hub.writes.count(VERSION), int(failure == VERSION))
                self.hub.fail = None
                self.send()
                self.assertEqual(self.hub.writes.count(VERSION), 1)
        self.hub.fail = "latest"
        with self.assertRaises(TimeoutError):
            self.send("latest")
        self.hub.fail = None
        self.send("latest")
        self.assertEqual(self.hub.writes.count("latest"), 1)

    def test_forbidden_promotion(self):
        with self.assertRaises(ValueError):
            self.send("latest")
        self.send()
        for other in ("1.2.4", "1.12.0", "latest"):
            self.hub.refs[other] = OLD
            with self.assertRaises(ValueError):
                self.send("latest")
            del self.hub.refs[other]
        self.assertNotIn("latest", self.hub.writes)
        rc = "1.2.4-rc.2"
        self.path = self.path / "rc"
        self.d = digest(bundle(self.path, rc))
        self.send("version", rc, [VERSION])
        with self.assertRaises(ValueError):
            self.send("latest", rc, [VERSION])
        self.assertNotIn("latest", self.hub.writes)

    def test_concurrent_publication(self):
        self.hub.policy = False
        with self.assertRaises(ValueError):
            self.send()
        self.hub.policy = True
        self.assertFalse(self.hub.writes)
        for tag in (VERSION, "1.3.0"):
            self.hub = MemoryHub()
            def race(d, data):
                self.hub.refs[tag] = OLD
            self.hub.blob = race
            with self.assertRaises(ValueError):
                self.send()
            self.assertNotIn(VERSION, self.hub.writes)
        self.hub = MemoryHub()
        self.hub.listed = {VERSION}
        with self.assertRaises(ValueError):
            self.send()
        self.assertFalse(self.hub.writes)

    def test_prior_pointer_changed(self):
        stable, rc = "1.2.1", "1.2.2-rc.1"
        for remove in (True, False):
            with self.subTest(remove=remove):
                self.hub = MemoryHub()
                self.hub.refs.update({stable: OLD, rc: digest(b"rc"), "latest": OLD})
                self.send(history=[stable, rc])
                tags = self.hub.tags
                first = tags()

                def changed():
                    if remove:
                        del self.hub.refs[stable]
                    else:
                        self.hub.refs[stable] = digest(b"changed")
                    return tags()

                reads = iter((lambda: first, changed))
                with patch.object(self.hub, "tags", side_effect=lambda: next(reads)()):
                    with self.assertRaises(ValueError):
                        self.send("latest", history=[stable, rc])
                self.assertNotIn("latest", self.hub.writes)

    def test_incomplete_release_history(self):
        self.hub.refs["1.2.2"] = OLD
        with self.assertRaises(ValueError):
            self.send(history=["1.2.1", "1.2.2"])
        self.hub.refs["1.2.1"] = OLD
        with self.assertRaises(ValueError):
            self.send(history=["1.2.2"])
        self.hub.refs["latest"] = digest(b"unknown")
        with self.assertRaises(ValueError):
            self.send(history=["1.2.1", "1.2.2"])
        self.assertFalse(self.hub.writes)
        self.hub.refs["latest"] = OLD
        self.send(history=["1.2.1", "1.2.2"])
        self.assertEqual(self.hub.writes[-1], VERSION)

    def test_artifact_tampering(self):
        for revision, expected in ((REV, OLD), ("a"*40, self.d)):
            with self.assertRaises(ValueError):
                pub.publish(self.hub, self.path, expected, revision, VERSION, (), "version")
        for change in ("missing", "duplicate", "wrong", "size"):
            data = json.loads(self.index)
            platforms = data["manifests"]
            if change == "missing":
                platforms.pop()
            elif change == "duplicate":
                platforms[1] = platforms[0]
            elif change == "wrong":
                platforms.reverse()
                for desc, arch in zip(platforms, ("amd64", "arm64")):
                    desc["platform"]["architecture"] = arch
            else:
                platforms[0]["size"] += 1
            raw = json.dumps(data).encode()
            (self.path/"index.json").write_bytes(raw)
            with self.assertRaises(ValueError):
                pub.publish(self.hub, self.path, digest(raw), REV, VERSION, (), "version")
        (self.path/"index.json").write_bytes(self.index)
        (self.path/"blobs/sha256"/digest(b"payload")[7:]).write_bytes(b"damaged")
        with self.assertRaises(ValueError):
            self.send()
        self.assertFalse(self.hub.writes)

    def test_stable_upgrade(self):
        self.hub.refs.update({"1.2.2": OLD, "latest": OLD})
        with self.assertRaises(ValueError):
            self.send(history=["1.2.1"])
        self.send(history=["1.2.2"])
        self.assertEqual(self.hub.refs["latest"], OLD)
        self.send("latest", history=["1.2.2"])
        self.assertEqual(self.hub.refs["latest"], self.d)


class ReleaseEnvironment(unittest.TestCase):
    def test_release_context(self):
        env = dict(GITHUB_REF="refs/tags/v1.2.3", GITHUB_SHA=REV, GITHUB_REPOSITORY="example/local",
                   GITHUB_ACTIONS="true", GITHUB_EVENT_NAME="push", GITHUB_REF_PROTECTED="true",
                   ALLOWED_REPOSITORY="example/local", RELEASE_TARGET=reg.IMAGE, PROMOTE_STABLE="approved")
        ref = env["GITHUB_REF"]
        answers = {("cat-file", "-t", ref): "tag", ("rev-parse", ref+"^{commit}"): REV,
                   ("rev-parse", "HEAD"): REV, ("merge-base", REV, "refs/remotes/origin/main"): REV,
                   ("tag", "--list", "v*"): "v1.2.3\nv1.2.2"}
        with tempfile.TemporaryDirectory() as work, patch.object(pub.release, "ROOT", Path(work)), \
                patch.object(pub, "git", side_effect=lambda *cmd: answers[cmd]):
            (Path(work)/"CHANGELOG.md").write_text("## [Unreleased]\n" + "".join(
                f"## [{v}] - 2025-01-01\n\n- Example\n" for v in ("1.2.3", "1.2.2")))
            (Path(work)/"VERSION").write_text(VERSION+"\n")
            event = Path(work)/"push"
            event.write_text(json.dumps(dict(ref=ref, created=True, forced=False, deleted=False)))
            env["GITHUB_EVENT_PATH"] = str(event)
            real = pub.release.check
            with patch.object(pub.release, "check", side_effect=lambda **kw: real(Path(work), **kw)):
                self.assertEqual(pub.context(env, "latest"), (REV, VERSION, {"1.2.2"}))
                for key, wrong in (("GITHUB_REF", "refs/heads/main"), ("GITHUB_SHA", "b"*40),
                                   ("GITHUB_REF_PROTECTED", "false"), ("PROMOTE_STABLE", ""),
                                   ("ALLOWED_REPOSITORY", "another/local"), ("GITHUB_ACTIONS", "false"),
                                   ("RELEASE_TARGET", "other/local"), ("GITHUB_EVENT_NAME", "pull_request")):
                    with self.subTest(key=key), self.assertRaises(ValueError):
                        pub.context(env | {key: wrong}, "latest")
                for command in answers:
                    with patch.dict(answers, {command: "v1.2.3"}), self.assertRaises(ValueError):
                        pub.context(env, "version")

    def test_release_workflow(self):
        root = Path(__file__).resolve().parents[1]
        ci = (root/".github/workflows/ci.yml").read_text()
        workflow = (root/".github/workflows/release.yml").read_text()
        self.assertIn("workflow_call:", ci)
        self.assertNotIn("secrets.", ci)
        self.assertLess(ci.index("scripts/artifacts.py"), ci.index("scripts/stage.py"))
        self.assertLess(ci.index("scripts/stage.py"), ci.index("actions/upload-artifact@"))
        self.assertNotRegex(workflow, r": write|workflow_dispatch|pull_request|secrets: inherit|docker login")
        self.assertEqual(workflow.count("secrets.DOCKERHUB_TOKEN"), 2)
        for expected in ["tags: [\"**\"]", "uses: ./.github/workflows/ci.yml", "cancel-in-progress: false",
                         "needs: verify", "needs: [verify, version]", "environment: dockerhub-version",
                         "environment: dockerhub-latest", "github.event.created", "github.ref_protected",
                         "DISKBEACON_RELEASE_REPOSITORY", "DISKBEACON_PROMOTE_STABLE", reg.IMAGE,
                         "docker pull --platform", "for arch in amd64 arm64", "contents: read"]:
            self.assertIn(expected, workflow)
        for line in workflow.splitlines():
            if "uses:" in line and "uses: ./" not in line:
                self.assertRegex(line, r"@[0-9a-f]{40}(?:\s|$)")
        for mode in ("version", "latest"):
            job = workflow.split("\n  "+mode+":\n")[1].split("\n  latest:\n")[0]
            self.assertIn("fetch-depth: 0", job)
            self.assertIn("persist-credentials: false", job)
            self.assertIn("needs.verify.outputs.index", job)
            self.assertIn("needs.verify.outputs.bundle", job)
            self.assertLess(job.index("sha256sum --check"), job.index("secrets.DOCKERHUB_TOKEN"))
            self.assertIn("scripts/publish.py " + mode, job)

    def test_registry_protocol(self):
        hub = object.__new__(reg.Registry)
        hub.empty = False
        for code in (401, 403, 429, 500, 301):
            with patch.object(hub, "call", return_value=(code, {}, b"")), self.assertRaises(ValueError):
                hub.resolve(VERSION)
        for error in ("UNAUTHORIZED", "NAME_UNKNOWN", "DENIED", "MANIFEST_UNKNOWN"):
            err = json.dumps(dict(errors=[dict(code=error)])).encode()
            with patch.object(hub, "call", return_value=(404, {}, err)):
                if error == "MANIFEST_UNKNOWN":
                    self.assertIsNone(hub.resolve(VERSION))
                else:
                    with self.assertRaises(ValueError):
                        hub.resolve(VERSION)
        for path in ("http://"+reg.HOST+reg.BASE+"/blobs/uploads/ok", "//elsewhere.invalid/file",
                     "https://example.invalid"+reg.BASE+"/blobs/uploads/ok", "/v2/other/blobs/uploads/ok",
                     reg.BASE+"/blobs/uploads/ok?digest=bad", "/v2/other", "/x\nHeader: sample", ""):
            with self.assertRaises(ValueError):
                reg.upload_path(path)
        location = reg.BASE+"/blobs/uploads/abc-123?_state=example"
        self.assertEqual(reg.upload_path(location), location+"&")
        self.assertEqual(reg.upload_path("https://"+reg.HOST+location), location+"&")

    def test_registry_history(self):
        hub = object.__new__(reg.Registry)
        repo = dict(namespace=reg.OWNER, name=reg.NAME, is_private=False,
                    immutable_tags_settings=dict(enabled=True, rules=[reg.RULE]))
        with patch.object(hub, "metadata", return_value=repo):
            hub.check_policy()
        for change in (dict(namespace="other"), dict(name="another"), dict(is_private=True),
                       dict(immutable_tags_settings=dict(enabled=False, rules=[reg.RULE])),
                       dict(immutable_tags_settings=dict(enabled=True, rules=[".*"]))):
            with patch.object(hub,"metadata", return_value=repo|change), self.assertRaises(ValueError):
                hub.check_policy()
        def page(tags, headers=None):
            return 200, headers or {}, json.dumps(dict(name=reg.IMAGE, tags=tags)).encode()
        first = page(["1.0.0"], dict(Link='<unused>; rel="next"'))
        with patch.object(hub, "call", side_effect=[first, page(["1.2.0"])]) as call:
            self.assertEqual(hub.tags(), {"1.0.0", "1.2.0"})
            self.assertEqual(call.call_args.args[1], "/tags/list?n=100&last=1.0.0")
        with patch.object(hub,"call",side_effect=[first,first]), self.assertRaises(ValueError):
            hub.tags()
        missing = 404, {}, b'{"errors":[{"code":"NAME_UNKNOWN"}]}'
        with patch.object(hub, "call", return_value=missing):
            with patch.object(hub, "metadata", return_value=dict(count=1)), self.assertRaises(ValueError):
                hub.tags()
            with patch.object(hub, "metadata", return_value=dict(count=0, results=[], next=None)):
                self.assertFalse(hub.tags())
                self.assertIsNone(hub.resolve(VERSION))

    def test_ambiguous_registry_evidence(self):
        hub = object.__new__(reg.Registry)
        hub.empty = False
        denied = b'{"errors":[{"code":"DENIED","code":"MANIFEST_UNKNOWN"}]}'
        with patch.object(hub, "call", return_value=(404, {}, denied)), self.assertRaises(ValueError):
            hub.resolve(VERSION)
        with self.assertRaises(ValueError):
            reg.payload((200, {}, b'{"settings":{"enabled":false,"enabled":true}}'))

    def test_conflicting_empty_repository(self):
        hub = object.__new__(reg.Registry)
        for tags in (None, []):
            result = 200, {}, json.dumps(dict(name=reg.IMAGE, tags=tags)).encode()
            with patch.object(hub, "call", return_value=result):
                for count in (1, False, 0.0):
                    page = dict(count=count, results=[], next=None)
                    with self.subTest(tags=tags, count=count), patch.object(hub, "metadata", return_value=page):
                        with self.assertRaises(ValueError):
                            hub.tags()
                        self.assertFalse(hub.empty)
                with patch.object(hub, "metadata", return_value=dict(count=0, results=[], next=None)):
                    self.assertEqual(hub.tags(), set())
                    self.assertTrue(hub.empty)

    def test_release_installation(self):
        from scripts import docs
        for v in ("1.2.3", "1.2.3-rc.2"):
            with tempfile.TemporaryDirectory() as work:
                root = Path(work)
                docs.render(root, v, "example/local")
                yaml = (root/"compose.yaml").read_text()
                self.assertIn("image: nicxx2/diskbeacon:"+v+"\n", yaml)
                self.assertNotIn("latest", yaml)
                self.assertIn("pull_policy: missing", yaml)
                for name in ("README.md", "DOCKERHUB.md"):
                    page = (root/name).read_text()
                    docs.check_compose(page, yaml)
                    self.assertNotIn("diskbeacon:local", page)
                    self.assertNotIn("docker build ", page)
                self.assertIn("/example/local/v"+v+"/docs/screenshots", (root/"DOCKERHUB.md").read_text())
                self.assertIn("BEACON_STORAGE", yaml)
                self.assertIn("diskbeacon_state:/data", yaml)
        for version, repo in (("0.1.0-dev","example/local"),("latest","example/local"),
                              ("1.0.0","../malformed"),("1.0.0","example/a?b")):
            with tempfile.TemporaryDirectory() as work, self.assertRaises(ValueError):
                docs.render(Path(work), version, repo)

    def test_standalone_release_links(self):
        from scripts import docs
        import re
        for version in ("0.1.0-rc.1", "0.1.0"):
            with self.subTest(version=version), tempfile.TemporaryDirectory() as work:
                root = Path(work)
                docs.render(root, version, "example/local")
                raw = f"https://raw.githubusercontent.com/example/local/v{version}/"
                ref = f"https://github.com/example/local/blob/v{version}/"
                readme = (root/"README.md").read_text()
                label = "Release candidate" if "-rc." in version else "Release"
                self.assertIn(f"> **{label} {version}**", readme)
                self.assertNotIn("Build from source", readme)
                self.assertIn(f"]({raw}docs/screenshots/overview.png)", readme)
                self.assertIn(f'src="{raw}internal/beacon/web/icon.svg"', readme)
                self.assertIn(f'href="{raw}docs/screenshots/phone.png"', readme)
                self.assertIn(f"]({ref}docs/GUIDE.md#upgrading-an-earlier-install)", readme)
                self.assertIn("](#docker-compose)", readme)
                self.assertIn("](http://127.0.0.1:8787)", readme)
                for page in (readme, (root/"DOCKERHUB.md").read_text()):
                    links = re.findall(r'(?:\]\(|(?:src|href)=")([^")]+)', page)
                    for link in links:
                        self.assertTrue(link.startswith(("#", "https://", "http://127.0.0.1:")), link)
                        if link.startswith((ref, raw)):
                            path = link.removeprefix(ref).removeprefix(raw).split("#")[0]
                            self.assertTrue((docs.ROOT/path).is_file(), path)

    def test_wire_rehearsal(self):
        """Use the production auth, HTTP paths, payloads and reply validation without a socket."""
        registry = {}
        state = {}
        requests = []
        def reply(host, method, path, headers, body=None):
            requests.append((host, method, path.split("?")[0]))
            def ok(data):
                return 200, {}, json.dumps(data).encode()
            if host == reg.HUB and path == "/v2/auth/token":
                self.assertEqual(method, "POST")
                self.assertEqual(json.loads(body)["identifier"], "nicxx2")
                return ok(dict(access_token="example"))
            if host == reg.AUTH:
                self.assertTrue(headers["Authorization"].startswith("Basic "))
                return ok(dict(token="fixture"))
            if host == reg.HUB:
                self.assertEqual(headers["Authorization"], "Bearer example")
                if path == reg.INFO + "/tags?page_size=1":
                    self.assertFalse([t for t in registry if ":" not in t])
                    return ok(dict(count=0, results=[], next=None))
                self.assertEqual(path, reg.INFO)
                return ok(dict(namespace=reg.OWNER, name=reg.NAME, is_private=False,
                               immutable_tags_settings=dict(enabled=True, rules=[reg.RULE])))
            self.assertEqual(host, reg.HOST)
            self.assertEqual(headers["Authorization"], "Bearer fixture")
            self.assertTrue(path.startswith(reg.BASE+"/"))
            route = path[len(reg.BASE):]
            if route.startswith("/tags/list?"):
                return ok(dict(name=reg.IMAGE, tags=[k for k in registry if ":" not in k]))
            tag = route.rsplit("/", 1)[-1]
            if route.startswith("/manifests/"):
                if method == "PUT":
                    self.assertTrue(tag == "latest" or ":" in tag or tag not in registry)
                    self.assertEqual(json.loads(body)["mediaType"], headers["Content-Type"])
                    registry[tag] = body
                    return 201, {"Docker-Content-Digest": digest(body)}, b""
                self.assertEqual(method, "GET")
                if tag in registry:
                    return 200, {"Docker-Content-Digest": digest(registry[tag])}, registry[tag]
                return 404, {}, b'{"errors":[{"code":"MANIFEST_UNKNOWN"}]}'
            if method == "HEAD":
                return (200 if tag in state else 404), {"Docker-Content-Digest": tag}, b""
            if method == "POST":
                self.assertEqual(route, "/blobs/uploads/")
                return 202, {"Location": reg.BASE+route+"fixture?_state=demo"}, b""
            self.assertEqual(method, "PUT")
            self.assertEqual(route, "/blobs/uploads/fixture?_state=demo&digest="+digest(body))
            state[digest(body)] = body
            return 201, {"Docker-Content-Digest": digest(body)}, b""
        with tempfile.TemporaryDirectory() as work, patch.object(reg, "request", side_effect=reply):
            path = Path(work)
            data = bundle(path)
            hub = reg.Registry("disposable")
            for mode in ("version", "version", "latest", "latest"):
                pub.publish(hub, path, digest(data), REV, VERSION, (), mode)
            self.assertEqual(registry[VERSION], data)
            self.assertEqual(registry["latest"], data)
            self.assertEqual(len(state), 3)
            self.assertEqual(sum(m == "PUT" and "/manifests/" in p for _,m,p in requests), 4)

    def test_staged_bytes(self):
        from scripts import stage
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            source = root/"audit"
            blob = source/"blobs/sha256"
            index = json.loads(bundle(source))
            # Make the tiny fixture use the uncompressed format from the Docker audit.
            def replace(desc, obj):
                data = stage.encode(obj)
                (blob/digest(data)[7:]).write_bytes(data)
                desc.update(size=len(data), digest=digest(data))
            for item in index["manifests"]:
                manifest = json.loads((blob/item["digest"][7:]).read_bytes())
                manifest["layers"][0]["mediaType"] = MEDIA + "layer.v1.tar"
                config = manifest["config"]
                info = json.loads((blob/config["digest"][7:]).read_bytes())
                info["rootfs"] = dict(diff_ids=[digest(b"payload")])
                replace(config, info)
                replace(item, manifest)
            (source/"index.json").write_bytes(stage.encode(index))
            key = stage.stage(source, root/"one", VERSION, REV)
            self.assertEqual(key, stage.stage(source, root/"two", VERSION, REV))
            self.assertNotEqual(key, stage.stage(source, root/"three", VERSION, "a"*40))
            (blob/digest(b"payload")[7:]).write_bytes(b"changed")
            with self.assertRaises(ValueError):
                stage.stage(source, root/"broken", VERSION, REV)

    def test_conflicting_latest_listing(self):
        with tempfile.TemporaryDirectory() as work:
            folder = Path(work)
            expected = digest(bundle(folder))
            hub = MemoryHub()
            pub.publish(hub, folder, expected, REV, VERSION, (), "version")
            hub.listed = {VERSION, "latest"}
            with self.assertRaises(ValueError):
                pub.publish(hub, folder, expected, REV, VERSION, (), "latest")
            self.assertNotIn("latest", hub.writes)

    def test_reject_broken_approval(self):
        # A writer must never accept a branch, a forced tag move or a deleted ref.
        with tempfile.TemporaryDirectory() as work:
            event = Path(work)/"push"
            for change in ({"forced": True}, {"created": False}, {"deleted": True}, {"ref": "refs/heads/main"}):
                data = dict(ref="refs/tags/v1.2.3", created=True, forced=False, deleted=False)
                data.update(change)
                event.write_text(json.dumps(data))
                env = dict(GITHUB_REF="refs/tags/v1.2.3", GITHUB_SHA=REV, GITHUB_REPOSITORY="example/local",
                           GITHUB_ACTIONS="true", GITHUB_EVENT_NAME="push", GITHUB_REF_PROTECTED="true",
                           ALLOWED_REPOSITORY="example/local", RELEASE_TARGET=reg.IMAGE,
                           GITHUB_EVENT_PATH=str(event))
                with patch.object(pub, "git", side_effect=AssertionError("unexpected Git invocation")):
                    with self.assertRaises(ValueError):
                        pub.context(env, "version")
