import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {AgentAvatar} from './AgentAvatar';
import {Agent} from '../api/types';
import {Platform, StyleSheet, View} from 'react-native';

afterEach(() => {
  jest.clearAllTimers();
  jest.useRealTimers();
});

// Regression: AgentAvatar must render OUTSIDE an AgentsProvider — the pre-pairing
// Demo screen (the App Store reviewer's fallback) reuses the radar row, which
// renders AgentAvatar with no provider. Before the useAgentsOptional fix this
// threw "useAgents must be used within AgentsProvider" and red-screened the Demo.
test('renders without an AgentsProvider (Demo screen path)', () => {
  const agent = {agent: 'Claude Code'} as Agent;
  let tree: renderer.ReactTestRenderer | undefined;
  // The bug was a thrown "useAgents must be used within AgentsProvider".
  expect(() => {
    act(() => {
      tree = renderer.create(
        <AgentAvatar agent={agent} size={40} radius={10} bg="#fff" fg="#000" />,
      );
    });
  }).not.toThrow();
  expect(tree!.toJSON()).toBeTruthy();
});

// The icon URI is per AGENT, not per row: every Claude row asks for the same one. So a
// single row showing the monogram while its neighbours show the icon is never "this
// agent has no icon" — it is one request that did not land. Measured 2026-08-29 over
// 4G: 14 Claude rows, identical `icon` hints from the Mac, one monogram. The failure
// was latched per component instance and never retried, so that row stayed wrong for
// as long as it stayed mounted.
jest.mock('../state/AgentsContext', () => ({
  useAgentsOptional: () => ({
    client: {iconUri: (name: string) => ({uri: 'https://mac/api/icon?agent=' + name, headers: {Authorization: 'Bearer synthetic'}})},
  }),
}));

const withIcon = {agent: 'Claude Code', icon: '/Applications/Claude.app'} as Agent;

test.each(['DeepSeek Harness', 'dsh'])('the official %s whale has a white margin without shrinking the avatar', name => {
  const tree = mount({agent: name, icon: 'agent-icons/dsh.png'} as Agent);
  const frame = StyleSheet.flatten(tree.root.findByType(View).props.style);
  const image = StyleSheet.flatten(images(tree)[0].props.style);
  expect(frame).toMatchObject({width: 40, height: 40, backgroundColor: '#FFFFFF'});
  expect(image).toMatchObject({width: '80%', height: '80%'});
  act(() => tree.unmount());
});

test('other agents retain their image size, and an unavailable whale retains the normal fallback', () => {
  const other = mount(withIcon);
  expect(StyleSheet.flatten(images(other)[0].props.style)).toMatchObject({width: '100%', height: '100%'});
  act(() => other.unmount());
  jest.useFakeTimers();
  const whale = mount({agent: 'DeepSeek Harness', icon: 'agent-icons/dsh.png'} as Agent);
  fail(whale);
  expect(images(whale)).toHaveLength(0);
  expect(StyleSheet.flatten(whale.root.findByType(View).props.style).backgroundColor).toBe('#fff');
  expect(monograms(whale).length).toBeGreaterThan(0);
  act(() => whale.unmount());
  jest.useRealTimers();
});

function images(tree: renderer.ReactTestRenderer) {
  return tree.root.findAll(n => typeof n.type !== 'string' && (n.type as {displayName?: string}).displayName === 'Image');
}
function monograms(tree: renderer.ReactTestRenderer) {
  return tree.root.findAll(n => typeof n.type !== 'string' && (n.type as {displayName?: string}).displayName === 'Text');
}
// Tolerant on purpose: a test must fail on its assertion, not on a TypeError from an
// <Image> that is no longer mounted.
function fail(tree: renderer.ReactTestRenderer) {
  const img = images(tree)[0];
  if (!img) {
    return;
  }
  act(() => {
    img.props.onError();
  });
}
function mount(a: Agent) {
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(<AgentAvatar agent={a} size={40} radius={10} bg="#fff" fg="#000" />);
  });
  return tree;
}

test('a failed icon request is retried, not treated as a verdict', () => {
  jest.useFakeTimers();
  const tree = mount(withIcon);
  expect(images(tree)).toHaveLength(1);

  fail(tree);
  // The monogram stands in immediately — nothing flickers into a blank box…
  expect(monograms(tree).length).toBeGreaterThan(0);
  // …and the request comes back on its own.
  act(() => {
    jest.advanceTimersByTime(1000);
  });
  expect(images(tree)).toHaveLength(1);
  expect(monograms(tree)).toHaveLength(0);
  jest.useRealTimers();
});

// This one guards the RETRY, not the original bug: a self-healing request that never
// stops asking would be a worse defect than the one it replaced. It passes under the
// old latch too, which is correct — the regression tests for that are the other two.
test('an icon that never loads stops asking and settles on the monogram', () => {
  jest.useFakeTimers();
  const tree = mount(withIcon);
  for (let i = 0; i < 4; i++) {
    fail(tree);
    act(() => {
      jest.advanceTimersByTime(10000);
    });
  }
  expect(images(tree)).toHaveLength(0);
  expect(monograms(tree)).toHaveLength(1);
  // And it is not still retrying in the background.
  act(() => {
    jest.advanceTimersByTime(60000);
  });
  expect(images(tree)).toHaveLength(0);
  jest.useRealTimers();
});

test('a different agent is a fresh question, not the previous verdict', () => {
  jest.useFakeTimers();
  const tree = mount(withIcon);
  for (let i = 0; i < 4; i++) {
    fail(tree);
    act(() => {
      jest.advanceTimersByTime(10000);
    });
  }
  expect(images(tree)).toHaveLength(0);

  const other = {agent: 'Codex', icon: '/x/codex.png'} as Agent;
  act(() => {
    tree.update(<AgentAvatar agent={other} size={40} radius={10} bg="#fff" fg="#000" />);
  });
  expect(images(tree)).toHaveLength(1);
  jest.useRealTimers();
});

// MOBILE §2: a changed Agent.icon is a new question. The request uri is built from the
// agent's name, so the same agent with a new hint asked nothing new and kept the
// monogram it had given up on.
test('a changed icon hint for the same agent is a fresh question', () => {
  jest.useFakeTimers();
  const tree = mount(withIcon);
  for (let i = 0; i < 4; i++) {
    fail(tree);
    act(() => {
      jest.advanceTimersByTime(10000);
    });
  }
  expect(images(tree)).toHaveLength(0);

  const rehinted = {...withIcon, icon: '/Users/me/.config/gtmux/icons/claude.png'} as Agent;
  act(() => {
    tree.update(<AgentAvatar agent={rehinted} size={40} radius={10} bg="#fff" fg="#000" />);
  });
  expect(images(tree)).toHaveLength(1);
  jest.useRealTimers();
});



test('Android uses the authenticated image-source array path; iOS keeps its existing source', () => {
  const platform = Platform.OS;
  try {
    Object.defineProperty(Platform, 'OS', {configurable: true, value: 'android'});
    const android = mount(withIcon);
    expect(images(android)[0].props.source).toEqual([{uri: 'https://mac/api/icon?agent=Claude Code', headers: {Authorization: 'Bearer synthetic'}}]);
    act(() => android.unmount());
    Object.defineProperty(Platform, 'OS', {configurable: true, value: 'ios'});
    const ios = mount(withIcon);
    expect(images(ios)[0].props.source).toEqual({uri: 'https://mac/api/icon?agent=Claude Code', headers: {Authorization: 'Bearer synthetic'}});
    act(() => ios.unmount());
  } finally {Object.defineProperty(Platform, 'OS', {configurable: true, value: platform});}
});

test('switching agent or icon hint clears any in-flight retry timer from the previous icon', () => {
  jest.useFakeTimers();
  const clearSpy = jest.spyOn(globalThis, 'clearTimeout');
  const tree = mount(withIcon);
  fail(tree);
  expect(monograms(tree).length).toBeGreaterThan(0);

  // Switch to a new agent before the 800ms retry fires.
  const nextAgent = {agent: 'Codex', icon: '/x/codex.png'} as Agent;
  act(() => {
    tree.update(<AgentAvatar agent={nextAgent} size={40} radius={10} bg="#fff" fg="#000" />);
  });
  expect(clearSpy).toHaveBeenCalled();
  expect(images(tree)).toHaveLength(1);
  expect(images(tree)[0].props.source).toEqual(
    Platform.OS === 'android'
      ? [{uri: 'https://mac/api/icon?agent=Codex', headers: {Authorization: 'Bearer synthetic'}}]
      : {uri: 'https://mac/api/icon?agent=Codex', headers: {Authorization: 'Bearer synthetic'}},
  );

  // Advancing past the old 800ms timer must not remount or bump tries on the new image.
  const imgBefore = images(tree)[0];
  act(() => {
    jest.advanceTimersByTime(1000);
  });
  expect(images(tree)).toHaveLength(1);
  expect(images(tree)[0]).toBe(imgBefore);
  act(() => tree.unmount());
  jest.useRealTimers();
});
