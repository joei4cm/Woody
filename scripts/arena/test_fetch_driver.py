"""Exercise the installer against an in-memory registry response."""
import base64
import hashlib
import io
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

import fetch_driver


class DriverInstall(unittest.TestCase):
    def test_integrity_before_extraction(self):
        raw = io.BytesIO()
        with tarfile.open(fileobj=raw, mode='w:gz') as tar:
            for name in ('package/postinstall', 'package/bin/codex'):
                info = tarfile.TarInfo(name)
                content = name.encode()
                info.size = len(content)
                tar.addfile(info, io.BytesIO(content))
        data = raw.getvalue()
        pin = base64.b64encode(hashlib.sha512(data).digest()).decode()
        with tempfile.TemporaryDirectory() as tmp, \
                patch.object(fetch_driver.platform, 'machine', return_value='amd64'), \
                patch.dict(fetch_driver.PACKAGES, {('codex', 'x64'): ('local', pin)}), \
                patch.object(fetch_driver.urllib.request, 'urlopen',
                             side_effect=[io.BytesIO(data + b'!'), io.BytesIO(data)]) as request:
            dest = Path(tmp) / 'driver'
            with self.assertRaisesRegex(ValueError, 'digest mismatch'):
                fetch_driver.download('codex', dest)
            self.assertFalse(dest.exists())
            fetch_driver.download('codex', dest)
            self.assertEqual(dest.read_bytes(), b'package/bin/codex')
            self.assertEqual(list(Path(tmp).iterdir()), [dest])
            with self.assertRaises(KeyError):
                fetch_driver.download('unknown', dest)
            self.assertEqual(request.call_count, 2)
