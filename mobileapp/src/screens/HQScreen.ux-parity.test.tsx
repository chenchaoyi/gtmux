import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {HQConsoleView} from './HQScreen';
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
  digest: jest.fn(async () => []),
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
