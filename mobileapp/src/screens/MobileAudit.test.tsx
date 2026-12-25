import React from 'react';
import * as RN from 'react-native';
import {ScrollView, StyleSheet, Text, View} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {paletteFor} from '../ui/theme';
import {HQHeader} from './HQHeader';
import {BoardSheet} from './BoardSheet';
import {HQHumanInputCard} from './HQHumanInputCard';
import {AgentRow} from '../ui/AgentRow';
import {RowSheet} from '../ui/RowSheet';
import {UsageSheet} from './UsageSheet';
import {statusCheckPrompt} from './hqWorkspaceModel';
import {UsageComparison} from './UsageComparison';
import {Agent} from '../api/types';

function allText(tree: renderer.ReactTestRenderer): string {
  return tree.root
    .findAllByType(Text)
    .map(n => [n.props.children].flat().filter(x => typeof x === 'string' || typeof x === 'number').join(''))
    .join(' | ');
}

test('MOB-AUD-001 HQHeader preserves expanded ScrollView height under Dynamic Type', () => {
  const dimSpy = jest.spyOn(RN, 'useWindowDimensions').mockReturnValue({width: 390, height: 844, scale: 3, fontScale: 2});
  try {
    const pal = paletteFor('dark');
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <HQHeader
          model={{
            state: 'working',
            waitingCount: 0,
            headline: 'All good',
            headlineAlert: false,
            rows: [],
          } as any}
          conn="live"
          open
          onToggle={() => {}}
          onOpenBoard={() => {}}
          pal={pal}
          zh={false}
          onBack={() => {}}
          boardValue="5 tracked"
        />,
      );
    });
    const scroll = tree.root.findByProps({testID: 'hq-context'});
    expect(scroll.type).toBe(ScrollView);
    const flat = StyleSheet.flatten(scroll.props.style);
    // Under height=844, fontScale=2, maxHeight must NOT be divided down to <=180pt.
    expect(flat.maxHeight).toBeGreaterThanOrEqual(400);
    act(() => tree.unmount());
  } finally {
    dimSpy.mockRestore();
  }
});

test('MOB-AUD-002 UsageSheet empty weekBars, BoardSheet empty/separator, HQHumanInputCard impact, AgentRow readable native chevron, RowSheet dark contrast, and clean ZH copy', () => {
  const darkPal = paletteFor('dark');

  // 1. BoardSheet omits stray leading separator when age is empty and shows empty state when sections are empty.
  let boardTree!: renderer.ReactTestRenderer;
  act(() => {
    boardTree = renderer.create(
      <BoardSheet visible sections={[]} age="" pal={darkPal} zh={false} onClose={() => {}} />,
    );
  });
  const boardText = allText(boardTree);
  expect(boardText).toContain('read-only');
  expect(boardText).not.toContain(' · read-only');
  expect(boardTree.root.findByProps({testID: 'hq-board-empty'})).toBeTruthy();
  act(() => boardTree.unmount());

  // 2. HQHumanInputCard hides Scope and impact toggle when q.impact is empty.
  let inputTree!: renderer.ReactTestRenderer;
  act(() => {
    inputTree = renderer.create(
      <HQHumanInputCard
        matter={{
          id: 'm1',
          title: 'Ship release',
          state: 'needs-input',
          updated_at: 100,
          user_input: {
            kind: 'decision',
            prompt: 'Proceed?',
            why: 'All checks passed',
            impact: '',
            choices: ['Yes'],
          },
        } as any}
        pal={darkPal}
        zh={false}
        onReply={() => {}}
      />,
    );
  });
  expect(allText(inputTree)).not.toContain('Scope and impact');
  act(() => inputTree.unmount());

  // 3. AgentRow shows disclosure chevron for tappable readable external desktop conversations.
  const desktopAgent = {
    pane_id: '',
    session_id: 'desktop-1',
    agent: 'ChatGPT Desktop',
    source: 'native',
    client: 'chatgpt_desktop',
    can_read_conversation: true,
    status: 'idle',
    loc: 'Desktop',
  } as unknown as Agent;
  let rowTree!: renderer.ReactTestRenderer;
  act(() => {
    rowTree = renderer.create(
      <AgentRow agent={desktopAgent} pal={darkPal} lang="en" onPress={() => {}} />,
    );
  });
  expect(allText(rowTree)).toContain('›');
  act(() => rowTree.unmount());

  // 4. RowSheet dark mode renders interrupting action title in high-contrast amber (#F59E0B), not dark #B45309.
  const workingAgent = {
    pane_id: '%5',
    agent: 'Claude Code',
    status: 'working',
    loc: 'work:0.0',
  } as unknown as Agent;
  let sheetTree!: renderer.ReactTestRenderer;
  act(() => {
    sheetTree = renderer.create(
      <RowSheet
        agent={workingAgent}
        pal={darkPal}
        lang="en"
        onClose={() => {}}
        onDiff={() => {}}
        onAct={() => {}}
      />,
    );
  });
  const interruptTitle = sheetTree.root
    .findAllByType(Text)
    .find(n => [n.props.children].flat().join('').toLowerCase().includes('interrupt'));
  expect(interruptTitle).toBeTruthy();
  const titleStyle = StyleSheet.flatten(interruptTitle!.props.style);
  expect(titleStyle.color).toBe('#F59E0B');
  act(() => sheetTree.unmount());

  // 5. UsageSheet renders safely in weekly mode when activity series produces empty weekBars.
  let usageTree!: renderer.ReactTestRenderer;
  act(() => {
    usageTree = renderer.create(
      <UsageSheet
        visible
        usage={{
          agents: [],
          totals: {today_out: 0, week_out: 0, today_in: 0, week_in: 0, sessions: 0},
          history: {days: [], today_out: 0, week_out: 0, activity: {series: [], all_out: 0, peak_out: 0, streak: 0, best_streak: 0, active_days: 0, days_known: 0}},
        } as any}
        agents={[]}
        pal={darkPal}
        lang="en"
        layout="compact"
        onClose={() => {}}
      />,
    );
  });
  expect(usageTree.root.findAllByType(View).length).toBeGreaterThan(0);
  act(() => usageTree.unmount());

  // 6. Clean ZH briefing copy and UsageComparison formatting (no jargon / no redundant /天).
  expect(statusCheckPrompt('发版检查', true)).not.toContain('人话简报');
  expect(statusCheckPrompt('Release check', false)).not.toContain('Human-in-the-Loop briefing');

  let cmpTree!: renderer.ReactTestRenderer;
  act(() => {
    cmpTree = renderer.create(
      <UsageComparison
        comparison={{
          rows: [
            {
              agent: 'claude',
              colorIndex: 0,
              name: 'Claude Code',
              todayOut: 20000,
              weekOut: 70000,
              todayIn: 5000,
              weekIn: 20000,
              dailyAvgOut: 10000,
              todayVsAvgRatio: 2.0,
              ioRatio: 0.3,
              peakCtxPct: 40,
              liveRate: 0,
              sessions: 2,
              share7dPct: 100,
              shareTodayPct: 100,
            },
          ],
          totalTodayOut: 20000,
          total7dOut: 70000,
          total7dIn: 20000,
          insights: [],
        }}
        pal={darkPal}
        zh
        dark
        avatarFor={() => workingAgent}
      />,
    );
  });
  const cmpText = allText(cmpTree);
  expect(cmpText).not.toContain('/天');
  expect(cmpText).not.toContain('高于日均');
  act(() => cmpTree.unmount());
});

test('KDH-004 capacity sorts and displays small values without inventing usage', () => {
  const common = {
    todayOut: 0, weekOut: 0, todayIn: 0, weekIn: 0, dailyAvgOut: 0,
    todayVsAvgRatio: 0, ioRatio: 0, share7dPct: 0, shareTodayPct: 0,
    sessions: 1, liveRate: 0,
  };
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <UsageComparison
        comparison={{
          rows: [
            {...common, agent: 'a', name: 'Alpha', colorIndex: 0, peakCtxPct: 30,
              tightestQuotaPct: 0, tightestQuotaLeftPct: 100},
            {...common, agent: 'z', name: 'Zulu', colorIndex: 1, peakCtxPct: 1},
          ],
          total7dOut: 0, totalTodayOut: 0, total7dIn: 0, insights: [],
        }}
        pal={paletteFor('light')} zh={false} dark={false}
        avatarFor={name => ({agent: name} as Agent)}
      />,
    );
  });
  act(() => tree.root.findByProps({testID: 'usage-compare-metric-capacity'}).props.onPress());
  const rows = tree.root.findAllByType(View).filter(v => /^usage-tokens-/.test(v.props.testID));
  expect(rows.map(v => v.props.testID)).toEqual(['usage-tokens-z', 'usage-tokens-a']);
  const fills = rows.map(row => row.findAllByType(View)
    .map(v => StyleSheet.flatten(v.props.style))
    .filter(style => style?.height === '100%' && typeof style.width === 'string')
    .map(style => style.width));
  expect(fills).toEqual([['1%'], []]);
  act(() => tree.unmount());
});
