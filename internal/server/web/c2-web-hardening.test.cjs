'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const appSource = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
const cssSource = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');
const terminalKeysSource = fs.readFileSync(path.join(__dirname, 'terminal-keys.js'), 'utf8');
const terminalKeys = require('./terminal-keys.js');

const formattingContext = vm.createContext({});
formattingContext.window = formattingContext;
for (const file of [
  'vendor/prettier-standalone.js',
  'vendor/prettier-parser-babel.js',
  'vendor/prettier-parser-html.js',
  'vendor/prettier-parser-postcss.js',
  'vendor/prettier-parser-yaml.js',
  'code-format.js',
  'participant-presentation.js',
]) {
  vm.runInContext(fs.readFileSync(path.join(__dirname, file), 'utf8'), formattingContext);
}

function flush(rounds = 12) {
  let p = Promise.resolve();
  for (let i = 0; i < rounds; i++) p = p.then(() => Promise.resolve());
  return p;
}

function walk(el, out = []) {
  if (!el) return out;
  out.push(el);
  for (const child of el.children || []) walk(child, out);
  return out;
}

function createAppVM(opts = {}) {
  const nodes = new Map();
  const winListeners = new Map();
  const docListeners = new Map();
  const saved = new Map(Object.entries(opts.stored || {}));
  const fetched = [];
  const revokedUrls = [];
  const clearedTimeouts = [];
  const pendingTimeouts = new Map();
  let nextTimeoutId = 500;
  let activeElement = null;

  function makeClassList(el) {
    return {
      add(...cs) {
        const set = new Set(String(el.className || '').split(/\s+/).filter(Boolean));
        cs.forEach(c => set.add(c));
        el.className = Array.from(set).join(' ');
      },
      remove(...cs) {
        const set = new Set(String(el.className || '').split(/\s+/).filter(Boolean));
        cs.forEach(c => set.delete(c));
        el.className = Array.from(set).join(' ');
      },
      contains(c) {
        return String(el.className || '').split(/\s+/).includes(c);
      },
      toggle(c, force) {
        const has = this.contains(c);
        const want = force === undefined ? !has : !!force;
        if (want) this.add(c);
        else this.remove(c);
        return want;
      },
    };
  }

  function matchesSimple(el, sel) {
    if (!el || !sel) return false;
    if (sel.startsWith('#')) return el.id === sel.slice(1);
    if (sel.startsWith('.')) return String(el.className || '').split(/\s+/).includes(sel.slice(1));
    return String(el.tagName || '').toLowerCase() === sel.toLowerCase();
  }

  function makeEl(tag = 'div') {
    const el = {
      tagName: String(tag).toUpperCase(),
      id: '',
      className: '',
      textContent: '',
      value: '',
      title: '',
      type: '',
      hidden: false,
      disabled: false,
      open: false,
      dataset: {},
      attrs: {},
      style: { setProperty() {}, removeProperty() {} },
      children: [],
      parts: new Map(),
      listeners: new Map(),
      scrollHeight: 40,
      offsetHeight: 40,
      get innerHTML() {
        return this._html ?? this.textContent;
      },
      set innerHTML(v) {
        this._html = String(v);
        if (v === '') {
          this.children = [];
          this.textContent = '';
        }
      },
      get childNodes() { return this.children; },
      get firstChild() { return this.children[0] || null; },
      get isConnected() { return !this._removed; },
      appendChild(child) {
        child.parentElement = this;
        child.parentNode = this;
        child._removed = false;
        this.children.push(child);
        return child;
      },
      append(...cs) { cs.forEach(c => this.appendChild(c)); },
      insertBefore(child, ref) {
        child.parentElement = this;
        child.parentNode = this;
        const idx = ref ? this.children.indexOf(ref) : -1;
        if (idx < 0) this.children.push(child);
        else this.children.splice(idx, 0, child);
        return child;
      },
      replaceChildren(...cs) {
        this.children = [];
        this.textContent = '';
        cs.forEach(c => this.appendChild(c));
      },
      remove() {
        this._removed = true;
        if (this.parentElement && Array.isArray(this.parentElement.children)) {
          this.parentElement.children = this.parentElement.children.filter(c => c !== this);
        }
        this.parentElement = null;
        this.parentNode = null;
      },
      contains(target) {
        return this === target || this.children.some(c => c && c.contains && c.contains(target));
      },
      closest(sel) {
        for (let cur = this; cur; cur = cur.parentElement) {
          if (sel === '[hidden]' && cur.hidden) return cur;
          if (matchesSimple(cur, sel)) return cur;
        }
        return null;
      },
      setAttribute(k, v) { this.attrs[k] = String(v); },
      getAttribute(k) { return this.attrs[k]; },
      hasAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k); },
      removeAttribute(k) { delete this.attrs[k]; },
      addEventListener(name, fn) {
        if (!this.listeners.has(name)) this.listeners.set(name, []);
        this.listeners.get(name).push(fn);
        this['on_' + name] = fn;
      },
      removeEventListener(name, fn) {
        const list = this.listeners.get(name);
        if (list) this.listeners.set(name, list.filter(x => x !== fn));
      },
      dispatch(name, ev = {}) {
        const list = this.listeners.get(name) || [];
        list.forEach(fn => fn(ev));
      },
      focus() { activeElement = this; this.focused = true; },
      select() { this.selected = true; },
      click() { this.clicked = true; if (typeof this.onclick === 'function') this.onclick({ stopPropagation() {}, preventDefault() {}, target: this }); },
      showModal() { this.open = true; },
      close() {
        this.open = false;
        this.closed = true;
        this.dispatch('close', {});
      },
      getBoundingClientRect() { return { x: 0, y: 0, width: 1200, height: 800 }; },
      querySelectorAll(sel) {
        return walk(this).filter(n => n !== this && matchesSimple(n, sel));
      },
      querySelector(sel) {
        const found = walk(this).find(n => n !== this && matchesSimple(n, sel));
        if (found) return found;
        if (!this.parts.has(sel)) {
          const created = makeEl('div');
          if (sel.startsWith('.')) created.className = sel.slice(1);
          this.parts.set(sel, created);
          this.appendChild(created);
        }
        return this.parts.get(sel);
      },
    };
    el.classList = makeClassList(el);
    return el;
  }

  const body = makeEl('body');
  const node = id => {
    if (!nodes.has(id)) {
      const el = makeEl('div');
      el.id = id;
      body.appendChild(el);
      nodes.set(id, el);
    }
    return nodes.get(id);
  };

  const storageObj = opts.throwingStorage
    ? {
        getItem() { throw new Error('storage blocked'); },
        setItem() { throw new Error('storage blocked'); },
        removeItem() { throw new Error('storage blocked'); },
        key() { throw new Error('storage blocked'); },
        get length() { throw new Error('storage blocked'); },
      }
    : {
        getItem: k => (saved.has(k) ? saved.get(k) : null),
        setItem: (k, v) => saved.set(k, String(v)),
        removeItem: k => saved.delete(k),
        key: i => Array.from(saved.keys())[i] || null,
        get length() { return saved.size; },
      };

  const documentObj = {
    body,
    hidden: false,
    readyState: 'loading',
    documentElement: { dataset: {}, style: { setProperty() {} }, classList: { toggle() {} } },
    get activeElement() { return activeElement; },
    set activeElement(v) { activeElement = v; },
    getElementById: node,
    createElement: makeEl,
    createElementNS: (_, tag) => makeEl(tag),
    createTextNode: text => Object.assign(makeEl('#text'), { textContent: text }),
    addEventListener(name, fn) {
      if (!docListeners.has(name)) docListeners.set(name, []);
      docListeners.get(name).push(fn);
    },
    removeEventListener(name, fn) {
      const list = docListeners.get(name);
      if (list) docListeners.set(name, list.filter(x => x !== fn));
    },
    querySelectorAll(sel) {
      return walk(body).filter(n => n !== body && matchesSimple(n, sel));
    },
    querySelector(sel) {
      return walk(body).find(n => n !== body && matchesSimple(n, sel)) || null;
    },
  };

  class FakeTerminal {
    constructor() {
      this.written = [];
      this.disposed = false;
      this.element = makeEl('div');
      this.buffer = { active: { viewportY: 0, baseY: 0 } };
      this.unicode = {};
    }
    loadAddon() {}
    open(host) { host.appendChild(this.element); }
    write(text, cb) { this.written.push(text); if (cb) cb(); }
    reset() {}
    scrollToBottom() {}
    scrollToLine() {}
    dispose() { this.disposed = true; }
  }

  const context = {
    document: documentObj,
    window: {
      innerWidth: opts.innerWidth || 1280,
      innerHeight: 800,
      addEventListener(name, fn) {
        if (!winListeners.has(name)) winListeners.set(name, []);
        winListeners.get(name).push(fn);
      },
      matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
      getSelection: () => null,
      GtmuxTerminalKeys: null,
      GtmuxActivity: require('./activity.js'),
      GtmuxPromptIdentity: require('./prompt-identity.js'),
      GtmuxCodeFormat: formattingContext.GtmuxCodeFormat,
      GtmuxCodeReading: require('./code-reading.js'),
      GtmuxTrace: require('./trace-model.js'),
      GtmuxParticipantPresentation: formattingContext.GtmuxParticipantPresentation,
    },
    navigator: { language: opts.language || 'en-US', clipboard: { writeText: async () => {} } },
    location: { href: 'http://127.0.0.1:8765/', pathname: '/', search: '', hash: '', host: '127.0.0.1:8765' },
    history: { replaceState() {} },
    URL,
    URLSearchParams,
    localStorage: storageObj,
    fetch: async (url, options) => {
      fetched.push({ url: String(url), options: options || {} });
      if (opts.onFetch) return opts.onFetch(String(url), options || {});
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({}), text: async () => '' };
    },
    Terminal: FakeTerminal,
    FitAddon: { FitAddon: class { fit() {} } },
    Unicode11Addon: { Unicode11Addon: class {} },
    ResizeObserver: class { observe() {} disconnect() {} },
    AbortController,
    console,
    setTimeout(fn, ms) {
      const id = ++nextTimeoutId;
      pendingTimeouts.set(id, { fn, ms });
      return id;
    },
    clearTimeout(id) {
      clearedTimeouts.push(id);
      pendingTimeouts.delete(id);
    },
    setInterval: () => 999,
    clearInterval: () => {},
    requestAnimationFrame: () => 1,
    cancelAnimationFrame: () => {},
  };

  // Override URL.revokeObjectURL in context so tests can observe revocations.
  const URLWrapper = function (u, base) { return new URL(u, base); };
  URLWrapper.revokeObjectURL = url => { revokedUrls.push(url); };
  URLWrapper.createObjectURL = () => 'blob:fake-url';
  context.URL = URLWrapper;
  context.globalThis = context;
  context.window.URL = URLWrapper;
  context.window.localStorage = storageObj;

  const bootTail = "  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot);\n  else boot();";
  assert.ok(appSource.includes(bootTail), 'app.js boot tail marker changed');
  const instrumented = appSource.replace(bootTail, `
    globalThis.__c2 = {
      fetchRemotes, switchServer, gate, setupCodeBox, setupKeyboard, setupPin,
      makeComposer, applyLanguagePref, removeTile, setTileMode, tileTermStart,
      pollRadar, codePanelEl, showSpeakerProfile, boot,
      setToken: t => { token = t; },
      getToken: () => token,
      setShareOwner: () => { SHARE.known = true; SHARE.all = true; SHARE.input = true; },
      getRemotes: () => REMOTES,
      setRemotes: r => { REMOTES = r; },
      getActiveRemote: () => ACTIVE_REMOTE_ID,
      setActiveRemote: id => { ACTIVE_REMOTE_ID = id; },
      getWB: () => WB,
      setComposeCache: c => { composeCache = c; },
      getComposeCache: () => composeCache,
      setPaneComposer: c => { paneComposer = c; },
      getPaneComposer: () => paneComposer,
      setSettingsOpen,
      isSettingsPanelOpen,
      setCaches: () => {
        chatLive['%1'] = { text: 'remote live' };
        pendingPrompts['%1'] = [{ text: 'hello' }];
        commandReceipts['%1'] = [{ id: 'rcpt-1' }];
        chatExpanded['%1'] = { '0': true };
        chatHistory = { scope: '%1', turns: [] };
        lastTurns = [{ prompt: 'remote turn' }];
        panesRows = [{ pane_id: '%1' }];
        showPin('pinned remote prompt');
      },
      getCaches: () => ({
        chatLive, pendingPrompts, commandReceipts, chatExpanded,
        chatHistory, lastTurns, panesRows, pinShown
      }),
      show,
      openCmdk,
    };
  `);

  const vmCtx = vm.createContext(context);
  vm.runInContext(terminalKeysSource, vmCtx);
  vm.runInContext(instrumented, vmCtx);

  return {
    api: context.__c2,
    node,
    body,
    saved,
    fetched,
    revokedUrls,
    clearedTimeouts,
    pendingTimeouts,
    docListeners,
    winListeners,
    storageObj,
    documentObj,
    fireDoc(name, ev) { (docListeners.get(name) || []).forEach(fn => fn(ev)); },
    fireWin(name, ev) { (winListeners.get(name) || []).forEach(fn => fn(ev)); },
  };
}

test('C2MW-005 fetchRemotes calls switchServer on removed remote, switchServer isolates compose/pane caches, and gate resets remote/receipt/settings state', async () => {
  let remotesReply = { local: { name: 'Mac' }, remotes: [{ id: 'bwh', name: 'bwh', url: 'https://bwh.example' }] };
  const h = createAppVM({
    stored: { 'gtmux.token': 'tok-1', 'gtmux.compose-generation:': 'gen-1' },
    onFetch: async url => {
      if (url.includes('/api/remotes')) {
        return { ok: true, status: 200, headers: { get: () => null }, json: async () => remotesReply };
      }
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => [] };
    },
  });

  h.api.setToken('tok-1');
  h.api.setShareOwner();
  await h.api.fetchRemotes(false);
  h.api.switchServer('bwh');
  assert.equal(h.api.getActiveRemote(), 'bwh');

  // Seed a Workbench tile, dirty composeCache with XHR + blob URL, pane-ID caches, and pinned prompt.
  const tileEl = h.documentObj.createElement('div');
  h.body.appendChild(tileEl);
  const tile = { id: '%1', x: 0, y: 0, w: 400, h: 300, mode: 'term', timer: 1, el: tileEl, removed: false };
  h.api.getWB().tiles = [tile];

  let aborted = 0;
  h.api.setComposeCache({
    key: 'gtmux.compose::tok:srv:bwh',
    credential: 'tok-1',
    generation: 'gen-1',
    drafts: { '%1': { text: 'unsent remote draft', files: [] } },
    history: {},
    recent: [],
    snippets: [],
    urls: new Set(['blob:remote-attachment']),
    requests: new Set([{ abort() { aborted++; } }]),
    timer: 777,
    dirty: true,
    revoked: false,
  });
  h.api.setCaches();
  assert.equal(h.api.getCaches().pinShown, 'pinned remote prompt');

  // When active remote 'bwh' disappears from /api/remotes, fetchRemotes() must call switchServer('')!
  remotesReply = { local: { name: 'Mac' }, remotes: [] };
  await h.api.fetchRemotes(false);

  assert.equal(h.api.getActiveRemote(), '');
  assert.equal(tile.removed, true, 'removed remote tile must be torn down via switchServer');
  assert.equal(h.api.getWB().tiles.length, 0);
  assert.equal(aborted, 1, 'in-flight compose XHR must be aborted on switchServer');
  assert.deepEqual(h.revokedUrls, ['blob:remote-attachment'], 'compose object URLs must be revoked on switchServer');
  assert.ok(h.saved.has('gtmux.compose::tok:srv:bwh'), 'dirty compose draft must be flushed before retiring');
  assert.equal(h.api.getComposeCache(), null);

  const caches = h.api.getCaches();
  assert.deepEqual(Object.keys(caches.chatLive), []);
  assert.deepEqual(Object.keys(caches.pendingPrompts), []);
  assert.deepEqual(Object.keys(caches.commandReceipts), []);
  assert.deepEqual(Object.keys(caches.chatExpanded), []);
  assert.equal(caches.chatHistory, null);
  assert.equal(caches.lastTurns.length, 0);
  assert.equal(caches.panesRows, null);
  assert.equal(caches.pinShown, '');

  // Now verify gate() resets REMOTES, ACTIVE_REMOTE_ID, commandReceipts, switcher, and settings state.
  h.api.setRemotes([{ id: 'lab', name: 'lab', url: 'https://lab.example' }]);
  h.api.setActiveRemote('lab');
  h.api.setCaches();
  h.api.setSettingsOpen(true, h.node('gear'));
  assert.equal(h.api.isSettingsPanelOpen(), true);

  h.api.gate('unpaired');
  assert.equal(h.api.getRemotes().length, 0);
  assert.equal(h.api.getActiveRemote(), '');
  assert.deepEqual(Object.keys(h.api.getCaches().commandReceipts), []);
  assert.equal(h.api.isSettingsPanelOpen(), false);
  assert.equal(h.node('settings').hidden, true);
  assert.equal(h.node('server-switcher').hidden, true);
});

test('C2MW-006 terminal-keys close() avoids focus theft, localStorage errors are caught, and scrollIdle timers are cleaned up and guarded', async () => {
  // 1. terminal-keys.js close() does not steal focus when overlay is already closed and clears lastFocus.
  const fakeDoc = (() => {
    class El {
      constructor(tag) {
        this.tagName = tag;
        this.children = [];
        this.dataset = {};
        this.attrs = {};
        this.disabled = false;
        this.textContent = '';
      }
      appendChild(el) { el.parent = this; this.children.push(el); return el; }
      remove() { if (this.parent) this.parent.children = this.parent.children.filter(x => x !== this); this.parent = null; }
      set innerHTML(_) { this.children = []; }
      setAttribute(k, v) { this.attrs[k] = v; }
      addEventListener() {}
      focus() { fakeDoc.activeElement = this; this.focusCount = (this.focusCount || 0) + 1; }
      get isConnected() { return this === fakeDoc.body || !!this.parent?.isConnected; }
      get offsetParent() { return this.parent; }
      querySelectorAll() { return []; }
    }
    const d = {
      createElement: tag => new El(tag),
      hidden: false,
      activeElement: null,
      addEventListener() {},
      removeEventListener() {},
    };
    d.body = new El('body');
    return d;
  })();
  global.document = fakeDoc;
  try {
    const opener = fakeDoc.createElement('button');
    const otherInput = fakeDoc.createElement('input');
    fakeDoc.body.appendChild(opener);
    fakeDoc.body.appendChild(otherInput);
    const tk = terminalKeys.create({
      zh: false,
      getId: () => '%1',
      canInput: () => true,
      request: async () => ({ ok: false }),
      send: async () => ({ ok: true, json: async () => ({}) }),
      echo: () => {},
    });
    fakeDoc.body.appendChild(tk.button);
    try {
      opener.focus();
      tk.open();
      // Closing while open restores focus to opener once.
      tk.sync(false);
      assert.equal(fakeDoc.activeElement, opener);
      const openerFocusAfterClose = opener.focusCount;

      // Focus moves to another input; calling sync(false) again while already closed must NOT steal focus!
      otherInput.focus();
      tk.sync(false);
      assert.equal(fakeDoc.activeElement, otherInput, 'closing an already-closed overlay must not steal focus');
      assert.equal(opener.focusCount, openerFocusAfterClose);
    } finally {
      tk.dispose();
    }
  } finally {
    delete global.document;
  }

  // 2. Throwing localStorage never throws unhandled exceptions on 401 or storage event.
  const hThrow = createAppVM({
    throwingStorage: true,
    onFetch: async () => ({ ok: false, status: 401, headers: { get: () => null }, json: async () => ({}) }),
  });
  hThrow.api.setToken('tok-expired');
  await assert.doesNotReject(async () => {
    hThrow.api.pollRadar();
    await flush();
  });
  assert.equal(hThrow.api.getToken(), null);
  assert.doesNotThrow(() => {
    hThrow.api.boot();
    hThrow.fireWin('storage', { storageArea: hThrow.storageObj, key: 'gtmux.token', oldValue: 'a', newValue: 'b' });
  });

  // 3. scrollIdle timers are cleared in removeTile, setTileMode, and gate, and callback guards removed/non-term tiles.
  const h = createAppVM({ stored: { 'gtmux.token': 'tok-1' } });
  h.api.setToken('tok-1');

  function makeTermTile() {
    const el = h.documentObj.createElement('div');
    const bodyEl = h.documentObj.createElement('div');
    el.appendChild(bodyEl);
    h.body.appendChild(el);
    const tile = {
      id: '%5',
      agent: { pane_id: '%5', agent: 'claude', status: 'idle' },
      mode: 'term',
      el,
      body: bodyEl,
      pending: 'queued output',
      removed: false,
    };
    h.api.tileTermStart(tile);
    const xt = bodyEl.children.find(c => c.className === 'xt');
    xt.dispatch('wheel', {});
    assert.ok(tile.scrollIdle, 'wheel event must schedule scrollIdle');
    return tile;
  }

  // 3a. removeTile clears scrollIdle and callback no-ops if invoked late.
  const t1 = makeTermTile();
  const id1 = t1.scrollIdle;
  const cb1 = h.pendingTimeouts.get(id1).fn;
  h.api.removeTile(t1, true);
  assert.ok(h.clearedTimeouts.includes(id1), 'removeTile must clearTimeout(t.scrollIdle)');
  assert.equal(t1.scrollIdle, null);
  assert.doesNotThrow(() => cb1(), 'late scrollIdle callback on removed tile must not throw');

  // 3b. setTileMode clears scrollIdle.
  const t2 = makeTermTile();
  const id2 = t2.scrollIdle;
  const cb2 = h.pendingTimeouts.get(id2).fn;
  h.api.setTileMode(t2, 'chat');
  assert.ok(h.clearedTimeouts.includes(id2), 'setTileMode must clearTimeout(t.scrollIdle)');
  assert.equal(t2.scrollIdle, null);
  assert.doesNotThrow(() => cb2(), 'late scrollIdle callback after switching to chat must not throw');

  // 3c. gate clears scrollIdle on all workbench tiles.
  const t3 = makeTermTile();
  const id3 = t3.scrollIdle;
  h.api.getWB().tiles = [t3];
  h.api.gate('expired');
  assert.ok(h.clearedTimeouts.includes(id3), 'gate must clearTimeout(t.scrollIdle)');
  assert.equal(t3.scrollIdle, null);
});

test('C2MW-007 P2 Web polish: fetchRemotes on code-box/storage sync, composer dispose retires dialogs, tk-backdrop suppresses shortcuts, and live language switch updates labels', async () => {
  const h = createAppVM({
    stored: { 'gtmux.token': 'tok-init' },
    onFetch: async url => {
      if (url.includes('/api/enroll')) {
        return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ token: 'tok-paired' }) };
      }
      if (url.includes('/api/remotes')) {
        return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ local: { name: 'Mac' }, remotes: [] }) };
      }
      if (url.includes('/api/agents')) {
        return { ok: true, status: 200, headers: { get: () => null }, json: async () => [] };
      }
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) };
    },
  });

  // 1. setupCodeBox calls fetchRemotes(false) after pairing.
  h.api.setupCodeBox();
  h.node('gate-code-input').value = 'ABCD-1234';
  h.node('gate-code').dispatch('submit', { preventDefault() {} });
  await flush();
  assert.ok(
    h.fetched.some(r => r.url.endsWith('/api/remotes')),
    'setupCodeBox must call fetchRemotes(false) after successful pairing'
  );

  // 2. storage token-sync listener calls fetchRemotes(false).
  h.fetched.length = 0;
  h.api.boot();
  await flush();
  h.fetched.length = 0;
  h.saved.set('gtmux.token', 'tok-from-other-tab');
  h.fireWin('storage', {
    storageArea: h.storageObj,
    key: 'gtmux.token',
    oldValue: 'tok-paired',
    newValue: 'tok-from-other-tab',
  });
  await flush();
  assert.ok(
    h.fetched.some(r => r.url.endsWith('/api/remotes')),
    'storage token sync must call fetchRemotes(false)'
  );

  // 3. makeComposer().dispose() retires open expanded compose editor and activeCommandsSheet.
  h.api.setShareOwner();
  const composer = h.api.makeComposer(() => '%1', () => {}, false);
  h.body.appendChild(composer.el);
  const expandBtn = walk(composer.el).find(n => String(n.className).includes('cx-expand'));
  assert.ok(expandBtn, 'composer should have expand button');
  expandBtn.click();
  const openEditorsBefore = walk(h.body).filter(n => String(n.className).includes('compose-editor'));
  assert.equal(openEditorsBefore.length, 1);

  const cmdBtn = walk(composer.el).find(n => String(n.className).includes('cx-commands'));
  assert.ok(cmdBtn, 'composer should have commands button');
  cmdBtn.click();
  const openCmdDialogsBefore = walk(h.body).filter(n => String(n.className).includes('cmd-palette-dialog'));
  assert.equal(openCmdDialogsBefore.length, 1);

  composer.dispose();
  assert.equal(walk(h.body).filter(n => String(n.className).includes('compose-editor')).length, 0, 'dispose must retire compose editor');
  assert.equal(walk(h.body).filter(n => String(n.className).includes('cmd-palette-dialog')).length, 0, 'dispose must retire activeCommandsSheet');

  // 4. setupKeyboard ignores global shortcuts while .tk-backdrop is open.
  h.api.show('workbench');
  h.node('cmdk').hidden = true;
  h.api.setupKeyboard();
  const backdrop = h.documentObj.createElement('div');
  backdrop.className = 'tk-backdrop';
  h.body.appendChild(backdrop);

  let prevented = false;
  h.fireDoc('keydown', { key: 'k', metaKey: true, target: { tagName: 'BODY' }, preventDefault() { prevented = true; } });
  assert.equal(prevented, false, 'shortcuts must be ignored while .tk-backdrop is open');
  assert.equal(h.node('cmdk').hidden, true);
  backdrop.remove();

  // 5. applyLanguagePref refreshes terminal-keys labels and #pinned .pin-copy title/aria-label.
  const pinBar = h.node('pinned');
  const pinCopy = pinBar.querySelector('.pin-copy');
  h.api.setupPin();

  const paneComp = h.api.makeComposer(() => '%1', () => {}, false);
  h.body.appendChild(paneComp.el);
  h.api.setPaneComposer(paneComp);

  h.api.applyLanguagePref('zh');
  assert.equal(pinCopy.title, '复制本轮消息');
  assert.equal(pinCopy.getAttribute('aria-label'), '复制本轮消息');
  assert.equal(paneComp.keys.button.textContent, '按键');
  assert.equal(paneComp.keys.button.title, '打开终端按键');

  h.api.applyLanguagePref('en');
  assert.equal(pinCopy.title, 'Copy prompt');
  assert.equal(pinCopy.getAttribute('aria-label'), 'Copy prompt');
  assert.equal(paneComp.keys.button.textContent, 'Keys');
  assert.equal(paneComp.keys.button.title, 'Open terminal keys');
  paneComp.dispose();
});

test('C2MW-008 UI-CRAFT vector disclosure chevrons, 44px KB workspace touch targets, inspector positioning, and symmetric search padding', () => {
  const h = createAppVM({ stored: { 'gtmux.token': 'tok-1' } });
  h.api.setToken('tok-1');
  h.api.setShareOwner();

  // 1. codePanelEl .code-call-outline > summary uses SVG stroke chevron (>= 14px) instead of native triangle.
  const panel = h.api.codePanelEl(JSON.stringify({ cmd: 'git status && npm test' }), { hint: 'json', compact: false });
  const outlineSummary = walk(panel).find(n => n.tagName === 'SUMMARY');
  assert.ok(outlineSummary, 'multi-command code panel should render summary');
  const outlineChev = walk(outlineSummary).find(n => String(n.className).includes('disclosure-chev'));
  assert.ok(outlineChev, 'code-call-outline summary must contain .disclosure-chev');
  assert.match(outlineChev.innerHTML, /<svg\b[^>]*class="ui-icon"/, 'disclosure-chev must render SVG ui-icon');

  // 2. .profile-provenance summary uses SVG stroke chevron.
  h.api.showSpeakerProfile('hq', { kind: 'hq', agent: 'codex' });
  const hqSummary = walk(h.body).find(n => n.tagName === 'SUMMARY' && n.parentElement && String(n.parentElement.className).includes('profile-provenance'));
  assert.ok(hqSummary, 'HQ speaker profile should render .profile-provenance summary');
  const hqChev = walk(hqSummary).find(n => String(n.className).includes('disclosure-chev'));
  assert.ok(hqChev, 'profile-provenance summary must contain .disclosure-chev');
  assert.match(hqChev.innerHTML, /<svg\b[^>]*class="ui-icon"/);

  // 3. CSS checks for UI-CRAFT §1, §2, §5.
  assert.match(cssSource, /\.profile-provenance summary\s*\{[^}]*list-style:\s*none;/);
  assert.match(cssSource, /\.profile-provenance summary::-webkit-details-marker\s*\{\s*display:\s*none;\s*\}/);
  assert.match(cssSource, /\.code-call-outline\s*>\s*summary\s*\{[^}]*list-style:\s*none;/);
  assert.match(cssSource, /\.code-call-outline\s*>\s*summary::-webkit-details-marker\s*\{\s*display:\s*none;\s*\}/);
  assert.match(cssSource, /\.disclosure-chev\s+\.ui-icon\s*\{\s*width:\s*14px;\s*height:\s*14px;\s*\}/);

  assert.match(cssSource, /\.kb-ws-search-wrap\s*\{[^}]*padding:\s*10px;/, '.kb-ws-search-wrap must use symmetric padding: 10px');
  assert.match(cssSource, /@media\s*\(pointer:\s*coarse\),\s*\(max-width:\s*680px\)\s*\{[^}]*\.kb-ws-btn,\s*\.kb-ws-mini-btn,\s*\.kb-ws-nav-item,\s*\.kb-ws-search-clear\s*\{[^}]*min-height:\s*44px;/);
  assert.match(cssSource, /\.kb-ws-grid\s*\{[^}]*position:\s*relative;/);
  assert.doesNotMatch(cssSource, /\.kb-ws-inspector\s*\{[^}]*top:\s*48px;/, '.kb-ws-inspector must not hardcode top: 48px over wrapped .kb-ws-bar');
  assert.match(cssSource, /\.kb-ws-inspector\s*\{[^}]*position:\s*absolute;[^}]*top:\s*0;/);
});
