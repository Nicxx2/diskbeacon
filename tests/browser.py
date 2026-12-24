"""U01, U02 and S08. Chromium smoke test using only a temporary server and trees."""
import datetime
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
from playwright.sync_api import sync_playwright, expect

if not __debug__:
    raise RuntimeError("Run browser checks with assertions enabled")

ROOT = Path(__file__).resolve().parents[1]
OUT = os.getenv("BEACON_SCREENSHOTS")


def capture(page, name):
    if OUT:
        page.screenshot(path=str(Path(OUT) / (name + ".png")), full_page=True)


def fixture(d):
    # Screenshot-only data for a server with several distinct devices.
    def stamp(hours):
        return (datetime.datetime.now(datetime.timezone.utc)
                - datetime.timedelta(hours=hours)).isoformat()

    for i, (name, cap, free, status) in enumerate((
        ("Data NVMe", 1000, 84, "Warning"),
        ("Media library", 8000, 3420, "Normal"),
        ("Backups", 4000, 985, "Normal")
    )):
        d["Volumes"][i].update(Name=name, Path=("/srv/data", "/srv/media", "/srv/backups")[i],
                              Total=cap*10**9, Available=free*10**9,
                              Used=(cap-free-12)*10**9, Reserved=12*10**9, FreeInodes=16623394,
                              Inodes=25000000, Pool=str(i), State=status, Age=8,
                              Reason="Low available space" if i == 0 else "")
    d["Volumes"][0]["Rules"]["Critical"]=5
    d.update(Server="Home NAS", Events=[dict(ID="data", State="Warning", Reason="Low available space", Time=stamp(2))])
    d["Scans"] = {"data": dict(At=stamp(1), Compared=stamp(25), Entries=135247, Partial=False,
                       Folders=[dict(Name=n, Bytes=b*10**9, Previous=p*10**9)
                                for n,b,p in [("Photos/",404,389),("Documents/",263,257),
                                              ("Backups/",177,119),("Temporary/",60,63)]])}
    d["History"] = {"data":[dict(Time=stamp(6*(16-i)), Available=b*10**9, Total=1000*10**9)
                            for i,b in enumerate([166,164,162,165,152,150,149,150,145,141,143,131,129,130,94,86,84])]}
    return d


def accessible_controls(page):
    # Check the browser's computed names, including icon-only controls.
    for role in ("button", "link", "textbox", "combobox", "spinbutton", "checkbox"):
        expect(page.get_by_role(role, name=re.compile(r"^\s*$"))).to_have_count(0)
    assert page.locator("input[type=password]:visible").evaluate_all(
        "inputs=>inputs.every(x=>x.labels.length>0 && x.labels[0].textContent.trim())")


def check_page(page, url, key, errors):
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    page.on("request", lambda r: errors.append(r.url) if not r.url.startswith(url+"/") else None)
    home=page.goto(url)
    assert home.ok and home.headers["cache-control"]=="no-store"
    assert home.headers["referrer-policy"]=="no-referrer" and home.headers["x-content-type-options"]=="nosniff"
    csp=home.headers["content-security-policy"]
    assert all(rule in csp for rule in ("default-src 'self'", "frame-ancestors 'none'", "object-src 'none'", "base-uri 'none'"))
    code=page.get_by_label("Setup code",exact=True)
    expect(code).to_be_visible()
    accessible_controls(page)
    skip = page.get_by_role("link", name="Skip to content")
    expect(skip).to_have_count(0, timeout=1000)
    page.set_viewport_size({"width":320,"height":700})
    page.locator("#code-help summary").click()
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    page.locator("#code-help summary").click()
    page.set_viewport_size({"width":530,"height":840})
    if OUT:
        page.screenshot(path=str(Path(OUT)/"setup.png"))
    page.set_viewport_size({"width":1280,"height":900})
    user=page.get_by_label("Username",exact=True)
    password=page.get_by_label("Password",exact=True)
    repeat=page.get_by_label("Confirm password",exact=True)
    secret="temporary browser passphrase"
    code.fill(key)
    user.fill("owner")
    password.fill(secret)
    repeat.fill("different")
    page.keyboard.press("Enter")
    expect(page.locator("#auth-error")).to_contain_text("match")
    repeat.fill(secret)
    # U11. The server accepted setup, but the next read never arrives.
    # Never ask for a second administrator or replay the setup request.
    page.route("**/api/dashboard", lambda route: route.abort(), times=1)
    submissions=[]
    page.on("request", lambda r: submissions.append(1) if r.url.endswith("/api/setup") else None)
    page.keyboard.press("Enter")
    retry=page.get_by_role("button",name="Retry dashboard")
    expect(retry).to_be_focused(timeout=3000)
    expect(code).to_be_hidden()
    expect(password).to_have_value("")
    expect(page.locator("#host")).to_be_empty()
    accessible_controls(page)
    page.keyboard.press("Enter")
    expect(page.get_by_text("Storage overview")).to_be_visible()
    assert len(submissions)==1
    accessible_controls(page)
    skip.focus()
    page.keyboard.press("Enter")
    expect(page.locator("#content")).to_be_focused()
    # A second tab shares the session. Revoke it on the server and erase
    # both views even before the next five-second background check.
    cookies = [c for c in page.context.cookies() if c["name"] == "db_session"]
    assert len(cookies)==1 and cookies[0]["path"]=="/api/" and cookies[0]["httpOnly"]
    assert cookies[0]["sameSite"]=="Strict" and "db_session" not in page.evaluate("document.cookie")
    other = page.context.new_page()
    other.goto(url)
    expect(other.locator("#host")).to_contain_text("Local NAS")
    page.get_by_role("button", name="Sign out").click()
    expect(other.locator("input[name=username]")).to_be_visible(timeout=3000)
    expect(other.locator("#host")).to_be_empty()
    assert other.title()=="DiskBeacon"
    other.close()
    assert not any(c["name"]=="db_session" for c in page.context.cookies())
    assert page.request.get(url+"/api/dashboard",headers={"X-DiskBeacon":"1"}).status==401
    expect(code).to_be_hidden()
    expect(password).to_have_value("")
    expect(skip).to_have_count(0)
    accessible_controls(page)
    user.fill("owner")
    password.fill("wrong test password")
    page.keyboard.press("Enter")
    expect(page.locator("#auth-error")).to_contain_text("Invalid")
    page.route("**/api/login", lambda route: route.abort(), times=1)
    password.fill(secret)
    page.keyboard.press("Enter")
    expect(retry).to_be_focused()
    expect(password).to_have_value("")
    retry.click()
    expect(user).to_be_focused()
    expect(code).to_be_hidden()
    user.fill("owner")
    password.fill(secret)
    page.keyboard.press("Enter")
    expect(page.get_by_text("Storage overview")).to_be_visible()
    expect(page.locator("body")).not_to_contain_text(re.compile("ntfy|qBittorrent|SABnzbd|Sonarr|Radarr", re.I))
    expect(page.locator("#session input[type=password]")).to_have_count(0)
    page.locator("[data-id=data]").click()
    expect(page.locator(".hero")).to_contain_text("Storage")
    live = page.request.get(url+"/api/dashboard", headers={"X-DiskBeacon": "1"}).json()
    expected_version = (ROOT / "VERSION").read_text().strip()
    assert live["Version"] == expected_version
    expect(page.locator("#build")).to_have_text("DiskBeacon · " + expected_version)
    volume = next(v for v in live["Volumes"] if v["ID"] == "data")
    assert (volume["Total"], volume["Inodes"], volume["State"]) == (8 << 20, 128, "Normal"), \
        "Browser scan needs the private 8 MiB test filesystem"
    page.get_by_role("button", name="Scan folders").click()
    expect(page.get_by_text("Photos/", exact=True)).to_be_visible(timeout=12000)
    page.get_by_role("button", name="Drive rules").click()
    accessible_controls(page)
    page.get_by_label("Critical", exact=True).fill("15")
    page.get_by_role("button", name="Save rules").click()
    expect(page.get_by_role("alert").filter(has_text="ascending")).to_be_visible()
    page.get_by_label("Critical", exact=True).fill("4")
    page.get_by_role("button", name="Save rules").click()
    expect(page.locator(".hero")).to_contain_text("Critical at 4%")
    page.get_by_role("button", name="Connections").click()
    expect(page.locator("#panel")).to_contain_text("Storage only")
    accessible_controls(page)
    page.get_by_role("button", name="Add connection").click()
    page.get_by_role("button", name="ntfy", exact=True).click()
    expect(page.locator("#panel")).to_contain_text("approved URL")
    page.get_by_role("button", name="Overview").click()
    resp = page.request.get(url+"/api/dashboard", headers={"X-DiskBeacon": "1"}).json()
    assert resp["Volumes"][0]["Rules"]["Critical"] == 4
    assert resp["Volumes"][1]["Rules"]["Critical"] == 5
    assert resp["Volumes"][2]["State"] == "Unavailable"
    d = fixture(resp)
    page.route("**/api/dashboard", lambda route: route.fulfill(json=d))
    page.reload()
    expect(page.locator(".hero")).to_contain_text("Data NVMe")
    for mode in ("light", "dark"):
        page.emulate_media(color_scheme=mode, reduced_motion="reduce")
        for w in (320,390,768,1440):
            page.set_viewport_size({"width":w,"height":920})
            if w < 710:
                page.get_by_label("Drive",exact=True).select_option("media")
                expect(page.locator(".hero")).to_contain_text("Media library")
                page.get_by_label("Drive",exact=True).select_option("data")
            else:
                page.locator("[data-id=media]").focus()
                page.keyboard.press("Enter")
                expect(page.locator(".hero")).to_contain_text("Media library")
                page.locator("[data-id=data]").click()
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth"), (mode,w)
            capture(page, f"{mode}-{w}")
    if OUT:
        page.set_viewport_size({"width":390,"height":768})
        page.screenshot(path=str(Path(OUT)/"phone.png"))
        page.set_viewport_size({"width":1280,"height":778})
        page.emulate_media(color_scheme="light")
        page.screenshot(path=str(Path(OUT)/"overview.png"))
        page.get_by_role("button", name="Change", exact=True).click()
        page.locator("section").filter(has_text="Backups/").screenshot(path=str(Path(OUT)/"folders.png"))
        page.get_by_role("button", name="Drive rules").click()
        capture(page,"rules")
        page.get_by_role("button", name="Overview").click()
    check_protection(page,d)
    d["Volumes"][0].update(State="Critical", Reason="Critical space limit reached")
    page.reload()
    expect(page.locator(".hero .condition")).to_contain_text("Critical")
    expect(page.get_by_role("button", name=re.compile("^Scan (again|folders)$"))).to_have_count(0)
    d["Server"]="Lab <sample> & guests"
    d["Volumes"][0].update(Name="Long"*30, State="Stale", Reason="Check overdue")
    page.set_viewport_size({"width":320,"height":800})
    page.reload()
    expect(page.locator("#host")).to_have_text(d["Server"])
    expect(page.locator("#host sample")).to_have_count(0)
    expect(page.locator(".hero")).to_contain_text("No current reading")
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    d["Volumes"]=[]
    page.reload()
    expect(page.get_by_text("Add your first drive")).to_be_visible()
    page.get_by_role("button", name="Sign out").click()
    expect(user).to_be_visible()
    expect(code).to_be_hidden()
    assert not errors, errors


def check_protection(page,d):
    stamp=datetime.datetime.now(datetime.timezone.utc).isoformat()
    kinds=("qb","sab")
    d["Connections"]=[dict(Kind=k,Status="Monitor only",Volume="media",TempVolume="data",Last=stamp,BufferGB=8) for k in kinds]
    d["Protection"]=dict(Modes={"qb":"automatic","sab":"pause"},History=[],Message="",Checked=stamp,
        Rows=[dict(Token="a"*64,Kind="qb",Name="Archive collection",Need=150*10**9,Available=18*10**9,
                   Parts=[dict(Role="Temporary",Name="Data NVMe",Need=75*10**9,Available=18*10**9),
                          dict(Role="Final",Name="Media library",Need=75*10**9,Available=2996*10**9)],
                   Reason="Needs more space",Waiting=True,Status="In DiskBeacon",Decision="Waiting"),
              dict(Token="b"*64,Kind="sab",Name="Research dataset",Need=24*10**9,Available=26*10**9,
                   Parts=[dict(Role="Temporary",Name="Data NVMe",Need=8*10**9,Available=26*10**9),
                          dict(Role="Final",Name="Media library",Need=16*10**9,Available=3012*10**9)],
                   Reason="Reserved in this plan",CanExclude=True,Status="Downloading",Decision="Continue")])
    page.reload()
    page.get_by_role("button",name="View decisions").click(timeout=4000)
    expect(page.locator(".guard")).to_contain_text("Download protection")
    expect(page.locator(".drive-budget")).to_have_count(4)
    expect(page.locator(".drive-budget strong")).to_have_text("57 GB short")
    expect(page.locator(".drive-budget").nth(1)).to_contain_text("Final · Media library")
    for width in (320,390,768,1280):
        page.set_viewport_size({"width":width,"height":920})
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth"),width
    page.emulate_media(color_scheme="light")
    if OUT:
        page.locator(".guard").screenshot(path=str(Path(OUT)/"protection.png"))
    page.on("dialog",lambda dialog:dialog.accept())
    actions=[]
    def command(route):
        actions.append(route.request.post_data_json)
        route.fulfill(json=True)
    page.route("**/api/control",command)
    page.get_by_role("button",name="Cancel submission").click()
    expect(page.locator(".guard")).to_be_visible()
    accessible_controls(page)
    page.wait_for_function("() => !busy")
    page.get_by_role("button",name="Disable all").click()
    page.wait_for_function("() => !busy")
    assert [op["Action"] for op in actions]==["cancel","disable"] and actions[0]["Token"]=="a"*64
    # U17. A normal connection has no live recovery option. One verified
    # private client gains an independent opt-in and a per-job veto.
    expect(page.get_by_role("button",name="Auto pause & resume")).to_have_count(0)
    d["Connections"][1]["PrivateRecovery"]=True
    page.reload()
    page.get_by_role("button",name="View decisions").click()
    enable=page.get_by_role("button",name="Auto pause & resume")
    expect(enable).to_have_count(1)
    enable.click()
    page.wait_for_function("() => !busy")
    assert actions[-1]=={"Action":"managed","Kind":"sab"}
    d["Protection"]["Modes"]["sab"]="managed"
    d["Protection"]["Rows"][1].update(Decision="Held",Status="Paused",AutoResume=True,Reason="Waiting for stable capacity")
    page.reload()
    page.get_by_role("button",name="View decisions").click()
    expect(page.get_by_text("Will resume automatically when safe")).to_be_visible()
    expect(page.get_by_role("button",name="Resume now")).to_have_count(0)
    expect(page.get_by_role("button",name="Queue .nzb when safe")).to_be_visible()
    if OUT:
        page.locator(".guard").screenshot(path=str(Path(OUT)/"managed.png"))
    for w in (1280,390,320):
        page.set_viewport_size({"width":w,"height":920})
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    page.get_by_role("button",name="Keep paused").click()
    page.wait_for_function("() => !busy")
    assert actions[-1]=={"Action":"exclude","Token":d["Protection"]["Rows"][1]["Token"]}
    del d["Connections"][1]["PrivateRecovery"]
    receipt_id="e"*64
    receipt=dict(Kind="qb",Token=receipt_id,Name="Waiting item · eeeeeeeeee",Detached=True,
                 Reason="Reattach the original after checking the client.",Status="Queued earlier",
                 Decision="Needs file",Need=123,Available=0)
    d["Protection"].update(Modes={},Rows=[receipt])
    d["Volumes"][0]["Pinned"]=True
    page.reload()
    expect(page.get_by_text("Container reading only.",exact=False)).to_be_visible()
    page.get_by_role("button",name="View decisions").click()
    expect(page.get_by_text("Needs file")).to_be_visible()
    expect(page.get_by_role("button",name="Reattach original")).to_have_count(0)
    page.get_by_role("button",name="Forget receipt").click()
    page.wait_for_function("() => !busy")
    assert actions[-1]=={"Action":"cancel","Token":receipt_id}
    d["Protection"]["Modes"]={"qb":"automatic"}
    d["Volumes"][0].pop("Pinned")
    page.route("**/api/stage",command)
    page.reload()
    page.get_by_role("button",name="View decisions").click()
    page.set_viewport_size({"width":320,"height":920})
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    with page.expect_file_chooser(timeout=3000) as picker:
        page.get_by_role("button",name="Reattach original").click()
    picker.value.set_files({"name":"test.torrent","mimeType":"application/octet-stream","buffer":b"fixture"})
    page.wait_for_function("() => !busy")
    assert actions[-1]["Action"]=="stage" and actions[-1]["Kind"]=="qb" and actions[-1]["Token"]==receipt_id
    check_file_consent(page,d,actions)
    page.unroute("**/api/stage")
    d["Protection"].update(Modes={"qb":"automatic","sab":"automatic"},Rows=[],
                           Message="SABnzbd is processing files. New starts and restarts will wait.")
    page.reload()
    page.get_by_role("button",name="View decisions").click()
    expect(page.locator(".guard").get_by_role("status")).to_contain_text("SABnzbd is processing files")
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    d["Protection"]["Message"]=""
    page.set_viewport_size({"width":1280,"height":920})
    d["Protection"].update(Locked=True,Modes={},Rows=[],History=[dict(Kind="qb",ID="c"*64,Action="Pause",
        Result="Uncertain",Reason="Low space",Token="a"*64,Need=123,Available=0,At=stamp)])
    page.reload()
    page.get_by_role("button",name="Connections").click()
    expect(page.get_by_text("I reviewed the queue")).to_be_visible()
    expect(page.get_by_role("button",name="Auto queue")).to_have_count(0)
    expect(page.get_by_role("button",name="Auto pause & resume")).to_have_count(0)
    check_large_queue(page,d,actions)
    page.unroute("**/api/control")
    d.pop("Protection")
    d["Connections"]=[]


def check_file_consent(page,d,actions):
    # U15. A picker may remain open through ordinary polls. It must not
    # carry authority across sign-out, disarm, or removal of a receipt.
    sample={"name":"sample.torrent","mimeType":"application/octet-stream","buffer":b"fixture"}
    def pick():
        with page.expect_file_chooser(timeout=3000) as picker:
            page.get_by_role("button",name="Reattach original").click()
        page.wait_for_function("() => !busy")
        return picker.value

    before=len(actions)
    file=pick()
    page.evaluate("() => refresh()")
    file.set_files(sample)
    page.wait_for_function("() => !busy")
    assert len(actions)==before+1 and actions[-1]["Token"]=="e"*64
    before=len(actions)
    for field,disabled in (("Modes",{}),("Rows",[])):
        file=pick()
        original=d["Protection"][field]
        d["Protection"][field]=disabled
        page.evaluate("() => refresh()")
        d["Protection"][field]=original
        page.evaluate("() => refresh()")
        file.set_files(sample)
        page.wait_for_function("() => !busy")
        assert len(actions)==before,field
    file=pick()
    page.evaluate("async () => { signedOut(); await refresh(true); }")
    page.get_by_role("button",name="View decisions").click()
    file.set_files(sample)
    page.wait_for_function("() => !busy")
    assert len(actions)==before

    # Delay only the selected file. Browser automation also reads files
    # internally, so leave File.prototype untouched.
    page.evaluate("""() => {
        const click=HTMLInputElement.prototype.click;
        try {
          HTMLInputElement.prototype.click=function() {
            const transfer=new DataTransfer();
            transfer.items.add(new File(['fixture'],'sample.torrent'));
            this.files=transfer.files;
            this.files[0].arrayBuffer=()=>new Promise(done=>window.finishRead=()=>done(new ArrayBuffer(7)));
            this.dispatchEvent(new Event('change'));
          };
          pickDescriptor('qb');
        } finally { HTMLInputElement.prototype.click=click; }
    }""")
    page.wait_for_function("() => busy && !!window.finishRead", timeout=2500)
    page.route("**/api/logout",lambda route:route.fulfill(json=True),times=1)
    page.get_by_role("button",name="Sign out").click()
    expect(page.locator("input[name=username]")).to_be_visible()
    page.evaluate("() => window.finishRead()")
    page.wait_for_function("() => !busy")
    assert len(actions)==before
    expect(page.locator("#session")).to_be_hidden()


def check_large_queue(page,d,actions):
    # U14. Page position is presentation only. Send the exact job token.
    rows=[dict(Kind="qb" if i%2 else "sab", Token=f"{i:064x}", Name=f"Item {i}",
               Status="Downloading", Decision="Continue", CanExclude=True) for i in range(1,102)]
    d["Protection"].update(Locked=False,History=[],Modes={"qb":"automatic","sab":"pause"},Rows=rows)
    page.evaluate("() => refresh()")
    page.get_by_role("button",name="Next jobs").click()
    page.get_by_role("button",name="Exclude",exact=True).click()
    page.wait_for_function("() => !busy")
    assert actions[-1]=={"Action":"exclude","Token":rows[-1]["Token"]}
    expect(page.locator(".guard-row")).to_have_count(1)
    d["Protection"].update(Modes={},Rows=[])
    jobs=[dict(Client=r["Kind"],Name=r["Name"],Status="Paused",Need={"0":100},Decision="fit") for r in rows]
    d["Projection"]=dict(Jobs=jobs)
    page.evaluate("() => refresh()")
    page.get_by_role("button",name="Overview").click()
    page.get_by_role("button",name="Next jobs").click()
    expect(page.get_by_text("Item 101",exact=True)).to_be_visible()
    page.locator("[data-id=media]").click()
    expect(page.get_by_text("Item 1",exact=True)).to_have_count(0)
    page.locator("[data-id=data]").click()
    expect(page.get_by_text("Item 1",exact=True)).to_be_visible()
    d["Projection"]["Jobs"]=[dict(Client="qb",Name="Unknown route",Status="Paused",Need={},Decision="review")]
    page.evaluate("() => refresh()")
    expect(page.locator(".data-row").filter(has_text="Unknown route")).to_contain_text("Needs review")
    expect(page.locator("#panel")).not_to_contain_text("No pending downloads")
    d.pop("Projection")


def serve_fixture(original):
    # Keep Chromium outside the user namespace. Only the disposable server
    # needs a private mount, and its process exit releases the filesystem.
    sys.path.insert(0, str(ROOT / "scripts"))
    from soak import ramdisk, require
    mapping = Path("/proc/self/uid_map").read_text().split()
    require(os.readlink("/proc/self/ns/mnt") != original and os.getuid() == 0
            and len(mapping) == 3 and mapping[0] == "0" and int(mapping[1]) > 0 and mapping[2] == "1",
            "Browser fixture requires private mount and user namespaces")
    tmp = Path.cwd()
    storage = tmp / "volumes"
    storage.mkdir()
    ramdisk(storage, 8, 128)
    for folder in ("Photos", "Notes"):
        dest = storage / "data" / folder
        dest.mkdir(parents=True)
        (dest / "fixture").write_bytes(b"synthetic"*1000)
    (storage / "media").mkdir()
    config = {"Server": "Local NAS", "Volumes": [
        {"ID": k, "Name": name, "Path": str(storage / k)}
        for k, name in [("data", "Storage"), ("media", "Other"), ("missing", "Missing")]]}
    (tmp / "config").write_text(json.dumps(config))
    exe = tmp / "beacon"
    os.execv(exe, [exe, "-listen", "127.0.0.1:0", "-config", tmp / "config", "-data", tmp / "state"])


def main():
    with tempfile.TemporaryDirectory() as tmp:
        tmp=Path(tmp)
        exe=tmp/"beacon"
        subprocess.run(["go","build","-buildvcs=false","-o",exe,"./cmd/diskbeacon"],cwd=ROOT,check=True)
        proc=subprocess.Popen(["unshare", "--user", "--map-root-user", "--mount", "--propagation", "private",
                               sys.executable, "-B", Path(__file__).resolve(), "--serve-fixture",
                               os.readlink("/proc/self/ns/mnt")], cwd=tmp, stderr=subprocess.PIPE, text=True)
        try:
            line=proc.stderr.readline()
            assert "listening on" in line,line
            url="http://"+line.split()[-1]
            key=(tmp/"state"/"admin.key").read_text().strip()
            show_code=[exe,"-data",tmp/"state","-setup-code"]
            assert subprocess.check_output(show_code,text=True).strip()==key
            for extra in (["trailing"],["-health"],["-version"],["-read-only"],["-data",tmp/"state"]):
                result=subprocess.run([*show_code,*extra],capture_output=True,text=True,timeout=4)
                if result.returncode==0 or result.stdout or key in result.stderr:
                    raise AssertionError("D16 ambiguous CLI exposed output or succeeded")
            with sync_playwright() as p:
                browser=p.chromium.launch(executable_path=shutil.which("chromium") or shutil.which("google-chrome"))
                context=browser.new_context()
                check_page(context.new_page(),url,key,[])
                context.close()
                failed=subprocess.run(show_code,capture_output=True,text=True)
                assert failed.returncode and not failed.stdout and key not in failed.stderr
                # Exercise the generated self-contained review page without a server.
                offline = tmp/"offline.html"
                subprocess.run([sys.executable,"-B",ROOT/"scripts/offline.py",offline],check=True)
                demo = browser.new_page(viewport={"width":390,"height":840},has_touch=True)
                issues=[]
                demo.on("pageerror", lambda e: issues.append(str(e)))
                demo.on("request", lambda r: issues.append(r.url) if r.url.startswith("http") else None)
                demo.set_content(offline.read_text())
                expect(demo.locator(".hero")).to_contain_text("Data NVMe")
                # Exercise actual touch hit testing on both sides of the
                # narrow layout breakpoint. A visible button may be covered.
                for width in (320, 510, 511, 390):
                    demo.set_viewport_size({"width":width,"height":840})
                    demo.get_by_role("button",name="Drive rules").tap(timeout=3000)
                    expect(demo.get_by_role("button",name="Save rules")).to_be_visible()
                    demo.get_by_role("button",name="Overview").tap(timeout=3000)
                    expect(demo.locator(".hero")).to_contain_text("Data NVMe")
                demo.get_by_label("Drive",exact=True).select_option("media")
                demo.get_by_role("button",name="Scan folders").tap(timeout=3000)
                expect(demo.get_by_role("button",name="Scan again")).to_be_visible()
                demo.get_by_label("Drive",exact=True).select_option("data")
                for name in ("Connections","Add connection","ntfy","Test connection","Save connection"):
                    demo.get_by_role("button",name=name,exact=True).click(timeout=3000)
                expect(demo.locator("#panel")).to_contain_text("Simulated")
                demo.on("dialog",lambda dialog:dialog.accept())
                for name in ("Add connection","qBittorrent","Test connection","Save connection","Dry run"):
                    demo.get_by_role("button",name=name,exact=True).click(timeout=3000)
                expect(demo.locator(".guard")).to_contain_text("Would hold")
                demo.get_by_role("button",name="Auto queue",exact=True).click()
                expect(demo.locator(".guard")).to_contain_text("Archive collection")
                demo.get_by_role("button",name="Disable all",exact=True).click()
                expect(demo.locator(".guard")).to_contain_text("Needs file")
                expect(demo.get_by_role("button",name="Cancel submission")).to_have_count(0)
                expect(demo.get_by_role("button",name="Reattach original")).to_have_count(0)
                demo.get_by_role("button",name="Auto queue",exact=True).click()
                demo.get_by_role("button",name="Reattach original",exact=True).click(timeout=3000)
                expect(demo.locator(".guard")).to_contain_text("Archive collection")
                demo.get_by_role("button",name="Disable all",exact=True).click()
                demo.get_by_role("button",name="Forget receipt",exact=True).click(timeout=3000)
                expect(demo.locator(".guard-row")).to_have_count(0)
                assert not issues, issues
                browser.close()
        finally:
            proc.terminate()
            proc.wait(timeout=10)
        assert proc.returncode==0
        assert key not in proc.stderr.read()
        # Exercise the CLI recovery path on the account created by the browser.
        maintenance=[exe,"-data",tmp/"state","-reset-password-stdin"]
        for secret,success in [("short",False),("a second strong password",True)]:
            p=subprocess.run(maintenance,input=secret+"\n",capture_output=True,text=True)
            assert (p.returncode==0)==success and secret not in p.stdout+p.stderr
        for args in (["-single-volume","/"],["-single-volume",str(tmp/"volumes"),"-config",str(tmp/"config")]):
            p=subprocess.run([exe,*args,"-data",tmp/"state"],capture_output=True,timeout=4)
            assert p.returncode!=0
        print("Browser smoke passed · live local API, account setup, offline recovery and isolated layout fixtures")


if __name__=="__main__":
    if len(sys.argv) == 3 and sys.argv[1] == "--serve-fixture":
        serve_fixture(sys.argv[2])
    else:
        main()

