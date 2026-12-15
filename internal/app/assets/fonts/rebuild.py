"""Rebuild the bundled fonts from verified upstream files, offline."""

import hashlib
import io
import json
from pathlib import Path
import sys
import tarfile

from fontTools import subset
from fontTools.varLib.instancer import instantiateVariableFont
from fontTools.ttLib import TTFont

OUT = Path(__file__).resolve().parent
ROOT = OUT.parents[3]
SOURCE = Path(sys.argv[1])
DIGESTS = {
    "lato-400.ttf": "d636e4683231f931eda222d588e944d082bfd3bdba02f928bee461c0f185b251",
    "lato-500.ttf": "d3ac182a6833e005745dd75679fbad081c0b12535df4e93ad8ed57817a31a338",
    "lato-600.ttf": "71b8b7decbe75a881ed267be539d402bd1e9420b799658aada4e0d1bd5af803c",
    "lato.txt": "19e7e97ffc31e58fa0e54919b8189b2ddcc6fd75539f387e2822b107b6a51423",
    "ibm-plex-mono.ttf": "6a3412f058c7d8dfd9170c41e85ade48e5156ecb89356110ca57a0a27734af46",
    "inter.ttf": "29160a80ff49ddcab2c97711247e08b1fab27a484a329ce8b813d820dc559031",
    "inter.txt": "5b9321a4298cfeb6b34354164a1c3afc3db114569984c502b9b35d988fd58c57",
    "jetbrains-mono.ttf": "48715a42ec242c21e9f02692891e147d022299a52e48d5e413e1a942193ffeda",
    "jetbrains-mono.txt": "b2fe5e8987594e9ffd1d2ca52a2f5d73eb8335243893c5d6254b5ad69269591d",
    "noto-sc.ttf": "a3041811a78c361b1de50f953c805e0244951c21c5bd412f7232ef0d899af0da",
    "noto-sc.txt": "1c05c68c34f9708415aada51f17e1b0092d2cea709bf4a94cd38114f9e73d7d9",
    "plex-sans-kr.tgz": "d351afb104446fe1b877144a36f10b3c05ea675de187b573c35a73023c5f9ae5",
    "plex-sans-arabic.tgz": "71ad7bc2d0cacebb1dfa7065603dfa0287b2b90c7c56023344e1da82b1766ddb",
}


def verified(filename):
    data = (SOURCE / filename).read_bytes()
    if hashlib.sha256(data).hexdigest() != DIGESTS[filename]:
        raise ValueError(f"Unexpected file: {filename}")
    return data


def license_file(data, target):
    lines = data.decode().splitlines()
    (OUT / target).write_bytes(("\n".join(x.rstrip() for x in lines).strip() + "\n").encode())


def save(font, filename):
    font.flavor = None
    font.recalcTimestamp = False
    font.save(OUT / filename)


def variable_face(family):
    license_file(verified(family + ".txt"), f"OFL-{family}.txt")
    return TTFont(io.BytesIO(verified(family + ".ttf")), recalcTimestamp=False)


def static_face(font, weight):
    axes = {axis.axisTag: axis.defaultValue for axis in font["fvar"].axes}
    axes["wght"] = weight
    return instantiateVariableFont(font, axes, updateFontNames=True)


def rename(font, family, style):
    # Keep license records and give each static face a unique PostScript
    # name. The upstream variable CJK font defaults to the Thin instance.
    names = font["name"]
    names.names = [n for n in names.names if n.nameID in (0, 5, 8, 9, 11, 12, 13, 14)]
    postscript = family.replace(" ", "") + "-" + style
    for key, value in {
        1: family, 2: style, 3: postscript, 4: family + " " + style,
        6: postscript, 16: family, 17: style,
    }.items():
        names.setName(value, key, 3, 1, 1033)


latin = variable_face("inter")
for weight in [400, 500, 600]:
    save(static_face(latin, weight), f"inter-{weight}.ttf")
for weight in [400, 500, 600]:
    file = f"lato-{weight}.ttf"
    (OUT / file).write_bytes(verified(file))
license_file(verified("lato.txt"), "OFL-lato.txt")
(OUT / "ibm-plex-mono-400.ttf").write_bytes(verified("ibm-plex-mono.ttf"))
mono = variable_face("jetbrains-mono")
save(static_face(mono, 400), "jetbrains-mono-400.ttf")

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

catalog = ROOT / "internal/locale"
messages = "".join("".join(json.loads(path.read_text()).values()) for path in catalog.glob("*/*.json"))
wanted = {ord(c) for c in messages if ord(c) > 127} | cjk
# Subset before instancing to keep peak memory bounded. Keep Chinese
# punctuation, but do not compete with the primary Latin or code face.
chinese = variable_face("noto-sc")
options = subset.Options()
options.drop_tables += ["BASE", "vhea", "vmtx", "VORG", "GPOS", "GSUB"]
builder = subset.Subsetter(options=options)
builder.populate(unicodes=wanted - set(latin.getBestCmap()))
builder.subset(chinese)
for weight, style in [(400, "Regular"), (500, "Medium")]:
    face = static_face(chinese, weight)
    rename(face, "Woody Noto SC", style)
    save(face, f"noto-sc-{weight}.ttf")

covered = set(latin.getBestCmap()) | set(chinese.getBestCmap())
for script in ["KR", "Arabic"]:
    package = "plex-sans-" + script.lower()
    folder = "" if script == "Arabic" else "hinted/"
    with tarfile.open(fileobj=io.BytesIO(verified(package + ".tgz"))) as tar:
        path = f"package/fonts/complete/woff/{folder}IBMPlexSans{script}-Regular.woff"
        font = TTFont(io.BytesIO(tar.extractfile(path).read()))
        license_file(tar.extractfile("package/LICENSE.txt").read(), "OFL-Plex.txt")
    options = subset.Options()
    options.name_IDs = ["*"]
    options.name_languages = ["*"]
    options.layout_features = ["*"] if script == "Arabic" else []
    options.drop_tables += ["BASE", "vhea", "vmtx", "meta"]
    if script != "Arabic":
        options.drop_tables += ["GPOS", "GSUB"]
    builder = subset.Subsetter(options=options)
    chars = wanted - covered
    if script == "Arabic":
        chars.update(range(0x600, 0x700))
    builder.populate(unicodes=chars)
    builder.subset(font)
    covered.update(font.getBestCmap())
    rename(font, "Woody Sans " + script, "Regular")
    save(font, f"woody-{script.lower()}-400.ttf")

missing = sorted({c for c in messages if ord(c) >= 32 and ord(c) not in covered})
if missing:
    raise ValueError("Missing UI glyphs: " + "".join(missing))
