// SPDX-License-Identifier: AGPL-3.0
(() => {
  window.__p2pMode = true;
  const originalFetch = window.fetch.bind(window);
  const moduleURL = new URL('./app.js?v=desktop-10', document.currentScript.src);
  const ready = import(moduleURL).then(module => module.init());
  window.p2pReady = ready;
  window.fetch = async (input, options) => {
    const url = new URL(typeof input === 'string' ? input : input.url, location.href);
    if (url.origin === location.origin && url.pathname.startsWith('/api/')) {
      const api = await ready;
      if (!api) throw new Error('Invalid invitation');
      return api.fetch(url.pathname + url.search, options);
    }
    return originalFetch(input, options);
  };
})();
