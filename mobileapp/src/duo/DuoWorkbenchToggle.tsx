import React from 'react';
import {StyleSheet, TouchableOpacity} from 'react-native';
import {Lang} from '../i18n';
import {ChromeText} from '../ui/ChromeText';
import {CHROME_MAX_SCALE} from '../ui/textScale';
import {BRAND, Palette} from '../ui/theme';
import {canUseDuoDualScreen} from './layout';
import {DevicePosture} from './posture';

/**
 * Compact pill button shown in the session controls bar ONLY when unfolded flat on a
 * foldable device. Renders nothing on ordinary iPhones, iPads, and Android.
 */
export function DuoWorkbenchToggle({
  posture,
  active,
  isPlainPane,
  isNative,
  pal,
  lang,
  onToggle,
}: {
  posture: DevicePosture;
  active: boolean;
  isPlainPane: boolean;
  isNative: boolean;
  pal: Palette;
  lang: Lang;
  onToggle: () => void;
}) {
  if (!canUseDuoDualScreen(posture, isPlainPane, isNative)) return null;
  const label = lang === 'zh' ? '双屏' : 'Dual';
  const a11y = lang === 'zh'
    ? active ? '退出双屏对照模式' : '开启对话与终端双屏对照'
    : active ? 'Exit dual-screen workbench' : 'Open Chat and Terminal side by side';

  return (
    <TouchableOpacity
      testID="duo-dual-toggle"
      accessibilityRole="button"
      accessibilityLabel={a11y}
      accessibilityState={{selected: active}}
      activeOpacity={0.7}
      onPress={onToggle}
      style={[
        styles.pill,
        {
          backgroundColor: active ? pal.rowSelected : pal.surface,
          borderColor: active ? BRAND : pal.divider,
        },
      ]}>
      <ChromeText
        maxFontSizeMultiplier={CHROME_MAX_SCALE}
        style={[styles.label, {color: active ? BRAND : pal.fg2}]}>
        {label}
      </ChromeText>
    </TouchableOpacity>
  );
}

const styles = StyleSheet.create({
  pill: {
    height: 30,
    paddingHorizontal: 10,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
  label: {
    fontSize: 12,
    fontWeight: '600',
  },
});
