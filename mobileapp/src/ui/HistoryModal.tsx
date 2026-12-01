// HistoryModal — pick a previously-sent message (MOBILE §10 toolbar "↑ 历史").
// A light bottom sheet listing recent inputs (newest first); tap to load it back
// into the composer, or SWIPE a row left to reveal a Delete button (iOS-style).
// The parent owns the list + persistence. Swipe is done with RN's own
// PanResponder/Animated — no react-native-gesture-handler (bare RN, no new deps).

import React, {useRef} from 'react';
import {
  Alert,
  Animated,
  Modal,
  PanResponder,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  useWindowDimensions,
  View,
} from 'react-native';
import {Lang} from '../i18n';
import {Palette} from './theme';
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {useModalEscape} from '../keys/useModalEscape';

const hit = {top: 10, bottom: 10, left: 10, right: 10};
const DELETE_W = 78; // revealed delete-button width
// Destructive-action red (same value as the row Delete background + SettingsRow
// `danger`). Fixed, not theme-derived: it must stay red in both themes.
const DANGER = '#EF4444';

// Clearing history is destructive → confirm first and state scope explicitly.
function confirmClear(lang: Lang, onClear: () => void, onClearScope?: () => void, scopeLabel?: string) {
  if (onClearScope) {
    const scopeName = scopeLabel ? (lang === 'zh' ? `「${scopeLabel}」` : `"${scopeLabel}"`) : (lang === 'zh' ? '当前项目' : 'this project');
    Alert.alert(
      lang === 'zh' ? '清空输入历史？' : 'Clear input history?',
      lang === 'zh'
        ? `仅清空 ${scopeName} 的历史，或清空所有项目的输入历史。此操作不可撤销。`
        : `Clear only ${scopeName}, or clear history across all projects. This cannot be undone.`,
      [
        {text: lang === 'zh' ? '仅清空当前项目' : 'Clear this project', style: 'destructive', onPress: onClearScope},
        {text: lang === 'zh' ? '清空全部项目' : 'Clear all projects', style: 'destructive', onPress: onClear},
        {text: lang === 'zh' ? '取消' : 'Cancel', style: 'cancel'},
      ],
    );
    return;
  }
  Alert.alert(
    lang === 'zh' ? '清空全部项目的历史？' : 'Clear history for all projects?',
    lang === 'zh' ? '将清空所有项目的输入历史，此操作不可撤销。' : 'This removes saved history across all projects and cannot be undone.',
    [
      {text: lang === 'zh' ? '取消' : 'Cancel', style: 'cancel'},
      {text: lang === 'zh' ? '清空全部' : 'Clear all', style: 'destructive', onPress: onClear},
    ],
  );
}

// SwipeRow: horizontal drag reveals a Delete action; a tap still passes through to
// the row (onMoveShouldSet only claims clearly-horizontal gestures, so vertical
// ScrollView scrolls and taps are untouched).
function SwipeRow({
  pal,
  lang,
  onDelete,
  children,
}: {
  pal: Palette;
  lang: Lang;
  onDelete: () => void;
  children: React.ReactNode;
}) {
  const tx = useRef(new Animated.Value(0)).current;
  const open = useRef(0); // last settled offset (0 or -DELETE_W)
  const [revealed, setRevealed] = React.useState(false);
  const spring = (to: number) => {
    open.current = to;
    setRevealed(to !== 0);
    Animated.spring(tx, {toValue: to, useNativeDriver: true, bounciness: 0, speed: 20}).start();
  };
  const settle = (dx: number) => spring(open.current + dx < -DELETE_W / 2 ? -DELETE_W : 0);
  const pan = useRef(
    PanResponder.create({
      // Claim as soon as the drag is clearly horizontal…
      onMoveShouldSetPanResponder: (_, g) =>
        Math.abs(g.dx) > 6 && Math.abs(g.dx) > Math.abs(g.dy),
      onMoveShouldSetPanResponderCapture: (_, g) =>
        Math.abs(g.dx) > 6 && Math.abs(g.dx) > Math.abs(g.dy),
      // …and DON'T let the enclosing ScrollView steal it mid-swipe (that was the
      // "slides half-out then snaps back" jitter).
      onPanResponderTerminationRequest: () => false,
      onPanResponderMove: (_, g) => {
        const next = Math.min(0, Math.max(-DELETE_W, open.current + g.dx));
        tx.setValue(next);
      },
      onPanResponderRelease: (_, g) => settle(g.dx),
      onPanResponderTerminate: (_, g) => settle(g.dx),
    }),
  ).current;
  return (
    <View>
      <View
        style={styles.deleteBg}
        accessibilityElementsHidden={!revealed}
        importantForAccessibility={revealed ? 'auto' : 'no-hide-descendants'}>
        <TouchableOpacity
          onPress={onDelete}
          hitSlop={hit}
          accessibilityRole="button"
          accessibilityLabel={lang === 'zh' ? '删除' : 'Delete'}
          style={styles.deleteBtn}>
          <Text style={styles.deleteText}>{lang === 'zh' ? '删除' : 'Delete'}</Text>
        </TouchableOpacity>
      </View>
      <Animated.View
        style={{transform: [{translateX: tx}], backgroundColor: pal.raised}}
        {...pan.panHandlers}>
        {children}
      </Animated.View>
    </View>
  );
}

export function HistoryModal({
  visible,
  history,
  pal,
  lang,
  scopeLabel,
  onPick,
  onDelete,
  onClear,
  onClearScope,
  onClose,
}: {
  visible: boolean;
  history: string[];
  pal: Palette;
  lang: Lang;
  scopeLabel?: string;
  onPick: (text: string) => void;
  onDelete: (index: number) => void;
  onClear: () => void;
  onClearScope?: () => void;
  onClose: () => void;
}) {
  const {height: screenH} = useWindowDimensions();
  useModalEscape(visible, onClose);
  return (
    <Modal supportedOrientations={MODAL_ORIENTATIONS} visible={visible} transparent animationType="slide" onRequestClose={onClose}>
      <TouchableOpacity accessible={false} style={styles.backdrop} activeOpacity={1} onPress={onClose}>
        <View onStartShouldSetResponder={() => true} style={[styles.sheet, {backgroundColor: pal.surface, borderColor: pal.divLoud, maxHeight: Math.round(screenH * 0.72)}]}>
          <View style={styles.head}>
            <Text style={[styles.title, {color: pal.fg}]}>{lang === 'zh' ? '历史' : 'History'}</Text>
            {history.length > 0 && (
              <TouchableOpacity
                onPress={() => confirmClear(lang, onClear, onClearScope, scopeLabel)}
                hitSlop={hit}
                accessibilityRole="button"
                testID="history-clear">
                {/* Danger red, NOT pal.fg3 — the tertiary tone (~34%) made a live,
                    tappable button read as permanently disabled (user report). Red
                    matches the row Delete action + SettingsRow `danger`: this is a
                    destructive control, and it must LOOK enabled. */}
                <Text style={[styles.clear, {color: DANGER}]}>{lang === 'zh' ? '清空' : 'Clear'}</Text>
              </TouchableOpacity>
            )}
          </View>
          {history.length === 0 ? (
            <Text style={[styles.empty, {color: pal.fg3}]}>
              {lang === 'zh' ? '还没有发送过消息' : 'No messages sent yet'}
            </Text>
          ) : (
            <ScrollView
              testID="history-list"
              style={[styles.list, {backgroundColor: pal.raised}]}
              keyboardShouldPersistTaps="always">
              {history.map((h, i) => (
                <SwipeRow key={`${i}-${h}`} pal={pal} lang={lang} onDelete={() => onDelete(i)}>
                  <TouchableOpacity
                    testID={`history-row-${i}`}
                    accessibilityRole="button"
                    accessibilityActions={[{name: 'delete', label: lang === 'zh' ? '删除' : 'Delete'}]}
                    onAccessibilityAction={e => {
                      if (e.nativeEvent.actionName === 'delete') onDelete(i);
                    }}
                    onPress={() => onPick(h)}
                    style={[styles.row, {borderBottomColor: pal.divider}]}>
                    <Text style={[styles.rowText, {color: pal.fg}]} numberOfLines={2}>
                      {h}
                    </Text>
                  </TouchableOpacity>
                </SwipeRow>
              ))}
            </ScrollView>
          )}
        </View>
      </TouchableOpacity>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: {flex: 1, backgroundColor: 'rgba(0,0,0,0.55)', justifyContent: 'flex-end', alignItems: 'center'},
  sheet: {width: '100%', maxWidth: 560, borderTopLeftRadius: 16, borderTopRightRadius: 16, borderWidth: StyleSheet.hairlineWidth, paddingHorizontal: 16, paddingTop: 14, paddingBottom: 28},
  head: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', marginBottom: 8},
  title: {fontSize: 16, fontWeight: '700'},
  clear: {fontSize: 13, fontWeight: '600'},
  empty: {fontSize: 13, textAlign: 'center', paddingVertical: 28},
  list: {marginTop: 2, borderRadius: 12, overflow: 'hidden'},
  row: {paddingHorizontal: 14, paddingVertical: 13, borderBottomWidth: StyleSheet.hairlineWidth},
  rowText: {fontSize: 15, lineHeight: 21},
  // delete action sits BEHIND the row, revealed as it slides left.
  deleteBg: {position: 'absolute', top: 0, bottom: 0, right: 0, width: DELETE_W, alignItems: 'center', justifyContent: 'center', backgroundColor: DANGER},
  deleteBtn: {flex: 1, width: DELETE_W, alignItems: 'center', justifyContent: 'center'},
  deleteText: {color: '#fff', fontSize: 13, fontWeight: '700'},
});
