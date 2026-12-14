import importlib.util
import unittest
from pathlib import Path


script = Path(__file__).resolve().parents[2] / "scripts" / "benchmark-jobs.py"
spec = importlib.util.spec_from_file_location("benchmark_jobs", script)
benchmark = importlib.util.module_from_spec(spec)
spec.loader.exec_module(benchmark)


class JobBenchmarkTest(unittest.TestCase):
    def test_records_each_successful_run(self):
        keys = []

        def request(path, deadline, payload=None, key=None):
            if payload is not None:
                keys.append(key)
                return {"run_id": str(len(keys))}
            run_id = str(len(keys))
            self.assertEqual(path, "/api/v1/runs/" + run_id)
            return {"run_id": run_id, "status": "succeeded", "result": {"schema_version": 1}}

        result = benchmark.collect(request, b"fixture", 2, "100ms")
        self.assertEqual(result["worker_idle_poll"], "100ms")
        self.assertEqual(len(set(keys)), 2)
        self.assertEqual(len(result["acceptance_ms"]["samples"]), 2)
        self.assertEqual(len(result["observed_completion_ms"]["samples"]), 2)
        self.assertEqual(benchmark.summarize([3, 1, 4, 2])["p50"], 2)
        self.assertEqual(benchmark.summarize([3, 1, 4, 2])["p95"], 4)

    def test_duplicate_run_fails(self):
        def request(path, deadline, payload=None, key=None):
            return {"run_id": "same", "status": "succeeded", "result": {"schema_version": 1}}

        with self.assertRaisesRegex(RuntimeError, "reused"):
            benchmark.collect(request, b"fixture", 2)

    def test_failed_job_aborts_measurement(self):
        def request(path, deadline, payload=None, key=None):
            return {"run_id": "failed-run", "status": "failed"}

        with self.assertRaisesRegex(RuntimeError, "status failed"):
            benchmark.collect(request, b"fixture", 2)
