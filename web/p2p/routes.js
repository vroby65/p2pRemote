// SPDX-License-Identifier: AGPL-3.0
export function displayURL(id) {
  const url = new URL(location.href);
  if (window.__p2pMode) {
    if (id) url.searchParams.set('display', id);
    else url.searchParams.delete('display');
    return url.pathname + url.search + url.hash;
  }
  return id ? '/display/' + encodeURIComponent(id) + url.search : '/';
}
export function requestedDisplay() {
  if (window.__p2pMode) return new URLSearchParams(location.search).get('display');
  return location.pathname.split('/')[1] === 'display' ? decodeURIComponent(location.pathname.split('/')[2] || '') : null;
}
