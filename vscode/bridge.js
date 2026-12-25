// Runs in the webview before app.js: carries the designer's calls to extension.js and its messages back.
(() => {
  const vscode = acquireVsCodeApi(), open = new Map();
  let id = 0;
  window.fyneformHost = m => vscode.postMessage(m);
  window.fyneformIDE = {
    call: (method, params) => new Promise((ok, fail) => {
      open.set(++id, { ok, fail });
      vscode.postMessage({ type: 'call', id, method, params });
    }),
    on: null, // set by app.js
  };
  addEventListener('message', e => {
    const m = e.data;
    if (m.type !== 'reply') return window.fyneformIDE.on?.(m);
    const call = open.get(m.id);
    open.delete(m.id);
    if (m.error !== undefined) call?.fail(new Error(m.error)); else call?.ok(m.result);
  });
})();
