import React from 'react';
import renderer, { act } from 'react-test-renderer';
import { Alert, Text, TouchableOpacity } from 'react-native';
import { HQMatterSheet } from './HQMatterSheet';
import { paletteFor } from '../ui/theme';
import type { HQMatterDetail } from '../api/hqWorkspace';
import type { Agent } from '../api/types';

let mockDetail: HQMatterDetail;
let mockAgents: Agent[] = [];

const mockClient = {
  base: 'https://example.invalid',
  hqMatter: jest.fn(async () => mockDetail),
};

jest.mock('../state/AgentsContext', () => ({
  useAgents: () => ({ client: mockClient, agents: mockAgents }),
}));
jest.mock('../state/WorkspaceContext', () => ({
  useWorkspace: () => ({ select: jest.fn() }),
}));
jest.mock('../keys/useModalEscape', () => ({
  useModalEscape: () => {},
}));

const textOf = (tree: renderer.ReactTestRenderer) =>
  tree.root
    .findAllByType(Text)
    .map(n => n.props.children)
    .flat()
    .join(' ');

describe('HQMatterSheet HITL briefing, actions, and decision denoising', () => {
  beforeEach(() => {
    jest.useFakeTimers();
    mockClient.hqMatter.mockClear();
    mockAgents = [];
  });
  afterEach(() => {
    jest.useRealTimers();
    jest.restoreAllMocks();
  });

  test('renders stale Situation Briefing Card, HITL prefill actions with closure Alert confirmation, and collapsed withdrawn decisions', async () => {
    const now = 2_000_000;
    mockDetail = {
      schema: 1,
      matter: {
        id: 'stale-12',
        title: 'Fix all 12 design findings',
        state: 'open',
        assessment: 'Ten fixes merged; D11 waiting on review.',
        updated_at: now - 7 * 86400,
        revision: 4,
        participants: [],
      },
      projection: {
        next_responsibility: {
          followup_id: 'goal-1',
          state: 'owes-hq',
          reason: 'Verify D11 review status',
        },
        briefing: {
          health: 'stale',
          stale: true,
          last_activity_at: now - 7 * 86400,
          idle_seconds: 7 * 86400,
          active_session_count: 0,
          working_session_count: 0,
          waiting_session_count: 0,
          live_sessions_known: true,
          human_action_needed: true,
          summary: 'Ten fixes merged; D11 waiting on review.',
          summary_kind: 'assessment',
          next_step: 'Verify D11 review status',
        },
      },
      messages: [
        {
          id: 'dec-old-ci',
          seq: 2,
          speaker: 'hq',
          kind: 'decision',
          body: 'Allow diagnostic CI draft?\n\n• Allow once\n• Keep local',
          at: now - 8 * 86400,
          decision_status: 'withdrawn',
          resolved_by: 'hq-clear-1',
          resolved_at: now - 7 * 86400,
        },
        {
          id: 'hq-clear-1',
          seq: 3,
          speaker: 'hq',
          kind: 'progress',
          body: 'HQ withdrew diagnostic CI choice.',
          at: now - 7 * 86400,
          reply_to: 'dec-old-ci',
        },
      ],
      message_earlier_available: false,
      warnings: [],
    };

    const onTalk = jest.fn();
    const alertSpy = jest.spyOn(Alert, 'alert').mockImplementation(() => {});
    let tree!: renderer.ReactTestRenderer;

    await act(async () => {
      tree = renderer.create(
        <HQMatterSheet
          id="stale-12"
          pal={paletteFor('light')}
          zh={true}
          onClose={jest.fn()}
          onTalk={onTalk}
        />,
      );
    });

    const rendered = textOf(tree);
    expect(rendered).toContain('7 天无更新');
    expect(rendered).toContain('无活跃会话');
    expect(rendered).toContain('建议你介入');
    expect(rendered).toContain('Ten fixes merged; D11 waiting on review.');
    expect(rendered).toContain('已撤回');
    expect(rendered).toContain('展开旧选择');
    expect(rendered).not.toContain('• Allow once');

    // Expand historical withdrawn decision to verify original choices remain readable.
    await act(async () => {
      const toggle = tree.root
        .findAllByType(TouchableOpacity)
        .find(n => n.findAllByType(Text).some(t => t.props.children === '展开旧选择'));
      expect(toggle).toBeDefined();
      toggle!.props.onPress();
    });
    expect(textOf(tree)).toContain('Allow once');

    // Check latest status prefills HQ console directly without HTTP mutation.
    await act(async () => {
      tree.root.findByProps({ testID: 'hq-action-check-status' }).props.onPress();
    });
    expect(onTalk).toHaveBeenLastCalledWith(expect.stringContaining('Fix all 12 design findings'));
    expect(onTalk).toHaveBeenLastCalledWith(expect.stringContaining('目标与结论'));

    // Add guidance prefills matter guidance prompt.
    await act(async () => {
      tree.root.findByProps({ testID: 'hq-action-add-guidance' }).props.onPress();
    });
    expect(onTalk).toHaveBeenLastCalledWith(expect.stringContaining('补充指示'));

    // Close matter asks confirmation via Alert before prefilling closure prompt.
    onTalk.mockClear();
    await act(async () => {
      tree.root.findByProps({ testID: 'hq-action-close-matter' }).props.onPress();
    });
    expect(alertSpy).toHaveBeenCalledTimes(1);
    expect(onTalk).not.toHaveBeenCalled();
    const buttons = alertSpy.mock.calls[0][2] as { text: string; onPress?: () => void }[];
    const confirm = buttons.find(b => b.text === '结束事项');
    expect(confirm?.onPress).toBeDefined();
    await act(async () => {
      confirm!.onPress!();
    });
    expect(onTalk).toHaveBeenCalledWith(expect.stringContaining('结束事项'));

    act(() => tree.unmount());
  });

  test('renders healthy active working session briefing in English without staleness warning', async () => {
    const now = 2_000_000;
    mockDetail = {
      schema: 1,
      matter: {
        id: 'active-1',
        title: 'API compatibility check',
        state: 'open',
        assessment: 'Integration suite is running.',
        updated_at: now - 120,
        revision: 2,
        participants: [],
      },
      projection: {
        next_responsibility: {
          followup_id: 'goal-2',
          state: 'driving',
          reason: 'verified progress receipt',
        },
        briefing: {
          health: 'active',
          stale: false,
          last_activity_at: now - 120,
          idle_seconds: 120,
          active_session_count: 1,
          working_session_count: 1,
          waiting_session_count: 0,
          live_sessions_known: true,
          human_action_needed: false,
          summary: 'Integration suite is running.',
          summary_kind: 'assessment',
        },
      },
      messages: [],
      message_earlier_available: false,
      warnings: [],
    };

    let tree!: renderer.ReactTestRenderer;
    await act(async () => {
      tree = renderer.create(
        <HQMatterSheet
          id="active-1"
          pal={paletteFor('light')}
          zh={false}
          onClose={jest.fn()}
          onTalk={jest.fn()}
        />,
      );
    });

    const rendered = textOf(tree);
    expect(rendered).toContain('1 session working');
    expect(rendered).toContain('Updated 2m ago');
    expect(rendered).toContain('No action needed');
    expect(rendered).not.toContain('No updates for');

    act(() => tree.unmount());
  });
});
