from pathlib import Path
import importlib.util
import subprocess
import sys
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("stand_metrics", Path(__file__).with_name("stand_metrics.py"))
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)


class MetricsTest(unittest.TestCase):
    def test_stopped_docker_is_never_queried(self):
        with patch.object(mod, "run", return_value=None) as run:
            report = mod.collect("example", ("web",), 2)
        run.assert_called_once_with("/usr/bin/systemctl", "is-active", "docker.service")
        self.assertIsNone(report["services"]["web"]["restartCount"])

    def test_resources_and_missing_cpu_across_restart(self):
        before = {"id": "private", "pid": 1, "restartCount": 0, "running": True}
        started = (123, 10.0, 50_000, 1048576)
        finished = (123, 12.0, 650_000, 3 * 1048576)
        row = mod.summary(before, started, before, finished)
        self.assertEqual(row["cpuAvgPctOfOneCore"], 30)
        self.assertEqual(row["memoryPeakMiB"], 3)
        self.assertNotIn("id", row)
        after = dict(before, pid=2, restartCount=1)
        self.assertIsNone(mod.summary(before, started, after, finished)["cpuAvgPctOfOneCore"])

    def test_stop_metadata_is_not_labeled_as_current_usage(self):
        cid = "1" * 64
        with patch.object(mod, "run", side_effect=[cid, f"exited 0 137 true 2 sha256:{cid}"]):
            state = mod.inspect("example", "postgres")
        row = mod.summary(None, None, state, None)
        self.assertEqual((row["exitCode"], row["oomKilled"], row["restartCount"]), (137, True, 2))
        self.assertIsNone(row["cpuAvgPctOfOneCore"])
        self.assertIsNone(row["memoryPeakMiB"])

    @unittest.skipUnless(Path("/sys/fs/cgroup/cgroup.controllers").is_file(), "needs Linux cgroup v2")
    def test_find_cgroup_of_real_test_process(self):
        proc = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(3)"])
        try:
            path = mod.process_cgroup(proc.pid)
            self.assertIsNotNone(path)
            self.assertTrue(path.is_relative_to(mod.CGROOT))
        finally:
            proc.terminate()
            proc.wait(timeout=5)


if __name__ == "__main__":
    unittest.main()
