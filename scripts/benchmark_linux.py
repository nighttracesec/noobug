#!/usr/bin/env python3
"""Exploratory Linux workload comparison; reports process-root RSS, not total tree RSS."""
from __future__ import annotations

import argparse
import json
import os
import shutil
import statistics
import subprocess
import tempfile
import time
from pathlib import Path


def percentile(values: list[float], p: float) -> float:
    ordered = sorted(values)
    if len(ordered) == 1:
        return ordered[0]
    idx = (len(ordered) - 1) * p
    low = int(idx)
    high = min(low + 1, len(ordered) - 1)
    return ordered[low] + (ordered[high] - ordered[low]) * (idx - low)


def sample(command: list[str], env: dict[str, str], cwd: Path, time_bin: str | None) -> dict[str, float]:
    with tempfile.NamedTemporaryFile(prefix="noobug-time-", delete=False) as metric_file:
        metric_path = Path(metric_file.name)
    measured = command
    if time_bin:
        measured = [time_bin, "-f", "%U %S %M", "-o", str(metric_path), "--", *command]
    started = time.perf_counter_ns()
    completed = subprocess.run(measured, cwd=cwd, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False)
    wall = (time.perf_counter_ns() - started) / 1_000_000
    user_cpu = system_cpu = max_rss_kb = None
    if time_bin and metric_path.exists():
        fields = metric_path.read_text(encoding="ascii").strip().split()
        if len(fields) == 3:
            user_cpu, system_cpu, max_rss_kb = map(float, fields)
    metric_path.unlink(missing_ok=True)
    if completed.returncode != 0:
        raise RuntimeError(f"fixture returned {completed.returncode}: {command!r}")
    return {"wall_ms": wall, "user_cpu_s": user_cpu, "system_cpu_s": system_cpu, "max_rss_kb": max_rss_kb}


def measure(name: str, baseline: list[str], wrapped: list[str], env: dict[str, str], cwd: Path,
            time_bin: str | None, iterations: int, warmups: int) -> dict[str, object]:
    result: dict[str, object] = {"name": name, "iterations": iterations, "warmups": warmups}
    for label, command in (("baseline", baseline), ("noobug", wrapped)):
        for _ in range(warmups):
            sample(command, env, cwd, time_bin)
        samples = [sample(command, env, cwd, time_bin) for _ in range(iterations)]
        summary: dict[str, object] = {
            "wall_ms_p50": statistics.median(v["wall_ms"] for v in samples),
            "wall_ms_p95": percentile([v["wall_ms"] for v in samples], 0.95),
        }
        for field in ("user_cpu_s", "system_cpu_s", "max_rss_kb"):
            values = [v[field] for v in samples if v[field] is not None]
            if values:
                summary[field + "_p50"] = statistics.median(values)
                summary[field + "_p95"] = percentile(values, 0.95)
        result[label] = summary
    return result


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--noobug", type=Path, required=True)
    parser.add_argument("--iterations", type=int, default=30)
    parser.add_argument("--warmups", type=int, default=3)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    if os.name != "posix":
        raise SystemExit("this benchmark is Linux-only")
    if not args.noobug.is_file() or args.iterations < 10 or args.warmups < 1:
        raise SystemExit("provide a built NOOBUG binary, at least 10 iterations, and one warmup")

    time_bin = "/usr/bin/time" if Path("/usr/bin/time").exists() else None
    project = Path.cwd()
    results: list[dict[str, object]] = []
    skipped: list[str] = []
    with tempfile.TemporaryDirectory(prefix="noobug-benchmark-") as tmp:
        root = Path(tmp)
        db = root / "evidence.sqlite3"
        binary = args.noobug.resolve()
        env = dict(os.environ, NOOBUG_DB=str(db))
        subprocess.run([str(binary), "doctor"], cwd=project, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True)

        shell = ["/bin/sh", "-c", "exit 0"]
        noobug = lambda command: [str(binary), "capture", "--", *command]
        results.append(measure("noop", shell, noobug(shell), env, project, time_bin, args.iterations, args.warmups))

        iterations = max(3, min(5, args.iterations // 6))
        if shutil.which("node"):
            node_test = root / "basic.test.mjs"
            node_test.write_text(
                "import test from 'node:test';\nimport assert from 'node:assert/strict';\n"
                "test('local deterministic fixture', () => assert.equal(2 + 2, 4));\n",
                encoding="utf-8",
            )
            node = shutil.which("node")
            command = [node, "--test", str(node_test)]
            results.append(measure("node test", command, noobug(command), env, project, time_bin, iterations, 1))
        else:
            skipped.append("node test: Node.js is not installed in this environment")

        go_test = ["go", "test", "./internal/noobug", "-run", "^TestWorkspaceIdentityIsStableLocallyAndDifferentAcrossStores$"]
        results.append(measure("go test", go_test, noobug(go_test), env, project, time_bin, iterations, 1))
        build_output = root / "noobug-build-fixture"
        go_build = ["go", "build", "-o", str(build_output), "./cmd/noobug"]
        results.append(measure("small go build", go_build, noobug(go_build), env, project, time_bin, iterations, 1))

        long_run = ["/bin/sh", "-c", "sleep 0.2"]
        results.append(measure("longer process (200ms)", long_run, noobug(long_run), env, project, time_bin, 5, 1))

        phase_run = subprocess.run(
            ["go", "test", "./internal/noobug", "-run", "^$", "-bench", "^BenchmarkCaptureLifecyclePhases$", "-benchmem", "-benchtime=10x", "-count=1"],
            cwd=project, env=env, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, check=True,
        )
        concurrent_results: dict[str, object] = {}
        for label, command in (("baseline", shell), ("noobug", noobug(shell))):
            durations: list[float] = []
            for _ in range(5):
                start = time.perf_counter_ns()
                children = [subprocess.Popen(command if label == "noobug" else shell, cwd=project, env=env,
                                             stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL) for _ in range(4)]
                codes = [child.wait() for child in children]
                durations.append((time.perf_counter_ns() - start) / 1_000_000)
                if any(code != 0 for code in codes):
                    raise RuntimeError(f"concurrent {label} captures exited with {codes}")
            concurrent_results[label] = {
                "parallel_processes": 4, "iterations": len(durations),
                "wall_ms_p50": statistics.median(durations), "wall_ms_p95": percentile(durations, 0.95),
            }
        results.append({"name": "four concurrent no-op executions", **concurrent_results})

        storage = sum(p.stat().st_size for p in root.glob("evidence.sqlite3*") if p.is_file())
        measured_capture_count = sum(
            int(x.get("iterations", 0)) + int(x.get("warmups", 0))
            for x in results if x["name"] != "four concurrent no-op executions"
        ) + 20
        payload = {
            "method": "Sequential paired workloads with warmups; no-op 30 by default, representative workloads 3-5; 4-way concurrency 5 samples; phase timings from the Go benchmark.",
            "host": {"platform": os.uname().sysname, "release": os.uname().release, "machine": os.uname().machine},
            "database_bytes_after_all_runs": storage,
            "storage_bytes_per_record_estimate": storage / max(1, measured_capture_count),
            "metric_limits": [
                "GNU time reports CPU time and peak RSS for the measured command process; it is not a full descendant-tree memory profile.",
                "Concurrent workload reports wall time only; no isolated per-child memory figure is claimed.",
                "Benchmark values are exploratory and specific to this WSL host, caches, and Go toolchain.",
                "The child process is the same for baseline and capture. The benchmark does not measure diagnostic accuracy.",
            ],
            "sqlite_phase_benchmark_output": phase_run.stdout,
            "skipped": skipped,
            "results": results,
        }
        args.out.parent.mkdir(parents=True, exist_ok=True)
        args.out.write_text(json.dumps(payload, indent=2) + "\n", encoding="utf-8")
        print(json.dumps({"output": str(args.out), "database_bytes": storage, "skipped": skipped, "results": results}, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
