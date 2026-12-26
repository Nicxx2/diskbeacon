"""D11. Offline upgrade, restart and backup rollback using two trusted local binaries."""
import argparse
import contextlib
import http.cookiejar
import json
import os
from pathlib import Path
import re
import secrets
import selectors
import shutil
import signal
import sqlite3
import subprocess
import tempfile
import time
import urllib.error
import urllib.request


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def verify_state(state):
    with contextlib.closing(sqlite3.connect((state / "diskbeacon.db").as_uri() + "?mode=ro", uri=True)) as db:
        require(db.execute("PRAGMA integrity_check").fetchall() == [("ok",)], "Database integrity")
        require(db.execute("PRAGMA user_version").fetchone() == (2,), "Unexpected administrator schema")


@contextlib.contextmanager
def server(command, state, account, setup=False, *, config=("-config", "config.json")):
    request = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                                            urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
    with subprocess.Popen([*command, "-listen", "127.0.0.1:0", *config, "-data", state],
                          cwd=state.parent, stderr=subprocess.PIPE, text=True) as proc:
        try:
            with selectors.DefaultSelector() as selector:
                selector.register(proc.stderr, selectors.EVENT_READ)
                require(selector.select(timeout=20), "Upgrade fixture startup timed out")
            address = re.search(r"listening on 127\.0\.0\.1:(\d+)$", proc.stderr.readline())
            require(address, "Local upgrade fixture failed to start")
            url = "http://127.0.0.1:" + address[1] + "/api/"

            def api(route, fields=None):
                body = None if fields is None else json.dumps(fields).encode()
                req = urllib.request.Request(url + route, data=body, headers={
                    "X-DiskBeacon": "1", "Content-Type": "application/json"})
                with request.open(req, timeout=18 if route in ("login", "setup") else 3) as reply:
                    return json.load(reply)

            try:
                api("dashboard")
                raise RuntimeError("Unauthenticated dashboard")
            except urllib.error.HTTPError as error:
                require(error.code == 401 and json.load(error)["setup"] == setup, "Unexpected setup status")
            if setup:
                api("setup", dict(Key=(state / "admin.key").read_text().strip(), **account))
            else:
                api("login", account)
            yield api, proc
        finally:
            proc.send_signal(signal.SIGCONT)
            proc.terminate()
            require(proc.wait(timeout=12) == 0, "Failed clean shutdown")
    verify_state(state)


def inspect(api, warning, unavailable=False):
    d = api("dashboard")
    require(not d["Degraded"] and not d.get("Protection") and not d["Connections"], "Unexpected activation")
    vol, = d["Volumes"]
    require(vol["Rules"]["Warning"] == warning, "Saved settings lost")
    if unavailable:
        require(vol["State"] == "Unavailable" and not d["Scans"], "Replaced marker accepted")
    else:
        require(vol["State"] == "Normal" and vol["Total"] > 0, "No storage measurement")
        scan = d["Scans"]["test"]
        require(not scan["Partial"] and scan["Entries"] == 4, "Scan lost")


def exercise(previous, current, work, pause):
    account = dict(Username="test", Password=secrets.token_hex(24))
    drive, state, backup = work / "disk", work / "state", work / "backup"
    drive.mkdir()
    for folder in ("a", "b"):
        (drive / folder).mkdir()
    (drive / "a/sample").write_text("sample")
    proof = drive / "proof"
    proof.touch()
    rules = dict(Unit="%", Critical=1, Warning=2, Recovery=4, Dwell=1, Interval=5)
    (work / "config.json").write_text(json.dumps(dict(Server="Test", Volumes=[
        dict(ID="test", Name="Test", Path=str(drive), Marker="proof", Rules=rules)])))
    with server(previous, state, account, True) as (api, _):
        api("rules", dict(ID="test", Rules=dict(rules, Warning=3)))
        api("scan", dict(ID="test"))
        limit = time.monotonic() + 10
        while api("dashboard")["Scanning"]:
            require(time.monotonic() < limit, "Scan timeout")
            time.sleep(.05)
        inspect(api, 3)
    shutil.copytree(state, backup)
    verify_state(backup)
    with server(current, state, account) as (api, proc):
        inspect(api, 3)
        if pause:
            proc.send_signal(signal.SIGSTOP)
            time.sleep(12)
            proc.send_signal(signal.SIGCONT)
            limit = time.monotonic() + 10
            observed = set()
            while True:
                v = api("dashboard")["Volumes"][0]
                observed.add(v["State"])
                if v["State"] == "Normal":
                    break
                require(time.monotonic() < limit, "Resume timeout")
                time.sleep(.1)
            require("Recovering" in observed, "Missed recovery after process pause")
        api("rules", dict(ID="test", Rules=rules))
    with server(current, state, account) as (api, _):
        inspect(api, 2)
    restored = work / "restored"
    shutil.copytree(backup, restored)
    with server(previous, restored, account) as (api, _):
        inspect(api, 3)
    proof.rename(drive / "original")
    proof.touch()
    for cmd, directory, warning in ((current, state, 2), (previous, restored, 3)):
        with server(cmd, directory, account) as (api, _):
            inspect(api, warning, True)
    print("D11 upgrade, restart, backup rollback, changed marker and SQLite integrity passed")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--previous", type=Path, required=True)
    parser.add_argument("--current", type=Path, required=True)
    parser.add_argument("--emulator", type=Path, help="Local user-mode emulator for both binaries")
    parser.add_argument("--pause", action="store_true", help="Also test a 12-second process suspension")
    args = parser.parse_args()
    prefix = [args.emulator.resolve(strict=True)] if args.emulator else []
    old, new = (p.resolve(strict=True) for p in (args.previous, args.current))
    require(not os.path.samefile(old, new) and old.read_bytes() != new.read_bytes(), "Need distinct builds")
    with tempfile.TemporaryDirectory() as temporary:
        exercise([*prefix, old], [*prefix, new], Path(temporary), args.pause)
