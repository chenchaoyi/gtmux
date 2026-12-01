import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {Text, TouchableOpacity} from 'react-native';
import {HQOverview} from './HQOverview';
import {HQBriefCard} from './HQBriefCard';
import {distinctQuestionPrompt} from './hqWorkspaceModel';
import promptCases from '../../../tests/fixtures/hq-summary-prompts.json';
import {demoHQWorkspace} from '../ui/demoHQWorkspace';
import {paletteFor} from '../ui/theme';

test.each(promptCases)('HQ summary retains distinct question: $title / $prompt', item => {
  expect(distinctQuestionPrompt(item.title, item.prompt)).toBe(item.display ?? undefined);
});
for (const zh of [false, true]) for (const mode of ['light','dark'] as const) {
  test(`HQ card shows an identical question once and keeps its reason (${zh}/${mode})`, () => {
    const matter = demoHQWorkspace(zh).matters.find(m => m.state === 'needs-input' && m.user_input)!;
    matter.user_input = {...matter.user_input!, prompt: matter.title, why: 'Synthetic reason requiring a decision.'};
    const open = jest.fn();
    let tree!: renderer.ReactTestRenderer;
    act(() => {tree=renderer.create(<HQBriefCard matter={matter} pal={paletteFor(mode)} zh={zh} onPress={open} />);});
    const texts=tree.root.findAllByType(Text).map(n=>[n.props.children].flat(Infinity).join(''));
    expect(texts.filter(t=>t===matter.title)).toHaveLength(1);
    expect(texts).toContain('Synthetic reason requiring a decision.');
    act(()=>tree.root.findByType(TouchableOpacity).props.onPress());expect(open).toHaveBeenCalledTimes(1);
    act(()=>tree.unmount());
  });
}
for (const wide of [false, true]) test(`HQ remaining cards stay discoverable with fallback preview (wide=${wide})`, () => {
  const data = demoHQWorkspace(false);
  const prototype = data.matters.find(m => m.state === 'open')!;
  data.matters = Array.from({length: 8}, (_, i) => ({...prototype, id: `open-${i}`, title: `Matter ${i}`}));
  data.overview.following = [];
  data.overview.recent = [];
  let tree!: renderer.ReactTestRenderer;
  const words = () => tree.root.findAllByType(Text).map(n => n.props.children).flat().join(' ');
  act(() => {tree=renderer.create(<HQOverview data={data} pal={paletteFor('light')} zh={false} wide={wide} onMatter={jest.fn()} />);});
  expect(words()).toContain('Showing 3 of 8 · Following');
  expect(words()).not.toContain('Matter 7');
  const button = () => tree.root.findAllByType(TouchableOpacity).find(n=>n.props.testID==='hq-overview-more-open')!;
  expect(button().props.accessibilityState.expanded).toBe(false);
  act(() => button().props.onPress());
  expect(words()).toContain('Showing 8 of 8 · Following');
  expect(words()).toContain('Matter 7');
  act(() => button().props.onPress());
  expect(words()).toContain('Showing 3 of 8 · Following');
  expect(words()).not.toContain('Matter 7');
  act(() => tree.unmount());
});
test('stale overview IDs cannot hide canonical matters or inflate visible counts', () => {
  const data=demoHQWorkspace(false), prototype=data.matters.find(m=>m.state==='open')!;
  data.matters=Array.from({length:5},(_,i)=>({...prototype,id:`open-${i}`,title:`Matter ${i}`}));
  data.overview.following=[{matter_id:'gone'}];data.overview.recent=[];
  let tree!: renderer.ReactTestRenderer;
  act(()=>{tree=renderer.create(<HQOverview data={data} pal={paletteFor('dark')} zh wide onMatter={jest.fn()} />);});
  const words=tree.root.findAllByType(Text).map(n=>n.props.children).flat().join(' ');
  expect(words).toContain('已显示 3 / 5 项 · 正在跟进');expect(words).toContain('展开剩余 2 项');
  act(()=>tree.unmount());
});

test('HOB-002 Needs input cards inside HQOverview omit redundant Your reply needed stamp while preserving question, reason, and tap', () => {
  const data = demoHQWorkspace(false);
  const needs = data.matters.find(m => m.state === 'needs-input' && m.user_input)!;
  needs.user_input = {
    ...needs.user_input!,
    prompt: 'Approve cleanup scope?',
    why: 'Freeing 30 GB keeps builds healthy.',
  };
  const onMatter = jest.fn();
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <HQOverview data={data} pal={paletteFor('dark')} zh={false} wide={false} onMatter={onMatter} />,
    );
  });
  const card = tree.root.findByProps({testID: `hq-matter-${needs.id}`});
  const cardText = card.findAllByType(Text).map(n => [n.props.children].flat(Infinity).join('')).join(' ');
  expect(cardText).not.toContain('Your reply needed');
  expect(cardText).toContain(needs.title);
  expect(cardText).toContain('Approve cleanup scope?');
  expect(cardText).toContain('Freeing 30 GB keeps builds healthy.');
  act(() => card.props.onPress());
  expect(onMatter).toHaveBeenCalledWith(needs.id);
  act(() => tree.unmount());
});
