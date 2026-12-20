'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const appSource = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
const cssSource = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');
const htmlSource = fs.readFileSync(path.join(__dirname, 'index.html'), 'utf8');
const formattingContext = vm.createContext({});
formattingContext.window = formattingContext;
for (const file of ['vendor/prettier-standalone.js', 'vendor/prettier-parser-babel.js', 'vendor/prettier-parser-html.js', 'vendor/prettier-parser-postcss.js', 'vendor/prettier-parser-yaml.js', 'code-format.js']) {
  vm.runInContext(fs.readFileSync(path.join(__dirname, file), 'utf8'), formattingContext);
}

function descendants(node, out = []) {
  for (const child of node.children || []) {
    out.push(child);
    descendants(child, out);
  }
  return out;
}

function findAll(node, pred, acc = []) {
  if (!node) return acc;
  if (pred(node)) acc.push(node);
  for (const ch of node.children || []) findAll(ch, pred, acc);
  return acc;
}

function findByTestId(node, id) {
  return findAll(node, n => n.getAttribute && n.getAttribute('data-testid') === id)[0] || null;
}

function makeHarness(reply = { ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) }, language = 'en-US') {
  const nodes = new Map();
  const element = (tag = 'div') => {
    const classSet = new Set();
    const n = {
      tag,
      tagName: String(tag).toUpperCase(),
      id: '',
      className: '',
      textContent: '',
      value: '',
      placeholder: '',
      hidden: false,
      disabled: false,
      open: false,
      style: { setProperty() {}, removeProperty() {} },
      dataset: {},
      children: [],
      attrs: {},
      parts: new Map(),
      isConnected: true,
      set innerHTML(v) {
        this._html = v;
        if (v === '') {
          this.children = [];
          this.textContent = '';
        }
      },
      get innerHTML() {
        return this._html || '';
      },
      appendChild(child) {
        if (child.tag === 'fragment') {
          for (const item of child.children) this.appendChild(item);
          child.children = [];
          return child;
        }
        child.parentElement = this;
        this.children.push(child);
        this.textContent += child.textContent || '';
        return child;
      },
      append(...children) {
        for (const child of children) this.appendChild(child);
      },
      prepend(...children) {
        for (const child of children.reverse()) {
          child.parentElement = this;
          this.children.unshift(child);
        }
      },
      insertBefore(child, before) {
        child.parentElement = this;
        const i = this.children.indexOf(before);
        if (i < 0) this.children.push(child);
        else this.children.splice(i, 0, child);
        return child;
      },
      replaceWith(next) {
        if (!this.parentElement) return;
        const siblings = this.parentElement.children;
        const i = siblings.indexOf(this);
        next.parentElement = this.parentElement;
        if (i >= 0) siblings[i] = next;
        this.parentElement = null;
      },
      replaceChildren(...children) {
        this.children = [];
        this.textContent = '';
        for (const child of children) this.appendChild(child);
      },
      closest(selector) {
        for (let cur = this; cur; cur = cur.parentElement) {
          if (selector === '[hidden]' && cur.hidden) return cur;
        }
        return null;
      },
      addEventListener(name, fn) {
        this[name] = fn;
        this['_on_' + name] = fn;
      },
      _emit(name, ev) {
        const fn = this['_on_' + name] || this[name];
        if (fn) fn(ev || {});
      },
      select() { this.selected = true; },
      focus() { this.focused = true; },
      blur() { this.focused = false; },
      click() { if (this.onclick) this.onclick({ stopPropagation() {}, preventDefault() {} }); },
      remove() {
        this.removed = true;
        if (this.parentElement) {
          this.parentElement.children = this.parentElement.children.filter(c => c !== this);
        }
      },
      showModal() { this.open = true; },
      close() { this.open = false; if (this.onclose) this.onclose(); },
      setAttribute(k, v) { this.attrs[k] = String(v); },
      removeAttribute(k) { delete this.attrs[k]; },
      hasAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k); },
      getAttribute(k) { return this.attrs[k]; },
      getBoundingClientRect() { return { x: 0, y: 0, top: 0, left: 0, bottom: 800, right: 1200, width: 1200, height: 800 }; },
      querySelectorAll(sel) {
        if (sel === '.tile-window-controls button, .tile-controls button') {
          return findAll(this, ch => ch.tagName === 'BUTTON' && ch.parentElement && (String(ch.parentElement.className || '').includes('tile-window-controls') || String(ch.parentElement.className || '').includes('tile-controls')));
        }
        if (sel === 'button') return findAll(this, ch => ch.tagName === 'BUTTON');
        return [];
      },
      querySelector(sel) {
        if (sel.startsWith(':scope > .')) {
          const classes = sel.split(', ').map(s => s.slice(':scope > .'.length));
          return this.children.find(ch => classes.some(c => String(ch.className || '').split(/\s+/).includes(c))) || null;
        }
        if (sel === '.avatar .badge') {
          return findAll(this, ch => String(ch.className || '').split(/\s+/).includes('badge'))[0] || null;
        }
        if (sel === '.conv-scroll' || sel === '.tile-chat' || sel === '.conversation-main' || sel === '.message-meta') {
          const cls = sel.slice(1);
          const hit = findAll(this, ch => String(ch.className || '').split(/\s+/).includes(cls))[0];
          if (hit) return hit;
        }
        if (!this.parts.has(sel)) this.parts.set(sel, element());
        return this.parts.get(sel);
      },
      classList: {
        add(c) { classSet.add(c); syncClass(); },
        remove(c) { classSet.delete(c); syncClass(); },
        contains(c) { return classSet.has(c) || String(n.className || '').split(/\s+/).includes(c); },
        toggle(c, force) {
          const on = force === undefined ? !classSet.has(c) : !!force;
          if (on) classSet.add(c);
          else classSet.delete(c);
          syncClass();
          return on;
        },
      },
    };
    function syncClass() {
      const base = String(n.className || '').split(/\s+/).filter(Boolean);
      const merged = new Set(base.filter(x => classSet.has(x) || !n._trackedClasses || !n._trackedClasses.has(x)));
      classSet.forEach(x => merged.add(x));
      n._trackedClasses = new Set(classSet);
      n.className = Array.from(merged).join(' ');
    }
    return n;
  };
  const node = id => {
    if (!nodes.has(id)) {
      const el = element();
      el.id = id;
      nodes.set(id, el);
    }
    return nodes.get(id);
  };
  const bodyNode = node('body');
  const requests = [];
  const saved = new Map();
  const context = {
    BASE: '/p8765',
    document: {
      body: bodyNode,
      documentElement: { dataset: {}, style: { setProperty() {} }, classList: { toggle() {} } },
      readyState: 'loading',
      getElementById: node,
      createElement: element,
      createElementNS: (_, name) => element(name),
      createDocumentFragment: () => element('fragment'),
      createTextNode: text => Object.assign(element('text'), { textContent: text }),
      createTreeWalker: root => {
        const list = descendants(root).filter(n => n.tagName === 'TEXT');
        let idx = -1;
        return { nextNode() { return list[++idx] || null; } };
      },
      addEventListener() {},
      querySelector: sel => node('query:' + sel),
      querySelectorAll: () => [],
    },
    NodeFilter: { SHOW_TEXT: 4 },
    window: {
      addEventListener() {},
      getSelection() { return null; },
      innerWidth: 1280,
      GtmuxActivity: require('./activity.js'),
      GtmuxPromptIdentity: require('./prompt-identity.js'),
      GtmuxCodeFormat: formattingContext.GtmuxCodeFormat,
      GtmuxCodeReading: require('./code-reading.js'),
      GtmuxTrace: require('./trace-model.js'),
    },
    navigator: { language, clipboard: { writeText: () => Promise.resolve() } },
    ResizeObserver: class { observe() {} disconnect() {} },
    setTimeout: (fn, ms) => setTimeout(fn, ms).unref(),
    location: { pathname: '/p8765/', hash: '', search: '', host: '127.0.0.1:8765' },
    localStorage: {
      getItem: k => saved.get(k) ?? null,
      setItem: (k, v) => saved.set(k, String(v)),
      removeItem: k => saved.delete(k),
      key: i => Array.from(saved.keys())[i],
      get length() { return saved.size; },
    },
    fetch: async (url, options) => {
      requests.push({ url: String(url), options: options || {} });
      return typeof reply === 'function' ? reply(url, options) : reply;
    },
    console,
    AbortController,
    clearTimeout,
    setInterval: () => 1,
    clearInterval: () => {},
  };
  const marker = "  if (document.readyState === 'loading')";
  const script = appSource.replace(marker, `
    var tileModeCalls = [], focusModeCalls = [];
    var origSetMode = setMode;
    setMode = function (m) { focusModeCalls.push(m); return origSetMode(m); };
    setTileMode = function (tile, m) { tile.mode = m; tileModeCalls.push({ id: tile.id, mode: m }); };
    fetchTheme = fetchShare = fetchRemotes = setupSettings = home = function () {};
    ensureTerm = pollPane = pollChat = showChatLoader = showPaneLoader = pollOptions = resetPin = updateInputBar = updateEmpty = wbSave = function () {};
    globalThis.__test = {
      setupCodeBox, openAgent, startWorkbench, addTile, openTileActions, renderChat, renderTileChat, drawChat,
      makeComposer, recordCommandReceipt, visibleWebCommandReceipts, extractWebCommandOutput,
      webTailConversationalTurnKey, postReviewFlag,
      setShareScope: (all, known) => { token = 'owner-tok'; SHARE.all = !!all; SHARE.known = known !== false; },
      setAgents: rows => { lastAgents = rows; WB.agents = rows; },
      curPane: () => curPane,
      curAgent: () => curAgent,
      workbench: () => WB,
      composerSyncHookCount: () => composerSyncHooks.length,
      tileModeCalls: () => tileModeCalls,
      focusModeCalls: () => focusModeCalls,
      pendingFor: id => pendingPrompts[id] || [],
    };
${marker}`);
  vm.runInNewContext(script, context);
  context.__test.setupCodeBox();
  return { node, bodyNode, requests, saved, context, api: context.__test };
}

const flush = () => new Promise(resolve => setImmediate(resolve));

test('SAW-001 Web command receipt retirement survives server clock skew and Load earlier messages prepends while retiring on genuinely new tail turns', () => {
  const h = makeHarness();
  const ag = { pane_id: '%11', agent: 'Codex', session: 'skew', status: 'idle', source: 'tmux' };
  h.api.setAgents([ag]);
  h.api.openAgent(ag, 'chat');

  // Existing tail turn has a server clock 30 seconds AHEAD of the browser's Date.now().
  const futureTurn = {
    session_id: 'sess-1',
    prompt: 'Existing prompt',
    response: 'Existing reply',
    time: new Date(Date.now() + 30_000).toISOString(),
  };
  h.api.renderChat([futureTurn]);

  h.api.recordCommandReceipt('%11', {
    id: 'cmd-skew',
    command: '/status',
    output: 'Context 42%',
    status: 'done',
    at: Date.now(),
    completedAt: Date.now(),
  });

  // 1. Server clock skew (+30s on already-present turn) must NOT retire the receipt at 0ms.
  assert.equal(h.api.visibleWebCommandReceipts('%11', [futureTurn]).length, 1);

  // 2. Prepending older history pages ("Load earlier messages") grows turns.length without changing tail turn -> must NOT retire!
  const olderPage = [
    { session_id: 'sess-1', prompt: 'Earlier 1', response: 'Reply 1', time: '2026-12-01T00:00:00Z' },
    { session_id: 'sess-1', prompt: 'Earlier 2', response: 'Reply 2', time: '2026-12-01T00:05:00Z' },
    futureTurn,
  ];
  assert.equal(h.api.visibleWebCommandReceipts('%11', olderPage).length, 1);

  // 3. A genuinely new conversational turn appended at the tail (even with a server clock 30s BEHIND browser clock!) immediately retires the receipt.
  const newerTail = olderPage.concat([
    { session_id: 'sess-1', prompt: 'New user turn', response: '', time: new Date(Date.now() - 30_000).toISOString() },
  ]);
  assert.equal(h.api.visibleWebCommandReceipts('%11', newerTail).length, 0);

  // 4. extractWebCommandOutput strips SGR-faint placeholders, outer vertical box borders, and Auto/Plan/Safe mode lines.
  const out = h.api.extractWebCommandOutput(
    '╭──────────╮\n│ >        │\n╰──────────╯\n',
    '╭──────────╮\n│ > /status │\n│ Model: GPT-5.4 · 18% context │\n│ \x1b[2mType a follow-up…\x1b[0m │\n│ > Auto mode: full │\n│ ❯        │\n╰──────────╯\n',
    '/status',
  );
  assert.equal(out, 'Model: GPT-5.4 · 18% context');
});

test('SAW-002 startWorkbench clears stale curPane so Workbench tiles stay in tile Terminal view and makeComposer.dispose splices composerSyncHooks', () => {
  const h = makeHarness();
  const ag = { pane_id: '%5', agent: 'Claude', session: 'wb', status: 'idle', source: 'tmux' };
  h.api.setAgents([ag]);

  // Enter Focus view first (sets curPane = '%5'), then return to Workbench.
  h.api.openAgent(ag, 'chat');
  assert.equal(h.api.curPane(), '%5');
  h.api.startWorkbench();
  assert.equal(h.api.curPane(), null);
  assert.equal(h.api.curAgent(), null);

  // Open %5 inside Workbench and trigger "View Terminal" from an interactive command receipt.
  const tile = h.api.addTile(ag, { mode: 'chat' });
  h.api.renderTileChat(tile, []);
  h.api.recordCommandReceipt('%5', {
    id: 'wb-model',
    command: '/model',
    output: '',
    interactive: true,
    status: 'done',
    at: Date.now(),
    completedAt: Date.now(),
  });
  const termBtn = findByTestId(tile.body, 'chat-command-terminal');
  assert.ok(termBtn, 'expected View Terminal link on interactive tile command receipt');
  termBtn.onclick();
  assert.deepEqual(JSON.parse(JSON.stringify(h.api.tileModeCalls().slice(-1))), [{ id: '%5', mode: 'term' }]);
  assert.deepEqual(JSON.parse(JSON.stringify(h.api.focusModeCalls())), [], 'Workbench tile must not jump into headerless Focus Terminal');

  // Disposing composers must splice their hooks out of composerSyncHooks immediately.
  const baseHooks = h.api.composerSyncHookCount();
  const composers = [];
  for (let i = 0; i < 12; i++) {
    composers.push(h.api.makeComposer(() => '%5', () => {}, true));
  }
  assert.equal(h.api.composerSyncHookCount(), baseHooks + 12);
  composers.forEach(c => c.dispose());
  assert.equal(h.api.composerSyncHookCount(), baseHooks);
});

test('SAW-003 Web Chat routes direct typed catalog /command with destructive confirmation and promotes /api/send delivery.command into command receipts', async () => {
  const cmdCalls = [];
  const sendCalls = [];
  const h = makeHarness(async (url, options = {}) => {
    const u = String(url);
    if (u.includes('/api/pane/commands')) {
      return {
        ok: true,
        status: 200,
        headers: { get: () => null },
        json: async () => ({
          agent: 'codex',
          skill_prefix: '$',
          commands: [
            { id: 'tui.status', kind: 'tui', slash: '/status', title: 'Status', description: 'Show status', source: 'builtin' },
            { id: 'tui.rename', kind: 'tui', slash: '/rename', title: 'Rename', description: 'Rename thread', input_hint: 'Title', source: 'builtin' },
            { id: 'control.exit', kind: 'control', action: 'exit', slash: '/exit', title: 'Exit', description: 'Quit CLI', requires_confirm: true, source: 'builtin' },
          ],
          skills: [],
        }),
      };
    }
    if (u.endsWith('/api/command')) {
      const body = JSON.parse(options.body);
      cmdCalls.push(body);
      return {
        ok: true,
        status: 200,
        headers: { get: () => null },
        json: async () => ({
          status: 'ok',
          delivery: {
            state: 'submitted',
            send_id: body.send_id,
            command: body.arguments ? `${body.slash} ${body.arguments}` : body.slash,
            output: 'OK',
          },
        }),
      };
    }
    if (u.endsWith('/api/send')) {
      const body = JSON.parse(options.body);
      sendCalls.push(body);
      if (body.mode !== 'terminal' && String(body.text || '').startsWith('/project-audit')) {
        return {
          ok: true,
          status: 200,
          headers: { get: () => null },
          json: async () => ({
            status: 'ok',
            delivery: {
              state: 'submitted',
              send_id: body.send_id,
              command: '/project-audit',
              output: 'Audit clean',
            },
          }),
        };
      }
      return {
        ok: true,
        status: 200,
        headers: { get: () => null },
        json: async () => ({ status: 'ok', delivery: { state: 'submitted' } }),
      };
    }
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ([]) };
  });

  const ag = { pane_id: '%9', agent: 'Codex', session: 'cmd', status: 'idle', source: 'tmux' };
  h.api.setAgents([ag]);
  h.api.openAgent(ag, 'chat');
  h.api.renderChat([]);

  let mode = 'chat';
  const c = h.api.makeComposer(() => '%9', () => {}, false, null, () => mode);
  const sendBtn = findAll(c.el, n => String(n.className || '').includes('cx-send'))[0];

  // Trigger catalog preload by typing '/'.
  c.input.value = '/';
  c.input._emit('input');
  await flush();
  await flush();

  // 1. Direct typed '/rename clean-title' in Chat mode calls POST /api/command with arguments='clean-title' (not '/rename clean-title').
  c.input.value = '/rename clean-title';
  sendBtn.onclick({ stopPropagation() {} });
  await flush();
  await flush();
  assert.equal(cmdCalls.length, 1);
  assert.equal(cmdCalls[0].slash, '/rename');
  assert.equal(cmdCalls[0].arguments, 'clean-title');

  // 2. Direct typed destructive '/exit' opens confirmation dialog before posting.
  c.input.value = '/exit';
  sendBtn.onclick({ stopPropagation() {} });
  await flush();
  assert.equal(cmdCalls.length, 1, 'destructive /exit must wait for confirmation');
  const openDialog = (h.bodyNode.children || []).find(n => n.tagName === 'DIALOG' && n.open);
  assert.ok(openDialog, 'expected confirm dialog');
  findByTestId(openDialog, 'cmd-confirm-run').onclick();
  await flush();
  await flush();
  assert.equal(cmdCalls.length, 2);
  assert.equal(cmdCalls[1].slash, '/exit');

  // 3. Unlisted '/project-audit' sent via /api/send promotes delivery.command into a command receipt and removes pending user bubble!
  c.input.value = '/project-audit';
  sendBtn.onclick({ stopPropagation() {} });
  await flush();
  await flush();
  assert.equal(sendCalls.length, 1);
  assert.equal(h.api.pendingFor('%9').length, 0, 'promoted server command must remove pending user prompt echo');
  const receipts = h.api.visibleWebCommandReceipts('%9', []);
  assert.equal(receipts.length, 1);
  assert.equal(receipts[0].command, '/project-audit');
  assert.equal(receipts[0].output, 'Audit clean');

  // 4. Terminal mode still sends '/status' through POST /api/send with mode='terminal'.
  mode = 'terminal';
  c.input.value = '/status';
  sendBtn.onclick({ stopPropagation() {} });
  await flush();
  await flush();
  assert.equal(sendCalls.length, 2);
  assert.equal(sendCalls[1].mode, 'terminal');
  assert.equal(sendCalls[1].text, '/status');
  c.dispose();
});

test('SAW-004 Web Focus header #focus-review-btn and Workbench tile .review-toggle-btn toggle unread state and hide for guests and native sessions', async () => {
  assert.match(htmlSource, /id="focus-review-btn"/, 'index.html must include #focus-review-btn in #session-toolbar');
  const reviewCalls = [];
  const h = makeHarness(async (url, options = {}) => {
    if (String(url).endsWith('/api/review-flag')) {
      reviewCalls.push(JSON.parse(options.body));
    }
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ status: 'ok' }) };
  });

  const ag = { pane_id: '%7', agent: 'Claude', session: 'rev', status: 'idle', source: 'tmux', needs_review: false };
  h.api.setShareScope(true, true);
  h.api.setAgents([ag]);

  // 1. Focus header bookmark toggles unread <-> read for owner.
  h.api.openAgent(ag, 'chat');
  const focusBtn = h.node('focus-review-btn');
  assert.equal(focusBtn.hidden, false);
  assert.equal(focusBtn.getAttribute('aria-pressed'), 'false');
  focusBtn.onclick({});
  await flush();
  assert.deepEqual(reviewCalls[0], { pane: '%7', action: 'mark' });
  assert.equal(focusBtn.getAttribute('aria-pressed'), 'true');
  assert.equal(focusBtn.classList.contains('is-flagged'), true);

  // 2. Workbench tile header exposes matching bookmark toggle and skips hidden buttons in Pane actions.
  h.api.startWorkbench();
  assert.equal(focusBtn.hidden, true, 'leaving Focus hides #focus-review-btn');
  const tile = h.api.addTile(ag, { mode: 'chat' });
  assert.ok(tile.reviewBtn && !tile.reviewBtn.hidden);
  assert.equal(tile.reviewBtn.getAttribute('aria-pressed'), 'true');
  tile.reviewBtn.onclick({});
  await flush();
  assert.deepEqual(reviewCalls[1], { pane: '%7', action: 'clear' });
  assert.equal(tile.reviewBtn.getAttribute('aria-pressed'), 'false');

  // 3. Guest scope hides review bookmark buttons in both Workbench tiles and Focus header.
  h.api.setShareScope(false, true);
  h.api.openAgent(ag, 'chat');
  assert.equal(focusBtn.hidden, true);
});

test('SAW-005 Web gate code box accepts pasted #c= / #code= pairing URLs and verifies pasted #g= / #t= token URLs', async () => {
  const h = makeHarness(async (url, options = {}) => {
    const u = String(url);
    if (u.endsWith('/api/enroll')) {
      const body = JSON.parse(options.body);
      return { ok: true, status: 200, json: async () => ({ token: 'enrolled-' + body.enrollCode }) };
    }
    if (u.endsWith('/api/share')) {
      const auth = options.headers && options.headers.Authorization;
      return { ok: auth === 'Bearer guesttoken1234567890', status: auth === 'Bearer guesttoken1234567890' ? 200 : 401, json: async () => ({ all: false }) };
    }
    return { ok: true, status: 200, json: async () => ({}) };
  });

  const submitGate = async val => {
    h.node('gate-code-input').value = val;
    h.node('gate-code').submit({ preventDefault() {} });
    await flush();
    await flush();
  };

  // 1. Full pairing URL with #c= extracts hex enrollCode and posts to /api/enroll.
  await submitGate('  https://demo.trycloudflare.com/#c=1a2b3c4d  ');
  assert.equal(h.saved.get('gtmux.token'), 'enrolled-1a2b3c4d');
  assert.equal(h.node('gate-code-input').value, '');

  // 2. Full share URL with #code= extracts dashed code and posts to /api/enroll.
  await submitGate('http://127.0.0.1:8765/p8765/#code=ABCD-EFGH');
  assert.equal(h.saved.get('gtmux.token'), 'enrolled-ABCD-EFGH');

  // 3. Legacy/guest #g= URL verifies /api/share directly without hitting /api/enroll.
  const enrollCountBefore = h.requests.filter(r => r.url.endsWith('/api/enroll')).length;
  await submitGate('https://demo.trycloudflare.com/#g=guesttoken1234567890');
  assert.equal(h.requests.filter(r => r.url.endsWith('/api/enroll')).length, enrollCountBefore);
  assert.equal(h.saved.get('gtmux.token'), 'guesttoken1234567890');
});

test('SAW-006 Web CSS enforces WCAG AA tokens, single-definition selectors, ARIA listbox/tablist roles, focus-visible outlines, and 44px coarse targets', async () => {
  // 1. Single-definition CSS ownership for .row .primary, .tree-row .tr-name, and .composer .cx-commands; dead .section-toggle.needs_review removed.
  assert.equal((cssSource.match(/^\.row \.primary\s*\{/gm) || []).length, 1);
  assert.equal((cssSource.match(/^\.tree-row \.tr-name\s*\{/gm) || []).length, 1);
  assert.equal((cssSource.match(/\.section-toggle\.needs_review/g) || []).length, 0);
  assert.equal((cssSource.match(/^\.cx-commands\s*\{/gm) || []).length, 0);

  // 2. WCAG AA tokens on .gate-code-why, .review-clear-all, and .review-toggle-btn.is-flagged.
  assert.match(cssSource, /\.gate-code-why\s*\{[^}]*var\(--session-errored-ink,\s*var\(--amber\)\)/);
  assert.match(cssSource, /\.review-clear-all\s*\{[^}]*color:\s*var\(--accent-ink\)/);
  assert.match(cssSource, /\.review-toggle-btn\.is-flagged\s*\{\s*color:\s*var\(--accent-ink\)/);

  // 3. Focus-visible outlines and 44px coarse-pointer targets + 16px coarse search font size.
  for (const sel of [
    '.gate-code button:focus-visible',
    '.cx-dismiss:focus-visible',
    '.cmd-palette-retry:focus-visible',
    '.cx-skill-chip-remove:focus-visible',
    '.cx-slash-item:focus-visible',
    '.cx-slash-hint-btn:focus-visible',
    '.cmd-palette-tab:focus-visible',
    '.cmd-palette-item:focus-visible',
    '.cmd-palette-more:focus-visible',
  ]) {
    assert.ok(cssSource.includes(sel), `missing focus-visible rule: ${sel}`);
  }
  assert.match(cssSource, /@media\s*\(pointer:\s*coarse\)\s*\{[\s\S]*?\.cmd-palette-dialog\s+\.cmd-palette-search\s*\{\s*font-size:\s*16px;/);
  assert.match(cssSource, /@media\s*\(pointer:\s*coarse\)\s*\{[\s\S]*?\.chat-cmd-dismiss[\s\S]*?min-height:\s*44px;/);

  // 4. ARIA roles: .cx-slash-list owns role="listbox" (not .cx-slash-popover), and .cmd-palette-tabs / .cmd-palette-tab expose role="tablist" / role="tab" + aria-selected.
  const h = makeHarness(async url => {
    if (String(url).includes('/api/pane/commands')) {
      return {
        ok: true,
        status: 200,
        headers: { get: () => null },
        json: async () => ({
          agent: 'codex',
          skill_prefix: '$',
          commands: [{ id: 'tui.status', kind: 'tui', slash: '/status', title: 'Status', description: 'Show status', source: 'builtin' }],
          skills: [],
        }),
      };
    }
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) };
  });
  const c = h.api.makeComposer(() => '%9', () => {}, false);
  c.input.value = '/';
  c.input._emit('input');
  await flush();
  await flush();
  const popover = findByTestId(c.el, 'composer-slash-popover');
  assert.ok(popover);
  assert.equal(popover.getAttribute('role'), undefined, 'outer popover with footer button must not carry role="listbox"');
  const listbox = findAll(popover, n => n.getAttribute && n.getAttribute('role') === 'listbox')[0];
  assert.ok(listbox && String(listbox.className || '').includes('cx-slash-list'));

  findByTestId(c.el, 'cx-commands').onclick({ stopPropagation() {} });
  await flush();
  const dlg = (h.bodyNode.children || []).find(n => n.tagName === 'DIALOG' && n.open);
  const tablist = findAll(dlg, n => n.getAttribute && n.getAttribute('role') === 'tablist')[0];
  assert.ok(tablist, 'Commands & Skills palette tabs must carry role="tablist"');
  const tabCmd = findByTestId(dlg, 'cmd-tab-commands');
  const tabSkills = findByTestId(dlg, 'cmd-tab-skills');
  assert.equal(tabCmd.getAttribute('role'), 'tab');
  assert.equal(tabCmd.getAttribute('aria-selected'), 'true');
  assert.equal(tabSkills.getAttribute('aria-selected'), 'false');
  c.dispose();
});
