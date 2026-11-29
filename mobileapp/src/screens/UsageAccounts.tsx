import React, {useState} from 'react';
import {StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import {UsageReport} from '../api/client';
import {Agent} from '../api/types';
import {AgentAvatar} from '../ui/AgentAvatar';
import {BRAND, ERRORED_COLOR, Palette} from '../ui/theme';
import {relTime} from './hqZones';
import {
  compactTok,
  contextCapacityCards,
  isSessionWindowKind,
  PlanGroup,
  planByAgent,
  quotaGroups,
  quotaResetCaption,
  quotaTone,
  quotaWindowLabel,
  recordedPlan,
  sessionCount,
  unreadableReason,
  usageSourceNote,
  windowPaceInfo,
} from './usageModel';

/** Platform capacity, exact wallet balances, and session context limits per selected agent. */
export function UsageAccounts({usage, pal, zh, dark, now, avatarFor}: {
  usage: UsageReport | null;
  pal: Palette;
  zh: boolean;
  dark: boolean;
  now: number;
  avatarFor: (key: string, name?: string) => Agent;
}) {
  const [expanded, setExpanded] = useState(false);
  const t = (en: string, cn: string) => (zh ? cn : en);
  const groups = quotaGroups(planByAgent(usage, zh));
  const balances = usage?.limits?.balances ?? [];
  const contextCards = contextCapacityCards(usage, zh);
  const dshGap = usage?.sources?.some(s => s.agent === 'dsh') && !balances.some(b => b.agent === 'dsh');
  const oldCount = groups.historical.reduce((n, g) => n + g.windows.length, 0);
  const hasCurrent = groups.current.length > 0 || balances.length > 0 || contextCards.length > 0;
  const hasOfficialCurrent = groups.current.length > 0 || balances.length > 0;
  if (!hasCurrent && !oldCount && !groups.unavailable.length && !dshGap) return null;

  const renderQuotaCard = (g: PlanGroup, historicalCard = false) => {
    const modelBadge = g.windows.length > 1 ? t('Multi-window', '多窗口额度') : t('Quota', '订阅额度');
    const nonSession = g.windows.filter(w => !isSessionWindowKind(w.kind));
    const tightWin = (nonSession.length > 0 ? nonSession : g.windows).reduce(
      (a, b) => (b.pct > a.pct ? b : a),
      g.windows[0],
    );
    const tightLeft = tightWin ? Math.max(0, 100 - Math.min(100, tightWin.pct)) : undefined;
    const headTone = tightWin && !historicalCard ? quotaTone(tightWin.tier, tightWin.pct, dark) : null;

    return (
      <View
        key={`${historicalCard ? 'hist' : 'cur'}:${g.agent || g.name}`}
        style={[
          styles.card,
          {
            backgroundColor: historicalCard ? 'transparent' : pal.surface,
            borderColor: pal.divider,
          },
        ]}>
        <View style={styles.cardHead}>
          <AgentAvatar agent={avatarFor(g.agent, g.name)} size={20} radius={6} bg={pal.raised} fg={pal.fg3} />
          <Text style={[styles.groupName, {color: pal.fg}]} numberOfLines={1}>
            {g.name}
          </Text>
          {!historicalCard ? (
            <View style={[styles.badge, {backgroundColor: pal.raised, borderColor: pal.divider}]}>
              <Text style={[styles.badgeText, {color: pal.fg2}]}>{modelBadge}</Text>
            </View>
          ) : null}
          <View style={styles.spacer} />
          {!historicalCard && tightLeft !== undefined ? (
            <Text style={[styles.headroom, {color: headTone?.text ?? pal.fg2}]}>
              {t(`${tightLeft}% left`, `剩 ${tightLeft}%`)}
            </Text>
          ) : null}
        </View>

        {g.windows.map(w => {
          const tone = w.stale
            ? {fill: pal.fg3, track: pal.divider, text: pal.fg3, edge: null}
            : quotaTone(w.tier, w.pct, dark);
          const pct = Math.max(0, Math.min(100, w.pct));
          const pace = !w.stale ? windowPaceInfo(w.kind, w.name, w.pct, w.resetUnix, now, zh) : null;
          const resetLine = w.stale
            ? `${t('Historical reading', '旧读数')}${w.observedAt ? ` · ${t('read', '读取于')} ${relTime(w.observedAt, now)}${t(' ago', '前')}` : ''}`
            : [quotaResetCaption(w.resetAt, w.resetUnix, now, zh), pace?.paceLabel ?? ''].filter(Boolean).join(' · ');

          return (
            <View key={w.name} style={styles.window} testID={`usage-window-${g.agent} ${w.name}`}>
              <View style={styles.line}>
                <Text style={[styles.key, {color: pal.fg2}]}>{quotaWindowLabel(w.name, zh)}</Text>
                <Text style={[styles.value, {color: tone.text ?? pal.fg}]}>
                  {t(`${w.pct}% used`, `已用 ${w.pct}%`)}
                </Text>
              </View>
              <View
                testID={`usage-bar-${g.agent} ${w.name}`}
                style={[
                  styles.track,
                  {backgroundColor: tone.track},
                  tone.edge ? {borderWidth: StyleSheet.hairlineWidth, borderColor: tone.edge} : null,
                ]}>
                {pct > 0 && <View style={[styles.fill, {width: `${pct}%`, backgroundColor: tone.fill}]} />}
                {pace?.elapsedPct !== undefined && pace.elapsedPct > 3 && pace.elapsedPct < 97 ? (
                  <View
                    pointerEvents="none"
                    style={[styles.paceTick, {left: `${pace.elapsedPct}%`, backgroundColor: pal.fg2}]}
                  />
                ) : null}
              </View>
              {resetLine ? (
                <Text style={[styles.caption, {color: pace?.paceState === 'ahead' && !w.stale ? ERRORED_COLOR : pal.fg3}]}>
                  {resetLine}
                </Text>
              ) : null}
            </View>
          );
        })}
      </View>
    );
  };

  return (
    <View testID="usage-accounts">
      <Text style={[styles.section, {color: pal.fg3}]}>{t('Limits & balances', '额度与余额')}</Text>
      <Text style={[styles.note, {color: pal.fg3}]}>
        {t('Reported by your providers · per-agent capacity', '平台报告的额度、账户余额与会话上下文容量')}
      </Text>

      <View style={styles.cardStack}>
        {groups.current.map(g => renderQuotaCard(g, false))}

        {balances.map(balance => (
          <View
            key={balance.account_id}
            testID="usage-balance"
            style={[styles.card, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
            <View style={styles.cardHead}>
              <AgentAvatar
                agent={avatarFor(balance.agent, balance.agent_name)}
                size={20}
                radius={6}
                bg={pal.raised}
                fg={pal.fg3}
              />
              <Text style={[styles.groupName, {color: pal.fg}]}>
                {balance.agent === 'dsh' ? t('DeepSeek Account', 'DeepSeek 账户') : balance.agent_name}
              </Text>
              <View style={[styles.badge, {backgroundColor: pal.raised, borderColor: pal.divider}]}>
                <Text style={[styles.badgeText, {color: pal.fg2}]}>{t('Balance', '余额')}</Text>
              </View>
            </View>
            <View style={styles.balanceRows}>
              {balance.wallets.map((wallet, i) => (
                <View
                  key={`${wallet.kind}:${wallet.currency}:${i}`}
                  style={[styles.walletPill, {backgroundColor: pal.raised, borderColor: pal.divider}]}>
                  <Text style={[styles.key, {color: pal.fg2}]}>
                    {wallet.kind === 'bonus' ? t('Bonus', '赠送') : t('Recharge', '充值')}
                  </Text>
                  <Text selectable style={[styles.value, {color: pal.fg}]}>
                    {`${wallet.currency} ${wallet.amount}`}
                  </Text>
                </View>
              ))}
            </View>
          </View>
        ))}

        {contextCards.map(card => {
          const ctxTone = card.hasWarn ? ERRORED_COLOR : dark ? '#60A5FA' : '#2563EB';
          return (
            <View
              key={`ctx:${card.agent}`}
              testID={`usage-context-card-${card.agent}`}
              style={[styles.card, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <View style={styles.cardHead}>
                <AgentAvatar agent={avatarFor(card.agent, card.name)} size={20} radius={6} bg={pal.raised} fg={pal.fg3} />
                <Text style={[styles.groupName, {color: pal.fg}]} numberOfLines={1}>
                  {card.name}
                </Text>
                <View style={[styles.badge, {backgroundColor: pal.raised, borderColor: pal.divider}]}>
                  <Text style={[styles.badgeText, {color: pal.fg3}]}>{t('Context', '上下文')}</Text>
                </View>
                <View style={styles.spacer} />
                {card.sessions > 0 ? (
                  <Text style={[styles.headroom, {color: pal.fg2}]}>{sessionCount(card.sessions, zh)}</Text>
                ) : null}
              </View>
              {card.sessions > 0 ? (
                <View style={styles.window}>
                  <View style={styles.line}>
                    <Text style={[styles.key, {color: pal.fg2}]}>
                      {t('Peak session context', '会话上下文峰值')}
                    </Text>
                    <Text style={[styles.value, {color: card.hasWarn ? ERRORED_COLOR : pal.fg}]}>
                      {`${card.peakCtxPct}%`}
                      {card.liveRate > 0 ? ` · ${compactTok(card.liveRate)}/m` : ''}
                    </Text>
                  </View>
                  <View style={[styles.track, {backgroundColor: pal.divider}]}>
                    {card.peakCtxPct > 0 ? (
                      <View style={[styles.fill, {width: `${card.peakCtxPct}%`, backgroundColor: ctxTone}]} />
                    ) : null}
                  </View>
                  <Text style={[styles.caption, {color: pal.fg3}]}>{card.scopeNote}</Text>
                </View>
              ) : (
                <Text style={[styles.caption, styles.cardFootNote, {color: pal.fg3}]}>
                  {`${card.scopeNote} · ${t('7d output', '近 7 天输出')} ${compactTok(card.weekOut)}`}
                </Text>
              )}
            </View>
          );
        })}
      </View>

      {!hasOfficialCurrent && contextCards.length === 0 && (
        <Text style={[styles.note, {color: pal.fg3}]}>
          {t('Current limits and balances are unavailable.', '暂时没有可用的当前额度或余额。')}
        </Text>
      )}

      <TouchableOpacity
        testID="usage-account-details"
        accessibilityRole="button"
        accessibilityState={{expanded}}
        accessibilityLabel={t('History & sources', '历史与数据来源')}
        onPress={() => setExpanded(!expanded)}
        style={[styles.disclosure, {borderTopColor: pal.divider}]}>
        <Text style={[styles.caption, {color: pal.fg2}]}>
          {t('History & sources', '历史与数据来源')}
          {oldCount ? t(` · ${oldCount} historical`, ` · ${oldCount} 条旧读数`) : ''}
        </Text>
        <Text style={[styles.caption, {color: BRAND}]}>{expanded ? t('Hide', '收起') : t('Show', '展开')}</Text>
      </TouchableOpacity>
      {expanded && (
        <View testID="usage-account-detail-content" style={[styles.details, {backgroundColor: pal.rowSelected}]}>
          <Text style={[styles.note, {color: pal.fg2}]}>
            {t(
              'Limits and balances come from providers. Output tokens below cover conversations recorded by the connected machine; they are not a bill or a quota percentage.',
              '额度和余额来自平台；下方输出 Token 只统计连接机器已记录的对话，不代表账单，也不能换算成额度百分比。',
            )}
          </Text>
          {groups.current.map(g => (
            <View key={g.agent} style={styles.metadata}>
              <Text style={[styles.caption, {color: pal.fg2}]}>{g.name}</Text>
              {g.windows.map(w => (
                <Text key={w.name} style={[styles.caption, {color: pal.fg3}]}>
                  {[
                    quotaWindowLabel(w.name, zh),
                    w.planType ? recordedPlan(w.planType, zh) : '',
                    w.observedAt ? `${t('Read', '读取于')} ${relTime(w.observedAt, now)}${t(' ago', '前')}` : '',
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </Text>
              ))}
            </View>
          ))}
          {balances.map(b => (
            <Text key={b.account_id} style={[styles.note, {color: pal.fg3}]}>
              {b.agent_name} · {t('Read', '读取于')} {relTime(b.observed_at, now)}
              {t(' ago', '前')}
            </Text>
          ))}
          {groups.historical.map(g => renderQuotaCard(g, true))}
          {groups.unavailable.map(g => (
            <Text key={g.agent} style={[styles.note, {color: pal.fg3}]}>
              {g.name} · {unreadableReason(g.unreadable!, g.name, zh)}
            </Text>
          ))}
          {dshGap && (
            <Text testID="usage-dsh-account-note" style={[styles.note, {color: pal.fg3}]}>
              {t('DeepSeek Account', 'DeepSeek 账户')} · {usageSourceNote(usage?.limits?.dsh_account_status, zh)}
            </Text>
          )}
        </View>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  section: {
    fontSize: 11,
    fontWeight: '700',
    letterSpacing: 1.2,
    textTransform: 'uppercase',
    marginHorizontal: 14,
    marginTop: 18,
    marginBottom: 4,
  },
  note: {fontSize: 12, lineHeight: 17, marginHorizontal: 14, marginVertical: 4},
  cardStack: {paddingHorizontal: 14, paddingTop: 6, gap: 10},
  card: {
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 12,
    paddingVertical: 10,
    gap: 6,
  },
  cardHead: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    paddingHorizontal: 12,
    paddingBottom: 2,
  },
  spacer: {flex: 1},
  groupName: {fontSize: 14, fontWeight: '700', flexShrink: 1},
  badge: {
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 6,
    paddingHorizontal: 6,
    paddingVertical: 1.5,
  },
  badgeText: {fontSize: 10.5, fontWeight: '600'},
  headroom: {fontSize: 12, fontWeight: '600', fontVariant: ['tabular-nums']},
  window: {paddingHorizontal: 12, paddingVertical: 4, gap: 5},
  line: {flexDirection: 'row', alignItems: 'baseline', gap: 8},
  key: {fontSize: 13, flex: 1},
  value: {fontSize: 13, fontWeight: '600', fontVariant: ['tabular-nums'], flexShrink: 1, textAlign: 'right'},
  caption: {fontSize: 11.5, lineHeight: 16},
  cardFootNote: {paddingHorizontal: 12},
  track: {height: 7, borderRadius: 3.5, overflow: 'hidden', position: 'relative'},
  fill: {height: '100%', minWidth: 6, borderRadius: 3.5},
  paceTick: {position: 'absolute', top: 0, bottom: 0, width: 1.5, opacity: 0.45},
  balanceRows: {paddingHorizontal: 12, paddingTop: 2, gap: 6},
  walletPill: {
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 8,
    paddingHorizontal: 10,
    paddingVertical: 7,
  },
  disclosure: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    minHeight: 44,
    marginHorizontal: 14,
    marginTop: 10,
    borderTopWidth: StyleSheet.hairlineWidth,
  },
  details: {borderRadius: 10, paddingVertical: 8, marginHorizontal: 14, gap: 4},
  metadata: {paddingHorizontal: 14, paddingVertical: 5, gap: 2},
});
