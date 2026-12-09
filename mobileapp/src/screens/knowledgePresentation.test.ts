import {
  formatTopicDisplay,
  knowledgeUsage,
  knowledgeKind,
  knowledgeProvenance,
  knowledgeTopic,
  knowledgeTopicColors,
  knowledgeTopicVisual,
  standingRulesExplanation,
} from './knowledgePresentation';
import {paletteFor} from '../ui/theme';
import {axesLine, matchEntries} from './knowledgeModel';
import {KnowledgeEntry} from '../api/client';
const e: KnowledgeEntry = {id: 'corrections/example', topic: 'corrections', title: 'Avoid duplicate controls', at: 1, kind: 'judgment', provenance: 'correction'};

test('default HQ lookup is visible and is different from a standing HQ instruction', () => {
  const base = knowledgeUsage(e, true);
  expect(base.title).toBe('HQ 按需查阅');
  expect(base.state).toBe('');
  expect(base.explanation).toContain('未写入固定规则文件');
  const plan = knowledgeUsage({...e, promoted_at: 2, audience: 'hq'}, true);
  expect(plan.title).toBe('HQ 固定规则');
  expect(plan.state).toBe('待完成写入');
  expect(plan.line).not.toBe(base.line);
});
test('planning, recorded application and product feedback do not promise agent loading or a product release', () => {
  for (const a of ['hq', 'machine', 'repo']) {
    const pending = knowledgeUsage({...e, audience: a, promoted_at: 2}, false);
    const recorded = knowledgeUsage({...e, audience: a, promoted_at: 2, landed_at: 3}, false);
    expect(pending.state).toBe('Write pending');
    expect(recorded.state).toBe('Application recorded');
    expect(recorded.explanation).toContain('does not confirm');
  }
  expect(knowledgeUsage({...e, audience: 'everyone', promoted_at: 2}, true).state).toBe('待完成反馈');
});
test('legacy and future scopes remain unknown rather than being guessed as HQ-only or already applied', () => {
  for (const old of [{promoted_at: 2}, {landed_at: 3}, {audience: 'future-scope'}]) {
    expect(knowledgeUsage({...e, ...old}, true).title).toBe('用途待确认');
  }
});
test('Chinese metadata and search use visible vocabulary while preserving custom topic values', () => {
  expect(knowledgeKind('judgment', true)).toBe('判断依据');
  expect(knowledgeProvenance('correction', true)).toBe('用户纠正');
  expect(axesLine(e, true)).toBe('判断依据 · 来源：用户纠正');
  expect(knowledgeTopic('my-project', true)).toBe('my-project');
  expect(matchEntries([e], '判断依据 用户纠正')).toEqual([e]);
});

test('KGC-001 knowledge scope explanations name concrete rule files in both languages', () => {
  for (const zh of [true, false]) {
    expect(knowledgeUsage({...e, audience: 'hq', promoted_at: 2}, zh).explanation).toContain('LOCAL.md');
    expect(knowledgeUsage({...e, audience: 'machine', promoted_at: 2}, zh).explanation).toContain('~/.claude/CLAUDE.md');
    expect(knowledgeUsage({...e, audience: 'repo', promoted_at: 2}, zh).explanation).toContain('AGENTS.md');
    expect(knowledgeUsage({...e, audience: 'everyone', promoted_at: 2}, zh).explanation).toContain('GitHub');
  }
});

test('KBTV-003 topic visuals map all built-in and custom topics without colliding with DESIGN status colors and provide EN/ZH standing rules copy', () => {
  const expectedIcons: Array<[string, string]> = [
    ['corrections', 'topicCorrections'],
    ['pitfalls', 'topicPitfalls'],
    ['workflows', 'topicWorkflows'],
    ['best-practices', 'topicBestPractices'],
    ['environment', 'topicEnvironment'],
    ['accounts', 'topicAccounts'],
    ['agent-reliability', 'topicCustom'],
  ];
  const statusHexes = new Set(['#EF4444', '#06B6D4', '#22C55E', '#F59E0B']);
  for (const [topic, icon] of expectedIcons) {
    const visual = knowledgeTopicVisual(topic);
    expect(visual.icon).toBe(icon);
    expect(statusHexes.has(visual.lightInk.toUpperCase())).toBe(false);
    expect(statusHexes.has(visual.darkInk.toUpperCase())).toBe(false);
    const light = knowledgeTopicColors(topic, paletteFor('light'));
    const dark = knowledgeTopicColors(topic, paletteFor('dark'));
    expect(light.ink).toBe(visual.lightInk);
    expect(dark.ink).toBe(visual.darkInk);
  }
  expect(formatTopicDisplay('agent-reliability', false)).toBe('Agent reliability');
  expect(formatTopicDisplay('agent-reliability', true)).toBe('Agent reliability');
  expect(standingRulesExplanation(false)).toBe(
    'Promoted into HQ or local agent instruction files and loaded automatically in every new session. All other knowledge stays in the library for HQ to look up on demand.',
  );
  expect(standingRulesExplanation(true)).toBe(
    '已提升并写入 HQ 或本机 Agent 指令文件，每次新会话自动生效；其余知识保留在库中，由 HQ 按需检索参考。',
  );
});
