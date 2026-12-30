"""AC-07. Local tests do not invoke Docker or production services."""
import io
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import backup as b


class BackupTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.path = Path(tmp.name).resolve() / "fresh"

    def test_byte_cap_counts_previous_files_and_does_not_publish(self):
        with self.assertRaisesRegex(ValueError, "limit"):
            b._write(self.path, io.BytesIO(b"abc"), 2)
        self.assertFalse(self.path.exists())

    def test_existing_file_is_never_overwritten(self):
        self.path.write_bytes(b"keep")
        with self.assertRaises(FileExistsError):
            b._write(self.path, io.BytesIO(b"abc"), 5000)
        self.assertEqual(self.path.read_bytes(), b"keep")

    def test_reject_same_target_disk_before_export(self):
        with patch.object(b, "BACKUPS", self.path.parent), patch.object(b, "TARGET", self.path.parent):
            with self.assertRaisesRegex(ValueError, "device"):
                b.create(self.path, 2**20)
        self.assertFalse(self.path.exists())

    def test_archive_is_private_and_checked(self):
        content = b"a" * 12345
        meta = b._write(self.path, io.BytesIO(content), len(content))
        self.assertEqual(meta, b._readback(self.path))
        self.assertEqual(self.path.stat().st_mode & 0o777, 0o600)
        self.path.write_bytes(content[:-2])
        self.assertNotEqual(meta, b._readback(self.path))
        os.chmod(self.path, 0o644)
        with self.assertRaisesRegex(ValueError, "permissions"):
            b._readback(self.path)

    def test_different_snapshot_and_missing_index(self):
        toc = []
        for table, idx in b.TABLES.items():
            toc += [f"1; 1259 1 TABLE market_ingest {table} quantlab",
                    f"2; 0 1 TABLE DATA market_ingest {table} quantlab",
                    f"3; 2606 1 CONSTRAINT market_ingest {table} {table}_pkey quantlab",
                    f"4; 1259 1 INDEX market_ingest {idx} quantlab"]
        b._check_toc("\n".join(toc), False)
        with self.assertRaisesRegex(ValueError, "index"):
            b._check_toc("\n".join(toc[:-1]), False)
        with self.assertRaisesRegex(ValueError, "snapshot"):
            b._check_digest("abc", {"snapshot": "def", "rows": 2, "hash": "a" * 64},
                            "2:321", (2, "a" * 64))

    def test_corrupt_decoded_copy(self):
        proof = {"snapshot": "abc", "rows": 2, "hash": "a" * 64}
        for invalid in [(1, "a" * 64), (2, "b" * 64)]:
            with self.assertRaisesRegex(ValueError, "content"):
                b._check_digest("abc", proof, "2:321", invalid)


if __name__ == "__main__":
    unittest.main()
