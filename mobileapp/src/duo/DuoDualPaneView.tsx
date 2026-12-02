import React from 'react';
import {StyleSheet, View} from 'react-native';
import {useSafeAreaInsets} from 'react-native-safe-area-context';
import {Lang} from '../i18n';
import {ChromeText} from '../ui/ChromeText';
import {CHROME_MAX_SCALE} from '../ui/textScale';
import {Palette} from '../ui/theme';
import {DevicePosture} from './posture';

/**
 * Unfolded dual-screen workbench for iPhone Duo (`flat-landscape`):
 * aligns the existing Chat pane on the left screen and the live Terminal pane
 * on the right screen across the physical center crease with a safe gutter.
 */
export function DuoDualPaneView({
  posture,
  pal,
  lang,
  badgeTop,
  primary,
  secondary,
}: {
  posture: DevicePosture;
  pal: Palette;
  lang: Lang;
  badgeTop: number;
  primary: React.ReactNode;
  secondary: React.ReactNode;
}) {
  const insets = useSafeAreaInsets();
  // SafeAreaView insets the container by insets.left; subtract it so the gutter stays
  // centered on the physical hinge crease rather than shifting right by the cutout width.
  const leftWidth = Math.max(0, posture.primarySize - (insets.left > 0 ? insets.left : 0));
  return (
    <View style={styles.row} testID="duo-dual-pane">
      <View style={[styles.pane, {width: leftWidth}]} testID="duo-dual-left">
        <View style={styles.paneBody}>{primary}</View>
        <View
          pointerEvents="none"
          style={[styles.paneBadge, {top: badgeTop + 6, borderColor: pal.divider, backgroundColor: pal.surface}]}>
          <ChromeText maxFontSizeMultiplier={CHROME_MAX_SCALE} style={[styles.paneTitle, {color: pal.fg2}]}>
            {lang === 'zh' ? '对话' : 'Chat'}
          </ChromeText>
        </View>
      </View>

      <View
        testID="duo-crease-gutter"
        pointerEvents="none"
        style={[styles.gutter, {width: posture.gutterSize, backgroundColor: pal.bg}]}>
        <View style={[styles.creaseLine, {backgroundColor: pal.divLoud}]} />
      </View>

      <View style={styles.rightPane} testID="duo-dual-right">
        <View style={styles.paneBody}>{secondary}</View>
        <View
          pointerEvents="none"
          style={[styles.paneBadge, {top: badgeTop + 6, borderColor: pal.divider, backgroundColor: pal.surface}]}>
          <ChromeText maxFontSizeMultiplier={CHROME_MAX_SCALE} style={[styles.paneTitle, {color: pal.fg2}]}>
            {lang === 'zh' ? '终端' : 'Terminal'}
          </ChromeText>
        </View>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  row: {
    flex: 1,
    flexDirection: 'row',
  },
  pane: {
    overflow: 'hidden',
  },
  rightPane: {
    flex: 1,
    overflow: 'hidden',
  },
  paneBadge: {
    position: 'absolute',
    right: 10,
    paddingHorizontal: 8,
    paddingVertical: 2,
    borderRadius: 6,
    borderWidth: StyleSheet.hairlineWidth,
    opacity: 0.88,
  },
  paneTitle: {
    fontSize: 10,
    fontWeight: '600',
    letterSpacing: 0.3,
  },
  paneBody: {
    flex: 1,
  },
  gutter: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  creaseLine: {
    width: StyleSheet.hairlineWidth,
    height: '100%',
  },
});
