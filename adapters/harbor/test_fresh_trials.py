"""Official Harbor serialization of unsupported trial contexts (no agent/model run)."""
import hashlib
import json
import os
import subprocess
import tempfile
import unittest
from datetime import UTC, datetime, timedelta
from pathlib import Path
from uuid import UUID

from harbor.models.trial.config import TrialConfig
from harbor.models.trial.result import TrialResult


class FreshTrialTests(unittest.TestCase):
    def test_derived_trial_is_not_an_independent_repeat(self):
        tool = os.environ.get("ATTRACTOR_STUDY_TEST_BINARY")
        if not tool:
            self.skipTest("set ATTRACTOR_STUDY_TEST_BINARY to exercise real Go CLI")
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            checksum = hashlib.sha256(b"synthetic-input").hexdigest()
            plan = {
                "schema": 1, "dataset": "synthetic", "revision": "v1",
                "mode": "same-model", "model": "openai/synthetic", "effort": "high",
                "environment_sha256": "a" * 64, "cost_basis": "unavailable",
                "repetitions": 2, "wall_ms": 60000, "token_cap": 1000,
                "baseline": {"id": "pi", "revision": "1.12.0"},
                "candidate": {"id": "attractor", "revision": "v1"},
                "tasks": [{"id": "one", "input_sha256": checksum, "grader_sha256": "b" * 64}],
            }
            planfile = root / "plan.json"
            planfile.write_text(json.dumps(plan))
            def bench(op, *args):
                return json.loads(subprocess.check_output(
                    [tool, "benchmark", op, "-store", root / "records", *args],
                    cwd=root, timeout=30))
            sealed = bench("seal", "-input", planfile)["plan"]
            first = UUID("12345678-0000-4000-8000-000000000001")
            original = {
                "task": {"path": root / "one"}, "trial_name": "synthetic",
                "agent": {"name": "pi", "model_name": "openai/synthetic"},
                "environment": {"type": "docker"},
            }
            now = datetime(2026, 1, 1, tzinfo=UTC)

            def observation(num, changes, seconds):
                cfg = TrialConfig.model_validate({**original, **changes})
                result = TrialResult(
                    id=UUID(int=first.int + num - 1), task_name="one",
                    task_checksum=checksum, trial_name=cfg.trial_name,
                    trial_uri=(root / f"trial-{num}").as_uri(), config=cfg,
                    task_id=cfg.task.get_task_id(), started_at=now,
                    finished_at=now + timedelta(seconds=seconds),
                    agent_info={"name": "pi", "version": "1.12.0",
                                "model_info": {"provider": "openai", "name": "synthetic"}},
                    agent_result={"n_input_tokens": 90, "n_output_tokens": 10,
                                  "cost_usd": 0.01,
                                  "model_usage": {"openai/synthetic": {
                                      "n_input_tokens": 90, "n_output_tokens": 10}}},
                    verifier_environment_mode="separate",
                    verifier_result={"rewards": {"reward": 1}},
                )
                path = root / f"result-{num}.json"
                path.write_text(result.model_dump_json())
                row = bench("import-harbor", "-id", sealed, "-input", path,
                            "-arm", "pi", "-repeat", "1" if num == 1 else "2")
                # Never execute Harbor, an agent or a model. Values are synthetic.
                return row

            fresh = observation(1, {}, 10)
            derived = observation(2, {
                "source_trial": {"action": "regrade", "type": "hub", "trial_id": first},
            }, 1)
            self.assertEqual(fresh["outcome"], "pass")
            self.assertNotEqual(fresh["run_id"], derived["run_id"])
            self.assertNotEqual(fresh["source_sha256"], derived["source_sha256"])
            journal = root / "rows.jsonl"
            journal.write_text("".join(json.dumps(r) + "\n" for r in [fresh, derived]))
            report = bench("report", "-id", sealed, "-trials", journal)
            print(json.dumps({"synthetic_only": True, "fresh": fresh["outcome"],
                              "regrade": derived["outcome"],
                              "passed": report["baseline"]["passed"],
                              "unknown": report["baseline"]["unknown"],
                              "wall_ms": report["baseline"]["wall_ms"],
                              "agent_tokens": report["baseline"]["agent_tokens"],
                              "model_calls": 0}))
            self.assertEqual(derived["outcome"], "unverified")
            self.assertEqual(derived["evidence_gap"], "harbor-regrade")
            for metric in ("wall_ms", "agent_tokens", "agent_reported_cost_micro_usd"):
                self.assertNotIn(metric, derived)
            self.assertEqual(report["baseline"]["passed"], 1)
            self.assertEqual(report["baseline"]["unknown"], 1)
            self.assertEqual(report["baseline"]["wall_ms"], {"known_slots": 1, "known_sum": 10000})
            self.assertEqual(report["baseline"]["agent_tokens"], {"known_slots": 1, "known_sum": 100})
            variants = [
                ("harbor-loaded-trajectory",
                 {"agent": {**original["agent"], "load_trajectory": str(root / "old.json")}}),
                ("harbor-simulated-user", {"user_agent": {
                    "name": "claude-code", "model_name": "anthropic/other-synthetic",
                    "bridge": {"kind": "acp"},
                }}),
                ("harbor-install-only", {"install_only": True}),
                ("harbor-verifier-disabled", {"verifier": {"disable": True}}),
            ]
            for num, (gap, change) in enumerate(variants, 3):
                with self.subTest(gap=gap):
                    observed = observation(num, change, 1)
                    self.assertEqual(observed["outcome"], "unverified")
                    self.assertEqual(observed["evidence_gap"], gap)
                    self.assertEqual(observed["task"], "one")
                    self.assertEqual(observed["repeat"], 2)
                    for metric in ("wall_ms", "agent_tokens", "agent_reported_cost_micro_usd"):
                        self.assertNotIn(metric, observed)
            # Explicit invalid fields must not be silently treated as omitted defaults.
            raw = json.loads((root / "result-1.json").read_text())
            invalid = [
                None, [], {"schema_version": 2}, {"schema_version": None},
                {"install_only": None}, {"agent": None}, {"verifier": None},
                {"verifier": {"disable": None}},
                {"source_trial": {"action": "unknown"}},
                {"SOURCE_TRIAL": {"action": "regrade"}},
                {"agent": {"LOAD_TRAJECTORY": "old.json"}},
            ]
            invalid_path = root / "invalid.json"
            for config in invalid:
                with self.subTest(invalid=config):
                    invalid_path.write_text(json.dumps({**raw, "config": config}))
                    proc = subprocess.run(
                        [tool, "benchmark", "import-harbor", "-store", root / "records",
                         "-id", sealed, "-input", invalid_path, "-arm", "pi", "-repeat", "2"],
                        cwd=root, timeout=30, capture_output=True)
                    self.assertNotEqual(proc.returncode, 0)
                    self.assertEqual(proc.stdout, b"")
            # Retain historical import support: omission is not attestation,
            # and genuine Pydantic records above retain nullable options.
            raw.pop("config")
            invalid_path.write_text(json.dumps(raw))
            legacy = bench("import-harbor", "-id", sealed, "-input", invalid_path,
                           "-arm", "pi", "-repeat", "1")
            self.assertEqual(legacy["outcome"], "pass")
            print(json.dumps({"synthetic_only": True, "incompatible_configs": len(variants),
                              "invalid_configs_rejected": len(invalid), "model_calls": 0}))


if __name__ == "__main__":
    unittest.main()
