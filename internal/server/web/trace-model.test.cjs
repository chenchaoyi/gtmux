const {test} = require('node:test');
const assert = require('node:assert/strict');
const trace = require('./trace-model.js');

test('providers preserve text/call order and recorded input without duplicating response', () => {
  for (const agent of ['codex', 'claude', 'kimi', 'opencode', 'dsh']) {
    const result = trace.build([{session_id: 'one', prompt: 'Review', response: 'Combined', agent,
      segments: [{steps: [{title: 'call', detail: 'short', input: 'line one\n  line two', workdir: '/project', input_kind: 'command', operation: 'shell', details_truncated: true}]}, {text: 'Reply'}]}]);
    assert.deepEqual(result.events.map(e => e.kind), ['user', 'tool', 'assistant']);
    assert.equal(result.events[1].body, 'line one\n  line two');
    assert.equal(result.events[1].step.workdir, '/project');
    assert.equal(result.events[1].step.truncated, true);
    assert.equal(result.events[2].agent, trace.agentName(agent));
    assert.ok(!result.events.some(e => e.body === 'Combined'));
    assert.ok(!('duration' in result.events[1]) && !('output' in result.events[1]));
  }
});

test('identity survives older history and streaming growth', () => {
  const original = {session_id: 'current', time: '2026-10-28T10:00:00Z', prompt: 'same', segments: [{text: 'In progress'}]};
  const first = trace.build([original]).events;
  const next = trace.build([{...original, time: '2026-10-27T10:00:00Z'}, {...original, segments: [{text: 'More text'}, {steps: [{title: 'Read'}]}]}]).events;
  assert.equal(next[2].key, first[0].key); assert.equal(next[3].key, first[1].key);
  assert.equal(new Set(next.map(e => e.key)).size, next.length);
});

test('homes and mixed HQ histories stay distinct with per-session turn numbering', () => {
  const turns = [{session_id: 'old', agent: 'claude', prompt: 'Before'}, {session_id: 'new', agent: 'codex', prompt: 'After', session_break: {kind: 'new'}}];
  const result = trace.build(turns, {home_id: 'home-a'});
  assert.equal(result.sessions.length, 2);
  assert.deepEqual(result.events.map(e => [e.session, e.agent, e.turn]), [['old', 'Claude Code', 1], ['new', 'Codex', 1]]);
  assert.equal(result.events[1].boundary.kind, 'new');
  assert.notEqual(result.events[0].key, trace.build(turns, {home_id: 'home-b'}).events[0].key);
});

test('missing time, identical prompts and legacy responses stay readable and unique', () => {
  const result = trace.build([{prompt: 'same', response: 'first'}, {prompt: 'same', response: 'second'}, {segments: [{steps: [{title: 'tool', detail: 'summary'}]}]}], {agent: 'kimi', pane_id: '%7'});
  assert.equal(result.events.length, 5); assert.equal(result.events[4].body, 'summary');
  assert.equal(result.events[4].time, ''); assert.equal(new Set(result.events.map(e => e.key)).size, 5);
});

test('search covers full input, workdir, agent and session; filters compose', () => {
  const result = trace.build([{session_id: 'review-session', agent: 'dsh', prompt: 'Review', segments: [{steps: [{title: 'bash', detail: 'summary', input: 'echo 中文', workdir: '/long/project'}]}]}]);
  for (const query of ['中文', '/long/project', 'deepseek', 'review-session']) assert.equal(trace.filter(result.events, query, 'tool', 'all').length, 1);
  assert.equal(trace.filter(result.events, '', 'tool', 'foreign').length, 0);
  assert.equal(trace.filter(result.events, 'absent', 'all', 'all').length, 0);
});

test('bounded overview covers every event, including the last of a long history', () => {
  const events = Array.from({length: 10001}, (_, i) => ({kind: i === 10000 ? 'tool' : 'assistant'}));
  const buckets = trace.overview(events, 120);
  assert.equal(buckets.length, 120); assert.equal(buckets[0].from, 0);
  assert.equal(buckets.at(-1).to, events.length); assert.equal(buckets.at(-1).kind, 'mixed');
  assert.equal(buckets.reduce((n, b) => n + b.to - b.from, 0), events.length);
  assert.deepEqual(trace.overview([]), []);
});

test('empty and malformed optional data never invents events or active content', () => {
  assert.deepEqual(trace.build(null).events, []);
  assert.deepEqual(trace.build([null, {prompt: {}, response: [], segments: [null, {steps: [null]}]}]).events, []);
  assert.equal(trace.build([{prompt: '<script>alert(1)</script>'}]).events[0].body, '<script>alert(1)</script>');
});

const fixtures = require('../../../mobileapp/src/trace/fixtures.json');
const fs = require('node:fs');
const crypto = require('node:crypto');
const path = require('node:path');
for (const fixture of fixtures) test('shared native fixture: ' + fixture.name, () => {
  const index = trace.build(fixture.turns, fixture.context);
  assert.deepEqual(index.events.map(event => event.kind), fixture.kinds);
  assert.deepEqual(index.events.map(event => event.body), fixture.bodies);
  assert.deepEqual(index.sessions.map(session => session.session), fixture.sessions);
});
test('the generated asset identifies the current canonical typed source', () => {
  const inputs = require('../../../mobileapp/src/trace/shared-sources.json');
  const sources = Object.fromEntries(Object.entries(inputs).map(([key, file]) => [key, fs.readFileSync(path.join(__dirname, '../../..', file), 'utf8')]));
  const hash = crypto.createHash('sha256').update(JSON.stringify(sources)).digest('hex');
  assert.ok(fs.readFileSync(path.join(__dirname, 'trace-model.js'), 'utf8').startsWith('// Generated from shared App trace analysis and presentation; SHA256 ' + hash + '\n'));
  const asset = fs.readFileSync(path.join(__dirname, 'trace-model.js'), 'utf8');
  const match = asset.match(/^\/\/ Generated[^\n]+\n\/\/ Body SHA256 ([a-f0-9]{64})\n([\s\S]*)$/);
  assert.ok(match, 'generated source/body hashes are required');
  assert.equal(crypto.createHash('sha256').update(match[2]).digest('hex'), match[1]);
});

const vm = require('node:vm');
test('TOM-002 generated Web trace-model emits dominant priority and trace-view renders semantic .trace-mark classes', () => {
  // 1. Generated trace-model.js preserves kind='mixed' and computes dominant by user > assistant > tool > context.
  const mixed = [
    {kind: 'context'}, {kind: 'tool'}, {kind: 'assistant'}, {kind: 'user'},
  ];
  assert.deepEqual(trace.overview(mixed, 1), [{from: 0, to: 4, kind: 'mixed', dominant: 'user'}]);
  assert.deepEqual(trace.overview(mixed.slice(0, 3), 1), [{from: 0, to: 3, kind: 'mixed', dominant: 'assistant'}]);
  assert.deepEqual(trace.overview(mixed.slice(0, 2), 1), [{from: 0, to: 2, kind: 'mixed', dominant: 'tool'}]);
  assert.deepEqual(trace.overview([{kind: 'context'}, {kind: 'context'}], 1), [{from: 0, to: 2, kind: 'context', dominant: 'context'}]);

  // 2. trace-view.js renders .trace-mark using bucket.dominant instead of unstyled mixed.
  const makeNode = (tag) => {
    const node = {
      tagName: tag.toUpperCase(),
      className: '',
      textContent: '',
      innerHTML: '',
      value: '',
      children: [],
      get childNodes() { return this.children; },
      dataset: {},
      style: {setProperty() {}},
      attrs: {},
      classList: {
        _set: new Set(),
        toggle(cls, force) { if (force === undefined) { if (this._set.has(cls)) this._set.delete(cls); else this._set.add(cls); } else if (force) this._set.add(cls); else this._set.delete(cls); },
        add(cls) { this._set.add(cls); },
        remove(cls) { this._set.delete(cls); },
        contains(cls) { return this._set.has(cls); },
      },
      appendChild(child) { this.children.push(child); return child; },
      append(...items) { this.children.push(...items); },
      insertBefore(child, ref) {
        const idx = this.children.indexOf(ref);
        if (idx >= 0) this.children.splice(idx, 0, child);
        else this.children.push(child);
        return child;
      },
      replaceChildren(...items) { this.children = items; },
      setAttribute(k, v) { this.attrs[k] = String(v); },
      getAttribute(k) { return this.attrs[k] ?? null; },
      removeAttribute(k) { delete this.attrs[k]; },
      addEventListener() {},
      removeEventListener() {},
      querySelector(sel) {
        const cls = sel.startsWith('.') ? sel.slice(1) : null;
        for (const c of this.children) {
          if (cls && String(c.className || '').split(/\s+/).includes(cls)) return c;
          const nested = c.querySelector ? c.querySelector(sel) : null;
          if (nested) return nested;
        }
        return null;
      },
      querySelectorAll() { return []; },
      scrollIntoView() {},
      focus() {},
      getBoundingClientRect() { return {width: 960, height: 640}; },
    };
    return node;
  };
  const doc = {
    createElement: makeNode,
    createElementNS: (_ns, tag) => makeNode(tag),
    createTextNode: text => ({textContent: String(text), children: []}),
    activeElement: null,
  };
  const scope = {
    window: {GtmuxTrace: trace, getSelection: () => null},
    document: doc,
    setTimeout,
    clearTimeout,
    ResizeObserver: class { observe() {} disconnect() {} },
  };
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, 'trace-view.js'), 'utf8'), scope);
  const turns = Array.from({length: 4}, (_, i) => ({
    session_id: 'web-sess',
    agent: 'codex',
    prompt: `Prompt ${i + 1}`,
    time: `2026-12-01T10:0${i}:00Z`,
    segments: [
      {steps: Array.from({length: 40}, (_, j) => ({title: `Run ${j}`, detail: `cmd ${j}`}))},
      {text: `Reply ${i + 1}`},
    ],
  }));
  const view = scope.window.GtmuxTraceView.create({
    T: (en) => en,
    icon: () => '',
    activityIcon: () => '',
    formatTime: () => '',
    markdown: () => makeNode('div'),
    actions: () => makeNode('div'),
    statusLabel: () => 'Idle',
    statusColor: () => '#22C55E',
  });
  view.update(turns, {pane_id: '%1', agent: 'Codex', status: 'idle'});
  const walk = (n, acc = []) => { acc.push(n); for (const c of n.children || []) walk(c, acc); return acc; };
  const marks = walk(view.el).filter(n => typeof n.className === 'string' && n.className.startsWith('trace-mark '));
  assert.ok(marks.length > 0, 'trace-view must render .trace-mark elements');
  assert.ok(marks.every(m => !m.className.includes('mixed')), 'trace-mark must never fall back to unstyled mixed class');
  assert.ok(marks.some(m => m.className === 'trace-mark user'), 'must render user mark');
  assert.ok(marks.some(m => m.className === 'trace-mark assistant'), 'must render assistant mark');
  assert.ok(marks.some(m => m.className === 'trace-mark tool'), 'must render tool mark');
});
