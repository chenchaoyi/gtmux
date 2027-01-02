import React, {useEffect, useState} from 'react';
import {
  AccessibilityInfo,
  AppState,
  Modal,
  Platform,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import {useSafeAreaInsets} from 'react-native-safe-area-context';
import type {Palette} from './theme';
import type {Lang} from '../i18n';
import {Haptics} from '../native/haptics';
import {CheckIcon, CloseIcon, HistoryIcon} from './Icons';
import {hasKeySymbol, KeySymbol} from './KeySymbol';
import {LoadingMark} from './LoadingMark';
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {useModalDismiss} from './useModalDismiss';
import {useSizeClass} from './layout';
import {useWindowDimensions} from './windowMetrics';
import {useModalEscape} from '../keys/useModalEscape';
import {CHROME_MAX_SCALE} from './textScale';
import {
  keyEventLabel,
  sortedModifiers,
  supportsKey,
  type KeyModifier,
  type TerminalKeyController,
  type TerminalKeyEvent,
} from './terminalKeys';

type PanelSharedProps = {
  control: TerminalKeyController;
  pal: Palette;
  lang: Lang;
};

type FeedbackProps = PanelSharedProps & {modifiers?: KeyModifier[]};

function keyStatus({control, lang, modifiers}: FeedbackProps) {
  const zh = lang === 'zh';
  const {busy, message, lastKey} = control;
  if (busy) return {text: zh ? '发送中' : 'Sending', chord: lastKey};
  if (modifiers?.length && !control.uncertain) {
    return {text: zh ? '选择下一个键' : 'Choose a key', chord: keyEventLabel({key: '…', modifiers})};
  }
  if (message === 'sent') return {text: zh ? '已发送' : 'Sent', chord: lastKey};
  if (message) {
    const reasons: Record<string, string> = {
      uncertain: zh ? '未确认，请先查看终端' : 'Unconfirmed. Check terminal',
      stale: zh ? '按键已过期，请重新选择' : 'Select the key again',
      forbidden: zh ? '此窗格不允许输入' : 'Input not allowed',
    };
    return {text: reasons[message] ?? (zh ? '发送失败' : 'Send failed'), chord: lastKey, warning: true};
  }
  if (!control.cap) return {text: zh ? '按键不可用，可用输入栏快捷键' : 'Use the shortcuts in the input bar'};
  if (!control.cap.can_input) return {text: zh ? '此窗格未开放输入' : 'Input not shared for this pane'};
  return {text: zh ? '点按即发送，不附加回车' : 'Tap a key. No extra Return.'};
}

// The panel reserves a fixed slot. Outside it, keep the composer quiet when idle.
export function TerminalKeyFeedback(props: FeedbackProps) {
  const {control, lang, pal, modifiers} = props;
  const zh = lang === 'zh';
  const {text, chord, warning} = keyStatus(props);
  const label = chord ? text + ' · ' + chord : text;
  const preview = !!modifiers?.length && !control.uncertain && !control.busy;
  const confirmed = !preview && !control.busy && control.message === 'sent';
  const ink = warning ? pal.fg : confirmed ? '#fff' : chord ? pal.accentInk : pal.fg2;
  const backgroundColor = warning ? pal.waitingTint : confirmed ? pal.accentFill : pal.raised;
  const announcement = modifiers && !preview && control.message ? label : '';
  useEffect(() => {
    if (Platform.OS === 'ios' && announcement)
      AccessibilityInfo.announceForAccessibility(announcement);
  }, [announcement]);
  if (!modifiers && !control.message && !control.busy) return null;
  return (
    <View>
      <View testID="terminal-key-status" accessible accessibilityLabel={label}
        accessibilityLiveRegion="polite"
        style={[styles.status, {backgroundColor}]}>
        {control.busy ? <LoadingMark size={18} color={pal.fg2} accessible={false} />
          : confirmed ? <CheckIcon color={ink} />
          : <KeySymbol name={warning ? 'alert' : 'prompt'} color={ink} size={18} />}
        <Text maxFontSizeMultiplier={CHROME_MAX_SCALE} style={[styles.statusText, {color: ink}]}>{text}</Text>
        {!!chord && (
          <Text maxFontSizeMultiplier={CHROME_MAX_SCALE} style={[styles.chord, {color: ink}]}>{chord}</Text>
        )}
      </View>
      {control.uncertain && !control.busy && (
        <View style={styles.row}>
          {control.canRetry && (
            <TouchableOpacity testID="terminal-key-retry" style={styles.action}
              accessibilityRole="button" onPress={control.retry}>
              <Text maxFontSizeMultiplier={CHROME_MAX_SCALE} style={[styles.actionLabel, {color: pal.accentInk}]}>
                {zh ? '重试同一按键' : 'Retry same key'}
              </Text>
            </TouchableOpacity>
          )}
          <TouchableOpacity testID="terminal-key-resume" style={styles.action}
            accessibilityRole="button" onPress={control.resume}>
            <Text maxFontSizeMultiplier={CHROME_MAX_SCALE} style={[styles.actionLabel, {color: pal.fg}]}>
              {zh ? '不重试，继续操作' : 'Continue without retry'}
            </Text>
          </TouchableOpacity>
        </View>
      )}
    </View>
  );
}

const shortcuts = [
  {key: 'c', icon: 'interrupt', en: 'Interrupt', zh: '中断'},
  {key: 'd', icon: 'eof', en: 'End input', zh: '结束输入'},
  {key: 'l', icon: 'clear', en: 'Clear', zh: '清屏'},
  {key: 'r', icon: 'history', en: 'History', zh: '历史搜索'},
] as const;
const modifiers = ['control', 'alt', 'shift'] as const;
const categories = ['navigation', 'function', 'characters'] as const;
const shortLabels: Record<string, string> = {PageUp: 'PgUp', PageDown: 'PgDn'};
const arrowNames: Record<string, string> = {
  ArrowUp: '向上', ArrowDown: '向下', ArrowLeft: '向左', ArrowRight: '向右',
};

export function TerminalKeyPanel({
  visible, onClose, onDismiss, control, enabled, pane, pal, lang,
}: PanelSharedProps & {
  visible: boolean;
  onClose: () => void;
  onDismiss?: () => void;
  enabled: boolean;
  pane?: string;
}) {
  const dismissed = useModalDismiss(visible, onDismiss);
  useModalEscape(visible, onClose);
  const [group, setGroup] = useState<typeof categories[number]>('navigation');
  const [mods, setMods] = useState<KeyModifier[]>([]);
  const {width, height, fontScale} = useWindowDimensions();
  const regular = useSizeClass() === 'regular';
  const insets = useSafeAreaInsets();
  const zh = lang === 'zh';
  useEffect(() => {
    setMods([]);
  }, [visible, pane, enabled, control.cap?.can_input, control.cap?.context.pane_binding, control.cap?.context.boot]);
  useEffect(() => {
    const sub = AppState.addEventListener('change', s => {
      if (s !== 'active') setMods([]);
    });
    return () => sub.remove();
  }, []);

  const scale = Math.min(Math.max(fontScale, 1), CHROME_MAX_SCALE);
  const bottom = Math.max(insets.bottom, 12);
  const panelWidth = Math.min(width - insets.left - insets.right - 24, 480);
  const panelHeight = Math.min(height - insets.top - bottom - 12, 548 + (scale - 1) * 176);
  const contentWidth = panelWidth - 32;
  const narrow = contentWidth < 288 * scale;
  const pin = panelHeight >= 440 && !narrow;
  const chars = group === 'characters';
  const columns = Math.max(1, Math.min(chars ? 6 : 4,
    Math.floor((contentWidth + 8) / ((chars ? 44 : 64) * scale + 8))));
  const span = (count: number) => (contentWidth + 8) / count - 8;
  const keyWidth = span(columns);
  const keys = control.cap?.keys?.filter(k => k.group === group) ?? [];
  const maySend = enabled && !!control.cap?.can_input && !control.busy && !control.uncertain;
  const send = (event: TerminalKeyEvent) => {
    Haptics.select();
    setMods([]);
    control.fire(event);
  };
  const recent = (label: string) => !mods.length && control.lastKey === label &&
    (control.busy || control.message === 'sent');
  const face = (supported: boolean, active: boolean, base = pal.surface) => ({
    backgroundColor: active ? pal.accentFill : base,
    borderColor: active ? pal.accentFill : pal.divLoud,
    opacity: (maySend && supported) || active ? 1 : 0.4,
  });
  const chrome = (
    <View testID="terminal-keys-chrome" style={styles.chrome}>
      <View testID="terminal-quick-combos" style={styles.row}>
        {shortcuts.map(item => {
          const event: TerminalKeyEvent = {key: item.key, modifiers: ['control']};
          const key = control.cap?.keys?.find(k => k.key === item.key);
          const supported = !!key && supportsKey(key, event.modifiers);
          const label = keyEventLabel(event);
          const purpose = zh ? item.zh : item.en;
          const active = recent(label) && supported;
          const ink = active ? '#fff' : pal.fg;
          const icon = active ? ink : pal.accentInk;
          return (
            <TouchableOpacity key={item.key} testID={'terminal-quick-ctrl-' + item.key}
              accessibilityRole="button" accessibilityLabel={label + ', ' + purpose}
              accessibilityState={{disabled: !maySend || !supported}}
              disabled={!maySend || !supported} onPress={() => send(event)}
              style={[styles.key, styles.shortcut, face(supported, active), {width: span(narrow ? 2 : 4)}]}>
              {item.icon === 'history' ? <HistoryIcon color={icon} /> : <KeySymbol name={item.icon} color={icon} />}
              <Text maxFontSizeMultiplier={CHROME_MAX_SCALE} style={[styles.purpose, {color: ink}]}>{purpose}</Text>
              <Text maxFontSizeMultiplier={CHROME_MAX_SCALE} style={[styles.shortcutLabel, {color: active ? ink : pal.fg2}]}>
                {'Ctrl+' + item.key.toUpperCase()}
              </Text>
            </TouchableOpacity>
          );
        })}
      </View>
      <View style={styles.row}>
        {modifiers.map(mod => {
          const selected = mods.includes(mod);
          const color = selected ? '#fff' : pal.fg;
          const name = mod === 'control' ? 'Ctrl' : mod === 'alt' ? 'Alt' : 'Shift';
          return (
            <TouchableOpacity key={mod} testID={'terminal-modifier-' + mod}
              accessibilityRole="button" accessibilityLabel={name}
              accessibilityState={{selected, disabled: !maySend}}
              disabled={!maySend}
              onPress={() => {
                Haptics.select();
                setMods(m => m.includes(mod) ? m.filter(v => v !== mod) : [...m, mod]);
              }}
              style={[styles.key, styles.modifier, narrow && styles.vertical, face(true, selected, pal.raised)]}>
              <KeySymbol name={mod} color={color} size={18} />
              <Text maxFontSizeMultiplier={CHROME_MAX_SCALE} style={[styles.modLabel, {color}]}>{name}</Text>
            </TouchableOpacity>
          );
        })}
      </View>
      <View style={[styles.categories, {backgroundColor: pal.raised}]}>
        {categories.map((id, index) => {
          const label = (zh ? ['导航', 'F1–F12', '字符']
            : narrow ? ['Nav', 'F1–F12', 'ABC'] : ['Navigation', 'F1–F12', 'Characters'])[index];
          const selected = group === id;
          return (
            <TouchableOpacity key={id} testID={'terminal-category-' + id}
              accessibilityRole="tab" accessibilityState={{selected}}
              accessibilityLabel={zh ? label : ['Navigation', 'Function keys', 'Characters'][index]}
              style={[styles.tab, selected && {backgroundColor: pal.surface, borderColor: pal.divider}]}
              onPress={() => setGroup(id)}>
              <Text maxFontSizeMultiplier={CHROME_MAX_SCALE}
                style={[styles.tabLabel, {color: selected ? pal.fg : pal.fg2}]}>{label}</Text>
            </TouchableOpacity>
          );
        })}
      </View>
    </View>
  );
  return (
    <Modal visible={visible} transparent animationType="slide"
      supportedOrientations={MODAL_ORIENTATIONS} onRequestClose={onClose} onDismiss={dismissed}>
      <TouchableOpacity accessible={false} activeOpacity={1} onPress={onClose}
        style={[styles.backdrop, regular && styles.trailing, {
          paddingBottom: bottom,
          paddingLeft: insets.left + 12, paddingRight: insets.right + 12,
        }]}>
        <View key={fontScale} testID="terminal-keys-panel"
          accessibilityViewIsModal onAccessibilityEscape={onClose}
          onStartShouldSetResponder={() => true}
          style={[styles.panel, {width: panelWidth, height: panelHeight, backgroundColor: pal.surface}]}>
          <View style={styles.header}>
            <Text accessibilityRole="header" maxFontSizeMultiplier={CHROME_MAX_SCALE}
              numberOfLines={1} style={[styles.title, {color: pal.fg}]}>
              {zh ? '终端按键' : 'Terminal keys'}
            </Text>
            {!!pane && (
              <Text numberOfLines={1} maxFontSizeMultiplier={CHROME_MAX_SCALE}
                accessibilityLabel={(zh ? '窗格 ' : 'Pane ') + pane}
                style={[styles.target, {color: pal.fg2, backgroundColor: pal.raised}]}>{pane}</Text>
            )}
            <TouchableOpacity testID="terminal-keys-close" accessibilityRole="button"
              accessibilityLabel={zh ? '关闭按键面板' : 'Close terminal keys'}
              style={styles.close} onPress={onClose}>
              <CloseIcon color={pal.fg2} size={22} />
            </TouchableOpacity>
          </View>
          <TerminalKeyFeedback control={control} modifiers={mods} pal={pal} lang={lang} />
          {pin && chrome}
          <ScrollView testID="terminal-keys-scroll" style={[styles.scroll, pin && styles.gridTop]} key={pin ? group : 'combined'}
            keyboardShouldPersistTaps="always" contentContainerStyle={styles.body}>
            {!pin && chrome}
            {chars && (
              <Text maxFontSizeMultiplier={CHROME_MAX_SCALE} style={[styles.alias, {color: pal.fg2}]}>
                {zh ? 'Ctrl+I = Tab，Ctrl+M = 回车，Ctrl+[ = Esc' : 'Ctrl+I = Tab, Ctrl+M = Return, Ctrl+[ = Esc'}
              </Text>
            )}
            <View style={styles.row}>
              {keys.map(k => {
                const supported = supportsKey(k, mods);
                const event = {key: k.key, modifiers: sortedModifiers(mods)};
                const label = keyEventLabel(event);
                const active = recent(label) && supported;
                const ink = active ? '#fff' : pal.fg;
                const arrow = k.key.startsWith('Arrow') && hasKeySymbol(k.key);
                const legend = zh ? k.label_zh : k.key === 'Backspace' && keyWidth < 74 * scale ? 'Bksp' : shortLabels[k.key] ?? k.label;
                const spoken = zh ? keyEventLabel({...event, key: arrowNames[k.key] ?? k.label_zh}) : label;
                const wide = columns === 4 && k.key === 'Space' && keys.length % 4 === 3;
                return (
                  <TouchableOpacity key={k.key} testID={'terminal-key-' + k.key}
                    accessibilityRole="button"
                    accessibilityLabel={spoken + (supported ? '' : zh ? '，当前终端不支持此组合' : ', unsupported combination')}
                    accessibilityState={{disabled: !maySend || !supported}}
                    disabled={!maySend || !supported}
                    style={[styles.key, face(supported, active), {width: wide ? keyWidth * 2 + 8 : keyWidth}]}
                    onPress={() => send(event)}>
                    {hasKeySymbol(k.key) && <KeySymbol name={k.key} color={ink} size={arrow ? 24 : 20} />}
                    {!arrow && (
                      <Text maxFontSizeMultiplier={CHROME_MAX_SCALE}
                        style={[styles.keyLabel, group === 'navigation' && styles.legend, {color: ink}]}>
                        {legend}
                      </Text>
                    )}
                  </TouchableOpacity>
                );
              })}
            </View>
          </ScrollView>
        </View>
      </TouchableOpacity>
    </Modal>
  );
}

const styles = StyleSheet.create({
  trailing: {alignItems: 'flex-end'},
  backdrop: {flex: 1, alignItems: 'center', justifyContent: 'flex-end', backgroundColor: 'rgba(0,0,0,0.48)'},
  panel: {borderRadius: 24, paddingHorizontal: 16, paddingTop: 8, paddingBottom: 12},
  header: {flexDirection: 'row', alignItems: 'center', gap: 8, marginBottom: 4},
  title: {fontSize: 18, fontWeight: '700', flexShrink: 1},
  target: {fontFamily: Platform.OS === 'ios' ? 'Menlo' : 'monospace', fontSize: 12, paddingHorizontal: 8, paddingVertical: 4, borderRadius: 6, maxWidth: '32%'},
  close: {width: 44, height: 44, marginLeft: 'auto', alignItems: 'center', justifyContent: 'center'},
  status: {minHeight: 36, borderRadius: 10, paddingVertical: 8, paddingHorizontal: 12, flexDirection: 'row', alignItems: 'center', gap: 8},
  statusText: {fontSize: 13, fontWeight: '500', flexShrink: 1},
  chord: {marginLeft: 'auto', fontSize: 14, fontWeight: '700', flexShrink: 1, textAlign: 'right'},
  action: {minHeight: 44, flex: 1, justifyContent: 'center', alignItems: 'center', paddingVertical: 4},
  actionLabel: {fontSize: 13, fontWeight: '600', textAlign: 'center'},
  chrome: {gap: 8, paddingTop: 12},
  row: {flexDirection: 'row', flexWrap: 'wrap', gap: 8},
  key: {minHeight: 48, minWidth: 44, borderRadius: 12, borderWidth: StyleSheet.hairlineWidth,
    justifyContent: 'center', alignItems: 'center', paddingVertical: 6, paddingHorizontal: 4, gap: 2},
  shortcut: {minHeight: 72, paddingVertical: 8},
  purpose: {fontSize: 13, fontWeight: '600', textAlign: 'center'},
  shortcutLabel: {fontSize: 12, fontWeight: '500'},
  modifier: {flex: 1, minHeight: 44, flexDirection: 'row', gap: 4},
  vertical: {flexDirection: 'column'},
  modLabel: {fontSize: 15, fontWeight: '600'},
  categories: {flexDirection: 'row', padding: 4, borderRadius: 14},
  tab: {flex: 1, minHeight: 44, borderRadius: 10, borderWidth: StyleSheet.hairlineWidth,
    borderColor: 'transparent', alignItems: 'center', justifyContent: 'center'},
  tabLabel: {fontSize: 13, fontWeight: '600', textAlign: 'center'},
  scroll: {flex: 1},
  gridTop: {marginTop: 12},
  body: {gap: 12, paddingBottom: 4},
  alias: {fontSize: 12, textAlign: 'center'},
  keyLabel: {fontSize: 16, fontWeight: '500', textAlign: 'center'},
  legend: {fontSize: 12},
});
