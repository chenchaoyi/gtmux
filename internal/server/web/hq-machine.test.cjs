'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const hqMachine = require('./hq-machine.js');

function fakeDoc() {
  function makeNode(tag) {
    return {
      tagName: tag.toUpperCase(),
      className: '',
      textContent: '',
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
  }
  return {
    createElement: makeNode,
    createElementNS(_ns, tag) { return makeNode(tag); },
  };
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

test('MDX-005 Web HQ Machine view renders KPI sparklines, multi-condition summary, sortable processes with drilldown, and copyable orphans', () => {
  const doc = fakeDoc();
  const focused = [];
  const copied = [];
  const sorted = [];
  let idleToggled = null;

  const usagePayload = {
    resource: {
      machine: {
        mem_free_pct: 16,
        mem_tier: 'warn',
        disk_free_gb: 8,
        disk_use_pct: 96,
        warn_key: 'disk-critical',
        load_ratio: 2.35,
        ncpu: 12,
        battery: { present: true, percent: 18, on_ac: false, time_left: '45m' },
      },
      history: [
        { at: 1000, mem_free_pct: 30, disk_use_pct: 95, load_ratio: 1.1 },
        { at: 1015, mem_free_pct: 22, disk_use_pct: 95, load_ratio: 1.8 },
        { at: 1030, mem_free_pct: 16, disk_use_pct: 96, load_ratio: 2.35 },
      ],
      agents: {
        '%1': { rss_mb: 1536, cpu: 15, procs: 4, top_cmd: 'node', top_rss_mb: 812 },
        '%2': { rss_mb: 420, cpu: 92, procs: 2, top_cmd: 'go', top_rss_mb: 310 },
        '%9': { rss_mb: 0, cpu: 0, procs: 1, top_cmd: 'zsh', top_rss_mb: 0 },
      },
      orphans: [
        { pid: 4321, rss_mb: 1400, comm: 'claude', kind: 'agent', hint: 'detached · `kill 4321`' },
      ],
    },
  };
  const agents = [
    { pane_id: '%1', title: 'Frontend', agent: 'Claude Code' },
    { pane_id: '%2', title: 'Backend', agent: 'Codex' },
  ];

  const tree = hqMachine.renderMachineView(doc, usagePayload, {
    zh: true,
    agents,
    sortBy: 'rss',
    ascending: false,
    showIdle: false,
    onFocusPane: pane => focused.push(pane),
    onCopyCommand: (cmd, pid) => copied.push({ cmd, pid }),
    onSortChange: (key, asc) => sorted.push({ key, asc }),
    onToggleIdle: next => { idleToggled = next; },
  });

  const nodes = collect(tree);
  const text = allText(tree);

  // Multi-condition summary surfaces all concurrent warnings.
  const summaryNode = nodes.find(n => n.attrs['data-testid'] === 'hq-machine-summary');
  assert.ok(summaryNode);
  assert.match(summaryNode.className, /is-red/);
  assert.match(summaryNode.textContent, /内存偏紧/);
  assert.match(summaryNode.textContent, /磁盘告急/);
  assert.match(summaryNode.textContent, /负载偏高/);
  assert.match(summaryNode.textContent, /电量偏低/);

  // KPI sparklines render polylines when history has >= 2 points.
  for (const id of ['memory', 'disk', 'load']) {
    const svg = nodes.find(n => n.attrs['data-testid'] === 'hq-machine-sparkline-' + id);
    assert.ok(svg, 'expected sparkline for ' + id);
    const poly = svg.children.find(c => c.tagName === 'POLYLINE');
    assert.ok(poly && poly.attrs.points.split(' ').length === 3);
  }
  // Battery card renders without sparkline.
  assert.ok(nodes.find(n => n.attrs['data-testid'] === 'hq-machine-card-battery'));

  // Session processes ordered by RSS with subprocess drilldown and collapsed idle shell.
  const procRows = nodes.filter(n => (n.attrs['data-testid'] || '').startsWith('hq-machine-row-'));
  assert.deepEqual(procRows.map(n => n.attrs['data-testid']), ['hq-machine-row-%1', 'hq-machine-row-%2']);
  assert.match(text, /4 个进程 · node 812 MB/);
  assert.match(text, /1 个空闲终端（0 MB）/);

  // Clicking a session row focuses that pane.
  procRows[0].onclick();
  assert.deepEqual(focused, ['%1']);

  // Clicking CPU sort requests CPU sort.
  const cpuSort = nodes.find(n => n.attrs['data-testid'] === 'hq-machine-sort-cpu');
  cpuSort.onclick();
  assert.deepEqual(sorted, [{ key: 'cpu', asc: false }]);

  // Clicking idle toggle reveals idle shells on next render.
  const idleToggle = nodes.find(n => n.attrs['data-testid'] === 'hq-machine-idle-toggle');
  idleToggle.onclick();
  assert.equal(idleToggled, true);

  // Orphans localize cleanly without raw backticks and copy exact command.
  assert.ok(!text.includes('`kill 4321`'));
  const copyBtn = nodes.find(n => n.attrs['data-testid'] === 'hq-machine-orphan-copy-4321');
  assert.ok(copyBtn);
  copyBtn.onclick();
  assert.deepEqual(copied, [{ cmd: 'kill 4321', pid: 4321 }]);
});

test('MDX-006 Web HQ Machine view stays strictly read-only and owner-gated in app.js', () => {
  const machineSrc = fs.readFileSync(path.join(__dirname, 'hq-machine.js'), 'utf8');
  const appSrc = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
  const htmlSrc = fs.readFileSync(path.join(__dirname, 'index.html'), 'utf8');

  // Module loads in index.html before app.js.
  const machineIdx = htmlSrc.indexOf('data-src="hq-machine.js"');
  const appIdx = htmlSrc.indexOf('data-src="app.js"');
  assert.ok(machineIdx > 0 && machineIdx < appIdx, 'hq-machine.js must load before app.js');

  // Strictly read-only: no destructive fetch/POST endpoints inside hq-machine.js.
  assert.doesNotMatch(machineSrc, /\/api\/.*kill|\/api\/.*reap|method\s*:\s*['"]POST['"]/i);

  // Owner-only gate: openHQMatters requires SHARE.all and exposes the machine tab via /api/usage.
  assert.match(appSrc, /function openHQMatters[\s\S]*?if \(!SHARE\.all/);
  assert.match(appSrc, /\{id:\s*'machine',\s*label:\s*T\('Machine',\s*'机器'\)\}/);
  assert.match(appSrc, /api\('\/api\/usage'\)/);
});
