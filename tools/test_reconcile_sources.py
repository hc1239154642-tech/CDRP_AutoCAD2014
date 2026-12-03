from __future__ import annotations
import tempfile
import unittest
from pathlib import Path
from reconcile_sources import git_blob_sha, reconcile


class ReconcileTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.source = self.root / "candidate" / "source"
        self.source.mkdir(parents=True)
        same = b"same bytes\n"
        canonical = b"canonical version\n"
        self.manifest = {
            "repo": "owner/repo", "branch": "main", "commit": "a" * 40, "tree": "b" * 40,
            "entries": [
                {"path": "source/same.txt", "git_blob_sha": git_blob_sha(same), "size": len(same)},
                {"path": "source/changed.txt", "git_blob_sha": git_blob_sha(canonical), "size": len(canonical)},
                {"path": "source/missing.txt", "git_blob_sha": git_blob_sha(canonical), "size": len(canonical)},
            ],
        }
        (self.source / "same.txt").write_bytes(same)
        (self.source / "changed.txt").write_bytes(b"candidate version\n")
        (self.source / "new.txt").write_bytes(b"candidate only\n")

    def tearDown(self):
        self.tmp.cleanup()

    def test_classifies_identical_changed_missing_and_added(self):
        result = reconcile(self.root / "candidate", self.manifest)
        status = {row["path"]: row["status"] for row in result["rows"]}
        self.assertEqual(status["source/same.txt"], "IDENTICAL")
        self.assertEqual(status["source/changed.txt"], "CHANGED_CONFLICT")
        self.assertEqual(status["source/missing.txt"], "MISSING_IN_CANDIDATE")
        self.assertEqual(status["source/new.txt"], "CANDIDATE_ONLY")

    def test_symlink_is_reported_without_following(self):
        target = self.root / "outside.txt"
        target.write_text("do not read", encoding="utf-8")
        link = self.source / "linked.txt"
        try:
            link.symlink_to(target)
        except (OSError, NotImplementedError):
            self.skipTest("symlink creation unavailable")
        result = reconcile(self.root / "candidate", self.manifest)
        self.assertIn("source/linked.txt", result["unsafe_symlinks"])
        self.assertNotIn("source/linked.txt", [row["path"] for row in result["rows"]])

    def test_rejects_manifest_path_traversal(self):
        bad = dict(self.manifest)
        bad["entries"] = [{"path": "source/../escape", "git_blob_sha": "a" * 40}]
        with self.assertRaises(ValueError):
            reconcile(self.root / "candidate", bad)


if __name__ == "__main__":
    unittest.main()
