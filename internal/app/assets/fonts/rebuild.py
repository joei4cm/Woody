"""Rebuild the bundled fonts from checked npm tarballs, offline."""

import hashlib
import io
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
for weight, style in [(400, "Regular"), (500, "Medium")]:
    source = read("plex-sans-sc", f"fonts/complete/woff/hinted/IBMPlexSansSC-{style}.woff")
    font = TTFont(io.BytesIO(source))
    options = subset.Options()
    options.name_IDs = ["*"]
    options.name_languages = ["*"]
    options.layout_features = []
    options.drop_tables += ["BASE", "vhea", "vmtx", "meta", "GPOS", "GSUB"]
    builder = subset.Subsetter(options=options)
    builder.populate(unicodes=cjk)
    builder.subset(font)
    names = font["name"]
    names.names = [n for n in names.names if n.nameID in (0, 5, 8, 9, 11, 12, 13, 14)]
    for key, value in {
        1: "Woody Sans SC", 2: style, 3: "WoodySansSC-" + style,
        4: "Woody Sans SC " + style, 6: "WoodySansSC-" + style,
        16: "Woody Sans SC", 17: style,
    }.items():
        names.setName(value, key, 3, 1, 1033)
    save(font, f"woody-sc-{weight}.ttf")
