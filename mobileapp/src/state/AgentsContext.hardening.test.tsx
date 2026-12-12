import React from 'react';
import {AppState} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {AgentsProvider, useAgents} from './AgentsContext';

const mockClient = {
  agents: jest.fn(),
  addresses: jest.fn(),
  share: jest.fn(),
  host: jest.fn(),
  registerActivityToken: jest.fn(),
  unregisterPush: jest.fn(),
};

jest.mock('../api/client', () => {
  const real = jest.requireActual('../api/client');
  return {
    GtmuxClient: jest.fn(() => mockClient),
    ApiError: real.ApiError,
    isAuthError: real.isAuthError,
  };
});

type StreamHandlers = {
  onAgents?: () => void;
  onAlert?: (a: any) => void;
  onServerMode?: () => void;
  onOpen?: () => void;
  onError?: (status?: number) => void;
};

const streams: {handlers: StreamHandlers; unsub: jest.Mock}[] = [];
jest.mock('../api/events', () => ({
  subscribe: jest.fn((_base: string, _token: string, handlers: StreamHandlers) => {
    const unsub = jest.fn();
    streams.push({handlers, unsub});
    return unsub;
  }),
}));
jest.mock('../native/liveActivity', () => ({
  LiveActivity: {sync: jest.fn(), stop: jest.fn(), currentPushToken: jest.fn()},
  apnsEnv: () => 'sandbox',
}));
jest.mock('../push', () => ({setBadge: jest.fn()}));
jest.mock('../pairing/follow', () => ({findLiveAddress: jest.fn()}));

const flush = async () => {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
};

beforeEach(() => {
  jest.useFakeTimers();
  jest.clearAllMocks();
  streams.length = 0;
  (AppState as any).currentState = 'active';
  mockClient.agents.mockResolvedValue([]);
  mockClient.addresses.mockResolvedValue({addresses: []});
  mockClient.share.mockResolvedValue({all: true, panes: []});
  mockClient.host.mockResolvedValue({ok: false, status: 500});
  mockClient.unregisterPush.mockResolvedValue(true);
});

afterEach(() => {
  jest.useRealTimers();
  jest.restoreAllMocks();
});

test('SSE unsubscribes immediately on error, stops retrying after confirmed 401/403, and survives transient inactive AppState', async () => {
  const appListeners = new Set<(state: string) => void>();
  jest.spyOn(AppState, 'addEventListener').mockImplementation((_type: any, cb: any) => {
    appListeners.add(cb);
    return {remove: () => appListeners.delete(cb)} as any;
  });

  let latestCtx: ReturnType<typeof useAgents> | undefined;
  let consumerRenders = 0;
  function Probe() {
    latestCtx = useAgents();
    consumerRenders++;
    return null;
  }
  const MemoProbe = React.memo(Probe);

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <AgentsProvider base="https://mac.example" token="tok" name="Mac">
        <MemoProbe />
      </AgentsProvider>,
    );
  });
  await flush();
  expect(streams).toHaveLength(1);

  // First error immediately tears down the active EventSource before backoff expires.
  act(() => {
    streams[0].handlers.onError?.(401);
  });
  expect(streams[0].unsub).toHaveBeenCalledTimes(1);
  expect(latestCtx?.conn).toBe('unauthorized');

  // Backoff retry opens stream #2 at 3s.
  await act(async () => {
    jest.advanceTimersByTime(3_000);
  });
  expect(streams).toHaveLength(2);

  // Second consecutive 401 confirms auth failure and halts further SSE retries.
  act(() => {
    streams[1].handlers.onError?.(403);
  });
  expect(streams[1].unsub).toHaveBeenCalledTimes(1);
  await act(async () => {
    jest.advanceTimersByTime(120_000);
  });
  expect(streams).toHaveLength(2);

  // Manual refresh that succeeds reopens SSE.
  await act(async () => {
    await latestCtx!.refresh();
  });
  expect(streams).toHaveLength(3);
  act(() => {
    streams[2].handlers.onOpen?.();
  });
  await flush();
  expect(latestCtx?.conn).toBe('live');

  // Transient iOS 'inactive' state keeps SSE open; 'background' closes it once.
  act(() => {
    (AppState as any).currentState = 'inactive';
    appListeners.forEach(cb => cb('inactive'));
  });
  expect(streams[2].unsub).not.toHaveBeenCalled();

  act(() => {
    (AppState as any).currentState = 'background';
    appListeners.forEach(cb => cb('background'));
  });
  expect(streams[2].unsub).toHaveBeenCalledTimes(1);

  act(() => {
    (AppState as any).currentState = 'active';
    appListeners.forEach(cb => cb('active'));
  });
  await flush();
  expect(streams).toHaveLength(4);

  // Owner share() checks are throttled across rapid fleet refreshes and context value is memoized on unrelated parent renders.
  mockClient.share.mockClear();
  await act(async () => {
    await latestCtx!.refresh();
    await latestCtx!.refresh();
  });
  expect(mockClient.share).not.toHaveBeenCalled();

  const snapshotRef = latestCtx;
  const beforeParentRerender = consumerRenders;
  act(() => {
    tree.update(
      <AgentsProvider base="https://mac.example" token="tok" name="Mac">
        <MemoProbe />
      </AgentsProvider>,
    );
  });
  expect(latestCtx).toBe(snapshotRef);
  expect(consumerRenders).toBe(beforeParentRerender);

  act(() => tree.unmount());
});

test('serverId host backfill guards unmount and retries after transient probe failures', async () => {
  const onServerId = jest.fn();
  let resolveSlow!: (v: any) => void;
  mockClient.host.mockImplementationOnce(
    () => new Promise(resolve => { resolveSlow = resolve; }),
  );

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <AgentsProvider base="https://mac.example" token="tok" name="Mac" onServerId={onServerId}>
        <React.Fragment />
      </AgentsProvider>,
    );
  });
  await flush();
  act(() => {
    streams[0].handlers.onOpen?.();
  });
  await flush();
  expect(mockClient.host).toHaveBeenCalledTimes(1);

  // Unmount while host() is still in flight; late resolution must never fire onServerId.
  act(() => tree.unmount());
  await act(async () => {
    resolveSlow({ok: true, info: {server_id: 'srv-stale'}});
    await Promise.resolve();
  });
  expect(onServerId).not.toHaveBeenCalled();

  // Mount fresh provider: first host() fails transiently; reconnect must retry and latch on success.
  mockClient.host
    .mockRejectedValueOnce(new Error('network blip'))
    .mockResolvedValueOnce({ok: true, info: {server_id: 'srv-fresh'}});

  await act(async () => {
    tree = renderer.create(
      <AgentsProvider base="https://mac.example" token="tok" name="Mac" onServerId={onServerId}>
        <React.Fragment />
      </AgentsProvider>,
    );
  });
  await flush();
  act(() => {
    streams[1].handlers.onOpen?.();
  });
  await flush();
  expect(mockClient.host).toHaveBeenCalledTimes(2);
  expect(onServerId).not.toHaveBeenCalled();

  // Drop connection and recover: because the transient probe did not latch serverIdProbed, it retries.
  act(() => {
    streams[1].handlers.onError?.(502);
  });
  await act(async () => {
    jest.advanceTimersByTime(3_000);
  });
  act(() => {
    streams[2].handlers.onOpen?.();
  });
  await flush();
  expect(mockClient.host).toHaveBeenCalledTimes(3);
  expect(onServerId).toHaveBeenCalledWith('srv-fresh');

  // Once ok is observed, another reconnect does not re-probe host().
  act(() => {
    streams[2].handlers.onError?.(502);
  });
  await act(async () => {
    jest.advanceTimersByTime(3_000);
  });
  act(() => {
    streams[3].handlers.onOpen?.();
  });
  await flush();
  expect(mockClient.host).toHaveBeenCalledTimes(3);

  act(() => tree.unmount());
});
