import React from 'react';
import {Alert} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {TraceReader} from './TraceModal';
import {AnchoredMenu} from '../ui/AnchoredMenu';
import {MarkdownView} from '../ui/MarkdownView';
import {readingColors} from '../ui/ReadingPalette';
import {paletteFor} from '../ui/theme';
import {toAgent} from '../api/types';
import {nativeDocumentPreview} from '../documents/nativePreview';

jest.mock('../documents/nativePreview', () => ({
  nativeDocumentPreview: {
    open: jest.fn(),
  },
}));

let tree: renderer.ReactTestRenderer | undefined;

beforeEach(() => {
  jest.clearAllMocks();
});

afterEach(() => {
  if (tree) {
    act(() => tree!.unmount());
    tree = undefined;
  }
  jest.restoreAllMocks();
});

test('SPP-006 Mobile Trace renders overview minimap, splits FilterMenu into sections, fixes light link color and file preview appearance/copy-path, and jumps to chat turn', async () => {
  const light = paletteFor('light');
  const agent = toAgent({
    pane_id: '%1',
    source: 'tmux',
    agent: 'Claude Code',
    session_id: 's2',
    home_id: 'home-a',
    status: 'idle',
  });
  const turns = [
    {
      record_id: 'rec-1',
      turn_ordinal: 1,
      session_id: 's1',
      agent: 'claude',
      prompt: 'first question [doc](/tmp/a.md)',
      response: 'first answer',
      time: '2026-12-01T10:00:00Z',
    },
    {
      record_id: 'rec-2',
      turn_ordinal: 2,
      session_id: 's2',
      agent: 'claude',
      prompt: 'second question',
      response: 'second answer',
      time: '2026-12-01T10:05:00Z',
    },
  ];
  const client = {
    documentRequest: jest.fn().mockReturnValue({
      resolveURL: 'https://mac/api/document',
      headers: {},
      reference: '/tmp/a.md',
      session_id: 's1',
      home_id: 'home-a',
      name: 'a.md',
      lang: 'en',
    }),
  } as any;
  const onJumpToTurn = jest.fn();

  act(() => {
    tree = renderer.create(
      <TraceReader
        visible
        agent={agent}
        client={client}
        turns={turns}
        loading={false}
        pal={light}
        lang="en"
        onClose={() => {}}
        onJumpToTurn={onJumpToTurn}
      />,
    );
  });

  // 1. Overview minimap renders when >= 2 events exist.
  const overviewBar = tree!.root.findByProps({testID: 'trace-overview'});
  expect(overviewBar).toBeTruthy();

  // 2. FilterMenu splits Record type and Session into 2 labeled sections when multiple sessions exist.
  const filterMenu = tree!.root.findByType(AnchoredMenu);
  expect(filterMenu.props.sections).toHaveLength(2);
  expect(filterMenu.props.sectionLabels).toEqual(['Record type', 'Session']);

  // 3. Expand first turn and select its user event.
  const turnRows = tree!.root.findAll(
    n => typeof n.props?.testID === 'string' && n.props.testID.startsWith('trace-turn-'),
  );
  expect(turnRows.length).toBeGreaterThan(0);
  act(() => turnRows[0].props.onPress());

  const recordRows = tree!.root.findAll(
    n => typeof n.props?.testID === 'string' && n.props.testID.startsWith('trace-record-'),
  );
  expect(recordRows.length).toBeGreaterThan(0);
  act(() => recordRows[0].props.onPress());

  // 4. Light-mode link color uses readingColors(light).link (not bright cyan BRAND).
  const md = tree!.root.findByType(MarkdownView);
  expect(md.props.colors.link).toBe(readingColors(light).link);

  // 5. Opening a file passes light appearance and on failure offers Copy path.
  const alertSpy = jest.spyOn(Alert, 'alert').mockImplementation(() => {});
  (nativeDocumentPreview.open as jest.Mock).mockRejectedValueOnce(new Error('fail'));
  await act(async () => {
    await md.props.openFile('/tmp/a.md');
  });
  expect(nativeDocumentPreview.open).toHaveBeenCalledWith(
    expect.objectContaining({appearance: 'light'}),
  );
  expect(alertSpy).toHaveBeenCalledTimes(1);
  const alertButtons = alertSpy.mock.calls[0][2] as Array<{text?: string}>;
  expect(alertButtons.some(b => b.text === 'Copy path')).toBe(true);

  // 6. Jump to chat button invokes onJumpToTurn with the chosen turn's metadata.
  const jumpBtn = tree!.root.findByProps({testID: 'trace-jump-chat'});
  act(() => jumpBtn.props.onPress());
  expect(onJumpToTurn).toHaveBeenCalledWith(
    expect.objectContaining({
      recordId: 'rec-1',
      turnOrdinal: 1,
      sourceIndex: 0,
    }),
  );
});
