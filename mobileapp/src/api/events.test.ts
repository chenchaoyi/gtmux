// The live stream says HOW it failed: a Mac that answered and refused this phone, and a
// Mac nothing heard from, call for different things from the reader (AgentsContext).
import {subscribe} from './events';

type Source = {listeners: Record<string, (e: unknown) => void>};
const mockSources: Source[] = [];
jest.mock('react-native-sse', () =>
  jest.fn().mockImplementation(() => {
    const src = {
      listeners: {} as Record<string, (e: unknown) => void>,
      addEventListener(name: string, fn: (e: unknown) => void) {
        src.listeners[name] = fn;
      },
      close: jest.fn(),
    };
    mockSources.push(src);
    return src;
  }),
);
jest.mock('./client', () => ({clientTag: () => 'test'}));
jest.mock('../diag', () => ({Diag: {info: jest.fn(), warn: jest.fn()}}));

const subscriptions: Array<() => void> = [];
afterEach(() => {
  for (const stop of subscriptions.splice(0)) stop();
});

test('a refused stream reports the status the Mac answered with, and only that', () => {
  const onError = jest.fn();
  subscriptions.push(subscribe('https://mac.example', 't', {onAgents: jest.fn(), onAlert: jest.fn(), onError}));
  const error = mockSources[mockSources.length - 1].listeners.error;
  error({type: 'error', xhrStatus: 401, message: '{"error":"unauthorized"}'});
  expect(onError).toHaveBeenLastCalledWith(401);
  // No answer at all: XMLHttpRequest reports status 0, which is not a status.
  error({type: 'error', xhrStatus: 0});
  expect(onError).toHaveBeenLastCalledWith(undefined);
  error({type: 'timeout'});
  expect(onError).toHaveBeenLastCalledWith(undefined);
});

// Server mode changed on the Mac (or an off request was accepted): the stream says so
// with `awake`, which carries no state; the handler re-reads GET /api/awake.
test('an awake event asks for a server-mode re-read, and is harmless unhandled', () => {
  const onServerMode = jest.fn();
  subscriptions.push(subscribe('https://mac.example', 't', {onAgents: jest.fn(), onAlert: jest.fn(), onServerMode}));
  mockSources[mockSources.length - 1].listeners.awake({data: '{}'});
  expect(onServerMode).toHaveBeenCalledTimes(1);
  subscriptions.push(subscribe('https://mac.example', 't', {onAgents: jest.fn(), onAlert: jest.fn()}));
  expect(() => mockSources[mockSources.length - 1].listeners.awake({data: '{}'})).not.toThrow();
});

test('intentional unsubscribe ignores late stream errors, data and open callbacks', () => {
  const onError = jest.fn(), onOpen = jest.fn(), onAgents = jest.fn(), onAlert = jest.fn();
  const stop = subscribe('https://closed.example', 't', {onError, onOpen, onAgents, onAlert});
  const source = mockSources[mockSources.length - 1];
  stop();
  source.listeners.error({xhrStatus: 200});
  source.listeners.open({});
  source.listeners.agents({});
  source.listeners.alert({data: '{"pane_id":"%1"}'});
  for (const callback of [onError, onOpen, onAgents, onAlert]) expect(callback).not.toHaveBeenCalled();
});

test('SPC-002 recycles EventSource after bounded event count without emitting spurious disconnect errors', () => {
  const onError = jest.fn();
  const onAgents = jest.fn();
  const before = mockSources.length;
  const stop = subscribe('https://recycle.example', 't', {onAgents, onAlert: jest.fn(), onError});
  expect(mockSources.length).toBe(before + 1);
  const first = mockSources[mockSources.length - 1] as Source & {close: jest.Mock};
  for (let i = 0; i < 250; i++) {
    first.listeners.agents({data: '{}'});
  }
  // Reaching the recycle threshold closes the old EventSource and opens a fresh one cleanly.
  expect(first.close).toHaveBeenCalledTimes(1);
  expect(mockSources.length).toBe(before + 2);
  expect(onError).not.toHaveBeenCalled();
  // Late error on the retired EventSource is ignored; events on the fresh one keep delivering.
  first.listeners.error({xhrStatus: 0});
  expect(onError).not.toHaveBeenCalled();
  const second = mockSources[mockSources.length - 1] as Source & {close: jest.Mock};
  second.listeners.agents({data: '{}'});
  expect(onAgents).toHaveBeenCalledTimes(251);
  stop();
  expect(second.close).toHaveBeenCalledTimes(1);
});
