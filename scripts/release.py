"""Validate DiskBeacon release metadata offline. This script never publishes."""
import argparse
import datetime
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[1]
NUM = r"(?:0|[1-9][0-9]*)"
VERSION = re.compile(rf"({NUM})\.({NUM})\.({NUM})(?:-(dev|rc\.([1-9][0-9]*)))?")
HEADING = re.compile(r"^## \[([^\]]+)\] - ([0-9]{4}-[0-9]{2}-[0-9]{2})$", re.M)


def rank(value):
    """Project subset of SemVer, with dev < rc.N < final for the same core."""
    match = VERSION.fullmatch(value)
    if len(value) > 128:
        raise ValueError("version exceeds Docker tag length")
    if not match:
        raise ValueError(f"invalid project version {value!r}")
    major, minor, patch, suffix, rc = match.groups()
    stage = 0 if suffix == "dev" else (1 if rc else 2)
    return int(major), int(minor), int(patch), stage, int(rc or "0")


def next_version(value, impact):
    """Suggest the next version without changing files or remote metadata."""
    proposed = increment(value, impact)
    rank(proposed)  # Advancing an RC or a string of nines can exceed the tag limit.
    return proposed


def increment(value, impact):
    major, minor, patch, stage, rc = rank(value)
    core = f"{major}.{minor}.{patch}"
    if stage < 2:
        if impact == "candidate":
            return f"{core}-rc.{rc + 1}"
        if impact == "final":
            return core
    elif impact == "patch":
        return f"{major}.{minor}.{patch + 1}"
    elif impact == "feature" or (impact == "breaking" and major == 0):
        return f"{major}.{minor + 1}.0"
    elif impact == "breaking":
        return f"{major + 1}.0.0"
    raise ValueError("use candidate or final on development builds and candidates, or patch, feature or breaking on a released version")


def tag_version(tag):
    if not tag.startswith("v"):
        raise ValueError("Git tags need one lowercase v prefix")
    version = tag[1:]
    if rank(version)[3] == 0:
        raise ValueError("development builds cannot be tagged")
    return version


def validate(value, log, tag=None, previous=None):
    key = rank(value)
    # Count indented and tab-separated Markdown headings too. Only canonical
    # level-two headings may delimit Unreleased and the release history.
    lines = [line for line in log.splitlines() if re.match(r"^ {0,3}##(?:[ \t]|$)", line)]
    if not lines or lines[0] != "## [Unreleased]" or lines.count(lines[0]) != 1:
        raise ValueError("changelog must start with one Unreleased section")
    entries = list(HEADING.finditer(log))
    if len(entries) != len(lines) - 1:
        raise ValueError("use '## [X.Y.Z] - YYYY-MM-DD' release headings")
    last = None
    last_day = None
    names = []
    for i, match in enumerate(entries):
        name, day = match.groups()
        stamp = datetime.date.fromisoformat(day)
        if last_day is not None and stamp > last_day:
            raise ValueError("release dates must be newest first")
        last_day = stamp
        entry = rank(name)
        if entry[3] == 0 or (last is not None and entry >= last):
            raise ValueError("release headings must be unique, newest version first, never dev")
        end = entries[i+1].start() if i + 1 < len(entries) else len(log)
        if not re.search(r"^- \S", log[match.end():end], re.M):
            raise ValueError(f"write release notes for {name}")
        names.append(name)
        last = entry
    if key[3] == 0:
        if names and key <= rank(names[0]):
            raise ValueError("the development version must follow the latest release")
    elif not names or names[0] != value:
        raise ValueError("VERSION must match the newest release heading")
    if previous is not None and tag is None:
        raise ValueError("--previous requires --tag")
    if tag is not None:
        if tag_version(tag) != value:
            raise ValueError("Git tag differs from VERSION")
        if previous is not None and key <= rank(tag_version(previous)):
            raise ValueError("candidate must be newer than the supplied previous tag")
        if previous is not None and names[1:2] != [previous[1:]]:
            raise ValueError("previous tag must match the immediately preceding release notes")
    return value


def check(root=ROOT, tag=None, previous=None):
    raw = (root / "VERSION").read_text(encoding="utf-8")
    value = raw.removesuffix("\n")
    log = (root / "CHANGELOG.md").read_text(encoding="utf-8")
    return validate(value, log, tag, previous)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tag", help="proposed Git tag including v")
    parser.add_argument("--previous", help="highest earlier Git release tag including v")
    parser.add_argument("--suggest", choices=("candidate", "final", "patch", "feature", "breaking"))
    args = parser.parse_args()
    try:
        version = check(ROOT, args.tag, args.previous)
        if args.suggest:
            print("Suggested version", next_version(version, args.suggest), "(no changes made)")
    except (OSError, ValueError) as error:
        print(f"Metadata error: {error}", file=sys.stderr)
        return 1
    print(f"Metadata OK: {version}")
    if args.tag:
        print(f"Git {args.tag} | Docker version tag {version}")
        print("Metadata only. Check remote refs, image digests, CI and approval separately.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
