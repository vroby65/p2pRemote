#!/usr/bin/python3
# SPDX-License-Identifier: AGPL-3.0
import argparse
import os
from pathlib import Path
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
            raise RuntimeError('Impossibile preparare il collegamento di accesso.')
        return result.stdout.strip()

    def service(self, *args, check=True):
        result = subprocess.run(['systemctl', '--user', *args], capture_output=True, text=True)
        if check and result.returncode:
            raise RuntimeError('Impossibile avviare o fermare il servizio p2pRemote.')
        return result.returncode == 0

    def open(self):
        if not (self.config_dir / 'config.json').exists():
            raise RuntimeError('Configurazione p2pRemote mancante. Reinstalla l’applicazione.')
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
                request = urllib.request.Request('http://127.0.0.1:7446/api/status', headers={'X-TailRemote-Local': key})
                with local.open(request, timeout=1) as response:
                    if response.status == 200:
                        return
            except (OSError, ValueError):
                pass
            time.sleep(.1)
        raise RuntimeError('Il servizio non risponde. Potrebbe esserci un’altra istanza p2pRemote già aperta.')

    def renew(self):
        return self.cli('renew-link')

    def stop(self):
        self.service('stop', 'p2premote.service')
        (self.config_dir / 'invitation.json').unlink(missing_ok=True)


def run_dialog(controller):
    import gi
    gi.require_version('Gtk', '3.0')
    from gi.repository import Gtk, Gdk, GLib

    window = Gtk.Window(title='p2pRemote')
    window.set_default_size(620, 280)
    window.set_border_width(22)
    window.set_position(Gtk.WindowPosition.CENTER)
    window.connect('destroy', Gtk.main_quit)
    box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=14)
    window.add(box)
    title = Gtk.Label()
    title.set_markup('<span size="x-large" weight="bold">Condividi questo computer</span>')
    title.set_xalign(0)
    box.pack_start(title, False, False, 0)
    description = Gtk.Label(label='Invia il link tramite Telegram, posta o WhatsApp.\nChi lo riceve lo apre nel browser e può controllare questo PC.')
    description.set_xalign(0)
    description.set_line_wrap(True)
    box.pack_start(description, False, False, 0)
    entry = Gtk.Entry()
    entry.set_editable(False)
    entry.set_sensitive(False)
    entry.set_placeholder_text('Avvio del servizio…')
    entry.set_tooltip_text('Link privato di accesso remoto')
    entry.get_accessible().set_name('Indirizzo per controllare questo PC')
    box.pack_start(entry, False, False, 0)
    status = Gtk.Label(label='Avvio del servizio…')
    status.set_xalign(0)
    status.set_line_wrap(True)
    box.pack_start(status, False, False, 0)
    buttons = Gtk.ButtonBox(orientation=Gtk.Orientation.HORIZONTAL)
    buttons.set_layout(Gtk.ButtonBoxStyle.END)
    buttons.set_spacing(10)
    box.pack_end(buttons, False, False, 0)
    stop = Gtk.Button(label='Ferma servizio')
    renew = Gtk.Button(label='Nuovo link')
    copy = Gtk.Button(label='Copia link')
    close = Gtk.Button(label='Chiudi')
    for button in (stop, renew, copy, close):
        buttons.add(button)
    close.connect('clicked', lambda _: window.destroy())
    busy = False

    def operation(action, message):
        nonlocal busy
        if busy:
            return
        busy = True
        for button in (stop, renew, copy):
            button.set_sensitive(False)
        status.set_text(message)

        def complete(value, error):
            nonlocal busy
            busy = False
            if error:
                status.set_text(str(error))
                stop.set_sensitive(True)
                return False
            if value is None:
                entry.set_text('')
                entry.set_sensitive(False)
                status.set_text('Servizio fermato. Il link è stato revocato.')
            else:
                entry.set_text(value)
                entry.set_position(0)
                entry.set_sensitive(True)
                status.set_text('Servizio attivo. Il link è privato: condividilo solo con la persona desiderata.\nChiudere questa finestra lascia il servizio attivo.')
                for button in (stop, renew, copy):
                    button.set_sensitive(True)
            return False

        def work():
            try:
                value, error = action(), None
            except Exception as exc:
                value, error = None, exc
            GLib.idle_add(complete, value, error)
        threading.Thread(target=work, daemon=True).start()

    def copy_link(_):
        clipboard = Gtk.Clipboard.get(Gdk.SELECTION_CLIPBOARD)
        clipboard.set_text(entry.get_text(), -1)
        clipboard.store()
        status.set_text('Link copiato. Invialo alla persona che deve collegarsi.')

    copy.connect('clicked', copy_link)
    renew.connect('clicked', lambda _: operation(controller.renew, 'Revoca del link precedente…'))
    stop.connect('clicked', lambda _: operation(controller.stop, 'Arresto del servizio…'))
    for button in (stop, renew, copy):
        button.set_sensitive(False)
    window.show_all()
    operation(controller.open, 'Avvio del servizio…')
    Gtk.main()


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--config-dir', required=True)
    args = parser.parse_args()
    run_dialog(HostService(Path(__file__).resolve().with_name('p2pRemote'), args.config_dir))
