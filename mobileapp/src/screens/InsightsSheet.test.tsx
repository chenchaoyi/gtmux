import React from 'react';
import {Text, TouchableOpacity} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {ApiError, InsightsReport} from '../api/client';
import {demoHQWorkspace} from '../ui/demoHQWorkspace';
import {paletteFor} from '../ui/theme';
import {HQResourceCards} from './HQResourceCards';
import {InsightsSheet} from './InsightsSheet';
import type {HQResourceReadings} from './useHQResourceSummaries';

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

function makeFixtureReport(overrides: Partial<InsightsReport> = {}): InsightsReport {
  const grid = Array.from({length: 7}, (_, d) =>
    Array.from({length: 24}, (__, h) => (d === 2 && h === 15 ? 12 : d === 0 && h === 10 ? 4 : 0)),
  );
  return {
    generated_at: 1_790_000_000,
    days: 30,
    available_agents: ['claude', 'codex'],
    available_projects: ['gtmux', 'mobileapp'],
    index: {
      last_sync_at: 1_790_000_000,
      tracked_files: 42,
      index_bytes: 32_768,
    },
    summary: {
      sessions: 18,
      prompts: 164,
      turns: 295,
      avg_turns: 16.4,
      input_tokens: 1_200_000,
      cached_tokens: 2_800_000,
      output_tokens: 450_000,
      total_tokens: 4_450_000,
      cache_hit_rate: 0.7,
      correction_count: 23,
      correction_rate: 0.14,
      high_friction_count: 2,
      high_friction_rate: 0.111,
    },
    heatmap: {
      grid,
      max_cell: 12,
      peak_hour_start: 14,
      peak_hour_end: 17,
      late_night_pct: 0.08,
      weekend_pct: 0.15,
    },
    agents: [
      {agent: 'codex', sessions: 11, prompts: 104, share: 0.634, correction_rate: 0.11, total_tokens: 2_900_000},
      {agent: 'claude', sessions: 7, prompts: 60, share: 0.366, correction_rate: 0.18, total_tokens: 1_550_000},
    ],
    projects: [
      {project: 'gtmux', sessions: 12, prompts: 118, share: 0.72, correction_rate: 0.12},
    ],
    prompt_buckets: [
      {id: 'grounded', prompts: 64, corrections: 4, correction_rate: 0.0625, avg_turns: 1.5},
      {id: 'structured', prompts: 45, corrections: 5, correction_rate: 0.111, avg_turns: 1.8},
      {id: 'medium', prompts: 35, corrections: 6, correction_rate: 0.171, avg_turns: 2.0},
      {id: 'short_vague', prompts: 20, corrections: 8, correction_rate: 0.4, avg_turns: 2.8},
    ],
    prompt_finding: 'Grounded prompts (with screenshots/files/logs) rework at 6.3% vs 40.0% for short vague prompts.',
    skills: [
      {name: 'openspec-apply-change', invocations: 19, sessions: 9, share: 0.55},
      {name: 'code-review-expert', invocations: 11, sessions: 6, share: 0.32},
    ],
    dormant_skills: [{name: 'legacy-migrator'}, {name: 'unused-helper'}],
    installed_skills_count: 6,
    tools: [
      {tool: 'exec_command', calls: 320, errors: 48, failure_rate: 0.15, loops: 3, top_error: 'exit status 1: build failed'},
      {tool: 'edit_file', calls: 140, errors: 7, failure_rate: 0.05, loops: 0},
    ],
    friction_sessions: [
      {
        session_id: 'sess-friction-1',
        agent: 'codex',
        project: 'gtmux',
        last_at: 1_789_998_000,
        prompts: 18,
        turns: 44,
        corrections: 6,
        correction_rate: 0.333,
        tool_errors: 14,
        tool_loops: 2,
        friction_score: 68,
        friction_reasons: ['high_rework', 'tool_loop'],
      },
    ],
    ...overrides,
  };
}

function makeEmptyReport(): InsightsReport {
  return makeFixtureReport({
    available_agents: [],
    available_projects: [],
    summary: {
      sessions: 0,
      prompts: 0,
      turns: 0,
      avg_turns: 0,
      input_tokens: 0,
      cached_tokens: 0,
      output_tokens: 0,
      total_tokens: 0,
      cache_hit_rate: 0,
      correction_count: 0,
      correction_rate: 0,
      high_friction_count: 0,
      high_friction_rate: 0,
    },
    heatmap: {
      grid: Array.from({length: 7}, () => Array.from({length: 24}, () => 0)),
      max_cell: 0,
      peak_hour_start: 0,
      peak_hour_end: 0,
      late_night_pct: 0,
      weekend_pct: 0,
    },
    agents: [],
    projects: [],
    prompt_buckets: [],
    prompt_finding: undefined,
    skills: [],
    dormant_skills: [],
    installed_skills_count: 0,
    tools: [],
    friction_sessions: [],
  });
}

describe('INS-004 InsightsSheet adaptive Mobile & iPad views', () => {
  test('Phone compact hides dense 24x7 heatmap while showing KPIs, prompt finding, skills/dormant, tools, and high-friction sessions', () => {
    const report = makeFixtureReport();
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <InsightsSheet
          visible
          layout="compact"
          report={report}
          pal={paletteFor('dark')}
          zh={false}
          onClose={() => {}}
        />,
      );
    });

    const out = texts(tree).join(' ');
    expect(tree.root.findAllByProps({testID: 'insights-compact-layout'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'insights-heatmap'})).toHaveLength(0);
    expect(tree.root.findAllByProps({testID: 'insights-kpis'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'insights-prompt-finding'}).length).toBeGreaterThan(0);
    expect(out).toContain('164');
    expect(out).toContain('4.5M');
    expect(out).toContain('14.0%');
    expect(out).toContain('Grounded prompts (with screenshots/files/logs) rework at 6.3%');
    expect(out).toContain('openspec-apply-change');
    expect(out).toContain('2 dormant installed skills');
    expect(out).toContain('exec_command');
    expect(out).toContain('15.0%');
    expect(out).toContain('gtmux');
    expect(out).toContain('High rework');
    expect(out).toContain('Tool loop');

    // Dormant list starts folded on Phone compact and toggles cleanly via SVG chevron.
    expect(out).not.toContain('legacy-migrator');
    act(() => {
      tree.root.findByProps({testID: 'insights-dormant-toggle'}).props.onPress();
    });
    expect(texts(tree).join(' ')).toContain('legacy-migrator');

    act(() => tree.unmount());
  });

  test('iPad wide renders 24x7 heatmap and 2-column layout in Chinese localization', () => {
    const report = makeFixtureReport();
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <InsightsSheet
          visible
          layout="regular"
          report={report}
          pal={paletteFor('light')}
          zh={true}
          onClose={() => {}}
        />,
      );
    });

    const out = texts(tree).join(' ');
    expect(tree.root.findAllByProps({testID: 'insights-wide-layout'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'insights-heatmap'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'insights-heat-cell-2-15'}).length).toBeGreaterThan(0);
    expect(out).toContain('会话洞察');
    expect(out).toContain('活跃时段热力图 (24×7)');
    expect(out).toContain('高峰 14:00–17:00');
    expect(out).toContain('有上下文依据');
    expect(out).toContain('2 个沉睡已装 Skill');
    expect(out).toContain('legacy-migrator');
    expect(out).toContain('工具可靠性与摩擦');
    expect(out).toContain('高摩擦会话');
    expect(out).toContain('高返工');

    act(() => tree.unmount());
  });

  test('renders clean empty state, unsupported state, and handles timeframe switch and refresh', async () => {
    const empty = makeEmptyReport();
    const sevenDay = makeFixtureReport({days: 7});
    const onLoad = jest.fn(async (q: {days?: number; refresh?: boolean}) => {
      if (q.days === 7) return sevenDay;
      if (q.days === 0) throw new ApiError(404, 'insights');
      return empty;
    });

    let tree!: renderer.ReactTestRenderer;
    await act(async () => {
      tree = renderer.create(
        <InsightsSheet
          visible
          wide={false}
          initialReport={empty}
          onLoad={onLoad}
          pal={paletteFor('dark')}
          zh={false}
          onClose={() => {}}
        />,
      );
    });

    expect(tree.root.findAllByProps({testID: 'insights-empty'}).length).toBeGreaterThan(0);
    expect(texts(tree).join(' ')).toContain('No session activity yet');

    // Switching timeframe to 7d calls loader with {days: 7} and renders data.
    await act(async () => {
      tree.root.findByProps({testID: 'insights-window-7'}).props.onPress();
    });
    expect(onLoad).toHaveBeenCalledWith({days: 7}, expect.anything());
    expect(tree.root.findAllByProps({testID: 'insights-kpis'}).length).toBeGreaterThan(0);
    expect(tree.root.findByProps({testID: 'insights-window-7'}).props.accessibilityState).toEqual({
      selected: true,
    });

    // Tapping refresh passes refresh: true for the active timeframe.
    await act(async () => {
      tree.root.findByProps({testID: 'insights-refresh'}).props.onPress();
    });
    expect(onLoad).toHaveBeenLastCalledWith({days: 7, refresh: true}, expect.anything());

    // 404/503 on older servers degrades to the unsupported notice when no report exists.
    let oldTree!: renderer.ReactTestRenderer;
    await act(async () => {
      oldTree = renderer.create(
        <InsightsSheet
          visible
          wide={false}
          unsupported={true}
          pal={paletteFor('light')}
          zh={false}
          onClose={() => {}}
        />,
      );
    });
    expect(oldTree.root.findAllByProps({testID: 'insights-unsupported'}).length).toBeGreaterThan(0);
    expect(texts(oldTree).join(' ')).toContain('Session Insights unavailable');

    act(() => tree.unmount());
    act(() => oldTree.unmount());
  });

  test('HQResourceCards renders Insights summary card with prompts, rework %, high-friction count and opens insights', () => {
    const onOpen = jest.fn();
    const readings: HQResourceReadings = {
      board: {value: {exists: true, updated_at: 1000, text: '## Focus\nReady.'}},
      knowledge: {},
      usage: {value: {}},
      insights: {value: makeFixtureReport()},
    };
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <HQResourceCards
          data={demoHQWorkspace(false)}
          readings={readings}
          pal={paletteFor('dark')}
          zh={false}
          wide={false}
          width={390}
          onOpen={onOpen}
        />,
      );
    });

    const card = tree.root
      .findAllByProps({testID: 'hq-resource-insights'})
      .find(n => typeof n.props.onPress === 'function')!;
    const cardText = card
      .findAllByType(Text)
      .map(n => n.props.children)
      .flat()
      .join(' ');
    expect(cardText).toContain('Insights');
    expect(cardText).toContain('164 prompts');
    expect(cardText).toContain('14% rework');
    expect(cardText).toContain('2 high-friction');

    act(() => card.props.onPress());
    expect(onOpen).toHaveBeenCalledWith('insights');

    // Graceful older server (null reading) shows clean fallback without error state.
    act(() => {
      tree.update(
        <HQResourceCards
          data={demoHQWorkspace(false)}
          readings={{...readings, insights: {value: null}}}
          pal={paletteFor('dark')}
          zh={false}
          wide={false}
          width={390}
          onOpen={onOpen}
        />,
      );
    });
    const fallbackCard = tree.root
      .findAllByType(TouchableOpacity)
      .find(n => n.props.testID === 'hq-resource-insights')!;
    const fallbackText = fallbackCard
      .findAllByType(Text)
      .map(n => n.props.children)
      .flat()
      .join(' ');
    expect(fallbackText).toContain('Unavailable on server');

    act(() => tree.unmount());
  });
});
