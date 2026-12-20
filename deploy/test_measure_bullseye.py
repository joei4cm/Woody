import unittest
from unittest.mock import patch

import measure_bullseye as meter


class SampleTest(unittest.TestCase):
    def test_only_target_uid(self):
        report = "Estimated power use (mAh):\n  Uid u0a120: 35\n  Uid u0a12: 1.54 (cpu=1.2)"
        self.assertEqual(meter.power(report, 10012), 1.54)
        self.assertIsNone(meter.power(report, 10001))
        self.assertIsNone(meter.power("Permission denied", 10012))

    def test_restart_and_unavailable(self):
        start = dict(frames=10, janky=2, estimated_mah=3, pid=123)
        end = dict(frames=100, janky=8, estimated_mah=2, pid=456)
        self.assertTrue(all(v is None for v in meter.changes(start, end).values()))
        end.update(pid=123, estimated_mah=None)
        self.assertEqual(meter.changes(start, end), dict(frames=90, janky=6, estimated_mah=None))

    @patch.object(meter, "read")
    def test_metrics(self, read):
        read.side_effect = [
            "package:dev.woody.companion uid:10012",
            "Graphics info for pid 45 [dev.woody.companion]\nTotal frames rendered: 80\nJanky frames: 7",
            "TOTAL PSS: 124  TOTAL RSS: 150",
            "  1.1% 45/dev.woody.companion: 1% user",
            "Estimated power use (mAh):\nUid 10012: 0.5",
        ]
        self.assertEqual(meter.snapshot(), dict(pss_kib=124, rss_kib=150, cpu_percent_recent=1.1,
                                                frames=80, janky=7, estimated_mah=0.5, pid=45))
