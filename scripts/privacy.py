"""Local public-source preflight. Never echo file contents, Git errors or raw paths."""
import argparse
import hashlib
import os
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
LIMIT = 4 << 20
# Reviewed against the exact upstream licences. Never refresh from the working
# tree automatically. The contact exception belongs only to these bytes.
REVIEWED_NOTICES = "3e52511fc61623890ab2a7ab3d19d6b080b123c630a28edef16e0d816dc83181"
# Only skip local output in working copies. The Git checks have no such skips.
LOCAL = {".git", ".venv", "bin", "dist", "data", "credentials", "secrets", "backups",
         ".private", "node_modules", "screenshots", "test-results", "DiskBeacon-Codex-Prompt.txt",
         "DiskBeacon-README.html", "DiskBeacon-preview.html", "diskbeacon.json", ".env"}
PRIVATE = re.compile(
    r"(?i)(?:^|/)(?:\.env(?:\..*)?|id_(?:rsa|ed25519|ecdsa)|\.netrc|\.npmrc|\.pypirc|"
    r"\.ssh|\.aws|\.config|\.docker|\.venv|\.git|__pycache__|credentials|secrets|backups|diskbeacon\.json)(?:/|$)|"
    r"\.(?:key|pem|p12|pfx|kdbx|bak|log|db|sqlite3?|nzb|torrent|har|zip|gz|tgz|tar)(?:-.*)?$")
PATTERNS = {
    "home directory": r"(?i)(?:[/\\](?:users|home)[/\\])[^/\\\s]+",
    "private network": r"(?i)\b(?:10\.\d{1,3}|192\.168|172\.(?:1[6-9]|2\d|3[01]))\.\d{1,3}\.\d{1,3}\b|https?://[\w.-]+\.local\b",
    "credential URL": r"(?i)\b[a-z][a-z0-9+.-]*://[^\s/:@]+:[^\s/@]+@|[?&](?:api_?key|token|password|access_token)=[^&\s]+",
    "private key": r"-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----",
    "access token": r"\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{22,}|(?:AKIA|ASIA)[A-Z0-9]{16}|xox[baprs]-[\w-]{12,}|sk-[\w-]{20,})",
    "Docker Hub access token": r"(?i)dckr_(?:pat|oat)_[a-z0-9_-]+",
    "bearer credential": r"(?i)\bBearer\s+[a-z0-9._~+/-]{12,}",
}
EMAIL = re.compile(r"(?i)[\w.+-]{1,64}@([\w.-]+\.[a-z]{2,})\b")
ASSIGN = re.compile(
    r"""(?ix)(?:^|[\s{,])["']?(?:[\w-]+_)?(?:pass(?:word|wd)|api_?key|secret|token|setup_code)["']?\s*"""
    r"""(?::=|:|=)\s*(?:["']([^"'\n]+)["']|([a-z0-9_@.+/-]{6,})\s*$)""")
# Exact fake values already used by the isolated test suite.
FIXTURES = {
    "tests/browser.py": {"temporary browser passphrase", "a"},
    "tests/testdata/containerprobe.go": {"disposable container test password"},
    "internal/beacon/http_test.go": {"local-test-prompt"},
    "internal/beacon/account_test.go": {"old-password-test", "  sEcure-test-passphrase 🔑  "},
    "internal/beacon/control_test.go": {"not-current", "t"},
    "internal/beacon/providers_test.go": {"ignored"},
    "internal/beacon/protection_test.go": {"1", "2", "3"},
}


def line_findings(name, number, line, *, reviewed_contacts=False):
    for reason, pattern in PATTERNS.items():
        if re.search(pattern, line):
            yield number, reason
    if not reviewed_contacts:
        for domain in EMAIL.findall(line):
            if not domain.lower().endswith((".invalid", ".example")):
                yield number, "email address"
    for m in ASSIGN.finditer(line):
        if m[2] and name.endswith((".go", ".js", ".py")):
            continue  # unquoted source references are not string literals
        if (m[1] or m[2]) not in FIXTURES.get(name, set()):
            yield number, "literal credential"


def findings(name, data):
    # Check the path even when file contents are binary or a reviewed PNG.
    yield from line_findings(name, 0, name)
    if (name != ".env.example" and PRIVATE.search(name)) or name.split("/")[0] in LOCAL:
        yield 0, "private file"
    if len(data) > LIMIT:
        yield 0, "oversize file"
        return
    if name.startswith("docs/screenshots/") and name.endswith(".png"):
        # Chromium screenshots need only these chunks. Reject appended data too.
        pos = 8
        if data.startswith(b"\x89PNG\r\n\x1a\n"):
            while pos + 12 <= len(data):
                tag = data[pos+4:pos+8]
                size = int.from_bytes(data[pos:pos+4], "big")
                pos += 12 + size
                if tag == b"IEND" and size == 0 and pos == len(data):
                    return
                if tag not in (b"IHDR", b"IDAT"):
                    break
        yield 0, "unreviewed PNG metadata or format"
        return
    try:
        text = data.decode("utf-8")
    except UnicodeError:
        yield 0, "unreviewed binary"
        return
    if "\x00" in text:
        yield 0, "unreviewed binary"
        return
    reviewed = False
    if name == "THIRD_PARTY_NOTICES.txt":
        reviewed = hashlib.sha256(data).hexdigest() == REVIEWED_NOTICES
        if not reviewed:
            yield 0, "unreviewed third-party notices"
    for number, line in enumerate(text.splitlines(), 1):
        yield from line_findings(name, number, line, reviewed_contacts=reviewed)


def working_files(root):
    for p in sorted(root.iterdir()):
        if (root == ROOT and p.name in LOCAL) or p.name == "__pycache__":
            continue
        if p.is_symlink():
            raise ValueError
        if p.is_dir():
            yield from working_files(p)
        elif p.is_file():
            name = p.relative_to(ROOT).as_posix()
            if PRIVATE.search(name) and name != ".env.example":
                yield name, b""  # Never read a known private file.
            else:
                with p.open("rb") as f:
                    yield name, f.read(LIMIT+1)
        else:
            raise ValueError


def git(*args):
    return subprocess.run(["git", "--no-replace-objects", *args], cwd=ROOT, check=True,
                          env=dict(os.environ, GIT_NO_LAZY_FETCH="1"), timeout=30,
                          stdout=subprocess.PIPE, stderr=subprocess.DEVNULL).stdout


def git_files(commit=None):
    if commit is not None:
        if not re.fullmatch(r"[a-fA-F0-9]{40}(?:[a-fA-F0-9]{24})?", commit):
            raise ValueError
        listing = git("ls-tree", "-rz", "--full-tree", commit + "^{commit}")
    else:
        listing = git("ls-files", "--stage", "-z")
    for record in listing.rstrip(b"\0").split(b"\0"):
        header, path = record.split(b"\t", 1)
        mode, second, third = header.decode("ascii").split()
        if mode not in ("100644", "100755") or (commit and second != "blob") or (not commit and third != "0"):
            raise ValueError  # unmerged, link or submodule
        oid = third if commit else second
        if int(git("cat-file", "-s", oid)) > LIMIT:
            raise ValueError
        yield path.decode("utf-8"), git("cat-file", "blob", oid)


def check(files):
    count = errors = 0
    for name, data in files:
        count += 1
        for line, reason in findings(name, data):
            ref = hashlib.sha256(name.encode()).hexdigest()[:12]
            print(f"Privacy review required · file {ref} · line {line} · {reason}", file=sys.stderr)
            errors += 1
    if errors or not count:
        return 1
    print(f"Privacy patterns checked in {count} files. Manual public review still required.")
    return 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--staged", action="store_true", help="scan the entire Git index")
    mode.add_argument("--commit", help="scan a specific commit tree by full object ID")
    args = parser.parse_args()
    try:
        if args.staged or args.commit is not None:
            if not (ROOT / ".git").exists():
                raise ValueError
            return check(git_files(args.commit))
        if (ROOT / ".git").exists() and check(git_files()):
            return 1
        return check(working_files(ROOT))
    except (OSError, ValueError, subprocess.SubprocessError):
        print("Privacy check incomplete. Check scope, Git objects, links, sizes and permissions locally.", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
