import { api } from './api.js';
import { el } from './panel-stream.js';

export function renderFilesPanel(content, sendFiles) {
  function button(label, action) {
    const control = el('button', label);
    control.type = 'button';
    control.onclick = action;
    return control;
  }
  const box = el('div', null, 'filesPanel');
  const upload = el('section');
  const destination = el('select');
  for (const [value, label] of [['downloads', 'Downloads'], ['desktop', 'Desktop']]) {
    const option = el('option', label);
    option.value = value;
    destination.append(option);
  }
  const destinationLabel = el('label', 'Send to remote ');
  destinationLabel.append(destination);
  const status = el('p', '', 'sub');
  status.setAttribute('role', 'status');
  const choose = folders => {
    const picker = el('input');
    picker.type = 'file';
    picker.multiple = true;
    if (folders) picker.setAttribute('webkitdirectory', '');
    picker.onchange = async () => {
      if (!box.isConnected || !picker.files.length) return;
      try {
        await sendFiles(Array.from(picker.files), destination.value);
        status.textContent = 'Transfer queued';
      } catch {
        status.textContent = 'Could not queue the transfer';
      }
    };
    picker.click();
  };
  const drop = el('p', 'Drop files or folders here to include empty folders.', 'sub dropZone');
  drop.dataset.dest = destination.value;
  destination.onchange = () => { drop.dataset.dest = destination.value; };
  upload.append(destinationLabel, button('Choose files', () => choose(false)),
    button('Choose folder', () => choose(true)), drop, status);

  const download = el('section');
  const navigation = el('div', null, 'fileActions');
  const entries = el('div', null, 'fileEntries');
  let generation = 0;
  let folder = '.';
  async function save(name) {
    status.textContent = 'Downloading…';
    try {
      await window.p2pRemote.downloadPath(name);
      status.textContent = 'Download complete';
    } catch (error) {
      status.textContent = error.message || 'Download failed';
    }
  }
  async function browse(name) {
    const current = ++generation;
    navigation.replaceChildren();
    entries.textContent = 'Loading folder…';
    try {
      const list = await api('/api/files/browse?' + new URLSearchParams({ path: name }));
      if (!box.isConnected || generation !== current) return;
      folder = name;
      const up = button('Up', () => browse(folder.includes('/') ? folder.slice(0, folder.lastIndexOf('/')) : '.'));
      up.disabled = folder === '.';
      navigation.append(up, el('span', folder === '.' ? 'Home' : folder));
      if (folder !== '.') navigation.append(button('Download folder as ZIP', () => save(folder)));
      entries.replaceChildren();
      for (const entry of list) {
        const path = folder === '.' ? entry.name : folder + '/' + entry.name;
        const row = el('div', null, 'fileActions');
        row.append(entry.directory ? button(entry.name, () => browse(path)) : el('span', entry.name),
          button(entry.directory ? 'Download ZIP' : 'Download', () => save(path)));
        entries.append(row);
      }
      if (!list.length) entries.textContent = 'This folder is empty.';
    } catch (error) {
      if (!box.isConnected || generation !== current) return;
      entries.replaceChildren(el('p', error.message || 'Could not open folder'), button('Back to home', () => browse('.')));
    }
  }
  download.append(el('div', 'Download from remote'), navigation, entries);
  box.append(upload, download);
  content.append(box);
  void browse('.');
}
