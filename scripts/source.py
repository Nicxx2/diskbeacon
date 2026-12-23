"""Validate the public source list and optionally write a new source-only ZIP."""
import argparse
from pathlib import Path
import re
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

if __package__:
    from . import artifacts, privacy
else:
    import artifacts
    import privacy

MANIFEST = "scripts/source-files.txt"


def validate(files):
    # Compare against a walk, never open paths supplied by the list. Scan
    # and archive the same bytes, including dotfiles and screenshot assets.
    names = files.get(MANIFEST, b"").decode("utf-8").splitlines()
    if not names or names != sorted(files) or len({n.casefold() for n in names}) != len(names):
        raise ValueError("Source list drift. Review additions and removals locally.")
    for name in names:
        if not re.fullmatch(r"[a-zA-Z0-9._/-]+", name) or any(
                part in ("", ".", "..") or part.endswith(".") for part in name.split("/")):
            raise ValueError("Invalid source path")
    if privacy.check(files.items()):
        raise ValueError("Privacy review required before packaging")
    artifacts.check_project_license(files.get("LICENSE", b""))
    artifacts.check_notices(files.get(artifacts.NOTICES, b"").decode("utf-8"))


def package(files, path):
    validate(files)
    if path is None:
        return
    if path.suffix != ".zip":
        raise ValueError("Choose a new ZIP path")
    # Exclusive creation prevents replacement of a previous review copy.
    with ZipFile(path, "x") as archive:
        for name in sorted(files):
            member = ZipInfo("DiskBeacon/" + name)
            member.create_system = 3
            mode = 0o755 if name == "try-local.sh" else 0o644
            member.external_attr = (0o100000 | mode) << 16
            archive.writestr(member, files[name], compress_type=ZIP_DEFLATED, compresslevel=9)
    with ZipFile(path) as archive:
        if archive.namelist() != ["DiskBeacon/" + n for n in sorted(files)] or any(
                archive.read("DiskBeacon/" + n) != data for n, data in files.items()):
            raise ValueError("Source archive verification failed")
    print("Source archive verified locally. Review before sharing.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, help="New ZIP outside the source tree")
    args = parser.parse_args()
    if args.output and args.output.resolve().is_relative_to(privacy.ROOT):
        parser.error("Choose an output outside the source tree")
    package(dict(privacy.working_files(privacy.ROOT)), args.output)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError) as error:
        # Keep local paths and the contents of rejected files out of logs.
        if isinstance(error, ValueError) and not isinstance(error, UnicodeError):
            raise SystemExit(str(error)) from None
        raise SystemExit("Cannot read the source or create a new archive. Check permissions and output locally.") from None
