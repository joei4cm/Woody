import hashlib
from pathlib import Path
import tempfile
import unittest

from release import collect


class PreviewTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.build = Path(tmp.name)
        self.out = self.build / "release"
        self.out.mkdir()
        for arch in ("amd64", "arm64"):
            self.package("windows-" + arch, [
                "woody-ui-setup-" + arch + ".exe", "bullseye-setup-" + arch + ".exe", "woody-headless.exe"])
            self.package("linux-" + arch, [
                p + "-" + arch + ext for p in ("woody-ui", "bullseye")
                for ext in (".rpm", ".deb", ".tar.gz")] + ["woody-headless-linux-" + arch + ".tar.gz"])
        self.package("darwin-universal", ["woody-ui.dmg", "bullseye-mac.dmg", "woody-headless-mac.tar.gz"])
        self.package("ios-simulator", ["bullseye-simulator.zip", "bullseye-ios-arm64-unsigned.xcarchive.zip"])
        self.package("android-arm64", ["bullseye.apk", "bullseye.aab"])

    def package(self, target, names):
        for brand in ("Woody", "Bullseye"):
            files = [n for n in names if n.startswith(brand.lower())]
            if files:
                self.group(brand + "-" + target, files)

    def group(self, target, names):
        path = self.build / target
        path.mkdir()
        with (path / "SHA256SUMS").open("w") as manifest:
            for name in names:
                data = (target + "/" + name).encode()
                (path / name).write_bytes(data)
                marker = "*" if target.startswith("windows") else " "
                print(hashlib.sha256(data).hexdigest(), marker + name, file=manifest)

    def test_manifest(self):
        sums = collect(self.build, self.out)
        self.assertEqual(len(sums), 28)
        self.assertNotEqual(sums["woody-headless-windows-arm64.exe"], sums["woody-headless-windows-amd64.exe"])
        self.assertIn("bullseye-setup-arm64.exe", sums)
        for line in (self.out / "SHA256SUMS").read_text().splitlines():
            digest, file = line.split()
            self.assertEqual(sums[file], digest)

    def test_reject_mislabeled_client(self):
        path = self.build / "Woody-windows-amd64" / "SHA256SUMS"
        path.write_text(path.read_text().replace("woody-ui", "woody-companion"))
        with self.assertRaisesRegex(ValueError, "Unexpected package name"):
            collect(self.build, self.out)

    def test_bad_checksum(self):
        (self.build / "Bullseye-android-arm64/bullseye.apk").write_bytes(b"truncated")
        with self.assertRaisesRegex(ValueError, "Checksum"):
            collect(self.build, self.out)

    def test_missing_ios_archive(self):
        (self.build / "Bullseye-ios-simulator/SHA256SUMS").write_text("")
        with self.assertRaisesRegex(ValueError, "Incomplete"):
            collect(self.build, self.out)
