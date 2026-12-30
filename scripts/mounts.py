"""S10, S12, R06, R08, R09. Only new private Linux user and mount namespaces, no host privileges."""
import os
from pathlib import Path
import subprocess
import tempfile

with tempfile.TemporaryDirectory() as work, tempfile.TemporaryDirectory(dir="/tmp") as scope:
    probe = Path(work) / "probe"
    subprocess.run(["go", "test", "-c", "-tags=mountlab", "-o", probe, "./internal/beacon"],
                   check=True, env=dict(os.environ, CGO_ENABLED="0"))
    result = subprocess.run(["unshare", "--user", "--map-root-user", "--mount", "--propagation", "private",
                    probe, "-test.run=^TestS10DetachedBind$", "-test.v", "-test.timeout=30s"],
                   check=False, stdout=subprocess.PIPE, text=True, env=dict(os.environ, TMPDIR=scope, DISKBEACON_CONTAINER="1",
                                        ORIGINAL_NAMESPACE=os.readlink("/proc/self/ns/mnt")))
    print(result.stdout, end="")
    if (result.returncode or result.stdout.count("--- PASS: TestS10DetachedBind/F23NestedRoots (") != 1 or
            result.stdout.count("--- PASS: TestS10DetachedBind/F23NestedRoots/S80ShareBinds (") != 1 or
            "--- PASS: TestS10DetachedBind/S46SystemFile (" not in result.stdout or
             "S32 private mount selection, restart and replacement passed" not in result.stdout or
             "S22 private mount discovery, removal and replacement passed" not in result.stdout or "--- PASS: TestS10DetachedBind (" not in result.stdout or
            "--- PASS: TestS10DetachedBind/S12CapacityExhaustion (" not in result.stdout or
            "--- PASS: TestS10DetachedBind/R06Retention (" not in result.stdout or
            "--- PASS: TestS10DetachedBind/R08AnnualRetention (" not in result.stdout or
            "--- PASS: TestS10DetachedBind/R09RepeatedRecovery (" not in result.stdout):
        raise RuntimeError("The isolated mount test did not pass")
