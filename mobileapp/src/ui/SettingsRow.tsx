// SettingsRow / SettingsGroup / PickerSheet — Moshi-style grouped preferences:
// labelled section cards of rows, each with a leading outline icon, a title, and a
// right-side affordance (current value + chevron for a drill-in, a toggle, or a
// plain action). Multi-option settings collapse to one value+chevron row that
// opens a PickerSheet, instead of spilling a long inline radio list.

import React, {useEffect, useRef, useState} from 'react';
import {Animated, Easing, Modal, Pressable, ScrollView, StyleSheet, Switch, Text, TouchableOpacity, useWindowDimensions, View} from 'react-native';
import {SafeAreaView, useSafeAreaInsets} from 'react-native-safe-area-context';
import {SIcon, IconName} from './SettingsIcons';
import {TestIds} from '../constants/testIds';
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {useModalEscape} from '../keys/useModalEscape';

const ACCENT = '#06B6D4';
const SELECTED_TINT = 'rgba(6,182,212,0.12)'; // current option's row highlight

// onInfo puts a ⓘ beside the heading. A group can be named something only the product
// knows — "HQ records" means nothing until someone tells you what HQ keeps — and the
// answer is a paragraph, which is too much for a subtitle on every row and too little to
// deserve a page. Tapping the heading opens it; nobody who already knows pays for it.
export function SettingsGroup({
  title,
  pal,
  onInfo,
  infoLabel,
  children,
}: {
  category?: import('../screens/SettingsLayout').Category;
  title?: string;
  pal: any;
  onInfo?: () => void;
  infoLabel?: string;
  children: React.ReactNode;
}) {
  const heading = !!title && (
    <View style={styles.groupHead}>
      <Text style={[styles.groupTitle, {color: pal.fg3}]}>{title.toUpperCase()}</Text>
      {!!onInfo && <Text style={[styles.groupInfo, {color: pal.fg3}]}>ⓘ</Text>}
    </View>
  );
  return (
    <View style={styles.group}>
      {onInfo ? (
        <TouchableOpacity
          accessibilityRole="button"
          accessibilityLabel={infoLabel ?? title}
          activeOpacity={0.6}
          hitSlop={{top: 6, bottom: 6, left: 6, right: 16}}
          onPress={onInfo}>
          {heading}
        </TouchableOpacity>
      ) : (
        heading
      )}
      <View style={[styles.card, {backgroundColor: pal.surface, borderColor: pal.divider}]}>{children}</View>
    </View>
  );
}

export function SettingsRow({
  testID,
  icon,
  label,
  sub,
  value,
  pal,
  onPress,
  toggle,
  onToggle,
  toggleDisabled,
  disabledReason,
  chevron,
  danger,
  divider,
  right,
  inset,
}: {
  testID?: string;
  icon?: IconName;
  label: string;
  sub?: string;
  value?: string;
  pal: any;
  onPress?: () => void;
  toggle?: boolean;
  onToggle?: (v: boolean) => void;
  toggleDisabled?: boolean;
  disabledReason?: string;
  chevron?: boolean;
  danger?: boolean;
  divider?: boolean;
  right?: React.ReactNode;
  // A setting under the row above it (Needs you / Finished under Push notifications):
  // no icon of its own, but the icon column is kept, so its text lines up with the
  // parent's instead of sticking out to its left (%6, F10, 2026-10-06).
  inset?: boolean;
}) {
  const switchRow = toggle !== undefined && right == null;
  const labelColor = danger ? '#EF4444' : pal.fg;
  const inner = (
    <View style={[styles.row, divider && {borderBottomColor: pal.divider, borderBottomWidth: StyleSheet.hairlineWidth}]}>
      {icon ? (
        <View style={styles.iconWrap}>
          <SIcon name={icon} size={21} color={danger ? '#EF4444' : pal.fg2} />
        </View>
      ) : (
        inset && <View testID="settings-row-inset" style={styles.iconWrap} />
      )}
      <View style={styles.textWrap} accessibilityElementsHidden={switchRow}
        importantForAccessibility={switchRow ? 'no-hide-descendants' : 'auto'}>
        <Text style={[styles.label, {color: labelColor}]} numberOfLines={2}>
          {label}
        </Text>
        {!!sub && (
          <Text style={[styles.sub, {color: pal.fg3}]} numberOfLines={2}>
            {sub}
          </Text>
        )}
      </View>
      {right ??
        (toggle !== undefined ? (
          <Switch value={toggle} onValueChange={onToggle} disabled={toggleDisabled}
            accessibilityLabel={label}
            accessibilityHint={[sub, toggleDisabled && disabledReason].filter(Boolean).join('. ') || undefined}
            accessibilityState={{checked: toggle, disabled: !!toggleDisabled}} />
        ) : (
          <View style={styles.rightWrap}>
            {!!value && (
              <Text style={[styles.value, {color: pal.fg3}]} numberOfLines={1}>
                {value}
              </Text>
            )}
            {chevron && <Text style={[styles.chev, {color: pal.fg3}]}>›</Text>}
          </View>
        ))}
    </View>
  );
  return onPress ? (
    <TouchableOpacity testID={testID} activeOpacity={0.6} onPress={onPress} accessibilityRole="button"
      accessibilityLabel={[label, value].filter(Boolean).join(', ')} accessibilityHint={sub}>
      {inner}
    </TouchableOpacity>
  ) : (
    inner
  );
}

// SheetShell — the bottom sheet both PickerSheet and InfoSheet ride in.
//
// Animate the backdrop and the sheet SEPARATELY: the dim fades in place while the
// panel slides up from the bottom. RN's Modal animationType="slide" instead slid
// the WHOLE modal (dim included) up together, so mid-animation you saw a gray
// curtain sweeping up over the lower half with no panel — reading as a janky
// half-screen overlay. `mounted` keeps the Modal alive through the exit animation.
// SHEET_TOP_GAP keeps a strip of the dimmed page visible above a sheet at its tallest,
// so the sheet still reads as a sheet and a tap there closes it.
const SHEET_TOP_GAP = 24;

export function SheetShell({
  visible,
  pal,
  onClose,
  children,
}: {
  visible: boolean;
  pal: any;
  onClose: () => void;
  children: React.ReactNode;
}) {
  const [mounted, setMounted] = useState(visible);
  const [sheetH, setSheetH] = useState(0);
  useModalEscape(visible, onClose);
  // The sheet never grows past the window, less the top safe area and a margin: a
  // landscape phone is ~400pt high, and the server details sheet (a fixed 620pt scroll)
  // rose past the top of the screen with its header and first group unreachable (%6,
  // F14, 2026-10-06). Content taller than this scrolls inside the sheet.
  const {height: windowH} = useWindowDimensions();
  const {top: topInset} = useSafeAreaInsets();
  const sheetMaxH = Math.max(windowH - topInset - SHEET_TOP_GAP, 160);
  const prog = useRef(new Animated.Value(0)).current;

  useEffect(() => {
    if (visible) {
      setMounted(true);
      Animated.timing(prog, {toValue: 1, duration: 240, easing: Easing.out(Easing.cubic), useNativeDriver: true}).start();
    } else if (mounted) {
      Animated.timing(prog, {toValue: 0, duration: 180, easing: Easing.in(Easing.cubic), useNativeDriver: true}).start(({finished}) => {
        if (finished) setMounted(false);
      });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [visible]);

  if (!mounted) return null;

  const translateY = prog.interpolate({inputRange: [0, 1], outputRange: [sheetH || 800, 0]});

  return (
    <Modal supportedOrientations={MODAL_ORIENTATIONS} visible={mounted} transparent animationType="none" onRequestClose={onClose}>
      <View style={styles.fill}>
        {/* dim: fades in place, never slides */}
        <Animated.View style={[StyleSheet.absoluteFill, styles.dim, {opacity: prog}]}>
          <Pressable style={styles.fill} onPress={onClose} />
        </Animated.View>
        {/* sheet: an ELEVATED surface (pal.surface, lighter than the page) that slides
            up from the bottom; measured once so the slide starts fully off-screen. */}
        <Animated.View style={[styles.sheetWrap, {transform: [{translateY}]}]}>
          {/* A plain View, never a Pressable. It used to be a do-nothing Pressable, a
              "tap-catcher" from when the sheet sat INSIDE the dismissing dim (#196); the dim
              is a sibling now, so a touch on the sheet never reaches it. And the Pressable
              claimed every touch that began on the sheet, so a ScrollView inside could not
              be dragged: the server details sheet did not scroll in portrait or landscape,
              its last group out of reach (%6, F15, 2026-10-06). A View is not an
              accessibility element by default, so the options below stay separate. */}
          <View
            onLayout={e => setSheetH(e.nativeEvent.layout.height)}
            style={[styles.sheet, {backgroundColor: pal.surface, borderTopColor: pal.divider, maxHeight: sheetMaxH}]}
            testID="sheet-shell">
            <SafeAreaView edges={['bottom']} style={styles.sheetBody}>
              <View style={styles.sheetHandle}>
                <View style={[styles.grabber, {backgroundColor: pal.divider}]} />
              </View>
              {children}
            </SafeAreaView>
          </View>
        </Animated.View>
      </View>
    </Modal>
  );
}

// PickerSheet — a bottom sheet listing the options for a single setting; tap one
// to select + dismiss. Used by the value+chevron rows (theme/font/language/mode).
export function PickerSheet<T extends string>({
  visible,
  title,
  options,
  selected,
  pal,
  onSelect,
  onClose,
}: {
  visible: boolean;
  title: string;
  options: {key: T; label: string; sub?: string}[];
  selected: T;
  pal: any;
  onSelect: (key: T) => void;
  onClose: () => void;
}) {
  return (
    <SheetShell visible={visible} pal={pal} onClose={onClose}>
      <Text style={[styles.sheetTitle, {color: pal.fg2}]}>{title}</Text>
      <View style={[styles.sheetSep, {backgroundColor: pal.divider}]} />
      {options.map((o, i) => {
        const sel = selected === o.key;
        return (
          <TouchableOpacity
            key={o.key}
            // each option is its OWN accessibility element: a button whose
            // label carries the option (+ sub) and whose state says selected —
            // VoiceOver reads "System, selected, button", and Appium can tap
            // one option instead of the whole merged sheet.
            accessible
            accessibilityRole="button"
            accessibilityLabel={o.sub ? `${o.label}, ${o.sub}` : o.label}
            accessibilityState={{selected: sel}}
            testID={`${TestIds.settings.pickerOption}-${o.key}`}
            activeOpacity={0.6}
            onPress={() => {
              onSelect(o.key);
              onClose();
            }}
            style={[
              styles.pickRow,
              sel && {backgroundColor: SELECTED_TINT},
              i < options.length - 1 && {borderBottomColor: pal.divider, borderBottomWidth: StyleSheet.hairlineWidth},
            ]}>
            <View style={styles.textWrap}>
              <Text style={[styles.pickLabel, {color: sel ? ACCENT : pal.fg}]}>{o.label}</Text>
              {!!o.sub && <Text style={[styles.sub, {color: pal.fg3}]}>{o.sub}</Text>}
            </View>
            {sel && <Text style={styles.check}>✓</Text>}
          </TouchableOpacity>
        );
      })}
    </SheetShell>
  );
}

// InfoSheet — the same sheet used to EXPLAIN rather than to choose: a title, a lead
// paragraph, a few named things, and an optional note at the foot. It exists because a
// settings group can be named something only the product knows ("HQ records"), and a
// heading cannot carry its own definition.
export function InfoSheet({
  visible,
  title,
  lead,
  items,
  note,
  doneLabel,
  pal,
  onClose,
}: {
  visible: boolean;
  title: string;
  lead?: string;
  items: {label: string; body: string}[];
  note?: string;
  doneLabel: string;
  pal: any;
  onClose: () => void;
}) {
  return (
    <SheetShell visible={visible} pal={pal} onClose={onClose}>
      <View style={styles.infoHead}>
        <Text style={[styles.infoTitle, {color: pal.fg}]}>{title}</Text>
        <TouchableOpacity accessibilityRole="button" onPress={onClose} hitSlop={{top: 10, bottom: 10, left: 10, right: 10}}>
          <Text style={[styles.infoDone, {color: ACCENT}]}>{doneLabel}</Text>
        </TouchableOpacity>
      </View>
      <ScrollView showsVerticalScrollIndicator={false}>
        {!!lead && <Text style={[styles.infoLead, {color: pal.fg2}]}>{lead}</Text>}
        <View style={styles.infoItems}>
          {items.map(it => (
            <View key={it.label} style={styles.infoItem}>
              <View style={styles.textWrap}>
                <Text style={[styles.infoItemLabel, {color: pal.fg}]}>{it.label}</Text>
                <Text style={[styles.infoItemBody, {color: pal.fg2}]}>{it.body}</Text>
              </View>
            </View>
          ))}
        </View>
        {!!note && (
          <View style={[styles.infoNote, {borderColor: pal.divider}]}>
            <Text style={[styles.infoItemBody, {color: pal.fg2}]}>{note}</Text>
          </View>
        )}
      </ScrollView>
    </SheetShell>
  );
}

const styles = StyleSheet.create({
  group: {marginBottom: 22},
  groupHead: {flexDirection: 'row', alignItems: 'center', marginBottom: 8, marginLeft: 16},
  groupTitle: {fontSize: 11.5, fontWeight: '700', letterSpacing: 0.6},
  groupInfo: {fontSize: 12.5, marginLeft: 5},
  card: {borderRadius: 12, borderWidth: StyleSheet.hairlineWidth, overflow: 'hidden'},
  row: {flexDirection: 'row', alignItems: 'center', paddingHorizontal: 14, paddingVertical: 13, minHeight: 52},
  iconWrap: {width: 30, alignItems: 'center', marginRight: 8},
  textWrap: {flex: 1, minWidth: 0},
  label: {fontSize: 16},
  sub: {fontSize: 12.5, marginTop: 2, lineHeight: 17},
  rightWrap: {flexDirection: 'row', alignItems: 'center', marginLeft: 8, flexShrink: 1},
  value: {fontSize: 15, flexShrink: 1},
  chev: {fontSize: 20, fontWeight: '300', marginLeft: 6},
  check: {color: ACCENT, fontSize: 18, fontWeight: '700', marginLeft: 10},
  fill: {flex: 1},
  // a noticeably stronger dim so the modal clearly takes focus (0.4 black over a
  // dark page was nearly invisible). Its opacity is animated 0→1 in place.
  dim: {backgroundColor: 'rgba(0,0,0,0.5)'},
  // pins the sliding sheet to the bottom, centered (not edge-to-edge) on iPad/wide.
  sheetWrap: {position: 'absolute', left: 0, right: 0, bottom: 0, alignItems: 'center'},
  // flexShrink lets a scroll inside the sheet take what is left under its maxHeight.
  sheetBody: {flexShrink: 1},
  sheet: {
    width: '100%',
    maxWidth: 520, // centered, not edge-to-edge, on iPad/wide
    alignSelf: 'center',
    borderTopLeftRadius: 20,
    borderTopRightRadius: 20,
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingBottom: 6,
    shadowColor: '#000',
    shadowOpacity: 0.3,
    shadowRadius: 18,
    shadowOffset: {width: 0, height: -4},
    elevation: 16,
  },
  sheetHandle: {alignItems: 'center', paddingTop: 8, paddingBottom: 4},
  grabber: {width: 38, height: 5, borderRadius: 3},
  sheetTitle: {fontSize: 13, fontWeight: '600', textAlign: 'center', paddingVertical: 8},
  sheetSep: {height: StyleSheet.hairlineWidth},
  pickRow: {flexDirection: 'row', alignItems: 'center', paddingHorizontal: 18, paddingVertical: 15, minHeight: 56},
  pickLabel: {fontSize: 16.5},
  infoHead: {flexDirection: 'row', alignItems: 'baseline', paddingHorizontal: 20, paddingTop: 2, paddingBottom: 6},
  infoTitle: {fontSize: 20, fontWeight: '700', flex: 1},
  infoDone: {fontSize: 15, fontWeight: '600'},
  infoLead: {fontSize: 13.5, lineHeight: 19, paddingHorizontal: 20},
  infoItems: {paddingHorizontal: 20, paddingTop: 14, gap: 14},
  infoItem: {flexDirection: 'row', alignItems: 'flex-start'},
  infoItemLabel: {fontSize: 15, fontWeight: '600'},
  infoItemBody: {fontSize: 13, lineHeight: 18, marginTop: 2},
  infoNote: {marginHorizontal: 20, marginTop: 18, marginBottom: 6, padding: 12, borderRadius: 10, borderWidth: StyleSheet.hairlineWidth},
});
