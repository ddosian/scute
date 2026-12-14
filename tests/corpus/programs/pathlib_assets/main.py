"""Plan an offline asset deployment with PurePosixPath.

Paths are parsed, rewritten and regrouped into a build manifest. No filesystem
queries are used; everything is derived from PurePosixPath metadata.
"""

import json
from pathlib import PurePosixPath

SOURCES = [
    "assets/raw/js/app.js",
    "assets/raw/js/vendor.js",
    "assets/raw/css/site.css",
    "assets/raw/img/logo.png",
    "assets/raw/img/icon.svg",
    "assets/raw/docs/readme.md",
    "assets/raw/js/app.js",
    "assets/raw/data/config.json",
]

ROOT = PurePosixPath("assets/raw")
BUILD = PurePosixPath("/srv/www/build")

files = []
PREFIX = "assets/raw/"
for source in SOURCES:
    files.append(PurePosixPath(source[len(PREFIX):]))

print("root parts:", ROOT.parts)
print("build absolute:", BUILD.is_absolute(), "root absolute:", ROOT.is_absolute())
print("relative count:", len(files))
for path in files:
    print(f"  {path.as_posix()} -> name={path.name} stem={path.stem} suffix={path.suffix} parent={path.parent.as_posix()}")

by_suffix = {}
for path in files:
    suffix = path.suffix
    if suffix not in by_suffix:
        by_suffix[suffix] = []
    by_suffix[suffix].append(path.name)
print("by suffix:")
for suffix in sorted(by_suffix):
    print(f"  {suffix}: {sorted(by_suffix[suffix])}")

manifest_entries = []
seen = {}
for path in files:
    destination = BUILD / path
    entry = {
        "source": (ROOT / path).as_posix(),
        "destination": destination.as_posix(),
        "directory": destination.parent.as_posix(),
        "name": destination.name,
    }
    if destination.as_posix() in seen:
        print("duplicate destination:", destination.as_posix())
    seen[destination.as_posix()] = True
    if path.suffix == ".css":
        entry["destination"] = destination.with_suffix(".min.css").as_posix()
    elif path.suffix == ".js":
        entry["destination"] = destination.with_stem(path.stem + ".bundle").as_posix()
    manifest_entries.append(entry)

print("manifest entries:", len(manifest_entries))
print("unique destinations:", len(seen))

renamed = PurePosixPath("/etc/scute/conf.ini")
print("renamed:", renamed.with_name("settings.toml").as_posix())
print("suffix swap:", renamed.with_suffix(".json").as_posix())
print("stems:", renamed.stem, PurePosixPath("archive.gz").stem, PurePosixPath("archive.gz").suffixes)
print("parents:", [parent.as_posix() for parent in PurePosixPath("assets/raw/js/app.js").parents])
print("anchor/drive/root:", PurePosixPath("/a/b").anchor, PurePosixPath("/a/b").drive, PurePosixPath("/a/b").root)
print("equality:", PurePosixPath("a//b/./c") == PurePosixPath("a/b/c"))
print("joinpath:", PurePosixPath("a").joinpath("b", "c").as_posix())

manifest = {
    "root": ROOT.as_posix(),
    "build": BUILD.as_posix(),
    "count": len(manifest_entries),
    "assets": manifest_entries,
}
encoded = json.dumps(manifest, sort_keys=True)
print("manifest size:", len(encoded))
print("directories:", sorted(set(entry["directory"] for entry in manifest_entries)))
for entry in manifest_entries:
    if entry["source"] != entry["destination"]:
        print("rewritten:", entry["source"], "=>", entry["destination"])
