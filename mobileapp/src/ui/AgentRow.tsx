// AgentRow — [avatar + badge]  primary(bold) · secondary(dim)  [latest]
//                              task(dim, ellipsized)            time ›
// Mirrors the menu-bar app row (DESIGN §3, MOBILE §2). The avatar is an
// app-icon-style ROUNDED SQUARE (radius 9, overflow hidden): the official tool
// icon from `Agent.icon` when it resolves, else a neutral monogram mark. We do
// NOT bundle third-party logos (DESIGN §6); color is never used for identity.

import React from 'react';
import {Animated, Pressable, StyleSheet, View} from 'react-native';
import {ChromeText as Text} from './ChromeText';
import {Agent, canReadConversation, primary, secondary} from '../api/types';
import {Lang, statusLabel} from '../i18n';
import {AgentAvatar} from './AgentAvatar';
import {BookmarkIcon} from './Icons';
import {ERRORED_COLOR, MONO_FONT, Palette, Size, StatusColor} from './theme';
import {StatusBadge} from './StatusBadge';
import {TestIds} from '../constants/testIds';
import {Haptics} from '../native/haptics';
import {LONG_PRESS_MS, PRESS_SCALE, pressAnim} from './pressFeel';

function relTime(since?: number): string {
  if (!since) return '';
  const s = Math.max(0, Math.floor(Date.now() / 1000) - since);
  if (s < 60) return `${s}s`;
  if (s < 3600) return `${Math.floor(s / 60)}m`;
  if (s < 86400) return `${Math.floor(s / 3600)}h`;
  return `${Math.floor(s / 86400)}d`;
}

export function AgentRow({
  agent,
  pal,
  lang,
  onPress,
  onLongPress,
  selected = false,
  showReview = true,
}: {
  agent: Agent;
  pal: Palette;
  lang: Lang;
  onPress: () => void;
  // Long-press belongs to the caller now (RowSheet). It used to raise a system alert
  // here showing the agent's name and the task — both already on this row — so the
  // gesture returned nothing that was not already visible. What the row genuinely
  // cannot show (the whole task, the whole error, which pane this is, and the jump)
  // lives in the sheet.
  onLongPress?: () => void;
  selected?: boolean;
  showReview?: boolean;
}) {
  const isWaiting = agent.status === 'waiting';
  // A window repaint is not a completion time when the core cannot establish one.
  const time = agent.since_uncertain ? '' : relTime(agent.since || (agent.status !== 'idle' ? agent.activity_at : undefined));

  // Line 1 (task) is clamped to one line for density; the long-press sheet is where
  // the clamped text becomes reachable.
  const allSubagents = !!(agent.bg_items && agent.bg_items.length > 0 && agent.bg_items.every(i => i.kind === 'subagent'));
  const bgLabel = allSubagents
    ? (lang === 'zh' ? '子代理运行中' : (agent.bg_count && agent.bg_count > 1 ? 'subagents running' : 'subagent running'))
    : (lang === 'zh' ? '后台运行中' : 'in the background');
  const bgMark = `⧗${agent.bg_count && agent.bg_count > 1 ? agent.bg_count : ''} ${bgLabel}`;

  // The pane's own account of why it is red, when it has one. It replaces the second
  // line rather than sharing it — see the branch chip below.
  const message =
    (agent.error && agent.error_text) || (agent.bg && agent.bg_text) || '';
  const spokenTime = time && time.replace(/(\d+)([smhd])/, (_, n: string, unit: string) => {
    const units: Record<string, string> = lang === 'zh'
      ? {s: '秒', m: '分钟', h: '小时', d: '天'}
      : {s: 'second', m: 'minute', h: 'hour', d: 'day'};
    return lang === 'zh' ? `${n}${units[unit]}` : `${n} ${units[unit]}${n === '1' ? '' : 's'}`;
  });
  const spokenStatus = agent.error
    ? (lang === 'zh' ? '报错' : 'errored')
    : (agent.status === 'idle' && agent.bg ? bgMark : statusLabel(agent.status, lang));
  const spokenReview = agent.needs_review
    ? agent.review_source === 'manual'
      ? (lang === 'zh' ? '已标为待回看' : 'marked unread')
      : (lang === 'zh' ? '未读' : 'unread')
    : '';
  const accessibleLabel = Array.from(new Set([
    primary(agent), agent.agent, spokenStatus, spokenReview, agent.session, agent.loc, agent.pane_id,
    message, spokenTime && `${lang === 'zh' ? '状态持续' : 'status duration'} ${spokenTime}`,
  ].filter(Boolean))).join(', ');

  // The long press had no feedback: the row dimmed to 0.6 and then, 350ms later, a sheet
  // appeared from off-screen (user report, 2026-09-10). Three things were missing, and all
  // three are here — the impact at recognition (the system's own language for this), a row
  // that visibly ARMS while the finger holds, and a release that answers a press that did
  // not become one.
  //
  // `useNativeDriver` because it drives a transform only: the radar re-renders about every
  // 1.5s and a JS-driven scale would stutter against it.
  const grip = React.useRef(new Animated.Value(0)).current;
  const gripScale = React.useMemo(
    () => grip.interpolate({inputRange: [0, 1], outputRange: [1, PRESS_SCALE]}),
    [grip],
  );
  const armed = React.useRef(false);
  const [hover, setHover] = React.useState(false);

  const down = () => {
    if (!onLongPress) return;
    Haptics.arm(); // warm the engine now, so the impact lands with the gesture
    armed.current = true;
    pressAnim(grip, 1, LONG_PRESS_MS).start();
  };
  const up = () => {
    if (!armed.current) return;
    armed.current = false;
    pressAnim(grip, 0, 130).start();
  };
  const held = () => {
    up();
    Haptics.hit();
    onLongPress?.();
  };

  return (
    <Animated.View
      style={{
        transform: [{scale: gripScale}],
      }}>
    <Pressable
      testID={`${TestIds.agent.row}-${agent.pane_id}`}
      accessibilityRole="button"
      accessibilityLabel={accessibleLabel}
      accessibilityHint={lang === 'zh'
        ? `打开会话详情${onLongPress ? '；长按显示会话操作' : ''}`
        : `Open session details${onLongPress ? '; hold for session actions' : ''}`}
      accessibilityState={{selected}}
      onPress={onPress}
      onPressIn={down}
      onPressOut={up}
      onLongPress={onLongPress ? held : undefined}
      delayLongPress={LONG_PRESS_MS}
      // A pointer (iPad trackpad / mouse) tints the row it is over, the same tint a
      // selected row wears (MOBILE §5); a finger never sees it.
      onHoverIn={() => setHover(true)}
      onHoverOut={() => setHover(false)}
      style={({pressed}) => [
        styles.row,
        {borderBottomColor: pal.divider},
        isWaiting && {backgroundColor: pal.waitingTint},
        (selected || hover) && {backgroundColor: pal.rowSelected},
        pressed && {opacity: 0.85},
      ]}>
      {selected && <View style={styles.accent} />}
      {/* avatar + status badge */}
      <View style={styles.avatarWrap}>
        <AgentAvatar
          agent={agent}
          size={Size.avatar}
          radius={Size.radiusAvatar}
          bg={pal.surface}
          fg={pal.fg2}
          border={pal.divider}
        />
        <View style={styles.badge}>
          <StatusBadge status={agent.status} size={Size.badge} errored={!!agent.error} bg={!!agent.bg} />
        </View>
      </View>

      {/* text */}
      <View style={styles.text}>
        <View style={styles.line1}>
          <Text style={[styles.primary, {color: pal.fg}]} numberOfLines={1}>
            {primary(agent)}
          </Text>
          {showReview && agent.needs_review && (
            agent.review_source === 'manual' ? (
              <View style={styles.reviewMark} testID={`agent-review-manual-${agent.pane_id}`}>
                <BookmarkIcon size={14} color={StatusColor.working} filled />
              </View>
            ) : (
              <View
                style={[styles.reviewDot, {backgroundColor: StatusColor.working}]}
                testID={`agent-review-auto-${agent.pane_id}`}
              />
            )
          )}
          {agent.source === 'native' && (
            <View style={[styles.branchChip, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <Text style={[styles.branchText, {color: pal.fg3}]} numberOfLines={1}>{(agent.current_client === 'unconfirmed' || agent.client === 'chatgpt_desktop') ? (agent.follow?.hq ? (lang === 'zh' ? 'HQ 跟进中' : 'HQ following') : (lang === 'zh' ? '仅显示状态' : 'Status only')) : (lang === 'zh' ? '外部' : 'External')}</Text>
            </View>
          )}
          {agent.error ? (
            <Text style={[styles.latest, {color: ERRORED_COLOR}]} numberOfLines={1}>
              {lang === 'zh' ? '报错' : 'errored'}
            </Text>
          ) : agent.bg ? (
            <Text style={[styles.latest, {color: ERRORED_COLOR}]} numberOfLines={1}>
              {bgMark}
            </Text>
          ) : (
            agent.latest && (
              <Text style={[styles.latest, {color: StatusColor.idle}]} numberOfLines={1}>
                {lang === 'zh' ? '最近完成' : 'latest'}
              </Text>
            )
          )}
        </View>
        <View style={styles.line2}>
          <Text
            style={[styles.secondary, {color: agent.error || agent.bg ? ERRORED_COLOR : pal.fg3}]}
            numberOfLines={1}>
            {message || secondary(agent, lang)}
          </Text>
          {/* A pane in trouble says why, and that sentence owns the line: trading
              "resets Aug 28 at 11pm" for a branch name is the wrong half to keep, and the
              branch is still on the row's sheet and its Detail page. */}
          {!!agent.branch && !message && (
            <View style={[styles.branchChip, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <Text style={[styles.branchText, {color: pal.fg2}]} numberOfLines={1}>
                {agent.branch}
              </Text>
            </View>
          )}
        </View>
      </View>

      {/* right column: time + chevron (tappable panes and readable external conversations get a chevron) */}
      <View style={styles.right}>
        {!!time && <Text style={[styles.time, {color: pal.fg3}]}>{time}</Text>}
        {(agent.source !== 'native' || (canReadConversation(agent) && !!agent.session_id)) && <Text style={[styles.chev, {color: pal.fg3}]}>›</Text>}
      </View>
    </Pressable>
    </Animated.View>
  );
}

const styles = StyleSheet.create({
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: Size.pad,
    paddingVertical: 11,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  accent: {position: 'absolute', left: 0, top: 0, bottom: 0, width: 2.5, backgroundColor: '#06B6D4'},
  avatarWrap: {width: Size.avatar, height: Size.avatar, marginRight: Size.gap},
  badge: {position: 'absolute', right: -3, bottom: -3},
  text: {flex: 1, minWidth: 0},
  line1: {flexDirection: 'row', alignItems: 'center'},
  primary: {fontSize: 15, fontWeight: '600', flexShrink: 1},
  reviewMark: {marginLeft: 6, flexShrink: 0, alignItems: 'center', justifyContent: 'center'},
  reviewDot: {width: 7, height: 7, borderRadius: 3.5, marginLeft: 6, flexShrink: 0},
  latest: {fontSize: 11, fontWeight: '600', marginLeft: 8},
  line2: {flexDirection: 'row', alignItems: 'center', marginTop: 2},
  // The text yields first and the chip keeps its natural width, capped at half the line.
  // It used to be the other way round (`flexShrink: 0` here, a shrinkable chip), so a long
  // second line squeezed the chip to nothing — and a chip at zero width is not gone, it is
  // its own padding and border: a small empty white pill, which is what shipped on the
  // rate-limited row (2026-09-05). Whichever of the two is too long now ellipsizes inside
  // its own budget instead of erasing the other.
  secondary: {fontSize: 12.5, flexShrink: 1},
  // radar++ branch chip: subtle monospace pill carrying the pane's git branch.
  branchChip: {
    marginLeft: 7,
    paddingHorizontal: 6,
    paddingVertical: 1,
    borderRadius: 5,
    borderWidth: StyleSheet.hairlineWidth,
    flexShrink: 0,
    maxWidth: '50%',
  },
  branchText: {fontSize: 10.5, fontFamily: MONO_FONT},
  right: {alignItems: 'flex-end', marginLeft: 8, flexDirection: 'row'},
  time: {fontSize: 12, fontVariant: ['tabular-nums'], marginRight: 6},
  chev: {fontSize: 18, fontWeight: '300'},
});
