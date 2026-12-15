import React from 'react';
import {AccessibilityInfo} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {NavigationContext} from '@react-navigation/native';
import {useAgents, useAgentsOptional} from '../state/AgentsContext';
import {useApp} from '../state/AppContext';
import {toAgent} from '../api/types';
import {makeT} from '../i18n';
import {paletteFor, sections} from '../ui/theme';
import {buildRowSheet} from '../ui/rowSheetModel';
import {TestIds} from '../constants/testIds';
import {RadarPanel} from './RadarPanel';
import {DetailView} from './DetailScreen';

jest.mock('../state/AgentsContext', () => ({useAgents: jest.fn(), useAgentsOptional: jest.fn()}));
jest.mock('../state/AppContext', () => ({useApp: jest.fn()}));
jest.mock('../state/WorkspaceContext', () => ({useWorkspace: () => ({select: jest.fn(), mode: 'compact'})}));
jest.mock('../ui/HQDisc', () => ({HQDisc: () => null, DISC_CLEARANCE: 0}));
jest.mock('../ui/HQCard', () => ({HQCard: () => null}));

describe('Mobile session review flag (iPhone, iPad, Android)', () => {
  let tree: renderer.ReactTestRenderer | undefined;

  beforeEach(() => {
    jest.useFakeTimers();
    jest.spyOn(AccessibilityInfo, 'isReduceMotionEnabled').mockResolvedValue(true);
  });

  afterEach(async () => {
    if (tree) {
      await act(async () => {
        tree?.unmount();
      });
      tree = undefined;
    }
    jest.useRealTimers();
    jest.restoreAllMocks();
  });

  test('sections() places Needs review between Waiting and Working with no duplicates and hides for guests', () => {
    const waiting = toAgent({pane_id: '%1', session: 'wait', agent: 'Claude Code', status: 'waiting', task: 'approve', needs_review: true, review_source: 'manual', review_at: 500});
    const working = toAgent({pane_id: '%2', session: 'work', agent: 'Codex', status: 'working', task: 'build', needs_review: true, review_source: 'manual', review_at: 400});
    const revOld = toAgent({pane_id: '%3', session: 'old', agent: 'Claude Code', status: 'idle', task: 'older', needs_review: true, review_source: 'auto', review_at: 100});
    const revNew = toAgent({pane_id: '%4', session: 'new', agent: 'Codex', status: 'idle', task: 'newer', needs_review: true, review_source: 'manual', review_at: 300});
    const plainIdle = toAgent({pane_id: '%5', session: 'plain', agent: 'Gemini', status: 'idle', task: 'read'});

    const ownerSecs = sections([waiting, working, revOld, revNew, plainIdle], {owner: true});
    expect(ownerSecs.map(s => s.status)).toEqual(['waiting', 'working', 'idle']);
    expect(ownerSecs[2].agents.map(a => a.pane_id)).toEqual(['%4', '%3', '%5']);

    // Read-only idle fleet stays in Idle with no extra sections.
    const noRev = sections([waiting, working, plainIdle], {owner: true});
    expect(noRev.map(s => s.status)).toEqual(['waiting', 'working', 'idle']);

    // Guest mode keeps pure status sections and never exposes review ordering.
    const guestSecs = sections([waiting, working, revOld, revNew, plainIdle], {owner: false});
    expect(guestSecs.map(s => s.status)).toEqual(['waiting', 'working', 'idle']);
    expect(guestSecs[2].agents.map(a => a.pane_id)).toEqual(expect.arrayContaining(['%3', '%4', '%5']));
  });

  test('buildRowSheet exposes Mark as unread / Mark as read toggle for tmux panes', () => {
    const plain = toAgent({pane_id: '%5', session: 'dev', agent: 'Codex', status: 'idle', task: 'done'});
    const flagged = toAgent({pane_id: '%4', session: 'dev', agent: 'Codex', status: 'idle', task: 'done', needs_review: true, review_source: 'manual'});

    const mPlain = buildRowSheet(plain, 'en', 1700000100, {allowReview: true});
    expect(mPlain.actions.find(a => a.key === 'review')?.title).toBe('Mark as unread');

    const mFlagged = buildRowSheet(flagged, 'en', 1700000100, {allowReview: true});
    expect(mFlagged.actions.find(a => a.key === 'review')?.title).toBe('Mark as read');
  });

  test('RadarPanel renders Needs review with Clear all in owner mode and hides it for guests', async () => {
    const setReviewFlag = jest.fn(async () => true);
    const refresh = jest.fn(async () => {});
    const mockClient = {
      base: 'https://mac.example',
      host: jest.fn().mockResolvedValue({ok: false}),
      usage: jest.fn().mockResolvedValue(null),
      serverMode: jest.fn().mockResolvedValue(null),
      options: jest.fn().mockResolvedValue([]),
      setReviewFlag,
    };
    const agents = [
      toAgent({pane_id: '%3', session: 'rev', agent: 'Claude Code', status: 'idle', task: 'review me', needs_review: true, review_source: 'auto', review_at: 200}),
      toAgent({pane_id: '%5', session: 'idle', agent: 'Gemini', status: 'idle', task: 'done'}),
    ];
    let state = {
      agents,
      conn: 'live',
      lastUpdated: Date.now(),
      read: {hasValue: true, refreshing: false, error: null},
      banner: null,
      dismissBanner: jest.fn(),
      refresh,
      isGuest: false,
      shareStale: false,
      client: mockClient,
    };
    const app = {lang: 'en', pal: paletteFor('dark'), t: makeT('en'), mac: {url: 'https://mac.example', name: 'Mac'}};
    (useAgents as jest.Mock).mockImplementation(() => state);
    (useAgentsOptional as jest.Mock).mockImplementation(() => state);
    (useApp as jest.Mock).mockImplementation(() => app);

    const navigation = {navigate: jest.fn()} as any;
    await act(async () => {
      tree = renderer.create(
        <NavigationContext.Provider value={navigation}>
          <RadarPanel variant="screen" />
        </NavigationContext.Provider>,
      );
    });

    // No standalone needs_review section; Clear all lives on the Idle header in owner mode when unread exists.
    expect(tree!.root.findAllByProps({testID: `${TestIds.radar.section}-needs_review`}).length).toBe(0);
    expect(tree!.root.findAllByProps({testID: `${TestIds.radar.section}-idle`}).length).toBeGreaterThan(0);
    const clearAll = tree!.root.findByProps({testID: TestIds.radar.clearAllReview});
    await act(async () => {
      clearAll.props.onPress();
    });
    expect(setReviewFlag).toHaveBeenCalledWith(null, 'clear_all');

    // Guest mode hides Clear all button.
    state = {...state, isGuest: true};
    await act(async () => {
      tree!.update(
        <NavigationContext.Provider value={navigation}>
          <RadarPanel variant="screen" />
        </NavigationContext.Provider>,
      );
    });
    expect(tree!.root.findAllByProps({testID: `${TestIds.radar.section}-needs_review`}).length).toBe(0);
    expect(tree!.root.findAllByProps({testID: TestIds.radar.clearAllReview}).length).toBe(0);
  });

  test('DetailView auto-clears auto unread panes on open, preserves manual flags, and toggles via header button', async () => {
    const setReviewFlag = jest.fn(async () => true);
    const refresh = jest.fn(async () => {});
    const mockClient = {
      base: 'https://mac.example',
      pane: jest.fn().mockResolvedValue({text: '', cols: 80, cursor: {x: 0, up: 0, visible: false}}),
      transcript: jest.fn().mockResolvedValue({turns: [], dropped: 0}),
      sendResult: jest.fn(),
      panes: jest.fn().mockResolvedValue([]),
      options: jest.fn().mockResolvedValue([]),
      tasks: jest.fn().mockResolvedValue([]),
      theme: jest.fn().mockResolvedValue(undefined),
      upload: jest.fn(),
      interaction: jest.fn().mockResolvedValue({text: '', options: [], awaiting_reply: false, truncated: false}),
      inputCapabilities: jest.fn().mockResolvedValue(null),
      setReviewFlag,
    };

    const autoAgent = toAgent({
      pane_id: '%10',
      session: 'api',
      agent: 'Claude Code',
      status: 'idle',
      task: 'finished task',
      needs_review: true,
      review_source: 'auto',
      review_at: 1000,
    });
    const manualAgent = toAgent({
      pane_id: '%11',
      session: 'web',
      agent: 'Codex',
      status: 'idle',
      task: 'pinned task',
      needs_review: true,
      review_source: 'manual',
      review_at: 1001,
    });

    (useApp as jest.Mock).mockReturnValue({
      pal: paletteFor('dark'),
      lang: 'en',
      fontPref: 'auto',
      mac: {name: 'Mac'},
      returnSends: false,
      defaultDetailMode: 'chat',
    });

    // Opening an auto-unread pane fires auto_clear.
    (useAgents as jest.Mock).mockReturnValue({
      client: mockClient,
      agents: [autoAgent, manualAgent],
      conn: 'live',
      isGuest: false,
      inputPanes: [],
      demo: false,
      refresh,
    });
    await act(async () => {
      tree = renderer.create(<DetailView agent={autoAgent} initialMode="chat" />);
    });
    expect(setReviewFlag).toHaveBeenCalledWith('%10', 'auto_clear');

    // Pressing the header bookmark button marks the cleared pane manually.
    const toggle = tree!.root.findByProps({testID: TestIds.detail.reviewToggle});
    await act(async () => {
      toggle.props.onPress();
    });
    expect(setReviewFlag).toHaveBeenCalledWith('%10', 'mark');

    await act(async () => {
      tree!.unmount();
    });
    tree = undefined;
    setReviewFlag.mockClear();

    // Opening a manual-flagged pane does NOT fire auto_clear, and pressing header toggle fires clear.
    await act(async () => {
      tree = renderer.create(<DetailView agent={manualAgent} initialMode="chat" />);
    });
    expect(setReviewFlag).not.toHaveBeenCalled();

    const manualToggle = tree!.root.findByProps({testID: TestIds.detail.reviewToggle});
    await act(async () => {
      manualToggle.props.onPress();
    });
    expect(setReviewFlag).toHaveBeenCalledWith('%11', 'clear');
  });
});
