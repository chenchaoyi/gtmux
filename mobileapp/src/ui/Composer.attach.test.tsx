import React from 'react';
import {Image, Keyboard, TextInput} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {launchImageLibrary} from 'react-native-image-picker';
import {Composer} from './Composer';
import {ImageMarkup} from './ImageMarkup';
import {AttachSheet} from './AttachSheet';
import {paletteFor} from './theme';

// A picked photo opens the markup editor. That is the operator's call, made after one
// release of the opposite (2026-09-07): they annotate most of what they send, so a
// second tap to reach the editor would cost them one on nearly every photo to save one
// on the rare bare screenshot.
//
// The editor is ALSO reachable from an already-staged thumbnail, which is what that
// release left behind and what makes a photo re-annotatable.

// Mounting the whole Composer pulls in the markup editor and its SVG stack, and the
// FIRST mount in this file pays that module-load cost — ~3s on this machine and past the
// 5s default on CI's slower runner, where every test in the file then timed out. The work
// is real and one-time, not a hang.
jest.setTimeout(30_000);

jest.mock('react-native-image-picker', () => ({
  launchImageLibrary: jest.fn(),
  launchCamera: jest.fn(),
}));

const picked = {uri: 'file:///tmp/IMG_0042.HEIC', fileName: 'IMG_0042.HEIC', type: 'image/heic'};

// Every tree is tracked and unmounted after the test. The send path is async, and a
// tree left running finishes its work inside the NEXT test.
const live: renderer.ReactTestRenderer[] = [];
const mount = async (extra: Record<string, unknown> = {}) => {
  let tree: renderer.ReactTestRenderer | undefined;
  await act(async () => {
    tree = renderer.create(<Composer pal={paletteFor('dark')} lang="en" onSend={() => {}} {...extra} />);
  });
  live.push(tree!);
  return tree!;
};

/** Tap the first staged thumbnail to re-open the editor on it. */
const annotate = (t: renderer.ReactTestRenderer) =>
  t.root.findAll(n => String(n.props?.testID ?? '').startsWith('attach-annotate-') && typeof n.props.onPress === 'function')[0].props.onPress();

const flush = async () => {
  // The send path is a chain of awaits (upload → send → clear). Two microtasks is not
  // the whole chain, and a tree still finishing its work runs inside the NEXT test.
  await act(async () => {
    for (let i = 0; i < 12; i++) await Promise.resolve();
    await new Promise<void>(r => setTimeout(() => r(), 0));
  });
};

// Choosing "Photo Library" from the sheet: the sheet defers the action to its dismissal.
const chooseLibrary = async (t: renderer.ReactTestRenderer) => {
  // The composer rests as a key row; ⌨ mounts the field and the + beside it.
  act(() => t.root.findAllByProps({testID: 'composer-kbd'})[0].props.onPress());
  act(() => t.root.findAllByProps({testID: 'composer-attach'})[0].props.onPress());
  act(() => t.root.findAll(n => n.props?.testID === 'attach-0')[0].props.onPress());
  const sheet = t.root.findByType(AttachSheet).findAll(n => n.props?.onDismiss != null && n.props?.animationType != null)[0];
  // The sheet returns the deferred picker promise so React's async act can cover the
  // resulting Composer state update instead of letting it land after the assertion.
  await act(async () => {
    await sheet.props.onDismiss();
  });
  await flush();
};

test('composer action labels are readable while test ids stay stable', async () => {
  const tree = await mount({onUpload: async () => 'file'});
  act(() => tree.root.findAllByProps({testID: 'composer-kbd'})[0].props.onPress());
  expect(tree.root.findAll(n => n.props?.testID === 'composer-attach' && typeof n.props.onPress === 'function')[0].props.accessibilityLabel).toBe('Add attachment');
  expect(tree.root.findAll(n => n.props?.testID === 'composer-send' && typeof n.props.onPress === 'function')[0].props.accessibilityLabel).toBe('Send');
});

// The STAGED strip only. A bare Image search also catches the markup editor's own
// preview of the photo being edited, which is not an attachment and made "nothing is
// staged yet" read as one.
// The STAGED strip only, one entry per attachment. A bare Image search also catches the
// markup editor's own preview of the photo being edited, which is not an attachment; and
// `findAll` matches every wrapper layer of the same element, so the labels are deduped.
const thumbs = (t: renderer.ReactTestRenderer) => {
  const byLabel = new Map<string, renderer.ReactTestInstance>();
  for (const n of t.root.findAll(n => String(n.props?.testID ?? '').startsWith('attach-annotate-'))) {
    if (!byLabel.has(n.props.testID)) byLabel.set(n.props.testID, n);
  }
  return [...byLabel.values()].map(n => n.findAllByType(Image)[0]);
};

beforeEach(() => {
  // The editor reads the picture's size to lay out its frame; that is ImageMarkup's own
  // test. Here it never answers, so no update lands after a test has finished.
  jest.spyOn(Image, 'getSize').mockImplementation(() => {});
  (launchImageLibrary as jest.Mock).mockResolvedValue({assets: [picked]});
});

afterEach(async () => {
  // AWAITED, and that matters: an unawaited `act` alongside the async one in `flush`
  // interleaves their scopes, and React's act queue comes out of it broken — every tree
  // mounted by a later test rendered EMPTY, which reads as a mysterious cross-test
  // failure rather than as the harness bug it is.
  await act(async () => {
    while (live.length) live.pop()!.unmount();
  });
});

describe('attaching a photo', () => {
  it('opens the editor on the picked photo, before anything is staged', async () => {
    const t = await mount();
    await chooseLibrary(t);
    const m = t.root.findByType(ImageMarkup);
    expect(m.props.visible).toBe(true);
    expect(m.props.uri).toBe(picked.uri);
    expect(thumbs(t)).toHaveLength(0); // nothing staged until the edit is done
  });

  it('stages the edited image when the editor finishes', async () => {
    const t = await mount();
    await chooseLibrary(t);
    act(() => t.root.findByType(ImageMarkup).props.onDone('file:///tmp/marked.png'));
    expect(thumbs(t).map(n => n.props.source.uri)).toEqual(['file:///tmp/marked.png']);
  });

  it('stages nothing if you back out of the editor', async () => {
    // Cancelling means you did not want the photo. Staging it anyway would leave an
    // attachment behind that the operator has to notice and remove.
    const t = await mount();
    await chooseLibrary(t);
    act(() => t.root.findByType(ImageMarkup).props.onCancel());
    expect(thumbs(t)).toHaveLength(0);
  });

  it('uploads what the editor produced', async () => {
    // The editor is in the path, so the editor names the file. That is a consequence of
    // the flow, recorded here so a future change to either notices the other.
    const seen: {name: string; type: string}[] = [];
    const t = await mount({
      onUpload: async (_uri: string, name: string, type: string) => {
        seen.push({name, type});
        return {path: '/tmp/on-the-mac.png'};
      },
    });
    await chooseLibrary(t);
    act(() => t.root.findByType(ImageMarkup).props.onDone('file:///tmp/marked.png'));
    await act(async () => {
      t.root.findAllByProps({testID: 'composer-send'})[0].props.onPress();
    });
    await flush();
    expect(seen).toEqual([{name: 'markup.jpg', type: 'image/jpeg'}]);
  });

  it('re-opens the editor when you tap an already-staged thumbnail', async () => {
    const t = await mount();
    await chooseLibrary(t);
    act(() => t.root.findByType(ImageMarkup).props.onDone('file:///tmp/marked.png'));
    act(() => annotate(t));
    const m = t.root.findByType(ImageMarkup);
    expect(m.props.visible).toBe(true);
    expect(m.props.uri).toBe('file:///tmp/marked.png');
  });

  it('REPLACES a re-edited photo rather than staging a second copy of it', async () => {
    const t = await mount();
    await chooseLibrary(t);
    act(() => t.root.findByType(ImageMarkup).props.onDone('file:///tmp/marked.png'));
    act(() => annotate(t));
    act(() => t.root.findByType(ImageMarkup).props.onDone('file:///tmp/marked-again.png'));
    expect(thumbs(t).map(n => n.props.source.uri)).toEqual(['file:///tmp/marked-again.png']);
  });

  it('leaves a staged photo alone if you back out of re-editing it', async () => {
    const t = await mount();
    await chooseLibrary(t);
    act(() => t.root.findByType(ImageMarkup).props.onDone('file:///tmp/marked.png'));
    act(() => annotate(t));
    act(() => t.root.findByType(ImageMarkup).props.onCancel());
    expect(thumbs(t).map(n => n.props.source.uri)).toEqual(['file:///tmp/marked.png']);
  });
});

it('focuses an already-mounted caption field only after markup dismissal', async () => {
  const t = await mount({onUpload: async () => 'file'});
  await chooseLibrary(t);
  const focus = jest.spyOn(t.root.findByType(TextInput).instance, 'focus');
  focus.mockClear();
  act(() => t.root.findByType(ImageMarkup).props.onDone('file:///tmp/caption.png'));
  expect(focus).not.toHaveBeenCalled();
  act(() => t.root.findByType(ImageMarkup).props.onDismiss());
  expect(focus).toHaveBeenCalledTimes(1);
  act(() => t.root.findByType(ImageMarkup).props.onDismiss());
  expect(focus).toHaveBeenCalledTimes(1);
});

test('adding during focus releases the keyboard without dropping a draft', async () => {
  const tree = await mount({onUpload: async () => 'file'});
  act(() => tree.root.findAllByProps({testID: 'composer-kbd'})[0].props.onPress());
  act(() => tree.root.findByType(TextInput).props.onChangeText('keep me'));
  const dismiss = jest.spyOn(Keyboard, 'dismiss');
  try {
    act(() => tree.root.findAllByProps({testID: 'composer-attach'})[0].props.onPress());
    expect(dismiss).toHaveBeenCalled();
    expect(tree.root.findByType(TextInput).props.value).toBe('keep me');
  } finally {
    dismiss.mockRestore();
    act(() => tree.unmount());
  }
});
