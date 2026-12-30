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
  const main = el('section');
  const browser = el('section');
  browser.hidden = true;
  const status = el('p', '', 'sub');
  status.setAttribute('role', 'status');
  const drop = el('p', 'Drop files or folders here', 'sub dropZone');
  let destination = { kind: 'downloads', label: 'Downloads' };
  const changeFolder = button('', () => browse('destination', destination.path || '.'));
  function setDestination(kind, label, path) {
    destination = { kind, label, path };
    changeFolder.textContent = 'Save on remote PC: ' + label;
    drop.dataset.dest = kind;
    drop.dataset.path = path || '';
    drop.dataset.label = label;
  }
  setDestination('downloads', 'Downloads');

  function choose(folders) {
    const target = destination;
    const picker = el('input');
    picker.type = 'file';
    picker.multiple = true;
    if (folders) picker.setAttribute('webkitdirectory', '');
    picker.onchange = async () => {
      if (!box.isConnected || !picker.files.length) return;
      try {
        await sendFiles(Array.from(picker.files), target.kind, {
          destPath: target.path, targetLabel: target.path ? target.label : '',
        });
        status.textContent = 'Transfer queued';
      } catch {
        status.textContent = 'Could not queue the transfer';
      }
    };
    picker.click();
  }

  async function save(path, filename, control) {
    control.disabled = true;
    status.textContent = '';
    try {
      if (typeof window.showSaveFilePicker === 'function') {
        const handle = await window.showSaveFilePicker({ suggestedName: filename });
        status.textContent = 'Downloading…';
        const response = await window.p2pRemote.fetch('/api/files/download?' + new URLSearchParams({ path }));
        if (!response.ok) {
          await response.body?.cancel();
          throw new Error('Remote file unavailable');
        }
        let writable;
        try {
          writable = await handle.createWritable();
        } catch (error) {
          await response.body?.cancel();
          throw error;
        }
        await response.body.pipeTo(writable);
        status.textContent = 'File saved';
      } else {
        status.textContent = 'Downloading…';
        await window.p2pRemote.downloadPath(path);
        status.textContent = 'Download handed to the browser';
      }
    } catch (error) {
      status.textContent = error.name === 'AbortError' ? 'Download cancelled' : (error.message || 'Download failed');
    } finally {
      control.disabled = false;
    }
  }

  let pending;
  function closeBrowser() {
    pending?.abort();
    browser.hidden = true;
    browser.replaceChildren();
    main.hidden = false;
  }
  async function browse(mode, path) {
    pending?.abort();
    const { signal } = pending = new AbortController();
    const selectingDestination = mode === 'destination';
    main.hidden = true;
    browser.hidden = false;
    const navigation = el('div', null, 'fileActions');
    const up = button('Up', () => browse(mode, path.includes('/') ? path.slice(0, path.lastIndexOf('/')) : '.'));
    up.disabled = path === '.';
    navigation.append(button('Back to transfers', closeBrowser), up, el('span', path === '.' ? 'Home' : path));
    const entries = el('div', 'Loading folder…', 'fileEntries');
    browser.replaceChildren(navigation, entries);
    const select = (kind, label, target) => {
      setDestination(kind, label, target);
      closeBrowser();
      changeFolder.focus();
    };
    if (selectingDestination) {
      navigation.append(button('Downloads', () => select('downloads', 'Downloads')),
        button('Desktop', () => select('desktop', 'Desktop')));
    }
    const addDownload = (label, name, filename) => button(label, event => save(name, filename, event.currentTarget));
    try {
      const endpoint = selectingDestination ? 'destinations' : 'browse';
      const list = await api('/api/files/' + endpoint + '?' + new URLSearchParams({ path }), 'GET', undefined, { signal });
      if (!box.isConnected || signal.aborted) return;
      if (selectingDestination) {
        navigation.append(button('Save in this folder', () => select('home', path === '.' ? 'Home' : path, path)));
      } else if (path !== '.') {
        navigation.append(addDownload('Save folder as ZIP…', path, path.split('/').at(-1) + '.zip'));
      }
      entries.replaceChildren();
      for (const entry of list) {
        if (selectingDestination && !entry.directory) continue;
        const name = path === '.' ? entry.name : path + '/' + entry.name;
        const row = el('div', null, 'fileActions');
        row.append(entry.directory ? button(entry.name, () => browse(mode, name)) : el('span', entry.name));
        if (!selectingDestination) {
          row.append(addDownload(entry.directory ? 'Save ZIP…' : 'Save as…', name, entry.name + (entry.directory ? '.zip' : '')));
        }
        entries.append(row);
      }
      if (!entries.childElementCount) entries.textContent = selectingDestination ? 'No subfolders' : 'This folder is empty';
    } catch (error) {
      if (!box.isConnected || signal.aborted) return;
      entries.textContent = error.detail || error.message || 'Could not open folder';
    }
  }

  main.append(changeFolder, button('Send files…', () => choose(false)),
    button('Send a folder…', () => choose(true)), drop,
    button('Download from remote PC…', () => browse('download', '.')));
  box.append(main, browser, status);
  content.append(box);
}
