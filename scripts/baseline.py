"""D28. Recreate populated single-volume and JSON installations on private Linux mounts."""
import argparse
import json
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import sys
import tempfile
import time

from soak import ramdisk
from upgrade import require, server, verify_state


RULES = dict(Unit="%", Critical=2, Warning=7, Recovery=11, Dwell=5, Interval=10)


def snapshot(api, drive, multi, name="Lab"):
    d = api("dashboard")
    require(d["Server"] == name and not d["Degraded"] and not d["Readonly"], "Unexpected server state")
    require(not d.get("Protection") and not d["Connections"] and not d["Pending"],
            "Unexpected integration activation")
    volumes = {v["ID"]: v for v in d["Volumes"]}
    expected = {"data", "archive"} if multi else {"data"}
    require(set(volumes) == expected and len(d["Volumes"]) == len(expected), "Missing or duplicate drive")
    v = volumes["data"]
    require(v["Name"] == "Media" and v["Path"] == str(drive) and v["RequireMount"]
            and v["State"] == "Normal" and v["Total"] == 8 << 20, "Changed drive or capacity")
    require(v["Rules"] == RULES, "Saved thresholds lost")
    points = d["History"]["data"]
    require(points and points[0]["Total"] == v["Total"] and not d["History"].get("archive"),
            "Missing or misattributed capacity history")
    require(not d["Scanning"] and set(d["Scans"]) == {"data"}, "Unexpected scan or drive")
    scan = d["Scans"]["data"]
    require(not scan["Partial"] and scan["Entries"] == 2 and scan["Folders"], "Lost folder analysis")
    if not multi:
        require(not d["Events"], "Unexpected incident on a healthy drive")
    else:
        require(volumes["archive"]["State"] == "Unavailable", "Missing mount accepted")
        require(len(d["Events"]) == 1 and d["Events"][0]["ID"] == "archive"
                and d["Events"][0]["State"] == "Unavailable", "Incident lost or repeated")
    return points, scan, d["Events"]


def exercise(previous, current, root):
    account = dict(Username="review", Password=secrets.token_hex(24))
    drive, original = root / "media", root / "single"
    drive.mkdir()
    ramdisk(drive, 8, 256)
    (drive / "folder").mkdir()
    (drive / "folder" / "sample").write_bytes(b"sample")
    single = ("-single-volume", drive, "-drive", "Media", "-server", "Lab")
    with server(previous, original, account, True, config=single) as (api, _):
        api("rules", dict(ID="data", Rules=RULES))
        api("scan", dict(ID="data"))
        deadline = time.monotonic() + 10
        while api("dashboard")["Scanning"]:
            require(time.monotonic() < deadline, "Scan timeout")
            time.sleep(.05)
        first = snapshot(api, drive, False)
        # Only the existing folder summary is durable. Verify the one new
        # in-memory field exactly before comparing every saved field below.
        if current == previous:
            files = first[1].pop("Files", None)
            require(files and len(files) == 1 and files[0]["Name"] == "folder/sample"
                    and files[0]["Bytes"] == first[1]["Folders"][0]["Bytes"] > 0
                    and files[0]["Previous"] is None, "Missing live file detail")

    # Add a disconnected second drive before the original one. Saved rules,
    # history and the scan must stay attached to the original ID.
    config = root / "config.json"
    config.write_text(json.dumps(dict(Server="Lab", Volumes=[
        dict(ID="archive", Name="Archive", Path=str(root / "offline"), RequireMount=True),
        dict(ID="data", Name="Media", Path=str(drive), RequireMount=True)])))
    multiple = Path(shutil.copytree(original, root / "multiple"))
    flags = ("-config", config)
    with server(previous, multiple, account, config=flags) as (api, _):
        second = snapshot(api, drive, True)
        require("Files" not in second[1] and "Branches" not in second[1],
                "Private explorer details survived restart")
        require(first[:2] == second[:2], "Changing configuration lost history")

    # Open only stopped copies with the new build. Keep both old states
    # intact for rollback and use a fresh cookie jar at every startup.
    for multi, source, options, expected in ((False, original, single, first), (True, multiple, flags, second)):
        state = Path(shutil.copytree(source, root / ("new-" + source.name)))
        for attempt in range(2):
            with server(current, state, account, config=options) as (api, _):
                # D31. Only a new claim resumes guidance. Old accounts and
                # completed sessions must go directly to the dashboard.
                data = api("dashboard")
                if previous == current and attempt == 0:
                    profile = api("settings/server")
                    require(data.get("Welcome") == profile["Revision"], "First run did not survive restart")
                    saved = api("settings/server", dict(Action="finish", Revision=profile["Revision"]))
                    require(not saved["Custom"] and saved["Revision"] != profile["Revision"],
                            "Finishing setup changed defaults or left an old revision")
                    data = api("dashboard")
                require("Welcome" not in data, "Unexpected first-run prompt")
                require("Discovery" not in data and "Management" not in data, "Discovery enabled on an existing installation")
                require(snapshot(api, drive, multi) == expected, "State changed across restart")
        # D32. Enable discovery for one restart under a temporary, empty
        # scope. Both the initial and the subsequent snapshots must agree.
        with tempfile.TemporaryDirectory(dir="/tmp") as scope:
            with server(current, state, account, config=(*options, "-discover-root", scope)) as (api, _):
                deadline = time.monotonic() + 10
                while (view := api("dashboard")["Discovery"])["Checking"]:
                    require(time.monotonic() < deadline, "Discovery timeout")
                    time.sleep(.05)
                require(not view["Unavailable"] and not view["Limited"] and view["Items"] == []
                        and not view["Checked"].startswith("0001"), "Unconfirmed discovery")
                menu = api("dashboard")["Management"]
                require(len(menu["Revision"]) == 64 and menu["Rows"] == [], "Unrequested drive choices")
                require(snapshot(api, drive, multi) == expected, "Discovery changed storage")
        # D29. Exercise the same populated state with a display override.
        # Read with fresh sessions and keep the stopped originals unchanged.
        with server(current, state, account, config=options) as (api, _):
            require("Discovery" not in api("dashboard") and "Management" not in api("dashboard"), "Discovery opt-in persisted")
            current_name = api("settings/server")
            require(current_name["Name"] == current_name["Default"] == "Lab" and not current_name["Custom"],
                    "The upgrade pinned or replaced the deployment name")
            renamed = api("settings/server", dict(Action="rename", Name="Studio", Revision=current_name["Revision"]))
            require(renamed["Custom"] and renamed["Revision"] != current_name["Revision"], "Rename was not committed")
            require(snapshot(api, drive, multi, "Studio") == expected, "A rename changed monitored storage")
        with server(current, state, account, config=options) as (api, _):
            require(api("settings/server") == renamed, "Lost the saved name on restart")
            require(snapshot(api, drive, multi, "Studio") == expected, "Restart changed monitored storage")
            restored = api("settings/server", dict(Action="reset", Revision=renamed["Revision"]))
            require(not restored["Custom"] and snapshot(api, drive, multi) == expected, "Reset changed storage")
            # D34. Existing drives keep warnings until an explicit edit.
            v = next(x for x in api("dashboard")["Volumes"] if x["ID"] == "data")
            require(not v.get("WarningsOff"), "Upgrade muted an existing drive")
            api("settings/warnings", dict(ID=v["ID"], Revision=v["RulesRevision"], Enabled=False))
        with server(current, state, account, config=options) as (api, _):
            v = next(x for x in api("dashboard")["Volumes"] if x["ID"] == "data")
            require(v["WarningsOff"] and snapshot(api, drive, multi) == expected, "Warning choice lost or storage changed")
            api("settings/warnings", dict(ID=v["ID"], Revision=v["RulesRevision"], Enabled=True))
            require(not any(x.get("WarningsOff") for x in api("dashboard")["Volumes"]), "Unexpected warning preference")
            require(snapshot(api, drive, multi) == expected, "Warning edit changed storage")
        verify_state(state)
        verify_state(source)
    print("D28 single-volume and JSON restart, saved rules, scan, history and incident passed")
    print("D29 saved server name, restart, reset and independent drive history passed")
    print("D31 first-run and returning account checks passed")
    print("D34 warning choices preserved both upgrades")
    print("D33 drive choices stayed empty on both upgrades")
    print("D32 discovery opt-in and removal preserved both populated installations")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--current", type=Path, required=True)
    parser.add_argument("--previous", type=Path, help="Trusted local 0.1.0 binary for compatibility testing")
    parser.add_argument("--emulator", type=Path, help="Local user-mode emulator for both binaries")
    args = parser.parse_args()
    prefix = [args.emulator.resolve(strict=True)] if args.emulator else []
    current = [*prefix, args.current.resolve(strict=True)]
    previous = [*prefix, args.previous.resolve(strict=True)] if args.previous else current
    namespaces = [os.readlink("/proc/self/ns/" + kind) for kind in ("mnt", "net")]
    key = "DISKBEACON_BASELINE_PARENT"
    if key not in os.environ:
        # Resolve CLI paths before changing to a new, empty working directory.
        flags = ["--current", current[-1]]
        if args.previous:
            flags.extend(["--previous", previous[-1]])
        if prefix:
            flags.extend(["--emulator", prefix[0]])
        with tempfile.TemporaryDirectory() as work:
            subprocess.run(["unshare", "--user", "--map-root-user", "--mount", "--propagation", "private",
                            "--net", sys.executable, "-B", Path(__file__).resolve(), *flags],
                           cwd=work, check=True, timeout=180, env={**os.environ, key: json.dumps(namespaces)})
        return

    mounts, network = json.loads(os.environ.pop(key))
    uid = Path("/proc/self/uid_map").read_text().split()
    require(mounts != namespaces[0] and network != namespaces[1] and os.getuid() == 0
            and len(uid) == 3 and uid[0] == "0" and int(uid[1]) > 0 and uid[2] == "1",
            "Requires private mount, network and unprivileged user namespaces")
    work = Path.cwd()
    require(not any(work.iterdir()) and work.stat().st_mode & 0o777 == 0o700, "Expected private empty workspace")
    subprocess.run(["ip", "link", "set", "lo", "up"], check=True)
    if args.previous:
        require(subprocess.check_output([*previous, "-version"], timeout=10).strip() == b"0.1.0",
                "Expected a trusted 0.1.0 baseline")
    exercise(previous, current, work)


if __name__ == "__main__":
    main()
