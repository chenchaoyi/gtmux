import React from 'react';
import {Linking, Text} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {MarkdownView} from './MarkdownView';

const colors = {
  text: '#111',
  dim: '#666',
  code: '#222',
  codeBg: '#eee',
  border: '#ccc',
  link: '#0066cc',
};

describe('MarkdownView localhost web preview links', () => {
  afterEach(() => {
    jest.clearAllMocks();
    jest.restoreAllMocks();
  });

  test('routes Markdown links, inline code spans, and bare loopback URLs to openPreview while preserving external links and plain code', () => {
    const openURL = jest.spyOn(Linking, 'openURL').mockResolvedValue(undefined as never);
    const openPreview = jest.fn();
    const openFile = jest.fn();
    const source = [
      'Open [Astro preview](http://127.0.0.1:4321/writing/post) or `http://localhost:5173/app` or bare http://[::1]:3000/home.',
      '',
      'Keep [docs](https://example.com/guide), `npm run dev`, and [report](/tmp/report.md) intact.',
    ].join('\n');

    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <MarkdownView
          source={source}
          colors={colors}
          openFile={openFile}
          openPreview={openPreview}
        />,
      );
    });

    const pressables = tree.root.findAllByType(Text).filter(n => typeof n.props.onPress === 'function');
    for (const node of pressables) {
      act(() => {
        node.props.onPress();
      });
    }

    expect(openPreview.mock.calls).toEqual([
      ['http://127.0.0.1:4321/writing/post'],
      ['http://localhost:5173/app'],
      ['http://[::1]:3000/home'],
    ]);
    expect(openURL.mock.calls).toEqual([['https://example.com/guide']]);
    expect(openFile.mock.calls).toEqual([['/tmp/report.md']]);

    // Plain non-URL code span `npm run dev` stays non-clickable.
    const codeNodes = tree.root.findAllByType(Text).filter(n => {
      const ch = n.props.children;
      return Array.isArray(ch) ? ch.join('').includes('npm run dev') : ch === 'npm run dev';
    });
    expect(codeNodes.length).toBeGreaterThan(0);
    expect(codeNodes.every(n => n.props.onPress === undefined)).toBe(true);

    act(() => tree.unmount());
  });

  test('disables localhost preview links when openPreview is omitted (guest connections)', () => {
    const openURL = jest.spyOn(Linking, 'openURL').mockResolvedValue(undefined as never);
    const source = 'Try [local](http://127.0.0.1:4321/a), `http://localhost:5173/b`, and http://127.0.0.1:3000/c.';

    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(<MarkdownView source={source} colors={colors} />);
    });

    const pressables = tree.root.findAllByType(Text).filter(n => typeof n.props.onPress === 'function');
    expect(pressables).toHaveLength(0);
    expect(openURL).not.toHaveBeenCalled();

    // Guest loopback links render plain muted text without clickable '▸ ' affordance.
    const allText = tree.root
      .findAllByType(Text)
      .map(n => (Array.isArray(n.props.children) ? n.props.children.join('') : String(n.props.children ?? '')))
      .join('');
    expect(allText).not.toContain('▸ ');

    act(() => tree.unmount());
  });

  test('supports bold/italic bare loopback URLs and dispatches to updated openPreview after route switch', () => {
    const firstPreview = jest.fn();
    const secondPreview = jest.fn();
    const source = 'Preview at **http://127.0.0.1:4321/bold** or *http://localhost:5173/italic*.';

    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <MarkdownView source={source} colors={colors} openPreview={firstPreview} />,
      );
    });

    const pressAll = () => {
      const pressables = tree.root.findAllByType(Text).filter(n => typeof n.props.onPress === 'function');
      expect(pressables).toHaveLength(2);
      for (const node of pressables) {
        act(() => {
          node.props.onPress();
        });
      }
    };

    pressAll();
    expect(firstPreview.mock.calls).toEqual([
      ['http://127.0.0.1:4321/bold'],
      ['http://localhost:5173/italic'],
    ]);

    // Rerender with identical source/colors but a fresh openPreview callback (e.g. LAN -> Tunnel switch).
    act(() => {
      tree.update(
        <MarkdownView source={source} colors={colors} openPreview={secondPreview} />,
      );
    });
    pressAll();
    expect(secondPreview.mock.calls).toEqual([
      ['http://127.0.0.1:4321/bold'],
      ['http://localhost:5173/italic'],
    ]);

    act(() => tree.unmount());
  });
});
