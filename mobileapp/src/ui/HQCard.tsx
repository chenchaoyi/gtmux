// HQCard — the chief-of-staff card (MOBILE §17 / menu-bar §12, same form): a ROLE
// BANNER ("👁 CHIEF OF STAFF · 参谋长 · 统观全局") over a FRAMED, bordered panel. HQ is
// a META session — it never renders as one-more-agent-row, so the card carries NO
// status badge on the brand avatar. Its subtitle is an INTELLIGENCE HEADLINE
// (hq-meta-layer): a deterministic chief-of-staff conclusion synthesized from the
// worker fleet — who needs attention + how many others are normal, or "all normal" when quiet
// — REPLACING the old fleet pips (anonymous, redundant with the list below) and the
// unreliable pane-title. When HQ ITSELF needs attention the whole card goes amber. Tap → HQScreen.
import React from 'react';
import {Alert, StyleSheet, Text, View} from 'react-native';
import {Agent, isDesktopSession} from '../api/types';
import {BrandMark} from './BrandMark';
import {HoverPressable} from './HoverPressable';
import {BRAND, ERRORED_COLOR, Palette, StatusColor} from './theme';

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
  selected = false,
  onPress,
  onKnowledge,
}: {
  /** Undefined when HQ has not been started yet — renders a quiet card explaining `gtmux hq`. */
  hq?: Agent;
  agents: Agent[];
  pal: Palette;
  lang: string;
  /** The core's red resource tier, as the phone's disc shows it (RadarPanel). */
  resourceCritical?: boolean;
  /** Active in the iPad main pane. */
  selected?: boolean;
  onPress?: () => void;
  /** Optional quick shortcut to open the Knowledge Base directly from the iPad sidebar. */
  onKnowledge?: () => void;
}) {
  const zh = lang === 'zh';
  const workers = agents.filter(
    a => a.role !== 'supervisor' && (a.source !== 'native' || (isDesktopSession(a) && a.follow?.hq)),
  );
  const fleetWaiting = workers.some(a => a.status === 'waiting');
  const hqWaiting = hq?.status === 'waiting';
  const subtitle = hq
    ? fleetHeadline(hq, workers, zh, resourceCritical)
    : zh
    ? '未启动 · 在终端运行 gtmux hq'
    : 'Not running · start with gtmux hq';
  // Subtitle color: red when HQ itself needs attention; amber when a worker needs attention;
  // quiet otherwise.
  const subColor = !hq ? pal.fg3 : hqWaiting ? StatusColor.waiting : fleetWaiting || resourceCritical ? ERRORED_COLOR : pal.fg2;
  const handlePress = () => {
    if (hq && onPress) {
      onPress();
      return;
    }
    Alert.alert(
      zh ? 'gtmux HQ 尚未启动' : 'gtmux HQ is not running',
      zh
        ? '在你的电脑终端里运行 `gtmux hq` 即可启动 HQ 会话，用来巡检全局、沉淀知识库并在移动端统一调度。'
        : 'Run `gtmux hq` in a terminal on your server to start the HQ session for fleet oversight and remote coordination.',
    );
  };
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
        {onKnowledge && (
          <HoverPressable
            testID="radar-hq-knowledge"
            accessibilityRole="button"
            accessibilityLabel={zh ? '打开知识库' : 'Open knowledge base'}
            hoverColor={pal.rowSelected}
            onPress={onKnowledge}
            style={[styles.kbChip, {borderColor: pal.divider, backgroundColor: pal.surface}]}
          >
            <Text style={[styles.kbChipText, {color: pal.fg2}]}>{zh ? '知识库' : 'KB'}</Text>
          </HoverPressable>
        )}
      </View>
      <HoverPressable
        accessibilityRole="button"
        accessibilityLabel={hq ? (zh ? '打开 HQ' : 'Open HQ') : (zh ? 'gtmux HQ 尚未启动' : 'gtmux HQ is not running')}
        accessibilityHint={subtitle}
        accessibilityState={{selected}}
        testID="radar-hq-card"
        hoverColor={pal.rowSelected}
        activeOpacity={0.7}
        style={[
          styles.card,
          {backgroundColor: selected ? pal.rowSelected : pal.surface},
          // 1px neutral border is the primary "not a row" signal; HQ-waiting
          // upgrades it to the card-level amber cue (整卡琥珀); active selection
          // wears the brand accent so sidebar navigation stays legible.
          hqWaiting
            ? {borderColor: ERRORED_COLOR, borderWidth: 1.5}
            : selected
            ? {borderColor: BRAND, borderWidth: 1.5}
            : {borderColor: pal.divider, borderWidth: StyleSheet.hairlineWidth},
        ]}
        onPress={handlePress}>
        {selected && <View style={styles.accent} />}
        <BrandMark size={26} neutral={hq ? pal.fg3 : pal.divider} />
        <View style={styles.body}>
          <Text style={[styles.title, {color: hq ? pal.fg : pal.fg2}]}>gtmux HQ</Text>
          <Text style={[styles.task, {color: subColor}]} numberOfLines={1}>
            {subtitle}
          </Text>
        </View>
        <Text style={[styles.chevron, {color: pal.fg3}]}>›</Text>
      </HoverPressable>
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
  kbChip: {marginLeft: 6, paddingHorizontal: 6, paddingVertical: 2, borderRadius: 5, borderWidth: StyleSheet.hairlineWidth},
  kbChipText: {fontSize: 9.5, fontWeight: '600'},
  card: {flexDirection: 'row', alignItems: 'center', padding: 10, borderRadius: 11, overflow: 'hidden'},
  accent: {position: 'absolute', left: 0, top: 6, bottom: 6, width: 3, borderRadius: 1.5, backgroundColor: BRAND},
  body: {flex: 1, marginLeft: 10},
  title: {fontSize: 13.5, fontWeight: '700'},
  task: {fontSize: 11, marginTop: 2},
  chevron: {fontSize: 16, fontWeight: '300', marginLeft: 8},
});
