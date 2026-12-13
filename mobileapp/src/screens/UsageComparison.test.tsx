import React from 'react';
import renderer, {act} from 'react-test-renderer';
import AsyncStorage from '@react-native-async-storage/async-storage';
import {UsageSheet} from './UsageSheet';
import {UsageReport} from '../api/client';
import {paletteFor} from '../ui/theme';
import {USAGE_HIDDEN_AGENTS_KEY} from '../storage/usagePrefs';

type Json = {children?: (Json | string)[]} | string | null;
function texts(tree: renderer.ReactTestRenderer): string[] {
  const out: string[] = [];
  const walk = (n: Json) => {
    if (n == null) return;
    if (typeof n === 'string') {
      out.push(n);
      return;
    }
    (n.children ?? []).forEach(walk);
  };
  walk(tree.toJSON() as Json);
  return out;
}

const nowSecs = Math.floor(Date.now() / 1000);

const multiAgentReport: UsageReport = {
  sources: [
    {agent: 'claude', name: 'Claude Code', installed: true, tokens: true, account: 'quota'},
    {agent: 'codex', name: 'Codex', installed: true, tokens: true, account: 'quota'},
    {agent: 'agy', name: 'Antigravity', installed: true, tokens: true, account: 'unsupported'},
    {agent: 'kimi', name: 'Kimi Code', installed: true, tokens: true, account: 'unsupported'},
    {agent: 'dsh', name: 'DeepSeek Harness', installed: true, tokens: true, account: 'balance'},
  ],
  limits: {
    at: nowSecs - 60,
    windows: [
      {
        agent: 'claude',
        agent_name: 'Claude Code',
        label: 'claude week (all models)',
        kind: 'week-all',
        pct_used: 48,
        reset_at: 'Dec 3 at 11pm',
        reset_unix: nowSecs + 4 * 86400,
        plan_type: 'max',
      },
      {
        agent: 'codex',
        agent_name: 'Codex',
        label: 'codex week',
        kind: 'week',
        pct_used: 8,
        reset_at: 'Dec 5 at 3pm',
        reset_unix: nowSecs + 6 * 86400,
        plan_type: 'pro',
      },
    ],
    balances: [
      {
        agent: 'dsh',
        agent_name: 'DeepSeek Harness',
        account_id: 'acc-1',
        observed_at: nowSecs - 120,
        wallets: [{currency: 'CNY', amount: '68.50', kind: 'recharge'}],
      },
    ],
  },
  sessions: [
    {pane_id: '%20', loc: 'gtmux:0.0', agent: 'Antigravity', agent_key: 'agy', tok: 1_200_000, ctx: 0.42, rate: 2400},
    {pane_id: '%14', loc: 'hq:0.0', agent: 'Codex', agent_key: 'codex', tok: 350_000, ctx: 0.68, rate: 500},
    {pane_id: '%5', loc: 'mp:0.0', agent: 'Claude Code', agent_key: 'claude', tok: 900_000, ctx: 0.85, rate: 0},
  ],
  history: {
    days: [
      {
        date: '2026-11-28',
        out: 2_800_000,
        in: 24_000_000,
        by_agent: {
          codex: {out: 2_000_000, in: 18_000_000},
          agy: {out: 800_000, in: 6_000_000},
        },
      },
      {
        date: '2026-11-29',
        out: 1_000_000,
        in: 9_500_000,
        by_agent: {
          codex: {out: 250_000, in: 2_500_000},
          agy: {out: 750_000, in: 7_000_000},
        },
      },
    ],
    today_out: 1_000_000,
    week_out: 3_800_000,
    today_in: 9_500_000,
    week_in: 33_500_000,
    by_agent: [
      {agent_key: 'codex', agent_name: 'Codex', today_out: 250_000, week_out: 2_250_000, today_in: 2_500_000, week_in: 20_500_000},
      {agent_key: 'agy', agent_name: 'Antigravity', today_out: 750_000, week_out: 1_550_000, today_in: 7_000_000, week_in: 13_000_000},
    ],
    activity: {
      since: '2026-11-28',
      series: [
        {date: '2026-11-28', out: 2_800_000, by_agent: {codex: 2_000_000, agy: 800_000}},
        {date: '2026-11-29', out: 1_000_000, by_agent: {codex: 250_000, agy: 750_000}},
      ],
      all_out: 3_800_000,
      peak_out: 2_800_000,
      peak_date: '2026-11-28',
      streak: 2,
      best_streak: 2,
      active_days: 2,
      days_known: 2,
    },
  },
};

beforeEach(() => {
  jest.clearAllMocks();
  (AsyncStorage.getItem as jest.Mock).mockResolvedValue(null);
  (AsyncStorage.setItem as jest.Mock).mockResolvedValue(undefined);
  (AsyncStorage.removeItem as jest.Mock).mockResolvedValue(undefined);
});

describe('USG-CMP-002..004 UsageSheet agent scope, tailored limits, and comparison', () => {
  test('USG-CMP-003 renders streamlined multi-archetype limit cards without redundant pills or elapsed filler', () => {
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <UsageSheet visible usage={multiAgentReport} pal={paletteFor('dark')} lang="zh" onClose={() => {}} />,
      );
    });
    const nodes = texts(tree);
    const rendered = nodes.join(' ');
    expect(rendered).toContain('已用 48%');
    expect(rendered).toContain('已用 8%');
    expect(rendered).toContain('节奏均衡');
    expect(rendered).toContain('CNY 68.50');
    expect(rendered).toContain('会话上下文峰值');
    expect(nodes).not.toContain('订阅额度');
    expect(nodes).not.toContain('多窗口额度');
    expect(nodes).not.toContain('余额');
    expect(nodes).not.toContain('上下文');
    expect(rendered).not.toContain('周期已过');
    expect(rendered).not.toContain('平台报告的额度');
    expect(rendered).not.toContain('所选 Agent 的占比');
    expect(tree.root.findAllByProps({testID: 'usage-lead'})).toHaveLength(0);
    expect(tree.root.findAllByProps({testID: 'usage-context-card-agy'}).length).toBeGreaterThan(0);
  });

  test('USG-CMP-004 renders comparative share bars, switches metric lenses, and synthesizes insights', () => {
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <UsageSheet visible usage={multiAgentReport} pal={paletteFor('light')} lang="zh" onClose={() => {}} />,
      );
    });
    expect(tree.root.findAllByProps({testID: 'usage-compare-share-bar'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'usage-comparison-insights'}).length).toBeGreaterThan(0);
    const initialText = texts(tree).join(' ');
    expect(initialText).toContain('主力切换');
    expect(initialText).toContain('额度余量对比');

    act(() => {
      tree.root.findByProps({testID: 'usage-compare-metric-io'}).props.onPress();
    });
    expect(texts(tree).join(' ')).toContain('输入/输出');

    act(() => {
      tree.root.findByProps({testID: 'usage-compare-metric-capacity'}).props.onPress();
    });
    expect(texts(tree).join(' ')).toContain('额度已用 48%');
  });

  test('USG-CMP-002 scopes limits, activity totals, and sessions via quick chips and persists visibility toggles', () => {
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <UsageSheet visible usage={multiAgentReport} pal={paletteFor('dark')} lang="en" onClose={() => {}} />,
      );
    });

    // Focus exclusively on Antigravity via quick chip.
    act(() => {
      tree.root.findByProps({testID: 'usage-agent-chip-agy'}).props.onPress();
    });
    const agyOnly = texts(tree).join(' ');
    expect(agyOnly).toContain('Showing 1 of 5 agents');
    expect(agyOnly).toContain('gtmux:0.0');
    expect(agyOnly).not.toContain('hq:0.0');
    expect(agyOnly).toContain('1.6M'); // 1,550,000 7d scoped to Antigravity

    // Reset focus back to All, then open persistent Manage Agents picker and hide DeepSeek Harness.
    act(() => {
      tree.root.findByProps({testID: 'usage-agent-chip-all'}).props.onPress();
      tree.root.findByProps({testID: 'usage-agent-picker-toggle'}).props.onPress();
    });
    expect(tree.root.findAllByProps({testID: 'usage-agent-picker-panel'}).length).toBeGreaterThan(0);

    act(() => {
      tree.root.findByProps({testID: 'usage-agent-toggle-dsh'}).props.onPress();
    });
    expect(AsyncStorage.setItem).toHaveBeenCalledWith(USAGE_HIDDEN_AGENTS_KEY, JSON.stringify(['dsh']));
    expect(texts(tree).join(' ')).not.toContain('CNY 68.50');
  });

  test('AGY-LMT-002 renders Antigravity multi-group weekly and 5h session-model quota windows', () => {
    const agyQuotaReport: UsageReport = {
      sources: [
        {agent: 'agy', name: 'Antigravity', installed: true, tokens: true, account: 'quota'},
      ],
      limits: {
        at: nowSecs - 30,
        windows: [
          {
            agent: 'agy',
            agent_name: 'Antigravity',
            label: 'agy week (Gemini)',
            kind: 'week-model',
            model: 'Gemini',
            pct_used: 70,
            reset_at: 'Dec 3 at 7:09pm',
            reset_unix: nowSecs + 4 * 86400,
          },
          {
            agent: 'agy',
            agent_name: 'Antigravity',
            label: 'agy 5h (Gemini)',
            kind: 'session-model',
            model: 'Gemini',
            pct_used: 25,
            reset_at: 'Nov 29 at 11:58am',
            reset_unix: nowSecs + 2 * 3600 + 30 * 60,
          },
          {
            agent: 'agy',
            agent_name: 'Antigravity',
            label: 'agy week (Claude & GPT)',
            kind: 'week-model',
            model: 'Claude & GPT',
            pct_used: 50,
            reset_at: 'Dec 4 at 4:41pm',
            reset_unix: nowSecs + 5 * 86400,
          },
          {
            agent: 'agy',
            agent_name: 'Antigravity',
            label: 'agy 5h (Claude & GPT)',
            kind: 'session-model',
            model: 'Claude & GPT',
            pct_used: 0,
            reset_at: '',
          },
        ],
      },
      sessions: [
        {pane_id: '%20', loc: 'gtmux:0.0', agent: 'Antigravity', agent_key: 'agy', tok: 1_200_000, ctx: 0.42, rate: 1200},
      ],
    };

    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <UsageSheet visible usage={agyQuotaReport} pal={paletteFor('dark')} lang="zh" onClose={() => {}} />,
      );
    });
    const rendered = texts(tree).join(' ');
    expect(rendered).not.toContain('多窗口额度');
    expect(rendered).toContain('周额度（Gemini）');
    expect(rendered).toContain('5 小时（Gemini）');
    expect(rendered).toContain('周额度（Claude & GPT）');
    expect(rendered).toContain('5 小时（Claude & GPT）');
    expect(rendered).toContain('已用 70%');
    expect(rendered).not.toContain('剩 30%');
    expect(tree.root.findAllByProps({testID: 'usage-context-card-agy'}).length).toBe(0);
  });

  test('USG-POL-004 streamlines displayed-agents chooser without explanatory prose or capability tags', () => {
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <UsageSheet visible usage={multiAgentReport} pal={paletteFor('dark')} lang="zh" onClose={() => {}} />,
      );
    });
    act(() => {
      tree.root.findByProps({testID: 'usage-agent-picker-toggle'}).props.onPress();
    });
    const rendered = texts(tree).join(' ');
    expect(rendered).toContain('选择展示的 Agent');
    expect(rendered).toContain('仅选有数据');
    expect(rendered).toContain('全选');
    expect(rendered).toContain('Antigravity');
    expect(rendered).not.toContain('保存在当前设备');
    expect(rendered).not.toContain('Token 与上下文');
    expect(rendered).not.toContain('仅会话状态');
    expect(rendered).not.toContain('账户余额');
  });
});
