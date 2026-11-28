// UCP-004 — UI, accessibility, layout, state, and copy polish verification.
import React from 'react';
import {Pressable, Text, TextInput, TouchableOpacity} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {paletteFor} from './theme';
import {TextPromptModal} from './TextPromptModal';
import {AttachSheet} from './AttachSheet';
import {ShareDeliverySheet} from './ShareDeliverySheet';
import {TasksSheet} from './TasksSheet';
import {HQCard} from './HQCard';
import {SessionToolsMenu} from './SessionToolsMenu';
import {SessionFollowSheet} from './SessionFollowSheet';
import {ChatView} from './ChatView';
import {buildRowSheet} from './rowSheetModel';
import {factValue} from './participantProfile';
import {failureCopy} from './sendFailure';
import {TestIds} from '../constants/testIds';
import {toAgent} from '../api/types';
import {updatedAgo} from '../screens/hqZones';
import {clipMarkdownPreview} from '../screens/HQMatterSheet';
import {machineLines} from '../screens/usageModel';
import {shareWriteFailureText} from '../screens/shareWriteFailure';
import {localizeMemoryError} from '../state/hqMemory';
import {makeT} from '../i18n';

const pal = paletteFor('dark');

const collectText = (tree: renderer.ReactTestRenderer): string =>
  tree.root
    .findAllByType(Text)
    .flatMap(n => ([] as unknown[]).concat(n.props.children as unknown[]))
    .filter(x => typeof x === 'string' || typeof x === 'number')
    .join(' ');

describe('UCP-004 UI, accessibility, and copy polish', () => {
  test('UCP-004 TextPromptModal syncs defaultValue, focuses input, and reports confirm or cancel', () => {
    const onCancel = jest.fn();
    const onConfirm = jest.fn();
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <TextPromptModal
          visible
          title="Rename"
          message="Only this device sees the new name."
          defaultValue="Desk"
          cancelLabel="Cancel"
          confirmLabel="Save"
          pal={pal}
          onCancel={onCancel}
          onConfirm={onConfirm}
          testID="prompt-test"
        />,
      );
    });
    try {
      const input = tree.root.findByProps({testID: 'prompt-test-input'});
      expect(input.props.value).toBe('Desk');
      expect(input.props.autoFocus).toBe(true);
      expect(input.findAllByType(TextInput)).toBeDefined();
      act(() => {
        input.props.onChangeText('Studio Server');
      });
      const confirm = tree.root.findByProps({testID: 'prompt-test-confirm'});
      expect(confirm.props.accessibilityRole).toBe('button');
      act(() => {
        confirm.props.onPress();
      });
      expect(onConfirm).toHaveBeenCalledWith('Studio Server');

      const cancel = tree.root.findByProps({testID: 'prompt-test-cancel'});
      act(() => {
        cancel.props.onPress();
      });
      expect(onCancel).toHaveBeenCalledTimes(1);
    } finally {
      act(() => tree.unmount());
    }
  });

  test('UCP-004 AttachSheet and ShareDeliverySheet avoid nested tap-stopper buttons and localize copy label', () => {
    let attachTree!: renderer.ReactTestRenderer;
    let shareTree!: renderer.ReactTestRenderer;
    act(() => {
      attachTree = renderer.create(
        <AttachSheet
          visible
          pal={pal}
          lang="zh"
          onClose={() => {}}
          onPhoto={() => {}}
          onCamera={() => {}}
          onFile={() => {}}
          onPaste={() => {}}
        />,
      );
      shareTree = renderer.create(
        <ShareDeliverySheet
          visible
          label="team"
          url="https://example.invalid/#code=1234"
          pal={pal}
          lang="zh"
          onClose={() => {}}
        />,
      );
    });
    try {
      const attachSheet = attachTree.root.findByProps({testID: TestIds.composer.attachSheet});
      expect(attachSheet.type).not.toBe(TouchableOpacity);
      expect(typeof attachSheet.props.onStartShouldSetResponder).toBe('function');
      expect(attachTree.root.findAllByType(TouchableOpacity)[0].props.onPress).toBeDefined();

      const deliverySheet = shareTree.root.findByProps({testID: TestIds.manage.shareDelivery});
      expect(deliverySheet.type).not.toBe(Pressable);
      const copyBtn = shareTree.root
        .findAllByProps({testID: `${TestIds.manage.shareDeliveryDoor}-link`})
        .find(n => typeof n.props.onPress === 'function')!;
      expect(copyBtn.props.accessibilityLabel).toBe('复制链接');
      expect(copyBtn.props.accessibilityRole).toBe('button');
    } finally {
      act(() => {
        attachTree.unmount();
        shareTree.unmount();
      });
    }
  });

  test('UCP-004 TasksSheet passes running.length to the Running group header', () => {
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <TasksSheet
          visible
          tasks={[
            {id: 't1', pane: '%1', agent: 'Codex', goal: 'Build binary', status: 'working', since: 100},
            {id: 't2', pane: '%2', agent: 'Claude Code', goal: 'Run lint', status: 'waiting', since: 110},
            {id: 't3', pane: '%3', agent: 'Codex', goal: 'Done job', status: 'idle', since: 90},
          ]}
          pal={pal}
          lang="en"
          nowSec={200}
          age={s => `${s}s`}
          onClose={() => {}}
          onOpenPane={() => {}}
        />,
      );
    });
    try {
      const runningHeader = tree.root
        .findAllByType(TouchableOpacity)
        .find(n => n.props.accessibilityLabel === 'Running 2');
      expect(runningHeader).toBeDefined();
    } finally {
      act(() => tree.unmount());
    }
  });

  test('UCP-004 HQCard includes HQ-followed desktop sessions in worker attention count', () => {
    const hq = toAgent({pane_id: '%0', agent: 'Codex', role: 'supervisor', status: 'idle', source: 'tmux'});
    const desktopFollowed = toAgent({
      pane_id: '',
      session_id: 'desk-1',
      agent: 'Codex',
      source: 'native',
      client: 'chatgpt_desktop',
      status: 'waiting',
      task: 'Review schema',
      follow: {hq: true, notify: true, knowledge: false, revision: 1},
    });
    const desktopUnfollowed = toAgent({
      pane_id: '',
      session_id: 'desk-2',
      agent: 'Codex',
      source: 'native',
      client: 'chatgpt_desktop',
      status: 'waiting',
      task: 'Unfollowed thread',
      follow: {hq: false, notify: false, knowledge: false, revision: 1},
    });
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <HQCard hq={hq} agents={[hq, desktopFollowed, desktopUnfollowed]} pal={pal} lang="en" onPress={() => {}} />,
      );
    });
    try {
      expect(collectText(tree)).toContain('Codex needs attention');
      expect(collectText(tree)).not.toContain('2 sessions need attention');
    } finally {
      act(() => tree.unmount());
    }
  });

  test('UCP-004 clipMarkdownPreview avoids cutting mid-code-fence and updatedAgo formats natural EN and ZH ages', () => {
    const fenced = `${'Intro paragraph line.\n'.repeat(12)}\n\`\`\`ts\nconst alpha = 1;\nconst beta = 2;\nconst gamma = '${'x'.repeat(200)}';\n\`\`\`\nTrailing note.`;
    const clipped = clipMarkdownPreview(fenced, 360);
    const fenceMatches = clipped.match(/```/g) ?? [];
    expect(fenceMatches.length % 2).toBe(0);
    expect(clipped.endsWith('…')).toBe(true);

    expect(updatedAgo(1000, 1025, false)).toBe('Updated just now');
    expect(updatedAgo(1000, 1025, true)).toBe('刚刚更新');
    expect(updatedAgo(1000, 1240, false)).toBe('Updated 4m ago');
    expect(updatedAgo(1000, 1240, true)).toBe('4 分钟前更新');
  });

  test('UCP-004 localized copy, tools menu, external client prompt, memory tier, and server-neutral wording match spec', () => {
    // SessionToolsMenu localizes Diff in Chinese
    let toolsTree!: renderer.ReactTestRenderer;
    act(() => {
      toolsTree = renderer.create(
        <SessionToolsMenu pal={paletteFor('light')} lang="zh" presentation="direct" onDiff={() => {}} />,
      );
    });
    expect(toolsTree.root.findByProps({testID: 'session-tool-diff'}).props.accessibilityLabel).toBe('改动');
    act(() => toolsTree.unmount());

    // ChatView waiting readOnly prompt uses client-neutral wording
    const externalAgent = toAgent({
      pane_id: '',
      session_id: 'ext-1',
      agent: 'Claude Code',
      source: 'native',
      current_client: 'unconfirmed',
      can_read_conversation: true,
      status: 'waiting',
    });
    let chatEn!: renderer.ReactTestRenderer;
    let chatZh!: renderer.ReactTestRenderer;
    act(() => {
      chatEn = renderer.create(
        <ChatView readOnly loading={false} agent={externalAgent} lines={[]} status="waiting" fontSize={13} pal={pal} lang="en" turns={[]} />,
      );
      chatZh = renderer.create(
        <ChatView readOnly loading={false} agent={externalAgent} lines={[]} status="waiting" fontSize={13} pal={pal} lang="zh" turns={[]} />,
      );
    });
    expect(collectText(chatEn)).toContain('Continue in the original client');
    expect(collectText(chatZh)).toContain('请在原客户端处理');
    act(() => {
      chatEn.unmount();
      chatZh.unmount();
    });

    // SessionFollowSheet uses server-neutral subtitle
    const client = {
      sessionFollow: jest.fn(() => new Promise<never>(() => {})),
      saveSessionFollow: jest.fn(),
    };
    let followTree!: renderer.ReactTestRenderer;
    act(() => {
      followTree = renderer.create(
        <SessionFollowSheet agent={externalAgent} client={client} lang="zh" pal={pal} onClose={() => {}} onSaved={() => {}} />,
      );
    });
    expect(collectText(followTree)).toContain('外部会话 · 服务器端');
    act(() => followTree.unmount());

    // rowSheetModel reply subtitle, participantProfile DeepSeek Account, usageModel ZH mem_tier, shareWriteFailure, sendFailure, i18n, and hqMemory
    const waitingPane = toAgent({pane_id: '%9', session: 'work', agent: 'Codex', status: 'waiting', source: 'tmux'});
    expect(buildRowSheet(waitingPane, 'en', 1000).actions.find(a => a.key === 'reply')?.sub).toBe(
      'Open the session to write a custom reply',
    );
    expect(buildRowSheet(waitingPane, 'zh', 1000).actions.find(a => a.key === 'reply')?.sub).toBe(
      '打开会话并编写回复',
    );
    expect(factValue({key: 'provider', value: 'deepseek-account', source: 'session_log'}, true)).toBe('DeepSeek 账户');
    expect(factValue({key: 'provider', value: 'deepseek-account', source: 'session_log'}, false)).toBe('DeepSeek Account');
    expect(machineLines({mem_free_pct: 18, mem_tier: 'warn'}, true)[0].value).toBe('18% 空闲 · 偏紧');
    expect(machineLines({mem_free_pct: 6, mem_tier: 'critical'}, true)[0].value).toBe('6% 空闲 · 告急');
    expect(shareWriteFailureText('rejected', true).text).toBe('这台服务器没有接受这次改动；下面显示的是它现在的实际设置。');
    expect(failureCopy('storage-full', false).title).toContain('The server has reached its input record limit');
    expect(failureCopy('draft', false).title).toMatch(/Mac|again/);
    expect(makeT('en')('hostOnPhone')).toBe('On this device');
    expect(makeT('zh')('hostOnPhone')).toBe('当前设备上');
    expect(localizeMemoryError('The server could not provide a memory archive (503)', true)).toContain('服务器');
  });
});
