import React from 'react';
import {Alert} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {Composer} from './Composer';
import {filterInlineSlashItems, parseInlineSlashTrigger} from './slashPopover';
import {paletteFor} from './theme';
import {TestIds} from '../constants/testIds';
import type {CommandPayload, PaneCommandCatalog, SendPayload} from '../api/client';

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
jest.mock('../native/haptics', () => ({Haptics: {tap: jest.fn(), success: jest.fn(), warning: jest.fn()}}));
jest.mock('../native/cameraPermission', () => ({cameraPermission: async () => true}));
jest.mock('../native/clipboardImage', () => ({clipboardImageUri: async () => null, releaseClipboardImage: jest.fn()}));

const flush = () => new Promise<void>(resolve => setTimeout(resolve, 0));

const sampleCatalog: PaneCommandCatalog = {
  agent: 'codex',
  cwd: '/tmp/repo',
  skill_prefix: '$',
  commands: [
    {
      id: 'control.clear',
      kind: 'control',
      action: 'clear',
      slash: '/new',
      title: 'New conversation',
      description: 'Start fresh',
      source: 'builtin',
    },
    {
      id: 'control.exit',
      kind: 'control',
      action: 'exit',
      slash: '/exit',
      title: 'Exit agent',
      description: 'Close agent CLI',
      requires_confirm: true,
      source: 'builtin',
    },
  ],
  skills: [
    {
      slug: 'openspec-propose',
      name: 'openspec-propose',
      description: 'Propose change',
      argument_hint: '<change-id>',
      source: 'project',
    },
    {
      slug: 'code-review',
      name: 'code-review',
      description: 'Review diff',
      source: 'user',
    },
  ],
};

test('PCS-006 Composer CommandPaletteSheet confirms /exit, supports removable multi-skill chips, and propagates terminal mode', async () => {
  const alertSpy = jest.spyOn(Alert, 'alert').mockImplementation((_t, _m, buttons) => {
    const confirmBtn = buttons?.find(b => b.style === 'destructive');
    confirmBtn?.onPress?.();
  });

  const sent: SendPayload[] = [];
  const commands: CommandPayload[] = [];
  const loadCommands = jest.fn(async () => sampleCatalog);

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        demo
        inputMode="terminal"
        onSend={p => sent.push(p)}
        onLoadCommands={loadCommands}
        onRunCommand={c => {
          commands.push(c);
        }}
      />,
    );
    await flush();
  });

  // 1. Expand input row, open palette via circular `/` button beside `+`, and press `/exit` -> confirms then runs.
  const kbdBtn = tree.root.findByProps({testID: TestIds.composer.keyboard});
  await act(async () => {
    kbdBtn.props.onPress();
    await flush();
  });
  const cmdBtn = tree.root.findByProps({testID: 'composer-commands'});
  await act(async () => {
    cmdBtn.props.onPress();
    await flush();
  });
  expect(loadCommands).toHaveBeenCalledTimes(1);

  const exitItem = tree.root.findByProps({testID: 'command-item-exit'});
  await act(async () => {
    exitItem.props.onPress();
    await flush();
  });
  expect(alertSpy).toHaveBeenCalled();
  expect(commands).toHaveLength(1);
  expect(commands[0].action).toBe('exit');
  expect(commands[0].slash).toBe('/exit');

  // 2. Type `$` in the already-open input -> slash hint opens Skills tab; attach two skills, remove one, send with prompt.
  const input = tree.root.findByProps({testID: TestIds.composer.input});
  await act(async () => {
    input.props.onChangeText('$');
    await flush();
  });
  const slashHint = tree.root.findByProps({testID: 'composer-slash-hint'});
  await act(async () => {
    slashHint.props.onPress();
    await flush();
  });

  await act(async () => {
    tree.root.findByProps({testID: 'skill-item-openspec-propose'}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'composer-commands', accessibilityRole: 'button'}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'command-palette-tab-skills'}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'skill-item-code-review'}).props.onPress();
    await flush();
  });

  // Both chips exist; remove `code-review`, type prompt, send via onRunCommand.
  expect(tree.root.findByProps({testID: 'skill-chip-openspec-propose'})).toBeTruthy();
  expect(tree.root.findByProps({testID: 'skill-chip-code-review'})).toBeTruthy();
  await act(async () => {
    tree.root.findByProps({testID: 'skill-chip-remove-code-review'}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.input}).props.onChangeText('draft change');
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.send}).props.onPress();
    await flush();
  });
  expect(commands).toHaveLength(2);
  expect(commands[1].kind).toBe('skill');
  expect(commands[1].skills).toEqual(['openspec-propose']);
  expect(commands[1].prompt).toBe('draft change');

  // 3. In terminal mode, sending `/status` passes mode: 'terminal' to onSend.
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.input}).props.onChangeText('/status');
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.send}).props.onPress();
    await flush();
  });
  expect(sent).toHaveLength(1);
  expect(sent[0].text).toBe('/status');
  expect(sent[0].mode).toBe('terminal');

  alertSpy.mockRestore();
});

test('SDF-002 CommandPaletteSheet expands and collapses long skill descriptions in place without selecting or closing', async () => {
  const longDesc =
    '审查 Markdown 测试用例的标题、前置条件、测试步骤和预期结果质量，按固定 Markdown 报告结构输出结果。' +
    '支持通过 git diff 自动定位变更的用例文件并批量评审，并逐条核查边界条件与可重复执行性。' +
    '当用户提到用例评审或提供本地用例 .md 文件要求审查时使用。';
  const catalogWithLongSkill: PaneCommandCatalog = {
    ...sampleCatalog,
    skills: [
      {
        slug: 'testcase-review',
        name: 'testcase-review',
        description: longDesc,
        source: 'user',
      },
      ...sampleCatalog.skills,
    ],
  };

  const commands: CommandPayload[] = [];
  const loadCommands = jest.fn(async () => catalogWithLongSkill);

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <Composer
        pal={paletteFor('light')}
        lang="zh"
        demo
        onSend={() => {}}
        onLoadCommands={loadCommands}
        onRunCommand={c => {
          commands.push(c);
        }}
      />,
    );
    await flush();
  });

  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.keyboard}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'composer-commands'}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'command-palette-tab-skills'}).props.onPress();
    await flush();
  });

  // Collapsed by default: description clamped to 3 lines and expand toggle is visible.
  const descBefore = tree.root.findByProps({testID: 'skill-desc-testcase-review'});
  expect(descBefore.props.numberOfLines).toBe(3);
  expect(descBefore.props.children).toBe(longDesc);
  const toggleBtn = tree.root.findByProps({testID: 'skill-expand-testcase-review'});
  expect(toggleBtn.props.accessibilityState).toEqual({expanded: false});

  // Short skill does not render a redundant expand toggle.
  expect(tree.root.findAllByProps({testID: 'skill-expand-code-review'})).toHaveLength(0);

  // Expanding removes numberOfLines while keeping the sheet open and attaching no chip.
  await act(async () => {
    toggleBtn.props.onPress();
    await flush();
  });
  expect(tree.root.findByProps({testID: 'skill-desc-testcase-review'}).props.numberOfLines).toBeUndefined();
  expect(tree.root.findByProps({testID: 'skill-expand-testcase-review'}).props.accessibilityState).toEqual({expanded: true});
  expect(tree.root.findAllByProps({testID: 'skill-chip-testcase-review'})).toHaveLength(0);

  // Collapsing restores 3-line clamping.
  await act(async () => {
    tree.root.findByProps({testID: 'skill-expand-testcase-review'}).props.onPress();
    await flush();
  });
  expect(tree.root.findByProps({testID: 'skill-desc-testcase-review'}).props.numberOfLines).toBe(3);

  // Selecting the card still attaches the skill chip cleanly.
  await act(async () => {
    tree.root.findByProps({testID: 'skill-item-testcase-review'}).props.onPress();
    await flush();
  });
  expect(tree.root.findByProps({testID: 'skill-chip-testcase-review'})).toBeTruthy();
  expect(commands).toHaveLength(0);
});

test('CSI-001 Composer keeps keyboard bar free of / Cmd and mounts circular / icon beside + in input row', async () => {
  const loadCommands = jest.fn(async () => sampleCatalog);
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        demo
        onSend={() => {}}
        onLoadCommands={loadCommands}
        onRunCommand={() => {}}
      />,
    );
    await flush();
  });

  // Resting keyboard bar must not render / Cmd or composer-commands.
  expect(tree.root.findAllByProps({testID: 'composer-commands'})).toHaveLength(0);

  // Expanding the input row mounts composer-commands right beside + with updated placeholder.
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.keyboard}).props.onPress();
    await flush();
  });
  expect(tree.root.findByProps({testID: 'composer-commands'})).toBeTruthy();
  expect(tree.root.findByProps({testID: TestIds.composer.input}).props.placeholder).toBe('Message or /…');
});

test('PHH-001 Composer resets command palette, catalog, and skill chips on keyTarget switch and drops stale in-flight catalog loads', async () => {
  const paneBCatalog: PaneCommandCatalog = {
    agent: 'claude',
    cwd: '/tmp/other',
    skill_prefix: '/',
    commands: [
      {
        id: 'builtin.rename',
        kind: 'command',
        slash: '/rename',
        title: 'Rename conversation',
        description: 'Rename the active Claude conversation',
        source: 'builtin',
      },
    ],
    skills: [],
  };
  let resolvePaneA!: (cat: PaneCommandCatalog) => void;
  const loadA = jest.fn(
    () =>
      new Promise<PaneCommandCatalog>(resolve => {
        resolvePaneA = resolve;
      }),
  );
  const loadB = jest.fn(async () => paneBCatalog);
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        demo
        keyTarget="srv-a:%1"
        onSend={() => {}}
        onLoadCommands={loadA}
        onRunCommand={() => {}}
      />,
    );
    await flush();
  });

  // Expand input row, open palette on pane A, attach a skill chip once pane A loads, then trigger a second slow load.
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.keyboard}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'composer-commands'}).props.onPress();
    await flush();
  });
  await act(async () => {
    resolvePaneA(sampleCatalog);
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'command-palette-tab-skills'}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'skill-item-code-review'}).props.onPress();
    await flush();
  });
  expect(tree.root.findByProps({testID: 'skill-chip-code-review'})).toBeTruthy();

  // Trigger another slow load on pane A while palette is open, then switch keyTarget to pane B before it settles.
  let resolveSlowA!: (cat: PaneCommandCatalog) => void;
  const slowLoadA = jest.fn(
    () =>
      new Promise<PaneCommandCatalog>(resolve => {
        resolveSlowA = resolve;
      }),
  );
  await act(async () => {
    tree.update(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        demo
        keyTarget="srv-a:%1"
        onSend={() => {}}
        onLoadCommands={slowLoadA}
        onRunCommand={() => {}}
      />,
    );
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'composer-commands'}).props.onPress();
    await flush();
  });

  // Switching to pane B closes palette, clears pane A's skill chip, and ignores pane A's late response.
  await act(async () => {
    tree.update(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        demo
        keyTarget="srv-b:%2"
        onSend={() => {}}
        onLoadCommands={loadB}
        onRunCommand={() => {}}
      />,
    );
    await flush();
  });
  expect(tree.root.findAllByProps({testID: 'skill-chip-code-review'})).toHaveLength(0);
  await act(async () => {
    resolveSlowA(sampleCatalog);
    await flush();
  });

  // Opening palette on pane B shows pane B's catalog (/rename), never pane A's stale /new (clear).
  await act(async () => {
    tree.root.findByProps({testID: 'composer-commands'}).props.onPress();
    await flush();
  });
  expect(tree.root.findByProps({testID: 'command-item-rename'})).toBeTruthy();
  expect(tree.root.findAllByProps({testID: 'command-item-clear'})).toHaveLength(0);
});

test('PHH-001 Composer handles failed command catalog loads with retry without unhandled rejection', async () => {
  let attempt = 0;
  const loadCommands = jest.fn(async () => {
    attempt += 1;
    if (attempt === 1) throw new Error('network offline');
    return sampleCatalog;
  });
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        demo
        keyTarget="srv-a:%1"
        onSend={() => {}}
        onLoadCommands={loadCommands}
        onRunCommand={() => {}}
      />,
    );
    await flush();
  });

  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.keyboard}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'composer-commands'}).props.onPress();
    await flush();
  });
  expect(tree.root.findByProps({testID: 'command-palette-error'})).toBeTruthy();

  await act(async () => {
    tree.root.findByProps({testID: 'command-palette-retry'}).props.onPress();
    await flush();
  });
  expect(tree.root.findAllByProps({testID: 'command-palette-error'})).toHaveLength(0);
  expect(tree.root.findByProps({testID: 'command-item-clear'})).toBeTruthy();
});

test('CSP-002 Composer stages argument/prompt commands as removable chips and sends typed text as arguments', async () => {
  const catalog: PaneCommandCatalog = {
    agent: 'agy',
    cwd: '/tmp/work',
    skill_prefix: '/',
    commands: [
      {
        id: 'tui.boost',
        kind: 'tui',
        slash: '/boost',
        title: 'Boost mode',
        title_zh: '深度模式',
        description: 'Deep thinking and verification',
        input_hint: 'Task for deep thinking…',
        input_hint_zh: '输入深度规划任务…',
        interactive_tui: true,
        source: 'builtin',
      },
      {
        id: 'custom.project.deploy',
        kind: 'custom',
        slash: '/deploy',
        title: '/deploy',
        description: 'Deploy build',
        source: 'project',
      },
      {
        id: 'tui.status',
        kind: 'tui',
        slash: '/status',
        title: 'Session status',
        description: 'Show status',
        interactive_tui: true,
        source: 'builtin',
      },
    ],
    skills: [],
  };

  const sent: SendPayload[] = [];
  const commands: CommandPayload[] = [];
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        demo
        keyTarget="srv-a:%1"
        onSend={p => sent.push(p)}
        onLoadCommands={async () => catalog}
        onRunCommand={c => {
          commands.push(c);
        }}
      />,
    );
    await flush();
  });

  // Expand composer and select /boost: must stage chip instead of firing immediately.
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.keyboard}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'composer-commands'}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'command-item-boost'}).props.onPress();
    await flush();
  });
  expect(commands).toHaveLength(0);
  expect(tree.root.findByProps({testID: 'command-chip-boost'})).toBeTruthy();
  expect(tree.root.findByProps({testID: TestIds.composer.input}).props.placeholder).toBe('Task for deep thinking…');

  // Type prompt text and press Send: invokes onRunCommand with slash=/boost and arguments=typed text, never plain onSend.
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.input}).props.onChangeText('optimize startup time');
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.send}).props.onPress();
    await flush();
  });
  expect(sent).toHaveLength(0);
  expect(commands).toHaveLength(1);
  expect(commands[0].slash).toBe('/boost');
  expect(commands[0].arguments).toBe('optimize startup time');
  expect(tree.root.findAllByProps({testID: 'command-chip-boost'})).toHaveLength(0);

  // Select custom /deploy (no input_hint) -> stages chip, bare Send submits /deploy with undefined arguments.
  await act(async () => {
    tree.root.findByProps({testID: 'composer-commands'}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'command-item-deploy'}).props.onPress();
    await flush();
  });
  expect(commands).toHaveLength(1);
  expect(tree.root.findByProps({testID: 'command-chip-deploy'})).toBeTruthy();
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.send}).props.onPress();
    await flush();
  });
  expect(commands).toHaveLength(2);
  expect(commands[1].slash).toBe('/deploy');
  expect(commands[1].arguments).toBeUndefined();

  // Stage /boost then switch pane (keyTarget) -> chip clears cleanly.
  await act(async () => {
    tree.root.findByProps({testID: 'composer-commands'}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'command-item-boost'}).props.onPress();
    await flush();
  });
  expect(tree.root.findByProps({testID: 'command-chip-boost'})).toBeTruthy();
  await act(async () => {
    tree.update(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        demo
        keyTarget="srv-a:%2"
        onSend={p => sent.push(p)}
        onLoadCommands={async () => catalog}
        onRunCommand={c => {
          commands.push(c);
        }}
      />,
    );
    await flush();
  });
  expect(tree.root.findAllByProps({testID: 'command-chip-boost'})).toHaveLength(0);

  // Zero-arg command (/status) still executes immediately.
  await act(async () => {
    tree.root.findByProps({testID: 'composer-commands'}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'command-item-status'}).props.onPress();
    await flush();
  });
  expect(commands).toHaveLength(3);
  expect(commands[2].slash).toBe('/status');
});

test('ISP-001 parseInlineSlashTrigger and filterInlineSlashItems handle single-token queries and ignore spaces, multiline text, and staged commands', () => {
  expect(parseInlineSlashTrigger('/')).toEqual({mode: 'slash', query: '', raw: '/'});
  expect(parseInlineSlashTrigger('/Com')).toEqual({mode: 'slash', query: 'com', raw: '/Com'});
  expect(parseInlineSlashTrigger('$open')).toEqual({mode: 'skills', query: 'open', raw: '$open'});
  expect(parseInlineSlashTrigger('/compact extra args')).toBeNull();
  expect(parseInlineSlashTrigger('/new\nline2')).toBeNull();
  expect(parseInlineSlashTrigger('hello /world')).toBeNull();
  expect(parseInlineSlashTrigger('/new', true)).toBeNull();

  const slashAll = filterInlineSlashItems(sampleCatalog, {mode: 'slash', query: '', raw: '/'});
  expect(slashAll.items.map(i => (i.type === 'command' ? i.cmd.slash : i.skill.slug))).toEqual([
    '/new',
    '/exit',
    'openspec-propose',
    'code-review',
  ]);

  const skillOnly = filterInlineSlashItems(sampleCatalog, {mode: 'skills', query: 'open', raw: '$open'});
  expect(skillOnly.items).toHaveLength(1);
  expect(skillOnly.items[0].type).toBe('skill');
  if (skillOnly.items[0].type === 'skill') {
    expect(skillOnly.items[0].skill.slug).toBe('openspec-propose');
    expect(skillOnly.items[0].prefix).toBe('$');
  }
});

test('ISP-003 Mobile Composer inline popover filters / and $ queries, confirms destructive commands, attaches skill chips, and opens full sheet from footer', async () => {
  const alertSpy = jest.spyOn(Alert, 'alert').mockImplementation((_t, _m, buttons) => {
    const confirmBtn = buttons?.find(b => b.style === 'destructive');
    confirmBtn?.onPress?.();
  });

  const commands: CommandPayload[] = [];
  const loadCommands = jest.fn(async () => sampleCatalog);

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <Composer
        pal={paletteFor('dark')}
        lang="zh"
        demo
        onSend={() => {}}
        onLoadCommands={loadCommands}
        onRunCommand={c => {
          commands.push(c);
        }}
      />,
    );
    await flush();
  });

  // Expand input row and type `/ex` -> lazily loads catalog once, filters inline to `/exit`, tapping confirms via Alert and clears `/ex`.
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.keyboard}).props.onPress();
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.input}).props.onChangeText('/ex');
    await flush();
    await flush();
  });
  expect(loadCommands).toHaveBeenCalledTimes(1);
  expect(tree.root.findByProps({testID: 'composer-slash-popover'})).toBeTruthy();
  expect(tree.root.findAllByProps({testID: 'inline-command-item-clear'})).toHaveLength(0);
  const inlineExit = tree.root.findByProps({testID: 'inline-command-item-exit'});
  await act(async () => {
    inlineExit.props.onPress();
    await flush();
  });
  expect(alertSpy).toHaveBeenCalledTimes(1);
  expect(commands).toHaveLength(1);
  expect(commands[0].slash).toBe('/exit');
  expect(tree.root.findByProps({testID: TestIds.composer.input}).props.value).toBe('');

  // Type `$open` -> filters inline skills only, tapping attaches removable chip without premature send and clears `$open`.
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.input}).props.onChangeText('$open');
    await flush();
  });
  const inlineSkill = tree.root.findByProps({testID: 'inline-skill-item-openspec-propose'});
  await act(async () => {
    inlineSkill.props.onPress();
    await flush();
  });
  expect(commands).toHaveLength(1);
  expect(tree.root.findByProps({testID: 'skill-chip-openspec-propose'})).toBeTruthy();
  expect(tree.root.findByProps({testID: TestIds.composer.input}).props.value).toBe('');

  // Footer button (`composer-slash-hint`) still opens the full CommandPaletteSheet.
  await act(async () => {
    tree.root.findByProps({testID: TestIds.composer.input}).props.onChangeText('/');
    await flush();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'composer-slash-hint'}).props.onPress();
    await flush();
  });
  expect(tree.root.findByProps({testID: 'command-item-clear'})).toBeTruthy();

  alertSpy.mockRestore();
});
