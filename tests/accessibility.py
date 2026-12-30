"""U07–U14 and U16. Embedded files and deterministic synthetic API responses."""
import argparse
import hashlib
import re
from pathlib import Path
import shutil
from urllib.parse import urlsplit

from playwright.sync_api import sync_playwright, expect
from browser import ROOT, fixture

WEB = ROOT / "internal/beacon/web"
AXE_SHA256 = "880970c081707360e64f34cea25ff91892f5bc95675b0776925b9709dd8a68bb"
BASE = "http://127.0.0.1:18787/"
ASSETS = {"": "index.html", "app.js": "app.js", "style.css": "style.css", "icon.svg": "icon.svg"}


def sample():
    return fixture(dict(Version="test", Volumes=[
        dict(ID=k, Rules=dict(Unit="%", Interval=30, Dwell=300, Critical=5, Warning=10, Recovery=12))
        for k in ("data", "media", "backup")], Connections=[], Scanning="", Degraded=False, Readonly=False))


def clients(d):
    d["Connections"] = [dict(Kind=k, Volume="data", Status="Monitor only", BufferGB=8) for k in ("qb", "sab")]
    d["Connections"][1]["PrivateRecovery"] = True
    d["Protection"] = dict(Checked=d["Scans"]["data"]["At"], Modes={"qb":"automatic", "sab":"pause"},
                           History=[], Message="Waiting for storage", Rows=[
        dict(Token=token*64, Name=name, Kind=k, Reason="Confirmed hold", Status="Paused",
             Need=800, Available=2000, Decision="Held", CanResume=True, CanExclude=True)
        for k, token, name in (("qb", "a", "Sample files"), ("sab", "b", "Second archive"))])


def contrast(first, second):
    def luminance(rgb):
        def linear(n):
            x = n / 255
            return x / 12.92 if x <= .04045 else ((x + .055) / 1.055) ** 2.4
        return sum(weight * linear(n) for weight, n in zip((.2126, .7152, .0722), rgb))
    a, b = luminance(first), luminance(second)
    return (max(a, b) + .05) / (min(a, b) + .05)


def exercise(browser, theme, width, axe):
    page = browser.new_page(viewport={"width":width, "height":880}, color_scheme=theme, reduced_motion="reduce")
    page.set_default_timeout(4000)
    # Trigger the actual poll callback explicitly to avoid timing-dependent focus assertions.
    page.add_init_script("""const repeat = window.setInterval.bind(window);
        window.setInterval = (f,ms,...a) => ms===5000 ? (window.poll=f, 1) : repeat(f,ms,...a);""")
    issues, states, manual = [], [], set()
    page.on("pageerror", lambda _: issues.append("JavaScript exception"))
    d = sample()
    auth = "setup"
    logout_failed = False
    cleanups = []
    finishes = []
    web_editor = False

    def serve(route):
        req = route.request
        if not req.url.startswith(BASE):
            issues.append("external request")
            return route.abort()
        path = urlsplit(req.url).path[1:]
        if path in ASSETS:
            return route.fulfill(path=WEB / ASSETS[path])
        if path == "api/dashboard":
            if auth == "unavailable":
                return route.abort()
            if auth:
                return route.fulfill(status=401, json={"setup":auth != "login", "error":"Sign in to continue.",
                                    "pairing":auth if auth in ("ready", "expired") else ""})
            return route.fulfill(json=d)
        if path == "api/setup" and req.method == "POST" and auth == "ready":
            return route.abort()
        if path == "api/settings/server":
            if req.method == "POST" and req.post_data_json["Action"] == "finish":
                finishes.append(req.post_data_json)
                if d.pop("Welcome", None) != req.post_data_json["Revision"]:
                    issues.append("stale first-run write")
                d["Server"] = req.post_data_json.get("Name", d["Server"])
                return route.fulfill(json=dict(Name=d["Server"], Default="Home NAS", Custom=True, Revision="c"*64))
            return route.fulfill(json=dict(Name=d["Server"], Default="Configured name", Custom=True, Revision="a"*64))
        if path=="api/settings/drives" and req.post_data_json["Action"]=="share-list":
            return route.fulfill(json=dict(Paths=["/Archive/Photos","/Library One"],Standard=True))
        if path=="api/settings/drives" and req.post_data_json["Action"]=="folder-list":
            if req.post_data_json.get("Parent"):
                return route.fulfill(json=dict(Options=[dict(ID="b"*64+"."+"c"*32,Name="Travel")]))
            return route.fulfill(json=dict(Options=[dict(ID="a"*64,Name="Downloads"),dict(ID="b"*64,Name="Photos")]))
        if path == "api/settings/connection" and req.post_data_json["Action"] == "open":
            req_id=req.post_data_json.get("ID")
            kind=req.post_data_json["Kind"]
            if kind in ("qb","sab") and kind in d.get("WebLinks",{}):
                fields=dict(URL="https://service.example",Username="reader" if kind=="qb" else "",
                            Volume="data",Prefix="/downloads")
                return route.fulfill(json=dict(Revision="a"*64,Fields=fields,CanKeep=True))
            if req_id=="ntfy":
                return route.fulfill(json=dict(ID=req_id,Name="Home alerts",Revision="a"*64,Fields=dict(URL="https://ntfy.sh",Drives=["data"],Events=["Warning","Critical"])))
            return route.fulfill(json=dict(ID=req_id,Revision="a"*64, Protected=["data"]))
        if path == "api/providers" and web_editor:
            return route.fulfill(json=[])
        if path == "api/providers":
            return route.fulfill(json=[dict(Kind="ntfy", URL="https://notify.example")])
        if path == "api/control" and req.post_data_json["Action"] == "prune":
            cleanups.append(req.post_data_json)
            d["Protection"].update(ExclusionsFull=False, Message="Unmatched exclusions cleared.")
            return route.fulfill(json=True)
        if path == "api/connection" or path == "api/logout" and not logout_failed:
            return route.fulfill(json=True)
        if path == "api/logout":
            return route.abort()
        if path in ("api/rules", "api/settings/warnings"):
            return route.fulfill(status=400, json={"error":"Use ascending limits."})
        issues.append("unexpected API request")
        return route.abort()

    page.route("**/*", serve)

    def verify(ok, reason):
        if not ok:
            issues.append(reason)

    def rgb(selector, prop):
        return page.locator(selector).first.evaluate("""(e,prop) =>
            getComputedStyle(e)[prop].match(/[0-9]+/g).slice(0,3).map(Number)""", prop)

    def palette():
        # Conservative upper bound for the darkest card's brightest gradient
        # stop (#20475b) with the full dot pattern (#b9e8ff22) above it.
        background = [53, 93, 113]
        for selector in (".reading", ".reading div", ".condition", ".hero h2", ".hero code",
                         ".callout b", ".callout small", ".pct"):
            if page.locator(selector).count():
                verify(contrast(rgb(selector, "color"), background) >= 4.5, selector+" text contrast")
        for selector in (".hero .primary", ".scan-actions .primary"):
            if page.locator(selector).count():
                verify(contrast(rgb(selector, "color"), rgb(selector, "backgroundColor")) >= 4.5,
                       "primary action text contrast")
        verify(contrast(rgb(".hero .secondary", "color"), [67, 105, 124]) >= 4.5, "rules text contrast")
        if page.locator(".chart").count():
            verify(contrast(rgb(".chart polyline", "stroke"), rgb(".hero + .card", "backgroundColor")) >= 3,
                   "history line contrast")
        page.keyboard.press("Tab")
        page.locator(".hero .secondary").focus()
        verify(contrast(rgb(".hero .secondary", "outlineColor"), background) >= 3,
               "focus visibility over gradient")

    def check_dialog_text(selector):
        # The native dialog is in the browser's top layer. Check the actual
        # opaque surface and hit-test each line in addition to running axe.
        field = page.locator(selector)
        verify(field.is_visible(), selector+" missing")
        verify(field.evaluate("""e => {
          const dialog = e.closest('dialog[open]');
          if (!dialog || !dialog.matches(':modal')) return false;
          const opaque = c => c.startsWith('rgb(');
          if (!opaque(getComputedStyle(dialog).backgroundColor) || !opaque(getComputedStyle(e).color))
            return false;
          for (let p=e; p; p=p.parentElement) {
            const s=getComputedStyle(p);
            if (s.opacity!=='1' || s.filter!=='none' || s.backgroundImage!=='none') return false;
            if (p===dialog) break;
            if (p===e && e.id==='drive-status') {
              if (!opaque(s.backgroundColor)) return false;
            } else if (s.backgroundColor!=='rgba(0, 0, 0, 0)') return false;
          }
          const range = document.createRange();
          range.selectNodeContents(e);
          const lines = Array.from(range.getClientRects()).filter(r=>r.width && r.height);
          const bold = e.matches('#share-result > p:first-child') && e.querySelector('b');
          return lines.length>0 && lines.every(r=>[.05,.5,.95].every(x=>{
            const hit = document.elementFromPoint(r.x+r.width*x, r.y+r.height/2);
            return hit===e || (bold && hit===bold);
          }));
        }"""), selector+" obscured or unknown surface")
        surface = "#" + field.evaluate("e => e.closest('dialog[open]').id")
        verify(surface in ("#drive-dialog", "#server-dialog", "#folder-dialog", "#share-dialog"), "unknown dialog")
        background = selector if selector == "#drive-status" else surface
        ratio = contrast(rgb(selector, "color"), rgb(background, "backgroundColor"))
        verify(ratio >= 4.5, selector+" text contrast "+str(ratio))

    def check_share_field(selector):
        # Textareas render their value outside the document text nodes.
        # Measure their own opaque surface, including the read-only output.
        field = page.locator(selector)
        verify(field.evaluate("""e => {
          e.scrollIntoView({block:'center',behavior:'instant'});
          if (!e.closest('#share-dialog:modal') || !e.value) return false;
          const style = getComputedStyle(e), r = e.getBoundingClientRect();
          for (let p=e; p; p=p.parentElement) {
            const s=getComputedStyle(p);
            if (s.opacity!=='1' || s.filter!=='none' || s.backgroundImage!=='none') return false;
          }
          return style.color.startsWith('rgb(') && style.backgroundColor.startsWith('rgb(')
            && r.width>0 && r.height>0 && [.1,.5,.9].every(y=>[.1,.5,.9].every(x=>
              document.elementFromPoint(r.x+r.width*x,r.y+r.height*y)===e));
        }"""), selector+" obscured or unknown surface")
        verify(contrast(rgb(selector, "color"), rgb(selector, "backgroundColor")) >= 4.5, selector+" text contrast")

    def check_scrolled_contrast(selector):
        # A long picker scrolls below its fixed header. A clipped line
        # cannot establish contrast. Bring that exact control into view,
        # prove that it is unobstructed and require an actual axe pass.
        target = page.locator(selector)
        if target.count() != 1:
            return False
        return target.evaluate("""async e => {
          const box = e.closest('#drive-choices');
          if (!box || !box.closest('dialog:modal') || box.scrollHeight <= box.clientHeight) return false;
          e.scrollIntoView({block:'center', behavior:'instant'});
          await new Promise(resolve => requestAnimationFrame(resolve));
          const bounds = box.getBoundingClientRect(), r = e.getBoundingClientRect();
          if (!r.width || !r.height || r.top < bounds.top - 1 || r.bottom > bounds.bottom + 1) return false;
          const range = document.createRange();
          range.selectNodeContents(e);
          const lines = Array.from(range.getClientRects()).filter(t=>t.width && t.height);
          if (!lines.length || !lines.every(t=>[.05,.5,.95].every(x=>
            e.contains(document.elementFromPoint(t.x+t.width*x, t.y+t.height/2))))) return false;
          const result = await axe.run(e, {runOnly:{type:'rule',values:['color-contrast']}});
          return !result.violations.length && !result.incomplete.length &&
            result.passes.some(rule=>rule.id==='color-contrast' && rule.nodes.length>0);
        }""")

    def check(view):
        states.append(view)
        verify(page.evaluate("document.documentElement.scrollWidth <= innerWidth"), view+" overflow")
        verify(page.evaluate("""() => [...document.querySelectorAll("summary, .top button, button.link")]
            .every(e => {
                const r = e.getBoundingClientRect();
                return !r.width || (r.width >= 44 && r.height >= 44);
            })"""), view+" small menu target")
        measured = []
        if view in ("server settings", "invalid server name"):
            measured.append("#server-hint")
            if view == "invalid server name":
                measured.append("#server-error")
        if view in ("select drives", "host access", "explicit folder access", "new storage"):
            measured.append("#drive-hint")
        if view == "host access":
            measured.extend(("#drive-access > p:nth-child(3)", "#drive-access > p:nth-child(4)"))
        if view == "explicit folder access":
            measured.append("#scan-help")
        if view == "select folders":
            measured.append("#folder-context")
        if view == "focused original drive":
            measured.extend(("#drive-hint", ".drive-edit > p"))
        if view == "confirm stop":
            measured.append(".drive-stop > p")
        if view in ("offline reader dialog", "changed drive list"):
            measured.append("#drive-status")
        fields = []
        if view == "returning owner":
            measured.extend(("#server-hint", "#saved-data > p:nth-child(2)", "#saved-data > p:nth-child(3)"))
        if view in ("unsafe extra share", "read-only entries"):
            fields.append("#share-paths")
            measured.extend(("#share-intro", "#share-help"))
            if view == "unsafe extra share":
                measured.append("#share-error")
            else:
                fields.append("#share-yaml")
                measured.extend(("#share-result > p:nth-child(1)", "#share-result > p:nth-child(1) > b",
                                 "#share-result > p:nth-child(5)", "#share-title", "#share-done"))
        if view == "edit shared folders":
            fields.extend(('textarea[aria-label="Folder 1"]', 'textarea[aria-label="Folder 2"]'))
            measured.extend(("#share-editor > p:nth-child(1)", "#share-advice"))
        if view == "full stack review":
            fields.append("#share-output")
            measured.extend(("#share-instruction", "#share-confirm-text", "#share-restore"))
        for selector in fields:
            check_share_field(selector)
        for selector in measured:
            if fields or view in ("host access", "explicit folder access", "returning owner", "confirm stop"):
                page.locator(selector).evaluate("e => e.scrollIntoView({block:'center',behavior:'instant'})")
            check_dialog_text(selector)
        if not axe:
            return
        page.mouse.move(0, 0)
        if not page.evaluate("typeof axe === 'object'"):
            page.add_script_tag(content=axe)
        results = page.evaluate("""async () => {
          const result = await axe.run(document, {runOnly:{type:'tag',
            values:['wcag2a','wcag2aa','wcag21a','wcag21aa','wcag22aa','best-practice']}});
          return {passes:result.passes.length, pending:result.incomplete.map(x=>x.id),
            other:result.incomplete.flatMap(x=>x.nodes.filter(n=>!document.querySelector(n.target[0])
              ?.closest('.hero')).map(n=>[x.id,n.target,n.any.map(a=>a.data?.messageKey)])),
            failed:result.violations.map(v=>[v.id,v.nodes.length,v.nodes[0].target])};
        }""")
        verify(results["passes"] >= 10, view+" missing rule results")
        for rule, targets, reasons in results["other"]:
            # axe 4.10 can count the dashboard behind the native dialog as
            # overlapping. Only that specific incomplete result has a separate
            # measurement. All violations and other unknowns still fail.
            if rule == "color-contrast" and len(targets) == 1 and targets[0] in measured and reasons == ["elmPartiallyObscuring"]:
                continue
            if rule == "color-contrast" and len(targets) == 1 and reasons == ["elmPartiallyObscuring"] and fields:
                # The engine may shorten an unambiguous selector for the bold label.
                if page.locator(targets[0]).count() == 1 and page.locator(targets[0]).evaluate(
                        "e => e.matches('#share-result > p:first-child > b')") and view == "read-only entries":
                    continue
            if rule == "color-contrast" and len(targets) == 1 and targets[0] in fields and reasons == ["elmPartiallyObscured"]:
                continue
            if (rule == "color-contrast" and len(targets) == 1 and reasons == ["elmPartiallyObscured"]
                    and check_scrolled_contrast(targets[0])):
                continue
            issues.append((view, "unreviewed element", rule, targets, reasons))
        manual.update(results["pending"])
        if results["failed"]:
            issues.append((view, results["failed"]))

    def click(name):
        page.get_by_role("button", name=name, exact=True).click()
        page.wait_for_function("() => !busy")

    def poll():
        page.evaluate("() => window.poll()")

    def open_dashboard():
        page.goto(BASE)
        expect(page.locator("#session")).to_be_visible()

    auth = "unavailable"
    page.goto(BASE)
    expect(page.locator("#retry-dashboard")).to_be_focused()
    check("retry dashboard")
    auth = "setup"
    click("Retry dashboard")
    expect(page.locator("#code")).to_be_focused()
    page.locator("#code-help > summary").click()
    verify(contrast(rgb("#code", "borderColor"), rgb("#code", "backgroundColor")) >= 3,
           "input boundary contrast")
    check("setup")
    auth = "ready"
    page.reload()
    expect(page.locator("#pair-choose")).to_be_visible()
    check("setup file")
    page.locator("#code-help > summary").click()
    check("setup file help")
    page.locator("#pair-manual summary").focus()
    page.keyboard.press("Enter")
    expect(page.locator("#pair-manual samp")).to_be_visible()
    check("setup console help")
    page.locator("#code-help > summary").click()
    page.locator("#code").fill("a"*64)
    page.locator("#login [name=username]").fill("owner")
    for field in ("password","repeat"):
        page.locator(f"#login [name={field}]").fill("short")
    click("Create account")
    expect(page.locator("#login [name=password]")).to_be_focused()
    expect(page.locator("#auth-error")).to_contain_text("12 to 128")
    check("setup password correction")
    for field in ("password","repeat"):
        page.locator(f"#login [name={field}]").fill("temporary example phrase")
    click("Create account")
    expect(page.locator("#retry-dashboard")).to_be_focused()
    expect(page.locator("#reconnect-message")).to_contain_text("Account creation")
    check("interrupted account claim")
    auth = "expired"
    page.reload()
    expect(page.locator("#pair-check")).to_be_focused()
    check("renew setup")
    auth = "login"
    page.reload()
    expect(page.locator("input[name=username]")).to_be_focused()
    check("login")
    page.locator("#account-help summary").press("Enter")
    expect(page.locator("#account-help")).to_contain_text("state volume")
    check("returning sign-in help")
    auth = ""
    d["Welcome"] = "a"*64
    page.goto(BASE)
    draft = page.locator("#welcome-name")
    expect(page.locator("#welcome-title")).to_be_focused()
    expect(draft).to_have_value("Home NAS")
    check("welcome")
    draft.fill("界"*41)
    click("Open dashboard")
    expect(draft).to_be_focused()
    expect(page.locator("#welcome-error")).to_contain_text("120")
    check("welcome validation")
    draft.fill("Private draft")
    auth = "unavailable"
    poll()
    expect(page.locator("#welcome-rules")).to_be_disabled()
    expect(page.locator("#welcome-skip")).to_be_disabled()
    expect(page.locator("#welcome-logout")).to_be_enabled()
    check("welcome offline")
    auth = ""
    d["Volumes"] = []
    poll()
    expect(page.locator("#welcome-rules")).to_be_hidden()
    expect(page.locator("#welcome-empty")).to_be_visible()
    expect(draft).to_have_value("Private draft")
    check("welcome empty")
    locations = {"Items":[{"Name":"Network archive", "Filesystem":"nfs4"}],
                 "Checked":"2026-01-01T10:00:00Z", "Checking":False, "Limited":False, "Unavailable":False}
    d["Discovery"] = locations
    poll()
    expect(page.locator("#welcome-discovery")).to_contain_text("1 location found")
    expect(draft).to_have_value("Private draft")
    check("welcome discovery")
    items=locations["Items"]
    locations.update(Host=True,Items=[dict(Name="System drive",Filesystem="ext4"),dict(Name="mnt/Backup",Filesystem="nfs4")])
    d["Management"]=dict(Revision="f"*64,Rows=[dict(ID=str(i+1)*64,Relative=item["Name"],
        Mode="access" if i else "available", Available=not i, **item) for i,item in enumerate(locations["Items"])])
    poll()
    expect(page.locator("#welcome-found")).to_contain_text("Needs access")
    check("host welcome")
    expect(page.locator("#welcome-manage.primary")).to_be_visible()
    locations.update(Offline=True,Unavailable=True)
    poll()
    expect(page.locator("#welcome-found")).to_be_empty()
    expect(page.locator("#welcome-open.primary")).to_be_visible()
    check("reader offline in setup")
    locations.update(Offline=False,Unavailable=False)
    d["Management"]["Rows"][0].update(Mode="access",Available=False)
    poll()
    expect(page.locator("#welcome-manage")).to_have_text("Manage drives")
    check("access needed in setup")
    for row,mode in zip(d["Management"]["Rows"],("paused","ignored")):
        row.update(Mode=mode,Available=True)
    poll()
    expect(page.locator("#welcome-found")).to_contain_text("Stopped")
    expect(page.locator("#welcome-found")).to_contain_text("Ignored")
    expect(page.locator("#welcome-open.primary")).to_be_visible()
    check("remembered drives in setup")
    for row in d["Management"]["Rows"]:
        row.update(Mode="access",Available=False)
    locations["Items"]=[]
    previous=d["Management"]["Rows"]
    d["Management"]["Rows"]=[]
    poll()
    expect(page.locator("#welcome-discovery")).to_contain_text("10 minutes")
    check("no host mounts in setup")
    locations["Items"]=[dict(Name=row["Relative"],Filesystem=row["Filesystem"]) for row in previous]
    d["Management"]["Rows"]=previous
    previous[0].update(Mode="available",Available=True)
    poll()
    expect(draft).to_have_value("Private draft")
    click("Choose drives")
    page.locator("#drive-access summary").click()
    expect(page.locator("[name=pick]")).to_have_count(1)
    check("host access")
    page.keyboard.press("Escape")
    locations.update(Refreshing=True,Insights=True)
    locations["Items"][1]["Filesystem"]="ext4"
    d["Management"]["Rows"][1].update(Mode="available",Available=True,CanInspect=True,Filesystem="ext4")
    poll()
    click("Choose drives")
    page.locator("[name=pick]").last.check()
    allow=page.get_by_label("Allow folder scans",exact=True)
    expect(allow).not_to_be_checked()
    allow.focus()
    page.keyboard.press("Space")
    expect(allow).to_be_checked()
    check("explicit folder access")
    page.keyboard.press("Escape")
    locations.pop("Refreshing")
    d["Management"]["Rows"][1]["New"]=True
    poll()
    click("Choose drives")
    expect(page.locator("[data-edit=later]")).to_be_visible()
    check("new storage")
    d["Management"]["Rows"][1].pop("New")
    locations["Refreshing"]=True
    locations.pop("Refreshing")
    locations.pop("Insights")
    page.keyboard.press("Escape")
    locations.pop("Host")
    locations.update(Items=items)
    rows = [dict(ID=str(i)*64, Relative=name, Name=name, Mode=mode, Filesystem="ext4", Available=True)
            for i,(name,mode) in enumerate([("Archive","available"),("Photos","available"),("Media","watch"),
                                            ("Backup","paused"),("Library","ignored")],1)]
    d["Management"] = {"Revision":"a"*64, "Rows":rows}
    poll()
    click("Manage drives")
    expect(page.locator("#drive-title")).to_be_focused()
    page.locator("#drive-all").check()
    check("select drives")
    page.locator(".drive-edit summary").first.focus()
    page.keyboard.press("Enter")
    label = page.locator(".drive-edit input").first
    label.fill("Demo")
    poll()
    expect(label).to_be_focused()
    expect(label).to_have_value("Demo")
    check("rename monitored drive")
    stop = page.locator(".drive-stop > summary").first
    stop.press("Enter")
    expect(page.locator("[data-edit=stop]").first).to_be_visible()
    check("confirm stop")
    page.keyboard.press("Escape")
    expect(page.locator("#welcome-manage")).to_be_focused()
    expect(draft).to_have_value("Private draft")
    click("Manage drives")
    page.locator("#drive-stopped > summary").click()
    page.locator("#drive-stopped .drive-edit > summary").click()
    page.locator("#drive-ignored summary").click()
    expect(page.locator("#drive-done")).to_be_in_viewport()
    check("stopped and ignored drives")
    page.keyboard.press("Escape")
    rows[2]["Mode"] = "review"
    poll()
    click("Manage drives")
    page.locator("#drive-review-list .drive-edit > summary").click()
    page.locator("#drive-review-list .drive-replace > summary").click()
    expect(page.locator("#drive-review-list [data-edit=new]")).to_be_visible()
    check("replacement drive")
    page.keyboard.press("Escape")
    rows[2].update(Mode="watch", Movable=True, Available=False)
    rows[0]["Relative"] = "Archive/" + "A"*200
    poll()
    click("Manage drives")
    page.locator(".drive-edit > summary").first.click()
    page.locator(".drive-move > summary").click()
    choice = page.locator("select[name=destination]")
    choice.select_option(index=1)
    submit = page.locator("[data-reconnect] button")
    expect(submit).to_be_enabled()
    submit.focus()
    expect(page.locator(".move-path")).to_have_text(rows[0]["Relative"])
    verify(page.locator("#drive-choices").evaluate("e => e.scrollWidth <= e.clientWidth + 1"),
           "long location overflows the drive list")
    check("reconnect original drive")
    page.keyboard.press("Escape")
    expect(page.locator("#drive-choices")).to_be_empty()
    d["Management"]["Rows"] = [dict(rows[1], ID=f"{index:064x}", Name=f"Drive {index}",
        Relative=f"Data {index}") for index in range(24)]
    poll()
    click("Manage drives")
    page.locator("#drive-all").check()
    page.locator("[name=pick]").last.focus()
    expect(page.locator("#drive-monitor")).to_be_in_viewport()
    expect(page.locator("#drive-done")).to_be_in_viewport()
    check("long drive selection")
    page.keyboard.press("Escape")
    d = sample()
    d["Welcome"] = "b"*64
    d["Server"] = "New label"
    d["Volumes"] = [dict(d["Volumes"][0], Name="<img>"+"x"*115, ID=str(i)) for i in range(64)]
    poll()
    expect(draft).to_have_value("Private draft")
    expect(page.locator("#welcome-open")).to_be_disabled()
    expect(page.locator("#welcome-drives li")).to_have_count(64)
    expect(page.locator("#welcome-drives img")).to_have_count(0)
    expect(page.locator("#welcome-drives li:visible")).to_have_count(3)
    expect(page.locator("#welcome-attention")).to_have_text("64 drives need attention")
    expect(page.locator("#welcome-reload.primary")).to_be_visible()
    check("changed server during setup")
    click("Show all 64")
    expect(page.locator("#welcome-drives li:visible")).to_have_count(64)
    poll()
    expect(page.locator("#welcome-drives li:visible")).to_have_count(64)
    click("Use current name")
    expect(draft).to_have_value("New label")
    page.locator("#welcome-help summary").focus()
    page.keyboard.press("Enter")
    expect(page.locator("#welcome-limits")).to_be_visible()
    expect(page.locator("#welcome-limits li:visible")).to_have_count(64)
    check("welcome limits")
    click("Show fewer")
    expect(page.locator("#welcome-limits li:visible")).to_have_count(3)
    auth = "login"
    poll()
    expect(page.locator("#login")).to_be_visible()
    expect(draft).to_have_value("")
    expect(page.locator("#welcome-drives")).to_be_empty()
    expect(page.locator("#welcome-limits")).to_be_empty()
    expect(page.locator("#auth-hint")).to_contain_text("session ended")
    check("expired setup session")
    verify(not finishes, "unexpected finish on logout")
    auth = ""
    d = sample()
    d["Welcome"] = "b"*64
    page.reload()
    draft.fill("  Test server  ")
    page.locator("#welcome-help summary").click()
    page.locator("#welcome-rules").focus()
    page.keyboard.press("Enter")
    expect(page.locator("#rules")).to_be_visible()
    verify(finishes == [dict(Action="finish", Revision="b"*64, Name="Test server")], "wrong first-run action")
    expect(page.locator("#host")).to_have_text("Test server")
    expect(draft).to_have_value("")
    # An expanded optional action must never become the default on Enter.
    d = sample()
    d["Welcome"] = "d"*64
    page.reload()
    page.locator("#welcome-help summary").click()
    expect(page.locator("#welcome-rules")).to_be_visible()
    draft.press("Enter")
    expect(page.locator(".hero")).to_be_visible()
    expect(page.locator("#rules")).to_have_count(0)
    verify(len(finishes)==2 and finishes[-1] == dict(Action="finish",Revision="d"*64),
           "Enter changed the name or replayed setup")
    # An urgent protection control must remain available even with a pending guide.
    d = sample()
    clients(d)
    d["Welcome"] = "a"*64
    open_dashboard()
    expect(page.locator("#welcome")).to_be_hidden()
    d = sample()
    d.update(Welcome="a"*64, Degraded=True)
    open_dashboard()
    expect(page.locator("#warnings")).to_contain_text("Local state is unavailable")
    expect(page.locator("#welcome")).to_be_hidden()
    d = sample()
    open_dashboard()
    check("dashboard")
    activity = page.locator("#activity > summary")
    expect(activity.locator("time")).to_have_attribute("datetime", d["Events"][0]["Time"])
    activity.press("Enter")
    poll()
    expect(activity).to_be_focused()
    expect(page.locator("#activity li")).to_be_visible()
    check("expanded activity")
    event = d["Events"][0]
    d["Events"] = [event]*5 + [dict(event, State="Unavailable", Reason="Mount " + "x"*120)]
    poll()
    older = page.locator("#older summary")
    older.press("Space")
    poll()
    expect(older).to_be_focused()
    expect(page.locator("#older li")).to_be_visible()
    check("earlier activity")
    d = sample()
    poll()
    expect(activity).to_be_focused()
    activity.press("Space")
    expect(page.locator("#activity li")).to_be_hidden()
    palette()
    timeline = page.locator("#timeline")
    timeline.focus()
    page.keyboard.press("Home")
    expect(timeline).to_have_attribute("aria-valuenow","0")
    page.keyboard.press("ArrowRight")
    poll()
    expect(timeline).to_be_focused()
    expect(timeline).to_have_attribute("aria-valuenow","1")
    expect(page.locator("#picked")).to_contain_text("164 GB")
    check("selected history reading")
    page.locator(".compare summary").press("Enter")
    page.locator("[data-action=reading-pin]").press("Enter")
    page.locator("[data-action=reading-low]").press("Enter")
    expect(page.locator("#difference")).to_contain_text("80 GB less free")
    check("compare readings")
    page.locator(".compare summary").press("Enter")
    for item in ["Photos/", "Trips/", "Coast/"]:
        page.locator(".branch summary").filter(has_text=item).press("Enter")
    poll()
    expect(page.locator(".branch summary").filter(has_text="Coast/")).to_be_focused()
    check("nested folders")
    page.locator(".branch summary").first.press("Enter")
    click("24h")
    expect(page.locator('[data-action="range-1"]')).to_have_attribute("aria-pressed","true")
    check("short history")
    click("7d")
    d["Volumes"][0]["Managed"]=True
    d["Management"]=dict(Revision="f"*64,Rows=[dict(ID=d["Volumes"][0]["ID"],System=True,CanInspect=True,Insights=True,Mode="watch")])
    poll()
    check("shared system folders")
    report = d["Scans"]["data"]
    report.update(Scope="All shared system folders", Clipped=True)
    poll()
    page.locator(".branch summary").first.press("Enter")
    expect(page.locator(".folder-list > .branch > .inside > .unlisted")).to_be_visible()
    expect(page.locator("#scan-summary")).to_contain_text("Detail limit reached")
    check("limited report details")
    report.update(Partial=True, Skipped=4)
    poll()
    expect(page.locator(".unlisted, [data-action=growth]")).to_have_count(0)
    expect(page.locator("#scan-summary")).to_contain_text("4 skipped")
    check("partial folder totals")
    report.update(Partial=False, Skipped=0, Clipped=False)
    poll()
    page.locator(".branch summary").first.press("Enter")
    d["Discovery"] = dict(Items=[], Host=True, Offline=False, Unavailable=False, Checking=False, Checked=locations["Checked"])
    poll()
    click("Include more folders")
    paths = page.locator("#share-paths")
    expect(paths).to_be_focused()
    paths.fill("/var")
    expect(page.locator("#share-error")).not_to_be_empty()
    check("unsafe extra share")
    paths.fill("/Library One")
    poll()
    expect(page.locator("#share-yaml")).to_have_value(re.compile("read_only: true"))
    verify(page.locator("#share-dialog").evaluate("e => e.scrollWidth <= e.clientWidth"), "share dialog overflow")
    check("read-only entries")
    page.keyboard.press("Escape")
    expect(paths).to_have_value("")
    expect(page.locator("[data-action=more-shares]")).to_be_focused()
    d["Version"] = (ROOT/"VERSION").read_text().strip()
    poll()
    click("Include more folders")
    click("Manage shared folders")
    page.locator("#share-rows textarea").first.fill("/Archive/Films")
    check("edit shared folders")
    click("Review changes")
    page.locator("#share-standard").check()
    expect(page.locator("#share-output")).to_have_value(re.compile("services:"))
    check("full stack review")
    page.keyboard.press("Escape")
    expect(page.locator("#share-output")).to_have_value("")
    d["Version"] = "test"
    d.pop("Discovery")
    poll()
    current = d["Management"]["Rows"][0]
    v = d["Volumes"][0]
    state = v["State"]
    v["State"] = "Recovering"
    current.update(Insights=False, CanInspect=False, ScanBlock="missing")
    poll()
    page.locator("#scan-sharing summary").press("Enter")
    check("share instructions")
    current.update(CanInspect=True, ScanBlock="")
    poll()
    expect(page.locator("[data-action=allow-scans]")).to_be_visible()
    check("allow scans")
    current.update(Insights=True)
    page.evaluate("refresh(true)")
    page.locator("#scan-coverage summary").press("Enter")
    check("scan boundary")
    v["State"] = state
    poll()
    click("Choose folders")
    expect(page.locator("#folder-title")).to_be_focused()
    page.keyboard.press("Tab")
    expect(page.locator("#folder-list input").first).to_be_focused()
    page.keyboard.press("Space")
    poll()
    expect(page.locator("#folder-start")).to_be_enabled()
    check("select folders")
    page.get_by_role("button",name="Open Photos").press("Enter")
    page.get_by_label("Travel",exact=True).press("Space")
    expect(page.locator("#folder-start")).to_have_text("Scan selected (2)")
    check("nested folder picker")
    page.locator("#folder-up").press("Enter")
    expect(page.get_by_role("button",name="Open Photos")).to_be_focused()
    page.keyboard.press("Escape")
    expect(page.locator("[data-action=pick-folders]")).to_be_focused()
    current.update(Selected=2)
    poll()
    page.locator("#scan-everything summary").press("Enter")
    check("saved folder selection")
    d.update(Scanning=v["ID"],ScanEntries=2048)
    poll()
    expect(page.locator("[data-action=cancel]")).to_be_visible()
    expect(page.locator("#scan-summary")).to_contain_text("Last report")
    page.locator("[data-action=cancel]").focus()
    poll()
    expect(page.locator("[data-action=cancel]")).to_be_focused()
    check("scan progress")
    current.pop("Selected")
    d.update(Scanning="",ScanEntries=0)
    v = d["Volumes"][0]
    v.update(State="Unavailable", Reason="Storage reader offline. Check that the reader is running.", Total=0)
    row = d["Management"]["Rows"][0]
    row.update(Available=False, Name=v["Name"], Relative="System drive", Filesystem="ext4", CanInspect=False, Insights=False)
    d["Discovery"] = dict(Items=[], Host=True, Offline=True, Unavailable=True, Checking=False, Checked=locations["Checked"])
    poll()
    expect(page.locator(".hero")).to_contain_text("Retry reader")
    check("reader offline")
    click("Manage drives")
    expect(page.locator("#drive-retry")).to_have_text("Retry reader")
    check("offline reader dialog")
    d["Discovery"].update(Offline=False, Unavailable=False)
    row.update(Mode="review", Available=True)
    d["Management"]["Revision"]="5"*64
    v.update(Reason="Mount changed. Check the original drive in Manage drives.")
    poll()
    expect(page.locator("#drive-review")).to_be_visible()
    check("changed drive list")
    page.keyboard.press("Escape")
    check("review drive card")
    click("Review drive")
    expect(page.locator("#drive-review-list .drive-edit > summary")).to_be_focused()
    check("focused original drive")
    page.keyboard.press("Escape")
    d=sample()
    poll()
    edit_name = page.locator("#host button")
    edit_name.focus()
    page.keyboard.press("Enter")
    field = page.get_by_label("Server name", exact=True)
    expect(field).to_be_focused()
    field.fill("An unsaved draft")
    poll()
    expect(field).to_be_focused()
    expect(field).to_have_value("An unsaved draft")
    check("server settings")
    page.locator("#saved-data summary").press("Enter")
    check("returning owner")
    page.locator("#saved-data summary").press("Enter")
    field.focus()
    auth = "unavailable"
    poll()
    expect(page.locator("#server-save")).to_be_disabled()
    expect(page.locator("#server-reset")).to_be_disabled()
    expect(page.locator("#server-status")).to_contain_text("Connection lost")
    auth = ""
    poll()
    expect(field).to_have_value("An unsaved draft")
    expect(page.locator("#server-status")).to_be_empty()
    expect(page.locator("#server-save")).to_be_enabled()
    field.fill("界"*41)
    click("Save name")
    expect(page.locator("#server-error")).to_contain_text("120")
    check("invalid server name")
    page.keyboard.press("Escape")
    expect(edit_name).to_be_focused()
    expect(field).to_have_value("")
    d["Readonly"] = True
    poll()
    expect(edit_name).to_have_count(0)
    d["Readonly"] = False
    poll()
    d["Scans"]["data"]["Files"]=[dict(Name="Storage/<img>"+"x"*200,Bytes=123456,Previous=None)]
    poll()
    page.locator("#largest-files summary").focus()
    page.keyboard.press("Enter")
    expect(page.locator("#largest-files li")).to_have_count(1)
    expect(page.locator("#largest-files img")).to_have_count(0)
    check("largest files")
    d["Scans"]["data"].pop("Files")
    # Keep the Phase 1 edge screens in the permanent three-engine run.
    d["Scans"]["data"].update(Partial=True, Skipped=1, Entries=0, Folders=[], Message="")
    poll()
    expect(page.locator("#panel")).to_contain_text("Scan incomplete")
    expect(page.locator("#panel")).not_to_contain_text("No allocated files found")
    check("partial scan")
    d["Volumes"][0].update(State="Critical", Reason="Below recovery limit")
    poll()
    expect(page.locator("#panel")).to_contain_text("Scanning is paused")
    expect(page.locator("[data-action=scan]")).to_have_count(0)
    check("critical scan")
    d["Volumes"][0]["WarningsOff"] = True
    poll()
    expect(page.locator(".hero")).to_contain_text("Low-space warnings off")
    expect(page.locator("#status")).to_have_text("Monitoring active")
    expect(page.locator("#panel")).to_contain_text("Scanning is paused")
    expect(page.locator("[data-action=scan]")).to_have_count(0)
    check("silent scan protection")
    d["Volumes"][0].update(State="Unavailable", Reason="Mount unavailable")
    poll()
    expect(page.locator(".hero")).to_contain_text("Mount unavailable")
    expect(page.locator("#status")).to_have_text("1 drive needs attention")
    check("unavailable while muted")
    d = sample()
    poll()
    summary = page.locator("#identity summary")
    summary.focus()
    page.keyboard.press("Enter")
    poll()
    verify(summary.evaluate("e => e === document.activeElement && e.parentNode.open"), "poll lost disclosure focus")
    verify(page.evaluate("""async () => {
      const old=document.querySelector('#status').firstChild;
      await window.poll();return old===document.querySelector('#status').firstChild;
    }"""), "unchanged status announced again")
    check("details")
    verify(page.locator("#host span").evaluate("e => e.scrollWidth <= e.clientWidth"),
           "short server name clipped beside header actions")
    files = page.locator("#largest-files summary")
    files.press("Space")
    poll()
    verify(files.evaluate("e => e === document.activeElement && e.parentNode.open"), "report lost focus")
    check("open file list and measurement details")
    files.press("Space")
    click("Change")
    verify(page.locator('[data-action=growth]').get_attribute("aria-pressed") == "true", "sort state unavailable")
    click("Drive rules")
    check("rules")
    timing = page.locator("#rule-timing > summary")
    expect(timing).to_contain_text("30 s")
    expect(timing).to_contain_text("5 min")
    timing.press("Enter")
    check("rule timing")
    interval = page.locator("#rules [name=Interval]")
    interval.fill("4")
    timing.press("Space")
    expect(interval).to_be_hidden()
    click("Save rules")
    expect(interval).to_be_focused()
    expect(page.locator("#rule-problem")).to_be_visible()
    check("invalid timing")
    interval.fill("30")
    timing.press("Space")
    critical = page.get_by_label("Critical", exact=True)
    critical.fill("15")
    click("Save rules")
    expect(critical).to_be_focused()
    expect(critical).to_have_attribute("aria-invalid", "true")
    check("invalid threshold")
    critical.fill("5")
    unit = page.locator("#rule-unit")
    unit.select_option("GB")
    expect(page.locator("#unit-note")).to_be_visible()
    expect(page.locator("#limit-preview")).to_be_hidden()
    check("GB limits")
    unit.select_option("%")
    toggle = page.get_by_role("switch", name="Low-space warnings", exact=True)
    toggle.focus()
    page.keyboard.press("Space")
    poll()
    expect(toggle).to_be_focused()
    expect(toggle).not_to_be_checked()
    expect(page.locator("#rule-fields")).to_be_hidden()
    check("warnings disabled")
    click("Edit limits and timing")
    expect(page.locator("#rules select")).to_be_focused()
    expect(toggle).not_to_be_checked()
    check("quiet safety limits")
    toggle.focus()
    page.keyboard.press("Space")
    expect(page.locator("#rule-fields")).to_be_visible()
    page.locator("#limits-guide summary").click()
    check("warning limit help")
    page.locator("#limits-guide summary").click()
    critical.fill("7")
    poll()
    expect(critical).to_be_focused()
    auth = "unavailable"
    poll()
    expect(page.locator("#status")).to_have_text("Offline")
    verify(page.evaluate("['tabs','panel','rail'].every(id=>document.getElementById(id).inert)"),
           "offline navigation could reactivate stale controls")
    expect(page.get_by_role("button", name="Sign out")).to_be_enabled()
    check("offline rules")
    auth = ""
    d["Volumes"][0]["State"] = "Critical"
    poll()
    expect(page.locator("#status")).to_have_text("1 drive needs attention")
    expect(page.locator("#rail")).to_contain_text("Critical")
    expect(page.locator("#warnings")).to_be_empty()
    expect(critical).to_have_value("7")
    click("Save rules")
    expect(page.locator(".error")).to_contain_text("ascending")
    expect(page.locator("#share-error")).to_be_empty()
    verify(page.locator(".error").evaluate("e => document.activeElement===e"), "rules error not focused")
    check("rules error")
    d["Volumes"].pop(0)
    poll()
    expect(page.locator("#rules")).to_have_count(0)
    expect(page.locator(".hero")).to_contain_text("Media library")
    d = sample()
    poll()
    click("Connections")
    check("storage only")
    web_editor = True
    for name in ("ntfy","qBittorrent","SABnzbd"):
        click("Add connection")
        click(name)
        expect(page.locator("#service")).to_be_visible()
        if name == "ntfy":
            check("website alerts")
        for summary in page.locator("#service summary").all():
            summary.click()
        check("website options "+name)
        click("Back")
    for kind in ("qb","sab"):
        original_name = d["Volumes"][0]["Name"]
        d["Volumes"][0]["Name"] = "Archive " + "W"*50
        d.update(WebLinks={kind:"a"*64},Connections=[dict(Kind=kind,Volume="data",Status="Monitor only")])
        poll()
        click("Edit")
        expect(page.locator("#service [name=URL]")).to_be_focused()
        expect(page.locator("#mapping-Volume")).to_be_visible()
        expect(page.locator("#mapping-Volume")).to_have_text(d["Volumes"][0]["Name"])
        verify(page.locator("#service").evaluate("e => e.scrollWidth <= e.clientWidth + 1"),
               "long download drive overflows the connection editor")
        keep = page.get_by_role("radio",name="Keep",exact=True)
        expect(keep).to_be_checked()
        check("keep "+kind)
        keep.focus()
        page.keyboard.press("ArrowRight")
        expect(page.get_by_role("radio",name="Replace",exact=True)).to_be_checked()
        expect(page.locator("#service [name=Secret]")).to_be_visible()
        check("replace "+kind)
        page.locator("#service [name=URL]").fill("https://another.example")
        expect(keep).to_be_disabled()
        check("changed server "+kind)
        click("Back")
        d["Volumes"][0]["Name"] = original_name
    d.pop("WebLinks")
    d["Topics"]=[dict(ID="ntfy",Name="Home alerts",Revision="a"*64,Server="ntfy.sh",Drives=["data"],Events=["Warning","Critical"]),
                 dict(ID="ntfy-"+"b"*64,Name="Media "+"B"*70,Revision="b"*64,Server="notify.example",Drives=["media","backup"],Events=["Normal","Unavailable"],Disabled=True)]
    d["Connections"]=[dict(Kind="ntfy",Status="Alerts enabled")]
    poll()
    expect(page.locator(".topic-card")).to_have_count(2)
    check("topic cards")
    first = d["Topics"][0]
    saved_drives = first["Drives"]
    first["Drives"] = [v["ID"] for v in d["Volumes"]]
    poll()
    targets = page.locator("#targets-ntfy > summary")
    targets.press("Enter")
    poll()
    expect(targets).to_be_focused()
    verify(targets.evaluate("el => el.parentNode.open"), "topic assignments closed after refresh")
    check("expanded topic drives")
    first["Drives"] = saved_drives
    first["Review"] = True
    poll()
    check("topic needs review")
    first.pop("Review")
    d["Volumes"][0]["WarningsOff"]=True
    poll()
    expect(page.locator(".topic-card").first).to_contain_text("Low-space alerts off")
    check("muted topic")
    page.locator(".topic-card").first.get_by_role("button", name="Edit").click()
    expect(page.locator("#saved-route")).to_contain_text("Low-space alerts off")
    check("muted topic editor")
    click("Back")
    d["Volumes"][0].pop("WarningsOff")
    poll()
    page.locator(".topic-card").first.get_by_role("button",name="Edit",exact=True).focus()
    page.keyboard.press("Enter")
    expect(page.locator("#service [name=Name]")).to_be_focused()
    check("keep saved topic")
    page.locator("[name=Replace]").focus()
    page.keyboard.press("Space")
    expect(page.locator("[name=Topic]")).to_be_visible()
    check("replace topic")
    page.locator("#notify-options > summary").press("Space")
    page.locator("#service [name=Topic]").fill("temporary-value")
    page.locator("#service [name=URL]").fill("https://service.example")
    expect(page.locator("#destination-note")).to_be_visible()
    expect(page.locator("#service [name=Topic]")).to_have_value("")
    check("changed notification server")
    first["Revision"] = "c"*64
    poll()
    expect(page.locator("#service-conflict")).to_be_visible()
    expect(page.locator("#service")).to_be_hidden()
    check("stale topic editor")
    click("Back")
    click("Add topic")
    check("additional topic")
    click("Back")
    d.pop("Topics")
    d["Connections"]=[]
    poll()
    web_editor = False
    click("Add connection")
    verify(page.evaluate("document.activeElement===document.querySelector('#content')"), "picker lost focus")
    check("picker")
    click("ntfy")
    click("Test connection")
    send = page.get_by_role("button", name="Send test notification")
    save = page.get_by_role("button", name="Save connection")
    expect(save).to_have_count(0)
    send.focus()
    check("verified")
    page.keyboard.press("Enter")
    expect(save).to_be_enabled()
    check("accepted notification")
    auth = "login"
    poll()
    expect(page.locator("#entry")).to_be_visible()
    verify(page.evaluate("!options.length && !options.picker && !tested && !data && !selected && !choice"),
           "expired session retained picker state")
    auth = ""
    clients(d)
    open_dashboard()
    click("Connections")
    check("protection")
    for group in (".guard-client", ".guard-row", ".saved-service"):
        verify(page.locator(group).evaluate_all("""rows => rows.length===2 && rows.every(row =>
          row.getAttribute('role')==='group' && document.getElementById(row.getAttribute('aria-labelledby'))?.textContent)"""),
               "missing group identity "+group)
    help_text = page.locator("#guard-help summary")
    help_text.focus()
    page.keyboard.press("Enter")
    poll()
    verify(help_text.evaluate("e => e===document.activeElement && e.parentNode.open"), "protection help lost focus")
    check("protection help")
    help_text.press("Space")
    modes = page.locator("#guard-mode-sab > summary")
    modes.press("Enter")
    poll()
    expect(modes).to_be_focused()
    expect(page.get_by_role("button",name="Auto pause & resume")).to_be_visible()
    check("protection mode choices")
    modes.press("Space")
    g=d["Protection"]
    g["Modes"]["sab"]="managed"
    g["Rows"][1].update(AutoResume=True, CanResume=False)
    poll()
    expect(page.locator(".guard-row").first).to_contain_text("Will resume automatically when safe")
    check("automatic hold veto")
    g.update(Modes={}, Locked=True, Rows=[], Message="", History=[dict(ID="a"*64,Token=g["Rows"][0]["Token"],
        Kind="qb",Action="Pause", Result="Uncertain",Reason="Low space", At=g["Checked"])])
    poll()
    expect(page.get_by_role("button", name="I reviewed the queue")).to_be_visible()
    check("uncertain command")
    page.locator("#guard-log summary").press("Space")
    check("action history")
    g.update(History=[], Locked=False)
    poll()
    expect(page.get_by_role("button", name="Disable all")).to_have_count(0)
    check("protection monitor only")
    clients(d)
    d.update(Pending=True, Connections=[])
    d["Protection"]["Rows"] = []
    poll()
    expect(page.locator("#panel")).to_contain_text("Connection checks incomplete")
    expect(page.locator("#panel")).not_to_contain_text("Storage only")
    expect(page.get_by_role("button", name="Resume now")).to_have_count(0)
    expect(page.get_by_role("button", name="Disable all")).to_be_visible()
    check("incomplete connections")
    clients(d)
    d["Pending"] = False
    d["Protection"]["Rows"] = [dict(Kind="qb",Token=f"{i:064x}",Name="Download "+str(i),
        Decision="Continue",Status="Downloading",CanExclude=True,Reason="Reserved in this plan") for i in range(6)]
    poll()
    more=page.locator("#guard-more-0 summary")
    more.press("Space")
    poll()
    expect(more).to_be_focused()
    expect(page.locator(".guard-row").last).to_be_visible()
    check("expanded queue decisions")
    clients(d)
    d["Protection"]["Rows"] = [
        dict(d["Protection"]["Rows"][i % 2], Token=f"{i:064x}", Name="Job "+str(i+1)+"x"*100)
        for i in range(101)]
    poll()
    expect(page.locator(".guard-row")).to_have_count(100)
    expect(page.get_by_role("button", name="Keep paused")).to_have_count(100)
    page.get_by_role("button", name="Next jobs").focus()
    page.keyboard.press("Enter")
    expect(page.locator(".guard-row")).to_have_count(1)
    expect(page.locator(".guard-row")).to_contain_text("Job 101")
    expect(page.locator("#job-range")).to_be_focused()
    poll()
    expect(page.locator("#job-range")).to_be_focused()
    check("last queue page")
    click("Previous jobs")
    expect(page.locator(".guard-row").first).to_contain_text("Job 1x")
    click("Next jobs")
    d["Protection"]["Rows"].pop()
    poll()
    expect(page.locator(".guard-row")).to_have_count(100)
    expect(page.get_by_role("button", name="Next jobs")).to_have_count(0)
    clients(d)
    d["Protection"]["ExclusionsFull"] = True
    poll()
    expect(page.locator(".guard")).to_contain_text("4,096 exclusions")
    expect(page.get_by_role("button", name="Keep paused")).to_have_count(0)
    expect(page.get_by_role("button", name="Resume now")).to_have_count(2)
    cleanup = page.get_by_role("button", name="Clear unmatched exclusions")
    expect(cleanup).to_have_count(0)
    d["Protection"].update(Modes={},Rows=[])
    d["Pending"] = True
    poll()
    expect(cleanup).to_have_count(0)
    d["Pending"] = False
    poll()
    expect(cleanup).to_be_visible()
    check("exclusions full")
    page.once("dialog", lambda dialog: dialog.dismiss())
    cleanup.click()
    page.wait_for_function("() => !busy")
    verify(not cleanups, "cancelled cleanup sent")
    page.once("dialog", lambda dialog: dialog.accept())
    cleanup.focus()
    page.keyboard.press("Enter")
    expect(cleanup).to_have_count(0)
    verify(cleanups == [{"Action":"prune"}], "unexpected cleanup command")
    click("Sign out")
    expect(page.locator("input[name=username]")).to_be_focused()
    verify(page.evaluate("""['host','tabs','status','title','build','privacy','warnings','panel','rail','notice']
                .every(id=>!document.getElementById(id).textContent.trim())"""),
           "signed-out session left private markup")
    d = sample()
    d["Volumes"][0].update(State="Stale", Reason="Check overdue")
    open_dashboard()
    check("stale")
    palette()
    d["Volumes"] = []
    poll()
    check("empty")
    d["Discovery"] = locations
    poll()
    page.locator("#discovery-help summary").focus()
    page.keyboard.press("Enter")
    expect(page.locator("#discovery-help p").first).to_be_visible()
    check("storage discovery")
    locations.update(Limited=True, Unavailable=True)
    locations["Items"][0]["Name"] = "<img>" + "x"*248
    poll()
    expect(page.locator(".discovery img")).to_have_count(0)
    expect(page.locator("#discovery-help summary")).to_be_focused()
    check("stale discovery")
    d["Management"] = {"Revision":"e"*64, "Rows":rows}
    poll()
    click("Manage drives")
    page.locator(".drive-edit summary").first.click()
    label.fill("Private label")
    auth = "unavailable"
    poll()
    expect(page.locator("#drive-status")).to_contain_text("Connection lost")
    verify(page.locator("#drive-choices").evaluate("e => e.inert"), "offline drive changes enabled")
    auth = "login"
    poll()
    expect(page.locator("#drive-dialog")).to_be_hidden()
    expect(page.locator("#drive-choices")).to_be_empty()
    auth = ""
    d.pop("Management")
    d.pop("Discovery")
    open_dashboard()
    poll()
    edit_name.click()
    expect(field).to_be_focused()
    field.fill("Unsaved")
    auth = "login"
    poll()
    expect(page.locator("#server-dialog")).to_be_hidden()
    expect(field).to_have_value("")
    expect(page.locator("#host")).to_be_empty()
    auth = ""
    d = sample()
    d["Readonly"] = True
    open_dashboard()
    check("read only")
    d = sample()
    open_dashboard()
    # High-contrast rendering and user-adjusted spacing must preserve the main actions.
    page.emulate_media(forced_colors="active")
    spacing = page.add_style_tag(content="""*{letter-spacing:.12em!important;word-spacing:.16em!important;
                 line-height:1.5!important}p{margin-bottom:2em!important}""")
    for name in ("Drive rules", "Sign out"):
        page.get_by_role("button", name=name, exact=True).click(trial=True)
    verify(page.evaluate("document.documentElement.scrollWidth <= innerWidth"), "text spacing overflow")
    spacing.evaluate("e => e.remove()")
    page.emulate_media(forced_colors="none")
    logout_failed = True
    click("Sign out")
    expect(page.locator("#retry-logout")).to_be_focused()
    expect(page.locator("#session")).to_be_hidden()
    expect(page.locator("#signout-message")).to_contain_text("could not be confirmed")
    page.reload()
    expect(page.locator("#retry-logout")).to_be_focused()
    check("unconfirmed sign out")
    logout_failed = False
    click("Retry sign out")
    expect(page.locator("input[name=username]")).to_be_focused()
    expect(page.locator("#signout")).to_be_hidden()
    verify(page.evaluate("localStorage.getItem('beacon.signoutPending')===null"), "logout retry flag remained")
    # A response issued before sign-out must never reopen the dashboard.
    open_dashboard()
    held = []
    page.route("**/api/dashboard", lambda route: held.append(route))
    with page.expect_request("**/api/dashboard"):
        page.evaluate("() => {window.inFlight=window.poll()}")
    click("Sign out")
    expect(page.locator("input[name=username]")).to_be_focused()
    held.pop().fulfill(json=d)
    page.evaluate("() => window.inFlight")
    expect(page.locator("#session")).to_be_hidden()
    verify(page.title()=="DiskBeacon", "late poll restored a private title")
    page.close()
    verify(len(set(states)) == 120 and len(states) == 120, "missing or repeated browser state")
    verify(not manual.difference({"color-contrast"}), "new rule needs manual assessment")
    print(theme, width, len(states), "views", "manual review", sorted(manual), "issues", issues, flush=True)
    return issues


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--axe", type=Path, help="Local verified axe-core 4.10.3 axe.min.js")
    parser.add_argument("--browser", choices=("chromium", "firefox", "webkit"), default="chromium")
    args = parser.parse_args()
    axe = None
    if args.axe:
        script = args.axe.read_bytes()
        if hashlib.sha256(script).hexdigest() != AXE_SHA256:
            raise SystemExit("Unexpected axe-core build")
        axe = script.decode()
    with sync_playwright() as runtime:
        engine = getattr(runtime, args.browser)
        executable = engine.executable_path
        if args.browser == "chromium":
            executable = shutil.which("chromium") or shutil.which("google-chrome") or executable
        browser = engine.launch(executable_path=executable)
        print(args.browser, browser.version)
        issues = []
        for theme, width in (("light", 1280), ("dark", 320), ("light", 320), ("dark", 1280)):
            issues.extend(exercise(browser, theme, width, axe))
        browser.close()
    if issues:
        raise SystemExit("Accessibility or session regression")
    print("Accessibility and session checks passed" + (" with axe-core 4.10.3" if axe else ""))


if __name__ == "__main__":
    main()

