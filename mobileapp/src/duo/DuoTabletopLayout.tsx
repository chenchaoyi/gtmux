import React from 'react';
import {ScrollView, StyleSheet, TouchableOpacity, View} from 'react-native';
import {useSafeAreaInsets} from 'react-native-safe-area-context';
import {Lang} from '../i18n';
import {ChromeText} from '../ui/ChromeText';
import {CHROME_MAX_SCALE} from '../ui/textScale';
import {Palette} from '../ui/theme';
import {DevicePosture} from './posture';

export interface TabletopQuickKey {
  id: string;
  label: string;
  a11yEn: string;
  a11yZh: string;
  keyName: string;
}

export const TABLETOP_QUICK_KEYS: readonly TabletopQuickKey[] = [
  {id: 'esc', label: 'Esc', a11yEn: 'Send Escape', a11yZh: '发送 Esc', keyName: 'Escape'},
  {id: 'ctrlc', label: 'Ctrl+C', a11yEn: 'Send Ctrl+C interrupt', a11yZh: '发送 Ctrl+C 中断', keyName: 'C-c'},
  {id: 'tab', label: 'Tab', a11yEn: 'Send Tab', a11yZh: '发送 Tab', keyName: 'Tab'},
  {id: 'up', label: '↑', a11yEn: 'Send Up arrow', a11yZh: '发送方向上', keyName: 'Up'},
  {id: 'down', label: '↓', a11yEn: 'Send Down arrow', a11yZh: '发送方向下', keyName: 'Down'},
  {id: 'enter', label: '⏎', a11yEn: 'Send Enter', a11yZh: '发送回车', keyName: 'Enter'},
];

/**
 * Half-folded tabletop flex layout for iPhone Duo (`partiallyOpen`):
 * places unobstructed live session output above the horizontal hinge crease
 * and an ergonomic control deck (quick terminal keys + approvals + composer)
 * on the flat bottom half.
 */
export function DuoTabletopLayout({
  posture,
  pal,
  lang,
  topContent,
  bottomControls,
  inputEnabled,
  onSendQuickKey,
  keyEnabled,
}: {
  posture: DevicePosture;
  pal: Palette;
  lang: Lang;
  topContent: React.ReactNode;
  bottomControls: React.ReactNode;
  inputEnabled: boolean;
  keyEnabled?: (keyName: string) => boolean;
  onSendQuickKey?: (keyName: string) => void;
}) {
  const insets = useSafeAreaInsets();
  // Account for the top safe-area inset applied by the surrounding SafeAreaView so
  // the crease bar sits on the physical horizontal hinge.
  const topHeight = Math.max(0, posture.primarySize - (insets.top > 0 ? insets.top : 0));
  const angleLabel = posture.angleDeg !== null
    ? lang === 'zh'
      ? `桌面操控 · ${posture.angleDeg}°`
      : `Tabletop · ${posture.angleDeg}°`
    : lang === 'zh'
    ? '桌面操控'
    : 'Tabletop';

  return (
    <View style={styles.column} testID="duo-tabletop-layout">
      <View style={[styles.topHalf, {height: topHeight}]} testID="duo-tabletop-top">
        {topContent}
      </View>

      <View
        testID="duo-tabletop-crease"
        style={[styles.creaseBar, {minHeight: posture.gutterSize, borderColor: pal.divider, backgroundColor: pal.surface}]}>
        <ChromeText maxFontSizeMultiplier={CHROME_MAX_SCALE} style={[styles.creaseLabel, {color: pal.fg3}]}>
          {angleLabel}
        </ChromeText>
      </View>

      <View style={[styles.bottomHalf, {backgroundColor: pal.bg}]} testID="duo-tabletop-deck">
        {inputEnabled && onSendQuickKey && (
          <ScrollView
            horizontal
            keyboardShouldPersistTaps="handled"
            showsHorizontalScrollIndicator={false}
            style={[styles.keyRowWrap, {borderBottomColor: pal.divider}]}
            contentContainerStyle={styles.keyRow}>
            {TABLETOP_QUICK_KEYS.map(item => {
              const disabled = keyEnabled?.(item.keyName) === false;
              return (
                <TouchableOpacity
                  key={item.id}
                  testID={`duo-key-${item.id}`}
                  accessibilityRole="button"
                  accessibilityLabel={lang === 'zh' ? item.a11yZh : item.a11yEn}
                  disabled={disabled}
                  accessibilityState={{disabled}}
                  activeOpacity={0.7}
                  onPress={() => onSendQuickKey(item.keyName)}
                  style={[styles.keyChip, disabled && styles.disabledKey, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                  <ChromeText maxFontSizeMultiplier={CHROME_MAX_SCALE} style={[styles.keyText, {color: pal.fg}]}>
                    {item.label}
                  </ChromeText>
                </TouchableOpacity>
              );
            })}
          </ScrollView>
        )}
        <View style={styles.controlsSlot}>{bottomControls}</View>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  column: {
    flex: 1,
  },
  topHalf: {
    overflow: 'hidden',
  },
  creaseBar: {
    paddingVertical: 3,
    paddingHorizontal: 12,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderBottomWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
  creaseLabel: {
    fontSize: 10,
    fontWeight: '600',
    letterSpacing: 0.4,
  },
  bottomHalf: {
    flex: 1,
    justifyContent: 'flex-end',
  },
  keyRowWrap: {
    flexGrow: 0,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  keyRow: {
    paddingHorizontal: 12,
    paddingVertical: 8,
    gap: 8,
    flexDirection: 'row',
    alignItems: 'center',
  },
  disabledKey: {opacity: 0.45},
  keyChip: {
    minWidth: 44,
    height: 36,
    paddingHorizontal: 12,
    borderRadius: 9,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
  keyText: {
    fontSize: 13,
    fontWeight: '600',
  },
  controlsSlot: {
    flex: 1,
    justifyContent: 'flex-end',
  },
});
