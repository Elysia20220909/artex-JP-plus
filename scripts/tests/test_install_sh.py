"""install.sh の docker が無いときの案内を、uname を差し替えて確かめる。

標準ライブラリと bash だけを使い、ネットワークには接続しない。docker も起動しない
（PATH の先頭に、常に失敗する偽の docker を置く）。
実行: `python3 -m unittest discover -s scripts/tests -p test_install_sh.py -v`
"""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[2] / "install.sh"
DESKTOP = "https://www.docker.com/products/docker-desktop/"
ENGINE = "https://docs.docker.com/engine/install/"


def find_bash():
    # Windows では、PATH より先に System32 の bash.exe（WSL）を探すことがある。
    # PATH だけを順に探す shutil.which で、Git Bash などの bash を明示して使う。
    bash = shutil.which("bash")
    if bash is None:
        raise AssertionError("bash が見つかりません")
    return bash


class InstallShTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory(prefix="artex-install-sh-")
        self.addCleanup(temp.cleanup)
        self.fakebin = Path(temp.name)
        self.write_command("uname", 'printf \'%s\\n\' "$ARTEX_TEST_UNAME"\n')
        # command -v docker は通り、docker compose version は失敗する。案内の分岐まで進む。
        self.write_command("docker", "exit 1\n")

    def write_command(self, name, body):
        target = self.fakebin / name
        with open(target, "w", encoding="utf-8", newline="\n") as f:
            f.write("#!/bin/sh\n" + body)
        target.chmod(0o755)

    def run_without_docker(self, uname):
        """「ローカル実行」→「Docker で PostgreSQL」を選び、docker の確認で止まるところまで動かす。"""
        result = subprocess.run(
            [find_bash(), str(SCRIPT)],
            input=b"2\n2\n",
            env={
                **os.environ,
                "PATH": str(self.fakebin) + os.pathsep + os.environ.get("PATH", ""),
                "ARTEX_TEST_UNAME": uname,
            },
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            timeout=60,
        )
        return result.returncode, result.stdout.decode("utf-8", "replace")

    def test_syntax(self):
        result = subprocess.run([find_bash(), "-n", str(SCRIPT)], capture_output=True)
        self.assertEqual(result.returncode, 0, result.stderr.decode("utf-8", "replace"))

    def test_windows_shells_point_to_docker_desktop(self):
        for uname in ("MINGW64_NT-10.0-26100", "MINGW32_NT-10.0-26100", "MSYS_NT-10.0-26100", "CYGWIN_NT-10.0-26100"):
            with self.subTest(uname=uname):
                code, output = self.run_without_docker(uname)
                self.assertEqual(code, 1, output)
                self.assertIn("Windows では Docker Desktop", output)
                self.assertIn(DESKTOP, output)
                self.assertNotIn(ENGINE, output)

    def test_macos_points_to_docker_desktop(self):
        code, output = self.run_without_docker("Darwin")
        self.assertEqual(code, 1, output)
        self.assertIn("macOS では Docker Desktop", output)
        self.assertIn(DESKTOP, output)

    def test_linux_points_to_docker_engine(self):
        code, output = self.run_without_docker("Linux")
        self.assertEqual(code, 1, output)
        self.assertIn(ENGINE, output)
        self.assertNotIn(DESKTOP, output)


if __name__ == "__main__":
    unittest.main()
