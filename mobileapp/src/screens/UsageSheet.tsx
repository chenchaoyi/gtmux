// UsageSheet — where the phone shows usage in full (MOBILE §17.2).
//
// The HQ header reports; this is what its `context` row opens. The header's job is
// one line saying where you stand, and it earns that by having somewhere to send
// you — which, until this existed, it did not.
//
// Provider capacity, recorded output and session detail use distinct units.
// Amber remains the core's verdict; this view does not infer billing or freshness.

import React, {useState} from 'react';
import {Modal, ScrollView, StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import {LoadingMark} from '../ui/LoadingMark';
import {UsageReport} from '../api/client';
import {Agent} from '../api/types';
import {AgentAvatar} from '../ui/AgentAvatar';
import {Lang} from '../i18n';
import {Palette, ERRORED_COLOR} from '../ui/theme';
import {SizeClass} from '../ui/layout';
import {
  ACTIVITY_RAMP,
  ActivityMode,
  activityView,
  agentNames,
  buildUsageView,
  compactTok,
  dayReadout,
  machineLines,
  machineWarn,
  quotaResetCaption,
  quotaWindowLabel,
  sessionCount,
  showQuotaLead,
  splitSessions,
  tightestWindow,
  tokensView,
} from './usageModel';
import {UsageAccounts} from './UsageAccounts';
import {MachineIcon, machineKind} from '../ui/MachineIcon';
import {MODAL_ORIENTATIONS} from '../ui/modalOrientations';
import {type UsageFailure} from './usageFailure';

const hit = {top: 10, bottom: 10, left: 10, right: 10};

export function UsageSheet({
  visible,
  usage,
  agents = [],
  pal,
  lang,
  onClose,
  layout = 'compact',
  loading = false,
  loadError = false,
  failure = null,
  unsupported = false,
  lastReadAt = 0,
  onRetry,
}: {
  visible: boolean;
  loading?: boolean;
  loadError?: boolean;
  failure?: UsageFailure | null;
  unsupported?: boolean;
  lastReadAt?: number;
  onRetry?: () => void;
  usage: UsageReport | null;
  /** The regular shell has room for a year of columns; a phone for five months. */
  layout?: SizeClass;
  /** The live radar rows, so a session shows its agent's REAL icon rather than the
      neutral monogram — /api/usage carries no icon hint of its own. */
  agents?: Agent[];
  pal: Palette;
  lang: Lang;
  onClose: () => void;
}) {
  const zh = lang === 'zh';
  const t = (en: string, cn: string) => (zh ? cn : en);
  const v = buildUsageView(usage);
  const names = agentNames(usage);
  const byPane = new Map(agents.map(a => [a.pane_id, a]));

  const nowSecs = Math.floor(Date.now() / 1000);
  const tokens = tokensView(usage?.history, zh);
  // The year at a glance (usage-activity): the calendar heatmap, the weekly bars and the
  // cumulative line share the figures above them; `mode` picks the picture. A tapped day
  // reads out under the grid; today until one is tapped.
  const [mode, setMode] = useState<ActivityMode>('day');
  const [picked, setPicked] = useState('');
  const [heatWidth, setHeatWidth] = useState(0);
  const maxWeeks = layout === 'regular' ? 44 : 26;
  const weeks = heatWidth > 0
    ? Math.max(12, Math.min(maxWeeks, Math.floor((heatWidth - 28 - 26 + 3) / 16)))
    : layout === 'regular' ? 44 : 20;
  const activity = activityView(usage?.history, zh, weeks, nowSecs);
  const dark = pal.bg !== '#F2F2F7';
  const ramp = dark ? ACTIVITY_RAMP.dark : ACTIVITY_RAMP.light;
  const todayKey = activity?.rows.flatMap(r => r.cells).find(c => c.today)?.date ?? '';
  const readout = dayReadout(usage?.history, picked || todayKey, zh);
  const tight = tightestWindow(usage, zh);
  const quotaLead = tight && showQuotaLead(v.windows);
  const tightReset = tight ? quotaResetCaption(tight.resetAt, tight.resetUnix, nowSecs, zh) : '';
  const mWarn = machineWarn(v.machine, zh);
  const {shown, rest, restTok} = splitSessions(v.sessions);
  // Folding the quiet ones is a SUMMARY, not a deletion: they were all on screen before,
  // and a count with no way back would lose them.
  const [restOpen, setRestOpen] = useState(false);
  const [detailsOpen, setDetailsOpen] = useState(false);
  const problem = loadError ? failure ?? {kind: 'unknown' as const, detail: 'Usage read failed'}
    : unsupported ? {kind: 'unsupported' as const, detail: 'HTTP 404'} : null;
  const problemText = (() => {
    switch (problem?.kind) {
      case 'timeout': return [t('Usage is taking too long', '读取用量耗时过长'), t('The server did not finish this read in time. Try again; your usage has not been reset.', '服务器未能及时完成读取。可以重试；用量数据并未重置。')];
      case 'network': return [t('Could not reach the Mac', '无法连接到 Mac'), t('Check this device’s connection to the server, then try again.', '检查当前设备与服务器的连接后重试。')];
      case 'auth': return [t('Pairing is no longer accepted', '配对已失效'), t('Open connection settings and pair this device with the server again.', '请在连接设置中重新配对当前设备与服务器。')];
      case 'owner': return [t('Usage needs an owner connection', '用量需要所有者连接'), t('Open Usage from a device paired as an owner.', '请通过以所有者身份配对的设备查看用量。')];
      case 'server': return [t('The Mac could not read usage', '服务器无法读取用量'), t('Try again. If this keeps happening, run gtmux usage on the server to check its source.', '请重试。如果持续失败，可在服务器上运行 gtmux usage 检查数据源。')];
      case 'invalid': return [t('Usage response is unreadable', '用量响应无法读取'), t('The server returned a response this app could not use. Try again.', '服务器返回了此 App 无法使用的响应。请重试。')];
      case 'unsupported': return [t('Usage is unavailable on this Mac', '这台服务器不支持用量读取'), t('Check the gtmux version on the connected server.', '请检查所连接服务器上的 gtmux 版本。')];
      default: return [t('Could not read usage', '无法读取用量'), t('Try again. If this keeps happening, check the connection to the server.', '请重试。如果持续失败，请检查与服务器的连接。')];
    }
  })();
  const notice = (previous: boolean) => (
    <View testID="usage-load-state" style={[styles.loadCard, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
      <View style={styles.loadHead}>
        <Text style={[styles.loadGlyph, {color: ERRORED_COLOR}]}>!</Text>
        <Text accessibilityRole="alert" style={[styles.loadTitle, {color: pal.fg}]}>{problemText[0]}</Text>
      </View>
      <Text style={[styles.loadBody, {color: pal.fg2}]}>{problemText[1]}</Text>
      {previous && <Text style={[styles.loadPrevious, {color: pal.fg3}]}>
        {t('Showing the last successful reading', '正在显示上次成功读取的结果')}
        {lastReadAt ? ` · ${new Date(lastReadAt).toLocaleTimeString(zh ? 'zh-CN' : 'en-US', {hour: 'numeric', minute: '2-digit'})}` : ''}
      </Text>}
      {onRetry && problem?.kind !== 'auth' && problem?.kind !== 'owner' && problem?.kind !== 'unsupported' &&
        <TouchableOpacity testID="usage-retry" accessibilityRole="button" accessibilityLabel={t('Retry reading usage', '重试读取用量')}
          onPress={onRetry} style={[styles.loadAction, {borderColor: pal.divider, backgroundColor: pal.raised}]}>
          <Text style={[styles.loadActionText, {color: pal.fg}]}>{t('Try again', '重试')}</Text>
        </TouchableOpacity>}
      <TouchableOpacity testID="usage-error-details" accessibilityRole="button" accessibilityState={{expanded: detailsOpen}}
        onPress={() => setDetailsOpen(x => !x)} style={styles.loadDetailsButton}>
        <Text style={[styles.loadDetailsText, {color: pal.fg3}]}>{t('Technical details', '技术详情')} {detailsOpen ? '⌃' : '⌄'}</Text>
      </TouchableOpacity>
      {detailsOpen && <Text selectable style={[styles.loadDetail, {color: pal.fg3}]}>{problem?.detail}</Text>}
    </View>
  );
  // The radar's row when we have it (real icon), else just enough for the neutral
  // monogram — never a blank square.
  const agentOf = (paneId: string, label: string): Agent =>
    (paneId ? byPane.get(paneId) : undefined) ?? ({agent: label, icon: label} as Agent);
  // An agent with a plan and no live session reaches no radar row, so there is nothing
  // to copy an icon hint from — and that is exactly Codex on a Claude-only day. The
  // fallback now carries BOTH halves the avatar needs: the display name (which the
  // server supplies from the agent registry) and a non-empty hint, so the fetch happens.
  // `/api/icon` answers to the key as well as the label, so either spelling resolves.
  const avatarFor = (key: string, display?: string): Agent => {
    const label = display || names[key] || key;
    for (const a of agents) if ((a.agent ?? '') === label) return {...a, icon: a.icon || key};
    return {agent: label, icon: key} as Agent;
  };

  return (
    <Modal
      supportedOrientations={MODAL_ORIENTATIONS}
      visible={visible}
      animationType="slide"
      presentationStyle="pageSheet"
      onRequestClose={onClose}>
      <View style={[styles.root, {backgroundColor: pal.bg}]}>
        <View style={[styles.head, {borderBottomColor: pal.divider}]}>
          <View style={styles.mid}>
            <Text style={[styles.title, {color: pal.fg}]}>{t('Usage', '用量')}</Text>
          </View>
          <TouchableOpacity
            testID="hq-usage-close"
            accessibilityRole="button"
            accessibilityLabel={t('Close usage', '关闭用量')}
            onPress={onClose}
            hitSlop={hit}
            style={[styles.close, {borderColor: pal.divider}]}>
            <Text style={[styles.closeText, {color: pal.fg}]}>{t('Done', '完成')}</Text>
          </TouchableOpacity>
        </View>

        {!usage && loading && !problem ? <View testID="usage-load-state" style={styles.loadState}>
          <LoadingMark color={pal.fg2} />
          <Text style={[styles.loadTitle, {color: pal.fg}]}>{t('Reading usage', '正在读取用量')}</Text>
          <Text style={[styles.loadBody, {color: pal.fg2, textAlign: 'center'}]}>{t('Collecting usage from the server can take a while when many sessions are open.', '打开的会话较多时，从服务器收集用量可能需要一些时间。')}</Text>
        </View> : !usage && problem ? <View style={styles.loadState}>{notice(false)}</View> : <ScrollView contentContainerStyle={styles.pad}>
          {problem ? notice(true) : loading ? <Text style={[styles.refreshNote, {color: pal.fg3}]}>{t('Refreshing usage…', '正在更新用量…')}</Text> : null}
          {/* What you came for, before the sections. Which window is tightest, and
              whether the machine is about to stop all of it — those sat at row 3 and row
              25, and on 2026-09-10 an amber disk warning was 18 session rows below the
              fold. The sections below are unchanged; this only says it first. */}
          {(quotaLead || mWarn) && (
            <View testID="usage-lead" style={[styles.lead, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              {quotaLead ? (
                <View style={styles.leadTop}>
                  <Text style={[styles.leadHead, {color: pal.fg}]}>
                    {t(`Quota used: ${tight.pct}%`, `额度已用 ${tight.pct}%`)}
                  </Text>
                  <Text style={[styles.leadSub, {color: pal.fg2}]}>
                    {tight.agentName} · {quotaWindowLabel(tight.window, zh)}
                    {tightReset ? ` · ${tightReset}` : ''}
                  </Text>
                </View>
              ) : null}
              {mWarn ? (
                <View style={[styles.leadWarn, {borderTopColor: pal.divider, backgroundColor: AMBER_WASH}]}>
                  <Text style={[styles.leadWarnGlyph, {color: ERRORED_COLOR}]}>⚠</Text>
                  <Text style={[styles.leadWarnText, {color: pal.fg}]}>{mWarn}</Text>
                </View>
              ) : null}
            </View>
          )}
          <UsageAccounts usage={usage} pal={pal} zh={zh} dark={dark} now={nowSecs} avatarFor={avatarFor} />

          {/* Tokens by day (usage-daily-totals): the sum people ask for — today and this
              week, across every agent — then seven thin bars, one neutral series (colour
              is status only, so no colour and no legend), today's bar in the stronger
              ink, a number only on today and the tallest day, weekday initials beneath;
              then the week's split per agent. Absent on an older serve rather than a row
              of zeros. */}
          {tokens && (
            <>
              <Section pal={pal} text={t('Output tokens', '输出 Token')} />
              <Text style={[styles.note, {color: pal.fg3}]}>{t('Recorded conversations · local days', '已记录的对话 · 按当地日期')}</Text>
              {activity ? (
                <>
                  {/* The year at a glance (usage-activity, 2026-09-15): three figures,
                      the stats a reader asks of a year, then one of three pictures of
                      the same series. The greens are GitHub's contribution ramp, the
                      commander's choice so the picture reads the same everywhere; it is
                      a chart, not a status, and the legend says so. */}
                  <View style={styles.tokensHead} testID="usage-tokens">
                    {activity.figs.map(f => (
                      <View key={f.key}>
                        <Text style={[styles.tokensFig, {color: pal.fg}]}>{compactTok(f.value)}</Text>
                        <Text style={[styles.tokensKey, {color: pal.fg3}]}>{f.key}</Text>
                      </View>
                    ))}
                  </View>
                  <View style={styles.statsLine} testID="usage-stats">
                    {activity.stats.map(x => (
                      <Text key={x} style={[styles.statsText, {color: pal.fg2}]}>
                        {x}
                      </Text>
                    ))}
                  </View>
                  <View style={styles.modes}>
                    {(['day', 'week', 'cum'] as ActivityMode[]).map(m => (
                      <TouchableOpacity
                        key={m}
                        testID={`usage-mode-${m}`}
                        accessibilityLabel={m === 'day' ? t('daily', '按天') : m === 'week' ? t('weekly', '按周') : t('cumulative', '累计')}
                        onPress={() => setMode(m)}
                        style={[styles.modeChip, {borderColor: pal.divider}, mode === m && {backgroundColor: pal.rowSelected}]}>
                        <Text style={[styles.modeText, {color: mode === m ? pal.fg : pal.fg2}]}>
                          {m === 'day' ? t('daily', '按天') : m === 'week' ? t('weekly', '按周') : t('cumulative', '累计')}
                        </Text>
                      </TouchableOpacity>
                    ))}
                    <Text style={[styles.modeRange, {color: pal.fg3}]}>{activity.range}</Text>
                  </View>
                  {mode === 'day' && (
                    <View
                      style={styles.heat}
                      testID="usage-heatmap"
                      onLayout={e => setHeatWidth(e.nativeEvent.layout.width)}>
                      <ScrollView horizontal showsHorizontalScrollIndicator={false}>
                        <View>
                          <View style={styles.heatMonths}>
                            {activity.months.map(m => (
                              <Text key={m.col} style={[styles.heatMonth, {left: 26 + m.col * 16, color: pal.fg3}]}>
                                {m.label}
                              </Text>
                            ))}
                          </View>
                          {activity.rows.map((r, ri) => (
                            <View key={ri} style={styles.heatRow}>
                              <Text style={[styles.heatLabel, {color: pal.fg3}]}>{r.label}</Text>
                              {r.cells.map((c, ci) =>
                                c.level < 0 ? (
                                  <View key={ci} style={styles.heatCell} />
                                ) : (
                                  <TouchableOpacity
                                    key={ci}
                                    testID={`usage-day-${c.date}`}
                                    accessibilityRole="button"
                                    accessibilityLabel={dayReadout(usage?.history, c.date, zh) || c.date}
                                    onPress={() => setPicked(c.date)}
                                    style={[
                                      styles.heatCell,
                                      {backgroundColor: ramp[c.level]},
                                      (picked ? picked === c.date : c.today) && {borderWidth: 1.5, borderColor: pal.fg},
                                      c.today && !picked && {borderColor: pal.fg2},
                                    ]}
                                  />
                                ),
                              )}
                            </View>
                          ))}
                        </View>
                      </ScrollView>
                      <View style={styles.heatFoot}>
                        <Text style={[styles.readout, {color: pal.fg2}]} numberOfLines={1}>
                          {readout}
                        </Text>
                        <Text style={[styles.legendText, {color: pal.fg3}]}>{t('Less', '少')}</Text>
                        {ramp.map(bg => (
                          <View key={bg} style={[styles.legendCell, {backgroundColor: bg}]} />
                        ))}
                        <Text style={[styles.legendText, {color: pal.fg3}]}>{t('More', '多')}</Text>
                      </View>
                    </View>
                  )}
                  {mode === 'week' && (
                    <View style={styles.heat} testID="usage-weeks">
                      <View style={styles.weekBars}>
                        {activity.weekBars.map(b => (
                          <View key={b.start} style={styles.weekCol}>
                            <View
                              style={[
                                styles.weekBar,
                                {height: Math.max(2, Math.round(60 * b.frac)), backgroundColor: ramp[b.level]},
                                b.current && {borderWidth: 1.5, borderColor: pal.fg2},
                              ]}
                            />
                          </View>
                        ))}
                      </View>
                      {/* Month labels sit at their column's left edge, unconstrained, so
                          "May" is never squeezed into an 11pt column as "M…". */}
                      <View style={styles.weekMonths}>
                        {activity.weekBars.map((b, i) =>
                          b.month ? (
                            <Text key={b.start} style={[styles.weekMonth, {left: `${(i / activity.weeks) * 100}%`, color: pal.fg3}]} numberOfLines={1}>
                              {b.month}
                            </Text>
                          ) : null,
                        )}
                      </View>
                      <Text style={[styles.readout, {color: pal.fg2}]} numberOfLines={1}>
                        {(() => {
                          const top = activity.weekBars.reduce((a, b) => (b.out > a.out ? b : a));
                          const d = new Date(top.start + 'T12:00:00');
                          const when = zh ? `${d.getMonth() + 1}月${d.getDate()}日` : `${['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][d.getMonth()]} ${d.getDate()}`;
                          return t(`week of ${when} highest · ${compactTok(top.out)} · ringed = this week`, `${when}那周最高 · ${compactTok(top.out)} · 描边的是本周`);
                        })()}
                      </Text>
                    </View>
                  )}
                  {mode === 'cum' && (
                    <View style={styles.heat} testID="usage-cumulative">
                      <View style={styles.cumBox}>
                        {activity.cumulative.map((v, i) => (
                          <View
                            key={i}
                            style={[styles.cumCol, {height: `${Math.max(2, Math.round(v * 100))}%`, backgroundColor: ramp[3]}]}
                          />
                        ))}
                      </View>
                      <View style={styles.cumFoot}>
                        <Text style={[styles.legendText, {color: pal.fg3}]}>{activity.range}</Text>
                        <Text style={[styles.cumTotal, {color: pal.fg}]}>{activity.cumulativeLabel}</Text>
                      </View>
                    </View>
                  )}
                </>
              ) : (
                <>
                  {/* An older serve (no `activity`): the seven-day bars as before. */}
                  <View style={styles.tokensHead} testID="usage-tokens">
                    <View>
                      <Text style={[styles.tokensFig, {color: pal.fg}]}>{compactTok(tokens.today)}</Text>
                      <Text style={[styles.tokensKey, {color: pal.fg3}]}>{t('today', '今天')}</Text>
                    </View>
                    <View>
                      <Text style={[styles.tokensFig, {color: pal.fg}]}>{compactTok(tokens.week)}</Text>
                      <Text style={[styles.tokensKey, {color: pal.fg3}]}>{t('last 7 days', '近 7 天')}</Text>
                    </View>
                  </View>
                  <View style={styles.bars}>
                    {tokens.bars.map(b => (
                      <View key={b.date} style={styles.barCol} testID={`usage-day-${b.date}`}>
                        <Text style={[styles.barLabel, {color: b.today ? pal.fg : pal.fg2}]} numberOfLines={1}>
                          {b.labelled ? compactTok(b.out) : ' '}
                        </Text>
                        <View style={styles.barTrack}>
                          <View
                            style={[
                              styles.bar,
                              {height: Math.max(2, Math.round(56 * b.frac)), backgroundColor: b.today ? pal.fg2 : pal.fg3},
                              !b.today && {opacity: 0.55},
                            ]}
                          />
                        </View>
                        <Text style={[styles.barDay, {color: b.today ? pal.fg : pal.fg3}]}>{b.weekday}</Text>
                      </View>
                    ))}
                  </View>
                </>
              )}
              {tokens.byAgent.length > 0 && <View testID="usage-token-breakdown" style={[styles.tokenBreakdown, {borderTopColor: pal.divider}]}>
                <View style={styles.tokenRow}>
                  <Text style={[styles.tokenName, styles.tokenCaption, {color: pal.fg3}]}>{t('By agent', '按 Agent 统计')}</Text>
                  <Text style={[styles.tokenNumber, styles.tokenCaption, {color: pal.fg3}]}>{t('Today', '今天')}</Text>
                  <Text style={[styles.tokenNumber, styles.tokenCaption, {color: pal.fg3}]}>{t('Last 7 days', '近 7 天')}</Text>
                </View>
                {tokens.byAgent.map(a => <View key={a.agent} style={styles.tokenRow} testID={`usage-tokens-${a.agent}`}>
                  <View style={styles.tokenName}>
                    <AgentAvatar agent={avatarFor(a.agent, a.name)} size={14} radius={4} bg={pal.surface} fg={pal.fg3} />
                    <Text style={[styles.tokenLabel, {color: pal.fg2}]}>{a.name}</Text>
                  </View>
                  <Text style={[styles.tokenNumber, {color: pal.fg2}]}>{compactTok(a.today)}</Text>
                  <Text style={[styles.tokenNumber, {color: pal.fg}]}>{compactTok(a.week)}</Text>
                </View>)}
              </View>}
            </>
          )}

          {/* Ranked by trouble, not by size: a warned session is what you came for.
              Eighteen rows of history is a wall that hides both the warned ones and the
              machine section under them, so the quiet ones become a count. A WARNED
              session is never folded away, whatever it is doing. */}
          {v.sessions.length > 0 && (
            <>
              <Section pal={pal} text={t('Sessions', '会话')} />
              {(restOpen ? [...shown, ...rest] : shown).map(s => (
                <View
                  key={s.key || s.paneId || s.loc}
                  style={[styles.session, s.warn ? {backgroundColor: AMBER_WASH} : null]}
                  testID={`usage-session-${s.paneId}`}>
                  <AgentAvatar agent={agentOf(s.paneId, s.agent)} size={20} radius={6} bg={pal.surface} fg={pal.fg3} />
                  <View style={styles.sessionMid}>
                    <Text style={[styles.loc, {color: pal.fg}]} numberOfLines={1}>
                      {s.loc}
                    </Text>
                    {/* The sub-line no longer repeats ctx: the warned column says it
                        once, in the core's own wording. Two roundings of one fact sat
                        side by side until 2026-09-10 — "ctx 99%" beside "ctx 100%". */}
                    <Text style={[styles.sessionSub, {color: pal.fg2}]} numberOfLines={1}>
                      {compactTok(s.tok)}
                      {!s.warn && s.ctx > 0 ? ` · ctx ${Math.round(s.ctx * 100)}%` : ''}
                    </Text>
                  </View>
                  <View style={styles.sessionEnd}>
                    <Text
                      style={[styles.sessionFig, {color: s.warn ? ERRORED_COLOR : pal.fg}]}
                      numberOfLines={1}>
                      {s.warn ? s.warn : `${compactTok(s.rate)}/m`}
                    </Text>
                    <Text style={[styles.sessionState, {color: pal.fg3}]} numberOfLines={1}>
                      {s.warn ? t('nearly full', '快满了') : t('running', '在跑')}
                    </Text>
                  </View>
                </View>
              ))}
              {rest.length > 0 && (
                <TouchableOpacity
                  testID="usage-rest"
                  accessibilityRole="button"
                  accessibilityState={{expanded: restOpen}}
                  onPress={() => setRestOpen(v => !v)}
                  style={[styles.rest, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                  <Text style={[styles.restText, {color: pal.fg2}]} numberOfLines={2}>
                    {restOpen
                      ? t('Hide the idle ones', '收起停着的')
                      : zh
                        ? `其余 ${rest.length} 个会话停着，共 ${compactTok(restTok)}`
                        : `${sessionCount(rest.length, false)} idle, ${compactTok(restTok)} between them`}
                  </Text>
                  <Text style={[styles.restChevron, {color: pal.fg3}]}>{restOpen ? '⌃' : '⌄'}</Text>
                </TouchableOpacity>
              )}
            </>
          )}

          {machineLines(v.machine, zh).length > 0 && (
            <>
              <Section pal={pal} text={t('Machine', '机器')} />
              {machineLines(v.machine, zh).map(m => {
                const kind = machineKind(m.label);
                const tone = m.warn ? ERRORED_COLOR : pal.fg3;
                return (
                  <View key={m.label} style={styles.machine} testID={`usage-machine-${m.label}`}>
                    {kind ? (
                      <MachineIcon kind={kind} color={tone} />
                    ) : (
                      <Text style={[styles.glyph, {color: tone}]}>·</Text>
                    )}
                    <Text style={[styles.rowKey, {color: pal.fg2}]}>{m.label}</Text>
                    {/* The icon says WHICH resource; state stays encoded three ways —
                        this glyph, the colour, and the wording (DESIGN §1). */}
                    {m.warn ? <Text style={[styles.glyph, {color: ERRORED_COLOR}]}>⚠</Text> : null}
                    <Text style={[styles.pct, {color: m.warn ? ERRORED_COLOR : pal.fg}]}>{m.value}</Text>
                  </View>
                );
              })}
            </>
          )}

          {v.windows.length === 0 && v.sessions.length === 0 && !(usage?.limits?.balances?.length) && !tokens && (
            <Text style={[styles.empty, {color: pal.fg3}]}>
              {t('No usage reported yet. It fills in as your agents run.', '还没有用量数据。agent 跑起来就会有。')}
            </Text>
          )}
        </ScrollView>}
      </View>
    </Modal>
  );
}

function Section({pal, text}: {pal: Palette; text: string}) {
  return <Text style={[styles.section, {color: pal.fg3}]}>{text}</Text>;
}

// The amber wash behind a warned row. Derived from ERRORED_COLOR rather than picked, so
// the two cannot drift; kept faint because the row's own amber text is the signal.
const AMBER_WASH = 'rgba(245,158,11,0.07)';

const styles = StyleSheet.create({
  tokenBreakdown: {marginHorizontal: 14, marginTop: 10, paddingTop: 8, borderTopWidth: StyleSheet.hairlineWidth, gap: 7},
  tokenRow: {flexDirection: 'row', alignItems: 'center', gap: 8},
  tokenName: {flex: 1, flexDirection: 'row', alignItems: 'center', gap: 6, minWidth: 0},
  tokenLabel: {fontSize: 12, flexShrink: 1},
  tokenNumber: {width: 76, textAlign: 'right', fontSize: 12, fontVariant: ['tabular-nums']},
  tokenCaption: {fontSize: 11},
  loadState: {flex: 1, paddingHorizontal: 14, paddingTop: 24, alignItems: 'center', gap: 12},
  loadCard: {width: '100%', maxWidth: 520, alignSelf: 'center', marginTop: 12, padding: 16, borderWidth: StyleSheet.hairlineWidth, borderRadius: 12, gap: 9},
  loadHead: {flexDirection: 'row', alignItems: 'center', gap: 9},
  loadGlyph: {fontSize: 15, fontWeight: '800', width: 18, textAlign: 'center'},
  loadTitle: {fontSize: 16, fontWeight: '700', flexShrink: 1},
  loadBody: {fontSize: 13, lineHeight: 19},
  loadPrevious: {fontSize: 11.5, lineHeight: 16},
  loadAction: {minHeight: 44, alignSelf: 'flex-start', justifyContent: 'center', borderWidth: StyleSheet.hairlineWidth, borderRadius: 8, paddingHorizontal: 16, marginTop: 4},
  loadActionText: {fontSize: 13, fontWeight: '600'},
  loadDetailsButton: {minHeight: 36, alignSelf: 'flex-start', justifyContent: 'center', marginTop: 2},
  loadDetailsText: {fontSize: 11.5},
  loadDetail: {fontSize: 11, lineHeight: 15},
  refreshNote: {fontSize: 11.5, marginHorizontal: 14, marginTop: 12},
  root: {flex: 1},
  lead: {
    marginHorizontal: 14,
    marginTop: 12,
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    overflow: 'hidden',
  },
  leadTop: {paddingHorizontal: 13, paddingTop: 12, paddingBottom: 10, gap: 3},
  leadHead: {fontSize: 15, fontWeight: '700', letterSpacing: -0.2},
  leadSub: {fontSize: 12.5, lineHeight: 17},
  leadWarn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 9,
    paddingHorizontal: 13,
    paddingVertical: 10,
    borderTopWidth: StyleSheet.hairlineWidth,
  },
  leadWarnGlyph: {fontSize: 13, fontWeight: '700'},
  leadWarnText: {flex: 1, fontSize: 12.5, lineHeight: 17},
  sessionMid: {flex: 1, minWidth: 0},
  sessionEnd: {alignItems: 'flex-end'},
  sessionFig: {fontSize: 13, fontWeight: '700', fontVariant: ['tabular-nums']},
  sessionState: {fontSize: 10.5, marginTop: 2},
  rest: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    marginHorizontal: 14,
    marginTop: 8,
    minHeight: 44,
    justifyContent: 'center',
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 10,
    paddingHorizontal: 13,
    paddingVertical: 12,
  },
  restText: {flex: 1, fontSize: 12.5, lineHeight: 17},
  restChevron: {fontSize: 13, fontWeight: '700'},
  head: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 14,
    paddingVertical: 12,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  mid: {flex: 1},
  title: {fontSize: 17, fontWeight: '700'},
  sub: {fontSize: 11.5, marginTop: 2},
  close: {minHeight: 44, minWidth: 44, alignItems: 'center', justifyContent: 'center', borderWidth: StyleSheet.hairlineWidth, borderRadius: 8, paddingHorizontal: 12, paddingVertical: 6},
  closeText: {fontSize: 13, fontWeight: '600'},
  pad: {paddingBottom: 32},
  section: {
    fontSize: 10.5,
    fontWeight: '700',
    letterSpacing: 0.5,
    textTransform: 'uppercase',
    paddingHorizontal: 14,
    paddingTop: 18,
    paddingBottom: 6,
  },
  row: {flexDirection: 'row', alignItems: 'baseline', gap: 10, paddingHorizontal: 14, paddingVertical: 7},
  rowKey: {flex: 1, fontSize: 13},
  pct: {fontSize: 13.5, fontWeight: '600', fontVariant: ['tabular-nums']},
  rowSub: {fontSize: 11.5, fontVariant: ['tabular-nums']},
  session: {flexDirection: 'row', alignItems: 'center', gap: 9, paddingHorizontal: 14, paddingVertical: 8},
  sessionSub: {fontSize: 11.5, marginTop: 2, fontVariant: ['tabular-nums']},
  glyph: {fontSize: 12, width: 13, textAlign: 'center'},
  machine: {flexDirection: 'row', alignItems: 'center', gap: 10, paddingHorizontal: 14, paddingVertical: 8},
  note: {fontSize: 11.5, paddingHorizontal: 14, paddingBottom: 6, lineHeight: 16},
  tokensHead: {flexDirection: 'row', alignItems: 'flex-end', gap: 18, paddingHorizontal: 14, paddingBottom: 6},
  tokensFig: {fontSize: 22, fontWeight: '700', letterSpacing: -0.3, fontVariant: ['tabular-nums']},
  tokensKey: {fontSize: 10.5, marginTop: 1},
  // Capped so seven bars stay bars on an iPad (full width there drew 180pt slabs);
  // on a phone the cap is never reached.
  bars: {flexDirection: 'row', alignItems: 'flex-end', gap: 8, paddingHorizontal: 14, paddingTop: 4, paddingBottom: 6, height: 92, maxWidth: 520},
  barCol: {flex: 1, alignItems: 'center', gap: 3},
  barLabel: {fontSize: 9.5, fontVariant: ['tabular-nums']},
  barTrack: {height: 56, width: '100%', justifyContent: 'flex-end'},
  bar: {width: '100%', borderRadius: 2},
  barDay: {fontSize: 9.5},
  // The year at a glance (usage-activity).
  statsLine: {flexDirection: 'row', flexWrap: 'wrap', columnGap: 12, rowGap: 3, paddingHorizontal: 14, paddingBottom: 8},
  statsText: {fontSize: 11.5, fontVariant: ['tabular-nums']},
  modes: {flexDirection: 'row', alignItems: 'center', gap: 8, paddingHorizontal: 14, paddingBottom: 10},
  modeChip: {paddingHorizontal: 12, paddingVertical: 5, borderRadius: 16, borderWidth: StyleSheet.hairlineWidth},
  modeText: {fontSize: 12.5, fontWeight: '600'},
  modeRange: {flex: 1, textAlign: 'right', fontSize: 11},
  heat: {paddingHorizontal: 14, paddingBottom: 6},
  heatMonths: {height: 14, position: 'relative'},
  heatMonth: {position: 'absolute', top: 0, fontSize: 10},
  heatRow: {flexDirection: 'row', alignItems: 'center', gap: 3, marginBottom: 3},
  heatLabel: {width: 23, fontSize: 9.5, textAlign: 'right'},
  heatCell: {width: 13, height: 13, borderRadius: 2.5},
  heatFoot: {flexDirection: 'row', alignItems: 'center', gap: 3, paddingTop: 6, paddingLeft: 26},
  readout: {flex: 1, fontSize: 11.5, fontVariant: ['tabular-nums'], marginRight: 6},
  legendText: {fontSize: 9.5, marginHorizontal: 2},
  legendCell: {width: 10, height: 10, borderRadius: 2},
  weekBars: {flexDirection: 'row', alignItems: 'flex-end', gap: 4, height: 64},
  weekCol: {flex: 1, alignItems: 'center', justifyContent: 'flex-end'},
  weekBar: {width: '100%', borderRadius: 2},
  weekMonths: {position: 'relative', height: 14, marginTop: 3},
  weekMonth: {position: 'absolute', top: 0, fontSize: 9.5},
  cumBox: {flexDirection: 'row', alignItems: 'flex-end', gap: 1, height: 70},
  cumCol: {flex: 1, borderRadius: 1},
  cumFoot: {flexDirection: 'row', justifyContent: 'space-between', paddingTop: 6},
  cumTotal: {fontSize: 13, fontWeight: '600', fontVariant: ['tabular-nums']},
  loc: {fontSize: 13.5, fontWeight: '600'},
  warn: {fontSize: 11.5, fontWeight: '600'},
  empty: {fontSize: 13, paddingHorizontal: 14, paddingTop: 24},
});
