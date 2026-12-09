// A send the Mac refuses because it refuses THIS PHONE (401/403): the bar says pair
// again, with no retry that could never land, and the text goes back into the box, where
// it is kept as the pane's draft. The Detail screen rendered for real, the Mac replaced.
import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {NavigationContext} from '@react-navigation/native';
import {DetailView} from './DetailScreen';
import {Composer} from '../ui/Composer';
// Composer is memoized; the test tree holds the function it wraps.
const ComposerFn = (Composer as unknown as {type: React.ComponentType<any>}).type;
import {SendFailedBar} from '../ui/SendFailedBar';
import {ChatView} from '../ui/ChatView';
import {Text} from 'react-native';
import {useAgents} from '../state/AgentsContext';
import {useApp} from '../state/AppContext';
import {paletteFor} from '../ui/theme';

jest.mock('../state/AgentsContext', () => ({useAgents: jest.fn(), useAgentsOptional: jest.fn()}));
jest.mock('../state/AppContext', () => ({useApp: jest.fn()}));

let tree: renderer.ReactTestRenderer | undefined;
afterEach(() => {
  act(() => tree?.unmount());
  tree = undefined;
  jest.useRealTimers();
});
const flush = async () => {
  for (let i = 0; i < 6; i++) await act(async () => { await Promise.resolve(); });
};

async function mount(sendResult: jest.Mock, navigate?: jest.Mock, transcript?: jest.Mock, status = 'idle', onBack?: jest.Mock) {
  const agent: any = {pane_id: '%12', session: 'dev', window: '0', pane: '0', loc: 'dev:0.0', agent: 'Claude Code',
    status, task: '', latest: false, activity: false, source: 'tmux'};
  const client = {
    pane: jest.fn().mockResolvedValue({text: 'ready\n', cols: 80, cursor: {x: 0, up: 0, visible: true}}),
    transcript: transcript ?? jest.fn().mockResolvedValue({turns: [], dropped: 0}),
    sendResult,
    panes: jest.fn().mockResolvedValue([]),
    options: jest.fn().mockResolvedValue([]),
    tasks: jest.fn().mockResolvedValue([]),
    theme: jest.fn().mockResolvedValue(undefined),
    upload: jest.fn(),
  };
  (useAgents as jest.Mock).mockReturnValue({client, agents: [agent], conn: 'live', isGuest: false, inputPanes: [], demo: false});
  (useApp as jest.Mock).mockReturnValue({
    pal: paletteFor('dark'), lang: 'en', fontPref: 'auto', mac: {name: 'Mac'}, returnSends: false, defaultDetailMode: 'terminal',
  });
  const view = <DetailView agent={agent} initialMode={transcript ? 'chat' : 'terminal'} onBack={onBack} />;
  await act(async () => {
    tree = renderer.create(navigate ? <NavigationContext.Provider value={{navigate} as any}>{view}</NavigationContext.Provider> : view);
  });
  await flush();
  return tree!;
}
const send = async (t: renderer.ReactTestRenderer, text: string) => {
  await act(async () => {
    t.root.findByType(ComposerFn).props.onSend({text, enter: true});
  });
  await flush();
};

test('conversation navigation exposes its action and selected mode to accessibility', async () => {
  const back = jest.fn();
  const t = await mount(jest.fn(), undefined, undefined, 'idle', back);
  const get = (testID: string) => t.root.findByProps({testID});
  const semantic = (testID: string) => t.root.findAllByProps({testID}).find(node => node.props.accessibilityRole)?.props;
  expect(get('detail-back').props.accessibilityRole).toBe('button');
  expect(semantic('detail-mode-terminal')?.accessibilityState).toEqual({selected: true});
  expect(semantic('detail-mode-chat')?.accessibilityRole).toBe('button');
  await act(async () => get('detail-mode-chat').props.onPress());
  expect(semantic('detail-mode-chat')?.accessibilityState).toEqual({selected: true});
  expect(semantic('detail-mode-terminal')?.accessibilityState).toEqual({selected: false});
  await act(async () => get('detail-back').props.onPress());
  expect(back).toHaveBeenCalledTimes(1);
});

test('refused: pair again, no retry, and the text is back in the box', async () => {
  const navigate = jest.fn();
  const sendResult = jest.fn().mockResolvedValue({ok: false, status: 401, reason: 'unauthorized'});
  const t = await mount(sendResult, navigate);
  await send(t, 'please look at the build');
  const bar = t.root.findByType(SendFailedBar);
  expect(bar.props.status).toBe(401);
  expect(t.root.findAllByProps({testID: 'send-failed-retry'})).toHaveLength(0);
  expect(t.root.findByType(ComposerFn).props.restore).toMatchObject({text: 'please look at the build'});
  await act(async () => {
    t.root.findByProps({testID: 'send-failed-pair-again'}).props.onPress();
  });
  expect(navigate).toHaveBeenCalledWith('Servers');
  expect(sendResult).toHaveBeenCalledTimes(1); // nothing re-sent behind the reader's back
});

test('any other refusal keeps its retry and does not refill the box', async () => {
  const sendResult = jest.fn().mockResolvedValue({ok: false, status: 409, reason: 'send failed: not confirmed'});
  const t = await mount(sendResult);
  await send(t, 'run the tests');
  expect(t.root.findByProps({testID: 'send-failed-retry'})).toBeDefined();
  expect(t.root.findByType(ComposerFn).props.restore).toBeNull();
});

test('a pane not shared for typing (403): no pairing, no retry, the text back in the box', async () => {
  const navigate = jest.fn();
  const sendResult = jest.fn().mockResolvedValue({ok: false, status: 403, reason: 'input not shared for this pane'});
  const t = await mount(sendResult, navigate);
  await send(t, 'can I type here');
  expect(t.root.findAllByProps({testID: 'send-failed-pair-again'})).toHaveLength(0);
  expect(t.root.findAllByProps({testID: 'send-failed-retry'})).toHaveLength(0);
  expect(t.root.findByType(ComposerFn).props.restore).toMatchObject({text: 'can I type here'});
  expect(navigate).not.toHaveBeenCalled();
});


test('retires the sent echo after a poll containing its prompt and later turns; it stays gone', async () => {
  jest.useFakeTimers();
  let turns: any[] = [{prompt: 'older', response: 'done', time: '2026-10-17T10:00:00Z'}];
  const transcript = jest.fn(async () => ({turns: [...turns], dropped: 0}));
  const t = await mount(jest.fn().mockResolvedValue({ok: true}), undefined, transcript);
  await send(t, 'please fix it');
  expect(t.root.findByType(ChatView).props.pendingDelivered).toBe(true);
  expect(t.root.findAllByProps({testID: 'chat-pending-echo'}).some(n => n.props.accessibilityLabel === 'Sent')).toBe(true);
  expect(t.root.findAllByType(Text).some(n => n.props.children === 'Sent')).toBe(false);
  turns = [...turns, {prompt: 'please fix it', response: 'fixed', time: '2026-10-17T10:01:00Z'}, {prompt: 'continue', response: '', time: '2026-10-17T10:02:00Z'}];
  await act(async () => jest.advanceTimersByTime(9000)); await flush();
  expect(t.root.findByType(ChatView).props.pendingPrompt).toBe('');
  turns.push({prompt: 'later still', response: '', time: '2026-10-17T10:03:00Z'});
  await act(async () => jest.advanceTimersByTime(9000)); await flush();
  expect(t.root.findByType(ChatView).props.pendingPrompt).toBe('');
});

test('a recorded Codex image replaces its temporary path echo while the agent is still working', async () => {
  jest.useFakeTimers();
  let turns: any[] = [];
  const transcript = jest.fn(async () => ({turns: [...turns], dropped: 0}));
  const t = await mount(jest.fn().mockResolvedValue({ok: true}), undefined, transcript, 'working');
  await send(t, '/tmp/photo.png');
  expect(t.root.findByType(ChatView).props.pendingDelivered).toBe(true);
  turns = [{prompt: '![Image #1](/tmp/photo.png)\n\n[Image #1]', response: '正在检查截图。', time: '2026-10-30T06:00:00Z'}];
  await act(async () => jest.advanceTimersByTime(2500)); await flush();
  expect(t.root.findByType(ChatView).props.pendingPrompt).toBe('');
  await act(async () => jest.advanceTimersByTime(120000)); await flush();
  expect(t.root.findByType(ChatView).props.pendingPrompt).toBe('');
});

test('old identical text does not hide a new send; late failure clears only its own echo', async () => {
  jest.useFakeTimers();
  const transcript = jest.fn().mockResolvedValue({turns: [{prompt: 'continue', response: 'done', time: '2026-10-17T10:00:00Z'}], dropped: 0});
  let rejectOld!: (error: Error) => void;
  const sendResult = jest.fn().mockReturnValueOnce(new Promise((_, reject) => {rejectOld = reject;})).mockResolvedValue({ok: true});
  const t = await mount(sendResult, undefined, transcript);
  await send(t, 'continue');
  expect(t.root.findByType(ChatView).props.pendingPrompt).toBe('continue');
  await send(t, 'a new request');
  await act(async () => rejectOld(new Error('late network failure'))); await flush();
  expect(t.root.findByType(ChatView).props.pendingPrompt).toBe('a new request');
  expect(t.root.findByType(ChatView).props.pendingDelivered).toBe(true);
});


test('a retry preserves send identity and does not recreate an echo already confirmed by the transcript', async () => {
  jest.useFakeTimers();
  let turns: any[] = [];
  const transcript = jest.fn(async () => ({turns: [...turns], dropped: 0}));
  const sendResult = jest.fn().mockResolvedValueOnce({ok: false, status: 500, reason: 'server error'}).mockResolvedValue({ok: true});
  const t = await mount(sendResult, undefined, transcript);
  await send(t, 'run once');
  expect(t.root.findByType(ChatView).props.pendingPrompt).toBe('');
  turns = [{prompt: 'run once', response: 'done', time: '2026-10-17T10:01:00Z'}];
  await act(async () => jest.advanceTimersByTime(9000)); await flush();
  await act(async () => t.root.findByProps({testID: 'send-failed-retry'}).props.onPress()); await flush();
  expect(sendResult.mock.calls[1][1].send_id).toBe(sendResult.mock.calls[0][1].send_id);
  expect(t.root.findByType(ChatView).props.pendingPrompt).toBe('');
});


test('working-send receipt expires even when the agent never becomes idle', async () => {
  jest.useFakeTimers();
  const t = await mount(jest.fn().mockResolvedValue({ok: true}), undefined, undefined, 'working');
  await send(t, 'please check this');
  expect(t.root.findAllByType(Text).filter(n => n.props.testID === 'send-busy-note')).toHaveLength(1);
  await act(async () => jest.advanceTimersByTime(6100)); await flush();
  expect(t.root.findAllByType(Text).filter(n => n.props.testID === 'send-busy-note')).toHaveLength(0);
});

test('the matching transcript retires a working receipt before the next idle transition', async () => {
  jest.useFakeTimers();
  let turns: any[] = [];
  const transcript = jest.fn(async () => ({turns: [...turns], dropped: 0}));
  const t = await mount(jest.fn().mockResolvedValue({ok: true}), undefined, transcript, 'working');
  await send(t, 'please check this');
  expect(t.root.findAllByType(Text).filter(n => n.props.testID === 'send-busy-note')).toHaveLength(1);
  turns = [{prompt: 'please check this', response: 'I am checking it', time: '2026-10-17T10:00:00Z'}];
  await act(async () => jest.advanceTimersByTime(2500)); await flush();
  expect(t.root.findByType(ChatView).props.pendingPrompt).toBe('');
  expect(t.root.findAllByType(Text).filter(n => n.props.testID === 'send-busy-note')).toHaveLength(0);
});

test('a late send response cannot recreate its receipt after transcript confirmation', async () => {
  jest.useFakeTimers();
  let finish!: (r: unknown) => void;
  let turns: any[] = [];
  const transcript = jest.fn(async () => ({turns: [...turns], dropped: 0}));
  const t = await mount(jest.fn().mockReturnValue(new Promise(resolve => {finish = resolve;})), undefined, transcript, 'working');
  await send(t, 'please check this');
  turns = [{prompt: 'please check this', response: 'Checking', time: '2026-10-17T10:00:00Z'}];
  await act(async () => jest.advanceTimersByTime(2500)); await flush();
  expect(t.root.findByType(ChatView).props.pendingPrompt).toBe('');
  await act(async () => finish({ok: true})); await flush();
  expect(t.root.findAllByType(Text).filter(n => n.props.testID === 'send-busy-note')).toHaveLength(0);
});

test('a newer success gets its own expiry instead of inheriting the old timer', async () => {
  jest.useFakeTimers();
  const t = await mount(jest.fn().mockResolvedValue({ok: true}), undefined, undefined, 'working');
  await send(t, 'first');
  await act(async () => jest.advanceTimersByTime(5000)); await flush();
  await send(t, 'second');
  await act(async () => jest.advanceTimersByTime(1500)); await flush();
  expect(t.root.findAllByType(Text).filter(n => n.props.testID === 'send-busy-note')).toHaveLength(1);
  await act(async () => jest.advanceTimersByTime(4600)); await flush();
  expect(t.root.findAllByType(Text).filter(n => n.props.testID === 'send-busy-note')).toHaveLength(0);
});
