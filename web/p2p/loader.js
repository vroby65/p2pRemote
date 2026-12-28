// SPDX-License-Identifier: AGPL-3.0
(() => {
  window.__p2pMode = true;
  const originalFetch = window.fetch.bind(window);
  window.__TAILREMOTE_I18N_BASE__ = new URL('../i18n', document.currentScript.src).href;
  const moduleURL = new URL('./app.js?v=0.2.0-rc1', document.currentScript.src);
  const ready = import(moduleURL).then(module => module.init());
  window.p2pReady = ready;
  window.fetch = async (input, options) => {
    const url = new URL(typeof input === 'string' ? input : input.url, location.href);
    if (url.origin === location.origin && url.pathname.startsWith('/api/')) return (await ready).fetch(url.pathname + url.search, options);
    return originalFetch(input, options);
  };
})();
