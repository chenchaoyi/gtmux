import React from 'react';
import {Text, TouchableOpacity} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {
  ApiError,
  InsightsKBCaptureRequest,
  InsightsReport,
  InsightsReviewReport,
  InsightsReviewRequest,
} from '../api/client';
import {makeDemoClient} from '../ui/demoClient';
import {demoHQWorkspace} from '../ui/demoHQWorkspace';
import {paletteFor} from '../ui/theme';
import {HQResourceCards} from './HQResourceCards';
import {frictionReasonLabel, InsightsSheet} from './InsightsSheet';
import type {HQResourceReadings} from './useHQResourceSummaries';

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
        source_deleted: true,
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
    expect(out).toContain('Showing 1 of 2');
    expect(out).toContain('164');
    expect(out).toContain('4.5M');
    expect(out).toContain('14.0%');
    expect(out).toContain('Grounded prompts (with screenshots/files/logs) rework at 6.3%');
    expect(out).toContain('openspec-apply-change');
    expect(out).toContain('2 dormant installed skills');
    expect(out).toContain('exec_command');
    expect(out).toContain('15.0%');
    expect(out).toContain('gtmux');
    expect(out).toContain('Original log removed');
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
    expect(out).toContain('工具失败与重试');
    expect(out).toContain('值得回看的会话');
    expect(out).toContain('显示 1 / 2');
    expect(out).toContain('原日志已清理');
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

  test('R3H-002 frictionReasonLabel formats long_rework_session and key:val friction tokens in EN and ZH', () => {
    expect(frictionReasonLabel('long_rework_session', false)).toBe('Long rework session');
    expect(frictionReasonLabel('long_rework_session', true)).toBe('长返工会话');
    expect(frictionReasonLabel('tool_loop:2', false)).toBe('Tool loop ×2');
    expect(frictionReasonLabel('tool_loop:2', true)).toBe('工具循环 ×2');
    expect(frictionReasonLabel('high_rework:45%', false)).toBe('High rework 45%');
    expect(frictionReasonLabel('high_rework:45%', true)).toBe('高返工 45%');
    expect(frictionReasonLabel('tool_errors:7', false)).toBe('Tool errors ×7');
    expect(frictionReasonLabel('tool_errors:7', true)).toBe('工具报错 ×7');

    // Verify rendered friction pills inside InsightsSheet use the formatted labels.
    const report = makeFixtureReport({
      friction_sessions: [
        {
          session_id: 'sess-r3h2',
          agent: 'codex',
          project: 'gtmux',
          last_at: 1_789_998_000,
          prompts: 12,
          turns: 42,
          corrections: 5,
          correction_rate: 0.45,
          tool_errors: 7,
          tool_loops: 2,
          friction_score: 85,
          friction_reasons: ['tool_loop:2', 'high_rework:45%', 'tool_errors:7', 'long_rework_session'],
        },
      ],
    });
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <InsightsSheet visible layout="compact" report={report} pal={paletteFor('dark')} zh={false} onClose={() => {}} />,
      );
    });
    const enOut = texts(tree).join(' ');
    expect(enOut).toContain('Tool loop ×2');
    expect(enOut).toContain('High rework 45%');
    expect(enOut).toContain('Tool errors ×7');
    expect(enOut).toContain('Long rework session');
    expect(enOut).not.toContain('tool loop:2');
    expect(enOut).not.toContain('high rework:45%');

    act(() => {
      tree.update(
        <InsightsSheet visible layout="compact" report={report} pal={paletteFor('light')} zh={true} onClose={() => {}} />,
      );
    });
    const zhOut = texts(tree).join(' ');
    expect(zhOut).toContain('工具循环 ×2');
    expect(zhOut).toContain('高返工 45%');
    expect(zhOut).toContain('工具报错 ×7');
    expect(zhOut).toContain('长返工会话');
    act(() => tree.unmount());
  });
});

function makeFixtureReview(overrides: Partial<InsightsReviewReport> = {}): InsightsReviewReport {
  return {
    version: 1,
    id: 'rev-test-1',
    generated_at: 1_790_000_000,
    days: 30,
    engine: 'deterministic',
    sampled_sessions: 5,
    redacted_hits: 4,
    headline: 'File-grounded prompts cut rework to 6.3% while exec_command loops caused most friction.',
    strengths: [
      {
        title: 'Strong prompt cache reuse',
        detail: 'Long-lived context stays warm across turns.',
        evidence: ' 71% cache ',
        metric: '71% cache',
        severity: 'positive',
      },
    ],
    improvements: [
      {
        title: 'Break exec_command retry loops early',
        detail: 'Verify build flags before repeating the same shell command.',
        evidence: 'exec_command: 15.0% fail · 3 loops',
        metric: '15.0% fail',
        severity: 'high',
      },
    ],
    recommendations: [
      {
        id: 'rec-1',
        title: 'Attach file paths and error excerpts upfront',
        topic: 'workflows',
        lesson: 'Include exact file paths and failing command output in the initial prompt.',
        kind: 'kb_rule',
        evidence: 'Grounded 6.3% vs short_vague 40.0% rework',
        saved_to_kb: false,
      },
      {
        id: 'rec-2',
        title: 'Archive dormant skills',
        topic: 'workflows',
        lesson: 'Prune skills with zero invocations over 30 days to reduce context clutter.',
        kind: 'skill_prune',
        evidence: '2 dormant skills',
        saved_to_kb: true,
      },
    ],
    ...overrides,
  };
}

describe('INS2-004 InsightsSheet Opt-in Coaching Review (Mobile & iPad)', () => {
  test('Phone compact shows empty opt-in callout, generates review with loading state, saves to KB, and hands off to HQ', async () => {
    const report = makeFixtureReport();
    const generated = makeFixtureReview();
    let resolveReview!: (rev: InsightsReviewReport) => void;
    const onGenerateReview = jest.fn(
      (_opts: InsightsReviewRequest) =>
        new Promise<InsightsReviewReport>(resolve => {
          resolveReview = resolve;
        }),
    );
    const onSaveRecommendationToKB = jest.fn(async (_payload: InsightsKBCaptureRequest) => ({
      ok: true,
      saved_to_kb: true,
      marked: true,
    }));
    const onDiscussWithHQ = jest.fn();

    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <InsightsSheet
          visible
          layout="compact"
          report={report}
          onGenerateReview={onGenerateReview}
          onSaveRecommendationToKB={onSaveRecommendationToKB}
          onDiscussWithHQ={onDiscussWithHQ}
          pal={paletteFor('dark')}
          zh={false}
          onClose={() => {}}
        />,
      );
    });

    // Empty opt-in coaching state before generation.
    expect(tree.root.findAllByProps({testID: 'insights-coaching-review'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'insights-review-empty'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'insights-review-content'})).toHaveLength(0);
    const emptyOut = texts(tree).join(' ');
    expect(emptyOut).toContain('Session review');
    expect(emptyOut).toContain('Local masking');
    expect(emptyOut).toContain('Generate review');

    // Trigger Generate Review and verify in-flight loading state.
    act(() => {
      tree.root.findByProps({testID: 'insights-generate-review'}).props.onPress();
    });
    expect(onGenerateReview).toHaveBeenCalledWith({days: 30}, expect.anything());
    expect(tree.root.findAllByProps({testID: 'insights-review-loading'}).length).toBeGreaterThan(0);
    expect(texts(tree).join(' ')).toContain('Generating…');

    // Resolve review and verify compact stacked Coaching Review sections.
    await act(async () => {
      resolveReview(generated);
      await Promise.resolve();
    });

    expect(tree.root.findAllByProps({testID: 'insights-review-empty'})).toHaveLength(0);
    expect(tree.root.findAllByProps({testID: 'insights-review-grid-compact'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'insights-review-strengths'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'insights-review-improvements'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'insights-review-recommendations'}).length).toBeGreaterThan(0);

    const populatedOut = texts(tree).join(' ');
    expect(populatedOut).toContain('4 masked locally');
    expect(populatedOut).toContain('5 sessions sampled');
    expect(populatedOut).not.toContain('deterministic');
    expect(populatedOut.match(/71% cache/g)).toHaveLength(1);
    expect(populatedOut).toContain('exec_command: 15.0% fail · 3 loops');
    expect(populatedOut).toContain('Strong prompt cache reuse');
    expect(populatedOut).toContain('Break exec_command retry loops early');
    expect(populatedOut).toContain('Attach file paths and error excerpts upfront');
    expect(populatedOut).toContain('Save to KB');
    expect(populatedOut).toContain('Discuss with HQ');
    expect(populatedOut).not.toContain('Supervisor');

    // One-click Save to KB transitions rec-1 to "Saved ✓".
    await act(async () => {
      tree.root.findByProps({testID: 'insights-rec-save-rec-1'}).props.onPress();
      await Promise.resolve();
    });
    expect(onSaveRecommendationToKB).toHaveBeenCalledWith({
      topic: 'workflows',
      lesson: 'Include exact file paths and failing command output in the initial prompt.',
      review_id: 'rev-test-1',
      recommendation_id: 'rec-1',
    });
    const savedBtn = tree.root.findByProps({testID: 'insights-rec-save-rec-1'});
    expect(savedBtn.props.disabled).toBe(true);
    const savedBtnText = savedBtn
      .findAllByType(Text)
      .map(n => n.props.children)
      .flat()
      .join(' ');
    expect(savedBtnText).toContain('Saved ✓');

    // Discuss with HQ invokes callback with concise grounded prompt.
    act(() => {
      tree.root.findByProps({testID: 'insights-rec-discuss-rec-1'}).props.onPress();
    });
    expect(onDiscussWithHQ).toHaveBeenCalledTimes(1);
    const promptArg = onDiscussWithHQ.mock.calls[0][0] as string;
    expect(promptArg).toContain('Attach file paths and error excerpts upfront');
    expect(promptArg).toContain('workflows');

    act(() => tree.unmount());
  });

  test('iPad wide renders 3-column localized Chinese Coaching Review, Save to KB transition, and Discuss with HQ', async () => {
    const review = makeFixtureReview();
    const report = makeFixtureReport({latest_review: review});
    const onSaveRecommendationToKB = jest.fn(async () => ({
      ok: true,
      saved_to_kb: true,
      marked: true,
    }));
    const onDiscussWithHQ = jest.fn();

    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <InsightsSheet
          visible
          layout="regular"
          report={report}
          onGenerateReview={async () => review}
          onSaveRecommendationToKB={onSaveRecommendationToKB}
          onDiscussWithHQ={onDiscussWithHQ}
          pal={paletteFor('light')}
          zh={true}
          onClose={() => {}}
        />,
      );
    });

    expect(tree.root.findAllByProps({testID: 'insights-wide-layout'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'insights-review-grid-wide'}).length).toBeGreaterThan(0);

    const out = texts(tree).join(' ');
    expect(out).toContain('会话复盘');
    expect(out).toContain('本地已脱敏 4 处');
    expect(out).toContain('抽样 5 个会话');
    expect(out).not.toContain('deterministic');
    expect(out).toContain('有效做法');
    expect(out).toContain('遇到的问题');
    expect(out).toContain('下一步');
    expect(out).toContain('存入 KB');
    expect(out).toContain('已存入 ✓');
    expect(out).toContain('和 HQ 讨论');
    expect(out).not.toContain('中控');

    // Pre-saved rec-2 is already disabled.
    expect(tree.root.findByProps({testID: 'insights-rec-save-rec-2'}).props.disabled).toBe(true);

    // Save rec-1 on iPad and verify button flips to the Chinese saved label.
    await act(async () => {
      tree.root.findByProps({testID: 'insights-rec-save-rec-1'}).props.onPress();
      await Promise.resolve();
    });
    expect(onSaveRecommendationToKB).toHaveBeenCalledWith(
      expect.objectContaining({review_id: 'rev-test-1', recommendation_id: 'rec-1'}),
    );
    const savedBtn = tree.root.findByProps({testID: 'insights-rec-save-rec-1'});
    expect(savedBtn.props.disabled).toBe(true);
    const savedText = savedBtn
      .findAllByType(Text)
      .map(n => n.props.children)
      .flat()
      .join(' ');
    expect(savedText).toContain('已存入 ✓');

    // Discuss with HQ passes localized Chinese prompt.
    act(() => {
      tree.root.findByProps({testID: 'insights-rec-discuss-rec-1'}).props.onPress();
    });
    expect(onDiscussWithHQ).toHaveBeenCalledWith(
      expect.stringContaining('Attach file paths and error excerpts upfront'),
    );

    act(() => tree.unmount());
  });

  test('demoClient supports generateInsightsReview and saveInsightsRecommendationToKB end-to-end', async () => {
    const demo = makeDemoClient('en');
    const initial = await demo.insights({days: 30});
    expect(initial.latest_review).toBeUndefined();

    const review = await demo.generateInsightsReview({days: 30});
    expect(review.strengths.length).toBeGreaterThan(0);
    expect(review.improvements.length).toBeGreaterThan(0);
    expect(review.recommendations.length).toBeGreaterThan(0);
    expect(review.redacted_hits).toBeGreaterThan(0);

    const rec = review.recommendations[0];
    const saved = await demo.saveInsightsRecommendationToKB({
      topic: rec.topic,
      lesson: rec.lesson,
      review_id: review.id,
      recommendation_id: rec.id,
    });
    expect(saved.ok).toBe(true);
    expect(saved.saved_to_kb).toBe(true);
    expect(saved.marked).toBe(true);

    const updated = await demo.insights({days: 30});
    expect(updated.latest_review?.recommendations[0].saved_to_kb).toBe(true);
    demo.dispose();
  });

  test('SUH-006 InsightsSheet fetches once per (days, agent) query without infinite refetch loop and wires Review-level Discuss with HQ', async () => {
    const signals: Array<AbortSignal | undefined> = [];
    const onLoad = jest.fn(async (q: {days?: number; agent?: string}, signal?: AbortSignal) => {
      signals.push(signal);
      return makeFixtureReport({
        days: q.days ?? 30,
        latest_review: makeFixtureReview({days: q.days ?? 30}),
      });
    });
    const onDiscussWithHQ = jest.fn();

    let tree!: renderer.ReactTestRenderer;
    await act(async () => {
      tree = renderer.create(
        <InsightsSheet
          visible
          layout="regular"
          onLoad={onLoad}
          onDiscussWithHQ={onDiscussWithHQ}
          pal={paletteFor('dark')}
          zh={false}
          onClose={() => {}}
        />,
      );
      await Promise.resolve();
    });

    // Opening without initialReport must fetch exactly once (never loop infinitely).
    expect(onLoad).toHaveBeenCalledTimes(1);
    expect(onLoad).toHaveBeenCalledWith({days: 30}, expect.anything());
    expect(signals[0]?.aborted).toBe(false);

    // Switching timeframe fetches once without self-aborting double fetch.
    await act(async () => {
      tree.root.findByProps({testID: 'insights-window-7'}).props.onPress();
      await Promise.resolve();
    });
    expect(onLoad).toHaveBeenCalledTimes(2);
    expect(onLoad).toHaveBeenLastCalledWith({days: 7}, expect.anything());
    expect(signals[1]?.aborted).toBe(false);

    // Switching agent fetches once without self-aborting double fetch.
    await act(async () => {
      tree.root.findByProps({testID: 'insights-agent-codex'}).props.onPress();
      await Promise.resolve();
    });
    expect(onLoad).toHaveBeenCalledTimes(3);
    expect(onLoad).toHaveBeenLastCalledWith({days: 7, agent: 'codex'}, expect.anything());
    expect(signals[2]?.aborted).toBe(false);

    // Review-level Discuss with HQ button sends canonical blockquote review prompt.
    const reviewDiscussBtn = tree.root.findByProps({testID: 'insights-review-discuss'});
    expect(reviewDiscussBtn).toBeTruthy();
    act(() => {
      reviewDiscussBtn.props.onPress();
    });
    expect(onDiscussWithHQ).toHaveBeenCalledTimes(1);
    const enPrompt = onDiscussWithHQ.mock.calls[0][0] as string;
    expect(enPrompt).toContain('> **[Session Insights · Coaching Review]** (rev-test-1 · last 7d)');
    expect(enPrompt).toContain('> File-grounded prompts cut rework to 6.3%');
    expect(enPrompt).toContain('> Key friction: Break exec_command retry loops early');
    expect(enPrompt.endsWith('\n\nMy thoughts / question: ')).toBe(true);

    // Localized Chinese review-level Discuss with HQ prompt.
    act(() => {
      tree.update(
        <InsightsSheet
          visible
          layout="regular"
          onLoad={onLoad}
          onDiscussWithHQ={onDiscussWithHQ}
          pal={paletteFor('light')}
          zh={true}
          onClose={() => {}}
        />,
      );
    });
    act(() => {
      tree.root.findByProps({testID: 'insights-review-discuss'}).props.onPress();
    });
    const zhPrompt = onDiscussWithHQ.mock.calls[1][0] as string;
    expect(zhPrompt).toContain('> **【会话洞察 · 深度复盘】**（rev-test-1 · 近 7 天）');
    expect(zhPrompt).toContain('> 主要摩擦：Break exec_command retry loops early');
    expect(zhPrompt.endsWith('\n\n我的想法 / 问题：')).toBe(true);

    act(() => tree.unmount());
  });
});

test('friction rows expand into evidence and scoped tasks without copying error text to HQ', () => {
  const report = makeFixtureReport();
  const draft = jest.fn();
  const leading = {...report.tools[0], top_error: 'unexpected EOF private sample'};
  report.friction_sessions[0].failing_tools = [leading];
  let tree!: renderer.ReactTestRenderer;
  act(() => {tree = renderer.create(<InsightsSheet visible layout="compact" report={report} pal={paletteFor('dark')} zh={false} onClose={() => {}} onDiscussWithHQ={draft} />);});
  const press = (id: string) => act(() => tree.root.findAllByProps({testID: id})[0].props.onPress());
  press('friction-tool-toggle');
  expect(texts(tree).join(' ')).toContain('48/320 failed');
  press('friction-tool-toggle');
  press('friction-session-toggle');
  expect(texts(tree).join(' ')).toContain('unexpected EOF private sample');
  expect(draft).not.toHaveBeenCalled();
  press('friction-draft');
  expect(draft.mock.calls[0][0]).toContain('sess-friction-1');
  expect(draft.mock.calls[0][0]).toContain('read-only');
  expect(draft.mock.calls[0][0]).not.toContain('private sample');
  act(() => tree.unmount());
});
