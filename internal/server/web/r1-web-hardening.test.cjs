'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const hqHub = require('./hq-hub.js');
const hqMatter = require('./hq-matter.js');
const hqInsights = require('./hq-insights.js');
const diffModel = require('./diff-model.js');
const codeReading = require('./code-reading.js');
const traceModel = require('./trace-model.js');
const traceViewSrc = fs.readFileSync(path.join(__dirname, 'trace-view.js'), 'utf8');
const appSource = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
const cssSource = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');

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

function findByTestId(root, tid) {
  return walk(root).find(n => n && n.attrs && n.attrs['data-testid'] === tid) || null;
}

function fakeHubDoc() {
  function makeNode(tag) {
    return {
      tagName: String(tag || 'div').toUpperCase(),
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
      appendChild(child) { child.parentElement = this; child.parentNode = this; this.children.push(child); return child; },
      remove() {
        if (this.parentElement && Array.isArray(this.parentElement.children)) {
          this.parentElement.children = this.parentElement.children.filter(c => c !== this);
        }
        this.parentElement = null;
        this.parentNode = null;
      },
      set innerHTML(v) { this._html = String(v); if (v === '') { this.children = []; this.textContent = ''; } },
      get innerHTML() { return this._html || ''; },
    };
  }
  return { createElement: makeNode, createElementNS: (_, tag) => makeNode(tag) };
}

function createAppHarness(opts = {}) {
  const nodes = new Map();
  const winListeners = new Map();
  const docListeners = new Map();
  const intervals = [];
  let nextTimerId = 100;
  let activeElement = null;
  let docHidden = !!opts.hidden;

  function matchesSelector(el, sel) {
    if (!el || !sel) return false;
    if (sel.startsWith('#')) return el.id === sel.slice(1);
    const tid = /^\[data-testid="([^"]+)"\]$/.exec(sel);
    if (tid) return el.attrs && el.attrs['data-testid'] === tid[1];
    const dataM = /^\[data-m="([^"]+)"\]$/.exec(sel);
    if (dataM) return el.attrs && el.attrs['data-m'] === dataM[1];
    const dataAction = /^\[data-action="([^"]+)"\]$/.exec(sel);
    if (dataAction) return el.dataset && el.dataset.action === dataAction[1];
    if (sel.includes(' ')) {
      const parts = sel.split(/\s+/);
      const last = parts[parts.length - 1];
      return matchesSelector(el, last);
    }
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
      get ownerDocument() { return doc; },
      id: '',
      dataset: {},
      attrs: {},
      hidden: false,
      disabled: false,
      readOnly: false,
      open: false,
      value: '',
      textContent: '',
      style: { setProperty(k, v) { this[k] = v; } },
      children: [],
      isConnected: true,
      clientWidth: 960,
      clientHeight: 600,
      scrollHeight: 120,
      scrollTop: 0,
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
      get firstChild() { return this.children[0] || null; },
      appendChild(child) {
        if (child.parentElement && Array.isArray(child.parentElement.children)) {
          child.parentElement.children = child.parentElement.children.filter(c => c !== child);
        }
        child.parentElement = this;
        child.parentNode = this;
        this.children.push(child);
        return child;
      },
      insertBefore(child, ref) {
        if (child.parentElement && Array.isArray(child.parentElement.children)) {
          child.parentElement.children = child.parentElement.children.filter(c => c !== child);
        }
        child.parentElement = this;
        child.parentNode = this;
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
      prepend(...items) {
        for (let i = items.length - 1; i >= 0; i--) {
          const child = items[i];
          child.parentElement = this;
          child.parentNode = this;
          this.children.unshift(child);
        }
      },
      remove() {
        this.removed = true;
        if (this.parentElement && Array.isArray(this.parentElement.children)) {
          this.parentElement.children = this.parentElement.children.filter(c => c !== this);
        }
        this.parentElement = null;
        this.parentNode = null;
      },
      setAttribute(k, v) { this.attrs[k] = String(v); },
      getAttribute(k) { return this.attrs[k]; },
      hasAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k); },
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
      blur() { if (activeElement === this) activeElement = null; this.focused = false; },
      click() { this.clicked = true; if (typeof this.onclick === 'function') this.onclick({ stopPropagation() {}, preventDefault() {} }); },
      showModal() { this.open = true; },
      show() { this.open = true; },
      close() {
        this.open = false;
        this.dispatch('close', {});
      },
      getBoundingClientRect() { return { left: 0, top: 0, width: 1200, height: 800, bottom: 56, height: 56 }; },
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
  const fetchImpl = opts.fetch || (async () => ({ ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) }));

  const doc = {
    documentElement: { dataset: {}, style: { setProperty() {} }, classList: { toggle() {} } },
    body,
    readyState: 'loading',
    get hidden() { return docHidden; },
    set hidden(v) { docHidden = !!v; },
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
    matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
    GtmuxHQHub: hqHub,
    GtmuxHQMatter: hqMatter,
    GtmuxHQInsights: hqInsights,
    GtmuxDiffModel: diffModel,
    GtmuxCodeReading: codeReading,
    GtmuxCodeFormat: { codeParts: s => [{ id: 'original', source: s, hint: '', path: '' }], commandOutline: () => [], formatCode: s => s },
    GtmuxTrace: traceModel,
    GtmuxTraceView: opts.traceView || {
      create() {
        const el = makeEl('div');
        return { el, update() {}, dispose() {} };
      },
    },
    GtmuxDocuments: require('./documents.js'),
    GtmuxActivity: require('./activity.js'),
    GtmuxPromptIdentity: require('./prompt-identity.js'),
  };

  const context = {
    document: doc,
    window: win,
    navigator: { language: opts.language || 'en-US' },
    location: { href: 'http://localhost:8765/', pathname: '/', search: '', hash: '', host: 'localhost:8765' },
    history: { replaceState() {} },
    localStorage: {
      getItem: k => (saved.has(k) ? saved.get(k) : null),
      setItem: (k, v) => saved.set(k, String(v)),
      removeItem: k => saved.delete(k),
      key: i => Array.from(saved.keys())[i],
      get length() { return saved.size; },
    },
    fetch: (url, init) => fetchImpl(String(url), init || {}),
    AbortController,
    URLSearchParams,
    Event: class Event { constructor(type) { this.type = type; } },
    setTimeout: (fn) => { const id = ++nextTimerId; if (opts.runImmediateTimeouts) fn(); return id; },
    clearTimeout: () => {},
    setInterval: (fn, ms) => { const id = ++nextTimerId; intervals.push({ id, fn, ms, cleared: false }); return id; },
    clearInterval: (id) => { const item = intervals.find(it => it.id === id); if (item) item.cleared = true; },
    requestAnimationFrame: fn => fn(),
    console,
  };
  win.document = doc;
  win.location = context.location;
  win.localStorage = context.localStorage;
  context.globalThis = context;

  const hook = `
    window.__test = {
      setToken(t) { token = t; },
      setOwner() { SHARE = { known: true, all: true, input: true, panes: {}, inputPanes: {} }; },
      setShare(s) { SHARE = Object.assign({ known: true, all: true, input: false, panes: {}, inputPanes: {} }, s); },
      setAgents(a) { lastAgents = a; WB.agents = a; },
      setRemotes(r) { REMOTES = r; },
      setActiveRemote(id) { ACTIVE_REMOTE_ID = id; },
      setPanesRows(rows) { panesRows = rows; panesFailed = false; },
      setWBOn(on) { WB.on = !!on; },
      wbTiles() { return WB.tiles; },
      addTile(a) { return addTile(a); },
      renderTileInteraction(t, o) { return renderTileInteraction(t, o); },
      syncTileInteraction(t) { return syncTileInteraction(t); },
      renderTileChat(t, turns) { return renderTileChat(t, turns); },
      setCommandReceipts(id, list) { commandReceipts[id] = list; },
      makeComposer(getId, onDone) { return makeComposer(getId, onDone || function () {}, false); },
      setupKeyboard() { return setupKeyboard(); },
      setSettingsOpen(open) { return setSettingsOpen(open); },
      openHQMatters(mid, tab) { return openHQMatters(mid, tab); },
      activeHQHub() { return activeHQHub; },
      openKnowledgeWorkspace(id) { return openKnowledgeWorkspace(id); },
      kbWSState() { return kbWSState; },
      runKBWorkspaceAction(act) { return runKBWorkspaceAction(act); },
      fetchKBWorkspaceList(p) { return fetchKBWorkspaceList(p); },
      fetchKBWorkspaceEntry(id, rev) { return fetchKBWorkspaceEntry(id, rev); },
      showSessionTools(a, tile, kind) { return showSessionTools(a, tile, kind); },
      openConversation(a) { return openConversation(a); },
      pollConversation() { return pollConversation(); },
      setCurChat(agent, turns, sig) { curAgent = agent; curPane = agent.pane_id || null; paneMode = 'chat'; lastTurns = turns; chatSig = sig || 'sig-1'; },
      renderDiff(host, diff, st) { return renderDiff(host, diff, st); },
      renderStepGroup(steps) { return toolStepsEl(steps, 'k0', {}, null, false); },
      applyLanguagePref(lang) { return applyLanguagePref(lang); },
      openRenameRemoteDialog(r) { return openRenameRemoteDialog(r); },
      openConnectRemoteDialog() { return openConnectRemoteDialog(); },
      renderSettingsRemotes() { return renderSettingsRemotes(); },
      renderPanes() { return renderPanes(); },
      getZH() { return ZH; },
    };
  `;
  const needle = "if (document.readyState === 'loading')";
  assert.ok(appSource.includes(needle), 'app.js boot hook marker missing');
  vm.runInNewContext(appSource.replace(needle, hook + '\n' + needle), context, { filename: 'app.js' });

  return {
    api: win.__test,
    doc,
    win,
    body,
    node,
    intervals,
    fireDocKey(ev) {
      let prevented = false;
      let stopped = false;
      const e = Object.assign({
        preventDefault() { prevented = true; },
        stopPropagation() { stopped = true; },
      }, ev);
      (docListeners.get('keydown') || []).forEach(fn => fn(e));
      return { prevented, stopped };
    },
  };
}

test('R1WM-001 expanded compose editor suppresses slash popover and #settings blocks global shortcuts', async () => {
  const h = createAppHarness({
    fetch: async url => {
      if (url.includes('/api/commands')) {
        return {
          ok: true,
          status: 200,
          headers: { get: () => null },
          json: async () => ({
            commands: [{ slash: '/clear', action: 'clear', title: 'Clear', source: 'builtin' }],
            skills: [],
          }),
        };
      }
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) };
    },
  });
  h.api.setToken('tok-1');
  h.api.setOwner();
  h.api.setAgents([{ pane_id: '%1', agent: 'claude', status: 'idle' }]);

  const comp = h.api.makeComposer(() => '%1');
  comp.sync();
  const ta = comp.input;
  ta.value = '/cl';
  ta.dispatch('input', {});
  await flush();
  assert.ok(findByTestId(comp.el, 'composer-slash-popover'), 'inline slash popover should open before expanding editor');

  // Open expanded compose editor: hidden inline slash popover must be cleared and suppressed.
  const expandBtn = walk(comp.el).find(n => n.className && n.className.includes('cx-expand'));
  assert.ok(expandBtn, 'expected composer expand button');
  expandBtn.click();
  assert.equal(findByTestId(comp.el, 'composer-slash-popover'), null, 'expanding compose editor must hide slash popover');

  // Typing /clear inside expanded compose editor must NOT reopen the hidden popover.
  ta.value = '/clear';
  ta.dispatch('input', {});
  await flush();
  assert.equal(findByTestId(comp.el, 'composer-slash-popover'), null, 'slash popover must stay suppressed while compose editor is open');

  // Pressing Enter in expanded compose editor must not be prevented by slash popover; Escape must not be trapped.
  let enterPrevented = false;
  ta.dispatch('keydown', { key: 'Enter', isComposing: false, keyCode: 13, preventDefault() { enterPrevented = true; }, stopPropagation() {} });
  assert.equal(enterPrevented, false, 'Enter must insert newline normally inside expanded compose editor');
  let escPrevented = false;
  ta.dispatch('keydown', { key: 'Escape', isComposing: false, keyCode: 27, preventDefault() { escPrevented = true; }, stopPropagation() {} });
  assert.equal(escPrevented, false, 'Escape must not be intercepted by hidden slash popover');

  // Global keyboard shortcuts must be ignored while #settings is open.
  h.api.setupKeyboard();
  ['gate', 'radar', 'panes', 'pane', 'chat', 'kb-workspace', 'cmdk'].forEach(id => { h.node(id).hidden = true; });
  h.node('workbench').hidden = false;
  let snapClicks = 0;
  h.node('wb-snap').onclick = () => { snapClicks++; };
  h.api.setSettingsOpen(true);

  for (const ev of [
    { key: 'g', target: {} },
    { key: 'f', target: {} },
    { key: '/', target: {} },
    { key: '1', target: {} },
    { key: 'k', metaKey: true, target: {} },
  ]) {
    const res = h.fireDocKey(ev);
    assert.equal(res.prevented, false, `shortcut ${ev.key} must not fire while #settings is open`);
  }
  assert.equal(snapClicks, 0, 'wb-snap must not be clicked while #settings is open');
  assert.equal(h.node('cmdk').hidden, true, 'Cmd+K must not open palette while #settings is open');

  // Closing #settings restores shortcuts.
  h.api.setSettingsOpen(false);
  h.fireDocKey({ key: 'g', target: {} });
  assert.equal(snapClicks, 1, 'g shortcut should work once #settings closes');
});

test('R1WM-002 Workbench tile approval card debounces double-clicks, honors blocked(), and tile chat respects commandReceipts', async () => {
  let resolveOptions = null;
  const h = createAppHarness({
    fetch: (url) => {
      if (url.includes('/api/options')) {
        return new Promise(res => {
          resolveOptions = () => res({
            ok: true,
            status: 200,
            headers: { get: () => null },
            json: async () => ({ options: [{ n: 1, label: 'Allow once' }, { n: 2, label: 'Deny' }] }),
          });
        });
      }
      return Promise.resolve({ ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) });
    },
  });
  h.api.setToken('tok-1');
  h.api.setOwner();
  h.api.setWBOn(true);

  const digits = [];
  let isBlocked = true;
  const tile = {
    id: '%5',
    removed: false,
    agent: { pane_id: '%5', agent: 'claude', status: 'waiting' },
    interactionEl: h.doc.createElement('div'),
    body: h.doc.createElement('div'),
    composer: {
      keys: {
        blocked: () => isBlocked,
        digit: (n) => digits.push(n),
      },
    },
    waitingOpts: [{ n: 1, label: 'Allow once' }, { n: 2, label: 'Deny' }],
  };

  h.api.renderTileInteraction(tile, tile.waitingOpts);
  let btns = tile.interactionEl.querySelectorAll('.appr-btn');
  assert.equal(btns.length, 2, 'expected two live approval buttons');

  // While composer.keys.blocked() is true, clicks must be suppressed.
  btns[0].click();
  assert.deepEqual(digits, [], 'blocked() must prevent sending approval digit');

  // Once unblocked, rapid double-click sends only once, disables all buttons, and clears waitingOpts.
  isBlocked = false;
  btns[0].click();
  btns[1].click();
  assert.deepEqual(digits, [1], 'rapid double-click must send only one digit');
  assert.equal(btns[0].disabled, true);
  assert.equal(btns[1].disabled, true);
  assert.equal(tile.waitingOpts.length, 0, 'waitingOpts must clear after click');
  assert.equal(tile.interactionEl.querySelectorAll('.appr-btn').length, 0, 'approval buttons must clear on re-render');

  // Late /api/options response inside 1500ms debounce window must not repopulate buttons.
  h.api.syncTileInteraction(tile);
  assert.ok(resolveOptions, 'expected /api/options request');
  resolveOptions();
  await flush();
  assert.equal(tile.waitingOpts.length, 0, 'late /api/options inside 1500ms must not restore waitingOpts');

  // Tile chat with empty turns but active commandReceipts must NOT render 'No conversation yet.'
  h.api.setCommandReceipts('%5', [{ id: 'cmd-1', text: '/status', status: 'sent', at: Date.now() }]);
  h.api.renderTileChat(tile, []);
  assert.equal(tile.body.querySelector('.chat-empty'), null, 'tile chat must not render empty state when commandReceipts exist');
});

test('R1WM-003 Session Insights generateInsightsReview discards stale filter and credential races', async () => {
  let resolveReview = null;
  const h = createAppHarness({
    fetch: (url, init) => {
      if (url.includes('/api/insights/review') && init.method === 'POST') {
        return new Promise(res => {
          resolveReview = (payload) => res({
            ok: true,
            status: 200,
            headers: { get: () => null },
            json: async () => payload,
          });
        });
      }
      if (url.includes('/api/insights?')) {
        const days = url.includes('days=7') ? 7 : 30;
        return Promise.resolve({
          ok: true,
          status: 200,
          headers: { get: () => null },
          json: async () => ({
            days,
            available_agents: ['claude'],
            available_projects: ['gtmux'],
            summary: { sessions: 4, prompts: 12, turns: 20, total_tokens: 1000, cache_hit_rate: 0.5, correction_rate: 0.1, high_friction_count: 0 },
            heatmap: { grid: Array.from({ length: 7 }, () => Array(24).fill(0)), max_cell: 0 },
            agents: [],
            projects: [],
            prompt_buckets: [],
            skills: [],
            dormant_skills: [],
            tools: [],
            friction_sessions: [],
            latest_review: null,
          }),
        });
      }
      return Promise.resolve({ ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) });
    },
  });
  h.api.setToken('tok-a');
  h.api.setOwner();

  const hub = h.api.openHQMatters(null, 'insights');
  await flush();

  // Trigger coaching review under days=30.
  const genBtn = findByTestId(hub.sheet.body, 'hq-ins-generate-review');
  assert.ok(genBtn, 'expected generate review button');
  genBtn.click();
  await flush();
  assert.ok(resolveReview, 'expected in-flight /api/insights/review request');

  // Switch timeframe to days=7 before the 30d review settles.
  const day7Btn = findByTestId(hub.sheet.body, 'hq-ins-days-7');
  assert.ok(day7Btn, 'expected 7d filter button');
  day7Btn.click();
  await flush();

  // Resolve the stale 30d review and verify it is discarded without mutating 7d view.
  const staleResolver = resolveReview;
  resolveReview = null;
  staleResolver({ id: 'rev-stale-30d', days: 30, headline: 'Stale 30d headline', strengths: [], improvements: [], recommendations: [] });
  await flush();
  assert.doesNotMatch(allText(hub.sheet.body), /Stale 30d headline/, 'stale 30d review must not overwrite 7d view');
  assert.ok(findByTestId(hub.sheet.body, 'hq-ins-generate-review'), '7d view must stay ready to generate a fresh review');

  // Start another review and rotate token while in flight: stale review must be discarded.
  findByTestId(hub.sheet.body, 'hq-ins-generate-review').click();
  await flush();
  assert.ok(resolveReview, 'expected second review request');
  h.api.setToken('tok-b');
  resolveReview({ id: 'rev-stale-tok', days: 7, headline: 'Stale token headline', strengths: [], improvements: [], recommendations: [] });
  await flush();
  assert.doesNotMatch(allText(hub.sheet.body), /Stale token headline/, 'review from old credential must be discarded');
});

test('R1WM-004 KB Workspace preserves editor and capture DOM nodes in place and gates encrypted vault carry', () => {
  const doc = fakeHubDoc();
  const ws = hqHub.createKnowledgeWorkspace(doc, {
    onEditChange() {},
    onCaptureChange() {},
    onRevise() {},
    onStartAction() {},
    onRunAction() {},
  });

  const entry = {
    id: 'pitfalls/ime',
    topic: 'pitfalls',
    title: 'Original title',
    body: 'Original markdown body',
    revision: 'rev-1',
    at: 1760000000,
  };
  const baseState = {
    zh: false,
    data: { entries: [entry], topics: [{ name: 'pitfalls', count: 1 }] },
    selectedID: entry.id,
    entry,
    captureOpen: true,
    captureTopic: 'pitfalls',
    captureLesson: 'Draft note',
    captureSubmitting: false,
    captureError: '',
    inspectorOpen: false,
    editing: {
      id: entry.id,
      baseRevision: 'rev-1',
      half: 'primary',
      title: 'Original title',
      body: 'Original markdown body',
      why: '',
      preview: false,
      submitting: false,
      error: '',
      conflict: false,
    },
  };
  ws.update(baseState);

  const initialForm = findByTestId(ws.el, 'kb-ws-editor-form');
  const initialTitle = findByTestId(ws.el, 'kb-ws-edit-title');
  const initialBody = findByTestId(ws.el, 'kb-ws-edit-body');
  const initialCapInput = findByTestId(ws.el, 'kb-ws-capture-lesson');
  assert.ok(initialForm && initialTitle && initialBody && initialCapInput);

  // Simulate background health update + inspector toggle + submitting + conflict error.
  initialBody.value = 'User typing mid-IME 正在输入';
  initialCapInput.value = 'Capture draft mid-IME';
  ws.update(Object.assign({}, baseState, {
    health: { budgets: { local_md_bytes: 512, machine_md_bytes: 256, limit_bytes: 24576 }, carriers: [] },
    inspectorOpen: true,
    captureSubmitting: true,
    captureError: 'Temporary error',
    editing: Object.assign({}, baseState.editing, {
      submitting: false,
      error: 'Conflict detected',
      conflict: true,
    }),
  }));

  assert.strictEqual(findByTestId(ws.el, 'kb-ws-editor-form'), initialForm, 'editor form DOM node must be preserved');
  assert.strictEqual(findByTestId(ws.el, 'kb-ws-edit-title'), initialTitle, 'editor title input must keep DOM identity');
  assert.strictEqual(findByTestId(ws.el, 'kb-ws-edit-body'), initialBody, 'editor textarea must keep DOM identity');
  assert.equal(findByTestId(ws.el, 'kb-ws-edit-body').value, 'User typing mid-IME 正在输入');
  assert.ok(findByTestId(ws.el, 'kb-ws-edit-error'), 'conflict error must update in place');
  assert.strictEqual(findByTestId(ws.el, 'kb-ws-capture-lesson'), initialCapInput, 'capture input must keep DOM identity');
  assert.equal(findByTestId(ws.el, 'kb-ws-capture-lesson').value, 'Capture draft mid-IME');

  // Encrypted/sensitive pending entry must NOT offer Write instructions (carry); offers Record result (land).
  const vaultEntry = {
    id: 'accounts/vault-rule',
    topic: 'accounts',
    title: 'Vault rule',
    body: 'Secret body',
    revision: 'rev-v1',
    at: 1760000000,
    sensitive: true,
    encrypted: true,
    audience: 'hq',
    promoted_at: 1760000100,
  };
  ws.update({
    zh: false,
    data: { entries: [vaultEntry], topics: [{ name: 'accounts', count: 1 }] },
    selectedID: vaultEntry.id,
    entry: vaultEntry,
    editing: null,
  });
  assert.equal(findByTestId(ws.el, 'kb-ws-act-carry'), null, 'encrypted vault entry must not render Write instructions (carry) button');
  assert.ok(findByTestId(ws.el, 'kb-ws-act-land'), 'encrypted vault entry must offer Record result (land) instead');

  // Non-sensitive pending entry with audience='hq' still offers Write instructions (carry).
  const normalEntry = Object.assign({}, vaultEntry, { id: 'pitfalls/normal-rule', sensitive: false, encrypted: false });
  ws.update({
    zh: false,
    data: { entries: [normalEntry], topics: [{ name: 'pitfalls', count: 1 }] },
    selectedID: normalEntry.id,
    entry: normalEntry,
    editing: null,
  });
  assert.ok(findByTestId(ws.el, 'kb-ws-act-carry'), 'non-sensitive pending hq rule must still offer carry');
});

test('R1WM-005 Session Tools preserves dedup & skips hidden polls, pollConversation skips hidden polls, and KB errors stay visible', async () => {
  let traceUpdates = 0;
  const fetches = [];
  let failAct = false;
  let listStatus = 200;
  let entryStatus = 200;

  const h = createAppHarness({
    traceView: {
      create() {
        const el = { tagName: 'DIV', children: [], parentNode: null };
        return {
          el,
          update() { traceUpdates++; },
          dispose() {},
        };
      },
    },
    fetch: async (url) => {
      fetches.push(url);
      if (url.includes('/api/hq/knowledge/act')) {
        if (failAct) throw new Error('network down');
        return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ ok: true }) };
      }
      if (url.includes('/api/hq/knowledge/entry')) {
        return { ok: entryStatus === 200, status: entryStatus, headers: { get: () => null }, json: async () => ({ id: 'a/b', title: 'T', body: 'B' }) };
      }
      if (url.includes('/api/hq/knowledge')) {
        return { ok: listStatus === 200, status: listStatus, headers: { get: () => null }, json: async () => ({ entries: [], topics: [] }) };
      }
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ([]) };
    },
  });
  h.api.setToken('tok-1');
  h.api.setOwner();

  // Session Tools dedup: unchanged turns on repeated 2.5s polls must NOT re-render trace view.
  const agent = { pane_id: '%7', agent: 'claude', status: 'idle' };
  h.api.setCurChat(agent, [{ id: 't1', role: 'user', text: 'hi' }], 'sig-1');
  h.api.showSessionTools(agent, null, 'trace');
  assert.equal(traceUpdates, 1, 'initial trace render should run once');
  const toolInterval = h.intervals[h.intervals.length - 1];
  toolInterval.fn();
  assert.equal(traceUpdates, 1, 'unchanged poll must hit signature dedup without re-rendering trace view');

  // Hidden tab skips both Session Tools poll and pollConversation.
  h.doc.hidden = true;
  h.api.setCurChat(agent, [{ id: 't1', role: 'user', text: 'changed' }], 'sig-2');
  toolInterval.fn();
  assert.equal(traceUpdates, 1, 'hidden tab must skip Session Tools poll');

  const nativeAgent = { session_id: 'sess-1', home_id: 'h1', agent: 'claude', source: 'native', readable: true };
  h.node('chat').hidden = false;
  h.api.setCurChat(nativeAgent, [], 'sig-n');
  const beforeHiddenConv = fetches.length;
  h.api.pollConversation();
  await flush();
  assert.equal(fetches.length, beforeHiddenConv, 'hidden tab must skip pollConversation fetches');

  // KB Workspace one-click action network error populates actionNotice.
  h.doc.hidden = false;
  h.api.openKnowledgeWorkspace();
  await flush();
  failAct = true;
  h.api.kbWSState().pendingAction = null;
  h.api.runKBWorkspaceAction({ op: 'sync' });
  await flush();
  assert.match(h.api.kbWSState().actionNotice, /Network error/, 'one-click KB action network error must populate actionNotice');

  // HTTP 403 and 404 list/entry errors map to distinct status kinds and user-facing messages.
  listStatus = 403;
  h.api.fetchKBWorkspaceList(true);
  await flush();
  assert.equal(h.api.kbWSState().listError, 'forbidden');
  assert.match(allText(h.node('kb-workspace')), /403/);

  entryStatus = 404;
  h.api.fetchKBWorkspaceEntry('missing/entry', false);
  await flush();
  assert.equal(h.api.kbWSState().entryError, 'not_found');
  assert.match(allText(h.node('kb-workspace')), /404/);
});

test('R1WM-006 offline/read-only HQ keeps workspace open with notice, applyLanguagePref refreshes views, and remote dialogs use forms + DELETE errors', async () => {
  const remoteCalls = [];
  let failDelete = true;
  const h = createAppHarness({
    fetch: async (url, init) => {
      if (url.includes('/api/remotes')) {
        remoteCalls.push({ method: init.method || 'GET', url, body: init.body ? JSON.parse(init.body) : null });
        if (init.method === 'DELETE' && failDelete) {
          return { ok: false, status: 500, headers: { get: () => null }, json: async () => ({ error: 'cannot delete remote' }) };
        }
        return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ remote: { id: 'r2', name: 'NewSrv' }, local: { name: 'Mac' }, remotes: [] }) };
      }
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
              panes: [],
              decisions: [{ id: 'd1', question: 'Ship now?', recommended: 'Yes' }],
              handoffs: [],
              reaped: [],
              untracked_panes: [],
              standing: [],
            },
          }),
        };
      }
      if (url.includes('/api/hq/knowledge/entry')) {
        return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ id: 'pitfalls/a', topic: 'pitfalls', title: 'Entry A', body: 'Body A', at: 1760000000 }) };
      }
      if (url.includes('/api/hq/knowledge')) {
        return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ entries: [{ id: 'pitfalls/a', topic: 'pitfalls', title: 'Entry A', at: 1760000000 }], topics: [{ name: 'pitfalls', count: 1 }] }) };
      }
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) };
    },
  });
  h.api.setToken('tok-1');
  h.api.setOwner();
  // HQ is offline (no supervisor in lastAgents).
  h.api.setAgents([{ pane_id: '%2', agent: 'claude', status: 'idle' }]);

  const hub = h.api.openHQMatters(null, 'board');
  await flush();
  const replyBtn = walk(hub.sheet.body).find(n => n.className && n.className.includes('hq-board-dec-btn'));
  assert.ok(replyBtn, 'expected Board decision reply button');
  replyBtn.click();
  assert.equal(hub.sheet.el.open, true, 'HQ Hub must stay open when HQ is offline');
  const hubNotice = findByTestId(hub.sheet.el, 'hq-hub-notice');
  assert.ok(hubNotice && !hubNotice.hidden, 'HQ Hub must show inline notice when HQ is offline');
  assert.match(hubNotice.textContent, /offline/i);

  // KB Workspace Ask HQ to refine stays open and shows notice when HQ is read-only.
  h.api.setAgents([{ pane_id: '%9', agent: 'claude', role: 'supervisor', status: 'idle' }]);
  h.api.setShare({ all: true, input: false, inputPanes: {} });
  h.api.openKnowledgeWorkspace('pitfalls/a');
  await flush();
  const askRefine = findByTestId(h.node('kb-workspace'), 'kb-ws-ask-revise');
  assert.ok(askRefine, 'expected Ask HQ to refine button');
  askRefine.click();
  assert.equal(h.node('kb-workspace').hidden, false, 'KB Workspace must stay open when HQ is read-only');
  assert.match(h.api.kbWSState().actionNotice, /read-only/i);

  // applyLanguagePref('zh') refreshes visible #panes, #kb-workspace, and open HQ Hub chrome immediately.
  h.node('panes').hidden = false;
  h.api.setPanesRows([{ pane_id: '%2', session: 'work', tier: 'agent', agent: 'claude', command: 'claude' }]);
  h.api.renderPanes();
  h.api.applyLanguagePref('zh');
  assert.equal(h.api.getZH(), true);
  assert.match(allText(h.node('kb-workspace')), /知识库/, 'KB workspace must re-render in Chinese');
  assert.match(allText(hub.sheet.el), /HQ 中心|态势板/, 'open HQ Hub chrome must re-render in Chinese');
  const allFilterBtn = findByTestId(h.node('panes-filters'), 'panes-filter-all');
  assert.ok(allFilterBtn && /全部/.test(allFilterBtn.innerHTML), '#panes filters must re-render in Chinese');

  // Remote rename & connect dialogs wrap inputs in <form> with working onsubmit.
  h.api.setOwner();
  h.api.openRenameRemoteDialog({ id: 'r1', name: 'OldName' });
  const renameDlg = h.body.children[h.body.children.length - 1];
  const renameForm = walk(renameDlg).find(n => n.tagName === 'FORM');
  assert.ok(renameForm && typeof renameForm.onsubmit === 'function', 'rename dialog must wrap inputs in <form>');
  findByTestId(renameDlg, 'remote-rename-input').value = 'NewName';
  renameForm.onsubmit({ preventDefault() {} });
  await flush();
  assert.ok(remoteCalls.some(c => c.method === 'PATCH' && c.body.name === 'NewName'), 'rename form submit must PATCH /api/remotes');

  h.api.openConnectRemoteDialog();
  const connectDlg = h.body.children[h.body.children.length - 1];
  const connectForm = walk(connectDlg).find(n => n.tagName === 'FORM');
  assert.ok(connectForm && typeof connectForm.onsubmit === 'function', 'connect dialog must wrap inputs in <form>');
  findByTestId(connectDlg, 'remote-connect-target').value = 'https://host.example/#c=abc';
  connectForm.onsubmit({ preventDefault() {} });
  await flush();
  assert.ok(remoteCalls.some(c => c.method === 'POST' && c.body.target === 'https://host.example/#c=abc'), 'connect form submit must POST /api/remotes');

  // Failed DELETE /api/remotes shows visible error feedback and re-enables Remove button.
  h.api.setRemotes([{ id: 'r1', name: 'Server1' }]);
  h.api.renderSettingsRemotes();
  const rmBtn = findByTestId(h.node('settings-remotes-list'), 'settings-remote-remove-r1');
  assert.ok(rmBtn, 'expected Remove button');
  rmBtn.click();
  await flush();
  assert.equal(rmBtn.disabled, false, 'Remove button must re-enable after failed DELETE');
  const rmErr = findByTestId(h.node('settings-remotes-list'), 'settings-remotes-error');
  assert.ok(rmErr && !rmErr.hidden, 'failed DELETE /api/remotes must display visible error');
  assert.match(rmErr.textContent, /cannot delete remote/);
});

test('R1WM-007 UI Craft §1 and §2 SVG disclosure chevrons, no raw Unicode › pseudo-elements, and 44px mobile tab targets', () => {
  // 1. hq-matter.js renders SVG chevrons inside .hq-human-impact > summary and .hq-historical-decision-summary.
  const doc = fakeHubDoc();
  const detailEl = hqMatter.renderMatterDetail(doc, {
    matter: {
      id: 'm1',
      title: 'Release check',
      state: 'needs-input',
      user_input: { id: 'q1', prompt: 'Proceed?', impact: 'Affects production deploy', choices: ['Yes'] },
    },
    messages: [
      { id: 'dec-1', kind: 'decision', speaker: 'hq', body: 'Old decision', at: 1760000000 },
    ],
  }, { zh: false, canPrefill: true, onBack() {}, onPrefill() {} });
  const impactSummary = walk(detailEl).find(n => n.className === 'hq-human-impact-summary');
  const histSummary = walk(detailEl).find(n => n.className === 'hq-historical-decision-summary');
  assert.ok(impactSummary && walk(impactSummary).some(n => n.tagName === 'SVG'), '.hq-human-impact > summary must contain an SVG chevron');
  assert.ok(histSummary && walk(histSummary).some(n => n.tagName === 'SVG'), '.hq-historical-decision-summary must contain an SVG chevron');

  // 2. trace-view.js renders SVG chevron inside .trace-limits > summary.
  assert.match(traceViewSrc, /var footer = el\('details', 'trace-limits'\), summary = el\('summary', 'trace-limits-summary'\);\s*summary\.appendChild\(disclosureIcon\(false\)\);/);

  // 3. app.js renders SVG chevrons inside .step-toggle, .diff-file-heading, .diff-hunk-heading, and .diff-directory-heading.
  const h = createAppHarness();
  const diffHost = h.doc.createElement('div');
  const sampleDiff = [
    'diff --git a/src/foo.js b/src/foo.js',
    '--- a/src/foo.js',
    '+++ b/src/foo.js',
    '@@ -1,2 +1,2 @@',
    '-const a = 1;',
    '+const a = 2;',
  ].join('\n');
  h.api.renderDiff(diffHost, sampleDiff, { openPaths: new Set(), wrap: true });
  for (const cls of ['diff-directory-heading', 'diff-file-heading', 'diff-hunk-heading']) {
    const sum = diffHost.querySelector('.' + cls);
    assert.ok(sum, `expected .${cls} in rendered diff`);
    const chev = sum.querySelector('.diff-chevron');
    assert.ok(chev && /<svg\b/.test(chev.innerHTML), `.${cls} must render an SVG .diff-chevron`);
  }

  // 4. style.css removes raw Unicode '›' pseudo-elements, hides native markers, rotates SVG chevrons, and guards reduced motion.
  assert.doesNotMatch(cssSource, /\.step-toggle::after\s*\{[^}]*content:\s*'›'/, 'step-toggle must not use raw Unicode › pseudo-element');
  assert.doesNotMatch(cssSource, /\.diff-file-heading::before\s*\{[^}]*content:\s*'›'/, 'diff-file-heading must not use raw Unicode › pseudo-element');
  assert.doesNotMatch(cssSource, /\.diff-directory-heading:before\s*\{[^}]*content:\s*'›'/, 'diff-directory-heading must not use raw Unicode › pseudo-element');
  for (const sel of [
    '.hq-human-impact > summary::-webkit-details-marker',
    '.hq-historical-decision-summary::-webkit-details-marker',
    '.diff-hunk-heading::-webkit-details-marker',
    '.diff-file-heading::-webkit-details-marker',
    '.diff-directory-heading::-webkit-details-marker',
    '.trace-limits > summary::-webkit-details-marker',
    '.step-toggle::-webkit-details-marker',
  ]) {
    assert.ok(cssSource.includes(sel), `style.css must hide webkit details marker for ${sel}`);
  }
  assert.match(cssSource, /@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{[^}]*\.step-chevron[^}]*\.diff-chevron[^}]*\.trace-limits > summary \.trace-chevron[^}]*\.hq-human-impact > summary \.hq-board-chevron[^}]*\.hq-historical-decision-summary \.hq-board-chevron[^}]*transition:\s*none/s);

  // 5. .hq-hub-tab and .hq-kb-subtab enforce min-height: 44px under coarse pointer and <= 600px.
  assert.match(cssSource, /@media\s*\(max-width:\s*600px\)\s*\{[\s\S]*?\.hq-hub-tab,\s*\.hq-kb-subtab\s*\{\s*min-height:\s*44px;\s*\}/);
  assert.match(cssSource, /@media\s*\(pointer:\s*coarse\)\s*\{[^}]*\.hq-hub-tab,\s*\.hq-kb-subtab[^}]*min-height:\s*44px/s);
});
