"""Build the standalone review page from the same UI and synthetic layout fixture."""
import base64
import json
from pathlib import Path
import sys

root=Path(__file__).resolve().parents[1]
sys.path.insert(0,str(root/"tests"))
from browser import fixture

web=root/"internal"/"beacon"/"web"
read=lambda name:(web/name).read_text()
html=read("index.html")
svg="data:image/svg+xml;base64,"+base64.b64encode((web/"icon.svg").read_bytes()).decode()
html=html.replace("/icon.svg",svg)
html=html.replace("<head>", """<head><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'">""")
html=html.replace('<link rel="stylesheet" href="/style.css" />',"<style>"+read("style.css")+
     "#logout,#entry{display:none!important}.sample{padding:9px 16px;text-align:center;background:#123d4c;color:#c5fff1;font-weight:600;font-size:13px}</style>")
html=html.replace('<script src="/app.js" defer></script>','').replace('<body>','<body><div class="sample">Offline preview · Sample readings and simulated actions · Reload to reset</div>')
js=read("app.js")
start=js.index("async function request(")
end=js.index("async function refresh(")
demo=fixture(dict(Version=(root/"VERSION").read_text().strip(),Volumes=[
    dict(ID=k,Rules=dict(Unit="%",Interval=30,Dwell=300,Critical=5,Warning=10,Recovery=12))
    for k in ("data","media","backup")],Connections=[],Scanning="",Degraded=False,Readonly=False))
adapter="""
const sample = %s;
const now=Date.now(),offset=now-new Date(sample.History.data.at(-1).Time);
function adjust(t){return new Date(+new Date(t)+offset).toISOString()}
for(const p of sample.History.data)p.Time=adjust(p.Time);
sample.Scans.data.At=adjust(sample.Scans.data.At);
sample.Scans.data.Compared=adjust(sample.Scans.data.Compared);
sample.Events[0].Time=adjust(sample.Events[0].Time);
for(const v of sample.Volumes)v.Good=new Date(now-8000).toISOString();
async function request(path,b){
 if(path==='dashboard')return sample;
 if(path==='providers')return ['ntfy','qb','sab'].map(Kind=>({Kind,URL:'sample.invalid',Volume:Kind==='ntfy'?'':'data'}));
 const v=sample.Volumes.find(x=>x.ID===b.ID);
 if(path==='rules'){
   const r=b.Rules;
   if(!(r.Critical>0&&r.Critical<r.Warning&&r.Warning<r.Recovery&&r.Recovery<=(r.Unit==='%%'?100:v.Total/1e9)))throw Error('Use ascending thresholds within capacity.');
   v.Rules=r;
   const available=r.Unit==='%%'?100*v.Available/v.Total:v.Available/1e9;
   v.State=available<=r.Critical?'Critical':available<=r.Warning?'Warning':'Normal';
   v.Reason=v.State==='Normal'?'':'Low available space';
 }
 if(path==='scan'){
   if(!sample.Scans[b.ID])sample.Scans[b.ID]={Folders:[{Name:'Archive/',Bytes:400e9,Previous:375e9}],Entries:541,Skipped:0,Compared:new Date(now-864e5).toISOString()};
   sample.Scans[b.ID].At=new Date().toISOString();
 }
 if(path==='connection'){
   if(b.Action==='disconnect')sample.Connections=sample.Connections.filter(l=>l.Kind!==b.ID);
   if(b.Action==='save')sample.Connections.push({Kind:b.ID,Status:'Simulated',PrivateRecovery:b.ID==='sab',Volume:b.ID==='ntfy'?'':'media',TempVolume:b.ID==='ntfy'?'':'data',BufferGB:b.ID==='ntfy'?0:8});
   if(b.ID!=='ntfy'&&['save','disconnect'].includes(b.Action)){
      sample.Protection=sample.Connections.some(l=>l.BufferGB)?{Checked:new Date().toISOString(),Modes:{},Rows:[],History:[],Message:"Simulated protection · select a mode for an example."}:null;
   }
   sample.Projection={Jobs:sample.Connections.filter(l=>l.Kind!=='ntfy').map(l=>({Name:l.Kind==='qb'?'Linux ISO':'Archive',Need:{'0':0},Decision:'review',Status:'Sample'}))};
 }
 if(path==='control'){
   const g=sample.Protection;
   const detach=r=>({...r,Waiting:false,Detached:true,Name:"Waiting item · "+r.Token.slice(0,10),
     Decision:"Needs file",Status:"Sample receipt",Reason:"Review the client and reattach the original after enabling Auto queue."});
   if(b.Action==='disable'){
     g.Modes={};
     g.Rows=g.Rows.filter(r=>r.Waiting||r.Detached).map(detach);
   }else if(b.Action==='demoAttach'){
     const item=g.Rows.find(r=>r.Detached&&r.Token===b.Token);
     if(item&&['managed','automatic'].includes(g.Modes[item.Kind]))Object.assign(item,{Detached:false,Waiting:true,
       Name:item.Kind==='qb'?'Archive collection':'Research dataset',Status:'In DiskBeacon',Decision:'Waiting',
       Reason:'Simulated · exceeds remaining budget'});
   }else if(b.Token)g.Rows=g.Rows.filter(r=>r.Token!==b.Token);
   else {
     const qb=b.Kind==='qb';
     g.Rows=g.Rows.filter(r=>r.Kind!==b.Kind||r.Waiting||r.Detached).map(r=>r.Kind===b.Kind?detach(r):r);
     if(b.Action==='monitor')delete g.Modes[b.Kind];
     else {
       g.Modes[b.Kind]=b.Action;
       const auto=b.Action==='automatic', preview=b.Action==='preview';
       if(!g.Rows.some(r=>r.Kind===b.Kind))g.Rows.push({Token:(qb?'a':'b').repeat(64),Kind:b.Kind,Name:qb?'Archive collection':'Research dataset',
         Need:150e9,Available:26e9,
         Parts:[{Role:'Temporary',Name:'Data NVMe',Need:75e9,Available:26e9},{Role:'Final',Name:'Media library',Need:75e9,Available:3012e9}],
         AutoResume:b.Action==='managed',Waiting:auto,CanExclude:!auto,Status:auto?'In DiskBeacon':'Sample job',
         Decision:auto?'Waiting':preview?'Would hold':'Held',Reason:"Simulated · exceeds remaining budget"});
     }
   }
   g.Message="Simulated only · no downloads or client requests.";
 }
 return true;
}
"""%json.dumps(demo)
js=js[:start]+adapter+js[end:]
js=js[:js.index("function pickDescriptor(")]+'async function pickDescriptor(kind,id){if(!id)return notice("Simulated only · sample jobs are already shown.");await request("control",{Action:"demoAttach",Token:id});await refresh(true);}\n'+js[js.index("async function controlAction("):]
js=js.replace("Test accepted by the server","Simulated test · No notification sent").replace("Server reachable.","Simulated connection.")
html=html.replace("</body>","<script>"+js+"</script></body>")
Path(sys.argv[1]).write_text(html)

