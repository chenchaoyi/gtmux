import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {DetailView} from './DetailScreen';
import {HQConsoleView} from './HQScreen';
import {Composer} from '../ui/Composer';
import {SendFailedBar} from '../ui/SendFailedBar';
import {paneEchoConfirmed} from './sendReconcile';
import {SendDeadlineError} from '../api/sendDeadline';

jest.mock('../state/AgentsContext', () => ({useAgents: () => mockContext, useAgentsOptional: () => mockContext}));
jest.mock('../state/AppContext', () => ({
  useApp: () => ({pal: require('../ui/theme').paletteFor('dark'), lang: 'en', defaultDetailMode: 'terminal', fontPref: 'auto', returnSends: false}),
}));
jest.mock('../state/WorkspaceContext', () => ({useWorkspace: () => ({select: jest.fn()})}));
jest.mock('../ui/ChatView', () => ({ChatView: () => null}));
jest.mock('./HQHeader', () => ({HQHeader: () => null}));

const agent: any = {
  pane_id: '%7',
  session_id: 'session-u1',
  home_id: 'home',
  agent: 'Codex',
  status: 'working',
  source: 'tmux',
  role: 'supervisor',
};

const makeClient = () => ({
  base: 'https://synthetic.invalid',
  tasks: jest.fn(async () => []),
  digest: jest.fn(async () => []),
  usage: jest.fn(async () => null),
  hqBoard: jest.fn(async () => ({exists: false})),
  hqKnowledge: jest.fn(async () => ({entries: [], topics: [], promotions: {pending: 0}, candidates: {pending: 0}})),
  hqEvents: jest.fn(async () => []),
  pane: jest.fn(async () => ({text: 'ready\n'})),
  transcript: jest.fn(async () => ({turns: [] as any[]})),
  panes: jest.fn(async () => []),
  options: jest.fn(async () => []),
  theme: jest.fn(async () => undefined),
  inputCapabilities: jest.fn(async () => null),
  sendResult: jest.fn(),
  sendStatus: jest.fn(async () => ({status: 'unknown' as const})),
  upload: jest.fn(),
});

let mockContext: any;
let tree: renderer.ReactTestRenderer;
const ComposerFn = (Composer as unknown as {type: React.ComponentType<any>}).type;
const flush = async () => { for (let i = 0; i < 8; i++) await act(async () => { await Promise.resolve(); }); };
const view = (kind: 'Detail' | 'HQ', target = agent, initialMode: 'terminal' | 'chat' = 'terminal') =>
  kind === 'Detail'
    ? <DetailView agent={target} initialMode={initialMode} />
    : <HQConsoleView agent={target} workspaceMode showInspector={false} />;
const mount = async (kind: 'Detail' | 'HQ', initialMode: 'terminal' | 'chat' = 'terminal') => {
  await act(async () => { tree = renderer.create(view(kind, agent, initialMode)); });
  await flush();
};
const send = async (text = '能否优化一下工作流，针对一些常见改动快速迭代') => {
  await act(async () => { tree.root.findByType(ComposerFn).props.onSend({text, enter: true}); });
  await flush();
};

beforeEach(() => {
  jest.useFakeTimers();
  mockContext = {client: makeClient(), agents: [agent], conn: 'live', isGuest: false, inputPanes: [], demo: false};
});
afterEach(() => {
  act(() => tree?.unmount());
  jest.useRealTimers();
});

test('USU-002 paneEchoConfirmed distinguishes submitted prompts from unsubmitted drafts', () => {
  const prompt = '能否优化一下工作流，针对一些常见改动快速迭代';
  const before = '› previous prompt\n• Done.\n› ';
  // Unsubmitted draft sitting at bottom composer with footer chrome -> MUST NOT confirm.
  const draftOnly = '› previous prompt\n• Done.\n› 能否优化一下工作流，针对一些常见改动快速迭代\n────────\ngpt-5.4 · 87% left · ? for shortcuts';
  expect(paneEchoConfirmed(prompt, before, draftOnly, false)).toBe(false);
  expect(paneEchoConfirmed(prompt, before, draftOnly, true)).toBe(false);

  // Submitted prompt followed by live agent activity -> confirms immediately.
  const submitted = '› previous prompt\n• Done.\n› 能否优化一下工作流，针对一些常见改动快速迭代\n• Thought for 7.6s\n• Ran git status';
  expect(paneEchoConfirmed(prompt, before, submitted, true)).toBe(true);
  expect(paneEchoConfirmed(prompt, before, submitted, false)).toBe(true);

  // Pre-existing identical prompt does not falsely confirm a new send.
  expect(paneEchoConfirmed(prompt, submitted, submitted, true)).toBe(false);
});

test.each(['Detail', 'HQ'] as const)('USU-002 %s silently confirms when sendStatus reports confirmed after in_flight', async kind => {
  const client = mockContext.client;
  client.sendResult.mockRejectedValueOnce(new SendDeadlineError());
  client.sendStatus
    .mockResolvedValueOnce({status: 'in_flight'})
    .mockResolvedValueOnce({status: 'confirmed', delivery: 'submitted'});
  await mount(kind);
  await send();
  expect(client.sendStatus).toHaveBeenCalledTimes(1);
  expect(tree.root.findAllByType(SendFailedBar)).toHaveLength(0);
  await act(async () => { jest.advanceTimersByTime(1300); });
  await flush();
  expect(client.sendStatus).toHaveBeenCalledTimes(2);
  expect(tree.root.findAllByType(SendFailedBar)).toHaveLength(0);
});

test.each(['Detail', 'HQ'] as const)('USU-002 %s auto-dismisses unconfirmed bar once transcript records the prompt and Dismiss does not refill composer', async kind => {
  const client = mockContext.client;
  const prompt = '能否优化一下工作流，针对一些常见改动快速迭代';
  client.sendResult.mockResolvedValueOnce({ok: false, status: 400, reason: 'send not confirmed', code: 'outcome-unconfirmed'});
  client.sendStatus.mockResolvedValue({status: 'unknown'});
  await mount(kind, 'chat');
  await send(prompt);
  expect(tree.root.findAllByType(SendFailedBar)).toHaveLength(1);

  // Manual Dismiss clears bar without restoring text to composer.
  act(() => { tree.root.findByType(SendFailedBar).props.onClear(); });
  await flush();
  expect(tree.root.findAllByType(SendFailedBar)).toHaveLength(0);
  expect(tree.root.findByType(ComposerFn).props.restore).toBeNull();

  // Another unconfirmed send auto-dismisses when a new transcript turn arrives.
  client.sendResult.mockResolvedValueOnce({ok: false, status: 400, reason: 'send not confirmed', code: 'outcome-unconfirmed'});
  await send(prompt);
  expect(tree.root.findAllByType(SendFailedBar)).toHaveLength(1);
  client.transcript.mockResolvedValue({turns: [{prompt, response: 'Working on it', time: '2026-12-06T12:00:00Z'}]});
  await act(async () => { jest.advanceTimersByTime(8000); });
  await flush();
  expect(tree.root.findAllByType(SendFailedBar)).toHaveLength(0);
  expect(tree.root.findByType(ComposerFn).props.restore).toBeNull();
});

test('USU-002 DetailView auto-dismisses unconfirmed bar when live terminal capture shows submitted output', async () => {
  const client = mockContext.client;
  const prompt = '能否优化一下工作流，针对一些常见改动快速迭代';
  client.sendResult.mockResolvedValueOnce({ok: false, status: 400, reason: 'send not confirmed', code: 'outcome-unconfirmed'});
  client.sendStatus.mockResolvedValue({status: 'unknown'});
  await mount('Detail');
  await send(prompt);
  expect(tree.root.findAllByType(SendFailedBar)).toHaveLength(1);

  client.pane.mockResolvedValue({
    text: `ready\n› ${prompt}\n• Thought for 7.6s\n• Ran git status`,
  });
  await act(async () => { jest.advanceTimersByTime(2000); });
  await flush();
  expect(tree.root.findAllByType(SendFailedBar)).toHaveLength(0);
  expect(tree.root.findByType(ComposerFn).props.restore).toBeNull();
});

test('HSE-002 requires an exact new prompt and a known baseline', () => {
  const prompt = 'inspect the same project alpha';
  const screen = (line: string) => line + '\n• running';
  expect(paneEchoConfirmed(prompt, 'ready', screen('› ' + prompt), true)).toBe(true);
  expect(paneEchoConfirmed(prompt, '', screen('› ' + prompt), true)).toBe(false);
  for (const line of ['› inspect the same project beta', 'log: ' + prompt, '› ' + prompt + ' extra']) {
    expect(paneEchoConfirmed(prompt, 'ready', screen(line), true)).toBe(false);
  }
  expect(paneEchoConfirmed(prompt, 'ready', '› ' + prompt + '\n› another prompt\n• working', true)).toBe(false);
  expect(paneEchoConfirmed(prompt + '\nmore', 'ready', screen('› ' + prompt), true)).toBe(false);
});
