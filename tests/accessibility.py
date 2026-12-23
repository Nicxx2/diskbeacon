"""U07–U14 and U16. Embedded files and deterministic synthetic API responses."""
import argparse
import hashlib
from pathlib import Path
import shutil
from urllib.parse import urlsplit

from playwright.sync_api import sync_playwright, expect
from browser import ROOT, fixture

WEB = ROOT / "internal/beacon/web"
AXE_SHA256 = "880970c081707360e64f34cea25ff91892f5bc95675b0776925b9709dd8a68bb"
BASE = "http://127.0.0.1:8787/"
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
                return route.fulfill(status=401, json={"setup":auth == "setup", "error":"Sign in to continue."})
            return route.fulfill(json=d)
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
        if path == "api/rules":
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
        if page.locator(".hero .primary").count():
            verify(contrast(rgb(".hero .primary", "color"), rgb(".hero .primary", "backgroundColor")) >= 4.5,
                   "scan text contrast")
        verify(contrast(rgb(".hero .secondary", "color"), [67, 105, 124]) >= 4.5, "rules text contrast")
        if page.locator(".chart").count():
            verify(contrast(rgb(".chart polyline", "stroke"), rgb(".hero + .card", "backgroundColor")) >= 3,
                   "history line contrast")
        page.keyboard.press("Tab")
        page.locator(".hero .secondary").focus()
        verify(contrast(rgb(".hero .secondary", "outlineColor"), background) >= 3,
               "focus visibility over gradient")

    def check(view):
        states.append(view)
        verify(page.evaluate("document.documentElement.scrollWidth <= innerWidth"), view+" overflow")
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
              ?.closest('.hero')).map(n=>n.target)),
            failed:result.violations.map(v=>[v.id,v.nodes.length,v.nodes[0].target])};
        }""")
        verify(results["passes"] >= 10, view+" missing rule results")
        if results["other"]:
            issues.append((view, "unreviewed elements", results["other"]))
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
    page.locator("#code-help summary").click()
    verify(contrast(rgb("#code", "borderColor"), rgb("#code", "backgroundColor")) >= 3,
           "input boundary contrast")
    check("setup")
    auth = "login"
    page.reload()
    expect(page.locator("input[name=username]")).to_be_focused()
    check("login")
    auth = ""
    open_dashboard()
    check("dashboard")
    palette()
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
    click("Change")
    verify(page.locator('[data-action=growth]').get_attribute("aria-pressed") == "true", "sort state unavailable")
    click("Drive rules")
    check("rules")
    critical = page.get_by_label("Critical", exact=True)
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
    click("Add connection")
    verify(page.evaluate("document.activeElement===document.querySelector('#content')"), "picker lost focus")
    check("picker")
    click("ntfy")
    click("Test connection")
    check("verified")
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
    for group in (".guard-client", ".guard-row", ".data-row"):
        verify(page.locator(group).evaluate_all("""rows => rows.length===2 && rows.every(row =>
          row.getAttribute('role')==='group' && document.getElementById(row.getAttribute('aria-labelledby'))?.textContent)"""),
               "missing group identity "+group)
    help_text = page.locator("#guard-help summary")
    help_text.focus()
    page.keyboard.press("Enter")
    poll()
    verify(help_text.evaluate("e => e===document.activeElement && e.parentNode.open"), "protection help lost focus")
    check("protection help")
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
    d["Protection"]["Rows"] = [
        dict(d["Protection"]["Rows"][i % 2], Token=f"{i:064x}", Name="Job "+str(i+1)+"x"*100)
        for i in range(101)]
    poll()
    expect(page.locator(".guard-row")).to_have_count(100)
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
    verify(len(set(states)) == 20 and len(states) == 20, "missing or repeated browser state")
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

