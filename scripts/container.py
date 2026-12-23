"""D01. Smoke-test a local image against disposable files with networking disabled."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import shutil
import tempfile
import time
import uuid

parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument("image")
parser.add_argument("--arm64-emulator",type=Path,help="Local static ARM64 user-mode emulator")
options=parser.parse_args()
image=options.image
emulator=options.arm64_emulator
if not __debug__:
    raise RuntimeError("Run container checks with Python assertions enabled")

def docker(*args,check=True,stdin=None):
    # No host binfmt registration. Only these test containers can see the
    # read-only emulator. Run the exact image binary and the ARM64 probe.
    if emulator and args[0] in ("run","create"):
        i=args.index(image)
        args=(*args[:i],"--platform","linux/arm64","--mount",
              f"type=bind,src={emulator.resolve(strict=True)},dst=/emulate,readonly",
              "--entrypoint","/emulate",image,"/diskbeacon",*(args[i+1:] or image_info["Config"]["Cmd"]))
    elif emulator and args[0]=="exec":
        args=(*args[:2],"/emulate",*args[2:])
    return subprocess.run(["docker",*args],input=stdin,capture_output=True,check=check,text=True,timeout=60)

image_info=json.loads(docker("image","inspect",image).stdout)[0]
assert image_info["Os"]=="linux" and image_info["Config"]["Entrypoint"]==["/diskbeacon"]
assert image_info["Config"]["Healthcheck"]["Test"]==["CMD","/diskbeacon","-health"]
if emulator:
    assert image_info["Architecture"]=="arm64"
print("Container architecture",image_info["Architecture"],"explicit emulator",bool(emulator))
with tempfile.TemporaryDirectory() as root:
    root=Path(root)
    if emulator:
        local=root/"emulator"
        shutil.copyfile(emulator,local)
        local.chmod(0o755)
        emulator=local
    config=root/"config.json"
    storage=root/"storage"
    state=root/"state"
    for folder in (state,storage):
        folder.mkdir(mode=0o700)
    config.write_text(json.dumps({"Server":"Fixture","Volumes":[
        {"ID":"test","Name":"test","Path":"/storage/data","RequireMount":True}]}))
    # Rootless Docker maps UID 0 to the host user. For a non-root test use
    # a private container volume in that case, with owner set by tmpfs.
    rootless="rootless" in docker("info","--format","{{json .SecurityOptions}}").stdout
    user="65532:65532" if rootless else f"{os.getuid()}:{os.getgid()}"
    assert not user.startswith("0:")
    config.chmod(0o644)
    storage.chmod(0o755)
    volume=["--tmpfs","/data:uid=65532,gid=65532,mode=0700"] if rootless else [
        "--mount",f"type=bind,src={state},dst=/data"]
    name="db-test-"+uuid.uuid4().hex
    cmd=["--name",name,"--network","none","--user",user,"--read-only","--cap-drop=ALL",
         "--security-opt=no-new-privileges:true","--mount",f"type=bind,src={config},dst=/config.json,readonly",
         "--mount",f"type=bind,src={storage},dst=/storage/data,readonly",*volume,image]
    created=docker("run","-d",*cmd,check=False)
    if created.returncode:
        docker("rm","-f",name,check=False)
        raise RuntimeError(created.stderr)
    try:
        for i in range(30):
            if docker("exec",name,"/diskbeacon","-health",check=False).returncode==0:
                break
            time.sleep(.2)
        else:
            raise RuntimeError(docker("logs",name).stderr)
        info=json.loads(docker("inspect",name).stdout)[0]
        assert info["HostConfig"]["ReadonlyRootfs"]
        assert info["Config"]["User"]==user
        assert any(m["Destination"]=="/storage/data" and not m["RW"] for m in info["Mounts"])
        docker("stop","--time=10",name)
        assert docker("inspect","--format","{{.State.ExitCode}}",name).stdout.strip()=="0"
        assert not list(storage.iterdir())
        if not rootless:
            assert (state/"diskbeacon.db").exists()
        print("D01 isolated container passed",user,"rootless",rootless)
    finally:
        docker("rm","-f",name)


    # D04. Resolve the real quick-start command. Never bind a host port or
    # read the operator's .env in this disposable test.
    compose_env=dict(os.environ,BEACON_STORAGE=str(storage),BEACON_SERVER="Test host",BEACON_DRIVE="Files")
    compose_cmd=["docker","compose","--env-file","/dev/null","-f","compose.yaml","config","--format","json"]
    svc=json.loads(subprocess.check_output(compose_cmd,env=compose_env))["services"]["diskbeacon"]
    assert svc["ports"][0]["host_ip"]=="127.0.0.1" and svc["read_only"]
    assert svc["cap_drop"]==["ALL"] and svc["security_opt"]==["no-new-privileges:true"]
    assert svc["command"]==["-single-volume","/storage/data","-server","Test host","-drive","Files",
                            "-data","/data/state","-listen","0.0.0.0:8787"]
    bind=next(m for m in svc["volumes"] if m["target"]=="/storage/data")
    assert bind["type"]=="bind" and bind["source"]==str(storage) and bind["read_only"]
    assert not bind.get("bind",{}).get("create_host_path",False)
    assert any(m["type"]=="volume" and m["target"]=="/data" for m in svc["volumes"])
    compose_env["BEACON_STORAGE"]=""
    assert subprocess.run(compose_cmd,capture_output=True,env=compose_env).returncode!=0
    probe=root/"probe"
    subprocess.run(["go","build","-buildvcs=false","-o",probe,"tests/testdata/containerprobe.go"],
                   env=dict(os.environ,CGO_ENABLED="0",GOARCH=image_info["Architecture"]),check=True)
    probe.chmod(0o755)
    vol="db-fixture-"+uuid.uuid4().hex
    docker("volume","create",vol)
    backup=root/"state.tar"
    restored=None
    try:
        initial=None
        for phase in ("observe","setup","login","recovered","restored"):
            name="db-quick-"+uuid.uuid4().hex
            try:
                if phase=="restored":
                    restored="db-restore-"+uuid.uuid4().hex
                    docker("volume","create",restored)
                docker("create","--name",name,"--network","none","--read-only","--cap-drop=ALL",
                       "--security-opt=no-new-privileges:true","--mount",f"type=volume,src={restored or vol},dst=/data",
                       "--mount",f"type=bind,src={probe},dst=/probe,readonly",
                       "--mount",f"type=bind,src={storage},dst=/storage/data,readonly",image,*svc["command"])
                if phase=="restored":
                    with backup.open("rb") as source:
                        subprocess.run(["docker","cp","-a","-",name+":/data"],stdin=source,check=True,timeout=30)
                docker("start",name)
                for i in range(30):
                    if docker("exec",name,"/diskbeacon","-health",check=False).returncode==0:
                        break
                    time.sleep(.2)
                else:
                    raise RuntimeError(docker("logs",name).stderr)
                assert docker("inspect","--format","{{.Config.User}}",name).stdout.strip()=="65532:65532"
                result=docker("exec",name,"/diskbeacon","-data","/data/state","-setup-code",check=False)
                if phase in ("login","recovered","restored"):
                    assert result.returncode!=0 and not result.stdout
                else:
                    code=result.stdout.strip()
                    assert result.returncode==0 and len(code)==64 and len(bytes.fromhex(code))==32
                    assert initial is None or initial==code
                    initial=code
                if phase!="observe":
                    response=docker("exec",name,"/probe",phase,check=False)
                    if response.returncode:
                        raise RuntimeError(response.stderr)
                log=docker("logs",name)
                assert initial not in log.stderr+log.stdout
                assert "disposable container test password" not in log.stderr+log.stdout
                assert "disposable replacement password" not in log.stderr+log.stdout
                docker("stop","--time=10",name)
                assert docker("inspect","--format","{{.State.ExitCode}}",name).stdout.strip()=="0"
                if phase=="login":
                    # D17. Only copy stopped state, never expose the tar on stdout.
                    with backup.open("xb") as target:
                        subprocess.run(["docker","cp","-a",name+":/data/state","-"],stdout=target,check=True,timeout=30)
                    assert backup.stat().st_size>0
                    for password,ok in (("too short",False), (initial,False), ("  disposable replacement password  ",True)):
                        result=docker("run","--rm","-i","--network","none","--read-only","--cap-drop=ALL",
                                      "--security-opt=no-new-privileges:true","--mount",f"type=volume,src={vol},dst=/data",
                                      image,"-data","/data/state","-reset-password-stdin",check=False,stdin=password+"\n")
                        assert (result.returncode==0)==ok and password not in result.stderr+result.stdout
                        assert "fixture" not in result.stderr+result.stdout
                assert not list(storage.iterdir())
            finally:
                docker("rm","-f",name,check=False)
        print("D04 single-drive Compose settings, named volume, setup, recreated login, live mount reading and log privacy passed")
        print("D17 stopped backup, offline reset and restore to a separate volume passed")
    finally:
        if restored:
            docker("volume","rm",restored)
        docker("volume","rm",vol)
