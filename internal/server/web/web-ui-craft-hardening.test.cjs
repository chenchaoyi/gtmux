'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const hqHub = require('./hq-hub.js');
const hqMatter = require('./hq-matter.js');
const terminalKeys = require('./terminal-keys.js');

const appSource = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
const hubSource = fs.readFileSync(path.join(__dirname, 'hq-hub.js'), 'utf8');
const matterSource = fs.readFileSync(path.join(__dirname, 'hq-matter.js'), 'utf8');
const cssSource = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');
const mapSource = fs.readFileSync(path.join(__dirname, 'conversation-map.js'), 'utf8');

function flush(rounds = 12) {
  let p = Promise.resolve();
  for (let i = 0; i < rounds; i++) p = p.then(() => Promise.resolve());
  return p;
}

function walk(node, out = []) {
  if (!node) return out;
  out.push(node);
  for (const child of node.children || []) walk(child, out);
  return out;
}

function allText(node) {
  return walk(node).map(n => n.textContent || '').filter(Boolean).join(' ');
}

function fakeHubDoc() {
  function makeNode(tag) {
    return {
      tagName: tag.toUpperCase(),
      className: '',
      textContent: '',
      value: '',
      placeholder: '',
      hidden: false,
      disabled: false,
      type: '',
      attrs: {},
      children: [],
      isConnected: true,
      setAttribute(k, v) { this.attrs[k] = String(v); },
      getAttribute(k) { return this.attrs[k]; },
      appendChild(child) { child.parentElement = this; this.children.push(child); return child; },
      set innerHTML(v) { if (v === '') this.children = []; },
    };
  }
  return { createElement: makeNode, createElementNS: (_, tag) => makeNode(tag) };
}

function createAppHarness(opts = {}) {
  const nodes = new Map();
  const winListeners = new Map();
  const docListeners = new Map();
  const clearedIntervals = [];
  let nextTimerId = 100;
  let activeElement = null;
  const copied = [];

  function matchesSelector(el, sel) {
    if (!el || !sel) return false;
    if (sel.startsWith('#')) return el.id === sel.slice(1);
    const tid = /^\[data-testid="([^"]+)"\]$/.exec(sel);
    if (tid) return el.attrs && el.attrs['data-testid'] === tid[1];
    const sec = /^\[data-section="([^"]+)"\]$/.exec(sel);
    if (sec) return el.dataset && el.dataset.section === sec[1];
    if (sel.startsWith('.')) {
      const cls = sel.slice(1);
      return String(el.className || '').split(/\s+/).includes(cls);
    }
    return String(el.tagName || '').toLowerCase() === sel.toLowerCase();
  }

  function makeEl(tagName = 'div') {
    const classes = new Set();
    const el = {
      tagName: String(tagName || 'div').toUpperCase(),
      id: '',
      dataset: {},
      attrs: {},
      hidden: false,
      disabled: false,
      value: '',
      textContent: '',
      style: { setProperty(k, v) { this[k] = v; } },
      children: [],
      isConnected: true,
      get className() { return Array.from(classes).join(' '); },
      set className(v) {
        classes.clear();
        String(v || '').split(/\s+/).filter(Boolean).forEach(c => classes.add(c));
      },
      classList: {
        add(...cs) { cs.forEach(c => classes.add(c)); },
        remove(...cs) { cs.forEach(c => classes.delete(c)); },
        contains(c) { return classes.has(c); },
        toggle(c, force) {
          if (force === undefined) {
            if (classes.has(c)) { classes.delete(c); return false; }
            classes.add(c); return true;
          }
          if (force) classes.add(c); else classes.delete(c);
          return !!force;
        },
      },
      get innerHTML() {
        return this._html !== undefined ? this._html : this.textContent;
      },
      set innerHTML(v) {
        this._html = String(v);
        this.children = [];
        if (v === '') this.textContent = '';
      },
      appendChild(child) {
        child.parentElement = this;
        this.children.push(child);
        return child;
      },
      insertBefore(child, ref) {
        child.parentElement = this;
        const idx = this.children.indexOf(ref);
        if (idx >= 0) this.children.splice(idx, 0, child);
        else this.children.push(child);
        return child;
      },
      replaceChildren(...items) {
        this.children = [];
        this.textContent = '';
        items.forEach(it => this.appendChild(it));
      },
      remove() {
        this.removed = true;
        if (this.parentElement) {
          this.parentElement.children = this.parentElement.children.filter(c => c !== this);
          this.parentElement = null;
        }
      },
      setAttribute(k, v) { this.attrs[k] = String(v); },
      getAttribute(k) { return this.attrs[k]; },
      addEventListener(name, fn) {
        if (!this._listeners) this._listeners = new Map();
        if (!this._listeners.has(name)) this._listeners.set(name, []);
        this._listeners.get(name).push(fn);
        this['on' + name] = fn;
      },
      dispatch(name, ev) {
        const list = (this._listeners && this._listeners.get(name)) || [];
        list.forEach(fn => fn(ev));
      },
      closest() { return null; },
      focus() { activeElement = this; this.focused = true; },
      click() { this.clicked = true; if (typeof this.onclick === 'function') this.onclick({ stopPropagation() {}, preventDefault() {} }); },
      showModal() { this.open = true; },
      close() { this.open = false; if (typeof this.onclose === 'function') this.onclose(); },
      getBoundingClientRect() { return { left: 0, top: 0, width: 1200, height: 800 }; },
      querySelector(sel) {
        return walk(this).slice(1).find(n => matchesSelector(n, sel)) || null;
      },
      querySelectorAll(sel) {
        return walk(this).slice(1).filter(n => matchesSelector(n, sel));
      },
    };
    return el;
  }

  function node(id) {
    if (!nodes.has(id)) {
      const el = makeEl('div');
      el.id = id;
      nodes.set(id, el);
    }
    return nodes.get(id);
  }

  const body = makeEl('body');
  const saved = new Map(Object.entries(opts.stored || {}));
  const pendingTimeouts = [];
  const fetchImpl = opts.fetch || (async () => ({ ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) }));

  const doc = {
    documentElement: { dataset: {}, style: { setProperty() {} }, classList: { toggle() {} } },
    body,
    readyState: 'loading',
    get activeElement() { return activeElement; },
    set activeElement(v) { activeElement = v; },
    getElementById: node,
    createElement: makeEl,
    createElementNS: (_, tag) => makeEl(tag),
    createDocumentFragment: () => makeEl('fragment'),
    createTextNode: text => Object.assign(makeEl('#text'), { textContent: String(text) }),
    addEventListener(name, fn) {
      if (!docListeners.has(name)) docListeners.set(name, []);
      docListeners.get(name).push(fn);
    },
    removeEventListener(name, fn) {
      if (!docListeners.has(name)) return;
      docListeners.set(name, docListeners.get(name).filter(f => f !== fn));
    },
    querySelector(sel) { return walk(body).find(n => matchesSelector(n, sel)) || null; },
    querySelectorAll(sel) { return walk(body).filter(n => matchesSelector(n, sel)); },
  };

  const win = {
    innerWidth: opts.innerWidth ?? 1280,
    innerHeight: 800,
    addEventListener(name, fn) {
      if (!winListeners.has(name)) winListeners.set(name, []);
      winListeners.get(name).push(fn);
    },
    removeEventListener(name, fn) {
      if (!winListeners.has(name)) return;
      winListeners.set(name, winListeners.get(name).filter(f => f !== fn));
    },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    GtmuxHQHub: hqHub,
    GtmuxHQMatter: hqMatter,
    GtmuxDocuments: require('./documents.js'),
    GtmuxActivity: require('./activity.js'),
    GtmuxPromptIdentity: require('./prompt-identity.js'),
  };

  const context = {
    document: doc,
    window: win,
    navigator: {
      language: opts.language || 'en-US',
      clipboard: {
        writeText: txt => {
          copied.push(txt);
          return opts.clipboardFail ? Promise.reject(new Error('denied')) : Promise.resolve();
        },
      },
    },
    location: { href: 'http://localhost:8765/', pathname: '/', search: '', hash: '' },
    history: { replaceState() {} },
    localStorage: {
      getItem: k => (saved.has(k) ? saved.get(k) : null),
      setItem: (k, v) => saved.set(k, String(v)),
      removeItem: k => saved.delete(k),
      key: i => Array.from(saved.keys())[i],
      get length() { return saved.size; },
    },
    fetch: fetchImpl,
    URL,
    URLSearchParams,
    AbortController,
    TextDecoder,
    Blob,
    crypto: globalThis.crypto,
    console,
    setTimeout(fn, ms) {
      const id = ++nextTimerId;
      pendingTimeouts.push({ id, fn, ms, cleared: false });
      return id;
    },
    clearTimeout(id) {
      const entry = pendingTimeouts.find(t => t.id === id);
      if (entry) entry.cleared = true;
    },
    setInterval() { return ++nextTimerId; },
    clearInterval(id) { clearedIntervals.push(id); },
  };
  context.globalThis = context;
  win.document = doc;

  const marker = "  if (document.readyState === 'loading')";
  assert.ok(appSource.includes(marker), 'boot marker missing in app.js');

  const injected = `
    globalThis.__api = {
      startWorkbench,
      openKnowledgeWorkspace,
      closeKnowledgeWorkspace,
      retireKnowledgeWorkspace,
      fetchKBWorkspaceList,
      fetchKBWorkspaceEntry,
      fetchKBWorkspaceHealth,
      runKBWorkspaceAction,
      openHQMatters,
      gate,
      switchServer,
      renderTree,
      setupKeyboard,
      setupRail,
      labelChrome,
      showConversationDocument,
      trimIncompleteUtf8Tail,
      pollConversation,
      ensureTerm,
      renderServerSwitcher,
      setToken: v => { token = v; },
      getToken: () => token,
      setShare: s => { SHARE = Object.assign(SHARE, s); },
      setRemotes: list => { REMOTES = list; },
      setActiveRemote: id => { ACTIVE_REMOTE_ID = id; },
      getActiveRemote: () => ACTIVE_REMOTE_ID,
      setRemotesProbeTimer: id => { remotesProbeTimer = id; },
      getRemotesProbeTimer: () => remotesProbeTimer,
      setAgents: list => { lastAgents = list; WB.agents = list; },
      setWBOn: v => { WB.on = v; },
      getKBState: () => kbWSState,
      getKBWS: () => kbWS,
      getKBSeqs: () => ({ list: kbWSListSeq, entry: kbWSEntrySeq }),
      setCurAgent: a => { curAgent = a; curPane = a && a.pane_id || null; },
      setExternalSettings: v => { externalSettings = v; },
      getExternalSettings: () => externalSettings,
      setCmdkRows: (rows, pickFn) => { cmdkRows = rows; cmdkSel = 0; pickCmdk = pickFn; },
      setTermMock: (termObj, fitObj, text) => { term = termObj; fit = fitObj; lastText = text; },
      onWritePane: fn => { writePane = fn; },
      onDrawChat: fn => { drawChat = fn; },
      onOpenAgent: fn => { openAgent = fn; },
      onAddTile: fn => { addTile = fn; },
      onFlashTile: fn => { flashTile = fn; },
      onHome: fn => { home = fn; },
      boot,
    };
  `;

  vm.runInNewContext(appSource.replace(marker, injected + '\n' + marker), context);

  // Pre-seed pinned and mode chrome expected by boot().
  ['pin-copy', 'pin-toggle', 'pin-body'].forEach(cls => {
    const child = makeEl('button');
    child.className = cls;
    node('pinned').appendChild(child);
  });
  ['chat', 'term'].forEach(mode => {
    const btn = makeEl('button');
    btn.setAttribute('data-mode', mode);
    node('mode').appendChild(btn);
  });

  return {
    api: context.__api,
    node,
    doc,
    win,
    body,
    copied,
    clearedIntervals,
    pendingTimeouts,
    winListeners,
    docListeners,
    runTimeouts() {
      const list = pendingTimeouts.splice(0, pendingTimeouts.length);
      list.forEach(t => { if (!t.cleared) t.fn(); });
    },
    fireDocKey(ev) {
      const event = Object.assign({ defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {} }, ev);
      (docListeners.get('keydown') || []).forEach(fn => fn(event));
      return event;
    },
    fireWinResize() {
      (winListeners.get('resize') || []).forEach(fn => fn());
    },
  };
}

test('WUH-001 desktop kb-workspace exit, board wikilink tab switch, and vault/cross-server KB retirement & async guards', async () => {
  let resolveSlowEntry;
  const requests = [];
  const h = createAppHarness({
    innerWidth: 1280,
    fetch: async url => {
      requests.push(url);
      if (url.includes('/api/hq/board')) {
        return {
          ok: true,
          status: 200,
          headers: { get: () => null },
          json: async () => ({
            exists: true,
            text: 'See [[pitfalls/alias-guard]] for details.',
          }),
        };
      }
      if (url.includes('/api/hq/knowledge/entry')) {
        return new Promise(resolve => {
          resolveSlowEntry = () => resolve({
            ok: true,
            status: 200,
            headers: { get: () => null },
            json: async () => ({ id: 'accounts/secret', title: 'Vault Secret', body: 'TOP_SECRET_PLAINTEXT', sensitive: true }),
          });
        });
      }
      if (url.includes('/api/hq/knowledge')) {
        return {
          ok: true,
          status: 200,
          headers: { get: () => null },
          json: async () => ({ entries: [{ id: 'accounts/secret', title: 'Vault Secret', sensitive: true }], topics: [] }),
        };
      }
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) };
    },
  });

  h.api.setToken('tok-owner-1');
  h.api.setShare({ known: true, all: true, input: true });
  h.api.setRemotes([{ id: 'remote-a', name: 'Server A' }]);

  // P0-1: Opening KB Workspace from Workbench and returning via startWorkbench hides #kb-workspace.
  h.api.setWBOn(true);
  h.api.openKnowledgeWorkspace();
  assert.equal(h.node('kb-workspace').hidden, false);
  h.api.closeKnowledgeWorkspace();
  assert.equal(h.node('kb-workspace').hidden, true, 'startWorkbench must hide #kb-workspace');
  assert.equal(h.node('workbench').hidden, false);

  // P0-2: Clicking a Board [[wikilink]] switches to Knowledge tab via selectTab without ReferenceError.
  h.api.openHQMatters(null, 'board');
  await flush();
  const dlg = h.body.querySelector('.hq-matters-dialog');
  assert.ok(dlg, 'HQ Hub dialog should mount');
  const wikiBtn = walk(dlg).find(n => String(n.className || '').includes('kb-wikilink'));
  assert.ok(wikiBtn, 'Board markdown should render a wikilink button');
  assert.doesNotThrow(() => wikiBtn.click());
  await flush();
  assert.ok(requests.some(u => u.includes('/api/hq/knowledge?q=pitfalls%2Falias-guard')), 'wikilink must query Knowledge tab');
  const kbTab = walk(dlg).find(n => n.attrs && n.attrs['data-hq-tab'] === 'knowledge');
  assert.equal(kbTab.attrs['aria-selected'], 'true');

  // P0-3: Vault plaintext and KB state retire cleanly on gate() and switchServer(), and stale async fetches are ignored.
  h.api.openKnowledgeWorkspace('accounts/secret');
  const seqBeforeGate = h.api.getKBSeqs();
  assert.ok(resolveSlowEntry, 'expected in-flight KB entry request');
  h.api.gate('expired');
  assert.equal(h.api.getKBWS(), null, 'gate() must clear kbWS instance');
  assert.equal(h.node('kb-workspace').hidden, true, 'gate() must hide #kb-workspace');
  assert.equal(h.node('kb-workspace').children.length, 0, 'gate() must wipe #kb-workspace DOM');
  assert.equal(h.api.getKBState().entry, null, 'gate() must wipe cached vault entry');
  assert.ok(h.api.getKBSeqs().entry > seqBeforeGate.entry, 'gate() must bump kbWSEntrySeq');

  // Resolve the stale in-flight vault entry after gate(): it must NOT repopulate state.
  resolveSlowEntry();
  await flush();
  assert.equal(h.api.getKBState().entry, null, 'stale credential KB entry response must be ignored');

  // Cross-server switchServer() also retires KB workspace and drops stale remote response.
  resolveSlowEntry = null;
  h.api.setToken('tok-owner-2');
  h.api.setShare({ known: true, all: true, input: true });
  h.api.openKnowledgeWorkspace('accounts/secret');
  assert.ok(resolveSlowEntry);
  h.api.switchServer('remote-a');
  assert.equal(h.api.getKBWS(), null, 'switchServer() must clear kbWS');
  assert.equal(h.node('kb-workspace').hidden, true);
  assert.equal(h.api.getKBState().entry, null);
  resolveSlowEntry();
  await flush();
  assert.equal(h.api.getKBState().entry, null, 'stale cross-server KB entry response must be ignored');
});

test('WUH-002 board persistent search input, https issue_url validation, localized labels, code vault hint, and unique retire testid', () => {
  const doc = fakeHubDoc();
  const now = 2_000_000;

  // P1-1 & P2: Situation Board keeps search <input> DOM node mounted across oninput/filter/expand, and localizes multi-pane count.
  const board = hqHub.renderBoardView(doc, {
    exists: true,
    updated_at: now - 60,
    text: '# Board',
    structured: {
      fleet: { total_live: 3, tracked_panes: 3, working: 1, waiting: 0, idle: 1, decisions: 0, resource_tier: 'normal' },
      panes: [
        { id: 'p1', pane_id: '%1', loc: 'repo-a', doing: 'Fix CJK search', live_status: 'working', live_present: true, category: 'active' },
        { id: 'p2', pane_id: '', pane_ids: ['%2', '%3'], loc: 'Shells', doing: 'Utilities', live_present: false, category: 'shell' },
      ],
      decisions: [],
      handoffs: [],
      reaped: [],
      untracked_panes: [],
      standing: [],
    },
  }, { zh: true, nowSec: now });

  const searchBefore = walk(board).find(n => n.attrs['data-testid'] === 'hq-board-search');
  assert.ok(searchBefore, 'board search input must exist');
  searchBefore.value = 'Utilities';
  searchBefore.oninput({ target: searchBefore });
  const searchAfterInput = walk(board).find(n => n.attrs['data-testid'] === 'hq-board-search');
  assert.equal(searchAfterInput, searchBefore, 'oninput must keep the exact same <input> DOM node for CJK IME');

  // Localized multi-pane count in ZH.
  assert.match(allText(board), /2 个窗格/);
  assert.doesNotMatch(allText(board), /2 panes/);

  // Filter click also preserves the exact same <input> DOM node.
  const allChip = walk(board).find(n => n.attrs['data-testid'] === 'hq-board-filter-active');
  allChip.onclick();
  assert.equal(walk(board).find(n => n.attrs['data-testid'] === 'hq-board-search'), searchBefore);

  // P2: renderKnowledgeDetail localizes entry.provenance.
  const detailZh = hqHub.renderKnowledgeDetail(doc, {
    id: 'pitfalls/test',
    title: 'Test',
    body: 'Body',
    provenance: 'correction',
    at: now - 30,
  }, { zh: true, nowSec: now, onBack() {} });
  assert.match(allText(detailZh), /用户纠正/);
  assert.doesNotMatch(allText(detailZh), /\bcorrection\b/);

  // P1-10 + P2: issue_url rejects javascript:/http: and accepts https://; deduplicated retire testid; localized rv.op; <code> vault-locked hint.
  const ws = hqHub.createKnowledgeWorkspace(doc, {
    onStartAction() {},
    onToggleHistory() {},
    onToggleInspector() {},
  });
  const baseEntry = {
    id: 'pitfalls/url-check',
    revision: 'rev12345678',
    topic: 'pitfalls',
    title: 'URL validation check',
    body: 'Body text',
    audience: 'everyone',
    promoted_at: now - 100,
    issue_url: 'javascript:alert(1)',
    at: now - 100,
  };
  ws.update({
    zh: true,
    nowSec: now,
    data: { entries: [baseEntry], topics: [] },
    selectedID: baseEntry.id,
    entry: baseEntry,
    inspectorOpen: true,
    historyOpen: true,
    historyRows: [{ revision: 'rev12345678', at: now - 100, op: 'revise', title: 'v1' }],
  });
  let nodes = walk(ws.el);
  assert.equal(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-act-feedback'), undefined, 'javascript: issue_url must not render feedback link');
  assert.equal(nodes.filter(n => n.attrs['data-testid'] === 'kb-ws-act-retire').length, 1, 'kb-ws-act-retire must be unique');
  assert.equal(nodes.filter(n => n.attrs['data-testid'] === 'kb-ws-ins-act-retire').length, 1, 'inspector retire button uses kb-ws-ins-act-retire');
  assert.match(allText(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-history-list')), /修订/);

  // Valid https:// issue_url renders feedback link.
  const safeEntry = Object.assign({}, baseEntry, { issue_url: 'https://github.com/example/repo/issues/1' });
  ws.update({ zh: false, nowSec: now, data: { entries: [safeEntry], topics: [] }, selectedID: safeEntry.id, entry: safeEntry });
  const fbLink = walk(ws.el).find(n => n.attrs['data-testid'] === 'kb-ws-act-feedback');
  assert.ok(fbLink && fbLink.href === 'https://github.com/example/repo/issues/1');

  // Vault-locked CLI hint renders with <code> and no raw backticks.
  const lockedEntry = { id: 'accounts/locked', topic: 'accounts', title: 'Locked', body: 'locked', sensitive: true, encrypted: true, vault_locked: true, at: now };
  ws.update({ zh: false, nowSec: now, data: { entries: [lockedEntry], topics: [] }, selectedID: lockedEntry.id, entry: lockedEntry });
  const lockedCard = walk(ws.el).find(n => n.attrs['data-testid'] === 'kb-ws-vault-locked');
  assert.ok(lockedCard);
  const codeNode = walk(lockedCard).find(n => n.tagName === 'CODE');
  assert.ok(codeNode && codeNode.textContent === 'gtmux knowledge vault status');
  assert.doesNotMatch(allText(lockedCard), /`/, 'vault-locked hint must not contain raw backticks');
});

test('WUH-003 workbench renderTree memoization/focus, terminal-keys grid memoization & document Escape, and conversation-map zero-height guard', async () => {
  // P1-5: Workbench renderTree skips no-op repaints and preserves focus including hq-hub-btn.
  const h = createAppHarness();
  h.api.setShare({ known: true, all: true, input: true });
  const agents = [
    { pane_id: '%hq', agent: 'Codex', role: 'supervisor', status: 'idle', source: 'tmux', session: 'hq', loc: 'hq:0.0' },
    { pane_id: '%1', agent: 'Claude', status: 'working', source: 'tmux', session: 'work', loc: 'work:0.0', task: 'Build' },
  ];
  h.api.renderTree(agents);
  const hubBtn1 = h.node('tree').querySelector('[data-testid="hq-hub-btn"]');
  assert.ok(hubBtn1);
  hubBtn1.focus();

  // Identical poll skips DOM wipe: exact same button node stays mounted.
  h.api.renderTree(agents.map(a => Object.assign({}, a)));
  const hubBtn2 = h.node('tree').querySelector('[data-testid="hq-hub-btn"]');
  assert.equal(hubBtn2, hubBtn1, 'identical renderTree poll must skip DOM rebuild');

  // Changed status rebuilds DOM and restores focus to hq-hub-btn.
  h.api.renderTree([agents[0], Object.assign({}, agents[1], { status: 'waiting' })]);
  const hubBtn3 = h.node('tree').querySelector('[data-testid="hq-hub-btn"]');
  assert.notEqual(hubBtn3, hubBtn1);
  assert.equal(h.doc.activeElement, hubBtn3, 'renderTree rebuild must restore focus to hq-hub-btn');

  // P1-6: Terminal Keys preserves grid buttons on unchanged refresh and closes on document Escape.
  const docKeyHandlers = [];
  class TKEl {
    constructor(tag) { this.tagName = tag; this.children = []; this.dataset = {}; this.attrs = {}; this.disabled = false; this.textContent = ''; }
    appendChild(el) { el.parent = this; el.parentElement = this; this.children.push(el); return el; }
    remove() { if (this.parent) this.parent.children = this.parent.children.filter(x => x !== this); this.parent = null; }
    set innerHTML(_) { this.children = []; }
    setAttribute(k, v) { this.attrs[k] = v; }
    addEventListener(k, v) { this[k] = v; }
    focus() { global.document.activeElement = this; }
    get isConnected() { return this === global.document.body || !!(this.parent && this.parent.isConnected); }
    get offsetParent() { return this.parent; }
    querySelectorAll() { return walk(this).filter(x => x.tagName === 'button' && !x.disabled); }
    click() { if (!this.disabled && this.onclick) this.onclick({ target: this, preventDefault() {} }); }
  }
  const prevDoc = global.document;
  global.document = {
    createElement: tag => new TKEl(tag),
    hidden: false,
    body: new TKEl('body'),
    addEventListener(type, fn) { if (type === 'keydown') docKeyHandlers.push(fn); },
    removeEventListener(type, fn) {
      if (type === 'keydown') {
        const idx = docKeyHandlers.indexOf(fn);
        if (idx >= 0) docKeyHandlers.splice(idx, 1);
      }
    },
  };
  const capPayload = () => ({
    version: 1,
    context: { boot: 'b1', pane_binding: 'p1', proof: 'p', expires_at: Math.floor(Date.now() / 1000) + 120 },
    can_input: true,
    actions: [],
    keys: [{ key: 'Up', label: 'Up', label_zh: '上', group: 'navigation', modifier_sets: [[]] }],
  });
  const tk = terminalKeys.create({
    zh: false,
    getId: () => '%1',
    canInput: () => true,
    request: async () => ({ ok: true, headers: { get: () => null }, json: async () => capPayload() }),
    send: async () => ({ ok: true, json: async () => ({}) }),
    echo() {},
  });
  try {
    global.document.body.appendChild(tk.button);
    await tk.refresh();
    tk.open();
    await flush();
    const upBtn1 = walk(global.document.body).find(x => x.dataset && x.dataset.key === 'Up');
    assert.ok(upBtn1);
    upBtn1.focus();

    // Unchanged 8s poll refresh keeps the exact same Up button DOM node and focus.
    await tk.refresh();
    const upBtn2 = walk(global.document.body).find(x => x.dataset && x.dataset.key === 'Up');
    assert.equal(upBtn2, upBtn1, 'unchanged capability poll must not rebuild terminal-keys grid');
    assert.equal(global.document.activeElement, upBtn1);

    // Document-level Escape closes the overlay even when focus isn't inside overlay, and removes listener.
    assert.equal(docKeyHandlers.length, 1);
    let prevented = false;
    docKeyHandlers[0]({ key: 'Escape', preventDefault() { prevented = true; }, stopPropagation() {} });
    assert.equal(prevented, true);
    assert.equal(docKeyHandlers.length, 0, 'close() must remove document Escape listener');
  } finally {
    tk.dispose();
    if (prevDoc === undefined) delete global.document; else global.document = prevDoc;
  }

  // P2: conversation-map.js guards track.clientHeight === 0 against NaN / TypeError.
  const mapCtx = {
    window: {
      addEventListener() {},
      removeEventListener() {},
      dispatchEvent() {},
      GtmuxTrace: {
        conversationOutline: turns => turns.map((_, i) => ({
          turn: i + 1,
          sourceIndex: i,
          key: 'k' + i,
          bookmarkKey: 'bk' + i,
          prompt: 'Prompt ' + i,
          summary: 'Summary ' + i,
        })),
      },
    },
    document: {
      createElement: () => {
        const classes = new Set();
        return {
          className: '',
          dataset: {},
          style: { setProperty() {} },
          children: [],
          hidden: false,
          clientHeight: 0,
          offsetTop: 0,
          offsetHeight: 0,
          setAttribute() {},
          append(...kids) { kids.forEach(k => this.children.push(k)); },
          appendChild(k) { this.children.push(k); return k; },
          remove() {},
          getBoundingClientRect: () => ({ top: 0, height: 0 }),
          classList: { add: c => classes.add(c), remove: c => classes.delete(c), toggle: (c, f) => (f ? classes.add(c) : classes.delete(c)) },
        };
      },
      addEventListener() {},
      removeEventListener() {},
    },
    requestAnimationFrame: () => 1,
    cancelAnimationFrame() {},
    setTimeout,
    clearTimeout,
    CustomEvent: class { constructor(t, d) { this.type = t; this.detail = d && d.detail; } },
  };
  vm.runInNewContext(mapSource, mapCtx);
  const main = mapCtx.document.createElement('div');
  main.isConnected = true;
  main.clientWidth = 400;
  main.clientHeight = 500;
  const scroll = mapCtx.document.createElement('div');
  scroll.querySelectorAll = () => Array.from({ length: 10 }, () => mapCtx.document.createElement('div'));
  scroll.addEventListener = () => {};
  scroll.removeEventListener = () => {};
  const dispose = mapCtx.window.GtmuxConversationMap.mount(main, scroll, Array.from({ length: 10 }, () => ({})), en => en);
  const nav = main.children[0];
  const track = nav.children[0];
  track.clientHeight = 0;
  assert.doesNotThrow(() => track.onpointermove({ pointerType: 'mouse', clientY: 120 }));
  assert.doesNotThrow(() => track.onpointerdown({ pointerType: 'touch', clientY: 120 }));
  dispose();
});

test('WUH-004 keyboard shortcuts, resize retention, cmdk IME Enter guard, wb-panes SVG retention, and HQ Hub Open fallback', async () => {
  const h = createAppHarness({
    innerWidth: 1280,
    fetch: async url => {
      if (url.includes('/api/hq/board')) {
        return {
          ok: true,
          status: 200,
          headers: { get: () => null },
          json: async () => ({
            exists: true,
            text: '# Board',
            structured: {
              fleet: { total_live: 1, tracked_panes: 1 },
              panes: [{ id: 'sh', pane_id: '%99', loc: 'shell', doing: 'zsh', live_present: true, category: 'active' }],
              decisions: [], handoffs: [], reaped: [], untracked_panes: [], standing: [],
            },
          }),
        };
      }
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) };
    },
  });

  // P1-8: labelChrome keeps SVG layout icon on #wb-panes.
  h.api.labelChrome();
  assert.match(h.node('wb-panes').innerHTML, /<svg\b/, 'wb-panes must retain its SVG layout icon');

  // P1-7a: #panes Escape clicks #panes-back instead of directly forcing startRadar().
  h.api.setupKeyboard();
  ['gate', 'radar', 'workbench', 'pane', 'chat', 'kb-workspace', 'cmdk'].forEach(id => { h.node(id).hidden = true; });
  h.node('panes').hidden = false;
  let panesBackClicks = 0;
  h.node('panes-back').onclick = () => { panesBackClicks++; };
  h.fireDocKey({ key: 'Escape', target: {} });
  assert.equal(panesBackClicks, 1, '#panes Escape must click #panes-back');

  // P1-7b: Cmd/Ctrl+F in #kb-workspace focuses [data-testid="kb-ws-search"].
  h.node('panes').hidden = true;
  h.node('kb-workspace').hidden = false;
  const searchEl = h.doc.createElement('input');
  searchEl.setAttribute('data-testid', 'kb-ws-search');
  h.node('kb-workspace').appendChild(searchEl);
  h.fireDocKey({ key: 'f', metaKey: true, target: {} });
  assert.equal(searchEl.focused, true, 'Cmd+F in #kb-workspace must focus search input');

  // P1-7c: window.resize crossing wide threshold preserves #kb-workspace instead of calling home().
  let homeCalls = 0;
  h.api.boot();
  h.api.onHome(() => { homeCalls++; });
  ['gate', 'radar', 'workbench', 'panes', 'pane', 'chat'].forEach(id => { h.node(id).hidden = true; });
  h.node('kb-workspace').hidden = false;
  h.win.innerWidth = 600;
  h.fireWinResize();
  assert.equal(homeCalls, 0, 'window.resize must preserve #kb-workspace');

  // P1-7d: cmdk-input Enter ignores IME composition (isComposing / keyCode 229).
  let picked = 0;
  h.api.setCmdkRows([{ pane_id: '%1' }], () => { picked++; });
  const ci = h.node('cmdk-input');
  ci.dispatch('keydown', { key: 'Enter', isComposing: true, preventDefault() {} });
  ci.dispatch('keydown', { key: 'Enter', isComposing: false, keyCode: 229, preventDefault() {} });
  assert.equal(picked, 0, 'IME composition Enter must not pick cmdk row');
  ci.dispatch('keydown', { key: 'Enter', isComposing: false, keyCode: 13, preventDefault() {} });
  assert.equal(picked, 1);

  // P1-11: HQ Hub Board Open falls back to {pane_id, source:'tmux'} and uses flashTile(addTile) on wide Workbench.
  const added = [];
  const flashed = [];
  const opened = [];
  h.api.onAddTile(target => { added.push(target); return { el: h.doc.createElement('div'), target }; });
  h.api.onFlashTile(tile => { flashed.push(tile); });
  h.api.onOpenAgent(target => { opened.push(target); });
  h.api.setToken('tok');
  h.api.setShare({ known: true, all: true, input: true });
  h.api.setAgents([]); // plain shell pane %99 is not in lastAgents
  h.api.setWBOn(true);
  h.win.innerWidth = 1280;
  h.api.openHQMatters(null, 'board');
  await flush();
  const dlg = h.body.querySelector('.hq-matters-dialog');
  const jumpBtn = walk(dlg).find(n => n.attrs && n.attrs['data-testid'] === 'hq-board-jump-%99');
  assert.ok(jumpBtn);
  jumpBtn.click();
  assert.deepEqual(added.map(t => ({ pane_id: t.pane_id, source: t.source })), [{ pane_id: '%99', source: 'tmux' }]);
  assert.equal(flashed.length, 1);
  assert.equal(opened.length, 0);
});

test('WUH-005 KB Copy in-place update via copyText, document 507 storage_full, gate remotesProbeTimer cleanup, pollConversation catch guard, and hidden pane resize guard', async () => {
  const h = createAppHarness({
    fetch: async url => {
      if (url.includes('/api/artifacts/resolve')) {
        return { ok: false, status: 507, headers: { get: () => null }, json: async () => ({}) };
      }
      if (url.includes('/api/session-follow')) {
        return { ok: false, status: 500, headers: { get: () => null }, json: async () => ({}) };
      }
      if (url.includes('/api/hq/knowledge/entry')) {
        return {
          ok: true,
          status: 200,
          headers: { get: () => null },
          json: async () => ({ id: 'pitfalls/copy', topic: 'pitfalls', title: 'Copy Test', body: 'Line 1\nLine 2', at: 1000 }),
        };
      }
      if (url.includes('/api/hq/knowledge')) {
        return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ entries: [{ id: 'pitfalls/copy', topic: 'pitfalls', title: 'Copy Test', at: 1000 }], topics: [] }) };
      }
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ turns: [] }) };
    },
  });

  // KB Copy uses copyText() and updates button label in place without wiping the article node.
  h.api.setToken('tok-copy');
  h.api.setShare({ known: true, all: true, input: true });
  h.api.openKnowledgeWorkspace('pitfalls/copy');
  await flush();
  const articleBefore = h.node('kb-workspace').querySelector('.kb-ws-article');
  const copyBtn = h.node('kb-workspace').querySelector('[data-testid="kb-ws-copy"]');
  assert.ok(articleBefore && copyBtn);
  copyBtn.click();
  await flush();
  assert.deepEqual(h.copied, ['Line 1\nLine 2']);
  assert.equal(copyBtn.textContent, 'Copied');
  assert.equal(h.node('kb-workspace').querySelector('.kb-ws-article'), articleBefore, 'KB Copy must not wipe reader article DOM');

  // Document resolve HTTP 507 renders storage_full message instead of generic failed message.
  h.api.showConversationDocument('/tmp/report.md', { session_id: 'sess-1', home_id: '' }, false);
  await flush();
  const docDialog = h.body.querySelector('.conversation-document');
  assert.ok(docDialog);
  assert.match(allText(docDialog), /storage is full/i);

  // gate() clears remotesProbeTimer.
  h.api.setRemotesProbeTimer(777);
  h.api.gate('unpaired');
  assert.equal(h.api.getRemotesProbeTimer(), null);
  assert.ok(h.clearedIntervals.includes(777), 'gate() must clearInterval(remotesProbeTimer)');

  // pollConversation follow catch does not call drawChat when externalSettings is already null.
  let drawCalls = 0;
  h.api.onDrawChat(() => { drawCalls++; });
  h.node('chat').hidden = false;
  h.api.setCurAgent({ source: 'native', session_id: 's1', home_id: 'h1', agent: 'Codex', can_read_conversation: true, current_client: 'unconfirmed' });
  h.api.setExternalSettings(null);
  h.api.pollConversation();
  await flush();
  const callsAfterNull = drawCalls;
  // With externalSettings non-null, failing /api/session-follow resets it to null and redraws once more.
  h.api.setExternalSettings({ hq: true });
  h.api.pollConversation();
  await flush();
  assert.equal(h.api.getExternalSettings(), null);
  assert.ok(drawCalls > callsAfterNull, 'transitioning non-null externalSettings to null should redraw');

  // ensureTerm window resize guards hidden #pane before refit/writePane.
  assert.match(appSource, /if\s*\(\$\('pane'\)\.hidden\)\s*return;/, 'ensureTerm resize must guard hidden #pane');
});

test('WUH-006 UI Craft §2 SVG controls, WCAG-AA tokens, amber machine state, mobile kb-btn, wrapping headers/grids, focus-visible, and reduced-motion guards', () => {
  // 1. UI Craft §2: Zero bare Unicode control glyphs in interactive controls across app.js, hq-hub.js, hq-matter.js, style.css.
  assert.doesNotMatch(appSource, /label \+ ' ▾'/, 'server-switcher must use SVG chevron instead of ▾');
  assert.doesNotMatch(appSource, /Show more ▾|Show less ▴/, 'cmd-palette-more must use SVG chevron');
  assert.doesNotMatch(appSource, /Live view ›|View Terminal ›/, 'chat-cmd-link must use SVG chevron');
  assert.doesNotMatch(appSource, /cx-skill-chip-remove';\s*(?:cmdRm|rm)\.textContent\s*=\s*'×'/, 'skill/command chip remove must use SVG close');
  assert.doesNotMatch(hubSource, /'‹ All entries'|'‹ Workspace'|'✕'|'⌄ '|'› '|search-clear', '×'/, 'hq-hub.js must use SVG icons instead of bare Unicode controls');
  assert.doesNotMatch(matterSource, /'‹ All matters'/, 'hq-matter.js back button must use SVG icon');
  assert.doesNotMatch(cssSource, /\.kb-ws-evidence-summary::before\s*\{[^}]*content:\s*['"]›['"]/, 'evidence disclosure must use SVG chevron instead of CSS ›');

  // Render HQ Hub / Matter / KB Workspace and verify SVG >= 14px & Inspector close aria-label.
  const doc = fakeHubDoc();
  const detail = hqMatter.renderMatterDetail(doc, { matter: { id: 'm1', title: 'M', state: 'open' }, messages: [] }, { zh: false, onBack() {} });
  const matterBackSvg = walk(detail).find(n => n.tagName === 'SVG');
  assert.ok(matterBackSvg && Number(matterBackSvg.attrs.width) >= 14 && Number(matterBackSvg.attrs.height) >= 14);

  const kbIndex = hqHub.renderKnowledgeIndex(doc, { entries: [], topics: [{ name: 'pitfalls', count: 2 }] }, { zh: false });
  const chipSvg = walk(kbIndex).find(n => n.tagName === 'SVG' && n.attrs['data-topic-icon']);
  assert.ok(chipSvg && Number(chipSvg.attrs.width) >= 14 && Number(chipSvg.attrs.height) >= 14, 'topic chip SVG must be >= 14px');

  const ws = hqHub.createKnowledgeWorkspace(doc, { onToggleInspector() {}, onToggleHistory() {} });
  ws.update({
    zh: false,
    data: { entries: [{ id: 'pitfalls/a', topic: 'pitfalls', title: 'A', body: 'Body', at: 1000 }], topics: [{ name: 'pitfalls', count: 1 }] },
    selectedID: 'pitfalls/a',
    entry: { id: 'pitfalls/a', topic: 'pitfalls', title: 'A', body: 'Body', at: 1000 },
    inspectorOpen: true,
  });
  const insClose = walk(ws.el).find(n => n.attrs['data-testid'] === 'kb-ws-ins-close');
  assert.ok(insClose && insClose.attrs['aria-label'], 'Inspector close button must have aria-label');
  assert.ok(walk(insClose).some(n => n.tagName === 'SVG' && Number(n.attrs.width) >= 14));

  // 2. WCAG-AA contrast check on light & dark :root --red, --green, and --mono definitions.
  const lightBlock = cssSource.match(/:root\s*\{([^}]+)\}/);
  const darkBlock = cssSource.match(/:root\[data-theme="dark"\]\s*\{([^}]+)\}/);
  assert.ok(lightBlock && darkBlock);

  function extractVar(block, name) {
    const m = block.match(new RegExp(name + '\\s*:\\s*([^;]+);'));
    return m ? m[1].trim() : '';
  }
  function hexToLum(hex) {
    const clean = hex.replace('#', '');
    const rgb = [0, 2, 4].map(i => parseInt(clean.slice(i, i + 2), 16) / 255)
      .map(c => (c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4)));
    return 0.2126 * rgb[0] + 0.7152 * rgb[1] + 0.0722 * rgb[2];
  }
  function contrast(a, b) {
    const l1 = hexToLum(a), l2 = hexToLum(b);
    return (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05);
  }

  for (const [label, block, bg] of [['light', lightBlock[1], '#f5f6f8'], ['dark', darkBlock[1], '#222228']]) {
    const red = extractVar(block, '--red');
    const green = extractVar(block, '--green');
    const mono = extractVar(block, '--mono');
    assert.ok(red && green && mono, `${label} :root must define --red, --green, --mono`);
    assert.ok(contrast(red, bg) >= 4.5, `${label} --red (${red}) must meet WCAG-AA 4.5:1 on ${bg}`);
    assert.ok(contrast(green, bg) >= 4.5, `${label} --green (${green}) must meet WCAG-AA 4.5:1 on ${bg}`);
  }

  // 3. .hq-machine-*.is-amber uses amber tokens, not --waiting.
  const amberBanner = cssSource.match(/\.hq-machine-banner\.is-amber\s*\{([^}]+)\}/);
  const amberKpi = cssSource.match(/\.hq-machine-kpi\.is-amber\s*\{([^}]+)\}/);
  assert.ok(amberBanner && amberBanner[1].includes('--amber') && !amberBanner[1].includes('--waiting'));
  assert.ok(amberKpi && amberKpi[1].includes('--amber') && !amberKpi[1].includes('--waiting'));

  // 4. Mobile #kb-btn styling.
  const kbBtnRule = cssSource.match(/#kb-btn\s*\{([^}]+)\}/);
  assert.ok(kbBtnRule && kbBtnRule[1].includes('var(--control-size)'));
  assert.match(cssSource, /#kb-btn:hover\s*\{/);
  assert.match(cssSource, /#kb-btn:focus-visible\s*\{/);
  assert.match(cssSource, /#kb-btn:active\s*\{/);

  // 5. Wrapping KB workspace headers & overflow-safe grids.
  const wsBar = cssSource.match(/\.kb-ws-bar\s*\{([^}]+)\}/);
  const readerBar = cssSource.match(/\.kb-ws-reader-bar\s*\{([^}]+)\}/);
  const readerActs = cssSource.match(/\.kb-ws-reader-acts\s*\{([^}]+)\}/);
  assert.ok(wsBar && wsBar[1].includes('min-height:') && wsBar[1].includes('flex-wrap: wrap'));
  assert.ok(readerBar && readerBar[1].includes('min-height:') && readerBar[1].includes('flex-wrap: wrap'));
  assert.ok(readerActs && readerActs[1].includes('flex-wrap: wrap'));
  assert.match(cssSource, /\.kb-ws-health-grid\s*\{[^}]*minmax\(min\(210px,\s*100%\),\s*1fr\)/);
  assert.match(cssSource, /\.kb-ws-scope-cards\s*\{[^}]*minmax\(min\(175px,\s*100%\),\s*1fr\)/);
  assert.match(cssSource, /\.hq-matters-grid\s*\{[^}]*minmax\(min\(360px,\s*100%\),\s*1fr\)/);
  assert.match(cssSource, /\.hq-kb-list\s*\{[^}]*minmax\(min\(360px,\s*100%\),\s*1fr\)/);

  // 6. Server switcher hover/focus-visible/active + reduced-motion guard.
  assert.match(cssSource, /\.server-switcher:hover\s*\{/);
  assert.match(cssSource, /\.server-switcher:focus-visible\s*\{/);
  assert.match(cssSource, /\.server-switch-item:hover\s*\{/);
  assert.match(cssSource, /\.server-switch-item:focus-visible\s*\{/);
  assert.match(cssSource, /@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{[^}]*\.kb-ws-scope-card/);
});

test('SUH-002 Web UI Craft hardening: mobile bar wrap, single-row composer flex basis, symmetric mobile dialog-head padding, SVG summary disclosures, and prefill preserved-draft notice', () => {
  // 1. Mobile #bar .bar-inner wraps and shrinks cleanly under 600px without overflowing 390px in EN/ZH.
  assert.match(
    cssSource,
    /@media\s*\(max-width:\s*600px\)\s*\{[^}]*#bar\s+\.bar-inner\s*\{[^}]*flex-wrap:\s*wrap;[^}]*row-gap:\s*6px;[^}]*padding:\s*8px\s+12px;[^}]*min-width:\s*0;/,
    'mobile #bar .bar-inner must wrap with symmetric 8px 12px padding and min-width: 0'
  );
  assert.match(cssSource, /#bar\s+\.conn\s*\{\s*flex:\s*0\s+1\s+auto;/, 'mobile #bar .conn must be allowed to shrink');

  // 2. Narrow touch composer keeps +, /, textarea, expand, and Send on one row at 390px.
  const cxInput = cssSource.match(/\.cx-input\s*\{([^}]+)\}/);
  assert.ok(cxInput && /flex:\s*1\s+1\s+0\b/.test(cxInput[1]) && /min-width:\s*110px\b/.test(cxInput[1]), '.cx-input must use flex: 1 1 0; min-width: 110px');

  // 3. Mobile .dialog-head uses symmetric vertical padding (UI-CRAFT §1).
  assert.doesNotMatch(cssSource, /\.dialog-head\s*\{\s*padding-top:\s*22px;\s*\}/, 'mobile .dialog-head must not use asymmetric padding-top: 22px');
  assert.match(cssSource, /@media\s*\(max-width:\s*600px\)\s*\{[\s\S]*?\.dialog-head\s*\{\s*padding:\s*20px\s+20px;\s*\}/);

  // 4. UI-CRAFT §2 SVG disclosure rules on .hq-kb-candidates-summary and .hq-matters-group-summary.
  for (const sel of ['hq-kb-candidates-summary', 'hq-matters-group-summary']) {
    const rule = cssSource.match(new RegExp('\\.' + sel + '\\s*\\{([^}]+)\\}'));
    assert.ok(rule && /list-style:\s*none/.test(rule[1]), `.${sel} must hide native disclosure marker`);
    assert.match(cssSource, new RegExp('\\.' + sel + '::-webkit-details-marker\\s*\\{\\s*display:\\s*none;\\s*\\}'));
    assert.match(cssSource, new RegExp('\\[open\\]\\s*>\\s*\\.' + sel + '\\s+\\.hq-board-chevron\\s*\\{[^}]*transform:\\s*rotate\\(90deg\\)'));
    assert.match(cssSource, new RegExp('@media\\s*\\(prefers-reduced-motion:\\s*reduce\\)\\s*\\{[^}]*\\.' + sel + '\\s+\\.hq-board-chevron\\s*\\{\\s*transition:\\s*none;\\s*\\}'));
  }

  // 5. No invalid legacy 'preferences' capture topic and prefill preserved-draft notice strings are wired.
  assert.doesNotMatch(appSource, /postCapture\(['"]preferences['"]\)/, 'Save to KB must not post invalid preferences topic');
  assert.match(appSource, /Kept your existing draft in the composer\./);
  assert.match(appSource, /已保留输入框中的原有草稿。/);
});

test('MWU-004 512 KB document preview trims split multi-byte UTF-8 tails cleanly and shows bilingual truncation banner', async () => {
  const crypto = require('node:crypto');
  const hUnit = createAppHarness({});
  const trim = hUnit.api.trimIncompleteUtf8Tail;

  // Empty, ASCII, and complete multi-byte sequences stay intact.
  assert.equal(trim(new Uint8Array(0)).length, 0);
  const ascii = new TextEncoder().encode('hello');
  assert.deepEqual(Array.from(trim(ascii)), Array.from(ascii));
  const full2 = new TextEncoder().encode('aé'); // 2-byte UTF-8
  assert.deepEqual(Array.from(trim(full2)), Array.from(full2));
  assert.equal(new TextDecoder().decode(trim(full2.subarray(0, full2.length - 1))), 'a');
  const full3 = new TextEncoder().encode('ab中'); // 3-byte UTF-8
  assert.deepEqual(Array.from(trim(full3)), Array.from(full3));
  assert.equal(new TextDecoder().decode(trim(full3.subarray(0, full3.length - 1))), 'ab');
  assert.equal(new TextDecoder().decode(trim(full3.subarray(0, full3.length - 2))), 'ab');
  const full4 = new TextEncoder().encode('ok🚀'); // 4-byte UTF-8
  assert.deepEqual(Array.from(trim(full4)), Array.from(full4));
  assert.equal(new TextDecoder().decode(trim(full4.subarray(0, full4.length - 1))), 'ok');
  assert.equal(new TextDecoder().decode(trim(full4.subarray(0, full4.length - 2))), 'ok');
  assert.equal(new TextDecoder().decode(trim(full4.subarray(0, full4.length - 3))), 'ok');
  // 4 stray continuation bytes are returned safely without infinite loops.
  const stray = new Uint8Array([0x80, 0x80, 0x80, 0x80]);
  assert.deepEqual(Array.from(trim(stray)), Array.from(stray));

  // Stream a >512 KB UTF-8 file where the 512 KB boundary splits a 3-byte CJK character and a 4-byte emoji.
  const limit = 512 * 1024;
  async function openPayload(bytes, kind, language) {
    const sha256 = crypto.createHash('sha256').update(bytes).digest('hex');
    const docId = 'a'.repeat(32);
    const h = createAppHarness({
      language,
      fetch: async url => {
        if (url.includes('/api/artifacts/resolve')) {
          return {
            ok: true,
            status: 200,
            headers: { get: () => null },
            json: async () => ({
              id: docId,
              sha256,
              name: kind === 'markdown' ? 'big.md' : 'big.txt',
              kind,
              media_type: kind === 'markdown' ? 'text/markdown' : 'text/plain',
              bytes: bytes.length,
              created_at: 1700000000,
              source: '/tmp/big.' + (kind === 'markdown' ? 'md' : 'txt'),
              session_id: 'sess-1',
            }),
          };
        }
        if (url.includes('/api/artifacts/content')) {
          let sent = false;
          return {
            ok: true,
            status: 200,
            headers: { get: () => null },
            body: {
              getReader() {
                return {
                  async read() {
                    if (sent) return { done: true, value: undefined };
                    sent = true;
                    return { done: false, value: bytes };
                  },
                  async cancel() {},
                  releaseLock() {},
                };
              },
            },
          };
        }
        return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ all: true }) };
      },
    });
    h.api.setToken('tok-doc');
    h.api.setShare({ known: true, all: true, input: true });
    h.api.showConversationDocument('/tmp/big.' + (kind === 'markdown' ? 'md' : 'txt'), { session_id: 'sess-1', home_id: '' }, false);
    const dlg = h.body.querySelector('.conversation-document');
    for (let i = 0; i < 100; i++) {
      await new Promise(resolve => setTimeout(resolve, 2));
      if (!/Opening file|正在打开文件/.test(allText(dlg))) break;
    }
    return dlg;
  }

  // Split 3-byte '中' across the 512 KB mark (en-US, text).
  const split3 = Buffer.concat([Buffer.alloc(limit - 1, 0x61), Buffer.from('中tail', 'utf8')]);
  const dlgEn = await openPayload(new Uint8Array(split3), 'text', 'en-US');
  assert.ok(dlgEn);
  const noticeEn = walk(dlgEn).find(n => (n.className || '').includes('document-truncated-note'));
  assert.ok(noticeEn, 'truncated EN preview must render .document-truncated-note');
  assert.equal(noticeEn.attrs.role, 'status');
  assert.equal(noticeEn.textContent, 'Preview truncated to 512 KB.');
  const preEn = walk(dlgEn).find(n => n.className === 'document-text');
  assert.ok(preEn);
  assert.equal(preEn.textContent.length, limit - 1);
  assert.equal(preEn.textContent.includes('\uFFFD'), false, 'truncated UTF-8 preview must not contain U+FFFD');

  // Split 4-byte '🚀' across the 512 KB mark (zh-CN, markdown).
  const split4 = Buffer.concat([Buffer.alloc(limit - 2, 0x62), Buffer.from('🚀end', 'utf8')]);
  const dlgZh = await openPayload(new Uint8Array(split4), 'markdown', 'zh-CN');
  assert.ok(dlgZh);
  const noticeZh = walk(dlgZh).find(n => (n.className || '').includes('document-truncated-note'));
  assert.ok(noticeZh, 'truncated ZH preview must render .document-truncated-note');
  assert.equal(noticeZh.attrs.role, 'status');
  assert.equal(noticeZh.textContent, '预览已截断至 512 KB。');
  assert.equal(allText(dlgZh).includes('\uFFFD'), false, 'truncated markdown preview must not contain U+FFFD');

  // Non-truncated file <= 512 KB omits the truncation notice banner.
  const small = new TextEncoder().encode('hello 世界 🚀');
  const dlgSmall = await openPayload(small, 'text', 'en-US');
  assert.ok(dlgSmall);
  assert.equal(walk(dlgSmall).some(n => (n.className || '').includes('document-truncated-note')), false);
  const preSmall = walk(dlgSmall).find(n => n.className === 'document-text');
  assert.equal(preSmall.textContent, 'hello 世界 🚀');

  // UI-CRAFT §1 symmetric vertical padding on .document-truncated-note.
  assert.match(cssSource, /\.document-truncated-note\s*\{[^}]*padding:\s*8px\s+12px/);
});
