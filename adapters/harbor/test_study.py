import hashlib
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import prepare
import study


def spec(comparison="pi-v-omp"):
    return {
        **{k: "a" * 64 for k in study.HASHES},
        "candidate_profile_sha256": "b" * 64,
        "schema": 1, "model": "openai/gpt-5.4", "model_revision": "declared-revision",
        "effort": "high", "comparison": comparison,
        "candidate_revision": "19.9.1" if comparison == "pi-v-omp" else "a" * 40,
        "repetitions": 3, "wall_ms": 60000, "token_cap": 10000, "call_cap": 20,
    }


def verified_fixture():
    # Not upstream task bytes. The actual on-disk catalog path is tested by
    # test_prepare.py; this fixture probes draft generation and config mapping.
    tasks = [
        {"name": "terminal-bench/" + short, "task_ref": "terminal-bench/" + short + "@sha256:" + pin,
         "package_digest": "sha256:" + pin, "trial_checksum": str(i + 1) * 64,
         "verifier_files_sha256": "a" * 64, "status": "local-bytes-verified", "verifier_mode": "shared"}
        for i, (short, pin) in enumerate(sorted(prepare.SELECTION.items()))]
    return {"catalog_verified": True, "local_task_bytes_verified": True, "all_verifiers_configured_separate": False,
            "catalog_sha256": prepare.CATALOG, "catalog_commit": prepare.COMMIT, "dataset": prepare.DATASET,
            "tasks": tasks,
            "benchmark_tasks": [{"id": r["name"], "input_sha256": r["trial_checksum"],
                                 "grader_sha256": r["verifier_files_sha256"]} for r in tasks]}


class StudyTests(unittest.TestCase):
    def draft(self, s=None):
        with patch.object(prepare, "prepare", return_value=verified_fixture()), patch.object(
            study, "verify_evidence", return_value={"fixture.json": "0" * 64}
        ):
            return study.draft(s or spec(), Path("/fixture"), list(prepare.SELECTION), Path("/evidence"))

    def test_frozen_denominator_and_scope(self):
        for compare in ("pi-v-omp", "pi-v-attractor"):
            s = spec(compare)
            d = self.draft(s)
            plan = d["benchmark_plan_draft"]
            self.assertEqual(plan["mode"], "same-model")
            self.assertFalse(d["comparison_ready"])
            self.assertIsNone(d["candidate_argv"])
            self.assertIsNone(d["cost"])
            self.assertEqual(d["model_calls_started"], 0)
            self.assertEqual(len(d["schedule"]), 18)
            self.assertEqual(len({(r["task"], r["repeat"], r["arm"]) for r in d["schedule"]}), 18)
            self.assertEqual({r["arm"] for r in d["schedule"]}, {plan["baseline"]["id"], plan["candidate"]["id"]})
            self.assertEqual(hashlib.sha256(d["environment_json"].encode()).hexdigest(),
                             plan["environment_sha256"])
            self.assertEqual(json.loads(d["environment_json"])["schedule"], d["schedule"])
            self.assertEqual(d, self.draft(s))
            self.assertIn("public-stock-graders-share-agent-environment", d["blockers"])
            self.assertLessEqual(abs(sum(x["arm"] == "pi" for x in d["schedule"][::2]) - 4.5), .5)
            self.assertIsNone(d["candidate_argv"])
            self.assertEqual(plan["model"], s["model"])

    def test_reject_bad_contract_and_missing_bytes(self):
        for key, value in [("model", "gpt-5.4"), ("model", "openai/-x"),
                           ("model", "openai/latest"), ("model_revision", "stable"),
                           ("model_revision", "gpt_latest"), ("model_revision", "gpt+latest"),
                           ("candidate_revision", "main"), ("candidate_revision", "19"),
                           ("candidate_revision", "1."+"2"*126+".3"),
                           ("repetitions", True), ("wall_ms", 0), ("token_cap", -1),
                           ("effort", "auto"), ("runner_manifest_sha256", ""), ("call_cap", False),
                           ("schema", True), ("candidate_profile_sha256", "a" * 64)]:
            s = spec()
            s[key] = value
            with self.subTest(key=key, value=value), self.assertRaises(ValueError):
                study.validate(s)
        with self.assertRaises(ValueError):
            study.validate(dict(spec(), secret="ignored"))
        fixture = verified_fixture()
        fixture["local_task_bytes_verified"] = False
        with patch.object(prepare, "prepare", return_value=fixture), patch.object(
            study, "verify_evidence", return_value={}
        ), self.assertRaisesRegex(ValueError, "bytes"):
            study.draft(spec(), Path("/unused"), list(prepare.SELECTION), Path("/evidence"))
        with tempfile.TemporaryDirectory() as temp:
            p = Path(temp) / "spec"
            p.write_text('{"schema": 1, "schema": 1}')
            with self.assertRaisesRegex(ValueError, "duplicate"):
                study.read_spec(p)

    def test_manifest_hashes_bind_real_files_without_echoing_content(self):
        s = spec()
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.assertRaisesRegex(ValueError, "missing", study.verify_evidence, s, root)
            for k in study.HASHES:
                p = root / (k.removesuffix("_sha256") + ".json")
                raw = b'{"marker":"only inside trusted file"}' + k.encode()
                p.write_bytes(raw)
                s[k] = hashlib.sha256(raw).hexdigest()
            d = study.verify_evidence(s, root)
            self.assertEqual(len(d), len(study.HASHES))
            self.assertNotIn("only inside trusted file", json.dumps(d))
            with patch.object(prepare, "prepare", return_value=verified_fixture()):
                draft = study.draft(s, Path("/unused"), list(prepare.SELECTION), root)
            self.assertEqual(json.loads(draft["environment_json"])["evidence_files"], d)
            p.write_bytes(b"changed")
            self.assertRaisesRegex(ValueError, "digest mismatch", study.verify_evidence, s, root)
            p.unlink()
            p.symlink_to(root / "nonexistent")
            self.assertRaisesRegex(ValueError, "missing", study.verify_evidence, s, root)

    def test_budget_and_identity_changes_break_commitment(self):
        base = self.draft()
        for key, v in [("model_revision", "other-revision"), ("wall_ms", 60001),
                       ("token_cap", 10001), ("effort", "max"), ("call_cap", 21),
                       ("runner_manifest_sha256", "d" * 64)]:
            s = spec()
            s[key] = v
            self.assertNotEqual(base["environment_sha256"], self.draft(s)["environment_sha256"])

    def test_plan_is_accepted_by_real_core_without_fabricated_observations(self):
        tool = os.environ.get("ATTRACTOR_STUDY_TEST_BINARY")
        if not tool:
            self.skipTest("set ATTRACTOR_STUDY_TEST_BINARY to exercise real Go CLI")
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            d = self.draft()
            plan = root / "plan.json"
            environment = root / "environment.json"
            observations = root / "observations.jsonl"
            plan.write_text(json.dumps(d["benchmark_plan_draft"]))
            environment.write_text(d["environment_json"])
            observations.write_text("")
            def bench(op, *args):
                return json.loads(subprocess.check_output([tool, "benchmark", op, "-store", root / "records", *args],
                                                          cwd=root, timeout=30))
            seal = bench("seal", "-input", plan)
            self.assertEqual(seal["trials"], 18)
            report = bench("report", "-id", seal["plan"], "-trials", observations)
            self.assertEqual(report["baseline"]["unknown"], 9)
            self.assertEqual(report["candidate"]["unknown"], 9)
            self.assertEqual(report["baseline"]["passed"], 0)
            self.assertEqual(report["candidate"]["passed"], 0)
            self.assertEqual(report["paired"]["delta_low"], -1)
            self.assertEqual(report["paired"]["delta_high"], 1)

    def test_real_harbor_preview_never_runs_agent(self):
        # Execute only the generated --print-config, in a fresh empty home.
        # This checks the real upstream parser, not a fake subprocess or paid call.
        harbor = Path(sys.executable).parent / "harbor"
        with tempfile.TemporaryDirectory() as tmp:
            env = {"HOME": tmp, "PATH": str(harbor.parent) + ":/usr/bin:/bin",
                   "NO_COLOR": "1", "TERM": "dumb", "LANG": "C.UTF-8"}
            d = self.draft()
            for t in d["benchmark_plan_draft"]["tasks"]:
                argv = d["baseline_preview_argv"][t["id"]]
                self.assertEqual(argv[-1], "--print-config")
                cfg = json.loads(subprocess.check_output([harbor, *argv[1:]], env=env, cwd=tmp,
                                                         timeout=30, text=True))
                self.assertEqual(cfg["n_samples"], 1)
                self.assertEqual(cfg["n_concurrent_trials"], 1)
                self.assertEqual(cfg["environment"]["type"], "docker")
                self.assertEqual(cfg["retry"]["max_retries"], 0)
                self.assertEqual(len(cfg["agents"]), 1)
                a = cfg["agents"][0]
                self.assertEqual(a["name"], "pi")
                self.assertEqual(a["model_name"], "openai/gpt-5.4")
                self.assertEqual(a["kwargs"]["version"], study.PI)
                self.assertEqual(a["kwargs"]["reasoning_effort"], "high")
                self.assertEqual(cfg["tasks"][0]["name"], t["id"])
                self.assertEqual(cfg["tasks"][0]["ref"], argv[3].split("@")[1])
            self.assertFalse((Path(tmp) / "jobs").exists())


if __name__ == "__main__":
    unittest.main()
