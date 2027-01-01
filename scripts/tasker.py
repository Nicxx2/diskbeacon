"""Generate the optional, unconfigured Tasker project from reviewed actions only."""
from pathlib import Path
import xml.etree.ElementTree as ET

DEST = Path(__file__).resolve().parents[1] / "extras/ntfy_Sound_Manager.prj.xml"
STAMP = 1767225600000
INTENT = "io.heckel.ntfy.MESSAGE_RECEIVED"

# No user input is substituted into code. Tasker supplies lowercase locals.
# The same parser handles preview, saving, incoming events and the timer.
CORE = r"""
function routes() {
  var text = global("NsRoutes");
  if (!text || text === "%NsRoutes") return [];
  var items = JSON.parse(text);
  if (!Array.isArray(items) || items.length > 16) throw Error("Invalid settings");
  return items;
}
function server(s) {
  var m = /^(https?:\/\/[A-Za-z0-9.-]+(?::[0-9]{1,5})?)(\/[A-Za-z0-9._~/-]*)?$/.exec(String(s));
  if (!m || m[0] !== s || s.length > 256 || /\/\.\.?(\/|$)/.test(s)) return "";
  return m[1].toLowerCase() + (m[2] || "").replace(/\/+$/, "");
}
function validFile(s) {
  return typeof s === "string" && s.length <= 384 &&
    !/[\x00-\x1f%:\\]/.test(s) && !/(^|\/)\.\.?(\/|$)/.test(s) &&
    /\.(mp3|wav|ogg|m4a|flac|aac)$/i.test(s);
}
function sound(route) {
  if (route.sound === "1" || route.sound === "2") return route.sound;
  if (route.sound === "3" && validFile(route.file)) {
    setLocal("nsfile", route.file);
    return "3";
  }
  return "0";
}
"""
RECEIVE = CORE + r"""
var nsplay = (function() {
  if (typeof topic !== "string" || typeof base_url !== "string" ||
      typeof muted_str === "undefined" || String(muted_str) !== "false") return "0";
  var origin = server(base_url);
  if (!origin || !/^[a-zA-Z0-9_-]{1,64}$/.test(topic)) return "0";
  var match = routes().filter(function(r) {
    return r.base === origin && r.topics.indexOf(topic) >= 0;
  });
  if (match.length !== 1) return "0";
  var r = match[0], now = new Date(), minute = now.getHours()*60+now.getMinutes();
  if (r.quiet !== "1" && (minute < 490 || minute >= 1320)) {
    if (r.quiet === "3") {
      var due = new Date(now);
      if (minute >= 1320) due.setDate(due.getDate()+1);
      due.setHours(8,10,0,0);
      setGlobal("NsDue", String(due.getTime()));
    }
    return "0";
  }
  var index = routes().findIndex(function(row){return row.name === r.name;});
  var state = global("NsRecent");
  var recent = JSON.parse(!state || state === "%NsRecent" ? "{}" : state);
  var last = recent[index] || {}, stamp = typeof time === "undefined" ? "" : String(time);
  if (now.getTime() >= last.at && now.getTime()-last.at < 5000) return "0";
  if (stamp && last.stamp === stamp && last.topic === r.topics.indexOf(topic)) return "0";
  recent[index] = {at:now.getTime(), stamp:/^\d{1,12}$/.test(stamp) ? stamp : "", topic:r.topics.indexOf(topic)};
  setGlobal("NsRecent", JSON.stringify(recent));
  return sound(r);
})();
"""
MORNING = r"""
var nsplay = (function() {
  var now = new Date(), due = Number(global("NsDue"));
  if (now.getHours() !== 8 || now.getMinutes() < 10 || now.getMinutes() > 19 ||
      !due || now.getTime() < due || now.getTime()-due >= 600000) return "0";
  setGlobal("NsDue", "0");
  return "1";
})();
"""
MENU = CORE + r"""
var nsmenu = ["0   Add a group"].concat(routes().map(function(r,i) {
  return (i+1)+"   "+r.name+" ("+r.topics.length+")";
})).join("\n");
"""
SELECT = CORE + r"""
var nsok = "0", nsbase = "https://ntfy.sh", nsname = "Alerts", nslist = " ", nsquiet = "2", nsmode = "1";
var nsidx = String(input).trim(), nsold = routes()[Number(nsidx)-1];
if (nsidx === "0" && routes().length < 16) nsok = "1";
if (/^[1-9][0-9]?$/.test(nsidx) && nsold) {
  nsok="1"; nsbase=nsold.base; nsname=nsold.name; nslist=nsold.topics.join(",");
  nsquiet=nsold.quiet; nsmode=nsold.sound;
}
"""
PREVIEW = CORE + r"""
var nsplay = "0", nsok = "0", nssummary = "", nschange = "";
(function() {
  var items = routes(), idx = Number(nsidx)-1;
  if (String(nsmode) === "6" && items[idx]) {
    nssummary = "Remove "+items[idx].name+"?";
    items.splice(idx,1);
  } else {
    var entry = {name:String(nsname).trim(), base:server(String(nsbase).trim()),
      topics:String(nslist).split(",").map(function(s){ return s.trim(); }),
      quiet:String(nsquiet), sound:String(nsmode), file:""};
    if (!/^[a-zA-Z0-9 _.-]{1,32}$/.test(entry.name) || !entry.base ||
        !/^[123]$/.test(entry.quiet) || !/^[1234]$/.test(entry.sound) ||
        entry.topics.length > 16 || entry.topics.some(function(t,i) {
          return !/^[a-zA-Z0-9_-]{1,64}$/.test(t) || entry.topics.indexOf(t)!==i;
        })) return;
    if (items.some(function(r,i) {
      return i!==idx && (r.name===entry.name || (r.base===entry.base &&
        entry.topics.some(function(t){return r.topics.indexOf(t)>=0;})));
    })) return;
    if (entry.sound==="3" || entry.sound==="4") {
      if (typeof nsfile==="undefined" || !validFile(String(nsfile))) return;
      entry.sound="3"; entry.file=String(nsfile);
    }
    if (idx<0) items.push(entry); else items[idx]=entry;
    nsplay=sound(entry);
    nssummary=entry.name+" · "+entry.topics.length+" topic(s) · "+
      ["","any time","quiet nights","morning reminder"][Number(entry.quiet)];
  }
  nschange=JSON.stringify(items);
  nsok="1";
})();
"""
SAVE = r"""
if (String(input).trim() === "SAVE" && String(nsok) === "1") {
  setGlobal("NsRoutes",nschange);
  setGlobal("NsRecent","{}");
  setGlobal("NsDue","0");
  flash("Sound groups saved");
} else flash("No changes saved");
"""


def node(parent, tag, value=None, **attrs):
    child = ET.SubElement(parent, tag, attrs)
    if value is not None:
        child.text = str(value)
    return child


def action(task, code, *args):
    a = node(task, "Action", sr="act"+str(len(task.findall("Action"))), ve="7")
    node(a, "code", code)
    for i, value in enumerate(args):
        sr = "arg"+str(i)
        if isinstance(value, int):
            node(a, "Int", sr=sr, val=str(value))
        elif value is None:
            vals = node(node(a, "Bundle", sr=sr), "Vals", sr="val")
            key = "net.dinglisch.android.tasker.RELEVANT_VARIABLES"
            item = "_array_"+key+"0"
            node(vals, key, f'<StringArray sr=""><{item}>%input\nInput\nSelection</{item}></StringArray>')
            node(vals, key+"-type", "[Ljava.lang.String;")
        else:
            node(a, "Str", value, sr=sr, ve="3")
    return a


def script(t, code):
    action(t, 129, code.strip(), "", 1, 15)


def condition(t, left, right):
    group = node(action(t, 37), "ConditionList", sr="if")
    c = node(group, "Condition", sr="c0", ve="3")
    node(c, "lhs", "%"+left)
    node(c, "op", 0)
    node(c, "rhs", right)


def ask(t, title, prompt, default="", variable=""):
    action(t, 360, None, title, prompt, default, 120, "", 0, 0, "")
    if variable:
        action(t, 547, "%"+variable, "%input", 0, 0, 0, 3, 0)


def stop_invalid(t, text):
    condition(t, "nsok", "0")
    script(t, 'flash("'+text+'");')
    action(t, 137, 0, "")
    action(t, 38)


def play(t):
    for option, frequency in (("1", 660), ("2", 980)):
        condition(t, "nsplay", option)
        action(t, 171, frequency, 220, 40, 3, "")
        action(t, 38)
    condition(t, "nsplay", "3")
    action(t, 445, "%nsfile", 0, 0, 3, 1)
    action(t, 38)


def configure(t):
    script(t, MENU)
    ask(t, "Sound groups", "%nsmenu", "0")
    script(t, SELECT)
    stop_invalid(t, "Choose a listed number. Maximum 16 groups.")
    ask(t, "Sound", "1 Soft • 2 Bright • 3 Pick a file • 4 Enter a file path • 6 Remove this group", "%nsmode", "nsmode")
    condition(t, "nsmode", "6")
    # Only an existing group can be removed.
    condition(t, "nsidx", "0")
    action(t, 137, 0, "")
    action(t, 38)
    action(t, 43)
    ask(t, "Group name", "Use a short, unique label.", "%nsname", "nsname")
    ask(t, "Server", "Enter the base URL without a topic or credentials.", "%nsbase", "nsbase")
    ask(t, "Topics", "One or more exact names, separated by commas.", "%nslist", "nslist")
    ask(t, "When to play", "1 Any time • 2 Quiet from 22:00 to 08:10 • 3 Quiet with one morning beep. Preview plays now.", "%nsquiet", "nsquiet")
    condition(t, "nsmode", "3")
    action(t, 390, None, "File", "Choose a short sound", "", "", 120)
    action(t, 547, "%nsfile", "%input", 0, 0, 0, 3, 0)
    action(t, 38)
    condition(t, "nsmode", "4")
    ask(t, "Local audio", "Enter the path to a short sound file.", "", "nsfile")
    action(t, 38)
    action(t, 38)
    script(t, PREVIEW)
    stop_invalid(t, "Check the name, server, topics and sound. Each server and topic can belong to one group.")
    play(t)
    ask(t, "Confirm changes", "%nssummary\nType SAVE to confirm. Saving clears pending reminders.")
    script(t, SAVE)


def build():
    root = ET.Element("TaskerData", sr="", dvi="1", tv="6.7.9")
    for number, name in [(401, "ntfy • Topic sound"), (402, "ntfy • Morning reminder")]:
        p = node(root, "Profile", sr=f"prof{number}", ve="2")
        for tag, value in (("cdate", STAMP), ("edate", STAMP), ("flags", 10), ("id", number),
                           ("limit", "true"), ("mid0", number+10), ("nme", name)):
            node(p, tag, value)
        if number == 401:
            event = node(p, "Event", sr="con0", ve="2")
            node(event, "code", 599)
            node(event, "pri", 0)
            node(event, "Str", INTENT, sr="arg0", ve="3")
            for i in (1, 2):
                node(event, "Int", sr=f"arg{i}", val="0")
            for i in (3, 4):
                node(event, "Str", sr=f"arg{i}", ve="3")
        else:
            timer = node(p, "Time", sr="con0")
            for tag, value in (("fh", 8), ("fm", 10), ("th", 8), ("tm", 10)):
                node(timer, tag, value)
    proj = node(root, "Project", sr="proj0", ve="2")
    for tag, value in (("cdate", STAMP), ("id", "35e0973a-199d-4312-a257-89e814d85615"),
                       ("mdate", STAMP), ("name", "ntfy Sounds"), ("pids", "401,402"), ("tids", "411,412,413")):
        node(proj, tag, value)
    for number, name, logic in [(411, "ntfy Route Sound", RECEIVE), (412, "ntfy Morning Beep", MORNING),
                                (413, "Manage ntfy Sounds", None)]:
        task = node(root, "Task", sr=f"task{number}")
        for tag, value in (("cdate", STAMP), ("edate", STAMP), ("id", number), ("nme", name), ("pri", 6)):
            node(task, tag, value)
        if logic:
            script(task, logic)
            play(task)
        else:
            configure(task)
    ET.indent(root, space="\t")
    return ET.tostring(root, encoding="utf-8") + b"\n"


if __name__ == "__main__":
    DEST.write_bytes(build())
