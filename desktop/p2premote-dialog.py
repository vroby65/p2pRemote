#!/usr/bin/python3
# SPDX-License-Identifier: AGPL-3.0
import argparse
import os
from pathlib import Path
import signal
import subprocess
import threading
import time
import urllib.request


class HostService:
    def __init__(self, binary, config_dir):
        self.binary = str(binary)
        self.config_dir = Path(config_dir)

    def cli(self, command):
        result = subprocess.run(
            [self.binary, '-config-dir', str(self.config_dir), command],
            capture_output=True, text=True, check=False)
        if result.returncode:
            # Never include command output: link output contains a credential.
            raise RuntimeError('Could not create the invitation link.')
        return result.stdout.strip()

    def service(self, *args, check=True):
        result = subprocess.run(['systemctl', '--user', *args], capture_output=True, text=True)
        if check and result.returncode:
            raise RuntimeError('Could not start or stop the p2pRemote service.')
        return result.returncode == 0

    def open(self):
        if not (self.config_dir / 'config.json').exists():
            raise RuntimeError('Missing p2pRemote configuration. Reinstall the application.')
        active = self.service('is-active', '--quiet', 'p2premote.service', check=False)
        link = self.cli('link' if active else 'renew-link')
        names = [name for name in ('DISPLAY', 'XAUTHORITY', 'XDG_SESSION_TYPE') if name in os.environ]
        if names:
            self.service('import-environment', *names)
        self.service('start', 'p2premote.service')
        self.wait_ready()
        return link

    def wait_ready(self):
        local = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        for _ in range(50):
            try:
                key = (self.config_dir / 'runtime/local.key').read_text().strip()
                request = urllib.request.Request('http://127.0.0.1:7446/api/status', headers={'X-p2pRemote-Local': key})
                with local.open(request, timeout=1) as response:
                    if response.status == 200:
                        return
            except (OSError, ValueError):
                pass
            time.sleep(.1)
        raise RuntimeError('The service is not responding. Another instance of p2pRemote may be running.')

    def renew(self):
        return self.cli('renew-link')

    def stop(self):
        self.service('stop', 'p2premote.service')
        (self.config_dir / 'invitation.json').unlink(missing_ok=True)


def run_dialog(controller):
    import gi
    gi.require_version('Gtk', '3.0')
    gi.require_version('XApp', '1.0')
    from gi.repository import Gtk, Gdk, GdkPixbuf, GLib, Gio, XApp

    class Dialog(Gtk.Application):
        def __init__(self):
            super().__init__(application_id='it.vroby.p2pRemote')
            self.window = None
            self.icon = None
            self.menu = None
            self.busy = False
            self.shutting_down = False

        def do_activate(self):
            if self.shutting_down:
                return
            if self.window is None:
                self.build()
                self.hold()
            self.show_window()

        def build(self):
            self.window = Gtk.Window(title='p2pRemote')
            self.window.set_application(self)
            self.window.set_default_size(620, 280)
            self.window.set_border_width(22)
            self.window.set_position(Gtk.WindowPosition.CENTER)
            self.window.connect('delete-event', lambda *_args: self.hide_window())
            box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=14)
            self.window.add(box)
            title = Gtk.Label()
            title.set_markup('<span size="x-large" weight="bold">Share this computer</span>')
            title.set_xalign(0)
            box.pack_start(title, False, False, 0)
            description = Gtk.Label(label='Send the private link to someone you trust.\nAnyone who opens it in a browser can control this PC.')
            description.set_xalign(0)
            description.set_line_wrap(True)
            box.pack_start(description, False, False, 0)
            self.entry = Gtk.Entry()
            self.entry.set_editable(False)
            self.entry.set_sensitive(False)
            self.entry.set_placeholder_text('Starting the service…')
            self.entry.set_tooltip_text('Private remote access link')
            self.entry.get_accessible().set_name('Link to control this PC')
            box.pack_start(self.entry, False, False, 0)
            self.status = Gtk.Label(label='Starting the service…')
            self.status.set_xalign(0)
            self.status.set_line_wrap(True)
            box.pack_start(self.status, False, False, 0)
            buttons = Gtk.ButtonBox(orientation=Gtk.Orientation.HORIZONTAL)
            buttons.set_layout(Gtk.ButtonBoxStyle.END)
            buttons.set_spacing(10)
            box.pack_end(buttons, False, False, 0)
            self.stop_button = Gtk.Button(label='Stop service')
            self.renew_button = Gtk.Button(label='New link')
            self.copy_button = Gtk.Button(label='Copy link')
            self.qr_button = Gtk.Button(label='Show QR code')
            self.qr_button.connect('clicked', self.show_qr)
            close_button = Gtk.Button(label='Close')
            for button in (self.stop_button, self.renew_button, self.copy_button, self.qr_button, close_button):
                buttons.add(button)
            close_button.connect('clicked', lambda _button: self.hide_window())
            self.copy_button.connect('clicked', self.copy_link)
            self.renew_button.connect('clicked', lambda _button: self.operation(
                controller.renew, 'Revoking the previous link…'))
            self.stop_button.connect('clicked', lambda _button: self.operation(
                controller.stop, 'Stopping the service…', stop=True))
            for button in (self.stop_button, self.renew_button, self.copy_button, self.qr_button):
                button.set_sensitive(False)
            source = Gtk.LinkButton.new_with_label('https://github.com/vroby65/p2pRemote', 'Source code (AGPL-3.0)')
            source.set_halign(Gtk.Align.START)
            box.pack_start(source, False, False, 0)
            self.menu = Gtk.Menu()
            open_item = Gtk.MenuItem(label='Open p2pRemote')
            open_item.connect('activate', lambda _item: self.show_window())
            self.stop_item = Gtk.MenuItem(label='Stop service and quit')
            self.stop_item.connect('activate', lambda _item: self.operation(
                controller.stop, 'Stopping the service…', stop=True))
            self.menu.append(open_item)
            self.menu.append(self.stop_item)
            self.menu.show_all()
            self.icon = XApp.StatusIcon.new_with_name('p2pRemote')
            self.icon.set_icon_name('preferences-desktop-remote-desktop')
            self.icon.set_tooltip_text('p2pRemote')
            self.icon.set_primary_menu(self.menu)
            self.icon.set_secondary_menu(self.menu)
            self.icon.connect('activate', lambda *_args: self.show_window())
            self.window.show_all()
            self.operation(controller.open, 'Starting the service…')

        def show_window(self):
            if self.window is None:
                return
            self.window.deiconify()
            self.window.show_all()
            self.window.present()

        def hide_window(self):
            if self.window is not None:
                self.window.hide()
            return True

        def copy_link(self, _button):
            clipboard = Gtk.Clipboard.get(Gdk.SELECTION_CLIPBOARD)
            clipboard.set_text(self.entry.get_text(), -1)
            clipboard.store()
            self.status.set_text('Link copied. Share it only with someone you trust.')

        def show_qr(self, _button):
            native = Path(__file__).resolve().with_name('p2premote-native')
            try:
                result = subprocess.run([native, 'invitation-qr'], input=self.entry.get_text().encode(),
                                        capture_output=True, check=True, timeout=3)
                loader = GdkPixbuf.PixbufLoader.new_with_type('pnm')
                loader.write(result.stdout)
                loader.close()
            except (OSError, subprocess.SubprocessError, GLib.Error):
                self.status.set_text('Could not generate a QR code. Use Copy link.')
                return
            dialog = Gtk.Dialog(title='Private invitation', transient_for=self.window, modal=True)
            dialog.add_button('Close', Gtk.ResponseType.CLOSE)
            content = dialog.get_content_area()
            content.set_border_width(12)
            content.add(Gtk.Image.new_from_pixbuf(loader.get_pixbuf()))
            content.add(Gtk.Label(label='Scan with a trusted device. Anyone with this invitation can control this PC.'))
            dialog.show_all()
            dialog.run()
            dialog.destroy()

        def set_controls(self, enabled):
            for button in (self.stop_button, self.renew_button, self.copy_button, self.qr_button):
                button.set_sensitive(enabled)
            self.stop_item.set_sensitive(enabled)
            self.icon.set_visible(True)

        def operation(self, action, message, stop=False):
            if self.busy or self.shutting_down:
                return
            self.busy = True
            self.set_controls(False)
            self.status.set_text(message)
            if stop:
                self.show_window()

            def complete(value, error):
                self.busy = False
                if self.shutting_down:
                    return False
                if error:
                    self.status.set_text(str(error))
                    self.set_controls(True)
                    self.show_window()
                    return False
                if stop:
                    self.entry.set_text('')
                    self.entry.set_sensitive(False)
                    self.status.set_text('Service stopped. The link has been revoked.')
                    self.shutting_down = True
                    self.icon.set_visible(False)
                    self.window.hide()
                    self.release()
                    self.quit()
                    return False
                self.entry.set_text(value)
                self.entry.set_position(0)
                self.entry.set_sensitive(True)
                self.status.set_text('The service is running. Closing this window keeps it active.\nStop the service to revoke the link and disconnect the viewer.')
                self.set_controls(True)
                return False

            def work():
                try:
                    value, error = action(), None
                except Exception as exc:
                    value, error = None, exc
                GLib.idle_add(complete, value, error)

            threading.Thread(target=work, daemon=True).start()

        def do_shutdown(self):
            if self.icon is not None:
                self.icon.set_visible(False)
            if self.menu is not None:
                self.menu.destroy()
            Gtk.Application.do_shutdown(self)

    application = Dialog()
    for signum in (signal.SIGINT, signal.SIGTERM):
        signal.signal(signum, lambda *_args: GLib.idle_add(application.quit))
    return application.run()


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--config-dir', required=True)
    args = parser.parse_args()
    run_dialog(HostService(Path(__file__).resolve().with_name('p2pRemote'), args.config_dir))
