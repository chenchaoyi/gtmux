import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {Text, TouchableOpacity, StyleSheet, Linking, Share, Alert} from 'react-native';
import Clipboard from '@react-native-clipboard/clipboard';
import {ChatView} from './ChatView';
import {MarkdownView} from './MarkdownView';
import {ReplyActions} from './ReplyActions';
import {Agent} from '../api/types';
import {TranscriptTurn} from '../api/client';
import {paletteFor} from './theme';

let tree: renderer.ReactTestRenderer;
afterEach(() => { if (tree) act(() => tree.unmount()); jest.restoreAllMocks(); });
function mount(prompt: string, extra: Partial<TranscriptTurn> = {}) {
  act(() => { tree = renderer.create(<ChatView agent={{pane_id: '%1', agent: 'Codex'} as Agent}
    lines={[]} status="idle" fontSize={17} pal={paletteFor('dark')} lang="en" loading={false}
    turns={[{prompt, response: 'reply', time: '', ...extra}]} />); });
}
const prompt = '# Heading\n\n**Emphasis**\n\n- First\n- Second\n\n```sh\necho hello\n```';
test('user prompts render markdown with selectable text and the chosen font size', () => {
  mount(prompt);
  const md = tree.root.findAllByType(MarkdownView).find(n => n.props.source === prompt)!;
  expect(md.props.selectable).toBe(true);
  expect(md.props.fontSize).toBe(17);
  expect(md.findAllByType(Text).some(n => n.props.children === 'Emphasis' && StyleSheet.flatten(n.props.style)?.fontWeight === '700')).toBe(true);
  expect(JSON.stringify(md.props)).toContain('echo hello');
});
test('long prompt switches from bounded preview to complete markdown', () => {
  const long = prompt + '\n\n' + 'More text. '.repeat(100);
  mount(long);
  expect(tree.root.findAllByType(MarkdownView).some(n => n.props.source === long)).toBe(false);
  const toggle = tree.root.findAllByType(TouchableOpacity).find(n => n.findAllByType(Text).some(t => String(t.props.children).includes('Show all')))!;
  act(() => toggle.props.onPress());
  expect(tree.root.findAllByType(MarkdownView).some(n => n.props.source === long)).toBe(true);
});
test('copy and share use only the selected bubble before and after folding', async () => {
  const share = jest.spyOn(Share, 'share').mockResolvedValue({action: Share.dismissedAction});
  mount('My message', {response: 'stale fallback', segments: [{text: '**First**', steps: [{kind: 'tool', title: 'tool', detail: 'secret output'}]}, {text: 'Last'}]});
  const buttons = () => tree.root.findAllByType(TouchableOpacity);
  act(() => buttons().find(n => n.props.accessibilityLabel === 'Copy message')!.props.onPress());
  expect(Clipboard.setString).toHaveBeenLastCalledWith('My message');
  const replies = () => tree.root.findAllByType(ReplyActions);
  expect(replies().map(n => n.props.text)).toEqual(['**First**', 'Last']);
  act(() => replies()[0].findAllByType(TouchableOpacity)[0].props.onPress());
  expect(Clipboard.setString).toHaveBeenLastCalledWith('**First**');
  expect(replies()[0].findAllByType(TouchableOpacity)[0].props.accessibilityLabel).toBe('Copied');
  await act(async () => { replies()[1].findAllByType(TouchableOpacity)[1].props.onPress(); });
  expect(share).toHaveBeenCalledWith({message: 'Last'});
  const folds = buttons().filter(n => n.props.testID === 'reply-fold');
  expect(folds).toHaveLength(1);
  act(() => folds[0].props.onPress());
  act(() => tree.root.findByType(ReplyActions).findAllByType(TouchableOpacity)[0].props.onPress());
  expect(Clipboard.setString).toHaveBeenLastCalledWith('**First**');
});
test('share opens the system sheet with full reply; tool-only turns have no actions', async () => {
  const share = jest.spyOn(Share, 'share').mockResolvedValue({action: Share.dismissedAction});
  mount('p', {response: 'complete **reply**'});
  await act(async () => { tree.root.findByType(ReplyActions).findAllByType(TouchableOpacity)[1].props.onPress(); });
  expect(share).toHaveBeenCalledWith({message: 'complete **reply**'});
  act(() => tree.unmount());
  mount('p', {response: '', segments: [{steps: [{kind: 'tool', title: 'tool'}]}]});
  expect(tree.root.findAllByType(ReplyActions)).toHaveLength(0);
});
test('local references use the preview adapter, never an OS file URL or script', async () => {
  const alert = jest.spyOn(Alert, 'alert');
  const open = jest.spyOn(Linking, 'openURL');
  mount('[bad](javascript:alert) [local](file:///tmp/file) [ok](https://example.org)');
  const md = tree.root.findAllByType(MarkdownView)[0];
  const links = md.findAllByType(Text).filter(n => n.props.onPress);
  expect(links).toHaveLength(2);
  const local = links.find(n => n.props.accessibilityHint?.includes('/tmp/file'))!;
  await act(async () => { local.props.onPress(); });
  expect(alert).toHaveBeenCalled();
  expect(open).not.toHaveBeenCalled();
});
