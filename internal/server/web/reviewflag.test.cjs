'use strict';

const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const source = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');

function descendants(node, out = []) {
  for (const child of node.children || []) {
    out.push(child);
    descendants(child, out);
  }
  return out;
}

function makeHarness({owner = true} = {}) {
  const nodes = new Map();
  const requests = [];
  const element = (tagName = 'div') => ({
    tagName,
    className: '',
    dataset: {},
    attrs: {},
    hidden: false,
    disabled: false,
    value: '',
    textContent: '',
    style: {setProperty() {}, removeProperty() {}},
    children: [],
    listeners: {},
    get innerHTML() { return this._html ?? ''; },
    set innerHTML(v) { this._html = String(v); this.children = []; },
    appendChild(child) { child.parentElement = this; this.children.push(child); return child; },
    append(...list) { list.forEach(c => this.appendChild(c)); },
    setAttribute(k, v) { this.attrs[k] = String(v); },
    getAttribute(k) { return this.attrs[k]; },
    addEventListener(type, fn) { this.listeners[type] = fn; },
    remove() {},
    focus() {},
    scrollIntoView() {},
    querySelectorAll() { return []; },
    querySelector() { return null; },
    classList: (() => {
      const set = new Set();
      return {
        add: c => set.add(c),
        remove: c => set.delete(c),
        contains: c => set.has(c),
        toggle: (c, f) => (f === undefined ? (set.has(c) ? set.delete(c) : set.add(c)) : (f ? set.add(c) : set.delete(c))),
      };
    })(),
  });
  const getNode = id => {
    if (!nodes.has(id)) nodes.set(id, element());
    return nodes.get(id);
  };
  const context = {
    document: {
      documentElement: {dataset: {}},
      readyState: 'loading',
      getElementById: getNode,
      createElement: element,
      addEventListener() {},
      querySelector: () => null,
      querySelectorAll: () => [],
    },
    window: {addEventListener() {}, innerWidth: 1280},
    navigator: {language: 'en-US'},
    location: {pathname: '/', hash: '', search: ''},
    localStorage: {getItem: () => null, setItem() {}, removeItem() {}},
    fetch: async (url, options) => {
      requests.push({url, options});
      return {ok: true, status: 200, json: async () => ({ok: true})};
    },
    console,
    setTimeout: fn => { fn(); return 0; },
    clearTimeout() {},
    setInterval: () => 0,
    clearInterval() {},
  };
  const marker = "  if (document.readyState === 'loading')";
  assert.ok(source.includes(marker));
  const injected = source.replace(marker, `
    globalThis.__test = {
      renderRadar,
      renderTree,
      openAgent,
      postReviewFlag,
      setScope: (tok, all) => {
        token = tok;
        SHARE.known = true;
        SHARE.all = all;
        lastSig = '';
        lastTreeSig = '';
      },
      resetSigs: () => { lastSig = ''; lastTreeSig = ''; },
      setPollStubs: () => { pollRadar = () => {}; pollWB = () => {}; applyMode = () => {}; },
    };
    return;
  ` + marker);
  vm.runInNewContext(injected, context);
  context.__test.setPollStubs();
  context.__test.setScope('tok', owner);
  return {api: context.__test, getNode, requests};
}

test('Web radar places Needs review between Waiting and Working with no Idle duplicates and Clear all', async () => {
  const h = makeHarness({owner: true});
  const agents = [
    {pane_id: '%1', session: 'wait', agent: 'Claude Code', status: 'waiting', task: 'approve', needs_review: true, review_source: 'manual', review_at: 500},
    {pane_id: '%2', session: 'work', agent: 'Codex', status: 'working', task: 'running', needs_review: true, review_source: 'manual', review_at: 400},
    {pane_id: '%3', session: 'rev-old', agent: 'Claude Code', status: 'idle', task: 'older', needs_review: true, review_source: 'auto', review_at: 100},
    {pane_id: '%4', session: 'rev-new', agent: 'Codex', status: 'idle', task: 'newer', needs_review: true, review_source: 'manual', review_at: 300},
    {pane_id: '%5', session: 'idle-plain', agent: 'Gemini', status: 'idle', task: 'done'},
  ];

  h.api.renderRadar(agents);
  const radar = h.getNode('radar');
  const sectionButtons = descendants(radar).filter(n => n.dataset && n.dataset.section);
  assert.deepEqual(sectionButtons.map(b => b.dataset.section), ['waiting', 'working', 'idle']);

  // Flagged idle panes stay in Idle sorted first (%4 then %3 by review_at desc), followed by read %5.
  const idleSection = radar.children[2];
  const idleRows = descendants(idleSection).filter(n => (n.className || '').split(' ').includes('row') && n.tagName === 'div');
  const idleToggleIds = descendants(idleSection).filter(n => n.dataset && n.dataset.reviewToggle).map(n => n.dataset.reviewToggle);
  assert.equal(idleRows.length, 3);
  assert.deepEqual(idleToggleIds, ['%4', '%3', '%5']);

  // Distinct auto dot vs manual SVG bookmark icon on the flagged Idle rows.
  const badges = descendants(idleSection).filter(n => (n.className || '').includes('review-badge'));
  assert.equal(badges.length, 2);
  assert.ok(badges[0].className.includes('manual'));
  assert.ok(badges[0].innerHTML.includes('<svg'));
  assert.ok(badges[1].className.includes('auto'));

  // Clear all button appears in Idle header when unread items exist and posts action: clear_all.
  const reviewReqs = () => h.requests.filter(r => r.url.includes('/api/review-flag'));
  const clearAllBtn = descendants(idleSection).find(n => n.dataset && n.dataset.action === 'clear-all-review');
  assert.ok(clearAllBtn, 'Clear all button must exist in Idle header when unread items exist');
  clearAllBtn.onclick({});
  assert.equal(reviewReqs().length, 1);
  assert.ok(reviewReqs()[0].url.endsWith('/api/review-flag'));
  assert.deepEqual(JSON.parse(reviewReqs()[0].options.body), {action: 'clear_all'});

  // Opening an auto-unread pane fires auto_clear; opening a manual pane does NOT.
  h.api.openAgent(agents[2]);
  assert.equal(reviewReqs().length, 2);
  assert.deepEqual(JSON.parse(reviewReqs()[1].options.body), {pane: '%3', action: 'auto_clear'});

  h.api.openAgent(agents[3]);
  assert.equal(reviewReqs().length, 2, 'manual flag must not fire auto_clear on open');

  // Toggle button on flagged row fires clear; on unflagged row fires mark.
  const toggleFlagged = descendants(radar).find(n => n.dataset && n.dataset.reviewToggle === '%4');
  toggleFlagged.onclick({stopPropagation() {}, preventDefault() {}});
  assert.equal(reviewReqs().length, 3);
  assert.deepEqual(JSON.parse(reviewReqs()[2].options.body), {pane: '%4', action: 'clear'});

  const togglePlain = descendants(radar).find(n => n.dataset && n.dataset.reviewToggle === '%5');
  togglePlain.onclick({stopPropagation() {}, preventDefault() {}});
  assert.equal(reviewReqs().length, 4);
  assert.deepEqual(JSON.parse(reviewReqs()[3].options.body), {pane: '%5', action: 'mark'});
});

test('Web radar hides Needs review when empty and strips all review UI for guests', () => {
  const h = makeHarness({owner: true});
  h.api.renderRadar([{pane_id: '%5', session: 'idle', agent: 'Gemini', status: 'idle', task: 'done'}]);
  let sections = descendants(h.getNode('radar')).filter(n => n.dataset && n.dataset.section).map(b => b.dataset.section);
  assert.deepEqual(sections, ['idle']);
  assert.equal(descendants(h.getNode('radar')).filter(n => n.dataset && n.dataset.action === 'clear-all-review').length, 0);

  // Guest scope never shows Needs review, badges, Clear all, or toggle buttons, and never posts review-flag.
  const g = makeHarness({owner: false});
  const flagged = {pane_id: '%3', session: 'rev', agent: 'Claude Code', status: 'idle', task: 'done', needs_review: true, review_source: 'auto', review_at: 100};
  g.api.renderRadar([flagged]);
  const radar = g.getNode('radar');
  sections = descendants(radar).filter(n => n.dataset && n.dataset.section).map(b => b.dataset.section);
  assert.deepEqual(sections, ['idle']);
  assert.equal(descendants(radar).filter(n => (n.className || '').includes('review-badge')).length, 0);
  assert.equal(descendants(radar).filter(n => n.dataset && n.dataset.reviewToggle).length, 0);
  assert.equal(descendants(radar).filter(n => n.dataset && n.dataset.action === 'clear-all-review').length, 0);
  g.api.openAgent(flagged);
  assert.deepEqual(g.requests.filter(r => r.url.includes('/api/review-flag')), []);
});
