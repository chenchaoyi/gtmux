// SectionList — the grouped agent list (MOBILE §3): fixed order
// waiting→working→idle→running, non-empty sections only, waiting header red.
// Each section header is a DISCOVERABLE collapse bar (count bubble + Hide/Show
// text + a rotating arrow in a circle + press highlight), and adjacent sections
// are split by a separator slot (gap + a loud 3px top line). Pull-to-refresh.

import {CHROME_MAX_SCALE} from './textScale';
import React, {useRef} from 'react';
import {
  Platform,
  Pressable,
  RefreshControl,
  SectionList as RNSectionList,
  StyleSheet,
  View,
} from 'react-native';
import {ChromeText as Text} from './ChromeText';
import {Agent, SectionKey, agentId} from '../api/types';
import {Lang, statusLabel} from '../i18n';
import {AgentRow} from './AgentRow';
import {TestIds} from '../constants/testIds';
import {DisclosureChevron} from './DisclosureChevron';
import {Palette, Size, StatusColor, sections} from './theme';

/**
 * listEndLabel closes the list — and in the ordinary case it says NOTHING, because
 * the mark does the talking.
 *
 * It used to read "end of list", which is a lowercase English sentence fragment
 * sitting under a clean list: it has to pick a capitalisation, it has to be
 * translated, and neither decision has a good answer. A short centred rule needs
 * none of that and reads as a terminus in any language.
 *
 * Words come back only when the list is NOT everything it has — a folded section
 * makes "that was all" untrue, and that fact cannot be drawn. What returns is a
 * COUNT rather than a sentence, so there is still no case to get wrong.
 */
export function listEndLabel(total: number, shown: number, lang: Lang): string {
  if (shown >= total) return '';
  const hidden = total - shown;
  return lang === 'zh' ? `${hidden} 个会话已折叠` : `${hidden} session${hidden === 1 ? '' : 's'} in collapsed sections`;
}

interface Sec {
  status: SectionKey;
  count: number;
  first: boolean;
  hasUnread: boolean;
  data: Agent[];
}

export function SectionList({
  agents,
  pal,
  lang,
  onPressAgent,
  onLongPressAgent,
  refreshing,
  onRefresh,
  collapsed,
  onToggle,
  selectedId,
  ListHeaderComponent,
  ListEmptyComponent,
  stale,
  floatClearance = 0,
  isGuest = false,
  onClearAllReview,
}: {
  agents: Agent[];
  pal: Palette;
  // Long-press opens the row sheet (rowSheet.ts): what the row's one-line clamp hides,
  // plus the jump that otherwise lives two screens away. Optional so a caller that has
  // no sheet (a picker, a test) keeps the plain row behaviour.
  onLongPressAgent?: (a: Agent) => void;
  lang: Lang;
  onPressAgent: (a: Agent) => void;
  refreshing: boolean;
  onRefresh: () => void;
  collapsed: Set<SectionKey>;
  onToggle: (s: SectionKey) => void;
  selectedId?: string;
  ListHeaderComponent?: React.ReactElement;
  ListEmptyComponent?: React.ReactElement;
  /** The Mac is unreachable: what is on screen is the last thing we knew. */
  stale?: boolean;
  /**
   * How far the list must be able to scroll past its end to bring its last rows out from
   * under something floating over it (the HQ disc). See listContent.
   */
  floatClearance?: number;
  isGuest?: boolean;
  onClearAllReview?: () => void;
}) {
  const list = useRef<RNSectionList<Agent, Sec>>(null);
  const metrics = useRef({height: 0, content: 0, offset: 0});
  const clampTail = () => {
    const m = metrics.current;
    if (!m.height || !m.content) return;
    const end = radarEndOffset(m.content, m.height, floatClearance);
    // A folded section or a shrinking fleet can leave iOS at its OLD scroll offset.
    // Correct only the now-unreachable tail; reading history and pull-to-refresh stay put.
    if (m.offset > end + 1) {
      m.offset = end;
      list.current?.getScrollResponder()?.scrollTo({y: end, animated: false});
    }
  };
  const secs: Sec[] = sections(agents, {owner: !isGuest}).map((s, i) => ({
    status: s.status,
    count: s.agents.length,
    first: i === 0,
    hasUnread: s.agents.some(a => !!a.needs_review),
    data: collapsed.has(s.status) ? [] : s.agents,
  }));
  // What the sections hold, and how much of it is unfolded — see listEndLabel.
  const inSections = secs.reduce((n, sec) => n + sec.count, 0);
  const shown = secs.reduce((n, sec) => n + sec.data.length, 0);

  return (
    <RNSectionList<Agent, Sec>
      ref={list}
      testID="radar-agent-list"
      // Modals opened from the header/rows remain in this responder ancestry.
      // Let their buttons receive the first tap while a text field is focused.
      keyboardShouldPersistTaps="handled"
      sections={secs}
      keyExtractor={a => agentId(a)}
      stickySectionHeadersEnabled={false}
      // The list must FILL the screen, not stop where its content does. Without this it
      // is sized to its content, so collapsing the sections leaves a blank lower half
      // that belongs to the screen behind it — a pull that starts there reaches no
      // scroll view, and pull-to-refresh silently stops working (reported 2026-09-03).
      style={styles.list}
      ListHeaderComponent={ListHeaderComponent}
      ListEmptyComponent={ListEmptyComponent}
      // Keep clearance outside the virtualized content's size/measurement loop.
      // Native inset gives even a short, screen-filling list a bounded scroll range.
      contentInset={{bottom: Platform.OS === 'ios' ? floatClearance : 0}}
      scrollIndicatorInsets={{bottom: Platform.OS === 'ios' ? floatClearance : 0}}
      contentInsetAdjustmentBehavior="never"
      alwaysBounceVertical
      contentContainerStyle={listContent(floatClearance)}
      onLayout={e => { metrics.current.height = e.nativeEvent.layout.height; clampTail(); }}
      onScroll={e => {
        metrics.current.offset = e.nativeEvent.contentOffset.y;
        metrics.current.height = e.nativeEvent.layoutMeasurement.height;
      }}
      onContentSizeChange={(_width, height) => { metrics.current.content = height; clampTail(); }}
      ListFooterComponent={
        agents.length > 0 ? (
          <View testID={TestIds.radar.end} style={styles.end}>
            <View style={[styles.endRule, {backgroundColor: pal.divider}]} />
            {listEndLabel(inSections, shown, lang) !== '' && (
              <Text style={[styles.endText, {color: pal.fg3}]}>
                {listEndLabel(inSections, shown, lang)}
              </Text>
            )}
          </View>
        ) : undefined
      }
      refreshControl={
        <RefreshControl refreshing={refreshing} onRefresh={onRefresh} tintColor={pal.fg3} />
      }
      renderSectionHeader={({section}) => (
        <View style={stale ? styles.stale : undefined}>
        <CollapseBar
          status={section.status}
          count={section.count}
          first={section.first}
          collapsed={collapsed.has(section.status)}
          pal={pal}
          lang={lang}
          onClearAll={section.status === 'idle' && section.hasUnread && !isGuest ? onClearAllReview : undefined}
          onPress={() => onToggle(section.status)}
        />
        </View>
      )}
      renderItem={({item}) => (
        <View style={stale ? styles.stale : undefined}>
        <AgentRow
          agent={item}
          pal={pal}
          lang={lang}
          onPress={() => onPressAgent(item)}
          onLongPress={onLongPressAgent ? () => onLongPressAgent(item) : undefined}
          selected={!!selectedId && agentId(item) === selectedId}
          showReview={!isGuest}
        />
        </View>
      )}
    />
  );
}

function CollapseBar({
  status,
  count,
  first,
  collapsed,
  pal,
  lang,
  onClearAll,
  onPress,
}: {
  status: SectionKey;
  count: number;
  first: boolean;
  collapsed: boolean;
  pal: Palette;
  lang: Lang;
  onClearAll?: () => void;
  onPress: () => void;
}) {
  const isWaiting = status === 'waiting';
  const name = statusLabel(status, lang).toUpperCase();
  const hideShow = collapsed
    ? lang === 'zh'
      ? '展开'
      : 'Show'
    : lang === 'zh'
      ? '收起'
      : 'Hide';
  return (
    <View style={{backgroundColor: pal.bg}}>
      {!first && (
        <View style={[styles.slot, {backgroundColor: pal.bg}]}>
          <View style={[styles.slotLine, {backgroundColor: pal.divLoud}]} />
        </View>
      )}
      <View style={styles.barRow}>
        <Pressable
          testID={`${TestIds.radar.section}-${status}`}
          accessibilityRole="button"
          accessibilityLabel={`${hideShow} ${name}, ${count}`}
          accessibilityState={{expanded: !collapsed}}
          onPress={onPress}
          style={({pressed}) => [styles.bar, pressed && {backgroundColor: pal.rowSelected}]}>
          <Text style={[styles.name, {color: isWaiting ? StatusColor.waiting : pal.fg2}]}>{name}</Text>
          <View style={[styles.bubble, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
            {/* A fixed bubble: the count stops growing with the text size where its box does. */}
            <Text style={[styles.bubbleText, {color: pal.fg2}]} numberOfLines={1} maxFontSizeMultiplier={CHROME_MAX_SCALE}>
              {count}
            </Text>
          </View>
          <View style={[styles.line, {backgroundColor: pal.divider}]} />
          <Text style={[styles.hideShow, {color: pal.fg3}]}>{hideShow}</Text>
          <View style={[styles.arrowCircle, {borderColor: pal.divider}]}>
            <DisclosureChevron open={!collapsed} color={pal.fg2} />
          </View>
        </Pressable>
        {onClearAll && (
          <Pressable
            testID={TestIds.radar.clearAllReview}
            accessibilityRole="button"
            accessibilityLabel={lang === 'zh' ? '全部已看' : 'Clear all'}
            hitSlop={{top: 8, bottom: 8, left: 6, right: 6}}
            onPress={onClearAll}
            style={({pressed}) => [
              styles.clearAllBtn,
              {backgroundColor: pal.surface, borderColor: pal.divider},
              pressed && {opacity: 0.75},
            ]}>
            <Text style={[styles.clearAllText, {color: pal.accentInk}]} numberOfLines={1} maxFontSizeMultiplier={CHROME_MAX_SCALE}>
              {lang === 'zh' ? '全部已看' : 'Clear all'}
            </Text>
          </Pressable>
        )}
      </View>
    </View>
  );
}

export function listContent(floatClearance: number) {
  return Platform.OS === 'ios' ? styles.fill : [styles.fill, {paddingBottom: floatClearance}];
}

export function radarEndOffset(content: number, viewport: number, clearance: number) {
  return Math.max(0, content - viewport + (Platform.OS === 'ios' ? clearance : 0));
}

const styles = StyleSheet.create({
  list: {flex: 1}, // fill the screen (flexGrow alone would not shrink: RN flexShrink defaults to 0)
  fill: {flexGrow: 1},
  // The closing mark has only its own spacing; disc clearance is reserved once by
  // the native inset (Android uses container padding).
  end: {paddingTop: 20, paddingBottom: 16, alignItems: 'center'},
  // Offline: keep the cache and mute it (设计要点「离线不清屏、留缓存置灰」). The ages
  // in these rows go on counting while the Mac is unreachable, so a list at full
  // strength reads as current when none of it is. The banner above stays bright, and so
  // does the header, whose buttons still work.
  stale: {opacity: 0.5},
  // A short rule, not a full-width one: a line spanning the list is another row
  // separator, and this has to read as the end of them rather than one more.
  endRule: {width: 28, height: 2, borderRadius: 1, opacity: 0.9},
  endText: {fontSize: 11.5, letterSpacing: 0.2, marginTop: 10, fontVariant: ['tabular-nums']},
  slot: {height: 9, justifyContent: 'flex-start'},
  slotLine: {height: 3},
  barRow: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  bar: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: Size.pad,
    paddingTop: 14,
    paddingBottom: 7,
  },
  clearAllBtn: {
    minHeight: 32,
    justifyContent: 'center',
    marginRight: Size.pad,
    marginTop: 7,
    paddingHorizontal: 10,
    paddingVertical: 5,
    borderRadius: 6,
    borderWidth: StyleSheet.hairlineWidth,
  },
  clearAllText: {fontSize: 11, fontWeight: '600'},
  name: {fontSize: 11, fontWeight: '700', letterSpacing: 0.6, marginRight: 7},
  bubble: {
    minWidth: 20,
    height: 18,
    borderRadius: 9,
    borderWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 6,
    alignItems: 'center',
    justifyContent: 'center',
  },
  bubbleText: {fontSize: 11, fontWeight: '600', fontVariant: ['tabular-nums']},
  line: {flex: 1, height: StyleSheet.hairlineWidth, marginHorizontal: 10},
  hideShow: {fontSize: 11, fontWeight: '600', marginRight: 6},
  arrowCircle: {
    width: 22,
    height: 22,
    borderRadius: 11,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
});
