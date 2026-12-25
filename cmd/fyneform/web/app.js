'use strict';
// Fyne Designer UI. The page holds the form JSON; the Go core renders it with real Fyne
// and writes files. Transport is one POST /rpc, so the IDE plugins can host the same page.
// In VS Code the form is a text document of the editor: there window.fyneformIDE carries the calls, and
// the editor owns undo, the unsaved mark and saving. The page reports edits and shows what it is given.

const $ = id => document.getElementById(id);
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
const upper1 = s => s.charAt(0).toUpperCase() + s.slice(1);
const lower1 = s => s.charAt(0).toLowerCase() + s.slice(1);
const isIdent = s => /^[A-Za-z_][A-Za-z0-9_]*$/.test(s);
const clone = o => JSON.parse(JSON.stringify(o));
const r2 = v => Math.round(v * 100) / 100;
const GRID = 8, MIN = 4, SNAP = 5;
const MAIN = '#mainMenu';
const token = location.hash.slice(1), ide = window.fyneformIDE;

const S = {
  file: '', form: null, kinds: {}, kindList: [], formKind: null, menuKind: null, icons: [],
  sel: null,          // primary selection: control, dialog or context menu name, MAIN, or null = the window
  extra: new Set(),   // further selected controls (Shift/Cmd-click, rubber band)
  boxes: new Map(),   // where Fyne drew each control in the last preview
  shown: {},          // tabs name -> page shown in the preview
  menuPath: null, menuOwner: null, // selected entry in the menu editor, as index path
  dark: false, // the system's setting, for forms without a theme of their own
  zoom: 1, grid: true, tab: 'props', search: '', dropTarget: null, guides: [], band: null,
  undo: [], redo: [], saved: '', fonts: [], images: [], clip: null,
  links: [],  // handler names changed together with a control's name: their code moves along on save
  unused: [], // handlers in the code whose control is gone
  sysFonts: null,
  closedGroups: new Set(), closedNodes: new Set(), closedProps: new Set(),
};

const LABELS = {
  text: 'Text', placeHolder: 'Platzhalter', wrapping: 'Umbruch', alignment: 'Ausrichtung', bold: 'Fett',
  italic: 'Kursiv', monospace: 'Monospace', importance: 'Wichtigkeit', checked: 'Angehakt', options: 'Einträge',
  selected: 'Ausgewählt', horizontal: 'Horizontal', min: 'Minimum', max: 'Maximum', step: 'Schrittweite',
  value: 'Wert', url: 'URL', textSize: 'Größe', textColor: 'Farbe', font: 'Schriftart', icon: 'Icon',
  file: 'Datei', fillMode: 'Füllmodus', minWidth: 'Min. Breite', minHeight: 'Min. Höhe', items: 'Einträge',
  showHeaderRow: 'Kopfzeile', columns: 'Spalten', title: 'Titel', subtitle: 'Untertitel', direction: 'Richtung',
  offset: 'Teilung', location: 'Reiter', backgroundColor: 'Hintergrund', borderColor: 'Rahmenfarbe',
  borderWidth: 'Rahmenbreite', cornerRadius: 'Eckenradius', primaryColor: 'Akzentfarbe', hidden: 'Versteckt',
  disabled: 'Deaktiviert', filter: 'Dateitypen', fileName: 'Dateiname', message: 'Text', width: 'Breite', height: 'Höhe',
  confirmText: 'Text Ja', dismissText: 'Text Nein',
};
const SLOT_DE = { top: 'Oben', bottom: 'Unten', left: 'Links', right: 'Rechts', center: 'Mitte' };
const isColor = s => /^#([0-9a-f]{6}|[0-9a-f]{8})$/i.test(s);

// ---------- server ----------

let rpcId = 0;
async function rpc(method, params) {
  if (ide) return ide.call(method, params);
  const r = await fetch('/rpc', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Fyneform': token },
    body: JSON.stringify({ id: ++rpcId, method, params }),
  });
  if (!r.ok) throw new Error((await r.text()).trim());
  const j = await r.json();
  if (j.error) throw new Error(j.error);
  return j.result;
}

// Picture pixels per form pixel: what the screen can show, but a big zoom must not make every
// picture slow: Fyne blurs the shadow of a Card in software. Never below 1, where Fyne drops thin lines.
const sharpness = () => Math.min(Math.max(1, S.zoom * (devicePixelRatio || 1)), Math.max(devicePixelRatio || 1, Math.sqrt(5e6 / (S.form.size.w * S.form.size.h))));

let inflight = false, again = false;
async function render() {
  if (inflight) { again = true; return; }
  inflight = true;
  const t = performance.now();
  try {
    let form = S.form;
    if (S.ghost && !S.ghost.done) { // while controls are dragged, draw everything else: the ghost shows them
      form = clone(form);
      walk(form.root, c => { if (c.children) c.children = c.children.filter(k => !S.ghost.names.includes(k.name)); });
    }
    const res = await rpc('render', { form, dark: S.dark, scale: sharpness(), pages: Object.values(S.shown) });
    $('shot').src = 'data:image/png;base64,' + res.png;
    for (const b of res.boxes) S.boxes.set(b.name, b); // a stripped control keeps its old box
    $('renderInfo').textContent = `Gerendert mit Fyne in ${Math.round(performance.now() - t)} ms`;
    if (S.renderErr) setMsg('');
    S.renderErr = false;
    if (!S.ghost && adoptSizes()) again = true;
    drawOverlay();
  } catch (e) {
    S.renderErr = true;
    setMsg(e.message, true);
  }
  inflight = false;
  if (again) { again = false; render(); }
  else if (S.ghost?.done) { S.ghost = null; $('ghost').hidden = true; } // the real controls are drawn again
}

// A panel or page sized by a layout container (tabs, split, box) keeps that size as the reference
// for its anchors, like the generated app. Fyne decides the size, so it comes from the preview.
function adoptSizes() {
  const sent = JSON.stringify(S.form) === S.sent; // not in the middle of a drag, whose end is still to be reported
  let changed = false;
  walk(S.form.root, (c, p) => {
    if (!p || isAnchor(p) || !isAnchor(c)) return;
    const b = S.boxes.get(c.name);
    if (!b || b.hidden) return;
    const old = c.bounds;
    if (old && Math.abs(old[2] - b.w) < .5 && Math.abs(old[3] - b.h) < .5) return;
    c.bounds = [0, 0, r2(b.w), r2(b.h)];
    if (old) applyAnchors(c, c.bounds[2] - old[2], c.bounds[3] - old[3]);
    changed = true;
  });
  if (changed) {
    if (sent) S.sent = JSON.stringify(S.form); // no edit of the user's: undo must not stop here. It goes along with the next one
    refresh();
  }
  return changed;
}

// The ghost is the dragged controls cut out of the last picture; it follows the mouse without a round trip.
function startGhost(names) {
  const L = layout();
  const bs = names.map(n => L.get(n));
  const x0 = Math.min(...bs.map(b => b.x)), y0 = Math.min(...bs.map(b => b.y));
  const x1 = Math.max(...bs.map(b => b.x + b.w)), y1 = Math.max(...bs.map(b => b.y + b.h));
  S.ghost = { names, lead: names[0], dx: bs[0].x - x0, dy: bs[0].y - y0, off: [0, 0], box: [x0, y0, x1 - x0, y1 - y0] };
  $('ghost').style.backgroundImage = `url("${$('shot').src}")`;
  sizeGhost();
  $('ghost').hidden = false;
}
function sizeGhost() {
  const [x, y, w, h] = S.ghost.box, z = S.zoom;
  Object.assign($('ghost').style, {
    width: w * z + 'px', height: h * z + 'px',
    backgroundSize: `${S.form.size.w * z}px ${S.form.size.h * z}px`,
    backgroundPosition: `${-x * z}px ${-y * z}px`,
  });
  moveGhost();
}
function moveGhost() {
  const n = layout().get(S.ghost.lead), z = S.zoom;
  if (!n) return; // deleted before the next picture
  const [ox, oy] = isAnchor(n.parent) ? [0, 0] : S.ghost.off;
  $('ghost').style.left = (n.x - S.ghost.dx + ox) * z + 'px';
  $('ghost').style.top = (n.y - S.ghost.dy + oy) * z + 'px';
}

// IDE plugins inject window.fyneformHost(message) to hear about saves, dirty state and jumps to code.
const host = msg => window.fyneformHost?.(msg);
let lastDirty = false;

function setMsg(text, isError = false) {
  $('msg').textContent = text;
  $('msg').className = isError && text ? 'err' : '';
}

// ---------- model ----------

const KIND = c => S.kinds[c.type];
const isAnchor = c => !!c && !!S.kinds[c.type]?.anchor;
const isContainer = c => !!c && !!S.kinds[c.type]?.container;

function walk(c, fn, parent = null) {
  fn(c, parent);
  for (const k of c.children || []) walk(k, fn, c);
}
function find(name) {
  let hit = null;
  walk(S.form.root, (c, p) => { if (c.name === name) hit = { c, p }; });
  return hit;
}
const findComp = name => (S.form.components || []).find(c => c.name === name);
const findMenu = name => (S.form.menus || []).find(m => m.name === name);
function walkMenus(fn) {
  const rec = items => { for (const m of items || []) { fn(m); rec(m.items); } };
  rec(S.form.mainMenu);
  rec(S.form.menus);
}
function allNames(except) {
  const s = new Set(['Window']);
  walk(S.form.root, c => { if (c !== except) for (const n of fieldNames(c.type, c.name)) { s.add(n); s.add(upper1(n)); } });
  for (const c of S.form.components || []) { s.add(c.name); s.add(upper1(c.name)); }
  walkMenus(m => m.name && s.add(m.name));
  return s;
}
// The Go fields a control takes: its own, and for data widgets the one with the entries.
const fieldNames = (type, name) => S.kinds[type]?.items ? [name, name + S.kinds[type].items.field] : [name];
const shownPage = tabs => tabs.children?.find(p => p.name === S.shown[tabs.name]) || tabs.children?.[0] || tabs;
// A free name: button -> button1 like WinForms. `also` holds names taken by controls not yet in the form.
function uniqueName(base, also = new Set(), type) {
  const taken = allNames(), fields = n => fieldNames(type, n);
  const free = name => fields(name).every(n => !taken.has(n) && !taken.has(upper1(n)) && !also.has(n));
  let name = base;
  if (/\d$/.test(base) || !free(base) || base.length <= 3 || S.kinds[upper1(base)]) {
    base = base.replace(/\d+$/, '');
    let n = 1;
    while (!free(base + n)) n++;
    name = base + n;
  }
  for (const n of fields(name)) also.add(n);
  return name;
}
// "Zuletzt geöffnet …" -> "zuletztGeoeffnet": a Go name from a label.
function identFrom(label) {
  const words = label.replace(/ä/g, 'ae').replace(/ö/g, 'oe').replace(/ü/g, 'ue').replace(/Ä/g, 'Ae').replace(/Ö/g, 'Oe').replace(/Ü/g, 'Ue').replace(/ß/g, 'ss')
    .split(/[^A-Za-z0-9]+/).filter(Boolean);
  const s = words.map((w, i) => i ? upper1(w.toLowerCase()) : w.toLowerCase()).join('');
  return /^[a-z]/.test(s) ? s : 'eintrag' + s;
}

// Absolute design-space boxes of every control, parents first. Children of Panel and Page are
// placed from their bounds (instant while dragging); everything else where Fyne drew it.
function layout() {
  const m = new Map();
  (function go(c, parent, px, py, hidden) {
    let x = px, y = py, w = 0, h = 0;
    if (!parent) [w, h] = [S.form.size.w, S.form.size.h];
    else if (isAnchor(parent)) [x, y, w, h] = [px + c.bounds[0], py + c.bounds[1], c.bounds[2], c.bounds[3]];
    else {
      const b = S.boxes.get(c.name);
      if (b) ({ x, y, w, h } = b);
      hidden = hidden || !b || !!b.hidden;
    }
    m.set(c.name, { c, parent, x, y, w, h, hidden });
    for (const k of c.children || []) go(k, c, x, y, hidden);
  })(S.form.root, null, 0, 0, false);
  return m;
}
const snap = v => S.grid ? Math.round(v / GRID) * GRID : Math.round(v);
const anchorsOf = c => (c.anchor && c.anchor.length ? c.anchor : ['top', 'left']);

function axis(pos, size, d, near, far) {
  if (near && far) return [pos, size + d];
  if (far) return [pos + d, size];
  if (near) return [pos, size];
  return [pos + d / 2, size];
}
// Same rule as the runtime anchor layout: resizing a panel moves or stretches its children.
function applyAnchors(panel, dw, dh) {
  if (!isAnchor(panel)) return;
  for (const c of panel.children || []) {
    if (!c.bounds) continue;
    const a = anchorsOf(c);
    const [x, w] = axis(c.bounds[0], c.bounds[2], dw, a.includes('left'), a.includes('right'));
    const [y, h] = axis(c.bounds[1], c.bounds[3], dh, a.includes('top'), a.includes('bottom'));
    const ddw = w - c.bounds[2], ddh = h - c.bounds[3];
    c.bounds = [x, y, w, h];
    if (ddw || ddh) applyAnchors(c, ddw, ddh);
  }
}

function checkpoint(snapshot = JSON.stringify(S.form)) {
  if (ide) return;
  S.undo.push(snapshot);
  if (S.undo.length > 200) S.undo.shift();
  S.redo = [];
}
function restore(from, to) {
  if (!from.length) return;
  to.push(JSON.stringify(S.form));
  S.form = JSON.parse(from.pop());
  if (S.sel && !selKind(S.sel)) S.sel = null;
  for (const n of S.extra) if (!find(n)) S.extra.delete(n);
  changed();
}
const undo = () => ide ? host({ type: 'undo' }) : restore(S.undo, S.redo);
const redo = () => ide ? host({ type: 'redo' }) : restore(S.redo, S.undo);

// Tells the IDE about an edit once it is complete; a drag is one edit.
function report(form) {
  if (endDrag || form === S.sent) return;
  S.sent = form;
  S.dirty = true;
  host({ type: 'edit', form, links: S.links, rev: S.rev });
}
// The IDE's text changed by undo, in the text editor or on disk: show that.
function show(m) {
  endDrag?.();
  S.rev = m.rev; // edits made before this one are void
  S.form = m.form;
  S.sent = JSON.stringify(S.form);
  S.dirty = m.dirty;
  if (S.sel && !selKind(S.sel)) S.sel = null;
  for (const n of S.extra) if (!find(n)) S.extra.delete(n);
  changed();
}

function changed() {
  refresh();
  render();
}
function refresh(props = true) {
  drawOverlay();
  drawMenubar();
  renderComps();
  renderUnused();
  renderTree();
  if (props) renderProps();
  const form = JSON.stringify(S.form);
  if (ide) report(form);
  const dirty = ide ? S.dirty : form !== S.saved;
  $('fileTab').textContent = (dirty ? '● ' : '') + S.file;
  $('fileTab').classList.toggle('dirty', dirty);
  $('save').classList.toggle('clean', !dirty);
  $('save').textContent = dirty ? 'Speichern' : '✓ Gespeichert';
  if (!ide && dirty !== lastDirty) { lastDirty = dirty; host({ type: 'dirty', value: dirty }); }
  for (const b of document.querySelectorAll('[data-theme]')) b.setAttribute('aria-pressed', b.dataset.theme === (S.form.theme || ''));
  $('undo').disabled = !ide && !S.undo.length;
  $('redo').disabled = !ide && !S.redo.length;
}

// What a selection name is: 'control', 'comp' (a dialog), 'menu' (a context menu), 'main' or null.
function selKind(name) {
  if (name === MAIN) return 'main';
  if (!name) return null;
  if (find(name)) return 'control';
  if (findComp(name)) return 'comp';
  if (findMenu(name)) return 'menu';
  return null;
}
const isSelected = name => name === S.sel || S.extra.has(name);
// The selected controls that share the primary's parent: the ones moved, copied and deleted together.
function selectedGroup() {
  const hit = S.sel && find(S.sel);
  if (!hit?.p) return [];
  return [hit.c, ...[...S.extra].map(n => find(n)).filter(h => h && h.p === hit.p && h.c !== hit.c).map(h => h.c)];
}

function select(name, add = false) {
  if (!S.renderErr) setMsg(''); // what it said was about something else
  if (add && name && find(name) && S.sel && find(S.sel)) {
    if (name === S.sel) { S.sel = [...S.extra][0] || null; S.extra.delete(S.sel); }
    else if (S.extra.has(name)) S.extra.delete(name);
    else S.extra.add(name);
  } else {
    S.sel = name;
    S.extra.clear();
  }
  if (S.sel !== S.menuOwner) { S.menuPath = null; S.menuOwner = S.sel; }
  if (showPagesOf(S.sel)) render();
  refresh();
}
// Selecting something on a tab page shows that page in the preview. Returns whether anything changed.
function showPagesOf(name) {
  if (!name || !find(name)) return false;
  const parentOf = new Map();
  walk(S.form.root, (k, p) => parentOf.set(k, p));
  let changed = false;
  for (let c = find(name).c, p = parentOf.get(c); p; c = p, p = parentOf.get(c))
    if (c.type === 'Page' && S.shown[p.name] !== c.name) { S.shown[p.name] = c.name; changed = true; }
  return changed;
}

// ---------- adding, moving, removing ----------

const handlerName = (c, ev) => 'on' + (c ? upper1(c.name) : '') + upper1(ev);

// Can `parent` take a control of `kind`? Returns an error text or ''. `moving` does not count.
function canHold(parent, kind, moving = null) {
  const pk = KIND(parent), k = S.kinds[kind];
  if (!pk?.container) return `${parent.name} ist kein Container.`;
  if (pk.childKind && kind !== pk.childKind) return `In ${parent.name} (${parent.type}) kommen nur Seiten (${pk.childKind}).`;
  if (k.parentKind && parent.type !== k.parentKind) return `Eine ${kind} gehört in einen ${k.parentKind}-Container.`;
  const n = (parent.children || []).filter(c => c !== moving).length;
  if (pk.maxChildren && n >= pk.maxChildren)
    return `${parent.name} (${parent.type}) hat schon ${pk.maxChildren === 1 ? 'einen Inhalt' : pk.maxChildren + ' Inhalte'}. Leg eine VBox oder ein Panel hinein, um mehr unterzubringen.`;
  if (pk.slots && !freeSlot(parent, null, moving)) return `Alle Bereiche von ${parent.name} sind belegt.`;
  return '';
}

// The region of a Border under the point if it is free, else the first free one.
function freeSlot(parent, at, moving) {
  const taken = new Set((parent.children || []).filter(c => c !== moving).map(c => c.slot));
  const b = at && layout().get(parent.name);
  if (b && b.w && b.h) {
    const rx = (at[0] - b.x) / b.w, ry = (at[1] - b.y) / b.h;
    const want = ry < .25 ? 'top' : ry > .75 ? 'bottom' : rx < .25 ? 'left' : rx > .75 ? 'right' : 'center';
    if (!taken.has(want)) return want;
  }
  return ['center', 'top', 'bottom', 'left', 'right'].find(s => !taken.has(s)) || null;
}

// Index in a list container for a drop at the point: before the first child the point is ahead of.
function dropIndex(parent, [x, y], moving) {
  const L = layout(), row = parent.type === 'HBox' || (parent.type === 'Split' && parent.props?.horizontal !== false);
  const kids = (parent.children || []).filter(c => c !== moving);
  const i = kids.findIndex(c => {
    const b = L.get(c.name);
    if (!b || b.hidden) return false;
    if (row) return x < b.x + b.w / 2;
    return y < b.y || (y < b.y + b.h && (parent.type === 'GridLayout' || parent.type === 'FormLayout' ? x < b.x + b.w / 2 : y < b.y + b.h / 2));
  });
  return i < 0 ? kids.length : i;
}

// At least this much of a control stays inside its panel, so it can always be grabbed again.
const VISIBLE = 16;
function keepInside(b, [w, h]) {
  b[0] = Math.max(Math.min(VISIBLE, b[2]) - b[2], Math.min(b[0], Math.max(0, w - VISIBLE)));
  b[1] = Math.max(Math.min(VISIBLE, b[3]) - b[3], Math.min(b[1], Math.max(0, h - VISIBLE)));
}
// The first spot of the panel, row by row, where a control of that size covers no other. null = none.
function freeSpot(panel, [w, h]) {
  const L = layout(), pb = L.get(panel.name), kids = (panel.children || []).map(c => L.get(c.name));
  for (let y = GRID * 2; y + h <= pb.h; y += GRID)
    for (let x = GRID * 2; x + w <= pb.w; x += GRID)
      if (!kids.some(k => pb.x + x < k.x + k.w + GRID && pb.x + x + w + GRID > k.x && pb.y + y < k.y + k.h + GRID && pb.y + y + h + GRID > k.y))
        return [pb.x + x, pb.y + y];
  return null;
}

// The bounds a control of that size gets in a panel when it is put at the design point.
function landing(panel, at, size) {
  const pb = layout().get(panel.name), b = [snap(at[0] - pb.x), snap(at[1] - pb.y), r2(size[0]), r2(size[1])];
  keepInside(b, [pb.w, pb.h]);
  return b;
}

// Put c into parent at the design point (absolute), the way that kind of parent places children.
function place(c, parent, at, size) {
  delete c.slot;
  if (isAnchor(parent)) {
    c.bounds = landing(parent, at, size);
    (parent.children ||= []).push(c);
    return;
  }
  delete c.anchor;
  if (isAnchor(c)) c.bounds = [0, 0, r2(size[0]), r2(size[1])]; // the layout sizes it; this is the anchor reference
  else delete c.bounds;
  if (KIND(parent).slots) c.slot = freeSlot(parent, at, c);
  (parent.children ||= []).splice(dropIndex(parent, at, c), 0, c);
}

function newControl(kind, also) {
  const k = S.kinds[kind], c = { type: kind, name: uniqueName(lower1(kind), also, kind) };
  if (k.props.some(p => p.name === 'text' && p.type === 'string')) c.props = { text: c.name }; // like WinForms: button1
  if (k.items) c.props = { items: k.items.default.slice() };
  else for (const e of k.events) if (e.required) (c.events ||= {})[e.name] = handlerName(c, e.name);
  return c;
}

function addControl(kind, parent, at) {
  const k = S.kinds[kind];
  if (k.component) return addComponent(kind);
  const err = canHold(parent, kind);
  if (err) return setMsg(err, true);
  if (!S.renderErr) setMsg('');
  checkpoint();
  const also = new Set(), c = newControl(kind, also);
  if (kind === 'Page') c.props = { title: 'Seite ' + ((parent.children || []).length + 1) };
  if (kind === 'Tabs') c.children = [1, 2].map(i => ({ ...newControl('Page', also), props: { title: 'Seite ' + i } }));
  if (kind === 'Image' && !isAnchor(parent)) c.props = { minWidth: k.defaultSize[0], minHeight: k.defaultSize[1] };
  place(c, parent, at, k.defaultSize);
  S.sel = c.name;
  S.extra.clear();
  showPagesOf(c.name);
  changed();
  $('overlay').querySelector('.ctl.sel')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
}

function addComponent(kind) {
  checkpoint();
  const c = newControl(kind);
  if (kind === 'ConfirmDialog') c.props = { title: 'Sicher?', message: 'Wirklich fortfahren?' };
  (S.form.components ||= []).push(c);
  S.sel = c.name;
  S.extra.clear();
  changed();
}

function addContextMenu() {
  checkpoint();
  const name = uniqueName('kontextMenu1');
  (S.form.menus ||= []).push({ name, items: [{ name: uniqueName('eintragItem'), label: 'Eintrag' }] });
  S.sel = S.menuOwner = name;
  S.extra.clear();
  S.menuPath = [0];
  changed();
}

function openMainMenu() {
  if (!S.form.mainMenu?.length) {
    checkpoint();
    S.form.mainMenu = [{ name: uniqueName('dateiMenu'), label: 'Datei', items: [{ name: uniqueName('beendenItem'), label: 'Beenden', shortcut: 'Mod+Q' }] }];
  }
  S.menuOwner = MAIN;
  S.menuPath = [0];
  S.sel = MAIN;
  S.extra.clear();
  changed();
}

function removeSelected() {
  const kind = selKind(S.sel);
  if ((kind === 'main' || kind === 'menu') && S.menuPath) return deleteMenuItem();
  checkpoint();
  if (kind === 'control') {
    const group = [S.sel, ...S.extra].map(n => find(n)).filter(h => h?.p);
    if (!group.length) { S.undo.pop(); return; }
    for (const { c, p } of group) p.children = p.children.filter(k => k !== c);
  } else if (kind === 'comp') {
    S.form.components = S.form.components.filter(c => c.name !== S.sel);
    if (!S.form.components.length) delete S.form.components;
  } else if (kind === 'menu') {
    const name = S.sel;
    S.form.menus = S.form.menus.filter(m => m.name !== name);
    if (!S.form.menus.length) delete S.form.menus;
    walk(S.form.root, c => { if (c.contextMenu === name) delete c.contextMenu; });
  } else if (kind === 'main') {
    delete S.form.mainMenu;
  } else { S.undo.pop(); return; }
  S.sel = null;
  S.extra.clear();
  changed();
}

// ---------- canvas ----------

const HANDLES = { nw: [0, 0], n: [.5, 0], ne: [1, 0], e: [1, .5], se: [1, 1], s: [.5, 1], sw: [0, 1], w: [0, .5] };
const CURSOR = { nw: 'nwse', se: 'nwse', ne: 'nesw', sw: 'nesw', n: 'ns', s: 'ns', e: 'ew', w: 'ew' };

function drawOverlay() {
  const z = S.zoom, f = S.form;
  $('win').style.width = f.size.w * z + 'px';
  $('content').style.width = f.size.w * z + 'px';
  $('content').style.height = f.size.h * z + 'px';
  $('winTitle').textContent = f.title || f.name;
  let html = '';
  for (const [name, n] of layout()) {
    if (!n.parent || n.hidden) continue;
    const sel = isSelected(name), primary = name === S.sel;
    const blank = S.boxes.get(name)?.blank;
    const cls = 'ctl' + (isContainer(n.c) ? ' panel' : '') + (blank ? ' blank' : '') + (sel ? ' sel' : '') + (name === S.dropTarget ? ' target' : '');
    html += `<div class="${cls}" data-name="${esc(name)}" style="left:${n.x * z}px;top:${n.y * z}px;width:${n.w * z}px;height:${n.h * z}px">`;
    if (blank && !n.c.children?.length) html += `<span class="what">${esc(name)} <i>${esc(n.c.type)}</i></span>`; // nothing of it is drawn, so say what is here
    if (primary && isAnchor(n.parent) && !S.extra.size)
      for (const [d, [fx, fy]] of Object.entries(HANDLES))
        html += `<span class="h" data-h="${d}" style="left:calc(${fx * 100}% - 4px);top:calc(${fy * 100}% - 4px);cursor:${CURSOR[d]}-resize"></span>`;
    if (primary) html += `<span class="tag">${esc(name)} ${Math.round(n.w)} × ${Math.round(n.h)}</span>`;
    html += '</div>';
  }
  for (const g of S.guides)
    html += g.x !== undefined
      ? `<div class="guide" style="left:${g.x * z}px;top:${g.y0 * z}px;height:${(g.y1 - g.y0) * z}px;width:1px"></div>`
      : `<div class="guide" style="top:${g.y * z}px;left:${g.x0 * z}px;width:${(g.x1 - g.x0) * z}px;height:1px"></div>`;
  if (S.band) {
    const [x0, y0, x1, y1] = S.band;
    html += `<div class="band" style="left:${Math.min(x0, x1) * z}px;top:${Math.min(y0, y1) * z}px;width:${Math.abs(x1 - x0) * z}px;height:${Math.abs(y1 - y0) * z}px"></div>`;
  }
  $('overlay').innerHTML = html;
}

// The window's menu bar, drawn above the content like on Windows and Linux (macOS puts it at the top of the screen).
function drawMenubar() {
  const mm = S.form.mainMenu || [];
  $('menubar').hidden = !mm.length;
  $('menubar').classList.toggle('sel', S.sel === MAIN);
  $('menubar').innerHTML = mm.map((m, i) => `<button data-mi="${i}">${esc(m.label)}</button>`).join('');
}
$('menubar').addEventListener('click', e => {
  const b = e.target.closest('[data-mi]');
  if (S.sel !== MAIN) select(MAIN);
  if (b) { S.menuPath = [+b.dataset.mi]; renderProps(); }
});

function designPoint(ev) {
  const r = $('content').getBoundingClientRect();
  return [(ev.clientX - r.left) / S.zoom, (ev.clientY - r.top) / S.zoom];
}
// Deepest visible container under the point; `skip` excludes controls and everything inside them.
function containerAt(x, y, skip = []) {
  let hit = S.form.root;
  const skipping = new Set();
  for (const s of skip) { const h = find(s); if (h) walk(h.c, c => skipping.add(c.name)); }
  for (const [name, n] of layout())
    if (n.parent && isContainer(n.c) && !n.hidden && !skipping.has(name) && x >= n.x && y >= n.y && x < n.x + n.w && y < n.y + n.h) hit = n.c;
  return hit;
}

// Snap lines: align the moving box's edges and centres with its siblings', within SNAP design pixels.
function alignToSiblings([x, y, w, h], siblings) {
  const guides = [];
  const best = (mine, theirs) => {
    let d = Infinity, at = 0;
    for (const m of mine) for (const t of theirs) if (Math.abs(t - m) < Math.abs(d)) { d = t - m; at = t; }
    return Math.abs(d) <= SNAP ? { d, at } : null;
  };
  const bx = best([x, x + w, x + w / 2], siblings.flatMap(s => [s.x, s.x + s.w, s.x + s.w / 2]));
  const by = best([y, y + h, y + h / 2], siblings.flatMap(s => [s.y, s.y + s.h, s.y + s.h / 2]));
  if (bx) x += bx.d;
  if (by) y += by.d;
  if (bx) guides.push({ x: bx.at, y0: Math.min(y, ...siblings.map(s => s.y)), y1: Math.max(y + h, ...siblings.map(s => s.y + s.h)) });
  if (by) guides.push({ y: by.at, x0: Math.min(x, ...siblings.map(s => s.x)), x1: Math.max(x + w, ...siblings.map(s => s.x + s.w)) });
  return { x, y, guides };
}

// While dragging, the cursor stays what the drag does, even off the handle it started on.
function dragCursor(c) {
  document.body.style.setProperty('--drag', c || '');
  document.body.classList.toggle('dragging', !!c);
}

// Ends the drag in progress. The mouse button may go up where the page does not hear it.
let endDrag = null;
function track(e, onMove, onUp, capture = true) {
  let held = false;
  const move = ev => {
    if (held && !ev.buttons) return stop(ev); // went up where nobody told us, e.g. over a native menu
    held ||= !!ev.buttons;
    onMove(ev);
  };
  const stop = ev => {
    if (endDrag !== stop) return;
    endDrag = null;
    removeEventListener('pointermove', move);
    removeEventListener('pointerup', stop);
    removeEventListener('pointercancel', stop);
    onUp(ev || e);
    if (ide) report(JSON.stringify(S.form)); // an edit that came in between was held back
  };
  endDrag = stop;
  if (capture) try { $('content').setPointerCapture(e.pointerId); } catch { /* the button is already up */ }
  addEventListener('pointermove', move);
  addEventListener('pointerup', stop);
  addEventListener('pointercancel', stop);
}

// Carries an entry of a list with the mouse. Not with the browser's own drag and drop, because the
// browser inside GoLand refuses that. onMove returns the cursor; onDrop gets null if it was cancelled.
// view scrolls while the mouse is held near its edge.
let carried = false;
function carry(e, label, view, onMove, onDrop) {
  let on = false, last, timer;
  document.activeElement?.blur(); // commit a field first: nothing is reported while a drag runs
  endDrag?.();
  const scroll = () => {
    const r = view.getBoundingClientRect(), x = last.clientX, y = last.clientY, was = [view.scrollLeft, view.scrollTop];
    if (x < r.left || x > r.right || y < r.top || y > r.bottom) return;
    const by = (p, from, to) => p < from + 24 ? -8 : p > to - 24 ? 8 : 0;
    view.scrollBy(by(x, r.left, r.right), by(y, r.top, r.bottom));
    if (was[0] !== view.scrollLeft || was[1] !== view.scrollTop) dragCursor(onMove(last));
  };
  track(e, ev => {
    if (!on) {
      if (Math.abs(ev.clientX - e.clientX) + Math.abs(ev.clientY - e.clientY) < 4) return;
      on = true;
      try { $('content').setPointerCapture(e.pointerId); } catch { /* the button is already up */ }
      document.body.classList.add('carrying');
      $('carry').textContent = label;
      $('carry').hidden = false;
      timer = setInterval(scroll, 16);
    }
    last = ev;
    $('carry').style.left = ev.clientX + 12 + 'px';
    $('carry').style.top = ev.clientY + 12 + 'px';
    dragCursor(onMove(ev));
  }, ev => {
    if (!on) return;
    clearInterval(timer);
    document.body.classList.remove('carrying');
    $('carry').hidden = true;
    dragCursor(null);
    carried = true; // the browser may send a click now, but this was none
    setTimeout(() => { carried = false; });
    onDrop(ev.type === 'pointerup' ? ev : null);
  }, false); // a plain click must still reach the entry
}
addEventListener('click', e => { if (carried) { carried = false; e.stopImmediatePropagation(); } }, true);

function startDrag(e, mode, name, dir) {
  const base = JSON.stringify(S.form), x0 = e.clientX, y0 = e.clientY;
  const group = mode === 'move' ? selectedGroup().map(c => c.name) : [name];
  const L0 = layout();
  let moved = false, last = e;
  const onMove = ev => {
    const dx = (ev.clientX - x0) / S.zoom, dy = (ev.clientY - y0) / S.zoom;
    if (!moved && Math.abs(ev.clientX - x0) + Math.abs(ev.clientY - y0) < 3) return;
    last = ev;
    if (!moved) {
      moved = true;
      lastPress = {}; // the next press is no double-click
      dragCursor(mode === 'form' ? 'nwse-resize' : mode === 'move' ? 'move' : CURSOR[dir] + '-resize');
      checkpoint(base);
      if (mode === 'move') { startGhost(group); render(); }
    }
    S.form = JSON.parse(base); // always from the start state, so snapping never drifts
    S.guides = [];
    if (mode === 'form') {
      const w = Math.max(80, snap(S.form.size.w + dx)), h = Math.max(40, snap(S.form.size.h + dy));
      applyAnchors(S.form.root, w - S.form.size.w, h - S.form.size.h);
      S.form.size = { w, h };
    } else if (mode === 'move') {
      const hit = find(name);
      if (isAnchor(hit.p)) {
        // The lead control snaps to the grid, then to its siblings; the others keep their offset.
        let nx = snap(hit.c.bounds[0] + dx), ny = snap(hit.c.bounds[1] + dy);
        const pb = L0.get(hit.p.name);
        const sibs = (hit.p.children || []).filter(c => !group.includes(c.name)).map(c => L0.get(c.name));
        if (sibs.length) {
          const a = alignToSiblings([pb.x + nx, pb.y + ny, hit.c.bounds[2], hit.c.bounds[3]], sibs);
          nx = a.x - pb.x; ny = a.y - pb.y; S.guides = a.guides;
        }
        const ddx = nx - hit.c.bounds[0], ddy = ny - hit.c.bounds[1];
        for (const n of group) { const b = find(n).c.bounds; b[0] += ddx; b[1] += ddy; }
      } else {
        S.ghost.off = [dx, dy];
      }
      const t = containerAt(...designPoint(ev), group);
      S.dropTarget = t !== hit.p ? t.name : null;
    } else {
      resize(find(name).c, dir, dx, dy);
    }
    drawOverlay();
    if (mode === 'move') moveGhost(); else render();
  };
  const onUp = ev => {
    if (ev.type !== 'pointerup') ev = last; // the drag was cut off: it ends where it was
    S.dropTarget = null;
    S.guides = [];
    dragCursor(null);
    if (!moved) return drawOverlay();
    if (mode === 'move') {
      dropGroup(group, designPoint(ev), [(ev.clientX - x0) / S.zoom, (ev.clientY - y0) / S.zoom]);
      moveGhost();
      S.ghost.done = true;
    }
    changed();
  };
  track(e, onMove, onUp);
}

// After a move: controls dropped on another container, or on a new spot in a list, move there.
function dropGroup(group, at, [dx, dy]) {
  const from = find(group[0]).p, target = containerAt(...at, group);
  const L = layout();
  if (target === from && isAnchor(target)) { // their bounds already follow the mouse
    const pb = L.get(from.name);
    for (const n of group) keepInside(find(n).c.bounds, [pb.w, pb.h]);
    return;
  }
  for (const n of group) {
    const { c, p } = find(n), b = L.get(n);
    const err = target === p ? '' : canHold(target, c.type, c);
    if (err) { setMsg(err, true); break; }
    p.children = p.children.filter(k => k !== c);
    // into a panel: where the control's corner landed; into a list: where the mouse is
    const corner = isAnchor(p) ? [b.x, b.y] : [b.x + dx, b.y + dy];
    place(c, target, isAnchor(target) ? corner : at, [b.w, b.h]);
  }
}

function resize(c, dir, dx, dy) {
  let [L, T, w, h] = c.bounds, R = L + w, B = T + h;
  if (dir.includes('w')) L = Math.min(snap(L + dx), R - MIN);
  if (dir.includes('e')) R = Math.max(snap(R + dx), L + MIN);
  if (dir.includes('n')) T = Math.min(snap(T + dy), B - MIN);
  if (dir.includes('s')) B = Math.max(snap(B + dy), T + MIN);
  c.bounds = [L, T, R - L, B - T];
  applyAnchors(c, R - L - w, B - T - h);
}

// Rubber band: selects the controls it touches inside the container where it started.
function startBand(e) {
  const start = designPoint(e), parent = containerAt(...start);
  dragCursor('crosshair');
  const onMove = ev => {
    S.band = [...start, ...designPoint(ev)];
    drawOverlay();
  };
  const onUp = () => {
    const band = S.band;
    S.band = null;
    dragCursor(null);
    if (!band) return select(parent === S.form.root ? null : parent.name);
    const [x0, x1] = [Math.min(band[0], band[2]), Math.max(band[0], band[2])], [y0, y1] = [Math.min(band[1], band[3]), Math.max(band[1], band[3])];
    const L = layout(), hits = (parent.children || []).filter(c => {
      const b = L.get(c.name);
      return !b.hidden && b.x < x1 && b.x + b.w > x0 && b.y < y1 && b.y + b.h > y0;
    }).map(c => c.name);
    S.sel = hits[0] || null;
    S.extra = new Set(hits.slice(1));
    refresh();
  };
  track(e, onMove, onUp);
}

let lastPress = {};
$('stage').addEventListener('pointerdown', e => {
  if (e.button !== 0 || e.target.closest('.titlebar, .menubar')) return;
  endDrag?.();
  const outside = !e.target.closest('#content');
  document.activeElement?.blur(); // commits a property field that is still being edited
  $('stage').focus({ preventScroll: true }); // so that copy and paste mean the controls
  // That may have renamed or moved the control under the mouse: look at what is there now.
  const target = outside || e.target.id === 'grip' ? e.target : document.elementFromPoint(e.clientX, e.clientY) || e.target;
  const ctl = target.closest('.ctl'), h = target.closest('.h'), name = ctl?.dataset.name;
  // The overlay is redrawn on every press, so the browser never sends dblclick: time it here. Only two
  // presses in a row on the same spot count, not one before and one after a click elsewhere.
  const p = lastPress, now = performance.now();
  const dbl = name && !h && p.name === name && now - p.t < 400 && Math.hypot(e.clientX - p.x, e.clientY - p.y) < 5;
  lastPress = dbl ? {} : { name, t: now, x: e.clientX, y: e.clientY };
  if (outside) {
    const r = $('stage').getBoundingClientRect();
    if (e.clientX - r.left < $('stage').clientWidth && e.clientY - r.top < $('stage').clientHeight) select(null); // not its scroll bars
    return;
  }
  e.preventDefault();
  if (e.ctrlKey && /Mac/.test(navigator.platform) && (target.id === 'grip' || !ctl || h)) return; // the context menu, which swallows the release
  if (target.id === 'grip') return startDrag(e, 'form');
  if (!ctl) return startBand(e);
  if (h) return startDrag(e, 'resize', name, h.dataset.h);
  if (e.shiftKey || e.metaKey || e.ctrlKey) return select(name, true);
  if (dbl) return openDefaultEvent(name);
  if (isContainer(find(name).c) && !isSelected(name)) return pressOnContainer(name, e);
  if (!isSelected(name)) select(name);
  else if (name !== S.sel) { S.extra.delete(name); S.extra.add(S.sel); S.sel = name; refresh(); }
  startDrag(e, 'move', name);
});
// Like WinForms: a click selects a container, a drag on one that is not selected draws a band
// inside it. Moving a container takes a press on it once it is selected.
function pressOnContainer(name, e) {
  let band = false;
  track(e, ev => {
    if (band || Math.abs(ev.clientX - e.clientX) + Math.abs(ev.clientY - e.clientY) < 3) return;
    band = true;
    endDrag();
    startBand(e);
  }, () => { if (!band) select(name); });
}

// Double-click: wire the default event's handler and jump to it, like WinForms.
async function openDefaultEvent(name) {
  const c = find(name)?.c || findComp(name), k = KIND(c);
  if (!k.defaultEvent) { // nothing to jump to: a double-click edits its text instead
    S.tab = 'props';
    select(name);
    ($('p-text') || $('p-name'))?.select();
    return;
  }
  if (!c.events?.[k.defaultEvent]) {
    checkpoint();
    (c.events ||= {})[k.defaultEvent] = handlerName(c, k.defaultEvent);
  }
  S.sel = name;
  S.extra.clear();
  S.tab = 'events';
  refresh();
  if (await save()) showHandler(c.type, k.defaultEvent, c.events[k.defaultEvent]);
}

async function showHandler(type, event, method) {
  const ms = await rpc('listHandlers', { package: S.form.package, form: S.form.name, type, event });
  const m = ms.find(m => m.name === method);
  if (!m) return;
  setMsg(`${m.name} steht in ${m.file.split(/[\\/]/).pop()}, Zeile ${m.line}.`);
  host({ type: 'open', file: m.file, line: m.line });
}

// Marks the container that takes what is dropped now.
function markTarget(name) {
  S.dropTarget = name;
  for (const el of $('overlay').children) el.classList.toggle('target', el.dataset.name === name);
}

// toolbox → canvas
$('toolbox').addEventListener('pointerdown', e => {
  const item = e.target.closest('[data-kind]');
  if (!item || e.button !== 0 || e.ctrlKey) return; // Ctrl and click is the context menu on a Mac
  const kind = item.dataset.kind, k = S.kinds[kind], free = !k || k.component; // menus and dialogs have no place
  const over = ev => document.elementFromPoint(ev.clientX, ev.clientY)?.closest(free ? '.center' : '#content');
  carry(e, item.textContent, $('stage'), ev => {
    const box = $('landing'), at = designPoint(ev), hit = !!over(ev), parent = hit && !free ? containerAt(...at) : null;
    const fits = parent && !canHold(parent, kind);
    markTarget(parent && parent !== S.form.root ? parent.name : null);
    box.hidden = !fits || !isAnchor(parent);
    if (!box.hidden) {
      const pb = layout().get(parent.name), b = landing(parent, at, k.defaultSize), z = S.zoom;
      Object.assign(box.style, { left: (pb.x + b[0]) * z + 'px', top: (pb.y + b[1]) * z + 'px', width: b[2] * z + 'px', height: b[3] * z + 'px' });
    }
    return hit && (free || fits) ? 'copy' : 'no-drop';
  }, ev => {
    $('landing').hidden = true;
    markTarget(null);
    if (!ev || !over(ev)) return;
    if (kind === '#main') return openMainMenu();
    if (kind === '#context') return addContextMenu();
    const at = designPoint(ev);
    addControl(kind, free ? S.form.root : containerAt(...at), at);
  });
});

// ---------- toolbox ----------

const GROUP_ORDER = ['Basis', 'Bilder', 'Daten', 'Container', 'Menü', 'Dialoge'];
const MENU_TOOLS = [{ name: '#main', label: 'Hauptmenü', group: 'Menü' }, { name: '#context', label: 'Kontextmenü', group: 'Menü' }];

function renderToolbox() {
  const q = S.search.trim().toLowerCase(), groups = {};
  for (const t of [...S.kindList.map(k => ({ name: k.name, label: k.name, group: k.group })), ...MENU_TOOLS])
    if (!q || t.label.toLowerCase().includes(q)) (groups[t.group] ||= []).push(t);
  const order = [...GROUP_ORDER, ...Object.keys(groups).filter(g => !GROUP_ORDER.includes(g))];
  const html = order.filter(g => groups[g]).map(g => {
    const ts = groups[g], open = !!q || !S.closedGroups.has(g);
    return `<button class="gh" data-group="${esc(g)}" aria-expanded="${open}"><span class="chev" aria-hidden="true">${open ? '▾' : '▸'}</span>${esc(g)}<span class="count">${ts.length}</span></button>` +
      (open ? `<div class="items">${ts.map(t => `<button class="item" data-kind="${esc(t.name)}" title="${esc(t.label)}: auf das Formular ziehen, oder klicken für den nächsten freien Platz">${esc(t.label)}</button>`).join('')}</div>` : '');
  }).join('');
  $('toolbox').innerHTML = html || '<p class="pad muted">Kein Control mit diesem Namen.</p>';
}
$('search').addEventListener('input', e => { S.search = e.target.value; renderToolbox(); });
$('toolbox').addEventListener('click', e => {
  const g = e.target.closest('[data-group]'), item = e.target.closest('[data-kind]');
  if (g) {
    S.closedGroups.has(g.dataset.group) ? S.closedGroups.delete(g.dataset.group) : S.closedGroups.add(g.dataset.group);
    renderToolbox();
  } else if (item) {
    const kind = item.dataset.kind;
    if (kind === '#main') return openMainMenu();
    if (kind === '#context') return addContextMenu();
    // A click inserts into the selected container (tabs: the shown page), else next to the selection.
    const hit = S.sel && find(S.sel);
    let parent = hit && isContainer(hit.c) ? hit.c : hit?.p || S.form.root;
    if (parent.type === 'Tabs' && kind !== 'Page') parent = shownPage(parent);
    if (S.kinds[kind].component || !isAnchor(parent) || canHold(parent, kind)) { // the layout finds the place
      const b = layout().get(parent.name);
      return addControl(kind, parent, [b.x + b.w, b.y + b.h]);
    }
    const size = S.kinds[kind].defaultSize;
    let at = freeSpot(parent, size);
    for (let up = parent; !at && (up = find(up.name).p);) // full: try the panels around it
      if (isAnchor(up) && (at = freeSpot(up, size))) parent = up;
    if (!at) {
      const b = layout().get(parent.name), off = 16 + ((parent.children || []).length % 8) * GRID;
      at = [b.x + off, b.y + off];
    }
    const full = !freeSpot(parent, size);
    addControl(kind, parent, at);
    if (full) setMsg('Kein freier Platz: das neue Control liegt über einem anderen. Zieh es an seinen Ort oder mach das Fenster größer.');
  }
});
// Leaving a field commits it, which redraws these lists. The browser sends no click for an element that is
// replaced while it is pressed, so the element that is there now gets one.
for (const id of ['tree', 'comps', 'unused', 'menubar']) {
  let sent = false;
  $(id).addEventListener('pointerdown', e => {
    sent = false;
    if (e.button !== 0 || !document.activeElement?.closest('#props')) return;
    document.activeElement.blur();
    if (e.target.isConnected) return;
    const now = document.elementFromPoint(e.clientX, e.clientY);
    if (!now?.closest('#' + id)) return;
    now.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1, clientX: e.clientX, clientY: e.clientY, shiftKey: e.shiftKey, metaKey: e.metaKey, ctrlKey: e.ctrlKey }));
    sent = true;
  });
  $(id).addEventListener('click', e => { if (sent && e.isTrusted) { sent = false; e.stopImmediatePropagation(); } }, true);
}

// ---------- components (dialogs, context menus) ----------

function renderComps() {
  const comps = S.form.components || [], menus = S.form.menus || [];
  $('comps').hidden = !comps.length && !menus.length;
  $('comps').innerHTML = '<span class="muted">Komponenten</span>' +
    menus.map(m => `<button class="chip${m.name === S.sel ? ' sel' : ''}" data-comp="${esc(m.name)}">${esc(m.name)} <span class="muted">Kontextmenü</span></button>`).join('') +
    comps.map(c => `<button class="chip${c.name === S.sel ? ' sel' : ''}" data-comp="${esc(c.name)}">${esc(c.name)} <span class="muted">${esc(c.type)}</span></button>`).join('');
}
$('comps').addEventListener('click', e => {
  const b = e.target.closest('[data-comp]');
  if (!b) return;
  if (e.detail === 2 && findComp(b.dataset.comp)) return openDefaultEvent(b.dataset.comp);
  select(b.dataset.comp);
});

// Handlers in the code that no control uses any more. Empty ones go when saving; these hold code.
function renderUnused() {
  const form = JSON.stringify(S.form), left = S.unused.filter(u => !form.includes(JSON.stringify(u.name)) && !S.links.some(l => l[0] === u.name && form.includes(JSON.stringify(l[1])))); // renamed ones move on save
  $('unused').hidden = !left.length;
  $('unused').innerHTML = '<span class="warn">Handler ohne Control</span>' + left.map(u =>
    `<span class="left1"><span class="mono">${esc(u.name)}</span><button class="ghost small" data-goto="${esc(u.name)}">Zeigen</button>` +
    `<button class="ghost small${S.confirm === u.name ? ' danger' : ''}" data-drop="${esc(u.name)}">${S.confirm === u.name ? 'Mit Code löschen?' : 'Löschen'}</button></span>`).join('');
}
$('unused').addEventListener('click', async e => {
  const b = e.target.closest('button');
  if (!b) return;
  const u = S.unused.find(x => x.name === (b.dataset.goto || b.dataset.drop));
  if (b.dataset.goto) {
    setMsg(`${u.name} steht in ${u.file.split(/[\\/]/).pop()}, Zeile ${u.line}.`);
    return host({ type: 'open', file: u.file, line: u.line });
  }
  if (!u.empty && S.confirm !== u.name) { S.confirm = u.name; return renderUnused(); }
  S.confirm = null;
  try {
    S.unused = await rpc('removeHandler', { name: u.name });
    setMsg(`${u.name} ist aus dem Code gelöscht.`);
    host({ type: 'saved', files: [u.file] });
  } catch (err) { setMsg(err.message, true); }
  renderUnused();
});

// ---------- structure ----------

function renderTree() {
  const rows = [], open = id => !S.closedNodes.has(id);
  const row = (id, type, depth, kids) => {
    const label = id || S.form.name, sel = id ? isSelected(id) : S.sel === null;
    rows.push(`<div class="node${sel ? ' sel' : ''}" role="treeitem" data-id="${esc(id)}" aria-level="${depth + 1}" aria-selected="${sel}" title="${esc(label)}, ${esc(type)}"${kids ? ` aria-expanded="${open(id)}"` : ''} style="padding-left:${depth * 14}px">` +
      (kids ? `<button class="tw" tabindex="-1" aria-label="${esc(label)} ein- oder ausklappen">${open(id) ? '▾' : '▸'}</button>` : '<span class="tw"></span>') +
      `<button class="lbl">${esc(label)}</button><span class="type">${esc(type)}</span></div>`);
  };
  const rec = (cs, d) => {
    for (const c of cs || []) {
      const kids = (c.children || []).length > 0;
      const extra = c.slot ? ' · ' + SLOT_DE[c.slot] : c.type === 'Page' && c.props?.title ? ' · ' + c.props.title : '';
      row(c.name, c.type + extra, d, kids);
      if (kids && open(c.name)) rec(c.children, d + 1);
    }
  };
  row('', 'Fenster', 0, (S.form.root.children || []).length > 0);
  if (open('')) rec(S.form.root.children, 1);
  $('tree').innerHTML = rows.join('');
}
$('tree').addEventListener('click', e => {
  const node = e.target.closest('.node');
  if (!node) return;
  const id = node.dataset.id;
  if (e.target.closest('.tw')) {
    S.closedNodes.has(id) ? S.closedNodes.delete(id) : S.closedNodes.add(id);
    renderTree();
  } else select(id || null, (e.shiftKey || e.metaKey || e.ctrlKey) && !!id);
});
// Left/right arrows fold and unfold the focused node, like in an IDE tree.
$('tree').addEventListener('keydown', e => {
  const id = e.target.closest('.node')?.dataset.id;
  if (id === undefined || !['ArrowLeft', 'ArrowRight'].includes(e.key)) return;
  e.preventDefault();
  e.stopPropagation();
  if (e.key === 'ArrowLeft') S.closedNodes.add(id); else S.closedNodes.delete(id);
  renderTree();
  $('tree').querySelector(`.node[data-id="${CSS.escape(id)}"] .lbl`)?.focus();
});
// Drag a node onto a container to move it inside, onto any other node to move it before that one.
$('tree').addEventListener('pointerdown', e => {
  // committing a field has just redrawn the tree, maybe with a new name
  const el = e.target.isConnected ? e.target : document.elementFromPoint(e.clientX, e.clientY), id = el?.closest('.node')?.dataset.id;
  if (!id || e.button !== 0 || e.ctrlKey || el.closest('.tw')) return;
  const over = ev => document.elementFromPoint(ev.clientX, ev.clientY)?.closest('#tree .node');
  carry(e, id, $('leftPanel'), ev => {
    const node = over(ev);
    for (const n of $('tree').querySelectorAll('.drop')) if (n !== node) n.classList.remove('drop');
    node?.classList.add('drop');
    return node ? 'move' : 'no-drop';
  }, ev => dropNode(id, ev && over(ev)?.dataset.id));
});
function dropNode(id, onto) {
  if (typeof onto !== 'string' || id === onto || !find(id)) return renderTree();
  const moving = find(id), target = onto ? find(onto) : { c: S.form.root, p: null };
  let inside = false;
  walk(moving.c, c => { if (c === target.c) inside = true; });
  if (inside) { setMsg('Ein Container kann nicht in sich selbst.', true); return renderTree(); }
  const into = isContainer(target.c) && !canHold(target.c, moving.c.type, moving.c);
  const parent = into ? target.c : target.p;
  if (!parent) return renderTree();
  const err = canHold(parent, moving.c.type, moving.c);
  if (err) { setMsg(err, true); return renderTree(); }
  checkpoint();
  const b = layout().get(id), size = b.w && b.h ? [b.w, b.h] : KIND(moving.c).defaultSize;
  const stays = parent === moving.p && isAnchor(parent); // same panel: keep its place, change only the order
  moving.p.children = moving.p.children.filter(c => c !== moving.c);
  if (stays) parent.children.push(moving.c);
  else {
    const pb = layout().get(parent.name); // a panel gets it near its corner, a list at its end
    place(moving.c, parent, isAnchor(parent) ? [pb.x + 16, pb.y + 16] : [pb.x + pb.w, pb.y + pb.h], size);
  }
  if (!into) {
    parent.children = parent.children.filter(c => c !== moving.c);
    parent.children.splice(parent.children.indexOf(target.c), 0, moving.c);
  }
  S.sel = id;
  S.extra.clear();
  changed();
}

// ---------- properties and events ----------

function group(name, body) {
  const open = !S.closedProps.has(name);
  return `<button class="gh" data-pgroup="${esc(name)}" aria-expanded="${open}"><span class="chev" aria-hidden="true">${open ? '▾' : '▸'}</span>${esc(name)}</button>` +
    (open ? `<div class="pg">${body}</div>` : '');
}

// Icons are drawn as a mask in the text colour, whatever colour Fyne gave the SVG.
const iconTag = name => {
  const ic = S.icons.find(i => i.name === name);
  const url = ic ? `url("data:image/svg+xml;utf8,${encodeURIComponent(ic.svg).replace(/'/g, '%27')}")` : 'none';
  return `<span class="ic" aria-hidden="true" style='-webkit-mask-image:${url};mask-image:${url}'></span>`;
};

// The events that deliver a data widget's entries: all wired, or none and the app shows the prop "items".
const dataEvents = k => k.items ? k.events.filter(e => e.required) : [];
const isWired = c => dataEvents(KIND(c)).some(e => c.events?.[e.name]);

function itemsHint(c) {
  if (isWired(c)) {
    const h = dataEvents(KIND(c)).map(e => c.events?.[e.name]).find(Boolean);
    return `<p class="hint warn">Nur Vorschau: In der App liefern deine Handler die Einträge (${esc(h)} …).</p>` +
      `<button class="ghost small" style="grid-column:1/-1;justify-self:start" data-act="useitems">Diese Einträge in der App zeigen</button>`;
  }
  const f = `f.${c.exported ? upper1(c.name) : c.name}`;
  return `<p class="hint">Im Code: <span class="mono">${esc(f + KIND(c).items.field)}</span> ändern, dann <span class="mono">${esc(f)}.${c.type === 'Tree' ? 'OpenAllBranches' : 'Refresh'}()</span>.</p>`;
}

function entriesButton(c, p, list, attrs) {
  const n = list.length, what = c.type === 'Table' ? (n === 1 ? 'Zeile' : 'Zeilen') : n === 1 ? 'Eintrag' : 'Einträge';
  return `<button class="in entries" ${attrs} data-entries="${esc(p.name)}" aria-haspopup="dialog"><b>Bearbeiten …</b>` +
    `<span class="muted">${n ? `${n} ${what}: ${esc(list.slice(0, 3).map(s => s.trim()).join(', '))}` : 'noch leer'}</span></button>`;
}

// What an empty width or height of a dialog means: with only one side given, the code needs a number for the other.
const dialogSide = (c, p) => (c.props?.width || c.props?.height) && KIND(c).defaultSize[p.name === 'width' ? 0 : 1] || 'Standard';

function propRow(c, p) {
  const set = !!c.props && p.name in c.props, v = set ? c.props[p.name] : p.default, id = 'p-' + p.name;
  const attrs = `id="${id}" data-prop="${esc(p.name)}"`;
  const label = LABELS[p.name] || p.name;
  let input, hint = '';
  switch (p.type) {
    case 'bool': input = `<input type="checkbox" ${attrs}${v ? ' checked' : ''}>`; break;
    case 'float': input = unit('', p.unit, `<input class="in" type="number" step="any"${p.min ? ` min="${p.min}"` : ''} ${attrs} value="${esc(v ?? '')}" placeholder="${KIND(c).component ? dialogSide(c, p) : p.group === 'Darstellung' ? 'Standard' : ''}">`); break;
    case 'color':
      input = `<span class="pair"><input type="color" class="swatch" ${attrs} value="${esc((v || '#000000').slice(0, 7))}" aria-label="${esc(label)} wählen">` +
        `<input class="in mono" id="${id}-hex" data-prop="${esc(p.name)}" value="${esc(v ?? '')}" placeholder="Theme" spellcheck="false" aria-label="${esc(label)} als #RRGGBB"></span>`;
      break;
    case 'font':
      input = `<button class="in iconpick" ${attrs} data-fontpick="${esc(p.name)}" aria-haspopup="dialog" title="${esc(v ?? '')}">` +
        (v ? esc(v.split('/').pop()) : '<span class="muted">Standard</span>') + '</button>';
      break;
    case 'image':
      input = `<span class="pair"><input class="in mono" ${attrs} list="dl-image" value="${esc(v ?? '')}" placeholder="assets/bild.png" spellcheck="false">` +
        `<button class="ghost small" data-upload="${esc(p.name)}" data-accept=".png,.jpg,.jpeg,.svg" title="Datei auswählen: sie wird nach assets/ kopiert" aria-label="Datei auswählen">…</button></span>` +
        `<datalist id="dl-image">${S.images.map(f => `<option value="${esc(f)}">`).join('')}</datalist>`;
      if (!S.images.length) hint = `<p class="hint">„…“ kopiert eine Datei nach assets/ neben dem Formular. Die App bettet sie ein.</p>`;
      break;
    case 'icon':
      input = `<button class="in iconpick" ${attrs} data-iconpick="${esc(p.name)}" aria-haspopup="dialog">` +
        (v ? `${iconTag(v)} ${esc(v)}` : '<span class="muted">(keins)</span>') + '</button>';
      break;
    case 'text': input = `<textarea class="in" rows="3" ${attrs}>${esc(v ?? '')}</textarea>`; break;
    case 'strings':
      if (p.name === 'filter') { input = `<textarea class="in" rows="3" ${attrs} placeholder=".png\n.jpg" spellcheck="false">${esc((v || []).join('\n'))}</textarea>`; break; }
      input = entriesButton(c, p, v || [], attrs);
      if (p.name === 'items') hint = itemsHint(c);
      break;
    case 'enum': input = `<select class="in" ${attrs}><option value="">(Standard)</option>${p.enum.map(o => `<option${o.name === v ? ' selected' : ''}>${esc(o.name)}</option>`).join('')}</select>`; break;
    default: input = `<input class="in" ${attrs} value="${esc(v ?? '')}">`;
  }
  return `<label for="${id}" title="${esc(p.name)}">${esc(label)}${set ? '<span class="ov" title="geändert"></span>' : ''}</label>${input}` +
    (set ? `<button class="rs" data-reset="${esc(p.name)}" title="Zurücksetzen" aria-label="${esc(label)} zurücksetzen">↺</button>` : '<span></span>') + hint;
}

// A number field with its name in front and its unit behind.
const unit = (before, after, input) => before || after
  ? `<span class="unit">${before ? `<span class="muted">${before}</span>` : ''}${input}${after ? `<span class="muted">${esc(after)}</span>` : ''}</span>` : input;

const ANCHOR_BTN = {
  top: 'left:30px;top:4px;width:12px;height:20px', bottom: 'left:30px;top:48px;width:12px;height:20px',
  left: 'left:4px;top:30px;width:20px;height:12px', right: 'left:48px;top:30px;width:20px;height:12px',
};
const ANCHOR_DE = { top: 'Oben', bottom: 'Unten', left: 'Links', right: 'Rechts' };

function orderRow(c, p) {
  const i = p.children.indexOf(c), n = p.children.length;
  // A later child is drawn on top of an earlier one, but in a row or column it just comes later.
  const front = isAnchor(p) ? 1 : -1, at = d => i + d < 0 || i + d >= n ? ' disabled' : '';
  return `<span class="l">Reihenfolge</span><span class="pair"><button class="ghost small" data-order="${front}"${at(front)}>Nach vorn</button>` +
    `<button class="ghost small" data-order="${-front}"${at(-front)}>Nach hinten</button></span><span></span>`;
}

function layoutRows(c, p, k) {
  const extra = k.props.filter(q => q.group === 'Layout').map(q => propRow(c, q)).join('');
  if (isAnchor(p)) {
    const b = c.bounds, a = anchorsOf(c), none = a.includes('none');
    const num = (i, short, label) => unit(short, 'px', `<input class="in" type="number" id="l-${i}" data-b="${i}" value="${r2(b[i])}" aria-label="${label} in Pixeln" title="${label} in Pixeln">`);
    const btns = Object.entries(ANCHOR_BTN).map(([key, st]) => {
      const bar = key === 'top' || key === 'bottom' ? 'width:4px;height:20px;margin:0 auto' : 'width:20px;height:4px;margin-top:4px';
      return `<button data-anchor="${key}" aria-pressed="${a.includes(key)}" aria-label="Anker ${ANCHOR_DE[key]}" style="${st}"><span style="${bar}"></span></button>`;
    }).join('');
    return `<span class="l">Position</span><span class="pair">${num(0, 'X', 'Abstand vom linken Rand')}${num(1, 'Y', 'Abstand vom oberen Rand')}</span><span></span>` +
      `<span class="l">Größe</span><span class="pair">${num(2, 'B', 'Breite')}${num(3, 'H', 'Höhe')}</span><span></span>` +
      `<p class="hint">X zählt vom linken, Y vom oberen Rand ${p === S.form.root ? 'des Fensters' : 'von ' + esc(p.name)}. B ist die Breite, H die Höhe.</p>` +
      `<span class="l" style="align-self:start;padding-top:4px">Anker</span><div style="display:flex;gap:12px;align-items:center"><div class="anchor">${btns}` +
      `<button class="core" data-anchor="none" aria-pressed="${none}" aria-label="Kein Anker" title="Kein Anker: wandert mittig mit"></button></div>` +
      `<span class="muted" style="font-size:12px">${none ? 'Keiner, wandert mittig mit' : a.map(x => ANCHOR_DE[x]).join(', ')}</span></div><span></span>` +
      `<p class="hint">Verankerte Seiten halten beim Vergrößern des Fensters ihren Abstand. Das Quadrat in der Mitte löst alle Anker.</p>` +
      extra + (p.children.length > 1 ? orderRow(c, p) : '');
  }
  let rows = '';
  if (KIND(p).slots) {
    rows += `<label for="l-slot">Bereich</label><select class="in" id="l-slot" data-slot="1">${KIND(p).slots.map(s => {
      const taken = p.children.some(o => o !== c && o.slot === s);
      return `<option value="${s}"${s === c.slot ? ' selected' : ''}${taken ? ' disabled' : ''}>${SLOT_DE[s]}${taken ? ' (belegt)' : ''}</option>`;
    }).join('')}</select><span></span>`;
  }
  rows += extra + (p.children.length > 1 && !KIND(p).slots ? orderRow(c, p) : '');
  return rows + `<p class="hint">Position und Größe bestimmt ${esc(p.name)} (${esc(p.type)}).${KIND(p).slots ? '' : ' Ziehen ändert die Reihenfolge.'}</p>`;
}

function controlProps(c, k, p) {
  const byGroup = {};
  for (const q of k.props) if (q.group !== 'Layout') (byGroup[q.group] ||= []).push(q);
  const known = ['Allgemein', 'Schrift', 'Darstellung', 'Layout', 'Verhalten', 'Vorschau'];
  return '<div class="groups">' + [...known, ...Object.keys(byGroup).filter(g => !known.includes(g))].map(g => {
    if (g === 'Layout' && p) return group(g, layoutRows(c, p, k));
    if (g === 'Layout') return group(g, k.props.filter(q => q.group === g).map(q => propRow(c, q)).join('') + // a dialog
      '<p class="hint">Ohne Angabe nimmt der Dialog seine normale Größe. In der App kann man ihn an der Ecke unten rechts größer ziehen, höchstens so groß wie das Fenster.</p>');
    let rows = (byGroup[g] || []).map(q => propRow(c, q)).join('');
    if (g === 'Allgemein') {
      rows = `<label for="p-name">Name</label><input class="in mono" id="p-name" data-act="name" value="${esc(c.name)}" spellcheck="false"><span></span>` +
        `<label for="p-exported">Exportiert</label><input type="checkbox" id="p-exported" data-act="exported"${c.exported ? ' checked' : ''}><span></span>` +
        (c.exported ? `<p class="hint">Das Feld heißt f.${esc(upper1(c.name))} und ist auch aus anderen Paketen sichtbar.</p>` : '') + rows;
      if (c.type === 'Tabs') rows += pagesRows(c);
    }
    if (g === 'Verhalten' && k.contextMenu) {
      const ms = S.form.menus || [];
      rows += `<label for="p-cm">Kontextmenü</label><select class="in" id="p-cm" data-act="contextMenu"><option value="">(keins)</option>${ms.map(m => `<option${m.name === c.contextMenu ? ' selected' : ''}>${esc(m.name)}</option>`).join('')}</select><span></span>` +
        (ms.length ? '' : '<p class="hint">Ein Kontextmenü legst du in der Toolbox unter „Menü“ an.</p>');
    }
    return rows ? group(g, rows) : '';
  }).join('') + '</div>';
}

function pagesRows(tabs) {
  const pages = tabs.children || [], shown = S.shown[tabs.name] || pages[0]?.name;
  return `<span class="l" style="align-self:start;padding-top:4px">Seiten</span><div class="pagelist">` +
    pages.map(p => `<button class="ghost small${p.name === shown ? ' on' : ''}" data-page="${esc(p.name)}">${esc(p.props?.title || p.name)}</button>`).join('') +
    `<button class="ghost small" data-addpage="1">+ Seite</button></div><span></span>`;
}

function formProps() {
  const f = S.form;
  return '<div class="groups">' +
    group('Allgemein', `<label for="f-name">Name</label><input class="in mono" id="f-name" data-form="name" value="${esc(f.name)}" spellcheck="false"><span></span>` +
      `<span class="l">Paket</span><span class="mono">${esc(f.package)}</span><span></span>` +
      `<label for="f-title">Titel</label><input class="in" id="f-title" data-form="title" value="${esc(f.title)}"><span></span>` +
      `<span class="l">Hauptmenü</span><button class="ghost small" data-act="mainmenu">${f.mainMenu?.length ? 'Bearbeiten' : 'Anlegen'}</button><span></span>` +
      `<p class="hint">Umbenennen speichert sofort und benennt den Typ ${esc(f.name)} im ganzen Paket um, auch New${esc(f.name)} und die Handler-Datei.</p>`) +
    group('Layout', `<span class="l">Größe</span><span class="pair">${unit('B', 'px', `<input class="in" type="number" min="80" id="f-w" data-form="w" value="${f.size.w}" aria-label="Breite in Pixeln" title="Breite in Pixeln">`)}${unit('H', 'px', `<input class="in" type="number" min="40" id="f-h" data-form="h" value="${f.size.h}" aria-label="Höhe in Pixeln" title="Höhe in Pixeln">`)}</span><span></span>` +
      `<label for="f-fixed">Feste Größe</label><input type="checkbox" id="f-fixed" data-form="fixedSize"${f.fixedSize ? ' checked' : ''}><span></span>`) +
    '</div>';
}

function eventsPane(owner, k) {
  const evs = k.events || [], map = owner.events || {};
  if (!evs.length) return `<p class="pad muted" style="padding:14px">${esc(k.name)} hat keine Events.</p>`;
  return '<div class="pg events" style="padding-top:12px">' + evs.map(e =>
    `<label for="e-${e.name}">${e.name}${e.required ? ' <span class="req" title="' + (k.items ? 'Nur zusammen mit den anderen Daten-Events' : 'Fyne ruft diesen Handler auf, er muss da sein') + '">' + (k.items ? 'Daten' : 'nötig') + '</span>' : ''}</label><input class="in mono" id="e-${e.name}" data-event="${e.name}" list="dl-${e.name}" value="${esc(map[e.name] || '')}" placeholder="(keiner)" spellcheck="false">` +
    `<button class="rs" data-newev="${e.name}" title="Handler-Namen eintragen" aria-label="Handler für ${e.name} eintragen">+</button><datalist id="dl-${e.name}"></datalist>` +
    `<span class="hint mono" style="margin-top:-4px">func ${esc(e.params)}${e.results ? ' ' + esc(e.results) : ''}</span>`).join('') +
    `<p class="hint">Fehlende Handler legt „Speichern“ in ${esc(S.form.name.toLowerCase())}.go an. Doppelklick auf ein Control trägt sein Standard-Event ein.</p></div>`;
}

function renderProps() {
  S.stale = !!S.pressed;
  if (S.stale) return; // redrawing now would remove the pressed button before its click arrives
  const keep = document.activeElement?.id;
  const kind = selKind(S.sel);
  let html;
  if (kind === 'main' || kind === 'menu') {
    const m = kind === 'menu' ? findMenu(S.sel) : null;
    html = `<div class="head"><div class="name">${kind === 'main' ? 'Hauptmenü' : esc(m.name)}</div><div class="type">${kind === 'main' ? '*fyne.MainMenu' : 'Kontextmenü, *fyne.Menu'}</div></div>` + menuEditor(kind, m);
  } else {
    const hit = kind === 'control' ? find(S.sel) : null, c = hit ? hit.c : kind === 'comp' ? findComp(S.sel) : null;
    const k = c ? KIND(c) : S.formKind;
    const multi = S.extra.size ? ` <span class="muted">und ${S.extra.size} weitere</span>` : '';
    html = `<div class="head"><div class="name">${esc(c ? c.name : S.form.name)}${multi}</div><div class="type">${esc(c ? k.goType : 'fyne.Window')}</div></div>` +
      `<div class="ptabs"><button data-tab="props" aria-pressed="${S.tab === 'props'}">Eigenschaften</button><button data-tab="events" aria-pressed="${S.tab === 'events'}">Events</button></div>` +
      (S.tab === 'props' ? (c ? controlProps(c, k, hit?.p) : formProps()) : eventsPane(c || S.form, k));
    if (S.tab === 'events') fillHandlerLists(c ? c.type : 'Form', k);
  }
  $('props').innerHTML = html;
  if (S.focusLabel && $('m-label')) { $('m-label').focus(); $('m-label').select(); }
  else if (keep && $(keep)) $(keep).focus();
  S.focusLabel = false;
}

async function fillHandlerLists(type, k) {
  for (const e of k.events || []) {
    try {
      const ms = await rpc('listHandlers', { package: S.form.package, form: S.form.name, type, event: e.name });
      const dl = $('dl-' + e.name);
      if (dl) dl.innerHTML = ms.map(m => `<option value="${esc(m.name)}">`).join('');
    } catch { /* no handler file yet: nothing to offer */ }
  }
}

// ---------- menu editor ----------

// The entries edited: the main menu's menus, or a context menu's entries. Read only; menuEdit creates them.
const menuRoot = (kind, m) => (kind === 'main' ? S.form.mainMenu : m?.items) || [];
function menuAt(list, path) {
  let item = null;
  for (const i of path || []) { item = list[i]; if (!item) return null; list = item.items || []; }
  return item;
}
function menuListOf(root, path) { // the list that holds the entry at path
  let list = root;
  for (const i of path.slice(0, -1)) list = list[i].items ||= [];
  return list;
}

function menuEditor(kind, m) {
  const root = menuRoot(kind, m), rows = [], p = S.menuPath;
  (function rec(list, path) {
    list.forEach((it, i) => {
      const at = [...path, i], sel = p?.join() === at.join();
      const label = it.separator ? '<span class="muted">Trennlinie</span>' : esc(it.label || '(ohne Text)');
      rows.push(`<button class="mrow${sel ? ' sel' : ''}" data-mpath="${at.join('.')}" style="padding-left:${8 + path.length * 16}px"><span class="grow">${label}</span>` +
        `${it.shortcut ? `<span class="muted mono">${esc(it.shortcut)}</span>` : ''}${it.handler ? '<span class="dot" title="hat einen Handler"></span>' : ''}</button>`);
      rec(it.items || [], at);
    });
  })(root, []);
  const item = menuAt(root, p), top = kind === 'main' && p?.length === 1;
  let detail = '';
  if (item && !item.separator) {
    detail = group('Eintrag',
      `<label for="m-label">Text</label><input class="in" id="m-label" data-m="label" value="${esc(item.label || '')}"><span></span>` +
      `<label for="m-name">Name</label><input class="in mono" id="m-name" data-m="name" value="${esc(item.name)}" spellcheck="false"><span></span>` +
      (top ? '<p class="hint">Ein Menü der Menüleiste. Seine Einträge legst du mit „+ Eintrag“ an.</p>' :
        `<label for="m-sc">Tastenkürzel</label><input class="in mono" id="m-sc" data-m="shortcut" value="${esc(item.shortcut || '')}" placeholder="Mod+S" spellcheck="false"><span></span>` +
        `<label for="m-checked">Haken</label><input type="checkbox" id="m-checked" data-m="checked"${item.checked ? ' checked' : ''}><span></span>` +
        `<label for="m-disabled">Deaktiviert</label><input type="checkbox" id="m-disabled" data-m="disabled"${item.disabled ? ' checked' : ''}><span></span>` +
        `<label for="m-handler">Clicked</label><input class="in mono" id="m-handler" data-m="handler" list="dl-Clicked" value="${esc(item.handler || '')}" placeholder="(keiner)" spellcheck="false">` +
        `<button class="rs" data-mhandler="1" title="Handler anlegen und hinspringen" aria-label="Handler anlegen">+</button><datalist id="dl-Clicked"></datalist>` +
        `<p class="hint">Mod ist ⌘ auf dem Mac und Strg sonst. Doppelklick auf einen Eintrag legt seinen Handler an.</p>`));
    if (!top) fillHandlerLists('MenuItem', S.menuKind);
  }
  const nameRow = kind === 'menu' ? group('Allgemein', `<label for="m-menuname">Name</label><input class="in mono" id="m-menuname" data-act="menuname" value="${esc(m.name)}" spellcheck="false"><span></span>` +
    `<p class="hint">Ein Control bekommt das Menü über „Verhalten“ und dann „Kontextmenü“.</p>`) : '';
  const menuLevel = kind === 'main' && (!p || p.length === 1);
  return '<div class="groups">' + nameRow +
    group(kind === 'main' ? 'Menüs und Einträge' : 'Einträge', `<div class="mlist">${rows.join('') || '<p class="muted">Noch leer.</p>'}</div>` +
      `<div class="mtools"><button class="ghost small" data-madd="item">+ ${menuLevel ? 'Menü' : 'Eintrag'}</button>` +
      `<button class="ghost small" data-madd="sub"${item && !item.separator ? '' : ' disabled'}>+ ${top ? 'Eintrag' : 'Untereintrag'}</button>` +
      `<button class="ghost small" data-madd="sep"${p && !top ? '' : ' disabled'}>+ Trennlinie</button>` +
      `<button class="ghost small" data-mmove="-1"${item ? '' : ' disabled'} aria-label="Nach oben">↑</button><button class="ghost small" data-mmove="1"${item ? '' : ' disabled'} aria-label="Nach unten">↓</button>` +
      `<button class="ghost small" data-mdel="1"${item ? '' : ' disabled'}>Entfernen</button></div>` +
      `<p class="hint">Enter im Feld „Text“ legt gleich den nächsten Eintrag an.</p>`) +
    detail + '</div>';
}

function menuEdit(fn) {
  const kind = selKind(S.sel);
  if (kind !== 'main' && kind !== 'menu') return;
  checkpoint();
  fn(kind === 'main' ? (S.form.mainMenu ||= []) : (findMenu(S.sel).items ||= []), kind);
  if (kind === 'main' && !S.form.mainMenu.length) delete S.form.mainMenu;
  changed();
}

function addMenuItem(mode) {
  menuEdit((root, kind) => {
    const p = S.menuPath;
    let list, i, at;
    if (!p) { list = root; i = root.length; at = [i]; }
    else if (mode === 'sub') { list = menuAt(root, p).items ||= []; i = list.length; at = [...p, i]; }
    else { list = menuListOf(root, p); i = p[p.length - 1] + 1; at = [...p.slice(0, -1), i]; }
    const isMenu = kind === 'main' && at.length === 1;
    const label = isMenu ? 'Menü' : 'Eintrag';
    list.splice(i, 0, mode === 'sep' && !isMenu ? { separator: true } : { name: uniqueName(identFrom(label) + (isMenu ? 'Menu' : 'Item')), label });
    S.menuPath = at;
    S.focusLabel = mode !== 'sep';
  });
}

function deleteMenuItem() {
  menuEdit(root => {
    menuListOf(root, S.menuPath).splice(S.menuPath[S.menuPath.length - 1], 1);
    S.menuPath = null;
  });
}

function changeMenuItem(el) {
  const key = el.dataset.m, v = el.type === 'checkbox' ? el.checked : el.value.trim();
  menuEdit((root, kind) => {
    const it = menuAt(root, S.menuPath);
    if (!it || it[key] === v || (!v && !it[key])) return;
    if (key === 'name') {
      if (!isIdent(v) || allNames().has(v)) return setMsg(`„${v}“ ist kein freier Go-Name.`, true);
      if (it.handler === handlerName(it, 'Clicked')) S.links.push([it.handler, it.handler = handlerName({ name: v }, 'Clicked')]);
    }
    if (key === 'handler' && v && !isIdent(v)) return setMsg(`„${v}“ ist kein gültiger Methodenname.`, true);
    if (key === 'label') {
      // Like WinForms, an entry is named after its text until it has a handler.
      const suffix = kind === 'main' && S.menuPath.length === 1 ? 'Menu' : 'Item';
      if (!it.handler && it.name.replace(/\d+$/, '') === identFrom(it.label || 'Eintrag') + suffix) it.name = uniqueName(identFrom(v || 'Eintrag') + suffix);
    }
    if (v === '' || v === false) delete it[key]; else it[key] = v;
  });
}

// Double-click on a menu entry: give it a handler, save, and jump to the code.
async function openMenuHandler(path) {
  const kind = selKind(S.sel), root = menuRoot(kind, findMenu(S.sel)), it = menuAt(root, path);
  S.menuPath = path;
  if (!it || it.separator || (kind === 'main' && path.length === 1)) return renderProps();
  if (it.items?.length) { setMsg('Ein Eintrag mit Untermenü löst selbst nichts aus.'); return renderProps(); }
  if (!it.handler) menuEdit(r => { menuAt(r, path).handler = handlerName(it, 'Clicked'); });
  else renderProps();
  if (await save()) showHandler('MenuItem', 'Clicked', menuAt(menuRoot(kind, findMenu(S.sel)), path).handler);
}

// ---------- property edits ----------

function edit(fn) {
  checkpoint();
  fn();
  changed();
}

function propValue(p, el) {
  switch (p.type) {
    case 'bool': return el.checked || undefined;
    case 'float': return el.value === '' || isNaN(+el.value) ? undefined : p.min ? Math.max(p.min, +el.value) : +el.value;
    case 'strings': {
      const l = el.value.split('\n').map(s => s.trim()).filter(Boolean);
      return l.length ? l : undefined;
    }
    case 'color': { const s = el.value.trim(); return s === '' ? undefined : isColor(s) ? s.toUpperCase() : null; }
    default: return el.value === '' ? undefined : el.value;
  }
}
// The control or dialog whose properties are shown, or null for the window.
const editedControl = () => (S.sel && (find(S.sel)?.c || findComp(S.sel))) || null;

function setProp(c, name, v) {
  const p = KIND(c).props.find(p => p.name === name);
  if (v !== undefined && p.default !== undefined && v === p.default) v = undefined;
  if (JSON.stringify(v) === JSON.stringify(c.props?.[name])) return refresh(); // nothing changed: shows a corrected number again
  edit(() => {
    c.props ||= {};
    if (v === undefined) delete c.props[name]; else c.props[name] = v;
    if (!Object.keys(c.props).length) delete c.props;
  });
}

// Fyne needs all data events of a list together, so they are wired and cleared together.
function setDataEvent(c, data, name, v) {
  const others = data.filter(e => e.name !== name), entries = c.name + KIND(c).items.field;
  if (!v && allNames(c).has(entries)) {
    setMsg(`${c.name} braucht für seine Einträge das Feld „${entries}“, aber so heißt schon etwas anderes. Benenne eins von beiden um.`, true);
    return refresh();
  }
  edit(() => {
    c.events ||= {};
    if (v) {
      c.events[name] = v;
      for (const e of others) c.events[e.name] ||= handlerName(c, e.name);
    } else {
      for (const e of data) delete c.events[e.name];
      if (!c.props?.items) (c.props ||= {}).items = KIND(c).items.default.slice(); // what the preview showed
    }
    if (!Object.keys(c.events).length) delete c.events;
  });
  setMsg(v ? `Die Einträge von ${c.name} liefern jetzt diese Handler: ${data.map(e => c.events[e.name]).join(', ')}.`
    : `${c.name} zeigt jetzt die Einträge aus den Eigenschaften. Die alten Handler bleiben im Code, du kannst sie löschen.`);
}

function renameControl(c, v) {
  if (v === c.name) return;
  if (!isIdent(v)) { setMsg(`„${v}“ ist kein gültiger Go-Name.`, true); return refresh(); }
  const taken = allNames(c);
  const clash = fieldNames(c.type, v).find(n => taken.has(n) || taken.has(upper1(n)));
  if (clash) { setMsg(`Der Name „${clash}“ ist schon vergeben.`, true); return refresh(); }
  const old = c.name;
  edit(() => {
    // Handlers that still follow the naming scheme move with the name, like WinForms' designer.
    for (const [ev, h] of Object.entries(c.events || {})) if (h === handlerName(c, ev)) S.links.push([h, c.events[ev] = handlerName({ name: v }, ev)]);
    for (const [t, p] of Object.entries(S.shown)) if (p === c.name) S.shown[t] = v;
    if (S.shown[c.name]) { S.shown[v] = S.shown[c.name]; delete S.shown[c.name]; }
    walk(S.form.root, k => { if (k.contextMenu === c.name) k.contextMenu = v; });
    c.name = v;
    S.sel = v;
  });
  setMsg(`Umbenannt. Speichern benennt auch die Handler im Code um. Wo dein Code f.${c.exported ? upper1(old) : old} benutzt, passt du ihn selbst an.`);
}

async function renameForm(v) {
  const f = S.form;
  if (v === f.name) return;
  if (!/^[A-Z][A-Za-z0-9_]*$/.test(v)) { setMsg(`„${v}“ geht nicht: der Name eines Formulars ist ein exportierter Go-Typ, also mit Großbuchstaben vorn.`, true); return refresh(); }
  const old = f.name;
  edit(() => { f.name = v; });
  if (await save()) setMsg(`${old} heißt jetzt ${v}, auch im Code: New${v}, ${v.toLowerCase()}.go und ${v.toLowerCase()}_gen.go.`);
  else {
    const why = $('msg').textContent;
    endDrag?.(); // it would bring the refused name back
    edit(() => { S.form.name = old; });
    if (ide && await save()) setMsg(why, true); // VS Code has already written the form file
  }
}

$('props').addEventListener('change', e => {
  const el = e.target, c = editedControl();
  if (el.dataset.prop) {
    const v = propValue(KIND(c).props.find(p => p.name === el.dataset.prop), el);
    if (v === null) { setMsg(`„${el.value}“ ist keine Farbe. Schreib sie als #RRGGBB, zum Beispiel #1E88E5.`, true); return refresh(); }
    setProp(c, el.dataset.prop, v);
  } else if (el.dataset.b) {
    const i = +el.dataset.b, v = i >= 2 ? Math.max(MIN, +el.value) : +el.value;
    if (isNaN(v)) return refresh();
    edit(() => {
      const old = c.bounds.slice();
      c.bounds[i] = v;
      applyAnchors(c, c.bounds[2] - old[2], c.bounds[3] - old[3]);
    });
  } else if (el.dataset.slot) {
    edit(() => { c.slot = el.value; });
  } else if (el.dataset.act === 'name') {
    renameControl(c, el.value.trim());
  } else if (el.dataset.act === 'exported') {
    const other = find(upper1(c.name)) || findComp(upper1(c.name));
    if (el.checked && other && other.c !== c && other !== c) { setMsg(`Es gibt schon ${upper1(c.name)}: so hieße das exportierte Feld.`, true); return refresh(); }
    edit(() => { if (el.checked) c.exported = true; else delete c.exported; });
  } else if (el.dataset.act === 'contextMenu') {
    edit(() => { if (el.value) c.contextMenu = el.value; else delete c.contextMenu; });
  } else if (el.dataset.act === 'menuname') {
    const m = findMenu(S.sel), v = el.value.trim();
    if (v === m.name) return;
    if (!isIdent(v) || allNames().has(v)) { setMsg(`„${v}“ ist kein freier Go-Name.`, true); return refresh(); }
    edit(() => {
      walk(S.form.root, k => { if (k.contextMenu === m.name) k.contextMenu = v; });
      m.name = v;
      S.sel = S.menuOwner = v;
    });
  } else if (el.dataset.m) {
    changeMenuItem(el);
  } else if (el.dataset.event) {
    const v = el.value.trim(), owner = c || S.form, kind = c ? KIND(c) : S.formKind;
    if (v && !isIdent(v)) { setMsg(`„${v}“ ist kein gültiger Methodenname.`, true); return refresh(); }
    const data = dataEvents(kind);
    if (data.some(x => x.name === el.dataset.event)) return setDataEvent(owner, data, el.dataset.event, v);
    if (!v && kind.events.find(x => x.name === el.dataset.event)?.required) { setMsg(`${el.dataset.event} braucht einen Handler, Fyne ruft ihn auf.`, true); return refresh(); }
    edit(() => {
      owner.events ||= {};
      if (v) owner.events[el.dataset.event] = v; else delete owner.events[el.dataset.event];
      if (!Object.keys(owner.events).length) delete owner.events;
    });
  } else if (el.dataset.form) {
    const f = S.form, key = el.dataset.form;
    if (key === 'name') renameForm(el.value.trim());
    else if (key === 'title') edit(() => { f.title = el.value; });
    else if (key === 'fixedSize') edit(() => { if (el.checked) f.fixedSize = true; else delete f.fixedSize; });
    else {
      const v = Math.max(key === 'w' ? 80 : 40, +el.value);
      if (isNaN(v)) return refresh();
      edit(() => {
        const dw = key === 'w' ? v - f.size.w : 0, dh = key === 'h' ? v - f.size.h : 0;
        applyAnchors(f.root, dw, dh);
        f.size = { w: f.size.w + dw, h: f.size.h + dh };
      });
    }
  }
});

$('props').addEventListener('keydown', e => {
  if (e.key === 'Enter' && e.target.dataset.m === 'label') {
    e.preventDefault();
    changeMenuItem(e.target);
    addMenuItem('item');
  }
});

$('props').addEventListener('pointerdown', e => { S.pressed = !!e.target.closest('button'); });
$('props').addEventListener('click', () => { S.pressed = false; }, true);
for (const type of ['pointerup', 'pointercancel']) addEventListener(type, () => setTimeout(() => {
  S.pressed = false;
  if (S.stale) renderProps();
}));

$('props').addEventListener('click', e => {
  const t = e.target.closest('button');
  if (!t) return;
  const c = editedControl();
  if (t.dataset.tab) { S.tab = t.dataset.tab; renderProps(); }
  else if (t.dataset.pgroup) {
    const g = t.dataset.pgroup;
    S.closedProps.has(g) ? S.closedProps.delete(g) : S.closedProps.add(g);
    renderProps();
  } else if (t.dataset.reset) setProp(c, t.dataset.reset, undefined);
  else if (t.dataset.anchor) {
    const k = t.dataset.anchor, a = anchorsOf(c).filter(x => x !== 'none');
    const next = k === 'none' ? [] : ['top', 'bottom', 'left', 'right'].filter(x => x === k ? !a.includes(x) : a.includes(x));
    edit(() => {
      if (!next.length) c.anchor = ['none'];
      else if (next.join() === 'top,left') delete c.anchor;
      else c.anchor = next;
    });
  } else if (t.dataset.order) {
    const p = find(c.name).p, i = p.children.indexOf(c), j = i + +t.dataset.order;
    if (j >= 0 && j < p.children.length) edit(() => { p.children.splice(i, 1); p.children.splice(j, 0, c); });
  } else if (t.dataset.page) {
    S.shown[c.name] = t.dataset.page;
    render();
    renderProps();
  } else if (t.dataset.addpage) {
    const b = layout().get(c.name);
    addControl('Page', c, [b.x + b.w, b.y + b.h]);
  } else if (t.dataset.newev) {
    const ev = t.dataset.newev, owner = c || S.form;
    if (!owner.events?.[ev]) {
      const data = c ? dataEvents(KIND(c)) : [];
      if (data.some(x => x.name === ev)) setDataEvent(c, data, ev, handlerName(c, ev));
      else edit(() => { (owner.events ||= {})[ev] = handlerName(c, ev); });
    }
    $('e-' + ev)?.focus();
  } else if (t.dataset.iconpick) {
    openIconPicker(t, c, t.dataset.iconpick);
  } else if (t.dataset.fontpick) {
    openFontPicker(t, c, t.dataset.fontpick);
  } else if (t.dataset.entries) {
    openEntries(c, t.dataset.entries);
  } else if (t.dataset.upload) {
    pickFile(t.dataset.accept, file => uploadAsset(file, c, t.dataset.upload));
  } else if (t.dataset.act === 'useitems') setDataEvent(c, dataEvents(KIND(c)), '', '');
  else if (t.dataset.act === 'mainmenu') openMainMenu();
  else if (t.dataset.mpath !== undefined) {
    const path = t.dataset.mpath.split('.').map(Number);
    if (e.detail === 2) return openMenuHandler(path);
    S.menuPath = path;
    renderProps();
  } else if (t.dataset.madd) addMenuItem(t.dataset.madd);
  else if (t.dataset.mmove) {
    menuEdit(root => {
      const list = menuListOf(root, S.menuPath), i = S.menuPath[S.menuPath.length - 1], j = i + +t.dataset.mmove;
      if (j < 0 || j >= list.length) return;
      [list[i], list[j]] = [list[j], list[i]];
      S.menuPath = [...S.menuPath.slice(0, -1), j];
    });
  } else if (t.dataset.mdel) deleteMenuItem();
  else if (t.dataset.mhandler) openMenuHandler(S.menuPath);
});

function pickFile(accept, then) {
  const inp = document.createElement('input');
  inp.type = 'file';
  inp.accept = accept;
  inp.onchange = () => inp.files[0] && then(inp.files[0]);
  inp.click();
}

async function uploadAsset(file, c, prop) {
  try {
    const data = await new Promise((ok, fail) => {
      const r = new FileReader();
      r.onload = () => ok(r.result.slice(r.result.indexOf(',') + 1));
      r.onerror = () => fail(r.error);
      r.readAsDataURL(file);
    });
    const path = await rpc('addAsset', { name: file.name, data });
    await loadAssets();
    setProp(c, prop, path);
    setMsg(`${file.name} liegt jetzt in ${path}.`);
  } catch (err) { setMsg(err.message, true); }
}

// A small window below anchorEl: a search field over buttons with data-pick. pick gets the value chosen.
function openPicker(anchorEl, label, body, pick) {
  closePicker();
  const pop = document.createElement('div');
  pop.className = 'iconpop';
  pop.id = 'iconpop';
  pop.setAttribute('role', 'dialog');
  pop.setAttribute('aria-label', label);
  pop.innerHTML = `<input class="in" id="iconq" placeholder="Suchen" aria-label="${esc(label)}: suchen">${body}`;
  document.body.appendChild(pop);
  const r = anchorEl.getBoundingClientRect();
  Object.assign(pop.style, { left: Math.max(8, Math.min(r.left, innerWidth - 312)) + 'px', top: Math.max(8, Math.min(r.bottom + 4, innerHeight - pop.offsetHeight - 8)) + 'px' });
  $('iconq').focus();
  $('iconq').addEventListener('input', filterPicker);
  pop.addEventListener('click', e => {
    const b = e.target.closest('[data-pick]');
    if (!b) return;
    closePicker();
    pick(b.dataset.pick);
  });
  pop.addEventListener('keydown', e => { if (e.key === 'Escape') { e.stopPropagation(); closePicker(); $(anchorEl.id)?.focus(); } });
  setTimeout(() => addEventListener('pointerdown', outsidePicker));
}
function filterPicker() {
  const q = $('iconq').value.trim().toLowerCase();
  for (const b of $('iconpop').querySelectorAll('[data-pick]')) b.hidden = !!q && !b.title.toLowerCase().includes(q);
}
function outsidePicker(e) { if (!e.target.closest('#iconpop')) closePicker(); }
function closePicker() {
  $('iconpop')?.remove();
  removeEventListener('pointerdown', outsidePicker);
}

function openIconPicker(anchorEl, c, prop) {
  openPicker(anchorEl, 'Icon wählen', '<div class="icongrid"><button data-pick="" title="kein Icon" aria-label="kein Icon"><span class="muted">–</span></button>' +
    S.icons.map(i => `<button data-pick="${esc(i.name)}" title="${esc(i.name)}" aria-label="${esc(i.name)}">${iconTag(i.name)}</button>`).join('') + '</div>',
  v => setProp(c, prop, v || undefined));
}

// The app embeds its font, so an installed one is copied into the project first: it then looks the same everywhere.
async function openFontPicker(anchorEl, c, prop) {
  const list = () => '<button data-pick="" title="Standard">Standard</button><button data-pick="#file" title="Datei auswählen">Datei auswählen …</button>' +
    (S.fonts.length ? '<h3>Im Projekt</h3>' + S.fonts.map(f => `<button data-pick="${esc(f)}" title="${esc(f)}">${esc(f)}</button>`).join('') : '') +
    '<h3>Auf diesem Computer</h3>' + (!S.sysFonts ? '<p class="muted">Schriften werden gesucht …</p>' : S.sysFonts.map(f => {
      const name = f.family + (f.style ? ' ' + f.style : '');
      return `<button data-pick="#${f.id}" title="${esc(name)}" style="font-family:&quot;${esc(f.family.replace(/["\\]/g, ''))}&quot;,sans-serif;font-weight:${f.weight};font-style:${f.italic ? 'italic' : 'normal'}">${esc(name)}</button>`;
    }).join(''));
  openPicker(anchorEl, 'Schriftart wählen', `<div class="fontlist">${list()}</div><p class="hint">Die Datei kommt nach assets/ und in deine App. Prüf vor dem Weitergeben die Lizenz der Schrift: viele Systemschriften sind dafür nicht frei.</p>`, async v => {
    if (v === '#file') return pickFile('.ttf,.otf', file => uploadAsset(file, c, prop));
    if (v[0] !== '#') return setProp(c, prop, v || undefined);
    try {
      const path = await rpc('useFont', { id: +v.slice(1) });
      await loadAssets();
      setProp(c, prop, path);
      setMsg(`Die Schrift liegt jetzt in ${path} und wird in die App eingebettet.`);
    } catch (err) { setMsg(err.message, true); }
  });
  if (S.sysFonts) return;
  try { S.sysFonts = await rpc('systemFonts'); } catch (err) { setMsg(err.message, true); S.sysFonts = []; }
  const box = $('iconpop')?.querySelector('.fontlist');
  if (box) { box.innerHTML = list(); filterPicker(); }
}

// ---------- entries of lists, tables and trees ----------

const splitCells = line => line.replaceAll('\\;', '\0').split(';').map(s => s.trim().replaceAll('\0', ';'));
const joinCells = cells => cells.map(s => s.trim().replaceAll(';', '\\;').replace(/\\$/, '\\ ')).join('; ');

// The editor works on rows {d, cells}: d is the depth in a tree, only a table has more than one cell.
// Nothing changes until "Übernehmen", which is one step to undo.
function openEntries(c, prop) {
  const p = KIND(c).props.find(q => q.name === prop), table = c.type === 'Table', tree = c.type === 'Tree';
  const lines = c.props?.[prop] ?? p.default ?? [];
  const stack = [];
  let rows = lines.map(line => {
    if (table) return { d: 0, cells: splitCells(line) };
    const indent = line.length - line.trimStart().length;
    while (tree && stack.length && stack[stack.length - 1] >= indent) stack.pop();
    const d = tree ? stack.length : 0;
    stack.push(indent);
    return { d, cells: [line.trim()] };
  });
  let cols = Math.max(table ? 1 : 0, ...rows.map(r => r.cells.length), 1);
  const empty = (d = 0) => ({ d, cells: Array(cols).fill('') });
  for (const r of rows) while (r.cells.length < cols) r.cells.push('');
  if (!rows.length) rows.push(empty());

  const end = i => { let j = i + 1; while (j < rows.length && rows[j].d > rows[i].d) j++; return j; }; // after i and what is below it
  const dlg = document.createElement('dialog');
  dlg.id = 'entries';
  dlg.setAttribute('aria-labelledby', 'entriesTitle');
  document.body.appendChild(dlg);
  const draw = (i, k = 0) => {
    const head = !table ? '' : '<tr>' + rows[0]?.cells.map((_, j) =>
      `<th><span class="muted">Spalte ${j + 1}</span>${cols > 1 ? `<button class="rs" data-do="delcol" data-k="${j}" aria-label="Spalte ${j + 1} entfernen" title="Spalte entfernen">×</button>` : ''}</th>`).join('') + '<th></th></tr>';
    const btn = (what, i, label, sign, off) => `<button class="rs" data-do="${what}" data-i="${i}" aria-label="${label}" title="${label}"${off ? ' disabled' : ''}>${sign}</button>`;
    dlg.innerHTML = `<h2 id="entriesTitle">${table ? 'Zeilen' : 'Einträge'} von ${esc(c.name)}</h2><div class="erows"><table>${head}` + rows.map((r, i) =>
      '<tr>' + r.cells.map((v, k) => `<td${k ? '' : ` style="padding-left:${r.d * 24}px"`}><input class="in" data-i="${i}" data-k="${k}" value="${esc(v)}" aria-label="${table ? `Zeile ${i + 1}, Spalte ${k + 1}` : `Eintrag ${i + 1}`}"></td>`).join('') +
      '<td class="eacts">' + (tree ? btn('out', i, 'Eine Ebene höher', '⇤', !r.d) + btn('in', i, 'Unter den Eintrag darüber', '⇥', !i || rows[i - 1].d < r.d) + btn('sub', i, 'Untereintrag anlegen', '+') : '') +
      btn('up', i, 'Nach oben', '↑', !i) + btn('down', i, 'Nach unten', '↓', end(i) >= rows.length) + btn('del', i, 'Entfernen', '×') + '</td></tr>').join('') + '</table></div>' +
      `<div class="mtools"><button class="ghost small" data-do="add">+ ${table ? 'Zeile' : 'Eintrag'}</button>${table ? '<button class="ghost small" data-do="addcol">+ Spalte</button>' : ''}</div>` +
      `<p class="hint">Enter legt ${table ? 'die nächste Zeile' : 'den nächsten Eintrag'} an.${tree ? ' Tab rückt ein, Umschalt+Tab wieder aus.' : ''} Du kannst auch mehrere Zeilen auf einmal einfügen${table ? ', zum Beispiel aus Excel' : ''}.</p>` +
      '<div class="dlgend"><button class="ghost" data-do="cancel">Abbrechen</button><button class="primary" data-do="ok">Übernehmen</button></div>';
    if (i !== undefined) dlg.querySelector(`input[data-i="${Math.max(0, Math.min(i, rows.length - 1))}"][data-k="${k}"]`)?.focus();
  };
  const move = (i, by) => { // an entry moves with everything below it, past its neighbour of the same level
    let j;
    if (by > 0) { j = end(i); if (j >= rows.length || rows[j].d < rows[i].d) return i; j = end(j); }
    else { j = i - 1; while (j >= 0 && rows[j].d > rows[i].d) j--; if (j < 0 || rows[j].d < rows[i].d) return i; }
    const n = end(i) - i, part = rows.splice(i, n), to = by > 0 ? j - n : j;
    rows.splice(to, 0, ...part);
    return to;
  };
  const shift = (i, by) => {
    if (by > 0 ? !i || rows[i - 1].d < rows[i].d : !rows[i].d) return false;
    for (let j = i, e = end(i); j < e; j++) rows[j].d += by;
    return true;
  };
  const close = () => { dlg.close(); dlg.remove(); $('p-' + prop)?.focus(); };
  const act = (what, i, k) => {
    switch (what) {
      case 'add': rows.push(empty(tree ? rows[rows.length - 1]?.d : 0)); return draw(rows.length - 1);
      case 'sub': { const at = end(i); rows.splice(at, 0, empty(rows[i].d + 1)); return draw(at); }
      case 'del': rows.splice(i, end(i) - i); if (!rows.length) rows.push(empty()); return draw(i);
      case 'up': return draw(move(i, -1));
      case 'down': return draw(move(i, 1));
      case 'in': shift(i, 1); return draw(i);
      case 'out': shift(i, -1); return draw(i);
      case 'addcol': cols++; for (const r of rows) r.cells.push(''); return draw(0, cols - 1);
      case 'delcol': cols--; for (const r of rows) r.cells.splice(k, 1); return draw(0);
      case 'cancel': return close();
      case 'ok': {
        const v = rows.filter(r => r.cells.some(s => s.trim())).map(r => table ? joinCells(r.cells) : '  '.repeat(r.d) + r.cells[0].trim());
        close();
        return setProp(c, prop, v.length ? v : undefined);
      }
    }
  };
  dlg.addEventListener('input', e => { rows[+e.target.dataset.i].cells[+e.target.dataset.k] = e.target.value; });
  dlg.addEventListener('click', e => { const b = e.target.closest('[data-do]'); if (b) act(b.dataset.do, +b.dataset.i, +b.dataset.k); });
  dlg.addEventListener('cancel', e => { e.preventDefault(); close(); });
  dlg.addEventListener('keydown', e => {
    if (e.target.dataset.k === undefined || e.target.tagName !== 'INPUT') return;
    const i = +e.target.dataset.i, k = +e.target.dataset.k;
    if (e.key === 'Enter' && !e.isComposing) { e.preventDefault(); rows.splice(i + 1, 0, empty(rows[i].d)); draw(i + 1); }
    else if (e.key === 'Tab' && tree && shift(i, e.shiftKey ? -1 : 1)) { e.preventDefault(); draw(i); }
    else if (e.key === 'ArrowUp' && i) { e.preventDefault(); draw(i - 1, k); }
    else if (e.key === 'ArrowDown' && i < rows.length - 1) { e.preventDefault(); draw(i + 1, k); }
    else if (e.key === 'Backspace' && rows.length > 1 && rows[i].cells.every(s => !s) && end(i) === i + 1) { e.preventDefault(); rows.splice(i, 1); draw(Math.max(0, i - 1), k); }
  });
  dlg.addEventListener('paste', e => {
    const text = e.clipboardData.getData('text/plain').replace(/\r/g, '').replace(/\n+$/, '');
    if (e.target.dataset.k === undefined || !/[\n\t]/.test(text) || (!table && !text.includes('\n'))) return; // plain text goes into the field
    e.preventDefault();
    const i = +e.target.dataset.i, k = +e.target.dataset.k;
    text.split('\n').forEach((line, n) => {
      const r = rows[i + n] && (table || !n) ? rows[i + n] : (rows.splice(i + n, 0, empty(rows[i].d)), rows[i + n]);
      (table ? line.split('\t') : [line.trim()]).forEach((v, m) => {
        while (r.cells.length <= k + m) { cols++; for (const x of rows) x.cells.push(''); }
        r.cells[k + m] = v;
      });
    });
    draw(i, k);
  });
  draw();
  dlg.showModal();
  dlg.querySelector('input')?.focus();
}

// ---------- copy and paste ----------

// The clipboard holds {"fyneform": [controls]} as text, so controls also move between forms.
function copySelection() {
  const group = selectedGroup();
  if (!group.length) return false;
  S.clip = clone(group);
  setMsg(group.length === 1 ? `${group[0].name} kopiert.` : `${group.length} Controls kopiert.`);
  return true;
}

function paste(controls) {
  if (!controls?.length) return;
  const hit = S.sel && find(S.sel);
  let parent = hit && isContainer(hit.c) ? hit.c : hit?.p || S.form.root;
  if (parent.type === 'Tabs') parent = shownPage(parent);
  checkpoint();
  const pasted = [], also = new Set();
  for (const orig of controls) {
    const c = clone(orig), err = !S.kinds[c.type] ? `Unbekannter Typ ${c.type}.` : canHold(parent, c.type);
    if (err) { setMsg(err, true); continue; }
    walk(c, k => { // fresh names; handlers stay with the original, except the ones Fyne needs
      k.name = uniqueName(k.name, also, k.type);
      if (k.props?.sample) { k.props.items ??= k.props.sample; delete k.props.sample; } // copied in an older designer
      delete k.exported;
      if (k.contextMenu && !findMenu(k.contextMenu)) delete k.contextMenu;
      const req = (S.kinds[k.type]?.events || []).filter(e => e.required && (!S.kinds[k.type].items || k.events?.[e.name]));
      if (req.length) k.events = Object.fromEntries(req.map(e => [e.name, handlerName(k, e.name)]));
      else delete k.events;
    });
    const pb = layout().get(parent.name), size = c.bounds ? [c.bounds[2], c.bounds[3]] : S.kinds[c.type].defaultSize;
    const at = isAnchor(parent) ? [pb.x + (c.bounds?.[0] ?? 0) + 16, pb.y + (c.bounds?.[1] ?? 0) + 16] : [pb.x + pb.w, pb.y + pb.h];
    place(c, parent, at, size);
    pasted.push(c.name);
  }
  if (!pasted.length) { S.undo.pop(); return; }
  S.sel = pasted[0];
  S.extra = new Set(pasted.slice(1));
  showPagesOf(S.sel);
  changed();
}

const inField = e => e.target.closest?.('input, textarea, select');
for (const type of ['copy', 'cut']) document.addEventListener(type, e => {
  if (inField(e) || $('entries') || !copySelection()) return;
  e.preventDefault();
  e.clipboardData.setData('text/plain', JSON.stringify({ fyneform: S.clip }));
  if (type === 'cut') removeSelected();
});
document.addEventListener('paste', e => {
  if (inField(e)) return;
  e.preventDefault();
  let controls = S.clip;
  try { controls = JSON.parse(e.clipboardData.getData('text/plain')).fyneform || controls; } catch { /* not ours: use the last copy */ }
  paste(controls);
});

// ---------- toolbar, keys, save ----------

// Text in the panel that is not committed yet: a redraw nobody asked for would swallow it.
const typing = () => {
  const el = document.activeElement;
  return !!el?.closest('#props') && el.type !== 'checkbox' && el.type !== 'color' && el.defaultValue !== undefined && el.value !== el.defaultValue;
};
async function save() {
  try {
    const snapshot = JSON.stringify(S.form);
    const res = await rpc('save', { form: S.form, links: S.links });
    if (!ide) { S.saved = snapshot; saved(res); } // the IDE reports every save by itself, this one too
    return true;
  } catch (e) {
    if (!ide) notSaved(e.message);
    return false;
  }
}
function saved(res) {
  host({ type: 'saved', files: res.written || [] });
  const hs = res.handlers || [], gone = res.removed || [];
  S.unused = res.unused || [];
  S.confirm = null;
  setMsg((hs.length
    ? 'Gespeichert. Neu angelegt: ' + hs.map(h => `${h.name} (${h.file.split(/[\\/]/).pop()}:${h.line})`).join(', ') + '.'
    : 'Gespeichert, Code erzeugt.') + (gone.length ? ` Leere Handler ohne Control entfernt: ${gone.join(', ')}.` : ''));
  refresh(!typing());
}
function notSaved(text) {
  S.saved = ''; // the file may be written even though the code is not: stay unsaved until it all worked
  refresh(!typing());
  setMsg((ide ? '' : 'Nicht gespeichert: ') + text, true);
}

$('save').addEventListener('click', save);
$('undo').addEventListener('click', undo);
$('redo').addEventListener('click', redo);
$('grid').addEventListener('change', e => { S.grid = e.target.checked; });

// Zooms and keeps the point under the mouse (or the middle of the view) where it is.
let zoomTimer, typedTimer, typed = null;
const zoomText = () => Math.round(S.zoom * 100) + ' %';
function zoomTo(z, x, y) {
  typed = null; // the latest zoom wins
  if (!S.form || endDrag) return;
  const st = $('stage').getBoundingClientRect(), old = $('content').getBoundingClientRect();
  x ??= st.left + st.width / 2;
  y ??= st.top + st.height / 2;
  const at = [(x - old.left) / S.zoom, (y - old.top) / S.zoom];
  S.zoom = Math.min(4, Math.max(.25, z));
  $('zoom').value = zoomText();
  drawOverlay();
  if (S.ghost) { sizeGhost(); moveGhost(); }
  const now = $('content').getBoundingClientRect();
  $('stage').scrollLeft += now.left + at[0] * S.zoom - x;
  $('stage').scrollTop += now.top + at[1] * S.zoom - y;
  clearTimeout(zoomTimer); // until then the old picture is stretched
  zoomTimer = setTimeout(render, 120);
}
const zoomStep = d => zoomTo(Math.round((S.zoom + d * (S.zoom + d * .01 > 1 ? .25 : .1)) * 100) / 100);
$('zoomOut').addEventListener('click', () => zoomStep(-1));
$('zoomIn').addEventListener('click', () => zoomStep(1));
$('zoomFit').addEventListener('click', () => {
  const st = $('stage'), css = getComputedStyle(st), bars = $('win').offsetHeight - $('content').offsetHeight;
  zoomTo(Math.min((st.clientWidth - 2 * parseFloat(css.paddingLeft)) / S.form.size.w, (st.clientHeight - 2 * parseFloat(css.paddingTop) - bars) / S.form.size.h));
  st.scrollTo(0, 0);
});
for (const ev of ['focus', 'click']) $('zoom').addEventListener(ev, e => { if (e.target.value === zoomText()) e.target.select(); }); // the click's own caret undoes the first
const typedZoom = () => parseFloat($('zoom').value.replace(',', '.')) / 100 || S.zoom;
$('zoom').addEventListener('change', () => { if (typed === null) zoomTo(typedZoom()); });
// A press on the form, the toolbox or the tree means what is under the mouse now, so a typed zoom waits until it is over,
// and a double-click, too.
addEventListener('pointerdown', e => {
  clearTimeout(typedTimer);
  if (!e.target.closest?.('main')) { if (typed !== null) zoomTo(typed); }
  else if (document.activeElement === $('zoom') && $('zoom').value !== zoomText()) typed = typedZoom();
}, true);
for (const ev of ['pointerup', 'pointercancel']) addEventListener(ev, () => {
  clearTimeout(typedTimer);
  if (typed !== null) typedTimer = setTimeout(() => { if (typed !== null) zoomTo(typed); }, 400);
});
$('zoom').addEventListener('keydown', e => {
  if (e.key === 'Enter') e.target.blur();
  const d = { ArrowUp: 1, ArrowDown: -1 }[e.key];
  if (d) { e.preventDefault(); zoomStep(d); }
});
// Pinching on a trackpad arrives as a wheel with Ctrl, too.
$('stage').addEventListener('wheel', e => {
  if (!e.ctrlKey && !e.metaKey) return;
  e.preventDefault();
  zoomTo(S.zoom * Math.exp(-Math.max(-25, Math.min(25, e.deltaY)) * .01), e.clientX, e.clientY);
}, { passive: false });
for (const b of document.querySelectorAll('[data-theme]')) b.addEventListener('click', () => {
  const v = b.dataset.theme;
  if (S.form && v !== (S.form.theme || '')) edit(() => { S.form.theme = v || undefined; }); // not delete: the key keeps its place, so going back is clean
});
const systemDark = d => d.dark ?? matchMedia('(prefers-color-scheme: dark)').matches;

// The IDE calls this when the designer's tab comes to the front. Only a file changed elsewhere needs a
// reload; otherwise zoom, selection and undo stay as they are.
async function syncWithDisk() {
  if (!S.form && !ide) return location.reload(); // the file did not load last time
  if (!S.form) return;
  if (ide) return refreshLook();
  const d = await rpc('outdated');
  if (JSON.stringify(S.form) !== S.saved) return; // unsaved work wins
  if (d.changed) return location.reload();
  S.dark = systemDark(d);
  refreshLook();
}
function refreshLook() {
  render(); // images and fonts may have changed
  if (!typing()) renderProps(); // the code may have new handlers to choose from
}

const ARROWS = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
// VS Code runs its own commands for every key that gets as far as window, even a handled one.
const handled = e => { e.preventDefault(); e.stopPropagation(); };
document.addEventListener('keydown', e => {
  if (e.key === 'Escape' && document.body.classList.contains('carrying')) { handled(e); endDrag(); return; }
  if (e.altKey) return; // shortcuts of the IDE, and AltGr on Windows
  const mod = e.metaKey || e.ctrlKey, key = e.key.toLowerCase(), pop = e.target.closest?.('#iconpop');
  const undoKey = mod && (key === 'z' || key === 'y' && !e.shiftKey);
  if (ide && undoKey && inField(e) && (typing() || pop || $('entries') || e.target.closest('#search') || e.target.id === 'zoom' && e.target.value !== zoomText())) { // VS Code would undo the form instead of the typing
    handled(e);
    document.execCommand(key === 'y' || e.shiftKey ? 'redo' : 'undo');
    return;
  }
  // Without a focused element VS Code copies from the field that was used last.
  if (ide && mod && 'cxv'.includes(key) && document.activeElement === document.body) $('stage').focus({ preventScroll: true });
  if ($('entries')) return; // the entries dialog has the keys
  if (mod && key === 's' && !e.shiftKey) { handled(e); document.activeElement?.blur(); save(); return; }
  if (pop || inField(e) && !(ide && undoKey)) return;
  if (undoKey) { handled(e); key === 'y' || e.shiftKey ? redo() : undo(); return; }
  if (endDrag) return; // nothing else changes what the mouse is holding
  if (mod && key === 'd' && !e.shiftKey) { handled(e); if (copySelection()) paste(S.clip); return; } // duplicate
  if (mod && key === 'a' && !e.shiftKey) { // select the selection's siblings, or everything in the window
    handled(e);
    const names = (((S.sel && find(S.sel)?.p) || S.form.root).children || []).map(c => c.name);
    S.sel = names[0] || null;
    S.extra = new Set(names.slice(1));
    return refresh();
  }
  if (!S.sel) return;
  if (e.key === 'Delete' || e.key === 'Backspace') { handled(e); removeSelected(); return; }
  if (e.key === 'Escape') { handled(e); select(null); return; }
  const d = ARROWS[e.key];
  if (d && !mod && !e.target.closest?.('#tree')) {
    const group = selectedGroup(), p = find(S.sel)?.p;
    if (!group.length || !isAnchor(p)) return;
    handled(e);
    const step = e.shiftKey ? GRID : 1;
    edit(() => { for (const c of group) { c.bounds[0] += d[0] * step; c.bounds[1] += d[1] * step; } });
  }
});

addEventListener('beforeunload', e => {
  if (window.fyneformHost) return; // the IDE saves on close itself
  if (S.form && JSON.stringify(S.form) !== S.saved) e.preventDefault();
});

async function loadAssets() {
  const a = await rpc('assets'), fonts = a.fonts || [], images = a.images || [];
  if (fonts.join() === S.fonts.join() && images.join() === S.images.join()) return;
  S.fonts = fonts;
  S.images = images;
  renderProps();
}
// Files may appear next to the form while the designer is open: look again when a file field gets focus.
$('props').addEventListener('focusin', e => { if (e.target.list?.id === 'dl-image') loadAssets().catch(() => {}); });

(async () => {
  if (!token && !ide) {
    document.body.innerHTML = '<p style="padding:24px">Öffne den Link, den <code>fyneform design</code> ausgibt. Er enthält den Zugangsschlüssel.</p>';
    return;
  }
  const [d, l] = await Promise.all([rpc('describe'), rpc('load')]);
  for (const k of [...d.kinds, d.form, d.menuItem]) { k.props ||= []; k.events ||= []; } // Go sends null for empty lists
  S.kindList = d.kinds;
  S.kinds = Object.fromEntries(d.kinds.map(k => [k.name, k]));
  S.formKind = d.form;
  S.menuKind = d.menuItem;
  S.icons = d.icons || [];
  S.dark = systemDark(d);
  S.file = l.file;
  S.form = l.form;
  S.unused = l.unused || [];
  S.saved = S.sent = JSON.stringify(S.form);
  S.dirty = !!l.dirty;
  S.links = l.links || [];
  S.rev = l.rev;
  document.title = S.file + ' – Fyne Designer';
  renderToolbox();
  changed();
  loadAssets().catch(e => setMsg(e.message, true));
})().catch(e => setMsg(e.message, true));

// What VS Code tells the page: the text changed, a save worked or failed, the tab came to the front.
if (ide) ide.on = m => {
  if (m.type === 'broken') { S.broken = true; document.querySelector('.cols').inert = true; return setMsg(m.error, true); }
  if (!S.form && m.type === 'form') return host({ type: 'reload' }); // the text was broken when the tab opened
  if (m.type === 'form') {
    if (S.broken) { S.broken = false; document.querySelector('.cols').inert = false; setMsg(''); }
    show(m);
  } else if (m.type === 'dirty' && m.value !== S.dirty) { S.dirty = m.value; if (S.form) refresh(!typing()); }
  else if (m.type === 'saved') saved(m.result);
  else if (m.type === 'notSaved') notSaved(m.error);
  else if (m.type === 'shown') syncWithDisk();
};

// Side panels: drag their inner edge (or focus it and use the arrow keys) to change the width.
for (const sp of document.querySelectorAll('.split')) {
  const panel = $(sp.getAttribute('aria-controls')), dir = sp.dataset.side === 'left' ? 1 : -1;
  const setW = w => { panel.style.width = Math.max(180, Math.min(640, w)) + 'px'; };
  sp.addEventListener('pointerdown', e => {
    e.preventDefault();
    sp.setPointerCapture(e.pointerId);
    const x0 = e.clientX, w0 = panel.offsetWidth;
    sp.onpointermove = ev => setW(w0 + dir * (ev.clientX - x0));
    sp.onpointerup = () => { sp.onpointermove = sp.onpointerup = null; };
  });
  sp.addEventListener('keydown', e => {
    const d = { ArrowLeft: -16, ArrowRight: 16 }[e.key];
    if (d) { e.preventDefault(); e.stopPropagation(); setW(panel.offsetWidth + dir * d); }
  });
}
