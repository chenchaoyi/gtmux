import React from 'react';
import {Platform, TextInput} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {Composer} from './Composer';
import {paletteFor} from './theme';
import {TestIds} from '../constants/testIds';

// A hand-off (the board's 「我来说…」, the radar's pane mention) arrives as `prefill`.
// The field only exists while composing, so filling state without opening the box put
// the quote somewhere nobody could see (simulator, 2026-09-14): this pins that a
// prefill REVEALS the field with the text in it.

const mounted: renderer.ReactTestRenderer[] = [];
async function mount(prefill: {text: string; at: number} | null) {
  let tree: renderer.ReactTestRenderer | undefined;
  await act(async () => {
    tree = renderer.create(<Composer pal={paletteFor('dark')} lang="en" demo onSend={() => {}} prefill={prefill} />);
  });
  mounted.push(tree!);
  return tree!;
}

describe('Composer prefill', () => {
  const originalOS = Platform.OS;
  beforeEach(() => {
    jest.useFakeTimers();
    (Platform as {OS: string}).OS = 'ios';
  });
  afterEach(() => {
    for (const tree of mounted.splice(0)) act(() => tree.unmount());
    jest.useRealTimers();
    (Platform as {OS: string}).OS = originalOS;
  });

  it('rests as the key row with no field', async () => {
    const t = await mount(null);
    expect(t.root.findAllByType(TextInput)).toHaveLength(0);
  });

  it('opens the field and fills it when a hand-off arrives', async () => {
    const t = await mount(null);
    act(() => {
      t.update(<Composer pal={paletteFor('dark')} lang="en" demo onSend={() => {}} prefill={{text: 'Board #1 (折中还是纯指路): ', at: 1}} />);
    });
    const fields = t.root.findAllByType(TextInput);
    expect(fields).toHaveLength(1);
    expect(fields[0].props.value).toBe('Board #1 (折中还是纯指路): ');
  });

  it('opens the field when mounted with one already', async () => {
    const t = await mount({text: 'hello', at: 1});
    const fields = t.root.findAllByType(TextInput);
    expect(fields).toHaveLength(1);
    expect(fields[0].props.value).toBe('hello');
  });

  it('SUH-007 preserves end-caret across intermediate 0,0 selection commits, cancels focus timers on blur/panel open, protects non-empty drafts, and places end-caret in fullCompose', async () => {
    const firstText = '> **[Pane · %1]**\n\nMy question: ';
    const t = await mount(null);
    act(() => {
      t.update(<Composer pal={paletteFor('dark')} lang="en" demo onSend={() => {}} prefill={{text: firstText, at: 10}} />);
    });

    const input = t.root.findByProps({testID: TestIds.composer.input});
    const end = firstText.length;
    expect(input.props.selection).toEqual({start: end, end});

    // Intermediate native {0, 0} commit right after prefill must NOT clear pending end-caret.
    act(() => {
      input.props.onSelectionChange({nativeEvent: {selection: {start: 0, end: 0}}});
    });
    expect(t.root.findByProps({testID: TestIds.composer.input}).props.selection).toEqual({start: end, end});

    // Once native selection reaches the target end caret, pending selection releases cleanly.
    act(() => {
      t.root.findByProps({testID: TestIds.composer.input}).props.onSelectionChange({
        nativeEvent: {selection: {start: end, end}},
      });
    });
    expect(t.root.findByProps({testID: TestIds.composer.input}).props.selection).toBeUndefined();

    // Replacing an untouched auto-prepared prefill proceeds without blocking notice.
    const secondText = '> **[Pane · %2]**\n\nMy question: ';
    act(() => {
      t.update(<Composer pal={paletteFor('dark')} lang="en" demo onSend={() => {}} prefill={{text: secondText, at: 20}} />);
    });
    expect(t.root.findByProps({testID: TestIds.composer.input}).props.value).toBe(secondText);
    expect(t.root.findAllByProps({testID: 'composer-prefill-notice'})).toHaveLength(0);

    // Blurring before focus timers fire cancels pending focus calls.
    const focus = jest.fn();
    const inst = t.root.findByProps({testID: TestIds.composer.input}).instance as {
      focus: jest.Mock;
      isFocused: jest.Mock;
      setSelection?: jest.Mock;
    };
    inst.focus = focus;
    inst.isFocused = jest.fn(() => false);
    inst.setSelection = jest.fn();

    act(() => {
      t.root.findByProps({testID: TestIds.composer.input}).props.onBlur();
      jest.advanceTimersByTime(500);
    });
    expect(focus).not.toHaveBeenCalled();

    // Non-empty user-authored draft is preserved on incoming prefill with inline notice banner.
    act(() => {
      t.root.findByProps({testID: TestIds.composer.input}).props.onChangeText('My unsent user draft');
    });
    const thirdText = '> **[Pane · %3]**\n\nMy question: ';
    act(() => {
      t.update(<Composer pal={paletteFor('dark')} lang="en" demo onSend={() => {}} prefill={{text: thirdText, at: 30}} />);
    });
    expect(t.root.findByProps({testID: TestIds.composer.input}).props.value).toBe('My unsent user draft');
    expect(t.root.findByProps({testID: 'composer-prefill-notice'})).toBeTruthy();

    // Dismissing keeps the user draft; opening fullCompose places caret at end and cancels main focus timers.
    act(() => {
      t.root.findByProps({testID: 'composer-prefill-dismiss'}).props.onPress();
    });
    expect(t.root.findAllByProps({testID: 'composer-prefill-notice'})).toHaveLength(0);
    expect(t.root.findByProps({testID: TestIds.composer.input}).props.value).toBe('My unsent user draft');

    // Triggering prefill again and choosing Replace draft applies the new prefill.
    act(() => {
      t.update(<Composer pal={paletteFor('dark')} lang="en" demo onSend={() => {}} prefill={{text: thirdText, at: 31}} />);
    });
    act(() => {
      t.root.findByProps({testID: 'composer-prefill-replace'}).props.onPress();
    });
    expect(t.root.findByProps({testID: TestIds.composer.input}).props.value).toBe(thirdText);

    // Opening fullCompose before focus timers settle cancels main-input focus and puts caret at end in modal.
    focus.mockClear();
    act(() => {
      t.root.findByProps({testID: TestIds.composer.expand}).props.onPress();
    });
    const fullInput = t.root.findByProps({testID: 'composer-full-input'});
    expect(fullInput.props.selection).toEqual({start: thirdText.length, end: thirdText.length});

    act(() => {
      jest.advanceTimersByTime(500);
    });
    expect(focus).not.toHaveBeenCalled();

    // Editing in fullCompose clears pending selections cleanly.
    act(() => {
      t.root.findByProps({testID: 'composer-full-input'}).props.onChangeText('Edited in modal');
    });
    expect(t.root.findByProps({testID: TestIds.composer.input}).props.selection).toBeUndefined();
    expect(t.root.findByProps({testID: 'composer-full-input'}).props.selection).toBeUndefined();
  });
});
