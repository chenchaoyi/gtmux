import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {HQConsoleView} from './HQScreen';
import {BoardSheet} from './BoardSheet';
import {InsightsSheet} from './InsightsSheet';
import {KnowledgeSheet} from './KnowledgeSheet';
import {ChatView} from '../ui/ChatView';
import {Composer} from '../ui/Composer';
import {TraceModal} from '../trace/TraceModal';
import {Agent} from '../api/types';

let mockIsGuest = false;
const mockApp = {
  pal: require('../ui/theme').paletteFor('dark'),
  lang: 'en',
  fontPref: 'jetbrains',
  returnSends: true,
};
const agent = {pane_id: '%hq1', agent: 'Codex', status: 'idle', role: 'supervisor'} as Agent;
const mockClient = {
  base: 'https://synthetic.invalid',
  token: 'fixture',
  tasks: jest.fn(async () => []),
  digest: jest.fn(async (): Promise<any[]> => []),
  usage: jest.fn(async () => null),
  hqBoard: jest.fn(async () => ({exists: false})),
  hqKnowledge: jest.fn(async () => ({entries: [], topics: [], promotions: {pending: 0}, candidates: {pending: 0}})),
  hqEvents: jest.fn(async () => []),
  pane: jest.fn(async () => ({text: ''})),
  transcript: jest.fn(async () => ({turns: [], dropped: 0, readOnlyHistory: false})),
  sendResult: jest.fn(async () => ({ok: true})),
  paneCommands: jest.fn(async () => ({pane_id: '%hq1', agent: 'codex', skill_prefix: '$', commands: [], skills: []})),
  runCommandResult: jest.fn(async () => ({ok: true})),
};

jest.mock('../state/AgentsContext', () => ({
  useAgents: () => ({client: mockClient, agents: [agent], conn: 'connected', demo: false, isGuest: mockIsGuest}),
}));
jest.mock('../state/AppContext', () => ({useApp: () => mockApp}));
jest.mock('../state/WorkspaceContext', () => ({useWorkspace: () => ({select: jest.fn()})}));
jest.mock('../ui/ChatView', () => ({ChatView: () => null}));
jest.mock('../ui/Composer', () => ({Composer: () => null}));
jest.mock('../trace/TraceModal', () => ({TraceModal: () => null}));
jest.mock('./HQHeader', () => ({HQHeader: () => null}));
jest.mock('./BoardSheet', () => ({BoardSheet: () => null}));
jest.mock('./KnowledgeSheet', () => ({KnowledgeSheet: () => null}));
jest.mock('./InsightsSheet', () => ({InsightsSheet: () => null}));

test('WMU-002 HQConsoleView wires returnSends, fontPref, guest gate, and Trace Jump to chat', async () => {
  jest.useFakeTimers();
  let tree: renderer.ReactTestRenderer | undefined;
  const originalFetch = globalThis.fetch;
  globalThis.fetch = jest.fn(() => {
    throw new Error('no real HTTP');
  }) as typeof fetch;
  try {
    mockIsGuest = false;
    await act(async () => {
      tree = renderer.create(<HQConsoleView agent={agent} layout="compact" />);
    });
    const composer = tree!.root.findByType(Composer).props;
    const chat = tree!.root.findByType(ChatView).props;
    const trace = tree!.root.findByType(TraceModal).props;

    expect(composer.enabled).toBe(true);
    expect(composer.returnSends).toBe(true);
    expect(chat.fontPref).toBe('jetbrains');
    expect(typeof trace.onJumpToTurn).toBe('function');

    await act(async () => {
      trace.onJumpToTurn({recordId: 'rec-42', turnOrdinal: 3, sourceIndex: 1});
    });
    const chatAfterJump = tree!.root.findByType(ChatView).props;
    expect(chatAfterJump.jumpTarget).toEqual(
      expect.objectContaining({recordId: 'rec-42', turnOrdinal: 3, sourceIndex: 1}),
    );

    // Guest viewers must have Composer disabled even when HQ history is not read-only.
    mockIsGuest = true;
    await act(async () => {
      tree!.update(<HQConsoleView agent={agent} layout="compact" />);
    });
    expect(tree!.root.findByType(Composer).props.enabled).toBe(false);
  } finally {
    mockIsGuest = false;
    act(() => tree?.unmount());
    jest.clearAllTimers();
    jest.useRealTimers();
    globalThis.fetch = originalFetch;
  }
});

test('HPX-003 phone HQConsoleView switches to console zone on board decision reply, board refresh, knowledge, and insights prefills with monotonic timestamps', async () => {
  jest.useFakeTimers();
  let tree: renderer.ReactTestRenderer | undefined;
  const originalFetch = globalThis.fetch;
  globalThis.fetch = jest.fn(() => {
    throw new Error('no real HTTP');
  }) as typeof fetch;
  mockClient.digest.mockResolvedValueOnce([
    {
      pane_id: '%9',
      loc: 'app:0.1',
      agent: 'Codex',
      status: 'waiting',
      ask: 'Approve migration?',
      since: 100,
    },
  ]);
  try {
    mockIsGuest = false;
    await act(async () => {
      tree = renderer.create(<HQConsoleView agent={agent} layout="compact" />);
    });
    // Initial digest with a waiting worker lands on the 'calls' zone (ChatView not rendered).
    expect(tree!.root.findAllByType(ChatView)).toHaveLength(0);

    // 1. Board decision compose switches to 'console' and passes structured blockquote prefill.
    await act(async () => {
      tree!.root.findByType(BoardSheet).props.onTell(
        {n: '1', head: 'Approve migration?', text: 'Approve migration?', group: '', suggests: false},
        'compose',
      );
    });
    expect(tree!.root.findAllByType(ChatView)).toHaveLength(1);
    const p1 = tree!.root.findByType(Composer).props.prefill;
    expect(p1?.text).toBe('> **[Situation Board · Decision #1]** Approve migration?\n\nMy reply: ');

    // Switch back to 'calls' tab, then trigger Board onAskHQ (refresh) -> lands on 'console'.
    await act(async () => {
      tree!.root.findByProps({testID: 'hq-tab-calls'}).props.onPress();
    });
    expect(tree!.root.findAllByType(ChatView)).toHaveLength(0);
    await act(async () => {
      tree!.root.findByType(BoardSheet).props.onAskHQ('> **[Situation Board · Refresh]**\n\nPlease update. ');
    });
    expect(tree!.root.findAllByType(ChatView)).toHaveLength(1);
    const p2 = tree!.root.findByType(Composer).props.prefill;
    expect(p2?.at).toBeGreaterThan(p1.at);

    // Switch back to 'calls' tab, then trigger Knowledge onAskHQ -> lands on 'console'.
    await act(async () => {
      tree!.root.findByProps({testID: 'hq-tab-calls'}).props.onPress();
    });
    expect(tree!.root.findAllByType(ChatView)).toHaveLength(0);
    await act(async () => {
      tree!.root.findByType(KnowledgeSheet).props.onAskHQ('> **[Knowledge · Pending Notes]** 2 pending\n\nPlease review. ');
    });
    expect(tree!.root.findAllByType(ChatView)).toHaveLength(1);
    const p3 = tree!.root.findByType(Composer).props.prefill;
    expect(p3?.at).toBeGreaterThan(p2.at);

    // Repeating the exact same Insights prompt twice still advances `at`.
    const sameInsightsPrompt = '> **[Session Insights · Recommendation]** Use paths\n\nMy thoughts / question: ';
    await act(async () => {
      tree!.root.findByType(InsightsSheet).props.onDiscussWithHQ(sameInsightsPrompt);
    });
    const p4 = tree!.root.findByType(Composer).props.prefill;
    await act(async () => {
      tree!.root.findByType(InsightsSheet).props.onDiscussWithHQ(sameInsightsPrompt);
    });
    const p5 = tree!.root.findByType(Composer).props.prefill;
    expect(p5?.text).toBe(sameInsightsPrompt);
    expect(p5?.at).toBeGreaterThan(p4.at);
  } finally {
    mockIsGuest = false;
    act(() => tree?.unmount());
    jest.clearAllTimers();
    jest.useRealTimers();
    globalThis.fetch = originalFetch;
  }
});
