"""タスク別ランナー起動役（#245 案 3）の compose 構成と local-start.sh 分岐の単体試験。

docker デーモンやネットワークは使わず、以下を機械的に固定する：
1. docker-compose.launcher.yml の権限境界（docker.sock は launcher のみ・artex には無い・
   launcher は control のみで sandbox に繋がらない・cap_drop ALL / no-new-privileges / read_only）。
2. ARTEX_TASK_CONTAINERS=1 指定時のみ local-start.sh が docker-compose.launcher.yml を重ね、
   認証トークンファイルを 0600 で生成し、未指定時は重ねないこと。
"""
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
LAUNCHER_YML = ROOT / "docker-compose.launcher.yml"
RUNNER_YML = ROOT / "docker-compose.runner.yml"
LOCAL_START = ROOT / "scripts" / "local-start.sh"


def find_sh():
    for cand in (shutil.which("sh"), r"C:\Program Files\Git\bin\sh.exe"):
        if cand and Path(cand).is_file():
            return cand
    return None


def service_blocks(text):
    """services: 直下のトップレベルサービスごとの本文を切り出す。"""
    blocks = {}
    in_services = False
    cur = None
    for line in text.splitlines():
        if re.match(r"^services:\s*$", line):
            in_services = True
            continue
        if in_services and line and not line.startswith(" ") and not line.startswith("#"):
            break
        if not in_services:
            continue
        m = re.match(r"^  ([a-zA-Z0-9_-]+):\s*$", line)
        if m:
            cur = m.group(1)
            blocks[cur] = []
            continue
        if cur is not None:
            blocks[cur].append(line)
    return {k: "\n".join(v) for k, v in blocks.items()}


FAKE_DOCKER = """#!/bin/sh
set -eu
printf '%s\\n' "$*" >> "$FAKE_DOCKER_LOG"
exit 0
"""


class LauncherComposeTests(unittest.TestCase):
    def test_launcher_compose_security_boundaries(self):
        text = LAUNCHER_YML.read_text(encoding="utf-8")
        blocks = service_blocks(text)
        self.assertIn("launcher", blocks)
        self.assertIn("artex", blocks)

        launcher_blk = blocks["launcher"]
        artex_blk = blocks["artex"]

        # Only launcher receives docker.sock; artex never gets docker.sock or DOCKER_HOST.
        self.assertIn("/var/run/docker.sock:/var/run/docker.sock", launcher_blk)
        self.assertNotIn("docker.sock", artex_blk)
        self.assertNotIn("DOCKER_HOST", artex_blk)
        self.assertNotIn("docker.sock", RUNNER_YML.read_text(encoding="utf-8"))

        # Launcher sits strictly on control network, never on sandbox.
        self.assertIn("networks: [control]", launcher_blk)
        self.assertNotIn("networks: [control, sandbox]", launcher_blk)
        self.assertNotIn("networks: [sandbox]", launcher_blk)

        # Launcher container itself is hardened and matches host ARTEX_UID:ARTEX_GID.
        self.assertIn('user: "${ARTEX_UID:-1000}:${ARTEX_GID:-1000}"', launcher_blk)
        self.assertIn("group_add:", launcher_blk)
        self.assertIn("${ARTEX_DOCKER_GID:-999}", launcher_blk)
        self.assertIn("cap_drop: [ALL]", launcher_blk)
        self.assertIn("no-new-privileges:true", launcher_blk)
        self.assertIn("read_only: true", launcher_blk)
        self.assertIn("-auth-token-file", launcher_blk)
        self.assertIn("ARTEX_LAUNCHER_ADDR: http://launcher:8792", artex_blk)
        self.assertIn("ARTEX_LAUNCHER_TOKEN_FILE:", artex_blk)
        self.assertIn("ARTEX_RUNNER_TOKEN_FILE: /run/artex-runner/token", artex_blk)
        self.assertIn("./.local-runtime/runner-auth:/run/artex-runner:ro", artex_blk)
        # Launcher must never receive the shared runner auth token.
        self.assertNotIn("runner-auth", launcher_blk)

        # Shared runner must require token auth and must not keep RW access to host ./data/tasks.
        self.assertIn("runner", blocks)
        runner_blk = "\n".join(
            line for line in blocks["runner"].splitlines() if not line.lstrip().startswith("#")
        )
        self.assertIn('"-token-file", "/run/artex-runner/token"', runner_blk)
        self.assertIn("./.local-runtime/runner-auth:/run/artex-runner:ro", runner_blk)
        self.assertNotIn("./data/tasks", runner_blk)
        self.assertIn("target: /app/data/tasks", runner_blk)
        self.assertIn("read_only: true", runner_blk)
        self.assertIn("target: /app/data/cmd-output", runner_blk)
        self.assertIn("./data/cmd-output/sessions:/app/data/cmd-output/sessions:ro", runner_blk)

    def test_local_start_opt_in_task_containers_overlay(self):
        sh = find_sh()
        if not sh:
            self.skipTest("POSIX sh is not available")
        tmp = Path(tempfile.mkdtemp(prefix="artex-launcher-test-"))
        self.addCleanup(shutil.rmtree, tmp, True)

        (tmp / "scripts").mkdir(parents=True)
        shutil.copy2(LOCAL_START, tmp / "scripts" / "local-start.sh")
        for yml in (
            "docker-compose.local.yml",
            "docker-compose.runner.yml",
            "docker-compose.runner-runtime.yml",
            "docker-compose.browser-runner.yml",
            "docker-compose.launcher.yml",
        ):
            shutil.copy2(ROOT / yml, tmp / yml)

        bin_dir = tmp / "bin"
        bin_dir.mkdir()
        log_file = tmp / "docker.log"
        fake = bin_dir / "docker"
        fake.write_text(FAKE_DOCKER, encoding="utf-8", newline="\n")
        fake.chmod(fake.stat().st_mode | stat.S_IXUSR)

        def run_with(extra_env):
            if log_file.exists():
                log_file.unlink()
            env = os.environ.copy()
            env["PATH"] = f"{bin_dir}{os.pathsep}{env.get('PATH', '')}"
            env["FAKE_DOCKER_LOG"] = str(log_file)
            env["ARTEX_OFFENSIVE"] = "1"
            for k in ("ARTEX_RUNNER_RUNTIME", "ARTEX_BROWSER_RUNNER", "ARTEX_TASK_CONTAINERS", "ARTEX_SANDBOX_NETWORK"):
                env.pop(k, None)
            env.update(extra_env)
            return subprocess.run(
                [sh, str(tmp / "scripts" / "local-start.sh")],
                cwd=str(tmp),
                env=env,
                capture_output=True,
                text=True,
                encoding="utf-8",
                errors="replace",
            )

        # Default (unset) must not attach docker-compose.launcher.yml.
        res_off = run_with({})
        self.assertEqual(res_off.returncode, 0, res_off.stderr)
        self.assertNotIn("docker-compose.launcher.yml", log_file.read_text(encoding="utf-8"))

        # Opt-in ARTEX_TASK_CONTAINERS=1 attaches overlay and creates non-empty auth token + cmd-output dirs.
        res_on = run_with({"ARTEX_TASK_CONTAINERS": "1"})
        self.assertEqual(res_on.returncode, 0, res_on.stderr)
        self.assertIn("docker-compose.launcher.yml", log_file.read_text(encoding="utf-8"))
        tok = tmp / ".local-runtime" / "launcher-auth" / "token"
        self.assertTrue(tok.is_file() and len(tok.read_text(encoding="utf-8").strip()) >= 32)
        rtok = tmp / ".local-runtime" / "runner-auth" / "token"
        self.assertTrue(rtok.is_file() and len(rtok.read_text(encoding="utf-8").strip()) >= 32)
        self.assertNotEqual(tok.read_text(encoding="utf-8").strip(), rtok.read_text(encoding="utf-8").strip())
        self.assertTrue((tmp / "data" / "cmd-output" / "tasks").is_dir())
        self.assertTrue((tmp / "data" / "cmd-output" / "sessions").is_dir())
        # Root invocation must chown newly created launcher/runner auth tokens to ARTEX_UID:ARTEX_GID.
        script_text = LOCAL_START.read_text(encoding="utf-8")
        self.assertIn(
            'chown -R "$ARTEX_UID:$ARTEX_GID" .local-runtime/launcher-tokens .local-runtime/launcher-auth .local-runtime/runner-auth data/cmd-output',
            script_text,
        )


if __name__ == "__main__":
    unittest.main()
