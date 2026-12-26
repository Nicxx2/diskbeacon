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


def fixture(d, *, anchor=None):
    # Screenshot-only data for a server with several distinct devices.
    def stamp(hours):
        return ((anchor or datetime.datetime.now(datetime.timezone.utc))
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
                       Branches=[dict(Name=n, Bytes=b*10**9, Previous=238*10**9 if n=="Photos/Trips/" else None) for n,b in [
                           ("Photos/Trips/",251),("Photos/Trips/Coast/",165),("Photos/Family/",111)]],
                       Files=[dict(Name="Photos/Trips/Coast/Waves.mov", Bytes=8*10**9)],
                       Folders=[dict(Name=n, Bytes=b*10**9, Previous=p*10**9)
                                for n,b,p in [("Photos/",404,389),("Documents/",263,257),
                                              ("Backups/",177,119),("Temporary/",60,63)]])}
    d["History"] = {"data":[dict(Time=stamp(6*(16-i)), Available=b*10**9, Total=1000*10**9)
                            for i,b in enumerate([166,164,162,165,152,150,149,150,145,141,143,131,129,130,94,86,84])]}
    d["AsOf"] = stamp(0)
    return d


def check_history(page, d):
    # U40. The chart uses actual timestamps, even when the browser clock
    # and server clock disagree. Selecting a time must never write a rule.
    series = d["History"]["data"]
    slider = page.locator("#timeline")
    expect(slider).to_have_attribute("aria-valuemax", "16")
    slider.click(position={"x": 2, "y": 45})
    expect(page.locator("#picked")).to_contain_text("166 GB")
    previous = page.get_by_role("button", name="Previous reading")
    following = page.get_by_role("button", name="Next reading")
    expect(previous).to_be_disabled()
    following.click()
    expect(slider).to_have_attribute("aria-valuenow", "1")
    previous.click()
    expect(slider).to_have_attribute("aria-valuenow", "0")
    slider.press("End")
    expect(following).to_be_disabled()
    expect(page.locator("#picked")).to_contain_text("84 GB")
    slider.press("PageUp")
    expect(slider).to_have_attribute("aria-valuenow", "16")
    slider.press("PageDown")
    pinned = page.locator("#picked").inner_text()
    assert "149 GB" in pinned
    d["History"]["data"] = series[2:]
    page.evaluate("refresh(true)")
    expect(slider).to_be_focused()
    expect(slider).to_have_attribute("aria-valuenow", "4")
    expect(page.locator("#picked")).to_have_text(pinned)
    page.set_viewport_size({"width":390,"height":844})
    slider.scroll_into_view_if_needed()
    if OUT:
        page.locator(".hero + .card").screenshot(path=str(Path(OUT)/"history-phone.png"))
    # New range, old drive, single point, no samples and a long gap.
    page.locator("[data-action=range-1]").click()
    expect(slider).to_have_attribute("aria-valuemax", "3")
    daily = [series[0],series[1],series[-1]]
    d["Trend"] = dict(ID="data", Points=daily)
    with page.expect_request(lambda r:r.headers.get("x-diskbeacon-history")=="data" and r.method=="GET"):
        page.locator("[data-action=range-30]").click()
    expect(slider).to_have_attribute("aria-valuemax", "2")
    expect(slider.locator("circle")).to_have_count(1)
    expect(page.locator(".chartbox")).to_contain_text("Low 84 GB")
    page.locator("[data-action=range-365]").click()
    slider.click(position={"x": 100, "y": 45})
    # Time, rather than index, makes the second point closest.
    expect(slider).to_have_attribute("aria-valuenow", "1")
    d["Trend"]["ID"]="backup"
    page.evaluate("refresh(true)")
    expect(slider).to_have_count(0)
    expect(page.locator(".chartbox")).to_contain_text("Longer history unavailable")
    d["Trend"]=dict(ID="data",Points=[])
    page.evaluate("refresh(true)")
    expect(page.locator(".chartbox")).to_contain_text("No saved readings")
    d["Trend"]=dict(ID="data",Points=[series[-1]])
    page.evaluate("refresh(true)")
    expect(slider).to_have_count(0)
    expect(page.locator(".chartbox")).to_contain_text("84 GB")
    d.pop("Trend")
    d["History"]["data"]=series
    page.evaluate("refresh(true)")
    page.locator("[data-action=range-7]").click()
    slider.press("Home")
    page.locator("#picker").select_option("media")
    expect(slider).to_have_count(0)
    assert page.evaluate("historyView === null")
    page.locator("#picker").select_option("data")
    expect(page.locator("#picked")).not_to_contain_text("166 GB")
    # Future and pre-resize samples never get joined to the current drive.
    d["History"]["data"] = [series[0],dict(series[1], Total=1),*series[-2:],
                            dict(series[-1], Time=(datetime.datetime.fromisoformat(d["AsOf"])+datetime.timedelta(days=1)).isoformat())]
    page.evaluate("refresh(true)")
    expect(slider).to_have_attribute("aria-valuemax", "1")
    d["History"]["data"]=series
    page.evaluate("refresh(true)")
    print("U40 history range, cursor and isolation passed")
    details = page.locator(".compare summary")
    details.press("Enter")
    low = page.locator("[data-action=reading-low]")
    high = page.locator("[data-action=reading-high]")
    pin = page.locator("[data-action=reading-pin]")
    low.click()
    expect(slider).to_have_attribute("aria-valuenow","16")
    pin.click()
    high.click()
    expect(page.locator("#difference")).to_contain_text("82 GB more free")
    page.evaluate("refresh(true)")
    expect(high).to_be_focused()
    expect(page.locator("#difference")).to_contain_text("82 GB more free")
    if OUT:
        page.locator(".hero + .card").screenshot(path=str(Path(OUT)/"compare-phone.png"))
    # Corrected sample at the same time invalidates an old anchor.
    series[-1]["Available"]+=1
    page.evaluate("refresh(true)")
    expect(pin).to_have_text("Compare from here")
    series[-1]["Available"]-=1
    pin.click()
    low.click()
    expect(page.locator("#difference")).to_contain_text("82 GB less free")
    page.locator("[data-action=range-1]").click()
    expect(pin).to_have_text("Compare from here")
    page.locator("[data-action=range-7]").click()
    details.click()
    print("U41 comparison anchors and extrema passed")

    snap = d["Scans"]["data"]
    snap["Clipped"]=True
    snap["Branches"].append(dict(Name='Photos/<img src=x>/',
                                Bytes=22*10**9, Previous=None))
    page.evaluate("refresh(true)")
    for name in ("Photos/","Trips/","Coast/"):
        page.locator(".branch summary").filter(has_text=name).press("Enter")
    expect(page.locator(".inside img")).to_have_count(0)
    expect(page.locator(".inside").first).to_contain_text("<img src=x>")
    expect(page.locator(".inside").first).to_contain_text("Waves.mov")
    expect(page.locator(".inside").first).to_contain_text("+13 GB")
    expect(page.locator("#panel")).to_contain_text("Detail limit reached")
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    page.locator("[data-action=growth]").click()
    page.evaluate("refresh(true)")
    expect(page.locator(".branch[open]")).to_have_count(3)
    snap["Branches"].pop()
    snap.pop("Clipped")
    page.evaluate("refresh(true)")
    if OUT:
        page.locator(".branch").first.locator("..").locator("..").screenshot(path=str(Path(OUT)/"explorer-phone.png"))
    snap["At"]=d["AsOf"]
    page.evaluate("refresh(true)")
    expect(page.locator(".branch[open]")).to_have_count(0)
    page.locator("[data-action=size]").click()
    print("U42 bounded snapshot explorer passed")


def accessible_controls(page):
    # Check the browser's computed names, including icon-only controls.
    for role in ("button", "link", "textbox", "combobox", "spinbutton", "checkbox", "switch"):
        expect(page.get_by_role(role, name=re.compile(r"^\s*$"))).to_have_count(0)
    assert page.locator("input[type=password]:visible").evaluate_all(
        "inputs=>inputs.every(x=>x.labels.length>0 && x.labels[0].textContent.trim())")


def check_drive_edges(page):
    # U18. Exercise the actual renderers with legal IDs that collide with object members.
    failures = page.evaluate("""() => {
        const failures = [], original = data;
        try {
            data = {...data, Scans: {}, History: {}};
            const v = {...data.Volumes[0], ID: 'empty', State: 'Normal'};
            for (const ID of ['constructor', 'toString', 'hasOwnProperty']) {
                try {
                    const html = overview({...v, ID});
                    if (!html.includes('Scan folders') || html.includes('Scan again')) failures.push(ID);
                } catch { failures.push(ID); }
            }
            const complete = {...original.Scans.data, Folders: [], Entries: 0, Skipped: 0};
            data.Scans.empty = complete;
            if (!folders(v).includes('No allocated files found')) failures.push('complete empty');
            data.Scans.empty = {...complete, Partial: true, Skipped: 1, Message: ''};
            if (folders(v).includes('No allocated files found') || !folders(v).includes('incomplete'))
                failures.push('partial empty');
            data.Scans.empty.Folders = [{Name: "Unreadable", Bytes: 0, Previous: null}];
            if (folders(v).includes("Unreadable") || !folders(v).includes("incomplete"))
                failures.push("incomplete group shown as zero");
            data.Scans.constructor = complete;
            if (!overview({...v, ID: "constructor"}).includes("Scan again"))
                failures.push("own entry ignored");
            for (const scans of [{}, {empty: complete}]) {
                data.Scans = scans;
                // Critical remains latched when a reading improves only to warning.
                const html = overview({...v, State: 'Critical', Reason: 'Below recovery limit'});
                if (html.includes('Scan on demand') || html.includes('data-action="scan"') ||
                    !html.includes('Scanning is paused') || !html.includes('warning limits'))
                    failures.push('critical');
            }
        } finally { data = original; }
        return failures;
    }""")
    assert not failures, failures
    print("U18 drive identities, partial scans and critical guidance passed")


def check_web_connections(page, d):
    calls, saved = [], {}
    before = page.viewport_size
    def reply(route):
        b = route.request.post_data_json
        kind, op = b["Kind"], b["Action"]
        calls.append((kind, op))
        if op == "open":
            return route.fulfill(json=dict(Revision="a"*64, Fields=saved.get(kind), Protected=["data"]))
        if op == "test":
            assert b["Secret"] and b["Fields"]["URL"].startswith("https://")
            if kind == "ntfy":
                assert b["Topic"] and b["Fields"]["Events"] == ["Warning", "Critical", "Unavailable"]
                assert b["Fields"]["Drives"]
            else:
                assert b["Fields"]["Volume"] == "data"
                assert b["Fields"]["BufferGB"] == 0
            saved[kind] = b["Fields"]
            return route.fulfill(json=dict(Ticket="test-only"))
        assert "Fields" not in b and "Secret" not in b and "Topic" not in b
        if op == "disconnect":
            assert b["Revision"] == "b"*64
            d["Connections"] = [c for c in d["Connections"] if c["Kind"] != kind]
            del d["WebLinks"][kind]
        elif op == "save":
            assert b["Ticket"] == "test-only"
            d["Connections"].append(dict(Kind=kind, Volume=saved[kind].get("Volume", ""),
                                          Status="Alerts enabled" if kind=="ntfy" else "Monitor only"))
            d.setdefault("WebLinks", {})[kind] = "b"*64
        elif op == "send":
            assert kind == "ntfy" and b["Ticket"] == "test-only"
            if calls.count((kind,op)) == 1:
                return route.fulfill(status=400,json={"error":"Test was refused"})
        else:
            assert op == "cancel"
        route.fulfill(json={})
    page.route("**/api/settings/connection", reply)
    button = lambda name: page.get_by_role("button", name=name, exact=True)
    field = lambda name: page.locator("#service [name="+name+"]")
    page.set_viewport_size(dict(width=390, height=844))
    button("Connections").click()
    for kind, name in (("ntfy","ntfy"), ("qb","qBittorrent"), ("sab","SABnzbd")):
        button("Add connection").click()
        button(name).click()
        expect(button("Test connection")).to_be_visible()
        assert page.locator("#notice").is_hidden(), "stale message covers form"
        expect(button("Save connection")).to_have_count(0)
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
        capture(page, "connect-"+kind)
        if kind == "ntfy":
            expect(field("URL")).to_have_value("https://ntfy.sh")
            field("Topic").fill("demo")
            page.locator("#notify-options summary").click()
            page.locator("#notify-filter summary").click()
            page.get_by_label("Recovered",exact=True).uncheck()
            if d.get("Discovery"):
                expect(page.get_by_label("New storage detected",exact=True)).not_to_be_checked()
        else:
            field("URL").fill("https://service.example/")
            if kind=="qb":
                field("Username").fill("reader")
            field("Volume").select_option("data")
            field("Prefix").fill("/downloads")
        field("Secret").fill("demo")
        page.evaluate("refresh()")
        expect(field("Secret")).to_have_value("demo")
        button("Test connection").click()
        if kind == "ntfy":
            expect(button("Save connection")).to_have_count(0)
            button("Send test notification").click()
            expect(page.locator(".service-editor .error")).to_contain_text("refused")
            expect(button("Save connection")).to_have_count(0)
            button("Test connection").click()
            button("Send test notification").click()
        elif kind == "qb":
            button("Change").click()
            expect(button("Save connection")).to_have_count(0)
            button("Test connection").click()
        expect(field("Secret")).to_be_disabled()
        button("Save connection").click()
        expect(button("Edit")).to_have_count(len(saved))
    capture(page, "connected-phone")
    button("Edit").first.click()
    expect(field("Topic")).to_have_value("")
    expect(field("Secret")).to_have_value("")
    button("Back").click()
    for count in (2,1,0):
        page.once("dialog", lambda dialog: dialog.accept())
        button("Disconnect").first.click()
        expect(button("Edit")).to_have_count(count)
    assert [k for k,op in calls if op == "save"] == ["ntfy","qb","sab"]
    assert page.evaluate("![localStorage,sessionStorage].some(s => JSON.stringify(s).includes('demo'))")
    d.pop("WebLinks")
    page.unroute("**/api/settings/connection")
    page.set_viewport_size(before)
    button("Overview").click()
    print("U38 website alerts and both download clients passed")


def check_ntfy_confirmation(page):
    # U19. The browser must never enable save on health alone or after a failed resend.
    calls = []

    def post(route):
        action = route.request.post_data_json["Action"]
        calls.append(action)
        if action == "send" and calls.count("send") == 2:
            return route.fulfill(status=403, json={"error": "Delivery refused"})
        route.fulfill(json=True)

    page.route("**/api/providers", lambda route: route.fulfill(json=[dict(Kind="ntfy", URL="https://notify.example")]))
    page.route("**/api/connection", post)
    button = lambda name: page.get_by_role("button", name=name, exact=True)
    for name in ("Connections", "Add connection", "ntfy", "Test connection"):
        button(name).click()
    send = button("Send test notification")
    save = button("Save connection")
    expect(send).to_be_visible()
    expect(save).to_have_count(0)
    send.click()
    expect(save).to_be_enabled()
    send.click()
    expect(page.locator(".error")).to_contain_text("Delivery refused")
    expect(save).to_have_count(0)
    button("Test connection").click()
    send.click()
    save.click()
    expect(button("Add connection")).to_be_visible()
    assert calls == ["test", "send", "send", "test", "send", "save"], calls
    page.unroute("**/api/connection")
    page.unroute("**/api/providers")
    button("Overview").click()
    print("U19 explicit ntfy send and failed resend passed")


def check_server_settings(page, other):
    page.set_viewport_size({"width":320,"height":700})
    assert page.locator("#host span").evaluate("el => el.scrollWidth<=el.clientWidth"), "Short name clipped"
    dialog = page.get_by_role("dialog", name="Server settings")
    field = page.get_by_label("Server name", exact=True)
    edit = page.locator("#host button")
    pencil = edit.locator(".ico")
    page.mouse.move(0, 0)
    expect(pencil).to_have_css("opacity", "0")
    edit.hover()
    expect(pencil).to_have_css("opacity", "1")
    page.mouse.move(0, 0)
    page.locator("#theme").focus()
    page.keyboard.press("Shift+Tab")
    expect(edit).to_be_focused()
    expect(pencil).to_have_css("opacity", "1")
    other.locator("#host button").click()
    other.locator("#server-name").fill("Older draft")
    edit.click()
    expect(field).to_be_focused()
    expect(field).to_have_value("Local NAS")
    accessible_controls(page)
    assert page.evaluate("document.documentElement.scrollWidth<=innerWidth")
    field.fill("Lab <sample> & Home")
    page.keyboard.press("Enter")
    expect(dialog).to_be_hidden()
    expect(edit).to_be_focused()
    expect(edit).to_have_text("Lab <sample> & Home")
    expect(edit.locator("sample")).to_have_count(0)
    assert "Lab <sample> & Home" in page.title()
    other.locator("#server-save").click()
    expect(other.locator("#server-error")).to_contain_text("changed elsewhere")
    expect(other.locator("#server-save")).to_be_disabled()
    expect(other.locator("#server-name")).to_have_value("Older draft")
    other.keyboard.press("Escape")
    page.reload()
    expect(edit).to_have_text("Lab <sample> & Home")
    edit.click()
    expect(field).to_have_value("Lab <sample> & Home")
    expect(page.locator("#server-default bdi")).to_have_text("Local NAS")
    field.fill("Studio")
    writes = []

    def lost_reply(route):
        writes.append(route.request.method)
        assert route.fetch().ok
        route.abort()

    page.route("**/api/settings/server", lost_reply, times=1)
    page.locator("#server-save").click()
    expect(page.locator("#server-error")).to_contain_text("confirm the save")
    expect(field).to_have_value("Studio")
    expect(page.locator("#server-save")).to_be_disabled()
    expect(page.locator("#server-reset")).to_be_disabled()
    page.locator("#server-cancel").click()
    edit.click()
    expect(field).to_have_value("Studio")
    assert writes==["POST"]
    page.locator("#server-reset").click()
    expect(dialog).to_be_hidden()
    expect(edit).to_have_text("Local NAS")
    page.set_viewport_size({"width":1280,"height":900})
    other.locator("#host button").click()
    other.locator("#server-name").fill("Private draft")


def check_warnings(page, url):
    # U30. Exercise a real committed change with a dropped response, then
    # a separate edit while this tab has a different limit in its draft.
    api = url+"/api/"
    headers = {"X-DiskBeacon": "1"}
    def drive():
        return next(v for v in page.request.get(api+"dashboard", headers=headers).json()["Volumes"] if v["ID"] == "data")

    switch = page.get_by_role("switch", name="Low-space warnings", exact=True)
    save = page.get_by_role("button", name="Save rules")
    page.get_by_role("button", name="Drive rules").click()
    expect(switch).to_be_checked()
    switch.focus()
    page.keyboard.press("Space")
    expect(switch).not_to_be_checked()
    expect(page.locator("#rule-fields")).to_be_hidden()
    page.evaluate("refresh()")
    expect(switch).to_be_focused()
    expect(switch).not_to_be_checked()
    attempts = []
    def lose(route):
        attempts.append(route.request.post_data_json)
        assert route.fetch().status == 200
        route.abort()
    page.route("**/api/settings/warnings", lose)
    save.click()
    expect(page.locator("#rules .error")).to_contain_text("unconfirmed")
    page.evaluate("refresh()")
    expect(switch).not_to_be_checked()
    page.unroute("**/api/settings/warnings", lose)
    assert len(attempts)==1 and set(attempts[0])=={"Revision","ID","Enabled"}
    v = drive()
    assert v["WarningsOff"] and v["Rules"]["Critical"]==4
    page.get_by_role("button", name="Cancel").click()
    expect(page.locator(".hero")).to_contain_text("Low-space warnings off")
    page.get_by_role("button", name="Drive rules").click()
    switch.click()
    critical = page.get_by_label("Critical", exact=True)
    critical.fill("3")
    switch.click()
    expect(critical).to_be_visible()
    expect(critical).to_have_value("3")
    switch.click()
    result = page.request.post(api+"settings/warnings", headers=headers, data=dict(ID="data", Revision=v["RulesRevision"], Enabled=True))
    assert result.status == 200
    page.evaluate("refresh()")
    expect(critical).to_have_value("3")
    expect(save).to_be_disabled()
    page.get_by_role("button", name="Reload rules").click()
    expect(critical).to_have_value("4")
    expect(switch).to_be_checked()
    page.get_by_role("button", name="Cancel").click()
    assert not drive().get("WarningsOff")
    print("U30 warning preference, stale draft and interrupted reply passed")


def check_welcome(page):
    # A real claim survives an interrupted first dashboard read and a reload.
    expect(page.locator("#welcome-title")).to_be_focused()
    expect(page.locator("#session")).to_be_hidden()
    expect(page.locator("#code")).to_have_value("")
    expect(page.locator("#welcome-drives li")).to_have_count(3)
    expect(page.locator("#welcome-discovery")).to_contain_text("No additional storage found")
    expect(page.locator("#welcome-drives li").last).to_contain_text("Unavailable")
    expect(page.locator("#welcome-drives li").last).not_to_contain_text("free")
    field = page.locator("#welcome-name")
    expect(field).to_have_value("Local NAS")
    page.set_viewport_size({"width":390, "height":844})
    capture(page, "welcome")
    accessible_controls(page)
    field.fill("Draft")
    page.locator("#welcome-manage").click()
    expect(page.locator("#drive-dialog")).to_be_visible()
    expect(page.locator("#drive-choices")).to_contain_text("Configured at startup (3)")
    page.keyboard.press("Escape")
    expect(field).to_have_value("Draft")
    field.focus()
    page.evaluate("refresh(true)")
    expect(field).to_be_focused()
    expect(field).to_have_value("Draft")
    page.reload()
    expect(field).to_have_value("Local NAS")
    page.locator("#welcome-help summary").click()
    expect(page.locator("#welcome-limits")).to_contain_text("Warn at 10%")
    toggle = page.locator('#welcome-limits [data-warning=data]')
    expect(toggle).to_be_checked()
    expect(page.locator("#welcome-limits input").last).to_be_disabled()
    field.fill("Setup draft")
    toggle.focus()
    page.keyboard.press("Space")
    expect(toggle).not_to_be_checked()
    expect(toggle).to_be_focused()
    expect(field).to_have_value("Setup draft")
    page.reload()
    page.locator("#welcome-help summary").click()
    expect(toggle).not_to_be_checked()
    capture(page, "warning-setup")
    toggle.click()
    expect(toggle).to_be_checked()
    page.locator("#welcome-help summary").click()
    field.fill("Discard this")
    page.route("**/api/dashboard", lambda route: route.abort(), times=1)
    page.evaluate("refresh(true)")
    expect(page.locator("#welcome-open")).to_be_disabled()
    expect(page.locator("#welcome-logout")).to_be_enabled()
    page.evaluate("refresh(true)")
    expect(field).to_have_value("Discard this")
    writes = []
    page.on("request", lambda r: writes.append(r.post_data_json["Action"])
            if r.method == "POST" and r.url.endswith("/api/settings/server") else None)

    def lost_finish(route):
        assert set(route.request.post_data_json) == {"Action", "Revision"}
        assert route.fetch().ok
        route.abort()

    page.route("**/api/settings/server", lost_finish, times=1)
    page.locator("#welcome-skip").click()
    expect(page.locator("#host")).to_have_text("Local NAS")
    expect(field).to_have_value("")
    expect(page.locator("#welcome-drives")).to_be_empty()
    assert writes == ["finish"]
    assert page.evaluate("!JSON.stringify(localStorage).includes('Discard this')")
    page.set_viewport_size({"width":1280, "height":900})
    print("U24 first-run guidance, interruption and private skip passed")


def check_drive_management(page, d, items, drives):
    # Synthetic mount inventory with the actual application rendering and
    # request code. The descriptor and SQLite checks run in the Linux lab.
    rows = [dict(ID=str(n)*64, Relative=item["Name"], Mode="available", Available=True, **item)
            for n, item in enumerate(items, 1)]
    menu = d["Management"]
    menu["Rows"] = rows
    writes = []
    def save(route):
        req = route.request
        body = req.post_data_json
        assert req.method == "POST" and body["Revision"] == menu["Revision"]
        assert set(body) <= {"Action","IDs","Revision","Name"}
        writes.append(body)
        selected = [r for r in rows if r["ID"] in body["IDs"]]
        assert len(selected) == len(body["IDs"])
        if body["Action"] == "reconnect":
            assert len(selected) == 2 and selected[0]["Movable"] and selected[1]["Mode"] == "available"
            assert body["IDs"] == [r["ID"] for r in selected] and "Name" not in body
            selected[0].update(Movable=False, Available=True, Relative=selected[1]["Relative"])
            rows.remove(selected[1])
            selected = []
        for row in selected:
            action = body["Action"]
            if action == "monitor":
                row.update(Mode="watch", ID="web:"+row["ID"])
            elif action == "later":
                row.pop("New")
            elif action == "rename":
                row.update(Name=body["Name"])
            else:
                row.update(Mode=dict(ignore="ignored", restore="available", stop="paused", resume="watch")[action])
        menu["Revision"] = str(10+len(writes))*32
        d["Volumes"] = [dict(drives[1], ID=r["ID"], Name=r["Name"], Path=r["Relative"], Managed=True, Pool="")
                        for r in rows if r["Mode"]=="watch"]
        d["Discovery"]["Items"] = [dict(Name=r["Name"],Filesystem=r["Filesystem"])
                                     for r in rows if r["Mode"]=="available"]
        route.fulfill(json=True)

    def click(selector):
        page.locator(selector).first.click()
        page.wait_for_function("() => !busy")

    page.route("**/api/settings/drives", save)
    page.evaluate("refresh(true)")
    click("[data-action=manage]")
    expect(page.locator("#drive-title")).to_be_focused()
    expect(page.locator("#drive-monitor")).to_be_disabled()
    page.locator("#drive-all").check()
    page.locator("[name=pick]").nth(1).uncheck()
    page.evaluate("refresh(true)")
    expect(page.locator("[name=pick]:checked")).to_have_count(2)
    expect(page.locator("[name=pick]").nth(1)).to_be_focused()
    accessible_controls(page)
    if OUT:
        page.screenshot(path=str(Path(OUT)/"drives-phone.png"))
    page.keyboard.press("Escape")
    expect(page.locator("[data-action=manage]")).to_be_focused()
    assert not writes
    rows[0]["New"]=True
    menu["Revision"]="a"*64
    page.evaluate("refresh(true)")
    expect(page.locator(".arrivals")).to_contain_text("1 to review")
    click("[data-action=manage]")
    expect(page.locator(".fresh")).to_have_count(1)
    if OUT:
        page.screenshot(path=str(Path(OUT)/"arrival-phone.png"))
    click("[data-edit=later]")
    expect(page.locator(".fresh")).to_have_count(0)
    assert writes[-1] == dict(Action="later",Revision="a"*64,IDs=["1"*64])
    page.keyboard.press("Escape")
    expect(page.locator(".arrivals")).to_have_count(0)
    print("U43 persistent arrival and deferral passed")
    click("[data-action=manage]")
    click("[data-edit=ignore]")
    click("#drive-ignored summary")
    click("[data-edit=restore]")
    page.locator("#drive-all").check()
    page.locator("[name=pick]").last.uncheck()
    click("#drive-monitor")
    expect(page.locator("#drive-dialog")).to_be_hidden()
    assert writes[-1]["IDs"] == ["1"*64,"2"*64]
    expect(page.locator(".hero")).to_contain_text("Archive")
    expect(page.locator(".hero code")).to_have_text(items[0]["Filesystem"])
    expect(page.locator("[data-action=scan]")).to_have_count(0)
    expect(page.locator("#identity")).not_to_contain_text("Same observed device")
    expect(page.locator("#panel")).not_to_contain_text("What’s using space?")
    page.set_viewport_size({"width":320,"height":700})
    click("[data-action=manage]")
    click(".drive-edit summary")
    name = page.locator(".drive-edit input").first
    name.fill("Library")
    page.evaluate("refresh(true)")
    expect(name).to_be_focused()
    expect(name).to_have_value("Library")
    menu["Revision"] = "e"*64
    page.evaluate("refresh(true)")
    expect(page.locator("#drive-review")).to_be_visible()
    assert page.locator("#drive-choices").evaluate("e => e.inert")
    click("#drive-review")
    click(".drive-edit summary")
    name.fill("Library")
    name.press("Enter")
    page.wait_for_function("() => !busy")
    expect(page.locator(".drive-edit").first).to_contain_text("Library")
    click(".drive-edit summary")
    click("[data-edit=stop]")
    click("#drive-stopped > summary")
    click("#drive-stopped .drive-edit > summary")
    assert page.evaluate("document.querySelector('#drive-dialog').scrollWidth <= document.querySelector('#drive-dialog').clientWidth")
    click("[data-edit=resume]")
    expect(page.locator(".hero")).to_contain_text("Library")
    rows[0]["Mode"] = "review"
    menu["Revision"] = "d"*64
    page.evaluate("refresh(true)")
    click("[data-action=manage]")
    click("#drive-review-list .drive-edit > summary")
    expect(page.locator("#drive-review-list [data-edit=new]")).to_be_hidden()
    expect(page.locator("#drive-review-list")).to_contain_text("original drive")
    click("#drive-review-list [data-edit=resume]")
    expect(page.locator("#drive-dialog")).to_be_hidden()
    click("[data-action=manage]")
    click(".drive-edit summary")
    name.fill("Private draft")
    page.route("**/api/settings/drives", lambda route: route.abort(), times=1)
    name.press("Enter")
    expect(page.locator("#drive-feedback")).to_contain_text("unconfirmed")
    page.evaluate("refresh(true)")
    expect(name).to_have_value("Private draft")
    assert [w["Action"] for w in writes]==["later","ignore","restore","monitor","rename","stop","resume","resume"]
    page.keyboard.press("Escape")
    expect(page.locator("#drive-choices")).to_be_empty()
    rows[0].update(Movable=True, Available=False)
    destination = "4"*64
    rows.append(dict(ID=destination, Mode="available", Available=True, Name="Media & imports",
                     Relative="Media & imports", Filesystem="ext4"))
    menu["Revision"] = "b"*64
    page.evaluate("refresh(true)")
    click("[data-action=manage]")
    click(".drive-edit > summary")
    click(".drive-move > summary")
    picker = page.locator("select[name=destination]")
    submit = page.locator("[data-reconnect] button")
    expect(submit).to_be_disabled()
    expect(picker.locator("option")).to_have_count(2)
    picker.select_option(destination)
    page.evaluate("refresh(true)")
    expect(picker).to_have_value(destination)
    expect(submit).to_be_enabled()
    assert page.evaluate("document.querySelector('#drive-dialog').scrollWidth <= document.querySelector('#drive-dialog').clientWidth")
    menu["Revision"] = "c"*64
    page.evaluate("refresh(true)")
    expect(page.locator("#drive-review")).to_be_visible()
    assert page.locator("#drive-choices").evaluate("e => e.inert")
    click("#drive-review")
    click(".drive-edit > summary")
    click(".drive-move > summary")
    expect(picker).to_have_value("")
    picker.select_option(destination)
    submit.focus()
    if OUT:
        page.screenshot(path=str(Path(OUT)/"reconnect-phone.png"))
    submit.press("Enter")
    expect(page.locator("#drive-dialog")).to_be_hidden()
    assert writes[-1]["Action"]=="reconnect" and len(writes)==9
    expect(page.locator(".hero")).to_contain_text("Library")
    assert rows[0]["Relative"]=="Media & imports"
    print("U39 confirmed drive move and stale selection passed")
    page.unroute("**/api/settings/drives")
    d["Discovery"]["Items"] = items
    d["Volumes"] = []
    menu["Rows"] = []
    page.evaluate("refresh(true)")
    print("U29 drive selection, stale edits and local monitoring passed")


def check_discovery(page, d):
    # The running API supplies the empty, filtered tmpfs view. Use synthetic
    # locations to exercise remote, limited and stale readings on a phone.
    page.set_viewport_size({"width":390, "height":844})
    refresh = page.locator('[data-action="discover"]')
    page.locator("#discovery-list > summary").focus()
    page.keyboard.press("Enter")
    expect(page.locator("#discovery-list")).to_contain_text("No additional storage found")
    with page.expect_response("**/api/discovery/refresh") as pending:
        refresh.click()
    response = pending.value
    assert response.status in (202, 429) and response.request.post_data_json == {}
    page.wait_for_function("() => !busy")
    expect(refresh).to_be_focused()
    expect(page.locator("#discovery-list")).to_have_attribute("open", "")
    drives = d["Volumes"]
    d["Volumes"] = []
    items = [{"Name":"Archive", "Filesystem":"ext4"}, {"Name":"Backups", "Filesystem":"nfs4"},
             {"Name":"Media/Photos", "Filesystem":"btrfs"}]
    d["Discovery"].update(Items=items, Checking=False, Unavailable=False)
    page.evaluate("refresh(true)")
    expect(page.locator(".discovery li")).to_have_count(3)
    expect(page.locator(".discovery")).to_contain_text("Monitoring is off")
    expect(page.locator("[data-action=scan], [data-page=rules]")).to_have_count(0)
    accessible_controls(page)
    page.mouse.move(0,0)
    page.evaluate("window.scrollTo(0,0)")
    expect(page.locator("#notice")).to_be_hidden(timeout=6000)
    capture(page, "discovery")
    check_drive_management(page, d, items, drives)
    page.set_viewport_size({"width":320,"height":700})
    d["Discovery"].update(Unavailable=True, Limited=True)
    items[0]["Name"] = "<img src=x>" + "x"*230
    page.evaluate("refresh(true)")
    expect(page.locator(".discovery")).to_contain_text("last successful check")
    expect(page.locator(".discovery")).to_contain_text("Some locations are hidden")
    expect(page.locator(".discovery img")).to_have_count(0)
    page.locator("#discovery-help summary").focus()
    page.keyboard.press("Enter")
    page.evaluate("refresh(true)")
    expect(page.locator("#discovery-help summary")).to_be_focused()
    expect(page.locator("#discovery-help p").first).to_be_visible()
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    d.pop("Discovery")
    d.pop("Management")
    d["Volumes"] = drives
    page.set_viewport_size({"width":1280, "height":920})
    page.evaluate("refresh(true)")
    expect(page.locator(".discovery")).to_have_count(0)
    print("U28 scoped discovery, refresh and stale inventory passed")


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
    expect(page.locator("#code-help code").first).to_have_text("/diskbeacon -data /data/state -setup-code")
    expect(page.locator("#code-help code").last).to_have_text("docker compose exec diskbeacon /diskbeacon -data /data/state -setup-code")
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
    check_welcome(page)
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
    check_server_settings(page, other)
    page.get_by_role("button", name="Sign out").click()
    expect(other.locator("input[name=username]")).to_be_visible(timeout=3000)
    expect(other.locator("#host")).to_be_empty()
    expect(other.locator(".discovery")).to_have_count(0)
    expect(other.locator("#welcome-discovery")).to_be_empty()
    expect(other.locator("#server-dialog")).to_be_hidden()
    expect(other.locator("#server-name")).to_have_value("")
    expect(other.locator("#server-default bdi")).to_be_empty()
    assert other.evaluate("serverProfile===null")
    print("U20 server settings, conflicting edits and logout passed")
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
    page.locator("#host button").click()
    page.locator("#server-name").fill("Office")
    page.locator("#server-save").click()
    expect(page.locator("#host")).to_have_text("Office")
    expect(page.get_by_label("Critical", exact=True)).to_have_value("15")
    page.locator("#host button").click()
    page.locator("#server-reset").click()
    expect(page.locator("#host")).to_have_text("Local NAS")
    page.get_by_role("button", name="Save rules").click()
    expect(page.get_by_role("alert").filter(has_text="ascending")).to_be_visible()
    page.get_by_label("Critical", exact=True).fill("4")
    page.get_by_role("button", name="Save rules").click()
    expect(page.locator(".hero")).to_contain_text("Critical at 4%")
    check_warnings(page, url)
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
    check_history(page, d)
    # U36. Model a separately authorised drive in the real dashboard.
    # The guest checks the filesystem. Check the browser sends only the
    # selected ID and current revision and renders paths as plain text.
    page.set_viewport_size({"width":390,"height":844})
    original_menu=d["Management"]
    d["Volumes"][0]["Managed"]=True
    d["Management"]=dict(Revision="b"*64,Rows=[dict(ID="data",Mode="watch",CanInspect=True,Insights=False)])
    calls=[]
    def inspect_request(route):
        calls.append(route.request.post_data_json)
        if calls[-1]["Action"]=="folder-list":
            return route.fulfill(json=dict(Options=[dict(ID=letter*64,Name=n) for letter,n in zip("abcd",["Backups","Downloads","Media","Projects"])]))
        route.fulfill(json=True)
    page.route("**/api/settings/drives",inspect_request)
    page.evaluate("refresh(true)")
    expect(page.locator("[data-action=scan]")).to_have_count(0)
    d["Management"]["Rows"][0]["Insights"]=True
    page.evaluate("refresh(true)")
    page.locator("[data-action=scan]").click()
    expect(page.locator("[data-action=scan]")).to_be_enabled()
    assert calls==[dict(Action="inspect",IDs=["data"],Revision="b"*64)]
    d["Scans"]["data"]["Files"]=[dict(Name=n,Bytes=b*10**9) for n,b in [
        ("Backups/Studio archive.tar",67),("Photos/Expedition/Footage.mov",18),("Documents/Workshop.zip",3)]]
    page.evaluate("refresh(true)")
    page.locator("#largest-files summary").click()
    expect(page.locator("#largest-files li")).to_have_count(3)
    if OUT:
        page.locator("section").filter(has=page.locator("#largest-files")).screenshot(path=str(Path(OUT)/"host-report.png"))
    d["Scans"]["data"]["Files"][0]["Name"]="<img>"+"x"*490
    page.evaluate("refresh(true)")
    expect(page.locator("#largest-files")).to_contain_text("<img>")
    expect(page.locator("#largest-files img")).to_have_count(0)
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    d["Scans"]["data"]["Files"][0]["Name"]="Backups/Studio archive.tar"
    d["Management"]["Rows"][0]["System"]=True
    page.evaluate("refresh(true)")
    expect(page.locator("[data-action=scan]")).to_have_text("Scan all shared")
    page.locator("[data-action=pick-folders]").click()
    expect(page.locator("#folder-start")).to_be_disabled()
    page.get_by_label("Downloads",exact=True).check()
    page.get_by_label("Media",exact=True).check()
    page.evaluate("refresh(true)")
    expect(page.locator("#folder-start")).to_have_text("Scan selected (2)")
    if OUT:
        page.screenshot(path=str(Path(OUT)/"folder-picker.png"))
    page.locator("#folder-start").click()
    page.wait_for_function("() => !busy")
    assert calls[-1]==dict(Action="inspect-picked",IDs=["data"],Revision="b"*64,Pick=["b"*64,"c"*64])
    assert len(calls)==3
    page.locator("[data-action=pick-folders]").click()
    expect(page.locator("#folder-list input")).to_have_count(4)
    d["Management"]["Revision"]="e"*64
    page.evaluate("refresh(true)")
    expect(page.locator("#folder-dialog")).to_be_hidden()
    expect(page.locator("#folder-list")).to_be_empty()
    assert len(calls)==4
    page.unroute("**/api/settings/drives",inspect_request)
    d["Scans"]["data"].pop("Files")
    d["Management"]=original_menu
    d["Volumes"][0]["Managed"]=False
    page.reload()
    expect(page.locator(".hero")).to_contain_text("Data NVMe")
    check_discovery(page, d)
    check_drive_edges(page)
    check_ntfy_confirmation(page)
    check_web_connections(page,d)
    # Clear the saved-connection toast and confirm a clean session before screenshots.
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
        page.set_viewport_size({"width":390, "height":844})
        page.emulate_media(color_scheme="dark")
        page.evaluate("window.scrollTo(0,0)")
        capture(page,"warning-phone")
        page.locator("#space-warnings").click()
        capture(page,"warning-off")
        page.set_viewport_size({"width":1280, "height":778})
        page.emulate_media(color_scheme="light")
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
    os.execv(exe, [exe, "-listen", "127.0.0.1:0", "-config", tmp / "config", "-data", tmp / "state", "-discover-root", storage])


def check_portainer(browser, exe, tmp):
    # U35. Generate an offline proof. Keep its value out of screenshots and logs.
    import hashlib
    issue = []
    page = browser.new_page(viewport={"width":390, "height":844}, has_touch=True)
    page.on("pageerror", lambda exc: issue.append(type(exc).__name__))
    url = "https://install.invalid/portainer.html"
    def offline(route):
        if route.request.url == url and route.request.is_navigation_request():
            return route.fulfill(content_type="text/html", body=(ROOT/"docs/portainer.html").read_bytes())
        issue.append("external")
        route.abort()
    page.route("**/*", offline)
    page.goto(url)
    expect(page.locator("#copy")).to_be_enabled()
    canonical = (ROOT/"compose.portainer.yaml").read_text()
    def proof():
        key = page.locator("#key").input_value()
        assert re.fullmatch("[0-9a-f]{64}",key)
        code = hashlib.sha256(key.encode()).hexdigest()
        yaml = page.locator("#stack").input_value()
        assert key not in yaml and yaml == canonical.replace('"-host-discovery"', '"-host-discovery", "-setup-sha256", "'+code+'"')
        return key,code
    key, verifier = proof()
    for width in (320,390,1280):
        page.set_viewport_size({"width":width,"height":844})
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    page.set_viewport_size({"width":390,"height":844})
    capture(page, "builder")
    page.locator("#locations summary").tap()
    page.locator("[data-add='/volume1']").tap()
    page.locator("[data-add='/data']").tap()
    page.locator("#system-mode").select_option("scan")
    custom=page.locator("#stack").input_value()
    assert custom.count("type: bind")==7 and custom.count("create_host_path: false")==7
    assert 'source: "/volume1"' in custom and 'target: "/sources/data"' in custom and key not in custom
    assert '"-system-folders"' in custom.split("\n  diskbeacon:\n")[0]
    assert "/volume1" not in custom.split("\n  diskbeacon:\n")[1]
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    capture(page,"nas-builder")
    for value in ("/","/etc","/root","/home","/var/lib/docker","/data/../etc","/dev","/srv/nested",
                  "/media","/tmp","relative","/data/.ssh","/volume1/homes","/data/config","/data//share","/share\n/share",
                  "/outside\n/outside/other","/drive: rw","/path/$HOME","/mnt2\n  privileged: true",
                  "/not\\escaped","/run/docker.sock","/data/secret\tmore","/sources","/share/appdata",
                  "\n".join(f"/data{i}" for i in range(9))):
        page.locator("#extra").fill(value)
        expect(page.locator("#copy")).to_be_disabled()
        expect(page.locator("#stack")).to_have_value("")
    page.locator("#extra").fill("/tank/Media Files")
    assert 'source: "/tank/Media Files"' in page.locator("#stack").input_value()
    page.locator("#extra").fill("")
    page.locator("#system-mode").select_option("capacity")
    page.locator("#locations summary").tap()
    assert proof()[0]==key
    page.locator("[value=lan]").check()
    for folder in ("mnt","media","srv"):
        page.locator(f"[value={folder}]").uncheck()
        assert "source: /"+folder+"\n" not in page.locator("#stack").input_value()
    limited = page.locator("#stack").input_value()
    assert limited.count("type: bind")==2 and 'ports: ["18787:8787"]' in limited and key not in limited
    assert "source: /etc/os-release" in limited and "source: /proc/1/mountinfo" in limited
    page.evaluate("Object.defineProperty(navigator,'clipboard',{value:undefined})")
    page.locator("#copy").tap()
    expect(page.locator("#stack")).to_be_focused()
    page.locator("#copy-key").tap()
    expect(page.locator("#key")).to_be_focused()
    page.reload()
    expect(page.locator("#copy")).to_be_enabled()
    page.locator("[value=local]").check()
    for folder in ("mnt","media","srv"):
        page.locator(f"[value={folder}]").check()
    assert proof()[0] != key and not issue
    page.close()
    # Do not let a local test ever connect to an installed reader.
    assert not os.path.lexists("/reader")
    for invalid in (["-system-folders"], ["-host-reader","-system-folders"],["-reader-health","-system-folders"],
                    ["-host-discovery","-system-folders"],["-refresh-mounts"], ["-folder-insights"], ["-reader-health","-refresh-mounts"],
                    ["-host-discovery","-folder-insights"], ["-host-reader","-refresh-mounts","-listen","invalid"],
                    ["-setup-sha256",verifier], ["-host-reader","-host-discovery"],
                    ["-host-discovery","-single-volume","/storage"], ["-host-discovery","-config","invalid"],
                    ["-host-discovery","-discover-root","/storage"], ["-host-discovery","-setup-sha256",""],
                    ["-host-discovery","-setup-sha256",verifier,"-setup-sha256",verifier]):
        rejected = subprocess.run([exe,*invalid],cwd=tmp,capture_output=True,timeout=5,text=True)
        assert rejected.returncode and key not in rejected.stderr+rejected.stdout
    proc = subprocess.Popen([exe,"-host-discovery","-setup-sha256",verifier,"-data",tmp/"host-state","-listen","127.0.0.1:0"],
                            stderr=subprocess.PIPE,text=True)
    try:
        msg = proc.stderr.readline()
        assert "listening on" in msg and key not in msg and verifier not in msg
        tab = browser.new_page(viewport={"width":390,"height":844},has_touch=True)
        tab.on("pageerror",lambda exc: issue.append(type(exc).__name__))
        tab.goto("http://"+msg.split()[-1])
        tab.locator("#code").fill(key)
        tab.get_by_label("Username", exact=True).fill("owner")
        tab.get_by_label("Password", exact=True).fill("disposable test phrase")
        tab.get_by_label("Confirm password", exact=True).fill("disposable test phrase")
        tab.keyboard.press("Enter")
        expect(tab.locator("#welcome-discovery")).to_contain_text("Discovery unavailable")
        tab.locator("#welcome-name").fill("Home server")
        # Browser presentation uses synthetic entries. H04 covers real mount evidence.
        preparing = [False]
        def substitute(route):
            d = route.fetch().json()
            assert d["Discovery"]["Host"] and not d["Volumes"]
            items = [dict(Name="System drive",Filesystem="ext4"),dict(Name="mnt/Archive",Filesystem="xfs"),
                     dict(Name="media/Backup",Filesystem="exfat")]
            d["Discovery"].update(Items=items,Checking=False,Unavailable=False,Insights=True,Refreshing=preparing[0])
            d["Management"]["Rows"] = [dict(ID=str(n+1)*64, Relative=x["Name"],
                Mode="access" if n==2 else "available",Available=n!=2,CanInspect=n==1,**x) for n,x in enumerate(items)]
            route.fulfill(json=d)
        tab.route("**/api/dashboard",substitute)
        tab.evaluate("refresh(true)")
        expect(tab.locator("#welcome-found li")).to_have_count(3)
        expect(tab.locator("#welcome-found")).to_contain_text("Needs access")
        capture(tab,"host-setup")
        tab.locator("#welcome-manage").tap()
        expect(tab.locator("[name=pick]")).to_have_count(2)
        tab.locator("#drive-all").check()
        expect(tab.locator("#drive-monitor")).to_have_text("Monitor selected (2)")
        capture(tab,"host-drives")
        expect(tab.locator("#folder-choice")).to_be_hidden()
        tab.locator("[name=pick]").first.uncheck()
        allow=tab.get_by_label("Allow folder scans",exact=True)
        expect(allow).not_to_be_checked()
        allow.check()
        capture(tab,"host-folders")
        tab.locator("[name=pick]").first.check()
        expect(allow).not_to_be_checked()
        expect(allow).to_be_hidden()
        tab.locator("#drive-access summary").tap()
        expect(tab.locator("#drive-access")).to_contain_text("read-only mapping")
        tab.keyboard.press("Escape")
        preparing[0]=True
        tab.evaluate("refresh(true)")
        expect(tab.locator("#welcome-discovery")).to_contain_text("Refreshing drive access")
        tab.locator("#welcome-manage").tap()
        tab.locator("#drive-access summary").tap()
        expect(tab.locator("#drive-access")).to_contain_text("Preparing storage automatically")
        expect(tab.locator("[name=pick]:checked")).to_have_count(0)
        tab.keyboard.press("Escape")
        expect(tab.locator("#welcome-name")).to_have_value("Home server")
        tab.locator("#welcome-logout").tap()
        expect(tab.locator("#welcome-found")).to_be_empty()
        assert not issue
        tab.close()
    finally:
        proc.terminate()
        proc.wait(timeout=10)
        text=proc.stderr.read()
        assert key not in text and verifier not in text
    print("U35 offline Portainer setup, host choices and access guidance passed")
    print("U36 private refresh and explicit folder choices passed")
    print("U37 NAS stack and scoped folder selection passed")


def main():
    # The discovery boundary deliberately rejects all of /dev, including
    # runners that use /dev/shm as their default temporary directory.
    with tempfile.TemporaryDirectory(dir="/tmp") as tmp:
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
            for extra in (["trailing"],["-health"],["-version"],["-read-only"],["-data",tmp/"state"],["-discover-root",tmp/"volumes"]):
                result=subprocess.run([*show_code,*extra],capture_output=True,text=True,timeout=4)
                if result.returncode==0 or result.stdout or key in result.stderr:
                    raise AssertionError("D16 ambiguous CLI exposed output or succeeded")
            with sync_playwright() as p:
                browser=p.chromium.launch(executable_path=shutil.which("chromium") or shutil.which("google-chrome"))
                check_portainer(browser,exe,tmp)
                context=browser.new_context()
                check_page(context.new_page(),url,key,[])
                context.close()
                failed=subprocess.run(show_code,capture_output=True,text=True)
                assert failed.returncode and not failed.stdout and key not in failed.stderr
                # Exercise the generated self-contained review page without a server.
                offline = tmp/"offline.html"
                subprocess.run([sys.executable,"-B",ROOT/"scripts/offline.py",offline],check=True)
                assert offline.read_bytes() == (ROOT/"docs/preview.html").read_bytes(), "Regenerate the offline preview"
                demo = browser.new_page(viewport={"width":390,"height":840},has_touch=True)
                issues=[]
                demo.on("pageerror", lambda e: issues.append(str(e)))
                demo.on("request", lambda r: issues.append(r.url) if r.url.startswith("http") else None)
                demo.set_content(offline.read_text())
                expect(demo.locator("#host button .ico")).to_be_visible()
                expect(demo.locator("#host button .ico")).to_have_css("opacity", "1")
                demo.locator("#host button").tap()
                demo.locator("#server-name").fill("Workshop")
                demo.locator("#server-save").tap()
                expect(demo.locator("#host")).to_have_text("Workshop")
                demo.locator("#host button").tap()
                expect(demo.locator("#server-name")).to_have_value("Workshop")
                if OUT:
                    demo.screenshot(path=str(Path(OUT)/"server-settings.png"))
                demo.locator("#server-reset").tap()
                expect(demo.locator(".hero")).to_contain_text("Data NVMe")
                # Exercise actual touch hit testing on both sides of the
                # narrow layout breakpoint. A visible button may be covered.
                for width in (320, 510, 511, 390):
                    demo.set_viewport_size({"width":width,"height":840})
                    line=demo.locator("#timeline")
                    line.tap(position={"x": 1, "y": 40})
                    expect(demo.locator("#picked")).to_contain_text("166 GB")
                    demo.get_by_role("button",name="Next reading").tap()
                    expect(demo.locator("#picked")).to_contain_text("164 GB")
                    demo.locator("[data-action=range-365]").tap()
                    expect(line).to_be_visible()
                    demo.get_by_role("button",name="Drive rules").tap(timeout=3000)
                    expect(demo.get_by_role("button",name="Save rules")).to_be_visible()
                    demo.locator("#space-warnings").tap()
                    expect(demo.locator("#rule-fields")).to_be_hidden()
                    demo.locator("#space-warnings").tap()
                    expect(demo.locator("#rule-fields")).to_be_visible()
                    demo.get_by_role("button",name="Overview").tap(timeout=3000)
                    expect(demo.locator(".hero")).to_contain_text("Data NVMe")
                demo.get_by_label("Drive",exact=True).select_option("media")
                demo.get_by_role("button",name="Scan folders").tap(timeout=3000)
                expect(demo.get_by_role("button",name="Scan again")).to_be_visible()
                demo.get_by_label("Drive",exact=True).select_option("data")
                for name in ("Connections","Add connection","ntfy","Test connection","Send test notification","Save connection"):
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

