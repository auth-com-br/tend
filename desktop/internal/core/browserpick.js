// What the extension's picking script (internal/browserext/extension/
// content.js) asks of chrome.runtime, for tend-desktop's tabs, where there is
// no extension: messages go to the window as console lines ("tend-msg:"),
// which Browser.qml reads, and the window answers through __tendDeliver. A
// page can write such lines too, so the window treats what they say as the
// page's, never as an order: they carry picked elements, as the extension's
// messages do, and nothing else.
(function () {
  if (window.__tendShim) return;
  window.__tendShim = true;
  const listeners = [];
  const waiting = new Map();
  let n = 0;
  const post = (body) => console.log("tend-msg:" + JSON.stringify(body));
  window.chrome = window.chrome || {};
  window.chrome.runtime = {
    sendMessage(msg) {
      if (msg && msg.type === "tend-load") {
        const id = ++n;
        return new Promise((resolve) => {
          waiting.set(id, resolve);
          post({ id, msg });
        });
      }
      post({ msg });
      return Promise.resolve();
    },
    onMessage: { addListener(f) { listeners.push(f); } },
  };
  window.__tendDeliver = (m) => {
    if (m && m.reply) {
      const resolve = waiting.get(m.reply);
      waiting.delete(m.reply);
      if (resolve) resolve(m.data);
      return;
    }
    for (const f of listeners) {
      try { f(m, {}, () => {}); } catch (e) { /* the page's own error */ }
    }
  };
})();
