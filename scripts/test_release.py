import unittest
from datetime import datetime, timezone
from release import version_info


class Versions(unittest.TestCase):
    def info(self, ref):
        return version_info(ref, datetime(2026, 12, 17, tzinfo=timezone.utc), "abcdef012345", "42")

    def test_channels(self):
        self.assertEqual(self.info("dev"), ("v1.2.0-dev.20261217.42+abcdef0", "dev"))
        self.assertEqual(self.info("v1.1.0"), ("v1.1.0", "stable"))
        self.assertEqual(self.info("v1.2.0-preview.3"), ("v1.2.0-preview.3", "preview"))

    def test_reject_ambiguous_tags(self):
        for tag in ("1.1.0", "v1.01.0", "v1.2.0-preview.01", "v1.1.0.1", "v1.2.0-dev.1", "v1.2.0-preview.0"):
            with self.subTest(tag=tag), self.assertRaises(ValueError):
                self.info(tag)
