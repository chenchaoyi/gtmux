// Leave as soon as settings restore. Never hold the screen for a quote or animation.
import React from 'react';
import {Platform, ScrollView, StyleSheet, Text, useWindowDimensions, View} from 'react-native';
import {useSafeAreaInsets} from 'react-native-safe-area-context';
import type {Lang} from '../i18n';
import {duneEpigraph} from './duneEpigraph';
import {LaunchMark} from './LaunchMark';
import {LoadingMark} from './LoadingMark';
import type {Palette} from './theme';

export function Splash({pal, lang}: {pal: Palette; lang: Lang}) {
  const insets = useSafeAreaInsets();
  const {height, width, fontScale} = useWindowDimensions();
  const zh = lang === 'zh';
  const loading = zh ? '正在恢复设置…' : 'Restoring settings…';
  // Match LaunchScreen.storyboard: the 112pt mark is centered 86pt above mid-screen.
  const top = Math.max(insets.top + 24, height / 2 - 86 - 56);
  const showQuote = height - insets.top - insets.bottom >= 560 &&
    width - insets.left - insets.right >= 320 && fontScale <= 1.3;
  return (
    <ScrollView
      testID="splash"
      style={{backgroundColor: pal.bg}}
      contentInsetAdjustmentBehavior="never"
      automaticallyAdjustContentInsets={false}
      showsVerticalScrollIndicator={false}
      contentContainerStyle={[styles.canvas, {
        paddingTop: top,
        paddingLeft: insets.left + 24,
        paddingRight: insets.right + 24,
        paddingBottom: insets.bottom + (showQuote ? 48 : 24),
      }]}>
      <View style={styles.plate} accessible={false} accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
        <LaunchMark />
        <LoadingMark variant="launch" size={88} style={styles.panes} accessible={false} color="#A3A6AD" />
      </View>
      <Text accessibilityRole="header" allowFontScaling={false} style={[styles.word, {color: pal.fg}]}>
        gtmux
      </Text>
      <Text
        accessible
        accessibilityRole="progressbar"
        accessibilityState={{busy: true}}
        accessibilityLabel={loading}
        style={[styles.loading, {color: pal.fg2}]}>
        {loading}
      </Text>
      {showQuote && (
        <View testID="splash-epigraph" style={styles.epigraph}>
          <Text style={[styles.quote, zh ? styles.zh : styles.en, {color: pal.fg2}]}>
            {zh ? duneEpigraph.zh : duneEpigraph.en}
          </Text>
          <Text style={[styles.credit, {color: pal.fg3}]}>
            {zh ? '弗兰克·赫伯特《沙丘》' : 'Frank Herbert · Dune'}
          </Text>
        </View>
      )}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  canvas: {flexGrow: 1, alignItems: 'center'},
  plate: {alignItems: 'center', justifyContent: 'center'},
  // Same canvas and ink as gen-launch-mark.swift, covering only the static pane area.
  panes: {position: 'absolute', backgroundColor: '#1C1C1F', borderRadius: 16},
  word: {fontSize: 34, lineHeight: 42, fontWeight: '700', marginTop: 24},
  loading: {fontSize: 15, lineHeight: 22, marginTop: 12, textAlign: 'center'},
  epigraph: {marginTop: 'auto', paddingTop: 48, maxWidth: 288, gap: 12, alignItems: 'center'},
  quote: {fontSize: 16, lineHeight: 24, textAlign: 'center'},
  zh: {fontFamily: Platform.OS === 'ios' ? 'Songti SC' : 'serif'},
  en: {fontFamily: Platform.OS === 'ios' ? 'Georgia' : 'serif'},
  credit: {fontSize: 12, lineHeight: 18, textAlign: 'center'},
});
