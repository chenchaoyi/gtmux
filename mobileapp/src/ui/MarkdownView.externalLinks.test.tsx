import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {Linking, Text} from 'react-native';
import {MarkdownView, MAX_MERGED_PARAGRAPH_CHARS, groupMarkdownBlocks} from './MarkdownView';
import {parseBlocks} from './markdown';

const colors = {text: '#000', dim: '#888', code: '#111', codeBg: '#fff', border: '#ccc', link: '#06f'};

test('MCE-006 preserves raw query parameters and the paired file destination', async () => {
  const openURL = jest.spyOn(Linking, 'openURL').mockResolvedValue(undefined);
  const openFile = jest.fn();
  const source = [
    '[Region](https://example.test/view?q=qa&region=cn)',
    '[Copy](https://example.test/view?q=qa&copy=1)',
    '[Ordinary](https://example.test/view?q=qa&mode=read)',
    '[Escaped](<https://example.test/view?q=qa&amp;copy=1>)',
    '[Mail](mailto:reader@example.test?subject=QA&copy=1)',
    '[Document](</tmp/R&copy (QA).html>)',
  ].join('\n\n');
  let tree!: renderer.ReactTestRenderer;
  try {
    act(() => { tree = renderer.create(<MarkdownView source={source} colors={colors} openFile={openFile} />); });
    const links = tree.root.findAllByType(Text).filter(node => node.props.accessibilityRole === 'link');
    expect(links).toHaveLength(6);
    for (const node of links) {
      await act(async () => {
        await node.props.onPress();
      });
    }
    expect(openURL.mock.calls).toEqual([
      ['https://example.test/view?q=qa&region=cn'],
      ['https://example.test/view?q=qa&copy=1'],
      ['https://example.test/view?q=qa&mode=read'],
      ['https://example.test/view?q=qa&copy=1'],
      ['mailto:reader@example.test?subject=QA&copy=1'],
    ]);
    expect(openFile.mock.calls).toEqual([['/tmp/R© (QA).html']]);
  } finally {
    if (tree) act(() => tree.unmount());
    openURL.mockRestore();
  }
});

test('CUA-002 opens angle-bracket autolinks and bare HTTP(S) URLs in native browser while keeping preview and file boundaries', async () => {
  const openURL = jest.spyOn(Linking, 'openURL').mockResolvedValue(undefined);
  const openFile = jest.fn();
  const openPreview = jest.fn();
  const installUrl = 'https://builds.ccy.dev/install/ba9e2b4fae23e01d4184c814bbef4550247d4b1813f3cd49874a7c9c438e7518';
  const source = [
    `- 直接打开安装：<${installUrl}>`,
    '- 裸链接：https://github.com/chenchaoyi/gtmux/pull/2045。',
    '- 加粗：**https://ccy.dev/docs?mode=1&copy=2**',
    '- 邮件：<mailto:team@ccy.dev?subject=Build>',
    '- 本地预览：<http://127.0.0.1:4321/preview>',
    '- 禁止裸文件与脚本：<file:///tmp/secret.md> `https://code.example.test/api` <https://...>',
  ].join('\n');
  let tree!: renderer.ReactTestRenderer;
  try {
    act(() => {
      tree = renderer.create(
        <MarkdownView source={source} colors={colors} openFile={openFile} openPreview={openPreview} />,
      );
    });
    const links = tree.root.findAllByType(Text).filter(node => node.props.accessibilityRole === 'link');
    expect(links).toHaveLength(5);
    for (const node of links) {
      await act(async () => {
        await node.props.onPress();
      });
    }
    expect(openURL.mock.calls).toEqual([
      [installUrl],
      ['https://github.com/chenchaoyi/gtmux/pull/2045'],
      ['https://ccy.dev/docs?mode=1&copy=2'],
      ['mailto:team@ccy.dev?subject=Build'],
    ]);
    expect(openPreview.mock.calls).toEqual([['http://127.0.0.1:4321/preview']]);
    expect(openFile).not.toHaveBeenCalled();
  } finally {
    if (tree) act(() => tree.unmount());
    openURL.mockRestore();
  }
});

test('SPC-003 splits long consecutive selectable prose paragraphs into bounded chunks', () => {
  const shortGroups = groupMarkdownBlocks(parseBlocks('First short.\n\nSecond short.'), true);
  expect(shortGroups).toHaveLength(1);
  expect(shortGroups[0]).toHaveLength(2);

  const longPara = 'Paragraph body with detailed diagnostic text. '.repeat(25);
  expect(longPara.length).toBeGreaterThan(MAX_MERGED_PARAGRAPH_CHARS / 3);
  const source = [longPara, longPara, longPara, longPara, longPara].join('\n\n');
  const chunked = groupMarkdownBlocks(parseBlocks(source), true);
  // Bounded chunking must partition oversized prose across multiple groups instead of one giant UITextView.
  expect(chunked.length).toBeGreaterThan(1);
  expect(chunked.every(g => g.length <= 12)).toBe(true);

  let tree!: renderer.ReactTestRenderer;
  try {
    act(() => {
      tree = renderer.create(
        <MarkdownView source={source} colors={colors} selectable />,
      );
    });
    const selectableNodes = tree.root.findAllByType(Text).filter(n => n.props.selectable === true);
    expect(selectableNodes.length).toBeGreaterThan(1);
  } finally {
    if (tree) act(() => tree.unmount());
  }
});
