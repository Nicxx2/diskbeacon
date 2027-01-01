"""Offline checks for the optional phone project. No notification service or phone."""
import json
from pathlib import Path
import shutil
import subprocess
import unittest
import xml.etree.ElementTree as ET

from scripts import tasker


class TaskerProjectTests(unittest.TestCase):
    def test_tasker_project(self):
        raw = tasker.DEST.read_bytes()
        self.assertEqual(raw, tasker.build())
        root = ET.fromstring(raw)
        self.assertEqual(len(root.findall("Project")), 1)
        self.assertEqual(len(root.findall("Profile")), 2)
        self.assertEqual(len(root.findall(".//Event")), 1)
        self.assertEqual(root.findtext(".//Event/Str"), tasker.INTENT)
        self.assertEqual([x.text for x in root.find(".//Time")], ["8", "10"]*2)
        self.assertFalse(root.findall(".//Variable"))
        for e in root.iter():
            if "sr" in e.attrib:
                self.assertEqual(next(iter(e.attrib)), "sr")
        tasks = {t.findtext("id") for t in root.findall("Task")}
        self.assertEqual(set(root.findtext("Project/tids").split(",")), tasks)
        for p in root.findall("Profile"):
            self.assertIn(p.findtext("mid0"), tasks)
            self.assertEqual(p.findtext("flags"), "10")
        for t in root.findall("Task"):
            depth = 0
            self.assertTrue(t.findall("Action"))
            for i, a in enumerate(t.findall("Action")):
                self.assertEqual(a.get("sr"), "act"+str(i))
                c = int(a.findtext("code"))
                self.assertIn(c, {37, 38, 43, 129, 137, 171, 360, 390, 445, 547})
                depth += (c == 37) - (c == 38)
                self.assertGreaterEqual(depth, 0)
            self.assertEqual(depth, 0)

    def test_tasker_routing(self):
        code = {name: getattr(tasker, name) for name in ("MENU", "SELECT", "PREVIEW", "SAVE", "RECEIVE", "MORNING")}
        harness = r"""
const assert = require("node:assert/strict"), vm = require("node:vm");
const vars = {};
function run(name,fields={},hours=12,mins=0,day=10) {
  class Clock extends Date {
    constructor(...args){ super(...(args.length?args:[2026,1,day,hours,mins])); }
  }
  const env = {Date:Clock, global:k=>vars[k], setGlobal:(k,v)=>vars[k]=v,
    setLocal:(k,v)=>env[k]=v, flash:()=>{}, ...fields};
  vm.runInNewContext(code[name],env,{timeout:2000});
  return env;
}
const msg = {topic:"storage-a",base_url:"https://ntfy.sh",muted_str:"false",time:"1"};
const route = {nsname:"Storage",nsbase:msg.base_url,nslist:"storage-a,storage-b",nsidx:"0",nsquiet:"3",nsmode:"2"};
const event = (changes={},...clock)=>run("RECEIVE",{...msg,...changes},...clock).nsplay;
assert.equal(event(),"0");
assert.equal(run("SELECT",{input:"0"}).nsok,"1");
assert.equal(run("SELECT",{input:"1"}).nsok,"0");
const draft=run("PREVIEW",route);
assert.equal(draft.nsplay,"2");
run("SAVE",{...draft,input:"CANCEL"});
assert.equal(vars.NsRoutes,undefined);
run("SAVE",{...draft,input:"SAVE"});
assert.match(run("MENU").nsmenu,/Storage/);
assert.equal(run("SELECT",{input:"1"}).nslist,route.nslist);
for (const change of [{topic:"Storage-a"},{topic:"storage-a-extra"},{base_url:"https://example.invalid"},
 {muted_str:"true"},{muted_str:undefined},{topic:undefined},{base_url:undefined}]) assert.equal(event(change),"0");
assert.equal(event(),"2");
assert.equal(event(),"0");
assert.equal(event({topic:"storage-b",time:"2"},12,1),"2");
for (const invalid of [{nslist:"a,a"},{nslist:"a,*"},{nslist:"x,"},{nsbase:msg.base_url.replace("://","://user@")},
  {nslist:"storage-b",nsname:"Other"},{nsmode:"4",nsfile:"https://example.invalid/file.wav"}]) {
  assert.equal(run("PREVIEW",{...route,...invalid}).nsok,"0");
}
const other = run("PREVIEW",{...route,nsbase:"https://example.invalid",nsname:"Second",nsmode:"3",nsfile:"Sounds/test.wav"});
run("SAVE",{...other,input:"SAVE"});
assert.equal(event({base_url:"https://example.invalid/"}),"3");
assert.equal(event({},21,59),"2");
assert.equal(event({time:"3"},22,0),"0");
assert.equal(event({time:"4"},8,9,11),"0");
assert.equal(run("MORNING",{},8,10,11).nsplay,"1");
assert.equal(run("MORNING",{},8,10,11).nsplay,"0");
assert.equal(event({time:"5"},8,10,11),"2");
assert.equal(event({time:"6"},23,59,11),"0");
assert.equal(run("MORNING",{},8,10,13).nsplay,"0");
const remove=run("PREVIEW",{nsidx:"1",nsmode:"6"});
run("SAVE",{...remove,input:"SAVE"});
assert.equal(event(),"0");
"""
        node = shutil.which("node")
        if not node:
            import playwright
            node = Path(playwright.__file__).parent / "driver/node"
        subprocess.run([node, "-"], text=True, input="const code="+json.dumps(code)+";\n"+harness, check=True)
