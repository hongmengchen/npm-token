"""Extend the pinned SDK's verified archive without duplicating its native launcher."""
import json
import sys
import zipfile
from pathlib import Path

root = Path(__file__).resolve().parent
dest = Path(sys.argv[1]) / "npm-token-plugin.zip"
with zipfile.ZipFile(dest) as archive:
    files = {name: archive.read(name) for name in archive.namelist()}
manifest = json.loads(files["plugin.json"])
assert manifest["id"] == "npm-token" and manifest["protocol"] == 1
manifest["contributes"]["background"] = True
manifest["contributes"]["events"] = ["assistant"]
manifest["contributes"]["commands"].append("doctor")
files["plugin.json"] = json.dumps(manifest, ensure_ascii=False, indent=2).encode()
for name in ("cli", "backend"):
    files["sdk-" + name + ".cjs"] = files[name + ".cjs"]
    files[name + ".cjs"] = (root / (name + ".cjs")).read_text(encoding="utf8").encode()
files["reminders.cjs"] = (root / "reminders.cjs").read_text(encoding="utf8").encode()
with zipfile.ZipFile(dest, "w") as archive:
    for name, data in sorted(files.items()):
        archive.writestr(zipfile.ZipInfo(name), data, compress_type=zipfile.ZIP_DEFLATED)
