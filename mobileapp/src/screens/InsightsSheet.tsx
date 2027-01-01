// InsightsSheet — adaptive Session Insights modal for iPhone/Android (compact)
// and iPad (wide 2-column), obeying docs/design/UI-CRAFT.md.

import {FrictionDetails, type FrictionScope} from './FrictionDetails';
import {RecoveryPanel} from '../ui/RecoveryPanel';
import React, {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {
  Modal,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import {SafeAreaProvider, SafeAreaView} from 'react-native-safe-area-context';
import {
  ApiError,
  GtmuxClient,
  InsightsFrictionSession,
  InsightsHeatmap,
  InsightsKBCaptureRequest,
  InsightsKBCaptureResponse,
  InsightsPromptBucket,
  InsightsQuery,
  InsightsReport,
  InsightsReviewItem,
  InsightsReviewRecommendation,
  InsightsReviewReport,
  InsightsReviewRequest,
  InsightsSkillStat,
  InsightsToolStat,
} from '../api/client';
import {useModalEscape} from '../keys/useModalEscape';
import {darkCodeBackground} from '../ui/codeReading';
import {DisclosureChevron} from '../ui/DisclosureChevron';
import {
  buildInsightsRecommendationPrompt,
  buildInsightsReviewPrompt,
} from '../ui/hqPrompt';
import {ReloadIcon} from '../ui/Icons';
import {SizeClass} from '../ui/layout';
import {LoadingMark} from '../ui/LoadingMark';
import {MODAL_ORIENTATIONS} from '../ui/modalOrientations';
import {SIcon} from '../ui/SettingsIcons';
import {BRAND, ERRORED_COLOR, MONO_FONT, Palette, StatusColor} from '../ui/theme';

const hit = {top: 8, bottom: 8, left: 8, right: 8};
const TIMEFRAMES: Array<{days: number; en: string; zh: string}> = [
  {days: 7, en: '7d', zh: '7天'},
  {days: 30, en: '30d', zh: '30天'},
  {days: 90, en: '90d', zh: '90天'},
  {days: 0, en: 'All', zh: '全部'},
];
const DAY_LABELS_EN = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
const DAY_LABELS_ZH = ['周一', '周二', '周三', '周四', '周五', '周六', '周日'];
const HOUR_TICKS = [0, 6, 12, 18, 23];

export interface InsightsSheetProps {
  visible: boolean;
  /** Adaptive layout size class: regular = iPad wide, compact = Phone. */
  layout?: SizeClass;
  /** Optional explicit wide override (takes precedence over layout). */
  wide?: boolean;
  /** Optional API client used when changing timeframe, refreshing, or running coaching actions. */
  client?: Pick<GtmuxClient, 'insights'> &
    Partial<Pick<GtmuxClient, 'generateInsightsReview' | 'saveInsightsRecommendationToKB'>>;
  /** Preloaded report from HQ resource summary cache (for instant open). */
  initialReport?: InsightsReport | null;
  /** Controlled report override (e.g. fixtures in tests). */
  report?: InsightsReport | null;
  /** Controlled loading state override. */
  loading?: boolean;
  /** Controlled error state override. */
  error?: string | null;
  /** True when the connected server does not expose /api/insights yet. */
  unsupported?: boolean;
  /** Optional custom loader invoked on open, timeframe switch, and refresh. */
  onLoad?: (
    query: InsightsQuery,
    signal?: AbortSignal,
  ) => Promise<InsightsReport | null>;
  /** Optional custom handler for POST /api/insights/review. */
  onGenerateReview?: (
    opts: InsightsReviewRequest,
    signal?: AbortSignal,
  ) => Promise<InsightsReviewReport>;
  /** Optional custom handler for POST /api/insights/kb. */
  onSaveRecommendationToKB?: (
    payload: InsightsKBCaptureRequest,
    signal?: AbortSignal,
  ) => Promise<InsightsKBCaptureResponse>;
  /** Route a concise coaching recommendation prompt back into the HQ chat composer. */
  onDiscussWithHQ?: (prompt: string) => void;
  pal: Palette;
  zh: boolean;
  onClose: () => void;
  onDismiss?: () => void;
}

function compactNumber(n: number): string {
  if (!Number.isFinite(n)) return '0';
  if (n >= 1_000_000_000) return `${(n / 1_000_000_000).toFixed(1)}B`;
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`;
  return String(Math.round(n));
}

function formatPct(rate: number, decimals = 0): string {
  const clamped = Math.max(0, Math.min(1, Number.isFinite(rate) ? rate : 0));
  return `${(clamped * 100).toFixed(decimals)}%`;
}

function formatHourRange(start: number, end: number): string {
  const pad = (h: number) => `${String(((h % 24) + 24) % 24).padStart(2, '0')}:00`;
  return `${pad(start)}–${pad(end)}`;
}

function bucketLabel(id: string, zh: boolean): string {
  switch (id) {
    case 'grounded':
      return zh ? '有上下文依据' : 'Grounded';
    case 'structured':
      return zh ? '结构化长指令' : 'Structured';
    case 'medium':
      return zh ? '常规单步' : 'Medium';
    case 'short_vague':
      return zh ? '短提示（不足 20 字）' : 'Short (<20 chars)';
    default:
      return id;
  }
}

export function frictionReasonLabel(reason: string, zh: boolean): string {
  const raw = String(reason || '').trim();
  if (!raw) return '';
  if (raw === 'long_rework_session') {
    return zh ? '长返工会话' : 'Long rework session';
  }
  const idx = raw.indexOf(':');
  if (idx > 0) {
    const key = raw.slice(0, idx);
    const val = raw.slice(idx + 1);
    if (key === 'tool_loop') return zh ? `工具循环 ×${val}` : `Tool loop ×${val}`;
    if (key === 'high_rework') return zh ? `高返工 ${val}` : `High rework ${val}`;
    if (key === 'tool_errors') return zh ? `工具报错 ×${val}` : `Tool errors ×${val}`;
  }
  switch (raw) {
    case 'high_rework':
      return zh ? '高返工' : 'High rework';
    case 'tool_loop':
      return zh ? '工具循环报错' : 'Tool loop';
    case 'tool_errors':
    case 'high_tool_errors':
      return zh ? '工具报错多' : 'Tool errors';
    case 'long_session':
      return zh ? '超长会话' : 'Long session';
    default:
      return raw.replace(/_/g, ' ');
  }
}

function reworkBarColor(rate: number): string {
  if (rate >= 0.25) return StatusColor.waiting;
  if (rate >= 0.12) return ERRORED_COLOR;
  return StatusColor.idle;
}

function heatCellColor(count: number, maxCell: number, dark: boolean): string {
  if (count <= 0 || maxCell <= 0) {
    return dark ? 'rgba(255,255,255,0.05)' : 'rgba(15,23,42,0.06)';
  }
  const ratio = count / maxCell;
  if (dark) {
    if (ratio >= 0.75) return '#06B6D4';
    if (ratio >= 0.5) return 'rgba(6,182,212,0.72)';
    if (ratio >= 0.25) return 'rgba(6,182,212,0.44)';
    return 'rgba(6,182,212,0.22)';
  }
  if (ratio >= 0.75) return '#0891B2';
  if (ratio >= 0.5) return 'rgba(8,145,178,0.68)';
  if (ratio >= 0.25) return 'rgba(8,145,178,0.40)';
  return 'rgba(8,145,178,0.18)';
}

function recommendationKindLabel(kind: string, zh: boolean): string {
  switch (kind) {
    case 'kb_rule':
      return zh ? 'KB 规则' : 'KB rule';
    case 'skill_prune':
      return zh ? '精简 Skill' : 'Skill prune';
    case 'workflow_fix':
      return zh ? '工作流优化' : 'Workflow fix';
    default:
      return kind.replace(/_/g, ' ');
  }
}

function reviewScopeLabel(review: InsightsReviewReport, zh: boolean): string {
  return review.days === 0
    ? zh
      ? '全部时间'
      : 'all time'
    : zh
    ? `近 ${review.days} 天`
    : `last ${review.days}d`;
}

function buildCoachingDiscussPrompt(
  rec: InsightsReviewRecommendation,
  review: InsightsReviewReport,
  zh: boolean,
): string {
  return buildInsightsRecommendationPrompt({
    scope: reviewScopeLabel(review, zh),
    topic: rec.topic,
    title: rec.title,
    lesson: rec.lesson,
    evidence: rec.evidence,
    zh,
  });
}

function buildReviewDiscussPrompt(
  review: InsightsReviewReport,
  zh: boolean,
): string {
  return buildInsightsReviewPrompt({
    scope: reviewScopeLabel(review, zh),
    reviewID: review.id,
    headline: review.headline,
    friction: review.improvements.slice(0, 3).map(item => item.title),
    actions: review.recommendations.slice(0, 3).map(item => item.title),
    zh,
  });
}

function formatSessionAge(ts: number, zh: boolean): string {
  if (!ts) return '';
  const diffSec = Math.max(0, Math.floor(Date.now() / 1000) - ts);
  if (diffSec < 3600) {
    const mins = Math.max(1, Math.floor(diffSec / 60));
    return zh ? `${mins} 分钟前` : `${mins}m ago`;
  }
  if (diffSec < 86400) {
    const hrs = Math.floor(diffSec / 3600);
    return zh ? `${hrs} 小时前` : `${hrs}h ago`;
  }
  const days = Math.floor(diffSec / 86400);
  return zh ? `${days} 天前` : `${days}d ago`;
}

function HeatmapSection({
  heatmap,
  pal,
  dark,
  zh,
}: {
  heatmap: InsightsHeatmap;
  pal: Palette;
  dark: boolean;
  zh: boolean;
}) {
  const t = (en: string, cn: string) => (zh ? cn : en);
  const dayLabels = zh ? DAY_LABELS_ZH : DAY_LABELS_EN;
  const rows = Array.from({length: 7}, (_, d) => {
    const raw = heatmap.grid?.[d] ?? [];
    return Array.from({length: 24}, (__, h) => raw[h] ?? 0);
  });
  const maxCell = Math.max(heatmap.max_cell || 0, 1);

  return (
    <View
      testID="insights-heatmap"
      style={[styles.card, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
      <View style={styles.sectionHead}>
        <Text style={[styles.sectionTitle, {color: pal.fg}]}>
          {t('Activity Rhythm (24×7)', '活跃时段热力图 (24×7)')}
        </Text>
        <View style={styles.heatMetaRow}>
          <Text style={[styles.metaChip, {color: pal.fg2, backgroundColor: pal.raised, borderColor: pal.divider}]}>
            {`${t('Peak', '高峰')} ${formatHourRange(heatmap.peak_hour_start, heatmap.peak_hour_end)}`}
          </Text>
          <Text style={[styles.metaChip, {color: pal.fg2, backgroundColor: pal.raised, borderColor: pal.divider}]}>
            {`${t('Late night', '深夜')} ${formatPct(heatmap.late_night_pct)}`}
          </Text>
          <Text style={[styles.metaChip, {color: pal.fg2, backgroundColor: pal.raised, borderColor: pal.divider}]}>
            {`${t('Weekend', '周末')} ${formatPct(heatmap.weekend_pct)}`}
          </Text>
        </View>
      </View>
      <View style={styles.heatGrid}>
        {rows.map((cols, d) => (
          <View key={d} style={styles.heatRow}>
            <Text style={[styles.heatDayLabel, {color: pal.fg3}]}>{dayLabels[d]}</Text>
            <View style={styles.heatCells}>
              {cols.map((count, h) => (
                <View
                  key={h}
                  testID={`insights-heat-cell-${d}-${h}`}
                  style={[
                    styles.heatCell,
                    {backgroundColor: heatCellColor(count, maxCell, dark)},
                  ]}
                />
              ))}
            </View>
          </View>
        ))}
        <View style={styles.heatAxisRow}>
          <View style={styles.heatDaySpacer} />
          <View style={styles.heatTicks}>
            {HOUR_TICKS.map(hr => (
              <Text key={hr} style={[styles.heatTick, {color: pal.fg3}]}>
                {String(hr).padStart(2, '0')}
              </Text>
            ))}
          </View>
        </View>
      </View>
      <View style={styles.heatLegend}>
        <Text style={[styles.legendText, {color: pal.fg3}]}>{t('Less', '少')}</Text>
        {[0, 0.2, 0.45, 0.7, 1].map((ratio, idx) => (
          <View
            key={idx}
            style={[
              styles.legendSwatch,
              {backgroundColor: heatCellColor(ratio === 0 ? 0 : Math.ceil(ratio * 10), 10, dark)},
            ]}
          />
        ))}
        <Text style={[styles.legendText, {color: pal.fg3}]}>{t('More', '多')}</Text>
      </View>
    </View>
  );
}

function PromptStyleSection({
  buckets,
  finding,
  pal,
  dark,
  zh,
}: {
  buckets: InsightsPromptBucket[];
  finding?: string;
  pal: Palette;
  dark: boolean;
  zh: boolean;
}) {
  const t = (en: string, cn: string) => (zh ? cn : en);
  const nonEmpty = buckets.filter(b => b.prompts > 0);
  const maxRate = Math.max(...nonEmpty.map(b => b.correction_rate), 0.25);

  return (
    <View
      testID="insights-prompt-buckets"
      style={[styles.card, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
      <Text style={[styles.sectionTitle, {color: pal.fg}]}>
        {t('Prompt Style vs Rework', 'Prompt 风格与返工率')}
      </Text>
      {!!finding && (
        <View
          testID="insights-prompt-finding"
          style={[
            styles.findingBanner,
            dark ? styles.findingBannerDark : styles.findingBannerLight,
          ]}>
          <Text style={[styles.findingText, {color: pal.fg}]}>{finding}</Text>
        </View>
      )}
      {nonEmpty.length === 0 ? (
        <Text style={[styles.mutedEmpty, {color: pal.fg3}]}>
          {t('No classified prompts in this window.', '当前窗口内暂无分类 Prompt。')}
        </Text>
      ) : (
        <View style={styles.listGap}>
          {nonEmpty.map(b => {
            const widthPct = Math.max(
              b.correction_rate > 0 ? 6 : 0,
              Math.min(100, Math.round((b.correction_rate / maxRate) * 100)),
            );
            return (
              <View key={b.id} testID={`insights-bucket-${b.id}`} style={styles.bucketRow}>
                <View style={styles.bucketHead}>
                  <Text style={[styles.rowTitle, {color: pal.fg}]} numberOfLines={1}>
                    {bucketLabel(b.id, zh)}
                  </Text>
                  <Text style={[styles.rowMetric, {color: pal.fg2}]}>
                    {`${formatPct(b.correction_rate, 1)} ${t('rework', '纠偏')}`}
                  </Text>
                </View>
                <View style={[styles.barTrack, {backgroundColor: pal.raised}]}>
                  <View
                    style={[
                      styles.barFill,
                      {
                        width: `${widthPct}%`,
                        backgroundColor: reworkBarColor(b.correction_rate),
                      },
                    ]}
                  />
                </View>
                <Text style={[styles.rowSub, {color: pal.fg3}]}>
                  {t(
                    `${b.prompts} prompts · ${b.corrections} corrections · ${b.avg_turns.toFixed(1)} avg turns`,
                    `${b.prompts} 条 Prompt · ${b.corrections} 次纠偏 · 均 ${b.avg_turns.toFixed(1)} 轮`,
                  )}
                </Text>
              </View>
            );
          })}
        </View>
      )}
    </View>
  );
}

function SkillsSection({
  skills,
  dormantSkills,
  installedCount,
  compact,
  pal,
  zh,
}: {
  skills: InsightsSkillStat[];
  dormantSkills: Array<{name: string}>;
  installedCount: number;
  compact: boolean;
  pal: Palette;
  zh: boolean;
}) {
  const t = (en: string, cn: string) => (zh ? cn : en);
  const [dormantOpen, setDormantOpen] = useState(!compact);
  const shownSkills = compact ? skills.slice(0, 5) : skills.slice(0, 10);
  const maxInv = Math.max(...shownSkills.map(s => s.invocations), 1);

  return (
    <View
      testID="insights-skills"
      style={[styles.card, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
      <View style={styles.sectionHead}>
        <Text style={[styles.sectionTitle, {color: pal.fg}]}>
          {t('Skills & Commands', 'Skills 与命令')}
        </Text>
        {installedCount > 0 && (
          <Text style={[styles.sectionMeta, {color: pal.fg3}]}>
            {t(`${installedCount} installed`, `已装 ${installedCount}`)}
          </Text>
        )}
      </View>

      {shownSkills.length === 0 ? (
        <Text style={[styles.mutedEmpty, {color: pal.fg3}]}>
          {t('No skill invocations recorded in this window.', '当前窗口内暂无 Skill 调用。')}
        </Text>
      ) : (
        <View style={styles.listGap}>
          {shownSkills.map(sk => {
            const widthPct = Math.max(8, Math.round((sk.invocations / maxInv) * 100));
            return (
              <View key={sk.name} style={styles.skillRow}>
                <View style={styles.bucketHead}>
                  <Text
                    style={[styles.monoPill, {color: pal.fg, backgroundColor: pal.raised, borderColor: pal.divider}]}
                    numberOfLines={1}>
                    {sk.name}
                  </Text>
                  <Text style={[styles.rowMetric, {color: pal.fg2}]}>
                    {t(`${sk.invocations} calls`, `${sk.invocations} 次`)}
                  </Text>
                </View>
                <View style={[styles.barTrackThin, {backgroundColor: pal.raised}]}>
                  <View style={[styles.barFillThin, {width: `${widthPct}%`, backgroundColor: BRAND}]} />
                </View>
                <Text style={[styles.rowSub, {color: pal.fg3}]}>
                  {t(
                    `${sk.sessions} sessions · ${formatPct(sk.share)} share`,
                    `${sk.sessions} 个会话 · 占比 ${formatPct(sk.share)}`,
                  )}
                </Text>
              </View>
            );
          })}
        </View>
      )}

      {dormantSkills.length > 0 && (
        <View
          testID="insights-dormant-skills"
          style={[styles.dormantBox, {borderTopColor: pal.divider}]}>
          <TouchableOpacity
            testID="insights-dormant-toggle"
            accessibilityRole="button"
            accessibilityState={{expanded: dormantOpen}}
            onPress={() => setDormantOpen(v => !v)}
            style={styles.dormantToggle}>
            <Text style={[styles.dormantLabel, {color: pal.fg2}]}>
              {t(
                `${dormantSkills.length} dormant installed skills (0 calls)`,
                `${dormantSkills.length} 个沉睡已装 Skill（0 次调用）`,
              )}
            </Text>
            <DisclosureChevron open={dormantOpen} color={pal.fg2} />
          </TouchableOpacity>
          {dormantOpen && (
            <View style={styles.pillWrap}>
              {dormantSkills.slice(0, compact ? 10 : 20).map(d => (
                <Text
                  key={d.name}
                  style={[styles.monoPill, {color: pal.fg3, backgroundColor: pal.raised, borderColor: pal.divider}]}
                  numberOfLines={1}>
                  {d.name}
                </Text>
              ))}
              {dormantSkills.length > (compact ? 10 : 20) && (
                <Text style={[styles.rowSub, {color: pal.fg3}]}>
                  +{dormantSkills.length - (compact ? 10 : 20)}
                </Text>
              )}
            </View>
          )}
        </View>
      )}
    </View>
  );
}

function ToolsSection({
  tools,
  scope,
  compact,
  pal,
  zh,
}: {
  tools: InsightsToolStat[];
  scope: FrictionScope;
  compact: boolean;
  pal: Palette;
  zh: boolean;
}) {
  const t = (en: string, cn: string) => (zh ? cn : en);
  const [all, setAll] = useState(false);
  const limit = compact ? 5 : 10;
  const shown = all ? tools : tools.slice(0, limit);

  return (
    <View
      testID="insights-tools"
      style={[styles.card, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
      <Text style={[styles.sectionTitle, {color: pal.fg}]}>
        {t('Tool Reliability & Friction', '工具可靠性与摩擦')}
      </Text>
      {shown.length === 0 ? (
        <Text style={[styles.mutedEmpty, {color: pal.fg3}]}>
          {t('No tool calls recorded in this window.', '当前窗口内暂无工具调用记录。')}
        </Text>
      ) : (
        <View style={styles.tableWrap}>
          <View style={[styles.tableHead, {borderBottomColor: pal.divider}]}>
            <Text style={[styles.thTool, {color: pal.fg3}]}>{t('Tool', '工具')}</Text>
            <Text style={[styles.thNum, {color: pal.fg3}]}>{t('Calls', '调用')}</Text>
            <Text style={[styles.thNum, {color: pal.fg3}]}>{t('Fail', '失败')}</Text>
            <Text style={[styles.thNum, {color: pal.fg3}]}>{t('Loops', '循环')}</Text>
          </View>
          {shown.map(tl => (
            <View key={tl.tool} style={[styles.tableRow, {borderBottomColor: pal.divider}]}>
              <FrictionDetails item={tl} pal={pal} zh={zh} scope={scope}>
                <View style={styles.tableRowTop}>
                  <View style={styles.tdTool}>
                    <Text
                      style={[styles.monoPill, {color: pal.fg, backgroundColor: pal.raised, borderColor: pal.divider}]}
                      numberOfLines={1}>
                      {tl.tool}
                    </Text>
                  </View>
                  <Text style={[styles.tdNum, {color: pal.fg2}]}>{compactNumber(tl.calls)}</Text>
                  <Text
                    style={[
                      styles.tdNum,
                      {
                        color:
                          tl.failure_rate >= 0.2
                            ? StatusColor.waiting
                            : tl.failure_rate >= 0.08
                            ? ERRORED_COLOR
                            : pal.fg2,
                      },
                    ]}>
                    {formatPct(tl.failure_rate, tl.failure_rate === 1 ? 0 : 1)}
                  </Text>
                  <Text
                    style={[
                      styles.tdNum,
                      tl.loops > 0 ? styles.fontBold : styles.fontRegular,
                      {
                        color: tl.loops > 0 ? StatusColor.waiting : pal.fg3,
                      },
                    ]}>
                    {tl.loops}
                  </Text>
                </View>
                {!!tl.top_error && (
                  <Text style={[styles.errorSample, {color: pal.fg3}]} numberOfLines={1}>
                    {tl.top_error}
                  </Text>
                )}
              </FrictionDetails>
            </View>
          ))}
          {tools.length > limit && <TouchableOpacity accessibilityRole="button" accessibilityState={{expanded: all}} onPress={() => setAll(v => !v)} style={styles.moreRows}>
            <Text style={[styles.rowTitle, {color: pal.fg}]}>{all ? t('Show less', '收起') : t('Show all', '显示全部')}</Text>
          </TouchableOpacity>}
        </View>
      )}
    </View>
  );
}

function FrictionSessionsSection({
  sessions,
  scope,
  compact,
  pal,
  dark,
  zh,
}: {
  sessions: InsightsFrictionSession[];
  scope: FrictionScope;
  compact: boolean;
  pal: Palette;
  dark: boolean;
  zh: boolean;
}) {
  const t = (en: string, cn: string) => (zh ? cn : en);
  const [all, setAll] = useState(false);
  const limit = compact ? 5 : 10;
  const shown = all ? sessions : sessions.slice(0, limit);

  return (
    <View
      testID="insights-friction-sessions"
      style={[styles.card, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
      <Text style={[styles.sectionTitle, {color: pal.fg}]}>
        {t('High-Friction Sessions', '高摩擦会话')}
      </Text>
      {shown.length === 0 ? (
        <Text style={[styles.mutedEmpty, {color: pal.fg3}]}>
          {t('No high-friction sessions in this window.', '当前窗口内暂无高摩擦会话。')}
        </Text>
      ) : (
        <View style={styles.listGap}>
          {shown.map(fs => (
            <View
              key={JSON.stringify([fs.agent, fs.session_id, fs.last_at])}
              testID={`insights-friction-${fs.session_id}`}
              style={[styles.frictionRow, {borderColor: pal.divider, backgroundColor: pal.raised}]}>
              <FrictionDetails item={fs} pal={pal} zh={zh} scope={scope}>
                <View style={styles.frictionHead}>
                  <View
                    style={[
                      styles.scoreBadge,
                      {
                        backgroundColor:
                          fs.friction_score >= 50
                            ? dark
                              ? 'rgba(239,68,68,0.22)'
                              : '#FEE2E2'
                            : dark
                            ? 'rgba(245,158,11,0.22)'
                            : '#FEF3C7',
                      },
                    ]}>
                    <Text
                      style={[
                        styles.scoreText,
                        {color: fs.friction_score >= 50 ? StatusColor.waiting : ERRORED_COLOR},
                      ]}>
                      {fs.friction_score}
                    </Text>
                  </View>
                  <View style={styles.frictionIdentity}>
                    <Text style={[styles.rowTitle, {color: pal.fg}]} numberOfLines={1}>
                      {fs.project || fs.failing_tools?.[0]?.tool || (fs.tool_errors ? t('Tool failures', '工具失败') : t('Session review', '会话复盘'))}
                    </Text>
                    <Text style={[styles.rowSub, {color: pal.fg3}]} numberOfLines={1}>
                      {fs.agent}
                      {fs.last_at ? ` · ${formatSessionAge(fs.last_at, zh)}` : ''}
                    </Text>
                  </View>
                </View>
                <Text style={[styles.rowSub, {color: pal.fg2}]}>
                  {t(
                    `${fs.prompts} prompts · ${formatPct(fs.correction_rate)} rework · ${fs.tool_errors} errs · ${fs.tool_loops} loops`,
                    `${fs.prompts} Prompt · ${formatPct(fs.correction_rate)} 纠偏 · ${fs.tool_errors} 报错 · ${fs.tool_loops} 循环`,
                  )}
                </Text>
                {fs.source_deleted && (
                  <Text style={[styles.rowSub, {color: pal.fg2}]}>
                    {t('Original log removed', '原日志已清理')}
                  </Text>
                )}
                {fs.friction_reasons.length > 0 && (
                  <View style={styles.pillWrap}>
                    {fs.friction_reasons.map(reason => (
                      <Text
                        key={reason}
                        style={[
                          styles.reasonPill,
                          {
                            color: pal.fg2,
                            backgroundColor: pal.surface,
                            borderColor: pal.divider,
                          },
                        ]}>
                        {frictionReasonLabel(reason, zh)}
                      </Text>
                    ))}
                  </View>
                )}
              </FrictionDetails>
            </View>
          ))}
          {sessions.length > limit && <TouchableOpacity accessibilityRole="button" accessibilityState={{expanded: all}} onPress={() => setAll(v => !v)} style={styles.moreRows}>
            <Text style={[styles.rowTitle, {color: pal.fg}]}>{all ? t('Show less', '收起') : t('Show all', '显示全部')}</Text>
          </TouchableOpacity>}
        </View>
      )}
    </View>
  );
}

function ReviewColumnItems({
  items,
  tone,
  emptyText,
  pal,
  dark,
}: {
  items: InsightsReviewItem[];
  tone: 'positive' | 'improvement';
  emptyText: string;
  pal: Palette;
  dark: boolean;
}) {
  if (items.length === 0) {
    return <Text style={[styles.mutedEmpty, {color: pal.fg3}]}>{emptyText}</Text>;
  }
  return (
    <View style={styles.listGap}>
      {items.map((item, idx) => {
        const high = tone === 'improvement' && item.severity === 'high';
        const metricBg =
          tone === 'positive'
            ? dark
              ? styles.badgePositiveDark
              : styles.badgePositiveLight
            : high
            ? dark
              ? styles.badgeDangerDark
              : styles.badgeDangerLight
            : dark
            ? styles.badgeWarnDark
            : styles.badgeWarnLight;
        const metricColor =
          tone === 'positive'
            ? StatusColor.idle
            : high
            ? StatusColor.waiting
            : ERRORED_COLOR;
        return (
          <View
            key={`${item.title}-${idx}`}
            style={[
              styles.coachingItem,
              {backgroundColor: pal.raised, borderColor: pal.divider},
            ]}>
            <View style={styles.coachingItemHead}>
              <Text style={[styles.rowTitle, {color: pal.fg}]}>{item.title}</Text>
              {!!item.metric && (
                <Text style={[styles.metricBadge, metricBg, {color: metricColor}]}>
                  {item.metric}
                </Text>
              )}
            </View>
            <Text style={[styles.coachingDetail, {color: pal.fg2}]}>{item.detail}</Text>
            {!!item.evidence && (
              <Text style={[styles.rowSub, {color: pal.fg3}]}>{item.evidence}</Text>
            )}
          </View>
        );
      })}
    </View>
  );
}

function CoachingReviewSection({
  review,
  isWide,
  generating,
  canGenerate,
  canSaveKB,
  savedRecMap,
  savingRecId,
  reviewError,
  kbError,
  onGenerate,
  onSaveRec,
  onDiscussReview,
  onDiscussRec,
  pal,
  dark,
  zh,
}: {
  review: InsightsReviewReport | null;
  isWide: boolean;
  generating: boolean;
  canGenerate: boolean;
  canSaveKB: boolean;
  savedRecMap: Record<string, boolean>;
  savingRecId: string | null;
  reviewError: string | null;
  kbError: string | null;
  onGenerate: () => void;
  onSaveRec: (rec: InsightsReviewRecommendation) => void;
  onDiscussReview?: () => void;
  onDiscussRec?: (rec: InsightsReviewRecommendation) => void;
  pal: Palette;
  dark: boolean;
  zh: boolean;
}) {
  const t = (en: string, cn: string) => (zh ? cn : en);

  const redactionLabel = review
    ? review.redacted_hits > 0
      ? t(
          `Redacted · ${review.redacted_hits} masked`,
          `已脱敏 · 遮蔽 ${review.redacted_hits} 处`,
        )
      : t('Redacted · 0 secrets', '已脱敏 · 0 处敏感词')
    : t('Opt-in · Local redaction', '按需触发 · 本地脱敏');

  const generateLabel = generating
    ? t('Generating…', '生成中…')
    : review
    ? t('Regenerate', '重新生成')
    : t('Generate Review', '生成复盘');

  const generateDisabled = !canGenerate || generating;

  return (
    <View
      testID="insights-coaching-review"
      style={[styles.card, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
      {/* Header with title, privacy/redaction badge, and opt-in generate control. */}
      <View style={styles.coachingHead}>
        <View style={styles.coachingTitleRow}>
          <SIcon name="sparkle" size={18} color={BRAND} />
          <View style={styles.coachingTitleWrap}>
            <Text style={[styles.sectionTitle, {color: pal.fg}]}>
              {t('Coaching Review', '深度复盘建议')}
            </Text>
            <View style={styles.coachingBadgeRow}>
              <Text
                testID="insights-review-redaction-badge"
                style={[
                  styles.redactionBadge,
                  dark ? styles.badgePositiveDark : styles.badgePositiveLight,
                  {color: StatusColor.idle},
                ]}>
                {redactionLabel}
              </Text>
              {review && review.generated_at > 0 && (
                <Text style={[styles.sectionMeta, {color: pal.fg3}]}>
                  {formatSessionAge(review.generated_at, zh)}
                </Text>
              )}
            </View>
          </View>
        </View>

        <View style={styles.coachingHeadActions}>
          {review && onDiscussReview && (
            <TouchableOpacity
              testID="insights-review-discuss"
              accessibilityRole="button"
              accessibilityLabel={t('Discuss with HQ', '和 HQ 讨论')}
              onPress={onDiscussReview}
              hitSlop={hit}
              style={[
                styles.generateBtn,
                dark ? styles.generateBtnDark : styles.generateBtnLight,
              ]}>
              <Text
                style={[
                  styles.generateBtnText,
                  dark ? styles.accentTextDark : styles.accentTextLight,
                ]}>
                {t('Discuss with HQ', '和 HQ 讨论')}
              </Text>
            </TouchableOpacity>
          )}
          <TouchableOpacity
            testID="insights-generate-review"
            accessibilityRole="button"
            accessibilityLabel={generateLabel}
            accessibilityState={{busy: generating, disabled: generateDisabled}}
            disabled={generateDisabled}
            onPress={onGenerate}
            hitSlop={hit}
            style={[
              styles.generateBtn,
              dark ? styles.generateBtnDark : styles.generateBtnLight,
              generateDisabled && styles.dimmed,
            ]}>
            {generating && (
              <LoadingMark
                testID="insights-review-loading"
                size={14}
                color={dark ? '#67E8F9' : '#0E7490'}
              />
            )}
            <Text
              style={[
                styles.generateBtnText,
                dark ? styles.accentTextDark : styles.accentTextLight,
              ]}>
              {generateLabel}
            </Text>
          </TouchableOpacity>
        </View>
      </View>

      {!!reviewError && (
        <View
          testID="insights-review-error"
          style={[styles.inlineWarn, {backgroundColor: pal.raised, borderColor: ERRORED_COLOR}]}>
          <Text style={[styles.inlineWarnText, {color: pal.fg2}]}>{reviewError}</Text>
        </View>
      )}

      {!!kbError && (
        <View
          testID="insights-review-kb-error"
          style={[styles.inlineWarn, {backgroundColor: pal.raised, borderColor: ERRORED_COLOR}]}>
          <Text style={[styles.inlineWarnText, {color: pal.fg2}]}>{kbError}</Text>
        </View>
      )}

      {!review ? (
        <View
          testID="insights-review-empty"
          style={[styles.coachingEmptyBox, {backgroundColor: pal.raised, borderColor: pal.divider}]}>
          <Text style={[styles.coachingEmptyTitle, {color: pal.fg}]}>
            {t(
              'No coaching review generated yet',
              '尚未生成深度复盘建议',
            )}
          </Text>
          <Text style={[styles.coachingDetail, {color: pal.fg2}]}>
            {t(
              'On-demand coaching compares high-friction and smooth sessions after masking secrets and PII locally. Nothing runs automatically in the background.',
              '按需深度复盘会在本地脱敏密钥与隐私信息后，对比高摩擦与高效会话并提炼可执行规则；不会在后台自动运行。',
            )}
          </Text>
          {!canGenerate && (
            <Text style={[styles.rowSub, {color: pal.fg3}]}>
              {t(
                'Connect to a host with owner access to generate a coaching review.',
                '连接具备所有者权限的主机后即可生成深度复盘。',
              )}
            </Text>
          )}
        </View>
      ) : (
        <View testID="insights-review-content" style={styles.sectionsGap}>
          {!!review.headline && (
            <View
              testID="insights-review-headline"
              style={[
                styles.findingBanner,
                dark ? styles.findingBannerDark : styles.findingBannerLight,
              ]}>
              <Text style={[styles.findingText, {color: pal.fg}]}>{review.headline}</Text>
            </View>
          )}

          <View style={styles.heatMetaRow}>
            <Text
              style={[
                styles.metaChip,
                {color: pal.fg2, backgroundColor: pal.raised, borderColor: pal.divider},
              ]}>
              {t(
                `${review.sampled_sessions} sessions sampled`,
                `抽样 ${review.sampled_sessions} 个会话`,
              )}
            </Text>
            <Text
              style={[
                styles.metaChip,
                {color: pal.fg2, backgroundColor: pal.raised, borderColor: pal.divider},
              ]}>
              {review.days === 0
                ? t('All time', '全部时间')
                : t(`Last ${review.days}d`, `近 ${review.days} 天`)}
            </Text>
            {!!review.agent && (
              <Text
                style={[
                  styles.metaChip,
                  {color: pal.fg2, backgroundColor: pal.raised, borderColor: pal.divider},
                ]}>
                {review.agent}
              </Text>
            )}
            <Text
              style={[
                styles.metaChip,
                {color: pal.fg3, backgroundColor: pal.raised, borderColor: pal.divider},
              ]}>
              {review.engine}
            </Text>
          </View>

          <View
            testID={isWide ? 'insights-review-grid-wide' : 'insights-review-grid-compact'}
            style={isWide ? styles.coachingThreeCol : styles.coachingStack}>
            {/* Column 1: Strengths */}
            <View
              testID="insights-review-strengths"
              style={[
                styles.coachingCol,
                isWide && styles.coachingColWide,
                {borderColor: pal.divider},
              ]}>
              <View style={styles.coachingColHead}>
                <Text style={[styles.coachingColTitle, {color: StatusColor.idle}]}>
                  {t('Strengths', '优势表现')}
                </Text>
                <Text style={[styles.sectionMeta, {color: pal.fg3}]}>
                  {review.strengths.length}
                </Text>
              </View>
              <ReviewColumnItems
                items={review.strengths}
                tone="positive"
                emptyText={t('No standout strengths recorded yet.', '暂无显著优势记录。')}
                pal={pal}
                dark={dark}
              />
            </View>

            {/* Column 2: Friction & Improvements */}
            <View
              testID="insights-review-improvements"
              style={[
                styles.coachingCol,
                isWide && styles.coachingColWide,
                {borderColor: pal.divider},
              ]}>
              <View style={styles.coachingColHead}>
                <Text style={[styles.coachingColTitle, {color: ERRORED_COLOR}]}>
                  {t('Friction & Improvements', '摩擦与改进')}
                </Text>
                <Text style={[styles.sectionMeta, {color: pal.fg3}]}>
                  {review.improvements.length}
                </Text>
              </View>
              <ReviewColumnItems
                items={review.improvements}
                tone="improvement"
                emptyText={t('No recurring friction detected.', '暂未发现明显摩擦项。')}
                pal={pal}
                dark={dark}
              />
            </View>

            {/* Column 3: Actionable Recommendations */}
            <View
              testID="insights-review-recommendations"
              style={[
                styles.coachingCol,
                isWide && styles.coachingColWide,
                {borderColor: pal.divider},
              ]}>
              <View style={styles.coachingColHead}>
                <Text style={[styles.coachingColTitle, {color: BRAND}]}>
                  {t('Actionable Recommendations', '可执行建议')}
                </Text>
                <Text style={[styles.sectionMeta, {color: pal.fg3}]}>
                  {review.recommendations.length}
                </Text>
              </View>
              {review.recommendations.length === 0 ? (
                <Text style={[styles.mutedEmpty, {color: pal.fg3}]}>
                  {t('No recommendations for this window.', '当前窗口暂无可执行建议。')}
                </Text>
              ) : (
                <View style={styles.listGap}>
                  {review.recommendations.map(rec => {
                    const saveKey = `${review.id}:${rec.id}`;
                    const saved = !!(rec.saved_to_kb || savedRecMap[saveKey]);
                    const saving = savingRecId === rec.id;
                    const saveDisabled = saved || saving || !canSaveKB;
                    return (
                      <View
                        key={rec.id}
                        testID={`insights-rec-${rec.id}`}
                        style={[
                          styles.coachingItem,
                          {backgroundColor: pal.raised, borderColor: pal.divider},
                        ]}>
                        <Text style={[styles.rowTitle, {color: pal.fg}]}>{rec.title}</Text>
                        <View style={styles.pillWrap}>
                          <Text
                            style={[
                              styles.monoPill,
                              {
                                color: pal.fg2,
                                backgroundColor: pal.surface,
                                borderColor: pal.divider,
                              },
                            ]}>
                            {rec.topic}
                          </Text>
                          {!!rec.kind && (
                            <Text
                              style={[
                                styles.reasonPill,
                                {
                                  color: pal.fg2,
                                  backgroundColor: pal.surface,
                                  borderColor: pal.divider,
                                },
                              ]}>
                              {recommendationKindLabel(rec.kind, zh)}
                            </Text>
                          )}
                        </View>
                        <Text style={[styles.coachingDetail, {color: pal.fg2}]}>{rec.lesson}</Text>
                        {!!rec.evidence && (
                          <Text style={[styles.rowSub, {color: pal.fg3}]}>{rec.evidence}</Text>
                        )}
                        <View style={styles.recActions}>
                          <TouchableOpacity
                            testID={`insights-rec-save-${rec.id}`}
                            accessibilityRole="button"
                            accessibilityState={{
                              disabled: saveDisabled,
                              busy: saving,
                              selected: saved,
                            }}
                            disabled={saveDisabled}
                            onPress={() => onSaveRec(rec)}
                            hitSlop={hit}
                            style={[
                              styles.recActionBtn,
                              saved
                                ? dark
                                  ? styles.recSavedBtnDark
                                  : styles.recSavedBtnLight
                                : {backgroundColor: pal.surface, borderColor: pal.divider},
                              !saved && !canSaveKB && styles.dimmed,
                            ]}>
                            {saving && <LoadingMark size={14} color={pal.fg2} />}
                            <Text
                              style={[
                                styles.recActionText,
                                {color: saved ? StatusColor.idle : pal.fg},
                              ]}>
                              {saved
                                ? t('Saved ✓', '已存入 ✓')
                                : saving
                                ? t('Saving…', '保存中…')
                                : t('Save to KB', '存入 KB')}
                            </Text>
                          </TouchableOpacity>

                          {onDiscussRec && (
                            <TouchableOpacity
                              testID={`insights-rec-discuss-${rec.id}`}
                              accessibilityRole="button"
                              onPress={() => onDiscussRec(rec)}
                              hitSlop={hit}
                              style={[
                                styles.recActionBtn,
                                dark ? styles.generateBtnDark : styles.generateBtnLight,
                              ]}>
                              <Text
                                style={[
                                  styles.recActionText,
                                  dark ? styles.accentTextDark : styles.accentTextLight,
                                ]}>
                                {t('Discuss with HQ', '和 HQ 讨论')}
                              </Text>
                            </TouchableOpacity>
                          )}
                        </View>
                      </View>
                    );
                  })}
                </View>
              )}
            </View>
          </View>
        </View>
      )}
    </View>
  );
}

export function InsightsSheet({
  visible,
  layout = 'compact',
  wide,
  client,
  initialReport,
  report: controlledReport,
  loading: controlledLoading,
  error: controlledError,
  unsupported: controlledUnsupported = false,
  onLoad,
  onGenerateReview,
  onSaveRecommendationToKB,
  onDiscussWithHQ,
  pal,
  zh,
  onClose,
  onDismiss,
}: InsightsSheetProps) {
  useModalEscape(visible, onClose);
  const t = (en: string, cn: string) => (zh ? cn : en);
  const isWide = wide ?? layout === 'regular';
  const dark = darkCodeBackground(pal.bg);

  const [days, setDays] = useState<number>(30);
  const [selectedAgent, setSelectedAgent] = useState<string>('');
  const [loadedReport, setLoadedReport] = useState<InsightsReport | null | undefined>(
    undefined,
  );
  const [fetching, setFetching] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [accessDenied, setAccessDenied] = useState(false);
  const [loadUnsupported, setLoadUnsupported] = useState(false);

  const [generatedReview, setGeneratedReview] = useState<InsightsReviewReport | null>(null);
  const [generatingReview, setGeneratingReview] = useState(false);
  const [reviewError, setReviewError] = useState<string | null>(null);
  const [savedRecMap, setSavedRecMap] = useState<Record<string, boolean>>({});
  const [savingRecId, setSavingRecId] = useState<string | null>(null);
  const [kbError, setKbError] = useState<string | null>(null);

  const abortRef = useRef<AbortController | null>(null);
  const reviewAbortRef = useRef<AbortController | null>(null);
  const mountedRef = useRef(true);
  const clientRef = useRef(client);
  clientRef.current = client;
  const prevClientRef = useRef(client);
  const clientResetNeedsAgentClear = useRef(false);
  const requestSeq = useRef(0);
  const reviewSeq = useRef(0);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      abortRef.current?.abort();
      reviewAbortRef.current?.abort();
    };
  }, []);

  const loader = useMemo(() => {
    if (onLoad) return onLoad;
    if (client && typeof client.insights === 'function') {
      return (query: InsightsQuery, signal?: AbortSignal) =>
        client.insights(query, signal);
    }
    return undefined;
  }, [client, onLoad]);

  const reviewGenerator = useMemo(() => {
    if (onGenerateReview) return onGenerateReview;
    if (client && typeof client.generateInsightsReview === 'function') {
      return (opts: InsightsReviewRequest, signal?: AbortSignal) =>
        client.generateInsightsReview!(opts, signal);
    }
    return undefined;
  }, [client, onGenerateReview]);

  const kbSaver = useMemo(() => {
    if (onSaveRecommendationToKB) return onSaveRecommendationToKB;
    if (client && typeof client.saveInsightsRecommendationToKB === 'function') {
      return (payload: InsightsKBCaptureRequest, signal?: AbortSignal) =>
        client.saveInsightsRecommendationToKB!(payload, signal);
    }
    return undefined;
  }, [client, onSaveRecommendationToKB]);

  const runLoad = useCallback(
    async (query: InsightsQuery, isRefresh: boolean) => {
      if (!loader) return;
      abortRef.current?.abort();
      const ctrl = new AbortController();
      abortRef.current = ctrl;
      const seq = ++requestSeq.current;
      if (isRefresh) setRefreshing(true);
      else setFetching(true);
      setAccessDenied(false);
      setLoadError(null);
      setLoadUnsupported(false);
      try {
        const next = await loader(query, ctrl.signal);
        if (!mountedRef.current || requestSeq.current !== seq) return;
        if (next === null) {
          setLoadUnsupported(true);
          setLoadedReport(null);
        } else {
          setLoadedReport(next);
          if (next.latest_review) {
            setGeneratedReview(null);
          }
        }
      } catch (err) {
        if (!mountedRef.current || requestSeq.current !== seq || ctrl.signal.aborted) {
          return;
        }
        if (
          err instanceof ApiError &&
          (err.status === 404 || err.status === 501 || err.status === 503)
        ) {
          setLoadUnsupported(true);
          setLoadedReport(null);
        } else if (err instanceof ApiError && err.status === 403) {
          setAccessDenied(true);
          setLoadError(
            zh
              ? '会话洞察仅对所有者设备开放。'
              : 'Session Insights requires an owner connection.',
          );
        } else if (err instanceof ApiError && err.status === 401) {
          setAccessDenied(true);
          setLoadError(
            zh
              ? '配对凭据已失效，请重新配对。'
              : 'Pairing is no longer accepted. Pair again in Settings.',
          );
        } else {
          setLoadError(
            zh
              ? '暂时无法读取会话洞察，请重试。'
              : 'Could not load session insights. Please try again.',
          );
        }
      } finally {
        if (mountedRef.current && requestSeq.current === seq) {
          setFetching(false);
          setRefreshing(false);
        }
      }
    },
    [loader, zh],
  );

  const runLoadRef = useRef(runLoad);
  runLoadRef.current = runLoad;
  const loadedReportRef = useRef(loadedReport);
  loadedReportRef.current = loadedReport;
  const initialReportRef = useRef(initialReport);
  initialReportRef.current = initialReport;
  const controlledWithoutLoader = controlledReport !== undefined && !onLoad;
  const hasLoader = !!loader;
  const canFilter = hasLoader || controlledReport !== undefined;

  // Reset per-server state and cancel in-flight report/review fetches when switching hosts.
  useEffect(() => {
    if (prevClientRef.current === client) return;
    prevClientRef.current = client;
    abortRef.current?.abort();
    reviewAbortRef.current?.abort();
    requestSeq.current += 1;
    reviewSeq.current += 1;
    loadedReportRef.current = undefined;
    setLoadedReport(undefined);
    setFetching(false);
    setRefreshing(false);
    setGeneratedReview(null);
    setGeneratingReview(false);
    setSavedRecMap({});
    setSavingRecId(null);
    setLoadError(null);
    setLoadUnsupported(false);
    setReviewError(null);
    setKbError(null);
    if (selectedAgent !== '') {
      clientResetNeedsAgentClear.current = true;
      setSelectedAgent('');
    }
  }, [client]); // eslint-disable-line react-hooks/exhaustive-deps

  // Single clean fetch owner keyed on (visible, days, selectedAgent, hasLoader, client).
  // Ref-stabilized so resolving loadedReport never triggers a refetch loop and filter
  // switches fetch exactly once per query tuple without aborting themselves.
  useEffect(() => {
    if (!visible) {
      abortRef.current?.abort();
      reviewAbortRef.current?.abort();
      reviewSeq.current += 1;
      setGeneratingReview(false);
      return;
    }
    if (clientResetNeedsAgentClear.current) {
      clientResetNeedsAgentClear.current = false;
      return;
    }
    if (controlledWithoutLoader || !hasLoader) return;
    if (
      days === 30 &&
      !selectedAgent &&
      initialReportRef.current &&
      loadedReportRef.current === undefined
    ) {
      return;
    }
    void runLoadRef.current(
      {days, ...(selectedAgent ? {agent: selectedAgent} : {})},
      false,
    );
    return () => {
      abortRef.current?.abort();
    };
  }, [visible, days, selectedAgent, hasLoader, client, controlledWithoutLoader]);

  const effectiveReport =
    controlledReport !== undefined
      ? controlledReport
      : loadedReport !== undefined
      ? loadedReport
      : days === 30 && !selectedAgent
      ? initialReport ?? null
      : null;

  const isLoading = controlledLoading ?? fetching;
  const errorText = controlledError ?? loadError;
  const restricted = controlledError == null && accessDenied;
  const isUnsupported = controlledUnsupported || loadUnsupported;

  const handleSelectDays = (nextDays: number) => {
    if (!canFilter || nextDays === days) return;
    reviewAbortRef.current?.abort();
    reviewSeq.current += 1;
    setGeneratingReview(false);
    setGeneratedReview(null);
    setReviewError(null);
    setKbError(null);
    setDays(nextDays);
  };

  const handleSelectAgent = (nextAgent: string) => {
    if (!canFilter || nextAgent === selectedAgent) return;
    reviewAbortRef.current?.abort();
    reviewSeq.current += 1;
    setGeneratingReview(false);
    setGeneratedReview(null);
    setReviewError(null);
    setKbError(null);
    setSelectedAgent(nextAgent);
  };

  const handleRefresh = () => {
    if (!loader) return;
    runLoad(
      {days, ...(selectedAgent ? {agent: selectedAgent} : {}), refresh: true},
      true,
    );
  };

  const activeReview = generatedReview ?? effectiveReport?.latest_review ?? null;

  const handleGenerateReview = useCallback(async () => {
    if (!reviewGenerator || generatingReview) return;
    const startClient = clientRef.current;
    reviewAbortRef.current?.abort();
    const ctrl = new AbortController();
    reviewAbortRef.current = ctrl;
    const seq = ++reviewSeq.current;
    setGeneratingReview(true);
    setReviewError(null);
    setKbError(null);
    try {
      const nextReview = await reviewGenerator(
        {
          days,
          ...(selectedAgent ? {agent: selectedAgent} : {}),
          ...(effectiveReport?.filter_project ? {project: effectiveReport.filter_project} : {}),
        },
        ctrl.signal,
      );
      if (!mountedRef.current || reviewSeq.current !== seq || clientRef.current !== startClient) {
        return;
      }
      setGeneratedReview(nextReview);
    } catch (err) {
      if (
        !mountedRef.current ||
        reviewSeq.current !== seq ||
        clientRef.current !== startClient ||
        ctrl.signal.aborted
      ) {
        return;
      }
      if (err instanceof ApiError && err.status === 403) {
        setReviewError(
          zh
            ? '深度复盘仅对所有者设备开放。'
            : 'Coaching Review requires an owner connection.',
        );
      } else if (
        err instanceof ApiError &&
        (err.status === 404 || err.status === 501 || err.status === 503)
      ) {
        setReviewError(
          zh
            ? '当前主机版本暂不支持深度复盘接口，请升级 gtmux。'
            : 'Coaching Review is unavailable on this host version.',
        );
      } else {
        setReviewError(
          zh
            ? '暂时无法生成深度复盘，请重试。'
            : 'Could not generate a coaching review. Please try again.',
        );
      }
    } finally {
      if (mountedRef.current && reviewSeq.current === seq && clientRef.current === startClient) {
        setGeneratingReview(false);
      }
    }
  }, [reviewGenerator, generatingReview, days, selectedAgent, effectiveReport?.filter_project, zh]);

  const handleSaveRecommendation = useCallback(
    async (rec: InsightsReviewRecommendation) => {
      if (!kbSaver || !activeReview) return;
      const saveKey = `${activeReview.id}:${rec.id}`;
      if (rec.saved_to_kb || savedRecMap[saveKey] || savingRecId === rec.id) return;
      const startClient = clientRef.current;
      setSavingRecId(rec.id);
      setKbError(null);
      try {
        const res = await kbSaver({
          topic: rec.topic,
          lesson: rec.lesson,
          review_id: activeReview.id,
          recommendation_id: rec.id,
        });
        if (!mountedRef.current || clientRef.current !== startClient) return;
        if (res.ok === false) {
          setKbError(
            zh ? '写入知识库失败，请重试。' : 'Could not save recommendation to KB.',
          );
          return;
        }
        setSavedRecMap(prev => ({...prev, [saveKey]: true}));
        setGeneratedReview(prev => {
          if (!prev || prev.id !== activeReview.id) return prev;
          return {
            ...prev,
            recommendations: prev.recommendations.map(item =>
              item.id === rec.id ? {...item, saved_to_kb: true} : item,
            ),
          };
        });
      } catch (err) {
        if (!mountedRef.current || clientRef.current !== startClient) return;
        if (err instanceof ApiError && err.status === 403) {
          setKbError(
            zh
              ? '写入知识库仅对所有者设备开放。'
              : 'Saving to KB requires an owner connection.',
          );
        } else {
          setKbError(
            zh
              ? '暂时无法存入知识库，请重试。'
              : 'Could not save recommendation to KB. Please try again.',
          );
        }
      } finally {
        if (mountedRef.current && clientRef.current === startClient) {
          setSavingRecId(cur => (cur === rec.id ? null : cur));
        }
      }
    },
    [kbSaver, activeReview, savedRecMap, savingRecId, zh],
  );

  const handleDiscussReview = useCallback(() => {
    if (!onDiscussWithHQ || !activeReview) return;
    onDiscussWithHQ(buildReviewDiscussPrompt(activeReview, zh));
  }, [onDiscussWithHQ, activeReview, zh]);

  const handleDiscussRecommendation = useCallback(
    (rec: InsightsReviewRecommendation) => {
      if (!onDiscussWithHQ || !activeReview) return;
      onDiscussWithHQ(buildCoachingDiscussPrompt(rec, activeReview, zh));
    },
    [onDiscussWithHQ, activeReview, zh],
  );

  if (!visible) {
    return (
      <Modal
        supportedOrientations={MODAL_ORIENTATIONS}
        visible={false}
        animationType="slide"
        presentationStyle="pageSheet"
        onDismiss={onDismiss}
        onRequestClose={onClose}
      />
    );
  }

  const summary = effectiveReport?.summary;
  const isEmpty =
    !!effectiveReport &&
    summary!.sessions === 0 &&
    summary!.prompts === 0 &&
    effectiveReport.tools.length === 0 &&
    effectiveReport.skills.length === 0;

  const availableAgents = effectiveReport?.available_agents ?? [];

  const kpiCards = summary ? (
    <View testID="insights-kpis" style={[styles.kpiGrid, isWide && styles.kpiGridWide]}>
      <View
        testID="insights-kpi-prompts"
        style={[
          styles.kpiCard,
          isWide ? styles.kpiWideItem : styles.kpiCompactItem,
          {backgroundColor: pal.surface, borderColor: pal.divider},
        ]}>
        <Text style={[styles.kpiLabel, {color: pal.fg2}]}>
          {t('Real Prompts', '真实 Prompt')}
        </Text>
        <Text style={[styles.kpiValue, {color: pal.fg}]}>
          {compactNumber(summary.prompts)}
        </Text>
        <Text style={[styles.kpiSub, {color: pal.fg3}]} numberOfLines={1}>
          {t(
            `${summary.sessions} sessions · ${summary.avg_turns.toFixed(1)} turns`,
            `${summary.sessions} 会话 · 均 ${summary.avg_turns.toFixed(1)} 轮`,
          )}
        </Text>
      </View>

      <View
        testID="insights-kpi-tokens"
        style={[
          styles.kpiCard,
          isWide ? styles.kpiWideItem : styles.kpiCompactItem,
          {backgroundColor: pal.surface, borderColor: pal.divider},
        ]}>
        <Text style={[styles.kpiLabel, {color: pal.fg2}]}>
          {t('Tokens & Cache', 'Token 与缓存')}
        </Text>
        <Text style={[styles.kpiValue, {color: pal.fg}]}>
          {compactNumber(summary.total_tokens)}
        </Text>
        <Text style={[styles.kpiSub, {color: pal.fg3}]} numberOfLines={1}>
          {t(
            `${formatPct(summary.cache_hit_rate)} cache hit`,
            `${formatPct(summary.cache_hit_rate)} 缓存命中`,
          )}
        </Text>
      </View>

      <View
        testID="insights-kpi-rework"
        style={[
          styles.kpiCard,
          isWide ? styles.kpiWideItem : styles.kpiCompactItem,
          {backgroundColor: pal.surface, borderColor: pal.divider},
        ]}>
        <Text style={[styles.kpiLabel, {color: pal.fg2}]}>
          {t('Rework Rate', '纠偏返工率')}
        </Text>
        <Text
          style={[
            styles.kpiValue,
            {color: summary.correction_rate >= 0.2 ? ERRORED_COLOR : pal.fg},
          ]}>
          {formatPct(summary.correction_rate, 1)}
        </Text>
        <Text style={[styles.kpiSub, {color: pal.fg3}]} numberOfLines={1}>
          {t(
            `${summary.correction_count} corrections`,
            `${summary.correction_count} 次纠偏`,
          )}
        </Text>
      </View>

      <View
        testID="insights-kpi-friction"
        style={[
          styles.kpiCard,
          isWide ? styles.kpiWideItem : styles.kpiCompactItem,
          {backgroundColor: pal.surface, borderColor: pal.divider},
        ]}>
        <Text style={[styles.kpiLabel, {color: pal.fg2}]}>
          {t('High Friction', '高摩擦会话')}
        </Text>
        <Text
          style={[
            styles.kpiValue,
            {color: summary.high_friction_count > 0 ? StatusColor.waiting : pal.fg},
          ]}>
          {summary.high_friction_count}
        </Text>
        <Text style={[styles.kpiSub, {color: pal.fg3}]} numberOfLines={1}>
          {t(
            `${formatPct(summary.high_friction_rate)} of sessions`,
            `占 ${formatPct(summary.high_friction_rate)}`,
          )}
        </Text>
      </View>
    </View>
  ) : null;

  return (
    <Modal
      supportedOrientations={MODAL_ORIENTATIONS}
      visible={visible}
      animationType="slide"
      presentationStyle="pageSheet"
      onDismiss={onDismiss}
      onRequestClose={onClose}>
      <SafeAreaProvider style={[styles.root, {backgroundColor: pal.bg}]}>
        <SafeAreaView style={styles.root} edges={['top', 'bottom', 'left', 'right']}>
          {/* Header with symmetric top/bottom padding and explicit hit targets. */}
          <View style={[styles.header, {backgroundColor: pal.bg, borderBottomColor: pal.divider}]}>
            <View style={styles.headerLeft}>
              <SIcon name="insights" size={20} color={BRAND} />
              <View style={styles.headerTitles}>
                <Text style={[styles.title, {color: pal.fg}]} numberOfLines={1}>
                  {t('Session Insights', '会话洞察')}
                </Text>
                {effectiveReport?.index && effectiveReport.index.tracked_files > 0 ? (
                  <Text style={[styles.subtitle, {color: pal.fg3}]} numberOfLines={1}>
                    {t(
                      `${effectiveReport.index.tracked_files} transcripts indexed`,
                      `已索引 ${effectiveReport.index.tracked_files} 份对话记录`,
                    )}
                  </Text>
                ) : null}
              </View>
            </View>
            <View style={styles.headerActions}>
              {loader && (
                <TouchableOpacity
                  testID="insights-refresh"
                  accessibilityRole="button"
                  accessibilityLabel={t('Refresh insights', '刷新会话洞察')}
                  disabled={refreshing || isLoading}
                  onPress={handleRefresh}
                  hitSlop={hit}
                  style={[
                    styles.iconBtn,
                    {
                      borderColor: pal.divider,
                      backgroundColor: pal.surface,
                    },
                    (refreshing || isLoading) && styles.dimmed,
                  ]}>
                  <ReloadIcon size={18} color={pal.fg2} />
                </TouchableOpacity>
              )}
              <TouchableOpacity
                testID="hq-insights-close"
                accessibilityRole="button"
                accessibilityLabel={t('Close insights', '关闭会话洞察')}
                onPress={onClose}
                hitSlop={hit}
                style={[styles.closeBtn, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                <Text style={[styles.closeText, {color: pal.fg}]}>{t('Done', '完成')}</Text>
              </TouchableOpacity>
            </View>
          </View>

          {/* Timeframe bar bounded by hairlines with symmetric vertical padding. */}
          <View style={[styles.toolbar, {backgroundColor: pal.bg, borderBottomColor: pal.divider}]}>
            <View style={styles.timeframeGroup}>
              {TIMEFRAMES.map(opt => {
                const active = days === opt.days;
                return (
                  <TouchableOpacity
                    key={opt.days}
                    testID={`insights-window-${opt.days}`}
                    accessibilityRole="button"
                    accessibilityState={canFilter ? {selected: active} : {selected: active, disabled: true}}
                    disabled={!canFilter}
                    onPress={() => handleSelectDays(opt.days)}
                    hitSlop={{top: 4, bottom: 4, left: 4, right: 4}}
                    style={[
                      styles.pill,
                      {
                        backgroundColor: active
                          ? dark
                            ? 'rgba(6,182,212,0.16)'
                            : 'rgba(8,145,178,0.12)'
                          : pal.surface,
                        borderColor: active ? BRAND : pal.divider,
                      },
                      !canFilter && !active && styles.dimmed,
                    ]}>
                    <Text
                      style={[
                        styles.pillText,
                        active ? styles.fontBold : styles.fontMedium,
                        {
                          color: active ? (dark ? '#67E8F9' : '#0E7490') : pal.fg2,
                        },
                      ]}>
                      {zh ? opt.zh : opt.en}
                    </Text>
                  </TouchableOpacity>
                );
              })}
            </View>

            {availableAgents.length > 1 && (
              <ScrollView
                horizontal
                showsHorizontalScrollIndicator={false}
                contentContainerStyle={styles.agentFilterRow}>
                <TouchableOpacity
                  testID="insights-agent-all"
                  accessibilityRole="button"
                  accessibilityState={
                    canFilter ? {selected: selectedAgent === ''} : {selected: selectedAgent === '', disabled: true}
                  }
                  disabled={!canFilter}
                  onPress={() => handleSelectAgent('')}
                  style={[
                    styles.filterChip,
                    {
                      backgroundColor: selectedAgent === '' ? pal.rowSelected : pal.surface,
                      borderColor: selectedAgent === '' ? BRAND : pal.divider,
                    },
                    !canFilter && selectedAgent !== '' && styles.dimmed,
                  ]}>
                  <Text style={[styles.filterChipText, {color: selectedAgent === '' ? pal.fg : pal.fg2}]}>
                    {t('All agents', '全部 Agent')}
                  </Text>
                </TouchableOpacity>
                {availableAgents.map(ag => {
                  const active = selectedAgent === ag;
                  return (
                    <TouchableOpacity
                      key={ag}
                      testID={`insights-agent-${ag}`}
                      accessibilityRole="button"
                      accessibilityState={canFilter ? {selected: active} : {selected: active, disabled: true}}
                      disabled={!canFilter}
                      onPress={() => handleSelectAgent(ag)}
                      style={[
                        styles.filterChip,
                        {
                          backgroundColor: active ? pal.rowSelected : pal.surface,
                          borderColor: active ? BRAND : pal.divider,
                        },
                        !canFilter && !active && styles.dimmed,
                      ]}>
                      <Text style={[styles.filterChipText, {color: active ? pal.fg : pal.fg2}]}>
                        {ag}
                      </Text>
                    </TouchableOpacity>
                  );
                })}
              </ScrollView>
            )}
          </View>

          {/* Body: Loading / Unsupported / Error / Empty / Report */}
          {!effectiveReport && isLoading ? (
            <View testID="insights-loading" style={styles.centerState}>
              <LoadingMark color={pal.fg2} />
              <Text style={[styles.stateTitle, {color: pal.fg}]}>
                {t('Analyzing sessions…', '正在分析会话数据…')}
              </Text>
              <Text style={[styles.stateBody, {color: pal.fg2}]}>
                {t(
                  'Reading deterministic multi-agent insights from the server.',
                  '正在从服务器读取多 Agent 会话洞察。',
                )}
              </Text>
            </View>
          ) : !effectiveReport && isUnsupported ? (
            <ScrollView testID="insights-unsupported" contentContainerStyle={styles.notice}>
              <RecoveryPanel pal={pal} icon="report" title={t('Session Insights unavailable', '当前服务器暂不支持会话洞察')}
                body={t('Upgrade gtmux on the connected host to enable multi-agent session insights.', '请升级所连接主机上的 gtmux 以启用多 Agent 会话洞察。')} />
            </ScrollView>
          ) : !effectiveReport && errorText ? (
            <ScrollView testID="insights-error" contentContainerStyle={styles.notice}>
              <RecoveryPanel pal={pal} icon={restricted ? 'access' : 'report'} title={t('Could not load insights', '无法加载会话洞察')} body={errorText}
                busy={refreshing || fetching} primary={loader && !restricted ? {id: 'insights-retry', label: t('Try again', '重试'), onPress: handleRefresh, retry: true} : undefined} />
            </ScrollView>
          ) : isEmpty || !effectiveReport ? (
            <ScrollView testID="insights-empty" contentContainerStyle={styles.notice}>
              <RecoveryPanel pal={pal} icon="report" alert={false} title={t('No session activity yet', '当前时间范围内暂无会话记录')}
                body={t('Try switching to a wider timeframe or start an agent session to collect insights.', '可以尝试切换更长的时间范围，或在启动 Agent 会话后再查看。')} />
            </ScrollView>
          ) : (
            <ScrollView
              contentContainerStyle={styles.scrollContent}
              refreshControl={
                loader ? (
                  <RefreshControl
                    refreshing={refreshing}
                    onRefresh={handleRefresh}
                    tintColor={pal.fg2}
                  />
                ) : undefined
              }>
              <View style={[styles.columnWrap, isWide && styles.columnWide]}>
                {!!errorText && (
                  <View
                    testID="insights-inline-error"
                    style={[styles.inlineWarn, {backgroundColor: pal.surface, borderColor: ERRORED_COLOR}]}>
                    <Text style={[styles.inlineWarnText, {color: pal.fg2}]}>{errorText}</Text>
                  </View>
                )}

                {kpiCards}

                <CoachingReviewSection
                  review={activeReview}
                  isWide={isWide}
                  generating={generatingReview}
                  canGenerate={!!reviewGenerator}
                  canSaveKB={!!kbSaver}
                  savedRecMap={savedRecMap}
                  savingRecId={savingRecId}
                  reviewError={reviewError}
                  kbError={kbError}
                  onGenerate={() => {
                    handleGenerateReview();
                  }}
                  onSaveRec={rec => {
                    handleSaveRecommendation(rec);
                  }}
                  onDiscussReview={onDiscussWithHQ ? handleDiscussReview : undefined}
                  onDiscussRec={onDiscussWithHQ ? handleDiscussRecommendation : undefined}
                  pal={pal}
                  dark={dark}
                  zh={zh}
                />

                {isWide ? (
                  <View testID="insights-wide-layout" style={styles.sectionsGap}>
                    <HeatmapSection
                      heatmap={effectiveReport.heatmap}
                      pal={pal}
                      dark={dark}
                      zh={zh}
                    />
                    <View style={styles.twoColRow}>
                      <View style={styles.colHalf}>
                        <PromptStyleSection
                          buckets={effectiveReport.prompt_buckets}
                          finding={effectiveReport.prompt_finding}
                          pal={pal}
                          dark={dark}
                          zh={zh}
                        />
                      </View>
                      <View style={styles.colHalf}>
                        <SkillsSection
                          skills={effectiveReport.skills}
                          dormantSkills={effectiveReport.dormant_skills}
                          installedCount={effectiveReport.installed_skills_count}
                          compact={false}
                          pal={pal}
                          zh={zh}
                        />
                      </View>
                    </View>
                    <View style={styles.twoColRow}>
                      <View style={styles.colHalf}>
                        <ToolsSection
                          scope={{days: effectiveReport.days, agent: effectiveReport.filter_agent, draft: onDiscussWithHQ}}
                          tools={effectiveReport.tools}
                          compact={false}
                          pal={pal}
                          zh={zh}
                        />
                      </View>
                      <View style={styles.colHalf}>
                        <FrictionSessionsSection
                          scope={{days: effectiveReport.days, agent: effectiveReport.filter_agent, draft: onDiscussWithHQ}}
                          sessions={effectiveReport.friction_sessions}
                          compact={false}
                          pal={pal}
                          dark={dark}
                          zh={zh}
                        />
                      </View>
                    </View>
                  </View>
                ) : (
                  <View testID="insights-compact-layout" style={styles.sectionsGap}>
                    {/* Phone compact deliberately omits the dense 24x7 matrix. */}
                    <PromptStyleSection
                      buckets={effectiveReport.prompt_buckets}
                      finding={effectiveReport.prompt_finding}
                      pal={pal}
                      dark={dark}
                      zh={zh}
                    />
                    <SkillsSection
                      skills={effectiveReport.skills}
                      dormantSkills={effectiveReport.dormant_skills}
                      installedCount={effectiveReport.installed_skills_count}
                      compact={true}
                      pal={pal}
                      zh={zh}
                    />
                    <ToolsSection
                      scope={{days: effectiveReport.days, agent: effectiveReport.filter_agent, draft: onDiscussWithHQ}}
                      tools={effectiveReport.tools}
                      compact={true}
                      pal={pal}
                      zh={zh}
                    />
                    <FrictionSessionsSection
                      scope={{days: effectiveReport.days, agent: effectiveReport.filter_agent, draft: onDiscussWithHQ}}
                      sessions={effectiveReport.friction_sessions}
                      compact={true}
                      pal={pal}
                      dark={dark}
                      zh={zh}
                    />
                  </View>
                )}
              </View>
            </ScrollView>
          )}
        </SafeAreaView>
      </SafeAreaProvider>
    </Modal>
  );
}

const styles = StyleSheet.create({
  root: {flex: 1},
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 16,
    paddingVertical: 12,
    borderBottomWidth: StyleSheet.hairlineWidth,
    gap: 12,
  },
  headerLeft: {
    flexDirection: 'row',
    alignItems: 'center',
    flex: 1,
    minWidth: 0,
    gap: 10,
  },
  headerTitles: {flex: 1, minWidth: 0, gap: 2},
  title: {fontSize: 17, fontWeight: '700'},
  subtitle: {fontSize: 12, fontVariant: ['tabular-nums']},
  headerActions: {flexDirection: 'row', alignItems: 'center', gap: 8},
  iconBtn: {
    minWidth: 44,
    minHeight: 44,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
  closeBtn: {
    minHeight: 44,
    paddingHorizontal: 14,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
  closeText: {fontSize: 14, fontWeight: '600'},

  toolbar: {
    paddingHorizontal: 16,
    paddingVertical: 10,
    borderBottomWidth: StyleSheet.hairlineWidth,
    gap: 8,
  },
  timeframeGroup: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
  },
  pill: {
    minHeight: 36,
    paddingHorizontal: 14,
    borderRadius: 18,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  pillText: {fontSize: 13},
  agentFilterRow: {flexDirection: 'row', gap: 8, paddingTop: 2},
  filterChip: {
    minHeight: 32,
    paddingHorizontal: 12,
    borderRadius: 16,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
  filterChipText: {fontSize: 12, fontWeight: '500'},

  scrollContent: {padding: 16, paddingBottom: 32},
  columnWrap: {width: '100%', gap: 12},
  columnWide: {maxWidth: 960, alignSelf: 'center'},
  sectionsGap: {gap: 12},
  twoColRow: {flexDirection: 'row', alignItems: 'flex-start', gap: 12},
  colHalf: {flex: 1, minWidth: 0},

  kpiGrid: {flexDirection: 'row', flexWrap: 'wrap', gap: 10},
  kpiGridWide: {flexWrap: 'nowrap', gap: 12},
  kpiCard: {
    borderRadius: 14,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 14,
    gap: 4,
    minWidth: 0,
  },
  kpiCompactItem: {flexGrow: 1, flexBasis: '46%'},
  kpiWideItem: {flex: 1},
  kpiLabel: {fontSize: 12, fontWeight: '600'},
  kpiValue: {fontSize: 22, fontWeight: '700', fontVariant: ['tabular-nums']},
  kpiSub: {fontSize: 12, fontVariant: ['tabular-nums']},

  card: {
    borderRadius: 14,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 16,
    gap: 12,
  },
  sectionHead: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
  },
  sectionTitle: {fontSize: 15, fontWeight: '700'},
  sectionMeta: {fontSize: 12, fontVariant: ['tabular-nums']},

  heatMetaRow: {flexDirection: 'row', flexWrap: 'wrap', gap: 6},
  metaChip: {
    fontSize: 11,
    fontVariant: ['tabular-nums'],
    paddingHorizontal: 8,
    paddingVertical: 3,
    borderRadius: 6,
    borderWidth: StyleSheet.hairlineWidth,
    overflow: 'hidden',
  },
  heatGrid: {gap: 4},
  heatRow: {flexDirection: 'row', alignItems: 'center', gap: 8},
  heatDayLabel: {width: 30, fontSize: 11, fontWeight: '500'},
  heatDaySpacer: {width: 30},
  heatCells: {flex: 1, flexDirection: 'row', gap: 2},
  heatCell: {flex: 1, height: 14, borderRadius: 3},
  heatAxisRow: {flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 2},
  heatTicks: {flex: 1, flexDirection: 'row', justifyContent: 'space-between'},
  heatTick: {fontSize: 10, fontVariant: ['tabular-nums']},
  heatLegend: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'flex-end',
    gap: 4,
  },
  legendText: {fontSize: 11},
  legendSwatch: {width: 11, height: 11, borderRadius: 2},

  findingBanner: {
    borderRadius: 10,
    borderWidth: 1,
    paddingHorizontal: 12,
    paddingVertical: 10,
  },
  findingBannerDark: {
    backgroundColor: 'rgba(6,182,212,0.12)',
    borderColor: 'rgba(6,182,212,0.34)',
  },
  findingBannerLight: {
    backgroundColor: 'rgba(8,145,178,0.08)',
    borderColor: 'rgba(8,145,178,0.28)',
  },
  findingText: {fontSize: 13, lineHeight: 19, fontWeight: '500'},
  fontRegular: {fontWeight: '400'},
  fontMedium: {fontWeight: '500'},
  fontBold: {fontWeight: '700'},
  dimmed: {opacity: 0.5},

  coachingHead: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 10,
  },
  coachingTitleRow: {
    flexDirection: 'row',
    alignItems: 'center',
    flex: 1,
    minWidth: 200,
    gap: 10,
  },
  coachingTitleWrap: {flex: 1, minWidth: 0, gap: 4},
  coachingHeadActions: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: 8,
  },
  coachingBadgeRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: 8,
  },
  redactionBadge: {
    fontSize: 11,
    fontWeight: '600',
    paddingHorizontal: 8,
    paddingVertical: 2,
    borderRadius: 6,
    overflow: 'hidden',
  },
  badgePositiveDark: {backgroundColor: 'rgba(34,197,94,0.18)'},
  badgePositiveLight: {backgroundColor: '#DCFCE7'},
  badgeWarnDark: {backgroundColor: 'rgba(245,158,11,0.2)'},
  badgeWarnLight: {backgroundColor: '#FEF3C7'},
  badgeDangerDark: {backgroundColor: 'rgba(239,68,68,0.2)'},
  badgeDangerLight: {backgroundColor: '#FEE2E2'},
  generateBtn: {
    minHeight: 44,
    paddingHorizontal: 14,
    borderRadius: 10,
    borderWidth: 1,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
  },
  generateBtnDark: {
    backgroundColor: 'rgba(6,182,212,0.16)',
    borderColor: 'rgba(6,182,212,0.45)',
  },
  generateBtnLight: {
    backgroundColor: 'rgba(8,145,178,0.10)',
    borderColor: 'rgba(8,145,178,0.38)',
  },
  generateBtnText: {fontSize: 13.5, fontWeight: '700'},
  accentTextDark: {color: '#67E8F9'},
  accentTextLight: {color: '#0E7490'},
  coachingEmptyBox: {
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 14,
    gap: 6,
  },
  coachingEmptyTitle: {fontSize: 14, fontWeight: '600'},
  coachingThreeCol: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: 12,
  },
  coachingStack: {gap: 12},
  coachingCol: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 12,
    gap: 10,
  },
  coachingColWide: {flex: 1, minWidth: 0},
  coachingColHead: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
  },
  coachingColTitle: {fontSize: 13, fontWeight: '700'},
  coachingItem: {
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 10,
    gap: 6,
  },
  coachingItemHead: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 6,
  },
  metricBadge: {
    fontSize: 11,
    fontWeight: '700',
    fontVariant: ['tabular-nums'],
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: 5,
    overflow: 'hidden',
  },
  coachingDetail: {fontSize: 12.5, lineHeight: 18},
  recActions: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
    paddingTop: 2,
  },
  recActionBtn: {
    minHeight: 40,
    paddingHorizontal: 12,
    borderRadius: 8,
    borderWidth: 1,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
  },
  recSavedBtnDark: {
    backgroundColor: 'rgba(34,197,94,0.16)',
    borderColor: 'rgba(34,197,94,0.4)',
  },
  recSavedBtnLight: {
    backgroundColor: '#DCFCE7',
    borderColor: '#86EFAC',
  },
  recActionText: {fontSize: 12.5, fontWeight: '600'},
  listGap: {gap: 10},
  bucketRow: {gap: 4},
  skillRow: {gap: 4},
  bucketHead: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
  },
  rowTitle: {fontSize: 13.5, fontWeight: '600', flexShrink: 1},
  rowMetric: {fontSize: 12.5, fontWeight: '600', fontVariant: ['tabular-nums']},
  rowSub: {fontSize: 12, fontVariant: ['tabular-nums']},
  barTrack: {height: 8, borderRadius: 4, overflow: 'hidden'},
  barFill: {height: 8, borderRadius: 4},
  barTrackThin: {height: 6, borderRadius: 3, overflow: 'hidden'},
  barFillThin: {height: 6, borderRadius: 3},

  monoPill: {
    fontFamily: MONO_FONT,
    fontSize: 11.5,
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: 5,
    borderWidth: StyleSheet.hairlineWidth,
    overflow: 'hidden',
    flexShrink: 1,
  },
  dormantBox: {
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingTop: 10,
    gap: 8,
  },
  dormantToggle: {
    minHeight: 44,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
  },
  dormantLabel: {fontSize: 13, fontWeight: '600', flex: 1},
  pillWrap: {flexDirection: 'row', flexWrap: 'wrap', gap: 6},

  tableWrap: {gap: 0},
  tableHead: {
    paddingRight: 20,
    flexDirection: 'row',
    alignItems: 'center',
    paddingBottom: 8,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  thTool: {flex: 1, fontSize: 11.5, fontWeight: '600'},
  moreRows: {minHeight: 44, justifyContent: 'center', alignItems: 'center'},
  thNum: {width: 54, textAlign: 'right', fontSize: 11.5, fontWeight: '600'},
  tableRow: {
    paddingVertical: 10,
    borderBottomWidth: StyleSheet.hairlineWidth,
    gap: 4,
  },
  tableRowTop: {flexDirection: 'row', alignItems: 'center'},
  tdTool: {flex: 1, alignItems: 'flex-start', minWidth: 0, paddingRight: 8},
  tdNum: {width: 54, textAlign: 'right', fontSize: 12.5, fontVariant: ['tabular-nums']},
  errorSample: {fontSize: 11.5, fontFamily: MONO_FONT},

  frictionRow: {
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 12,
    gap: 6,
  },
  frictionHead: {flexDirection: 'row', alignItems: 'center', gap: 10},
  scoreBadge: {
    minWidth: 34,
    height: 28,
    borderRadius: 8,
    paddingHorizontal: 6,
    alignItems: 'center',
    justifyContent: 'center',
  },
  scoreText: {fontSize: 13, fontWeight: '700', fontVariant: ['tabular-nums']},
  frictionIdentity: {flex: 1, minWidth: 0, gap: 2},
  reasonPill: {
    fontSize: 11,
    paddingHorizontal: 7,
    paddingVertical: 2,
    borderRadius: 6,
    borderWidth: StyleSheet.hairlineWidth,
    overflow: 'hidden',
  },

  mutedEmpty: {fontSize: 13, lineHeight: 19},
  centerState: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    padding: 24,
    gap: 12,
  },
  notice: {padding: 16},
  stateTitle: {fontSize: 16, fontWeight: '700', textAlign: 'center'},
  stateBody: {fontSize: 13.5, lineHeight: 20, textAlign: 'center'},
  inlineWarn: {
    borderRadius: 10,
    borderWidth: 1,
    paddingHorizontal: 12,
    paddingVertical: 10,
  },
  inlineWarnText: {fontSize: 12.5, lineHeight: 18},
});
