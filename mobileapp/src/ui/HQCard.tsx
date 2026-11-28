// HQCard — the chief-of-staff card (MOBILE §17 / menu-bar §12, same form): a ROLE
// BANNER ("👁 CHIEF OF STAFF · 参谋长 · 统观全局") over a FRAMED, bordered panel. HQ is
// a META session — it never renders as one-more-agent-row, so the card carries NO
// status badge on the brand avatar. Its subtitle is an INTELLIGENCE HEADLINE
// (hq-meta-layer): a deterministic chief-of-staff conclusion synthesized from the
// worker fleet — who needs attention + how many others are normal, or "all normal" when quiet
// — REPLACING the old fleet pips (anonymous, redundant with the list below) and the
// unreliable pane-title. When HQ ITSELF needs attention the whole card goes amber. Tap → HQScreen.
import React from 'react';
import {StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import {Agent, isDesktopSession} from '../api/types';
import {BrandMark} from './BrandMark';
import {ERRORED_COLOR, Palette, StatusColor} from './theme';

// fleetHeadline is the deterministic subtitle — single-source with the menu-bar card's
// fleetHeadline(): HQ itself waiting → "your call"; else name the one worker that needs
// you + how many others are normal, or "all normal" when the fleet is quiet.
export function fleetHeadline(hq: Agent, workers: Agent[], zh: boolean, resourceCritical = false): string {
  if (hq.status === 'waiting') return zh ? '需要确认' : 'needs confirmation';
  // The same verdict the HQ page's header gives (hqHeaderModel): on the iPad the card
  // and the header sit side by side, and "all normal" beside "machine under pressure"
  // about the same Mac at the same moment is the disagreement hq-meta-layer retired.
  if (resourceCritical) return zh ? '机器资源紧张' : 'machine under pressure';
  const waiting = workers.filter(a => a.status === 'waiting');
  if (waiting.length === 0) return zh ? '运行正常 · 无需处理' : 'all normal · no action needed';
  const first = waiting[0];
  const name = first.session || first.agent || first.pane_id;
  if (waiting.length === 1) {
    const rest = workers.length - 1;
    if (rest > 0) return zh ? `${name} 待处理 · 其余 ${rest} 个正常` : `${name} needs attention · ${rest} other${rest === 1 ? '' : 's'} normal`;
    return zh ? `${name} 待处理` : `${name} needs attention`;
  }
  return zh ? `${waiting.length} 个会话待处理` : `${waiting.length} sessions need attention`;
}

export function HQCard({
  hq,
  agents,
  pal,
  lang,
  resourceCritical = false,
  onPress,
}: {
  hq: Agent;
  agents: Agent[];
  pal: Palette;
  lang: string;
  /** The core's red resource tier, as the phone's disc shows it (RadarPanel). */
  resourceCritical?: boolean;
  onPress: () => void;
}) {
  const zh = lang === 'zh';
  const workers = agents.filter(
    a => a.role !== 'supervisor' && (a.source !== 'native' || (isDesktopSession(a) && a.follow?.hq)),
  );
  const fleetWaiting = workers.some(a => a.status === 'waiting');
  const hqWaiting = hq.status === 'waiting';
  // Subtitle color: red when HQ itself needs attention; amber when a worker needs attention;
  // quiet otherwise.
  const subColor = hqWaiting ? StatusColor.waiting : fleetWaiting || resourceCritical ? ERRORED_COLOR : pal.fg2;
  return (
    <View style={styles.wrap}>
      {/* Role banner — the "this is the oversight layer, not a session" cue. */}
      <View style={styles.roleBanner}>
        <Text style={[styles.roleGlyph, {color: pal.fg3}]}>👁</Text>
        <Text style={[styles.roleTitle, {color: pal.fg3}]}>
          {'HQ'}
        </Text>
        <View style={styles.roleSpacer} />
        <Text style={[styles.rolePurpose, {color: pal.fg3}]}>
          {zh ? '统观全局' : 'watches all sessions'}
        </Text>
      </View>
      <TouchableOpacity
        accessibilityRole="button"
        accessibilityLabel={zh ? '打开 HQ' : 'Open HQ'}
        accessibilityHint={fleetHeadline(hq, workers, zh, resourceCritical)}
        testID="radar-hq-card"
        activeOpacity={0.7}
        style={[
          styles.card,
          {backgroundColor: pal.surface},
          // 1px neutral border is the primary "not a row" signal; HQ-waiting
          // upgrades it to the card-level amber cue (整卡琥珀).
          hqWaiting
            ? {borderColor: ERRORED_COLOR, borderWidth: 1.5}
            : {borderColor: pal.divider, borderWidth: StyleSheet.hairlineWidth},
        ]}
        onPress={onPress}>
        <BrandMark size={26} neutral={pal.fg3} />
        <View style={styles.body}>
          <Text style={[styles.title, {color: pal.fg}]}>gtmux HQ</Text>
          <Text style={[styles.task, {color: subColor}]} numberOfLines={1}>
            {fleetHeadline(hq, workers, zh, resourceCritical)}
          </Text>
        </View>
        <Text style={[styles.chevron, {color: pal.fg3}]}>›</Text>
      </TouchableOpacity>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: {marginTop: 10},
  roleBanner: {flexDirection: 'row', alignItems: 'center', paddingHorizontal: 4, paddingBottom: 5},
  roleGlyph: {fontSize: 9, marginRight: 5},
  roleTitle: {fontSize: 9, fontWeight: '600', letterSpacing: 0.9},
  roleSpacer: {flex: 1},
  rolePurpose: {fontSize: 8.5},
  card: {flexDirection: 'row', alignItems: 'center', padding: 10, borderRadius: 11},
  body: {flex: 1, marginLeft: 10},
  title: {fontSize: 13.5, fontWeight: '700'},
  task: {fontSize: 11, marginTop: 2},
  chevron: {fontSize: 16, fontWeight: '300', marginLeft: 8},
});
