"""Opt-in real PostgreSQL tests on a disposable cluster; run as a normal user.

ARTEX_RUN_POSTGRES_TESTS=1 PGBIN=/usr/lib/postgresql/16/bin \
    python3 -m unittest discover -s scripts/tests -p test_dev_autosetup_postgres.py -v
"""
import os
from pathlib import Path
import socket
import tempfile
import time
import unittest
from unittest.mock import patch

from test_dev_autosetup import m


@unittest.skipUnless(os.environ.get("ARTEX_RUN_POSTGRES_TESTS") == "1",
                     "opt in with ARTEX_RUN_POSTGRES_TESTS=1 on normal Linux/WSL")
class RealPostgresTests(unittest.TestCase):
    def setUp(self):
        m.require_user()  # Never bypass PostgreSQL's normal-user requirement.
        self.temp = tempfile.TemporaryDirectory(prefix="artex-pg-")
        self.addCleanup(self.temp.cleanup)
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            port = sock.getsockname()[1]
        env = {k: os.environ[k] for k in ("PATH", "LANG", "LC_ALL", "PGBIN") if k in os.environ}
        env.update(PGPORT=str(port), HTTP_ADDR="127.0.0.1:8787")
        self.environment = patch.dict(os.environ, env, clear=True)
        self.environment.start()
        self.addCleanup(self.environment.stop)
        old_umask = os.umask(0o077)
        self.addCleanup(os.umask, old_umask)
        self.setup = m.Setup(Path(self.temp.name))
        self.addCleanup(self.close_setup)
        self.setup.prepare()
        self.setup.postgres()

    def close_setup(self):
        try:
            # Only the disposable cluster started by this test is stopped.
            self.setup.cleanup_failure()
        finally:
            if hasattr(self.setup, "lock"):
                self.setup.lock.close()

    def test_scram_rerun_keeps_credentials_and_cluster(self):
        creds = (self.setup.state / "db-credentials.json").read_bytes()
        marker = (self.setup.pgdata / "PG_VERSION").read_bytes()
        self.setup.postgres()  # Includes both roles/transports/password outcomes.
        self.assertEqual((self.setup.state / "db-credentials.json").read_bytes(), creds)
        self.assertEqual((self.setup.pgdata / "PG_VERSION").read_bytes(), marker)

    def test_existing_privileged_role_is_refused_without_mutation(self):
        self.setup.sql("ALTER ROLE artex SUPERUSER;")
        with self.assertRaises(m.SetupError):
            self.setup.postgres()
        self.assertEqual(self.setup.sql("SELECT rolsuper::int FROM pg_roles WHERE rolname='artex';"), "1")

    def test_disk_scram_with_loaded_application_trust_is_refused(self):
        hba = self.setup.state / "pg_hba.conf"
        hba.write_text("host all artex 127.0.0.1/32 trust\n" + self.setup.HBA)
        self.setup.pg("pg_ctl", "-D", str(self.setup.pgdata), "reload")
        # Wait until the temporary trust rule is active, with a bounded probe.
        for _ in range(50):
            result = self.setup.pg("psql", "-X", "-w", "-h", "127.0.0.1",
                "-p", str(self.setup.port), "-U", "artex", "-d", "artex", "-Atc", "SELECT 1;",
                check=False, env=self.setup.env | {"PGPASSFILE": "/dev/null", "PGCONNECT_TIMEOUT": "2"})
            if result.returncode == 0:
                break
            time.sleep(0.1)
        else:
            self.fail("temporary application trust rule did not load")
        hba.write_text(self.setup.HBA)  # Deliberately do not reload.
        self.assertEqual(self.setup.sql("SELECT count(*) FROM pg_hba_file_rules "
                         "WHERE auth_method IS DISTINCT FROM 'scram-sha-256';"), "0")
        with self.assertRaises(m.SetupError):
            self.setup.postgres()


if __name__ == "__main__":
    unittest.main()
