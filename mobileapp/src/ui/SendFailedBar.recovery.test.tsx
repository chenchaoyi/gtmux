import React from 'react';
import {StyleSheet, Text} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {SendFailedBar} from './SendFailedBar';
import {classifySendFailure} from './sendFailure';
import {ERRORED_COLOR, paletteFor} from './theme';

test.each(['en', 'zh'])('SFR-004 %s recovery is neutral, readable and exposes busy actions', lang => {
  const retry = jest.fn(), edit = jest.fn(); let tree!: renderer.ReactTestRenderer;
  const pal = paletteFor(lang === 'en' ? 'light' : 'dark');
  const props = {canEdit: true, text: 'held synthetic message', reason: 'the agent is asking something', pal, lang, onRetry: retry, onDismiss: edit};
  act(() => {tree = renderer.create(<SendFailedBar {...props} />);});
  expect(classifySendFailure(props.reason)).toBe('unavailable');
  const words = () => tree.root.findAllByType(Text).map(n => n.props.children).join(' ');
  expect(words()).not.toMatch(/asking for|approval|正在等待/);
  expect(words()).toContain(props.text);
  const shell = StyleSheet.flatten(tree.root.findByProps({testID: 'send-failed-bar'}).props.style);
  expect(shell.borderColor).toBe(pal.divider); expect(shell.borderColor).not.toBe(ERRORED_COLOR);
  const button = () => tree.root.findAllByProps({testID: 'send-failed-retry'}).find(n => n.props.accessibilityRole === 'button')!;
  expect(StyleSheet.flatten(button().props.style).minHeight).toBeGreaterThanOrEqual(44);
  act(() => {tree.update(<SendFailedBar {...props} retrying />);});
  expect(button().props.accessibilityState).toEqual({busy: true, disabled: true});
  act(() => {button().props.onPress(); tree.root.findAllByProps({testID: 'send-failed-edit'}).find(n => n.props.accessibilityRole === 'button')!.props.onPress();});
  expect(retry).not.toHaveBeenCalled(); expect(edit).not.toHaveBeenCalled();
  expect(words()).toMatch(lang === 'zh' ? /正在重试/ : /Retrying/);
  act(() => {tree.update(<SendFailedBar {...props} code="input-awaiting-confirmation" />);});
  expect(words()).toMatch(lang === 'zh' ? /上次发送/ : /last send/);
  act(() => tree.unmount());
});

test.each(['en', 'zh'])('HTR-003 %s SendFailedBar offers View Terminal on screen-state refusals', lang => {
  const retry = jest.fn();
  const edit = jest.fn();
  const viewTerminal = jest.fn();
  const pal = paletteFor('dark');
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <SendFailedBar
        canEdit
        text="continue"
        reason="unsent draft"
        code="draft-present"
        pal={pal}
        lang={lang}
        onRetry={retry}
        onViewTerminal={viewTerminal}
        onDismiss={edit}
      />,
    );
  });
  const termBtn = tree.root
    .findAllByProps({testID: 'send-failed-terminal'})
    .find(n => n.props.accessibilityRole === 'button')!;
  expect(StyleSheet.flatten(termBtn.props.style).minHeight).toBeGreaterThanOrEqual(44);
  act(() => {
    termBtn.props.onPress();
  });
  expect(viewTerminal).toHaveBeenCalledTimes(1);

  // Non-screen errors (e.g. auth) do not show the View Terminal button.
  act(() => {
    tree.update(
      <SendFailedBar
        canEdit
        text="continue"
        reason="unauthorized"
        status={401}
        pal={pal}
        lang={lang}
        onRetry={retry}
        onViewTerminal={viewTerminal}
        onDismiss={edit}
      />,
    );
  });
  expect(tree.root.findAllByProps({testID: 'send-failed-terminal'})).toHaveLength(0);
  act(() => tree.unmount());
});

test.each(['en', 'zh'])('USU-002 %s SendFailedBar demotes Retry and offers standalone Dismiss on unconfirmed sends', lang => {
  const retry = jest.fn();
  const edit = jest.fn();
  const clear = jest.fn();
  const pal = paletteFor('dark');
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <SendFailedBar
        canEdit
        agentWorking
        text="能否优化一下工作流"
        reason="send status unknown"
        code="outcome-unconfirmed"
        pal={pal}
        lang={lang}
        onRetry={retry}
        onDismiss={edit}
        onClear={clear}
      />,
    );
  });
  const words = tree.root.findAllByType(Text).map(n => n.props.children).join(' ');
  expect(words).toMatch(lang === 'zh' ? /会话正在运行/ : /agent is running/i);

  const retryBtn = tree.root.findAllByProps({testID: 'send-failed-retry'}).find(n => n.props.accessibilityRole === 'button')!;
  const retryTextStyle = StyleSheet.flatten(retryBtn.findByType(Text).props.style);
  expect(retryTextStyle.color).toBe(pal.fg2);

  const dismissBtn = tree.root.findAllByProps({testID: 'send-failed-dismiss'}).find(n => n.props.accessibilityRole === 'button')!;
  expect(StyleSheet.flatten(dismissBtn.props.style).minHeight).toBeGreaterThanOrEqual(44);
  act(() => { dismissBtn.props.onPress(); });
  expect(clear).toHaveBeenCalledTimes(1);
  expect(edit).not.toHaveBeenCalled();
  expect(retry).not.toHaveBeenCalled();
  act(() => tree.unmount());
});
