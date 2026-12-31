"""Check benchmark identity and error reporting with tiny Go output samples."""

from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from parse_bench import load


class BenchmarkComparisonTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name) / "base.txt"
        self.target = Path(tmp.name) / "target.txt"

    def compare(self):
        return subprocess.run(
            [sys.executable, str(Path(__file__).with_name("parse_bench.py")),
             "--base", str(self.base), "--target", str(self.target), "--all"],
            capture_output=True, text=True, check=False,
        )

    def test_cpu_counts_and_single_cpu(self):
        self.base.write_text(
            "pkg: example\n"
            "BenchmarkRead 100 11 ns/op 2 B/op 1 allocs/op\n"
            "BenchmarkRead-2 100 7 ns/op 2 B/op 1 allocs/op\n"
            "BenchmarkRead-8 100 4 ns/op 2 B/op 1 allocs/op\n"
        )
        self.target.write_text(self.base.read_text())
        result = self.compare()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("compared=3", result.stdout)
        self.assertEqual(load([self.base])["example BenchmarkRead-2"]["ns"], 7)

    def test_package_is_local_to_each_file(self):
        sample = "BenchmarkRead-2 100 7 ns/op 2 B/op 1 allocs/op\n"
        self.base.write_text("pkg: example\n" + sample)
        self.target.write_text(sample)
        self.assertEqual(len(load([self.base, self.target])), 2)

    def test_no_comparable_rows(self):
        self.base.write_text("BenchmarkRead-2 100 7 ns/op 2 B/op 1 allocs/op\n")
        for name in ("", "BenchmarkWrite-2", "BenchmarkRead-8"):
            with self.subTest(name=name):
                self.target.write_text(name + " 100 7 ns/op 2 B/op 1 allocs/op\n" if name else "")
                result = self.compare()
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("no comparable", result.stderr)
