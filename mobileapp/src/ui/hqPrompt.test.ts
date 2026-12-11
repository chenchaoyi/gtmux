import React from 'react';
import {Platform, TextInput} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {Composer} from './Composer';
import {paletteFor} from './theme';
import {
  buildBoardDecisionReplyPrompt,
  buildBoardRefreshPrompt,
  buildHQStructuredPrompt,
  buildHumanInputReplyPrompt,
  buildInsightsRecommendationPrompt,
  buildInsightsReviewPrompt,
  buildKnowledgeRefinePrompt,
  buildKnowledgeWriteupPrompt,
  buildMatterAskPrompt,
  buildMatterGuidancePrompt,
  buildMatterLifecyclePrompt,
  buildMatterStatusCheckPrompt,
  buildPaneAskPrompt,
} from './hqPrompt';
import {askHQPromptForPane} from './rowSheetModel';

function assertStructuredShape(text: string) {
  const sepIndex = text.indexOf('\n\n');
  expect(sepIndex).toBeGreaterThan(0);
  const contextBlock = text.slice(0, sepIndex);
  const replyCue = text.slice(sepIndex + 2);
  const contextLines = contextBlock.split('\n');
  expect(contextLines.length).toBeGreaterThan(0);
  for (const line of contextLines) {
    expect(line.startsWith('> ')).toBe(true);
  }
  expect(replyCue.trim().length).toBeGreaterThan(0);
}

describe('HPX-003 hqPrompt canonical structured builders', () => {
  test('buildHQStructuredPrompt prefixes header and every split non-empty line, preserves trailing space on prompt, and safely quotes multi-line inputs', () => {
    const out = buildHQStructuredPrompt(
      '**[Header]** line 1\nline 2',
      ['  first line  \n\n  second line  ', '   ', 'third\r\nfourth'],
      'My reply: ',
    );
    expect(out).toBe(
      [
        '> **[Header]** line 1',
        '> line 2',
        '> first line',
        '> second line',
        '> third',
        '> fourth',
        '',
        'My reply: ',
      ].join('\n'),
    );
    expect(out.endsWith('My reply: ')).toBe(true);
  });

  test('buildInsightsRecommendationPrompt formats EN and ZH with blockquote context and reply cue', () => {
    const en = buildInsightsRecommendationPrompt({
      scope: 'last 30d',
      topic: 'workflows',
      title: 'Attach file paths upfront',
      lesson: 'Include exact paths\nand failing output.',
      evidence: 'Grounded 6.3% vs vague 40.0%',
      zh: false,
    });
    assertStructuredShape(en);
    expect(en).toContain('> **[Session Insights · Recommendation]** (last 30d · workflows) Attach file paths upfront');
    expect(en).toContain('> Proposed lesson: Include exact paths');
    expect(en).toContain('> and failing output.');
    expect(en).toContain('> Evidence: Grounded 6.3% vs vague 40.0%');
    expect(en.endsWith('\n\nMy thoughts / question: ')).toBe(true);

    const zh = buildInsightsRecommendationPrompt({
      scope: '近 30 天',
      topic: 'workflows',
      title: '先附文件路径',
      lesson: '首条消息附路径和报错',
      evidence: '有依据 6.3% vs 模糊 40.0%',
      zh: true,
    });
    assertStructuredShape(zh);
    expect(zh).toContain('> **【会话洞察 · 建议】**（近 30 天 · workflows）先附文件路径');
    expect(zh).toContain('> 建议规则：首条消息附路径和报错');
    expect(zh).toContain('> 依据：有依据 6.3% vs 模糊 40.0%');
    expect(zh.endsWith('\n\n我的想法 / 问题：')).toBe(true);
  });

  test('buildBoardDecisionReplyPrompt and buildBoardRefreshPrompt format EN and ZH', () => {
    const decEn = buildBoardDecisionReplyPrompt({
      number: 3,
      headline: 'Approve v1.2.0 TestFlight build',
      zh: false,
    });
    expect(decEn).toBe('> **[Situation Board · Decision #3]** Approve v1.2.0 TestFlight build\n\nMy reply: ');

    const decZh = buildBoardDecisionReplyPrompt({
      number: '3',
      headline: '确认发布 v1.2.0',
      zh: true,
    });
    expect(decZh).toBe('> **【态势板 · 待定 #3】**确认发布 v1.2.0\n\n我的回复：');

    const refEn = buildBoardRefreshPrompt(false);
    const refZh = buildBoardRefreshPrompt(true);
    assertStructuredShape(refEn);
    assertStructuredShape(refZh);
    expect(refEn).toContain('> **[Situation Board · Refresh]**');
    expect(refZh).toContain('> **【态势板 · 刷新核对】**');
  });

  test('buildKnowledgeRefinePrompt and buildKnowledgeWriteupPrompt format EN and ZH', () => {
    const refEn = buildKnowledgeRefinePrompt({
      entryID: 'pitfalls/swimlane-cache',
      title: 'Swimlane cache invalidation',
      zh: false,
    });
    assertStructuredShape(refEn);
    expect(refEn).toContain('> **[Knowledge · Refine]** pitfalls/swimlane-cache — Swimlane cache invalidation');
    expect(refEn).toContain('## Evidence & history');

    const refZh = buildKnowledgeRefinePrompt({
      entryID: 'pitfalls/swimlane-cache',
      title: '泳道缓存清理',
      zh: true,
    });
    assertStructuredShape(refZh);
    expect(refZh).toContain('> **【知识库 · 精炼整理】**pitfalls/swimlane-cache — 泳道缓存清理');
    expect(refZh).toContain('## 证据与历史');

    const wuEn = buildKnowledgeWriteupPrompt({pendingCount: 4, zh: false});
    const wuZh = buildKnowledgeWriteupPrompt({pendingCount: 4, zh: true});
    assertStructuredShape(wuEn);
    assertStructuredShape(wuZh);
    expect(wuEn).toContain('gtmux capture --list');
    expect(wuZh).toContain('gtmux capture --list');
    expect(wuEn).toContain('4');
    expect(wuZh).toContain('4');
  });

  test('buildHumanInputReplyPrompt, matter builders, and buildPaneAskPrompt format EN and ZH', () => {
    const hiChoiceEn = buildHumanInputReplyPrompt({
      prompt: 'Ship now?\nIncludes hotfix.',
      choice: 'Yes, ship now',
      zh: false,
    });
    expect(hiChoiceEn).toBe(
      '> **[Matter · Human Input]**\n> Ship now?\n> Includes hotfix.\n\nMy reply: Yes, ship now',
    );

    const hiCustomZh = buildHumanInputReplyPrompt({
      prompt: '是否现在发布？',
      zh: true,
    });
    expect(hiCustomZh).toBe('> **【事项 · 待你答复】**\n> 是否现在发布？\n\n我的回复：');

    for (const zh of [false, true]) {
      assertStructuredShape(buildMatterGuidancePrompt({title: 'API refactor', zh}));
      assertStructuredShape(buildMatterAskPrompt({title: 'API refactor', zh}));
      assertStructuredShape(buildMatterStatusCheckPrompt({title: 'API refactor', zh}));
      assertStructuredShape(buildMatterLifecyclePrompt({title: 'API refactor', action: 'completed', zh}));
      assertStructuredShape(buildMatterLifecyclePrompt({title: 'API refactor', action: 'closed', zh}));
      assertStructuredShape(buildMatterLifecyclePrompt({title: 'API refactor', action: 'open', zh}));
    }

    expect(buildPaneAskPrompt({paneID: '%12', zh: false})).toBe(
      '> **[Pane · %12]**\n\nMy question: ',
    );
    expect(buildPaneAskPrompt({paneID: '%12', zh: true})).toBe(
      '> **【窗格 · %12】**\n\n我的问题：',
    );
    expect(askHQPromptForPane('%12', 'en')).toBe(buildPaneAskPrompt({paneID: '%12', zh: false}));
    expect(askHQPromptForPane('%12', 'zh')).toBe(buildPaneAskPrompt({paneID: '%12', zh: true}));
  });

  test('SUH-006 buildInsightsReviewPrompt formats EN and ZH review-level Discuss with HQ prompts', () => {
    const en = buildInsightsReviewPrompt({
      reviewID: 'rev-42',
      scope: 'last 30d',
      headline: 'Grounded prompts lowered rework.',
      friction: ['Retry loops on tsc', 'Vague follow-ups'],
      actions: ['Attach file paths'],
      zh: false,
    });
    assertStructuredShape(en);
    expect(en).toContain('> **[Session Insights · Coaching Review]** (rev-42 · last 30d)');
    expect(en).toContain('> Grounded prompts lowered rework.');
    expect(en).toContain('> Key friction: Retry loops on tsc; Vague follow-ups');
    expect(en).toContain('> Suggested actions: Attach file paths');
    expect(en.endsWith('\n\nMy thoughts / question: ')).toBe(true);

    const zh = buildInsightsReviewPrompt({
      reviewID: 'rev-42',
      scope: '近 30 天',
      headline: '带文件路径的指令显著降低返工。',
      friction: ['编译命令重复重试'],
      actions: ['先附具体路径与报错'],
      zh: true,
    });
    assertStructuredShape(zh);
    expect(zh).toContain('> **【会话洞察 · 深度复盘】**（rev-42 · 近 30 天）');
    expect(zh).toContain('> 带文件路径的指令显著降低返工。');
    expect(zh).toContain('> 主要摩擦：编译命令重复重试');
    expect(zh).toContain('> 可执行建议：先附具体路径与报错');
    expect(zh.endsWith('\n\n我的想法 / 问题：')).toBe(true);
  });
});

describe('HPX-003 Composer prefill caret placement, sheet-dismiss focus, and repeat prefill', () => {
  const originalOS = Platform.OS;
  const mounted: renderer.ReactTestRenderer[] = [];

  beforeEach(() => {
    jest.useFakeTimers();
    (Platform as {OS: string}).OS = 'ios';
  });

  afterEach(() => {
    for (const tree of mounted.splice(0)) act(() => tree.unmount());
    jest.useRealTimers();
    (Platform as {OS: string}).OS = originalOS;
  });

  test('places caret at end via selection & setSelection, releases lock on selection change, re-focuses after iOS pageSheet dismissal, and handles repeat identical prefill', async () => {
    const promptText = buildPaneAskPrompt({paneID: '%7', zh: false});
    const end = promptText.length;

    let tree!: renderer.ReactTestRenderer;
    await act(async () => {
      tree = renderer.create(
        React.createElement(Composer, {
          pal: paletteFor('dark'),
          lang: 'en',
          demo: true,
          onSend: () => {},
          prefill: null,
        }),
      );
    });
    mounted.push(tree);

    // First prefill arrives while an iOS pageSheet is dismissing.
    act(() => {
      tree.update(
        React.createElement(Composer, {
          pal: paletteFor('dark'),
          lang: 'en',
          demo: true,
          onSend: () => {},
          prefill: {text: promptText, at: 100},
        }),
      );
    });

    const input1 = tree.root.findByType(TextInput);
    expect(input1.props.value).toBe(promptText);
    expect(input1.props.selection).toEqual({start: end, end});

    const instance = input1.instance as {
      focus: jest.Mock;
      isFocused: jest.Mock;
      setSelection?: jest.Mock;
    };
    let focused = false;
    const focus = jest.fn(() => {
      // Simulate iOS pageSheet blocking the first 60ms focus attempt, then succeeding at 380ms.
      if (focus.mock.calls.length >= 2) focused = true;
    });
    const setSelection = jest.fn();
    const isFocused = jest.fn(() => focused);
    instance.focus = focus;
    instance.isFocused = isFocused;
    instance.setSelection = setSelection;

    // At 60ms: first focus + setSelection attempt (blocked while pageSheet is dismissing).
    act(() => {
      jest.advanceTimersByTime(60);
    });
    expect(focus).toHaveBeenCalledTimes(1);
    expect(setSelection).toHaveBeenLastCalledWith(end, end);

    // At 380ms: pageSheet dismissal finished, isFocused() was false so Composer re-focuses and places caret at end.
    act(() => {
      jest.advanceTimersByTime(320);
    });
    expect(focus).toHaveBeenCalledTimes(2);
    expect(setSelection).toHaveBeenCalledTimes(2);
    expect(setSelection).toHaveBeenLastCalledWith(end, end);

    // Once the follow-up settle tick runs, selection clears to undefined so cursor is never locked.
    act(() => {
      jest.advanceTimersByTime(60);
    });
    expect(tree.root.findByType(TextInput).props.selection).toBeUndefined();

    // User edits text, then triggers the EXACT SAME prefill text again with a newer `at` timestamp.
    act(() => {
      tree.root.findByType(TextInput).props.onChangeText('edited draft');
    });
    expect(tree.root.findByType(TextInput).props.value).toBe('edited draft');

    focus.mockClear();
    setSelection.mockClear();
    focused = true;

    act(() => {
      tree.update(
        React.createElement(Composer, {
          pal: paletteFor('dark'),
          lang: 'en',
          demo: true,
          onSend: () => {},
          prefill: {text: promptText, at: 101},
        }),
      );
    });

    // Non-empty edited draft is protected until the user chooses to replace it.
    expect(tree.root.findByType(TextInput).props.value).toBe('edited draft');
    expect(tree.root.findByProps({testID: 'composer-prefill-notice'})).toBeTruthy();

    act(() => {
      tree.root.findByProps({testID: 'composer-prefill-replace'}).props.onPress();
    });

    const input2 = tree.root.findByType(TextInput);
    expect(input2.props.value).toBe(promptText);
    expect(input2.props.selection).toEqual({start: end, end});

    // Immediate user selection change releases controlled selection so cursor movement is unlocked.
    act(() => {
      input2.props.onSelectionChange();
    });
    expect(tree.root.findByType(TextInput).props.selection).toBeUndefined();

    act(() => {
      jest.advanceTimersByTime(60);
    });
    expect(focus).toHaveBeenCalledTimes(1);
    expect(setSelection).toHaveBeenLastCalledWith(end, end);
  });
});
