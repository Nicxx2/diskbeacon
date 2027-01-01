"""U01, U02 and S08. Chromium smoke test using only a temporary server and trees."""
import datetime
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import sys
import tempfile
from playwright.sync_api import sync_playwright, expect, Error as BrowserError

if not __debug__:
    raise RuntimeError("Run browser checks with assertions enabled")

ROOT = Path(__file__).resolve().parents[1]
OUT = os.getenv("BEACON_SCREENSHOTS")


def capture(page, name):
    if OUT:
        page.screenshot(path=str(Path(OUT) / (name + ".png")), full_page=True)


def capture_through(page, name, selector):
    """Include the complete panel without the following card or version footer."""
    page.mouse.move(0, 0)
    page.evaluate("window.scrollTo(0, 0)")
    panel = page.locator(selector)
    expect(panel).to_be_visible()
    # Measure both boundaries in the same frame. The footer has top padding
    # and its outer edge can share a fractional pixel with the previous panel.
    height, version_top = panel.evaluate("""el => [
        Math.ceil(el.getBoundingClientRect().bottom + scrollY) + 10,
        Math.floor(document.querySelector('#build').getBoundingClientRect().top + scrollY)
    ]""")
    assert 0 < height <= version_top, (name, height, version_top)
    page.screenshot(path=str(Path(OUT) / (name + ".png")), full_page=True,
                    clip=dict(x=0, y=0, width=page.viewport_size["width"], height=height))


def capture_chart(page, name, focus, reading, text):
    """Keep the live five-second refresh active during optional history captures."""
    if not OUT:
        return
    for attempt in range(2):
        expect(focus).to_be_focused()
        expect(reading).to_have_text(text)
        card = page.locator(".hero + .card")
        expect(card).to_be_visible()
        try:
            card.screenshot(path=str(Path(OUT) / (name + ".png")))
            break
        except BrowserError as error:
            # A refresh replaces the panel while Playwright is scrolling to it.
            if attempt or str(error).splitlines()[0] not in (
                "Locator.screenshot: Element is not attached to the DOM",
                "Locator.screenshot: Node is either not visible or not an HTMLElement",
            ):
                raise
    expect(focus).to_be_focused()
    expect(reading).to_have_text(text)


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
    # A poll can replace the slider while a scroll action waits for stability.
    # Look up and scroll the current node in one browser task, then use fresh locators.
    page.evaluate("document.querySelector('#timeline').scrollIntoView({block:'nearest',behavior:'instant'})")
    expect(slider).to_be_in_viewport()
    expect(slider).to_be_focused()
    expect(page.locator("#picked")).to_have_text(pinned)
    capture_chart(page, "history-phone", slider, page.locator("#picked"), pinned)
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
    capture_chart(page, "compare-phone", high, page.locator("#difference"), re.compile("82 GB more free"))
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
    expect(page.locator("#panel")).to_contain_text("Wait five seconds")
    expect(page.locator("[data-action=scan]")).to_have_count(0)
    snap["At"]=(datetime.datetime.fromisoformat(d["AsOf"])-datetime.timedelta(seconds=5)).isoformat()
    page.evaluate("refresh(true)")
    expect(page.locator("[data-action=scan]")).to_be_visible()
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
            // Check the results separately from help text about unreadable items.
            data.Scans.empty.Folders = [{Name: "Unreadable-example/", Bytes: 0, Previous: null}];
            const partial = document.createElement('template');
            partial.innerHTML = folders(v);
            if (partial.content.querySelector('.folder-list') ||
                partial.content.textContent.includes("Unreadable-example/") ||
                !partial.content.querySelector('#scan-summary')?.textContent.includes('Scan incomplete'))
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
    prior = len(calls)
    button("Edit").first.click()
    expect(field("Topic")).to_have_value("")
    expect(field("Secret")).to_have_value("")
    expect(field("URL")).to_have_value(saved["ntfy"]["URL"])
    page.locator("#notify-filter summary").click()
    for key in ("Drives", "Events"):
        checked = page.locator(f"#notify-filter input[name={key}]:checked")
        assert checked.evaluate_all("inputs => inputs.map(i => i.value)") == saved["ntfy"][key]
    page.get_by_label("Recovered", exact=True).check()
    button("Back").click()
    expect(button("Edit")).to_have_count(3)
    button("Edit").first.click()
    expect(page.get_by_label("Recovered", exact=True)).not_to_be_checked()
    button("Back").click()
    expect(button("Edit")).to_have_count(3)
    assert calls[prior:] == [("ntfy", "open"), ("ntfy", "open")]
    print("U45 saved topic edit and cancellation passed")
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


def check_client_edits(page, d):
    # Inspect the actual fetch options without submitting real credentials
    # or letting the test probe an external server.
    policy = page.evaluate("""async () => {
        const original = window.fetch;
        let policy;
        window.fetch = async (path, init) => {
            const req = new Request(path, init);
            policy = [req.mode, req.redirect, req.credentials];
            return Response.json({});
        };
        try { await request(connectionPath, {Action:"open", Kind:"qb"}); }
        finally { window.fetch = original; }
        return policy;
    }""")
    assert policy == ["same-origin","error","same-origin"], policy
    before = page.viewport_size
    calls = []
    fields = {k:dict(URL="https://service.example/proxy", Username="reader" if k=="qb" else "",
                     Volume="data", Prefix="/downloads", BufferGB=4, TempVolume="data",
                     TempPrefix="/stage", RepairGB=0, UnpackGB=0) for k in ("qb","sab")}
    revisions = dict(qb="a"*64, sab="b"*64)
    def reply(route):
        b = route.request.post_data_json
        kind, op = b["Kind"], b["Action"]
        calls.append((kind, op))
        if op == "open":
            assert b["Revision"] == revisions[kind]
            return route.fulfill(json=dict(Revision=revisions[kind], Fields=fields[kind],
                                           Protected=["data"], CanKeep=True))
        assert b["Revision"] == revisions[kind]
        if op == "test":
            if b.get("Keep"):
                assert "Secret" not in b and "Topic" not in b
                expected = dict(fields[kind], Prefix="/archive")
                if kind=="sab":
                    del expected["Username"]  # SABnzbd has no username input.
                assert b["Fields"] == expected
            else:
                assert b["Secret"] == "temporary-value" and b["Fields"]["URL"].endswith("/new")
            return route.fulfill(json=dict(Ticket="test-only"))
        assert op in ("cancel","save") and b["Ticket"]=="test-only"
        assert not {"Fields","Keep","Secret","Topic"}.intersection(b)
        route.fulfill(json={})
    page.route("**/api/settings/connection", reply)
    button = lambda name: page.get_by_role("button", name=name, exact=True)
    field = lambda name: page.locator("#service [name="+name+"]")
    d.update(WebLinks=revisions, Connections=[dict(Kind=k, Volume="data", Status="Monitor only") for k in fields])
    page.evaluate("refresh(true)")
    button("Connections").click()
    for kind, width in (("qb",320),("sab",1280)):
        page.set_viewport_size(dict(width=width,height=864))
        page.locator("[data-action=edit-"+kind+"]").click()
        keep = page.get_by_role("radio",name="Keep",exact=True)
        replace = page.get_by_role("radio",name="Replace",exact=True)
        expect(keep).to_be_checked()
        expect(field("Secret")).to_be_disabled()
        expect(field("Secret")).to_be_hidden()
        for key in ("URL","Volume","Prefix","TempVolume","TempPrefix","BufferGB"):
            expect(field(key)).to_have_value(str(fields[kind][key]))
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
        capture(page, "keep-"+kind)
        replace.check()
        field("Secret").fill("temporary-value")
        keep.check()
        expect(field("Secret")).to_have_value("")
        if kind=="qb":
            field("Username").fill("different")
            expect(keep).to_be_disabled()
            expect(replace).to_be_checked()
            field("Secret").fill("temporary-value")
            field("Username").fill("reader")
            expect(field("Secret")).to_have_value("")
            keep.check()
        field("Prefix").fill("/archive")
        page.evaluate("refresh()")
        button("Test connection").click()
        button("Change").click()
        field("URL").fill("https://service.example/other")
        expect(keep).to_be_disabled()
        expect(replace).to_be_checked()
        field("Secret").fill("temporary-value")
        field("URL").fill("https://service.example/new")
        expect(field("Secret")).to_have_value("")
        field("Secret").fill("temporary-value")
        button("Test connection").click()
        button("Change").click()
        field("URL").fill(fields[kind]["URL"])
        expect(field("Secret")).to_have_value("")
        keep.check()
        button("Test connection").click()
        button("Save connection").click()
        expect(button("Edit")).to_have_count(2)
        assert [op for k,op in calls if k==kind] == ["open","test","cancel","test","cancel","test","save"]
    assert page.evaluate("![localStorage,sessionStorage].some(s => JSON.stringify(s).includes('temporary-value'))")
    d.pop("WebLinks")
    d["Connections"]=[]
    page.unroute("**/api/settings/connection", reply)
    page.set_viewport_size(before)
    page.evaluate("refresh(true)")
    button("Overview").click()
    print("U54 saved client credentials and identity changes passed")


def check_topics(page, d):
    before = page.viewport_size
    ids = [v["ID"] for v in d["Volumes"]]
    topics = [dict(ID="ntfy", Name="System alerts", Revision="a"*64, Drives=[ids[0]], Events=["Critical"]),
              dict(ID="ntfy-"+"b"*64, Name="Media alerts", Revision="b"*64, Drives=[ids[1]], Events=["Warning","Normal"])]
    for t in topics:
        t.update(Server="ntfy.sh", Disabled=False)
    d.update(Topics=topics, Connections=[dict(Kind="ntfy",Status="Alerts enabled")])
    calls, drafts = [], {}
    def reply(route):
        b = route.request.post_data_json
        assert b["Kind"] == "ntfy"
        key, op = b["ID"], b["Action"]
        calls.append((key, op))
        if key == "new":
            if op == "open":
                return route.fulfill(json=dict(ID=key, Revision="c"*64))
            assert b["Revision"] == "c"*64
            if op == "test":
                assert b["Topic"] == sample and not b.get("Keep") and b["Name"] == "Backup alerts"
                assert b["Fields"]["Drives"] == [ids[2]]
                drafts[key] = b
                return route.fulfill(json=dict(Ticket="new-ticket"))
            assert b["Ticket"] == "new-ticket" and key in drafts and op in ("send","save")
            assert "Topic" not in b and "Secret" not in b
            if op == "save":
                assert calls[-2] == (key, "send")
                pending = drafts.pop(key)
                topics.append(dict(ID="ntfy-"+"c"*64, Revision="g"*64, Server="ntfy.sh", Disabled=False,
                                   Name=pending["Name"], Drives=pending["Fields"]["Drives"],
                                   Events=pending["Fields"]["Events"], Status="Test accepted by server", Last=d["AsOf"]))
            return route.fulfill(json={})
        t = next(x for x in topics if x["ID"] == key)
        assert b["Revision"] == t["Revision"]
        if op == "open":
            return route.fulfill(json=dict(ID=key, Revision=t["Revision"], Name=t["Name"],
                Fields=dict(URL="https://ntfy.sh", Drives=t["Drives"], Events=t["Events"])))
        assert "Topic" not in b and "Secret" not in b
        if op == "test":
            assert b["Keep"] and b["Fields"]["URL"] == "https://ntfy.sh"
            drafts[key] = b
            return route.fulfill(json=dict(Ticket="ticket"))
        if op in ("send","save","cancel"):
            assert b["Ticket"] == "ticket" and key in drafts
        if op == "save":
            t.update(Name=drafts[key]["Name"], Drives=drafts[key]["Fields"]["Drives"], Revision="d"*64)
        elif op == "probe":
            t.update(Status="Test accepted by server", Last=d["AsOf"])
        elif op in ("disable","enable"):
            t.update(Disabled=op=="disable", Revision=("e" if op=="disable" else "f")*64)
        elif op == "disconnect":
            topics.remove(t)
        else:
            assert op in ("cancel","send")
        route.fulfill(json={})
    button = lambda name: page.get_by_role("button", name=name, exact=True)
    page.route("**/api/settings/connection", reply)
    page.set_viewport_size(dict(width=320, height=800))
    page.evaluate("refresh(true)")
    button("Connections").click()
    cards = page.locator(".topic-card")
    expect(cards).to_have_count(2)
    expect(cards.first).to_contain_text(d["Volumes"][0]["Name"])
    expect(cards.last).to_contain_text(d["Volumes"][1]["Name"])
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    capture(page, "topics-phone")
    button("Edit").first.click()
    expect(page.locator("#topic-entry")).to_be_hidden()
    expect(page.locator("#service")).to_contain_text("Topic saved")
    expect(page.locator("[name=Name]")).to_have_value("System alerts")
    page.locator("[name=Replace]").check()
    page.locator("[name=Topic]").fill("temporary-value")
    page.locator("#notify-options summary").click()
    page.locator("[name=Secret]").fill("temporary-value")
    page.locator("[name=Replace]").uncheck()
    for key in ("Topic","Secret"):
        expect(page.locator("[name="+key+"]")).to_have_value("")
    page.locator("[name=Name]").fill("Home alerts")
    page.locator("[name=Drives]").nth(1).check()
    page.evaluate("refresh()")
    expect(page.locator("[name=Name]")).to_have_value("Home alerts")
    capture(page,"edit-topic-phone")
    button("Test connection").click()
    expect(button("Save connection")).to_have_count(0)
    button("Send test notification").click()
    button("Save connection").click()
    expect(cards.first).to_contain_text("Home alerts")
    assert topics[0]["Drives"] == ids[:2] and topics[1]["Drives"] == [ids[1]]
    page.once("dialog",lambda dialog:dialog.accept())
    button("Send test").last.click()
    expect(cards.last).to_contain_text("Test accepted by server")
    button("Disable").last.click()
    expect(cards.last).to_contain_text("Disabled")
    button("Enable").click()
    expect(button("Disable")).to_have_count(2)
    button("Add topic").click()
    expect(page.locator("[name=Topic]")).to_be_visible()
    button("Back").click()
    button("Edit").last.click()
    page.once("dialog",lambda dialog:dialog.dismiss())
    button("Remove topic").click()
    assert len(topics)==2
    page.once("dialog",lambda dialog:dialog.accept())
    button("Remove topic").click()
    expect(cards).to_have_count(1)
    assert topics[0]["Name"]=="Home alerts" and [op for _,op in calls].count("probe")==1
    sample = secrets.token_hex(16)
    button("Add topic").click()
    page.locator("[name=Name]").fill("Backup alerts")
    page.locator("[name=Topic]").fill(sample)
    page.locator("#notify-filter summary").click()
    for i, field in enumerate(page.locator("[name=Drives]").all()):
        field.set_checked(i == 2)
    page.locator("[name=Events]").first.check()
    button("Test connection").click()
    button("Send test notification").click()
    button("Save connection").click()
    expect(cards.last).to_contain_text("Backup alerts")
    expect(cards.last).to_contain_text("Test accepted by server")
    assert topics[-1]["Drives"] == [ids[2]]
    assert sample not in page.content()
    assert page.evaluate("s => ![localStorage,sessionStorage].some(x => JSON.stringify(x).includes(s))", sample)
    assert page.evaluate("![localStorage,sessionStorage].some(s => JSON.stringify(s).includes('temporary-value'))")
    d.pop("Topics")
    d["Connections"]=[]
    page.unroute("**/api/settings/connection")
    page.set_viewport_size(before)
    button("Overview").click()
    print("U53 private topic controls and drive routing passed")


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
    expect(page.get_by_role("heading",name="What’s using space?",exact=True)).to_be_visible()
    expect(page.locator("[data-action=allow-scans], [data-action=pick-folders], #largest-files, .folder")).to_have_count(0)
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
    expect(page.locator("[data-edit=stop]").first).not_to_be_visible()
    click(".drive-stop > summary")
    expect(page.locator("[data-edit=stop]").first).to_be_visible()
    assert writes[-1]["Action"] == "rename"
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


def check_system_scope(page, d):
    # Hold recovery constant. Only the reader inventory and scope change.
    original = d["Volumes"], d["Discovery"], d["Management"]
    drive = dict(d["Volumes"][0], Managed=True, Name="System drive", Path="System drive",
                 State="Recovering", Reason="Waiting for stable readings")
    row = dict(ID=drive["ID"], Name=drive["Name"], Relative=drive["Path"], Filesystem="ext4",
               Available=True, Mode="watch", Insights=False)
    d["Volumes"] = [drive]
    d["Discovery"] = dict(d["Discovery"], Host=True, Items=[], Checking=False, Unavailable=False, Insights=True)
    d["Management"] = dict(d["Management"], Rows=[row])
    for limited in (True, False):
        d["Discovery"]["Limited"] = limited
        row.update(CanInspect=not limited, System=not limited)
        page.evaluate("refresh(true)")
        expect(page.locator(".hero")).to_contain_text("Waiting for stable readings")
        expect(page.locator("[data-action=scan]")).to_have_count(0)
        if limited:
            expect(page.locator("#discovery-list summary").first).to_contain_text("Some locations hidden")
        page.locator("[data-action=manage]").click()
        page.locator(".drive-edit > summary").click()
        expect(page.locator("[data-edit=folders]")).to_have_count(0 if limited else 1)
        expect(page.locator(".drive-edit")).to_contain_text("Capacity only" if limited else "Allow folder scans")
        page.keyboard.press("Escape")
    # The global list can be limited while this scope is independently safe.
    d["Discovery"]["Limited"] = True
    row.update(CanInspect=False, System=False)
    card = page.locator("section").filter(has=page.get_by_role("heading", name="What’s using space?", exact=True))
    for block, text in [("off", "sharing is off"), ("disabled", "disabled on the reader"),
                        ("missing", "No folders"), ("access", "read-only access"), ("limit", "too many"),
                        ("unsupported", "Network drives"), ("conflict", "verify all mounts")]:
        row["ScanBlock"] = block
        page.evaluate("refresh(true)")
        expect(card).to_contain_text(text)
        expect(card.locator("button[data-action=allow-scans]")).to_have_count(0)
        expect(page.locator("button[data-action=scan]")).to_have_count(0)
        expect(card.locator("[data-action=more-shares]")).to_have_count(1 if block == "missing" else 0)
        if block in ("off", "disabled"):
            expect(card.locator("#scan-sharing summary")).to_be_visible()
            expect(card.locator("#scan-sharing")).to_contain_text("-folder-insights")
            expect(card.locator("#scan-sharing")).to_contain_text("-system-folders")
    expect(card).to_contain_text("Refresh storage")
    row.pop("ScanBlock")
    row.update(CanInspect=True, System=True)
    old_scans, d["Scans"] = d["Scans"], {}
    page.evaluate("refresh(true)")
    allow = card.locator("[data-action=allow-scans]")
    expect(allow).to_be_visible()
    if OUT:
        card.screenshot(path=str(Path(OUT)/"scan-permission.png"))
    calls = []
    def grant(route):
        calls.append(route.request.post_data_json)
        row.update(Insights=True, Granted=True)
        route.fulfill(json=True)
    page.route("**/api/settings/drives", grant)
    try:
        allow.press("Enter")
        page.wait_for_function("() => !busy")
        expect(card.locator("[data-action=scan]")).to_be_focused()
        expect(card).to_contain_text("Scan all shared")
        expect(card).to_contain_text("Choose folders")
        card.locator("#scan-coverage summary").press("Enter")
        expect(card).to_contain_text("entire filesystem")
        if OUT:
            card.screenshot(path=str(Path(OUT)/"scan-ready.png"))
        d["Scanning"] = drive["ID"]
        page.evaluate("refresh(true)")
        expect(card).to_contain_text("Cancel scan")
        expect(card.locator("[data-action=pick-folders]")).to_have_count(0)
        d["Scanning"] = ""
        d["Scans"] = {drive["ID"]:dict(At=d["AsOf"],Compared=d["AsOf"],Folders=[],Entries=0,
                                      Partial=True,Skipped=1,Message="")}
        page.evaluate("refresh(true)")
        expect(card).to_contain_text("Wait five seconds")
        expect(card).to_contain_text("Scan incomplete")
        expect(card).not_to_contain_text("No allocated files")
        expect(page.locator("[data-action=scan]")).to_have_count(0)
        assert calls == [dict(Action="folders",IDs=[row["ID"]],Revision=d["Management"]["Revision"])]
    finally:
        page.unroute("**/api/settings/drives", grant)
        d["Scans"] = old_scans
        row.update(Insights=False, Granted=False)
    print("U51 explicit scan access and scope guidance passed")
    drive.update(State="Unavailable", Reason="Storage reader offline.", Total=0)
    row.update(Available=False, CanInspect=False)
    d["Discovery"].update(Offline=True, Unavailable=True)
    page.evaluate("refresh(true)")
    hero = page.locator(".hero")
    expect(hero).to_contain_text("Retry reader")
    expect(hero).not_to_contain_text("Review drive")
    with page.expect_response("**/api/discovery/refresh") as pending:
        hero.locator("[data-action=retry-storage]").click()
    assert pending.value.request.post_data_json == {} and pending.value.status in (202, 429)
    page.wait_for_function("() => !busy")
    expect(hero.locator("[data-action=retry-storage]")).to_be_focused()
    d["Discovery"].update(Offline=False)
    page.evaluate("refresh(true)")
    expect(hero).to_contain_text("Refresh storage")
    d["Discovery"].update(Unavailable=False)
    row.update(Available=True, Mode="review")
    drive["Reason"] = "Mount changed."
    d["Management"]["Rows"] = [dict(row, ID="another", Name="Another drive"), row]
    page.evaluate("refresh(true)")
    review = hero.locator("[data-action=review-drive]")
    review.press("Enter")
    expect(page.locator("#drive-review-list .drive-edit[open] > summary")).to_be_focused()
    expect(page.locator("#drive-review-list .drive-edit[open]")).to_contain_text("System drive")
    expect(page.locator("#drive-review-list .drive-edit[open]")).to_contain_text("alert settings")
    expect(page.locator("#drive-review-list [data-edit=new]:visible")).to_have_count(0)
    page.keyboard.press("Escape")
    expect(review).to_be_focused()
    print("U50 reader retry and focused drive review passed")
    d["Volumes"], d["Discovery"], d["Management"] = original
    page.evaluate("refresh(true)")
    print("U44 system share availability during recovery passed")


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
    check_system_scope(page, d)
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


def check_quick_start(browser, url):
    """U55. A slow file picker, an empty server and a returning owner."""
    tab = browser.new_page(viewport={"width":320,"height":680}, has_touch=True, reduced_motion="reduce")
    errors, unexpected = [], []
    tab.on("pageerror", lambda exc: errors.append(type(exc).__name__))
    writes = []
    state = {"setup":True, "pairing":"ready"}
    def handle(route):
        if route.request.url == url+"/api/dashboard" and route.request.method == "GET":
            if state.get("offline"):
                return route.abort()
            return route.fulfill(status=401 if "setup" in state else 200, json=state)
        if route.request.method == "POST" and route.request.url == url+"/api/settings/server":
            writes.append(route.request.post_data_json)
            return route.abort()
        unexpected.append(route.request.method)
        route.abort()
    tab.route("**/api/**", handle)
    tab.goto(url)
    code = tab.locator("#code")
    expect(code).to_be_focused()
    # Finishing an older read must never reinsert a discarded credential.
    tab.evaluate("""() => {
      File.prototype.text = () => new Promise(resolve => window.finishRead = resolve);
    }""")
    tab.locator("#pair-file").set_input_files({"name":"setup.txt","mimeType":"text/plain","buffer":b"a"*65})
    tab.wait_for_function("() => !!window.finishRead")
    code.fill("x")
    code.fill("")
    tab.evaluate("() => finishRead('a'.repeat(64)+'\\n')")
    assert code.input_value()=="" and not unexpected, "Late file overwrote a cleared code"
    expect(code).to_be_focused()
    expect(tab.locator("#pair-status")).to_be_empty()
    tab.reload()
    expect(code).to_be_focused()
    capture(tab,"pair-start")
    tab.locator("#code-help > summary").tap()
    tab.locator("#pair-manual summary").tap()
    expect(tab.locator("#pair-manual samp")).to_have_text("/diskbeacon -pair-code-wait")
    expect(tab.locator("#pair-manual code")).to_have_text("docker compose exec diskbeacon /diskbeacon -pair-code")
    state.clear()
    rows,items=[],[]
    state.update(Server="Home NAS", Welcome="a"*64, Volumes=[], Management=dict(Revision="b"*64,Rows=rows),
                 Discovery=dict(Host=True,Items=items,Unavailable=True,Offline=True,Checking=False))
    tab.reload()
    expect(tab.locator("#welcome-title")).to_be_focused()
    name = tab.locator("#welcome-name")
    name.fill("Test draft")
    open_button, manage = tab.locator("#welcome-open"), tab.locator("#welcome-manage")
    def primary(button):
        expect(tab.locator("#welcome button.primary:visible")).to_have_count(1)
        expect(button).to_have_class(re.compile(r"\bprimary\b"))
        assert tab.evaluate("document.documentElement.scrollWidth <= innerWidth")
    expect(tab.locator("#welcome-discovery")).to_contain_text("retry")
    primary(open_button)
    state["Discovery"].update(Offline=False,Unavailable=False)
    for n in range(4):
        item=dict(Name="mnt/"+"a"*64+str(n),Filesystem="ext4")
        items.append(item)
        rows.append(dict(ID=str(n+1)*64,Relative=item["Name"],Mode="access",Available=False,**item))
    tab.evaluate("refresh(true)")
    expect(manage).to_have_text("Manage drives")
    expect(tab.locator("#welcome-discovery")).to_contain_text("access")
    primary(open_button)
    # Remembered drives still have names and filesystems, but are not new choices.
    for row,mode in zip(rows, ("ignored","paused","ignored","paused")):
        row.update(Mode=mode,Available=True)
    tab.evaluate("refresh(true)")
    primary(open_button)
    expect(tab.locator("#welcome-discovery")).to_contain_text("Review these")
    rows[-1].update(Mode="available", Available=True)
    manage.focus()
    tab.evaluate("refresh(true)")
    expect(manage).to_be_focused()
    expect(manage).to_have_text("Choose drives")
    expect(tab.locator("#welcome-found li")).to_have_count(3)
    expect(tab.locator("#welcome-found li").first).to_contain_text(items[-1]["Name"])
    primary(manage)
    expect(open_button).to_be_enabled()
    name.focus()
    name.press("Enter")
    expect(tab.locator("#drive-dialog")).to_be_visible()
    tab.keyboard.press("Escape")
    expect(manage).to_be_focused()
    # Decide later attempts only a server save, even on an interrupted reply.
    assert not writes
    expect(open_button).to_have_text("Decide later")
    open_button.tap()
    expect(tab.locator("#welcome-error")).to_contain_text("Save unconfirmed")
    assert writes == [{"Name":"Test draft","Revision":"a"*64,"Action":"finish"}]
    expect(name).to_have_value("Test draft")
    state["offline"]=True
    tab.evaluate("refresh(true)")
    expect(manage).to_be_disabled()
    expect(open_button).to_be_disabled()
    del state["offline"]
    # A new list after a long absence cannot select a drive or lose a draft.
    items.clear()
    rows.clear()
    state["Management"]["Revision"]="c"*64
    tab.evaluate("refresh(true)")
    primary(open_button)
    expect(tab.locator("#welcome-found")).to_be_empty()
    expect(name).to_have_value("Test draft")
    expect(tab.locator("#welcome-discovery")).to_contain_text("10 minutes")
    state.clear()
    state["setup"]=False
    tab.evaluate("refresh(true)")
    expect(tab.locator("#auth-title")).to_have_text("Welcome back")
    expect(name).to_have_value("")
    expect(tab.locator("#pair-manual")).not_to_have_attribute("open","")
    assert len(writes)==1 and not errors and not unexpected
    tab.close()
    print("U55 private setup and guided drive choices passed")


def check_setup_recovery(browser, url):
    """U77 and U78. Intercept every API call, including discarded attempts."""
    tab = browser.new_page(viewport={"width":320,"height":680}, has_touch=True, reduced_motion="reduce")
    tab.add_init_script("window.setInterval=()=>1")
    tab.set_default_timeout(5000)
    errors, writes = [], []
    tab.on("pageerror", lambda e: errors.append(type(e).__name__))
    state = dict(setup=True, pairing="ready")
    def handle(route):
        req = route.request
        endpoint = req.url.removeprefix(url+"/api/")
        if req.method == "GET" and endpoint == "dashboard":
            return route.fulfill(status=401 if "setup" in state else 200, json=state)
        writes.append(endpoint)
        if endpoint == "setup":
            if state.get("claimed"):
                return route.fulfill(status=409,json={"error":"Already claimed."})
            return route.fulfill(status=503, json={"error":"Unable to save the account."})
        if endpoint == "login":
            return route.fulfill(status=401, json={"error":"Invalid username or password."})
        if endpoint == "settings/server":
            state.clear()
            state.update(setup=False)
            return route.fulfill(status=401, json={"setup":False,"error":"Sign in to continue."})
        errors.append("unexpected request")
        route.abort()
    tab.route("**/api/**",handle)
    tab.goto(url)
    code = tab.locator("#code")
    user, password, repeat = [tab.locator(f"#login input[name={name}]") for name in ("username","password","repeat")]
    expect(code).to_be_focused()
    key = secrets.token_hex(32)
    code.fill(key)
    user.fill("owner")
    for field in (password,repeat):
        field.fill("local example phrase")
    repeat.press("Enter")
    # A server error with a JSON body can also follow an interrupted claim.
    expect(tab.locator("#retry-dashboard")).to_be_focused()
    for field in (code,user,password,repeat):
        assert not field.input_value(), "Credential remained after an uncertain claim"
    assert writes == ["setup"]
    state.clear()
    state.update(setup=False)
    tab.locator("#retry-dashboard").tap()
    expect(user).to_be_focused()
    tab.locator("#account-help summary").tap()
    expect(tab.locator("#account-help")).to_contain_text("state volume")
    assert writes == ["setup"]
    user.fill("owner")
    password.fill("rejected example phrase")
    password.press("Enter")
    expect(tab.locator("#auth-error")).to_contain_text("Invalid")
    expect(password).to_be_focused()
    assert not password.input_value() and user.input_value()=="owner"
    assert writes == ["setup","login"]
    assert key not in tab.url and key not in tab.evaluate("JSON.stringify([localStorage,sessionStorage])")
    # A claim completed in another tab requires sign-in, never a new proof.
    state.update(setup=True, pairing="ready")
    tab.reload()
    expect(code).to_be_focused()
    state["claimed"]=True
    code.fill(key)
    user.fill("owner")
    for field in (password,repeat):
        field.fill("local example phrase")
    repeat.press("Enter")
    expect(user).to_be_focused()
    expect(tab.locator("#auth-error")).to_contain_text("already exists")
    assert all(not field.input_value() for field in (code,user,password,repeat))
    assert writes == ["setup","login","setup"]
    writes.clear()
    assert not errors
    print("U77 uncertain account creation and returning sign-in passed")

    state.clear()
    items = [dict(Name="mnt/"+s,Filesystem="ext4") for s in ("Photos","Archive","Music","Backup")]
    rows = [dict(ID=str(i+1)*64,Relative=item["Name"],Mode=mode,Available=True,**item)
            for i,(item,mode) in enumerate(zip(items,("ignored","paused","available","available")))]
    state.update(Server="Home NAS", Welcome="a"*64, Volumes=[], Management=dict(Revision="b"*64,Rows=rows),
                 Discovery=dict(Host=True,Items=items,Checking=False,Unavailable=False))
    tab.reload()
    expect(tab.locator("#welcome-title")).to_be_focused()
    draft=tab.locator("#welcome-name")
    draft.fill("Unsaved server")
    manage=tab.locator("#welcome-manage")
    manage.tap()
    tab.locator("#drive-choices [name=pick]").first.check()
    state.update(Server="New label",Welcome="c"*64)
    tab.evaluate("refresh(true)")
    expect(tab.locator("#drive-dialog")).to_be_hidden()
    expect(tab.locator("#drive-choices [name=pick]")).to_have_count(0)
    expect(draft).to_have_value("Unsaved server")
    expect(tab.locator("#welcome-open")).to_be_disabled()
    expect(tab.locator("#welcome button.primary:visible")).to_have_count(1)
    expect(tab.locator("#welcome-reload")).to_be_focused()
    tab.locator("#welcome-reload").tap()
    expect(draft).to_have_value("New label")
    expect(tab.locator("#welcome-found li").first).to_contain_text("Ready")
    expect(tab.locator("#welcome-found li").last).to_contain_text("Ignored")
    expect(tab.locator("#welcome-discovery")).to_contain_text("2 ready")
    expect(tab.locator("#welcome-discovery")).to_contain_text("4")
    manage.tap()
    expect(tab.locator("#drive-choices [name=pick]:checked")).to_have_count(0)
    tab.keyboard.press("Escape")
    assert not writes
    draft.fill("Another draft")
    tab.locator("#welcome-open").tap()
    expect(user).to_be_focused()
    expect(tab.locator("#auth-hint")).to_contain_text("session ended")
    expect(tab.locator("#welcome-found")).to_be_empty()
    expect(draft).to_have_value("")
    expect(tab.locator("#account-help")).not_to_have_attribute("open","")
    assert not errors and writes == ["settings/server"]
    tab.close()
    print("U78 stale setup choices and session loss passed")


def check_private_file(browser, url):
    tab = browser.new_page(viewport={"width":320,"height":680}, has_touch=True)
    tab.set_default_timeout(5000)
    errors = []
    tab.on("pageerror", lambda _: errors.append("script"))
    key = secrets.token_hex(32)
    claims = []

    def handle(route):
        req = route.request
        if req.url == url+"/api/dashboard":
            return route.fulfill(status=401, json={"setup": len(claims)<2, "pairing":"ready"})
        if req.url == url+"/api/setup" and req.method == "POST":
            claims.append(req.post_data_json.get("Key") == key)
            if len(claims) == 1:
                return route.fulfill(status=410, json={"error":"expired"})
            return route.abort()  # A saved account with a lost response must not be replayed.
        errors.append("unexpected request")
        route.abort()

    tab.route("**/api/**", handle)
    tab.goto(url)
    code = tab.locator("#code")
    expect(code).to_be_focused()
    expect(code).to_have_attribute("type","password")
    tab.locator("#code-help > summary").tap()
    expect(tab.locator("#pair-help")).to_be_visible()
    expect(tab.locator("#legacy-help")).to_be_hidden()
    assert tab.evaluate("document.documentElement.scrollWidth <= innerWidth")
    for bad in (b"", b"x"*64+b"\n", b"a"*66):
        tab.locator("#pair-file").set_input_files({"name":"setup.txt","mimeType":"text/plain","buffer":bad})
        expect(tab.locator("#auth-error")).to_contain_text("setup.txt")
        assert not code.input_value() and not claims
    for attempt in range(2):
        with tab.expect_file_chooser() as picker:
            tab.locator("#pair-choose").tap()
        picker.value.set_files({"name":"setup.txt","mimeType":"text/plain","buffer":(key+"\n").encode()})
        expect(tab.locator("#login [name=username]")).to_be_focused()
        assert code.input_value() == key and not tab.locator("#pair-file").input_value()
        expect(tab.locator("#pair-status")).to_contain_text("File loaded")
        assert key not in tab.locator("#login").inner_text()
        for field in ("username","password","repeat"):
            tab.locator(f"#login [name={field}]").fill("owner" if field=="username" else "disposable website password")
        tab.locator("#login [type=submit]").tap()
        if attempt == 0:
            expect(tab.locator("#pair-check")).to_be_focused()
            assert not code.input_value()
            tab.locator("#pair-check").tap()
            expect(code).to_be_focused()
            key = secrets.token_hex(32)
    expect(tab.locator("#retry-dashboard")).to_be_focused()
    tab.locator("#retry-dashboard").tap()
    expect(tab.locator("#auth-title")).to_have_text("Welcome back")
    assert not code.input_value() and not errors and claims == [True, True]
    assert key not in tab.url and key not in tab.evaluate("JSON.stringify([localStorage,sessionStorage])")
    tab.close()
    print("U48 private setup file and renewal passed")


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
    page.locator("#code-help > summary").click()
    expect(page.locator("#legacy-help code").first).to_have_text("/diskbeacon -data /data/state -setup-code")
    expect(page.locator("#legacy-help code").last).to_have_text("docker compose exec diskbeacon /diskbeacon -data /data/state -setup-code")
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    page.locator("#code-help > summary").click()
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
    saved=[]
    child="b"*64+"."+"e"*32
    def inspect_request(route):
        calls.append(route.request.post_data_json)
        if calls[-1]["Action"]=="folder-list":
            parent=calls[-1].get("Parent")
            if parent==child:
                return route.fulfill(status=409,json={"error":"stale"})
            if parent:
                assert parent=="b"*64
                return route.fulfill(json=dict(Options=[dict(ID=child,Name="Shows"),
                    dict(ID=parent+"."+"f"*32,Name="<img>"+"x"*200)]))
            return route.fulfill(json=dict(Saved=saved,Options=[dict(ID=letter*64,Name=n) for letter,n in zip("abcd",["Backups","Downloads","Media","Projects"])]))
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
    # U52. Separate branches, stale child, no overlap, explicit saved vs wider scans.
    page.locator("[data-action=pick-folders]").click()
    page.get_by_label("Media",exact=True).check()
    page.get_by_role("button", name="Open Downloads").click()
    page.get_by_label("Shows",exact=True).check()
    expect(page.get_by_role("button",name="Open Shows")).to_be_disabled()
    expect(page.locator("#folder-list img")).to_have_count(0)
    assert page.evaluate("document.querySelector('#folder-dialog').scrollWidth <= document.querySelector('#folder-dialog').clientWidth")
    page.locator("#folder-up").click()
    expect(page.locator("#folder-list input").nth(1)).to_be_disabled()
    page.evaluate("refresh(true)")
    expect(page.locator("#folder-start")).to_have_text("Scan selected (2)")
    if OUT:
        page.locator("#folder-dialog").screenshot(path=str(Path(OUT)/"nested-picker.png"))
    page.locator("#folder-start").click()
    page.wait_for_function("() => !busy")
    saved.extend(["c"*64,child])
    assert calls[-1]==dict(Action="inspect-picked",IDs=["data"],Revision="e"*64,Pick=saved)
    d["Management"]["Rows"][0]["Selected"]=2
    d["Scans"]["data"]["Files"][0]["Previous"]=65*10**9
    page.evaluate("refresh(true)")
    expect(page.locator("#largest-files li").first).to_contain_text("+2 GB")
    if OUT:
        # A normal five-second poll can redraw this card while Playwright
        # scrolls to it. Reacquire only a detached card and recheck its data.
        card=page.locator("section").filter(has=page.locator("#largest-files"))
        try:
            card.screenshot(path=str(Path(OUT)/"changes-phone.png"))
        except BrowserError as exc:
            if "Element is not attached" not in str(exc):
                raise
            expect(card.locator("#largest-files li").first).to_contain_text("+2 GB")
            card.screenshot(path=str(Path(OUT)/"changes-phone.png"))
    page.locator("[data-action=scan-saved]").click()
    page.wait_for_function("() => !busy")
    assert calls[-1]==dict(Action="inspect-saved",IDs=["data"],Revision="e"*64)
    page.locator("[data-action=pick-folders]").click()
    expect(page.get_by_label("Media",exact=True)).to_be_checked()
    page.get_by_role("button", name="Open Downloads").click()
    expect(page.get_by_label("Shows",exact=True)).to_be_checked()
    page.locator("#folder-clear").click()
    expect(page.locator("#folder-start")).to_be_disabled()
    page.get_by_role("button",name="Open Shows").click()
    expect(page.locator("#folder-retry")).to_be_visible()
    page.locator("#folder-retry").click()
    expect(page.locator("#folder-start")).to_be_disabled()
    expect(page.locator("#folder-up")).to_be_enabled()
    page.locator("#folder-back").click()
    assert calls[-1]["Parent"]==child and calls[-1]["Action"]=="folder-list"
    page.locator("#scan-everything summary").click()
    page.locator("[data-action=scan-all]").click()
    page.wait_for_function("() => !busy")
    assert calls[-1]==dict(Action="inspect",IDs=["data"],Revision="e"*64)
    d.update(Scanning="data",ScanEntries=768)
    page.evaluate("refresh(true)")
    expect(page.locator("#panel")).to_contain_text("768 entries checked")
    expect(page.locator("[data-action=pick-folders]")).to_have_count(0)
    page.locator("[data-action=cancel]").click()
    page.wait_for_function("() => !busy")
    assert calls[-1]["Action"]=="cancel"
    d.update(Scanning="",ScanEntries=0)
    print("U52 nested choices, saved scans and progress passed")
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
    check_client_edits(page,d)
    check_topics(page,d)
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
        capture_through(page, "overview", ".hero + .card")
        page.get_by_role("button", name="Change", exact=True).click()
        page.locator("section").filter(has_text="Backups/").screenshot(path=str(Path(OUT)/"folders.png"))
        page.get_by_role("button", name="Drive rules").click()
        expect(page.locator("#rules")).to_be_visible()
        capture_through(page, "rules", "#content")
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
    expect(page.locator('[data-action^="guard:managed:"]')).to_have_count(0)
    expect(page.get_by_role("button",name="Auto pause & resume")).to_have_count(0)
    d["Connections"][1]["PrivateRecovery"]=True
    page.reload()
    page.get_by_role("button",name="View decisions").click()
    page.locator("#guard-mode-sab summary").click()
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
        expect(tab.locator("#welcome-discovery")).to_contain_text("Storage reader offline")
        tab.locator("#welcome-name").fill("Home server")
        # Browser presentation uses synthetic entries. H04 covers real mount evidence.
        preparing = [False]
        def substitute(route):
            d = route.fetch().json()
            assert d["Discovery"]["Host"] and not d["Volumes"]
            items = [dict(Name="System drive",Filesystem="ext4"),dict(Name="mnt/Archive",Filesystem="xfs"),
                     dict(Name="media/Backup",Filesystem="exfat")]
            d["Discovery"].update(Items=items,Checking=False,Unavailable=False,Offline=False,Insights=True,Refreshing=preparing[0])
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


def check_refinements(browser, offline):
    """Run the actual UI against the deterministic offline adapter."""
    page = browser.new_page(viewport={"width": 320, "height": 780}, has_touch=True, locale="en-US")
    issues = []
    page.on("pageerror", lambda e: issues.append(str(e)))
    def offline_only(route):
        if route.request.url == "http://localhost/" and route.request.is_navigation_request():
            return route.fulfill(content_type="text/html", body=offline.read_text())
        issues.append("Unexpected request")
        route.abort()
    page.route("**/*", offline_only)
    page.add_init_script("window.setInterval = () => 1")
    page.goto("http://localhost/")
    page.set_default_timeout(2500)
    expect(page.locator(".hero")).to_be_visible()
    page.evaluate("""() => {
        Object.assign(vol(), {WarningsOff:true, State:"Critical", Total:2e12, Available:46e9,
            Used:1854e9, Reserved:100e9, Reason:"Critical space limit reached"});
        render();
    }""")
    panel = page.locator("#panel")
    expect(panel).to_contain_text("46 GB available")
    expect(panel).to_contain_text("100 GB")
    expect(panel).to_contain_text("above 200 GB")
    expect(page.locator("[data-action=scan]")).to_have_count(0)
    page.get_by_role("button", name="Review limits").tap()
    expect(page.locator("#rule-fields")).to_be_visible()
    expect(page.locator("#space-warnings")).not_to_be_checked()
    expect(page.locator("[name=Unit]")).to_be_focused()
    expect(panel).to_contain_text("Example")
    page.get_by_role("button", name="Cancel", exact=True).tap()
    assert page.evaluate("vol().WarningsOff && vol().Rules.Unit === '%'")
    page.evaluate("""() => {
        const v=vol();
        Object.assign(v, {Available:200e9, Inodes:100, FreeInodes:2, Reason:"Very few free inodes"});
        render();
    }""")
    expect(panel).to_contain_text("2 free inodes")
    expect(panel).to_contain_text("above 5%")
    page.evaluate("Object.assign(vol(), {Reason:'Below recovery limit', FreeInodes:5}); render()")
    expect(panel).to_contain_text("warning limits")
    page.evaluate("Object.assign(vol(), {State:'Recovering', FreeInodes:7, Available:250e9}); render()")
    expect(page.locator("[data-action=scan]")).to_be_visible()
    expect(panel).not_to_contain_text("Scanning is paused")
    assert not issues, issues
    print("U56 scan pressure, muted limits and recovery passed")

    page.evaluate("""() => {
        Object.assign(vol(), {Managed:true, State:"Normal", Reason:"", Used:1750e9});
        data.Management = {Rows:[{ID:vol().ID, Name:"Storage", Mode:"monitor", CanInspect:true, Insights:true, System:true}]};
        data.Scans.data={At:new Date(Date.parse(data.AsOf)-60000).toISOString(),
            Scope:"All shared system folders", Entries:5, Skipped:0,
            Folders:[{Name:"Archive/", Bytes:1350000}, {Name:"Empty/", Bytes:0}]};
        render();
    }""")
    summary = page.locator("#scan-summary")
    expect(summary).to_contain_text("1.35 MB")
    expect(summary).to_contain_text("1.75 TB used")
    expect(summary).to_contain_text("shared folders only")
    expect(page.locator(".bands")).to_have_count(0)
    page.evaluate("""Object.assign(data.Scans.data, {Scope:"Selected folders", Partial:true, Skipped:2});
        data.Management.Rows[0].Selected=1; render()""")
    expect(summary).not_to_contain_text("shared folders only")
    expect(summary).to_contain_text("reported")
    expect(panel).to_contain_text("2 skipped")
    page.evaluate("""Object.assign(data.Scans.data, {Folders:Array.from({length:100},(_,i)=>({Name:'Item'+i,Bytes:2e10})),
        Partial:false, Skipped:0}); render()""")
    expect(summary).to_contain_text("100 groups")
    expect(summary).not_to_contain_text("%")
    expect(page.locator(".bands")).to_have_count(1)
    page.evaluate("vol().State='Stale'; render()")
    expect(summary).not_to_contain_text("used now")
    page.evaluate("vol().State='Normal'; data.Scans.data.Folders=[]; render()")
    expect(panel).to_contain_text("No allocated files found")
    assert not issues, issues
    print("U57 scoped allocation and incomplete reports passed")

    page.evaluate("""() => {
        data.Discovery={Host:true, Items:[], Checked:data.AsOf};
        data.Management.Rows[0].Mode='watch';
        data.Management.Rows[0].Selected=0;
        delete data.Scans.data;
        render();
    }""")
    open_share = page.get_by_role("button", name="Include more folders")
    open_share.tap()
    paths = page.locator("#share-paths")
    snippet = page.locator("#share-yaml")
    expect(paths).to_be_focused()
    valid = "/Library One\n/Archive/Photos"
    paths.fill(valid)
    expect(snippet).to_have_value("\n".join(
        f'      - type: bind\n        source: "{s}"\n        target: "/sources{s}"\n'
        '        read_only: true\n        bind:\n          create_host_path: false' for s in valid.splitlines()))
    page.evaluate("render()")
    expect(paths).to_have_value(valid)
    page.evaluate("Object.defineProperty(navigator, 'clipboard', {value:undefined})")
    page.evaluate("document.execCommand = cmd => cmd === 'copy'")
    page.locator("#share-copy").tap()
    expect(page.locator("#share-status")).to_have_text("Copied.")
    page.evaluate("document.execCommand = () => false")
    page.locator("#share-copy").tap()
    expect(page.locator("#share-status")).to_have_text("Use Copy on the selected text.")
    expect(snippet).to_be_focused()
    assert snippet.evaluate("e => e.selectionStart===0 && e.selectionEnd===e.value.length")
    for bad in ("/", "/var/lib/docker", "/Library/.ssh", "/HOME", "/USR/bin", "/Library/../etc", "/Photos/\t",
                "/media/files", "/mnt", "relative", "/Library\n/Library", "/Books\n/Books/Art",
                "/Books/Art\n/Books", "/Library/credentials", "/Library/docker.sock", "/Books:rw",
                "/Library/${DIR}", "/Configs", "/Library\n    privileged: true", "/"+("a"*180),
                "/Archive" + "x"*1448 + "/private",
                "\n".join("/Item"+str(i) for i in range(9))):
        paths.fill(bad)
        expect(snippet).to_have_value("")
        expect(page.locator("#share-error")).not_to_be_empty()
    paths.evaluate("""e => {
        e.value = "/Public" + "\\n".repeat(1440) + "/private";
        e.dispatchEvent(new Event("input"));
    }""")
    expect(page.locator("#share-error")).to_contain_text("180 characters")
    expect(snippet).to_have_value("")
    paths.fill(valid)
    page.keyboard.press("Escape")
    expect(paths).to_have_value("")
    expect(snippet).to_have_value("")
    expect(open_share).to_be_focused()
    open_share.tap()
    paths.fill(valid)
    page.evaluate("data.Management.Revision='changed'; render()")
    expect(page.locator("#share-dialog")).not_to_be_visible()
    expect(paths).to_have_value("")
    assert not page.evaluate("JSON.stringify(localStorage).includes('Library One')")
    # A missing share is actionable. A disabled reader first needs its scan options.
    for block in ("off", "disabled"):
        page.evaluate("""() => {
            Object.assign(data.Management.Rows[0], {Relative:"System drive", System:false,
                CanInspect:false, Insights:false, ScanBlock:"missing"});
            render();
        }""")
        open_share.press("Enter")
        paths.fill(valid)
        expect(snippet).not_to_have_value("")
        page.evaluate("block => {data.Management.Rows[0].ScanBlock=block; render()}", block)
        expect(page.locator("#share-dialog")).not_to_be_visible()
        expect(paths).to_have_value("")
        expect(snippet).to_have_value("")
        expect(open_share).to_have_count(0)
        page.locator("#scan-sharing summary").press("Enter")
        expect(page.locator("#scan-sharing")).to_contain_text("-system-folders")
    page.evaluate("""() => {
        Object.assign(data.Management.Rows[0], {System:true, CanInspect:true, Insights:true, ScanBlock:""});
        render();
    }""")
    expect(open_share).to_be_visible()
    assert not issues, issues
    print("U58 private read-only share instructions passed")

    page.evaluate("render()")
    expect(panel).to_contain_text("Ready to scan")
    expect(panel).to_contain_text("shared folders on this drive")
    expect(page.locator("[data-action=scan]")).to_be_visible()
    page.evaluate("data.Management.Rows[0].Selected=2; render()")
    expect(panel).to_contain_text("2 saved folders")
    expect(page.locator("[data-action=scan-all]")).not_to_be_visible()
    page.evaluate("""() => {
        data.Scans.data={At:data.AsOf, Folders:[], Entries:0};
        data.Scanning=vol().ID; data.ScanEntries=4321; render()
    }""")
    expect(panel).to_contain_text("4,321 entries checked")
    expect(panel).to_contain_text("Last report")
    expect(page.locator("[data-action=cancel]")).to_be_visible()
    expect(open_share).to_have_count(0)
    page.evaluate("data.Scanning=''; render()")
    expect(panel).to_contain_text("Wait five seconds")
    expect(page.locator("[data-action=scan-saved]")).to_have_count(0)
    page.evaluate("delete data.Scans.data; data.Management.Rows[0].Insights=false; render()")
    expect(page.locator("[data-action=allow-scans]")).to_be_visible()
    expect(panel).not_to_contain_text("Ready to scan")
    page.evaluate("data.Management.Rows[0].Mode='review'; render()")
    expect(open_share).to_have_count(0)
    expect(panel).to_contain_text("Review drive")
    assert not issues, issues
    print("U59 ready, running and stopped scans passed")

    page.evaluate("""() => {
        data.Management.Rows[0].Mode="watch";
        data.Connections=[{Kind:"ntfy", Status:"Alerts enabled"}];
        data.Topics=[{ID:"ntfy", Name:"House", Drives:["media","data"], Events:["Critical","Unavailable"],
            Server:"example.test", Last:data.AsOf, Status:"Test accepted by server"}];
        selected="media";
        navigate("connections");
    }""")
    card = page.locator(".topic-card")
    expect(card).to_contain_text("Some alerts off")
    expect(card).to_contain_text("Test accepted by server")
    expect(card).to_contain_text("Drive unavailable")
    expect(card).to_contain_text("Media library")
    page.get_by_role("button", name="Review rules for Data NVMe").tap()
    expect(page.locator("#rules h2")).to_have_text("Data NVMe")
    expect(page.locator("#space-warnings")).not_to_be_checked()
    page.evaluate("data.Topics[0].Disabled=true; navigate('connections')")
    expect(card).to_contain_text("Disabled")
    expect(card).not_to_contain_text("Some alerts off")
    expect(card.get_by_role("button", name="Send test")).to_be_visible()
    page.evaluate("Object.assign(data.Topics[0],{Disabled:false, Events:['Critical'], Drives:['data']}); render()")
    expect(card).to_contain_text("Low-space alerts off")
    expect(card.locator(".badge")).not_to_have_text("Enabled")
    page.evaluate("data.Topics[0].Events=['Unavailable']; render()")
    expect(card.locator(".badge")).to_have_text("Enabled")
    expect(card).not_to_contain_text("Low-space alerts off")
    page.evaluate("data.Topics[0].Drives=['missing']; render()")
    expect(card).to_contain_text("Review needed")
    # A stopped watch can disappear without invalidating the other destinations.
    page.evaluate("""() => {
        Object.assign(data.Topics[0], {Drives:["web:"+"b".repeat(64),"data"],
            Events:["Warning","Unavailable","NewStorage"]});
        render();
    }""")
    muted = card.get_by_role("button", name="Review rules for Data NVMe")
    enable = card.get_by_role("button", name="Enable", exact=True)
    expect(card.locator(".badge")).to_have_text("Review needed")
    expect(card).to_contain_text("New storage detected")
    expect(card).to_contain_text("Missing drive")
    expect(card).to_contain_text("Resume monitoring")
    expect(card).to_contain_text("Low-space alerts are off")
    expect(muted).to_be_visible()
    expect(card.locator("[data-action^='alert-rules:']")).to_have_count(1)
    expect(card.get_by_role("button", name="Send test")).to_be_visible()
    muted.press("Enter")
    expect(page.locator("#rules h2")).to_have_text("Data NVMe")
    expect(page.locator("#space-warnings")).not_to_be_checked()
    page.evaluate("data.Topics[0].Disabled=true; navigate('connections')")
    expect(card.locator(".badge")).to_have_text("Disabled")
    expect(enable).to_have_count(0)
    expect(muted).to_have_count(0)
    expect(card.get_by_role("button", name="Edit")).to_be_visible()
    # A monitored drive with a failed reading still has a valid routing ID.
    page.evaluate("""() => {
        data.Volumes.push({...vol(), ID:data.Topics[0].Drives[0], Name:"Archive", State:"Unavailable"});
        render();
    }""")
    expect(enable).to_be_visible()
    expect(card).not_to_contain_text("Missing drive")
    page.evaluate("data.Volumes.pop(); data.Topics[0].Drives=['data']; render()")
    expect(enable).to_be_visible()
    page.evaluate("data.Topics[0].Review=true; render()")
    expect(enable).to_have_count(0)
    page.evaluate("data.Topics[0].Disabled=false; render()")
    expect(card.locator(".badge")).to_have_text("Review needed")
    expect(muted).to_have_count(0)
    expect(card.get_by_role("button", name="Send test")).to_have_count(0)
    page.evaluate("data.Topics[0].Review=false")
    page.evaluate("Object.assign(data.Topics[0],{Drives:[], Events:['NewStorage']}); render()")
    expect(card).to_contain_text("New storage detected")
    expect(card.locator(".badge")).to_have_text("Enabled")
    page.evaluate("""() => {
        const id="web:"+"a".repeat(64);
        data.Volumes.push({...vol(), ID:id, Name:"Workshop", WarningsOff:true});
        Object.assign(data.Topics[0],{Drives:["data",id], Events:["Warning"]});
        render();
    }""")
    card.locator("summary").tap()
    page.get_by_role("button", name="Review rules for Workshop").tap()
    expect(page.locator("#rules h2")).to_have_text("Workshop")
    page.evaluate("selected='data'; data.Volumes.pop(); navigate('overview')")
    assert not issues, issues
    print("U60 effective topic routes and rule links passed")

    page.evaluate("""() => {
        data.Discovery.Limited=true;
        data.History.data=[];
        render();
    }""")
    page.locator("#discovery-list summary").first.tap()
    expect(panel).to_contain_text("check its mount and shared folders")
    expect(panel).to_contain_text("Only changes are saved")
    page.evaluate("data.History.data=[{Time:data.AsOf,Total:vol().Total,Available:vol().Available}]; render()")
    expect(panel).to_contain_text("second saved reading")
    expect(page.locator("#timeline")).to_have_count(0)
    page.locator("[data-action=rules]").tap()
    page.locator("#show-limits").tap()
    preview = page.locator("#limit-preview")
    expect(preview).to_contain_text("100 GB")
    expect(preview).to_contain_text("200 GB")
    page.locator("[name=Critical]").fill("3")
    expect(preview).to_contain_text("60 GB")
    page.locator("[name=Critical]").fill("0")
    expect(preview).to_be_empty()
    page.locator("[name=Critical]").fill("3")
    page.locator("[name=Unit]").select_option("GB")
    expect(preview).to_be_empty()
    page.get_by_role("button", name="Cancel", exact=True).tap()
    assert page.evaluate("vol().WarningsOff && vol().Rules.Critical===5")
    page.locator("#host button").tap()
    page.locator("#saved-data summary").tap()
    expect(page.locator("#saved-data")).to_contain_text("state volume")
    page.keyboard.press("Escape")
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    assert not issues, issues
    print("U61 rule preview, history and returning owners passed")
    page.close()


def check_menus(browser, offline):
    """U62. A disclosure belongs to the drive or report that opened it."""
    page = browser.new_page(viewport={"width": 390, "height": 780}, has_touch=True)
    issues = []
    page.on("pageerror", lambda e: issues.append(str(e)))
    page.on("request", lambda r: issues.append("Unexpected request") if r.url.startswith("http") else None)
    page.set_default_timeout(3000)
    page.set_content(offline.read_text())
    expect(page.locator(".hero")).to_be_visible()
    page.evaluate("""() => {
        const read = request;
        window.calls = [];
        request = (path, body) => {
          if (path !== "dashboard" || body) calls.push(path);
          return read(path, body);
        };
        data.Discovery = {Items:[], Limited:true, Checked:data.AsOf};
        data.Scans.media = structuredClone(data.Scans.data);
        data.Management = {Rows: data.Volumes.map(v => {
            v.Managed = true;
            return {ID:v.ID, Mode:"watch", Selected:2, CanInspect:true, Insights:true};
        })};
        render();
    }""")
    identity = page.locator("#identity summary")
    files = page.locator("#largest-files summary")
    other = page.locator("#discovery-list > summary")
    other.tap()
    identity.press("Enter")
    page.locator("#scan-everything summary").press("Space")
    files.press("Space")
    page.evaluate("refresh(true)")
    expect(files).to_be_focused()
    assert page.locator("#identity[open], #largest-files[open], #discovery-list[open], #scan-everything[open]").count() == 4
    page.locator("#picker").select_option("media")
    assert not page.locator("#identity[open], #largest-files[open]").count(), "Details followed a different drive"
    expect(page.locator("#scan-everything:not([open])")).to_be_visible()
    expect(page.locator("#discovery-list")).to_have_attribute("open", "")
    identity.press("Enter")
    files.press("Enter")
    page.evaluate("data.Scans.media.At = data.AsOf; render()")
    assert not page.locator("#largest-files[open]").count(), "An older report opened new file names"
    expect(page.locator("#content")).to_be_focused()
    expect(page.locator("#identity")).to_have_attribute("open", "")
    page.set_viewport_size({"width": 1280, "height": 900})
    page.locator('.drive[data-id="data"]').click()
    assert not page.locator("#identity[open]").count()
    page.evaluate("""() => {
        data.Scans.data.Branches.push({Name:"Photos/" + "x".repeat(145) + "/", Bytes:1200});
        render();
    }""")
    root = page.locator(".branch > summary").first
    root.press("Enter")
    child = page.locator(".branch .branch > summary").first
    child.press("Space")
    page.evaluate("refresh(true)")
    expect(child).to_be_focused()
    for theme in ("light", "dark"):
        page.evaluate("t => document.documentElement.dataset.theme = t", theme)
        for width in (320, 390, 510, 511, 768, 1280, 1440):
            page.set_viewport_size({"width": width, "height": 780})
            assert page.evaluate("""() => document.documentElement.scrollWidth <= innerWidth &&
                [...document.querySelectorAll("summary, .top button, button.link")].every(e => {
                  const r = e.getBoundingClientRect();
                  return !r.width || (r.height >= 44 && r.width >= 44 && e.scrollWidth <= e.clientWidth + 1);
                })"""), (theme, width)
    page.emulate_media(forced_colors="active", reduced_motion="reduce")
    child.press("Space")
    expect(child).to_be_focused()
    assert child.evaluate("""e => getComputedStyle(e).outlineStyle !== "none" &&
        getComputedStyle(e,"::after").transitionDuration === "0s" """)
    other.scroll_into_view_if_needed()
    bounds = other.bounding_box()
    page.touchscreen.tap(bounds["x"] + bounds["width"] - 10, bounds["y"] + bounds["height"]/2)
    assert not page.locator("#discovery-list[open]").count()
    # A poll can also change the selection without a click.
    identity.press("Enter")
    page.evaluate("data.Volumes.shift(); refresh(true)")
    expect(page.locator("#identity:not([open])")).to_be_visible()
    expect(page.locator("#content")).to_be_focused()
    assert not issues and not page.evaluate("calls"), issues
    page.close()
    print("U62 scoped menus, keyboard and touch passed")


def check_overview(browser, offline):
    """U63 and U64. Use synthetic state and count every dashboard call."""
    page = browser.new_page(viewport={"width": 320, "height": 740}, has_touch=True, reduced_motion="reduce")
    issues = []
    page.on("pageerror", lambda e: issues.append(str(e)))
    page.on("request", lambda r: issues.append("Unexpected request") if r.url.startswith("http") else None)
    page.set_content(offline.read_text())
    expect(page.locator(".hero")).to_be_visible()
    page.evaluate("""() => {
        window.changes = [];
        const read = request;
        request = (path, body) => {
          if (path !== "dashboard" || body) changes.push(path);
          return read(path, body);
        };
        const first = data.History.data[0], last = data.History.data.at(-1);
        window.pair = [{...first, Time:new Date(Date.parse(data.AsOf) - 7*86400000 + 60000).toISOString()}, last];
        data.History.data = pair;
        render();
    }""")
    slider = page.locator("#timeline")
    expect(slider.locator("circle")).to_have_count(2)
    expect(slider.locator("polyline")).to_have_count(0)
    expect(slider).to_have_accessible_description(re.compile("Saved changes.*Gaps"))
    slider.press("End")
    page.locator(".compare summary").press("Enter")
    page.locator("[data-action=reading-pin]").press("Space")
    slider.focus()
    page.evaluate("data.AsOf = new Date(Date.parse(data.AsOf) + 900000).toISOString(); refresh(true)")
    expect(slider).to_have_count(0)
    expect(page.locator(".chartbox")).to_contain_text("84 GB")
    expect(page.locator("[data-action=range-7]")).to_be_focused()
    page.evaluate("""() => {
        const next = {...pair[1], Time:data.AsOf, Available:82000000000};
        data.History.data = [pair[1], next];
        return refresh(true);
    }""")
    expect(page.locator("#picked")).to_contain_text("84 GB")
    expect(slider).to_have_attribute("aria-valuenow", "0")
    page.locator(".compare summary").press("Enter")
    expect(page.locator("[data-action=reading-pin]")).to_have_text("Clear comparison")
    slider.press("End")
    expect(page.locator("#difference")).to_contain_text("2 GB less free")
    # A missing or corrected point cannot regain a cursor just because it returns later.
    page.evaluate("data.History.data = []; refresh(true)")
    expect(page.locator(".chartbox")).to_contain_text("No saved readings")
    page.evaluate("data.AsOf = pair[1].Time; data.History.data = pair; refresh(true)")
    expect(page.locator(".cursor")).to_be_hidden()
    expect(page.locator("[data-action=reading-pin]")).to_have_text("Compare from here")
    slider.press("Home")
    page.evaluate("data.History.data = [{...pair[0], Available:1}]; refresh(true)")
    page.evaluate("data.History.data = pair; refresh(true)")
    expect(page.locator(".cursor")).to_be_hidden()
    assert not issues and not page.evaluate("changes"), issues
    print("U63 history gaps and single reading continuity passed")

    activity = page.locator("#activity")
    summary = page.locator("#activity > summary")
    expect(summary).to_be_visible()
    expect(summary).to_contain_text("Warning")
    expect(summary.locator("time")).to_have_attribute("datetime", page.evaluate("data.Events[0].Time"))
    assert not activity.evaluate("e => e.open")
    expect(activity.locator("li").first).to_be_hidden()
    summary.tap()
    expect(activity.locator("li")).to_have_count(1)
    expect(activity.locator("li")).to_contain_text("Low available space")
    expect(page.locator("#older")).to_have_count(0)
    page.evaluate("""() => {
        const event = data.Events[0];
        data.Events = [{...event, ID:"media", Reason:"Other drive"},
          {...event, State:"Normal", Reason:"Space recovered",
            Time:new Date(Date.parse(event.Time) - 60000).toISOString()},
          {...event, State:"Recovering", Reason:"<img src=x>" + "x".repeat(180)},
          event, event, event];
        return refresh(true);
    }""")
    expect(activity.locator("li")).to_have_count(5)
    expect(page.locator("#older")).to_have_count(0)
    expect(activity).not_to_contain_text("Other drive")
    expect(activity).to_contain_text("<img src=x>")
    expect(activity.locator("img")).to_have_count(0)
    expect(activity.locator("li").first).to_contain_text("Recovered")
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    page.evaluate("data.Events.push({...data.Events.at(-1), Reason:'Earlier event'}); refresh(true)")
    older = page.locator("#older summary")
    older.press("Space")
    page.evaluate("refresh(true)")
    expect(older).to_be_focused()
    expect(page.get_by_text("Earlier event", exact=True)).to_be_visible()
    summary.press("Enter")
    page.evaluate("refresh(true)")
    expect(summary).to_be_focused()
    expect(summary).to_contain_text("Recovered")
    expect(summary.locator("time")).to_have_attribute("datetime", page.evaluate("data.Events[1].Time"))
    expect(page.locator(".hero")).to_contain_text("Low available space")
    expect(activity.locator("li").first).to_be_hidden()
    summary.press("Space")
    page.evaluate("data.Events.pop(); refresh(true)")
    expect(page.locator("#older")).to_have_count(0)
    expect(activity.locator("li").first).to_be_visible()
    page.locator("#picker").select_option("media")
    assert not activity.evaluate("e => e.open")
    expect(activity).not_to_contain_text("Low available space")
    page.locator("#picker").select_option("backup")
    expect(page.locator("#activity")).to_have_count(0)
    expect(page.get_by_text("No incidents recorded for this drive.")).to_be_visible()
    page.evaluate("data.Events = []; render()")
    expect(page.locator("#activity")).to_have_count(0)
    page.locator("#picker").select_option("data")
    page.evaluate("data.Events = [{ID:'data', State:'Warning', Reason:'Private event', Time:data.AsOf}]; render()")
    summary.press("Space")
    expect(activity.locator("li")).to_contain_text("Private event")
    slider.press("End")
    page.evaluate("data.Readonly = true; render()")
    expect(page.get_by_text("Recent activity", exact=False)).to_have_count(0)
    expect(page.get_by_text("Private event")).to_have_count(0)
    expect(slider).to_have_count(0)
    page.evaluate("data.Readonly = false; render()")
    assert not activity.evaluate("e => e.open")
    expect(page.locator(".cursor")).to_be_hidden()
    assert not issues and not page.evaluate("changes"), issues
    page.close()
    print("U64 per-drive activity disclosure and privacy passed")


def check_download_protection(browser, offline):
    """U75–U76. Intercept every operation and exercise refresh during protection."""
    page = browser.new_page(viewport={"width":320,"height":740},has_touch=True)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("request", lambda r: errors.append("Unexpected request") if r.url.startswith("http") else None)
    page.evaluate("window.setInterval=()=>1")
    page.set_content(offline.read_text())
    expect(page.locator(".hero")).to_be_visible()
    page.evaluate("""() => {
        window.calls=[];
        const jobID = n => n.toString(16).padStart(64,"0");
        const held={Kind:'qb',Decision:'Held',Token:jobID(11),Name:'Held sample',Status:'Paused',
            CanResume:true,CanExclude:true,Need:5e9,Available:6e9,Reason:'Fits now'};
        const waiting={Kind:'qb',Decision:'Waiting',Waiting:true,Token:jobID(10),Name:'New submission',
            Status:'In DiskBeacon',Reason:'Needs more space'};
        const review={Kind:'sab',Decision:'Review',Token:jobID(13),Name:'Unmapped <job>',
            Status:'Downloading',Reason:'Drive or reading unverified',Need:10,Available:100,
            Parts:[{Role:'Final',Name:'Backup',Need:10,Available:100}]};
        const auto={...held,Kind:'sab',Token:jobID(12),Name:'Private hold',CanResume:false,AutoResume:true};
        data.Connections=['qb','sab'].map(Kind=>({Kind,Volume:'data',BufferGB:5,
            Status:'Monitor only',PrivateRecovery:Kind==='sab'}));
        data.Topics=[{ID:'ntfy',Name:'Storage alerts',Server:'example.test',Revision:'v',
            Drives:['data'],Events:['Warning']}];
        data.Protection={Modes:{qb:'automatic',sab:'managed'},Rows:[waiting,held,review,auto],
            Checked:new Date().toISOString(),History:[],Message:''};
        request=async (path, body)=>{
            if (path==='dashboard' && !body) return structuredClone(data);
            calls.push([path,body]);
            if (path==='settings/connection' && body.Action==='open')
                return {ID:'ntfy',Name:'Storage alerts',Revision:'v',Fields:{URL:'https://example.test',Drives:['data'],Events:['Warning']}};
            if (window.drop) throw Error('Simulated reply loss');
            return true;
        };
        navigate('connections');
    }""")
    def update(code=""):
        page.evaluate("async () => { const g=data.Protection;"+code+";await refresh() }")
    def button(name):
        return page.get_by_role("button", name=name, exact=True)
    def complete():
        page.wait_for_function("() => !busy")
    def calls():
        return page.evaluate("calls")
    guard=page.locator(".guard")
    rows=guard.locator(".guard-row")
    expect(rows.first).to_contain_text("Private hold")
    expect(rows.nth(1)).to_contain_text("Held sample")
    expect(rows.nth(2)).to_contain_text("Unmapped <job>")
    expect(rows.nth(2)).not_to_contain_text("budget")
    expect(page.locator("#panel > section").first).to_have_class(re.compile("guard"))
    expect(button("Disable all")).to_be_in_viewport()
    expect(button("Resume now")).to_have_count(1)
    expect(button("Keep paused")).to_have_count(2)
    expect(guard).to_contain_text("2 held")
    expect(guard).to_contain_text("1 to review")
    assert page.evaluate("data.Protection.Rows[0].Waiting")
    update("""g.Rows.push(...Array.from({length:5},(_,i)=>({...g.Rows[3],
        Name:'Other hold '+i,Token:i.toString(16).padStart(64,"0")})))""")
    expect(button("Keep paused")).to_have_count(7)
    update("g.Rows.length=4")
    mode=page.locator("#guard-mode-qb summary")
    mode.press("Enter")
    update()
    expect(mode).to_be_focused()
    expect(button("Dry run").first).to_be_visible()
    expect(button("Auto pause & resume")).to_have_count(0)
    mode.press("Space")
    expect(button("Dry run")).to_have_count(0)
    resume=button("Resume now")
    resume.focus()
    update("g.Rows.reverse()")
    expect(resume).to_be_focused()
    page.once("dialog", lambda dialog: dialog.dismiss())
    resume.press("Enter")
    complete()
    assert not calls()
    update("data.Pending=true")
    expect(guard).not_to_contain_text("6 GB budget")
    expect(button("Resume now")).to_have_count(0)
    expect(button("Queue .torrent when safe")).to_have_count(0)
    expect(button("Disable all")).to_be_visible()
    expect(button("Keep paused")).to_have_count(2)
    page.once("dialog",lambda dialog:dialog.accept())
    button("Keep paused").first.tap()
    complete()
    assert calls()==[["control",{"Action":"exclude","Token":f"{12:064x}"}]]
    update("data.Pending=false;g.ExclusionsFull=true")
    expect(button("Keep paused")).to_have_count(0)
    expect(button("Disable all")).to_be_visible()
    update("g.ExclusionsFull=false;g.Rows=[];data.Degraded=true")
    expect(button("Queue .torrent when safe")).to_have_count(0)
    expect(button("Disable all")).to_be_visible()
    assert not errors,errors
    print("U75 priority jobs, explicit modes and incomplete readings passed")

    update("data.Degraded=false;calls.length=0;g.Modes={};g.Locked=true")
    expect(guard).to_contain_text("Check")
    expect(button("I reviewed the queue")).to_have_count(0)
    update("""g.History=[{ID:'e'.repeat(64),Kind:'qb',Token:(15).toString(16).padStart(64,"0"),Action:'Pause',
         At:g.Checked,Result:'Uncertain',Reason:'Critical storage pressure'}]""")
    alarm=guard.locator(".alarm")
    expect(alarm).to_contain_text("qBittorrent")
    expect(alarm).to_contain_text("Pause")
    expect(alarm).to_contain_text("Critical storage pressure")
    expect(button("I reviewed the queue")).to_be_visible()
    expect(guard.locator(".guard-client")).to_have_count(0)
    page.once("dialog", lambda dialog: dialog.dismiss())
    button("I reviewed the queue").click()
    complete()
    assert not calls()
    update("g.History[0].ID='1'.repeat(64);window.drop=true")
    page.once("dialog", lambda dialog: dialog.accept())
    button("I reviewed the queue").click()
    complete()
    failure=page.locator("#guard-error")
    expect(failure).to_contain_text("unconfirmed")
    expect(failure).to_be_focused()
    update()
    expect(failure).to_be_visible()
    latest_entry="1"*64
    assert calls()==[["control",{"Action":"review","Token":latest_entry}]]
    update("g.Locked=false;g.Modes={qb:'automatic'};g.History=[];window.drop=false")
    page.locator(".topic-card").get_by_role("button",name="Edit").click()
    complete()
    name=page.locator("#service [name=Name]")
    name.fill("Unsaved label")
    update()
    expect(button("Disable all")).to_be_visible()
    expect(name).to_be_focused()
    button("Disable all").tap()
    complete()
    expect(name).to_have_value("Unsaved label")
    update("g.Modes={};g.Rows=[{Detached:true,Kind:'qb',Decision:'Needs file'}]")
    expect(button("Disable all")).to_have_count(0)
    expect(page.locator("#guard-inline")).to_be_hidden()
    update("data.Readonly=true")
    expect(page.locator("#service")).to_have_count(0)
    expect(page.locator("#guard-error")).to_have_count(0)
    assert [b["Action"] for _,b in calls()]==["review","open","disable"]
    assert not errors,errors
    print("U76 uncertain command review, reply loss and emergency stop passed")
    page.close()


def check_connections_review(browser, offline):
    """U73–U74. No real service, credential or delivery."""
    page = browser.new_page(viewport={"width":320,"height":780}, has_touch=True)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("request", lambda r: errors.append("Unexpected request") if r.url.startswith("http") else None)
    page.evaluate("window.setInterval=()=>1")
    page.set_content(offline.read_text())
    expect(page.locator(".hero")).to_be_visible()
    page.evaluate("""() => {
        Object.assign(data,{Connections:[{Kind:"ntfy",Status:"Alerts enabled"}],
            Discovery:{Items:[]}, Topics:[{ID:"ntfy",Name:"Storage alerts",Server:"example.test",
            Revision:"a".repeat(64),Disabled:true,Drives:["data"],Events:["Warning","Critical"]}]});
        vol().WarningsOff=true;
        window.calls=[];
        request=async (path, body)=>{
            if (path==="dashboard" && !body) return structuredClone(data);
            if (path!=="settings/connection") throw Error("Unexpected request");
            const t=data.Topics[0];
            calls.push(JSON.parse(JSON.stringify(body)));
            if (body.Action==="probe") throw Error("No response");
            if (body.Action==="open" && body.Kind==="sab") return {Revision:body.Revision,
                Fields:{URL:"https://example.test", Volume:"data", Prefix:"/downloads"}};
            if (body.Action==="open") return {ID:t.ID,Name:t.Name,Disabled:t.Disabled,Revision:t.Revision,
                Fields:{URL:"https://example.test",Drives:t.Drives,Events:t.Events}};
            if (body.Action==="test") return {Ticket:"receipt"};
            if (body.Action==="send" && window.lose) throw Error("Delivery unconfirmed");
            if (body.Action==="save" && window.lostSave) {
                t.Revision="d".repeat(64);
                throw Error("No response");
            }
            return {Revision:t.Revision};
        };
        navigate("connections");
    }""")
    def poll(code=""):
        page.evaluate("async () => { const t=data.Topics[0];"+code+";await refresh() }")
    def field(name):
        return page.locator("#service [name="+name+"]")
    def button(name):
        return page.get_by_role("button", name=name, exact=True)
    def tap(name):
        button(name).tap()
        page.wait_for_function("() => !busy")
    def calls():
        return page.evaluate("calls.map(c=>c.Action)")
    card = page.locator(".topic-card").first
    badge = card.locator(".badge")
    tap("Edit")
    reveal = page.locator("#topic-reveal")
    expect(reveal).not_to_be_visible()
    field("Replace").check()
    field("Topic").fill("temporary-value")
    expect(field("Topic")).to_have_attribute("type","password")
    reveal.tap()
    expect(field("Topic")).to_have_attribute("type","text")
    expect(field("Secret")).to_have_attribute("type","password")
    reveal.press("Enter")
    expect(field("Topic")).to_have_attribute("type","password")
    reveal.tap()
    page.evaluate("window.dispatchEvent(new Event('blur'))")
    expect(field("Topic")).to_have_attribute("type","password")
    reveal.tap()
    if not field("Secret").is_visible():
        page.locator("#notify-options summary").click()
    field("Secret").fill("temporary-value")
    field("URL").fill("https://another.example")
    expect(field("Topic")).to_have_attribute("type","password")
    assert page.evaluate("!document.querySelector('[name=Secret]').value"), "token followed changed server"
    expect(field("Topic")).to_have_value("")
    expect(page.locator("#destination-note")).to_be_visible()
    field("Topic").fill("temporary-value")
    field("Secret").fill("temporary-value")
    page.evaluate("document.querySelector('#service [name=URL]').value='https://third.example'")
    tap("Test connection")
    assert calls()==["open"]
    expect(field("Secret")).to_have_value("")
    expect(field("Topic")).to_be_focused()
    field("Replace").uncheck()
    expect(field("URL")).to_have_value("https://example.test")
    expect(field("Secret")).to_be_disabled()
    tap("Back")
    expect(badge).to_have_class(re.compile("neutral"))
    expect(badge).to_have_text("Disabled")
    poll("t.Disabled=false")
    expect(badge).to_have_text("Low-space alerts off")
    expect(badge).to_have_class(re.compile("warn"))
    tap("Edit")
    expect(page.locator("#saved-route")).to_contain_text("Low-space alerts off")
    expect(page.locator("#notify-summary")).to_contain_text("Data NVMe")
    poll("vol().WarningsOff=false")
    expect(page.locator("#saved-route")).to_contain_text("Enabled")
    expect(field("Name")).to_be_focused()
    tap("Back")
    poll("t.Events=['NewStorage']; t.Drives=null")
    tap("Edit")
    expect(page.locator("[name=Drives]:checked")).to_have_count(0)
    expect(page.locator("#notify-summary")).to_contain_text("New storage detected")
    tap("Back")
    poll("t.Drives=['data']; t.Events=['Warning']; t.Review=true")
    expect(badge).to_have_text("Review needed")
    expect(button("Send test")).to_have_count(0)
    tap("Edit")
    expect(field("Topic")).to_be_visible()
    expect(field("Replace")).to_be_disabled()
    tap("Back")
    poll("""t.Review=false;data.Topics=Array.from({length:8},(_,i)=>({...t,
        ID:i?'ntfy-'+i:t.ID,Name:'Alerts '+i+'X'.repeat(65)}))""")
    expect(button("Add topic")).to_have_count(0)
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    assert calls()==["open"]*4 and not errors, errors
    print("U73 private replacements, route status and topic boundaries passed")

    poll("data.Topics.length=1;t.Disabled=true;t.Name='Drive alerts';t.Drives=['data','missing'];calls.length=0")
    expect(button("Enable")).to_have_count(0)
    tap("Edit")
    summary = page.locator("#notify-filter > summary")
    summary.press("Space")
    tap("Test connection")
    expect(field("Drop")).to_be_focused()
    field("Drop").check()
    field("Events").first.uncheck()
    summary.press("Enter")
    tap("Test connection")
    expect(page.locator("#notify-filter")).to_have_attribute("open","")
    expect(page.locator(".service-editor .error")).to_contain_text("alert")
    assert calls()==["open"]
    field("Events").first.check()
    tap("Test connection")
    expect(button("Save connection")).to_have_count(0)
    page.evaluate("window.lose=true")
    tap("Send test notification")
    expect(button("Save connection")).to_have_count(0)
    expect(page.locator(".service-editor .error")).to_contain_text("unconfirmed")
    page.evaluate("window.lose=false")
    tap("Test connection")
    tap("Send test notification")
    expect(page.locator("#service-hint")).to_contain_text("disabled")
    poll()
    expect(button("Save connection")).to_be_enabled()
    tap("Change")
    expect(button("Save connection")).to_have_count(0)
    tap("Test connection")
    poll("t.Revision='c'.repeat(64)")
    expect(page.locator("#service-conflict")).to_be_visible()
    expect(button("Send test notification")).to_have_count(0)
    expect(button("Save connection")).to_have_count(0)
    expect(button("Remove topic")).to_have_count(0)
    assert calls()==["open","test","send","test","send","cancel","test"]
    tap("Back")
    tap("Edit")
    field("Drop").check()
    tap("Test connection")
    tap("Send test notification")
    page.evaluate("window.lostSave=true")
    tap("Save connection")
    expect(page.locator(".service-editor .error")).to_contain_text("unconfirmed")
    poll()
    assert calls().count("save")==1 and calls().count("send")==3
    assert page.evaluate("""calls.filter(c=>c.Action==='test').every(c=>c.Keep &&
        !('Secret' in c) && !('Topic' in c) && c.Fields.Drives.join()==='data')""")
    assert page.evaluate("""calls.filter(c=>['save','send'].includes(c.Action)).every(c=>c.Ticket==='receipt'
        && !('Secret' in c) && !('Topic' in c) && !('Fields' in c))""")
    expect(button("Save connection")).to_have_count(0)
    tap("Back")
    poll("calls.length=0")
    tap("Edit")
    field("Drop").check()
    poll("data.Volumes[1].ID='missing'")
    expect(page.locator("#service-conflict")).to_be_visible()
    tap("Back")
    poll("t.Drives=['data']")
    page.once("dialog", lambda dialog: dialog.accept())
    tap("Send test")
    expect(page.locator(".connections .error")).to_contain_text("unconfirmed")
    poll("data.Topics=[];data.WebLinks={sab:'a'.repeat(64)};data.Connections=[{Kind:'sab',Status:'Monitor only'}]")
    tap("Edit")
    field("Secret").fill("temporary-value")
    poll("delete data.WebLinks.sab;data.Connections=[]")
    expect(page.locator("#service-conflict")).to_be_visible()
    expect(field("Secret")).to_have_value("")
    assert calls()==["open","probe","open"]
    poll("data.Readonly=true")
    expect(page.locator("#service")).to_have_count(0)
    assert not errors, errors
    print("U74 explicit sends, stale tests and lost save replies passed")
    page.close()



def check_rule_editor(browser, offline):
    """U71–U72. Exercise the real editor with an isolated, fallible settings endpoint."""
    page = browser.new_page(viewport={"width":320,"height":740}, has_touch=True, locale="en-US")
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("request", lambda r: errors.append("Unexpected request") if r.url.startswith("http") else None)
    page.set_content(offline.read_text())
    expect(page.locator(".hero")).to_be_visible()
    page.evaluate("""() => {
        Object.assign(vol(), {WarningsOff:false, State:"Normal", RulesRevision:"a".repeat(64), Total:2e12});
        window.writes=[];
        request=async (path, body) => {
            if (path==="dashboard" && !body) return structuredClone(data);
            writes.push([path,JSON.parse(JSON.stringify(body))]);
            throw Error("No response");
        };
        render();
    }""")
    def poll(change=""):
        page.evaluate("async () => {"+change+"; await refresh()}")
    def field(name):
        return page.locator("#rules [name="+name+"]")
    def save():
        page.locator("#rules .primary").tap()
        page.wait_for_function("() => !busy")
    def invalid(name, value):
        control = field(name)
        original = control.input_value()
        control.fill(value)
        save()
        assert not page.evaluate("writes"), "invalid rules were submitted"
        expect(control).to_be_focused()
        expect(control).to_have_attribute("aria-invalid","true")
        expect(page.locator("#rule-problem")).to_be_visible()
        control.fill(original)
        expect(page.locator("#rule-problem")).not_to_be_visible()
    page.locator("[data-action=rules]").tap()
    invalid("Recovery", "101")
    for name,value in (("Critical","0"),("Critical","10"),("Warning","5"),("Warning","12"),
                       ("Recovery","10"),("Warning",""),("Recovery","12.5"),("Critical","-1")):
        invalid(name, value)
    timing = page.locator("#rule-timing > summary")
    expect(timing).to_contain_text("30 s")
    expect(timing).to_contain_text("5 min")
    expect(field("Interval")).not_to_be_visible()
    timing.press("Enter")
    field("Interval").fill("4")
    timing.tap()
    save()
    expect(field("Interval")).to_be_focused()
    expect(field("Interval")).to_be_in_viewport()
    expect(page.locator("#rule-problem")).to_contain_text("5")
    field("Interval").fill("5")
    for name,value in (("Dwell","0"),("Dwell",""),("Interval","86401"),("Dwell","86401")):
        invalid(name, value)
    field("Dwell").fill("86400")
    poll()
    expect(field("Dwell")).to_be_focused()
    timing.tap()
    expect(timing).to_contain_text("24 h")
    field("Unit").select_option("GB")
    expect(field("Warning")).to_have_value("10")
    invalid("Recovery", "2001")
    field("Recovery").fill("2000")
    page.locator("#space-warnings").uncheck()
    expect(field("Recovery")).to_be_visible()
    expect(timing).to_contain_text("5 s")
    assert not page.evaluate("writes")
    save()
    assert page.evaluate("writes")==[["settings/warnings",dict(ID="data",Revision="a"*64,Enabled=False,
        Rules=dict(Unit="GB",Critical=5,Warning=10,Recovery=2000,Interval=5,Dwell=86400))]]
    expect(page.locator("#rules .error")).to_contain_text("unconfirmed")
    poll()
    expect(field("Recovery")).to_have_value("2000")
    expect(page.locator("#space-warnings")).not_to_be_checked()
    assert len(page.evaluate("writes"))==1
    page.get_by_role("button", name="Cancel",exact=True).tap()
    print("U71 rule bounds, collapsed timing and unconfirmed save passed")

    poll("""writes.length=0; Object.assign(vol(),{WarningsOff:true,State:"Critical",
        Reason:"Critical space limit reached",Available:46e9})""")
    page.locator("[data-action=rules]").tap()
    quiet = page.locator("#quiet-info")
    expect(quiet).to_contain_text("5%")
    expect(quiet).to_contain_text("10%")
    expect(quiet).to_contain_text("Scans")
    page.locator("#show-limits").tap()
    expect(field("Unit")).to_be_focused()
    expect(page.locator("#space-warnings")).not_to_be_checked()
    preview = page.locator("#limit-preview")
    field("Critical").fill("3")
    expect(preview).to_contain_text("60 GB")
    poll("vol().Total=1e12")
    expect(preview).to_contain_text("30 GB")
    poll("vol().State='Stale'")
    expect(preview).to_be_empty()
    expect(page.locator("#rules .primary")).to_be_disabled()
    expect(page.locator("#rule-status")).to_contain_text("reading")
    poll("vol().State='Normal';data.Degraded=true")
    expect(page.locator("#rules .primary")).to_be_disabled()
    poll("data.Degraded=false")
    expect(page.locator("#rules .primary")).to_be_enabled()
    expect(field("Critical")).to_have_value("3")
    poll("vol().RulesRevision='b'.repeat(64)")
    expect(page.locator("#rules-conflict")).to_be_visible()
    expect(preview).to_be_empty()
    expect(field("Critical")).to_have_value("3")
    page.get_by_role("button", name="Reload rules").tap()
    expect(field("Critical")).not_to_be_visible()
    page.locator("#show-limits").tap()
    expect(field("Critical")).to_have_value("5")
    expect(page.locator("#space-warnings")).not_to_be_checked()
    # A verified resize may invalidate GB limits. Only this specific
    # unavailable state allows a correction, with the original revision.
    poll("""Object.assign(vol(), {State:'Unavailable', Reason:'Mount changed', Total:11e9,
        RulesRevision:'c'.repeat(64)}); vol().Rules.Unit='GB'""")
    page.get_by_role("button", name="Reload rules").tap()
    page.locator("#show-limits").tap()
    expect(page.locator("#rules .primary")).to_be_disabled()
    poll("vol().Reason='Limits exceed capacity'")
    expect(page.locator("#rule-status")).to_contain_text("capacity")
    save()
    expect(field("Recovery")).to_be_focused()
    assert not page.evaluate("writes")
    field("Unit").select_option("%")
    field("Recovery").fill("100")
    expect(field("Recovery")).to_have_accessible_description("≈ 11 GB")
    timing.press("Enter")
    field("Interval").fill("86400")
    field("Dwell").fill("1")
    timing.press("Space")
    page.evaluate("""() => {
        request = async (path, body) => {
            if (path === "dashboard" && !body) return structuredClone(data);
            writes.push([path,body]);
            Object.assign(vol(), {Rules:body.Rules,RulesRevision:'d'.repeat(64),State:'Normal',Reason:''});
            return true;
        };
    }""")
    save()
    expect(page.locator(".hero")).to_be_visible()
    assert page.evaluate("writes")==[["settings/warnings",dict(ID="data",Revision="c"*64,Enabled=False,
        Rules=dict(Unit="%",Critical=5,Warning=10,Recovery=100,Interval=86400,Dwell=1))]]
    poll("""data.Volumes=[vol(), {...vol(), ID:'peer', Name:'Spare', Total:6e9,
        WarningsOff:false, RulesRevision:'e'.repeat(64)}]; writes.length=0""")
    page.locator("[data-action=rules]").tap()
    page.locator("#show-limits").tap()
    page.locator("#rule-batch summary").tap()
    page.locator("#rule-all").tap()
    expect(page.locator("#batch-count")).to_contain_text("2 drives")
    field("Unit").select_option("GB")
    expect(page.locator("#rules .primary")).to_be_disabled()
    expect(page.locator("#batch-note")).to_contain_text("capacity")
    field("Unit").select_option("%")
    page.locator("#rule-clear").tap()
    expect(page.locator("#batch-options")).not_to_be_visible()
    page.locator("#rule-all").tap()
    page.locator("#batch-timing").check()
    save()
    assert len(page.evaluate("writes"))==1
    batch=page.evaluate("writes[0][1]")
    assert batch["Also"] == [dict(ID="peer",Revision="e"*64)] and batch["CopyTiming"] and not batch["CopyWarnings"]
    page.locator("[data-action=rules]").tap()
    page.locator("#rule-batch summary").tap()
    page.locator("#rule-all").tap()
    poll("data.Volumes.pop()")
    expect(page.locator("#rules .primary")).to_be_disabled()
    expect(page.locator("#rules-conflict")).to_be_visible()
    poll("data.Readonly=true")
    expect(page.locator("#rules")).to_have_count(0)
    assert len(page.evaluate("writes"))==1 and not errors, errors
    print("U72 quiet safeguards, capacity refresh and stale drafts passed")
    page.close()


def check_drive_dialog(browser, offline):
    """U69–U70. Synthetic rows, local request log and real rendering and focus."""
    page = browser.new_page(viewport={"width":320,"height":680}, has_touch=True, reduced_motion="reduce")
    issues = []
    page.on("pageerror", lambda e: issues.append(str(e)))
    page.on("request", lambda r: issues.append("Unexpected request") if r.url.startswith("http") else None)
    page.set_content(offline.read_text())
    expect(page.locator(".hero")).to_be_visible()
    page.evaluate("""() => {
        window.calls = [];
        request = async (path, body) => {
            if (path === "dashboard" && !body) return structuredClone(data);
            calls.push([path,JSON.parse(JSON.stringify(body))]);
            if (path === "discovery/refresh") throw Object.assign(Error("Please wait before refreshing."),{status:429});
            throw Error("No response");
        };
        window.choices = Array.from({length:24}, (_,i) => ({
            ID:"slot"+i, Name:"Shelf "+i, Relative:"Shelf "+i, Mode:"available",
            Available:i !== 0, CanInspect:i > 0, Filesystem:"ext4"
        }));
        Object.assign(vol(), {Managed:true, State:"Normal"});
        data.Discovery={Host:true, Items:[], Checked:data.AsOf, Insights:true};
        data.Management={Revision:"a".repeat(64), Rows:choices};
        render();
    }""")
    manage = page.locator("[data-action=manage]")
    picks = page.locator("[name=pick]")
    apply = page.locator("#drive-monitor")
    close = page.locator("#drive-done")
    consent = page.locator("#allow-folders")
    review = page.locator("#drive-review")
    status = page.locator("#drive-status")
    def poll(change=""):
        page.evaluate("async () => {"+change+"; await refresh(true)}")
    def settle():
        page.wait_for_function("() => !busy")
    manage.tap()
    page.locator("#drive-all").check()
    expect(picks.first).not_to_be_checked(timeout=1500)
    expect(apply).to_have_text("Monitor selected (23)")
    expect(apply).to_be_in_viewport()
    expect(close).to_have_text("Close")
    expect(page.locator("#drive-hint")).to_contain_text("Close discards")
    consent.check()
    picks.last.uncheck()
    expect(consent).not_to_be_checked()
    expect(picks.last).to_be_in_viewport()
    expect(apply).to_be_in_viewport()
    consent.check()
    poll()
    expect(consent).to_be_checked()
    close.tap()
    expect(manage).to_be_focused()
    expect(consent).not_to_be_checked()
    assert not page.evaluate("calls")
    manage.tap()
    expect(page.locator("[name=pick]:checked")).to_have_count(0)
    picks.nth(1).check()
    consent.check()
    poll("data.Management.Revision='b'.repeat(64)")
    expect(review).to_be_visible()
    expect(consent).not_to_be_checked()
    expect(apply).not_to_be_visible()
    poll("data.Management.Revision='a'.repeat(64)")
    expect(review).to_be_visible()
    review.press("Enter")
    expect(page.locator("[name=pick]:checked")).to_have_count(0)
    picks.last.check()
    apply.tap()
    settle()
    expect(page.locator("#drive-feedback")).to_contain_text("unconfirmed")
    poll()
    assert page.evaluate("calls") == [["settings/drives",dict(Action="monitor",IDs=["slot23"],Revision="a"*64)]]
    page.keyboard.press("Escape")
    assert not issues, issues
    print("U69 explicit monitoring, eligible selections and stale consent passed")

    poll("""calls.length=0; data.Management.Rows=[
        {ID:vol().ID, Name:"Storage", Relative:"Library", Mode:"watch", Available:true,
            CanInspect:true, Insights:true, Granted:true, Filesystem:"ext4"}]""")
    manage.tap()
    watch = page.locator(".drive-edit")
    watch.locator(":scope > summary").press("Enter")
    stop = watch.locator("[data-edit=stop]")
    expect(stop).not_to_be_visible()
    name = watch.locator("input[name=label]")
    name.fill("Private name")
    poll()
    expect(name).to_be_focused()
    expect(name).to_have_value("Private name")
    watch.locator(".drive-stop > summary").tap()
    expect(stop).to_be_visible()
    expect(watch.locator(".drive-stop")).to_contain_text("history")
    expect(watch.locator(".drive-stop")).to_contain_text("report")
    assert not page.evaluate("calls")
    page.keyboard.press("Escape")
    poll("data.Management.Rows[0].Mode='review'; data.Management.Revision='b'.repeat(64)")
    page.locator("[data-action=review-drive]").tap()
    expect(page.locator("#drive-review-list .drive-edit > summary")).to_be_focused()
    expect(stop).not_to_be_visible()
    expect(watch.locator("[data-edit=new]")).not_to_be_visible()
    expect(watch.locator("[data-edit=resume]")).to_be_visible()
    watch.locator(".drive-replace > summary").press("Enter")
    expect(watch.locator("[data-edit=new]")).to_be_visible()
    expect(watch.locator(".drive-replace")).to_contain_text("archived")
    watch.locator(".drive-stop > summary").tap()
    expect(watch.locator("[data-edit=new]")).not_to_be_visible()
    expect(stop).to_be_visible()
    # Even an outage without a new inventory revision invalidates a decision.
    poll("Object.assign(data.Discovery,{Offline:true,Unavailable:true})")
    retry = page.locator("#drive-retry")
    expect(status).to_contain_text("reader offline")
    expect(retry).to_have_text("Retry reader")
    assert page.locator("#drive-choices").evaluate("e => e.inert")
    assert not page.evaluate("calls")
    retry.tap()
    settle()
    expect(page.locator("#drive-feedback")).to_contain_text("Please wait")
    poll("data.Discovery.Offline=false; data.Discovery.Checking=true")
    expect(retry).to_be_disabled()
    poll("Object.assign(data.Discovery,{Checking:false,Unavailable:false})")
    expect(review).to_be_visible()
    expect(page.locator("#drive-feedback")).to_be_empty()
    poll("data.Management.Revision='c'.repeat(64)")
    review.tap()
    expect(watch.locator("[data-edit=new]")).not_to_be_visible()
    expect(watch.locator(":scope > summary")).to_be_focused()
    expect(watch.locator("[data-edit=resume]")).to_be_visible()
    assert page.evaluate("calls") == [["discovery/refresh",{}]]
    watch.locator(".drive-replace > summary").tap()
    watch.locator("[data-edit=new]").tap()
    settle()
    expect(page.locator("#drive-feedback")).to_contain_text("unconfirmed")
    poll()
    assert page.evaluate("calls") == [["discovery/refresh",{}],
                                      ["settings/drives",dict(Action="new",IDs=[page.evaluate("vol().ID")],Revision="c"*64)]]
    poll("data.Readonly=true")
    expect(page.locator("#drive-dialog")).not_to_be_visible()
    expect(page.locator("#drive-choices")).to_be_empty()
    assert not issues, issues
    print("U70 separated stop, original drive and reader recovery passed")
    page.close()


def check_share_editor(browser, offline):
    """U67–U68. Explicit verification only, edited paths never leave the browser."""
    page = browser.new_page(viewport={"width":320,"height":780}, has_touch=True, reduced_motion="reduce")
    issues = []
    page.on("pageerror", lambda e: issues.append(str(e)))
    page.on("request", lambda r: issues.append("Unexpected request") if r.url.startswith("http") else None)
    page.set_content(offline.read_text())
    expect(page.locator(".hero")).to_be_visible()
    page.evaluate("""() => {
        window.calls = [];
        window.inventory = {Paths:["/Archive/Photos","/Library One"],Standard:true};
        const read = request;
        request = (path, body) => {
            if (path === "dashboard" && !body) return read(path,body);
            calls.push([path, body]);
            if (window.delay) return new Promise(ok => window.releaseReview=ok);
            return window.fail ? Promise.reject(Error("private failure")) : Promise.resolve(structuredClone(inventory));
        };
        Object.assign(vol(), {Managed:true, State:"Normal"});
        data.Discovery={Host:true, Items:[], Checked:data.AsOf};
        data.Management={Revision:"a".repeat(64), Rows:[{ID:vol().ID, Mode:"watch", Selected:2,
            System:true, CanInspect:true, Insights:true}]};
        render();
    }""")
    open_share = page.locator("[data-action=more-shares]")
    review = page.locator("#share-review")
    rows = page.locator("#share-rows textarea")
    output = page.locator("#share-output")
    submit = page.locator("#share-preview")
    confirm = page.locator("#share-standard")
    open_share.tap()
    expect(review).to_be_visible(timeout=2000)
    assert not page.evaluate("calls")
    review.tap()
    expect(rows).to_have_count(2)
    expect(rows.first).to_have_value("/Archive/Photos")
    for blocked in ("/Config", "/Configs", "/Archive/CONFIGS"):
        rows.first.fill(blocked)
        expect(rows.first).to_have_attribute("aria-invalid","true")
        expect(page.locator("#share-rows small").first).to_contain_text("passwords")
        expect(submit).to_be_disabled()
    rows.first.fill("/Archive/Films")
    expect(rows.first).not_to_have_attribute("aria-invalid","true")
    page.locator("#share-rows button").nth(1).tap()
    page.locator("#share-add").tap()
    rows.last.fill("/New Folder")
    page.evaluate("refresh(true)")
    expect(rows.first).to_have_value("/Archive/Films")
    submit.tap()
    expect(page.locator("#share-changes")).to_contain_text("/Library One")
    expect(output).to_have_value(re.compile("New Folder"))
    assert "services:" not in output.input_value()
    # file: and non-standard origins must not offer a whole stack.
    expect(confirm).not_to_be_visible()
    page.locator("#share-back").press("Enter")
    page.locator("#share-rows button").nth(1).tap()
    rows.first.fill("/Library One/Books")
    expect(submit).to_be_disabled()
    for path in ("/", "/media", "/Books\n/Next", "/pool/.ssh", "/Archive/$DATA", "/New Folder", "/dev-disk-by-id-x"):
        rows.first.fill(path)
        expect(submit).to_be_disabled()
        expect(output).to_have_value("")
    rows.first.fill("/Archive/Photos")
    page.keyboard.press("Escape")
    expect(rows).to_have_count(0)
    expect(output).to_have_value("")
    expect(open_share).to_be_focused()
    assert page.evaluate("calls") == [["settings/drives",dict(Action="share-list",IDs=["data"],Revision="a"*64)]]*2
    assert not issues, issues
    page.evaluate("""() => {
        data.Volumes.push({...vol(), ID:"second", Name:"Second"});
        data.Management.Rows.push({ID:"second", Mode:"watch", CanInspect:true, Insights:true});
        selected="second"; render();
    }""")
    open_share.tap()
    expect(page.locator("#share-intro")).to_contain_text("server")
    review.tap()
    expect(rows).to_have_count(2)
    assert page.evaluate("calls.at(-1)[1].IDs") == ["data"]
    page.evaluate("data.Management.Rows[0].Insights=false; render()")
    expect(rows).to_have_count(0)
    assert page.evaluate("selected") == "second"
    page.locator("[data-action=manage]").first.click()
    page.locator("#drive-shares").click()
    expect(review).not_to_be_visible()
    page.keyboard.press("Escape")
    expect(page.locator("#drive-shares")).to_be_focused()
    page.keyboard.press("Escape")
    page.evaluate("data.Management.Rows.shift(); data.Volumes = [vol()]; render()")
    open_share.tap()
    expect(review).not_to_be_visible()
    expect(page.locator("#share-hint")).to_contain_text("system drive")
    page.locator("#share-paths").fill("/Archive")
    expect(page.locator("#share-result")).to_be_visible()
    page.evaluate("data.Discovery.Offline=true; render()")
    expect(page.locator("#share-paths")).to_have_value("")
    assert not issues, issues
    print("U67 verified shares, local edits and removals passed")
    page.close()


    # A fully intercepted standard-port page. Never connect to a real stack.
    page = browser.new_page(viewport={"width":390,"height":812},has_touch=True)
    page.on("pageerror", lambda e: issues.append(str(e)))
    origin = "http://127.0.0.1:18787/"
    def serve(route):
        if route.request.url == origin:
            return route.fulfill(content_type="text/html", body=offline.read_text())
        issues.append("unexpected network request")
        route.abort()
    page.route("**/*", serve)
    page.goto(origin)
    expect(page.locator(".hero")).to_be_visible()
    page.evaluate("""() => {
        Object.assign(vol(), {Managed:true, State:"Normal"});
        data.Discovery={Host:true, Items:[], Checked:data.AsOf};
        data.Management={Revision:"a".repeat(64), Rows:[{ID:vol().ID, Mode:"watch", Selected:0,
            System:true, CanInspect:true, Insights:true}]};
        window.calls = [];
        window.inventory = {Paths:["/Library One","/Old"],Standard:true};
        const read = request;
        request = (path, body) => {
            if (path === "dashboard" && !body) return read(path,body);
            calls.push([path,body]);
            if (window.delay) return new Promise(ok => window.releaseReview=ok);
            return window.fail ? Promise.reject(Error("private failure")) : Promise.resolve(structuredClone(inventory));
        };
        window.copied=[];
        Object.defineProperty(navigator,'clipboard',{value:{writeText:async text => {
            if (window.deny) throw Error("Clipboard unavailable");
            copied.push(text);
        }}});
        render();
    }""")
    open_share = page.locator("[data-action=more-shares]")
    review = page.locator("#share-review")
    rows = page.locator("#share-rows textarea")
    output = page.locator("#share-output")
    submit = page.locator("#share-preview")
    confirm = page.locator("#share-standard")
    copy = page.locator("#share-copy-plan")
    dialog = page.locator("#share-dialog")
    def manage():
        open_share.tap()
        review.tap()
        expect(page.locator("#share-editor")).to_be_visible()
    def back():
        page.locator("#share-back").tap()
        expect(confirm).not_to_be_checked()
        expect(output).to_have_value("")
    def close():
        page.keyboard.press("Escape")
        expect(dialog).not_to_be_visible()
        expect(rows).to_have_count(0)
        expect(output).to_have_value("")
    version = (ROOT/"VERSION").read_text().strip()
    template = (ROOT/"compose.quickstart.yaml").read_text().split("\n",1)[1]
    def stack(paths, tag=version):
        base = template.replace("image: diskbeacon:local","image: nicxx2/diskbeacon:"+tag).replace("pull_policy: never","pull_policy: missing")
        binds = "".join(f'      - type: bind\n        source: "{s}"\n        target: "/sources{s}"\n'
                        '        read_only: true\n        bind:\n          create_host_path: false\n' for s in paths)
        return base.replace("  diskbeacon:\n",binds+"  diskbeacon:\n")
    for tag in (version, "1.2.3-rc.1"):
        for paths in ([],["/Archive/Photos","/Library One"],["/Shelf"+str(i) for i in range(8)],["/"+"s"*179]):
            assert page.evaluate("([v,p])=>standardStack(v,p)",[tag,paths]) == stack(paths,tag)
    manage()
    rows.last.fill("/Edited")
    submit.tap()
    expect(confirm).not_to_be_checked()
    assert "services:" not in output.input_value() and "/Edited" in output.input_value()
    confirm.check()
    expected = stack(["/Library One","/Edited"])
    assert output.input_value()==expected
    assert not page.evaluate("copied")
    copy.tap()
    expect(page.locator("#share-copy-status")).to_have_text("Copied.")
    assert page.evaluate("copied")==[expected]
    page.evaluate("window.deny=true")
    copy.tap()
    expect(page.locator("#share-copy-status")).to_have_text("Use Copy on the selected text.")
    expect(output).to_be_focused()
    assert output.evaluate("e=>e.selectionStart===0 && e.selectionEnd===e.value.length")
    with page.expect_download() as downloaded:
        page.locator("#share-download").tap()
    assert downloaded.value.suggested_filename == "compose.yaml"
    assert downloaded.value.path().read_bytes() == expected.encode()
    page.evaluate("window.deny=false")
    back()
    expect(page.locator("#share-download")).not_to_be_visible()
    for button in page.locator("#share-rows button").all():
        button.tap()
    submit.tap()
    expect(copy).not_to_be_visible()
    expect(page.locator("#share-instruction")).to_contain_text("Remove")
    confirm.check()
    assert output.input_value()==stack([])
    close()
    # Draft discarded, failed update, updated inventory, rollback and old reader.
    for paths in (["/Library One","/Old"],["/Edited"],[],["/Library One","/Old"]):
        page.evaluate("paths => {inventory.Paths=paths}",paths)
        manage()
        assert rows.evaluate_all("els=>els.map(e=>e.value)")==paths
        close()
    page.evaluate("inventory.Standard=false")
    manage()
    rows.first.fill("/Example")
    submit.tap()
    expect(confirm).not_to_be_visible()
    assert "services:" not in output.input_value()
    close()
    page.evaluate("inventory.Standard=true")
    manage()
    submit.tap()
    confirm.check()
    page.evaluate("data.Version='1.2.3-rc.2'; render()")
    expect(dialog).not_to_be_visible(timeout=2000)
    expect(output).to_have_value("")
    page.evaluate("version=>{data.Version=version; render()}", version)
    page.evaluate("inventory.Paths=Array.from({length:8},(_,i)=>'/Shelf'+i)")
    manage()
    expect(page.locator("#share-add")).to_be_disabled()
    page.locator("#share-rows button").first.tap()
    page.locator("#share-add").tap()
    rows.last.fill("/Edited")
    page.locator("#share-rows button").first.tap()
    expect(submit).to_be_disabled()
    expect(page.locator("#share-invalid")).to_contain_text("eight")
    close()
    page.evaluate("inventory.Paths=['/Library One','/Old']")
    manage()
    submit.tap()
    confirm.check()
    page.evaluate("inventory.Paths=['/Changed']")
    copy.tap()
    expect(dialog).not_to_be_visible()
    expect(output).to_have_value("")
    assert page.evaluate("copied")==[expected]
    for response in (["/etc"],["/New","/New"],["/A","/A/B"],["/A\n/B"],None):
        page.evaluate("paths => inventory.Paths=paths",response)
        open_share.tap()
        review.tap()
        expect(page.locator("#share-message")).to_contain_text("Couldn’t verify")
        expect(rows).to_have_count(0)
        close()
    page.evaluate("inventory.Paths=['/Edited']; window.fail=true")
    open_share.tap()
    review.tap()
    expect(page.locator("#share-message")).to_contain_text("Couldn’t verify")
    expect(dialog).not_to_contain_text("private failure")
    close()
    page.evaluate("window.fail=false; window.delay=true")
    open_share.tap()
    review.tap()
    page.wait_for_function("() => !!window.releaseReview")
    close()
    page.evaluate("releaseReview(inventory); window.delay=false")
    page.wait_for_function("()=>!busy")
    expect(rows).to_have_count(0)
    manage()
    page.evaluate("data.Management.Rows[0].Insights=false; render()")
    expect(dialog).not_to_be_visible()
    expect(rows).to_have_count(0)
    assert all(call == ["settings/drives",dict(Action="share-list",IDs=["data"],Revision="a"*64)]
               for call in page.evaluate("calls"))
    assert not page.evaluate("JSON.stringify([localStorage,sessionStorage]).includes('Edited')")
    assert not issues, issues
    print("U68 standard stack, custom fallback and stale share drafts passed")
    page.close()


def check_reports(browser, offline):
    """U65–U66. Reports, current permissions and the next scan can all differ."""
    page = browser.new_page(viewport={"width":320,"height":780}, has_touch=True, reduced_motion="reduce")
    issues = []
    page.on("pageerror", lambda e: issues.append(str(e)))
    page.on("request", lambda r: issues.append("Unexpected request") if r.url.startswith("http") else None)
    page.set_content(offline.read_text())
    expect(page.locator(".hero")).to_be_visible()
    page.evaluate("""() => {
        window.changes = [];
        const read = request;
        request = (path, body) => {
            if (path === "dashboard" && !body) return read(path, body);
            changes.push([path, body]);
            return Promise.resolve(true);
        };
        vol().Managed = true;
        data.Management = {Revision:"d".repeat(64), Rows:[{ID:"data", Mode:"watch", Selected:2,
            System:true, CanInspect:true, Insights:true}]};
        const s = data.Scans.data;
        Object.assign(s, {Scope:"All shared system folders", Clipped:true,
            Folders:[{Name:"Archive/", Bytes:200e9, Previous:190e9}],
            Branches:[{Name:"Archive/Films/", Bytes:3e9}, {Name:"Archive/Films/HD/", Bytes:2e9}],
            Files:[{Name:"Archive/Films/HD/clip",Bytes:2e9},{Name:"Archive/item", Bytes:1e9}]});
        render();
    }""")
    summary = page.locator("#scan-summary")
    saved = page.locator("[data-action=scan-saved]")
    expect(saved).to_be_visible()
    assert saved.evaluate("e => e.getBoundingClientRect().bottom <= document.querySelector('#scan-summary').getBoundingClientRect().top"), "Scan controls below report"
    expect(page.locator("#scan-scope")).to_contain_text("2 saved folders")
    expect(summary).to_contain_text("shared folders only")
    expect(summary).to_contain_text("Detail limit reached")
    expect(summary).to_contain_text("200 GB")
    root = page.locator(".branch > summary").first
    root.tap()
    # Only direct children count, and only from this snapshot. No live drive subtraction.
    remainder = page.locator(".branch > .inside > .unlisted")
    expect(remainder).to_have_count(2)
    root_rest = page.locator(".folder-list > .branch > .inside > .unlisted")
    expect(root_rest).to_contain_text("196 GB")
    page.locator(".branch .branch summary").first.press("Enter")
    expect(page.locator(".branch .branch > .inside > .unlisted")).to_contain_text("1 GB")
    page.evaluate("vol().Used=1; refresh(true)")
    expect(root_rest).to_contain_text("196 GB")
    expect(page.locator(".branch[open]")).to_have_count(2)
    page.evaluate("data.Scans.data.Folders[0].Bytes=2e9; render()")
    expect(remainder).to_have_count(1)
    page.evaluate("data.Scans.data.Folders[0].Bytes=Number.MAX_SAFE_INTEGER+1; render()")
    expect(remainder).to_have_count(1)
    page.evaluate("""() => {
        Object.assign(data.Scans.data,{Folders:[{Name:"Archive/",Bytes:200e9,Previous:1}],
            Scope:"Selected folders",Partial:true,Skipped:3,Message:"<img src=x>"});
        data.Scans.data.Files[0].Previous=1;
        data.Scans.data.Branches.push({Name:"Archive/Skipped/",Bytes:0});
        render();
    }""")
    expect(summary).to_contain_text("Scan incomplete")
    expect(summary).to_contain_text("3 skipped")
    expect(summary).to_contain_text("<img src=x>")
    expect(summary.locator("img")).to_have_count(0)
    expect(page.locator(".folder-list")).not_to_contain_text("Skipped/")
    expect(page.locator("[data-action=growth], .unlisted, #largest-files li small")).to_have_count(0)
    page.evaluate("""Object.assign(data.Scans.data,{Partial:true,Skipped:0,Folders:[],Branches:[],Files:[],
        Message:"Entry or time limit reached"}); render()""")
    expect(summary).to_contain_text("Entry or time limit reached")
    expect(summary).not_to_contain_text("0 skipped")
    expect(page.locator("#panel")).not_to_contain_text("No allocated files")
    page.evaluate("""Object.assign(data.Scans.data,{Partial:false,Clipped:false,Message:"",
        Compared:null,Folders:[{Name:'Empty/', Bytes:0}]}); render()""")
    expect(page.locator("#panel")).to_contain_text("No allocated files found")
    expect(page.locator("#panel")).not_to_contain_text("Scan incomplete")
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    assert not issues and not page.evaluate("changes"), issues
    print("U65 scan scope, partial totals and omitted detail passed")

    page.evaluate("""() => {
        Object.assign(data.Scans.data,{Folders:[{Name:"Previous/",Bytes:8e9}],Files:[{Name:"Previous/a",Bytes:8e9}]});
        data.Scanning="data"; data.ScanEntries=0; render();
    }""")
    cancel = page.locator("[data-action=cancel]")
    expect(cancel).to_be_visible()
    expect(page.locator(".folder-list")).to_contain_text("Previous/")
    expect(summary).to_contain_text("Selected folders")
    expect(page.locator("#panel")).to_contain_text("Last report")
    expect(page.locator("[data-action=scan], [data-action=pick-folders], #scan-everything")).to_have_count(0)
    cancel.focus()
    page.evaluate("data.ScanEntries=2048; refresh(true)")
    expect(cancel).to_be_focused()
    expect(page.locator("#scan-status")).to_contain_text("2,048 entries checked")
    expect(page.locator("#scan-status")).not_to_contain_text("%")
    page.locator("#largest-files summary").press("Enter")
    page.evaluate("data.Scans.data.At=data.AsOf; data.Scanning=''; refresh(true)")
    expect(page.locator("#largest-files[open]")).to_have_count(0)
    expect(saved).to_have_count(0)
    expect(page.locator("#panel")).to_contain_text("Wait five seconds")
    page.evaluate("data.AsOf=new Date(Date.parse(data.AsOf)+5000).toISOString(); render()")
    expect(saved).to_be_visible()
    page.locator("#scan-everything summary").tap()
    page.evaluate("data.Management.Revision='e'.repeat(64); data.Management.Rows[0].Selected=1; refresh(true)")
    expect(page.locator("#scan-everything[open]")).to_have_count(0)
    saved.focus()
    page.evaluate("data.Scanning='media'; render()")
    expect(page.locator("#scan-status")).to_be_focused()
    page.evaluate("refresh(true)")
    expect(page.locator("#scan-status")).to_be_focused()
    expect(page.locator("#panel")).to_contain_text("other scan")
    expect(cancel).to_have_count(0)
    expect(saved).to_have_count(0)
    page.evaluate("data.Scanning='data'; data.Management.Rows[0].Insights=false; render()")
    expect(page.locator(".folder-list, #largest-files, [data-action=allow-scans]")).to_have_count(0)
    expect(cancel).to_be_visible()
    assert not issues and not page.evaluate("changes"), issues
    cancel.press("Enter")
    page.wait_for_function("() => !busy")
    assert page.evaluate("changes") == [["settings/drives",dict(Action="cancel",IDs=["data"],Revision="e"*64)]]
    page.evaluate("data.Readonly=true; render()")
    expect(page.locator("[data-action=cancel], #scan-summary")).to_have_count(0)
    assert not issues, issues
    page.close()
    print("U66 prior report, changing scope and safe cancellation passed")


def main():
    # The discovery boundary deliberately rejects all of /dev, including
    # runners that use /dev/shm as their default temporary directory.
    work = Path(tempfile.gettempdir()).resolve()
    with tempfile.TemporaryDirectory(dir=work if work.is_relative_to("/tmp") else "/tmp") as tmp:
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
            for args in (["-pair-code"], ["-pair-code-wait"], ["-pair-code-wait","-pair-code"], ["-pair-code", "-version"], ["-setup-volume", "/data/state"],
                         ["-setup-volume", "/pairing/private", "-host-discovery", "-data", str(tmp/"state")],
                         ["-setup-volume", "/pairing/private", "-host-discovery", "-data", "/data/state", "-setup-sha256", "a"*64]):
                result = subprocess.run([exe,*args], capture_output=True, timeout=4)
                assert result.returncode and not result.stdout
            with sync_playwright() as p:
                browser=p.chromium.launch(executable_path=shutil.which("chromium") or shutil.which("google-chrome"))
                check_portainer(browser,exe,tmp)
                context=browser.new_context()
                check_private_file(browser, url)
                check_quick_start(browser, url)
                check_setup_recovery(browser, url)
                check_page(context.new_page(),url,key,[])
                context.close()
                failed=subprocess.run(show_code,capture_output=True,text=True)
                assert failed.returncode and not failed.stdout and key not in failed.stderr
                # Exercise the generated self-contained review page without a server.
                offline = tmp/"offline.html"
                subprocess.run([sys.executable,"-B",ROOT/"scripts/offline.py",offline],check=True)
                assert offline.read_bytes() == (ROOT/"docs/preview.html").read_bytes(), "Regenerate the offline preview"
                check_refinements(browser, offline)
                check_menus(browser, offline)
                check_overview(browser, offline)
                check_reports(browser, offline)
                check_share_editor(browser, offline)
                check_drive_dialog(browser, offline)
                check_rule_editor(browser, offline)
                check_connections_review(browser, offline)
                check_download_protection(browser, offline)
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
                    if name=="Dry run":
                        demo.locator("#guard-mode-qb summary").click()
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
                for kind in ("qb","sab"):
                    if kind=="sab":
                        for name in ("Add connection","SABnzbd","Test connection","Save connection"):
                            demo.get_by_role("button",name=name,exact=True).tap(timeout=3000)
                    demo.locator("[data-action=edit-"+kind+"]").tap()
                    expect(demo.get_by_role("radio",name="Keep",exact=True)).to_be_checked()
                    expect(demo.locator("[name=Secret]")).to_be_disabled()
                    for name in ("Test connection","Save connection"):
                        demo.get_by_role("button",name=name,exact=True).tap(timeout=3000)
                    expect(demo.locator("[data-action=edit-"+kind+"]")).to_have_count(1)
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

