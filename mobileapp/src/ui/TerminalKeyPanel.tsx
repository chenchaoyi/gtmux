import React, {useEffect, useState} from 'react';
import {
  AppState,
  Modal,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  useWindowDimensions,
  View,
} from 'react-native';
import {useSafeAreaInsets} from 'react-native-safe-area-context';
import type {Palette} from './theme';
import type {Lang} from '../i18n';
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {useModalDismiss} from './useModalDismiss';
import {useSizeClass} from './layout';
import {useModalEscape} from '../keys/useModalEscape';
import {CHROME_MAX_SCALE} from './textScale';
import {
  keyEventLabel,
  sortedModifiers,
  supportsKey,
  type KeyModifier,
  type TerminalKeyController,
} from './terminalKeys';

export function TerminalKeyFeedback({
  control,
  pal,
  lang,
}: {
  control: TerminalKeyController;
  pal: Palette;
  lang: Lang;
}) {
  if (!control.message && !control.busy) return null;
  const zh = lang === 'zh';
  const words: Record<string, string> = zh
    ? {
        sent: '已发送到终端',
        uncertain: '结果未确认，请先核对当前画面',
        stale: '目标或提示已变化，请核对后重新选择',
        forbidden: '此窗格不允许输入',
        failed: '按键未能发送',
      }
    : {
        sent: 'Sent to terminal',
        uncertain: 'Result unconfirmed. Check the current screen first',
        stale: 'Target or prompt changed. Inspect it and select again',
        forbidden: 'Input is not allowed in this pane',
        failed: 'The key could not be sent',
      };
  return (
    <View style={styles.feedback}>
      <Text
        accessibilityLiveRegion="polite"
        style={{color: pal.fg2, fontSize: 13}}
      >
        {control.lastKey}
        {control.lastKey ? ' · ' : ''}
        {control.busy ? (zh ? '发送中…' : 'Sending…') : words[control.message]}
      </Text>
      {control.uncertain && (
        <View style={styles.row}>
          {control.canRetry && (
            <TouchableOpacity
              style={styles.action}
              onPress={control.retry}
              disabled={control.busy}
              accessibilityRole="button"
            >
              <Text style={{color: pal.fg}}>
                {zh ? '重试同一按键' : 'Retry same key'}
              </Text>
            </TouchableOpacity>
          )}
          <TouchableOpacity
            style={styles.action}
            onPress={control.resume}
            disabled={control.busy}
            accessibilityRole="button"
          >
            <Text style={{color: pal.fg}}>
              {zh ? '不重试，继续操作' : 'Continue without retry'}
            </Text>
          </TouchableOpacity>
        </View>
      )}
    </View>
  );
}

const QUICK_COMBOS: ReadonlyArray<{
  id: string;
  label: string;
  key: string;
  modifiers: KeyModifier[];
  titleEn: string;
  titleZh: string;
}> = [
  {id: 'ctrl-c', label: '^C', key: 'c', modifiers: ['control'], titleEn: 'Ctrl + c (interrupt)', titleZh: 'Ctrl + c（中断）'},
  {id: 'ctrl-d', label: '^D', key: 'd', modifiers: ['control'], titleEn: 'Ctrl + d (EOF / exit)', titleZh: 'Ctrl + d（结束输入）'},
  {id: 'ctrl-l', label: '^L', key: 'l', modifiers: ['control'], titleEn: 'Ctrl + l (clear screen)', titleZh: 'Ctrl + l（清屏）'},
  {id: 'ctrl-r', label: '^R', key: 'r', modifiers: ['control'], titleEn: 'Ctrl + r (search history)', titleZh: 'Ctrl + r（搜索历史）'},
];

export function TerminalKeyPanel({
  visible,
  onClose,
  onDismiss,
  control,
  enabled,
  pane,
  pal,
  lang,
}: {
  visible: boolean;
  onClose: () => void;
  onDismiss?: () => void;
  control: TerminalKeyController;
  enabled: boolean;
  pane?: string;
  pal: Palette;
  lang: Lang;
}) {
  const dismissed = useModalDismiss(visible, onDismiss);
  useModalEscape(visible, onClose);
  const [group, setGroup] = useState('navigation');
  const [mods, setMods] = useState<KeyModifier[]>([]);
  const {width, height, fontScale} = useWindowDimensions();
  const regular = useSizeClass() === 'regular';
  const insets = useSafeAreaInsets();
  const zh = lang === 'zh';
  useEffect(() => {
    setMods([]);
  }, [visible, pane, enabled, control.cap?.can_input]);
  useEffect(() => {
    const sub = AppState.addEventListener('change', s => {
      if (s !== 'active') setMods([]);
    });
    return () => sub.remove();
  }, []);
  const panelWidth = Math.min(width - 24, 480);
  const contentWidth = panelWidth - 32;
  const stackedControls = contentWidth < 3 * (78 * fontScale + 8);
  const columns = Math.max(
    1,
    Math.min(
      group === 'characters' ? 6 : 4,
      Math.floor(
        (contentWidth + 8) /
          ((group === 'characters' ? 44 : 72) * fontScale + 8),
      ),
    ),
  );
  const keyWidth = Math.floor((contentWidth - (columns - 1) * 8) / columns);
  const keys = control.cap?.keys?.filter(k => k.group === group) ?? [];
  const maySend =
    enabled && !!control.cap?.can_input && !control.busy && !control.uncertain;
  const panelHeight = Math.max(
    260,
    Math.min(height - insets.top - insets.bottom - 24, 520),
  );
  const pinnedChrome = (
    <View testID="terminal-keys-chrome" style={styles.controlsChrome}>
      <Text style={[styles.hint, {color: pal.fg2}]}>
        {mods.length
          ? `${sortedModifiers(mods)
              .map(m =>
                m === 'control' ? 'Ctrl' : m === 'alt' ? 'Alt' : 'Shift',
              )
              .join(' + ')} + …`
          : zh
          ? '点按即发送，不附加回车'
          : 'Tap a key. No extra Return.'}
      </Text>
      <View style={[styles.controls, stackedControls && styles.stacked]}>
        {(['control', 'alt', 'shift'] as KeyModifier[]).map(mod => (
          <TouchableOpacity
            key={mod}
            testID={`terminal-modifier-${mod}`}
            accessibilityRole="button"
            accessibilityState={{
              selected: mods.includes(mod),
              disabled: !maySend,
            }}
            disabled={!maySend}
            onPress={() =>
              setMods(m =>
                m.includes(mod) ? m.filter(v => v !== mod) : [...m, mod],
              )
            }
            style={[
              styles.modifier,
              stackedControls && styles.stackedItem,
              {
                backgroundColor: mods.includes(mod) ? pal.fg : pal.raised,
                borderColor: mods.includes(mod) ? pal.fg : pal.divider,
                opacity: maySend ? 1 : 0.45,
              },
            ]}
          >
            <Text
              style={[
                styles.modifierLabel,
                {color: mods.includes(mod) ? pal.surface : pal.fg},
              ]}
            >
              {mods.includes(mod) ? '✓ ' : ''}
              {mod === 'control'
                ? 'Ctrl'
                : mod === 'alt'
                ? 'Alt'
                : 'Shift'}
            </Text>
          </TouchableOpacity>
        ))}
      </View>
      <View
        testID="terminal-quick-combos"
        style={[styles.quickCombos, stackedControls && styles.stacked]}
      >
        {QUICK_COMBOS.map(qc => {
          const capKey = control.cap?.keys?.find(k => k.key === qc.key);
          const supported = !!capKey && supportsKey(capKey, qc.modifiers);
          const enabledBtn = maySend && supported;
          return (
            <TouchableOpacity
              key={qc.id}
              testID={`terminal-quick-${qc.id}`}
              accessibilityRole="button"
              accessibilityLabel={zh ? qc.titleZh : qc.titleEn}
              accessibilityState={{disabled: !enabledBtn}}
              disabled={!enabledBtn}
              onPress={() => {
                setMods([]);
                control.fire({key: qc.key, modifiers: [...qc.modifiers]});
              }}
              style={[
                styles.quickCombo,
                stackedControls && styles.stackedItem,
                {
                  backgroundColor: pal.raised,
                  borderColor: pal.divider,
                  opacity: enabledBtn ? 1 : 0.4,
                },
              ]}
            >
              <Text style={[styles.quickComboLabel, {color: pal.fg}]}>
                {qc.label}
              </Text>
            </TouchableOpacity>
          );
        })}
      </View>
      <View
        style={[
          styles.categories,
          {backgroundColor: pal.raised},
          stackedControls && styles.stacked,
        ]}
      >
        {[
          ['navigation', zh ? '导航' : 'Navigation'],
          ['function', 'F1–F12'],
          ['characters', zh ? '字符' : 'Characters'],
        ].map(([id, label]) => (
          <TouchableOpacity
            key={id}
            testID={`terminal-category-${id}`}
            accessibilityRole="tab"
            accessibilityState={{selected: group === id}}
            style={[
              styles.tab,
              stackedControls && styles.stackedItem,
              {
                backgroundColor:
                  group === id ? pal.surface : 'transparent',
                borderColor: group === id ? pal.divider : 'transparent',
              },
            ]}
            onPress={() => setGroup(id)}
          >
            <Text
              style={{
                color: group === id ? pal.fg : pal.fg2,
                fontSize: 13,
                fontWeight: group === id ? '600' : '400',
                textAlign: 'center',
              }}
            >
              {label}
            </Text>
          </TouchableOpacity>
        ))}
      </View>
    </View>
  );
  return (
    <Modal
      visible={visible}
      transparent
      animationType="slide"
      supportedOrientations={MODAL_ORIENTATIONS}
      onRequestClose={onClose}
      onDismiss={dismissed}
    >
      <TouchableOpacity
        accessible={false}
        activeOpacity={1}
        style={[
          styles.backdrop,
          {
            alignItems: regular ? 'flex-end' : 'center',
            paddingBottom: Math.max(insets.bottom, 12),
          },
        ]}
        onPress={onClose}
      >
        <View
          // Dynamic Type can otherwise retain native Text heights measured at the old size.
          key={fontScale}
          testID="terminal-keys-panel"
          accessibilityViewIsModal
          onAccessibilityEscape={onClose}
          onStartShouldSetResponder={() => true}
          style={[
            styles.panel,
            {
              width: panelWidth,
              ...(stackedControls
                ? {maxHeight: panelHeight}
                : {height: panelHeight}),
              backgroundColor: pal.surface,
              borderColor: pal.divLoud,
            },
          ]}
        >
          <View style={styles.header}>
            <View style={styles.heading}>
              <Text
                accessibilityRole="header"
                maxFontSizeMultiplier={CHROME_MAX_SCALE}
                style={[styles.title, {color: pal.fg}]}
              >
                {zh ? '终端按键' : 'Terminal keys'}
              </Text>
              {!!pane && (
                <Text
                  maxFontSizeMultiplier={CHROME_MAX_SCALE}
                  style={[styles.target, {color: pal.fg2}]}
                >
                  {zh ? '窗格' : 'Pane'} {pane}
                </Text>
              )}
            </View>
            <TouchableOpacity
              testID="terminal-keys-close"
              accessibilityRole="button"
              accessibilityLabel={zh ? '关闭按键面板' : 'Close terminal keys'}
              style={[styles.close, {backgroundColor: pal.raised}]}
              onPress={onClose}
            >
              <Text
                accessible={false}
                allowFontScaling={false}
                style={[styles.closeGlyph, {color: pal.fg2}]}
              >
                ×
              </Text>
            </TouchableOpacity>
          </View>
          {!stackedControls && pinnedChrome}
          <ScrollView
            testID="terminal-keys-scroll"
            style={styles.scroll}
            keyboardShouldPersistTaps="always"
            contentContainerStyle={styles.body}
          >
            {stackedControls && pinnedChrome}
            {group === 'characters' && (
              <Text style={{color: pal.fg2, fontSize: 12}}>
                {zh
                  ? '终端别名：Ctrl+I = Tab，Ctrl+M = 回车，Ctrl+[ = Esc'
                  : 'Terminal aliases: Ctrl+I = Tab, Ctrl+M = Return, Ctrl+[ = Esc'}
              </Text>
            )}
            {!control.cap && (
              <Text style={[styles.feedback, {color: pal.fg2}]}>
                {zh
                  ? '暂时无法读取通用按键能力，原有快捷键仍可使用'
                  : 'General keys are unavailable. Existing shortcuts remain available'}
              </Text>
            )}
            {control.cap && !control.cap.can_input && (
              <Text style={{color: pal.fg2}}>
                {zh ? '此窗格未开放输入' : 'Input is not shared for this pane'}
              </Text>
            )}
            <View style={styles.grid}>
              {keys.map(k => {
                const supported = supportsKey(k, mods);
                const label = keyEventLabel({key: k.key, modifiers: mods});
                const glyph = keyGlyphs[k.key];
                const printedLabel =
                  glyph ?? (zh ? k.label_zh : shortLabels[k.key] ?? k.label);
                return (
                  <TouchableOpacity
                    key={k.key}
                    testID={`terminal-key-${k.key}`}
                    accessibilityRole="button"
                    accessibilityLabel={`${label}${
                      supported
                        ? ''
                        : zh
                        ? '，当前终端不支持此组合'
                        : ', unsupported combination'
                    }`}
                    accessibilityState={{disabled: !maySend || !supported}}
                    disabled={!maySend || !supported}
                    style={[
                      styles.key,
                      {
                        width: keyWidth,
                        backgroundColor: pal.raised,
                        borderColor: pal.divider,
                        opacity: maySend && supported ? 1 : 0.45,
                      },
                    ]}
                    onPress={() => {
                      const event = {
                        key: k.key,
                        modifiers: sortedModifiers(mods),
                      };
                      setMods([]);
                      control.fire(event);
                    }}
                  >
                    <Text
                      allowFontScaling={!glyph}
                      numberOfLines={1}
                      style={[
                        styles.keyLabel,
                        glyph && styles.keyGlyph,
                        {color: pal.fg},
                      ]}
                    >
                      {printedLabel}
                    </Text>
                  </TouchableOpacity>
                );
              })}
            </View>
            <TerminalKeyFeedback control={control} pal={pal} lang={lang} />
          </ScrollView>
        </View>
      </TouchableOpacity>
    </Modal>
  );
}

// Printed keycaps stay compact; accessibility labels retain the full key/chord.
const shortLabels: Record<string, string> = {
  PageUp: 'PgUp',
  PageDown: 'PgDn',
};
const keyGlyphs: Record<string, string> = {
  ArrowUp: '↑',
  ArrowDown: '↓',
  ArrowLeft: '←',
  ArrowRight: '→',
  Backspace: '⌫',
  Enter: '↵',
  Tab: '⇥',
};

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    justifyContent: 'flex-end',
    paddingHorizontal: 12,
    backgroundColor: 'rgba(0,0,0,0.55)',
  },
  panel: {
    borderRadius: 22,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 16,
    flexShrink: 1,
  },
  row: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 6,
  },
  header: {flexDirection: 'row', alignItems: 'flex-start', gap: 12},
  heading: {flex: 1, gap: 3},
  title: {fontSize: 18, fontWeight: '700'},
  target: {fontSize: 12},
  close: {
    width: 44,
    height: 44,
    borderRadius: 22,
    alignItems: 'center',
    justifyContent: 'center',
  },
  closeGlyph: {fontSize: 26, lineHeight: 30, fontWeight: '400'},
  action: {
    flexShrink: 1,
    minHeight: 44,
    minWidth: 44,
    justifyContent: 'center',
    paddingHorizontal: 8,
  },
  controlsChrome: {marginTop: 10},
  hint: {fontSize: 12, marginBottom: 10},
  controls: {flexDirection: 'row', gap: 8, marginBottom: 8},
  quickCombos: {flexDirection: 'row', gap: 6, marginBottom: 8},
  quickCombo: {
    flex: 1,
    minHeight: 36,
    borderRadius: 9,
    borderWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 6,
    paddingVertical: 6,
    alignItems: 'center',
    justifyContent: 'center',
  },
  quickComboLabel: {fontSize: 13, fontWeight: '600', textAlign: 'center'},
  stacked: {flexDirection: 'column'},
  stackedItem: {flex: 0},
  modifier: {
    flex: 1,
    minHeight: 44,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 8,
    paddingVertical: 10,
    alignItems: 'center',
    justifyContent: 'center',
  },
  modifierLabel: {fontSize: 14, fontWeight: '600', textAlign: 'center'},
  categories: {
    flexDirection: 'row',
    gap: 3,
    padding: 3,
    borderRadius: 12,
    marginBottom: 4,
  },
  tab: {
    flex: 1,
    minHeight: 44,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 9,
    paddingHorizontal: 6,
    paddingVertical: 8,
    justifyContent: 'center',
    alignItems: 'center',
  },
  scroll: {flex: 1, marginTop: 8},
  body: {paddingBottom: 2},
  grid: {flexDirection: 'row', flexWrap: 'wrap', gap: 8, paddingVertical: 12},
  key: {
    minHeight: 48,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    justifyContent: 'center',
    alignItems: 'center',
    padding: 6,
  },
  keyLabel: {fontSize: 14, fontWeight: '500', textAlign: 'center'},
  keyGlyph: {fontSize: 24, fontWeight: '400'},
  feedback: {paddingVertical: 6},
});
