# SPDX-License-Identifier: AGPL-3.0
import importlib.util
import os
from pathlib import Path
import time
from unittest.mock import patch
import gi
gi.require_version('Gtk', '3.0')
gi.require_version('XApp', '1.0')
from gi.repository import Gtk, Gdk, GLib, Gio, XApp

spec = importlib.util.spec_from_file_location('host_dialog', Path(__file__).parents[1] / 'desktop/p2premote-dialog.py')
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class Service:
    def __init__(self):
        self.operations = []
        self.stop_attempts = 0
    def open(self):
        self.operations.append('open')
        return 'https://viewer.example/#invite=private-test-invitation'
    def renew(self):
        self.operations.append('renew')
        return 'https://viewer.example/#invite=another-private-invitation'
    def stop(self):
        self.operations.append('stop')
        self.stop_attempts += 1
        if self.stop_attempts == 1:
            raise RuntimeError('Could not stop the service. Try again.')


def descendants(widget):
    yield widget
    if isinstance(widget, Gtk.Container):
        for child in widget.get_children():
            yield from descendants(child)


def status_text(window):
    return ' '.join(widget.get_text() for widget in descendants(window) if isinstance(widget, Gtk.Label))


service = Service()
phase = 0
failure = None
started = time.monotonic()
tray_icons = []
set_icon_name = XApp.StatusIcon.set_icon_name


def record_icon_name(icon, name):
    tray_icons.append(name)
    set_icon_name(icon, name)


def check():
    global phase, failure
    try:
        assert time.monotonic() - started < 8, 'Dialog did not reach expected state'
        windows = [window for window in Gtk.Window.list_toplevels() if window.get_title() == 'p2pRemote']
        if not windows:
            return True
        window = windows[0]
        widgets = list(descendants(window))
        entry = next(widget for widget in widgets if isinstance(widget, Gtk.Entry))
        buttons = {widget.get_label(): widget for widget in widgets if isinstance(widget, Gtk.Button)}
        if phase == 0 and entry.get_text().endswith('private-test-invitation') and buttons['Close'].get_sensitive():
            assert 'Show QR code' not in buttons
            assert window.get_icon() is not None, 'Window should use the p2pRemote icon'
            icon_path = Path(tray_icons[-1])
            assert icon_path.is_file() and icon_path.name == 'icon.svg', 'Tray should use the packaged icon'
            preview = os.environ.get('P2PREMOTE_DIALOG_PREVIEW')
            if preview:
                width, height = window.get_size()
                Gdk.pixbuf_get_from_window(window.get_window(), 0, 0, width, height).savev(preview, 'png', [], [])
            buttons['Close'].emit('clicked')
            assert not window.get_visible()
            phase = 1
        elif phase == 1 and not window.get_visible():
            application = Gio.Application.get_default()
            assert application is not None
            application.activate()
            assert window.get_visible()
            phase = 2
        elif phase == 2 and window.get_visible():
            assert Gtk.Clipboard.get(Gdk.SELECTION_CLIPBOARD)
            buttons['Copy link'].emit('clicked')
            assert Gtk.Clipboard.get(Gdk.SELECTION_CLIPBOARD).wait_for_text() == entry.get_text()
            buttons['New link'].emit('clicked')
            phase = 3
        elif phase == 3 and entry.get_text().endswith('another-private-invitation') and buttons['Stop service'].get_sensitive():
            buttons['Stop service'].emit('clicked')
            phase = 4
        elif phase == 4 and 'Could not stop the service' in status_text(window):
            assert entry.get_text().endswith('another-private-invitation')
            assert buttons['Stop service'].get_sensitive()
            buttons['Stop service'].emit('clicked')
            phase = 5
        return True
    except BaseException as error:
        failure = error
        application = Gio.Application.get_default()
        if application is not None:
            application.quit()
        return False


GLib.timeout_add(50, check)
with patch.object(XApp.StatusIcon, 'set_icon_name', record_icon_name):
    module.run_dialog(service)
if failure:
    raise failure
assert phase == 5
assert service.operations == ['open', 'renew', 'stop', 'stop']
print('PASS: dialog hides in tray, reopens its instance, preserves a failed stop, and exits after retry')
