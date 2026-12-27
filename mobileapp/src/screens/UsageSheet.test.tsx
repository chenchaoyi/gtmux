import React from 'react';
import renderer, {act} from 'react-test-renderer';
import Clipboard from '@react-native-clipboard/clipboard';
import {UsageSheet} from './UsageSheet';
import {UsageReport} from '../api/client';
import {Agent} from '../api/types';
import {MachineIcon} from '../ui/MachineIcon';
import {AgentAvatar} from '../ui/AgentAvatar';
import {paletteFor} from '../ui/theme';
import {ApiError, UsageNetworkError, UsageResponseError} from '../api/client';
import {ReadDeadlineError} from '../state/readTask';
import {usageFailure} from './usageFailure';

// Walk the rendered JSON for text: <Text> lands as a HOST node whose type is the string
// 'Text', which a `typeof type !== 'string'` predicate silently excludes.
type Json = {children?: (Json | string)[]} | string | null;
function texts(tree: renderer.ReactTestRenderer): string[] {
  const out: string[] = [];
  const walk = (n: Json) => {
    if (n == null) return;
    if (typeof n === 'string') return void out.push(n);
    (n.children ?? []).forEach(walk);
  };
  walk(tree.toJSON() as Json);
  return out;
}

const render = (usage: UsageReport | null, agents: React.ComponentProps<typeof UsageSheet>['agents'] = []) => {
  let t!: renderer.ReactTestRenderer;
  act(() => {
    t = renderer.create(
      <UsageSheet visible usage={usage} agents={agents} pal={paletteFor('dark')} lang="zh" onClose={() => {}} />,
    );
  });
  return t;
};

const renderState = (props: Partial<React.ComponentProps<typeof UsageSheet>> = {}) => {
  const onRetry = jest.fn();
  let tree!: renderer.ReactTestRenderer;
  act(() => {tree = renderer.create(<UsageSheet visible usage={null} pal={paletteFor('light')} lang="en" onClose={() => {}} onRetry={onRetry} {...props} />);});
  return {tree, onRetry};
};

test('usage states distinguish loading, a valid empty report and an older server', () => {
  const loading = renderState({loading: true});
  expect(texts(loading.tree).join(' ')).toContain('Reading usage');
  expect(loading.tree.root.findAllByProps({testID: 'usage-retry'})).toHaveLength(0);
  const empty = renderState({usage: {sessions: [], types: []}});
  expect(texts(empty.tree).join(' ')).toContain('No usage reported yet');
  const old = renderState({unsupported: true});
  expect(texts(old.tree).join(' ')).toContain('Usage is unavailable on this Mac');
  expect(texts(old.tree).join(' ')).not.toContain('No usage reported yet');
  expect(old.tree.root.findAllByProps({testID: 'usage-retry'})).toHaveLength(0);
});

test('a timeout keeps the previous report, offers retry, and folds technical detail', () => {
  const previous = {sessions: [{agent: 'Codex', agent_key: 'codex', loc: 'kept:0.0', tok: 12, rate: 10}], types: [], history: {today_out: 12, week_out: 32}};
  const {tree, onRetry} = renderState({usage: previous, loadError: true, failure: usageFailure(new ReadDeadlineError(90_000)), lastReadAt: 1000});
  const said = texts(tree).join(' ');
  expect(said).toContain('Usage is taking too long');
  expect(said).toContain('Showing the last successful reading');
  expect(said).toContain('kept:0.0');
  expect(said).not.toContain('90s read deadline');
  const retry = tree.root.findByProps({testID: 'usage-retry'});
  expect(retry.props.accessibilityLabel).toBe('Retry reading usage');
  act(() => retry.props.onPress());
  expect(onRetry).toHaveBeenCalledTimes(1);
  act(() => tree.root.findByProps({testID: 'usage-error-details'}).props.onPress());
  expect(texts(tree).join(' ')).toContain('90s read deadline');
});

test('usage failure guidance follows the actual refusal or transport', () => {
  const abortErr = new Error('aborted');
  abortErr.name = 'AbortError';
  for (const [error, phrase, retry] of [
    [abortErr, 'Usage is taking too long', true],
    [new ApiError(401, 'usage'), 'Pairing is no longer accepted', false],
    [new ApiError(403, 'usage'), 'Usage needs an owner connection', false],
    [new ApiError(503, 'usage'), 'The Mac could not read usage', true],
    [new UsageNetworkError(), 'Could not reach the Mac', true],
    [new UsageResponseError(), 'Usage response is unreadable', true],
  ] as const) {
    const {tree} = renderState({loadError: true, failure: usageFailure(error)});
    expect(texts(tree).join(' ')).toContain(phrase);
    expect(tree.root.findAllByProps({testID: 'usage-retry'}).length > 0).toBe(retry);
  }
});

test('the shared regular sheet keeps the error card bounded and names retry in Chinese', () => {
  const {tree} = renderState({layout: 'regular', lang: 'zh', pal: paletteFor('dark'), loadError: true, failure: usageFailure(new UsageNetworkError())});
  expect(texts(tree).join(' ')).toContain('无法连接到 Mac');
  expect(tree.root.findByProps({testID: 'usage-retry'}).props.accessibilityLabel).toBe('重试读取用量');
  const card = tree.root.findByProps({testID: 'usage-load-state'});
  expect(card.props.style).toEqual(expect.arrayContaining([expect.objectContaining({maxWidth: 520})]));
});

// An agent with a plan and no live session: Codex on a Claude-only day.
const codexOnly: UsageReport = {
  limits: {
    at: 1_789_000_000,
    windows: [
      {agent: 'claude', agent_name: 'Claude Code', label: 'claude week (all models)', pct_used: 76, reset_at: 'Sep 11 at 10:59pm'},
      {agent: 'codex', agent_name: 'Codex', label: 'codex week', pct_used: 0, reset_at: 'Sep 14 at 7:19pm'},
    ],
  },
};

describe('an agent that has a plan but no live session', () => {
  it('is called by its name, not by its registry key', () => {
    // It read "codex" beside "Claude Code" until the report carried the name (2026-09-10):
    // the phone learned spellings from SESSION rows, and this agent has none.
    const seen = texts(render(codexOnly));
    expect(seen).toContain('Codex');
    expect(seen).not.toContain('codex');
  });

  it('asks for an icon at all — the fallback used to carry no hint', () => {
    // No hint meant no request, so the neutral monogram stood in beside a plan gtmux had
    // read perfectly well. The hint is the registry key; /api/icon answers to it.
    const avatars = render(codexOnly).root.findAllByType(AgentAvatar);
    const codex = avatars.find(a => a.props.agent.agent === 'Codex');
    expect(codex).toBeDefined();
    expect(codex!.props.agent.icon).toBeTruthy();
  });
});

describe('a session row', () => {
  const warned: UsageReport = {
    sessions: [
      {pane_id: '%1', loc: 'mp-server-reqs:0.0', agent: 'Claude Code', agent_key: 'claude', tok: 1_345_727, ctx: 0.995, rate: 0, usage_warn: 'ctx 99%'},
      {pane_id: '%2', loc: 'gtmux dev:0.0', agent: 'Claude Code', agent_key: 'claude', tok: 11_270_018, ctx: 0.36, rate: 3447},
      {pane_id: '%3', loc: 'quiet:0.0', agent: 'Claude Code', agent_key: 'claude', tok: 500_000, ctx: 0.2, rate: 0},
    ],
  } as unknown as UsageReport;

  it('states ctx ONCE — two roundings of it used to sit side by side', () => {
    // The screen carried the core's "ctx 99%" in the warn column and its own
    // Math.round(ctx*100) = "ctx 100%" in the sub-line, on the same row (2026-09-10).
    const joined = texts(render(warned)).join('|');
    expect(joined).toContain('ctx 99%');
    expect(joined).not.toContain('ctx 100%');
  });

  it('keeps a warned session on screen and counts only the quiet ones', () => {
    const t = render(warned);
    const seen = texts(t).join('|');
    expect(seen).toContain('mp-server-reqs:0.0'); // warned, idle — never folded away
    expect(seen).toContain('gtmux dev:0.0'); // producing
    expect(seen).not.toContain('quiet:0.0'); // idle and silent → a count
    expect(t.root.findAllByProps({testID: 'usage-rest'}).length).toBeGreaterThan(0);
  });
});

describe('the lead', () => {
  it('omits redundant quota summary lead banners even with multiple or warned windows', () => {
    const window = {agent: 'codex', label: 'codex week', pct_used: 12, reset_at: 'later'};
    expect(render({limits: {windows: [window]}}).root.findAllByProps({testID: 'usage-lead'})).toHaveLength(0);
    expect(render({limits: {windows: [{...window, pct_used: 89, tier: 'warn'}]}}).root.findAllByProps({testID: 'usage-lead'})).toHaveLength(0);
    expect(render(codexOnly).root.findAllByProps({testID: 'usage-lead'})).toHaveLength(0);
    expect(texts(render(codexOnly)).join('|')).toContain('已用 76%');
  });

  it('lifts the machine warning out of the bottom of the page', () => {
    // 18 session rows put an amber disk warning below the fold on 2026-09-10.
    const u = {...codexOnly, resource: {machine: {disk_free_gb: 28, disk_use_pct: 93, tier: 'amber' as const, warn: '磁盘快满了 · 28GB 可用'}}};
    expect(texts(render(u)).join('|')).toContain('磁盘快满了 · 28GB 可用');
  });

  it('draws nothing when there is neither', () => {
    expect(render({sessions: []} as UsageReport).root.findAllByProps({testID: 'usage-lead'})).toHaveLength(0);
  });
});

describe('the machine block', () => {
  const u = {resource: {machine: {disk_free_gb: 28, disk_use_pct: 93, mem_free_pct: 33, load_ratio: 0.79, ncpu: 14, tier: 'amber' as const}}} as UsageReport;

  it('names each resource with an icon', () => {
    const kinds = render(u).root.findAllByType(MachineIcon).map(i => i.props.kind);
    expect(kinds).toEqual(['disk', 'memory', 'load']);
  });

  it('still encodes state three ways, so the icon can stay identity-only', () => {
    // DESIGN §1: colour + shape + glyph. The icon took the shape channel's old place, so
    // the ⚠ must still be there beside the value.
    expect(texts(render(u))).toContain('⚠');
  });
});

// A count is a summary, not a deletion: every one of those sessions used to be on screen.
it('opens the idle ones back up', () => {
  const u = {
    sessions: [
      {pane_id: '%1', loc: 'busy:0.0', agent: 'Claude Code', agent_key: 'claude', tok: 9, ctx: 0.1, rate: 500},
      {pane_id: '%2', loc: 'quiet:0.0', agent: 'Claude Code', agent_key: 'claude', tok: 9, ctx: 0.1, rate: 0},
    ],
  } as unknown as UsageReport;
  const t = render(u);
  expect(texts(t).join('|')).not.toContain('quiet:0.0');
  act(() => t.root.findByProps({testID: 'usage-rest'}).props.onPress());
  expect(texts(t).join('|')).toContain('quiet:0.0');
});

// The year at a glance (usage-activity): with `activity` the block is the heatmap and its
// two sibling pictures behind chips; without it (an older serve) the seven bars stay.
describe('the year at a glance', () => {
  const withActivity: UsageReport = {
    history: {
      days: [{date: '2026-09-15', out: 450_000, in: 0}],
      today_out: 450_000,
      week_out: 3_950_000,
      activity: {
        since: '2026-08-01',
        series: [{date: '2026-08-12', out: 4_100_000}, {date: '2026-09-14', out: 3_500_000}, {date: '2026-09-15', out: 450_000}],
        all_out: 8_050_000, peak_out: 4_100_000, peak_date: '2026-08-12', streak: 2, best_streak: 2, active_days: 3, days_known: 46,
      },
    },
  };
  const ids = (t: renderer.ReactTestRenderer) => t.root.findAll(n => typeof n.props?.testID === 'string').map(n => n.props.testID as string);
  it('UCK-001 draws the heatmap with a numeric output key, figures, stats and chips', () => {
    const t = render(withActivity);
    const all = ids(t);
    expect(all).toContain('usage-heatmap');
    expect(all).toContain('usage-stats');
    expect(all.filter(i => i.startsWith('usage-day-')).length).toBeGreaterThan(100);
    const said = texts(t).join(' ');
    expect(said).toContain('峰值 4.1M · 8月12日');
    expect(said).toContain('按天');
    expect(said).toContain('0 1 250k 500k 1M 2M 4M 8M+');
  });
  it('switches to the weekly bars and the cumulative line', () => {
    const t = render(withActivity);
    act(() => t.root.findByProps({testID: 'usage-mode-week'}).props.onPress());
    expect(ids(t)).toContain('usage-weeks');
    expect(ids(t)).not.toContain('usage-heatmap');
    act(() => t.root.findByProps({testID: 'usage-mode-cum'}).props.onPress());
    expect(ids(t)).toContain('usage-cumulative');
    expect(texts(t).join(' ')).toContain('8.1M');
  });
  it('keeps the seven bars for a serve without activity', () => {
    const t = render({history: {days: [{date: '2026-09-15', out: 450_000, in: 0}], today_out: 450_000, week_out: 450_000}});
    expect(ids(t)).not.toContain('usage-heatmap');
    expect(ids(t)).toContain('usage-day-2026-09-15');
  });
});

test('usage close announces an action rather than its test identifier', () => {
  const t = render(null);
  const close = t.root.findByProps({testID: 'hq-usage-close'});
  expect(close.props.accessibilityRole).toBe('button');
  expect(close.props.accessibilityLabel).toBe('关闭用量');
  act(() => t.unmount());
});


test('native DSH balance keeps exact money strings separate from percentage windows', () => {
 const tree=render({sources:[{agent:'dsh',name:'DeepSeek Harness',installed:true,tokens:true,account:'balance'}],limits:{balances:[{
  agent:'dsh',agent_name:'DeepSeek Harness',account_id:'opaque',observed_at:100,
  wallets:[{currency:'CNY',amount:'12.3400',kind:'recharge'},{currency:'USD',amount:'0',kind:'bonus'}],
 }]}});
 expect(tree.root.findAll(n=>typeof n.type==='string' && n.props.testID==='usage-balance')).toHaveLength(1);
 const text=JSON.stringify(tree.toJSON());
 expect(text).toContain('12.3400');
 expect(tree.root.findAllByProps({testID:'usage-lead'})).toHaveLength(0);
});

describe('provider capacity and recorded output', () => {
  const mixed: UsageReport = {
    sources: [{agent: 'dsh', name: 'DeepSeek Harness', installed: true, tokens: true, account: 'balance'}],
    limits: {dsh_account_status: 'signed-out', windows: [
      {agent: 'claude', agent_name: 'Claude Code', label: 'claude week', pct_used: 100, reset_at: 'old', stale: true, observed_at: 100},
      {agent: 'codex', agent_name: 'Codex', label: 'codex week', pct_used: 12, reset_at: 'later', plan_type: 'prolite', observed_at: 200},
      {agent: 'codex', agent_name: 'Codex', label: 'codex session', pct_used: 90, reset_at: 'old', stale: true, observed_at: 100},
    ]},
    history: {days: [{date: '2026-10-20', out: 129_000, in: 0}], today_out: 129_000, week_out: 189_000,
      by_agent: [{agent_key: 'dsh', agent_name: 'DeepSeek Harness', today_out: 29_000, today_in: 0, week_out: 89_000, week_in: 0}]},
  };

  it('keeps output visible while historical quotas and source gaps start folded', () => {
    const tree = render(mixed);
    const seen = texts(tree).join('|');
    expect(seen).toContain('额度与余额');
    expect(seen).toContain('输出 Token');
    expect(seen).toContain('89k');
    expect(seen).toContain('已用 12%');
    expect(seen).not.toContain('已用 100%');
    expect(seen).not.toContain('已用 90%');
    expect(seen).not.toContain('未登录 DeepSeek Account');
    expect(seen).not.toContain('prolite');
    expect(tree.root.findByProps({testID: 'usage-account-details'}).props.accessibilityState).toEqual({expanded: false});
  });

  it('still requests the built-in icon when a live row has no icon hint', () => {
    const tree = render(mixed, [{agent: 'Codex', pane_id: '%test', icon: ''} as Agent]);
    const codex = tree.root.findAllByType(AgentAvatar).find(a => a.props.agent.agent === 'Codex');
    expect(codex?.props.agent.icon).toBe('codex');
  });

  it('can inspect and re-fold history and account limitations without changing current figures', () => {
    const tree = render(mixed);
    const toggle = () => act(() => tree.root.findByProps({testID: 'usage-account-details'}).props.onPress());
    toggle();
    let seen = texts(tree).join('|');
    expect(seen).toContain('已用 100%');
    expect(seen).toContain('已用 90%');
    expect(seen).toContain('未登录 DeepSeek Account');
    expect(seen).toContain('prolite');
    expect(seen).toContain('不代表账单');
    toggle();
    seen = texts(tree).join('|');
    expect(seen).not.toContain('已用 100%');
    expect(seen).toContain('已用 12%');
    expect(seen).toContain('89k');
  });

  it('retains an unreadable provider inside the disclosure, without inventing a zero quota', () => {
    const tree = render({limits: {unknown: [{agent: 'codex', agent_name: 'Codex', reason: 'rolled-over'}]}});
    expect(texts(tree).join('|')).toContain('暂时没有可用的当前额度或余额');
    expect(texts(tree).join('|')).not.toContain('0%');
    act(() => tree.root.findByProps({testID: 'usage-account-details'}).props.onPress());
    expect(texts(tree).join('|')).toContain('上次报告的窗口已经过去');
  });
});

describe('MDX-004 UsageSheet machine processes, compact/regular layout, and copyable orphans', () => {
  const richUsage: UsageReport = {
    resource: {
      machine: {disk_free_gb: 45, disk_use_pct: 70, mem_free_pct: 22, mem_tier: 'warn', load_ratio: 0.9, ncpu: 10},
      agents: {
        '%1': {rss_mb: 1600, cpu: 10, procs: 4, top_cmd: 'node', top_rss_mb: 900},
        '%2': {rss_mb: 800, cpu: 90, procs: 2, top_cmd: 'go', top_rss_mb: 650},
        '%3': {rss_mb: 400, cpu: 5, procs: 1, top_cmd: 'python3', top_rss_mb: 400},
        '%4': {rss_mb: 200, cpu: 2, procs: 1, top_cmd: 'ruby', top_rss_mb: 200},
      },
      orphans: [{pid: 7777, rss_mb: 640, comm: 'jest', kind: 'build', hint: 'leftover · `kill 7777`'}],
    },
  };
  const liveAgents = [
    {pane_id: '%1', project: 'Alpha', loc: 'alpha:0.0', agent: 'Claude Code', icon: 'claude'} as unknown as Agent,
    {pane_id: '%2', project: 'Beta', loc: 'beta:0.0', agent: 'Codex', icon: 'codex'} as unknown as Agent,
    {pane_id: '%3', project: 'Gamma', loc: 'gamma:0.0', agent: 'Claude Code', icon: 'claude'} as unknown as Agent,
    {pane_id: '%4', project: 'Delta', loc: 'delta:0.0', agent: 'Claude Code', icon: 'claude'} as unknown as Agent,
  ];

  it('caps compact phone view to Top 3 expandable, opens pane on tap, and copies orphan command cleanly', () => {
    const onOpenPane = jest.fn();
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <UsageSheet
          visible
          usage={richUsage}
          agents={liveAgents}
          pal={paletteFor('dark')}
          lang="zh"
          layout="compact"
          onOpenPane={onOpenPane}
          onClose={() => {}}
        />,
      );
    });
    const before = texts(tree).join('|');
    expect(before).toContain('Alpha');
    expect(before).toContain('4 个进程 · node 900 MB');
    expect(before).not.toContain('Delta');
    expect(before).not.toContain('`kill 7777`');

    act(() => tree.root.findByProps({testID: 'usage-proc-toggle-all'}).props.onPress());
    expect(texts(tree).join('|')).toContain('Delta');

    act(() => tree.root.findByProps({testID: 'usage-proc-%1'}).props.onPress());
    expect(onOpenPane).toHaveBeenCalledWith('%1');

    act(() => tree.root.findByProps({testID: 'usage-orphan-copy-7777'}).props.onPress());
    expect(Clipboard.setString).toHaveBeenLastCalledWith('kill 7777');
    act(() => tree.unmount());
  });

  it('shows all sessions immediately on regular iPad layout', () => {
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <UsageSheet
          visible
          usage={richUsage}
          agents={liveAgents}
          pal={paletteFor('dark')}
          lang="en"
          layout="regular"
          onClose={() => {}}
        />,
      );
    });
    expect(texts(tree).join('|')).toContain('Delta');
    expect(tree.root.findAllByProps({testID: 'usage-proc-toggle-all'})).toHaveLength(0);
    act(() => tree.unmount());
  });
});
