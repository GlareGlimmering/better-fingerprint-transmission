"""Write and check the panel and BFT Core manifest from the pinned source."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys

directory, panel_version, panel_sha = sys.argv[1:]
directory = Path(directory).resolve()
pin = json.loads(Path("model/constant/hy2-pair.json").read_text(encoding="utf-8"))


def artifact(filename, version, commit):
    with (directory / filename).open("rb") as binary:
        digest = hashlib.file_digest(binary, "sha256").hexdigest()
    return {"version": version, "commit": commit, "sha256": digest}


kernel = artifact(pin["asset"], pin["version"], pin["commit"])
if kernel["sha256"] != pin["sha256"]:
    raise SystemExit("BFT Core differs from its source and artifact pin")
info = json.loads(subprocess.check_output([directory / pin["asset"], "version", "--json"]))
metadata = ("upstreamTag", "upstreamCommit", "accountConsistency", "accountBandwidth", "acmeDNSWorker", "udpRelay")
if "udpRelayClientAddr" in pin or "udpRelayClientAddr" in info:
    if pin.get("udpRelayClientAddr") != 1 or pin.get("udpRelay") != 1:
        raise SystemExit("Invalid mapped UDP relay capability in the Core pin")
    metadata += ("udpRelayClientAddr",)
if "udpRelayDNS" in pin or "udpRelayDNS" in info:
    if pin.get("udpRelayDNS") != 1 or pin.get("udpRelayClientAddr") != 1:
        raise SystemExit("Invalid DNS relay capability in the Core pin")
    metadata += ("udpRelayDNS",)
if any(info.get(key) != pin[key] for key in metadata + ("version", "commit")):
    raise SystemExit("BFT Core capabilities or source identity disagree with the pin")
pair = {
    "panel": artifact("h-ui-linux-amd64", panel_version, panel_sha),
    "kernel": kernel,
    "kernelAsset": pin["asset"],
    "os": "linux",
    "arch": "amd64",
    **{key: pin[key] for key in metadata},
}
(directory / "HY2-PAIR.json").write_text(json.dumps(pair, indent=2) + "\n", encoding="utf-8")
