"""Default: schema/config smoke; --docker: two actual local Harbor control trials."""
import argparse
import json
import os
import subprocess
import sys
import tempfile
from datetime import UTC, datetime
from pathlib import Path

import prepare

FIXTURE = Path(__file__).resolve().parent / "fixture"
ARMS = {"nop": 0, "oracle": 1}
IMAGE = "debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c"


def require(ok, message):
    if not ok:
        raise ValueError(message)


def command(args, *, env, cwd, json_out=False, timeout=60):
    proc = subprocess.run(args, env=env, cwd=cwd, text=True, timeout=timeout,
                          stdout=subprocess.PIPE if json_out else sys.stderr, check=True)
    return json.loads(proc.stdout) if json_out else None


def fixture_result(path, arm, info):
    # Deliberately schema-generated, never presented as a completed trial.
    from harbor.models.trial.config import TrialConfig
    from harbor.models.trial.result import TrialResult
    cfg = TrialConfig.model_validate({"task": {"path": FIXTURE}, "trial_name": "fixture-" + arm,
                                      "agent": {"name": arm}, "environment": {"type": "docker"}})
    now = datetime.now(UTC)
    return TrialResult(task_name=info["name"], task_checksum=info["trial_checksum"],
                       trial_name=cfg.trial_name, trial_uri=path.as_uri(),
                       config=cfg, task_id=cfg.task.get_task_id(), started_at=now, finished_at=now,
                       agent_info={"name": arm, "version": "1.0.0"},
                       verifier_environment_mode="separate",
                       verifier_result={"rewards": {"reward": ARMS[arm]}}).model_dump_json()


def smoke(root, attractor, docker):
    prepare.check_version()
    from harbor.models.trial.result import TrialResult
    info = prepare.describe_task(FIXTURE)
    require(info["verifier_mode"] == "separate", "fixture verifier must be separate")
    harbor = Path(sys.executable).parent / "harbor"
    require(harbor.is_file(), "install the Harbor CLI in this interpreter's virtual environment")
    root = root.resolve()
    home = root / "home"
    home.mkdir()
    # No inherited provider, proxy, Docker-context or Harbor credentials/config.
    # PATH contains only trusted virtualenv/programs and system paths.
    env = {"HOME": str(home), "PATH": str(harbor.parent) + ":/usr/local/bin:/usr/bin:/bin",
           "PYTHONDONTWRITEBYTECODE": "1", "LANG": "C.UTF-8", "TERM": "dumb",
           "NO_COLOR": "1", "CI": "true"}
    if docker:
        # Explicit endpoint prevents a local-looking check against a remote Docker context.
        env["DOCKER_HOST"] = "unix:///var/run/docker.sock"
        command(["docker", "info", "--format", "{{.ServerVersion}}"], env=env, cwd=root)
    scope = "local-docker-controls" if docker else "schema-config-fixture"
    contract = {"scope": scope, "harbor": prepare.HARBOR, "base_image": IMAGE,
                "task": info, "model": None, "arms": ARMS}
    contract_raw = json.dumps(contract, sort_keys=True, separators=(",", ":")).encode()
    (root / "environment.json").write_bytes(contract_raw)
    plan = {"schema": 1, "dataset": "harbor-adapter-controls", "revision": "v1",
            "mode": "deterministic-fixture", "model": "no-inference", "effort": "none",
            "environment_sha256": prepare.digest(contract_raw), "cost_basis": "unavailable",
            "repetitions": 1, "wall_ms": 480000, "token_cap": 0,
            "baseline": {"id": "nop", "revision": "1.0.0"},
            "candidate": {"id": "oracle", "revision": "1.0.0"},
            "tasks": [{"id": info["name"], "input_sha256": info["trial_checksum"],
                       "grader_sha256": info["verifier_files_sha256"]}]}
    planfile = root / "plan.json"
    planfile.write_text(json.dumps(plan))
    def bench(op, *args):
        return command([attractor, "benchmark", op, "-store", root / "store", *args],
                       env=env, cwd=root, json_out=True)
    sealed = bench("seal", "-input", planfile)["plan"]
    rows = []
    for arm, reward in ARMS.items():
        jobname = "control-" + arm
        args = [harbor, "run", "-p", FIXTURE, "-a", arm, "-e", "docker",
                "--n-concurrent", "1", "--n-samples", "1", "--max-retries", "0",
                "--jobs-dir", root / "jobs", "--job-name", jobname]
        cfg = command(args + ["--print-config"], env=env, cwd=root, json_out=True)
        require(len(cfg["agents"]) == 1 and cfg["agents"][0]["name"] == arm
                and cfg["agents"][0]["model_name"] is None and cfg["environment"]["type"] == "docker"
                and not cfg.get("plugins") and cfg["retry"]["max_retries"] == 0
                and cfg["n_samples"] == cfg["n_concurrent_trials"] == 1, "unexpected control config")
        path = root / (arm + ".json")
        if docker:
            command(args, env=env, cwd=root, timeout=470)
            files = list((root / "jobs" / jobname).glob("*/result.json"))
            require(len(files) == 1, f"{arm}: Harbor did not produce exactly one trial result")
            path.write_bytes(files[0].read_bytes())
        else:
            path.write_text(fixture_result(path, arm, info))
        result = TrialResult.model_validate_json(path.read_bytes())
        require(not result.recorded_exceptions() and result.reward_valid
                and result.verifier_result.rewards == {"reward": reward}
                and result.agent_info.model_info is None
                and result.verifier_environment_mode.value == "separate",
                f"{arm}: expected genuine separate-verifier reward {reward} without exceptions")
        row = bench("import-harbor", "-id", sealed, "-input", path, "-arm", arm, "-repeat", "1")
        require(row["outcome"] == ("pass" if reward else "fail"), f"{arm}: unexpected projected outcome")
        rows.append(row)
    journal = root / "rows.jsonl"
    journal.write_text("".join(json.dumps(r) + "\n" for r in rows))
    report = bench("report", "-id", sealed, "-trials", journal)
    require(report["baseline"]["failed"] == report["candidate"]["passed"] == 1
            and report["paired"]["candidate_only"] == 1, "wrong control totals")
    return {"scope": scope, "model_calls": 0, "public_trials": 0, "control_rewards": ARMS,
            "actual_container_trials": 2 if docker else 0, "verified_trial_rows": len(rows),
            "cost": "not-measured", "sealed_fixture_plan": sealed}


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--attractor", required=True, type=Path)
    ap.add_argument("--docker", action="store_true",
                    help="only a trusted local Linux Docker daemon; runs bundled nop and oracle, no model")
    args = ap.parse_args()
    with tempfile.TemporaryDirectory(prefix="attractor-harbor-") as tmp:
        print(json.dumps(smoke(Path(tmp), args.attractor.resolve(), args.docker), indent=2))


if __name__ == "__main__":
    main()
