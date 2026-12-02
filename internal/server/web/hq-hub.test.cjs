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
