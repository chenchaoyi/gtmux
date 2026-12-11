import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {Text, TouchableOpacity} from 'react-native';
import type {HQCalibrationSnapshot, HQProposal} from '../api/hqWorkspace';
import type {Agent} from '../api/types';
import {demoHQMatter, demoHQWorkspace} from '../ui/demoHQWorkspace';
import {makeDemoClient} from '../ui/demoClient';
import {paletteFor} from '../ui/theme';
import {HQOverview} from './HQOverview';
import {HQWorkspaceView} from './HQWorkspaceView';
import {HQCalibrationSection} from './HQCalibrationSection';

jest.mock('react-native/Libraries/Utilities/useWindowDimensions', () => ({
  __esModule: true,
  default: () => ({width: 390, height: 844, scale: 2, fontScale: 1}),
}));

const mockSelect = jest.fn();
const makeClient = (proposals: HQProposal[]) => {
  const ws = demoHQWorkspace(false);
  ws.overview.proposals = proposals;
  return {
    base: 'https://example.invalid',
    hqWorkspace: jest.fn(async () => ws),
    hqMatter: jest.fn(async (id: string) => demoHQMatter(id, false)),
    hqProposalAct: jest.fn(async (req: {id: string; action: string}) => ({
      proposal: {
        ...proposals[0],
        id: req.id,
        status: req.action === 'always' ? 'always_allowed' : 'approved',
      },
      ...(req.action === 'always' ? {preference_id: 'pref-1'} : {}),
    })),
    hqBoard: jest.fn(async () => ({exists: false})),
    hqKnowledge: jest.fn(async () => ({
      entries: [],
      topics: [],
      promotions: {pending: 0},
      candidates: {pending: 0},
    })),
    usage: jest.fn(async () => ({history: {today_out: 0, week_out: 0}})),
  };
};

let mockContext = {
  client: makeClient([]),
  isGuest: false,
  agents: [] as Agent[],
};

jest.mock('../state/AgentsContext', () => ({useAgents: () => mockContext}));
jest.mock('../state/AppContext', () => ({
  useApp: () => ({
    pal: require('../ui/theme').paletteFor('light'),
    lang: 'en',
  }),
}));
jest.mock('../state/WorkspaceContext', () => ({
  useWorkspace: () => ({select: mockSelect}),
}));

const sampleProposals = (now: number): HQProposal[] => [
  {
    id: 'prop-l2-rev',
    category: 'hygiene',
    project: 'gtmux',
    summary: 'Clean expired worktree build cache',
    why_now: 'Free disk dipped below 15 GB after nightly builds.',
    proposed_action: 'Remove expired test artifacts in temporary storage.',
    autonomy_level: 'L2',
    reversibility: 'reversible',
    status: 'open',
    created_at: now - 120,
  },
  {
    id: 'prop-l4-irrev',
    category: 'momentum',
    summary: 'Publish release tag v1.0.0',
    why_now: 'Release checks passed on main.',
    proposed_action: 'Push annotated tag v1.0.0 to remote.',
    autonomy_level: 'L4',
    reversibility: 'irreversible',
    status: 'open',
    created_at: now - 60,
  },
  {
    id: 'prop-l3-rev',
    category: 'neglect',
    summary: 'Rebase stale feature branch',
    why_now: 'Branch has been idle for 3 days.',
    proposed_action: 'Rebase feature/auth onto main.',
    autonomy_level: 'L3',
    reversibility: 'reversible',
    status: 'open',
    created_at: now - 300,
  },
  {
    id: 'prop-l2-irrev',
    category: 'autonomy_upgrade',
    summary: 'Drop temporary staging database',
    why_now: 'Migration PR was merged.',
    proposed_action: 'Delete preview schema.',
    autonomy_level: 'L2',
    reversibility: 'irreversible',
    status: 'open',
    created_at: now - 400,
  },
];

beforeEach(() => {
  jest.clearAllMocks();
});

test('PHP2-005 HQOverview renders non-blocking Proposals separately from Needs Input and hides Always allow on irreversible or L3/L4 proposals', () => {
  const now = 2_000_000;
  const data = demoHQWorkspace(false, now);
  data.overview.proposals = sampleProposals(now);
  const onProposalAct = jest.fn();

  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <HQOverview
        data={data}
        pal={paletteFor('light')}
        zh={false}
        onMatter={jest.fn()}
        onProposalAct={onProposalAct}
      />,
    );
  });

  // Proposals section renders separately from Needs Input.
  const proposalsSection = tree.root.findByProps({testID: 'hq-proposals-section'});
  const needsInputSection = tree.root.findByProps({testID: 'hq-group-needs-input'});
  expect(proposalsSection).toBeTruthy();
  expect(needsInputSection).toBeTruthy();
  expect(needsInputSection.findAllByProps({testID: 'hq-proposal-prop-l2-rev'})).toHaveLength(0);

  // Reversible L2 exposes Approve / Snooze / Dismiss / Always allow.
  const approveBtn = tree.root.findByProps({testID: 'hq-proposal-act-prop-l2-rev-approve'});
  const deferBtn = tree.root.findByProps({testID: 'hq-proposal-act-prop-l2-rev-defer'});
  const dismissBtn = tree.root.findByProps({testID: 'hq-proposal-act-prop-l2-rev-dismiss'});
  const alwaysBtn = tree.root.findByProps({testID: 'hq-proposal-act-prop-l2-rev-always'});
  expect(approveBtn).toBeTruthy();
  expect(deferBtn).toBeTruthy();
  expect(dismissBtn).toBeTruthy();
  expect(alwaysBtn).toBeTruthy();

  // Irreversible L4, reversible L3, and irreversible L2 never render Always allow.
  expect(tree.root.findAllByProps({testID: 'hq-proposal-act-prop-l4-irrev-always'})).toHaveLength(0);
  expect(tree.root.findAllByProps({testID: 'hq-proposal-act-prop-l3-rev-always'})).toHaveLength(0);
  expect(tree.root.findAllByProps({testID: 'hq-proposal-act-prop-l2-irrev-always'})).toHaveLength(0);

  // Tapping an action forwards (proposal, action).
  act(() => approveBtn.props.onPress());
  expect(onProposalAct).toHaveBeenCalledWith(data.overview.proposals[0], 'approve');
  act(() => deferBtn.props.onPress());
  expect(onProposalAct).toHaveBeenCalledWith(data.overview.proposals[0], 'defer');
  act(() => alwaysBtn.props.onPress());
  expect(onProposalAct).toHaveBeenCalledWith(data.overview.proposals[0], 'always');

  // Busy proposal disables its action buttons while in-flight.
  act(() => {
    tree.update(
      <HQOverview
        data={data}
        pal={paletteFor('dark')}
        zh
        onMatter={jest.fn()}
        onProposalAct={onProposalAct}
        busyProposalId="prop-l2-rev"
      />,
    );
  });
  const zhText = tree.root
    .findAllByType(Text)
    .map(n => [n.props.children].flat(Infinity).join(''))
    .join(' ');
  expect(zhText).toContain('HQ 建议');
  expect(zhText).toContain('同类自动允许');
  expect(tree.root.findByProps({testID: 'hq-proposal-act-prop-l2-rev-approve'}).props.disabled).toBe(true);
  expect(tree.root.findByProps({testID: 'hq-proposal-act-prop-l4-irrev-approve'}).props.disabled).toBe(false);

  act(() => tree.unmount());
});

test('PHP2-005 HQWorkspaceView dispatches client.hqProposalAct and refreshes overview', async () => {
  jest.useFakeTimers();
  const proposals = sampleProposals(2_000_000);
  const client = makeClient(proposals);
  mockContext = {client, isGuest: false, agents: []};
  const hq = {
    role: 'supervisor',
    agent: 'Codex',
    session_id: 'hq',
    pane_id: '%1',
  } as Agent;

  let tree!: renderer.ReactTestRenderer;
  try {
    await act(async () => {
      tree = renderer.create(
        <HQWorkspaceView agent={hq} renderConsole={() => <Text>console</Text>} />,
      );
    });
    expect(client.hqWorkspace).toHaveBeenCalledTimes(1);

    const alwaysBtn = tree.root
      .findAllByType(TouchableOpacity)
      .find(n => n.props.testID === 'hq-proposal-act-prop-l2-rev-always');
    expect(alwaysBtn).toBeTruthy();

    await act(async () => {
      await alwaysBtn!.props.onPress();
    });

    expect(client.hqProposalAct).toHaveBeenCalledWith({
      id: 'prop-l2-rev',
      action: 'always',
    });
    expect(client.hqWorkspace).toHaveBeenCalledTimes(2);
  } finally {
    if (tree) {
      act(() => tree.unmount());
    }
    jest.useRealTimers();
  }
});

test('PHP5-004 HQOverview renders calm High impact badge strictly for high harm_tier proposals', () => {
  const now = 2_000_000;
  const base = sampleProposals(now);
  base[0] = {...base[0], id: 'prop-high', harm_tier: 'high'};
  base[1] = {...base[1], id: 'prop-low', harm_tier: 'low'};
  const data = demoHQWorkspace(false);
  data.overview.generated_at = now;
  data.overview.proposals = base.slice(0, 2);

  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <HQOverview data={data} pal={paletteFor('light')} zh={false} onMatter={jest.fn()} onProposalAct={jest.fn()} />,
    );
  });
  const highBadge = tree.root.findByProps({testID: 'hq-proposal-harm-prop-high'});
  expect(highBadge).toBeTruthy();
  expect(tree.root.findAllByProps({testID: 'hq-proposal-harm-prop-low'})).toHaveLength(0);
  const enText = highBadge.findAllByType(Text).map(n => n.props.children).join('');
  expect(enText).toBe('High impact');

  act(() => {
    tree.update(
      <HQOverview data={data} pal={paletteFor('dark')} zh onMatter={jest.fn()} onProposalAct={jest.fn()} />,
    );
  });
  const zhText = tree.root
    .findByProps({testID: 'hq-proposal-harm-prop-high'})
    .findAllByType(Text)
    .map(n => n.props.children)
    .join('');
  expect(zhText).toBe('高影响');
  act(() => tree.unmount());
});

test('UDC-007 HQOverview renders Blocking before HQ Suggestions with optional dismiss reason, and HQCalibrationSection triggers override, omission, and Save to KB', async () => {
  const now = 2_000_000;
  const data = demoHQWorkspace(false, now);
  data.overview.proposals = sampleProposals(now).slice(0, 2);
  const onProposalAct = jest.fn();
  const onOpenCalibration = jest.fn();

  let overviewTree!: renderer.ReactTestRenderer;
  act(() => {
    overviewTree = renderer.create(
      <HQOverview
        data={data}
        pal={paletteFor('light')}
        zh={false}
        onMatter={jest.fn()}
        onProposalAct={onProposalAct}
        onOpenCalibration={onOpenCalibration}
      />,
    );
  });

  // (a) Blocking (needs-input) strictly precedes HQ Suggestions (hq-proposals-section),
  // which in turn precedes Following (hq-group-open).
  const orderedTestIDs = overviewTree.root
    .findAll(node => typeof node.props?.testID === 'string')
    .map(node => node.props.testID as string);
  const needsInputIdx = orderedTestIDs.indexOf('hq-group-needs-input');
  const proposalsIdx = orderedTestIDs.indexOf('hq-proposals-section');
  const followingIdx = orderedTestIDs.indexOf('hq-group-open');
  expect(needsInputIdx).toBeGreaterThanOrEqual(0);
  expect(proposalsIdx).toBeGreaterThan(needsInputIdx);
  expect(followingIdx).toBeGreaterThan(proposalsIdx);

  // Tune HQ link opens calibration segment.
  const tuneBtn = overviewTree.root.findByProps({testID: 'hq-open-calibration'});
  act(() => tuneBtn.props.onPress());
  expect(onOpenCalibration).toHaveBeenCalledTimes(1);

  // 1-tap Dismiss without opening reason works immediately.
  act(() => {
    overviewTree.root
      .findByProps({testID: 'hq-proposal-act-prop-l4-irrev-dismiss'})
      .props.onPress();
  });
  expect(onProposalAct).toHaveBeenCalledWith(data.overview.proposals[1], 'dismiss');

  // Optional reason toggle exposes inline TextInput and forwards reason on Dismiss.
  act(() => {
    overviewTree.root
      .findByProps({testID: 'hq-proposal-reason-toggle-prop-l2-rev'})
      .props.onPress();
  });
  const reasonInput = overviewTree.root.findByProps({
    testID: 'hq-proposal-reason-prop-l2-rev',
  });
  act(() => reasonInput.props.onChangeText('  keep cache until release  '));
  act(() => {
    overviewTree.root
      .findByProps({testID: 'hq-proposal-act-prop-l2-rev-dismiss'})
      .props.onPress();
  });
  expect(onProposalAct).toHaveBeenCalledWith(
    data.overview.proposals[0],
    'dismiss',
    'keep cache until release',
  );
  act(() => overviewTree.unmount());

  // (b) HQCalibrationSection triggers onOverride, onReportOmission, and onSaveToKB cleanly.
  const snapshot: HQCalibrationSnapshot = {
    window_days: 30,
    tally: {given: 12, taken: 7, declined: 3, moot: 1, open: 0, omissions: 1},
    categories: [
      {
        about: 'neglect',
        given: 6,
        taken: 4,
        declined: 2,
        moot: 0,
        open: 0,
        takenRate: 0.67,
        hasRate: true,
        effectiveMode: 'normal',
      },
      {
        about: 'hygiene',
        given: 6,
        taken: 1,
        declined: 5,
        moot: 0,
        open: 0,
        takenRate: 0.17,
        hasRate: true,
        shouldThrottle: true,
        effectiveMode: 'throttled',
      },
    ],
    recent_feedback: [
      {
        id: 'adv-fb-1',
        at: now - 1800,
        markedAt: now - 1200,
        what: 'Clean temporary build artifacts',
        about: 'hygiene',
        outcome: 'declined',
        words: 'Still inspecting failure logs',
      },
    ],
  };
  const onOverride = jest.fn();
  const onReportOmission = jest.fn();
  const onSaveToKB = jest.fn();

  let calTree!: renderer.ReactTestRenderer;
  act(() => {
    calTree = renderer.create(
      <HQCalibrationSection
        snapshot={snapshot}
        nowSecs={now}
        pal={paletteFor('light')}
        zh={false}
        onOverride={onOverride}
        onReportOmission={onReportOmission}
        onSaveToKB={onSaveToKB}
      />,
    );
  });

  expect(calTree.root.findByProps({testID: 'hq-calibration-section'})).toBeTruthy();

  // Trigger 3-way override buttons.
  act(() => {
    calTree.root
      .findByProps({testID: 'hq-calibration-override-neglect-quiet'})
      .props.onPress();
  });
  expect(onOverride).toHaveBeenCalledWith('neglect', 'quiet');

  act(() => {
    calTree.root
      .findByProps({testID: 'hq-calibration-override-hygiene-normal'})
      .props.onPress();
  });
  expect(onOverride).toHaveBeenCalledWith('hygiene', 'normal');

  act(() => {
    calTree.root
      .findByProps({testID: 'hq-calibration-override-neglect-auto'})
      .props.onPress();
  });
  expect(onOverride).toHaveBeenCalledWith('neglect', 'auto');

  // Expand omission form, fill fields, and submit.
  act(() => {
    calTree.root
      .findByProps({testID: 'hq-calibration-omission-toggle'})
      .props.onPress();
  });
  act(() => {
    calTree.root
      .findByProps({testID: 'hq-calibration-omission-what'})
      .props.onChangeText('Nightly deploy failed for 3 hours');
    calTree.root
      .findByProps({testID: 'hq-calibration-omission-about-hygiene'})
      .props.onPress();
    calTree.root
      .findByProps({testID: 'hq-calibration-omission-harm-high'})
      .props.onPress();
    calTree.root
      .findByProps({testID: 'hq-calibration-omission-why'})
      .props.onChangeText('Blocked staging verification');
  });
  await act(async () => {
    await calTree.root
      .findByProps({testID: 'hq-calibration-omission-submit'})
      .props.onPress();
  });
  expect(onReportOmission).toHaveBeenCalledWith({
    what: 'Nightly deploy failed for 3 hours',
    about: 'hygiene',
    harm: 'high',
    why: 'Blocked staging verification',
  });

  // Trigger Save to KB on recent feedback item.
  act(() => {
    calTree.root
      .findByProps({testID: 'hq-calibration-save-kb-adv-fb-1'})
      .props.onPress();
  });
  expect(onSaveToKB).toHaveBeenCalledWith(snapshot.recent_feedback[0]);

  act(() => calTree.unmount());
});

test('SUH-008 HQOverview preserves dismiss reason on failed/busy action, keeps Tune HQ reachable at 0 proposals, removes duplicate iPad header, and uses canonical ZH Active toggle label', async () => {
  const now = 2_000_000;
  const data = demoHQWorkspace(false, now);
  data.overview.proposals = sampleProposals(now).slice(0, 2);
  let shouldSucceed = false;
  const onProposalAct = jest.fn(async () => shouldSucceed);
  const onOpenCalibration = jest.fn();

  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <HQOverview
        data={data}
        pal={paletteFor('light')}
        zh={false}
        wide={true}
        onMatter={jest.fn()}
        onProposalAct={onProposalAct}
        onOpenCalibration={onOpenCalibration}
      />,
    );
  });

  // Duplicate "Current matters" header is absent on wide iPad overview.
  const wideText = tree.root
    .findAllByType(Text)
    .map(n => [n.props.children].flat(Infinity).join(''))
    .join(' ');
  expect(wideText).toContain('Following');
  expect(wideText).not.toContain('Current matters');

  // Open reason input and type a dismiss reason.
  act(() => {
    tree.root
      .findByProps({testID: 'hq-proposal-reason-toggle-prop-l2-rev'})
      .props.onPress();
  });
  act(() => {
    tree.root
      .findByProps({testID: 'hq-proposal-reason-prop-l2-rev'})
      .props.onChangeText('Hold until after nightly build');
  });

  // When onProposalAct returns false (failure), dismiss reason stays open and preserved.
  await act(async () => {
    await tree.root
      .findByProps({testID: 'hq-proposal-act-prop-l2-rev-dismiss'})
      .props.onPress();
  });
  expect(onProposalAct).toHaveBeenCalledWith(
    data.overview.proposals[0],
    'dismiss',
    'Hold until after nightly build',
  );
  expect(
    tree.root.findByProps({testID: 'hq-proposal-reason-prop-l2-rev'}).props.value,
  ).toBe('Hold until after nightly build');

  // When another proposal is busy, Dismiss does not discard the typed reason.
  act(() => {
    tree.update(
      <HQOverview
        data={data}
        pal={paletteFor('light')}
        zh={false}
        wide={true}
        busyProposalId="prop-l4-irrev"
        onMatter={jest.fn()}
        onProposalAct={onProposalAct}
        onOpenCalibration={onOpenCalibration}
      />,
    );
  });
  await act(async () => {
    await tree.root
      .findByProps({testID: 'hq-proposal-act-prop-l2-rev-dismiss'})
      .props.onPress();
  });
  expect(
    tree.root.findByProps({testID: 'hq-proposal-reason-prop-l2-rev'}).props.value,
  ).toBe('Hold until after nightly build');

  // When action succeeds (returns true), reason clears and input closes.
  shouldSucceed = true;
  act(() => {
    tree.update(
      <HQOverview
        data={data}
        pal={paletteFor('light')}
        zh={false}
        wide={true}
        busyProposalId={null}
        onMatter={jest.fn()}
        onProposalAct={onProposalAct}
        onOpenCalibration={onOpenCalibration}
      />,
    );
  });
  await act(async () => {
    await tree.root
      .findByProps({testID: 'hq-proposal-act-prop-l2-rev-dismiss'})
      .props.onPress();
  });
  expect(tree.root.findAllByProps({testID: 'hq-proposal-reason-prop-l2-rev'})).toHaveLength(0);

  // Even when proposals.length === 0, Tune HQ remains reachable.
  const emptyData = demoHQWorkspace(false, now);
  emptyData.overview.proposals = [];
  act(() => {
    tree.update(
      <HQOverview
        data={emptyData}
        pal={paletteFor('light')}
        zh={false}
        wide={true}
        onMatter={jest.fn()}
        onProposalAct={onProposalAct}
        onOpenCalibration={onOpenCalibration}
      />,
    );
  });
  const tuneBtn = tree.root.findByProps({testID: 'hq-open-calibration'});
  act(() => tuneBtn.props.onPress());
  expect(onOpenCalibration).toHaveBeenCalledTimes(1);
  act(() => tree.unmount());

  // Canonical ZH Active toggle label matches the 3-way Auto / Active / Quiet copy.
  const calSnap: HQCalibrationSnapshot = {
    window_days: 30,
    tally: {given: 1, taken: 1, declined: 0, moot: 0, open: 0, omissions: 0},
    categories: [
      {
        about: 'neglect',
        given: 1,
        taken: 1,
        declined: 0,
        moot: 0,
        open: 0,
        effectiveMode: 'normal',
      },
    ],
    recent_feedback: [],
  };
  let zhCalTree!: renderer.ReactTestRenderer;
  act(() => {
    zhCalTree = renderer.create(
      <HQCalibrationSection
        snapshot={calSnap}
        nowSecs={now}
        pal={paletteFor('dark')}
        zh={true}
        onOverride={jest.fn()}
        onReportOmission={jest.fn()}
      />,
    );
  });
  const normalBtnText = zhCalTree.root
    .findByProps({testID: 'hq-calibration-override-neglect-normal'})
    .findAllByType(Text)
    .map(n => n.props.children)
    .join('');
  expect(normalBtnText).toBe('保持提醒');
  act(() => zhCalTree.unmount());

  // demoClient increments category omissions and generates unique IDs on back-to-back calls.
  const demo = makeDemoClient('en');
  const firstOm = await demo.hqCalibrationOmission({what: 'Missed CI red', about: 'neglect', harm: 'high'});
  const secondOm = await demo.hqCalibrationOmission({what: 'Missed deploy hang', about: 'neglect', harm: 'medium'});
  expect(firstOm.id).not.toBe(secondOm.id);
  const neglectCat = secondOm.snapshot.categories.find(c => c.about === 'neglect');
  expect(neglectCat?.omissions).toBeGreaterThanOrEqual(2);
  demo.dispose();
});
