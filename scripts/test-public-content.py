#!/usr/bin/env python3
"""Exercise the privacy checks in temporary repositories using fictional data."""

import os
import shutil
import struct
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

CHECK = Path(__file__).with_name("check-public-content.py").resolve()


class PublicContentTest(unittest.TestCase):
    def setUp(self):
        workspace = tempfile.TemporaryDirectory(prefix="guaita-privacy-")
        self.addCleanup(workspace.cleanup)
        self.root = Path(workspace.name)
        self.env = {key: value for key, value in os.environ.items() if not key.startswith("GIT_")}
        self.env.update(GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull)
        self.git("init", "-q")
        self.git("config", "user.name", "Demo Contributor")
        self.git("config", "user.email", "contributor@example.test")
        self.git("commit", "--allow-empty", "-qm", "initial fixture")

    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.root, env=self.env)

    def stage(self, path, data):
        file = self.root / path
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_bytes(data)
        self.git("add", "--", path)

    def check(self, *args, input_data=b""):
        return subprocess.run([sys.executable, str(CHECK), *args], cwd=self.root, env=self.env,
                              input=input_data, capture_output=True, check=False)

    def test_checks_index_rather_than_working_tree(self):
        self.stage("demo.go", b'const example = "operator@workstation ~ %"\n')
        (self.root / "demo.go").write_bytes(b"/" + b"Users/demo-only/repository")
        clean = self.check("--staged")
        self.assertEqual(clean.returncode, 0, clean.stderr)
        self.git("add", "demo.go")
        rejected = self.check("--staged")
        self.assertEqual(rejected.returncode, 1)
        self.assertIn(b'"demo.go":1: local home path', rejected.stderr)
        self.assertNotIn(b"demo-only", rejected.stderr)

    def test_private_filename_and_value_are_detected(self):
        secret = b"sample-private-marker"
        (self.root / ".git/info/guaita-private-patterns").write_bytes(b"# Own list\n" + secret + b"\n")
        self.stage("fixture.go", secret.upper() + b"\n")
        self.stage(secret.decode() + ".md", b"Example.")
        self.stage("scratch/example.jsonl", b'{"type":"example"}\n')
        result = self.check("--staged")
        self.assertEqual(result.returncode, 1)
        self.assertIn(b"local private pattern", result.stderr)
        self.assertIn(b"<private path>", result.stderr)
        self.assertIn(b"private file or directory", result.stderr)
        self.assertNotIn(secret, result.stderr)
        self.assertNotIn(secret.upper(), result.stderr)

    def test_shell_prompt_credentials_and_image_metadata(self):
        prompt = b"sam@" + b"demo-host ~ %"
        self.stage("fixture.txt", b'fmt.Print("Example\\n' + prompt + b'")\n')
        token = b"gh" + b"p_" + b"X" * 40
        self.stage("example.txt", token)
        pairing = b"a4" * 32
        self.stage("pairing.txt", b"https://pairing.example/?token=" + pairing)
        image = b"\x89PNG\r\n\x1a\n" + struct.pack(">I4s", 0, b"tEXt") + bytes(4)
        self.stage("fixture.png", image)
        result = self.check("--staged")
        self.assertEqual(result.returncode, 1)
        for finding in (b"local shell prompt", b"credential token", b"literal pairing token", b"PNG text or EXIF metadata"):
            self.assertIn(finding, result.stderr)
        self.assertNotIn(token, result.stderr)
        self.assertNotIn(pairing, result.stderr)

    def test_pre_push_checks_private_content_removed_by_later_commit(self):
        base = self.git("rev-parse", "HEAD").strip()
        self.stage("temporary.log", b"fictional recording")
        self.git("commit", "-qm", "add temporary recording")
        private = self.git("rev-parse", "HEAD").strip()
        self.git("rm", "-q", "temporary.log")
        self.git("commit", "-qm", "remove temporary recording")
        tip = self.git("rev-parse", "HEAD").strip()
        update = b"refs/heads/example " + tip + b" refs/heads/example " + base + b"\n"
        result = self.check("--pre-push", "origin", input_data=update)
        self.assertEqual(result.returncode, 1)
        self.assertIn(private[:12] + b' "temporary.log"', result.stderr)

        # Existing remote history is outside the proposed update.
        update = b"refs/heads/example " + tip + b" refs/heads/example " + private + b"\n"
        clean = self.check("--pre-push", "origin", input_data=update)
        self.assertEqual(clean.returncode, 0, clean.stderr)

    def test_pre_push_checks_commit_messages(self):
        marker = b"fictional-only-private-commit-message"
        (self.root / ".git/info/guaita-private-patterns").write_bytes(marker + b"\n")
        base = self.git("rev-parse", "HEAD").strip()
        self.git("commit", "--allow-empty", "-qm", marker.decode())
        tip = self.git("rev-parse", "HEAD").strip()
        update = b"refs/heads/example " + tip + b" refs/heads/example " + base + b"\n"
        rejected = self.check("--pre-push", "origin", input_data=update)
        self.assertEqual(rejected.returncode, 1)
        self.assertIn(b'"commit message":1: local private pattern', rejected.stderr)
        self.assertNotIn(marker, rejected.stderr)

    def test_git_runs_both_hooks(self):
        scripts = self.root / "scripts"
        scripts.mkdir()
        shutil.copyfile(CHECK, scripts / CHECK.name)
        for name in ("pre-commit", "pre-push"):
            destination = self.root / ".git" / "hooks" / name
            shutil.copyfile(CHECK.parent / "git-hooks" / name, destination)
            destination.chmod(0o755)

        self.git("init", "--bare", "-q", "remote.git")
        self.git("remote", "add", "origin", "remote.git")
        self.git("push", "-q", "origin", "HEAD:refs/heads/example")
        base = self.git("rev-parse", "HEAD").strip()
        self.stage("example.log", b"Invented terminal output.\n")
        commit = subprocess.run(["git", "commit", "-qm", "record example"], cwd=self.root, env=self.env,
                                capture_output=True, check=False)
        self.assertNotEqual(commit.returncode, 0)
        self.assertIn(b"private file or directory", commit.stderr)

        self.git("commit", "--no-verify", "-qm", "record example")
        push = subprocess.run(["git", "push", "origin", "HEAD:refs/heads/example"], cwd=self.root, env=self.env,
                              capture_output=True, check=False)
        self.assertNotEqual(push.returncode, 0)
        self.assertIn(b"private file or directory", push.stderr)
        self.assertEqual(self.git("--git-dir=remote.git", "rev-parse", "refs/heads/example").strip(), base)


if __name__ == "__main__":
    unittest.main()
