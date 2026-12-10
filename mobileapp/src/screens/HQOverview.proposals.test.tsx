import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {Text, TouchableOpacity} from 'react-native';
import type {HQProposal} from '../api/hqWorkspace';
import type {Agent} from '../api/types';
import {demoHQMatter, demoHQWorkspace} from '../ui/demoHQWorkspace';
import {paletteFor} from '../ui/theme';
import {HQOverview} from './HQOverview';
import {HQWorkspaceView} from './HQWorkspaceView';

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
  expect(zhText).toContain('主动建议');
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
