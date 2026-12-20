import React from 'react';
import {Alert} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {
  GtmuxClient,
  type CommandPayload,
  type PaneCommandCatalog,
  type SendPayload,
  type TranscriptTurn,
  type UsageReport,
} from '../api/client';
import type {Agent} from '../api/types';
import {TestIds} from '../constants/testIds';
import {makeT} from '../i18n';
import {redeemShareCodeAndSave, type PairedMac} from '../pairing/qr';
import {AgentRow} from '../ui/AgentRow';
import {ChatView} from '../ui/ChatView';
import {Composer} from '../ui/Composer';
import {DisclosureChevron} from '../ui/DisclosureChevron';
import {
  type ChatCommandReceipt,
  extractPaneCommandOutput,
  tailConversationalTurnKey,
  visibleCommandReceipts,
} from '../ui/commandReceipt';
import {paletteFor} from '../ui/theme';
import {PairingScreen} from './PairingScreen';
import {UsageSheet} from './UsageSheet';

jest.mock('react-native-safe-area-context', () => ({
  SafeAreaProvider: ({children}: {children: React.ReactNode}) => children,
  SafeAreaView: ({children}: {children: React.ReactNode}) => children,
  useSafeAreaInsets: () => ({top: 0, right: 0, bottom: 0, left: 0}),
}));
jest.mock('@react-native-clipboard/clipboard', () => ({
  getString: jest.fn(async () => ''),
  setString: jest.fn(),
}));
jest.mock('react-native-image-picker', () => ({
  ErrorCode: {},
  launchCamera: jest.fn(async () => ({didCancel: true})),
  launchImageLibrary: jest.fn(async () => ({didCancel: true})),
}));
jest.mock('@react-native-documents/picker', () => ({pick: jest.fn(async () => [])}));
jest.mock('../state/drafts', () => ({
  getDraft: () => '',
  loadDrafts: async () => ({}),
  mutateDrafts: async () => ({}),
  parseDraftKey: () => null,
  putDraft: (m: unknown) => m,
}));
jest.mock('../state/snippets', () => ({loadSnippets: async () => [], saveSnippets: async () => {}}));
jest.mock('../state/history', () => ({
  clearScopeHistory: (s: unknown) => s,
  emptyStore: () => ({scopes: {}, recent: []}),
  historyFor: () => [],
  loadHistory: async () => ({scopes: {}, recent: []}),
  pushHistory: (s: unknown) => s,
  removeHistory: (s: unknown) => s,
  saveHistory: async () => {},
}));
jest.mock('../native/haptics', () => ({
  Haptics: {tap: jest.fn(), select: jest.fn(), success: jest.fn(), warning: jest.fn()},
}));
jest.mock('../native/cameraPermission', () => ({cameraPermission: async () => true}));
jest.mock('../native/clipboardImage', () => ({
  clipboardImageUri: async () => null,
  releaseClipboardImage: jest.fn(),
}));
jest.mock('./ScanScreen', () => ({ScanScreen: () => null}));
jest.mock('../state/AppContext', () => ({
  useApp: () => ({
    t: require('../i18n').makeT('en'),
    pal: require('../ui/theme').paletteFor('light'),
    pair: jest.fn(),
    lang: 'en' as const,
  }),
}));

const flush = () => new Promise<void>(resolve => setTimeout(resolve, 0));

type JsonNode = {children?: (JsonNode | string)[]} | JsonNode[] | string | null;
function collectTexts(tree: renderer.ReactTestRenderer): string[] {
  const out: string[] = [];
  const walk = (n: JsonNode) => {
    if (n == null) return;
    if (Array.isArray(n)) {
      n.forEach(walk);
      return;
    }
    if (typeof n === 'string') {
      out.push(n);
      return;
    }
    (n.children ?? []).forEach(walk);
  };
  walk(tree.toJSON() as JsonNode);
  return out;
}

function relativeLuminance(hex: string): number {
  const raw = hex.replace('#', '');
  const nums = [0, 2, 4].map(i => parseInt(raw.slice(i, i + 2), 16) / 255);
  const lin = nums.map(c => (c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4)));
  return 0.2126 * lin[0] + 0.7152 * lin[1] + 0.0722 * lin[2];
}

function contrastRatio(hexA: string, hexB: string): number {
  const l1 = relativeLuminance(hexA);
  const l2 = relativeLuminance(hexB);
  const hi = Math.max(l1, l2);
  const lo = Math.min(l1, l2);
  return (hi + 0.05) / (lo + 0.05);
}

const sampleAgent: Agent = {
  pane_id: '%14',
  session: 'gtmux',
  window: '0',
  pane: '0',
  loc: 'gtmux:0.0',
  agent: 'Codex',
  icon: 'codex',
  status: 'idle',
  source: 'tmux',
  task: 'Audit UX',
  latest: false,
  activity: false,
};

test('SAW-001 Mobile command receipt retirement survives server clock skew and prepended history pages while stripping boxed and faint chrome', () => {
  const skewedTurn: TranscriptTurn = {
    session_id: 's1',
    prompt: 'Existing prompt',
    response: 'Existing reply',
    time: new Date(Date.now() + 30_000).toISOString(),
  };
  const priorKey = tailConversationalTurnKey([skewedTurn]);
  const receipt: ChatCommandReceipt = {
    id: 'rec-skew',
    command: '/model',
    output: '',
    interactive: true,
    status: 'done',
    at: Date.now(),
    completedAt: Date.now(),
    priorTailTurnKey: priorKey,
  };

  // 1. +30s server clock skew on existing tail turn does NOT retire receipt.
  expect(visibleCommandReceipts([receipt], [skewedTurn]).map(r => r.id)).toEqual(['rec-skew']);

  // 2. Prepending older history pages to turns while recentTurns holds the tail window does NOT retire receipt in ChatView.
  const olderHeld: TranscriptTurn[] = [
    {session_id: 's1', prompt: 'Earlier 1', response: 'Reply 1', time: '2026-12-01T00:00:00Z'},
    {session_id: 's1', prompt: 'Earlier 2', response: 'Reply 2', time: '2026-12-01T00:01:00Z'},
  ];
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <ChatView
        agent={sampleAgent}
        lines={[]}
        status="idle"
        fontSize={14}
        pal={paletteFor('light')}
        lang="en"
        turns={[...olderHeld, skewedTurn]}
        loading={false}
        commandReceipts={[receipt]}
        openLiveSeq={0}
        onOpenTerminal={() => {}}
      />,
    );
  });
  const renderedText = collectTexts(tree).join(' ');
  expect(renderedText).toContain('Opened live view');
  expect(renderedText).toContain('View Terminal');
  expect(renderedText).not.toContain('›');
  act(() => tree.unmount());

  // 3. New tail turn (even with -30s server clock skew) retires receipt immediately.
  const newerTail: TranscriptTurn = {
    session_id: 's1',
    prompt: 'New follow-up',
    response: '',
    time: new Date(Date.now() - 30_000).toISOString(),
  };
  expect(visibleCommandReceipts([receipt], [skewedTurn, newerTail])).toEqual([]);

  // 4. extractPaneCommandOutput strips SGR-faint placeholders, outer vertical box borders, and Auto/Plan/Safe mode lines.
  const cleanOut = extractPaneCommandOutput(
    '╭──────────╮\n│ >        │\n╰──────────╯\n',
    '╭──────────╮\n│ > /status │\n│ Context: 24% used │\n│ \x1b[2;90mAsk anything…\x1b[0m │\n│ > Auto mode: full │\n│ ❯        │\n╰──────────╯\n',
    '/status',
  );
  expect(cleanOut).toBe('Context: 24% used');
});

test('SAW-003 Mobile Composer routes direct typed catalog /command in Chat mode with destructive confirmation and GtmuxClient.sendResult extracts delivery.command', async () => {
  const origFetch = globalThis.fetch;
  try {
    globalThis.fetch = jest.fn(async () => ({
      ok: true,
      status: 200,
      headers: {get: () => null},
      json: async () => ({
        status: 'ok',
        text: 'after screen',
        delivery: {state: 'submitted', send_id: 'sid-1', command: '/status', output: 'Context 12%'},
      }),
    })) as unknown as typeof fetch;
    const client = new GtmuxClient('http://127.0.0.1:8765', 'tok');
    const res = await client.sendResult('%1', {text: '/status', enter: true, send_id: 'sid-1'});
    expect(res.ok).toBe(true);
    if (!res.ok) throw new Error('expected sendResult ok');
    expect(res.command).toBe('/status');
    expect(res.output).toBe('Context 12%');
  } finally {
    globalThis.fetch = origFetch;
  }

  const catalog: PaneCommandCatalog = {
    agent: 'codex',
    cwd: '/tmp/repo',
    skill_prefix: '$',
    commands: [
      {id: 'tui.status', kind: 'tui', slash: '/status', title: 'Status', description: 'Show status', source: 'builtin'},
      {id: 'tui.rename', kind: 'tui', slash: '/rename', title: 'Rename', description: 'Rename thread', input_hint: 'Title', source: 'builtin'},
      {id: 'control.exit', kind: 'control', action: 'exit', slash: '/exit', title: 'Exit', description: 'Quit CLI', requires_confirm: true, source: 'builtin'},
    ],
    skills: [],
  };

  const runCalls: CommandPayload[] = [];
  const sendCalls: SendPayload[] = [];
  const alertSpy = jest.spyOn(Alert, 'alert').mockImplementation(() => {});

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        enabled
        inputMode="chat"
        keyTarget="srv:%14"
        onLoadCommands={async () => catalog}
        onRunCommand={async p => {
          runCalls.push(p);
        }}
        onSend={p => sendCalls.push(p)}
      />,
    );
  });
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.keyboard}).props.onPress();
  });

  const input = () => tree.root.findByProps({testID: TestIds.composer.input});
  // Trigger catalog load by typing '/'.
  await act(async () => {
    input().props.onChangeText('/');
    await flush();
  });

  // 1. Direct typed '/rename clean-branch' in Chat mode calls onRunCommand with arguments='clean-branch'.
  await act(async () => {
    input().props.onChangeText('/rename clean-branch');
  });
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.send}).props.onPress();
    await flush();
  });
  expect(runCalls).toHaveLength(1);
  expect(runCalls[0].slash).toBe('/rename');
  expect(runCalls[0].arguments).toBe('clean-branch');

  // 2. Direct typed destructive '/exit' prompts Alert.alert and preserves input until confirmed.
  await act(async () => {
    input().props.onChangeText('/exit');
  });
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.send}).props.onPress();
    await flush();
  });
  expect(alertSpy).toHaveBeenCalledTimes(1);
  expect(runCalls).toHaveLength(1);
  expect(input().props.value).toBe('/exit');

  // 3. Terminal mode keeps direct '/status' on onSend({mode: 'terminal'}).
  await act(async () => {
    tree.update(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        enabled
        inputMode="terminal"
        keyTarget="srv:%14"
        onLoadCommands={async () => catalog}
        onRunCommand={async p => {
          runCalls.push(p);
        }}
        onSend={p => sendCalls.push(p)}
      />,
    );
  });
  await act(async () => {
    input().props.onChangeText('/status');
  });
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.send}).props.onPress();
    await flush();
  });
  expect(sendCalls).toHaveLength(1);
  expect(sendCalls[0]).toMatchObject({text: '/status', enter: true, mode: 'terminal'});

  alertSpy.mockRestore();
  act(() => tree.unmount());
});

test('SAW-005 Mobile redeemShareCodeAndSave preserves serverId and PairingScreen surfaces updated pairing copy and disabled accessibilityState', async () => {
  const origFetch = globalThis.fetch;
  const savedEntries: PairedMac[] = [];
  try {
    globalThis.fetch = jest.fn(async () => ({
      ok: true,
      status: 200,
      headers: {get: () => null},
      json: async () => ({token: 'redeemed-tok', scope: 'guest', serverId: 'srv-existing-42'}),
    })) as unknown as typeof fetch;
    await redeemShareCodeAndSave(
      {kind: 'guestCode', url: 'https://demo.trycloudflare.com', code: 'ABCD-EFGH', name: 'Studio'},
      'iPhone',
      async mac => {
        savedEntries.push(mac);
      },
    );
    expect(savedEntries).toHaveLength(1);
    expect(savedEntries[0].serverId).toBe('srv-existing-42');
    expect(savedEntries[0].token).toBe('redeemed-tok');
  } finally {
    globalThis.fetch = origFetch;
  }

  expect(makeT('en')('pairNeedToken')).toContain('8-character pairing code');
  expect(makeT('zh')('pairNeedToken')).toContain('请填写配对码');

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<PairingScreen />);
  });
  await act(async () => {
    tree.root.findByProps({testID: TestIds.pairing.getStarted}).props.onPress();
  });
  await act(async () => {
    tree.root.findByProps({testID: TestIds.pairing.manual}).props.onPress();
  });
  expect(collectTexts(tree).join(' ')).toContain('Server Address or Pairing Link');
  const connectBtn = tree.root.findByProps({testID: TestIds.pairing.connect});
  expect(connectBtn.props.accessibilityState).toMatchObject({disabled: true});
  act(() => tree.unmount());
});

test('SAW-006 Mobile Light theme accentInk/accentFill meet WCAG AA, UsageSheet uses SVG DisclosureChevron and resets modal sub-state, UsageComparison fixes ZH copy, and AgentRow speaks unread state', async () => {
  const light = paletteFor('light');
  expect(contrastRatio(light.accentInk, light.bg)).toBeGreaterThanOrEqual(4.5);
  expect(contrastRatio(light.accentInk, light.surface)).toBeGreaterThanOrEqual(4.5);
  expect(contrastRatio('#FFFFFF', light.accentFill)).toBeGreaterThanOrEqual(4.5);

  const nowSecs = Math.floor(Date.now() / 1000);
  const report: UsageReport = {
    sources: [
      {agent: 'claude', name: 'Claude Code', installed: true, tokens: true, account: 'quota'},
      {agent: 'codex', name: 'Codex', installed: true, tokens: true, account: 'quota'},
      {agent: 'agy', name: 'Antigravity', installed: true, tokens: true, account: 'unsupported'},
    ],
    limits: {
      at: nowSecs - 30,
      windows: [
        {
          agent: 'claude',
          agent_name: 'Claude Code',
          label: 'claude week',
          kind: 'week',
          pct_used: 40,
          reset_at: 'Dec 25',
          reset_unix: nowSecs + 4 * 86400,
          plan_type: 'max',
        },
      ],
    },
    sessions: [
      {agent: 'Claude Code', agent_key: 'claude', loc: 'app:0.0', tok: 45_000, rate: 120},
      {agent: 'Codex', agent_key: 'codex', loc: 'api:0.0', tok: 20_000, rate: 60},
      {agent: 'Claude Code', agent_key: 'claude', loc: 'web:0.0', tok: 12_000, rate: 10},
      {agent: 'Codex', agent_key: 'codex', loc: 'cli:0.0', tok: 8_000, rate: 5},
      {agent: 'Claude Code', agent_key: 'claude', loc: 'doc:0.0', tok: 5_000, rate: 0},
      {agent: 'Codex', agent_key: 'codex', loc: 'ops:0.0', tok: 3_000, rate: 0},
    ],
    types: [
      {agent_key: 'claude', sessions: 1, tok: 45_000, rate: 120},
      {agent_key: 'codex', sessions: 1, tok: 20_000, rate: 60},
    ],
    history: {
      today_out: 300_000,
      week_out: 700_000,
      by_agent: [
        {agent_key: 'claude', today_out: 240_000, week_out: 490_000},
        {agent_key: 'codex', today_out: 60_000, week_out: 210_000},
      ],
    },
  };

  let sheet!: renderer.ReactTestRenderer;
  act(() => {
    sheet = renderer.create(
      <UsageSheet visible usage={report} agents={[sampleAgent]} pal={light} lang="zh" onClose={() => {}} />,
    );
  });
  const zhText = collectTexts(sheet).join(' ');
  expect(zhText).not.toContain('⌃');
  expect(zhText).not.toContain('⌄');
  expect(zhText).toContain('日均 70k · 今日 3.4×');
  expect(zhText).not.toContain('今日 70k · 今日');
  expect(sheet.root.findAllByType(DisclosureChevron).length).toBeGreaterThan(0);

  // Open the agent picker disclosure, close the modal (visible=false), reopen (visible=true), and verify pickerOpen resets cleanly.
  const pickerBtn = sheet.root.findByProps({testID: 'usage-agent-picker-toggle'});
  act(() => pickerBtn.props.onPress());
  expect(sheet.root.findAllByProps({testID: 'usage-agent-picker-panel'}).length).toBeGreaterThan(0);
  act(() => {
    sheet.update(<UsageSheet visible={false} usage={report} agents={[sampleAgent]} pal={light} lang="zh" onClose={() => {}} />);
  });
  act(() => {
    sheet.update(<UsageSheet visible usage={report} agents={[sampleAgent]} pal={light} lang="zh" onClose={() => {}} />);
  });
  expect(sheet.root.findAllByProps({testID: 'usage-agent-picker-panel'})).toHaveLength(0);
  act(() => sheet.unmount());

  // AgentRow accessibilityLabel speaks unread / marked-unread status for screen readers.
  let row!: renderer.ReactTestRenderer;
  act(() => {
    row = renderer.create(
      <AgentRow
        agent={{...sampleAgent, needs_review: true, review_source: 'manual'}}
        pal={light}
        lang="en"
        showReview
        onPress={() => {}}
      />,
    );
  });
  const pressables = row.root.findAll(n => typeof n.props.accessibilityLabel === 'string');
  expect(pressables.map(p => String(p.props.accessibilityLabel)).join(' | ')).toMatch(/Marked unread|Unread/i);
  act(() => row.unmount());
});
