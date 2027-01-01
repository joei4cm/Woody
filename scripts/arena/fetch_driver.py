"""Image build helper. Fetch and verify a single CLI without npm install hooks."""
import base64
import hashlib
import platform
import shutil
import sys
import tarfile
import tempfile
import urllib.request

# npm registry dist.integrity, pinned alongside the checked driver protocol.
PACKAGES = {
    ("claude", "arm64"): (
        "https://registry.npmjs.org/@anthropic-ai/claude-code-linux-arm64/-/claude-code-linux-arm64-2.1.358.tgz",
        "Ygp6cwBQruDgABJMGuNqU9vzBke06TY2XnS6TWr+7LgQfiKSBwqrrTFmKCICdVQRZIw1+Z8OToxAMqvUq+caEg==",
    ),
    ("codex", "arm64"): (
        "https://registry.npmjs.org/@openai/codex/-/codex-0.180.0-linux-arm64.tgz",
        "8biBqj5XLrjfB1PKB5/WlZjKUGhQ8koRBVi5CIRwg97ZXlcd039vizJ3gOfr/3z/0sUaI+9Rx8GVEtS+fsQ5sA==",
    ),
    ("opencode", "arm64"): (
        "https://registry.npmjs.org/opencode-linux-arm64/-/opencode-linux-arm64-1.19.6.tgz",
        "WnlZe6BgxKMeauniWrfiKNSq2tkz4FGwAdsBMeN5WPwsxURVu6Qm2eQuv1SvmJYGEmNKxyVfX3m1worvcP+c9Q==",
    ),
    ("claude", "x64"): (
        "https://registry.npmjs.org/@anthropic-ai/claude-code-linux-x64/-/claude-code-linux-x64-2.1.358.tgz",
        "hJzq7K+oWwLZAe6VlpCAvk2WE3ZQKybzSveBE3a+9VD5ICQHkoc+J5wu1aiabJuTafMImHES9i9CQYI6LfF1KA==",
    ),
    ("codex", "x64"): (
        "https://registry.npmjs.org/@openai/codex/-/codex-0.180.0-linux-x64.tgz",
        "J4NDVus5omTCK+onN+a8KFUcXmP2ddc3FB/FPikrGQfIU5eJyMZ/5gu5bvp49+9pbbvx2YwO6VDMqmT+arcyQg==",
    ),
    ("opencode", "x64"): (
        "https://registry.npmjs.org/opencode-linux-x64/-/opencode-linux-x64-1.19.6.tgz",
        "SUQS023u46+2+wMUej1Cm8VSFpHUd2c6cO4m2r7suRaCgrdIjR1iXr7ebl31xb/gHzaYS65xnj1fxRqHpzhU1A==",
    ),
}


def download(name, destination):
    machine = platform.machine().lower()
    arch = {"amd64": "x64", "x86_64": "x64", "aarch64": "arm64"}.get(machine, machine)
    url, digest = PACKAGES[name, arch]
    with tempfile.TemporaryFile() as archive:
        with urllib.request.urlopen(url, timeout=90) as response:
            shutil.copyfileobj(response, archive)
        archive.seek(0)
        if hashlib.file_digest(archive, "sha512").digest() != base64.b64decode(digest):
            raise ValueError("Driver package digest mismatch")
        archive.seek(0)
        with tarfile.open(fileobj=archive, mode="r:gz") as package:
            (entry,) = [m for m in package if m.isfile() and m.name.endswith("/" + name)]
            with package.extractfile(entry) as executable, open(destination, "xb") as output:
                shutil.copyfileobj(executable, output)


if __name__ == "__main__":
    download(sys.argv[1], "/opt/driver")
