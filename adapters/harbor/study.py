"""Generate a non-executable, counterbalanced comparison draft for reviewed tasks."""
import argparse
import hashlib
import json
import re
import sys
from pathlib import Path

import prepare


PI = "1.12.0"  # The exact Pi release tested by the existing Pi package CI.
COMMIT = re.compile(r"[0-9a-f]{40}")
SHA256 = re.compile(r"[0-9a-f]{64}")
VERSION = re.compile(r"[0-9]+\.[0-9]+\.[0-9]+")
LABEL = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:+-]{0,79}")
MODEL = re.compile(r"[A-Za-z0-9][A-Za-z0-9._+-]{0,39}/[A-Za-z0-9][A-Za-z0-9._:+-]{0,79}")
EFFORT = ("off", "minimal", "low", "medium", "high", "xhigh", "max")
FIELDS = {
    "schema", "model", "model_revision", "model_revision_evidence_sha256", "effort",
    "comparison", "candidate_revision", "repetitions", "wall_ms", "token_cap", "call_cap",
    "runner_manifest_sha256", "policy_manifest_sha256",
    "baseline_profile_sha256", "candidate_profile_sha256", "operator_protocol_sha256",
    "grading_protocol_sha256",
}
HASHES = {k for k in FIELDS if k.endswith("_sha256")}


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def canonical(obj):
    return json.dumps(obj, sort_keys=True, ensure_ascii=True, separators=(",", ":"))


def unique(pairs):
    out = {}
    for k, v in pairs:
        require(k not in out, "duplicate contract field")
        out[k] = v
    return out


def read_spec(path):
    require(not path.is_symlink() and path.is_file(), "expected regular study specification")
    with path.open("rb") as f:
        raw = f.read(32769)
    require(len(raw) <= 32768, "study specification is too large")
    spec = json.loads(raw, object_pairs_hook=unique)
    validate(spec)
    return spec


def validate(s):
    require(type(s) is dict and set(s) == FIELDS, "exact study schema fields required")
    require(type(s["schema"]) is int and s["schema"] == 1, "unsupported study schema")
    for k in HASHES:
        require(type(s[k]) is str and SHA256.fullmatch(s[k]), "invalid " + k)
    require(s["baseline_profile_sha256"] != s["candidate_profile_sha256"],
            "record two distinct treatment profiles")
    require(type(s["model"]) is str and MODEL.fullmatch(s["model"]), "explicit provider/model required")
    require(type(s["model_revision"]) is str and LABEL.fullmatch(s["model_revision"]),
            "explicit model revision required")
    # Reject obvious floating selectors. The remaining declaration is NOT an
    # independently verified model identity or proof of a provider entitlement.
    for val in [s["model"].split("/", 1)[1], s["model_revision"]]:
        require(not re.search(r"(?:^|[._:+-])(?:latest|default|auto|stable|current)(?:$|[._:+-])", val, re.I),
                "floating model selector cannot establish identity")
    require(type(s["effort"]) is str and s["effort"] in EFFORT, "explicit Pi thinking level required")
    require(type(s["comparison"]) is str and s["comparison"] in ("pi-v-omp", "pi-v-attractor"),
            "only these two Pi comparisons are described")
    pattern = VERSION if s["comparison"] == "pi-v-omp" else COMMIT
    require(type(s["candidate_revision"]) is str and len(s["candidate_revision"]) <= 128 and pattern.fullmatch(s["candidate_revision"]),
            "candidate version must be exact OMP release or full Attractor commit")
    for key, hi in [("repetitions", 100), ("wall_ms", 604800000), ("token_cap", 1000000000), ("call_cap", 10000)]:
        require(type(s[key]) is int and 1 <= s[key] <= hi, "invalid " + key)


def verify_evidence(spec, root):
    # Bind the exact non-secret documents a reviewed operator provided.
    # Never load arbitrary caller-defined paths or serialize their contents.
    require(not root.is_symlink() and root.is_dir(), "trusted evidence directory required")
    files = {}
    for k in sorted(HASHES):
        path = root / (k.removesuffix("_sha256") + ".json")
        require(not path.is_symlink() and path.is_file(), "missing regular evidence file: " + path.name)
        with path.open("rb") as f:
            raw = f.read(1048577)
        require(len(raw) <= 1048576, "evidence file exceeds 1 MiB: " + path.name)
        require(hashlib.sha256(raw).hexdigest() == spec[k], "evidence digest mismatch: " + path.name)
        files[path.name] = spec[k]
    return files


def draft(spec, tasks_root, selected, evidence_root):
    validate(spec)
    evidence = verify_evidence(spec, evidence_root)
    readiness = prepare.prepare(selected, tasks_root)
    require(readiness["catalog_verified"] and readiness["local_task_bytes_verified"],
            "inspect all selected task bytes first; never manufacture result checksums")
    compare = spec["comparison"]
    candidate_id = "omp" if compare == "pi-v-omp" else "pi-attractor"
    candidate_version = spec["candidate_revision"] if candidate_id == "omp" else PI + "+" + spec["candidate_revision"]
    candidate = {"id": candidate_id, "revision": candidate_version}
    baseline = {"id": "pi", "revision": PI}
    environment = {
        "schema": 1, "scope": "draft-unverified-declarations", "specification": spec,
        "harbor": prepare.HARBOR, "catalog": readiness["catalog_sha256"], "evidence_files": evidence,
        "baseline": baseline, "candidate": candidate, "tasks": [
            {k: r[k] for k in ("name", "package_digest", "trial_checksum", "verifier_files_sha256", "verifier_mode")}
            for r in readiness["tasks"]],
        "policy": {"retry": "none", "max_concurrency": 1, "cost": "unavailable",
                   "each_slot_uses_fresh_context": True, "grader_requires_external_review": True},
    }
    plan = {
        "schema": 1, "mode": "same-model", "model": spec["model"],
        "effort": spec["effort"], "dataset": readiness["dataset"], "revision": readiness["catalog_commit"],
        "environment_sha256": "", "cost_basis": "unavailable",
        "wall_ms": spec["wall_ms"], "token_cap": spec["token_cap"], "repetitions": spec["repetitions"],
        "baseline": baseline, "candidate": candidate, "tasks": readiness["benchmark_tasks"],
    }
    # Alternate order across task/repetition pairs in canonical task order.
    # A complete two-repetition sequence has each arm first equally often.
    slots = []
    previews = {}
    for task_index, row in enumerate(readiness["tasks"]):
        task = row["name"]
        previews[task] = ["harbor", "run", "-t", row["task_ref"], "-a", "pi", "-m", spec["model"],
                          "--ak", "version=" + PI, "--effort", spec["effort"], "-e", "docker",
                          "--n-concurrent", "1", "--n-samples", "1", "--max-retries", "0", "--print-config"]
        for rep in range(1, spec["repetitions"] + 1):
            order = [baseline["id"], candidate_id]
            if (task_index + rep - 1) % 2:
                order.reverse()
            for arm in order:
                slots.append({"task": task, "repeat": rep, "arm": arm})
    environment["schedule"] = slots
    env_bytes = canonical(environment)
    env_hash = hashlib.sha256(env_bytes.encode()).hexdigest()
    plan["environment_sha256"] = env_hash
    blockers = [
        "model-revision-and-entitlement-not-verified",
        "equal-effective-effort-and-complete-model-roster-not-verified",
        "end-to-end-budget-enforcement-and-usage-not-verified",
        "operator-protocol-and-runner-manifests-not-verified",
        "docker-daemon-and-runtime-images-not-probed",
    ]
    if not readiness["all_verifiers_configured_separate"]:
        blockers.append("public-stock-graders-share-agent-environment")
    blockers.append("omp-custom-execution-and-accounting-not-implemented" if candidate_id == "omp"
                    else "pi-attractor-real-role-execution-and-accounting-not-implemented")
    return {
        "schema": 1, "scope": "predispatch-draft-not-a-run",
        "comparison_ready": False, "model_calls_started": 0, "cost": None,
        "blockers": blockers, "environment_json": env_bytes, "environment_sha256": env_hash,
        "benchmark_plan_draft": plan, "schedule": slots, "planned_slots": len(slots),
        "baseline_preview_argv": previews, "candidate_argv": None,
    }


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--spec", type=Path, required=True)
    p.add_argument("--tasks-root", type=Path, required=True)
    p.add_argument("--evidence-root", type=Path, required=True, help="static, operator-reviewed non-secret manifest files")
    p.add_argument("--select", choices=sorted(prepare.SELECTION), action="append")
    args = p.parse_args()
    try:
        result = draft(read_spec(args.spec), args.tasks_root, args.select or list(prepare.SELECTION), args.evidence_root)
    except (ValueError, OSError) as exc:
        p.exit(2, f"study draft rejected: {exc}\n")
    json.dump(result, sys.stdout, indent=2)
    print()


if __name__ == "__main__":
    main()
