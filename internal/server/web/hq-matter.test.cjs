'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const hqMatter = require('./hq-matter.js');

function fakeDoc() {
  function makeNode(tag) {
    const node = {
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

test('HITL-007 Web briefing distinguishes stale silent open matter from active working matter in EN and ZH', () => {
  const now = 2_000_000;
  const staleMatter = {
    id: 'stale-12',
    title: 'Fix all 12 design findings',
    state: 'open',
    assessment: 'Ten fixes merged; D11 waiting on review.',
    updated_at: now - 7 * 86400,
    revision: 4,
    participants: [],
  };
  const staleBriefing = {
    health: 'stale',
    stale: true,
    last_activity_at: now - 7 * 86400,
    idle_seconds: 7 * 86400,
    active_session_count: 0,
    working_session_count: 0,
    waiting_session_count: 0,
    live_sessions_known: true,
    human_action_needed: true,
    summary: 'Ten fixes merged; D11 waiting on review.',
    next_step: 'Verify D11 status',
  };

  const zhStale = hqMatter.summarizeMatterBriefing(staleMatter, staleBriefing, true, now);
  assert.equal(zhStale.isStale, true);
  assert.equal(zhStale.humanActionNeeded, true);
  assert.match(zhStale.statusLine, /7 天无更新/);
  assert.match(zhStale.statusLine, /无活跃会话/);

  const enActive = hqMatter.summarizeMatterBriefing(
    staleMatter,
    {
      health: 'active',
      stale: false,
      last_activity_at: now - 120,
      idle_seconds: 120,
      active_session_count: 1,
      working_session_count: 1,
      waiting_session_count: 0,
      live_sessions_known: true,
      human_action_needed: false,
      summary: 'Worker running tests.',
    },
    false,
    now,
  );
  assert.equal(enActive.isStale, false);
  assert.equal(enActive.isActive, true);
  assert.equal(enActive.humanActionNeeded, false);
  assert.match(enActive.statusLine, /1 session working/);
  assert.match(enActive.statusLine, /Updated 2m ago/);
});

test('HITL-007 Web renderMatterDetail renders briefing, confirmation-gated closure prefill, and collapsed withdrawn decisions', () => {
  const now = 2_000_000;
  const prefilled = [];
  const doc = fakeDoc();
  const detail = {
    schema: 1,
    matter: {
      id: 'm1',
      title: 'Fix all 12 design findings',
      state: 'open',
      assessment: 'Ten fixes merged; D11 waiting on review.',
      updated_at: now - 7 * 86400,
      revision: 4,
      participants: [],
    },
    projection: {
      briefing: {
        health: 'stale',
        stale: true,
        last_activity_at: now - 7 * 86400,
        idle_seconds: 7 * 86400,
        active_session_count: 0,
        working_session_count: 0,
        waiting_session_count: 0,
        live_sessions_known: true,
        human_action_needed: true,
        summary: 'Ten fixes merged; D11 waiting on review.',
      },
    },
    messages: [
      {
        id: 'dec-old',
        seq: 2,
        speaker: 'hq',
        kind: 'decision',
        body: 'Allow diagnostic CI?\n\n• Allow once\n• Keep local',
        at: now - 8 * 86400,
        decision_status: 'withdrawn',
        resolved_by: 'hq-clear',
        resolved_at: now - 7 * 86400,
      },
      {
        id: 'hq-clear',
        seq: 3,
        speaker: 'hq',
        kind: 'progress',
        body: 'HQ withdrew diagnostic CI choice.',
        at: now - 7 * 86400,
        reply_to: 'dec-old',
      },
    ],
  };

  const tree = hqMatter.renderMatterDetail(doc, detail, {
    zh: true,
    nowSec: now,
    canPrefill: true,
    onPrefill: text => prefilled.push(text),
  });
  const nodes = collect(tree);
  const briefingCard = nodes.find(n => n.attrs['data-testid'] === 'hq-matter-briefing-card');
  assert.ok(briefingCard && briefingCard.className.includes('is-stale'));
  assert.match(allText(briefingCard), /7 天无更新/);
  assert.match(allText(briefingCard), /建议你介入/);

  const historical = nodes.find(n => n.attrs['data-testid'] === 'hq-historical-decision-dec-old');
  assert.ok(historical && historical.tagName === 'DETAILS');
  assert.match(allText(historical), /已撤回/);

  // Check latest status prefills directly without mutating workspace over HTTP.
  const checkBtn = nodes.find(n => n.attrs['data-testid'] === 'hq-action-check-status');
  checkBtn.onclick();
  assert.equal(prefilled.length, 1);
  assert.match(prefilled[0], /目标与结论/);

  // Close matter requires confirmation step before invoking onPrefill.
  const closeBtn = nodes.find(n => n.attrs['data-testid'] === 'hq-action-close-matter');
  closeBtn.onclick();
  assert.equal(prefilled.length, 1);
  const confirmClose = collect(tree).find(n => n.attrs['data-testid'] === 'hq-confirm-closed');
  assert.ok(confirmClose);
  confirmClose.onclick();
  assert.equal(prefilled.length, 2);
  assert.match(prefilled[1], /结束事项/);
});

test('HITL-007 Web read-only mode disables HITL prefill actions when HQ composer is unavailable', () => {
  const doc = fakeDoc();
  const detail = {
    schema: 1,
    matter: { id: 'm2', title: 'Read only check', state: 'open', updated_at: 100, revision: 1, participants: [] },
    messages: [],
  };
  const tree = hqMatter.renderMatterDetail(doc, detail, { zh: false, canPrefill: false });
  const checkBtn = collect(tree).find(n => n.attrs['data-testid'] === 'hq-action-check-status');
  assert.equal(checkBtn.disabled, true);
  assert.match(allText(tree), /Read-only view/);
});
