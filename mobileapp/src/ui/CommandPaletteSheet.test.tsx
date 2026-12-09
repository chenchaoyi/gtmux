import React from 'react';
import {Text, TextInput} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {CommandPaletteSheet} from './CommandPaletteSheet';
import {paletteFor} from './theme';
import type {PaneCommandCatalog} from '../api/client';

const catalog: PaneCommandCatalog = {
  agent: 'agy',
  skill_prefix: '/',
  commands: [
    {
      id: 'control.clear',
      kind: 'control',
      action: 'clear',
      slash: '/clear',
      title: 'New / Clear conversation',
      description: 'Start a fresh conversation',
      source: 'builtin',
    },
    {
      id: 'tui.rename',
      kind: 'tui',
      slash: '/rename',
      title: 'Rename conversation',
      title_zh: '重命名对话',
      description: 'Rename the current Antigravity conversation',
      input_hint: 'New conversation name…',
      interactive_tui: true,
      source: 'builtin',
    },
  ],
  skills: [],
};

test('CHO-001 CommandPaletteSheet offers direct Run for custom /command [args]', () => {
  const onSelectCommand = jest.fn();
  const onClose = jest.fn();
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <CommandPaletteSheet
        visible
        catalog={catalog}
        loading={false}
        pal={paletteFor('dark')}
        lang="en"
        onClose={onClose}
        onSelectCommand={onSelectCommand}
        onSelectSkill={jest.fn()}
      />,
    );
  });

  // Typing exact built-in slash does not show a duplicate custom run row.
  act(() => {
    tree.root.findByType(TextInput).props.onChangeText('/rename');
  });
  expect(tree.root.findAllByProps({testID: 'command-item-custom-run'})).toHaveLength(0);

  // Typing /rename with arguments shows direct Run card and passes parsed args.
  act(() => {
    tree.root.findByType(TextInput).props.onChangeText('/rename Release v1.0.244');
  });
  const customBtn = tree.root.findByProps({testID: 'command-item-custom-run'});
  const label = customBtn.findAllByType(Text).map(n => n.props.children).join(' ');
  expect(label).toContain('/rename Release v1.0.244');
  act(() => {
    customBtn.props.onPress();
  });
  expect(onClose).toHaveBeenCalledTimes(1);
  expect(onSelectCommand).toHaveBeenCalledWith(
    expect.objectContaining({kind: 'command', slash: '/rename', arguments: 'Release v1.0.244'}),
  );

  // Unknown custom slash command also runs cleanly instead of showing a dead-end empty state.
  act(() => {
    tree.root.findByType(TextInput).props.onChangeText('/custom-check --strict');
  });
  act(() => {
    tree.root.findByProps({testID: 'command-item-custom-run'}).props.onPress();
  });
  expect(onSelectCommand).toHaveBeenLastCalledWith(
    expect.objectContaining({kind: 'command', slash: '/custom-check', arguments: '--strict'}),
  );

  act(() => tree.unmount());
});

test('PHH-001 CommandPaletteSheet shows retryable error while keeping custom /command Run available', () => {
  const onClose = jest.fn();
  const onSelectCommand = jest.fn();
  const onRetry = jest.fn();
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <CommandPaletteSheet
        visible
        initialTab="commands"
        catalog={null}
        loading={false}
        error="Could not load commands. Try again."
        onRetry={onRetry}
        pal={paletteFor('dark')}
        lang="en"
        onClose={onClose}
        onSelectCommand={onSelectCommand}
        onSelectSkill={() => {}}
      />,
    );
  });

  expect(tree.root.findByProps({testID: 'command-palette-error'})).toBeTruthy();
  act(() => {
    tree.root.findByProps({testID: 'command-palette-retry'}).props.onPress();
  });
  expect(onRetry).toHaveBeenCalledTimes(1);

  // Even when catalog loading failed, users can still run an explicit custom /command.
  act(() => {
    tree.root.findByType(TextInput).props.onChangeText('/rename Offline Fix');
  });
  act(() => {
    tree.root.findByProps({testID: 'command-item-custom-run'}).props.onPress();
  });
  expect(onSelectCommand).toHaveBeenCalledWith(
    expect.objectContaining({kind: 'command', slash: '/rename', arguments: 'Offline Fix'}),
  );

  act(() => tree.unmount());
});
