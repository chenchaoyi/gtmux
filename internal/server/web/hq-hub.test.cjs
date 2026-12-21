'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const hqHub = require('./hq-hub.js');

function fakeDoc() {
  function makeNode(tag) {
    const node = {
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
      setAttribute(k, v) { this.attrs[k] = String(v); },
      getAttribute(k) { return this.attrs[k]; },
      appendChild(child) { this.children.push(child); return child; },
      set innerHTML(v) { if (v === '') this.children = []; },
    };
    return node;
  }
  return { createElement: makeNode };
}

function collect(node, out = []) {
  if (!node) return out;
  out.push(node);
  for (const child of node.children || []) collect(child, out);
  return out;
}

function allText(node) {
  return collect(node).map(n => n.textContent || '').filter(Boolean).join(' ');
}

test('WFP-001 renderBoardView renders markdown safely, shows updated age, and distinguishes empty board in EN and ZH', () => {
  const doc = fakeDoc();
  const now = 2_000_000;
  let refreshed = 0;
  const renderedMd = [];

  const emptyZh = hqHub.renderBoardView(doc, { exists: false }, { zh: true, nowSec: now });
  assert.match(allText(emptyZh), /暂未生成态势板/);

  const populatedEn = hqHub.renderBoardView(
    doc,
    { exists: true, updated_at: now - 300, text: '## Fleet Status\n\n<script>alert(1)</script>' },
    {
      zh: false,
      nowSec: now,
      renderMarkdown: txt => {
        renderedMd.push(txt);
        const pre = doc.createElement('div');
        pre.textContent = txt;
        return pre;
      },
      onRefresh: () => { refreshed++; },
    }
  );
  assert.equal(renderedMd.length, 1);
  assert.match(allText(populatedEn), /Updated 5m ago/);
  assert.match(allText(populatedEn), /Fleet Status/);
  const refreshBtn = collect(populatedEn).find(n => n.attrs['data-testid'] === 'hq-board-refresh');
  assert.ok(refreshBtn);
  refreshBtn.onclick();
  assert.equal(refreshed, 1);
});

test('WFP-001 renderKnowledgeIndex and renderKnowledgeDetail support bilingual resolution, sorting, topics, pending candidates, and safe detail view', () => {
  const doc = fakeDoc();
  const now = 2_000_000;
  const events = { query: null, topic: null, sort: null, selected: null, backed: 0 };

  const payload = {
    entries: [
      {
        id: 'pitfalls/alias-noop',
        topic: 'pitfalls',
        kind: 'pitfalls',
        title: 'Interactive shell alias silently skips rm',
        lang: 'en',
        alt_lang: 'zh',
        alt_title: '交互式别名让破坏性操作静默不执行',
        at: now - 600,
        hits: 2,
        promoted_at: now - 300,
      },
      {
        id: 'workflows/release-flow',
        topic: 'workflows',
        kind: 'howto',
        title: 'Release flow checklist',
        lang: 'en',
        at: now - 7200,
        hits: 9,
        landed_at: now - 1000,
        landed_ref: 'PR #2001',
        sensitive: true,
      },
    ],
    topics: [
      { name: 'pitfalls', count: 1, builtin: true },
      { name: 'workflows', count: 1, builtin: true },
      { name: 'empty-topic', count: 0, builtin: true },
    ],
    candidate_items: [
      { key: 'pitfalls/c1', topic: 'pitfalls', lesson: 'Use /bin/rm in scripts', source: 'transcript', pane: '%12', at: now - 120 },
    ],
  };

  // ZH view sorted by hits puts workflows/release-flow first and uses alt_title for pitfalls/alias-noop.
  const zhTree = hqHub.renderKnowledgeIndex(doc, payload, {
    zh: true,
    nowSec: now,
    sort: 'hits',
    onQueryChange: q => { events.query = q; },
    onTopicChange: tp => { events.topic = tp; },
    onSortChange: s => { events.sort = s; },
    onSelect: id => { events.selected = id; },
  });
  const nodes = collect(zhTree);
  const rows = nodes.filter(n => n.className === 'hq-kb-row');
  assert.equal(rows.length, 2);
  assert.equal(rows[0].attrs['data-kb-id'], 'workflows/release-flow');
  assert.equal(rows[1].attrs['data-kb-id'], 'pitfalls/alias-noop');
  assert.match(allText(rows[0]), /仅本机/);
  assert.match(allText(rows[0]), /已落地/);
  assert.match(allText(rows[1]), /交互式别名让破坏性操作静默不执行/);
  assert.match(allText(rows[1]), /待晋升/);

  // Pending captures section renders inside collapsible <details>.
  const candDetails = nodes.find(n => n.attrs['data-testid'] === 'hq-kb-candidates');
  assert.ok(candDetails && candDetails.tagName === 'DETAILS');
  assert.match(allText(candDetails), /待提炼线索 \(1\)/);
  assert.match(allText(candDetails), /Use \/bin\/rm in scripts/);

  // Clicking entry invokes onSelect; submitting search invokes onQueryChange.
  rows[1].onclick();
  assert.equal(events.selected, 'pitfalls/alias-noop');
  const searchForm = nodes.find(n => n.className === 'hq-kb-search-row');
  const searchInput = nodes.find(n => n.attrs['data-testid'] === 'hq-kb-search');
  searchInput.value = '  wrangler  ';
  searchForm.onsubmit({ preventDefault() {} });
  assert.equal(events.query, 'wrangler');

  // Topic chip toggle and sort toggle callbacks fire.
  const pitfallsChip = nodes.find(n => n.attrs['data-kb-topic'] === 'pitfalls');
  pitfallsChip.onclick();
  assert.equal(events.topic, 'pitfalls');
  const recentSort = nodes.find(n => n.attrs['data-kb-sort'] === 'recent');
  recentSort.onclick();
  assert.equal(events.sort, 'recent');

  // Detail view resolves alt_body in ZH and invokes onBack.
  const detail = hqHub.renderKnowledgeDetail(
    doc,
    {
      id: 'pitfalls/alias-noop',
      topic: 'pitfalls',
      kind: 'pitfalls',
      title: 'Interactive alias',
      lang: 'en',
      alt_lang: 'zh',
      alt_title: '交互式别名',
      body: 'English body',
      alt_body: '中文正文说明',
      at: now - 600,
      hits: 3,
      sources: [{ pane: '%12', lesson: 'Observed in shell' }],
    },
    {
      zh: true,
      nowSec: now,
      renderMarkdown: txt => {
        const el = doc.createElement('div');
        el.textContent = txt;
        return el;
      },
      onBack: () => { events.backed++; },
    }
  );
  assert.match(allText(detail), /交互式别名/);
  assert.match(allText(detail), /中文正文说明/);
  assert.match(allText(detail), /Observed in shell/);
  const backBtn = collect(detail).find(n => n.attrs['data-testid'] === 'hq-kb-back');
  backBtn.onclick();
  assert.equal(events.backed, 1);
});

test('WFP-001 renderEventsView filters by severity and HQ actions and renders untrusted summaries safely', () => {
  const doc = fakeDoc();
  const now = 2_000_000;
  const calls = { sev: null, acts: null };

  const tree = hqHub.renderEventsView(
    doc,
    [
      { event: 'Waiting', severity: 'important', agent: 'Claude Code', pane: '%902', session: 'Web QA', ts: now - 90, summary: '<b>Needs approval</b>' },
      { event: 'gtmux:audit:send', severity: 'routine', pane: '%901', ts: now - 30, outcome: 'landed' },
    ],
    {
      zh: false,
      nowSec: now,
      severity: 'notable',
      acts: false,
      onSeverityChange: s => { calls.sev = s; },
      onActsChange: a => { calls.acts = a; },
    }
  );
  const nodes = collect(tree);
  assert.match(allText(tree), /Important/);
  assert.match(allText(tree), /<b>Needs approval<\/b>/);
  assert.match(allText(tree), /1m ago/);

  const importantBtn = nodes.find(n => n.attrs['data-event-severity'] === 'important');
  importantBtn.onclick();
  assert.equal(calls.sev, 'important');

  const actsBtn = nodes.find(n => n.attrs['data-testid'] === 'hq-events-acts');
  actsBtn.onclick();
  assert.equal(calls.acts, true);

  const emptyTree = hqHub.renderEventsView(doc, [], { zh: true });
  assert.match(allText(emptyTree), /暂无匹配事件/);
});

test('KBP1-004 createKnowledgeWorkspace preserves search focus, renders localized calm views, handles masked vault reveal, backlinks, inspector, and remote actions', () => {
  const doc = fakeDoc();
  const now = 2_000_000;
  const calls = { view: null, query: null, selected: null, revealed: null, action: null, started: null, inspector: 0 };

  const data = {
    entries: [
      {
        id: 'pitfalls/alias-guard',
        revision: 'rev-alias-1',
        topic: 'pitfalls',
        kind: 'pitfalls',
        title: 'alias-guard: Use /bin/rm in scripts',
        lang: 'en',
        alt_lang: 'zh',
        alt_title: '交互式别名防护',
        snippet: 'Always invoke /bin/rm directly.',
        at: now - 3600,
        hits: 6,
        backlink_count: 1,
        audience: 'machine',
        promoted_at: now - 300,
      },
      {
        id: 'accounts/prod-secret',
        revision: 'rev-sec-1',
        topic: 'accounts',
        kind: 'facts',
        title: 'Production token',
        lang: 'en',
        at: now - 7200,
        sensitive: true,
        encrypted: true,
      },
    ],
    topics: [
      { name: 'pitfalls', count: 1, builtin: true },
      { name: 'accounts', count: 1, builtin: true },
    ],
    promotions: { pending: 1 },
    candidates: { pending: 1 },
    candidate_items: [
      { key: 'pitfalls/c1', topic: 'pitfalls', lesson: 'Check disk before build', pane: '%14', at: now - 120 },
    ],
  };
  const health = {
    carriers: [{ agent: 'claude', path: '~/.claude/CLAUDE.md', state: 'in-sync' }],
    budgets: { local_md_bytes: 2048, machine_md_bytes: 512, limit_bytes: 24576 },
    lint: { counts: { 'escalation-due': 1 }, escalation_due: [{ id: 'pitfalls/alias-guard', topic: 'pitfalls', title: 'Use /bin/rm', hits: 6 }] },
    vault: { initialized: true, key_reachable: true, backend: 'macos-keychain', sensitive_encrypted: 1 },
  };

  const ws = hqHub.createKnowledgeWorkspace(doc, {
    onViewChange: v => { calls.view = v; },
    onQueryInput: q => { calls.query = q; },
    onSelect: id => { calls.selected = id; },
    onReveal: id => { calls.revealed = id; },
    onRunAction: act => { calls.action = act; },
    onStartAction: (op, e) => { calls.started = { op, id: e.id }; },
    onToggleInspector: () => { calls.inspector++; },
    renderMarkdown: (txt, ctx) => {
      const box = doc.createElement('div');
      box.textContent = txt;
      const wl = doc.createElement('button');
      wl.setAttribute('data-testid', 'fake-wikilink');
      wl.onclick = () => ctx.onWikilink('workflows/cleanup');
      box.appendChild(wl);
      return box;
    },
  });

  const inputRef = ws.searchInput;
  ws.update({
    zh: true,
    nowSec: now,
    view: 'rules',
    data,
    health,
    selectedID: 'pitfalls/alias-guard',
    inspectorOpen: true,
    entry: {
      ...data.entries[0],
      body: 'Use /bin/rm.',
      alt_body: '脚本中请使用 /bin/rm。',
      backlinks: [{ id: 'workflows/cleanup', topic: 'workflows', title: 'Cleanup flow' }],
      links: [{ ref: 'cleanup', id: 'workflows/cleanup', topic: 'workflows', title: 'Cleanup flow' }],
    },
  });

  // Persistent search input node survives updates without tearing down DOM or losing focus.
  assert.equal(ws.searchInput, inputRef);
  inputRef.value = 'rm';
  inputRef.oninput();
  assert.equal(calls.query, 'rm');

  const nodes1 = collect(ws.el);
  const text1 = allText(ws.el);
  assert.match(text1, /避坑提醒/);
  assert.match(text1, /本机全部 Agent/);
  assert.match(text1, /交互式别名防护/);
  assert.match(text1, /Cleanup flow/);
  assert.match(text1, /rev-alias-1/);

  // Click carry action, wikilink, backlink, and retire action inside inspector.
  nodes1.find(n => n.attrs['data-testid'] === 'kb-ws-act-carry').onclick();
  assert.deepEqual(calls.action, { op: 'carry', id: 'pitfalls/alias-guard', revision: 'rev-alias-1' });
  nodes1.find(n => n.attrs['data-testid'] === 'fake-wikilink').onclick();
  assert.equal(calls.selected, 'workflows/cleanup');
  nodes1.find(n => n.attrs['data-kb-backlink'] === 'workflows/cleanup').onclick();
  assert.equal(calls.selected, 'workflows/cleanup');
  nodes1.find(n => n.attrs['data-testid'] === 'kb-ws-act-retire').onclick();
  assert.deepEqual(calls.started, { op: 'retire', id: 'pitfalls/alias-guard' });

  // Sensitive entry renders masked until explicit Reveal is clicked.
  ws.update({
    zh: false,
    nowSec: now,
    view: 'vault',
    data,
    health,
    selectedID: 'accounts/prod-secret',
    entry: { ...data.entries[1], body: '' },
  });
  const nodes2 = collect(ws.el);
  assert.ok(nodes2.find(n => n.attrs['data-testid'] === 'kb-ws-vault-mask'));
  nodes2.find(n => n.attrs['data-testid'] === 'kb-ws-reveal').onclick();
  assert.equal(calls.revealed, 'accounts/prod-secret');
  assert.equal(ws.searchInput, inputRef);
});

test('KBP2-003: Web workspace supports quick capture, candidate dismiss, 1-step promote+carry, confirm, and sync', () => {
  const doc = fakeDoc();
  const calls = { captured: null, actions: [], started: [] };
  const ws = hqHub.createKnowledgeWorkspace(doc, {
    onCapture: payload => { calls.captured = payload; },
    onRunAction: payload => { calls.actions.push(payload); },
    onStartAction: (op, target) => { calls.started.push({ op, target }); },
  });

  const data = {
    entries: [
      {
        id: 'pitfalls/slow-build',
        topic: 'pitfalls',
        title: 'Slow build pitfall',
        body: 'Always clear cache before building.',
        status: 'hypothesis',
        at: 1000,
      },
      {
        id: 'accounts/secret-token',
        topic: 'accounts',
        title: 'Secret token',
        body: '',
        sensitive: true,
        encrypted: true,
        at: 990,
      },
    ],
    topics: [{ name: 'pitfalls', count: 1 }, { name: 'accounts', count: 1 }],
    promotions: { pending: 0 },
    candidates: { pending: 1 },
    candidate_items: [
      { key: 'cand-1', topic: 'pitfalls', lesson: 'Do not run make clean in worktree', pane: '%9', at: 1000 },
    ],
  };
  const health = {
    budgets: { local_md_bytes: 512, machine_md_bytes: 256, limit_bytes: 24576 },
    carriers: [{ agent: 'claude', state: 'out-of-sync' }],
  };

  // 1. Capture form + Health Sync + Inbox Dismiss
  ws.update({
    zh: false,
    data,
    health,
    view: 'inbox',
    captureOpen: true,
    healthOpen: true,
    pendingAction: { op: 'dismiss', id: 'cand-1', value: 'duplicate' },
    selectedID: 'pitfalls/slow-build',
    entry: data.entries[0],
  });
  let nodes = collect(ws.el);
  const capForm = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-capture-form');
  assert.ok(capForm);
  const capTopic = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-capture-topic');
  const capLesson = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-capture-lesson');
  capTopic.value = 'pitfalls';
  capLesson.value = 'Check proxy env before curl';
  capForm.onsubmit({ preventDefault() {} });
  assert.deepEqual(calls.captured, { topic: 'pitfalls', lesson: 'Check proxy env before curl' });

  const syncBtn = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-act-sync');
  assert.ok(syncBtn);
  syncBtn.onclick();
  assert.deepEqual(calls.actions[0], { op: 'sync' });

  const disForm = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-dismiss-form');
  assert.ok(disForm);
  const disInput = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-dismiss-input');
  disInput.value = 'covered already';
  disForm.onsubmit({ preventDefault() {} });
  assert.deepEqual(calls.actions[1], { op: 'dismiss', id: 'cand-1', why: 'covered already' });

  // 2. Confirm button on hypothesis entry
  const confBtn = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-act-confirm');
  assert.ok(confBtn);
  confBtn.onclick();
  assert.deepEqual(calls.actions[2], { op: 'confirm', id: 'pitfalls/slow-build' });

  // 3. 1-step Promote + carry_now on non-sensitive entry (3 scope cards, no everyone)
  ws.update({
    zh: false,
    data,
    health,
    view: 'all',
    selectedID: 'pitfalls/slow-build',
    entry: data.entries[0],
    pendingAction: { op: 'promote', id: 'pitfalls/slow-build', audience: 'hq', value: '' },
  });
  nodes = collect(ws.el);
  const promForm = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-promote-form');
  assert.ok(promForm);
  const scopeWrap = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-promote-scopes');
  assert.equal(scopeWrap.children.length, 3);
  const machineCard = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-promote-scope-machine');
  assert.ok(machineCard);
  machineCard.onclick();
  const whyIn = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-promote-why');
  whyIn.value = 'avoid repeated failures';
  promForm.onsubmit({ preventDefault() {} });
  assert.deepEqual(calls.actions[3], {
    op: 'promote',
    id: 'pitfalls/slow-build',
    audience: 'machine',
    repo: '',
    why: 'avoid repeated failures',
    carry_now: true,
  });

  // 4. Sensitive entry restricts promote scope cards to hq only
  ws.update({
    zh: false,
    data,
    health,
    view: 'vault',
    selectedID: 'accounts/secret-token',
    entry: data.entries[1],
    pendingAction: { op: 'promote', id: 'accounts/secret-token', audience: 'hq', value: '' },
  });
  nodes = collect(ws.el);
  const sensScopes = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-promote-scopes');
  assert.equal(sensScopes.children.length, 1);
  assert.equal(sensScopes.children[0].attrs['data-kb-promote-scope'], 'hq');
});

test('KBP3-003: Web workspace supports CAS Markdown editing, preview, conflict preservation, vault edit gating, and revision history', () => {
  const doc = fakeDoc();
  const calls = { started: null, revised: null, reloaded: null, history: null, patches: [] };
  const ws = hqHub.createKnowledgeWorkspace(doc, {
    onStartEdit: e => { calls.started = e.id; },
    onEditChange: patch => { calls.patches.push(patch); },
    onRevise: payload => { calls.revised = payload; },
    onReloadAfterConflict: id => { calls.reloaded = id; },
    onToggleHistory: id => { calls.history = id; },
    renderMarkdown: txt => {
      const box = doc.createElement('div');
      box.textContent = 'PREVIEW:' + txt;
      return box;
    },
  });

  const entry = {
    id: 'pitfalls/cas-web',
    revision: 'rev-111',
    topic: 'pitfalls',
    title: 'Original Web Title',
    body: 'Original body prose.',
    at: 1000,
  };
  const sensEntry = {
    id: 'accounts/vault-masked',
    revision: 'rev-sec',
    topic: 'accounts',
    title: 'Masked secret',
    body: '',
    sensitive: true,
    encrypted: true,
    at: 1000,
  };
  const data = {
    entries: [entry, sensEntry],
    topics: [{ name: 'pitfalls', count: 1 }, { name: 'accounts', count: 1 }],
    promotions: { pending: 0 },
    candidates: { pending: 0 },
  };

  // 1. Normal entry shows Edit button and History toggle inside Inspector.
  ws.update({
    zh: false,
    data,
    selectedID: entry.id,
    entry,
    inspectorOpen: true,
    historyOpen: true,
    historyRows: [
      { revision: 'rev-111', at: 1000, op: 'supersede', title: 'Original Web Title', why: 'clarify', current: true },
      { revision: 'rev-000', at: 500, op: 'add', title: 'Initial Draft' },
    ],
  });
  let nodes = collect(ws.el);
  const editBtn = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-edit-toggle');
  assert.ok(editBtn);
  editBtn.onclick();
  assert.equal(calls.started, 'pitfalls/cas-web');

  const histToggle = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-history-toggle');
  assert.ok(histToggle);
  histToggle.onclick();
  assert.equal(calls.history, 'pitfalls/cas-web');
  const histList = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-history-list');
  assert.ok(histList);
  assert.match(allText(histList), /Initial Draft/);
  assert.match(allText(histList), /clarify/);

  // 2. Edit mode submits base_revision + title + body + why, and preserves draft on conflict.
  ws.update({
    zh: false,
    data,
    selectedID: entry.id,
    entry,
    editing: {
      id: entry.id,
      baseRevision: 'rev-111',
      title: 'Edited Web Title',
      body: 'Updated **Markdown** body.',
      why: 'fix wording',
      preview: false,
      error: 'Conflict detected',
      conflict: true,
    },
  });
  nodes = collect(ws.el);
  const edForm = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-editor-form');
  assert.ok(edForm);
  nodes.find(n => n.attrs['data-testid'] === 'kb-ws-edit-preview-tab').onclick();
  assert.deepEqual(calls.patches[calls.patches.length - 1], { preview: true });
  nodes.find(n => n.attrs['data-testid'] === 'kb-ws-edit-reload').onclick();
  assert.equal(calls.reloaded, 'pitfalls/cas-web');
  edForm.onsubmit({ preventDefault() {} });
  assert.deepEqual(calls.revised, {
    id: 'pitfalls/cas-web',
    base_revision: 'rev-111',
    title: 'Edited Web Title',
    body: 'Updated **Markdown** body.',
    why: 'fix wording',
  });

  // 3. Preview tab renders Markdown preview without discarding draft.
  ws.update({
    zh: false,
    data,
    selectedID: entry.id,
    entry,
    editing: {
      id: entry.id,
      baseRevision: 'rev-111',
      title: 'Edited Web Title',
      body: 'Updated **Markdown** body.',
      why: 'fix wording',
      preview: true,
    },
  });
  nodes = collect(ws.el);
  const previewBox = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-edit-preview');
  assert.ok(previewBox);
  assert.match(allText(previewBox), /PREVIEW:Updated \*\*Markdown\*\* body\./);

  // 4. Masked sensitive entry hides Edit button until revealed.
  ws.update({
    zh: false,
    data,
    selectedID: sensEntry.id,
    entry: sensEntry,
  });
  nodes = collect(ws.el);
  assert.equal(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-edit-toggle'), undefined);
});

test('KBMH-003: Web workspace fixes bilingual toggle & alt editing, vault_locked edit gate, empty inbox, alt-body Copy, and BuiltinTopics', () => {
  const doc = fakeDoc();
  const calls = { lang: null, revised: null, copied: null, started: null };
  const ws = hqHub.createKnowledgeWorkspace(doc, {
    onToggleLang: next => { calls.lang = next; },
    onStartEdit: (e, ctx) => { calls.started = { id: e.id, ctx }; },
    onRevise: payload => { calls.revised = payload; },
    onCopy: txt => { calls.copied = txt; },
  });

  const bilingual = {
    id: 'pitfalls/bilingual',
    revision: 'rev-bi-1',
    topic: 'pitfalls',
    lang: 'en',
    title: 'English Title',
    body: '',
    alt_lang: 'zh',
    alt_title: '中文标题',
    alt_body: '中文正文',
    at: 1000,
  };
  const locked = {
    id: 'accounts/locked-secret',
    revision: 'rev-lock',
    topic: 'accounts',
    title: 'Locked secret',
    body: '🔒 [encrypted — vault key unavailable]',
    sensitive: true,
    encrypted: true,
    vault_locked: true,
    at: 1000,
  };
  const data = {
    entries: [bilingual, locked],
    topics: [],
    promotions: { pending: 0 },
    candidates: { pending: 0 },
  };

  // 1. Chinese viewer on lang=en, alt_lang=zh: toggle switches to 'en', Copy works on alt-only body, capture topics match BuiltinTopics.
  ws.update({
    zh: true,
    data,
    view: 'inbox',
    captureOpen: true,
    selectedID: bilingual.id,
    entry: bilingual,
  });
  let nodes = collect(ws.el);
  const langBtn = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-lang-toggle');
  assert.ok(langBtn);
  assert.equal(allText(langBtn), 'EN');
  langBtn.onclick();
  assert.equal(calls.lang, 'en');

  const copyBtn = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-copy');
  assert.ok(copyBtn);
  copyBtn.onclick();
  assert.equal(calls.copied, '中文正文');

  // Empty inbox shows clear empty state instead of blank list.
  assert.match(allText(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-list-results')), /待处理已清空/);

  // Capture topics use canonical BuiltinTopics (no invalid judgment/decisions/datasets).
  const capTopic = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-capture-topic');
  const capVals = capTopic.children.map(o => o.value);
  assert.deepEqual(capVals, ['pitfalls', 'workflows', 'best-practices', 'corrections', 'accounts', 'environment']);

  // 2. Editing the alternate half preserves primary title/body and emits alt_* fields.
  ws.update({
    zh: true,
    data,
    selectedID: bilingual.id,
    entry: { ...bilingual, body: 'English Body' },
    editing: {
      id: bilingual.id,
      baseRevision: 'rev-bi-1',
      half: 'alt',
      title: 'English Title',
      body: 'English Body',
      altLang: 'zh',
      altTitle: '修订后的中文标题',
      altBody: '修订后的中文正文',
      why: 'polish zh',
      preview: false,
    },
  });
  nodes = collect(ws.el);
  nodes.find(n => n.attrs['data-testid'] === 'kb-ws-editor-form').onsubmit({ preventDefault() {} });
  assert.deepEqual(calls.revised, {
    id: 'pitfalls/bilingual',
    base_revision: 'rev-bi-1',
    title: 'English Title',
    body: 'English Body',
    alt_lang: 'zh',
    alt_title: '修订后的中文标题',
    alt_body: '修订后的中文正文',
    why: 'polish zh',
  });

  // 3. vault_locked entry hides Edit and renders locked-vault notice even with non-empty placeholder body.
  ws.update({
    zh: false,
    data,
    selectedID: locked.id,
    entry: locked,
  });
  nodes = collect(ws.el);
  assert.equal(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-edit-toggle'), undefined);
  assert.ok(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-vault-locked'));

  // 4. actionNotice renders even when no entry is selected.
  ws.update({
    zh: false,
    data,
    selectedID: '',
    entry: null,
    actionNotice: 'Synced local agent rules.',
  });
  nodes = collect(ws.el);
  assert.match(allText(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-notice')), /Synced local agent rules/);
});

test('KBTV-002: Web workspace renders topic SVG icons, per-row pills in mixed views, hides pills on single topic, renames Standing rules, and shows explanation banner', () => {
  const doc = fakeDoc();
  const ws = hqHub.createKnowledgeWorkspace(doc, {});
  const data = {
    entries: [
      { id: 'corrections/c1', topic: 'corrections', title: 'Fix phrasing', audience: 'hq', landed_at: 100, at: 1000 },
      { id: 'pitfalls/p1', topic: 'pitfalls', title: 'Avoid rm -i', at: 990 },
      { id: 'workflows/w1', topic: 'workflows', title: 'Release flow', at: 980 },
      { id: 'best-practices/b1', topic: 'best-practices', title: 'Keep scopes narrow', at: 970 },
      { id: 'environment/e1', topic: 'environment', title: 'Proxy setup', at: 960 },
      { id: 'accounts/a1', topic: 'accounts', title: 'NPM registry', at: 950 },
      { id: 'agent-reliability/r1', topic: 'agent-reliability', title: 'Retry transient 404', at: 940 },
    ],
    topics: [
      { name: 'corrections', count: 1 },
      { name: 'pitfalls', count: 1 },
      { name: 'workflows', count: 1 },
      { name: 'best-practices', count: 1 },
      { name: 'environment', count: 1 },
      { name: 'accounts', count: 1 },
      { name: 'agent-reliability', count: 1 },
    ],
    promotions: { pending: 0 },
    candidates: { pending: 0 },
  };

  // 1. All knowledge (EN): Standing rules nav label, topic nav SVG icons, per-row topic pills, no rules banner.
  ws.update({ zh: false, view: 'all', topic: '', data });
  let nodes = collect(ws.el);
  const rulesNavEn = nodes.find(n => n.attrs['data-kb-view'] === 'rules');
  assert.ok(rulesNavEn);
  assert.match(allText(rulesNavEn), /Standing rules/);
  assert.doesNotMatch(allText(rulesNavEn), /Active rules/);
  assert.equal(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-rules-banner'), undefined);

  const navTopicIcons = collect(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-nav'))
    .filter(n => n.attrs['data-topic-icon'])
    .map(n => n.attrs['data-topic-icon']);
  assert.deepEqual(navTopicIcons.sort(), ['accounts', 'best-practices', 'corrections', 'custom', 'environment', 'pitfalls', 'workflows']);

  const listNode = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-list-results');
  const rowPills = collect(listNode).filter(n => n.attrs['data-kb-topic-pill']);
  assert.equal(rowPills.length, 7);
  const customPill = rowPills.find(n => n.attrs['data-kb-topic-pill'] === 'agent-reliability');
  assert.ok(customPill);
  assert.match(allText(customPill), /Agent reliability/);
  assert.ok(collect(customPill).some(n => n.attrs['data-topic-icon'] === 'custom'));

  // 2. Standing rules view (EN & ZH): displays explanation banner and keeps per-row topic pills.
  ws.update({ zh: false, view: 'rules', topic: '', data });
  nodes = collect(ws.el);
  const bannerEn = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-rules-banner');
  assert.ok(bannerEn);
  assert.equal(
    bannerEn.textContent,
    'Promoted into HQ or local agent instruction files and loaded automatically in every new session. All other knowledge stays in the library for HQ to look up on demand.'
  );
  assert.equal(collect(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-list-results')).filter(n => n.attrs['data-kb-topic-pill']).length, 1);

  ws.update({ zh: true, view: 'rules', topic: '', data });
  nodes = collect(ws.el);
  const rulesNavZh = nodes.find(n => n.attrs['data-kb-view'] === 'rules');
  assert.match(allText(rulesNavZh), /常驻规则/);
  const bannerZh = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-rules-banner');
  assert.ok(bannerZh);
  assert.equal(
    bannerZh.textContent,
    '已提升并写入 HQ 或本机 Agent 指令文件，每次新会话自动生效；其余知识保留在库中，由 HQ 按需检索参考。'
  );

  // 3. Single-topic filter hides redundant per-row topic pills and rules banner.
  ws.update({ zh: false, view: 'rules', topic: 'pitfalls', data });
  nodes = collect(ws.el);
  assert.equal(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-rules-banner'), undefined);
  const filteredPills = collect(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-list-results')).filter(n => n.attrs['data-kb-topic-pill']);
  assert.equal(filteredPills.length, 0);

  // 4. Compact renderKnowledgeIndex also shows topic pills when unfiltered and hides them when filtered to one topic.
  const idxAll = hqHub.renderKnowledgeIndex(doc, data, { zh: false, topic: '' });
  assert.equal(collect(idxAll).filter(n => n.attrs['data-kb-topic-pill']).length, 7);
  const idxOne = hqHub.renderKnowledgeIndex(doc, data, { zh: false, topic: 'pitfalls' });
  assert.equal(collect(idxOne).filter(n => n.attrs['data-kb-topic-pill']).length, 0);
});

test('KBHF-002: Web workspace renders structured Takeaways + collapsed evidence, 3-card standing-rule form with optional notes, and separate product feedback', () => {
  const doc = fakeDoc();
  const actions = [];
  const started = [];
  const ws = hqHub.createKnowledgeWorkspace(doc, {
    onStartAction: (op, e) => { started.push({ op, id: e.id }); },
    onRunAction: act => { actions.push(act); },
    onAskHQRevise: e => { started.push({ op: 'refine', id: e.id }); },
    renderMarkdown: txt => {
      const box = doc.createElement('div');
      box.textContent = txt;
      return box;
    },
  });

  const longBody = [
    '2026-09-28 在 PR #1215 排查了多次超时问题，后台任务切换泳道后旧缓存未刷新，导致持续命中错误配置并触发告警，此处保留完整排查经过供回溯。',
    '通用判据：跨泳道切换配置前必须清空旧上下文缓存。',
    '2026-10-10 新增：v1.0.56 在另一台机器复现了相同现象。',
    '出处：events seq 1234 / PR #1215',
  ].join('\n\n');

  const entry = {
    id: 'pitfalls/swimlane-cache',
    revision: 'rev-1',
    topic: 'pitfalls',
    title: 'Swimlane cache invalidation',
    lang: 'zh',
    body: longBody,
    at: 1_700_000_000,
  };
  const data = { entries: [entry], topics: [{ name: 'pitfalls', count: 1 }], promotions: { pending: 0 }, candidates: { pending: 0 } };

  // 1. Structured reading canvas: Takeaways card + collapsed <details class="kb-ws-evidence"> + direct Retire & Feedback buttons
  ws.update({ zh: true, view: 'all', data, selectedID: entry.id, entry });
  let nodes = collect(ws.el);
  const tkCard = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-takeaways');
  assert.ok(tkCard);
  assert.match(allText(tkCard), /核心要点/);
  assert.match(allText(tkCard), /通用判据：跨泳道切换配置前必须清空旧上下文缓存/);

  const evDetails = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-evidence');
  assert.ok(evDetails && evDetails.tagName === 'DETAILS');
  assert.equal(evDetails.attrs.open, undefined);
  assert.match(allText(evDetails), /证据与历史/);
  assert.match(allText(evDetails), /2026-10-10 新增/);
  assert.match(allText(evDetails), /出处：events seq 1234/);

  // Ask HQ to refine, Send feedback, and Retire are all directly accessible without opening Info inspector.
  const refineBtn = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-ask-revise');
  assert.match(allText(refineBtn), /让 HQ 精炼整理/);
  const fbStart = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-act-feedback-start');
  assert.ok(fbStart);
  fbStart.onclick();
  assert.deepEqual(started[0], { op: 'feedback', id: entry.id });
  const retireBtn = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-act-retire');
  assert.ok(retireBtn);

  // 2. Standing-rule form: 3 cards (no everyone, no carry checkbox), blank note submits immediately with clean default audit reason.
  ws.update({ zh: false, view: 'all', data, selectedID: entry.id, entry, pendingAction: { op: 'promote', id: entry.id, audience: 'hq', value: '' } });
  nodes = collect(ws.el);
  const scopes = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-promote-scopes');
  assert.equal(scopes.children.length, 3);
  assert.equal(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-promote-scope-everyone'), undefined);
  assert.equal(nodes.find(n => n.attrs['data-testid'] === 'kb-ws-promote-carry'), undefined);
  const submitBtn = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-promote-submit');
  assert.equal(submitBtn.disabled, false);
  assert.equal(allText(submitBtn), 'Apply rule');
  nodes.find(n => n.attrs['data-testid'] === 'kb-ws-promote-form').onsubmit({ preventDefault() {} });
  assert.deepEqual(actions[0], {
    op: 'promote',
    id: entry.id,
    audience: 'hq',
    repo: '',
    why: 'Applied as standing rule',
    carry_now: true,
  });

  // 3. Separated product feedback form submits audience='everyone', carry_now=false with default audit reason when blank.
  ws.update({ zh: false, view: 'all', data, selectedID: entry.id, entry, pendingAction: { op: 'feedback', id: entry.id, value: '' } });
  nodes = collect(ws.el);
  const fbForm = nodes.find(n => n.attrs['data-testid'] === 'kb-ws-feedback-form');
  assert.ok(fbForm);
  fbForm.onsubmit({ preventDefault() {} });
  assert.deepEqual(actions[1], {
    op: 'promote',
    id: entry.id,
    audience: 'everyone',
    repo: '',
    why: 'Prepared gtmux product feedback',
    carry_now: false,
  });

  // 4. Retire form submits with default audit reason when optional note is left blank.
  ws.update({ zh: false, view: 'all', data, selectedID: entry.id, entry, pendingAction: { op: 'retire', id: entry.id, value: '' } });
  nodes = collect(ws.el);
  nodes.find(n => n.attrs['data-testid'] === 'kb-ws-act-form').onsubmit({ preventDefault() {} });
  assert.deepEqual(actions[2], {
    op: 'retire',
    id: entry.id,
    revision: 'rev-1',
    ref: '',
    why: 'Retired as no longer applicable',
  });

  // 5. Code fences, reference links, and HTML comments remain safe in splitKnowledgeReading.
  const fenced = 'Intro.\n\n```md\n## Evidence & history\nRule: fenced\n```\n\n## History\nReal history.';
  const fencedParts = hqHub.splitKnowledgeReading(fenced);
  assert.deepEqual(fencedParts.takeaways, []);
  assert.match(fencedParts.body, /Rule: fenced/);
  assert.equal(fencedParts.history, '## History\nReal history.');

  const refDoc = 'Read [doc][x].\n\n## History\nOld.\n\n[x]: https://example.invalid';
  assert.deepEqual(hqHub.splitKnowledgeReading(refDoc), { takeaways: [], body: refDoc, history: '', historyCount: 0 });
  assert.match(hqHub.knowledgeRefinePrompt(entry.id, entry.title, true), /## 证据与历史/);
  assert.match(hqHub.knowledgeRefinePrompt(entry.id, entry.title, false), /## Evidence & history/);
});

test('PHP2-005 renderProposalsTray renders non-blocking proposals separately from Needs Input, gates Always allow to reversible L1/L2, and dispatches actions cleanly', () => {
  const doc = fakeDoc();
  const hqMatter = require('./hq-matter.js');
  const now = 2_000_000;

  // Empty proposals list returns null so the tray stays hidden.
  assert.equal(hqHub.renderProposalsTray(doc, [], { zh: false, nowSec: now }), null);

  const proposals = [
    {
      id: 'prop-l2-rev',
      category: 'hygiene',
      project: 'gtmux',
      summary: 'Clean stale worktree build cache',
      why_now: 'Free disk dipped below 15 GB during overnight tests.',
      proposed_action: 'Remove expired test build artifacts in /tmp.',
      autonomy_level: 'L2',
      reversibility: 'reversible',
      status: 'open',
      created_at: now - 180,
    },
    {
      id: 'prop-l4-irrev',
      category: 'momentum',
      summary: 'Force-push release tag to origin',
      why_now: 'Release branch checks are green.',
      proposed_action: 'Push annotated tag v1.0.0 to remote.',
      autonomy_level: 'L4',
      reversibility: 'irreversible',
      status: 'open',
      created_at: now - 60,
    },
    {
      id: 'prop-l3-rev',
      category: 'neglect',
      summary: 'Rebase stale feature branch onto main',
      why_now: 'Branch has been idle for 3 days.',
      proposed_action: 'Rebase feature/auth onto origin/main.',
      autonomy_level: 'L3',
      reversibility: 'reversible',
      status: 'open',
      created_at: now - 300,
    },
    {
      id: 'prop-l2-irrev',
      category: 'autonomy_upgrade',
      summary: 'Delete old remote preview environment',
      why_now: 'PR was merged yesterday.',
      proposed_action: 'Drop staging preview database.',
      autonomy_level: 'L2',
      reversibility: 'irreversible',
      status: 'open',
      created_at: now - 400,
    },
  ];

  const dispatched = [];
  const tray = hqHub.renderProposalsTray(doc, proposals, {
    zh: false,
    nowSec: now,
    onAct: (proposal, action) => {
      dispatched.push({ id: proposal.id, action });
    },
  });
  assert.ok(tray);
  assert.equal(tray.attrs['data-hq-proposals'], '1');
  assert.equal(tray.className, 'hq-proposals');

  // Proposals render separately from Needs Input matter groups.
  const mattersTree = hqMatter.renderMatterList(doc, {
    matters: [
      {
        id: 'm-1',
        title: 'Blocking release decision',
        state: 'needs-input',
        user_input: { id: 'q-1', kind: 'decision', prompt: 'Ship now?', why: 'Deadline', impact: 'Prod', at: now },
      },
    ],
  }, { zh: false });
  const container = doc.createElement('div');
  container.appendChild(tray);
  container.appendChild(mattersTree);
  const allNodes = collect(container);
  const proposalSection = allNodes.find(n => n.attrs['data-hq-proposals'] === '1');
  const needsInputSection = allNodes.find(n => n.attrs['data-group'] === 'needs-input');
  assert.ok(proposalSection && needsInputSection);
  assert.notEqual(proposalSection, needsInputSection);
  assert.equal(collect(needsInputSection).find(n => n.attrs['data-proposal-id']), undefined);

  // Reversible L2 exposes Approve / Snooze / Dismiss / Always allow.
  const nodes = collect(tray);
  assert.ok(nodes.find(n => n.attrs['data-testid'] === 'hq-proposal-act-prop-l2-rev-approve'));
  assert.ok(nodes.find(n => n.attrs['data-testid'] === 'hq-proposal-act-prop-l2-rev-defer'));
  assert.ok(nodes.find(n => n.attrs['data-testid'] === 'hq-proposal-act-prop-l2-rev-dismiss'));
  const alwaysBtn = nodes.find(n => n.attrs['data-testid'] === 'hq-proposal-act-prop-l2-rev-always');
  assert.ok(alwaysBtn);

  // Irreversible L4, reversible L3, and irreversible L2 MUST NOT render Always allow.
  assert.equal(nodes.find(n => n.attrs['data-testid'] === 'hq-proposal-act-prop-l4-irrev-always'), undefined);
  assert.equal(nodes.find(n => n.attrs['data-testid'] === 'hq-proposal-act-prop-l3-rev-always'), undefined);
  assert.equal(nodes.find(n => n.attrs['data-testid'] === 'hq-proposal-act-prop-l2-irrev-always'), undefined);

  // Clicking an action dispatches cleanly and disables that card's buttons while in-flight.
  const approveBtn = nodes.find(n => n.attrs['data-testid'] === 'hq-proposal-act-prop-l2-rev-approve');
  assert.equal(approveBtn.disabled, false);
  approveBtn.onclick();
  assert.deepEqual(dispatched, [{ id: 'prop-l2-rev', action: 'approve' }]);
  assert.equal(approveBtn.disabled, true);
  assert.equal(alwaysBtn.disabled, true);
  // Clicking again while disabled is a no-op.
  approveBtn.onclick();
  assert.equal(dispatched.length, 1);

  // Bilingual ZH rendering checks localized heading, category, and action labels.
  const zhTray = hqHub.renderProposalsTray(doc, [proposals[0]], { zh: true, nowSec: now });
  const zhText = allText(zhTray);
  assert.match(zhText, /HQ 建议 \(1\)/);
  assert.match(zhText, /不阻塞执行 · HQ 主动建议/);
  assert.match(zhText, /环境清理/);
  assert.match(zhText, /批准/);
  assert.match(zhText, /稍后再说/);
  assert.match(zhText, /忽略/);
  assert.match(zhText, /同类自动允许/);
});

test('SBP-002 renderBoardView renders structured executive briefing with KPI strip, lifted decisions, live pane jump, search/filter, SVG chevrons, and Raw toggle', () => {
  const doc = fakeDoc();
  const now = 2_000_000;
  const focused = [];
  const prefilled = [];
  const mdCalls = [];

  const payload = {
    exists: true,
    updated_at: now - 420,
    text: '# Board\n\n_seed italic_ **bold**',
    structured: {
      version: 1,
      freshness: { updated_at: now - 420, age_sec: 420, stale: false, bytes: 4200, lines: 50, oversize: false },
      fleet: {
        total_live: 5, waiting: 1, working: 1, errored: 0, idle: 2, shell: 1,
        tracked_panes: 4, decisions: 2, open_proposals: 1, active_matters: 3,
        resource_tier: 'red', resource_summary: 'Disk 12 GB free', hq_verdict: 'needs_you',
        drift_untracked: 1, drift_gone: 0,
      },
      decisions: [
        { id: 'd-44', number: 44, group: 'Quick decisions', headline: 'Enable L1+L2 auto-reclaim? I recommend enabling it.', detail: 'Matter host-reclaim', has_suggestion: true },
        { id: 'd-48', number: 48, group: 'Quick decisions', headline: 'Open draft PR now?', detail: '', has_suggestion: false },
      ],
      panes: [
        { id: 'pane-1', pane_id: '%16', pane_ids: ['%16'], loc: 'gtmux:0.0', doing: 'Polish situation board', state: 'Working on UI', headline: 'Working on UI', live_present: true, live_status: 'working', live_agent: 'agy', category: 'active' },
        { id: 'pane-2', pane_id: '%3', pane_ids: ['%3'], loc: 'HQ:0.0', doing: 'Fleet supervisor', state: 'Watching', headline: 'Watching', live_present: true, live_status: 'idle', live_agent: 'codex', live_role: 'supervisor', category: 'supervisor' },
        { id: 'pane-3', pane_id: '', pane_ids: ['%2', '%5'], loc: 'Workspace shells', doing: 'Shell tools', state: 'shell (2)', headline: 'shell (2)', live_present: false, category: 'shell' },
      ],
      reaped: [
        { id: 'pane-r1', pane_id: '%23', pane_ids: ['%23'], loc: 'audit:0.0', doing: 'Disk audit', state: 'Reaped cleanly', headline: 'Reaped cleanly', category: 'reaped', is_reaped: true },
      ],
      untracked_panes: [
        { pane_id: '%99', loc: 'new-proj:0.0', agent: 'claude', status: 'waiting', task: 'Confirm deploy' },
      ],
      handoffs: [
        { id: 'ho-today', date: '2026-12-10', title: '2026-12-10 — Shift A', entries: [{ id: 'he-1', time: '02:52', headline: 'Shipped v1.0.252', body: 'All green', panes: ['%16'] }] },
        { id: 'ho-prev', date: '2026-12-09', title: '2026-12-09 — Shift B', entries: [{ id: 'he-2', time: '23:31', headline: 'Shipped v1.0.251', body: 'Done', panes: ['%16'] }] },
      ],
      standing: [
        { id: 'st-1', label: 'Release policy', body: 'Always verify CI before tag.' },
      ],
    },
  };

  const view = hqHub.renderBoardView(doc, payload, {
    zh: false,
    nowSec: now,
    renderMarkdown: src => {
      mdCalls.push(src);
      const d = doc.createElement('div');
      d.textContent = src;
      return d;
    },
    onFocusPane: pid => focused.push(pid),
    onPrefillHQ: txt => prefilled.push(txt),
    onRefresh: () => {},
  });

  const nodes = collect(view);
  // KPI strip shows Needs you (3), Host health Critical + Disk 12 GB free.
  const kpiNeeds = nodes.find(n => n.attrs['data-testid'] === 'hq-board-kpi-needs');
  const kpiHealth = nodes.find(n => n.attrs['data-testid'] === 'hq-board-kpi-health');
  assert.ok(kpiNeeds && kpiHealth);
  assert.match(allText(kpiNeeds), /3/);
  assert.match(allText(kpiHealth), /Critical.*Disk 12 GB free/);

  // Decisions lifted with Accept recommendation on #44 only (not #48) and Reply on both.
  const acc44 = nodes.find(n => n.attrs['data-testid'] === 'hq-board-decision-accept-44');
  const acc48 = nodes.find(n => n.attrs['data-testid'] === 'hq-board-decision-accept-48');
  const rep48 = nodes.find(n => n.attrs['data-testid'] === 'hq-board-decision-reply-48');
  assert.ok(acc44 && rep48);
  assert.equal(acc48, undefined);
  acc44.onclick();
  rep48.onclick();
  assert.equal(prefilled.length, 2);
  assert.match(prefilled[0], /#44/);
  assert.match(prefilled[1], /#48/);

  // Live pane jump works directly.
  const jump16 = nodes.find(n => n.attrs['data-testid'] === 'hq-board-jump-%16');
  assert.ok(jump16);
  jump16.onclick({ stopPropagation() {} });
  assert.deepEqual(focused, ['%16']);

  // Shell & Reaped drawers start collapsed (aria-expanded="false") with >= 14px SVG chevrons.
  const shellBtn = nodes.find(n => n.attrs['data-testid'] === 'hq-board-shell-drawer');
  const reapBtn = nodes.find(n => n.attrs['data-testid'] === 'hq-board-reaped-drawer');
  assert.equal(shellBtn.attrs['aria-expanded'], 'false');
  assert.equal(reapBtn.attrs['aria-expanded'], 'false');
  const chevrons = nodes.filter(n => n.tagName === 'SVG' && n.attrs['class'] === 'hq-board-chevron');
  assert.ok(chevrons.length >= 3);
  for (const svg of chevrons) {
    assert.ok(Number(svg.attrs.width) >= 14 && Number(svg.attrs.height) >= 14);
  }

  // Search filters down and auto-expands matching reaped/handoff entries.
  const search = nodes.find(n => n.attrs['data-testid'] === 'hq-board-search');
  assert.ok(search);
  search.value = 'v1.0.251';
  search.oninput({ target: search });
  const afterSearchText = allText(view);
  assert.match(afterSearchText, /Shipped v1\.0\.251/);
  assert.doesNotMatch(afterSearchText, /Polish situation board/);

  // Switching to Raw mode renders full Markdown text.
  const rawBtn = collect(view).find(n => n.attrs['data-testid'] === 'hq-board-mode-raw');
  assert.ok(rawBtn);
  rawBtn.onclick();
  assert.ok(mdCalls.includes(payload.text));
  assert.ok(collect(view).find(n => n.attrs['data-testid'] === 'hq-board-raw'));
});

test('PHP5-004 renderProposalsTray shows calm High impact badge only when harm_tier is high', () => {
  const doc = fakeDoc();
  const now = 2_000_000;
  const proposals = [
    {
      id: 'prop-high',
      category: 'neglect',
      summary: 'Resolve failing release check',
      why_now: 'Blocks shipment.',
      proposed_action: 'Inspect CI',
      autonomy_level: 'L1',
      reversibility: 'reversible',
      harm_tier: 'high',
      status: 'open',
      created_at: now - 60,
    },
    {
      id: 'prop-low',
      category: 'hygiene',
      summary: 'Prune old cache',
      why_now: 'Minor cleanup.',
      proposed_action: 'Clean cache',
      autonomy_level: 'L2',
      reversibility: 'reversible',
      harm_tier: 'low',
      status: 'open',
      created_at: now - 30,
    },
  ];
  const enTray = hqHub.renderProposalsTray(doc, proposals, { zh: false, nowSec: now });
  const enHarmPills = collect(enTray).filter(n => n.attrs['data-proposal-harm'] === 'high');
  assert.equal(enHarmPills.length, 1);
  assert.equal(allText(enHarmPills[0]).trim(), 'High impact');

  const zhTray = hqHub.renderProposalsTray(doc, proposals, { zh: true, nowSec: now });
  const zhHarmPills = collect(zhTray).filter(n => n.attrs['data-proposal-harm'] === 'high');
  assert.equal(zhHarmPills.length, 1);
  assert.equal(allText(zhHarmPills[0]).trim(), '高影响');
});

test('UDC-005 unified Decisions orders Blocking before Suggestions, forwards optional dismiss reason, and renders HQ Calibration controls', () => {
  const doc = fakeDoc();
  const hqMatter = require('./hq-matter.js');
  const now = 2_000_000;

  // 1. Unified Decisions ordering: Blocking (needs-input) -> HQ Suggestions -> Following.
  const acted = [];
  let tuneOpened = 0;
  const proposal = {
    id: 'prop-cal-1',
    category: 'hygiene',
    summary: 'Prune stale test artifacts',
    why_now: 'Disk usage increased by 4 GB.',
    proposed_action: 'Remove old /tmp fixtures.',
    autonomy_level: 'L2',
    reversibility: 'reversible',
    status: 'open',
    created_at: now - 120,
  };
  const tray = hqHub.renderProposalsTray(doc, [proposal], {
    zh: false,
    nowSec: now,
    onAct: (p, action, meta) => { acted.push({ id: p.id, action, reason: meta ? meta.reason : undefined }); },
    onOpenCalibration: () => { tuneOpened++; },
  });
  assert.ok(tray);
  assert.match(allText(tray), /HQ Suggestions \(1\)/);
  assert.match(allText(tray), /Non-blocking · optional suggestions from HQ/);

  const workspace = {
    matters: [
      {
        id: 'm-block',
        title: 'Approve prod deploy window',
        state: 'needs-input',
        user_input: { id: 'q-1', kind: 'decision', prompt: 'Ship at 18:00?', at: now - 60 },
      },
      {
        id: 'm-follow',
        title: 'Track CI flake fix',
        state: 'open',
        updated_at: now - 300,
      },
    ],
  };
  const unified = hqMatter.renderMatterList(doc, workspace, { zh: false, afterBlocking: tray });
  const topChildren = unified.children;
  const blockIdx = topChildren.findIndex(n => n.attrs['data-group'] === 'needs-input');
  const sugIdx = topChildren.findIndex(n => n.attrs['data-testid'] === 'hq-proposals');
  const followIdx = topChildren.findIndex(n => n.attrs['data-group'] === 'open');
  assert.ok(blockIdx >= 0 && sugIdx >= 0 && followIdx >= 0);
  assert.ok(blockIdx < sugIdx && sugIdx < followIdx, 'Blocking must precede HQ Suggestions, followed by Following');
  assert.match(allText(topChildren[blockIdx]), /Needs your decision · Blocking \(1\)/);

  // Tune HQ shortcut jumps straight to Calibration.
  const tuneBtn = collect(tray).find(n => n.attrs['data-testid'] === 'hq-proposals-tune');
  assert.ok(tuneBtn);
  tuneBtn.onclick();
  assert.equal(tuneOpened, 1);

  // 2. Optional dismiss reason forwards cleanly on 1-click Dismiss.
  const reasonInput = collect(tray).find(n => n.attrs['data-testid'] === 'hq-proposal-reason-prop-cal-1');
  const dismissBtn = collect(tray).find(n => n.attrs['data-proposal-action'] === 'dismiss');
  assert.ok(reasonInput && dismissBtn);
  reasonInput.value = '  Keep build cache during active sprint  ';
  dismissBtn.onclick();
  assert.deepEqual(acted, [
    { id: 'prop-cal-1', action: 'dismiss', reason: 'Keep build cache during active sprint' },
  ]);

  // Empty reason still submits cleanly with reason: ''.
  const actedEmpty = [];
  const trayEmpty = hqHub.renderProposalsTray(doc, [proposal], {
    zh: false,
    nowSec: now,
    onAct: (p, action, meta) => { actedEmpty.push({ id: p.id, action, reason: meta ? meta.reason : undefined }); },
  });
  collect(trayEmpty).find(n => n.attrs['data-proposal-action'] === 'dismiss').onclick();
  assert.deepEqual(actedEmpty, [{ id: 'prop-cal-1', action: 'dismiss', reason: '' }]);

  // 3. HQ Calibration panel renders tally, scorecard, 3-way toggles, omission form, and Save to KB.
  const overrides = [];
  const omissions = [];
  const saved = [];
  const snapshot = {
    window_days: 30,
    tally: { given: 14, taken: 8, declined: 4, moot: 1, open: 0, omissions: 1 },
    categories: [
      { about: 'neglect', given: 6, taken: 1, declined: 5, omissions: 0, takenRate: 0.167, hasRate: true, shouldThrottle: true, effectiveMode: 'throttled', userOverride: '' },
      { about: 'hygiene', given: 5, taken: 5, declined: 0, omissions: 0, takenRate: 1.0, hasRate: true, eligibleForL3: true, effectiveMode: 'l3_ready', userOverride: '' },
      { about: 'momentum', given: 3, taken: 2, declined: 1, omissions: 1, takenRate: 0.667, hasRate: true, effectiveMode: 'quiet', userOverride: 'quiet' },
      { about: 'autonomy_upgrade', given: 0, taken: 0, declined: 0, omissions: 0, effectiveMode: 'normal', userOverride: 'normal' },
    ],
    recent_feedback: [
      {
        id: 'adv-9',
        at: now - 600,
        markedAt: now - 300,
        about: 'hygiene',
        what: 'Prune stale test artifacts',
        outcome: 'declined',
        words: 'Keep build cache during active sprint',
      },
      {
        id: 'adv-10',
        at: now - 120,
        markedAt: now - 120,
        about: 'momentum',
        harmTier: 'high',
        what: 'Missed blocked release PR check',
        outcome: 'omission',
        words: 'Alert immediately when release CI fails',
      },
    ],
  };

  const panel = hqHub.renderCalibrationPanel(doc, snapshot, {
    zh: false,
    nowSec: now,
    onOverride: (about, mode) => { overrides.push({ about, mode }); },
    onReportOmission: payload => { omissions.push(payload); },
    onSaveToKB: item => { saved.push(item.id); },
  });
  assert.equal(panel.attrs['data-testid'], 'hq-calibration-panel');
  const pNodes = collect(panel);
  const pText = allText(panel);
  assert.match(pText, /Decisions/);
  assert.match(pText, /Calibration/);
  assert.match(pText, /Knowledge Base/);
  assert.equal(allText(pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-kpi-given')), '14 Given');
  assert.equal(allText(pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-kpi-taken')), '8 Taken');
  assert.equal(allText(pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-kpi-declined')), '4 Declined');
  assert.equal(allText(pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-kpi-omissions')), '1 Omissions');

  // Effective mode badges render accurately for all 4 modes.
  assert.equal(pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-mode-neglect').textContent, 'Throttled');
  assert.equal(pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-mode-hygiene').textContent, 'L3 ready');
  assert.equal(pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-mode-momentum').textContent, 'Quiet');
  assert.equal(pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-mode-autonomy_upgrade').textContent, 'Normal');

  // 3-way segmented control fires Active ('normal'), Quiet ('quiet'), and Auto ('auto').
  pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-toggle-neglect-normal').onclick();
  pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-toggle-hygiene-quiet').onclick();
  pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-toggle-momentum-auto').onclick();
  assert.deepEqual(overrides, [
    { about: 'neglect', mode: 'normal' },
    { about: 'hygiene', mode: 'quiet' },
    { about: 'momentum', mode: 'auto' },
  ]);

  // Collapsible Report HQ Omission uses a >= 14px SVG chevron and submits validated payload.
  const omDetails = pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-details');
  assert.ok(omDetails && omDetails.tagName === 'DETAILS');
  const omChevron = collect(omDetails).find(n => n.tagName === 'SVG' && n.attrs['class'] === 'hq-board-chevron');
  assert.ok(omChevron && Number(omChevron.attrs.width) >= 14 && Number(omChevron.attrs.height) >= 14);
  const omForm = pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-form');
  const omWhat = pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-what');
  const omAbout = pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-about');
  const omHarm = pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-harm');
  const omWhy = pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-why');
  omForm.onsubmit({ preventDefault() {} });
  assert.equal(omissions.length, 0, 'Blank omission must be rejected client-side');
  omWhat.value = 'Silent CI red build on release branch';
  omAbout.value = 'momentum';
  omHarm.value = 'high';
  omWhy.value = 'Blocked cut for 2 hours';
  omForm.onsubmit({ preventDefault() {} });
  assert.deepEqual(omissions, [
    { what: 'Silent CI red build on release branch', about: 'momentum', harm: 'high', why: 'Blocked cut for 2 hours' },
  ]);

  // Recent feedback renders outcome badges, user words, and Save to KB callback.
  assert.match(pText, /Keep build cache during active sprint/);
  assert.match(pText, /Alert immediately when release CI fails/);
  pNodes.find(n => n.attrs['data-testid'] === 'hq-cal-save-kb-adv-9').onclick();
  assert.deepEqual(saved, ['adv-9']);

  // ZH rendering verifies localized Calibration labels.
  const zhPanel = hqHub.renderCalibrationPanel(doc, snapshot, { zh: true, nowSec: now, onSaveToKB: () => {} });
  const zhPanelText = allText(zhPanel);
  assert.match(zhPanelText, /HQ 调教/);
  assert.match(zhPanelText, /报告 HQ 漏报/);
  assert.match(zhPanelText, /沉淀为规则/);
  assert.match(zhPanelText, /已降频/);
});

test('HPX-002 Web HQ prefill uses unified structured prompts across Insights, Board, Knowledge, and Matter plus end-cursor/scroll and dialog focus handoff', () => {
  const fs = require('node:fs');
  const path = require('node:path');
  const hqInsights = require('./hq-insights.js');
  const hqMatter = require('./hq-matter.js');
  const doc = fakeDoc();

  // 1. Canonical buildHQStructuredPrompt quotes header + split non-empty lines and preserves trailing prompt spaces.
  const built = hqHub.buildHQStructuredPrompt(
    '**[Header]** Title',
    ['First line', '', 'Line A\n  Line B  ', '   '],
    'My reply: '
  );
  assert.equal(
    built,
    '> **[Header]** Title\n> First line\n> Line A\n> Line B\n\nMy reply: '
  );

  // 2. Insights prompts (EN & ZH) — both per-recommendation and review-level Discuss with HQ.
  const rec = {
    id: 'rec-1',
    title: 'Attach failing test output',
    topic: 'workflows',
    lesson: 'Include failing command and path upfront.',
    evidence: '9.3% vs 35.7% rework',
  };
  const review = {
    days: 30,
    headline: 'Grounded prompts cut rework by 3.8x.',
    strengths: [],
    improvements: [],
    recommendations: [rec],
  };
  assert.equal(
    hqInsights.buildDiscussPrompt(rec, review, false),
    '> **[Session Insights · Recommendation]** (30d · @workflows)\n' +
      '> Attach failing test output\n' +
      '> - Include failing command and path upfront.\n' +
      '> - Evidence: 9.3% vs 35.7% rework\n\n' +
      'My thoughts / question: '
  );
  assert.equal(
    hqInsights.buildDiscussPrompt(rec, review, true),
    '> **【会话洞察 · 建议】**（近 30 天 · @workflows）\n' +
      '> Attach failing test output\n' +
      '> - Include failing command and path upfront.\n' +
      '> - 依据：9.3% vs 35.7% rework\n\n' +
      '我的想法 / 问题：'
  );
  assert.equal(
    hqInsights.buildReviewDiscussPrompt(review, false),
    '> **[Session Insights · Coaching Review]** (30d)\n' +
      '> Grounded prompts cut rework by 3.8x.\n\n' +
      'My thoughts / question: '
  );
  assert.equal(
    hqInsights.buildReviewDiscussPrompt(review, true),
    '> **【会话洞察 · 深度复盘】**（近 30 天）\n' +
      '> Grounded prompts cut rework by 3.8x.\n\n' +
      '我的想法 / 问题：'
  );

  const reviewDiscussCalls = [];
  const insContainer = doc.createElement('div');
  insContainer.ownerDocument = doc;
  const insTree = hqInsights.renderInsightsView(insContainer, {
    data: { summary: { sessions: 4, prompts: 20 }, latest_review: review },
    days: 30,
  }, {
    zh: false,
    onDiscussHQ: txt => reviewDiscussCalls.push(txt),
  });
  const reviewDiscussBtn = collect(insTree).find(n => n.attrs['data-testid'] === 'hq-ins-discuss-review-hq');
  assert.ok(reviewDiscussBtn);
  reviewDiscussBtn.onclick();
  assert.equal(reviewDiscussCalls.length, 1);
  assert.equal(reviewDiscussCalls[0], hqInsights.buildReviewDiscussPrompt(review, false));

  // 3. Board prompts (EN & ZH) — Reply, Accept recommendation, and Refresh.
  const boardPayload = {
    exists: true,
    text: '# Board\n',
    structured: {
      freshness: { stale: true, age_sec: 9000 },
      fleet: { drift_untracked: 1, drift_gone: 0 },
      decisions: [
        { number: 44, headline: 'Ship release candidate now?', has_suggestion: true },
      ],
    },
  };
  for (const zh of [false, true]) {
    const prefilled = [];
    const boardTree = hqHub.renderBoardView(doc, boardPayload, {
      zh,
      onPrefillHQ: txt => prefilled.push(txt),
    });
    const bNodes = collect(boardTree);
    bNodes.find(n => n.attrs['data-testid'] === 'hq-board-decision-reply-44').onclick();
    bNodes.find(n => n.attrs['data-testid'] === 'hq-board-decision-accept-44').onclick();
    bNodes.find(n => n.attrs['data-testid'] === 'hq-board-reconcile').onclick();
    assert.equal(prefilled.length, 3);
    if (!zh) {
      assert.equal(prefilled[0], '> **[Situation Board · Decision #44]** Ship release candidate now?\n\nMy reply: ');
      assert.equal(prefilled[1], '> **[Situation Board · Decision #44]** Ship release candidate now?\n\nAgreed — please proceed with your recommendation.');
      assert.equal(prefilled[2], '> **[Situation Board]** notes/board.md\n\nPlease reconcile and refresh the situation board against live panes and pending decisions.');
    } else {
      assert.equal(prefilled[0], '> **【态势板 · 待定 #44】**Ship release candidate now?\n\n我的回复：');
      assert.equal(prefilled[1], '> **【态势板 · 待定 #44】**Ship release candidate now?\n\n同意，按你的建议推进。');
      assert.equal(prefilled[2], '> **【态势板】**notes/board.md\n\n请根据当前实况刷新并整理态势板，补齐未入板窗格并核实待定事项。');
    }
  }

  // 4. Knowledge prompts (EN & ZH) — Refine entry and Write up pending notes.
  assert.equal(
    hqHub.knowledgeRefinePrompt('rules/prefill-ux', 'Keep cursor at end', false),
    '> **[Knowledge · rules/prefill-ux]** Keep cursor at end\n\n' +
      'Please refine this entry into two parts: top 2–3 concise core rules, with remaining logs/citations under "## Evidence & history" (at most 3). If obsolete, recommend retiring it with a brief reason.'
  );
  assert.equal(
    hqHub.knowledgeRefinePrompt('rules/prefill-ux', '保持光标在末尾', true),
    '> **【知识库 · rules/prefill-ux】**保持光标在末尾\n\n' +
      '请精炼整理该条目：顶部保留 2–3 条简明核心规则，其余历史排查经过与出处归并到「## 证据与历史」（最多 3 条）；若已过时请直接建议退休并说明原因。'
  );
  assert.equal(
    hqHub.knowledgeWriteUpPrompt(3, false),
    '> **[Knowledge · Pending Notes]** 3 captured notes\n\n' +
      'Please review and write up the pending captured notes into the knowledge base.'
  );
  assert.equal(
    hqHub.knowledgeWriteUpPrompt(3, true),
    '> **【知识库 · 待提炼线索】**共 3 条\n\n' +
      '请整理这些待提炼线索并写入知识库。'
  );

  // 5. Matter prompts (EN & ZH) — Human input choices, Add guidance, Check latest status, and lifecycle.
  assert.equal(
    hqMatter.humanInputPrompt('Ship at 18:00?', 'Proceed now', false),
    '> **[Matter · Question]** Ship at 18:00?\n\nProceed now'
  );
  assert.equal(
    hqMatter.humanInputPrompt('Ship at 18:00?', '', false),
    '> **[Matter · Question]** Ship at 18:00?\n\nMy reply: '
  );
  assert.equal(
    hqMatter.humanInputPrompt('今晚 18:00 发布吗？', '可以发布', true),
    '> **【待确认问题】**今晚 18:00 发布吗？\n\n可以发布'
  );
  assert.equal(
    hqMatter.humanInputPrompt('今晚 18:00 发布吗？', '', true),
    '> **【待确认问题】**今晚 18:00 发布吗？\n\n我的回复：'
  );
  assert.equal(hqMatter.guidancePrompt('Release v1.0', false), '> **[Matter]** Release v1.0\n\nMy guidance: ');
  assert.equal(hqMatter.guidancePrompt('发布 v1.0', true), '> **【事项】**发布 v1.0\n\n补充指示：');
  assert.match(hqMatter.statusCheckPrompt('Release v1.0', false), /^> \*\*\[Matter\]\*\* Release v1\.0\n\nPlease check the latest status/);
  assert.match(hqMatter.statusCheckPrompt('发布 v1.0', true), /^> \*\*【事项】\*\*发布 v1\.0\n\n请核查该事项的最新进展/);
  assert.equal(
    hqMatter.lifecyclePrompt('Release v1.0', 'completed', false),
    '> **[Matter]** Release v1.0\n\nPlease verify and mark this matter as completed.'
  );
  assert.equal(
    hqMatter.lifecyclePrompt('发布 v1.0', 'closed', true),
    '> **【事项】**发布 v1.0\n\n请结束事项，不再继续跟进。'
  );

  const matterPrefills = [];
  const matterTree = hqMatter.renderMatterDetail(doc, {
    matter: {
      id: 'm-hpx',
      title: 'Release v1.0',
      state: 'needs-input',
      user_input: { id: 'q-1', prompt: 'Ship at 18:00?', choices: ['Proceed now'] },
    },
    messages: [],
  }, {
    zh: false,
    canPrefill: true,
    onPrefill: txt => matterPrefills.push(txt),
  });
  collect(matterTree).find(n => n.className.includes('hq-choice-btn')).onclick();
  assert.deepEqual(matterPrefills, ['> **[Matter · Question]** Ship at 18:00?\n\nProceed now']);

  // 6. applyComposerPrefill expands compact composer, sets value, dispatches input, places caret at end, and scrolls to bottom (immediate + deferred).
  let expanded = false;
  let focusCount = 0;
  let inputEvents = 0;
  const rafQueue = [];
  const deferQueue = [];
  const ta = {
    value: '',
    isConnected: true,
    selectionStart: 0,
    selectionEnd: 0,
    scrollTop: 0,
    scrollHeight: 40,
    focus() { focusCount++; },
    setSelectionRange(start, end) {
      this.selectionStart = start;
      this.selectionEnd = end;
    },
    dispatchEvent(ev) {
      if (ev && ev.type === 'input') {
        inputEvents++;
        this.scrollHeight = 260;
      }
    },
  };
  const composer = {
    el: { querySelector: sel => (sel === 'textarea' ? ta : null) },
    input: ta,
    focus() { expanded = true; ta.focus(); },
  };
  const longPrompt = hqInsights.buildDiscussPrompt(rec, review, false);
  const ok = hqHub.applyComposerPrefill(composer, longPrompt, {
    raf: fn => rafQueue.push(fn),
    defer: fn => deferQueue.push(fn),
  });
  assert.deepEqual(ok, { inserted: true, preservedExisting: false });
  assert.equal(expanded, true);
  assert.equal(inputEvents, 1);
  assert.equal(ta.value, longPrompt);
  assert.equal(ta.selectionStart, longPrompt.length);
  assert.equal(ta.selectionEnd, longPrompt.length);
  assert.equal(ta.scrollTop, 260);
  assert.ok(focusCount >= 2);
  assert.equal(rafQueue.length, 1);
  assert.equal(deferQueue.length, 1);

  // Simulate browser layout/dialog-close resetting selection and scroll before rAF/timeout runs.
  ta.selectionStart = 0;
  ta.selectionEnd = 0;
  ta.scrollTop = 0;
  ta.scrollHeight = 310;
  rafQueue[0]();
  assert.equal(ta.selectionStart, longPrompt.length);
  assert.equal(ta.selectionEnd, longPrompt.length);
  assert.equal(ta.scrollTop, 310);

  ta.selectionStart = 4;
  ta.selectionEnd = 4;
  ta.scrollTop = 10;
  deferQueue[0]();
  assert.equal(ta.selectionStart, longPrompt.length);
  assert.equal(ta.selectionEnd, longPrompt.length);
  assert.equal(ta.scrollTop, 310);

  // Existing non-empty draft is preserved while caret moves to end of existing draft.
  const existing = 'Existing user draft ';
  ta.value = existing;
  ta.selectionStart = 0;
  ta.selectionEnd = 0;
  ta.scrollTop = 0;
  ta.scrollHeight = 120;
  const preserved = hqHub.applyComposerPrefill(composer, 'Should not overwrite', { raf: () => {}, defer: () => {} });
  assert.deepEqual(preserved, { inserted: false, preservedExisting: true });
  assert.equal(ta.value, existing);
  assert.equal(ta.selectionStart, existing.length);
  assert.equal(ta.selectionEnd, existing.length);
  assert.equal(ta.scrollTop, 120);

  // 7. app.js disables browserDialog restoreFocus before closing HQ Hub dialogs on every prefill path.
  const appSrc = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
  assert.match(appSrc, /onPrefill:\s*function\s*\(text\)\s*\{[^}]*sheet\.restoreFocus\s*=\s*false;\s*sheet\.el\.close\(\);\s*prefillHQComposer\(text\);/);
  assert.match(appSrc, /onPrefillHQ:\s*function\s*\(promptText\)\s*\{[^}]*sheet\.restoreFocus\s*=\s*false;\s*sheet\.el\.close\(\);\s*prefillHQComposer\(promptText\);/);
  assert.match(appSrc, /onDiscussHQ:\s*function\s*\(promptText\)\s*\{[^}]*sheet\.restoreFocus\s*=\s*false;\s*sheet\.el\.close\(\);/);
  assert.match(appSrc, /applyComposerPrefill\(paneComposer,\s*text\)/);
  assert.match(appSrc, /knowledgeWriteUpPrompt\(n,\s*ZH\)/);
});

test('SUH-001 Web calibration panel preserves omissionDraft across failure re-renders, falls back to item.why, and uses canonical ZH toggle label', () => {
  const doc = fakeDoc();
  const now = 1760000000;
  const snapshot = {
    tally: { given: 5, taken: 3, declined: 1, moot: 0, open: 0, omissions: 1 },
    categories: [
      { about: 'neglect', given: 3, taken: 2, declined: 1, omissions: 0, takenRate: 0.667, hasRate: true, effectiveMode: 'normal', userOverride: 'normal' },
    ],
    recent_feedback: [
      {
        id: 'om-why-1',
        about: 'hygiene',
        what: 'Missed stale worktree warning',
        why: 'Blocked release branch cleanup',
        outcome: 'omission',
        harmTier: 'high',
        markedAt: now - 120,
      },
    ],
  };

  // 1. Omission draft populates inputs, keeps disclosure open on failure, and syncs edits.
  const draftUpdates = [];
  const draft = {
    what: 'Missed staging deploy failure',
    about: 'hygiene',
    harm: 'high',
    why: 'Delayed QA signoff',
  };
  const failedPanel = hqHub.renderCalibrationPanel(doc, snapshot, {
    zh: false,
    nowSec: now,
    omissionError: 'Could not record omission. Please retry.',
    omissionDraft: draft,
    onOmissionDraftChange: next => draftUpdates.push(next),
  });
  const nodes = collect(failedPanel);
  const omDetails = nodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-details');
  assert.equal(omDetails.attrs.open, '', 'omission details must remain open on submission error');
  const omWhat = nodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-what');
  const omAbout = nodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-about');
  const omHarm = nodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-harm');
  const omWhy = nodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-why');
  assert.equal(omWhat.value, 'Missed staging deploy failure');
  assert.equal(omAbout.value, 'hygiene');
  assert.equal(omHarm.value, 'high');
  assert.equal(omWhy.value, 'Delayed QA signoff');

  omWhat.value = 'Updated missed alert';
  omWhat.oninput();
  assert.equal(draft.what, 'Updated missed alert');
  assert.equal(draftUpdates.length, 1);
  assert.equal(draftUpdates[0].what, 'Updated missed alert');

  // 2. Empty draft after successful submit resets inputs and leaves disclosure collapsed.
  const resetPanel = hqHub.renderCalibrationPanel(doc, snapshot, {
    zh: false,
    nowSec: now,
    omissionDraft: { what: '', about: '', harm: 'medium', why: '' },
  });
  const resetNodes = collect(resetPanel);
  assert.equal(resetNodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-details').attrs.open, undefined);
  assert.equal(resetNodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-what').value, '');
  assert.equal(resetNodes.find(n => n.attrs['data-testid'] === 'hq-cal-omission-why').value, '');

  // 3. Recent feedback falls back to item.why when item.words is absent.
  assert.match(allText(failedPanel), /Blocked release branch cleanup/);

  // 4. ZH toggle uses canonical 保持提醒 label (never legacy 保持活跃).
  const zhPanel = hqHub.renderCalibrationPanel(doc, snapshot, { zh: true, nowSec: now });
  const zhText = allText(zhPanel);
  assert.match(zhText, /保持提醒/);
  assert.doesNotMatch(zhText, /保持活跃/);
});

test('SUH-002 Web HQ Hub pending captures summary renders 14px SVG chevron and applyComposerPrefill reports preservedExisting', () => {
  const doc = fakeDoc();
  const kbTree = hqHub.renderKnowledgeIndex(doc, {
    entries: [],
    topics: [],
    candidate_items: [{ topic: 'pitfalls', lesson: 'Check worktree before push', at: 1760000000 }],
  }, { zh: false, nowSec: 1760000100 });
  const candSummary = collect(kbTree).find(n => n.tagName === 'SUMMARY' && n.className === 'hq-kb-candidates-summary');
  assert.ok(candSummary, 'expected .hq-kb-candidates-summary element');
  const chev = collect(candSummary).find(n => n.tagName === 'SVG' && n.attrs['class'] === 'hq-board-chevron');
  assert.ok(chev && Number(chev.attrs.width) >= 14 && Number(chev.attrs.height) >= 14, 'pending captures summary must render >= 14px SVG chevron');
  assert.match(allText(candSummary), /Pending captures \(1\)/);

  // applyComposerPrefill returns false without composer/textarea, and structured flags otherwise.
  assert.equal(hqHub.applyComposerPrefill(null, 'hi'), false);
  assert.equal(hqHub.applyComposerPrefill({ el: {} }, 'hi'), false);
  const ta = { value: '', isConnected: true, focus() {}, setSelectionRange() {}, dispatchEvent() {} };
  const composer = { input: ta, focus() {} };
  assert.deepEqual(
    hqHub.applyComposerPrefill(composer, 'First draft', { raf: () => {}, defer: () => {} }),
    { inserted: true, preservedExisting: false }
  );
  assert.equal(ta.value, 'First draft');
  assert.deepEqual(
    hqHub.applyComposerPrefill(composer, 'Second draft', { raf: () => {}, defer: () => {} }),
    { inserted: false, preservedExisting: true }
  );
  assert.equal(ta.value, 'First draft');
});

test('HBNS-003 renderBoardView renders prose-only handoff groups with entries: null and null collection fields without throwing', () => {
  const doc = fakeDoc();
  const now = 2_000_000;
  const payload = {
    exists: true,
    updated_at: now - 30,
    text: '# Board\n\n### 2026-12-20 Archive\nOlder notes archived.',
    structured: {
      version: 1,
      freshness: { updated_at: now - 30, age_sec: 30, stale: false, bytes: 320, lines: 8, oversize: false },
      fleet: { total_live: 1, waiting: 0, working: 1, errored: 0, idle: 0, shell: 0, tracked_panes: 1, decisions: 0 },
      decisions: null,
      panes: null,
      reaped: null,
      untracked_panes: null,
      handoffs: [
        {
          id: 'ho-prose',
          date: '2026-12-20',
          title: '2026-12-20 — Archive summary',
          entries: null,
          body: 'Older milestones compacted into archive.',
        },
      ],
      standing: null,
      extra_sections: null,
    },
  };

  const view = hqHub.renderBoardView(doc, payload, {
    zh: false,
    nowSec: now,
    renderMarkdown: src => {
      const d = doc.createElement('div');
      d.textContent = src;
      return d;
    },
  });
  const text = allText(view);
  assert.match(text, /2026-12-20 — Archive summary/);
  assert.match(text, /Older milestones compacted into archive\./);

  const search = collect(view).find(n => n.attrs['data-testid'] === 'hq-board-search');
  assert.ok(search);
  search.value = 'compacted';
  search.oninput({ target: search });
  assert.match(allText(view), /Older milestones compacted into archive\./);
});
