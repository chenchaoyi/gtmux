'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const hqInsights = require('./hq-insights.js');

function fakeDoc() {
  let doc;
  function makeNode(tag) {
    const node = {
      tagName: tag.toUpperCase(),
      className: '',
      textContent: '',
      value: '',
      title: '',
      hidden: false,
      disabled: false,
      selected: false,
      type: '',
      style: {},
      attrs: {},
      children: [],
      ownerDocument: null,
      setAttribute(k, v) { this.attrs[k] = String(v); },
      getAttribute(k) { return this.attrs[k]; },
      appendChild(child) { this.children.push(child); return child; },
      set innerHTML(v) { if (v === '') this.children = []; },
    };
    node.ownerDocument = doc;
    return node;
  }
  doc = {
    createElement: makeNode,
    createElementNS(_ns, tag) { return makeNode(tag); },
  };
  return doc;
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

function sampleReport() {
  const grid = Array.from({ length: 7 }, () => Array(24).fill(0));
  grid[0][14] = 8;
  grid[2][23] = 3;
  grid[5][10] = 4;
  return {
    generated_at: 1765350000,
    days: 30,
    filter_agent: '',
    filter_project: '',
    available_agents: ['Claude Code', 'Codex', 'Antigravity'],
    available_projects: ['gtmux', 'ccy-dev'],
    index: { last_sync_at: 1765349900, tracked_files: 42, index_bytes: 39321 },
    summary: {
      sessions: 18,
      prompts: 142,
      turns: 756,
      avg_turns: 5.3,
      input_tokens: 1800000,
      cached_tokens: 900000,
      output_tokens: 300000,
      total_tokens: 2100000,
      cache_hit_rate: 0.667,
      correction_count: 24,
      correction_rate: 0.169,
      high_friction_count: 3,
      high_friction_rate: 0.167,
    },
    heatmap: {
      grid,
      max_cell: 8,
      peak_hour_start: 14,
      peak_hour_end: 17,
      late_night_pct: 0.12,
      weekend_pct: 0.21,
    },
    agents: [
      { agent: 'Claude Code', sessions: 10, prompts: 82, share: 0.577, correction_rate: 0.146, total_tokens: 1300000 },
      { agent: 'Codex', sessions: 8, prompts: 60, share: 0.423, correction_rate: 0.20, total_tokens: 800000 },
    ],
    projects: [
      { project: 'gtmux', sessions: 14, prompts: 112, share: 0.789, correction_rate: 0.161 },
      { project: 'ccy-dev', sessions: 4, prompts: 30, share: 0.211, correction_rate: 0.20 },
    ],
    prompt_buckets: [
      { id: 'short_vague', prompts: 28, corrections: 10, correction_rate: 0.357, avg_turns: 7.4 },
      { id: 'grounded', prompts: 54, corrections: 5, correction_rate: 0.093, avg_turns: 3.8 },
      { id: 'structured', prompts: 36, corrections: 5, correction_rate: 0.139, avg_turns: 4.5 },
      { id: 'medium', prompts: 24, corrections: 4, correction_rate: 0.167, avg_turns: 5.1 },
    ],
    prompt_finding: 'Grounded prompts (with screenshots/files/logs) rework at 9.3% vs 35.7% for short vague prompts.',
    skills: [
      { name: 'openspec-apply-change', invocations: 14, sessions: 9, share: 0.56 },
      { name: 'code-review-expert', invocations: 11, sessions: 7, share: 0.44 },
    ],
    dormant_skills: [
      { name: 'humanizer' },
      { name: 'find-skills' },
    ],
    installed_skills_count: 4,
    tools: [
      { tool: 'Bash', calls: 120, errors: 18, failure_rate: 0.15, loops: 2, top_error: 'exit status 1: test failed' },
      { tool: 'Edit', calls: 95, errors: 4, failure_rate: 0.042, loops: 0, top_error: '' },
    ],
    friction_sessions: [
      {
        session_id: 'sess-alpha-123456789',
        source_deleted: true,
        agent: 'Codex',
        project: 'gtmux',
        last_at: 1765348800,
        prompts: 16,
        turns: 54,
        corrections: 7,
        correction_rate: 0.438,
        tool_errors: 9,
        tool_loops: 2,
        friction_score: 82,
        friction_reasons: ['tool_loop:2', 'high_rework:44%', 'tool_errors:9', 'long_rework_session'],
      },
    ],
  };
}

test('INS-004 Web HQ Insights renders populated report, filters, SVG dormant toggle, and friction sessions', () => {
  const doc = fakeDoc();
  const container = doc.createElement('div');
  const events = { days: [], agents: [], projects: [], refreshes: 0, dormant: [] };

  const root = hqInsights.renderInsightsView(container, {
    data: sampleReport(),
    days: 30,
    agent: '',
    project: '',
    showDormant: false,
  }, {
    zh: false,
    onDaysChange: d => events.days.push(d),
    onAgentChange: a => events.agents.push(a),
    onProjectChange: p => events.projects.push(p),
    onRefresh: () => { events.refreshes += 1; },
    onToggleDormant: open => events.dormant.push(open),
  });

  assert.equal(container.children.length, 1);
  assert.equal(container.children[0], root);

  const nodes = collect(root);
  const text = allText(root);

  // KPIs present and formatted.
  assert.match(allText(nodes.find(n => n.attrs['data-testid'] === 'hq-ins-kpi-prompts')), /142/);
  assert.match(allText(nodes.find(n => n.attrs['data-testid'] === 'hq-ins-kpi-prompts')), /18 sessions/);
  assert.match(allText(nodes.find(n => n.attrs['data-testid'] === 'hq-ins-kpi-tokens')), /2\.1M/);
  assert.match(allText(nodes.find(n => n.attrs['data-testid'] === 'hq-ins-kpi-tokens')), /66\.7%/);
  assert.match(allText(nodes.find(n => n.attrs['data-testid'] === 'hq-ins-kpi-rework')), /16\.9%/);
  assert.match(allText(nodes.find(n => n.attrs['data-testid'] === 'hq-ins-kpi-friction')), /3/);

  // Heatmap renders 7 x 24 = 168 cells and highlights peak cell.
  const hmCells = nodes.filter(n => n.className && n.className.includes('hq-ins-hm-cell'));
  assert.equal(hmCells.length, 168);
  const peakCell = hmCells.find(c => c.attrs['data-day'] === '0' && c.attrs['data-hour'] === '14');
  assert.ok(peakCell && peakCell.className.includes('lv-4'));
  assert.equal(peakCell.attrs['data-count'], '8');

  // Prompt buckets are ordered canonically and quantitative finding renders.
  const bucketIds = nodes
    .map(n => n.attrs['data-testid'] || '')
    .filter(id => id.startsWith('hq-ins-bucket-'));
  assert.deepEqual(bucketIds, [
    'hq-ins-bucket-grounded',
    'hq-ins-bucket-structured',
    'hq-ins-bucket-medium',
    'hq-ins-bucket-short_vague',
  ]);
  const finding = nodes.find(n => n.attrs['data-testid'] === 'hq-ins-finding');
  assert.ok(finding && allText(finding).includes('9.3% vs 35.7%'));

  // Skills & Tools tables render expected rows and loop badge.
  assert.equal(nodes.filter(n => n.attrs['data-testid'] === 'hq-ins-skill-row').length, 2);
  assert.equal(nodes.filter(n => n.attrs['data-testid'] === 'hq-ins-tool-row').length, 2);
  assert.match(text, /exit status 1: test failed/);
  assert.ok(nodes.find(n => n.attrs['data-testid'] === 'hq-ins-tool-loop' && n.textContent === '×2'));

  // Dormant skills toggle uses >=14px SVG chevron, starts collapsed, and expands on click.
  const dormantToggle = nodes.find(n => n.attrs['data-testid'] === 'hq-ins-dormant-toggle');
  const dormantList = nodes.find(n => n.attrs['data-testid'] === 'hq-ins-dormant-list');
  assert.ok(dormantToggle && dormantList);
  assert.equal(dormantToggle.attrs['aria-expanded'], 'false');
  assert.equal(dormantList.hidden, true);
  const chevSvg = collect(dormantToggle).find(n => n.tagName === 'SVG');
  assert.ok(chevSvg, 'dormant toggle must use an SVG chevron');
  assert.ok(Number(chevSvg.attrs.width) >= 14 && Number(chevSvg.attrs.height) >= 14);

  dormantToggle.onclick();
  assert.equal(dormantToggle.attrs['aria-expanded'], 'true');
  assert.equal(dormantList.hidden, false);
  assert.deepEqual(events.dormant, [true]);

  // Friction session renders project, agent, score badge, and formatted reasons.
  const frictionRows = nodes.filter(n => n.attrs['data-testid'] === 'hq-ins-friction-row');
  assert.equal(frictionRows.length, 1);
  assert.match(allText(nodes.find(n => n.attrs['data-testid'] === 'hq-ins-friction-card')), /Showing 1 of 3/);
  assert.match(allText(frictionRows[0]), /Original log removed/);
  assert.match(allText(frictionRows[0]), /Score 82/);
  assert.match(allText(frictionRows[0]), /Tool loop ×2/);
  assert.match(allText(frictionRows[0]), /High rework 44%/);

  // Filter toolbar callbacks fire cleanly.
  nodes.find(n => n.attrs['data-testid'] === 'hq-ins-days-7').onclick();
  nodes.find(n => n.attrs['data-testid'] === 'hq-ins-days-0').onclick();
  assert.deepEqual(events.days, [7, 0]);

  const agentSel = nodes.find(n => n.attrs['data-testid'] === 'hq-ins-agent');
  agentSel.value = 'Codex';
  agentSel.onchange();
  assert.deepEqual(events.agents, ['Codex']);

  const projSel = nodes.find(n => n.attrs['data-testid'] === 'hq-ins-project');
  projSel.value = 'gtmux';
  projSel.onchange();
  assert.deepEqual(events.projects, ['gtmux']);

  nodes.find(n => n.attrs['data-testid'] === 'hq-ins-refresh').onclick();
  assert.equal(events.refreshes, 1);

  // Zero bare Unicode disclosure triangles anywhere in rendered text.
  assert.doesNotMatch(text, /[▸▾▴◂]/);
});

test('INS-004 Web HQ Insights renders localized ZH labels, loading, error retry, and empty states', () => {
  const doc = fakeDoc();
  const container = doc.createElement('div');

  // Loading state (ZH).
  hqInsights.renderInsightsView(container, { loading: true, days: 30 }, { zh: true });
  assert.match(allText(container), /正在加载会话洞察/);

  // Error state with Retry button (EN).
  let retried = 0;
  hqInsights.renderInsightsView(container, {
    error: 'Unable to load session insights.',
    days: 30,
  }, {
    zh: false,
    onRefresh: () => { retried += 1; },
  });
  const retryBtn = collect(container).find(n => n.attrs['data-testid'] === 'hq-ins-retry');
  assert.ok(retryBtn);
  retryBtn.onclick();
  assert.equal(retried, 1);

  // Empty state (unfiltered ZH).
  hqInsights.renderInsightsView(container, {
    days: 0,
    data: { summary: { sessions: 0, prompts: 0 }, available_agents: [], available_projects: [] },
  }, { zh: true });
  assert.match(allText(container), /暂未索引到本地 Agent 会话/);

  // Empty state (filtered EN).
  hqInsights.renderInsightsView(container, {
    days: 7,
    agent: 'Codex',
    data: { summary: { sessions: 0, prompts: 0 }, available_agents: ['Codex'], available_projects: [] },
  }, { zh: false });
  assert.match(allText(container), /No matching sessions in this window/);

  // Populated ZH check for localized reasons and dormant heading.
  hqInsights.renderInsightsView(container, {
    data: sampleReport(),
    days: 30,
    showDormant: true,
  }, { zh: true });
  const zhText = allText(container);
  assert.match(zhText, /原日志已清理/);
  assert.match(zhText, /沉睡 Skills（2）/);
  assert.match(zhText, /评分 82/);
  assert.match(zhText, /工具循环 ×2/);
  assert.doesNotMatch(zhText, /[▸▾▴◂]/);
});

test('INS-004 Web HQ Insights wiring, UI Craft compliance, and zero bare Unicode triangles', () => {
  const insSrc = fs.readFileSync(path.join(__dirname, 'hq-insights.js'), 'utf8');
  const appSrc = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
  const htmlSrc = fs.readFileSync(path.join(__dirname, 'index.html'), 'utf8');
  const cssSrc = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');

  // Zero bare Unicode triangles in hq-insights.js.
  assert.doesNotMatch(insSrc, /[▸▾▴◂]/);

  // Script loads in index.html alongside hq-machine.js and before app.js.
  const machineIdx = htmlSrc.indexOf('data-src="hq-machine.js"');
  const insIdx = htmlSrc.indexOf('data-src="hq-insights.js"');
  const appIdx = htmlSrc.indexOf('data-src="app.js"');
  assert.ok(machineIdx > 0 && insIdx > machineIdx && insIdx < appIdx);

  // Wired into openHQMatters tabs and calls /api/insights via api(...).
  assert.match(appSrc, /\{id:\s*'insights',\s*label:\s*T\('Insights',\s*'会话洞察'\)\}/);
  assert.match(appSrc, /api\('\/api\/insights\?'/);

  // CSS preserves overflow-safe grids and symmetric toolbar padding.
  assert.match(cssSrc, /\.hq-ins-kpis\s*\{[^}]*repeat\(4,\s*minmax\(0,\s*1fr\)\)/);
  assert.match(cssSrc, /@media\s*\(max-width:\s*720px\)\s*\{[^}]*\.hq-ins-kpis\s*\{[^}]*repeat\(2,\s*minmax\(0,\s*1fr\)\)/);
  assert.match(cssSrc, /\.hq-ins-grid-2\s*\{[^}]*minmax\(min\(340px,\s*100%\),\s*1fr\)/);
  assert.match(cssSrc, /\.hq-ins-toolbar\s*\{[^}]*padding:\s*10px\s+0/);
});

function sampleReview() {
  return {
    version: 1,
    id: 'rev-20261210-01',
    generated_at: 1765351200,
    days: 30,
    agent: '',
    project: '',
    engine: 'deterministic-v1',
    sampled_sessions: 12,
    redacted_hits: 7,
    headline: 'Grounded prompts cut rework by 3.8x; Bash test loops drive most friction.',
    strengths: [
      {
        title: 'Strong context grounding',
        detail: 'Prompts that attach files, logs, or screenshots complete with 9.3% rework.',
        evidence: '54 grounded prompts across 10 sessions',
        metric: '54 grounded prompts across 10 sessions',
        severity: 'positive',
      },
    ],
    improvements: [
      {
        title: 'Consecutive Bash retry loops',
        detail: 'Repeated failing test commands account for 2 tool loops in Codex sessions.',
        evidence: 'sess-alpha-123456789 · exit status 1: test failed',
        metric: '2 loops',
        severity: 'high',
      },
    ],
    recommendations: [
      {
        id: 'rec-grounding-1',
        title: 'Attach failing test output before asking for fixes',
        topic: 'workflows',
        lesson: 'Include the exact failing command and file path in the initial prompt to avoid rework.',
        kind: 'kb_rule',
        evidence: '9.3% vs 35.7% rework rate',
        saved_to_kb: false,
      },
      {
        id: 'rec-skill-2',
        title: 'Review dormant installed skills',
        topic: 'best-practices',
        lesson: 'Prune or invoke unused skills (humanizer, find-skills) to keep skill menus focused.',
        kind: 'skill_prune',
        evidence: '2 dormant skills over 30d',
        saved_to_kb: true,
      },
    ],
  };
}

test('INS2-004 Web HQ Insights renders empty opt-in Coaching Review callout and loading state', () => {
  const doc = fakeDoc();
  const container = doc.createElement('div');
  let generated = 0;

  const root = hqInsights.renderInsightsView(container, {
    data: sampleReport(),
    days: 30,
  }, {
    zh: false,
    onGenerateReview: () => { generated += 1; },
  });

  const nodes = collect(root);
  const coaching = nodes.find(n => n.attrs['data-testid'] === 'hq-ins-coaching');
  assert.ok(coaching, 'coaching review card must render');

  const pill = collect(coaching).find(n => n.attrs['data-testid'] === 'hq-ins-privacy-pill');
  assert.ok(pill);
  assert.match(allText(pill), /Local masking/);

  const emptyCallout = collect(coaching).find(n => n.attrs['data-testid'] === 'hq-ins-coaching-empty');
  assert.ok(emptyCallout);
  assert.match(allText(emptyCallout), /Logs stay on this computer/);

  const genBtn = collect(coaching).find(n => n.attrs['data-ins-action'] === 'generate-review');
  assert.ok(genBtn);
  assert.equal(genBtn.disabled, false);
  assert.match(allText(genBtn), /Generate review/);
  genBtn.onclick();
  assert.equal(generated, 1);

  // Loading state disables Generate review and switches copy (ZH).
  const rootLoading = hqInsights.renderInsightsView(container, {
    data: sampleReport(),
    days: 30,
    reviewLoading: true,
  }, {
    zh: true,
    onGenerateReview: () => { generated += 1; },
  });
  const loadingCoaching = collect(rootLoading).find(n => n.attrs['data-testid'] === 'hq-ins-coaching');
  const loadingBtn = collect(loadingCoaching).find(n => n.attrs['data-ins-action'] === 'generate-review');
  assert.equal(loadingBtn.disabled, true);
  assert.match(allText(loadingBtn), /正在生成…/);
  assert.match(allText(loadingCoaching), /会话复盘/);
  assert.match(allText(loadingCoaching), /本地脱敏/);
  loadingBtn.onclick();
  assert.equal(generated, 1, 'disabled button must not fire onGenerateReview');
});

test('INS2-004 Web HQ Insights renders 3-column Coaching Review, Save to KB transition, and Discuss with HQ callback', () => {
  const doc = fakeDoc();
  const container = doc.createElement('div');
  const savedCalls = [];
  const discussCalls = [];

  const report = sampleReport();
  report.latest_review = sampleReview();

  const root = hqInsights.renderInsightsView(container, {
    data: report,
    days: 30,
  }, {
    zh: false,
    onSaveKB: (rec, rev) => savedCalls.push({ rec, rev }),
    onDiscussHQ: (promptText, rec, rev) => discussCalls.push({ promptText, rec, rev }),
  });

  const coaching = collect(root).find(n => n.attrs['data-testid'] === 'hq-ins-coaching');
  assert.ok(coaching);

  // Privacy pill shows masked count and button flips to Regenerate.
  const pill = collect(coaching).find(n => n.attrs['data-testid'] === 'hq-ins-privacy-pill');
  assert.match(allText(pill), /7 masked locally/);
  const regenBtn = collect(coaching).find(n => n.attrs['data-ins-action'] === 'generate-review');
  assert.match(allText(regenBtn), /Regenerate/);

  // Headline and all 3 columns render.
  const headline = collect(coaching).find(n => n.attrs['data-testid'] === 'hq-ins-coaching-headline');
  assert.ok(headline && allText(headline).includes('Grounded prompts cut rework by 3.8x'));

  const grid = collect(coaching).find(n => n.attrs['data-testid'] === 'hq-ins-review-grid');
  assert.ok(grid && grid.className.includes('hq-ins-review-grid'));
  const colStrengths = collect(grid).find(n => n.attrs['data-testid'] === 'hq-ins-col-strengths');
  const colImprovements = collect(grid).find(n => n.attrs['data-testid'] === 'hq-ins-col-improvements');
  const colRecs = collect(grid).find(n => n.attrs['data-testid'] === 'hq-ins-col-recommendations');
  assert.ok(colStrengths && colImprovements && colRecs);
  assert.doesNotMatch(allText(coaching), /deterministic-v1/);
  assert.match(allText(coaching), /12 sampled sessions/);
  assert.equal(allText(colStrengths).split('54 grounded prompts').length, 2);
  assert.match(allText(colImprovements), /exit status 1: test failed/);
  assert.match(allText(colImprovements), /High priority/);
  assert.match(allText(colStrengths), /Strong context grounding/);
  assert.match(allText(colImprovements), /Consecutive Bash retry loops/);
  assert.match(allText(colRecs), /Attach failing test output/);

  // All SVG icons inside Coaching Review meet the >= 14px UI Craft size floor.
  const svgs = collect(coaching).filter(n => n.tagName === 'SVG');
  assert.ok(svgs.length >= 7);
  svgs.forEach(svg => {
    assert.ok(Number(svg.attrs.width) >= 14 && Number(svg.attrs.height) >= 14);
  });

  // Unsaved recommendation invokes onSaveKB; already-saved recommendation stays disabled.
  const saveBtns = collect(colRecs).filter(n => n.attrs['data-ins-action'] === 'save-kb');
  assert.equal(saveBtns.length, 2);
  assert.equal(saveBtns[0].disabled, false);
  assert.match(allText(saveBtns[0]), /Save to KB/);
  assert.equal(saveBtns[1].disabled, true);
  assert.match(allText(saveBtns[1]), /Saved to KB/);

  saveBtns[0].onclick();
  saveBtns[1].onclick();
  assert.equal(savedCalls.length, 1);
  assert.equal(savedCalls[0].rec.id, 'rec-grounding-1');
  assert.equal(savedCalls[0].rec.topic, 'workflows');
  assert.equal(savedCalls[0].rev.id, 'rev-20261210-01');

  // Re-rendering after save flips button 0 to disabled Saved to KB.
  const afterSave = hqInsights.renderInsightsView(container, {
    data: report,
    days: 30,
    savedRecIds: { 'rec-grounding-1': true },
  }, {
    zh: false,
    onSaveKB: (rec, rev) => savedCalls.push({ rec, rev }),
  });
  const savedBtnsAfter = collect(afterSave).filter(n => n.attrs['data-ins-action'] === 'save-kb');
  assert.equal(savedBtnsAfter[0].disabled, true);
  assert.match(allText(savedBtnsAfter[0]), /Saved to KB/);
  savedBtnsAfter[0].onclick();
  assert.equal(savedCalls.length, 1);

  // Discuss with HQ invokes callback with concise prompt referencing the recommendation.
  const discussBtns = collect(colRecs).filter(n => n.attrs['data-ins-action'] === 'discuss-hq');
  assert.equal(discussBtns.length, 2);
  discussBtns[0].onclick();
  assert.equal(discussCalls.length, 1);
  assert.match(discussCalls[0].promptText, /Attach failing test output/);
  assert.match(discussCalls[0].promptText, /workflows/);
  assert.doesNotMatch(discussCalls[0].promptText, /Supervisor|中控/);

  // Localized ZH rendering + inline error display without wiping review.
  const zhRoot = hqInsights.renderInsightsView(container, {
    data: report,
    days: 30,
    savedRecIds: { 'rec-grounding-1': true },
    reviewError: '暂时无法生成深度复盘建议，请重试。',
  }, {
    zh: true,
    onDiscussHQ: (promptText) => discussCalls.push({ promptText }),
  });
  const zhCoaching = collect(zhRoot).find(n => n.attrs['data-testid'] === 'hq-ins-coaching');
  const zhText = allText(zhCoaching);
  assert.match(zhText, /本地已脱敏 7 处/);
  assert.match(zhText, /重新生成/);
  assert.match(zhText, /有效做法/);
  assert.match(zhText, /遇到的问题/);
  assert.match(zhText, /下一步/);
  assert.match(zhText, /已存入 KB/);
  assert.match(zhText, /与 HQ 讨论/);
  assert.match(zhText, /暂时无法生成深度复盘建议/);
  assert.doesNotMatch(zhText, /Supervisor|中控|[▸▾▴◂]/);

  const zhDiscuss = collect(zhCoaching).find(n => n.attrs['data-ins-action'] === 'discuss-hq');
  zhDiscuss.onclick();
  assert.match(discussCalls[1].promptText, /^> \*\*【会话洞察 · 建议】\*\*（近 30 天 · @workflows）/);
  assert.match(discussCalls[1].promptText, /\n\n我的想法 \/ 问题：$/);
  assert.doesNotMatch(discussCalls[1].promptText, /Supervisor|中控/);
});

test('INS2-004 Web HQ Insights Phase 2 API wiring, Discuss handoff, and responsive CSS craft', () => {
  const insSrc = fs.readFileSync(path.join(__dirname, 'hq-insights.js'), 'utf8');
  const appSrc = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
  const cssSrc = fs.readFileSync(path.join(__dirname, 'style.css'), 'utf8');

  // No Supervisor / 中控 labels or bare Unicode triangles in hq-insights.js.
  assert.doesNotMatch(insSrc, /Supervisor|中控|[▸▾▴◂]/);

  // app.js wires POST /api/insights/review, POST /api/insights/kb, and Discuss with HQ prefill.
  assert.match(appSrc, /api\('\/api\/insights\/review'/);
  assert.match(appSrc, /api\('\/api\/insights\/kb'/);
  assert.match(appSrc, /onDiscussHQ:\s*function\s*\(promptText\)\s*\{[^}]*sheet\.el\.close\(\);[^}]*prefillHQComposer\(promptText\)/);

  // Columns must fit narrow panels without clipping text or focus rings.
  assert.match(cssSrc, /\.hq-ins-review-grid\s*\{[^}]*repeat\(auto-fit,\s*minmax\(min\(100%,\s*\d+px\),\s*1fr\)\)/s);
  assert.match(cssSrc, /\.hq-ins-review-metric\s*\{[^}]*overflow-wrap:\s*anywhere/s);
  assert.match(cssSrc, /@media\s*\(max-width:\s*720px\)\s*\{[^}]*\.hq-ins-review-grid\s*\{[^}]*grid-template-columns:\s*minmax\(0,\s*1fr\)/s);
});
