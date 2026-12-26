"""A06-A08. Pinned, disposable clients. No host ports, external networks or live data."""
import os
from pathlib import Path
import subprocess
import tempfile
import time
import uuid

if not __debug__:
    raise RuntimeError("Run isolated client checks with assertions enabled")

QB="linuxserver/qbittorrent@sha256:46f4e80af074fa2ffc0214fe0b7d59384748cfb34685892a53b7a3c87407a333"
SAB="linuxserver/sabnzbd@sha256:9011bb04b95417fe6345e48c98f9880188f5825402623a0201d29d1c300eea67"
QB_NEW="linuxserver/qbittorrent@sha256:c9990949e968e99333f47f49da7d16e81ba6e1469c8c46807a65b984c9e8b6ff"
SAB_NEW="linuxserver/sabnzbd@sha256:374051b90f64d107f8658dcd9b9065c28826afe14562647214f45057e119fc04"
BASE="db-lab-"+uuid.uuid4().hex

def docker(*args,body=None,check=True,timeout=180):
    return subprocess.run(["docker",*args],input=body,capture_output=True,check=check,timeout=timeout)

def inside(name,command):
    return docker("exec",name,"sh","-c",command).stdout

def supervise(command):
    # Keep the disposable namespace alive during one real client restart.
    return f"""
{command} >/tmp/boot 2>&1 &
job=$!
echo "$job" >/tmp/client.pid
wait "$job"
touch /tmp/stopped
while [ ! -e /tmp/restart ]; do sleep 0.1; done
exec {command} >/tmp/boot2 2>&1
"""

def restart(q,s,kind,action):
    name=q if kind=="qb" else s
    if action=="stop":
        inside(name, """kill -TERM "$(cat /tmp/client.pid)" &&
            for i in $(seq 1 200); do [ -e /tmp/stopped ] && exit 0; sleep 0.1; done; exit 1""")
    else:
        inside(name,"touch /tmp/restart")
        port=9191 if kind=="qb" else 9292
        for _ in range(60):
            if docker("exec",s,"python3","-c",f'import socket;socket.create_connection(("127.0.0.1",{port}),1).close()',check=False).returncode==0:
                break
            time.sleep(.5)
        else:
            raise RuntimeError("Client failed to restart")
        if kind=="qb":
            key=inside(q,"awk '/temporary password/{print $NF}' /tmp/boot2")
            if not key.strip():
                raise RuntimeError("Expected new temporary credential")
            docker("exec","-i",s,"sh","-c","umask 077; cat >/tmp/qkey",body=key)
    inside(s,f"touch /tmp/{action}-{kind}")

def ready(q,s,split):
    for _ in range(60):
        qkey=inside(q,"awk '/temporary password/{print $NF}' /tmp/boot")
        if qkey.strip() and docker("exec",s,"sh","-c",
                """grep -q '^api_key = ' /tmp/sab.ini && python3 -c 'import socket;[socket.create_connection(("127.0.0.1",p),1).close() for p in (9191,9292)]'""",
                check=False).returncode==0:
            break
        time.sleep(.5)
    else:
        raise RuntimeError("Client fixtures did not initialise")
    docker("exec","-i",s,"sh","-c","umask 077; cat >/tmp/qkey; awk '/^api_key = /{print $NF}' /tmp/sab.ini >/tmp/skey",body=qkey)
    if split:
        inside(q, """set -eu
umask 077
url=http://127.0.0.1:9191/api/v2
pass=$(awk '/temporary password/{print $NF}' /tmp/boot)
curl -sf -c /tmp/session --data-urlencode "password=$pass" -d username=admin "$url/auth/login" >/dev/null
curl -sf -b /tmp/session --data-urlencode 'json={"temp_path_enabled":true,"temp_path":"/stage"}' "$url/app/setPreferences" >/dev/null
""")

def website(q,s,split):
    result = docker("exec","-e","DISKBEACON_ISOLATED=yes","-e",
                    "DISKBEACON_LAYOUT="+("split" if split else "single"),s,
                    "/tmp/clientlab","-test.run=^TestA44WebOffline$","-test.v","-test.timeout=60s",check=False)
    if result.returncode or result.stdout.count(b"--- PASS: TestA44WebOffline (") != 1:
        raise RuntimeError("Website client setup failed")
    print("A44 website setup and independent removal passed",flush=True)

def exercise(q,s,split):
    layout="split" if split else "single"
    proc=subprocess.Popen(["docker","exec","-e","DISKBEACON_ISOLATED=yes","-e","DISKBEACON_LAYOUT="+layout,s,"/tmp/clientlab",
                           "-test.run=^TestA06A07A08Offline$","-test.v","-test.timeout=180s"],
                          stdout=subprocess.PIPE,text=True)
    expected=["stop sab","start sab","stop qb","start qb"]
    passed=cleanup=private=False
    solo=set()
    try:
        for line in proc.stdout:
            print(line,end="",flush=True)
            if expected and line.strip()==expected[0]:
                action,kind=expected.pop(0).split()
                restart(q,s,kind,action)
            if "A36 sole connected client" in line:
                solo.add(line.split()[-1])
            if "A36 private recovery and repeated native pauses verified" in line:
                private=True
            if "--- PASS: TestA06A07A08Offline (" in line:
                passed=True
            if "--- PASS: TestA06A07A08Offline/A29ExclusionCleanup (" in line:
                cleanup=True
        if proc.wait(timeout=10) or not passed or not cleanup or not private or solo!={"qb","sab"} or expected:
            raise RuntimeError("Isolated client verification failed")
    finally:
        if proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=10)

def run(qb=QB,sab=SAB,split=False):
    print("qBittorrent", "5.0.4" if qb==QB else "5.1.4", "SABnzbd", "4.5.3" if sab==SAB else "4.5.5", "split" if split else "single",flush=True)
    q,s=BASE+"-q",BASE+"-s"
    with tempfile.TemporaryDirectory() as work:
        probe=Path(work)/"clientlab"
        subprocess.run(["go","test","-c","-tags=clientlab","-o",probe,"./internal/beacon"],
                       check=True,env=dict(os.environ,CGO_ENABLED="0"))
        probe.chmod(0o755)
        args=["--cap-drop=ALL","--security-opt=no-new-privileges:true","--entrypoint","sh","--tmpfs","/pool","--tmpfs","/stage"]
        # The second container joins the first container's loopback-only namespace.
        try:
            docker("run","-d","--name",q,"--network","none",*args,qb,"-c",
                   "mkdir -p /pool/data; dd if=/dev/zero of=/pool/data/seed.bin bs=1048576 count=1 2>/dev/null; export HOME=/tmp XDG_CONFIG_HOME=/tmp/.config; mkdir -p /tmp/.config/qBittorrent; printf '%s\\n' '[Preferences]' 'WebUI\\Address=127.0.0.1' >/tmp/.config/qBittorrent/qBittorrent.conf; "+supervise("qbittorrent-nox --confirm-legal-notice --webui-port=9191"))
            assert docker("inspect","--format","{{.HostConfig.NetworkMode}}",q).stdout.strip()==b"none"
            docker("run","-d","--name",s,"--network","container:"+q,*args,sab,"-c",
                   """umask 077
mkdir -p /pool/data/incomplete /pool/data/complete
export HOME=/tmp
printf '[misc]\\ndownload_dir = /pool/data/incomplete\\ncomplete_dir = /pool/data/complete\\ndirect_unpack = 0\\n[categories]\\n[[*]]\\nname = *\\ndir = ""\\npp = 0\\nscript = None\\npriority = 0\\n' >/tmp/sab.ini
""".replace("/pool/data/incomplete","/stage/incomplete" if split else "/pool/data/incomplete")+supervise("python3 /app/sabnzbd/SABnzbd.py -f /tmp/sab.ini -s 127.0.0.1:9292 -b 0"))
            docker("cp",str(probe),s+":/tmp/clientlab")
            ready(q,s,split)
            website(q,s,split)
            exercise(q,s,split)
        finally:
            for name in (s,q):
                docker("rm","-fv",name,check=False)

if __name__=="__main__":
    for qimage in (QB,QB_NEW):
        for simage in (SAB,SAB_NEW):
            for split in (False,True):
                run(qimage,simage,split)
