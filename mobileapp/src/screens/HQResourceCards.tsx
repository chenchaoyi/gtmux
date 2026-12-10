import React, { useMemo } from 'react';
import {
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
  useWindowDimensions,
} from 'react-native';
import type { HQWorkspace } from '../api/hqWorkspace';
import type { HQResourceRequest } from '../state/WorkspaceContext';
import { DisclosureChevron } from '../ui/DisclosureChevron';
import { SIcon, IconName } from '../ui/SettingsIcons';
import { ERRORED_COLOR, StatusColor, type Palette } from '../ui/theme';
import { parseBoardSections } from './boardSections';
import { insightsDoorValue, tightestPerPlan, usageDoorValue } from './hqHeaderModel';
import { knowledgeValue } from './knowledgeModel';
import {
  boardCardBrief,
  boardCardExecutiveSummary,
  workspaceCounts,
  workspaceSummary,
} from './hqWorkspaceModel';
import { boardAge, planLabel } from './hqZones';
import { machineWarn } from './usageModel';
import type { HQResourceReadings } from './useHQResourceSummaries';
import { darkCodeBackground } from '../ui/codeReading';

export function HQResourceCards({
  data,
  readings,
  pal,
  zh,
  wide,
  width,
  onOpen,
}: {
  data: HQWorkspace;
  readings: HQResourceReadings;
  pal: Palette;
  zh: boolean;
  wide: boolean;
  width: number;
  onOpen: (page: HQResourceRequest['page']) => void;
}) {
  const { fontScale } = useWindowDimensions();
  const stacked = fontScale > 1.3 || width < 350;
  const dark = darkCodeBackground(pal.bg);
  const t = (en: string, cn: string) => (zh ? cn : en);
  const board = readings.board.value;
  const boardUpdated = board?.exists
    ? boardAge(board.updated_at, data.overview.generated_at, zh)
    : '';
  const boardExecutive = useMemo(() => {
    if (!board?.structured) return null;
    return boardCardExecutiveSummary(
      board.structured,
      boardUpdated,
      zh,
      stacked ? '\n' : ' · ',
    );
  }, [board?.structured, boardUpdated, zh, stacked]);
  const boardBrief = useMemo(() => {
    if (boardExecutive) return '';
    const first = parseBoardSections(board?.text ?? '')[0];
    return first
      ? boardCardBrief(
          first.body || '',
          first.title || first.children[0]?.title || '',
          boardUpdated,
          zh,
        )
      : '';
  }, [boardExecutive, board?.text, boardUpdated, zh]);
  const counts = workspaceCounts(data);
  const knowledge = readings.knowledge.value;
  const usage = readings.usage.value;
  const insightsReading = readings.insights;
  const insights = insightsReading?.value;
  const activeWindows = (usage?.limits?.windows ?? [])
    .filter(w => !w.stale)
    .map(w => ({ label: w.label, pct: w.pct_used, agent: w.agent }));
  const usageText = usageDoorValue(activeWindows, zh, usage?.history);
  const hasTokenHistory =
    !!usage?.history &&
    ((usage.history.week_out ?? 0) > 0 || (usage.history.today_out ?? 0) > 0);
  const quotaParts = hasTokenHistory
    ? tightestPerPlan(activeWindows).map(w => `${planLabel(w, zh)} ${w.pct}%`)
    : [];
  const usageQuotaNote = quotaParts.length > 0 ? quotaParts.join(' · ') : undefined;
  const machine = usage?.resource?.machine;
  const warning =
    machine?.tier === 'amber' || machine?.tier === 'red'
      ? machineWarn(machine, zh) || t('Resource warning', '本机资源警示')
      : '';
  const isRedWarning = machine?.tier === 'red';
  const warningColor = isRedWarning ? StatusColor.waiting : ERRORED_COLOR;
  const warningBannerBg = isRedWarning
    ? dark
      ? '#2A1618'
      : '#FEF2F2'
    : dark
    ? '#282012'
    : '#FFFBEB';
  const warningBannerBorder = isRedWarning
    ? dark
      ? 'rgba(248,113,113,0.42)'
      : '#FCA5A5'
    : dark
    ? 'rgba(251,191,36,0.38)'
    : '#FCD34D';
  const warningBannerFg = isRedWarning
    ? dark
      ? '#FCA5A5'
      : '#B91C1C'
    : dark
    ? '#FCD34D'
    : '#92400E';
  const warningText = warning
    ? `${t('Local resources', '本机资源')} · ${warning}`
    : '';
  const previous = t(
    'Previous reading · couldn’t refresh',
    '上次记录 · 刷新失败',
  );
  const unavailable = (failed?: boolean) =>
    failed ? t('Unavailable', '暂时无法加载') : t('Loading…', '正在加载…');
  const insightsText = insights
    ? insightsDoorValue(insights.summary, zh) || t('No sessions yet', '暂无会话记录')
    : insights === null
    ? t('Unavailable on server', '服务器暂不支持')
    : unavailable(insightsReading?.failed);
  const insightsNote =
    insights && (insights.summary.prompts > 0 || insights.summary.sessions > 0)
      ? t(
          `${insights.summary.high_friction_count} high-friction · ${insights.summary.sessions} sessions`,
          `${insights.summary.high_friction_count} 个高摩擦 · ${insights.summary.sessions} 个会话`,
        )
      : undefined;
  const resources: Array<{
    key: HQResourceRequest['page'];
    icon: IconName;
    title: string;
    value: string;
    note?: string;
    failed?: boolean;
    loaded: boolean;
  }> = [
    {
      key: 'board',
      icon: 'layout',
      title: t('Board', '态势板'),
      value:
        boardExecutive?.value ??
        workspaceSummary(counts, zh, stacked ? '\n' : ' · '),
      note:
        boardExecutive?.note ||
        boardBrief ||
        (board
          ? board.exists
            ? boardAge(board.updated_at, data.overview.generated_at, zh)
            : t('No board yet', '尚无态势板记录')
          : unavailable(readings.board.failed)),
      failed: readings.board.failed,
      loaded: !!board,
    },
    {
      key: 'knowledge',
      icon: 'knowledge',
      title: t('Knowledge', '知识库'),
      value: knowledge
        ? knowledgeValue(knowledge, zh) || t('No entries yet', '暂无条目')
        : unavailable(readings.knowledge.failed),
      note:
        knowledge && (knowledge.candidates?.pending ?? 0) > 0
          ? t(
              `${knowledge.candidates.pending} candidates`,
              `${knowledge.candidates.pending} 条待整理`,
            )
          : undefined,
      failed: readings.knowledge.failed,
      loaded: !!knowledge,
    },
    {
      key: 'usage',
      icon: 'usage',
      title: t('Usage', '用量'),
      value:
        usageText ||
        (usage === undefined
          ? unavailable(readings.usage.failed)
          : t('No usage recorded', '暂无用量记录')),
      note: usageQuotaNote,
      failed: readings.usage.failed,
      loaded: usage !== undefined,
    },
    {
      key: 'insights',
      icon: 'insights',
      title: t('Insights', '洞察'),
      value: insightsText,
      note: insightsNote,
      failed: insightsReading?.failed,
      loaded: insights !== undefined,
    },
  ];
  return (
    <View testID="hq-resource-summaries" style={s.wrap}>
      <View style={[s.grid, wide && s.wide]}>
        {resources.map(resource => {
          const page = resource.key;
          const label = `${resource.title}. ${resource.value}${
            resource.note ? '. ' + resource.note : ''
          }${resource.failed && resource.loaded ? '. ' + previous : ''}`;
          const style = [
            s.card,
            { backgroundColor: pal.surface, borderColor: pal.divider },
            wide
              ? s.column
              : stacked
              ? s.full
              : s.half,
          ];
          return (
            <TouchableOpacity
              key={resource.key}
              testID={`hq-resource-${resource.key}`}
              accessibilityRole="button"
              accessibilityLabel={label}
              onPress={() => onOpen(page)}
              style={style}
            >
              <View style={s.heading}>
                <SIcon name={resource.icon} size={20} color={pal.fg2} />
                <Text style={[s.label, { color: pal.fg2 }]}>
                  {resource.title}
                </Text>
                <DisclosureChevron open={false} color={pal.fg2} />
              </View>
              <Text style={[s.value, { color: pal.fg }]}>
                {resource.value.replace(
                  /\s+·\s+/g,
                  resource.key === 'usage' || resource.key === 'insights' ? '\n' : ' · ',
                )}
              </Text>
              {!!resource.note && (
                <Text numberOfLines={2} style={[s.note, { color: pal.fg2 }]}>
                  {resource.note}
                </Text>
              )}
              {resource.failed && resource.loaded && (
                <Text style={[s.note, { color: pal.fg2 }]}>{previous}</Text>
              )}
            </TouchableOpacity>
          );
        })}
      </View>
      {!!warningText && (
        <TouchableOpacity
          testID="hq-resource-warning"
          accessibilityRole="button"
          accessibilityLabel={
            warningText + (readings.usage.failed ? '. ' + previous : '')
          }
          onPress={() => onOpen('usage')}
          style={[
            s.warningBanner,
            {
              backgroundColor: warningBannerBg,
              borderColor: warningBannerBorder,
            },
          ]}
        >
          <SIcon name="server" size={18} color={warningColor} />
          <View style={s.warningContent}>
            <Text style={[s.warningTitle, { color: warningBannerFg }]}>
              {warningText}
            </Text>
            {readings.usage.failed && (
              <Text style={[s.note, { color: pal.fg2 }]}>{previous}</Text>
            )}
          </View>
          <DisclosureChevron open={false} color={warningBannerFg} />
        </TouchableOpacity>
      )}
    </View>
  );
}
const s = StyleSheet.create({
  wrap: { gap: 10, marginBottom: 8 },
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: 10 },
  wide: { flexWrap: 'nowrap' },
  card: {
    borderRadius: 14,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 14,
    minHeight: 100,
    gap: 8,
  },
  full: { width: '100%' },
  half: { flexGrow: 1, flexBasis: '46%', minWidth: 0 },
  column: { flex: 1, minWidth: 0 },
  heading: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  label: { flex: 1, fontSize: 13, lineHeight: 18, fontWeight: '500' },
  value: {
    fontSize: 16,
    lineHeight: 23,
    fontWeight: '600',
    fontVariant: ['tabular-nums'],
  },
  note: { fontSize: 13, lineHeight: 19 },
  warningBanner: {
    borderRadius: 12,
    borderWidth: 1,
    paddingHorizontal: 14,
    paddingVertical: 12,
    minHeight: 44,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
  },
  warningContent: { flex: 1, minWidth: 0, gap: 2 },
  warningTitle: { fontSize: 13, lineHeight: 18, fontWeight: '600' },
});
