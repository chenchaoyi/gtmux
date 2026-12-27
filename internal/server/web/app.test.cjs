// Exercise the browser's real event handler without a native/browser build. The VM
// stops before boot and replaces only unrelated post-pair view work.
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const source = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
const formattingContext = vm.createContext({});
formattingContext.window = formattingContext;
for (const file of ['vendor/prettier-standalone.js','vendor/prettier-parser-babel.js','vendor/prettier-parser-html.js','vendor/prettier-parser-postcss.js','vendor/prettier-parser-yaml.js','code-format.js'])
  vm.runInContext(fs.readFileSync(path.join(__dirname,file),'utf8'),formattingContext);

test('browser and native attachment prompt identities share the same contract', () => {
  const cases = require('../../../mobileapp/src/screens/promptIdentityCases.json');
  const shared = require('./prompt-identity.js');
  const h = harness({ok: true});
  for (const {sent, recorded, same} of cases) {
    assert.equal(shared.promptIdentity(sent) === shared.promptIdentity(recorded), same);
    const echo = {text: sent, observed: h.api.promptObservations(sent, []), priorPending: 0};
    assert.equal(h.api.pendingPromptRecorded(echo, [{prompt: recorded, time: 'new'}]), same);
    echo.observed = h.api.promptObservations(sent, [{prompt: recorded, time: 'old'}]);
    assert.equal(h.api.pendingPromptRecorded(echo, [{prompt: recorded, time: 'old'}]), false);
    assert.equal(h.api.pendingPromptRecorded(echo, [{prompt: recorded, time: 'new'}]), same);
  }
});

function harness(reply, language = 'en-US', stored = {}, pathname = '/p8765/') {
  const nodes = new Map();
  const element = (tagName) => ({
    tagName,
    dataset: {}, hidden: false, disabled: false, value: '', textContent: '',
    style: {setProperty() {}, removeProperty() {}}, scrollHeight: 38, children: [],
    get innerHTML() {
      return this.html ?? String(this.textContent).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
    },
    set innerHTML(value) { this.html = value; this.children = []; },
    appendChild(child) { child.parentElement = this; this.children.push(child); return child; },
    append(...children) { for (const child of children) this.appendChild(child); },
    prepend(child) { child.parentElement = this; this.children.unshift(child); },
    insertBefore(child, ref) {
      const idx = ref ? this.children.indexOf(ref) : -1;
      child.parentElement = this;
      if (idx < 0) this.children.push(child); else this.children.splice(idx, 0, child);
      return child;
    },
    get childNodes() { return this.children; },
    get firstChild() { return this.children[0] || null; },
    contains(target) { return this === target || this.children.some(c => c && c.contains && c.contains(target)); },
    replaceWith(child) {
      const parent = this.parentElement;
      parent.children[parent.children.indexOf(this)] = child;
      child.parentElement = parent;
      this.parentElement = null;
    },
    replaceChildren(...children) { this.children = []; this.textContent = ''; for(const child of children)this.appendChild(child); },
    closest(selector) { for (let node = this; node; node = node.parentElement) { if (selector === "[hidden]" && node.hidden) return node; } return null; },
    addEventListener(name, fn) { this[name] = fn; },
    select() { this.selected = true; },
    focus() { this.focused = true; },
    click() { this.clicked = true; },
    remove() { this.removed = true; },
    attrs: {}, offsetHeight: 42, parts: new Map(),
    setAttribute(k, v) { this.attrs[k] = v; },
    removeAttribute(k) { delete this.attrs[k]; },
    getBoundingClientRect() { return {x: 0, y: 0, width: 1200, height: 800}; },
    getAttribute(k) { return this.attrs[k]; },
    querySelectorAll() { return []; },
    querySelector(sel) {
      if (sel.startsWith(':scope > .')) {
        const classes = sel.split(', ').map(selector => selector.slice(':scope > .'.length));
        return this.children.find(child => classes.includes(child.className)) || null;
      }
      if (!this.parts.has(sel)) this.parts.set(sel, element());
      return this.parts.get(sel);
    },
    classList: (() => {
      const set = new Set();
      return {add: c => set.add(c), remove: c => set.delete(c), contains: c => set.has(c),
        toggle: (c, force) => (force === undefined ? (set.has(c) ? set.delete(c) : set.add(c)) : (force ? set.add(c) : set.delete(c)))};
    })(),
  });
  const node = id => {
    if (!nodes.has(id)) nodes.set(id, element());
    return nodes.get(id);
  };
  const requests = [];
  const documentHandlers = new Map();
  const saved = new Map(Object.entries(stored));
  const copied = [];
  const context = {
    document: {documentElement: {dataset:{}}, readyState: 'loading', getElementById: node, createElement: element, createElementNS: (_, name) => element(name), createDocumentFragment: () => element("fragment"),
      createTextNode: text => Object.assign(element("text"), {textContent: text}),
      createTreeWalker: root => {
        const list = descendants(root).filter(n => n.tagName === 'text');
        let idx = -1;
        return {nextNode() { return list[++idx] || null; }};
      },
      addEventListener: (name, fn) => documentHandlers.set(name, fn),
      querySelector: sel => node('query:' + sel), querySelectorAll: () => []},
    NodeFilter: {SHOW_TEXT: 4},
    window: {addEventListener() {}, getSelection() { return null; }, innerWidth: 1280, GtmuxActivity: require('./activity.js'), GtmuxPromptIdentity: require('./prompt-identity.js'),GtmuxCodeFormat:formattingContext.GtmuxCodeFormat,GtmuxCodeReading:require('./code-reading.js'),GtmuxTrace:require('./trace-model.js')},
    navigator: {language, clipboard: {writeText: s => { copied.push(s); return Promise.resolve(); }}},
    ResizeObserver: class { constructor(cb) { context.__resized = cb; } observe(el) { context.__observed = el; } },
    setTimeout: (fn, ms) => setTimeout(fn, ms).unref(),
    location: {pathname, hash: ''},
    localStorage: {getItem: k => saved.get(k), setItem: (k, v) => saved.set(k, v), removeItem: k => saved.delete(k), key: i => Array.from(saved.keys())[i], get length() {return saved.size;}},
    fetch: async (url, options) => { requests.push({url, options}); return reply; },
    console, AbortController, clearTimeout, setInterval, clearInterval,
  };
  const marker = "  if (document.readyState === 'loading')";
  assert.ok(source.includes(marker), 'web boot marker changed');
  const script = source.replace(marker, `
    var realFetchShare = fetchShare, realFetchRemotes = fetchRemotes, realPollChat = pollChat, realPollPane = pollPane, realPollOptions = pollOptions, realSetupSettings = setupSettings;
    globalThis.__test = {enableChatPolling: () => {pollChat = realPollChat;}, enablePanePolling: () => {pollPane = realPollPane; pollOptions = realPollOptions;}, fetchShare, enableShare: () => {fetchShare = realFetchShare;}, share: () => SHARE, setupSettings: () => realSetupSettings(), syncSettings, renderCode, applyLanguagePref, pollWB, paneCanInput, copyText, clipboardAction, toolStepsEl, updateInputBar, setupFocus, setupVisibility, refreshVisibleView,
      setupKeyboard, openConversation, pollConversation, conversationControls, readableConversation, nativeSourceLabel, nativeEvidenceLabel, launchHost, setExternalSettings: s => {externalSettings=s;},
      promptObservations, pendingPromptRecorded, reconcilePendingPrompts, reconcileUnconfirmedDraft, checkSendStatus, webPaneEchoConfirmed, setCredential: value => {token = value; localStorage.setItem(TOKEN_KEY, value);}, flushComposer: () => saveCompose(composeCache, true), drawChat, renderTileChat, liveTail, mdRender, mdPreview, labelChrome, setupCodeBox, connStateFor, makeComposer, sendFailureMessage, uiIcon, avatarEl, isHQPane, paneSessionTitle, paneToAgent, renderPanes, renderRadar,
      setFit: fn => {fit = {fit: fn};},
      show, gate, runRead, cancelReads, pollPane, pollChat, pollRadar, renderChat, syncChatLive, renderDiff, renderTileInteraction, pollConversationStatus, paintSessionHeader, traceView, tilePollPane, tilePollChat, renderTree, treeRow, renderCmdk, cyclePane,
      expandAllSteps, collapseAllSteps, maximizeTile, removeTile, jumpToChatTurn, relTime, maxedTile: () => maxedTile, chatExpanded: () => chatExpanded, setLastTurns: t => {lastTurns = t;},
      openPanes, startWorkbench, disconnectBrowser, openSavePresetDialog, saveNamedPreset, loadPresets, panesFromWB: () => panesFromWB,
      onDraw: fn => {drawChat = fn;},
      setWorkbenchAgents: rows => {WB.agents = rows;},
      setTiles: tiles => {WB.tiles = tiles;},
      workbench: () => WB,
      focusOrigin: () => focusFromWB,
      turns: () => lastTurns,
      setPanes: rows => {panesRows = rows;},
      setPanesFailed: v => {panesFailed = v;},
      setAgents: rows => {lastAgents = rows;},
      addTile, openAgent, setMode, modes: () => ({selected: paneMode, preferred: preferredPaneMode}), codexCutRow, splitCodexPinned, charCells, renderPane, WIDE_SYMBOLS, NARROW_EMOJI,
      setPin: (pane, agent, mode, prompts) => {curPane = pane; curAgent = agent; paneMode = mode; pinPrompts = prompts;},
      pin: () => ({prompts: pinPrompts, shown: pinShown, cols: paneCols}),
      written: () => globalThis.__written,
      setupPin, agePin: () => { pinFetchedAt = 0; }, renderReply, approvalCard, pollOptions,
      setOpts: o => { lastOpts = o; },
      fetchRemotes: p => { fetchRemotes = realFetchRemotes; return realFetchRemotes(p); }, switchServer, api, activeRemoteID: () => ACTIVE_REMOTE_ID, setToken: t => { token = t; },
      wbKey, composeNamespace, serverLabel, updateIdentity, renderSettingsRemotes, setShareOwner: () => { SHARE.known = true; SHARE.all = true; },
      openHQMatters, clampHQHubGeometry, prefillHQComposer, setPaneComposer: c => { paneComposer = c; },
      isInteractiveSlashCommand, recordCommandReceipt, updateCommandReceipt, dismissCommandReceipt, pinCommandReceipt, visibleWebCommandReceipts, COMMAND_RECEIPT_DONE_TTL_MS,
      setPaneShown: () => { document.getElementById('pane').hidden = false; document.getElementById('chat').hidden = true; }};
    globalThis.__written = [];
    writePane = function (t) { globalThis.__written.push(t); };
    fetchTheme = fetchShare = fetchRemotes = setupSettings = home = function () {};
    setTileMode = function (tile, mode) { tile.mode = mode; };
    ensureTerm = pollPane = pollChat = showChatLoader = showPaneLoader = pollOptions = resetPin = updateInputBar = updateEmpty = wbSave = function () {};
    setInterval = function () { return 1; }; clearInterval = function () {};
${marker}`);
  vm.runInNewContext(script, context);
  context.__test.setupCodeBox();
  return {node, requests, saved, copied, context, documentHandlers, api: context.__test};
}

async function submit(h, value) {
  h.node('gate-code-input').value = value;
  let prevented = false;
  h.node('gate-code').submit({preventDefault() { prevented = true; }});
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(prevented, true);
}

test('stale share reaches guest scope and every empty radar, then recovers on a roster poll', async () => {
  for (const language of ['en-US', 'zh-CN']) {
    let stale = true;
    const h = harness(null, language);
    h.context.fetch = async url => ({ok: true, json: async () => url.endsWith('/api/share')
      ? {input: true, stale, panes: ['%1'], view_panes: ['%1']}
      : []});
    h.api.enableShare();
    h.api.show('radar');
    h.api.renderRadar([]); // The roster can arrive before the capability.
    h.api.fetchShare();
    await new Promise(resolve => setImmediate(resolve));
    const message = language === 'zh-CN'
      ? '分享授权已失效，请联系所有者重新授权。'
      : 'Share access has expired. Ask the owner to grant access again.';
    assert.equal(h.api.share().stale, true);
    assert.equal(h.node('guest-scope').textContent, message);
    assert.equal(h.node('radar').children[0].textContent, message);
    h.api.renderTree([]);
    h.api.renderCmdk('');
    assert.equal(h.node('tree').children[0].textContent, message);
    assert.equal(h.node('cmdk-list').children[0].textContent, message);
    assert.equal(h.api.paneCanInput('%1'), false);
    assert.equal(h.node('gate').hidden, true);
    stale = false;
    h.api.pollRadar();
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(h.api.share().stale, false);
    assert.notEqual(h.node('guest-scope').textContent, message);
    assert.equal(h.node('radar').children[0].textContent, language === 'zh-CN'
      ? '还没有可查看的共享 agent。' : 'No shared agents to view yet.');
    assert.equal(h.api.paneCanInput('%1'), true);
    stale = true;
    h.api.pollWB();
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(h.node('tree').children[0].textContent, message);
  }
});

test('owner and ordinary empty guest scopes do not claim expired access', async () => {
  for (const all of [true, false]) {
    const h = harness({ok: true, json: async () => ({all, panes: [], view_panes: [], stale: all})});
    h.api.fetchShare();
    await new Promise(resolve => setImmediate(resolve));
    h.api.renderRadar([]);
    assert.equal(h.node('guest-scope').hidden, all);
    assert.doesNotMatch(h.node('radar').children[0].textContent, /expired/);
    if (!all) assert.doesNotMatch(h.node('radar').children[0].textContent, /start one/);
  }
});

test('manual code uses the Mac path prefix, enrolls, and clears the code', async () => {
  const h = harness({ok: true, json: async () => ({token: 'device-token'})});
  await submit(h, '  ABCD-1234  ');
  assert.equal(h.requests.length, 1);
  assert.equal(h.requests[0].url, '/p8765/api/enroll');
  assert.equal(h.requests[0].options.method, 'POST');
  assert.equal(JSON.parse(h.requests[0].options.body).enrollCode, 'ABCD-1234');
  assert.equal(JSON.parse(h.requests[0].options.body).name, 'Browser');
  assert.equal(h.saved.get('gtmux.token'), 'device-token');
  assert.equal(h.node('gate-code-input').value, '');
});

test('browser entry resolves every asset and API inside the same Mac path', async () => {
  const html = fs.readFileSync(path.join(__dirname, 'index.html'), 'utf8');
  const bootstrap = /<script id="web-base">([\s\S]*?)<\/script>/.exec(html);
  assert.ok(bootstrap, 'entry bootstrap is missing');
  assert.ok(html.indexOf('id="web-base"') < html.indexOf('<link'), 'base must precede stylesheets');
  const assets = [...html.matchAll(/(?:src|href)="([^":]+\.(?:css|js))"/g)].map(m => m[1]);
  assert.ok(assets.includes('app.js') && assets.includes('style.css'));
  assert.doesNotMatch(html, /\s(?:src|href)="[^"]+\.(?:css|js)(?:\?[^"]*)?"/, 'static href/src would let speculative loads escape the tenant');
  for (const [pathname, prefix] of [
    ['/', ''], ['/index.html', ''],
    ['/p35047', '/p35047'], ['/p35047/', '/p35047'], ['/p35047/index.html', '/p35047'],
    ['/nested/mac', '/nested/mac'],
  ]) {
    const loc = {pathname, protocol: 'https:', host: 'tunnel.example', search: '?source=share', hash: '#code=TEST-1234'};
    let base;
    const c = {location: loc, window: {}, document: {
      createElement: tag => { assert.equal(tag, 'base'); return {}; },
      head: {appendChild: node => {base = node.href;}},
    }};
    vm.runInNewContext(bootstrap[1], c);
    assert.equal(c.window.GTMUX_WEB_BASE, prefix);
    assert.equal(base, 'https://tunnel.example' + prefix + '/');
    assert.equal(loc.hash, '#code=TEST-1234', 'code must remain a fragment until app boot');
    assert.equal(loc.search, '?source=share');
    for (const asset of assets) {
      const u = new URL(asset, base);
      assert.equal(u.origin, 'https://tunnel.example');
      assert.equal(u.pathname, prefix + '/' + asset);
      assert.equal(u.hash, '', 'code must never be added to asset requests');
    }
    const h = harness({ok: true, json: async () => ({token: 'guest-token'})}, 'en-US', {}, pathname);
    await submit(h, 'TEST-1234');
    assert.equal(h.requests[0].url, prefix + '/api/enroll');
  }
});

test('rejected code stays editable and shows a clear error', async () => {
  const h = harness({ok: false});
  await submit(h, 'WRONG-1234');
  assert.equal(h.node('gate-code-go').disabled, false);
  assert.equal(h.node('gate-code-why').hidden, false);
  assert.match(h.node('gate-code-why').textContent, /Check it or request a new one/);
  assert.equal(h.node('gate-code-input').selected, true);
  assert.equal(h.saved.has('gtmux.token'), false);
});

test('the rejected-code message also applies to the owner pairing a browser', async () => {
  const h = harness({ok: false}, 'zh-CN');
  await submit(h, 'WRONG-1234');
  assert.match(h.node('gate-code-why').textContent, /检查或重新获取/);
  assert.doesNotMatch(h.node('gate-code-why').textContent, /让对方/);
});

test('connection badge distinguishes one retry from offline', () => {
  const h = harness({ok: false});
  assert.equal(h.api.connStateFor(true), 'live');
  assert.equal(h.api.connStateFor(false), 'retry');
  assert.equal(h.api.connStateFor(false), 'off');
  assert.equal(h.api.connStateFor(true), 'live');
});

function composerNode(c, name) { return allNodes(c.el).find(n => (n.className || '').split(' ').includes(name)); }

test('composer restores a refused message and shows the server reason', async () => {
  const h = harness({ok: false, status: 409, json: async () => ({error: 'pane has a draft'})});
  const c = h.api.makeComposer(() => '%21', () => {}, false);
  c.input.value = 'Please check the build';
  const send = composerNode(c, 'cx-send');
  send.onclick({stopPropagation() {}});
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(h.requests[0].url, '/p8765/api/send');
  const {send_id, ...payload} = JSON.parse(h.requests[0].options.body);
  assert.ok(send_id);
  assert.deepEqual(payload, {text: 'Please check the build', enter: true, id: '%21'});
  assert.equal(c.input.value, 'Please check the build');
  assert.equal(composerNode(c, 'cx-note').textContent, 'pane has a draft');
  assert.equal(composerNode(c, 'cx-note').hidden, false);
});

test('attachments name the pane and preserve the input refusal', async () => {
  for (const status of [200, 403]) {
    const h = harness({ok: true, status: 200, json: async () => ({})});
    h.context.FormData = class { append() {} };
    const uploads = [];
    h.context.XMLHttpRequest = class {
      upload = {};
      open(method, url) { uploads.push(url); }
      setRequestHeader() {}
      send() { this.status = status; this.response = {path: '/uploads/report.txt'}; queueMicrotask(() => this.onload()); }
    };
    const c = h.api.makeComposer(() => '%21', () => {}, false);
    const picker = allNodes(c.el).find(n => n.type === 'file');
    picker.files = [{name: 'report.txt', size: 10, type: 'text/plain'}];
    picker.onchange();
    assert.equal(uploads.length, 0, 'attachments stay local until Send');
    composerNode(c, 'cx-send').onclick({stopPropagation() {}});
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(uploads[0], '/p8765/api/upload?id=%2521');
    if (status === 403) {
      assert.match(composerNode(c, 'cx-note').textContent, /Upload is not allowed/);
      assert.equal(h.requests.length, 0);
      assert.equal(composerNode(c, 'cx-attachments').hidden, false);
    } else {
      assert.equal(JSON.parse(h.requests[0].options.body).text, '/uploads/report.txt');
    }
  }
});

test('pane browser HQ identity uses role, preserves custom names and raw targets', () => {
  const h = harness({ok: true});
  const p = {pane_id: '%1', session: 'hq', loc: 'hq:0.0', tier: 'agent', command: 'codex'};
  assert.equal(h.api.isHQPane(p), false);
  h.api.setAgents([{pane_id: '%1', role: 'supervisor'}]);
  assert.equal(h.api.isHQPane(p), true);
  assert.equal(h.api.isHQPane({...p, role: 'worker'}), false);
  assert.equal(h.api.isHQPane({...p, tier: 'plain', role: 'supervisor'}), false);
  assert.equal(h.api.paneSessionTitle('HQ', true), 'Gtmux HQ');
  assert.equal(h.api.paneSessionTitle('hq', false), 'hq');
  assert.equal(h.api.paneSessionTitle('My HQ', true), 'My HQ');
  const a = h.api.paneToAgent(p);
  assert.equal(a.role, 'supervisor');
  assert.equal(a.task, 'Gtmux HQ');
  assert.equal(a.loc, 'hq:0.0');
});

test('real pane renderer marks HQ groups and rows, including a filtered sibling', () => {
  const h = harness({ok: true});
  const hq = {pane_id: '%1', session: 'hq', loc: 'hq:0.0', window: '0', tier: 'agent', agent: 'Codex', command: 'codex', role: 'supervisor'};
  const plain = {pane_id: '%2', session: 'hq', loc: 'hq:0.1', window: '0', tier: 'plain', command: 'bash'};
  h.api.setPanes([hq, plain]);
  h.api.renderPanes();
  const root = h.node('panes-list');
  const header = root.children.find(n => n.className === 'pb-session');
  assert.match(header.innerHTML, /Gtmux HQ/);
  assert.match(header.innerHTML, /pb-hq/);
  const collect = n => [n, ...(n.children || []).flatMap(collect)];
  assert.equal(collect(root).filter(n => n.className === 'pb-hq' && n.textContent === 'HQ').length, 1);
  h.node('panes-search').value = 'bash';
  root.children = [];
  h.api.renderPanes();
  assert.match(root.children.find(n => n.className === 'pb-session').innerHTML, /Gtmux HQ/);
  assert.equal(collect(root).filter(n => n.className === 'pb-hq').length, 0);
  // A role-only change must invalidate the renderer's signature.
  h.node('panes-search').value = '';
  h.api.setPanes([{...hq, role: 'worker'}, plain]);
  root.children = [];
  h.api.renderPanes();
  assert.doesNotMatch(root.children.find(n => n.className === 'pb-session').innerHTML, /pb-hq/);
});

// ---- All panes: reading, failure, real status, folding (%12, 2026-10-06) ----------------
const allNodes = n => [n, ...(n.children || []).flatMap(allNodes)];
const textOf = n => allNodes(n).map(x => (x.html ?? '') + ' ' + (x.textContent ?? '')).join(' ');
const fleet = [
  {pane_id: '%7', session: 'api', loc: 'api:0.0', window: '0', win_id: '@1', tier: 'agent', agent: 'Claude Code', command: 'claude'},
  {pane_id: '%8', session: 'api', loc: 'api:0.1', window: '0', win_id: '@1', tier: 'agent', agent: 'Codex', command: 'codex'},
  {pane_id: '%9', session: 'api', loc: 'api:1.0', window: '1', win_id: '@2', tier: 'plain', command: 'bash'},
  {pane_id: '%10', session: 'web', loc: 'web:0.0', window: '0', win_id: '@3', tier: 'plain', command: 'vim'},
];
const radarRows = [{pane_id: '%7', status: 'waiting', task: 'needs approval'}, {pane_id: '%8', status: 'working', task: 'building'}];

test('the header counts every non-zero agent state, running included', () => {
  const h = harness({ok: true});
  h.api.setAgents([{pane_id: '%7', status: 'running'}, {pane_id: '%8', status: 'idle'}]);
  h.api.setPanes(fleet);
  h.api.renderPanes();
  const api = h.node('panes-list').children.find(n => n.className.startsWith('pb-session') && /api/.test(n.html));
  assert.match(api.html, /pb-pip" style="color:#8E8E93"/, 'the running pip');
  assert.match(api.html, /pb-pip" style="color:#22C55E"/, 'the idle pip');
});

test('before the first read the browser says it is reading, and a failed read is not an empty Mac', () => {
  for (const [lang, reading, failed, retry] of [['en-US', 'reading…', 'Unable to load panes', 'Reconnecting automatically…'],
    ['zh-CN', '正在读取…', '无法加载窗格列表', '正在自动重试…']]) {
    const h = harness({ok: true}, lang);
    h.api.setPanes(null);
    h.api.renderPanes();
    const root = h.node('panes-list');
    assert.ok(root.children.some(n => n.className === 'brandload'), 'the brand loader is up');
    assert.equal(h.node('panes-count').textContent, reading);
    assert.doesNotMatch(textOf(root), /No tmux panes|没有 tmux pane/);
    h.api.setPanesFailed(true);
    h.api.renderPanes();
    assert.match(textOf(root), new RegExp(failed));
    assert.match(textOf(root), new RegExp(retry));
    assert.doesNotMatch(textOf(root), /No tmux panes|没有 tmux pane|brandload/);
    assert.ok(h.node('panes-count').textContent === 'Unable to load' || h.node('panes-count').textContent === '加载失败');
  }
});

test('a failed refresh keeps the rows and says they were not refreshed; an empty list is still empty', () => {
  const h = harness({ok: true});
  h.api.setPanes(fleet);
  h.api.setPanesFailed(true);
  h.api.renderPanes();
  assert.match(textOf(h.node('panes-count')), /4 panes · 2 sessions · not refreshed/);
  assert.ok(allNodes(h.node('panes-list')).some(n => n.className === 'pb-row'));
  const e = harness({ok: true});
  e.api.setPanes([]);
  e.api.renderPanes();
  assert.match(textOf(e.node('panes-list')), /No panes\. Open a tmux pane/);
});

test('agent rows carry their real radar status, and the header rolls it up', () => {
  for (const [lang, agents, needYou] of [['en-US', '2 agents', '1 need attention'], ['zh-CN', '2 个 agent', '1 个待处理']]) {
    const h = harness({ok: true}, lang);
    h.api.setAgents(radarRows);
    h.api.setPanes(fleet);
    h.api.renderPanes();
    const root = h.node('panes-list');
    const api = root.children.find(n => n.className.startsWith('pb-session') && /api/.test(n.html));
    assert.match(api.html, new RegExp(agents));
    assert.match(api.html, /pb-pip" style="color:#EF4444"/, 'the waiting pip, in the waiting color');
    assert.match(api.html, /pb-pip" style="color:#06B6D4"/, 'the working pip');
    assert.match(textOf(h.node('panes-count')), new RegExp(needYou));
    const statuses = allNodes(root).filter(n => n.className === 'pb-status');
    assert.equal(statuses.length, 2);
    assert.match(statuses[0].html, /#EF4444/);
    assert.doesNotMatch(textOf(root), /on radar/);
  }
});

test('a folded session keeps its rollup, the fold is remembered, and a search looks inside it', () => {
  const h = harness({ok: true});
  h.api.setAgents(radarRows);
  h.api.setPanes(fleet);
  h.api.renderPanes();
  const root = h.node('panes-list');
  const header = () => root.children.find(n => n.className.startsWith('pb-session') && /api/.test(n.html));
  header().onclick();
  assert.match(header().className, /folded/);
  assert.ok(!allNodes(root).some(n => n.className === 'pb-row' && /needs approval/.test(textOf(n))), 'its rows are hidden');
  assert.match(header().html, /pb-pip" style="color:#EF4444"/, 'the waiting pip survives the fold');
  assert.deepEqual(JSON.parse(h.saved.get('gtmux.panes.folded')), ['api']);

  // Opened again (a new page with the stored choice): still folded.
  const again = harness({ok: true}, 'en-US', {'gtmux.panes.folded': JSON.stringify(['api'])});
  again.api.setPanes(fleet);
  again.api.renderPanes();
  assert.match(again.node('panes-list').children.find(n => /api/.test(n.html ?? '')).className, /folded/);

  // A search shows the matches inside a folded session.
  h.node('panes-search').value = '%7';
  h.api.renderPanes();
  assert.ok(allNodes(root).some(n => n.className === 'pb-row'));

  // Fold all, then unfold all.
  h.node('panes-search').value = '';
  h.api.renderPanes();
  h.node('panes-fold-all').onclick();
  assert.equal(h.node('panes-fold-all').textContent, 'Expand all');
  assert.ok(!allNodes(root).some(n => n.className === 'pb-row'));
  h.node('panes-fold-all').onclick();
  assert.equal(h.node('panes-fold-all').textContent, 'Collapse all');
  assert.deepEqual(JSON.parse(h.saved.get('gtmux.panes.folded')), []);
});

// ---- Codex's pinned prompt: the browser's copy of the phone's matcher ----------------------
const repo = path.join(__dirname, '..', '..', '..');
const {cases} = JSON.parse(fs.readFileSync(path.join(repo, 'mobileapp/src/ui/codexPinnedCases.json'), 'utf8'));

test('the browser matcher gives the phone\'s answer for every shared case', () => {
  const h = harness({ok: true});
  for (const c of cases) {
    const r = h.api.splitCodexPinned(c.text, c.agent, c.prompts, c.cols || undefined);
    assert.equal(r ? r.prompt : null, c.want, c.name);
    if (c.want !== null) assert.equal(r.text, c.rest, c.name);
  }
});

test('the browser costs characters with the phone\'s tmux-measured widths', () => {
  const h = harness({ok: true});
  const ts = fs.readFileSync(path.join(repo, 'mobileapp/src/ui/term.ts'), 'utf8');
  const table = name => {
    const body = ts.match(new RegExp('export const ' + name + '[^=]*= \\[\\n([\\s\\S]*?)\\n\\];'))[1];
    return [...body.matchAll(/\[(0x[0-9a-f]+), (0x[0-9a-f]+)\]/g)].map(m => [Number(m[1]), Number(m[2])]);
  };
  assert.deepEqual(JSON.parse(JSON.stringify(h.api.WIDE_SYMBOLS)), table('WIDE_SYMBOLS'));
  assert.deepEqual(JSON.parse(JSON.stringify(h.api.NARROW_EMOJI)), table('NARROW_EMOJI'));
  for (const [ch, w] of [['a', 1], ['中', 2], ['✅', 2], ['⭐', 2], ['⚠', 1], ['🌡', 1], ['🚀', 2], ['\uFE0F', 0]]) {
    assert.equal(h.api.charCells(ch.codePointAt(0)), w, ch);
  }
});

test('the pane view moves a recognised row into the bar and leaves everything else alone', () => {
  const h = harness({ok: true, json: async () => []});
  const c = cases[0]; // the real idle capture
  h.api.setPin('%5', {agent: 'Codex'}, 'term', c.prompts);
  h.api.renderPane(c.text, c.cols);
  assert.equal(h.api.written().pop(), c.rest);
  assert.equal(h.node('pinned').hidden, false);
  assert.equal(h.node('pinned').querySelector('.pin-body').textContent, c.want);
  assert.match(h.node('pinned').querySelector('.pin-toggle').attrs['aria-label'], /^This turn's prompt: This is a throwaway/);
  assert.equal(h.node('pane').classList.contains('has-pin'), true);
  assert.equal(h.node('term').style.top, undefined);

  // Claude Code with the same bytes: written as captured, no bar.
  h.api.setPin('%6', {agent: 'Claude Code'}, 'term', c.prompts);
  h.api.renderPane(c.text, c.cols);
  assert.equal(h.api.written().pop(), c.text);
  assert.equal(h.node('pinned').hidden, true);
  assert.equal(h.node('pane').classList.contains('has-pin'), false);
  assert.equal(h.node('term').style.top, undefined);
});

test('an unexplained cut row asks the log, at most once per 4 s, then shows the bar', async () => {
  const c = cases[0];
  const h = harness({ok: true, json: async () => c.prompts.map(p => ({prompt: p}))});
  h.api.setPin('%5', {agent: 'Codex'}, 'term', []);
  h.api.renderPane(c.text, c.cols);
  assert.equal(h.api.written().pop(), c.text, 'unexplained: shown as captured');
  h.api.renderPane(c.text, c.cols); // a second poll before the reply
  assert.equal(h.requests.filter(r => r.url.includes('/api/transcript?id=%255')).length, 1);
  await new Promise(resolve => setImmediate(resolve));
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(h.api.pin().prompts, c.prompts);
  assert.equal(h.node('pinned').hidden, false, 'the reply explains the row');
  assert.equal(h.api.written().pop(), c.rest);
  h.api.renderPane(c.text, c.cols);
  assert.equal(h.requests.filter(r => r.url.includes('/api/transcript')).length, 1, 'explained: no more fetches');
});

test('chat mode never takes the row', () => {
  const h = harness({ok: true});
  const c = cases[0];
  h.api.setPin('%5', {agent: 'Codex'}, 'chat', c.prompts);
  h.api.renderPane(c.text, c.cols);
  assert.equal(h.api.written().pop(), c.text);
  assert.equal(h.requests.length, 0);
});

// #1290 W1: Copy sat inside a role=button bar whose keydown took Enter and Space for the
// bar, so a keyboard Copy toggled instead. Now two sibling buttons, no key handler on the bar.
test('the bar is two real buttons, and each does its own thing', () => {
  const html = fs.readFileSync(path.join(__dirname, 'index.html'), 'utf8');
  const open = html.match(/<div id="pinned"[^>]*>/)[0];
  assert.doesNotMatch(open, /role=|tabindex=/, 'the bar itself is not a button');
  const bar = html.slice(html.indexOf(open), html.indexOf('</div>', html.indexOf('pin-copy')));
  assert.match(bar, /<button class="pin-toggle"[^>]*aria-expanded="false"/);
  assert.match(bar, /<button class="pin-copy"/);

  const h = harness({ok: true});
  const c = cases[0];
  h.api.setupPin();
  h.api.setPin('%5', {agent: 'Codex'}, 'term', c.prompts);
  h.api.renderPane(c.text, c.cols);
  const pin = h.node('pinned');
  assert.equal(pin.keydown, undefined, 'no key handler on the bar to swallow the buttons\' keys');
  const toggle = pin.querySelector('.pin-toggle');
  const copy = pin.querySelector('.pin-copy');
  let stopped = 0;
  const ev = {stopPropagation() { stopped++; }};
  copy.click(ev);
  assert.deepEqual(h.copied, [c.want], 'Copy copies the whole prompt');
  assert.equal(pin.classList.contains('open'), false, 'and does not open the bar');
  assert.equal(stopped, 1);
  toggle.click(ev);
  assert.equal(pin.classList.contains('open'), true);
  assert.equal(toggle.attrs['aria-expanded'], 'true');
  pin.click({});
  assert.equal(pin.classList.contains('open'), false, 'a click on the text toggles too');
  assert.equal(toggle.attrs['aria-expanded'], 'false');
});

// #1290 W2 + UCP-002: #pinned stacks in flex flow without a 49px inline offset, and refits xterm when resized.
test('a taller bar refits the terminal in flex flow without inline top offsets', () => {
  const h = harness({ok: true});
  let fits = 0;
  h.api.setFit(() => { fits++; });
  const c = cases[0];
  h.api.setupPin();
  h.api.setPin('%5', {agent: 'Codex'}, 'term', c.prompts);
  h.api.renderPane(c.text, c.cols);
  assert.equal(h.node('term').style.top, undefined);
  assert.equal(fits, 1);
  assert.equal(h.context.__observed, h.node('pinned'), 'the bar is watched for size changes');
  h.node('pinned').offsetHeight = 58; // two lines after the window narrowed
  h.context.__resized();
  assert.equal(h.node('term').style.top, undefined);
  assert.equal(fits, 2);
});

test('the log is asked again only with the ETag it last gave', async () => {
  const c = cases[0];
  const h = harness({ok: true, headers: {get: k => (k === 'ETag' ? 'W/"t1"' : null)}, json: async () => []});
  h.api.setPin('%5', {agent: 'Codex'}, 'term', []);
  h.api.renderPane(c.text, c.cols);
  await new Promise(resolve => setImmediate(resolve));
  await new Promise(resolve => setImmediate(resolve));
  h.api.agePin();
  h.api.renderPane(c.text, c.cols);
  const asks = h.requests.filter(r => r.url.includes('/api/transcript'));
  assert.equal(asks.length, 2);
  assert.equal(asks[1].options.headers['If-None-Match'], 'W/"t1"');
});

// A send the page could not complete keeps what the reader wrote, and says why: a 403
// and a network failure both used to clear the box with no note (%12, 2026-10-06). A
// failure is never re-sent by itself, and a newer draft is never overwritten.
test('a refused or unanswered send keeps the text and says why, without resending', async () => {
  for (const [what, reply] of [['403', {ok: false, status: 403, json: async () => ({error: 'forbidden'})}], ['network', null]]) {
    const h = harness(reply || {ok: true});
    if (!reply) h.context.fetch = async (url, options) => { h.requests.push({url, options}); throw new TypeError('Failed to fetch'); };
    const c = h.api.makeComposer(() => '%21', () => {}, false);
    c.input.value = 'synthetic draft';
    composerNode(c, 'cx-send').onclick({stopPropagation() {}});
    await new Promise(resolve => setImmediate(resolve));
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(c.input.value, 'synthetic draft', what + ': the text is back in the box');
    assert.equal(composerNode(c, 'cx-note').hidden, false, what + ': a note says why');
    assert.match(composerNode(c, 'cx-note').textContent, what === '403' ? /Not sent/ : /Delivery unconfirmed/);
    assert.equal(h.requests.filter(r => String(r.url).endsWith('/api/send')).length, 1, what + ': sent once, never again by itself');
  }
  // A newer draft is not overwritten.
  const h = harness({ok: true});
  h.context.fetch = async () => { throw new TypeError('Failed to fetch'); };
  const c = h.api.makeComposer(() => '%21', () => {}, false);
  c.input.value = 'first';
  composerNode(c, 'cx-send').onclick({stopPropagation() {}});
  c.input.value = 'typed meanwhile';
  await new Promise(resolve => setImmediate(resolve));
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(c.input.value, 'typed meanwhile');
});

// A waiting pane with no numbered choices gets no number buttons. The bar drew
// 1 Yes / 2 Always / 3 No for an empty list and a click typed that digit into an open
// question (2026-10-06 audit, %12): only choices the server parsed are clickable.
test('no parsed choices, no number buttons', () => {
  const h = harness({ok: true});
  h.api.setPin('%7', {agent: 'Claude Code', status: 'waiting'}, 'term', []);
  h.api.renderReply([]);
  const box = h.node('reply-opts');
  assert.equal(box.children.filter(c => typeof c.onclick === 'function').length, 0, 'nothing to click');
  assert.match(box.children.map(c => c.textContent).join(' '), /No reply options/);
  assert.doesNotMatch(box.children.map(c => c.textContent).join(' '), /Yes|Always/);

  h.api.renderReply([{n: 1, label: 'Use a.txt'}, {n: 2, label: 'Use b.txt'}]);
  assert.deepEqual(box.children.map(c => c.textContent), ['1 Use a.txt', '2 Use b.txt'], 'parsed choices are what is shown');

  h.api.setOpts([]);
  const card = h.api.approvalCard();
  const text = JSON.stringify(card.children.map(c => c.textContent || (c.children || []).map(x => x.textContent).join(' ')));
  assert.doesNotMatch(text, /approval/, 'waiting is not always an approval');
  assert.match(text, /Current terminal screen/);
  assert.doesNotMatch(text, /switch to Terminal/);
});

// Choices that were shown go away when the next options request fails, as they do when it
// answers empty: the old ones stayed live and a click still sent a digit (%12's
// re-verification of #1385, a network failure after 4/7 were shown).
test('a failed options request clears the choices it had shown', async () => {
  let fail = false;
  const h = harness({ok: true});
  h.context.fetch = async () => {
    if (fail) throw new Error('network down');
    return {ok: true, json: async () => ({options: [{n: 4, label: 'Four'}, {n: 7, label: 'Seven'}]})};
  };
  h.api.setPin('%7', {agent: 'Claude Code', status: 'waiting'}, 'term', []);
  h.api.setPaneShown();
  h.api.pollOptions();
  await new Promise(resolve => setImmediate(resolve));
  await new Promise(resolve => setImmediate(resolve));
  const box = h.node('reply-opts');
  assert.deepEqual(box.children.map(c => c.textContent), ['4 Four', '7 Seven']);
  fail = true;
  h.api.pollOptions();
  await new Promise(resolve => setImmediate(resolve));
  await new Promise(resolve => setImmediate(resolve));
  assert.doesNotMatch(box.children.map(c => c.textContent).join(' '), /Four|Seven/, 'the old choices are gone');
  assert.match(box.children.map(c => c.textContent).join(' '), /No reply options/);
});


test('desktop work conversations have a distinct group and saved follow badge', () => {
 for (const [lang,label,only,followed] of [['en-US','EXTERNAL CONVERSATIONS','Status only','HQ following'],['zh-CN','外部会话','仅显示状态','HQ 跟进中']]) {
  const h=harness({ok:true},lang);
  const a={source:'native',client:'chatgpt_desktop',session_id:'desk',agent:'Codex',status:'working',task:'Crash investigation',follow:{hq:false,revision:0}};
  h.api.renderRadar([a]);
  assert.match(textOf(h.node('radar')),new RegExp(label));
  assert.match(textOf(h.node('radar')),new RegExp(only));
  h.api.renderRadar([{...a,follow:{hq:true,revision:1}}]);
  assert.match(textOf(h.node('radar')),new RegExp(followed));
 }
});

for (const [language, name] of [['en-US', 'All panes'], ['zh-CN', '所有窗格']]) {
  test(`pane browser icon retains its accessible name and SVG in ${language}`, () => {
    const h = harness({}, language);
    h.node('panes-btn').innerHTML = '<svg aria-hidden="true"></svg>';
    h.api.labelChrome();
    assert.equal(h.node('panes-btn').title, name);
    assert.equal(h.node('panes-btn').attrs['aria-label'], name);
    assert.match(h.node('panes-btn').innerHTML, /<svg/);
  });
}


for (const [language, chat, terminal] of [['en-US', 'Chat', 'Terminal'], ['zh-CN', '对话', '终端']]) {
  test(`conversation controls match app order and omit Chat for shell panes in ${language}`, () => {
    const h = harness({}, language);
    const a = {pane_id: '%7', agent: 'Codex', status: 'idle', session: 'demo'};
    h.api.addTile(a);
    const tile = h.node('board').children[0];
    const tabs = tile.children[0].children.find(x => x.className === 'tile-controls').children.find(x => x.className === 'tile-modes');
    assert.deepEqual(tabs.children.map(x => x.textContent), [chat, terminal]);
    h.api.addTile({...a, pane_id: '%8', agent: ''});
    const shell = h.node('board').children[1];
    const shellTabs = shell.children[0].children.find(x => x.className === 'tile-controls').children.find(x => x.className === 'tile-modes');
    assert.deepEqual(shellTabs.children.map(x => x.textContent), [terminal]);
  });
}

test('opening a shell hides Chat without overwriting the saved agent layout', () => {
  const h = harness({}, 'en-US', {'gtmux.paneMode': 'chat'});
  h.api.openAgent({pane_id: '%7', agent: '', status: 'running'});
  assert.equal(h.node('mode').hidden, true);
  assert.deepEqual(JSON.parse(JSON.stringify(h.api.modes())), {selected: 'term', preferred: 'chat'});
  h.api.openAgent({pane_id: '%8', agent: 'Codex', status: 'idle'});
  assert.equal(h.node('mode').hidden, false);
  assert.equal(h.api.modes().selected, 'chat');
});


test('a plain pane keeps its roster label when opened in focus', () => {
  const h = harness({}, 'en-US');
  const a = h.api.paneToAgent({pane_id: '%8', tier: 'plain', session: 'demo', win_name: 'work shell', command: 'zsh', cwd: '/tmp/work'});
  h.api.openAgent(a);
  assert.equal(h.node('title').textContent, 'work shell');
  assert.doesNotMatch(h.node('sub').textContent, /^ · /);
});


test('focus HTML preserves Chat before Terminal alongside the real tile controls', () => {
  const html = fs.readFileSync(path.join(__dirname, 'index.html'), 'utf8');
  const controls = html.match(/<div id="mode"[^>]*>([\s\S]*?)<\/div>/)[1];
  assert.deepEqual([...controls.matchAll(/data-mode="([^"]+)"/g)].map(m => m[1]), ['chat', 'term']);
});

for (const [language, names] of [['en-US', ['needs attention', 'working', 'idle', 'idle']], ['zh-CN', ['待处理', '运行中', '空闲', '空闲']]]) {
  test(`pane status accessible names match shared labels in ${language}`, () => {
    const h = harness({}, language);
    const statuses = ['waiting', 'working', 'idle', 'running'];
    h.api.setAgents(statuses.map((status, i) => ({pane_id: `%${i}`, status})));
    h.api.setPanes(statuses.map((_, i) => ({pane_id: `%${i}`, tier: 'agent', session: 'fixture', command: 'codex'})));
    h.api.renderPanes();
    assert.deepEqual(allNodes(h.node('panes-list')).filter(n => n.className === 'pb-status').map(n => n.attrs['aria-label']), names);
  });
}

function descendants(el) { return [el, ...(el.children || []).flatMap(descendants)]; }
test('both Chat surfaces render user markdown without altering transcript or executing HTML', () => {
  const h = harness({});
  h.context.window.innerWidth = 400;
  const prompt = '# Heading\n\n**Bold**\n\n- Item\n\n```sh\necho hello\n```\n\n<script>alert(1)</script>';
  const turns = [{prompt, response: '', time: ''}];
  h.api.drawChat(turns);
  const tile = {body: h.node('tile-body')};
  h.api.renderTileChat(tile, turns);
  for (const root of [h.node('chat'), tile.body]) {
    const bubble = descendants(root).find(n => n.className === 'ububble');
    const nodes = descendants(bubble);
    assert.ok(nodes.some(n => n.tagName === 'strong' && descendants(n).map(child => child.textContent).join('') === 'Bold'));
    assert.ok(nodes.some(n => n.tagName === 'pre' && descendants(n).filter(child=>child.tagName==='span').map(child=>child.textContent).join('') === 'echo hello'));
    assert.ok(nodes.some(n => n.tagName === 'ul'));
    assert.ok(!nodes.some(n => n.tagName === 'script'));
  }
  assert.equal(turns[0].prompt, prompt);
});
test('nested Markdown links retain their destination and emphasis in the composed DOM', () => {
  const h=harness({});
  const root=h.api.mdRender('**[Read](https://example.test/report)** and [**Details**](https://example.test/details)');
  const nodes=descendants(root), strong=nodes.filter(n=>n.tagName==='strong');
  assert.equal(strong.length,2);
  assert.ok(descendants(strong[0]).some(n=>n.href==='https://example.test/report'));
  const link=nodes.find(n=>n.href==='https://example.test/details');
  assert.ok(descendants(link).some(n=>n.tagName==='strong'));
  assert.equal(nodes.filter(n=>n.href).length,2);
});
test('markdown links only allow web and email destinations', () => {
  const h = harness({});
  const nodes = descendants(h.api.mdRender('[bad](javascript:alert) [local](file:///tmp/a) [ok](https://example.org)'));
  assert.deepEqual(nodes.filter(n => n.href).map(n => n.href), ['https://example.org']);
});

test('MWU-005 markdown explicit links reject credentialed HTTP(S) URLs and malformed schemes while keeping valid links', () => {
  const h = harness({});
  const longValid = 'https://example.org/' + 'x'.repeat(5000);
  const root = h.api.mdRender([
    '[secret](https://user:pass@example.org/private)',
    '[user-only](https://alice@example.org/profile)',
    '[pass-only](http://:pw@localhost:8080/admin)',
    '[angle-cred](<https://user:pass@example.org/p>)',
    '[bad-mail](mailto:not-an-email)',
    '[at-in-path](https://example.org/user@name?k=a@b)',
    '[local-port](http://localhost:8080/status)',
    '[valid-mail](mailto:ops@example.org)',
    `[long-ok](${longValid})`,
  ].join(' '));
  const nodes = descendants(root);
  const anchors = nodes.filter(n => n.tagName === 'a');
  assert.deepEqual(anchors.map(n => n.href), [
    'https://example.org/user@name?k=a@b',
    'http://localhost:8080/status',
    'mailto:ops@example.org',
    longValid,
  ]);
  for (const a of anchors) {
    assert.equal(a.target, '_blank');
    assert.equal(a.rel, 'noopener noreferrer');
  }
  const text = nodes.filter(n => n.tagName === 'text').map(n => n.textContent).join(' ');
  for (const label of ['secret', 'user-only', 'pass-only', 'angle-cred', 'bad-mail']) {
    assert.ok(text.includes(label), `rejected link label "${label}" must remain visible as plain text`);
  }
  assert.equal(nodes.some(n => n.href && /user:pass|alice@|:pw@/.test(n.href)), false);
});

test('CUA-003 web markdown recognizes autolinks and bare HTTP(S) URLs while preserving safety and preview boundaries', () => {
  const h = harness({});
  const install = 'https://builds.ccy.dev/install/ba9e2b4fae23e01d4184c814bbef4550247d4b1813f3cd49874a7c9c438e7518';
  const root = h.api.mdRender([
    `直接打开安装：<${install}>`,
    '详见（https://example.org/docs_(v2)?a=1&copy=2），或 **https://example.org/bold** 与 <mailto:ops@example.org>',
    '忽略 `https://code.example.org/v1` git+https://github.com/org/repo <https://...> <file:///tmp/a> <javascript:alert(1)>',
  ].join('\n\n'));
  const anchors = descendants(root).filter(n => n.tagName === 'a');
  assert.deepEqual(anchors.map(n => n.href), [
    install,
    'https://example.org/docs_(v2)?a=1&copy=2',
    'https://example.org/bold',
    'mailto:ops@example.org',
  ]);
  for (const a of anchors) {
    assert.equal(a.target, '_blank');
    assert.equal(a.rel, 'noopener noreferrer');
  }
  const text = descendants(root).filter(n => n.tagName === 'text').map(n => n.textContent).join('');
  assert.ok(!text.includes(`<${install}>`));
  assert.ok(text.includes('），或 '));

  // URL crossing the 8192-char mdPreview boundary keeps its full href rather than a sliced target.
  const prefixHref = 'https://example.org/' + 'p'.repeat(8155);
  const fullUrl = 'https://builds.ccy.dev/install/' + 'a'.repeat(64);
  const padded = `[p](${prefixHref}) ${fullUrl} tail`;
  assert.ok(padded.indexOf(fullUrl) < 8192 && padded.indexOf(fullUrl) + fullUrl.length > 8192);
  const preview = h.api.mdPreview(padded);
  const previewHrefs = descendants(preview).filter(n => n.href).map(n => n.href);
  assert.deepEqual(previewHrefs, [prefixHref, fullUrl]);
});

test('native rows are status-only on the workbench and cannot create a tile or focus', () => {
  const h = harness({});
  const native = {source: 'native', pane_id: '', agent: 'Codex', task: 'Desktop work', status: 'working'};
  const pane = {pane_id: '%9', agent: 'Codex', task: 'Terminal work', status: 'idle'};
  h.api.renderTree([native, pane]);
  const row = allNodes(h.node('tree')).find(n => n.classList.contains('native'));
  assert.equal(row.draggable, false);
  assert.equal(row.ondblclick, undefined);
  assert.match(descendants(row).map(n => n.textContent).join(' '), /Codex/);
  assert.equal(h.api.addTile(native), null);
  h.node('title').textContent = 'Unchanged';
  h.api.openAgent(native);
  assert.equal(h.node('title').textContent, 'Unchanged');
  // A stale native row with a misleading pane ID still cannot become a target.
  assert.equal(h.api.addTile({...native, pane_id: '%9'}), null);
  h.api.setWorkbenchAgents([native, pane]);
  h.api.renderCmdk('Desktop');
  assert.equal(h.node('cmdk-list').children.length, 1);
  assert.match(h.node('cmdk-list').children[0].textContent, /no pane matches/);
  assert.equal(h.requests.filter(r => !r.url.includes('/api/icon')).length, 0);
});

test('previous and next pane navigation skips native sessions', () => {
  const h = harness({});
  const a = {pane_id: '%1', agent: 'Codex', task: 'First'};
  const b = {pane_id: '%2', agent: 'Codex', task: 'Second'};
  h.api.setAgents([a, {source: 'native', pane_id: '', agent: 'Codex'}, b]);
  h.api.setPin('%1', a, 'term', []);
  h.api.cyclePane(1);
  assert.equal(h.node('title').textContent, 'Second');
  h.api.cyclePane(-1);
  assert.equal(h.node('title').textContent, 'First');
});

test('cycling focused panes preserves the workbench return destination', () => {
  const h = harness({});
  const a = {pane_id: '%1', agent: 'Codex'}, b = {pane_id: '%2', agent: 'Codex'};
  h.api.setAgents([a, b]);
  h.api.show('workbench'); h.api.openAgent(a);
  assert.equal(h.api.focusOrigin(), true);
  h.api.cyclePane(1);
  assert.equal(h.api.focusOrigin(), true);
  h.api.show('radar'); h.api.openAgent(b);
  assert.equal(h.api.focusOrigin(), false);
});

test('IME confirmation and Return preserve the draft; modified Enter sends once', async () => {
  const h = harness({ok: true, json: async () => ({})});
  const c = h.api.makeComposer(() => '%21', () => {}, false);
  c.input.value = '中文候选词';
  for (const key of [{}, {isComposing: true}, {keyCode: 229}, {shiftKey: true}, {altKey: true}]) {
    let prevented = false;
    c.input.keydown({key: 'Enter', ...key, preventDefault() {prevented = true;}, stopPropagation() {}});
    assert.equal(prevented, false);
    assert.equal(c.input.value, '中文候选词');
    assert.equal(h.requests.length, 0);
  }
  c.input.keydown({key: 'Enter', ctrlKey: true, preventDefault() {}, stopPropagation() {}});
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(h.requests.length, 1);
  assert.equal(JSON.parse(h.requests[0].options.body).text, '中文候选词');
});

function deferred() {
  let resolve, reject;
  const promise = new Promise((res, rej) => {resolve = res; reject = rej;});
  return {promise, resolve, reject};
}
const flush = () => new Promise(resolve => setImmediate(resolve));

for (const status of [200, 401]) {
  test(`a delayed terminal ${status} response cannot affect another pane`, async () => {
    const h = harness({});
    const response = deferred();
    h.context.fetch = () => response.promise;
    h.api.setPin('%1', {agent: 'Codex'}, 'term', []); h.api.show('pane');
    h.api.pollPane();
    h.api.setPin('%2', {agent: 'Codex'}, 'term', []); h.api.show('pane');
    response.resolve({status, ok: status === 200, json: async () => ({text: 'old pane', cols: 80})});
    await flush();
    assert.deepEqual(Array.from(h.api.written()), []);
    assert.equal(h.node('pane').hidden, false);
    assert.equal(h.node('gate').hidden, true);
  });
}

test('returning to the same pane and mode still discards its previous request', async () => {
  const h = harness({}); const response = deferred();
  h.context.fetch = () => response.promise;
  h.api.setPin('%1', {agent: 'Codex'}, 'term', []); h.api.show('pane'); h.api.pollPane();
  h.api.show('chat'); h.api.show('pane');
  response.resolve({ok: true, json: async () => ({text: 'old terminal'})});
  await flush();
  assert.deepEqual(Array.from(h.api.written()), []);
});

test('slow reads coalesce and a later completed read replaces them', async () => {
  const h = harness({}); const first = deferred(), second = deferred(), roster = deferred(); let n = 0, rosterReads = 0, draws = 0;
  h.api.onDraw(() => draws++);
  // WHS-005: the roster and capture are separate, coalesced production lanes.
  h.context.fetch = url => url.includes('/api/agents') ? (rosterReads++, roster.promise) : (++n === 1 ? first : second).promise;
  h.api.setPin('%1', {pane_id: '%1', agent: 'Claude Code'}, 'term', []); h.api.show('pane');
  h.api.pollPane(); h.api.pollPane(); assert.equal(n, 1); assert.equal(rosterReads, 1);
  roster.resolve({ok: true, json: async () => [{pane_id: '%1', agent: 'Claude Code', status: 'waiting'}]}); await flush();
  assert.equal(h.node('bar').dataset.sessionState, 'waiting');
  assert.equal(draws, 0, 'roster completion cannot draw hidden Chat');
  assert.deepEqual(Array.from(h.api.written()), [], 'roster completion cannot write terminal text');
  first.resolve({ok: true, json: async () => ({text: 'first'})}); await flush();
  assert.deepEqual(Array.from(h.api.written()), ['first']);
  h.api.pollPane(); second.resolve({ok: true, json: async () => ({text: 'second'})}); await flush();
  assert.deepEqual(Array.from(h.api.written()), ['first', 'second']);
  const old = deferred(), newer = deferred(); n = 0;
  h.context.fetch = url => url.includes('/api/agents') ? roster.promise : (++n === 1 ? old : newer).promise;
  h.api.pollPane(); h.api.show('chat'); h.api.show('pane'); h.api.pollPane();
  newer.resolve({ok: true, json: async () => ({text: 'newest'})}); await flush();
  old.resolve({ok: true, json: async () => ({text: 'outdated'})}); await flush();
  assert.deepEqual(Array.from(h.api.written()), ['first', 'second', 'newest']);

  const lateRoster = deferred();
  h.context.fetch = url => url.includes('/api/agents') ? lateRoster.promise : newer.promise;
  h.api.pollPane(); h.api.show('radar');
  lateRoster.resolve({ok: true, json: async () => [{pane_id: '%1', agent: 'Claude Code', status: 'idle', error: true}]});
  await flush();
  assert.equal(h.node('bar').dataset.sessionState, undefined);
  assert.equal(h.node('session-state').hidden, true);
});

test('a delayed transcript body cannot replace the new pane conversation', async () => {
  const h = harness({}); const body = deferred();
  h.context.fetch = async () => ({ok: true, json: () => body.promise});
  h.api.setPin('%1', {agent: 'Codex'}, 'chat', []); h.api.show('chat'); h.api.pollChat();
  await flush(); // Response headers have arrived; its body is still in flight.
  h.api.setPin('%2', {agent: 'Codex'}, 'chat', []); h.api.show('chat');
  h.api.renderChat([{prompt: 'new pane'}]);
  body.resolve([{prompt: 'old pane'}]); await flush();
  assert.equal(h.api.turns()[0].prompt, 'new pane');
});

test('chat refreshes step details and segment text without a turn/count change', () => {
  const h = harness({}); let draws = 0; h.api.onDraw(() => draws++);
  const turns = [{prompt: 'task', response: 'reply', segments: [{text: 'draft', steps: [{title: 'Read', detail: 'initial'}]}]}];
  h.api.renderChat(turns); h.api.renderChat(turns);
  assert.equal(draws, 1, 'identical polls should not disturb reading');
  turns[0].segments[0].steps[0].detail = 'finished'; h.api.renderChat(turns);
  assert.equal(draws, 2);
  turns[0].segments[0].text = 'updated'; h.api.renderChat(turns);
  assert.equal(draws, 3);
});

test('tile chat refreshes segments even when prompt and response stay unchanged', async () => {
  const turns = [{prompt: 'task', response: 'reply', segments: [{text: 'initial'}]}];
  const h = harness({ok: true, headers: {get: () => null}, json: async () => turns});
  h.api.workbench().on = true;
  const t = {id: '%1', agent: {pane_id: '%1', agent: 'Codex'}, mode: 'chat', readEpoch: 1, body: h.node('tile-body')};
  h.api.tilePollChat(t); await flush();
  assert.match(descendants(t.body).map(n => n.textContent).join(' '), /initial/);
  turns[0].segments[0].text = 'updated'; h.api.tilePollChat(t); await flush();
  assert.match(descendants(t.body).map(n => n.textContent).join(' '), /updated/);
});

test('revocation clears focus and capability chrome and allows a fresh code', async () => {
  const h = harness({ok: true, json: async () => ({token: 'device-token'})});
  await submit(h, 'TEST-1234');
  assert.equal(h.node('gate-code-go').disabled, false);
  h.node('title').textContent = 'Old task'; h.node('sub').textContent = 'Old pane';
  h.api.gate('expired');
  for (const id of ['cap', 'identity', 'wb-identity', 'guest-scope', 'focus-nav', 'focus-ctl', 'settings', 'cmdk', 'wb-preset-menu']) {
    assert.equal(h.node(id).hidden, true, id);
  }
  assert.equal(h.node('title').textContent, 'gtmux');
  assert.equal(h.node('sub').textContent, '');
  assert.equal(h.node('gate-code-go').disabled, false);
  await submit(h, 'NEXT-1234');
  assert.equal(h.requests.length, 2);
});

test('revocation disposes cached tiles while retaining layout for scoped restoration', () => {
  const h = harness({}); let disposed = 0;
  const t = {id: '%9', x: 10, y: 20, w: 300, h: 200, mode: 'chat', timer: 5,
    term: {dispose() {disposed++;}}, el: h.node('old-tile')};
  h.api.setTiles([t]);
  h.api.gate('expired');
  assert.equal(disposed, 1);
  assert.equal(t.removed, true);
  assert.equal(t.el.removed, true);
  assert.equal(h.api.workbench().tiles.length, 0);
  assert.equal(h.api.workbench().saved[0].id, '%9');
  assert.equal(h.api.workbench().saved[0].mode, 'chat');
});

test('a late roster authorization failure cannot replace a focused view with a gate', async () => {
  const h = harness({}); const response = deferred();
  h.context.fetch = () => response.promise;
  h.api.show('radar'); h.api.pollRadar();
  h.api.setPin('%1', {agent: 'Codex'}, 'term', []); h.api.show('pane');
  response.resolve({status: 401, ok: false}); await flush();
  assert.equal(h.node('pane').hidden, false);
  assert.equal(h.node('gate').hidden, true);
});

test('a late tile transcript cannot repaint a removed tile or a later mode instance', async () => {
  for (const removed of [false, true]) {
    const h = harness({}); const response = deferred();
    h.context.fetch = () => response.promise;
    const t = {id: '%1', mode: 'chat', readEpoch: 1, body: h.node('tile-body')};
    h.api.tilePollChat(t);
    if (removed) t.removed = true; else t.readEpoch++;
    response.resolve({ok: true, json: async () => [{prompt: 'outdated'}]}); await flush();
    assert.equal(t.body.children.length, 0);
  }
});

test('radar polls coalesce slow reads; a view change aborts the old scope', async () => {
  const h = harness({}); const pending = deferred(); const signals = [];
  h.context.fetch = (_url, opts) => {signals.push(opts.signal); return pending.promise;};
  h.api.show('radar');
  for (let i = 0; i < 8; i++) h.api.pollRadar();
  assert.equal(signals.length, 1);
  h.api.show('pane'); assert.equal(signals[0].aborted, true);
  h.api.show('radar'); h.api.pollRadar(); assert.equal(signals.length, 2);
  pending.resolve({ok: true, json: async () => []}); await flush();
  h.api.cancelReads();
});

test('read deadline releases its slot even when the transport ignores abort', async () => {
  const h = harness({}); const old = deferred(); const applied = [];
  let signal, timedOut = 0, calls = 0;
  h.api.runRead('fixture', s => {calls++; signal = s; return old.promise.then(value => {if (!s.aborted) applied.push(value);});}, 10, () => timedOut++);
  h.api.runRead('fixture', () => {calls++;}, 10);
  assert.equal(calls, 1);
  await new Promise(resolve => setTimeout(resolve, 25));
  assert.equal(signal.aborted, true); assert.equal(timedOut, 1);
  h.api.runRead('fixture', () => {calls++; applied.push('new'); return Promise.resolve();});
  old.resolve('old'); await flush();
  assert.equal(calls, 2); assert.deepEqual(applied, ['new']);
  h.api.cancelReads();
});

test('busy delivery feedback expires without an idle transition and never dismisses a later failure', async () => {
  for (const language of ['en-US', 'zh-CN']) {
    const reply = {ok: true, json: async () => ({})};
    const h = harness(reply, language);
    const timers = new Map(); let next = 0;
    h.context.setTimeout = (fn, ms) => { const id = ++next; timers.set(id, {fn, ms}); return id; };
    h.context.clearTimeout = id => timers.delete(id);
    h.api.setAgents([{pane_id: '%21', status: 'working'}]);
    const c = h.api.makeComposer(() => '%21', () => {}, false);
    const send = () => composerNode(c, 'cx-send').onclick({stopPropagation() {}});
    c.input.value = 'Please check'; send();
    await new Promise(resolve => setImmediate(resolve));
    const note = composerNode(c, 'cx-note');
    assert.equal(note.hidden, false);
    assert.match(note.textContent, language === 'zh-CN' ? /已发送到终端/ : /Sent to terminal/);
    const expiry = [...timers.values()].find(t => t.ms === 6000);
    assert.ok(expiry); expiry.fn();
    assert.equal(note.hidden, true);
    c.input.value = 'Try again'; send();
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(note.hidden, false);
    Object.assign(reply, {ok: false, status: 409, json: async () => ({error: 'pane has a draft'})});
    c.input.value = 'Do not lose this'; send();
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(note.textContent, 'pane has a draft');
    assert.equal(note.hidden, false);
    assert.equal([...timers.values()].some(t => t.ms === 6000), false);
    assert.equal(c.input.value, 'Do not lose this');
  }
});


test('DSH external history has scoped requests, read-only chrome and independent grants', async () => {
 const reply={ok:true,status:200,headers:{get:()=>null},json:async()=>[{prompt:'Public prompt',response:'Public reply'}]};
 const h=harness(reply);h.node('workbench').hidden=true;
 const a={agent:'DeepSeek Harness',source:'native',session_id:'dsh-one',home_id:'dsh-home',current_client:'unconfirmed',can_read_conversation:true,status:'working'};
 h.api.openConversation(a);await new Promise(r=>setImmediate(r));
 assert.ok(h.requests.some(r=>r.url.endsWith('/api/session/transcript?session_id=dsh-one&home_id=dsh-home&context=1')));
 assert.ok(h.requests.every(r=>!r.url.includes('/api/pane?')&&!r.url.includes('/api/send')));
 assert.equal(h.node('mode').hidden,false);assert.equal(h.api.turns()[0].response,'Public reply');
 h.api.setMode('term');assert.equal(h.api.modes().selected,'chat');
 h.api.setExternalSettings({hq:false,notify:false,knowledge:false,revision:0});
 const inputs=h.api.conversationControls().children.filter(c=>c.tagName==='label').map(c=>c.children[0]);
 assert.deepEqual(inputs.map(i=>i.disabled),[false,true,true]);
 h.api.setExternalSettings({hq:true,notify:false,knowledge:false,revision:1});
 const enabled=h.api.conversationControls().children.filter(c=>c.tagName==='label').map(c=>c.children[0]);
 assert.deepEqual(enabled.map(i=>i.checked),[true,false,false]);h.api.cancelReads();
});

test('a late external conversation cannot repaint another home or a closed reader', async () => {
 const h=harness({ok:true,status:200,json:async()=>({hq:false,notify:false,knowledge:false,revision:0})});
 let resolveOld;const old=new Promise(r=>{resolveOld=r;});
 h.context.fetch=(url)=>url.includes('/session/transcript')?old:Promise.resolve({ok:true,status:200,json:async()=>({hq:false,notify:false,knowledge:false,revision:0})});
 const a={agent:'DeepSeek Harness',source:'native',session_id:'same',home_id:'old',current_client:'unconfirmed',can_read_conversation:true};
 h.api.openConversation(a);h.api.show('radar');
 resolveOld({ok:true,status:200,headers:{get:()=>null},json:async()=>[{prompt:'OLD PRIVATE'}]});
 await new Promise(r=>setImmediate(r));assert.equal(h.api.turns().length,0);h.api.cancelReads();
});


test('external reader retries a failed body without accepting its validator', async () => {
 const reply={ok:true,status:200,headers:{get:()=> 'W/"unread"'},json:async()=>{throw new Error('torn body');}};
 const h=harness(reply);h.api.openConversation({agent:'DeepSeek Harness',source:'native',session_id:'dsh-one',home_id:'home',can_read_conversation:true});
 await new Promise(r=>setImmediate(r));
 reply.json=async()=>[];h.api.pollConversation();await new Promise(r=>setImmediate(r));
 const reads=h.requests.filter(r=>r.url.includes('/session/transcript'));
 assert.equal(reads.length,2);assert.equal(reads[1].options.headers['If-None-Match'],undefined);h.api.cancelReads();
});


test('native host presentation retains uncertainty and read-only routing in both languages', async () => {
 for (const language of ['en-US', 'zh-CN']) {
  const h=harness({ok:true,status:200,headers:{get:()=>null},json:async()=>[]},language);
  const a={agent:'Codex',source:'native',session_id:'sample',current_client:'unconfirmed',can_read_conversation:true,launch_host:{name:'sample-client',kind:'process',observed_at:1700000000}};
  assert.equal(h.api.nativeSourceLabel(a),'Codex · sample-client');
  assert.match(h.api.nativeEvidenceLabel(a),language==='en-US'?/observed.*Current input client unconfirmed/:/记录于.*当前输入客户端未确认/);
  assert.match(h.api.nativeSourceLabel({...a,launch_host:null}),language==='en-US'?/External session/:/外部会话/);
  h.api.openConversation(a);await new Promise(r=>setImmediate(r));
  assert.ok(h.api.conversationControls().children.some(c=>c.textContent.includes('sample-client')));
  assert.ok(h.requests.every(r=>!r.url.includes('/api/send')&&!r.url.includes('/api/pane?')));h.api.cancelReads();
 }
});

for (const [language, idleLabel] of [['en-US', 'IDLE'], ['zh-CN', '空闲']]) {
  test(`neutral and completed agents share the existing quiet group in ${language}`, () => {
    const h = harness({}, language);
    const neutral = {pane_id: '%4', source: 'tmux', agent: 'DeepSeek', status: 'running', since: 0};
    const done = {pane_id: '%5', source: 'tmux', agent: 'Codex', status: 'idle', since: 100};
    h.api.renderRadar([neutral, done]);
    const headers = allNodes(h.node('radar')).filter(n => (n.className || '').includes('section-toggle'));
    assert.equal(headers.length, 1);
    assert.equal(headers[0].children[0].textContent, idleLabel);
    assert.equal(headers[0].children[1].textContent, '2');
    assert.equal(allNodes(h.node('radar')).filter(n => n.className === 'row').length, 2);
    h.api.renderTree([neutral, done]);
    const groups = allNodes(h.node('tree')).filter(n => (n.className || '').includes('section-toggle'));
    assert.equal(groups.length, 1);
    assert.equal(groups[0].children[0].textContent, idleLabel);
    assert.equal(groups[0].children[1].textContent, '2');
    assert.equal(neutral.status, 'running');
    assert.equal(neutral.since, 0);
  });
}


test('single-pane input sync uses the composer created during focus setup', () => {
  const h = harness({ok: true});
  const visibility = [];
  h.context.window.GtmuxTerminalKeys = {create: () => ({button: {}, notice: {}, sync: visible => visibility.push(visible)})};
  h.api.setupFocus();
  assert.doesNotThrow(() => h.api.updateInputBar());
  assert.ok(visibility.length > 0 && visibility.every(v => v === false));
});

test('activity counts repeated tools and renders ordered plain-text details', () => {
  const h = harness({ok:true});
  const steps = [{title:'js',detail:'Inspect narrow layout'}, {title:'js',detail:'<img src=x onerror=alert(1)>'}, {title:'wait'}];
  let toggled = 0;
  const closed = h.api.toolStepsEl(steps, false, () => toggled++);
  const toggle = closed.children[0];
  assert.equal(toggle.attrs['aria-expanded'], 'false');
  assert.equal(toggle.children[0].children[1].textContent, 'Run code, Wait');
  assert.equal(toggle.children[0].children[2].textContent, '3 calls');
  assert.equal(toggle.children.length, 1, 'one summary line without a duplicate tool tally');
  assert.equal(closed.children.length, 1);
  toggle.onclick(); assert.equal(toggled, 1);
  const open = h.api.toolStepsEl(steps, true, () => {});
  assert.equal(open.children[0].attrs['aria-expanded'], 'true');
  assert.equal(open.children[0].children[0].children[1].textContent, 'Run code, Wait');
  const list = open.children[1];
  assert.equal(list.tagName, 'ol');
  assert.ok(list.children.every(row => row.children[0].tagName === 'div'), 'summary-only calls have no empty inspector');
  const detail = list.children[1].children[0].children[0].children[1].children[1];
  assert.equal(detail.textContent, steps[1].detail);
  assert.equal(detail.html, undefined, 'arguments must not become HTML');
  assert.equal(list.children[2].children[0].children[0].children[1].children[0].textContent, 'Wait');
});

// Page shortcuts must not cancel browser copy, IME, or a focused control's action.
test('focused radar buttons keep Enter even when a different row is selected', () => {
  const h = harness({ok: true});
  h.api.show('radar');
  const row = h.node('fixture-row');
  row.scrollIntoView = () => {};
  h.node('radar').querySelectorAll = () => [row];
  h.node('cmdk').hidden = true;
  h.api.setupKeyboard();
  const keydown = h.documentHandlers.get('keydown');
  keydown({key: 'ArrowDown', target: {tagName: 'BODY'}, preventDefault() {}});
  let prevented = false;
  keydown({key: 'Enter', target: {tagName: 'BUTTON', closest: () => ({})}, preventDefault() {prevented = true;}});
  assert.equal(prevented, false, 'the focused button owns Enter');
  assert.equal(row.clicked, undefined, 'do not open the selected radar row');
});

test('chat shortcuts leave modified keys, composition and interactive targets alone', () => {
  const h = harness({ok: true});
  h.api.show('chat');
  let redraws = 0;
  h.api.onDraw(() => redraws++);
  h.node('cmdk').hidden = true;
  h.api.setupKeyboard();
  const keydown = h.documentHandlers.get('keydown');
  const body = {tagName: 'BODY'};
  for (const extra of [
    {metaKey: true}, {ctrlKey: true}, {altKey: true}, {isComposing: true}, {defaultPrevented: true},
    {target: {tagName: 'SPAN', closest: () => ({})}},
    {target: {tagName: 'TEXTAREA'}},
  ]) {
    let prevented = false;
    keydown({key: 'c', target: body, ...extra, preventDefault() {prevented = true;}});
    assert.equal(prevented, false, JSON.stringify(extra));
  }
  assert.equal(redraws, 0, 'copy and editing must not collapse the conversation');
  let prevented = false;
  keydown({key: 'c', target: body, preventDefault() {prevented = true;}});
  assert.equal(prevented, true);
  assert.equal(redraws, 1, 'plain c still folds chat steps');
});

test('the explicit workbench palette shortcut stays available without taking other combinations', () => {
  const h = harness({ok: true});
  h.api.show('workbench');
  h.node('cmdk').hidden = true;
  h.api.setupKeyboard();
  const keydown = h.documentHandlers.get('keydown');
  for (const combo of [{metaKey: true}, {ctrlKey: true}]) {
    let prevented = false;
    keydown({key: 'k', target: {tagName: 'BODY'}, ...combo, preventDefault() {prevented = true;}});
    assert.equal(prevented, true);
    assert.equal(h.node('cmdk').hidden, false);
    h.node('cmdk').hidden = true;
  }
  let prevented = false;
  keydown({key: 'k', target: {tagName: 'BODY'}, metaKey: true, shiftKey: true, preventDefault() {prevented = true;}});
  assert.equal(prevented, false, 'browser shortcuts with extra modifiers stay native');
  assert.equal(h.node('cmdk').hidden, true);
});


for (const failure of ['missing', 'reject', 'throw']) {
  test('copy uses its fallback when the Clipboard API is ' + failure, async () => {
    const h = harness({ok:true});
    let selected, removed, restored = 0;
    const active = {isConnected:true,selectionStart:2,selectionEnd:4,focus:()=>restored++,setSelectionRange:(a,b)=>assert.deepEqual([a,b],[2,4])};
    h.context.document.activeElement = active;
    h.context.document.body = {appendChild:n=>{selected=n;},removeChild:n=>{assert.equal(n,selected);removed=true;}};
    h.context.document.execCommand = cmd => {assert.equal(cmd,'copy');assert.equal(selected.value,'Original\nrecord');assert.equal(selected.selected,true);return true;};
    h.context.navigator.clipboard = failure === 'missing' ? undefined : {writeText:() => {if(failure==='throw')throw new Error('denied');return Promise.reject(new Error('denied'));}};
    assert.equal(await h.api.copyText('Original\nrecord'),true);
    assert.equal(removed,true);assert.equal(restored,1);
  });
}

test('clipboard failure never reports copied and repeated pending clicks are coalesced', async () => {
  const h=harness({ok:true});let resolve;
  h.context.navigator.clipboard.writeText=()=>new Promise(r=>resolve=r);
  const action=h.api.clipboardAction('Copy','⧉','record');const [button,status]=action.children;
  button.onclick({stopPropagation(){}});button.onclick({stopPropagation(){}});
  assert.equal(button.attrs['aria-busy'],'true');assert.equal(status.textContent,'');
  resolve();await new Promise(r=>setImmediate(r));assert.equal(status.textContent,'Copied');
  h.context.navigator.clipboard=undefined;
  h.context.document.body={appendChild(){},removeChild(){}};
  h.context.document.execCommand=()=>false;
  assert.equal(await h.api.copyText('record'),false);
  button.onclick({stopPropagation(){}});await new Promise(r=>setImmediate(r));
  assert.equal(status.textContent,'Copy failed');assert.equal(button.attrs['aria-busy'],'false');
});

test('a focused composer keeps a separate draft per pane and restores failures to their original pane', async () => {
  const h = harness({ok: true});
  let target = '%7', reject;
  h.context.fetch = () => new Promise((_, fail) => { reject = fail; });
  const c = h.api.makeComposer(() => target, () => {}, false);
  c.input.value = 'draft for seven';
  target = '%8'; c.sync();
  assert.equal(c.input.value, '');
  c.input.value = 'draft for eight';
  target = '%7'; c.sync();
  assert.equal(c.input.value, 'draft for seven');
  composerNode(c, 'cx-send').onclick({stopPropagation() {}});
  target = '%8'; c.sync();
  reject(new TypeError('Failed to fetch'));
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(c.input.value, 'draft for eight');
  target = '%7'; c.sync();
  assert.equal(c.input.value, 'draft for seven');
});

test('resetting a composer clears every pane draft and ignores a late send failure', async () => {
  const h = harness({ok: true});
  let target = '%7', fail;
  h.context.fetch = () => new Promise((_, reject) => { fail = reject; });
  const c = h.api.makeComposer(() => target, () => {}, false);
  c.input.value = 'private previous draft';
  target = '%8'; c.sync();
  c.input.value = 'private send';
  composerNode(c, 'cx-send').onclick({stopPropagation() {}});
  c.reset();
  fail(new TypeError('late failure'));
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(c.input.value, '');
  target = '%7'; c.sync();
  assert.equal(c.input.value, '');
});

test('live preview keeps up to 2,000 captured rows and removes terminal control sequences', () => {
  const h = harness({});
  const rows = Array.from({length: 2050}, (_, i) => 'line ' + i);
  assert.equal(h.api.liveTail(rows.join('\n') + '\n\n').text, rows.slice(-2000).join('\n'));
  assert.equal(h.api.liveTail('\u001b[32mCurrent output\u001b[0m\n\u001b]8;;https://example.com\u0007Link\u001b]8;;\u0007\n').text, 'Current output\nLink');
  assert.equal(h.api.liveTail('\n \n').text, '');
});

test('composer persists a scoped draft and isolates another credential on the same pane', () => {
  const h = harness({}); h.api.setCredential('first-owner');
  const c = h.api.makeComposer(() => '%21', () => {}, false);
  c.input.value = 'Private saved draft'; c.input.input(); h.api.flushComposer();
  const restored = harness({}, 'en-US', Object.fromEntries(h.saved)); restored.api.setCredential('first-owner');
  const next = restored.api.makeComposer(() => '%21', () => {}, false);
  assert.equal(next.input.value, 'Private saved draft');
  restored.api.setCredential('another-guest'); next.sync();
  assert.equal(next.input.value, '');
  next.input.value = 'Separate guest draft'; next.input.input(); restored.api.flushComposer();
  restored.api.gate('expired');
  assert.equal(Array.from(restored.saved.keys()).filter(k => k.startsWith('gtmux.compose:')).length, 0);
});

test('Return sends only after opting in; composition and repeated keys cannot double-submit', async () => {
  const h = harness({ok: true, json: async () => ({})}, 'en-US', {'gtmux.returnSends': '1'});
  const c = h.api.makeComposer(() => '%21', () => {}, false);
  c.input.value = 'One confirmed message';
  for (const key of [{isComposing: true}, {keyCode: 229}, {repeat: true}]) c.input.keydown({key: 'Enter', ...key, preventDefault() {}, stopPropagation() {}});
  assert.equal(h.requests.length, 0);
  c.input.keydown({key: 'Enter', preventDefault() {}, stopPropagation() {}});
  c.input.keydown({key: 'Enter', preventDefault() {}, stopPropagation() {}});
  await flush();
  assert.equal(h.requests.length, 1);
  assert.equal(JSON.parse(h.requests[0].options.body).text, 'One confirmed message');
});

test('pending prompts require a newly recorded occurrence, including identical messages without clocks', () => {
  const h = harness({}), original = [{prompt: 'same message', time: 'first'}];
  const echo = {text: 'same message', observed: h.api.promptObservations('same message', original), priorPending: 0};
  assert.equal(h.api.pendingPromptRecorded(echo, original), false);
  assert.equal(h.api.pendingPromptRecorded(echo, [...original, {prompt: 'same message', time: 'second'}]), true);
  const noClock = {text: ' same message\r\n', observed: h.api.promptObservations('same message', [{prompt: 'same message'}]), priorPending: 1};
  assert.equal(h.api.pendingPromptRecorded(noClock, [{prompt: 'same message'}, {prompt: 'same message'}]), false);
  assert.equal(h.api.pendingPromptRecorded(noClock, [{prompt: 'same message'}, {prompt: 'same message'}, {prompt: 'same message'}]), true);
});

test('an unchanged retry keeps its send id while a new acknowledged message gets a new id', async () => {
  const reply = {ok: false, status: 409, json: async () => ({error: 'pane has a draft'})};
  const h = harness(reply), c = h.api.makeComposer(() => '%21', () => {}, false);
  c.input.value = 'Same message'; composerNode(c, 'cx-send').onclick({stopPropagation() {}}); await flush();
  const first = JSON.parse(h.requests[0].options.body).send_id;
  composerNode(c, 'cx-send').onclick({stopPropagation() {}}); await flush();
  assert.equal(JSON.parse(h.requests[1].options.body).send_id, first);
  reply.ok = true; reply.status = 200;
  composerNode(c, 'cx-send').onclick({stopPropagation() {}}); await flush();
  c.input.value = 'Same message'; composerNode(c, 'cx-send').onclick({stopPropagation() {}}); await flush();
  assert.notEqual(JSON.parse(h.requests[3].options.body).send_id, first);
});


test('radar keyboard selection skips rows inside a collapsed section', () => {
  const h = harness({ok:true}); h.api.show('radar');
  const visible = h.node('visible-row'), hidden = h.node('hidden-row'), section = h.node('folded-section');
  section.hidden = true; section.appendChild(hidden); visible.scrollIntoView = () => {};
  h.node('radar').querySelectorAll = () => [visible, hidden]; h.node('cmdk').hidden = true;
  h.api.setupKeyboard(); const keydown = h.documentHandlers.get('keydown');
  keydown({key:'ArrowDown',target:{tagName:'BODY'},preventDefault(){}});
  keydown({key:'Enter',target:{tagName:'BODY'},preventDefault(){}});
  assert.equal(visible.clicked,true); assert.equal(hidden.clicked,undefined);
});

test('CAS004 focused and tile chats disclose association failures and recover without losing messages', async () => {
  for (const language of ['en-US', 'zh-CN']) for (const tileMode of [false, true]) {
    const h = harness({}, language);
    h.api.enableChatPolling();
    const agent = {pane_id: '%1', agent: 'Codex', status: 'idle'};
    h.api.setPin('%1', agent, 'chat', []);
    h.node('chat').hidden = false;
    h.api.workbench().on = true;
    const tile = {id: '%1', agent, mode: 'chat', readEpoch: 1, body: h.node('tile-body')};
    let failed = false;
    h.context.fetch = async url => url.includes('/transcript')
      ? {ok: !failed, status: failed ? 409 : 200, headers: {get: () => null}, json: async () => failed ? {code: 'conversation-unassociated'} : [{prompt: 'kept question', response: 'kept reply'}]}
      : {ok: true, status: 200, headers: {get: () => null}, json: async () => []};
    const poll = () => tileMode ? h.api.tilePollChat(tile) : h.api.pollChat();
    const root = tileMode ? tile.body : h.node('chat');
    const text = () => descendants(root).map(n => n.textContent).join(' ');
    poll(); await flush(); assert.match(text(), /kept reply/);
    failed = true; poll(); await flush();
    assert.match(text(), language === 'zh-CN' ? /会话关联/ : /Conversation association/);
    assert.match(text(), /kept reply/);
    assert.doesNotMatch(text(), /No conversation yet|还没有对话/);
    const retry = descendants(root).find(n => n.tagName === 'button' && n.textContent === (language === 'zh-CN' ? '重新加载对话' : 'Reload conversation'));
    assert.ok(retry, 'visible Retry missing'); failed = false; retry.onclick(); await flush();
    assert.match(text(), /kept reply/); assert.doesNotMatch(text(), /Conversation association|会话关联/);
  }
});

test('CAS004 stale tile association failure cannot repaint a changed target', async () => {
  const h = harness({}); h.api.workbench().on = true;
  let answer; h.context.fetch = () => new Promise(resolve => {answer = resolve;});
  const tile = {id: '%1', agent: {pane_id: '%1', agent: 'Codex'}, mode: 'chat', readEpoch: 1, body: h.node('tile-body')};
  h.api.tilePollChat(tile); tile.agent = {pane_id: '%2', agent: 'Codex'};
  answer({ok: false, status: 409, headers: {get: () => null}, json: async () => ({code: 'conversation-unassociated'})});
  await flush(); assert.equal(tile.chatReadFailure, undefined); assert.equal(tile.body.children.length, 0);
});

test('CPH006 tilePollPane stops when workbench is off and document.hidden pauses web pollers until visibilitychange', async () => {
  const h = harness({ok: true, status: 200, headers: {get: () => null}, json: async () => []});
  h.api.enableChatPolling();
  h.api.enablePanePolling();
  h.api.setupVisibility();
  h.api.setCredential('owner-token');

  const agent = {pane_id: '%1', agent: 'Codex', status: 'waiting'};
  const termTile = {
    id: '%1',
    agent,
    mode: 'term',
    readEpoch: 1,
    removed: false,
    el: h.context.document.createElement('div'),
    body: h.node('term-tile-body'),
    term: {
      buffer: {active: {viewportY: 0, baseY: 0}},
      write(_t, cb) { if (cb) cb(); },
      reset() {},
      scrollToBottom() {},
    },
  };

  // Workbench OFF -> tilePollPane must not issue /api/pane requests.
  h.api.workbench().on = false;
  h.api.tilePollPane(termTile);
  assert.equal(h.requests.length, 0);

  // Workbench ON, document.hidden = true -> all pollers skip network requests.
  h.api.workbench().on = true;
  h.api.setTiles([termTile]);
  h.context.document.hidden = true;
  h.api.pollWB();
  h.api.tilePollPane(termTile);
  h.api.pollRadar();
  h.api.setPin('%1', agent, 'term', []);
  h.api.setPaneShown();
  h.api.pollPane();
  h.api.pollOptions();
  h.api.setPin('%1', agent, 'chat', []);
  h.node('pane').hidden = true;
  h.node('chat').hidden = false;
  h.api.pollChat();
  const chatTile = {id: '%2', agent: {pane_id: '%2', agent: 'Codex', status: 'idle'}, mode: 'chat', readEpoch: 1, removed: false, body: h.node('chat-tile-body')};
  h.api.tilePollChat(chatTile);
  assert.equal(h.requests.length, 0);

  // Returning to visible triggers immediate refresh of active Workbench + tiles.
  h.api.setTiles([termTile, chatTile]);
  h.context.document.hidden = false;
  h.documentHandlers.get('visibilitychange')();
  await flush();
  const urls = h.requests.map(r => r.url);
  assert.ok(urls.some(u => u.endsWith('/api/agents')), 'visibilitychange refreshes workbench roster');
  assert.ok(urls.some(u => u.includes('/api/pane?id=%251')), 'visibilitychange refreshes term tile');
  assert.ok(urls.some(u => u.includes('/api/transcript?id=%252')), 'visibilitychange refreshes chat tile');
});

test('CPH006 pollChat and tilePollChat send If-None-Match ETag and short-circuit 304 Not Modified before JSON parsing', async () => {
  for (const tileMode of [false, true]) {
    const h = harness({});
    h.api.enableChatPolling();
    const agent = {pane_id: '%7', agent: 'Codex', status: 'idle'};
    h.api.setPin('%7', agent, 'chat', []);
    h.node('pane').hidden = true;
    h.node('chat').hidden = false;
    h.api.workbench().on = true;
    const tile = {id: '%7', agent, mode: 'chat', readEpoch: 1, removed: false, body: h.node('tile-etag-body')};

    let jsonReads = 0;
    let respond304 = false;
    const transcriptRequests = [];
    h.context.fetch = async (url, options) => {
      if (!url.includes('/transcript')) {
        return {ok: true, status: 200, headers: {get: () => null}, json: async () => []};
      }
      transcriptRequests.push({url, headers: (options && options.headers) || {}});
      if (respond304) {
        return {
          ok: false,
          status: 304,
          headers: {get: name => (name === 'ETag' ? 'W/"etag-7"' : null)},
          json: async () => {
            jsonReads++;
            throw new Error('304 response must not call r.json()');
          },
        };
      }
      return {
        ok: true,
        status: 200,
        headers: {get: name => (name === 'ETag' ? 'W/"etag-7"' : null)},
        json: async () => {
          jsonReads++;
          return [{prompt: 'hello', response: 'cached world'}];
        },
      };
    };

    const poll = () => (tileMode ? h.api.tilePollChat(tile) : h.api.pollChat());
    poll();
    await flush();
    assert.equal(transcriptRequests.length, 1);
    assert.equal(transcriptRequests[0].headers['If-None-Match'], undefined);
    assert.equal(jsonReads, 1);

    let drawsOn304 = 0;
    if (!tileMode) h.api.onDraw(() => { drawsOn304++; });
    respond304 = true;
    poll();
    await flush();
    assert.equal(transcriptRequests.length, 2);
    assert.equal(transcriptRequests[1].headers['If-None-Match'], 'W/"etag-7"');
    assert.equal(jsonReads, 1, '304 must short-circuit before r.json()');
    assert.equal(drawsOn304, 0, '304 must not repaint unchanged chat');
    if (tileMode) {
      assert.equal(tile.lastTurns[0].response, 'cached world');
    } else {
      assert.equal(h.api.turns()[0].response, 'cached world');
    }
  }
});

// UCP-002: localized /api/send refusal codes, HQ naming, Chinese pane/native copy, and flex/theme CSS rules.
test('UCP-002 composer maps structured SendFailureCode and HTTP 403/413/429 refusals to localized guidance', async () => {
  const codes = [
    ['draft-present', /Unsent draft on Mac/, /Mac 上有未提交草稿/],
    ['input-awaiting-confirmation', /needed a reply/, /有问题待回答/],
    ['input-spool-full', /input record limit/, /输入记录已达上限/],
    ['input-state-unavailable', /Check the session/, /请查看会话后重试/],
    ['conversation-unavailable', /Conversation unavailable/, /会话暂不可用/],
    ['target-changed', /Target session changed/, /目标会话已变化/],
    ['session-not-loaded', /Session is not loaded/, /会话尚未加载/],
    ['outcome-unconfirmed', /Send not confirmed/, /发送结果未确认/],
    ['input-unconfirmed', /Send not confirmed/, /发送结果未确认/],
  ];
  for (const [language, idx] of [['en-US', 1], ['zh-CN', 2]]) {
    const reply = {ok: false, status: 409, json: async () => ({code: 'draft-present', error: 'raw server english'})};
    const h = harness(reply, language);
    const c = h.api.makeComposer(() => '%21', () => {}, false);
    for (const entry of codes) {
      reply.status = 409;
      reply.json = async () => ({code: entry[0], error: 'raw server english'});
      c.input.value = 'Check ' + entry[0];
      composerNode(c, 'cx-send').onclick({stopPropagation() {}});
      await flush();
      assert.match(composerNode(c, 'cx-note').textContent, entry[idx], `${language} ${entry[0]}`);
      assert.doesNotMatch(composerNode(c, 'cx-note').textContent, /raw server english/);
    }
    for (const [status, enRe, zhRe] of [
      [403, /input is not allowed/, /未开放输入/],
      [413, /size limit/, /大小限制/],
      [429, /too many requests/i, /请求过于频繁/],
    ]) {
      assert.match(h.api.sendFailureMessage(status, {error: 'raw server english'}), language === 'en-US' ? enRe : zhRe);
    }
  }
});

test('UCP-002 HQ section headers use HQ in both languages and localize Chinese pane and native labels', () => {
  for (const language of ['en-US', 'zh-CN']) {
    const h = harness({ok: true}, language);
    const hq = {pane_id: '%hq', agent: 'Codex', role: 'supervisor', status: 'idle', source: 'tmux'};
    const native = {source: 'native', pane_id: '', agent: 'Claude Code', status: 'working', task: 'Terminal session'};
    h.api.renderRadar([hq, native]);
    const radarHeaders = allNodes(h.node('radar')).filter(n => (n.className || '').includes('section-toggle'));
    assert.equal(radarHeaders[0].children[0].textContent, language === 'zh-CN' ? 'HQ' : 'HEADQUARTERS');
    const nativeTag = allNodes(h.node('radar')).find(n => n.className === 'native-tag');
    assert.equal(nativeTag.textContent, language === 'zh-CN' ? '原生' : 'native');

    h.api.renderTree([hq]);
    const treeHeaders = allNodes(h.node('tree')).filter(n => (n.className || '').includes('section-toggle'));
    assert.equal(treeHeaders[0].children[0].textContent, language === 'zh-CN' ? 'HQ' : 'HEADQUARTERS');
    assert.equal(h.api.avatarEl(hq, 28, false).title, 'gtmux HQ');
  }
  const zh = harness({ok: true}, 'zh-CN');
  zh.api.renderRadar([]);
  assert.match(zh.node('radar').children[0].textContent, /窗格/);
  assert.doesNotMatch(zh.node('radar').children[0].textContent, /\bpane\b/i);
});

test('UCP-002 style.css stacks #pane in flex flow without dead offsets and uses defined light-mode variables', () => {
  const css = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');
  assert.match(css, /#pane:not\(\[hidden\]\)\s*\{[^}]*display:\s*flex;[^}]*flex-direction:\s*column;/);
  assert.match(css, /#term\s*\{[^}]*position:\s*relative;[^}]*flex:\s*1 1 auto;[^}]*min-height:\s*0;/);
  assert.doesNotMatch(css, /inset:\s*49px|#pinned\s*\{[^}]*top:\s*49px/);
  assert.doesNotMatch(css, /#pane\.has-input #term\s*\{\s*bottom:\s*82px|#pane\.has-input\.has-reply #term\s*\{\s*bottom:\s*126px/);
  assert.match(css, /\.conversation-reload\s*\{[^}]*border:\s*1px solid var\(--divider\);[^}]*background:\s*var\(--surface\);[^}]*color:\s*var\(--fg\);/);
  assert.doesNotMatch(css, /var\(--border\b|var\(--fg-dim\b|var\(--bg-raised\b/);
  assert.match(css, /#bar:has\(#back:not\(\[hidden\]\)\) #conn\s*\{[^}]*font-size:\s*0;/);
  assert.doesNotMatch(css, /#bar:has\(#back:not\(\[hidden\]\)\) :is\(#identity, #focus-nav, #cap\)\s*\{\s*display:\s*none;/);
});

test('CBT-003 syncChatLive shows and retains amber background task strip for idle+bg and working+bg and removes when cleared', () => {
  const h = harness({ok: true, json: async () => ({text: '1 task(s) · /tasks'})}, 'zh-CN');
  const host = {
    children: [],
    clientHeight: 600,
    style: {setProperty() {}, removeProperty() {}},
    parentElement: {closest() { return null; }, clientHeight: 600},
    closest() { return null; },
    appendChild(child) { child.parentElement = this; this.children.push(child); return child; },
    querySelector(sel) {
      if (sel === '.chat-live') return this.children.find(c => !c.removed && c.className === 'chat-live') || null;
      return null;
    },
  };
  const valid = () => true;

  // 1. Idle with background task mounts .chat-live with data-bg="1" and bg_text.
  const idleBg = {pane_id: '%12', agent: 'Antigravity', status: 'idle', bg: true, bg_count: 2, bg_text: 'gh run watch 46560935073'};
  h.api.syncChatLive(host, idleBg, valid);
  let panel = host.querySelector('.chat-live');
  assert.ok(panel, 'idle+bg should mount .chat-live');
  assert.equal(panel.dataset.bg, '1');
  assert.equal(panel.statusLabel.textContent, '⧗ 2 个后台任务运行中');
  assert.equal(panel.bgDetail.hidden, false);
  assert.equal(panel.bgDetail.textContent, 'gh run watch 46560935073');
  assert.equal(panel.bgBadge.hidden, true);

  // Opening and closing while idle+bg keeps the strip mounted.
  const summary = panel.children[0];
  summary.onclick({preventDefault() {}});
  assert.equal(panel.open, true);
  summary.onclick({preventDefault() {}});
  assert.equal(panel.open, false);
  assert.ok(!panel.removed, 'closing live view while bg=true must retain the strip');

  // 2. Working with background task preserves working label and displays inline bg badge + detail.
  const workingBg = {pane_id: '%12', agent: 'Antigravity', status: 'working', since: Math.floor(Date.now() / 1000) - 10, bg: true, bg_count: 1, bg_text: 'make check'};
  h.api.syncChatLive(host, workingBg, valid);
  panel = host.querySelector('.chat-live');
  assert.ok(panel);
  assert.equal(panel.dataset.bg, '1');
  assert.notEqual(panel.statusLabel.textContent, '⧗ 后台任务运行中');
  assert.equal(panel.bgBadge.hidden, false);
  assert.equal(panel.bgBadge.textContent, '⧗ 后台任务运行中');
  assert.equal(panel.bgDetail.hidden, false);
  assert.equal(panel.bgDetail.textContent, 'make check');

  // 3. Idle with bg cleared removes the strip when closed.
  const idleClean = {pane_id: '%12', agent: 'Antigravity', status: 'idle', bg: false};
  h.api.syncChatLive(host, idleClean, valid);
  assert.equal(host.querySelector('.chat-live'), null);
});

test('SPP-001 Web desktop composer exposes quick tools and Diff preserves expanded paths and wrap across polls', () => {
  const css = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');
  assert.match(css, /\.cx-desktop-tools\s*\{\s*display:\s*inline-flex;/);
  assert.match(css, /\.live-output\s*\{[^}]*var\(--term-font-family[^}]*var\(--term-font-size/);

  const h = harness({ok: true}, 'zh-CN');
  h.context.window.GtmuxDiffModel = require('./diff-model.js');
  const composer = h.api.makeComposer(() => '%1', () => {}, false);
  const desktopTools = allNodes(composer.el).find(n => n.className === 'cx-desktop-tools');
  assert.ok(desktopTools, 'desktop composer must include .cx-desktop-tools');
  assert.ok(allNodes(desktopTools).some(n => n.className === 'cx-desktop-snippets'));
  assert.ok(allNodes(desktopTools).some(n => n.className === 'cx-desktop-history'));

  const sampleDiff = [
    'diff --git a/src/a.ts b/src/a.ts',
    '--- a/src/a.ts',
    '+++ b/src/a.ts',
    '@@ -1,2 +1,2 @@',
    '-oldLine',
    '+newLine',
  ].join('\n');
  const host = h.node('diff-host');
  const diffState = {openPaths: new Set(), wrap: true};
  h.api.renderDiff(host, sampleDiff, diffState);
  let root = host.children[0];
  const fileNode = allNodes(root).find(n => n.className === 'diff-file');
  const wrapBtn = allNodes(root).find(n => n.className === 'diff-wrap');
  const foldBtn = allNodes(root).find(n => n.className === 'diff-collapse');
  assert.equal(foldBtn.textContent, '全部展开');

  // Expand file and disable wrap, then simulate a poll re-render.
  fileNode.open = true; fileNode.ontoggle();
  wrapBtn.onclick();
  assert.equal(diffState.wrap, false);
  host.scrollTop = 120;

  h.api.renderDiff(host, sampleDiff + '\n+extraLine', diffState);
  root = host.children[0];
  const restoredFile = allNodes(root).find(n => n.className === 'diff-file');
  const restoredWrap = allNodes(root).find(n => n.className === 'diff-wrap');
  const restoredFold = allNodes(root).find(n => n.className === 'diff-collapse');
  assert.equal(restoredFile.open, true, 'expanded file must survive poll re-render');
  assert.equal(restoredWrap.getAttribute('aria-pressed'), 'false', 'wrap=false must survive poll re-render');
  assert.equal(restoredFold.textContent, '全部折叠');
  assert.equal(host.scrollTop, 120);

  // Clicking Collapse all collapses everything and flips label to Expand all.
  restoredFold.onclick();
  assert.equal(restoredFile.open, false);
  assert.equal(restoredFold.textContent, '全部展开');
});

test('SPP-002 Web header and .chat-state reflect errored and bg states consistently with jump-to-bottom and expand/collapse all', () => {
  const h = harness({ok: true}, 'zh-CN');
  const bar = h.node('bar'), caption = h.node('session-state');
  const bgAgent = {pane_id: '%5', agent: 'Antigravity', status: 'idle', bg: true, bg_count: 2, bg_text: 'make check'};
  h.api.paintSessionHeader(bar, caption, bgAgent, false);
  assert.equal(caption.dataset.bg, '1');
  assert.match(caption.textContent, /⧗2 后台运行中/);
  assert.match(caption.title, /make check/);

  const erroredAgent = {pane_id: '%5', agent: 'Antigravity', status: 'idle', error: true, error_text: 'quota exceeded'};
  h.api.setPin('%5', erroredAgent, 'chat', []);
  h.node('chat').hidden = false;
  const turns = [{prompt: 'hi', segments: [{text: 'done', steps: [{title: 'run', operation: 'command', input: 'ls'}]}]}];
  h.api.drawChat(turns);
  const chatState = allNodes(h.node('chat')).find(n => n.className === 'chat-state');
  const dot = allNodes(chatState).find(n => n.className === 'cs-dot');
  assert.equal(dot.style.background, '#F59E0B');
  const collapseBtn = allNodes(h.node('chat')).find(n => n.className === 'chat-collapse');
  assert.equal(collapseBtn.textContent, '展开全部');
  const jumpBtn = allNodes(h.node('chat')).find(n => n.className === 'chat-jump');
  assert.ok(jumpBtn, 'Chat must mount a .chat-jump control');
});

test('SPP-003 Web tile renders waiting approval card, cmdk includes readable native sessions, and focused terminal arrows do not cycle panes', () => {
  const h = harness({ok: true}, 'en-US');
  // 1. Tile approval card renders waiting options.
  const tile = {
    id: '%9',
    agent: {pane_id: '%9', agent: 'Codex', status: 'waiting'},
    interactionEl: h.node('tile-int'),
  };
  h.api.renderTileInteraction(tile, [{n: 1, label: 'Approve'}, {n: 2, label: 'Reject'}]);
  assert.equal(tile.interactionEl.hidden, false);
  const text = allNodes(tile.interactionEl).map(n => n.textContent).join(' ');
  assert.match(text, /Needs your reply/);
  assert.match(text, /Approve/);

  // 2. cmdk includes readable native conversations.
  h.api.setWorkbenchAgents([
    {pane_id: '%1', agent: 'Codex', status: 'idle', task: 'tmux work'},
    {source: 'native', session_id: 'nat-1', home_id: 'h1', agent: 'Claude Code', status: 'idle', task: 'native readable', can_read_conversation: true},
  ]);
  h.api.renderCmdk('');
  const cmdkText = allNodes(h.node('cmdk-list')).map(n => n.textContent).join(' ');
  assert.match(cmdkText, /native readable/);

  // 3. ArrowUp/ArrowDown in Focused Terminal do not cycle panes.
  h.api.show('pane');
  h.node('cmdk').hidden = true;
  h.api.setAgents([{pane_id: '%1', agent: 'Codex', status: 'idle'}, {pane_id: '%2', agent: 'Claude', status: 'idle'}]);
  h.api.setPin('%1', {pane_id: '%1', agent: 'Codex', status: 'idle'}, 'term', []);
  h.api.setupKeyboard();
  const keydown = h.documentHandlers.get('keydown');
  let prevented = false;
  keydown({key: 'ArrowDown', target: {tagName: 'BODY'}, preventDefault() { prevented = true; }});
  assert.equal(prevented, false, 'ArrowDown in focused terminal must not be hijacked to cyclePane');
});

test('SPP-006 Web trace-view renders Jump to chat action and invokes onJumpToTurn without duplicate context=1', () => {
  const h = harness({ok: true, headers: {get: () => '1'}, json: async () => []}, 'zh-CN');
  h.context.window.GtmuxTraceView = (() => {
    const scope = {window: {GtmuxTrace: h.context.window.GtmuxTrace, getSelection: () => null}, document: h.context.document, setTimeout, clearTimeout, ResizeObserver: h.context.ResizeObserver};
    vm.runInNewContext(fs.readFileSync(path.join(__dirname, 'trace-view.js'), 'utf8'), scope);
    return scope.window.GtmuxTraceView;
  })();
  let jumped = null;
  const state = {};
  const el = h.api.traceView(
    [{prompt: 'Check build', response: 'Done', time: '2026-12-01T00:00:00Z'}],
    state,
    {pane_id: '%1', agent: 'Codex', status: 'idle', width: 900},
    ev => { jumped = ev; },
  );
  const jumpBtn = allNodes(el).find(n => n.className === 'trace-jump-chat');
  assert.ok(jumpBtn, 'Trace inspector must render Jump to chat button');
  assert.equal(jumpBtn.textContent, '跳到对话');
  jumpBtn.onclick();
  assert.ok(jumped && jumped.turn === 1);
  // Check traceView source does not append duplicate &context=1 on history path.
  assert.doesNotMatch(source, /path \+ '&context=1&before='/);
});

test('TER-006 Web Focused Chat and Workbench Tile Chat render .chat-error banner with Retry and Terminal actions', async () => {
  const h = harness({ok: true, status: 200, headers: {get: () => ''}, json: async () => ({ok: true}), text: async () => ''}, 'zh-CN');
  h.api.setCredential('tok-err-test');
  h.api.share().input = true;
  h.api.share().all = true;
  const erroredAgent = {
    pane_id: '%7',
    agent: 'Antigravity',
    status: 'idle',
    error: true,
    end_reason: 'error',
    error_text: 'NOT_FOUND (code 404): Requested entity was not found.',
  };
  const turns = [{prompt: 'Check deploy', response: 'Running check.', time: '2026-12-01T08:00:00Z'}];

  // 1. Focused Chat renders .chat-error, Retry sends resume prompt, Terminal switches mode.
  h.api.setAgents([erroredAgent]);
  h.api.setPin('%7', erroredAgent, 'chat', turns);
  h.api.drawChat(turns);
  const focusedCard = allNodes(h.node('chat')).find(n => n.className === 'chat-error');
  assert.ok(focusedCard, 'Focused Chat must render .chat-error when agent.error is true');
  assert.ok(allNodes(focusedCard).some(n => String(n.textContent || '').includes('NOT_FOUND (code 404)')), 'Focused .chat-error must show error_text');
  const focusedRetry = allNodes(focusedCard).find(n => n.className === 'chat-error-retry');
  const focusedTerm = allNodes(focusedCard).find(n => n.className === 'chat-error-term');
  assert.ok(focusedRetry && focusedTerm, 'Focused .chat-error must render Retry and Terminal buttons');
  focusedRetry.onclick();
  await Promise.resolve();
  assert.ok(h.requests.some(r => String(r.url || '').includes('/api/send') && String(r.options && r.options.body || '').includes('继续')), 'Focused Retry must POST /api/send with resume text');

  // 2. Workbench Tile Chat renders .chat-error with working Retry and Terminal buttons.
  h.context.Terminal = class { loadAddon() {} open() {} dispose() {} };
  h.context.FitAddon = {FitAddon: class { fit() {} }};
  const tile = {
    id: '%7',
    agent: erroredAgent,
    mode: 'chat',
    el: h.node('tile-err-el'),
    body: h.node('tile-err-body'),
    inRow: h.node('tile-err-inrow'),
    capChip: h.node('tile-err-cap'),
    lastTurns: turns,
  };
  h.api.renderTileChat(tile, turns);
  const tileCard = allNodes(tile.body).find(n => n.className === 'chat-error');
  assert.ok(tileCard, 'Workbench Tile Chat must render .chat-error when agent.error is true');
  assert.ok(allNodes(tileCard).some(n => String(n.textContent || '').includes('NOT_FOUND (code 404)')));
  const tileRetry = allNodes(tileCard).find(n => n.className === 'chat-error-retry');
  const tileTerm = allNodes(tileCard).find(n => n.className === 'chat-error-term');
  assert.ok(tileRetry && tileTerm);
  const reqBefore = h.requests.length;
  tileRetry.onclick();
  await Promise.resolve();
  assert.ok(h.requests.length > reqBefore && h.requests[h.requests.length - 1].url.includes('/api/send'));
  tileTerm.onclick();
  assert.equal(tile.mode, 'term', 'Tile Terminal button must switch tile mode to term');
  if (tile.timer) clearInterval(tile.timer);
  tile.mode = 'chat';

  // 3. Clearing agent.error removes .chat-error from both Focused Chat and Tile Chat.
  const okAgent = {pane_id: '%7', agent: 'Antigravity', status: 'idle', error: false};
  h.api.setAgents([okAgent]);
  h.api.setPin('%7', okAgent, 'chat', turns);
  h.api.drawChat(turns);
  assert.equal(allNodes(h.node('chat')).some(n => n.className === 'chat-error'), false);
  tile.agent = okAgent;
  h.api.renderTileChat(tile, turns);
  assert.equal(allNodes(tile.body).some(n => n.className === 'chat-error'), false);
});

test('AQM-003 Web focused and tile Chat render agent.queued_prompts as queued user bubbles without duplicating local pendingPrompts', () => {
  const h = harness({ok: true, status: 200, headers: {get: () => ''}, json: async () => ({ok: true}), text: async () => ''}, 'zh-CN');
  const queuedAgent = {
    pane_id: '%12',
    agent: 'Antigravity',
    status: 'working',
    queued_prompts: [
      'board 这一段话不知所云，做好优化...',
      '请再检查一下错误日志根因',
    ],
  };
  const turns = [{prompt: 'Check KB page', response: 'Working on it.', time: '2026-12-01T15:20:00Z'}];

  // 1. Focused Chat renders both queued prompts with .chat-queued and 排队中 label.
  h.api.setAgents([queuedAgent]);
  h.api.setPin('%12', queuedAgent, 'chat', turns);
  h.api.drawChat(turns);
  const focusedQueued = allNodes(h.node('chat')).filter(n => n.classList && n.classList.contains('chat-queued'));
  assert.equal(focusedQueued.length, 2, 'Focused Chat must render both queued prompts');
  const focusedNotes = focusedQueued.map(n => n.querySelector('.message-meta').children[0]).filter(Boolean);
  assert.equal(focusedNotes.length, 2);
  assert.equal(focusedNotes[0].textContent, '排队中');

  // 2. Workbench Tile Chat renders both queued prompts too.
  h.context.Terminal = class { loadAddon() {} open() {} dispose() {} };
  h.context.FitAddon = {FitAddon: class { fit() {} }};
  const tile = {
    id: '%12',
    agent: queuedAgent,
    mode: 'chat',
    el: h.node('tile-q-el'),
    body: h.node('tile-q-body'),
    inRow: h.node('tile-q-inrow'),
    capChip: h.node('tile-q-cap'),
    lastTurns: turns,
  };
  h.api.renderTileChat(tile, turns);
  const tileQueued = allNodes(tile.body).filter(n => n.classList && n.classList.contains('chat-queued'));
  assert.equal(tileQueued.length, 2, 'Tile Chat must render both queued prompts');
});

test('WEB-AUD-001 Web Expand all, Workbench waiting fallback, maximized tile removal, Trace Jump to chat, Compose close order, and 401 token cleanup', async () => {
  const h = harness({ok: true, status: 200, headers: {get: () => ''}, json: async () => ({ok: true}), text: async () => ''}, 'en-US');
  const agent = {pane_id: '%9', agent: 'Claude Code', status: 'waiting', session_id: 'sess-9'};
  const turns = [
    {
      session_id: 'sess-9',
      record_id: 'r1',
      prompt: 'Fix tests',
      segments: [{text: 'Done.', steps: [{kind: 'tool', name: 'Bash', detail: 'go test ./...'}]}],
      time: '2026-12-02T01:00:00Z',
    },
    {
      session_id: 'sess-9',
      record_id: 'r2',
      prompt: 'Check build',
      segments: [{text: 'Green.', steps: [{kind: 'tool', name: 'Bash', detail: 'make build'}]}],
      time: '2026-12-02T01:05:00Z',
    },
  ];

  // 1. Expand all opens every tool group using shared turnKeyFor() and flips to Collapse all.
  h.api.setAgents([agent]);
  h.api.setPin('%9', agent, 'chat', turns);
  h.api.setLastTurns(turns);
  h.api.drawChat(turns);
  const expandBtn = allNodes(h.node('chat')).find(n => n.className === 'chat-collapse');
  assert.ok(expandBtn);
  assert.equal(expandBtn.textContent, 'Expand all');
  expandBtn.onclick();
  const expandedKeys = Object.keys(h.api.chatExpanded()).filter(k => h.api.chatExpanded()[k]);
  assert.equal(expandedKeys.length, 2, 'Expand all must open both turns tool groups');
  const stepLists = allNodes(h.node('chat')).filter(n => n.className === 'steps-list');
  assert.equal(stepLists.length, 2, 'Expanded tool lists must actually render in DOM');
  const collapseBtn = allNodes(h.node('chat')).find(n => n.className === 'chat-collapse');
  assert.equal(collapseBtn.textContent, 'Collapse all');
  collapseBtn.onclick();
  assert.equal(allNodes(h.node('chat')).filter(n => n.className === 'steps-list').length, 0);

  // 2. Workbench tile waiting-option fallback calls postSend(pane, ...) without throwing TypeError.
  h.api.share().known = true;
  h.api.share().input = true;
  h.api.share().all = true;
  const tile = {
    id: '%9',
    agent,
    mode: 'chat',
    el: h.node('tile-aud-el'),
    body: h.node('tile-aud-body'),
    interactionEl: h.node('tile-aud-inter'),
    lastTurns: turns,
    w: 500,
    h: 400,
  };
  const tileHead = h.context.document.createElement('div');
  tileHead.className = 'tile-head';
  tile.el.appendChild(tileHead);
  h.api.renderTileInteraction(tile, [{n: 1, label: 'Approve'}]);
  const apprBtn = allNodes(tile.interactionEl).find(n => n.className === 'appr-btn');
  assert.ok(apprBtn);
  const beforeSend = h.requests.length;
  assert.doesNotThrow(() => apprBtn.onclick({stopPropagation() {}}));
  await Promise.resolve();
  assert.ok(h.requests.length > beforeSend && h.requests[h.requests.length - 1].url.includes('/api/send'));

  // 3. Removing a maximized Workbench tile calls restoreBoard() and clears #board.maximized.
  h.node('board').getBoundingClientRect = () => ({width: 1000, height: 800});
  h.api.setTiles([tile]);
  h.api.maximizeTile(tile);
  assert.equal(h.node('board').classList.contains('maximized'), true);
  h.api.removeTile(tile);
  assert.equal(h.node('board').classList.contains('maximized'), false);
  assert.equal(h.api.maxedTile(), null);

  // 4. Trace Jump to chat locates sourceIndex even after async drawChat render.
  h.node('chat').innerHTML = '';
  h.node('chat').querySelectorAll = sel => sel === '.cturn' ? allNodes(h.node('chat')).filter(n => n.className && n.className.split(' ').includes('cturn')) : [];
  h.api.setPin('%9', agent, 'term', turns);
  h.api.jumpToChatTurn(agent, null, {sourceIndex: 1, turn: 99, turnKey: 'mismatched-hash'});
  h.api.drawChat(turns);
  const jumpedNodes = allNodes(h.node('chat')).filter(n => n.className && n.className.split(' ').includes('cturn'));
  assert.equal(jumpedNodes.length, 2);
  assert.equal(jumpedNodes[1].classList.contains('turn-jump-highlight'), true);

  // 5. Closing expanded Compose editor returns textarea before .cx-desktop-tools.
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = tag => {
    const el = origCreate(tag);
    if (tag === 'dialog') { el.showModal = () => {}; el.close = () => {}; }
    return el;
  };
  const composer = h.api.makeComposer(() => '%9', () => {}, false);
  const cxRow = allNodes(composer.el).find(n => n.className === 'cx-row');
  const expandTrigger = allNodes(composer.el).find(n => n.className === 'cx-expand');
  const ta = allNodes(composer.el).find(n => n.tagName === 'textarea' || n.tagName === 'TEXTAREA');
  const desktopTools = allNodes(composer.el).find(n => n.className === 'cx-desktop-tools');
  expandTrigger.onclick();
  const doneBtn = allNodes(bodyNode).find(n => n.className === 'dialog-secondary' && n.textContent === 'Done');
  assert.ok(doneBtn);
  doneBtn.onclick();
  assert.ok(cxRow.children.indexOf(ta) >= 0 && cxRow.children.indexOf(ta) < cxRow.children.indexOf(desktopTools), 'textarea must stay before desktopTools after closing compose editor');

  // 6. gate('expired') removes stored token from localStorage.
  h.api.setCredential('secret-tok');
  assert.equal(h.context.localStorage.getItem('gtmux.token'), 'secret-tok');
  h.api.gate('expired');
  assert.equal(h.context.localStorage.getItem('gtmux.token') ?? null, null);
});

test('WEB-AUD-002 Web CSS styles dynamic controls and mobile bottom sheets, All-Panes uses button headers and correct plurals, relTime localizes in ZH, and briefing copy avoids jargon', () => {
  const css = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');
  assert.match(css, /\.appr-btn,\s*\.step-load-full\s*\{/);
  assert.match(css, /\.rb-chip\s*\{/);
  assert.match(css, /\.browser-dialog\.hq-matters-dialog\s*\{[^}]*width:\s*100%/);
  assert.match(css, /\[data-theme="dark"\]\s*\.session-diff\s*\.add\s*\{/);

  // EN singular plurals + button fold header
  const hEn = harness({ok: true}, 'en-US');
  hEn.api.setAgents([{pane_id: '%1', status: 'waiting', agent: 'Claude Code'}]);
  hEn.api.setPanes([{pane_id: '%1', session: 'work', win_id: '@1', tier: 'agent', status: 'waiting', agent: 'Claude Code'}]);
  hEn.api.renderPanes();
  const countText = allNodes(hEn.node('panes-count')).map(n => n.textContent).join('');
  assert.match(countText, /1 pane · 1 session/);
  assert.match(countText, /1 need attention/);
  const foldHdr = allNodes(hEn.node('panes-list')).find(n => n.className && n.className.includes('pb-session'));
  assert.ok(foldHdr);
  assert.equal(String(foldHdr.tagName).toUpperCase(), 'BUTTON');

  // ZH relTime localization
  const hZh = harness({ok: true}, 'zh-CN');
  const nowSec = Math.floor(Date.now() / 1000);
  assert.match(hZh.api.relTime(nowSec - 180), /^\d+分$/);
  assert.match(hZh.api.relTime(nowSec - 7200), /^\d+小时$/);

  // hq-matter briefing copy avoids jargon
  const hqMatter = require('./hq-matter.js');
  const zhPrompt = hqMatter.statusCheckPrompt('发版检查', true);
  const enPrompt = hqMatter.statusCheckPrompt('Release check', false);
  assert.doesNotMatch(zhPrompt, /人话简报/);
  assert.doesNotMatch(enPrompt, /Human-in-the-Loop briefing/);
});

test('WFP-002 Desktop Workbench All-Panes adds plain pane tile, Settings Disconnect clears token and drafts, and preset saving replaces window.prompt with an in-app modal', () => {
  // 1. Zero window.prompt usage remains in app.js.
  assert.doesNotMatch(source, /\bwindow\.prompt\s*\(/);

  // 2. Desktop Workbench All-Panes tracks panesFromWB and opens plain panes as Workbench tiles.
  const h = harness({ok: true}, 'en-US');
  h.api.labelChrome();
  assert.equal(h.node('wb-panes').title, 'All panes');
  assert.equal(h.node('wb-panes').attrs['aria-label'], 'All panes');
  assert.match(h.node('wb-panes').innerHTML, /<svg/);

  h.api.startWorkbench();
  assert.equal(h.api.workbench().on, true);
  h.api.openPanes();
  assert.equal(h.api.panesFromWB(), true);
  h.api.setPanes([{pane_id: '%904', session: 'Shell', win_id: '@4', tier: 'plain', command: 'bash', cwd: '/tmp/work'}]);
  h.api.renderPanes();
  const plainRow = allNodes(h.node('panes-list')).find(n => n.className === 'pb-row');
  assert.ok(plainRow);
  plainRow.onclick();
  assert.equal(h.api.workbench().on, true);
  assert.equal(h.api.workbench().tiles.some(t => t.id === '%904' && t.mode === 'term'), true);

  // 3. In-app layout preset dialog validates empty input and saves valid layout names cleanly.
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = tag => {
    const el = origCreate(tag);
    if (tag === 'dialog') { el.showModal = () => { el.open = true; }; el.close = () => { el.open = false; }; }
    return el;
  };
  let savedName = null;
  const sheet = h.api.openSavePresetDialog('Layout 1', name => { savedName = name; h.api.saveNamedPreset(name); });
  const form = allNodes(sheet.body).find(n => n.className === 'wb-preset-form');
  const input = allNodes(sheet.body).find(n => n.attrs['data-testid'] === 'wb-preset-input');
  const err = allNodes(sheet.body).find(n => n.className === 'wb-preset-error');
  assert.ok(form && input && err);
  input.value = '   ';
  form.onsubmit({preventDefault() {}});
  assert.equal(err.hidden, false);
  assert.equal(savedName, null);
  input.value = 'Morning Ops';
  form.onsubmit({preventDefault() {}});
  assert.equal(savedName, 'Morning Ops');
  assert.equal(h.api.workbench().presetCur, 'Morning Ops');
  assert.equal(h.api.loadPresets().some(p => p.name === 'Morning Ops'), true);

  // 4. disconnectBrowser clears TOKEN_KEY and current-base gtmux.compose:* drafts and lands on gate('unpaired').
  h.api.setCredential('browser-tok');
  h.context.localStorage.setItem('gtmux.compose:/p8765:scope-1', 'unsent text');
  h.node('settings').hidden = false;
  h.api.disconnectBrowser();
  assert.equal(h.context.localStorage.getItem('gtmux.token') ?? null, null);
  assert.equal(h.context.localStorage.getItem('gtmux.compose:/p8765:scope-1') ?? null, null);
  assert.equal(h.node('settings').hidden, true);
  assert.equal(h.node('gate').hidden, false);
});

test('BG-SUB-006 Web idle+bg renders amber hourglass badge and structured parallel subagent list in Chat', () => {
  const h = harness({ok: true}, 'zh-CN');
  const subAgent = {
    pane_id: '%12',
    agent: 'Antigravity',
    status: 'idle',
    bg: true,
    bg_count: 3,
    bg_text: 'Mobile Settings UX Auditor',
    bg_items: [
      {kind: 'subagent', label: 'Web and CLI Settings Auditor', detail: 'Reading file · 1m50s'},
      {kind: 'subagent', label: 'macOS Preferences UX Auditor', detail: 'Reading file · 1m51s'},
      {kind: 'subagent', label: 'Mobile Settings UX Auditor', detail: 'Reading file · 1m51s'},
    ],
  };

  // Radar avatar badge uses amber #F59E0B hourglass SVG, not green finished checkmark.
  h.api.renderRadar([subAgent]);
  const badge = allNodes(h.node('radar')).find(n => n.className === 'badge');
  assert.ok(badge, 'expected radar row badge');
  assert.match(badge.innerHTML, /#F59E0B/);
  assert.doesNotMatch(badge.innerHTML, /M4\.8 8\.3 L7 10\.5/);
  assert.match(badge.attrs['aria-label'] || '', /3 个子代理并行运行中/);

  // Chat live panel lists all 3 parallel subagents and their live details.
  h.api.setPin('%12', subAgent, 'chat', []);
  h.node('chat').hidden = false;
  h.api.drawChat([{prompt: 'Audit settings', response: 'Running in parallel'}]);
  const live = allNodes(h.node('chat')).find(n => n.className === 'chat-live');
  assert.ok(live, 'expected .chat-live panel');
  const list = allNodes(live).find(n => n.className === 'live-bg-list');
  assert.ok(list && list.hidden === false, 'expected visible .live-bg-list');
  const items = allNodes(list).filter(n => n.className === 'live-bg-item');
  assert.equal(items.length, 3);
  const text = allNodes(live).map(n => n.textContent).join(' ');
  assert.match(text, /3 个子代理并行运行中/);
  assert.match(text, /Web and CLI Settings Auditor/);
  assert.match(text, /Reading file · 1m50s/);
  assert.match(text, /Mobile Settings UX Auditor/);
});

test('PBI-004 Web Focus Chat clears cached Claude turns when pane switches to Antigravity', async () => {
  const claudeAgent = {pane_id: '%42', session: 'Diting', loc: 'Diting:0.0', agent: 'Claude Code', status: 'idle'};
  const agyAgent = {pane_id: '%42', session: 'Diting', loc: 'Diting:0.0', agent: 'Antigravity', status: 'idle'};
  const h = harness({}, 'zh-CN');
  h.context.fetch = async () => ({ok: true, status: 200, headers: {get: () => null}, json: async () => [agyAgent]});
  h.api.setPin('%42', claudeAgent, 'chat', [{prompt: 'old claude prompt', response: 'No response requested.'}]);
  h.node('chat').hidden = false;
  h.api.drawChat([{prompt: 'old claude prompt', response: 'No response requested.'}]);
  assert.match(allNodes(h.node('chat')).map(n => n.textContent).join(' '), /No response requested/);

  // Roster poll reveals %42 switched from Claude Code to Antigravity: stale Claude turns must clear immediately.
  h.api.pollConversationStatus();
  await new Promise(r => setImmediate(r));
  await new Promise(r => setImmediate(r));
  const after = allNodes(h.node('chat')).map(n => n.textContent).join(' ');
  assert.doesNotMatch(after, /No response requested/);
  assert.doesNotMatch(after, /old claude prompt/);
});

test('SET-UX-001 Web Settings switches language live, persists default mode, renders connection summary, closes on document Escape, and confirms reset', () => {
  const h = harness({ok: true}, 'en-US');
  h.context.document.documentElement.style = {setProperty() {}, removeProperty() {}};
  h.context.document.documentElement.dataset = {};
  h.context.window.matchMedia = () => ({matches: false, addEventListener() {}});
  h.context.window.addEventListener = () => {};
  // Seed #settings DOM sub-elements expected by setupSettings.
  const panel = h.node('settings');
  panel.hidden = true;
  panel.querySelectorAll = sel => {
    if (sel === 'input[name="appearance"]') return [];
    if (sel === '[data-settings-section]') return [];
    if (sel === 'fieldset[id]') return [];
    return [];
  };
  panel.querySelector = () => null;
  h.node('lang-sel').value = 'system';
  h.node('default-mode-sel').value = 'chat';
  h.node('return-sends').checked = true;
  h.node('chat-size-rng').value = '14';
  h.node('font-sel').value = 'auto';
  h.node('size-rng').value = '14';
  h.api.setCredential('browser-tok');
  h.api.labelChrome();
  h.api.setupSettings();

  // Open settings panel via gear click.
  h.node('bar').getBoundingClientRect = () => ({top: 0, right: 800, bottom: 44, left: 0, width: 800, height: 44});
  h.node('appearance-options').querySelector = () => null;
  h.node('gear').onclick({stopPropagation() {}});
  assert.equal(panel.hidden, false);
  assert.match(h.node('settings-conn-summary').textContent, /Owner access|所有者访问/);

  // Switch language to zh live.
  h.node('lang-sel').value = 'zh';
  h.node('lang-sel').onchange();
  assert.equal(h.context.localStorage.getItem('gtmux.lang'), 'zh');
  assert.equal(h.context.document.documentElement.lang, 'zh-CN');
  assert.equal(h.node('settings-title').textContent, '设置');

  // Persist default view mode (switch away from Chat default to Terminal).
  h.node('default-mode-sel').value = 'term';
  h.node('default-mode-sel').onchange();
  assert.equal(h.context.localStorage.getItem('gtmux.paneMode'), 'term');
  assert.equal(h.api.modes().preferred, 'term');

  // Reset restores defaults (including Chat default mode) and prints inline confirmation status.
  h.node('settings-reset').onclick();
  assert.equal(h.context.localStorage.getItem('gtmux.lang') ?? null, null);
  assert.equal(h.context.localStorage.getItem('gtmux.paneMode') ?? null, null);
  assert.equal(h.node('lang-sel').value, 'system');
  assert.equal(h.node('default-mode-sel').value, 'chat');
  assert.equal(h.api.modes().preferred, 'chat');
  assert.match(h.node('settings-reset-status').textContent, /Defaults restored|已恢复默认/);

  // Document-level Escape closes #settings even when focus is outside #settings.
  panel.hidden = false;
  let prevented = false;
  let stopped = false;
  const escHandler = h.documentHandlers.get('keydown');
  assert.ok(typeof escHandler === 'function', 'expected document keydown listener');
  escHandler({
    key: 'Escape',
    preventDefault() { prevented = true; },
    stopPropagation() { stopped = true; },
  });
  assert.equal(panel.hidden, true);
  assert.equal(prevented, true);
  assert.equal(stopped, true);
});

test('NSC-002 Web Chat shows calm non-error guidance for newly started 0-turn unassociated sessions and recovers on first turn', async () => {
  for (const language of ['en-US', 'zh-CN']) for (const tileMode of [false, true]) {
    const h = harness({}, language);
    h.api.enableChatPolling();
    const agent = {pane_id: '%44', agent: 'Antigravity', status: 'idle'};
    h.api.setPin('%44', agent, 'chat', []);
    h.node('chat').hidden = false;
    h.api.workbench().on = true;
    const tile = {id: '%44', agent, mode: 'chat', readEpoch: 1, body: h.node('tile-body')};
    let unlinked = true;
    h.context.fetch = async url => url.includes('/transcript')
      ? {ok: !unlinked, status: unlinked ? 409 : 200, headers: {get: () => null}, json: async () => unlinked ? {code: 'conversation-unassociated'} : [{prompt: 'hello', response: 'hi there'}]}
      : {ok: true, status: 200, headers: {get: () => null}, json: async () => []};
    const poll = () => tileMode ? h.api.tilePollChat(tile) : h.api.pollChat();
    const root = tileMode ? tile.body : h.node('chat');
    const text = () => descendants(root).map(n => n.textContent).join(' ');

    poll(); await flush();
    assert.match(text(), language === 'zh-CN' ? /尚未读取到对话记录/ : /No conversation record linked yet/);
    assert.doesNotMatch(text(), /Conversation association unavailable|会话关联暂不可用|Could not load|暂时无法载入/);
    assert.doesNotMatch(text(), /No messages yet|暂无对话|还没有对话/);
    const refreshBtn = descendants(root).find(n => n.tagName === 'button' && n.textContent === (language === 'zh-CN' ? '刷新' : 'Refresh'));
    const termBtn = descendants(root).find(n => n.tagName === 'button' && n.textContent === (language === 'zh-CN' ? '查看终端' : 'View Terminal'));
    assert.ok(refreshBtn, 'expected Refresh button');
    assert.ok(termBtn, 'expected View Terminal button');

    unlinked = false;
    refreshBtn.onclick();
    await flush();
    assert.match(text(), /hi there/);
    assert.doesNotMatch(text(), /尚未读取到对话记录|No conversation record linked yet/);
  }
});

test('PCS-005 Web composer opens Commands & Skills palette, confirms /exit, submits multi-skill chips to /api/command, and sends mode=terminal in Terminal view', async () => {
  const h = harness({}, 'en-US');
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = tag => {
    const node = origCreate(tag);
    if (tag === 'dialog') { node.showModal = () => {}; node.close = () => { if (node.onclose) node.onclose(); }; }
    return node;
  };

  const calls = [];
  h.context.fetch = async (url, options = {}) => {
    calls.push({url: String(url), body: options.body ? JSON.parse(options.body) : null});
    if (String(url).includes('/api/pane/commands')) {
      return {
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({
          agent: 'codex',
          skill_prefix: '$',
          commands: [
            {id: 'control.exit', kind: 'control', action: 'exit', slash: '/exit', title: 'Exit agent', description: 'Close agent CLI', requires_confirm: true, source: 'builtin'},
          ],
          skills: [
            {slug: 'openspec-propose', name: 'openspec-propose', description: 'Propose change', argument_hint: '<change-id>', source: 'project'},
            {slug: 'code-review', name: 'code-review', description: 'Review diff', source: 'user'},
          ],
        }),
      };
    }
    return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({status: 'ok', text: 'screen'})};
  };

  let mode = 'chat';
  const composer = h.api.makeComposer(() => '%9', () => {}, false, null, () => mode);
  const cmdBtn = descendants(composer.el).find(n => n.className === 'cx-commands');
  const ta = descendants(composer.el).find(n => n.tagName === 'textarea' || n.tagName === 'TEXTAREA');
  const sendBtn = descendants(composer.el).find(n => n.className === 'cx-send');
  assert.ok(cmdBtn && ta && sendBtn);

  // 1. Open palette -> pick /exit -> must ask confirmation before POST /api/command.
  cmdBtn.onclick({stopPropagation() {}});
  await flush();
  assert.ok(calls.some(c => c.url.includes('/api/pane/commands?id=%259')));
  const exitItem = descendants(bodyNode).find(n => n.getAttribute && n.getAttribute('data-testid') === 'cmd-item-exit');
  assert.ok(exitItem, 'expected /exit item in palette');
  const beforeConfirmCalls = calls.filter(c => c.url.includes('/api/command')).length;
  exitItem.onclick();
  assert.equal(calls.filter(c => c.url.includes('/api/command')).length, beforeConfirmCalls, '/exit must not execute before confirmation');
  const confirmRun = descendants(bodyNode).find(n => n.getAttribute && n.getAttribute('data-testid') === 'cmd-confirm-run');
  assert.ok(confirmRun, 'expected confirmation run button');
  confirmRun.onclick();
  await flush();
  const exitCall = calls.find(c => c.url.includes('/api/command') && c.body && c.body.action === 'exit');
  assert.ok(exitCall, 'confirmed /exit must POST /api/command');

  // 2. Attach two skills as chips, write prompt, submit -> POST /api/command with kind=skill.
  cmdBtn.onclick({stopPropagation() {}});
  await flush();
  const skillsTab = descendants(bodyNode).find(n => n.getAttribute && n.getAttribute('data-testid') === 'cmd-tab-skills');
  skillsTab.onclick();
  const sk1 = descendants(bodyNode).find(n => n.getAttribute && n.getAttribute('data-testid') === 'skill-item-openspec-propose');
  sk1.onclick();
  cmdBtn.onclick({stopPropagation() {}});
  await flush();
  const skillsTab2 = descendants(bodyNode).find(n => n.getAttribute && n.getAttribute('data-testid') === 'cmd-tab-skills');
  skillsTab2.onclick();
  const sk2 = descendants(bodyNode).find(n => n.getAttribute && n.getAttribute('data-testid') === 'skill-item-code-review');
  sk2.onclick();
  const chips = descendants(composer.el).filter(n => n.className === 'cx-skill-chip');
  assert.equal(chips.length, 2, 'expected two skill chips above composer');
  ta.value = 'implement feature';
  sendBtn.onclick({stopPropagation() {}});
  await flush();
  const skillCall = calls.find(c => c.url.includes('/api/command') && c.body && c.body.kind === 'skill');
  assert.ok(skillCall, 'skill chips submit must POST /api/command with kind=skill');
  assert.deepEqual(skillCall.body.skills, ['openspec-propose', 'code-review']);
  assert.equal(skillCall.body.prompt, 'implement feature');

  // 3. In Terminal mode, submitting /status sends mode="terminal" on /api/send.
  mode = 'terminal';
  ta.value = '/status';
  sendBtn.onclick({stopPropagation() {}});
  await flush();
  const termCall = calls.find(c => c.url.includes('/api/send') && c.body && c.body.text === '/status');
  assert.ok(termCall && termCall.body.mode === 'terminal', 'terminal view submit must pass mode="terminal"');
});

test('SDF-003 Web Commands & Skills palette expands and collapses long skill descriptions without selecting or closing', async () => {
  const h = harness({}, 'zh-CN');
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  let closedCount = 0;
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = tag => {
    const node = origCreate(tag);
    if (tag === 'dialog') {
      node.showModal = () => {};
      node.close = () => { closedCount++; if (node.onclose) node.onclose(); };
    }
    return node;
  };

  const longDesc =
    '审查 Markdown 测试用例的标题、前置条件、测试步骤和预期结果质量，按固定 Markdown 报告结构输出结果。' +
    '支持通过 git diff 自动定位变更的用例文件并批量评审，并逐条核查边界条件与可重复执行性。' +
    '当用户提到用例评审、检查用例质量或提供本地用例 .md 文件要求审查时使用。';
  h.context.fetch = async url => {
    if (String(url).includes('/api/pane/commands')) {
      return {
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({
          agent: 'agy',
          skill_prefix: '/',
          commands: [],
          skills: [
            {slug: 'testcase-review', name: 'testcase-review', description: longDesc, source: 'user'},
            {slug: 'short-skill', name: 'short-skill', description: 'Short summary', source: 'user'},
          ],
        }),
      };
    }
    return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({status: 'ok'})};
  };

  const composer = h.api.makeComposer(() => '%9', () => {}, false, null, () => 'chat');
  const cmdBtn = descendants(composer.el).find(n => n.className === 'cx-commands');
  cmdBtn.onclick({stopPropagation() {}});
  await flush();

  const skillsTab = descendants(bodyNode).find(n => n.getAttribute && n.getAttribute('data-testid') === 'cmd-tab-skills');
  skillsTab.onclick();

  // Long skill starts clamped with an expand button; short skill has no expand button.
  const expandBtn = descendants(bodyNode).find(n => n.getAttribute && n.getAttribute('data-testid') === 'skill-expand-testcase-review');
  assert.ok(expandBtn, 'expected expand toggle for long skill description');
  assert.equal(expandBtn.getAttribute('aria-expanded'), 'false');
  assert.equal(descendants(bodyNode).some(n => n.getAttribute && n.getAttribute('data-testid') === 'skill-expand-short-skill'), false);
  const itemBefore = descendants(bodyNode).find(n => n.getAttribute && n.getAttribute('data-testid') === 'skill-item-testcase-review');
  const descBefore = descendants(itemBefore).find(n => String(n.className || '').includes('cmd-palette-desc'));
  assert.ok(descBefore && descBefore.className.includes('is-clamped'), 'long description should start clamped');
  assert.equal(descBefore.textContent, longDesc);

  // Clicking expand removes clamping without closing the dialog or attaching a chip.
  expandBtn.onclick({stopPropagation() {}});
  assert.equal(closedCount, 0, 'expanding description must not close palette');
  assert.equal(descendants(composer.el).filter(n => n.className === 'cx-skill-chip').length, 0);
  const expandBtnAfter = descendants(bodyNode).find(n => n.getAttribute && n.getAttribute('data-testid') === 'skill-expand-testcase-review');
  assert.equal(expandBtnAfter.getAttribute('aria-expanded'), 'true');
  const itemAfter = descendants(bodyNode).find(n => n.getAttribute && n.getAttribute('data-testid') === 'skill-item-testcase-review');
  const descAfter = descendants(itemAfter).find(n => String(n.className || '').includes('cmd-palette-desc'));
  assert.ok(descAfter && !descAfter.className.includes('is-clamped'), 'expanded description must remove is-clamped');

  // Clicking collapse restores clamping; clicking the skill item attaches it and closes.
  expandBtnAfter.onclick({stopPropagation() {}});
  const itemCollapsed = descendants(bodyNode).find(n => n.getAttribute && n.getAttribute('data-testid') === 'skill-item-testcase-review');
  assert.ok(descendants(itemCollapsed).find(n => String(n.className || '').includes('is-clamped')));
  itemCollapsed.onclick();
  assert.equal(descendants(composer.el).filter(n => n.className === 'cx-skill-chip').length, 1);
});

test('PKL-001 Web style.css prevents cmd-palette-card flex collapse and stabilizes Terminal keys layout', () => {
  const css = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');
  const cardMatch = css.match(/\.cmd-palette-card\s*\{[^}]+\}/);
  assert.ok(cardMatch && /flex-shrink\s*:\s*0/.test(cardMatch[0]), '.cmd-palette-card must set flex-shrink: 0 so many skills do not collapse to 2px stripes');

  const tkPanelMatch = css.match(/\.tk-panel\s*\{[^}]+\}/);
  assert.ok(tkPanelMatch && /height\s*:/.test(tkPanelMatch[0]) && /flex-direction\s*:\s*column/.test(tkPanelMatch[0]) && /overflow\s*:\s*hidden/.test(tkPanelMatch[0]),
    '.tk-panel must use a fixed flex-column height so switching tabs never jumps the dialog');

  const tkGridMatch = css.match(/\.tk-grid\s*\{[^}]+\}/);
  assert.ok(tkGridMatch && /overflow-y\s*:\s*auto/.test(tkGridMatch[0]), '.tk-grid must scroll independently inside .tk-panel');

  assert.match(css, /\.tk-grid\[data-group="characters"\]\s*\{[^}]*repeat\(6,/, 'characters grid must use denser 6-column layout');
  assert.match(css, /\.tk-aliases\s*\{[^}]*grid-column\s*:\s*1\s*\/\s*-1/, '.tk-aliases must span full grid width without clipping');
});

test('SSD-004 Web Server Switcher hides when zero remotes exist, appears with remotes, and routes API calls via /api/remote/<id>', async () => {
  const h = harness({}, 'en-US');
  h.context.location.hostname = '127.0.0.1';
  h.context.document.body = h.node('body');
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = tag => {
    const node = origCreate(tag);
    if (tag === 'dialog') {
      node.showModal = () => { node.open = true; };
      node.close = () => { node.open = false; };
    }
    return node;
  };
  h.api.setToken('owner-tok');
  let remotesReply = {local: {name: 'MyMac', host: 'MyMac'}, remotes: []};
  const seenUrls = [];
  h.context.fetch = async url => {
    seenUrls.push(String(url));
    if (String(url).includes('/api/remotes')) {
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => remotesReply};
    }
    return {ok: true, status: 200, headers: {get: () => null}, json: async () => []};
  };

  // 1. Zero remotes -> switcher pills remain hidden on both Focus and Workbench bars.
  await h.api.fetchRemotes(false);
  assert.equal(h.node('server-switcher').hidden, true);
  assert.equal(h.node('wb-server-switcher').hidden, true);

  // 2. With 1 remote `bwh`, switcher pills appear and switching routes /api/agents via /api/remote/bwh/api/agents.
  remotesReply = {
    local: {name: 'MyMac', host: 'MyMac'},
    remotes: [{id: 'bwh', name: 'bwh', url: 'https://tunnel.example/p1'}],
  };
  await h.api.fetchRemotes(false);
  assert.equal(h.node('server-switcher').hidden, false);
  assert.equal(h.node('wb-server-switcher').hidden, false);
  assert.match(h.node('server-switcher').textContent, /MyMac/);

  h.api.switchServer('bwh');
  assert.equal(h.api.activeRemoteID(), 'bwh');
  assert.match(h.node('server-switcher').textContent, /bwh/);

  seenUrls.length = 0;
  await h.api.api('/api/agents');
  await h.api.api('/api/remotes');
  assert.ok(seenUrls[0].endsWith('/api/remote/bwh/api/agents'), 'expected proxied agents URL, got ' + seenUrls[0]);
  assert.ok(seenUrls[1].endsWith('/api/remotes') && !seenUrls[1].includes('/api/remote/bwh'), 'local /api/remotes must never proxy through remote');

  // 3. Switching back to local restores direct /api/agents calls.
  h.api.switchServer('');
  assert.equal(h.api.activeRemoteID(), '');
  seenUrls.length = 0;
  await h.api.api('/api/agents');
  assert.ok(seenUrls[0].endsWith('/api/agents') && !seenUrls[0].includes('/api/remote/'), 'expected local agents URL, got ' + seenUrls[0]);
});

test('WMU-001 Web renderCode uses theme-reactive CSS vars and Settings reflects Guest vs Owner from SHARE.all', async () => {
  const css = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');
  for (const v of ['--syn-plain', '--syn-keyword', '--syn-string', '--syn-number', '--syn-comment', '--syn-property']) {
    assert.ok(css.includes(v), 'style.css must define ' + v);
  }
  let shareReply = {all: false, input: true, view_panes: ['%1'], panes: ['%1']};
  const h = harness({}, 'en-US');
  h.context.fetch = async url => ({
    ok: true,
    status: 200,
    headers: {get: () => null},
    json: async () => (String(url).includes('/api/share') ? shareReply : {}),
    text: async () => '',
  });

  // 1. renderCode sets CSS var colors and tok-* classes instead of fixed theme hexes.
  const pre = h.context.document.createElement('pre');
  h.api.renderCode(pre, 'const n = 42; // hi', 'js');
  assert.ok(pre.children.length > 0, 'renderCode must emit token spans');
  for (const span of pre.children) {
    assert.match(span.className, /^tok-/);
    assert.match(span.style.color, /^var\(--syn-/);
  }

  // 2. Guest share updates Settings connection summary to Guest access.
  h.api.enableShare();
  h.api.fetchShare();
  await flush();
  assert.ok(h.node('settings-conn-summary').textContent.includes('Guest access'), 'expected Guest access in Settings summary, got: ' + h.node('settings-conn-summary').textContent);

  // 3. Owner share updates Settings connection summary to Owner access.
  shareReply = {all: true, input: true, view_panes: [], panes: []};
  h.api.fetchShare();
  await flush();
  assert.ok(h.node('settings-conn-summary').textContent.includes('Owner access'), 'expected Owner access in Settings summary, got: ' + h.node('settings-conn-summary').textContent);
});

test('SSP-002 Web Switch Server isolates per-server Workbench/compose keys, updates remote badges, and resets cleanly when removing active remote', async () => {
  let remotesList = [{id: 'bwh', name: 'bwh-us-west', url: 'https://bwh.example'}];
  const h = harness({}, 'en-US');
  h.context.location.hostname = '127.0.0.1';
  h.context.document.body = h.node('body');
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = tag => {
    const node = origCreate(tag);
    if (tag === 'dialog') {
      node.showModal = () => { node.open = true; };
      node.close = () => { node.open = false; };
    }
    return node;
  };
  h.api.setToken('owner-tok');
  h.api.setShareOwner();
  h.context.fetch = async (url, opts) => {
    const u = String(url);
    if (opts && opts.method === 'DELETE' && u.includes('/api/remotes?id=bwh')) {
      remotesList = [];
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({ok: true}), text: async () => ''};
    }
    if (u.includes('/api/remotes')) {
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({local: {name: 'MyMac'}, remotes: remotesList}), text: async () => ''};
    }
    return {ok: true, status: 200, headers: {get: () => null}, json: async () => ([]), text: async () => ''};
  };

  await h.api.fetchRemotes(false);
  const localWbKey = h.api.wbKey();
  const localComposeNs = h.api.composeNamespace();
  h.api.updateIdentity();
  assert.equal(localWbKey, 'gtmux.board');
  assert.equal(h.api.serverLabel(), '127.0.0.1');

  // Switch to remote bwh: storage keys isolate, identity/conn badges update.
  h.api.switchServer('bwh');
  assert.equal(h.api.wbKey(), 'gtmux.board:bwh');
  assert.ok(h.api.composeNamespace().endsWith(':srv:bwh'), 'compose namespace must be scoped to active remote');
  assert.notEqual(h.api.composeNamespace(), localComposeNs);
  assert.equal(h.api.serverLabel(), 'bwh-us-west');
  assert.equal(h.node('identity').textContent, 'remote workspace');
  assert.equal(h.node('wb-identity').textContent, 'remote workspace');

  // Removing the active remote from Settings cleanly switches back to Local.
  const rows = h.node('settings-remotes-list').children;
  assert.equal(rows.length, 1);
  const rmBtn = rows[0].children.find(c => c.getAttribute && c.getAttribute('data-testid') === 'settings-remote-remove-bwh');
  assert.ok(rmBtn, 'expected remove button for bwh');
  rmBtn.onclick();
  await flush();
  await flush();
  assert.equal(h.api.activeRemoteID(), '');
  assert.equal(h.api.wbKey(), 'gtmux.board');
  assert.equal(h.node('identity').textContent, 'local workspace');
});

test('SSP2-002 Web server switcher displays cross-server waiting badge and Settings supports inline remote rename', async () => {
  let remotesList = [{id: 'bwh', name: 'bwh', url: 'https://bwh.example', probed: true, online: true, waiting: 2, total: 3}];
  let patchPayload = null;
  const h = harness({}, 'en-US');
  h.context.location.hostname = '127.0.0.1';
  h.context.document.body = h.node('body');
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = tag => {
    const node = origCreate(tag);
    if (tag === 'dialog') {
      node.showModal = () => { node.open = true; };
      node.close = () => { node.open = false; };
    }
    return node;
  };
  h.api.setToken('owner-tok');
  h.api.setShareOwner();
  h.context.fetch = async (url, opts) => {
    const u = String(url);
    if (opts && opts.method === 'PATCH' && u.includes('/api/remotes')) {
      patchPayload = JSON.parse(opts.body);
      remotesList = remotesList.map(r => (r.id === patchPayload.id ? Object.assign({}, r, {name: patchPayload.name}) : r));
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({remote: remotesList[0]}), text: async () => ''};
    }
    if (u.includes('/api/remotes')) {
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({local: {name: 'MyMac'}, remotes: remotesList}), text: async () => ''};
    }
    return {ok: true, status: 200, headers: {get: () => null}, json: async () => ([]), text: async () => ''};
  };

  await h.api.fetchRemotes(true);
  const sw = h.node('server-switcher');
  assert.equal(sw.getAttribute('data-other-waiting'), '2');
  assert.match(sw.getAttribute('aria-label'), /2 waiting on other servers/);

  // Switching to bwh clears other-waiting badge since bwh is now the active server.
  h.api.switchServer('bwh');
  assert.equal(h.node('server-switcher').getAttribute('data-other-waiting'), '0');

  // Settings row renders Rename button and submits PATCH /api/remotes.
  const rows = h.node('settings-remotes-list').children;
  const rnBtn = rows[0].children.find(c => c.getAttribute && c.getAttribute('data-testid') === 'settings-remote-rename-bwh');
  assert.ok(rnBtn, 'expected inline Rename button in Settings');
  rnBtn.onclick();
  const dialogs = h.context.document.body.children.filter(c => String(c.tagName || c.tag || '').toLowerCase() === 'dialog');
  assert.ok(dialogs.length >= 1, 'expected rename dialog');
  const dlg = dialogs[dialogs.length - 1];
  const findByTestId = (node, id) => {
    if (!node) return null;
    if (node.getAttribute && node.getAttribute('data-testid') === id) return node;
    for (const ch of (node.children || [])) {
      const hit = findByTestId(ch, id);
      if (hit) return hit;
    }
    return null;
  };
  const input = findByTestId(dlg, 'remote-rename-input');
  const submit = findByTestId(dlg, 'remote-rename-submit');
  assert.ok(input && submit, 'expected rename input and save button');
  input.value = 'US West BWH';
  submit.onclick();
  await flush();
  await flush();
  assert.deepEqual(patchPayload, {id: 'bwh', name: 'US West BWH'});
  assert.match(h.node('server-switcher').textContent, /US West BWH/);
});

test('USU-003 web composer verifies /api/send/status, offers Dismiss, and auto-reconciles unconfirmed sends', async () => {
  // (a) /api/send returns outcome-unconfirmed, but /api/send/status confirms delivery -> silently marks sent
  const h1 = harness({ok: true});
  h1.context.fetch = async (url, options) => {
    h1.requests.push({url, options});
    if (String(url).includes('/api/send/status')) {
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({status: 'confirmed', send_id: new URL(String(url), 'https://test.invalid').searchParams.get('send_id'), delivery: {state: 'submitted'}})};
    }
    if (String(url).endsWith('/api/send')) {
      return {ok: false, status: 400, headers: {get: () => null}, json: async () => ({code: 'outcome-unconfirmed', error: 'unconfirmed'})};
    }
    return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({})};
  };
  const c1 = h1.api.makeComposer(() => '%21', () => {}, false);
  c1.input.value = '能否优化一下工作流，针对一些常见改动快速迭代';
  composerNode(c1, 'cx-send').onclick({stopPropagation() {}});
  await flush(); await flush();
  assert.equal(c1.input.value, '', 'confirmed send keeps composer cleared');
  assert.equal(composerNode(c1, 'cx-note').className, 'cx-note info', 'shows calm info rather than error');
  assert.match(composerNode(c1, 'cx-note').textContent, /Sent/);
  c1.dispose();

  // (b) /api/send/status returns unknown -> shows Dismiss button that clears note and unmodified restored text
  const h2 = harness({ok: true});
  h2.context.fetch = async (url, options) => {
    h2.requests.push({url, options});
    if (String(url).includes('/api/send/status')) {
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({status: 'unknown'})};
    }
    if (String(url).endsWith('/api/send')) {
      return {ok: false, status: 400, headers: {get: () => null}, json: async () => ({code: 'outcome-unconfirmed', error: 'unconfirmed'})};
    }
    return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({})};
  };
  const c2 = h2.api.makeComposer(() => '%21', () => {}, false);
  const promptText = '能否优化一下工作流，针对一些常见改动快速迭代';
  c2.input.value = promptText;
  composerNode(c2, 'cx-send').onclick({stopPropagation() {}});
  await flush(); await flush();
  const note2 = composerNode(c2, 'cx-note');
  assert.equal(note2.hidden, false);
  assert.match(note2.textContent, /Send not confirmed/);
  const dismissBtn = (note2.children || []).find(ch => ch.className === 'cx-dismiss');
  assert.ok(dismissBtn, 'expected standalone Dismiss button on unconfirmed note');
  dismissBtn.onclick({stopPropagation() {}});
  assert.equal(composerNode(c2, 'cx-note').hidden, true);
  assert.equal(c2.input.value, '', 'Dismiss clears unmodified restored text');

  // (c) Another unconfirmed send auto-clears once transcript records the prompt (and paneEcho rejects drafts)
  assert.equal(
    h2.api.webPaneEchoConfirmed(promptText, 'ready\n', `ready\n› ${promptText}\n────────\ngpt-5.4 · 87% left`, true),
    false,
    'unsubmitted draft must not auto-confirm',
  );
  c2.input.value = promptText;
  composerNode(c2, 'cx-send').onclick({stopPropagation() {}});
  await flush(); await flush();
  assert.equal(composerNode(c2, 'cx-note').hidden, false);
  h2.api.reconcilePendingPrompts('%21', [{prompt: promptText, response: 'Working', time: '2026-12-06T12:00:00Z'}]);
  assert.equal(c2.input.value, '', 'auto-reconcile clears unmodified restored text');
  assert.equal(composerNode(c2, 'cx-note').className, 'cx-note info');
  assert.match(composerNode(c2, 'cx-note').textContent, /Delivered/);
  c2.dispose();
});

test('CHO-001 Web command palette runs typed custom /command [args] directly', async () => {
  const h = harness({ok: true}, 'en-US');
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = tag => {
    const node = origCreate(tag);
    if (tag === 'dialog') { node.showModal = () => {}; node.close = () => { if (node.onclose) node.onclose(); }; }
    return node;
  };
  let posted = null;
  h.context.fetch = async (url, options) => {
    h.requests.push({url, options});
    if (String(url).includes('/api/pane/commands')) {
      return {
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({
          agent: 'agy',
          skill_prefix: '/',
          commands: [
            {id: 'tui.rename', kind: 'tui', slash: '/rename', title: 'Rename conversation', description: 'Rename', input_hint: 'New name…', source: 'builtin'},
          ],
          skills: [],
        }),
      };
    }
    if (String(url).endsWith('/api/command')) {
      posted = JSON.parse(options.body);
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({status: 'ok'})};
    }
    return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({})};
  };
  const c = h.api.makeComposer(() => '%14', () => {}, false);
  const findByTestId = (node, id) => {
    if (!node) return null;
    if (node.getAttribute && node.getAttribute('data-testid') === id) return node;
    for (const ch of (node.children || [])) {
      const hit = findByTestId(ch, id);
      if (hit) return hit;
    }
    return null;
  };
  const findByClass = (node, cls) => {
    if (!node) return null;
    if (node.className && String(node.className).split(/\s+/).includes(cls)) return node;
    for (const ch of (node.children || [])) {
      const hit = findByClass(ch, cls);
      if (hit) return hit;
    }
    return null;
  };
  findByTestId(c.el, 'cx-commands').onclick({stopPropagation() {}});
  await flush(); await flush();
  const dialogs = h.context.document.body.children.filter(n => String(n.tagName || n.tag || '').toLowerCase() === 'dialog');
  const dlg = dialogs[dialogs.length - 1];
  const search = findByClass(dlg, 'cmd-palette-search');
  assert.ok(search, 'expected command palette search input');
  search.value = '/rename Sprint Review';
  search.oninput();
  const customBtn = findByTestId(dlg, 'cmd-item-custom-run');
  assert.ok(customBtn, 'expected direct Run card for /rename Sprint Review');
  customBtn.onclick();
  await flush();
  assert.equal(posted.slash, '/rename');
  assert.equal(posted.arguments, 'Sprint Review');
  c.dispose();
});

test('CSI-001 Web composer places / icon button in cx-row beside attach instead of cx-keys', () => {
  const h = harness({ok: true}, 'en-US');
  const c = h.api.makeComposer(() => '%14', () => {}, false);
  const keysEl = composerNode(c, 'cx-keys');
  const rowEl = composerNode(c, 'cx-row');
  assert.ok(keysEl && rowEl);
  assert.equal((keysEl.children || []).some(ch => ch.className === 'cx-commands'), false, 'cx-keys should contain only keyboard controls');
  const attachIdx = (rowEl.children || []).findIndex(ch => ch.className === 'cx-attach');
  const cmdIdx = (rowEl.children || []).findIndex(ch => ch.className === 'cx-commands');
  assert.ok(attachIdx >= 0 && cmdIdx === attachIdx + 1, 'cx-commands should sit right after cx-attach in cx-row');
  assert.equal(c.input.placeholder, 'Message or /…');
  c.dispose();
});

test('PHH-001 Web command palette closes on pane switch, ignores stale catalog responses, and retries failed loads', async () => {
  let currentPane = '%1';
  let paneAResolve = null;
  let paneBAttempts = 0;
  const h = harness({ok: true}, 'en-US');
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = tag => {
    const node = origCreate(tag);
    if (tag === 'dialog') {
      const listeners = {};
      const origAdd = node.addEventListener;
      node.addEventListener = (ev, fn) => {
        (listeners[ev] = listeners[ev] || []).push(fn);
        if (origAdd) origAdd.call(node, ev, fn);
      };
      node.showModal = () => {};
      node.close = () => {
        (listeners.close || []).slice().forEach(fn => fn());
      };
    }
    return node;
  };
  h.context.fetch = url => {
    if (String(url).includes('/api/pane/commands?id=%251')) {
      return new Promise(resolve => {
        paneAResolve = resolve;
      });
    }
    if (String(url).includes('/api/pane/commands?id=%252')) {
      paneBAttempts += 1;
      if (paneBAttempts === 1) {
        return Promise.reject(new Error('offline'));
      }
      return Promise.resolve({
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({
          pane_id: '%2',
          agent: 'codex',
          skill_prefix: '$',
          commands: [{id: 'builtin.new', kind: 'command', slash: '/new', title: 'New', description: 'Fresh session', source: 'builtin'}],
          skills: [],
        }),
      });
    }
    return Promise.resolve({ok: true, status: 200, headers: {get: () => null}, json: async () => ({})});
  };
  const c = h.api.makeComposer(() => currentPane, () => {}, false);
  const findByTestId = (node, id) => {
    if (!node) return null;
    if (node.getAttribute && node.getAttribute('data-testid') === id) return node;
    for (const ch of (node.children || [])) {
      const hit = findByTestId(ch, id);
      if (hit) return hit;
    }
    return null;
  };
  const openDialogs = () => h.context.document.body.children.filter(n => !n.removed && String(n.tagName || n.tag || '').toLowerCase() === 'dialog');

  // Open palette on %1 while its catalog request is still pending.
  findByTestId(c.el, 'cx-commands').onclick({stopPropagation() {}});
  await flush();
  assert.equal(openDialogs().length, 1);

  // Switch pane to %2 before %1 resolves: existing dialog must close cleanly and ignore stale %1 response.
  currentPane = '%2';
  c.sync();
  assert.equal(openDialogs().length, 0);
  paneAResolve({
    ok: true,
    status: 200,
    headers: {get: () => null},
    json: async () => ({
      pane_id: '%1',
      agent: 'claude',
      skill_prefix: '/',
      commands: [{id: 'builtin.cost', kind: 'command', slash: '/cost', title: 'Cost', description: 'Show cost', source: 'builtin'}],
      skills: [],
    }),
  });
  await flush(); await flush();

  // Open palette on %2: first request fails -> shows retryable error, never %1's /cost.
  findByTestId(c.el, 'cx-commands').onclick({stopPropagation() {}});
  await flush(); await flush();
  const dlg = openDialogs()[0];
  assert.ok(dlg, 'expected dialog on pane %2');
  assert.ok(findByTestId(dlg, 'cmd-palette-error'), 'expected error banner on failed fetch');
  assert.equal(findByTestId(dlg, 'cmd-item-cost'), null, 'stale pane %1 command must never appear');

  // Clicking Retry loads %2's catalog and clears the error banner.
  findByTestId(dlg, 'cmd-palette-retry').onclick();
  await flush(); await flush();
  assert.equal(findByTestId(dlg, 'cmd-palette-error'), null, 'error banner should clear after retry succeeds');
  assert.ok(findByTestId(dlg, 'cmd-item-new'), 'expected pane %2 /new command after retry');
  c.dispose();
});

test('HHW-001 Web HQ Hub desktop floating window drags, resizes, maximizes, persists geometry, reuses singleton, and falls back to modal on narrow screens', async () => {
  const h = harness({ok: true}, 'en-US');
  h.api.setShareOwner();
  h.context.window.innerWidth = 1440;
  h.context.window.innerHeight = 900;
  const winListeners = new Map();
  h.context.window.addEventListener = (ev, fn) => {
    if (!winListeners.has(ev)) winListeners.set(ev, []);
    winListeners.get(ev).push(fn);
  };
  h.context.window.removeEventListener = (ev, fn) => {
    if (!winListeners.has(ev)) return;
    winListeners.set(ev, winListeners.get(ev).filter(x => x !== fn));
  };
  const emitWin = (ev, payload) => {
    (winListeners.get(ev) || []).slice().forEach(fn => fn(payload));
  };
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  const origCreate = h.context.document.createElement;
  let showCalls = 0, showModalCalls = 0;
  h.context.document.createElement = tag => {
    const node = origCreate(tag);
    const listeners = {};
    node.addEventListener = (ev, fn) => { (listeners[ev] = listeners[ev] || []).push(fn); };
    node.dispatch = (ev, payload) => { (listeners[ev] || []).slice().forEach(fn => fn(payload)); };
    node.insertBefore = (child, ref) => {
      const idx = node.children.indexOf(ref);
      if (idx >= 0) node.children.splice(idx, 0, child);
      else node.children.push(child);
      return child;
    };
    if (tag === 'dialog') {
      node.show = () => { showCalls++; node.open = true; };
      node.showModal = () => { showModalCalls++; node.open = true; };
      node.close = () => { node.open = false; node.dispatch('close', {}); };
    }
    return node;
  };
  h.context.window.GtmuxHQMatter = {
    renderMatterList: () => h.context.document.createElement('div'),
    renderMatterDetail: () => h.context.document.createElement('div'),
  };
  h.context.window.GtmuxHQHub = {
    renderBoardView: () => h.context.document.createElement('div'),
    renderKnowledgeIndex: () => h.context.document.createElement('div'),
    renderKnowledgeDetail: () => h.context.document.createElement('div'),
    renderEventsView: () => h.context.document.createElement('div'),
  };
  h.context.fetch = async url => ({
    ok: true,
    status: 200,
    headers: {get: () => null},
    json: async () => (String(url).includes('/api/hq/board') ? {markdown: '# Board'} : {matters: []}),
  });
  const findByTestId = (node, id) => {
    if (!node) return null;
    if (node.getAttribute && node.getAttribute('data-testid') === id) return node;
    for (const ch of (node.children || [])) {
      const hit = findByTestId(ch, id);
      if (hit) return hit;
    }
    return null;
  };
  const openDialogs = () => bodyNode.children.filter(n => !n.removed && n.open);

  // 1. Desktop opens non-modal floating window with 8 resize handles and maximize button.
  h.api.openHQMatters();
  await flush();
  assert.equal(showCalls, 1);
  assert.equal(showModalCalls, 0);
  const dlg = openDialogs()[0];
  assert.ok(dlg && dlg.classList.contains('hq-hub-floating'));
  for (const dir of ['n', 's', 'e', 'w', 'ne', 'nw', 'se', 'sw']) {
    assert.ok(findByTestId(dlg, 'hq-hub-resize-' + dir), 'missing resize handle ' + dir);
  }
  const maxBtn = findByTestId(dlg, 'hq-hub-maximize');
  assert.ok(maxBtn, 'missing maximize button');

  // 2. Dragging header moves window and persists geometry.
  const head = dlg.children[0];
  const initLeft = parseInt(dlg.style.left, 10);
  const initTop = parseInt(dlg.style.top, 10);
  head.dispatch('pointerdown', {button: 0, clientX: 300, clientY: 120, target: head, preventDefault() {}});
  emitWin('pointermove', {clientX: 360, clientY: 155});
  emitWin('pointerup', {});
  assert.equal(parseInt(dlg.style.left, 10), initLeft + 60);
  assert.equal(parseInt(dlg.style.top, 10), initTop + 35);

  // 3. Dragging SE resize handle resizes window and toggles .is-wide past 880px.
  const se = findByTestId(dlg, 'hq-hub-resize-se');
  const prevW = parseInt(dlg.style.width, 10);
  const prevH = parseInt(dlg.style.height, 10);
  se.dispatch('pointerdown', {button: 0, clientX: 900, clientY: 700, preventDefault() {}, stopPropagation() {}});
  emitWin('pointermove', {clientX: 1020, clientY: 760});
  emitWin('pointerup', {});
  assert.equal(parseInt(dlg.style.width, 10), prevW + 120);
  assert.equal(parseInt(dlg.style.height, 10), Math.min(prevH + 60, 900 - 12 - parseInt(dlg.style.top, 10)));
  assert.equal(dlg.classList.contains('is-wide'), true);

  // 4. Maximize & Restore toggle.
  maxBtn.onclick({stopPropagation() {}});
  assert.equal(dlg.classList.contains('is-maximized'), true);
  assert.equal(maxBtn.getAttribute('aria-pressed'), 'true');
  maxBtn.onclick({stopPropagation() {}});
  assert.equal(dlg.classList.contains('is-maximized'), false);
  assert.equal(parseInt(dlg.style.width, 10), prevW + 120);

  // 5. Singleton reuse on repeated openHQMatters call (no second window spawned).
  h.api.openHQMatters(null, 'board');
  await flush();
  assert.equal(openDialogs().length, 1);

  // 6. Escape closes non-modal floating window.
  dlg.dispatch('keydown', {key: 'Escape', stopPropagation() {}, preventDefault() {}});
  assert.equal(openDialogs().length, 0);

  // 7. Reopening restores persisted geometry clamped to smaller viewport (900x600).
  h.context.window.innerWidth = 900;
  h.context.window.innerHeight = 600;
  h.api.openHQMatters();
  const reopened = openDialogs()[0];
  assert.ok(parseInt(reopened.style.width, 10) <= 900 - 24);
  assert.ok(parseInt(reopened.style.height, 10) <= 600 - 24);
  reopened.close();

  // 8. Narrow mobile viewport (<=600px) falls back to modal bottom sheet via showModal().
  h.context.window.innerWidth = 390;
  h.context.window.innerHeight = 844;
  h.api.openHQMatters();
  assert.equal(showModalCalls, 1);
  const mobileDlg = openDialogs()[0];
  assert.equal(mobileDlg.classList.contains('hq-hub-floating'), false);
  mobileDlg.close();
});

test('WDC-001 Web windows and Workbench agent tiles default to Chat while preserving shell Terminal and explicit overrides', () => {
  const fresh = harness({}, 'en-US');
  assert.equal(fresh.api.modes().preferred, 'chat');

  const agentTile = fresh.api.addTile({pane_id: '%7', agent: 'Codex', status: 'idle', session: 'demo'});
  assert.equal(agentTile.mode, 'chat');

  const droppedTile = fresh.api.addTile({pane_id: '%8', agent: 'Claude', status: 'idle', session: 'demo'}, {x: 40, y: 50});
  assert.equal(droppedTile.mode, 'chat');

  const shellTile = fresh.api.addTile({pane_id: '%9', agent: '', status: 'idle', session: 'demo'});
  assert.equal(shellTile.mode, 'term');

  const savedTermTile = fresh.api.addTile({pane_id: '%10', agent: 'Codex', status: 'idle', session: 'demo'}, {x: 10, y: 10, mode: 'term'});
  assert.equal(savedTermTile.mode, 'term');

  fresh.api.openAgent({pane_id: '%11', agent: 'Codex', status: 'idle'});
  assert.equal(fresh.api.modes().selected, 'chat');

  fresh.api.openAgent({pane_id: '%12', agent: '', status: 'idle'});
  assert.equal(fresh.api.modes().selected, 'term');

  const preferTerm = harness({}, 'en-US', {'gtmux.paneMode': 'term'});
  assert.equal(preferTerm.api.modes().preferred, 'term');
  const termDefaultTile = preferTerm.api.addTile({pane_id: '%13', agent: 'Codex', status: 'idle', session: 'demo'});
  assert.equal(termDefaultTile.mode, 'term');
  preferTerm.api.openAgent({pane_id: '%14', agent: 'Codex', status: 'idle'});
  assert.equal(preferTerm.api.modes().selected, 'term');
});

test('CSP-003 Web Composer stages prompt-bearing commands as chips and keeps a single / button beside + across viewports', async () => {
  const css = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');
  assert.doesNotMatch(css, /\.composer\s+\.cx-commands\s*\{\s*display:\s*none/, '.cx-commands must remain visible beside + on desktop');
  assert.doesNotMatch(css, /\.cx-desktop-commands\b/, 'duplicate desktop right-side / button must be removed');

  let currentPane = '%1';
  let failNextCommand = false;
  const postedCommands = [];
  const postedSends = [];
  const h = harness({ok: true}, 'en-US');
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = tag => {
    const node = origCreate(tag);
    if (tag === 'dialog') {
      node.showModal = () => { node.open = true; };
      node.close = () => { node.open = false; if (node.onclose) node.onclose(); };
    }
    return node;
  };
  h.context.fetch = async (url, options = {}) => {
    const u = String(url);
    if (u.includes('/api/pane/commands')) {
      return {
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({
          agent: 'agy',
          skill_prefix: '/',
          commands: [
            {id: 'tui.boost', kind: 'tui', slash: '/boost', title: 'Boost', description: 'Deep mode', input_hint: 'Task for deep thinking…', source: 'builtin'},
            {id: 'custom.project.deploy', kind: 'custom', slash: '/deploy', title: '/deploy', description: 'Deploy app', source: 'project'},
            {id: 'tui.status', kind: 'tui', slash: '/status', title: 'Status', description: 'Show status', source: 'builtin'},
          ],
          skills: [],
        }),
      };
    }
    if (u.endsWith('/api/command')) {
      const body = JSON.parse(options.body);
      if (failNextCommand) {
        failNextCommand = false;
        return {ok: false, status: 409, headers: {get: () => null}, json: async () => ({error: 'busy'})};
      }
      postedCommands.push(body);
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({status: 'ok'})};
    }
    if (u.endsWith('/api/send')) {
      postedSends.push(JSON.parse(options.body));
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({status: 'ok'})};
    }
    return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({})};
  };

  const findByTestId = (node, id) => {
    if (!node) return null;
    if (node.getAttribute && node.getAttribute('data-testid') === id) return node;
    for (const ch of (node.children || [])) {
      const hit = findByTestId(ch, id);
      if (hit) return hit;
    }
    return null;
  };
  const openDialogs = () => (bodyNode.children || []).filter(n => String(n.tagName || n.tag || '').toLowerCase() === 'dialog' && n.open);

  const c = h.api.makeComposer(() => currentPane, () => {}, false);
  const rowEl = composerNode(c, 'cx-row');
  const desktopTools = composerNode(c, 'cx-desktop-tools');
  assert.equal((desktopTools.children || []).some(ch => String(ch.className || '').includes('cx-desktop-commands')), false, 'desktop tools must not duplicate /');
  const attachIdx = (rowEl.children || []).findIndex(ch => ch.className === 'cx-attach');
  const cmdIdx = (rowEl.children || []).findIndex(ch => ch.className === 'cx-commands');
  assert.ok(attachIdx >= 0 && cmdIdx === attachIdx + 1, 'single .cx-commands must sit right after .cx-attach');

  // 1. Select /boost -> stages removable chip, updates placeholder, does not fire prematurely.
  findByTestId(c.el, 'cx-commands').onclick({stopPropagation() {}});
  await flush(); await flush();
  findByTestId(openDialogs()[0], 'cmd-item-boost').onclick();
  assert.equal(postedCommands.length, 0);
  assert.ok(findByTestId(c.el, 'command-chip-boost'));
  assert.equal(c.input.placeholder, 'Task for deep thinking…');

  // 2. Type text and submit -> POST /api/command with slash=/boost and arguments=typed text.
  c.input.value = 'optimize startup';
  composerNode(c, 'cx-send').onclick({stopPropagation() {}});
  await flush(); await flush();
  assert.equal(postedSends.length, 0);
  assert.equal(postedCommands.length, 1);
  assert.equal(postedCommands[0].slash, '/boost');
  assert.equal(postedCommands[0].arguments, 'optimize startup');
  assert.equal(findByTestId(c.el, 'command-chip-boost'), null);

  // 3. Failed submit restores staged command chip; pane switch clears it.
  findByTestId(c.el, 'cx-commands').onclick({stopPropagation() {}});
  await flush(); await flush();
  findByTestId(openDialogs()[0], 'cmd-item-deploy').onclick();
  assert.ok(findByTestId(c.el, 'command-chip-deploy'));
  failNextCommand = true;
  c.input.value = 'staging';
  composerNode(c, 'cx-send').onclick({stopPropagation() {}});
  await flush(); await flush();
  assert.ok(findByTestId(c.el, 'command-chip-deploy'), 'failed submit must restore staged command chip');

  currentPane = '%2';
  c.sync();
  assert.equal(findByTestId(c.el, 'command-chip-deploy'), null, 'pane switch must clear staged command chip');

  // 4. Zero-arg command (/status) executes immediately.
  findByTestId(c.el, 'cx-commands').onclick({stopPropagation() {}});
  await flush(); await flush();
  findByTestId(openDialogs()[0], 'cmd-item-status').onclick();
  await flush(); await flush();
  assert.equal(postedCommands.length, 2);
  assert.equal(postedCommands[1].slash, '/status');
  c.dispose();
});

test('CCR-004 Web Chat renders persisted kind=command turns, live command receipts with extracted output, and opens live disclosure for interactive TUI commands', async () => {
  const h = harness({ok: true}, 'en-US');
  const ag = {pane_id: '%14', agent: 'Antigravity', session: 'gtmux', status: 'idle', source: 'tmux'};
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = function (tag) {
    const node = origCreate.call(this, tag);
    if (String(tag).toLowerCase() === 'dialog') {
      node.open = false;
      node.showModal = () => { node.open = true; };
      node.close = () => { node.open = false; if (node.onclose) node.onclose(); };
    }
    return node;
  };
  h.context.fetch = async (url, options = {}) => {
    const u = String(url);
    if (u.includes('/api/pane/commands')) {
      return {
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({
          agent: 'agy',
          skill_prefix: '/',
          commands: [
            {id: 'tui.rename', kind: 'command', slash: '/rename', title: 'Rename', description: 'Rename chat', input_hint: 'New title…', source: 'builtin'},
            {id: 'tui.model', kind: 'tui', slash: '/model', title: 'Model', description: 'Pick model', interactive_tui: true, source: 'builtin'},
          ],
          skills: [],
        }),
      };
    }
    if (u.endsWith('/api/command')) {
      const body = JSON.parse(options.body);
      if (body.slash === '/rename') {
        return {
          ok: true,
          status: 200,
          headers: {get: () => null},
          json: async () => ({
            status: 'ok',
            delivery: {
              state: 'submitted',
              send_id: body.send_id,
              command: '/rename gtmux general dev',
              output: 'Conversation renamed to: gtmux general dev',
            },
          }),
        };
      }
      return {
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({
          status: 'ok',
          delivery: {state: 'submitted', send_id: body.send_id, command: '/model'},
        }),
      };
    }
    if (u.includes('/api/pane?')) {
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({text: 'Select a model:\n1. Claude\n2. Gemini', cols: 80})};
    }
    if (u.includes('/api/transcript')) {
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({turns: []})};
    }
    return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({})};
  };

  h.api.openAgent(ag, 'chat');
  await flush();

  const findAll = (node, pred, acc = []) => {
    if (!node) return acc;
    if (pred(node)) acc.push(node);
    for (const ch of (node.children || [])) findAll(ch, pred, acc);
    return acc;
  };
  const nodeText = (node) => {
    if (!node) return '';
    let s = String(node.textContent || '');
    for (const ch of (node.children || [])) s += ' ' + nodeText(ch);
    return s;
  };
  const openDialogs = () => (bodyNode.children || []).filter(n => String(n.tagName || n.tag || '').toLowerCase() === 'dialog' && n.open);

  // 1. Persisted kind:"command" turn renders in .chat-cmd-row instead of a chat bubble.
  h.api.drawChat([
    {kind: 'command', prompt: '/status', response: 'Session healthy', time: '2026-12-07T11:00:00Z'},
    {prompt: 'Hello', response: 'Hi!', time: '2026-12-07T11:01:00Z'},
  ]);
  const chatEl = h.node('chat');
  const persistedCmds = findAll(chatEl, n => n.getAttribute && n.getAttribute('data-testid') === 'chat-command-row');
  assert.equal(persistedCmds.length, 1, 'persisted command turn should render as chat-command-row');
  assert.ok(nodeText(persistedCmds[0]).includes('/status'));
  assert.ok(nodeText(persistedCmds[0]).includes('Session healthy'));
  assert.equal(findAll(chatEl, n => String(n.className || '').includes('ububble')).length, 1, 'only ordinary turn renders ububble');

  // 2. Stage /rename with args and submit -> renders live command receipt with extracted output.
  const c = h.api.makeComposer(() => '%14', () => {}, false);
  const findByTestId = (node, id) => findAll(node, n => n.getAttribute && n.getAttribute('data-testid') === id)[0] || null;
  findByTestId(c.el, 'cx-commands').onclick({stopPropagation() {}});
  await flush(); await flush();
  findByTestId(openDialogs()[0], 'cmd-item-rename').onclick();
  c.input.value = 'gtmux general dev';
  composerNode(c, 'cx-send').onclick({stopPropagation() {}});
  await flush(); await flush();
  const receipts = findAll(chatEl, n => n.getAttribute && n.getAttribute('data-testid') === 'chat-command-receipt');
  assert.equal(receipts.length, 1, 'live /rename receipt should appear in chat');
  assert.ok(nodeText(receipts[0]).includes('/rename gtmux general dev'));
  assert.ok(nodeText(receipts[0]).includes('Conversation renamed to: gtmux general dev'));

  // 3. Execute interactive /model -> records receipt and opens inline live disclosure.
  findByTestId(c.el, 'cx-commands').onclick({stopPropagation() {}});
  await flush(); await flush();
  findByTestId(openDialogs()[0], 'cmd-item-model').onclick();
  await flush(); await flush();
  const livePanels = findAll(chatEl, n => String(n.className || '').includes('chat-live'));
  assert.ok(livePanels.length >= 1 && livePanels[0].open === true, 'interactive TUI command must open inline live disclosure');
  c.dispose();
});

test('CHQ-006 Web command receipts expose Terminal on interactive TUI commands, settle late send-status confirmation, guard empty fallback, and deduplicate by persisted count', async () => {
  const h = harness({ok: true}, 'en-US');
  const ag = {pane_id: '%15', agent: 'Claude', session: 'gtmux', status: 'idle', source: 'tmux'};
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = function (tag) {
    const node = origCreate.call(this, tag);
    if (String(tag).toLowerCase() === 'dialog') {
      node.open = false;
      node.showModal = () => { node.open = true; };
      node.close = () => { node.open = false; if (node.onclose) node.onclose(); };
    }
    return node;
  };
  let failOnceWith502 = true;
  h.context.fetch = async (url, options = {}) => {
    const u = String(url);
    if (u.includes('/api/pane/commands')) {
      return {
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({
          agent: 'claude',
          skill_prefix: '/',
          commands: [
            {id: 'tui.model', kind: 'tui', slash: '/model', title: 'Model', description: 'Pick model', interactive_tui: true, source: 'builtin'},
            {id: 'tui.rename', kind: 'command', slash: '/rename', title: 'Rename', description: 'Rename chat', input_hint: 'New title…', source: 'builtin'},
          ],
          skills: [],
        }),
      };
    }
    if (u.endsWith('/api/command')) {
      const body = JSON.parse(options.body);
      if (body.slash === '/rename' && failOnceWith502) {
        failOnceWith502 = false;
        throw new Error('network reset');
      }
      return {
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({
          status: 'ok',
          text: 'ancient scrollback line 1\nancient scrollback line 2',
          delivery: {state: 'submitted', send_id: body.send_id, command: body.slash},
        }),
      };
    }
    if (u.includes('/api/send/status')) {
      return {
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({status: 'confirmed', send_id: new URL(String(url), 'https://test.invalid').searchParams.get('send_id'), delivery: {state: 'submitted'}}),
      };
    }
    if (u.includes('/api/pane?')) {
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({text: 'Select a model:\n1. Opus', cols: 80})};
    }
    if (u.includes('/api/transcript')) {
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({turns: []})};
    }
    return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({})};
  };

  h.api.openAgent(ag, 'chat');
  await flush();
  const findAll = (node, pred, acc = []) => {
    if (!node) return acc;
    if (pred(node)) acc.push(node);
    for (const ch of (node.children || [])) findAll(ch, pred, acc);
    return acc;
  };
  const nodeText = (node) => {
    if (!node) return '';
    let s = String(node.textContent || '');
    for (const ch of (node.children || [])) s += ' ' + nodeText(ch);
    return s;
  };
  const findByTestId = (node, id) => findAll(node, n => n.getAttribute && n.getAttribute('data-testid') === id)[0] || null;
  const openDialogs = () => (bodyNode.children || []).filter(n => String(n.tagName || n.tag || '').toLowerCase() === 'dialog' && n.open);

  const c = h.api.makeComposer(() => '%15', () => {}, false);
  const chatEl = h.node('chat');

  // 1. Run interactive /model: must NOT scrape ancient scrollback and MUST expose both Live view and Terminal buttons.
  findByTestId(c.el, 'cx-commands').onclick({stopPropagation() {}});
  await flush(); await flush();
  findByTestId(openDialogs()[0], 'cmd-item-model').onclick();
  await flush(); await flush();
  let receipts = findAll(chatEl, n => n.getAttribute && n.getAttribute('data-testid') === 'chat-command-receipt');
  assert.equal(receipts.length, 1);
  assert.ok(!nodeText(receipts[0]).includes('ancient scrollback'), 'server delivery.command must not fall back to ancient scrollback');
  assert.ok(findByTestId(receipts[0], 'chat-command-live'), 'interactive receipt must keep Live view button');
  assert.ok(findByTestId(receipts[0], 'chat-command-terminal'), 'interactive receipt must also expose View Terminal button');

  // 2. Clock-skewed persisted /model turn deduplicates live receipt cleanly via priorPersisted count.
  h.api.drawChat([{kind: 'command', prompt: '/model', response: 'Model changed', time: '2020-01-01T00:00:00Z'}]);
  receipts = findAll(chatEl, n => n.getAttribute && n.getAttribute('data-testid') === 'chat-command-receipt');
  assert.equal(receipts.length, 0, 'persisted /model turn must deduplicate live receipt even under clock skew');

  // 3. Stage /rename -> 502 error -> late /api/send/status confirms delivery -> receipt clears error and becomes done.
  findByTestId(c.el, 'cx-commands').onclick({stopPropagation() {}});
  await flush(); await flush();
  findByTestId(openDialogs()[0], 'cmd-item-rename').onclick();
  c.input.value = 'new-title';
  composerNode(c, 'cx-send').onclick({stopPropagation() {}});
  await flush(); await flush(); await flush();
  receipts = findAll(chatEl, n => n.getAttribute && n.getAttribute('data-testid') === 'chat-command-receipt');
  const renameReceipt = receipts.find(r => nodeText(r).includes('/rename new-title'));
  assert.ok(renameReceipt, 'expected live /rename receipt');
  assert.ok(!String(renameReceipt.className || '').includes('is-error'), 'late send-status confirmation must clear failed receipt error state');
  c.dispose();
});

test('ISP-002 Web inline popover loads catalog on leading slash, filters as user types, navigates via keyboard, and applies or dismisses cleanly', async () => {
  const flush = () => new Promise(resolve => setImmediate(resolve));
  const h = harness({ok: true}, 'en-US');
  h.api.setShareOwner();
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  const origCreate = h.context.document.createElement.bind(h.context.document);
  h.context.document.createElement = tag => {
    const node = origCreate(tag);
    const listeners = {};
    node.addEventListener = (ev, fn) => {
      if (!listeners[ev]) listeners[ev] = [];
      listeners[ev].push(fn);
    };
    node._emit = (ev, payload) => {
      (listeners[ev] || []).slice().forEach(fn => fn(payload || {}));
    };
    if (String(tag).toLowerCase() === 'dialog') {
      node.showModal = () => { node.open = true; };
      node.close = () => { node.open = false; (listeners.close || []).slice().forEach(fn => fn()); };
    }
    return node;
  };
  let catalogFetches = 0;
  const sentCommands = [];
  const sentTexts = [];
  h.context.fetch = (url, opts) => {
    const u = String(url);
    if (u.includes('/api/pane/commands?id=%259')) {
      catalogFetches += 1;
      return Promise.resolve({
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({
          pane_id: '%9',
          agent: 'codex',
          skill_prefix: '$',
          commands: [
            {id: 'builtin.rename', kind: 'command', action: 'rename', slash: '/rename', title: 'Rename', description: 'Rename session', input_hint: 'New title', source: 'builtin'},
            {id: 'builtin.status', kind: 'command', action: 'status', slash: '/status', title: 'Status', description: 'Show status', source: 'builtin'},
            {id: 'control.exit', kind: 'control', action: 'exit', slash: '/exit', title: 'Exit', description: 'Close CLI', requires_confirm: true, source: 'builtin'},
          ],
          skills: [
            {slug: 'openspec-propose', name: 'openspec-propose', description: 'Propose change', argument_hint: '<change>', source: 'project'},
            {slug: 'review-diff', name: 'review-diff', description: 'Review diff', source: 'user'},
          ],
        }),
      });
    }
    if (u.includes('/api/command')) {
      sentCommands.push(JSON.parse(opts.body));
      return Promise.resolve({ok: true, status: 200, headers: {get: () => null}, json: async () => ({ok: true})});
    }
    if (u.includes('/api/send')) {
      sentTexts.push(JSON.parse(opts.body));
      return Promise.resolve({ok: true, status: 200, headers: {get: () => null}, json: async () => ({ok: true})});
    }
    return Promise.resolve({ok: true, status: 200, headers: {get: () => null}, json: async () => ({})});
  };
  const findByTestId = (node, id) => {
    if (!node) return null;
    if (node.getAttribute && node.getAttribute('data-testid') === id) return node;
    for (const ch of (node.children || [])) {
      const hit = findByTestId(ch, id);
      if (hit) return hit;
    }
    return null;
  };
  const openDialogs = () => (bodyNode.children || []).filter(n => !n.removed && String(n.tagName || n.tag || '').toLowerCase() === 'dialog' && n.open);
  const typeText = val => {
    c.input.value = val;
    c.input._emit('input');
  };
  const keydown = (key, extra) => {
    let prevented = false;
    c.input._emit('keydown', Object.assign({key, isComposing: false, keyCode: 0, preventDefault() { prevented = true; }, stopPropagation() {}}, extra || {}));
    return prevented;
  };

  const c = h.api.makeComposer(() => '%9', () => {}, false);

  // 1. Type '/' -> lazily fetches catalog once and renders inline commands + skills.
  typeText('/');
  await flush(); await flush();
  assert.equal(catalogFetches, 1);
  assert.ok(findByTestId(c.el, 'composer-slash-popover'), 'expected inline slash popover');
  assert.ok(findByTestId(c.el, 'inline-cmd-rename'), 'expected /rename command inline');
  assert.ok(findByTestId(c.el, 'inline-skill-openspec-propose'), 'expected skill inline on /');

  // 2. Type '/re' -> popover stays open and filters to /rename + $review-diff; ArrowDown + Enter selects $review-diff skill chip and clears '/re'.
  typeText('/re');
  assert.ok(findByTestId(c.el, 'inline-cmd-rename'), 'expected /rename on /re');
  assert.ok(findByTestId(c.el, 'inline-skill-review-diff'), 'expected $review-diff on /re');
  assert.equal(findByTestId(c.el, 'inline-cmd-status'), null, 'non-matching /status must filter out');
  assert.equal(keydown('ArrowDown'), true);
  assert.equal(keydown('Enter'), true);
  assert.equal(c.input.value, '', 'trigger token /re must clear after selection');
  assert.equal(findByTestId(c.el, 'composer-slash-popover'), null, 'popover should hide after selection');
  assert.ok(findByTestId(c.el, 'composer-slash-hint') === null, 'hint should hide after selection');

  // 3. Type '/re' again -> Tab stages /rename command chip and clears '/re'.
  typeText('/re');
  assert.equal(keydown('Tab'), true);
  assert.ok(findByTestId(c.el, 'command-chip-rename'), 'Tab should stage highlighted /rename command');
  assert.equal(c.input.value, '', 'trigger token /re must clear after staging');
  findByTestId(c.el, 'command-chip-remove-rename').onclick({stopPropagation() {}});

  // 4. Type '/ex' -> Enter opens confirmation dialog for destructive /exit instead of executing immediately.
  typeText('/ex');
  assert.ok(findByTestId(c.el, 'inline-cmd-exit'), 'expected /exit inline');
  assert.equal(keydown('Enter'), true);
  assert.equal(sentCommands.length, 0, 'destructive /exit must wait for confirmation');
  assert.equal(openDialogs().length, 1, 'expected confirmation dialog for /exit');
  findByTestId(openDialogs()[0], 'cmd-confirm-run').onclick();
  await flush(); await flush();
  assert.equal(sentCommands.length, 1);
  assert.equal(sentCommands[0].slash, '/exit');
  assert.equal(c.input.value, '', 'trigger token /ex must clear on confirmed run');

  // 5. Escape dismisses popover for current text until text changes; Browse All opens full palette with query.
  typeText('$open');
  assert.ok(findByTestId(c.el, 'inline-skill-openspec-propose'), 'expected $openspec-propose on $open');
  assert.equal(findByTestId(c.el, 'inline-cmd-status'), null, '$ trigger must list skills only');
  assert.equal(keydown('Escape'), true);
  assert.equal(findByTestId(c.el, 'composer-slash-popover'), null, 'Escape must dismiss popover');
  typeText('$ope');
  assert.ok(findByTestId(c.el, 'composer-slash-popover'), 'popover should reopen when text changes');
  findByTestId(c.el, 'composer-slash-hint').onclick({stopPropagation() {}});
  assert.equal(openDialogs().length, 1, 'Browse All footer must open full palette');
  assert.equal(findByTestId(openDialogs()[0], 'cmd-palette-search').value, 'ope');
  openDialogs()[0].close();

  // 6. When no catalog item matches (/unlisted), Enter does NOT get swallowed by popover.
  typeText('/unlisted');
  assert.ok(findByTestId(c.el, 'composer-slash-popover'), 'empty state popover visible');
  assert.equal(keydown('Enter'), false, 'plain Enter must not be swallowed when 0 items match');
  c.dispose();
});

test('UIC-001 All Panes renders SVG fold chevrons, structured window-ID pills, and quick filters (All / Agents / Shell / Needs attention) composing with search', () => {
  const h = harness({ok: true}, 'en-US');
  const agents = [
    {pane_id: '%1', session: 'alpha', agent: 'claude', status: 'working', task: 'Build UI'},
    {pane_id: '%2', session: 'beta', agent: 'codex', status: 'waiting', task: 'Need approval'},
  ];
  const panes = [
    {pane_id: '%1', session: 'alpha', window: 0, pane: 0, loc: 'alpha:0.0', win_id: '@1', win_name: 'code', tier: 'agent', agent: 'claude', command: 'claude', title: 'Build UI', cwd: '/tmp/alpha'},
    {pane_id: '%2', session: 'beta', window: 0, pane: 0, loc: 'beta:0.0', win_id: '@2', win_name: 'review', tier: 'agent', agent: 'codex', command: 'codex', title: 'Need approval', cwd: '/tmp/beta'},
    {pane_id: '%3', session: 'ops', window: 0, pane: 0, loc: 'ops:0.0', win_id: '@3', win_name: 'shell', tier: 'plain', command: 'bash', title: 'logs', cwd: '/tmp/ops'},
  ];
  h.api.setAgents(agents);
  h.api.setPanes(panes);
  h.api.renderPanes();
  const root = h.node('panes-list');
  const filters = h.node('panes-filters');
  const findByTestId = (node, id) => {
    if (!node) return null;
    if (node.getAttribute && node.getAttribute('data-testid') === id) return node;
    for (const ch of (node.children || [])) {
      const hit = findByTestId(ch, id);
      if (hit) return hit;
    }
    return null;
  };
  const sessionHeaders = () => root.children.filter(n => String(n.className || '').includes('pb-session'));
  const paneRows = () => root.children.filter(n => n.className === 'pb-row');

  // 1. Session headers use inline SVG fold chevrons (no bare Unicode triangles) and pill window IDs.
  assert.equal(sessionHeaders().length, 3);
  for (const hdr of sessionHeaders()) {
    assert.match(hdr.innerHTML, /class="pb-chev-fold"[^>]*><svg/, 'expected SVG inside .pb-chev-fold');
    assert.doesNotMatch(hdr.innerHTML, /[▸▾▴◂]/, 'bare Unicode fold triangles must not appear');
    assert.match(hdr.innerHTML, /class="pb-wid-pill"/, 'expected structured .pb-wid-pill');
  }

  // 2. Quick filter pills appear including Needs attention because %2 is waiting.
  assert.ok(findByTestId(filters, 'panes-filter-all'));
  assert.ok(findByTestId(filters, 'panes-filter-agent'));
  assert.ok(findByTestId(filters, 'panes-filter-shell'));
  assert.ok(findByTestId(filters, 'panes-filter-waiting'));

  // 3. Filter to Shell -> only ops/%3 remains.
  findByTestId(filters, 'panes-filter-shell').onclick();
  assert.equal(sessionHeaders().length, 1);
  assert.equal(paneRows().length, 1);
  assert.match(sessionHeaders()[0].innerHTML, /ops/);

  // 4. Filter to Needs attention -> only beta/%2 remains.
  findByTestId(filters, 'panes-filter-waiting').onclick();
  assert.equal(sessionHeaders().length, 1);
  assert.equal(paneRows().length, 1);
  assert.match(sessionHeaders()[0].innerHTML, /beta/);

  // 5. Filter to Agents + search "alpha" -> composes accurately to alpha/%1 only.
  findByTestId(filters, 'panes-filter-agent').onclick();
  assert.equal(paneRows().length, 2);
  h.node('panes-search').value = 'alpha';
  h.api.renderPanes();
  assert.equal(sessionHeaders().length, 1);
  assert.equal(paneRows().length, 1);
  assert.match(sessionHeaders()[0].innerHTML, /alpha/);

  // 6. Clear search and switch back to All -> all 3 sessions return.
  h.node('panes-search').value = '';
  findByTestId(filters, 'panes-filter-all').onclick();
  assert.equal(sessionHeaders().length, 3);
  assert.equal(paneRows().length, 3);
});

test('UIC-002 Web style.css enforces UI Craft invariants for All Panes, HQ Hub tabs, and responsive KPI containment', () => {
  const css = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');
  assert.doesNotMatch(css, /button\.pb-session\s*\{[^}]*background\s*:\s*transparent/, 'distant button.pb-session must not strip opaque sticky background');
  const pbSess = css.match(/\.pb-session\s*\{[^}]+\}/);
  assert.ok(pbSess, '.pb-session rule required');
  assert.match(pbSess[0], /border-bottom\s*:\s*1px solid var\(--divider\)/);
  assert.match(pbSess[0], /background\s*:\s*var\(--bg\)/);
  assert.match(pbSess[0], /min-height\s*:\s*44px/);
  assert.match(css, /\.pb-session:hover\s*\{[^}]*background\s*:/, '.pb-session must define hover feedback');
  assert.match(css, /\.pb-chev-fold svg\s*\{[^}]*width\s*:\s*14px/, '.pb-chev-fold svg must be >= 14px');
  const panesList = css.match(/#panes-list\s*\{[^}]+\}/);
  assert.ok(panesList && /max-width\s*:\s*960px/.test(panesList[0]), '#panes-list must bound wide desktop reading measure');
  const hqTabs = css.match(/\.hq-hub-tabs\s*\{[^}]+\}/);
  assert.ok(hqTabs, '.hq-hub-tabs rule required');
  assert.doesNotMatch(hqTabs[0], /padding\s*:\s*0(?:px)?\s+/, '.hq-hub-tabs must not hug header divider with padding-top: 0');
  assert.match(hqTabs[0], /padding\s*:\s*10px\s+20px/, '.hq-hub-tabs must apply symmetric vertical padding');
  const kpis = css.match(/\.hq-machine-kpis\s*\{[^}]+\}/);
  assert.ok(kpis && /minmax\(min\(136px,\s*100%\),\s*1fr\)/.test(kpis[0]), '.hq-machine-kpis must prevent narrow-container clipping');
});

test('UIC-003 Workbench sidebar multi-pane window headers render SVG chevrons rather than bare Unicode triangles', () => {
  const h = harness({ok: true}, 'en-US');
  const agents = [
    {pane_id: '%1', session: 'dev', loc: 'dev:0.0', agent: 'claude', status: 'working', task: 'Pane A'},
    {pane_id: '%2', session: 'dev', loc: 'dev:0.1', agent: 'codex', status: 'working', task: 'Pane B'},
  ];
  h.api.setWorkbenchAgents(agents);
  h.api.renderTree(agents);
  const tree = h.node('tree');
  const winHeaders = allNodes(tree).filter(n => n.className === 'tree-win');
  assert.equal(winHeaders.length, 1);
  assert.match(winHeaders[0].innerHTML, /class="tree-win-chev"[^>]*><svg/, 'expected SVG chevron inside .tree-win');
  assert.doesNotMatch(winHeaders[0].innerHTML, /[▸▾▴◂]/, 'bare Unicode fold triangles must not appear in .tree-win');
});

test('CQL-001 Web Chat deduplicates agent.queued_prompts against the active trailing persisted turn without hiding genuinely different queued prompts', () => {
  const h = harness({ok: true, status: 200, headers: {get: () => ''}, json: async () => ({ok: true}), text: async () => ''}, 'zh-CN');
  const queuedAgent = {
    pane_id: '%15',
    agent: 'Antigravity',
    status: 'working',
    queued_prompts: [
      'all pane页面需要优化，做掉。',
      '下一步再看看设置页',
    ],
  };
  const turns = [
    {prompt: 'all pane页面需要优化，做掉。', response: '', time: '2026-12-08T10:59:00Z'},
  ];
  h.api.setAgents([queuedAgent]);
  h.api.setPin('%15', queuedAgent, 'chat', turns);
  h.api.drawChat(turns);
  const focusedQueued = allNodes(h.node('chat')).filter(n => n.classList && n.classList.contains('chat-queued'));
  assert.equal(focusedQueued.length, 1, 'stale queued prompt matching trailing persisted turn must be deduplicated');
  assert.match(textOf(focusedQueued[0]), /下一步再看看设置页/);

  // Truncated TUI queued snippet must also match and deduplicate against the active working turn even if partial text started streaming.
  const truncatedAgent = {
    ...queuedAgent,
    queued_prompts: ['all pane页面需要优化...'],
  };
  const workingTurns = [
    {prompt: 'all pane页面需要优化，做掉。', response: '收到，马上看。', time: '2026-12-08T10:59:00Z'},
  ];
  h.api.setAgents([truncatedAgent]);
  h.api.setPin('%15', truncatedAgent, 'chat', workingTurns);
  h.api.drawChat(workingTurns);
  const afterWorking = allNodes(h.node('chat')).filter(n => n.classList && n.classList.contains('chat-queued'));
  assert.equal(afterWorking.length, 0, 'truncated queued snippet matching active working turn must be deduplicated');
});

test('CQL-003 Collapsed Web .chat-live auto-sizes to fit .live-bg-list without clipping background task rows and reserves matching bottom padding on .conversation-main', () => {
  const css = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');
  const liveRule = css.match(/\.chat-live\s*\{[^}]+\}/);
  assert.ok(liveRule, '.chat-live rule required');
  assert.match(liveRule[0], /height\s*:\s*auto\b/, 'collapsed .chat-live must auto-size instead of fixed 44px clipping');
  assert.match(liveRule[0], /min-height\s*:\s*var\(--live-strip-height\)/, 'collapsed .chat-live must preserve minimum strip height');
  const bgListRule = css.match(/\.live-bg-list\s*\{[^}]+\}/);
  assert.ok(bgListRule && /overflow-y\s*:\s*auto/.test(bgListRule[0]), '.live-bg-list must scroll cleanly when many tasks run');
  const openRule = css.match(/\.chat-live\[open\]\s*\{[^}]+\}/);
  assert.ok(openRule && /max-height\s*:\s*100%/.test(openRule[0]), 'open .chat-live must restore full max-height');

  // Verify paintLiveHeight syncs --live-strip-height on .conversation-main when bg_items render in collapsed state and clears on open.
  const h = harness({ok: true, status: 200, headers: {get: () => ''}, json: async () => ({ok: true}), text: async () => ''}, 'en-US');
  const styleProps = new Map();
  const host = {
    children: [],
    clientHeight: 600,
    style: {
      setProperty(k, v) { styleProps.set(k, v); },
      removeProperty(k) { styleProps.delete(k); },
      getPropertyValue(k) { return styleProps.get(k) || ''; },
    },
    parentElement: {closest() { return null; }, clientHeight: 600},
    closest() { return null; },
    appendChild(child) { child.parentElement = this; this.children.push(child); return child; },
    querySelector(sel) {
      if (sel === '.chat-live') return this.children.find(c => !c.removed && c.className === 'chat-live') || null;
      return null;
    },
  };
  const agent = {
    pane_id: '%15',
    agent: 'Antigravity',
    status: 'working',
    bg: true,
    bg_count: 1,
    bg_items: [{kind: 'command', label: 'RUN_ID="" for i in 1 2 3 4 5 6; do gh run list', detail: 'running'}],
  };
  h.api.syncChatLive(host, agent, () => true);
  const panel = host.querySelector('.chat-live');
  assert.ok(panel, 'expected .chat-live panel');
  panel.offsetHeight = 74;
  h.api.syncChatLive(host, agent, () => true);
  assert.equal(host.style.getPropertyValue('--live-strip-height'), '74px', 'collapsed multi-line live strip must update --live-strip-height');
  panel.children[0].onclick({preventDefault() {}});
  assert.equal(host.style.getPropertyValue('--live-strip-height'), '', 'opening live disclosure must reset inline --live-strip-height');
});

test('PMU-002 Web style.css spans single or odd trailing .profile-field full width without dangling borders', () => {
  const css = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');
  assert.match(css, /\.profile-field:only-child,\s*\.profile-field:last-child:nth-child\(odd\)\s*\{\s*grid-column:\s*1 \/ -1;\s*\}/);
  assert.match(css, /\.profile-field:last-child\s*\{\s*border-bottom:\s*0;\s*\}/);
  assert.match(css, /\.profile-copy:hover\s*\{/);
});

test('SWK-003 Web renders gtmux system wake turns as muted system-wake-row without human bubble or avatar', () => {
  const src = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
  assert.match(src, /function isSystemWakePrompt\(prompt, from\)/);
  assert.match(src, /data-testid', 'chat-system-wake'/);
  const fnMatch = src.match(/function isSystemWakePrompt\(prompt, from\) \{[\s\S]*?\n  \}/);
  assert.ok(fnMatch, 'expected isSystemWakePrompt definition');
  const isSystemWakePrompt = new Function('prompt', 'from', fnMatch[0].replace(/^function isSystemWakePrompt\(prompt, from\) \{/, '').replace(/\}$/, ''));

  const wake = '» · gtmux·tick workspace reconciliation | pending:3 | pull: gtmux hq workspace reconcile --json · #8a8bd9';
  assert.equal(isSystemWakePrompt(wake, {kind: 'system', label: 'gtmux'}), true);
  assert.equal(isSystemWakePrompt(wake, null), true);
  assert.equal(isSystemWakePrompt('[CONTROL gtmux:self-rotate] ctx 80%', null), true);
  assert.equal(isSystemWakePrompt('[gtmux workspace message m1; matter auth]\nCheck PR', null), false);
  assert.equal(isSystemWakePrompt('我睡觉了，你跟进整体工作', null), false);
});

test('SUH-001 Web app unwraps omission snapshot, preserves omissionDraft on failure, routes Save to KB directly to best-practices/corrections with why fallback, and keeps KB subtabs on load error', async () => {
  const hqHub = require('./hq-hub.js');
  const flush = () => new Promise(resolve => setImmediate(resolve)).then(() => new Promise(resolve => setImmediate(resolve)));
  const h = harness({ok: true}, 'en-US');
  h.api.setShareOwner();
  h.api.setToken('owner-tok');
  h.context.window.innerWidth = 1280;
  h.context.window.innerHeight = 900;
  h.context.window.addEventListener = () => {};
  h.context.window.removeEventListener = () => {};
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = tag => {
    const node = origCreate(tag);
    const listeners = {};
    node.addEventListener = (ev, fn) => { (listeners[ev] = listeners[ev] || []).push(fn); };
    node.dispatch = (ev, payload) => { (listeners[ev] || []).slice().forEach(fn => fn(payload)); };
    if (tag === 'dialog') {
      node.show = () => { node.open = true; };
      node.showModal = () => { node.open = true; };
      node.close = () => { node.open = false; node.dispatch('close', {}); };
    }
    return node;
  };
  h.context.window.GtmuxHQHub = hqHub;

  let failKBList = true;
  let failKBEntry = true;
  let failOmission = true;
  const capturePosts = [];
  const baseSnap = {
    tally: { given: 4, taken: 2, declined: 1, moot: 0, open: 0, omissions: 1 },
    categories: [
      { about: 'neglect', given: 4, taken: 2, declined: 1, omissions: 1, takenRate: 0.667, hasRate: true, effectiveMode: 'normal', userOverride: '' },
    ],
    recent_feedback: [
      { id: 'fb-declined', about: 'neglect', what: 'Warned during active work', why: 'Too noisy during sprint', outcome: 'declined', markedAt: 1760000000 },
      { id: 'fb-taken', about: 'hygiene', what: 'Flagged dirty worktree', words: 'Great catch', outcome: 'taken', markedAt: 1760000010 },
    ],
  };
  const updatedSnap = {
    tally: { given: 4, taken: 2, declined: 1, moot: 0, open: 0, omissions: 2 },
    categories: [
      { about: 'neglect', given: 4, taken: 2, declined: 1, omissions: 2, takenRate: 0.667, hasRate: true, effectiveMode: 'normal', userOverride: '' },
    ],
    recent_feedback: [
      { id: 'om-2', about: 'neglect', what: 'Missed failed nightly build', why: 'Needed morning alert', outcome: 'omission', harmTier: 'high', markedAt: 1760000100 },
      ...baseSnap.recent_feedback,
    ],
  };

  h.context.fetch = async (url, init) => {
    const u = String(url);
    if (u.includes('/api/hq/knowledge/entry')) {
      if (failKBEntry) return { ok: false, status: 500, json: async () => ({ error: 'boom' }) };
      return { ok: true, status: 200, json: async () => ({ id: 'pitfalls/a', title: 'A', body: 'Body' }) };
    }
    if (u.includes('/api/hq/knowledge/capture')) {
      const parsed = JSON.parse(init && init.body ? init.body : '{}');
      capturePosts.push(parsed);
      return { ok: true, status: 200, json: async () => ({ ok: true }) };
    }
    if (u.includes('/api/hq/knowledge')) {
      if (failKBList) return { ok: false, status: 500, json: async () => ({ error: 'boom' }) };
      return { ok: true, status: 200, json: async () => ({ entries: [{ id: 'pitfalls/a', topic: 'pitfalls', title: 'A', at: 1760000000 }], topics: [{ name: 'pitfalls', count: 1 }] }) };
    }
    if (u.includes('/api/hq/calibration/omission')) {
      if (failOmission) return { ok: false, status: 500, json: async () => ({ error: 'save failed' }) };
      return { ok: true, status: 200, json: async () => ({ id: 'om-2', snapshot: updatedSnap }) };
    }
    if (u.includes('/api/hq/calibration')) {
      return { ok: true, status: 200, json: async () => baseSnap };
    }
    return { ok: true, status: 200, json: async () => ({}) };
  };

  const findByTestId = (node, id) => {
    if (!node) return null;
    if (node.getAttribute && node.getAttribute('data-testid') === id) return node;
    for (const ch of (node.children || [])) {
      const hit = findByTestId(ch, id);
      if (hit) return hit;
    }
    return null;
  };
  const openDialogs = () => bodyNode.children.filter(n => !n.removed && n.open);

  // 1. KB list load failure preserves Knowledge Base | HQ Calibration subtabs.
  h.api.openHQMatters(null, 'knowledge');
  await flush();
  const dlg = openDialogs()[0];
  assert.ok(findByTestId(dlg, 'hq-kb-subtab-knowledge'), 'KB list error must retain Knowledge Base subtab');
  assert.ok(findByTestId(dlg, 'hq-kb-subtab-calibration'), 'KB list error must retain HQ Calibration subtab');

  // 2. KB entry load failure also preserves Knowledge Base | HQ Calibration subtabs.
  failKBList = false;
  const retryBtn = allNodes(dlg).find(n => n.className === 'dialog-secondary' && n.textContent === 'Retry');
  assert.ok(retryBtn);
  retryBtn.onclick();
  await flush();
  const kbRow = allNodes(dlg).find(n => n.className === 'hq-kb-row');
  assert.ok(kbRow);
  kbRow.onclick();
  await flush();
  assert.ok(findByTestId(dlg, 'hq-kb-subtab-knowledge'), 'KB entry error must retain Knowledge Base subtab');
  assert.ok(findByTestId(dlg, 'hq-kb-subtab-calibration'), 'KB entry error must retain HQ Calibration subtab');

  // 3. Switch to Calibration subtab, fail omission submit -> draft values survive re-render.
  findByTestId(dlg, 'hq-kb-subtab-calibration').onclick();
  await flush();
  const omWhat1 = findByTestId(dlg, 'hq-cal-omission-what');
  const omAbout1 = findByTestId(dlg, 'hq-cal-omission-about');
  const omHarm1 = findByTestId(dlg, 'hq-cal-omission-harm');
  const omWhy1 = findByTestId(dlg, 'hq-cal-omission-why');
  omWhat1.value = 'Missed failed nightly build';
  omAbout1.value = 'neglect';
  omHarm1.value = 'high';
  omWhy1.value = 'Needed morning alert';
  findByTestId(dlg, 'hq-cal-omission-form').onsubmit({ preventDefault() {} });
  await flush();

  assert.equal(findByTestId(dlg, 'hq-cal-omission-what').value, 'Missed failed nightly build', 'omission what draft must survive failure');
  assert.equal(findByTestId(dlg, 'hq-cal-omission-about').value, 'neglect', 'omission about draft must survive failure');
  assert.equal(findByTestId(dlg, 'hq-cal-omission-harm').value, 'high', 'omission harm draft must survive failure');
  assert.equal(findByTestId(dlg, 'hq-cal-omission-why').value, 'Needed morning alert', 'omission why draft must survive failure');
  assert.equal(findByTestId(dlg, 'hq-cal-omission-error').hidden, false);

  // 4. Succeeding omission POST unwraps { id, snapshot } without blanking KPIs and clears draft.
  failOmission = false;
  findByTestId(dlg, 'hq-cal-omission-form').onsubmit({ preventDefault() {} });
  await flush();
  assert.match(textOf(findByTestId(dlg, 'hq-cal-kpi-omissions')), /2/);
  assert.ok(findByTestId(dlg, 'hq-cal-fb-om-2'), 'unwrapped snapshot must render new omission feedback row');
  assert.equal(findByTestId(dlg, 'hq-cal-omission-what').value, '', 'omission draft must clear after success');
  assert.equal(findByTestId(dlg, 'hq-cal-omission-why').value, '', 'omission why draft must clear after success');

  // 5. Save to KB posts direct topic ('corrections' / 'best-practices') with zero 'preferences' request and why fallback.
  findByTestId(dlg, 'hq-cal-save-kb-fb-declined').onclick();
  await flush();
  findByTestId(dlg, 'hq-cal-save-kb-fb-taken').onclick();
  await flush();
  assert.equal(capturePosts.length, 2, 'must post exactly once per item without invalid preferences retry');
  assert.equal(capturePosts[0].topic, 'corrections');
  assert.match(capturePosts[0].lesson, /Too noisy during sprint/);
  assert.equal(capturePosts[1].topic, 'best-practices');
  assert.match(capturePosts[1].lesson, /Great catch/);
  assert.equal(capturePosts.some(p => p.topic === 'preferences'), false);
  dlg.close();

  // 6. prefillHQComposer shows localized non-blocking notice when preserving an existing unsent draft.
  for (const [lang, expectedNotice] of [
    ['en-US', 'Kept your existing draft in the composer.'],
    ['zh-CN', '已保留输入框中的原有草稿。'],
  ]) {
    const ph = harness({ok: true}, lang);
    ph.api.setShareOwner();
    ph.api.share().input = true;
    ph.api.share().panes = ['%9'];
    ph.context.window.GtmuxHQHub = hqHub;
    ph.api.setAgents([{ pane_id: '%9', agent: 'codex', role: 'supervisor', status: 'idle' }]);
    const ta = { value: 'Unsent draft text', isConnected: true, focus() {}, setSelectionRange() {}, dispatchEvent() {} };
    const notices = [];
    ph.api.setPaneComposer({
      el: { querySelector: sel => (sel === 'textarea' ? ta : null) },
      input: ta,
      focus() {},
      showNotice(msg) { notices.push(msg); },
    });
    const ok = ph.api.prefillHQComposer('New HQ prompt');
    assert.equal(ok, true);
    assert.equal(ta.value, 'Unsent draft text');
    assert.deepEqual(notices, [expectedNotice]);
  }
});

test('R3H-002 Web isSystemWakePrompt matches Go parity for coordination envelopes, harness tags, session binding trailers, and quote continuations', () => {
  const src = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
  const fnMatch = src.match(/function isSystemWakePrompt\(prompt, from\) \{[\s\S]*?\n  \}/);
  assert.ok(fnMatch, 'expected isSystemWakePrompt definition');
  const isSystemWakePrompt = new Function('prompt', 'from', fnMatch[0].replace(/^function isSystemWakePrompt\(prompt, from\) \{/, '').replace(/\}$/, ''));

  const systemCases = [
    '[gtmux HQ inbox notice req-1; HQ coordination]\n[gtmux HQ coordination] Read inbox',
    '[gtmux HQ coordination] New replies available.\nSecond line',
    '[gtmux HQ reply to agent request req-2; source %5]\nProceed with verification',
    '[gtmux agent note] HQ is available for async reports.\nDetails',
    '[gtmux goal-step s1; action a1; ref r1]\nExecute step',
    '[gtmux relay req-3]\nPayload line',
    '<system-reminder>hook note</system-reminder>\n» · gtmux·tick │ 1 pending\n[gtmux session binding] 0123456789abcdef0123456789abcdef',
    '<task-notification><task-id>t1</task-id></task-notification>\n» ◆ gtmux·waiting %14 │ goal:"line 1\n» · gtmux·tick" · #112233',
  ];
  for (const s of systemCases) {
    assert.equal(isSystemWakePrompt(s, null), true, `expected system wake for: ${s}`);
  }

  const humanCases = [
    '[gtmux workspace message msg-1; matter fleet]\nPlease review PR #2142',
    '<system-reminder>ctx</system-reminder>\n[gtmux workspace message msg-2; matter auth]\nFix auth bug',
    '» ◆ gtmux·waiting %14 │ goal:"check why\n» · gtmux·tick" · #112233\nUser typed follow-up instruction',
    'Explain why [gtmux goal-step 1] fired',
  ];
  for (const s of humanCases) {
    assert.equal(isSystemWakePrompt(s, null), false, `expected human prompt for: ${s}`);
  }
  // Explicit HQ sender stays HQ (not system wake).
  assert.equal(isSystemWakePrompt('[gtmux HQ reply to agent request req-2; source %5]\nProceed', {kind: 'hq', label: 'HQ'}), false);
});

test('CRL-003 Web Chat treats /rename <name> and /status as non-interactive, retires completed receipts on newer turns, next user send, next command, or 8s TTL (paused while expanded), and supports one-click close dismissal', async () => {
  const flush = () => new Promise(resolve => setImmediate(resolve));
  const h = harness({ok: true}, 'en-US');
  const ag = {pane_id: '%18', agent: 'Codex', session: 'objectionable', status: 'idle', source: 'tmux'};
  const bodyNode = h.node('body');
  h.context.document.body = bodyNode;
  const origCreate = h.context.document.createElement;
  h.context.document.createElement = function (tag) {
    const node = origCreate.call(this, tag);
    if (String(tag).toLowerCase() === 'dialog') {
      node.open = false;
      node.showModal = () => { node.open = true; };
      node.close = () => { node.open = false; if (node.onclose) node.onclose(); };
    }
    return node;
  };
  h.context.fetch = async (url, options = {}) => {
    const u = String(url);
    if (u.includes('/api/pane/commands')) {
      return {
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({
          agent: 'codex',
          skill_prefix: '$',
          commands: [
            // Simulate legacy server still stamping interactive_tui:true on /rename and /status.
            {id: 'tui.rename', kind: 'tui', slash: '/rename', title: 'Rename thread', description: 'Rename', input_hint: 'New thread name…', interactive_tui: true, source: 'builtin'},
            {id: 'tui.status', kind: 'tui', slash: '/status', title: 'Status', description: 'Show status', interactive_tui: true, source: 'builtin'},
            {id: 'tui.model', kind: 'tui', slash: '/model', title: 'Model', description: 'Switch model', interactive_tui: true, source: 'builtin'},
          ],
          skills: [],
        }),
      };
    }
    if (u.endsWith('/api/command')) {
      const body = JSON.parse(options.body);
      return {
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({
          status: 'ok',
          delivery: {
            state: 'submitted',
            send_id: body.send_id,
            command: body.arguments ? `${body.slash} ${body.arguments}` : body.slash,
            output: body.slash === '/status'
              ? 'Line 1\nLine 2\nLine 3\nLine 4'
              : 'GPT-6.3-Astra medium · objectionable website',
          },
        }),
      };
    }
    if (u.endsWith('/api/send')) {
      return {
        ok: true,
        status: 200,
        headers: {get: () => null},
        json: async () => ({status: 'ok', delivery: {state: 'submitted'}}),
      };
    }
    if (u.includes('/api/transcript')) {
      return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({turns: []})};
    }
    return {ok: true, status: 200, headers: {get: () => null}, json: async () => ({})};
  };

  assert.equal(h.api.isInteractiveSlashCommand({kind: 'tui', slash: '/model', interactive_tui: true}), true);
  assert.equal(h.api.isInteractiveSlashCommand({kind: 'tui', slash: '/rename', interactive_tui: true}, 'objectionable website'), false);
  assert.equal(h.api.isInteractiveSlashCommand({kind: 'tui', slash: '/status', interactive_tui: true}), false);

  h.api.openAgent(ag, 'chat');
  await flush();
  const findAll = (node, pred, acc = []) => {
    if (!node) return acc;
    if (pred(node)) acc.push(node);
    for (const ch of (node.children || [])) findAll(ch, pred, acc);
    return acc;
  };
  const findByTestId = (node, id) => findAll(node, n => n.getAttribute && n.getAttribute('data-testid') === id)[0] || null;
  const openDialogs = () => (bodyNode.children || []).filter(n => String(n.tagName || n.tag || '').toLowerCase() === 'dialog' && n.open);

  const c = h.api.makeComposer(() => '%18', () => {}, false);
  const chatEl = h.node('chat');

  // 1. Run /rename objectionable website: must NOT open inline live view and must NOT render Live view / Terminal links.
  findByTestId(c.el, 'cx-commands').onclick({stopPropagation() {}});
  await flush(); await flush();
  findByTestId(openDialogs()[0], 'cmd-item-rename').onclick();
  c.input.value = 'objectionable website';
  composerNode(c, 'cx-send').onclick({stopPropagation() {}});
  await flush(); await flush();

  let receipts = findAll(chatEl, n => n.getAttribute && n.getAttribute('data-testid') === 'chat-command-receipt');
  assert.equal(receipts.length, 1);
  assert.equal(findByTestId(receipts[0], 'chat-command-live'), null, '/rename must not render Live view link');
  assert.equal(findByTestId(receipts[0], 'chat-command-terminal'), null, '/rename with output must not render View Terminal link');
  const livePanels = findAll(chatEl, n => String(n.className || '').includes('chat-live') && n.open === true);
  assert.equal(livePanels.length, 0, '/rename must not pop open inline live disclosure');

  // 2. Running a subsequent command (/status) prunes the previous settled /rename receipt instead of stacking.
  findByTestId(c.el, 'cx-commands').onclick({stopPropagation() {}});
  await flush(); await flush();
  findByTestId(openDialogs()[0], 'cmd-item-status').onclick();
  await flush(); await flush();
  receipts = findAll(chatEl, n => n.getAttribute && n.getAttribute('data-testid') === 'chat-command-receipt');
  assert.equal(receipts.length, 1, 'previous done receipt must retire when next command executes');

  // 3. Expanding multiline /status pins it across the 8s TTL window; collapsing allows TTL retirement.
  const expandBtn = findByTestId(receipts[0], 'chat-command-expand');
  assert.ok(expandBtn, '4-line /status output must expose expand button');
  expandBtn.onclick();
  const afterTtlMs = Date.now() + h.api.COMMAND_RECEIPT_DONE_TTL_MS + 1000;
  assert.equal(h.api.visibleWebCommandReceipts('%18', [], afterTtlMs).length, 1, 'expanded (pinned) receipt must pause TTL auto-dismiss');
  expandBtn.onclick();
  assert.equal(h.api.visibleWebCommandReceipts('%18', [], afterTtlMs).length, 0, 'collapsed receipt must expire past 8s TTL');

  // 4. Sending a normal user prompt immediately retires settled done receipts so they never linger below newer messages.
  c.input.value = '下一步的规划给我一份';
  composerNode(c, 'cx-send').onclick({stopPropagation() {}});
  await flush(); await flush();
  receipts = findAll(chatEl, n => n.getAttribute && n.getAttribute('data-testid') === 'chat-command-receipt');
  assert.equal(receipts.length, 0, 'sending a user prompt must retire settled command receipts');

  // 5. Newer conversational turn arriving from external terminal also retires done receipts, while dismiss button removes settled receipts in one click and restores empty state.
  h.api.setLastTurns([]);
  h.api.recordCommandReceipt('%18', {id: 'manual-done', command: '/rename v2', output: 'Renamed', status: 'done', at: Date.now(), completedAt: Date.now(), priorConversationalTurns: 0});
  receipts = findAll(chatEl, n => n.getAttribute && n.getAttribute('data-testid') === 'chat-command-receipt');
  assert.equal(receipts.length, 1);
  const dismissBtn = findByTestId(receipts[0], 'chat-command-dismiss');
  assert.ok(dismissBtn, 'settled live receipt must render vector dismiss button');
  dismissBtn.onclick();
  receipts = findAll(chatEl, n => n.getAttribute && n.getAttribute('data-testid') === 'chat-command-receipt');
  assert.equal(receipts.length, 0, 'clicking dismiss button removes receipt immediately');

  h.api.recordCommandReceipt('%18', {id: 'turn-retire', command: '/rename v3', output: 'Renamed', status: 'done', at: Date.now(), completedAt: Date.now(), priorConversationalTurns: 0});
  h.api.setLastTurns([{prompt: 'External prompt', response: 'Reply', time: new Date(Date.now() + 2000).toISOString()}]);
  h.api.drawChat(h.api.turns());
  receipts = findAll(chatEl, n => n.getAttribute && n.getAttribute('data-testid') === 'chat-command-receipt');
  assert.equal(receipts.length, 0, 'newer conversational turn must retire prior done receipts');
  c.dispose();
});

test('HSE-003 stale receipts and similar prompts cannot retire browser recovery', async () => {
  const h = harness({ok: true});
  for (const body of [
    {status: 'confirmed', send_id: 'other'},
    {status: 'confirmed', send_id: 'one', delivery: {send_id: 'other'}},
    {status: 'confirmed', send_id: 'one'},
  ]) {
    h.context.fetch = async () => ({ok: true, status: 200, headers: {get: () => null}, json: async () => body});
    assert.equal((await h.api.checkSendStatus('%1', 'one')).confirmed, body.send_id === 'one' && !body.delivery);
  }
  const text = 'inspect the same project alpha';
  const check = (before, line) => h.api.webPaneEchoConfirmed(text, before, line + '\n• running', true);
  assert.equal(check('', '› ' + text), false);
  assert.equal(check('ready', '› inspect the same project beta'), false);
  assert.equal(check('ready', 'log: ' + text), false);
  assert.equal(check('ready', '› ' + text), true);
});
