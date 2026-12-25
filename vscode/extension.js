// @ts-check
// The VS Code side of the designer. The form is a normal text document, so VS Code itself takes care of undo,
// the unsaved mark, hot exit, renames and conflicts. This file puts the page of `fyneform design` into the
// editor, turns its edits into text edits, and has fyneform bring the Go code up to date after every save.
'use strict';
const vscode = require('vscode');
const { spawn, execFile } = require('node:child_process');
const { randomBytes } = require('node:crypto');
const fs = require('node:fs');
const http = require('node:http');
const os = require('node:os');
const path = require('node:path');

const VIEW = 'fyneform.designer';
/** What the page may ask the server for; save and load go through the document. */
const PASS = ['describe', 'render', 'assets', 'addAsset', 'listHandlers', 'systemFonts', 'useFont', 'removeHandler'];

/** @type {vscode.ExtensionContext} */ let context;
/** @type {vscode.LogOutputChannel} */ let log;
/** @type {Map<string, Designer>} */ const designers = new Map();

/** The fyneform program: the setting, else the one shipped in bin/. */
function program() {
  const own = vscode.workspace.getConfiguration('fyneform').get('path', '').trim();
  if (own) {
    if (!fs.existsSync(own)) throw new Error(`Das Programm aus der Einstellung fyneform.path gibt es nicht: ${own}`);
    return own;
  }
  const system = { darwin: 'darwin', win32: 'windows', linux: 'linux' }[process.platform], arch = { arm64: 'arm64', x64: 'amd64' }[process.arch];
  const file = path.join(context.extensionPath, 'bin', `fyneform-${system}-${arch}${process.platform === 'win32' ? '.exe' : ''}`);
  if (!system || !arch || !fs.existsSync(file)) throw new Error(`Für diesen Computer (${process.platform}, ${process.arch}) liegt kein fyneform bei. Trag ein eigenes in der Einstellung fyneform.path ein.`);
  try { fs.accessSync(file, fs.constants.X_OK); } catch { fs.chmodSync(file, 0o755); } // unpacking can drop the x bit
  return file;
}

/** One running `fyneform design`; it only ever touches its form file and the folder around it. */
class Server {
  /** @param {import('node:child_process').ChildProcessWithoutNullStreams} process @param {URL} url */
  constructor(process, url) {
    this.process = process;
    this.url = url;
    this.agent = new http.Agent({ keepAlive: true });
  }

  /** @param {string} file @param {() => void} onExit @returns {Promise<Server>} */
  static start(file, onExit) {
    return new Promise((ok, fail) => {
      // stdin stays open: on Windows its end tells the server that VS Code is gone.
      // Not in the form's folder: Windows could not rename or delete it then.
      const p = spawn(program(), ['design', '-open=false', file], { cwd: os.homedir(), windowsHide: true });
      let out = '', err = '', up = false;
      p.stdout.setEncoding('utf8').on('data', d => {
        if (up) return;
        out += d;
        const m = /^(http:\/\/\S+)\r?\n/m.exec(out);
        if (m) { up = true; ok(new Server(p, new URL(m[1]))); }
      });
      p.stderr.setEncoding('utf8').on('data', d => { if (!up) err += d; log.debug(d.trimEnd()); });
      p.on('error', e => fail(new Error(`fyneform ließ sich nicht starten: ${e.message}`)));
      p.on('exit', code => { onExit(); fail(new Error(err.trim() || `fyneform ist beendet (${code}).`)); });
    });
  }

  /** @param {string} route @param {object} [body] @returns {Promise<string>} */
  request(route, body) {
    return new Promise((ok, fail) => {
      const headers = body ? { 'Content-Type': 'application/json', 'X-Fyneform': this.url.hash.slice(1) } : {};
      const r = http.request(new URL(route, this.url), { method: body ? 'POST' : 'GET', headers, agent: this.agent }, res => {
        const parts = /** @type {Buffer[]} */ ([]);
        res.on('data', d => parts.push(d)).on('error', fail).on('end', () => {
          const text = Buffer.concat(parts).toString('utf8');
          res.statusCode === 200 ? ok(text) : fail(new Error(text.trim()));
        });
      });
      r.on('error', fail);
      r.end(body && JSON.stringify(body));
    });
  }

  stop() {
    this.agent.destroy();
    this.process.kill();
  }
}

class Designer {
  /** @param {vscode.TextDocument} doc @param {vscode.WebviewPanel} panel */
  constructor(doc, panel) {
    this.doc = doc;
    this.panel = panel;
    this.file = doc.uri.fsPath;
    this.dir = path.dirname(this.file);
    /** @type {Promise<Server> | null} */ this.starting = null;
    this.form = '';  // what the page shows, as JSON
    this.rev = 0;    // counts what the page was given; edits made on something older are void
    /** @type {string[][]} */ this.links = []; // handler names that changed with a control's name
    /** @type {Promise<any>} */ this.queue = Promise.resolve();     // edits, undo and saves in the order they were made
    /** @type {Promise<any>} */ this.generated = Promise.resolve(); // the last code generation

    const subs = [
      panel.webview.onDidReceiveMessage(m => this.receive(m)),
      panel.onDidChangeViewState(() => { if (panel.visible) this.post({ type: 'shown' }); }),
      vscode.workspace.onDidChangeTextDocument(e => { if (e.document === doc) this.changed(e); }),
      vscode.workspace.onDidSaveTextDocument(d => {
        if (d !== doc) return;
        this.post({ type: 'dirty', value: doc.isDirty });
        this.generate().catch(() => {}); // the page shows what went wrong
      }),
    ];
    panel.onDidDispose(() => {
      this.disposed = true;
      for (const s of subs) s.dispose();
      if (designers.get(doc.uri.toString()) === this) designers.delete(doc.uri.toString());
      // Closing with "Save" saves first: let the code be written before the server goes.
      this.generated.catch(() => {}).then(() => this.starting).then(s => s?.stop(), () => {});
    });
  }

  server() {
    if (this.starting) return this.starting;
    const forget = () => { if (this.starting === s) this.starting = null; };
    const s = this.starting = Server.start(this.file, forget);
    s.catch(forget); // so that "Noch einmal versuchen" does try again
    return s;
  }

  /** @param {string} method @param {object} [params] */
  async rpc(method, params) {
    const r = JSON.parse(await (await this.server()).request('/rpc', { id: 1, method, params }));
    if (r.error) throw new Error(r.error);
    return r.result;
  }

  /** @param {object} m */
  post(m) {
    if (!this.disposed) this.panel.webview.postMessage(m);
  }

  /** @template T @param {() => Promise<T>} job @returns {Promise<T>} */
  enqueue(job) {
    const run = this.queue.then(job);
    this.queue = run.catch(e => log.warn(String(e)));
    return run;
  }

  /** Puts the page into the editor. The server delivers it, so page and server always fit together. */
  async show() {
    const nonce = randomBytes(16).toString('hex');
    const csp = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'nonce-${nonce}'; style-src 'unsafe-inline'; img-src data: blob:; font-src data:">`;
    let html;
    try {
      const s = await this.server();
      const [index, css, js] = await Promise.all(['/', '/app.css', '/app.js'].map(f => s.request(f)));
      const bridge = await fs.promises.readFile(path.join(context.extensionPath, 'bridge.js'), 'utf8');
      const script = [bridge, js].map(code => `<script nonce="${nonce}">${code.replace(/<\/script/g, '<\\/script')}</script>`).join('\n');
      html = index
        .replace('<link rel="stylesheet" href="app.css">', () => `${csp}<style>${css}\nheader.tabs { display: none; }</style>`)
        .replace('<script src="app.js"></script>', () => script);
    } catch (e) {
      html = `<!doctype html><html lang="de"><head><meta charset="utf-8">${csp}</head><body><h3>Der Designer konnte nicht starten</h3>` +
        `<p style="white-space:pre-wrap">${escape(message(e))}</p><button id="again">Noch einmal versuchen</button>` +
        `<script nonce="${nonce}">const v = acquireVsCodeApi(); document.getElementById('again').onclick = () => v.postMessage({ type: 'reload' });</script></body></html>`;
    }
    if (!this.disposed) this.panel.webview.html = html;
  }

  /** @param {any} m */
  receive(m) {
    switch (m.type) {
      case 'call':
        this.call(m.method, m.params).then(
          result => this.post({ type: 'reply', id: m.id, result }),
          e => this.post({ type: 'reply', id: m.id, error: message(e) }));
        break;
      case 'edit':
        this.links = m.links;
        this.enqueue(() => this.edit(m)).catch(e => this.post({ type: 'notSaved', error: message(e) }));
        break;
      case 'undo':
      case 'redo':
        this.enqueue(async () => { await vscode.commands.executeCommand(m.type); });
        break;
      case 'open':
        openCode(m.file, m.line, this.panel.viewColumn).catch(e => vscode.window.showErrorMessage(message(e)));
        break;
      case 'reload':
        this.show();
        break;
    }
  }

  /** @param {string} method @param {any} params */
  async call(method, params) {
    if (method === 'save') return this.save();
    if (method === 'load') return this.enqueue(async () => {
      const r = await this.rpc('load', { text: this.doc.getText() });
      this.form = JSON.stringify(r.form);
      // Renamed handlers whose code has not moved yet; the page is new after a restart or in another window.
      this.links = this.doc.isDirty ? context.workspaceState.get(this.linksKey(r.form.name), []) : [];
      return { ...r, dirty: this.doc.isDirty, rev: ++this.rev, links: this.links };
    });
    if (!PASS.includes(method)) throw new Error(`unknown method ${method}`);
    if (method === 'removeHandler') await this.saveCode();
    return this.rpc(method, params);
  }

  /** By form name, not by file: the file may be renamed before the save. @param {string} form */
  linksKey(form) {
    return `links ${this.dir} ${form}`;
  }

  /** The page changed the form: one edit in the document, so one step for undo. @param {{form: string, rev: number}} m */
  async edit(m) {
    if (m.rev !== this.rev) return; // made on a form that undo or the text editor has replaced meanwhile
    const form = JSON.parse(m.form);
    if (this.links.length) context.workspaceState.update(this.linksKey(form.name), this.links);
    const text = await this.rpc('format', { form });
    if (m.rev !== this.rev) return;
    this.form = JSON.stringify(JSON.parse(text));
    if (text === plain(this.doc)) return this.post({ type: 'dirty', value: this.doc.isDirty });
    const e = new vscode.WorkspaceEdit();
    e.replace(this.doc.uri, new vscode.Range(0, 0, this.doc.lineCount, 0), text);
    if (!await vscode.workspace.applyEdit(e)) {
      this.form = '';
      this.changed();
      throw new Error('VS Code hat die Änderung nicht angenommen.');
    }
  }

  /** The document changed: by the page, by undo, in a text editor or on disk. @param {vscode.TextDocumentChangeEvent} [e] */
  changed(e) {
    this.post({ type: 'dirty', value: this.doc.isDirty });
    // Reloaded from disk, for example by git: the code there already has the form's name. To be found out now, an
    // auto save may come before the job below; isDirty is still false when an edit arrives, so it does not help.
    let disk = false;
    try { disk = !!e?.contentChanges.length && !e.reason && this.doc.getText() === fs.readFileSync(this.file, 'utf8'); } catch { /* the file is gone */ }
    this.enqueue(async () => {
      let r;
      try {
        r = await this.rpc('load', { text: this.doc.getText(), disk });
      } catch (e) {
        this.form = '';
        this.rev++; // the page must not write over text that is being edited
        return this.post({ type: 'broken', error: message(e) });
      }
      const form = JSON.stringify(r.form);
      if (form === this.form) return; // the page's own edit, or only the layout of the text
      this.form = form;
      this.post({ type: 'form', form: r.form, rev: ++this.rev, dirty: this.doc.isDirty });
    });
  }

  /** Saves the form if needed and brings the code up to date; rejects if either fails. */
  async save() {
    await this.enqueue(async () => {
      const before = this.generated;
      if (this.doc.isDirty && !await this.doc.save()) {
        this.post({ type: 'notSaved', error: 'Nicht gespeichert.' });
        throw new Error('Nicht gespeichert.');
      }
      if (this.generated === before) this.generate(); // nothing to save, but a handler may be missing in the code
    });
    await this.generated; // outside the queue: edits made meanwhile must reach the document
  }

  generate() {
    const run = this.generated.catch(() => {}).then(async () => {
      try {
        await this.saveCode();
        this.post({ type: 'saved', result: await this.rpc('generate', { links: this.links }) });
      } catch (e) {
        this.post({ type: 'notSaved', error: `Gespeichert, aber der Code ist nicht erzeugt: ${message(e)}` });
        throw e;
      }
    });
    run.catch(() => {});
    return this.generated = run;
  }

  /** fyneform edits the handler files on disk, so what is typed in them goes there first. */
  async saveCode() {
    for (const d of vscode.workspace.textDocuments)
      if (d.isDirty && d.uri.scheme === 'file' && d.fileName.endsWith('.go') && path.dirname(d.fileName) === this.dir && !await d.save())
        throw new Error(`${path.basename(d.fileName)} ließ sich nicht speichern.`);
  }
}

/** @param {unknown} e */
const message = e => e instanceof Error ? e.message : String(e);
/** @param {string} s */
const escape = s => s.replace(/[&<>]/g, c => `&#${c.charCodeAt(0)};`);
/** @param {vscode.TextDocument} d */
const plain = d => d.getText().replace(/\r\n/g, '\n');

/** Shows a line of a file fyneform has just written. @param {string} file @param {number} line @param {vscode.ViewColumn} [column] */
async function openCode(file, line, column) {
  const doc = await vscode.workspace.openTextDocument(file), disk = (await fs.promises.readFile(file, 'utf8')).replace(/\r\n/g, '\n');
  for (let i = 0; i < 40 && !doc.isDirty && plain(doc) !== disk; i++) await new Promise(r => setTimeout(r, 50)); // VS Code reloads an open file a moment later
  const at = new vscode.Position(Math.max(0, line - 1), 0);
  await vscode.window.showTextDocument(doc, { viewColumn: column, preview: false, selection: new vscode.Range(at, at) });
}

/** @param {string} cmd @param {string[]} args @param {string} cwd @returns {Promise<string>} */
const exec = (cmd, args, cwd) => new Promise((ok, fail) =>
  execFile(cmd, args, { cwd, windowsHide: true }, (e, out, err) => {
    if (!e) return ok(out);
    fail(new Error(cmd === 'go' && e.code === 'ENOENT' ? 'Go wurde nicht gefunden. Installiere es von go.dev/dl und starte VS Code neu.' : err.trim() || out.trim() || e.message));
  }));

const activeDesigner = () => [...designers.values()].find(d => d.panel.active);

/** @param {string} title @param {() => Promise<any>} job */
const progress = (title, job) => vscode.window.withProgress({ location: vscode.ProgressLocation.Notification, title }, job);

/** @param {vscode.Uri} [folder] */
async function newForm(folder) {
  const active = vscode.window.activeTextEditor?.document.uri;
  let dir = folder?.fsPath ?? (active?.scheme === 'file' ? path.dirname(active.fsPath) : activeDesigner()?.dir ?? vscode.workspace.workspaceFolders?.[0].uri.fsPath);
  dir ??= (await vscode.window.showOpenDialog({ canSelectFolders: true, canSelectFiles: false, openLabel: 'Formular hier anlegen' }))?.[0].fsPath;
  if (!dir) return;
  const name = await vscode.window.showInputBox({
    title: `Neues Fyne-Formular in ${path.basename(dir)}`, prompt: 'Name des Formulars, ein Go-Typ wie MainForm oder SettingsForm', value: 'MainForm',
    validateInput: s => /^[A-Z][A-Za-z0-9_]*$/.test(s) ? null : 'Der Name beginnt mit einem Großbuchstaben, danach Buchstaben, Ziffern und _.',
  });
  if (!name) return;
  const file = (await exec(program(), ['new', '-package', packageOf(dir), name, dir], dir)).trim();
  await vscode.commands.executeCommand('vscode.openWith', vscode.Uri.file(file), VIEW);

  let root = dir;
  while (!fs.existsSync(path.join(root, 'go.mod')) && path.dirname(root) !== root) root = path.dirname(root);
  if (!fs.existsSync(path.join(root, 'go.mod'))) {
    const yes = 'go.mod anlegen';
    if (await vscode.window.showInformationMessage(`${path.basename(dir)} ist noch kein Go-Modul. Ohne go.mod startet die App nicht.`, yes) !== yes) return;
    root = dir;
    await exec('go', ['mod', 'init', path.basename(dir).toLowerCase().replace(/[^a-z0-9._-]+/g, '-').replace(/^[-.]+|[-.]+$/g, '') || 'app'], root);
  }
  // The code imports Fyne packages the module may not list yet.
  await progress('go mod tidy', () => exec('go', ['mod', 'tidy'], root));
}

/** The package of the Go files already in dir, so the form fits in; main for an empty folder. @param {string} dir */
function packageOf(dir) {
  for (const f of fs.readdirSync(dir)) {
    if (!f.endsWith('.go') || f.endsWith('_test.go')) continue;
    const m = /^package\s+(\w+)/m.exec(fs.readFileSync(path.join(dir, f), 'utf8'));
    if (m) return m[1];
  }
  return 'main';
}

/** The code file is named after the form, not after the form file. @param {vscode.Uri} uri */
async function code(uri) {
  const { name } = JSON.parse((await vscode.workspace.openTextDocument(uri)).getText());
  await openCode(path.join(path.dirname(uri.fsPath), `${name.toLowerCase()}.go`), 1);
}

/** @type {vscode.TaskExecution | undefined} */ let running;
/** @param {vscode.Uri} uri */
async function run(uri) {
  await designers.get(uri.toString())?.save();
  const dir = path.dirname(uri.fsPath);
  running?.terminate();
  const task = new vscode.Task({ type: 'fyneform' }, vscode.workspace.getWorkspaceFolder(uri) ?? vscode.TaskScope.Workspace,
    `go run ${path.basename(dir)}`, 'Fyne', vscode.workspace.workspaceFolders ? new vscode.ProcessExecution('go', ['run', '.'], { cwd: dir })
      : new vscode.ProcessExecution('go', ['run', '-C', dir, '.'], { cwd: os.homedir() })); // VS Code allows no other folder without a workspace
  task.presentationOptions = { reveal: vscode.TaskRevealKind.Always, clear: true, focus: false };
  running = await vscode.tasks.executeTask(task);
}

/** A new version of the designer may write other code: bring all forms of the workspace up to date once. */
async function regenerate() {
  const version = context.extension.packageJSON.version;
  if (context.workspaceState.get('generatedWith') === version) return;
  for (const f of vscode.workspace.workspaceFolders ?? []) {
    if (f.uri.scheme !== 'file') continue;
    const out = (await exec(program(), ['generate', f.uri.fsPath], f.uri.fsPath)).trim();
    if (out) vscode.window.showInformationMessage(`Code mit dem neuen Fyne Designer erzeugt: ${out.replace(/\n/g, ', ')}`);
  }
  await context.workspaceState.update('generatedWith', version);
}

/** @param {(...args: any[]) => Promise<any>} fn */
const command = fn => async (/** @type {any[]} */ ...args) => {
  try { await fn(...args); } catch (e) { vscode.window.showErrorMessage(message(e)); }
};
/** The form a command is for: the one it was called on, else the designer in front. @param {(uri: vscode.Uri) => Promise<any>} fn */
const onForm = fn => command(async uri => {
  const form = uri instanceof vscode.Uri ? uri : activeDesigner()?.doc.uri;
  if (form) await fn(form);
});

/** @param {vscode.ExtensionContext} c */
exports.activate = c => {
  context = c;
  log = vscode.window.createOutputChannel('Fyne Designer', { log: true });
  c.subscriptions.push(
    log,
    vscode.window.registerCustomEditorProvider(VIEW, {
      async resolveCustomTextEditor(doc, panel) {
        panel.webview.options = { enableScripts: true, localResourceRoots: [] };
        if (doc.uri.scheme !== 'file') { // for example the old side of a Git comparison
          panel.webview.html = '<p>Diese Fassung liegt nicht als Datei vor. Öffne sie mit „Reopen Editor With …“ als Text.</p>';
          return;
        }
        const d = new Designer(doc, panel);
        designers.set(doc.uri.toString(), d);
        await d.show();
      },
    }, { webviewOptions: { retainContextWhenHidden: true } }), // keeps selection, zoom and tab pages
    vscode.commands.registerCommand('fyneform.new', command(newForm)),
    vscode.commands.registerCommand('fyneform.run', onForm(run)),
    vscode.commands.registerCommand('fyneform.code', onForm(code)),
  );
  regenerate().catch(e => vscode.window.showWarningMessage(`Code nicht erzeugt: ${message(e)}`));
};
