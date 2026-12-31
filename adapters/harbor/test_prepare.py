import shutil
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import prepare


class PrepareTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.task = self.root / "palette-fixture"
        shutil.copytree(prepare.ROOT / "fixture", self.task)
        subprocess_catalog = ('[dataset]\nname="terminal-bench/terminal-bench-2-1"\n'
                              '[[tasks]]\nname="terminal-bench/palette-fixture"\n')
        (self.task / "task.toml").write_text((self.task / "task.toml").read_text().replace(
            "attractor/palette-fixture", "terminal-bench/palette-fixture"))
        package = prepare.describe_task(self.task)["package_digest"]
        raw = (subprocess_catalog + 'digest="' + package + '"\n').encode()
        (self.root / "dataset.toml").write_bytes(raw)
        for obj in [patch.dict(prepare.SELECTION, {"palette-fixture": package[7:]}, clear=True),
                    patch.object(prepare, "CATALOG", prepare.digest(raw))]:
            obj.start()
            self.addCleanup(obj.stop)

    def read(self):
        return prepare.prepare(["palette-fixture"], self.root)

    def test_real_harbor_digests_and_missing(self):
        got = self.read()
        t = got["tasks"][0]
        self.assertEqual(got["benchmark_tasks"][0]["input_sha256"], t["trial_checksum"])
        self.assertNotEqual(t["trial_checksum"], t["package_digest"][7:])
        self.assertEqual(t["verifier_mode"], "separate")
        self.assertFalse(got["comparison_ready"])
        shutil.rmtree(self.task)
        got = self.read()
        self.assertEqual(got["tasks"][0]["status"], "missing-local-task")
        self.assertIsNone(got["benchmark_tasks"])
        self.assertIsNone(got["all_verifiers_configured_separate"])

    def test_parent_components_are_not_mistaken_for_missing_grader_files(self):
        sibling = self.root / "sibling"
        sibling.mkdir()
        alias = sibling / ".."
        self.assertEqual(prepare.prepare(["palette-fixture"], alias)["benchmark_tasks"],
                         self.read()["benchmark_tasks"])

    def test_reject_tampered_catalog_and_task(self):
        p = self.root / "dataset.toml"
        raw = p.read_bytes()
        p.write_bytes(raw + b"\n")
        with self.assertRaisesRegex(ValueError, "catalog|dataset.toml"):
            self.read()
        p.write_bytes(raw)
        (self.task / "instruction.md").write_text("changed")
        with self.assertRaisesRegex(ValueError, "digest"):
            self.read()

    def test_reject_link_and_unreviewed_or_duplicate_selector(self):
        (self.task / "tests/leak").symlink_to(self.root / "dataset.toml")
        with self.assertRaisesRegex(ValueError, "symlink"):
            self.read()
        for selection in ([], ["unreviewed"], ["palette-fixture"] * 2):
            with self.assertRaisesRegex(ValueError, "selection"):
                prepare.prepare(selection, self.root)

    def test_print_only_never_ready(self):
        got = prepare.prepare(["palette-fixture"])
        self.assertFalse(got["comparison_ready"] or got["catalog_verified"])
        self.assertIsNone(got["benchmark_tasks"])
        self.assertEqual(got["tasks"][0]["print_config_argv"][-1], "--print-config")
        self.assertEqual(got["model_trials_started"], 0)


if __name__ == "__main__":
    unittest.main()
