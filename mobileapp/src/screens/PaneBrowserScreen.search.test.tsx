import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {TextInput} from 'react-native';
import {PaneBrowserView} from './PaneBrowserScreen';
import {useApp} from '../state/AppContext';
import {useAgents, useAgentsOptional} from '../state/AgentsContext';
import {useWorkspace} from '../state/WorkspaceContext';
import {paletteFor} from '../ui/theme';
import AsyncStorage from '@react-native-async-storage/async-storage';
import {TestIds} from '../constants/testIds';
import {PaneRow} from '../api/types';

jest.mock('../state/AppContext', () => ({useApp: jest.fn()}));
jest.mock('../state/AgentsContext', () => ({useAgents: jest.fn(), useAgentsOptional: jest.fn()}));
jest.mock('../state/WorkspaceContext', () => ({useWorkspace: jest.fn()}));

jest.setTimeout(20_000);

const rows: PaneRow[] = [
  {pane_id: '%11', session: 'work', loc: 'work:0.0', window: '0', pane: '0', command: 'claude', tier: 'agent'},
  {pane_id: '%12', session: 'work', loc: 'work:0.1', window: '0', pane: '1', command: 'vim', tier: 'plain'},
];

test('WMU-004 PaneBrowserView reveals matching panes inside collapsed sessions while searching and restores fold on clear', async () => {
  (AsyncStorage.getItem as jest.Mock).mockResolvedValue(null);
  const context = {isGuest: false, agents: [], client: {panes: jest.fn().mockResolvedValue(rows)}};
  (useAgents as jest.Mock).mockReturnValue(context);
  (useAgentsOptional as jest.Mock).mockReturnValue(context);
  (useApp as jest.Mock).mockReturnValue({pal: paletteFor('dark'), lang: 'en', mac: {name: 'Mac'}});
  (useWorkspace as jest.Mock).mockReturnValue({select: jest.fn()});

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<PaneBrowserView layout="compact" />);
  });
  try {
    // Collapse the session first.
    act(() => tree.root.findByProps({testID: `${TestIds.panes.section}-work`}).props.onPress());
    expect(tree.root.findAllByProps({testID: `${TestIds.panes.row}-%12`})).toHaveLength(0);

    // Search for a pane inside the collapsed session -> must auto-reveal matching row.
    act(() => tree.root.findByType(TextInput).props.onChangeText('vim'));
    expect(tree.root.findAllByProps({testID: `${TestIds.panes.row}-%12`}).length).toBeGreaterThan(0);

    // Clear the search query -> saved collapsed state is preserved.
    act(() => tree.root.findByType(TextInput).props.onChangeText(''));
    expect(tree.root.findAllByProps({testID: `${TestIds.panes.row}-%12`})).toHaveLength(0);
  } finally {
    act(() => tree?.unmount());
    jest.clearAllMocks();
  }
});
