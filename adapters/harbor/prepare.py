"""Read-only preflight for the curated, content-pinned Terminal-Bench subset.

This is an optional adapter using Harbor's own manifest/task/checksum logic.
It never downloads tasks, executes solutions, starts containers or calls models.
"""
import argparse
import hashlib
import json
import os
import shutil
import sys
import warnings
from importlib.metadata import version
from pathlib import Path

HARBOR = "0.32.0"
ROOT = Path(__file__).resolve().parent
DATASET = "terminal-bench/terminal-bench-2-1"
COMMIT = "12b7565679ce5006230b820666353673a133db93"
CATALOG = "d90b4389992d07ed6f4ab8de963a70241eaa4b60072eeaec4c3b261b6c4a6dd8"
# Reviewed benign first slice; never turn a missing selection into "all registry tasks".
SELECTION = {
    "cancel-async-tasks": "a3d048d351136e48070696cda8bb79660dfd74db1fea3b6da88559f0332699c1",
    "multi-source-data-merger": "70367c38732e1beda7b229968a48d60242277c2fa4db91339c3f064c4c230d49",
    "regex-log": "802c16cfd132e6c457529cb864be5a757c1b23b6cadc57f2d01983cb0110292a",
}


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def check_version():
    actual = version("harbor")
    if actual != HARBOR:
        raise ValueError(f"requires Harbor {HARBOR}, found {actual}")


def check_tree(root):
    # Official hashing follows links. Restrict this to operator-owned stock
    # checkouts; reject symlinks instead of reading their targets.
    def fail(error):
        raise error
    if root.is_symlink() or not root.is_dir():
        raise ValueError("expected regular task directory (not a symlink)")
    for folder, dirs, files in os.walk(root, onerror=fail):
        for name in dirs + files:
            p = Path(folder) / name
            if p.is_symlink() or not (p.is_file() or p.is_dir()):
                raise ValueError("unsupported symlink or special file in task")


def describe_task(root):
    from harbor.models.task.task import Task
    from harbor.publisher.packager import Packager
    from harbor.trial.trial import resolve_task_verifier_mode
    check_tree(root)
    # Harbor returns resolved absolute file paths; normalize ordinary ../ paths
    # only after rejecting symlink/special entries in the selected directory.
    root = root.resolve(strict=True)
    task = Task(root)
    if task.has_steps:
        raise ValueError("multi-step Harbor v1 import is not supported")
    package, files = Packager.compute_content_hash(root)
    # The existing v1 result importer binds TrialResult.task_checksum, not
    # Harbor's registry package digest/TrialLock.task.digest.
    with warnings.catch_warnings():
        warnings.simplefilter("ignore", DeprecationWarning)
        trial_checksum = task.checksum
    records = [[p.relative_to(root).as_posix(), digest(p.read_bytes())]
               for p in files if p.is_relative_to(root / "tests")]
    if not records:
        raise ValueError("no packaged verifier files")
    grade = digest(json.dumps(records, separators=(",", ":"), ensure_ascii=True).encode())
    return {"name": task.name, "package_digest": "sha256:" + package,
            "trial_checksum": trial_checksum, "verifier_files_sha256": grade,
            "verifier_mode": resolve_task_verifier_mode(task.config).value}


def prepare(selected, tasks_root=None):
    check_version()
    if not selected or len(set(selected)) != len(selected) or set(selected) - set(SELECTION):
        raise ValueError("empty, repeated or unreviewed task selection")
    catalog_verified = False
    if tasks_root is not None:
        from harbor.models.dataset.manifest import DatasetManifest
        catalog = tasks_root / "dataset.toml"
        if tasks_root.is_symlink() or catalog.is_symlink() or not catalog.is_file():
            raise ValueError("expected pinned catalog in the trusted tasks directory")
        raw = catalog.read_bytes()
        if digest(raw) != CATALOG:
            raise ValueError("upstream dataset.toml digest mismatch")
        manifest = DatasetManifest.from_toml(raw.decode())
        official = {t.name: t.digest for t in manifest.tasks}
        if manifest.dataset.name != DATASET or len(official) != len(manifest.tasks):
            raise ValueError("unexpected upstream manifest")
        catalog_verified = True
    records = []
    for short in sorted(selected):
        name, pin = "terminal-bench/" + short, "sha256:" + SELECTION[short]
        row = {"name": name, "package_digest": pin, "task_ref": name + "@" + pin,
               "status": "not-inspected", "trial_checksum": None,
               "verifier_files_sha256": None, "verifier_mode": None}
        if catalog_verified:
            if official.get(name) != pin:
                raise ValueError("task pin differs from verified manifest")
            path = tasks_root / short
            if path.exists() or path.is_symlink():
                info = describe_task(path.absolute())
                if info["name"] != name or info["package_digest"] != pin:
                    raise ValueError("local task name/package digest differs from registry pin")
                row.update(info, status="local-bytes-verified")
            else:
                row["status"] = "missing-local-task"
        # Dry configuration only: argv, never shell interpolation/launch.
        row["print_config_argv"] = [
            "harbor", "run", "-t", row["task_ref"], "-a", "oracle",
            "-e", "docker", "--n-concurrent", "1", "--max-retries", "0", "--print-config"]
        records.append(row)
    return {
        "schema": 1, "harbor": HARBOR, "dataset": DATASET, "catalog_commit": COMMIT,
        "catalog_sha256": CATALOG, "catalog_verified": catalog_verified, "tasks": records,
        "local_task_bytes_verified": all(r["status"] == "local-bytes-verified" for r in records),
        "all_verifiers_configured_separate": (
            all(r["verifier_mode"] == "separate" for r in records)
            if all(r["verifier_mode"] is not None for r in records) else None),
        "docker_cli_on_path": shutil.which("docker") is not None,
        # A native benchmark plan additionally needs exact model/effort,
        # distinct arm revisions, matched budgets and external grading policy.
        "benchmark_tasks": [
            {"id": r["name"], "input_sha256": r["trial_checksum"],
             "grader_sha256": r["verifier_files_sha256"]} for r in records
        ] if all(r["status"] == "local-bytes-verified" for r in records) else None,
        "daemon": "not-probed", "model_connection": "not-probed",
        "cost": "not-measured", "model_trials_started": 0,
        "comparison_ready": False,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--select", choices=sorted(SELECTION), action="append",
                        help="repeat for a reviewed subset; default is all three reviewed tasks")
    parser.add_argument("--tasks-root", type=Path, help="trusted local checkout's tasks directory")
    args = parser.parse_args()
    try:
        output = prepare(list(SELECTION) if args.select is None else args.select, args.tasks_root)
    except (ValueError, OSError, ImportError) as exc:
        parser.exit(2, f"preparation failed: {exc}\n")
    json.dump(output, sys.stdout, indent=2)
    print()


if __name__ == "__main__":
    main()
