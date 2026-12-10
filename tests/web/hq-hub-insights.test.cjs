'use strict';

const assert = require('node:assert/strict');
const {scenario} = require('./harness.cjs');

scenario(
  'W2H-003 Executive Situation Board search & wikilink, Proactive HQ Proposals, Session Insights Coaching Review, and HQ Chat system wake notice',
  {locale: 'en-US', viewport: {width: 1280, height: 900}},
  async (page, fixture) => {
    const now = Math.floor(Date.now() / 1000);
    fixture.state.workspace = {
      matters: [
        {id: 'm-exec', title: 'Ship Wave 2 hardening', state: 'open', updated_at: now - 60, revision: 1, participants: []},
      ],
      overview: {human_input: [], needs_input: [], following: []},
    };
    fixture.state.matters['m-exec'] = {
      schema: 1,
      matter: fixture.state.workspace.matters[0],
      messages: [],
    };
    fixture.state.hqBoard = {
      exists: true,
      updated_at: now - 90,
      text: [
        '# Situation Board',
        '',
        '## Waiting on your decision',
        '1. Approve Wave 2 release checklist — see [[pitfalls/alias-noop]] before running cleanup.',
        '',
        '## Active panes',
        '- `%901` **Web QA** — Investigating retry backoff and cache warmups',
        '- `%902` **Release Audit** — Waiting for approval on deploy guard',
      ].join('\n'),
      structured: {
        fleet: {
          needs_you: 1,
          working: 1,
          waiting: 1,
          idle: 0,
          total_live: 2,
          resource_tier: 'normal',
          resource_summary: 'Disk, memory & load OK',
        },
        decisions: [
          {
            number: 1,
            group: 'Release',
            headline: 'Approve Wave 2 release checklist',
            detail: 'Review [[pitfalls/alias-noop]] before running cleanup.',
          },
        ],
        panes: [
          {
            id: 'p-901',
            pane_id: '%901',
            loc: 'Web QA',
            live_agent: 'Codex',
            live_status: 'working',
            doing: 'Investigating retry backoff and cache warmups',
          },
          {
            id: 'p-902',
            pane_id: '%902',
            loc: 'Release Audit',
            live_agent: 'Claude Code',
            live_status: 'waiting',
            doing: 'Waiting for approval on deploy guard',
          },
        ],
        handoffs: [],
      },
    };
    fixture.state.hqProposals = [
      {
        id: 'prop-1',
        category: 'hygiene',
        summary: 'Prune stale usage cache files older than 30d',
        why_now: 'Cache directory grew above 2000 orphaned files.',
        proposed_action: 'Run gtmux usage prune --days 30',
        harm_tier: 'low',
        autonomy_level: 'L2',
        reversibility: 'reversible',
        status: 'pending',
        created_at: now - 120,
      },
    ];
    fixture.state.insightsReport = {
      days: 30,
      summary: {
        sessions: 12,
        prompts: 64,
        turns: 220,
        avg_turns: 3.4,
        total_tokens: 4500000,
        cache_hit_rate: 0.78,
        correction_rate: 0.08,
        high_friction_count: 2,
        high_friction_rate: 0.16,
      },
      prompt_buckets: [
        {id: 'grounded', prompts: 40, avg_turns: 2.4, correction_rate: 0.04},
        {id: 'short_vague', prompts: 24, avg_turns: 5.1, correction_rate: 0.15},
      ],
      prompt_finding: 'Grounded prompts resolve 2.1x faster than short vague prompts.',
      skills: [{name: 'openspec-propose', invocations: 9, sessions: 5}],
      dormant_skills: [{name: 'unused-alpha'}, {name: 'unused-beta'}, {name: 'unused-gamma'}],
      installed_count: 10,
      tools: [{tool: 'run_command', calls: 120, errors: 12, failure_rate: 0.10, loops: 2, top_error: 'exit status 1'}],
      friction: [{session_id: 's-9', agent: 'Codex', project: 'gtmux', score: 74, turns: 18, corrections: 4, reasons: ['rework', 'tool-loop']}],
      heatmap: {cells: [{day: 0, hour: 10, count: 14}], peak_hour: 10, late_night_pct: 0.12},
      agents: [{agent: 'Codex', sessions: 8, prompts: 42}, {agent: 'Claude Code', sessions: 4, prompts: 22}],
      projects: [{project: 'gtmux', sessions: 12, prompts: 64}],
    };
    fixture.state.turns['%903'] = [
      {
        prompt: '» · gtmux·tick workspace reconciliation | pending:1',
        sender: 'system',
        response: 'Reconciled board state.',
        segments: [{text: 'Reconciled board state.'}],
      },
      {
        prompt: 'Give me a concise morning status',
        sender: 'human',
        response: 'All checks are green.',
        segments: [{text: 'All checks are green.'}],
      },
    ];

    await page.goto(fixture.url + '/#code=TEST-1234');
    await page.locator('#workbench').waitFor({state: 'visible'});

    // 1. Open HQ Hub -> Proactive HQ Proposals tray: verify card & approve round-trip.
    await page.locator('[data-testid="hq-hub-btn"]').first().click();
    const hqDialog = page.locator('dialog.hq-matters-dialog[open]');
    await hqDialog.waitFor({state: 'visible'});

    const proposalCard = hqDialog.locator('[data-testid="hq-proposal-card-prop-1"]');
    await proposalCard.waitFor({state: 'visible'});
    await hqDialog.locator('[data-testid="hq-proposal-act-prop-1-approve"]').click();
    await proposalCard.waitFor({state: 'detached'});
    assert.equal(fixture.state.proposalActs.length, 1);
    assert.deepEqual(fixture.state.proposalActs[0], {id: 'prop-1', action: 'approve'});

    // 2. Executive Situation Board: persistent search input keeps focus while filtering, and [[wikilink]] opens KB entry detail.
    await hqDialog.locator('[data-hq-tab="board"]').click();
    await hqDialog.locator('[data-testid="hq-board-view"]').waitFor({state: 'visible'});
    const searchInput = hqDialog.locator('[data-testid="hq-board-search"]');
    await searchInput.waitFor({state: 'visible'});
    await searchInput.click();
    await searchInput.type('retry', {delay: 10});
    const activeTestId = await page.evaluate(() => document.activeElement && document.activeElement.getAttribute('data-testid'));
    assert.equal(activeTestId, 'hq-board-search', 'Board search input must retain focus across live filtering');
    await searchInput.fill('');

    await hqDialog.locator('[data-testid="hq-board-mode-raw"]').click();
    const wikilink = hqDialog.locator('[data-testid="hq-board-raw"] button.kb-wikilink').first();
    await wikilink.waitFor({state: 'visible'});
    await wikilink.click();
    await hqDialog.locator('[data-testid="hq-kb-view"]').waitFor({state: 'visible'});
    await hqDialog.locator('[data-kb-id="pitfalls/alias-noop"]').click();
    await hqDialog.locator('[data-testid="hq-kb-detail"]').waitFor({state: 'visible'});
    await hqDialog.getByText('/bin/rm').waitFor({state: 'visible'});

    // 3. Session Insights Phase 1 & Phase 2 Coaching Review: window switch, generate redacted review, save to KB.
    await hqDialog.locator('[data-hq-tab="insights"]').click();
    await hqDialog.locator('[data-testid="hq-ins-view"]').waitFor({state: 'visible'});
    await hqDialog.locator('[data-testid="hq-ins-kpis"]').waitFor({state: 'visible'});
    await hqDialog.locator('[data-testid="hq-ins-days-7"]').click();
    await page.waitForFunction(() => true);
    assert.ok(fixture.state.insightsQueries.some(q => q.days === 7), 'switching to 7d must query /api/insights?days=7');

    await hqDialog.locator('[data-testid="hq-ins-generate-review"]').click();
    await hqDialog.locator('[data-testid="hq-ins-review-grid"]').waitFor({state: 'visible'});
    await hqDialog.locator('[data-testid="hq-ins-col-strengths"]').waitFor({state: 'visible'});
    await hqDialog.locator('[data-testid="hq-ins-col-improvements"]').waitFor({state: 'visible'});
    await hqDialog.locator('[data-testid="hq-ins-col-recommendations"]').waitFor({state: 'visible'});

    const saveBtn = hqDialog.locator('[data-testid="hq-ins-save-kb"]').first();
    await saveBtn.click();
    await page.waitForFunction(() => {
      const btn = document.querySelector('[data-testid="hq-ins-save-kb"]');
      return btn && btn.disabled;
    });
    assert.equal(fixture.state.insightsKBSaves.length, 1);
    assert.equal(fixture.state.insightsKBSaves[0].recommendation_id, 'rec-grounding');

    await hqDialog.locator('.dialog-close').click();
    await hqDialog.waitFor({state: 'detached'});

    // 4. HQ Chat: system wake signal renders as .system-wake-row (never a human bubble), real human message renders as human bubble.
    await page.locator('#tree').getByText('Gtmux HQ', {exact: true}).dblclick();
    const hqTile = page.locator('.tile').last();
    await hqTile.waitFor({state: 'visible'});
    await hqTile.locator('.tile-modes [data-m="chat"]').click();
    await hqTile.locator('.system-wake-row').filter({hasText: 'gtmux·tick'}).waitFor({state: 'visible'});
    assert.equal(await hqTile.locator('.u-row, .u-bubble').filter({hasText: 'gtmux·tick'}).count(), 0,
      'system wake must never render as a human prompt bubble');
    await hqTile.getByText('Give me a concise morning status').waitFor({state: 'visible'});
  }
);
