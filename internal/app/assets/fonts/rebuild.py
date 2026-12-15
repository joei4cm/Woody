"""Rebuild the bundled fonts from checked npm tarballs, offline."""

import hashlib
import io
import json
from pathlib import Path
import sys
import tarfile

from fontTools import subset
from fontTools.ttLib import TTFont

OUT = Path(__file__).resolve().parent
ROOT = OUT.parents[3]
SOURCE = Path(sys.argv[1])
DIGESTS = {
    "geist": "2315972575fe4ed398c4fa01bd554dcf97b07df42c5c70c9d28b725fcb7da97f",
    "geist-mono": "4fbaf9c8cd31ef75f439ed69aac6a224936920343dd99acc517618622fee75a2",
    "plex-sans-sc": "4805ae31af4b1dc68d80fd619de202b69cf1f18548a0c3a3e97286148a349131",
    "plex-sans-tc": "2eaa0217e9a77c074b005fc03b8c086bcb4cc75adc11a6176fb23dd5c79a773b",
    "plex-sans-kr": "d351afb104446fe1b877144a36f10b3c05ea675de187b573c35a73023c5f9ae5",
    "plex-sans-jp": "051484321fcffecc69c3d608b739c5fe0f558b0fd1de7958d96ca360d161de7f",
    "plex-sans-arabic": "71ad7bc2d0cacebb1dfa7065603dfa0287b2b90c7c56023344e1da82b1766ddb",
}


def read(package, path):
    archive = SOURCE / f"{package}.tgz"
    if hashlib.sha256(archive.read_bytes()).hexdigest() != DIGESTS[package]:
        raise ValueError(f"Unexpected tarball for {package}")
    with tarfile.open(archive) as tar:
        return tar.extractfile("package/" + path).read()


def save(font, filename):
    font.flavor = None
    font.recalcTimestamp = False
    font.save(OUT / filename)


def license_file(package, path, target):
    lines = read(package, path).decode().splitlines()
    (OUT / target).write_bytes(("\n".join(x.rstrip() for x in lines).strip() + "\n").encode())


for family, weights in [("geist", [400, 600]), ("geist-mono", [400])]:
    for weight in weights:
        source = read(family, f"files/{family}-latin-{weight}-normal.woff")
        save(TTFont(io.BytesIO(source)), f"{family}-{weight}.ttf")

license_file("geist", "LICENSE", "OFL-Geist.txt")
license_file("geist-mono", "LICENSE", "OFL-GeistMono.txt")
license_file("plex-sans-sc", "LICENSE.txt", "OFL-SC.txt")

for script in ["latin-ext", "vietnamese", "cyrillic"]:
    data = read("geist", f"files/geist-{script}-400-normal.woff")
    save(TTFont(io.BytesIO(data)), f"geist-{script}-400.ttf")

cjk = {
    ord(c)
    for a in range(0xA1, 0xF8)
    for b in range(0xA1, 0xFF)
    for c in bytes([a, b]).decode("gb2312", errors="ignore")
}
for directory in ["internal", "cmd"]:
    for path in (ROOT / directory).rglob("*.go"):
        cjk.update(ord(c) for c in path.read_text(encoding="utf-8") if ord(c) > 127)
cjk.update(range(0x3000, 0x3040))
cjk.update(range(0xFF01, 0xFF60))

catalog = ROOT / "internal/locale/catalog"
messages = "".join("".join(json.loads(path.read_text()).values()) for path in catalog.glob("*.json"))
wanted = {ord(c) for c in messages if ord(c) > 127} | cjk
covered = set()
for script, weight, style in [
    ("SC", 400, "Regular"), ("SC", 500, "Medium"), ("TC", 400, "Regular"),
    ("JP", 400, "Regular"), ("KR", 400, "Regular"), ("Arabic", 400, "Regular"),
]:
    folder = "" if script == "Arabic" else "hinted/"
    source = read("plex-sans-" + script.lower(),
                  f"fonts/complete/woff/{folder}IBMPlexSans{script}-{style}.woff")
    font = TTFont(io.BytesIO(source))
    options = subset.Options()
    options.name_IDs = ["*"]
    options.name_languages = ["*"]
    options.layout_features = ["*"] if script == "Arabic" else []
    options.drop_tables += ["BASE", "vhea", "vmtx", "meta"]
    if script != "Arabic":
        options.drop_tables += ["GPOS", "GSUB"]
    builder = subset.Subsetter(options=options)
    chars = wanted if script == "SC" else wanted - covered
    if script == "Arabic":
        chars.update(range(0x600, 0x700))
    builder.populate(unicodes=chars)
    builder.subset(font)
    covered.update(font.getBestCmap())
    names = font["name"]
    names.names = [n for n in names.names if n.nameID in (0, 5, 8, 9, 11, 12, 13, 14)]
    for key, value in {
        1: f"Woody Sans {script}", 2: style, 3: f"WoodySans{script}-" + style,
        4: f"Woody Sans {script} " + style, 6: f"WoodySans{script}-" + style,
        16: f"Woody Sans {script}", 17: style,
    }.items():
        names.setName(value, key, 3, 1, 1033)
    save(font, f"woody-{script.lower()}-{weight}.ttf")

for path in OUT.glob("geist-*.ttf"):
    covered.update(TTFont(path).getBestCmap())
missing = sorted({c for c in messages if ord(c) >= 32 and ord(c) not in covered})
if missing:
    print("Requires system fallback:", "".join(missing))
