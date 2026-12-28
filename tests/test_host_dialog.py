# SPDX-License-Identifier: AGPL-3.0
import importlib.util
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('host_dialog', Path(__file__).parents[1] / 'desktop/p2premote-dialog.py')
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class HostDialogTests(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.config = Path(self.directory.name)
        (self.config / 'config.json').write_text('{}')
        self.host = module.HostService('/application/p2pRemote', self.config)

    def check_open(self, active):
        calls = []
        def execute(args, **kwargs):
            calls.append(args)
            code = 0 if active or 'is-active' not in args else 3
            return subprocess.CompletedProcess(args, code, stdout='https://viewer.example/#private-invitation\n', stderr='')
        with patch.object(module.subprocess, 'run', side_effect=execute), patch.object(self.host, 'wait_ready') as ready:
            self.assertEqual(self.host.open(), 'https://viewer.example/#private-invitation')
        ready.assert_called_once()
        self.assertIn('link' if active else 'renew-link', calls[1])
        self.assertEqual(calls[-1], ['systemctl', '--user', 'start', 'p2premote.service'])
        self.assertFalse(any('xdg-open' in command for command in calls))
        self.assertEqual({arg for command in calls for arg in command if arg.endswith('.service')}, {'p2premote.service'})
        self.assertFalse(any('mirotalk.service' in command for command in calls))

    def test_bare_launch_starts_only_own_service_and_returns_share_link(self):
        self.check_open(False)

    def test_reopening_dialog_preserves_active_link(self):
        self.check_open(True)

    def test_stop_revokes_invitation(self):
        invitation = self.config / 'invitation.json'
        invitation.write_text('private credential')
        with patch.object(module.subprocess, 'run', return_value=subprocess.CompletedProcess([], 0)) as run:
            self.host.stop()
        self.assertFalse(invitation.exists())
        self.assertEqual(run.call_args.args[0], ['systemctl', '--user', 'stop', 'p2premote.service'])

    def test_failed_stop_keeps_service_link_and_allows_retry(self):
        invitation = self.config / 'invitation.json'
        invitation.write_text('private credential')
        with patch.object(module.subprocess, 'run', return_value=subprocess.CompletedProcess([], 1)):
            with self.assertRaisesRegex(RuntimeError, 'stop the p2pRemote service'):
                self.host.stop()
        self.assertEqual(invitation.read_text(), 'private credential')

    def test_errors_never_expose_link_output(self):
        with patch.object(module.subprocess, 'run', return_value=subprocess.CompletedProcess([], 1, stdout='PRIVATE LINK', stderr='PRIVATE LINK')):
            with self.assertRaises(RuntimeError) as error:
                self.host.cli('link')
        self.assertNotIn('PRIVATE', str(error.exception))

if __name__ == '__main__':
    unittest.main()
