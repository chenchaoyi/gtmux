import fs from 'fs';
import path from 'path';
import React from 'react';
import {
  BackHandler,
  Keyboard,
  Modal,
  Platform,
  StyleSheet,
  Text,
  TouchableOpacity,
} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {SafeAreaView} from 'react-native-safe-area-context';
import Svg from 'react-native-svg';
import {
  ApiError,
  type GtmuxClient,
  type InsightsReport,
  type InsightsReviewReport,
  type KnowledgeEntry,
  type KnowledgeIndex,
} from '../api/client';
import type {Agent} from '../api/types';
import type {HQCalibrationSnapshot, HQWorkspace} from '../api/hqWorkspace';
import {TestIds} from '../constants/testIds';
import {paletteFor} from '../ui/theme';
import {makeDemoClient} from '../ui/demoClient';
import {demoHQWorkspace} from '../ui/demoHQWorkspace';
import {actsFor} from '../screens/knowledgeModel';

let mockAgentsOverride: any = null;
let mockAppOverride: any = null;
let mockSafeInsets = {top: 44, bottom: 34, left: 0, right: 0};
let capturedInsightsSheetProps: any = null;
const mockWorkspaceSelect = jest.fn();

jest.mock('react-native-safe-area-context', () => {
  const m = require('react-native-safe-area-context/jest/mock');
  const base = m.default || m;
  return {
    __esModule: true,
    ...base,
    default: base,
    useSafeAreaInsets: () => mockSafeInsets,
  };
});

jest.mock('../state/AgentsContext', () => {
  const actual = jest.requireActual('../state/AgentsContext');
  return {
    ...actual,
    useAgents: () => (mockAgentsOverride ?? actual.useAgents()),
    useAgentsOptional: () => (mockAgentsOverride ?? actual.useAgentsOptional()),
  };
});

jest.mock('../state/AppContext', () => {
  const actual = jest.requireActual('../state/AppContext');
  return {
    ...actual,
    useApp: () => (mockAppOverride ?? actual.useApp()),
  };
});

jest.mock('../state/WorkspaceContext', () => {
  const actual = jest.requireActual('../state/WorkspaceContext');
  return {
    ...actual,
    useWorkspace: () => ({select: mockWorkspaceSelect}),
  };
});

jest.mock('../screens/InsightsSheet', () => {
  const actual = jest.requireActual('../screens/InsightsSheet');
  return {
    ...actual,
    InsightsSheet: (props: any) => {
      capturedInsightsSheetProps = props;
      return actual.InsightsSheet(props);
    },
  };
});

import {HQConsoleView} from '../screens/HQScreen';
import {InsightsSheet} from '../screens/InsightsSheet';
import {KnowledgeSheet} from '../screens/KnowledgeSheet';
import {KnowledgeEntryReader} from '../screens/KnowledgeEntryReader';
import {HQWorkspaceView} from '../screens/HQWorkspaceView';
import {DetailView} from '../screens/DetailScreen';
import {Composer} from '../ui/Composer';
import {SectionList} from '../ui/SectionList';
import {CommandPaletteSheet} from '../ui/CommandPaletteSheet';
import {ChatView} from '../ui/ChatView';
import {HQHumanInputCard} from '../screens/HQHumanInputCard';

type JsonNode = {children?: (JsonNode | string)[]} | string | null;

function collectStrings(tree: renderer.ReactTestRenderer): string[] {
  const out: string[] = [];
  const walk = (n: JsonNode) => {
    if (n == null) return;
    if (typeof n === 'string') {
      out.push(n);
      return;
    }
    (n.children ?? []).forEach(walk);
  };
  walk(tree.toJSON() as JsonNode);
  return out;
}

function makeReport(overrides: Partial<InsightsReport> = {}): InsightsReport {
  return {
    generated_at: 1_790_000_000,
    days: 30,
    available_agents: ['claude', 'codex'],
    available_projects: ['gtmux'],
    index: {last_sync_at: 1_790_000_000, tracked_files: 12, index_bytes: 8192},
    summary: {
      sessions: 8,
      prompts: 48,
      turns: 96,
      avg_turns: 12,
      input_tokens: 100_000,
      cached_tokens: 200_000,
      output_tokens: 40_000,
      total_tokens: 340_000,
      cache_hit_rate: 0.67,
      correction_count: 6,
      correction_rate: 0.125,
      high_friction_count: 1,
      high_friction_rate: 0.125,
    },
    heatmap: {
      grid: Array.from({length: 7}, () => Array.from({length: 24}, () => 0)),
      max_cell: 1,
      peak_hour_start: 10,
      peak_hour_end: 12,
      late_night_pct: 0.05,
      weekend_pct: 0.1,
    },
    agents: [
      {agent: 'codex', sessions: 5, prompts: 30, share: 0.625, correction_rate: 0.1, total_tokens: 200_000},
      {agent: 'claude', sessions: 3, prompts: 18, share: 0.375, correction_rate: 0.16, total_tokens: 140_000},
    ],
    projects: [{project: 'gtmux', sessions: 8, prompts: 48, share: 1, correction_rate: 0.125}],
    prompt_buckets: [{id: 'grounded', prompts: 24, corrections: 2, correction_rate: 0.083, avg_turns: 1.5}],
    skills: [{name: 'code-review', invocations: 4, sessions: 3, share: 0.4}],
    dormant_skills: [],
    installed_skills_count: 1,
    tools: [{tool: 'exec_command', calls: 40, errors: 2, failure_rate: 0.05, loops: 0}],
    friction_sessions: [],
    ...overrides,
  };
}

function makeReview(overrides: Partial<InsightsReviewReport> = {}): InsightsReviewReport {
  return {
    version: 1,
    id: 'rev-30d',
    generated_at: 1_790_000_100,
    days: 30,
    engine: 'deterministic',
    sampled_sessions: 8,
    redacted_hits: 0,
    headline: 'Review for 30d window',
    strengths: [],
    improvements: [],
    recommendations: [
      {
        id: 'rec-1',
        kind: 'kb_rule',
        topic: 'workflows',
        title: 'Run checks before commit',
        lesson: 'Run npm run check before committing.',
        evidence: '3 loops avoided',
      },
    ],
    ...overrides,
  };
}

function makeHQAgent(overrides: Partial<Agent> = {}): Agent {
  return {
    pane_id: '%1',
    session: 'gtmux-hq',
    window: 0,
    window_name: 'hq',
    agent: 'Claude Code',
    role: 'supervisor',
    status: 'idle',
    task: 'watching fleet',
    cwd: '/tmp/hq',
    since: 1_790_000_000,
    ...overrides,
  } as Agent;
}

function makeStubClient(base: string, overrides: Partial<GtmuxClient> = {}): GtmuxClient {
  return {
    base,
    agents: jest.fn(async () => []),
    pane: jest.fn(async () => ({text: '', updated: 0})),
    transcript: jest.fn(async () => ({turns: [], dropped: 0})),
    tasks: jest.fn(async () => []),
    usage: jest.fn(async () => null),
    theme: jest.fn(async () => null),
    diff: jest.fn(async () => ''),
    digest: jest.fn(async () => []),
    hqBoard: jest.fn(async () => ({exists: false, text: '', updated_at: 0})),
    hqKnowledge: jest.fn(async () => ({
      entries: [],
      topics: [],
      promotions: {pending: 0},
      candidates: {pending: 0},
    })),
    hqKnowledgeEntry: jest.fn(async () => null),
    hqKnowledgeAct: jest.fn(async () => ({ok: true as const})),
    hqEvents: jest.fn(async () => []),
    interaction: jest.fn(async () => ({text: '', options: [], awaiting_reply: false, truncated: false})),
    options: jest.fn(async () => []),
    inputCapabilities: jest.fn(async () => null),
    paneCommands: jest.fn(async () => null),
    sendResult: jest.fn(async () => ({ok: true as const, pane: {text: '', updated: 0}})),
    sendStatus: jest.fn(async () => ({status: 'unknown' as const})),
    runCommandResult: jest.fn(async () => ({ok: true as const, pane: {text: '', updated: 0}})),
    insights: jest.fn(async () => makeReport()),
    generateInsightsReview: jest.fn(async () => makeReview()),
    saveInsightsRecommendationToKB: jest.fn(async () => ({ok: true, key: 'k1', topic: 'workflows'})),
    ...overrides,
  } as unknown as GtmuxClient;
}

function makeCalibrationSnapshot(): HQCalibrationSnapshot {
  return {
    window_days: 30,
    tally: {given: 5, taken: 4, declined: 1, moot: 0, open: 0, omissions: 0},
    categories: [
      {
        about: 'neglect',
        given: 5,
        taken: 4,
        declined: 1,
        moot: 0,
        open: 0,
        effectiveMode: 'normal',
        userOverride: '',
      },
    ],
    recent_feedback: [],
  };
}

function makeWorkspace(): HQWorkspace {
  return demoHQWorkspace(false);
}

const originalOS = Platform.OS;

beforeEach(() => {
  mockAgentsOverride = null;
  mockAppOverride = {
    pal: paletteFor('dark'),
    lang: 'en',
    fontPref: 'system',
    returnSends: false,
  };
  mockSafeInsets = {top: 44, bottom: 34, left: 0, right: 0};
  capturedInsightsSheetProps = null;
  mockWorkspaceSelect.mockReset();
  (Platform as {OS: string}).OS = originalOS;
});

afterEach(() => {
  (Platform as {OS: string}).OS = originalOS;
  jest.useRealTimers();
  jest.restoreAllMocks();
});

test('RMH-001 Demo Mode HQConsoleView passes client and onDiscussWithHQ to InsightsSheet and static report-only InsightsSheet disables filters without blanking', async () => {
  const demoClient = makeDemoClient('en');
  const hq = makeHQAgent();
  mockAgentsOverride = {
    client: demoClient,
    agents: [hq],
    conn: 'connected',
    demo: true,
    isGuest: false,
  };

  let hqTree!: renderer.ReactTestRenderer;
  await act(async () => {
    hqTree = renderer.create(
      <HQConsoleView
        agent={hq}
        openResource={{page: 'insights', at: 1}}
        initialInsights={await demoClient.insights({days: 30})}
      />,
    );
  });

  expect(capturedInsightsSheetProps?.client).toBe(demoClient);
  expect(typeof capturedInsightsSheetProps?.onDiscussWithHQ).toBe('function');

  // Switch timeframe to 7d and generate + save a Coaching Review using demoClient.
  await act(async () => {
    hqTree.root.findByProps({testID: 'insights-window-7'}).props.onPress();
  });
  expect(hqTree.root.findAllByProps({testID: 'insights-kpis'}).length).toBeGreaterThan(0);

  await act(async () => {
    hqTree.root.findByProps({testID: 'insights-generate-review'}).props.onPress();
  });
  expect(hqTree.root.findAllByProps({testID: 'insights-review-content'}).length).toBeGreaterThan(0);

  const saveBtns = hqTree.root.findAll(
    n => typeof n.props?.testID === 'string' && n.props.testID.startsWith('insights-rec-save-') && typeof n.props.onPress === 'function',
  );
  expect(saveBtns.length).toBeGreaterThan(0);
  await act(async () => {
    saveBtns[0].props.onPress();
  });
  expect(collectStrings(hqTree).join(' ')).toContain('Saved ✓');

  act(() => hqTree.unmount());
  demoClient.dispose();

  // Static report-only caller (initialReport only, no loader/controlled report) disables filter controls.
  let staticTree!: renderer.ReactTestRenderer;
  await act(async () => {
    staticTree = renderer.create(
      <InsightsSheet
        visible
        initialReport={makeReport()}
        pal={paletteFor('dark')}
        zh={false}
        onClose={() => {}}
      />,
    );
  });

  const btn7d = staticTree.root.findByProps({testID: 'insights-window-7'});
  const btnCodex = staticTree.root.findByProps({testID: 'insights-agent-codex'});
  expect(btn7d.props.disabled).toBe(true);
  expect(btnCodex.props.disabled).toBe(true);

  await act(async () => {
    btn7d.props.onPress();
    btnCodex.props.onPress();
  });

  // Sheet must keep rendering KPIs instead of blanking to "No session activity yet".
  expect(staticTree.root.findAllByProps({testID: 'insights-kpis'}).length).toBeGreaterThan(0);
  expect(staticTree.root.findAllByProps({testID: 'insights-empty'})).toHaveLength(0);
  act(() => staticTree.unmount());
});

test('RMH-002 Android PushNotificationsPolicy and PushNotificationsModule persist and forward kind and support hq-highlight', () => {
  const policyPath = path.resolve(
    __dirname,
    '../../android/app/src/main/java/com/gtmux/app/PushNotificationsPolicy.kt',
  );
  const modulePath = path.resolve(
    __dirname,
    '../../android/app/src/main/java/com/gtmux/app/PushNotificationsModule.kt',
  );
  const policySrc = fs.readFileSync(policyPath, 'utf8');
  const moduleSrc = fs.readFileSync(modulePath, 'utf8');

  expect(policySrc).toContain('"hq-highlight"');
  expect(policySrc).toContain('CHANNEL_HQ');
  expect(policySrc).toContain('pane.startsWith("hq:")');
  expect(policySrc).toContain('"hq:overview"');

  // Module must persist kind in tapPayload, forward kind in consume(), and pass kind to targetKey.
  expect(moduleSrc).toContain('.put("kind", kind)');
  expect(moduleSrc).toContain('val kind = json.optString("kind", "")');
  expect(moduleSrc).toContain('if (kind.isNotBlank()) putString("kind", kind)');
  expect(moduleSrc).toContain('PushNotificationsPolicy.targetKey(pane, sessionId, kind)');
  expect(moduleSrc).toContain('PushNotificationsPolicy.CHANNEL_HQ');
});

test('RMH-003 InsightsSheet clears stale review across filters, clears loadedReport on 404, aborts on close/client switch, guards save across clients, and HQConsoleView resets insights on client change', async () => {
  let resolveSaveA!: (v: {ok: boolean}) => void;
  let capturedReviewSignal: AbortSignal | undefined;
  let reviewAbortCount = 0;

  const clientA = makeStubClient('https://a.example', {
    insights: jest.fn(async q => makeReport({days: q?.days ?? 30})),
    generateInsightsReview: jest.fn(async (opts, signal) => {
      capturedReviewSignal = signal;
      signal?.addEventListener('abort', () => {
        reviewAbortCount += 1;
      });
      const d = opts?.days ?? 30;
      return makeReview({id: `rev-${d}`, days: d, headline: `Review ${d}d`});
    }),
    saveInsightsRecommendationToKB: jest.fn(
      () => new Promise(resolve => {
        resolveSaveA = resolve;
      }),
    ),
  });

  const clientB = makeStubClient('https://b.example', {
    insights: jest.fn(async () => {
      throw new ApiError(404, 'insights');
    }),
    generateInsightsReview: jest.fn(async () => makeReview({id: 'rev-b', headline: 'Review B'})),
    saveInsightsRecommendationToKB: jest.fn(async () => ({ok: true})),
  });

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <InsightsSheet
        visible
        client={clientA}
        pal={paletteFor('dark')}
        zh={false}
        onClose={() => {}}
      />,
    );
  });

  // Generate 30d review, then switch to 7d: stale 30d review must clear immediately.
  await act(async () => {
    tree.root.findByProps({testID: 'insights-generate-review'}).props.onPress();
  });
  expect(collectStrings(tree).join(' ')).toContain('Review 30d');

  await act(async () => {
    tree.root.findByProps({testID: 'insights-window-7'}).props.onPress();
  });
  expect(tree.root.findAllByProps({testID: 'insights-review-content'})).toHaveLength(0);
  expect(tree.root.findAllByProps({testID: 'insights-review-empty'}).length).toBeGreaterThan(0);

  // Generate 7d review, start Save to KB on clientA, then switch to clientB (which returns 404).
  await act(async () => {
    tree.root.findByProps({testID: 'insights-generate-review'}).props.onPress();
  });
  expect(collectStrings(tree).join(' ')).toContain('Review 7d');

  await act(async () => {
    tree.root.findByProps({testID: 'insights-rec-save-rec-1'}).props.onPress();
  });

  await act(async () => {
    tree.update(
      <InsightsSheet
        visible
        client={clientB}
        pal={paletteFor('dark')}
        zh={false}
        onClose={() => {}}
      />,
    );
  });

  // Late response from clientA's save must be ignored and 404 on clientB must clear loadedReport to show unsupported.
  await act(async () => {
    resolveSaveA({ok: false});
    await Promise.resolve();
  });
  expect(tree.root.findAllByProps({testID: 'insights-unsupported'}).length).toBeGreaterThan(0);
  expect(tree.root.findAllByProps({testID: 'insights-review-kb-error'})).toHaveLength(0);

  // Closing the sheet aborts any in-flight review request.
  const slowClient = makeStubClient('https://slow.example', {
    insights: jest.fn(async () => makeReport()),
    generateInsightsReview: jest.fn(
      (_opts, signal) =>
        new Promise((_resolve, reject) => {
          capturedReviewSignal = signal;
          signal?.addEventListener('abort', () => {
            reviewAbortCount += 1;
            reject(new Error('aborted'));
          });
        }),
    ),
  });

  await act(async () => {
    tree.update(
      <InsightsSheet
        visible
        client={slowClient}
        pal={paletteFor('dark')}
        zh={false}
        onClose={() => {}}
      />,
    );
  });

  const beforeAborts = reviewAbortCount;
  await act(async () => {
    tree.root.findByProps({testID: 'insights-generate-review'}).props.onPress();
  });
  await act(async () => {
    tree.update(
      <InsightsSheet
        visible={false}
        client={slowClient}
        pal={paletteFor('dark')}
        zh={false}
        onClose={() => {}}
      />,
    );
  });
  expect(capturedReviewSignal?.aborted).toBe(true);
  expect(reviewAbortCount).toBeGreaterThan(beforeAborts);
  act(() => tree.unmount());

  // HQConsoleView resets insightsReport/insightsUnsupported when client switches.
  const hq = makeHQAgent();
  const hqClientA = makeStubClient('https://hq-a.example', {
    insights: jest.fn(async () => makeReport({days: 30})),
  });
  const hqClientB = makeStubClient('https://hq-b.example', {
    insights: jest.fn(async () => {
      throw new ApiError(404, 'insights');
    }),
  });
  mockAgentsOverride = {client: hqClientA, agents: [hq], conn: 'connected', demo: false, isGuest: false};
  let hqTree!: renderer.ReactTestRenderer;
  await act(async () => {
    hqTree = renderer.create(<HQConsoleView agent={hq} />);
  });
  expect(capturedInsightsSheetProps?.initialReport).not.toBeNull();
  expect(capturedInsightsSheetProps?.unsupported).toBe(false);

  mockAgentsOverride = {client: hqClientB, agents: [hq], conn: 'connected', demo: false, isGuest: false};
  await act(async () => {
    hqTree.update(<HQConsoleView agent={hq} />);
  });
  expect(capturedInsightsSheetProps?.initialReport).toBeNull();
  expect(capturedInsightsSheetProps?.unsupported).toBe(true);
  act(() => hqTree.unmount());
});

test('RMH-004 KnowledgeSheet gates ActBar manual kbHeight to iOS and applies bottomInset to HQCalibrationSection on compact iOS only', async () => {
  const entry: KnowledgeEntry = {
    id: 'pitfalls/p1',
    topic: 'pitfalls',
    title: 'Avoid double padding',
    body: 'Body text',
    at: 1_790_000_000,
    audience: 'hq',
    promoted_at: 1_790_000_000,
  };
  const index: KnowledgeIndex = {
    entries: [entry],
    topics: [{name: 'pitfalls', count: 1}],
    promotions: {pending: 1},
    candidates: {pending: 0},
  };

  let showCb: ((e: {endCoordinates: {height: number}}) => void) | undefined;
  let hideCb: (() => void) | undefined;
  jest.spyOn(Keyboard, 'addListener').mockImplementation((event: any, cb: any) => {
    if (event === 'keyboardWillShow' || event === 'keyboardDidShow') showCb = cb;
    if (event === 'keyboardWillHide' || event === 'keyboardDidHide') hideCb = cb;
    return {remove: jest.fn()} as any;
  });

  // Compact iOS: Calibration ScrollView gets 40 + 300 = 340 paddingBottom and ActBar gets bottom=300.
  (Platform as {OS: string}).OS = 'ios';
  let iosTree!: renderer.ReactTestRenderer;
  await act(async () => {
    iosTree = renderer.create(
      <KnowledgeSheet
        visible
        layout="compact"
        initialTab="calibration"
        index={index}
        nowSecs={1_790_000_500}
        pal={paletteFor('dark')}
        zh={false}
        onClose={() => {}}
        loadEntry={async () => entry}
        loadCalibration={async () => makeCalibrationSnapshot()}
        onOverrideCalibration={async () => makeCalibrationSnapshot()}
        onReportOmission={async () => ({id: 'om-1', snapshot: makeCalibrationSnapshot()})}
        act={async () => ({ok: true})}
      />,
    );
  });

  act(() => {
    showCb?.({endCoordinates: {height: 300}});
  });
  const iosCalScroll = iosTree.root.findByProps({testID: 'hq-calibration-section'});
  expect(StyleSheet.flatten(iosCalScroll.props.contentContainerStyle).paddingBottom).toBe(340);

  // Switch to knowledge tab, open entry, trigger carry/withdraw ActBar, verify bottom offset = 300.
  await act(async () => {
    iosTree.root.findByProps({testID: 'knowledge-tab-knowledge'}).props.onPress();
  });
  await act(async () => {
    iosTree.root.findByProps({testID: 'knowledge-promotion-pitfalls/p1'}).props.onPress();
  });
  await act(async () => {
    iosTree.root.findByProps({testID: 'knowledge-act-carry'}).props.onPress();
  });
  const iosActBar = iosTree.root.findByProps({testID: 'knowledge-act-bar'});
  expect(StyleSheet.flatten(iosActBar.props.style).paddingBottom).toBe(310);
  act(() => {
    hideCb?.();
    iosTree.unmount();
  });

  // Compact Android: ActBar avoids double padding (bottom=0 -> paddingBottom=12) and Calibration keeps 40.
  (Platform as {OS: string}).OS = 'android';
  showCb = undefined;
  let androidTree!: renderer.ReactTestRenderer;
  await act(async () => {
    androidTree = renderer.create(
      <KnowledgeSheet
        visible
        layout="compact"
        initialTab="calibration"
        index={index}
        nowSecs={1_790_000_500}
        pal={paletteFor('dark')}
        zh={false}
        onClose={() => {}}
        loadEntry={async () => entry}
        loadCalibration={async () => makeCalibrationSnapshot()}
        onOverrideCalibration={async () => makeCalibrationSnapshot()}
        onReportOmission={async () => ({id: 'om-1', snapshot: makeCalibrationSnapshot()})}
        act={async () => ({ok: true})}
      />,
    );
  });

  act(() => {
    showCb?.({endCoordinates: {height: 300}});
  });
  const androidCalScroll = androidTree.root.findByProps({testID: 'hq-calibration-section'});
  expect(StyleSheet.flatten(androidCalScroll.props.contentContainerStyle).paddingBottom).toBe(40);

  await act(async () => {
    androidTree.root.findByProps({testID: 'knowledge-tab-knowledge'}).props.onPress();
  });
  await act(async () => {
    androidTree.root.findByProps({testID: 'knowledge-promotion-pitfalls/p1'}).props.onPress();
  });
  await act(async () => {
    androidTree.root.findByProps({testID: 'knowledge-act-carry'}).props.onPress();
  });
  const androidActBar = androidTree.root.findByProps({testID: 'knowledge-act-bar'});
  expect(StyleSheet.flatten(androidActBar.props.style).paddingBottom).toBe(20);
  act(() => androidTree.unmount());
});

test('RMH-005 Bottom safe-area insets are owned once across Composer, HQConsoleView, DetailView native-read-only, and KnowledgeEntryReader', async () => {
  mockSafeInsets = {top: 44, bottom: 34, left: 0, right: 0};
  const kbListeners = new Map<string, Array<(e?: any) => void>>();
  jest.spyOn(Keyboard, 'addListener').mockImplementation((event: any, cb: any) => {
    const list = kbListeners.get(event) ?? [];
    list.push(cb);
    kbListeners.set(event, list);
    return {remove: jest.fn()} as any;
  });
  jest.spyOn(Keyboard, 'isVisible').mockReturnValue(false);

  // 1. Composer drives paddingBottom from keyboard visibility, not composing.
  (Platform as {OS: string}).OS = 'ios';
  let compTree!: renderer.ReactTestRenderer;
  await act(async () => {
    compTree = renderer.create(
      <Composer pal={paletteFor('dark')} lang="en" demo onSend={() => {}} />,
    );
  });
  expect(StyleSheet.flatten(compTree.root.findByProps({testID: 'composer-wrap'}).props.style).paddingBottom).toBe(34);

  // Open composing while soft keyboard is still down (e.g. hardware keyboard): keep bottom inset 34.
  await act(async () => {
    compTree.root.findByProps({testID: TestIds.composer.keyboard}).props.onPress();
  });
  expect(StyleSheet.flatten(compTree.root.findByProps({testID: 'composer-wrap'}).props.style).paddingBottom).toBe(34);

  // Soft keyboard appears -> collapses to 8; hides -> returns to 34.
  act(() => {
    (kbListeners.get('keyboardWillShow') ?? []).forEach(fn => fn({endCoordinates: {height: 290}}));
  });
  expect(StyleSheet.flatten(compTree.root.findByProps({testID: 'composer-wrap'}).props.style).paddingBottom).toBe(8);
  act(() => {
    (kbListeners.get('keyboardWillHide') ?? []).forEach(fn => fn());
  });
  expect(StyleSheet.flatten(compTree.root.findByProps({testID: 'composer-wrap'}).props.style).paddingBottom).toBe(34);
  act(() => compTree.unmount());

  // 2. HQConsoleView omits 'bottom' from SafeAreaView edges in both compact and regular layouts.
  const hq = makeHQAgent();
  const hqClient = makeStubClient('https://safe.example');
  mockAgentsOverride = {client: hqClient, agents: [hq], conn: 'connected', demo: false, isGuest: false};
  for (const layout of ['compact', 'regular'] as const) {
    let hqTree!: renderer.ReactTestRenderer;
    await act(async () => {
      hqTree = renderer.create(<HQConsoleView agent={hq} layout={layout} />);
    });
    const safeArea = hqTree.root.findAllByType(SafeAreaView)[0];
    expect(safeArea.props.edges).not.toContain('bottom');
    act(() => hqTree.unmount());
  }

  // 3. DetailView native-read-only bar applies Math.max(10, insets.bottom).
  const nativeAgent = {
    pane_id: '',
    session: 'native-1',
    session_id: 'sess-native-1',
    home_id: 'home-1',
    source: 'native',
    agent: 'Claude Code',
    status: 'idle',
    cwd: '/tmp',
    since: 1_790_000_000,
  } as unknown as Agent;
  mockAgentsOverride = {client: hqClient, agents: [nativeAgent], conn: 'connected', demo: false, isGuest: false};
  let detailTree!: renderer.ReactTestRenderer;
  await act(async () => {
    detailTree = renderer.create(<DetailView agent={nativeAgent} />);
  });
  const nativeBar = detailTree.root.findByProps({testID: 'native-read-only'});
  expect(StyleSheet.flatten(nativeBar.props.style).paddingBottom).toBe(34);
  act(() => detailTree.unmount());

  // 4. KnowledgeEntryReader footer does not duplicate insets.bottom (34).
  const entry: KnowledgeEntry = {
    id: 'workflows/w1',
    topic: 'workflows',
    title: 'Workflow rule',
    body: 'Body',
    at: 1_790_000_000,
    audience: 'hq',
    promoted_at: 1_790_000_000,
  };
  let readerTree!: renderer.ReactTestRenderer;
  await act(async () => {
    readerTree = renderer.create(
      <KnowledgeEntryReader
        entry={entry}
        loading={false}
        pal={paletteFor('dark')}
        zh={false}
        ageOf={() => '1m ago'}
        onRetry={() => {}}
        onAct={() => {}}
      />,
    );
  });
  const footer = readerTree.root.findByProps({testID: 'knowledge-entry-footer'});
  const flatFooter = StyleSheet.flatten(footer.props.style);
  expect(flatFooter.paddingBottom ?? flatFooter.paddingVertical).toBe(12);
  act(() => readerTree.unmount());
});

test('RMH-006 knowledgeModel.actsFor gates carry on plaintext and returns land/withdraw/retire for sensitive or encrypted vault entries', () => {
  for (const audience of ['hq', 'machine', 'repo'] as const) {
    const plain: KnowledgeEntry = {
      id: `rules/${audience}-plain`,
      topic: 'workflows',
      title: 'Plain rule',
      at: 1_790_000_000,
      audience,
      promoted_at: 1_790_000_000,
    };
    expect(actsFor(plain).map(a => a.kind)).toEqual(['carry', 'withdraw', 'retire']);

    const sensitive: KnowledgeEntry = {...plain, id: `rules/${audience}-sens`, sensitive: true};
    expect(actsFor(sensitive).map(a => a.kind)).toEqual(['land', 'withdraw', 'retire']);

    const encrypted: KnowledgeEntry = {...plain, id: `rules/${audience}-enc`, encrypted: true};
    expect(actsFor(encrypted).map(a => a.kind)).toEqual(['land', 'withdraw', 'retire']);
  }
});

test('RMH-007 P2 hardening: Android Back navigation, demoClient receipt keys, Composer leaks/fullCompose chips, UI-CRAFT SVG chevrons & padding, and DetailScreen timer cleanup', async () => {
  // 1. KnowledgeSheet Modal onRequestClose unwinds activePending -> captureOpen -> goBack() -> onClose().
  const entry: KnowledgeEntry = {
    id: 'pitfalls/p1',
    topic: 'pitfalls',
    title: 'Sample pitfall',
    body: 'Details',
    at: 1_790_000_000,
    audience: 'hq',
    promoted_at: 1_790_000_000,
  };
  const index: KnowledgeIndex = {
    entries: [entry],
    topics: [{name: 'pitfalls', count: 1}],
    promotions: {pending: 1},
    candidates: {pending: 1},
    candidate_items: [{key: 'c1', topic: 'pitfalls', lesson: 'Remember', at: 1_790_000_000}],
  };
  const onCloseKB = jest.fn();
  let kbTree!: renderer.ReactTestRenderer;
  await act(async () => {
    kbTree = renderer.create(
      <KnowledgeSheet
        visible
        layout="compact"
        index={index}
        nowSecs={1_790_000_500}
        pal={paletteFor('dark')}
        zh={false}
        onClose={onCloseKB}
        loadEntry={async () => entry}
        onCapture={async () => ({ok: true})}
        act={async () => ({ok: true})}
      />,
    );
  });

  // UI-CRAFT: KnowledgeSheet findWrap has symmetric vertical padding and fold controls use SVG icons (no bare Unicode triangles/carets).
  const findBarStyle = StyleSheet.flatten(kbTree.root.findByProps({testID: 'knowledge-find-bar'}).props.style);
  expect(findBarStyle.paddingVertical).toBe(10);
  expect(findBarStyle.paddingTop).toBeUndefined();
  expect(findBarStyle.paddingBottom).toBeUndefined();
  expect(collectStrings(kbTree).join('')).not.toMatch(/[▾▴⌃⌄]/);
  expect(kbTree.root.findByProps({testID: 'knowledge-why'}).findAllByType(Svg).length).toBeGreaterThan(0);
  expect(kbTree.root.findByProps({testID: 'knowledge-topic-pitfalls'}).findAllByType(Svg).length).toBeGreaterThan(0);
  expect(kbTree.root.findByProps({testID: 'knowledge-candidates-toggle'}).findAllByType(Svg).length).toBeGreaterThan(0);

  // Open capture bar, navigate to entry, open pending ActBar, then press Back 4 times.
  await act(async () => {
    kbTree.root.findByProps({testID: 'knowledge-capture-toggle'}).props.onPress();
  });
  await act(async () => {
    kbTree.root.findByProps({testID: 'knowledge-promotion-pitfalls/p1'}).props.onPress();
  });
  await act(async () => {
    kbTree.root.findByProps({testID: 'knowledge-act-carry'}).props.onPress();
  });
  const triggerKBBack = () => kbTree.root.findByType(Modal).props.onRequestClose();
  await act(async () => triggerKBBack()); // closes activePending
  expect(kbTree.root.findAllByProps({testID: 'knowledge-act-bar'})).toHaveLength(0);
  expect(onCloseKB).not.toHaveBeenCalled();

  await act(async () => triggerKBBack()); // closes captureOpen
  expect(kbTree.root.findAllByProps({testID: 'knowledge-capture-bar'})).toHaveLength(0);
  expect(onCloseKB).not.toHaveBeenCalled();

  await act(async () => triggerKBBack()); // goBack() from entry to index
  expect(kbTree.root.findAllByProps({testID: 'knowledge-entry-reading'})).toHaveLength(0);
  expect(onCloseKB).not.toHaveBeenCalled();

  await act(async () => triggerKBBack()); // onClose() at root index
  expect(onCloseKB).toHaveBeenCalledTimes(1);
  act(() => kbTree.unmount());

  // 2. HQWorkspaceView Android BackHandler returns from console to overview.
  (Platform as {OS: string}).OS = 'android';
  let backCb: (() => boolean | null | undefined) | undefined;
  jest.spyOn(BackHandler, 'addEventListener').mockImplementation((_ev, cb: any) => {
    backCb = cb;
    return {remove: jest.fn()};
  });
  const hq = makeHQAgent();
  const wsClient = makeStubClient('https://ws.example', {
    hqWorkspace: jest.fn(async () => makeWorkspace()),
  });
  mockAgentsOverride = {client: wsClient, agents: [hq], conn: 'connected', demo: false, isGuest: false};
  let wsTree!: renderer.ReactTestRenderer;
  await act(async () => {
    wsTree = renderer.create(
      <HQWorkspaceView
        agent={hq}
        renderConsole={() => <Text testID="mock-hq-console">Console</Text>}
      />,
    );
  });
  await act(async () => {
    wsTree.root.findByProps({testID: 'hq-overview-talk'}).props.onPress();
  });
  expect(wsTree.root.findAllByProps({testID: 'mock-hq-console'}).length).toBeGreaterThan(0);
  expect(typeof backCb).toBe('function');
  await act(async () => {
    expect(backCb!()).toBe(true);
  });
  expect(wsTree.root.findAllByProps({testID: 'hq-overview'}).length).toBeGreaterThan(0);
  act(() => wsTree.unmount());

  // 3. demoClient sendResult and sendStatus share the same ${id}\0${sendId} receipt key.
  const demoClient = makeDemoClient('en');
  const sendRes = await demoClient.sendResult('%7', {text: 'hello', enter: true, send_id: 'demo-send-1'});
  expect(sendRes.ok).toBe(true);
  const statusRes = await demoClient.sendStatus('%7', 'demo-send-1');
  expect(statusRes.status).toBe('confirmed');
  demoClient.dispose();

  // 4. Composer edge cases: blur clears pendingSelection, draftKey change clears selectedCommand,
  // removeAttachment clears sendError, fullCompose shows staged chips and symmetric fcBar padding,
  // Quick replies uses SVG chevron instead of Unicode triangle.
  (Platform as {OS: string}).OS = 'ios';
  const catalog = {
    agent: 'claude',
    skill_prefix: '/',
    commands: [
      {
        id: 'cmd.compact',
        kind: 'control' as const,
        action: 'compact',
        slash: '/compact',
        title: 'Compact',
        description: 'A very long description '.repeat(10),
        input_hint: 'Focus hint',
        source: 'builtin' as const,
      },
    ],
    skills: [
      {
        slug: 'code-review',
        name: 'code-review',
        description: 'A very long skill description '.repeat(10),
        source: 'project' as const,
      },
    ],
  };
  let compTree!: renderer.ReactTestRenderer;
  await act(async () => {
    compTree = renderer.create(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        demo
        draftKey="srv|%1|s1"
        keyTarget="srv|%1"
        onSend={jest.fn()}
        onUpload={jest.fn(async () => ({error: 'failed' as const}))}
        onLoadCommands={async () => catalog}
        onRunCommand={jest.fn(async () => ({ok: true as const, pane: null}))}
        prefill={{text: 'Prefilled prompt', at: 100}}
      />,
    );
  });
  const snippetsBtn = compTree.root.findByProps({testID: TestIds.composer.snippets});
  expect(snippetsBtn.findAllByType(Svg).length).toBeGreaterThan(0);
  expect(collectStrings(compTree).join('')).not.toMatch(/[▾▴⌃⌄]/);

  // Blur clears pendingSelection.
  expect(compTree.root.findByProps({testID: TestIds.composer.input}).props.selection).toEqual({
    start: 'Prefilled prompt'.length,
    end: 'Prefilled prompt'.length,
  });
  await act(async () => {
    compTree.root.findByProps({testID: TestIds.composer.input}).props.onBlur();
  });
  expect(compTree.root.findByProps({testID: TestIds.composer.input}).props.selection).toBeUndefined();

  // Stage a command, open fullCompose, verify staged chip bar and symmetric fcBar paddingVertical: 10.
  await act(async () => {
    compTree.root.findByProps({testID: 'composer-commands'}).props.onPress();
  });
  await act(async () => {
    compTree.root.findByProps({testID: 'command-item-compact'}).props.onPress();
  });
  expect(compTree.root.findAllByProps({testID: 'command-chip-compact'}).length).toBeGreaterThan(0);
  await act(async () => {
    compTree.root.findByProps({testID: TestIds.composer.expand}).props.onPress();
  });
  expect(compTree.root.findAllByProps({testID: 'composer-full-staged'}).length).toBeGreaterThan(0);
  expect(compTree.root.findAllByProps({testID: 'composer-full-command-compact'}).length).toBeGreaterThan(0);
  const fullModal = compTree.root.findAllByType(Modal).find(m => m.props.visible);
  const fcBarNode = fullModal!.findAll(
    n => n.props?.style && StyleSheet.flatten(n.props.style)?.justifyContent === 'space-between' && StyleSheet.flatten(n.props.style)?.borderBottomWidth,
  )[0];
  expect(StyleSheet.flatten(fcBarNode.props.style).paddingVertical).toBe(10);
  expect(StyleSheet.flatten(fcBarNode.props.style).paddingTop).toBeUndefined();
  expect(StyleSheet.flatten(fcBarNode.props.style).paddingBottom).toBeUndefined();

  // Changing draftKey clears selectedCommand.
  await act(async () => {
    compTree.update(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        demo
        draftKey="srv|%2|s2"
        keyTarget="srv|%1"
        onSend={jest.fn()}
        onUpload={jest.fn(async () => ({error: 'failed' as const}))}
        onLoadCommands={async () => catalog}
        onRunCommand={jest.fn(async () => ({ok: true as const, pane: null}))}
      />,
    );
  });
  expect(compTree.root.findAllByProps({testID: 'command-chip-compact'})).toHaveLength(0);
  act(() => compTree.unmount());

  // Verify removeAttachment clears sendError via source contract + upload failure recovery.
  const composerSrc = fs.readFileSync(path.resolve(__dirname, '../ui/Composer.tsx'), 'utf8');
  expect(composerSrc).toMatch(/const removeAttachment = [\s\S]*?setSendError\(null\);/);

  // 5. Remaining UI-CRAFT SVG chevrons (SectionList, CommandPaletteSheet, ChatView, HQHumanInputCard).
  let secTree!: renderer.ReactTestRenderer;
  act(() => {
    secTree = renderer.create(
      <SectionList
        agents={[{pane_id: '%1', agent: 'Claude Code', status: 'idle', session: 'a'} as unknown as Agent]}
        pal={paletteFor('dark')}
        lang="en"
        onPressAgent={() => {}}
        onLongPressAgent={() => {}}
        refreshing={false}
        onRefresh={() => {}}
        collapsed={new Set()}
        onToggle={() => {}}
      />,
    );
  });
  const secHeader = secTree.root.findByProps({testID: `${TestIds.radar.section}-idle`});
  expect(secHeader.findAllByType(Svg).length).toBeGreaterThan(0);
  expect(collectStrings(secTree).join('')).not.toMatch(/[▾▴⌃⌄]/);
  act(() => secTree.unmount());

  let cmdTree!: renderer.ReactTestRenderer;
  act(() => {
    cmdTree = renderer.create(
      <CommandPaletteSheet
        visible
        catalog={catalog}
        loading={false}
        pal={paletteFor('dark')}
        lang="en"
        onClose={() => {}}
        onSelectCommand={() => {}}
        onSelectSkill={() => {}}
      />,
    );
  });
  expect(cmdTree.root.findByProps({testID: 'command-expand-compact'}).findAllByType(Svg).length).toBeGreaterThan(0);
  expect(collectStrings(cmdTree).join('')).not.toMatch(/[▾▴⌃⌄]/);
  act(() => cmdTree.unmount());

  let chatTree!: renderer.ReactTestRenderer;
  act(() => {
    chatTree = renderer.create(
      <ChatView
        agent={{pane_id: '%1', agent: 'Claude Code', status: 'idle', session: 'a'} as unknown as Agent}
        lines={[]}
        status="idle"
        loading={false}
        fontSize={14}
        pal={paletteFor('dark')}
        lang="en"
        turns={[{prompt: Array.from({length: 12}, (_, i) => `Line ${i}`).join('\n'), response: 'Done'}]}
      />,
    );
  });
  expect(collectStrings(chatTree).join('')).not.toMatch(/[▾▴⌃⌄]/);
  expect(chatTree.root.findAllByType(Svg).length).toBeGreaterThan(0);
  act(() => chatTree.unmount());

  let inputCardTree!: renderer.ReactTestRenderer;
  act(() => {
    inputCardTree = renderer.create(
      <HQHumanInputCard
        matter={{
          id: 'm-1',
          title: 'Decision',
          state: 'needs-input',
          participants: [],
          user_input: {
            id: 'q-1',
            kind: 'decision',
            prompt: 'Proceed?',
            impact: 'Affects 2 files',
            choices: ['Yes'],
            at: 100,
          },
        } as any}
        pal={paletteFor('dark')}
        zh={false}
        onReply={() => {}}
      />,
    );
  });
  expect(inputCardTree.root.findAllByType(Svg).length).toBeGreaterThan(0);
  expect(collectStrings(inputCardTree).join('')).not.toMatch(/[▾▴⌃⌄]/);
  act(() => inputCardTree.unmount());

  // 6. DetailView cleans up pickMode and bumpPane timers on unmount.
  jest.useFakeTimers();
  const paneMock = jest.fn(async () => ({id: '%9', text: 'prompt>', updated: 1}));
  const detailClient = makeStubClient('https://detail.example', {
    pane: paneMock,
    sendResult: jest.fn(async () => ({ok: true as const, pane: {id: '%9', text: 'sent>', updated: 2}})),
  });
  const workerAgent = {
    pane_id: '%9',
    session: 'work',
    agent: 'Claude Code',
    status: 'idle',
    cwd: '/tmp',
    since: 1_790_000_000,
  } as unknown as Agent;
  mockAgentsOverride = {client: detailClient, agents: [workerAgent], conn: 'connected', demo: false, isGuest: false};

  let detailTree!: renderer.ReactTestRenderer;
  await act(async () => {
    detailTree = renderer.create(<DetailView agent={workerAgent} />);
  });
  const paneCallsBeforeUnmount = paneMock.mock.calls.length;

  // Trigger a send (schedules bumpPane 300ms + 750ms timers) and a mode switch (schedules rAF + 280ms timer), then unmount immediately.
  const termToggle = detailTree.root.findAllByType(TouchableOpacity).find(
    n => n.props?.accessibilityLabel === 'Terminal' || n.props?.testID === TestIds.detail.modeTerminal,
  );
  act(() => {
    termToggle?.props.onPress?.();
    detailTree.root.findByProps({testID: `${TestIds.composer.controlKey}-Enter`}).props.onPress();
    detailTree.unmount();
  });
  act(() => {
    jest.advanceTimersByTime(1000);
  });
  // Unmount must prevent late bumpPane polls from firing after teardown.
  expect(paneMock.mock.calls.length).toBe(paneCallsBeforeUnmount);
});
