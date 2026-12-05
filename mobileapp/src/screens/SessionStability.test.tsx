import React from 'react';
import fs from 'fs';
import path from 'path';
import renderer, {act} from 'react-test-renderer';
import {Animated, Text, TouchableOpacity} from 'react-native';
import {SafeAreaInsetsContext} from 'react-native-safe-area-context';
import {DetailView} from './DetailScreen';
import {StatusBadge} from '../ui/StatusBadge';
import {AlertBanner} from '../ui/AlertBanner';
import {AgentRow} from '../ui/AgentRow';
import {ScreenErrorBoundary} from '../ui/ErrorBoundary';
import {useAgents} from '../state/AgentsContext';
import {useApp} from '../state/AppContext';
import {paletteFor} from '../ui/theme';

jest.mock('../state/AgentsContext', () => ({useAgents: jest.fn(), useAgentsOptional: jest.fn()}));
jest.mock('../state/AppContext', () => ({useApp: jest.fn()}));

test('SPC-004 pauses /api/pane polling while idle in Chat mode and memoizes StatusBadge rotation interpolation', async () => {
  jest.useFakeTimers();
  let tree: renderer.ReactTestRenderer | undefined;
  let badgeTree: renderer.ReactTestRenderer | undefined;
  const agent: any = {
    pane_id: '%idle-chat',
    session: 'fixture',
    agent: 'Antigravity',
    source: 'tmux',
    status: 'idle',
  };
  const client = {
    base: 'https://synthetic.invalid',
    token: 'fixture',
    pane: jest.fn(async () => ({text: 'ready', cols: 80})),
    transcript: jest.fn(async () => ({
      turns: [{prompt: 'hi', response: 'ok', time: ''}],
      dropped: 0,
      etag: 'v1',
      unchanged: false,
    })),
    sendResult: jest.fn(async () => ({ok: true})),
    panes: jest.fn(async () => []),
    tasks: jest.fn(async () => []),
    options: jest.fn(async () => []),
    theme: jest.fn(async () => undefined),
    inputCapabilities: jest.fn(async () => undefined),
  };
  (useAgents as jest.Mock).mockReturnValue({
    client,
    agents: [agent],
    conn: 'live',
    isGuest: false,
    inputPanes: [],
    demo: false,
  });
  (useApp as jest.Mock).mockReturnValue({
    pal: paletteFor('dark'),
    lang: 'en',
    defaultDetailMode: 'chat',
    fontPref: 'auto',
    mac: {name: 'Fixture'},
    returnSends: false,
  });

  try {
    await act(async () => {
      tree = renderer.create(<DetailView agent={agent} initialMode="chat" />);
    });
    const initialPaneCalls = client.pane.mock.calls.length;
    expect(initialPaneCalls).toBeLessThanOrEqual(1);

    // Advance 9 seconds in idle Chat mode: /api/pane must NOT be polled every 1.5s.
    await act(async () => {
      jest.advanceTimersByTime(9000);
    });
    expect(client.pane.mock.calls.length).toBe(initialPaneCalls);

    // StatusBadge must keep the exact same AnimatedInterpolation object across re-renders.
    act(() => {
      badgeTree = renderer.create(<StatusBadge status="working" size={15} />);
    });
    const animatedViews = () => badgeTree!.root.findAllByType(Animated.View);
    const firstTransform = animatedViews()[0].props.style.transform[0].rotate;
    act(() => {
      badgeTree!.update(<StatusBadge status="working" size={16} />);
    });
    const secondTransform = animatedViews()[0].props.style.transform[0].rotate;
    expect(secondTransform).toBe(firstTransform);
  } finally {
    act(() => {
      tree?.unmount();
      badgeTree?.unmount();
    });
    jest.clearAllTimers();
    jest.useRealTimers();
  }
});

test('SPC-005 ScreenErrorBoundary catches render exceptions and recovers cleanly on Reload', () => {
  const errSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
  let shouldThrow = true;
  function FlakyChild() {
    if (shouldThrow) {
      throw new Error('simulated session render crash');
    }
    return <Text testID="recovered-child">Session restored</Text>;
  }

  let tree: renderer.ReactTestRenderer | undefined;
  try {
    act(() => {
      tree = renderer.create(
        <ScreenErrorBoundary name="DetailScreen" pal={paletteFor('dark')} lang="en">
          <FlakyChild />
        </ScreenErrorBoundary>,
      );
    });
    const reloadBtn = tree!.root.findByProps({testID: 'screen-error-reload'});
    expect(reloadBtn.type).toBe(TouchableOpacity);

    shouldThrow = false;
    act(() => {
      reloadBtn.props.onPress();
    });
    const recovered = tree!.root.findByProps({testID: 'recovered-child'});
    expect(recovered.props.children).toBe('Session restored');
  } finally {
    act(() => tree?.unmount());
    errSpy.mockRestore();
  }
});

test('SPC-006 AlertBanner renders safely without SafeAreaProvider and AgentRow memoizes scale interpolation', () => {
  let bannerTree: renderer.ReactTestRenderer | undefined;
  let rowTree: renderer.ReactTestRenderer | undefined;
  const pal = paletteFor('dark');
  const alert: any = {
    pane: '%12',
    agent: 'Antigravity',
    kind: 'done',
    title: 'Build finished',
  };
  const t = (k: 'alertWaiting' | 'alertDone' | 'alertError' | 'anAgent') => k;
  const agent: any = {
    pane_id: '%12',
    session: 'main',
    window: '0',
    pane: '0',
    loc: 'main:0.0',
    agent: 'Antigravity',
    status: 'working',
    task: 'Running checks',
    latest: false,
    activity: true,
    source: 'tmux',
  };

  try {
    // Even if SafeAreaInsetsContext is explicitly null (outside SafeAreaProvider),
    // AlertBanner must never throw an uncaught fatal exception on SSE alerts.
    act(() => {
      bannerTree = renderer.create(
        <SafeAreaInsetsContext.Provider value={null}>
          <AlertBanner alert={alert} t={t} onDismiss={jest.fn()} />
        </SafeAreaInsetsContext.Provider>,
      );
    });
    expect(bannerTree!.root.findByType(TouchableOpacity)).toBeTruthy();

    // App.tsx must mount WorkspaceAlertBanner inside WorkspaceSurface children (inside
    // SafeAreaProvider) and keep WorkspacePushConsumer headless (returning null).
    const appSrc = fs.readFileSync(path.resolve(__dirname, '../../App.tsx'), 'utf8');
    const consumerStart = appSrc.indexOf('function WorkspacePushConsumer');
    const bannerStart = appSrc.indexOf('function WorkspaceAlertBanner');
    expect(consumerStart).toBeGreaterThan(0);
    expect(bannerStart).toBeGreaterThan(consumerStart);
    expect(appSrc.slice(consumerStart, bannerStart)).not.toContain('<AlertBanner');
    expect(appSrc).toContain('<WorkspaceAlertBanner />');

    // AgentRow must keep the exact same AnimatedInterpolation reference across fleet updates.
    act(() => {
      rowTree = renderer.create(
        <AgentRow agent={agent} pal={pal} lang="en" onPress={jest.fn()} />,
      );
    });
    const firstScale = rowTree!.root.findByType(Animated.View).props.style.transform[0].scale;
    act(() => {
      rowTree!.update(
        <AgentRow agent={{...agent, task: 'Updated task'}} pal={pal} lang="en" onPress={jest.fn()} />,
      );
    });
    const secondScale = rowTree!.root.findByType(Animated.View).props.style.transform[0].scale;
    expect(secondScale).toBe(firstScale);
  } finally {
    act(() => {
      bannerTree?.unmount();
      rowTree?.unmount();
    });
  }
});
