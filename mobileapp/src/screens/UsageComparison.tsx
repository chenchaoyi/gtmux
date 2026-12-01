import React, {useState} from 'react';
import {StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import {Agent} from '../api/types';
import {AgentAvatar} from '../ui/AgentAvatar';
import {Palette} from '../ui/theme';
import {
  AgentComparisonRow,
  AgentComparisonView,
  COMPARE_SERIES_COLORS,
  CompareMetric,
  compactTok,
} from './usageModel';

export function UsageComparison({
  comparison,
  pal,
  zh,
  dark,
  avatarFor,
}: {
  comparison: AgentComparisonView | null;
  pal: Palette;
  zh: boolean;
  dark: boolean;
  avatarFor: (key: string, display?: string) => Agent;
}) {
  const [metric, setMetric] = useState<CompareMetric>('7d');
  const t = (en: string, cn: string) => (zh ? cn : en);
  if (!comparison || comparison.rows.length === 0) return null;

  const seriesPalette = dark ? COMPARE_SERIES_COLORS.dark : COMPARE_SERIES_COLORS.light;

  const metricValue = (r: AgentComparisonRow): number => {
    switch (metric) {
      case 'today':
        return r.todayOut;
      case 'io':
        return r.weekIn;
      case 'capacity':
        return r.tightestQuotaPct !== undefined ? Math.max(4, r.tightestQuotaPct) : Math.max(4, r.peakCtxPct);
      default:
        return r.weekOut;
    }
  };

  const sortedRows = [...comparison.rows].sort((a, b) => metricValue(b) - metricValue(a) || a.name.localeCompare(b.name));
  const maxVal = sortedRows.reduce((m, r) => Math.max(m, metricValue(r)), 0);
  const sumForShare =
    metric === 'today'
      ? comparison.totalTodayOut
      : metric === 'io'
        ? comparison.total7dIn
        : comparison.total7dOut;

  const lenses: {id: CompareMetric; label: string}[] = [
    {id: '7d', label: t('7d output', '近 7 天')},
    {id: 'today', label: t('Today', '今日')},
    {id: 'io', label: t('Input / I-O', '输入比')},
    {id: 'capacity', label: t('Limits & ctx', '额度与上下文')},
  ];

  const metaLineFor = (r: AgentComparisonRow): string => {
    const parts: string[] = [];
    if (metric === 'io') {
      parts.push(`${t('7d in', '7日输入')} ${compactTok(r.weekIn)}`);
      if (r.ioRatio > 0) parts.push(`${r.ioRatio.toFixed(1)}× ${t('in/out', '输入/输出')}`);
    } else if (metric === 'capacity') {
      if (r.tightestQuotaPct !== undefined) {
        parts.push(t(`Quota ${r.tightestQuotaPct}% used (${r.tightestQuotaLeftPct}% left)`, `额度已用 ${r.tightestQuotaPct}%（剩 ${r.tightestQuotaLeftPct}%）`));
      } else {
        parts.push(t('No local quota API', '无本地订阅额度'));
      }
      if (r.peakCtxPct > 0) parts.push(`${t('Peak ctx', '峰值上下文')} ${r.peakCtxPct}%`);
      if (r.liveRate > 0) parts.push(`${compactTok(r.liveRate)}/m`);
    } else {
      if (r.dailyAvgOut > 0) parts.push(zh ? `日均 ${compactTok(r.dailyAvgOut)}` : `Avg ${compactTok(r.dailyAvgOut)}/d`);
      if (r.todayVsAvgRatio >= 1.25) {
        parts.push(zh ? `日均 ${r.todayVsAvgRatio.toFixed(1)}×` : `${r.todayVsAvgRatio.toFixed(1)}× 7d avg`);
      }
      if (r.tightestQuotaLeftPct !== undefined) {
        parts.push(t(`Quota ${r.tightestQuotaLeftPct}% left`, `额度剩 ${r.tightestQuotaLeftPct}%`));
      } else if (r.peakCtxPct > 0) {
        parts.push(`${t('Peak ctx', '峰值上下文')} ${r.peakCtxPct}%`);
      }
    }
    return parts.join(' · ');
  };

  return (
    <View
      testID="usage-token-breakdown"
      style={[styles.card, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
      <View style={styles.headRow}>
        <View style={styles.headTextCol}>
          <Text style={[styles.title, {color: pal.fg}]}>{t('Agent comparison', 'Agent 横向对比')}</Text>
          <Text style={[styles.subtitle, {color: pal.fg3}]}>
            {t('Share, pace & capacity across selected agents', '所选 Agent 的占比、节奏与容量对比')}
          </Text>
        </View>
      </View>

      <View style={styles.lensRow}>
        {lenses.map(l => {
          const active = metric === l.id;
          return (
            <TouchableOpacity
              key={l.id}
              testID={`usage-compare-metric-${l.id}`}
              accessibilityRole="button"
              accessibilityState={{selected: active}}
              accessibilityLabel={l.label}
              onPress={() => setMetric(l.id)}
              style={[
                styles.lensChip,
                {borderColor: pal.divider},
                active && {backgroundColor: pal.rowSelected, borderColor: pal.fg3},
              ]}>
              <Text style={[styles.lensText, {color: active ? pal.fg : pal.fg2}]}>{l.label}</Text>
            </TouchableOpacity>
          );
        })}
      </View>

      {metric !== 'capacity' && sumForShare > 0 && sortedRows.length > 1 ? (
        <View testID="usage-compare-share-bar" style={[styles.shareTrack, {backgroundColor: pal.divider}]}>
          {sortedRows.map(r => {
            const v = metricValue(r);
            if (v <= 0) return null;
            return (
              <View
                key={`seg:${r.agent}`}
                style={[
                  styles.shareSeg,
                  {
                    flex: Math.max(0.03, v / sumForShare),
                    backgroundColor: seriesPalette[r.colorIndex % seriesPalette.length],
                  },
                ]}
              />
            );
          })}
        </View>
      ) : null}

      <View style={[styles.tableHeader, {borderBottomColor: pal.divider}]}>
        <Text style={[styles.colAgent, styles.captionHeader, {color: pal.fg3}]}>
          {t('By agent', '按 Agent 统计')}
        </Text>
        <Text style={[styles.colNum, styles.captionHeader, {color: pal.fg3}]}>
          {metric === 'io' ? t('Today in', '今日输入') : t('Today', '今天')}
        </Text>
        <Text style={[styles.colNum, styles.captionHeader, {color: pal.fg3}]}>
          {metric === 'io' ? t('7d in', '近 7 天输入') : t('Last 7 days', '近 7 天')}
        </Text>
      </View>

      {sortedRows.map(r => {
        const val = metricValue(r);
        const barFrac = metric === 'capacity'
          ? Math.min(1, val / 100)
          : maxVal > 0
            ? Math.max(0, Math.min(1, val / maxVal))
            : 0;
        const sharePct =
          metric === 'today'
            ? r.shareTodayPct
            : metric === 'io' && comparison.total7dIn > 0
              ? Math.round((r.weekIn / comparison.total7dIn) * 100)
              : r.share7dPct;
        const barColor = seriesPalette[r.colorIndex % seriesPalette.length];
        const meta = metaLineFor(r);

        return (
          <View key={r.agent} style={styles.agentBlock} testID={`usage-tokens-${r.agent}`}>
            <View style={styles.rowTop}>
              <View style={styles.colAgent}>
                <View style={[styles.swatch, {backgroundColor: barColor}]} />
                <AgentAvatar agent={avatarFor(r.agent, r.name)} size={16} radius={4} bg={pal.raised} fg={pal.fg3} />
                <Text style={[styles.agentLabel, {color: pal.fg}]} numberOfLines={1}>
                  {r.name}
                </Text>
                {metric !== 'capacity' && sumForShare > 0 && sortedRows.length > 1 ? (
                  <Text style={[styles.shareBadge, {color: pal.fg3}]}>{`${sharePct}%`}</Text>
                ) : null}
              </View>
              <Text style={[styles.colNum, {color: pal.fg2}]}>
                {compactTok(metric === 'io' ? r.todayIn : r.todayOut)}
              </Text>
              <Text style={[styles.colNum, styles.colStrong, {color: pal.fg}]}>
                {compactTok(metric === 'io' ? r.weekIn : r.weekOut)}
              </Text>
            </View>
            <View style={[styles.rowBarTrack, {backgroundColor: pal.divider}]}>
              {barFrac > 0 ? (
                <View style={[styles.rowBarFill, {width: `${Math.max(3, Math.round(barFrac * 100))}%`, backgroundColor: barColor}]} />
              ) : null}
            </View>
            {meta ? (
              <Text style={[styles.metaLine, {color: pal.fg3}]} numberOfLines={2}>
                {meta}
              </Text>
            ) : null}
          </View>
        );
      })}

      {comparison.insights.length > 0 ? (
        <View
          testID="usage-comparison-insights"
          style={[styles.insightsBox, {backgroundColor: pal.raised, borderColor: pal.divider}]}>
          <Text style={[styles.insightsTitle, {color: pal.fg2}]}>
            {t('Comparative takeaways', '对比分析摘要')}
          </Text>
          {comparison.insights.map((line, i) => (
            <View key={i} style={styles.insightRow}>
              <Text style={[styles.insightDot, {color: pal.fg3}]}>•</Text>
              <Text style={[styles.insightText, {color: pal.fg2}]}>{line}</Text>
            </View>
          ))}
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    marginHorizontal: 14,
    marginTop: 12,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 12,
    padding: 12,
    gap: 10,
  },
  headRow: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between'},
  headTextCol: {flex: 1, gap: 2},
  title: {fontSize: 14, fontWeight: '700'},
  subtitle: {fontSize: 11.5, lineHeight: 15},
  lensRow: {flexDirection: 'row', flexWrap: 'wrap', gap: 6},
  lensChip: {
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 14,
    paddingHorizontal: 10,
    paddingVertical: 4.5,
  },
  lensText: {fontSize: 11.5, fontWeight: '600'},
  shareTrack: {
    flexDirection: 'row',
    height: 8,
    borderRadius: 4,
    overflow: 'hidden',
    gap: 2,
  },
  shareSeg: {height: '100%', borderRadius: 2},
  tableHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingBottom: 5,
    borderBottomWidth: StyleSheet.hairlineWidth,
    gap: 8,
  },
  captionHeader: {fontSize: 11, fontWeight: '600'},
  colAgent: {flex: 1, flexDirection: 'row', alignItems: 'center', gap: 6, minWidth: 0},
  colNum: {width: 72, textAlign: 'right', fontSize: 12, fontVariant: ['tabular-nums']},
  colStrong: {fontWeight: '600'},
  agentBlock: {gap: 4, paddingVertical: 2},
  rowTop: {flexDirection: 'row', alignItems: 'center', gap: 8},
  swatch: {width: 6, height: 6, borderRadius: 3},
  agentLabel: {fontSize: 12.5, fontWeight: '600', flexShrink: 1},
  shareBadge: {fontSize: 11, fontVariant: ['tabular-nums']},
  rowBarTrack: {height: 5, borderRadius: 2.5, overflow: 'hidden'},
  rowBarFill: {height: '100%', borderRadius: 2.5},
  metaLine: {fontSize: 11, lineHeight: 15, fontVariant: ['tabular-nums']},
  insightsBox: {
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 9,
    paddingHorizontal: 10,
    paddingVertical: 8,
    gap: 4,
    marginTop: 2,
  },
  insightsTitle: {fontSize: 11, fontWeight: '700', letterSpacing: 0.3},
  insightRow: {flexDirection: 'row', alignItems: 'flex-start', gap: 6},
  insightDot: {fontSize: 11.5, lineHeight: 16},
  insightText: {flex: 1, fontSize: 11.5, lineHeight: 16},
});
