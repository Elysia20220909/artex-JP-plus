"""Independent PR #11 regressions; uses no real credentials or external services."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import Mock, patch
from test_dev_autosetup import m


def install_fake_pg(test, *, trusted_app=False, privileged=False, plaintext=False):
    setup = test.setup
    setup.pgdata.mkdir(mode=0o700)
    (setup.pgdata / "PG_VERSION").write_text("16")
    setup.db = {"postgres": "a" * 64, "artex": "b" * 64}
    def sql(query, **kwargs):
        if "data_directory" in query:
            return f"{setup.pgdata}\t{setup.state / 'pg_hba.conf'}\t127.0.0.1"
        if "pg_hba_file_rules" in query:
            return "0"
        if "rolsuper" in query:
            return "1" if privileged else "0"
        if "SELECT 1 FROM" in query:
            return "1"
        if "pg_get_userbyid" in query:
            return "artex"
        if "current_user" in query:
            return kwargs.get("user", "postgres")
        raise AssertionError(query)
    setup.sql = Mock(side_effect=sql)
    probes = []
    def pg(name, *args, **kwargs):
        if name == "pg_ctl":
            return subprocess.CompletedProcess([], 0, "", "")
        test.assertEqual(name, "psql")
        user = args[args.index("-U") + 1]
        host = args[args.index("-h") + 1]
        env = kwargs["env"]
        test.assertNotIn("PGPASSWORD", env)
        contents = Path(env["PGPASSFILE"]).read_text()
        password = contents.rstrip().rsplit(":", 1)[-1] if contents else None
        probes.append((host, user, password))
        ok = (trusted_app and user == "artex") or password == setup.db[user]
        if password == setup.db[user]:
            test.assertEqual(env.get("PGREQUIREAUTH"), "scram-sha-256")
            if plaintext:
                ok = False
        else:
            test.assertNotIn("PGREQUIREAUTH", env)
        return subprocess.CompletedProcess([], 0 if ok else 2, user + "\n" if ok else "", "")
    setup.pg = Mock(side_effect=pg)
    return probes


class ReviewTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="artex-review-")
        self.addCleanup(self.temp.cleanup)
        self.repo = Path(self.temp.name)
        self.env = patch.dict(os.environ, {}, clear=True)
        self.env.start()
        self.addCleanup(self.env.stop)
        self.setup = m.Setup(self.repo)
        self.setup.state.mkdir(parents=True, mode=0o700)
        self.setup.state.chmod(0o700)

    def save(self, path, value):
        return m.json_file(path, value)

    def test_active_application_trust_is_rejected(self):
        install_fake_pg(self, trusted_app=True)
        with self.assertRaises(m.SetupError):
            self.setup.postgres()

    def test_correct_missing_and_wrong_passwords_on_both_transports(self):
        probes = install_fake_pg(self)
        self.setup.postgres()
        for host in ("127.0.0.1", str(self.setup.state)):
            for user in ("postgres", "artex"):
                passwords = [p for h, u, p in probes if (h, u) == (host, user)]
                self.assertIn(None, passwords)
                self.assertIn(self.setup.db[user], passwords)
                self.assertTrue(any(p is not None and p != self.setup.db[user] for p in passwords))

    def test_existing_privileged_application_role_is_rejected(self):
        install_fake_pg(self, privileged=True)
        with self.assertRaises(m.SetupError):
            self.setup.postgres()

    def test_loaded_non_scram_method_is_rejected(self):
        install_fake_pg(self, plaintext=True)
        with self.assertRaises(m.SetupError):
            self.setup.postgres()
        self.assertEqual(list(self.setup.state.glob(".auth-probe-*")), [])

    def test_unreadable_process_identity_preserves_record(self):
        record = self.setup.state / "server.json"
        saved = {"pid": 123, "start": "100", "exe": str(self.setup.binary), "cmdline": []}
        self.save(record, saved)
        with patch.object(m.Path, "read_text", side_effect=PermissionError("denied")):
            with self.assertRaises(m.SetupError):
                self.setup.existing_server()
        self.assertTrue(record.exists())
        with patch.object(m, "process_identity", return_value=None):
            self.assertIsNone(self.setup.existing_server())
        self.assertFalse(record.exists())

    def test_runtime_jwt_symlink_rejected_before_db_tools(self):
        victim = self.repo / "existing-key"
        victim.write_text("x" * 40)
        (self.setup.state / "jwt.key").symlink_to(victim)
        with patch.object(m, "require_user"), self.assertRaises(m.SetupError) as error:
            try:
                self.setup.prepare()
            finally:
                if hasattr(self.setup, "lock"):
                    self.setup.lock.close()
        self.assertIn("シンボリックリンク", str(error.exception))
        self.assertEqual(victim.read_text(), "x" * 40)

    def test_runtime_data_symlink_rejected_before_db_tools(self):
        victim = self.repo / "existing-data"
        victim.mkdir()
        (self.setup.state / "data").symlink_to(victim, target_is_directory=True)
        with patch.object(m, "require_user"), self.assertRaises(m.SetupError) as error:
            try:
                self.setup.prepare()
            finally:
                if hasattr(self.setup, "lock"):
                    self.setup.lock.close()
        self.assertIn("シンボリックリンク", str(error.exception))
        self.assertEqual(list(victim.iterdir()), [])
    def test_runtime_jwt_permissions_and_hardlinks_are_not_repaired(self):
        key = self.setup.state / "jwt.key"
        m.private_file(key, create="k" * 40)
        key.chmod(0o644)
        with patch.object(m, "require_user"), self.assertRaises(m.SetupError) as error:
            self.setup.prepare()
        self.assertIn("秘密ファイル", str(error.exception))
        self.assertEqual(key.stat().st_mode & 0o777, 0o644)
        key.chmod(0o600)
        alias = self.repo / "linked-key"
        os.link(key, alias)
        with patch.object(m, "require_user"), self.assertRaises(m.SetupError) as error:
            self.setup.prepare()
        self.assertIn("秘密ファイル", str(error.exception))
        self.assertEqual(alias.read_text(), "k" * 40)
    def test_legacy_jwt_and_invalid_key_are_checked_before_go_migration(self):
        data = self.setup.state / "data"
        data.mkdir(mode=0o700)
        key = data / "jwt.key"
        m.private_file(key, create="too-short")
        with patch.object(m, "require_user"), self.assertRaises(m.SetupError) as error:
            self.setup.prepare()
        self.assertIn("JWT", str(error.exception))
        self.assertEqual(key.read_text(), "too-short")
        self.assertFalse((self.setup.state / "jwt.key").exists())

if __name__ == "__main__":
    unittest.main()
