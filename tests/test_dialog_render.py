# SPDX-License-Identifier: AGPL-3.0
import importlib.util
import os
from pathlib import Path
import time
import gi
gi.require_version('Gtk', '3.0')
from gi.repository import Gtk, Gdk, GLib

spec = importlib.util.spec_from_file_location('host_dialog', Path(__file__).parents[1] / 'desktop/p2premote-dialog.py')
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class Service:
    def __init__(self):
        self.operations = []
    def open(self):
        self.operations.append('open')
        return 'https://viewer.example/#invite=private-test-invitation'
    def renew(self):
        self.operations.append('renew')
        return 'https://viewer.example/#invite=another-private-invitation'
    def stop(self):
        self.operations.append('stop')


def descendants(widget):
    yield widget
    if isinstance(widget, Gtk.Container):
        for child in widget.get_children():
            yield from descendants(child)


service = Service()
phase = 0
failure = None
started = time.monotonic()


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
        if phase == 0 and entry.get_text().endswith('private-test-invitation') and buttons['Copia link'].get_sensitive():
            preview = os.environ.get('P2PREMOTE_DIALOG_PREVIEW')
            if preview:
                width, height = window.get_size()
                Gdk.pixbuf_get_from_window(window.get_window(), 0, 0, width, height).savev(preview, 'png', [], [])
            buttons['Copia link'].emit('clicked')
            assert Gtk.Clipboard.get(Gdk.SELECTION_CLIPBOARD).wait_for_text() == entry.get_text()
            buttons['Nuovo link'].emit('clicked')
            phase = 1
        elif phase == 1 and entry.get_text().endswith('another-private-invitation') and buttons['Ferma servizio'].get_sensitive():
            buttons['Ferma servizio'].emit('clicked')
            phase = 2
        elif phase == 2 and not entry.get_text():
            assert service.operations == ['open', 'renew', 'stop']
            window.destroy()
            return False
        return True
    except BaseException as error:
        failure = error
        Gtk.main_quit()
        return False


GLib.timeout_add(50, check)
module.run_dialog(service)
if failure:
    raise failure
assert phase == 2
print('PASS: dialog opens, copies private link, rotates it, and stops its service')
