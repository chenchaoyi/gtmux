import React, { useMemo, useState } from 'react';
import {
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import type {
  HQAboutStats,
  HQCalibrationFeedbackItem,
  HQCalibrationOmissionRequest,
  HQCalibrationOverrideMode,
  HQCalibrationSnapshot,
  HQProposalHarmTier,
} from '../api/hqWorkspace';
import { BRAND, ERRORED_COLOR, Palette, StatusColor } from '../ui/theme';
import { LoadingMark } from '../ui/LoadingMark';
import { SIcon } from '../ui/SettingsIcons';
import { relativePast } from './hqZones';

const CANONICAL_CATEGORIES = [
  'neglect',
  'momentum',
  'hygiene',
  'autonomy_upgrade',
  'general',
];

const HARM_TIERS: HQProposalHarmTier[] = ['low', 'medium', 'high'];

const OVERRIDE_MODES: Array<{
  mode: HQCalibrationOverrideMode;
  en: string;
  zh: string;
}> = [
  { mode: 'auto', en: 'Auto', zh: '自动' },
  { mode: 'normal', en: 'Active', zh: '保持提醒' },
  { mode: 'quiet', en: 'Quiet', zh: '静音' },
];

function categoryLabel(about: string, zh: boolean): string {
  switch (about.trim().toLowerCase()) {
    case 'neglect':
      return zh ? '待跟进 (neglect)' : 'Stalled (neglect)';
    case 'momentum':
      return zh ? '顺势推进 (momentum)' : 'Next step (momentum)';
    case 'hygiene':
      return zh ? '环境清理 (hygiene)' : 'Hygiene (hygiene)';
    case 'autonomy_upgrade':
      return zh ? '升格授权 (autonomy)' : 'Auto-allow (autonomy)';
    case 'general':
      return zh ? '常规 (general)' : 'General (general)';
    default:
      return about;
  }
}

function categoryShortLabel(about: string, zh: boolean): string {
  switch (about.trim().toLowerCase()) {
    case 'neglect':
      return zh ? '待跟进' : 'Stalled';
    case 'momentum':
      return zh ? '顺势推进' : 'Next step';
    case 'hygiene':
      return zh ? '环境清理' : 'Hygiene';
    case 'autonomy_upgrade':
      return zh ? '升格授权' : 'Auto-allow';
    case 'general':
      return zh ? '常规' : 'General';
    default:
      return about;
  }
}

function effectiveModeDisplay(
  mode: HQAboutStats['effectiveMode'],
  pal: Palette,
  zh: boolean,
): { label: string; color: string; borderColor: string } {
  switch (mode) {
    case 'throttled':
      return {
        label: zh ? '自动降频' : 'Auto-throttled',
        color: StatusColor.waiting,
        borderColor: StatusColor.waiting,
      };
    case 'quiet':
      return {
        label: zh ? '已静音' : 'Quiet',
        color: pal.fg2,
        borderColor: pal.divider,
      };
    case 'l3_ready':
      return {
        label: zh ? '可提议自动允许' : 'L3 ready',
        color: StatusColor.idle,
        borderColor: StatusColor.idle,
      };
    default:
      return {
        label: zh ? '正常提醒' : 'Active',
        color: BRAND,
        borderColor: BRAND,
      };
  }
}

function currentOverrideMode(cat: HQAboutStats): HQCalibrationOverrideMode {
  if (cat.userOverride === 'normal') return 'normal';
  if (cat.userOverride === 'quiet') return 'quiet';
  return 'auto';
}

function outcomeDisplay(
  outcome: string | undefined,
  pal: Palette,
  zh: boolean,
): { label: string; color: string } {
  switch ((outcome ?? '').toLowerCase()) {
    case 'omission':
      return { label: zh ? '漏报' : 'Omission', color: StatusColor.waiting };
    case 'declined':
      return { label: zh ? '已忽略' : 'Dismissed', color: pal.fg2 };
    case 'taken':
      return { label: zh ? '已采纳' : 'Accepted', color: StatusColor.idle };
    case 'moot':
      return { label: zh ? '已过期' : 'Moot', color: pal.fg3 };
    default:
      return { label: zh ? '反馈' : 'Feedback', color: pal.fg2 };
  }
}

function harmLabel(tier: HQProposalHarmTier, zh: boolean): string {
  switch (tier) {
    case 'low':
      return zh ? '低' : 'Low';
    case 'high':
      return zh ? '高' : 'High';
    default:
      return zh ? '中' : 'Medium';
  }
}

export type HQCalibrationErrorKind =
  | 'unsupported'
  | 'unauthorized'
  | 'forbidden'
  | 'error';

export interface HQCalibrationSectionProps {
  snapshot: HQCalibrationSnapshot | null;
  loading?: boolean;
  error?: string | null;
  errorKind?: HQCalibrationErrorKind | null;
  nowSecs?: number;
  pal: Palette;
  zh: boolean;
  wide?: boolean;
  bottomInset?: number;
  busyCategory?: string | null;
  submittingOmission?: boolean;
  savingFeedbackId?: string | null;
  savedFeedbackIds?: Set<string>;
  onRefresh?: () => void;
  onOverride: (
    about: string,
    mode: HQCalibrationOverrideMode,
  ) => void | Promise<void>;
  onReportOmission: (req: HQCalibrationOmissionRequest) => void | Promise<void>;
  onSaveToKB?: (item: HQCalibrationFeedbackItem) => void | Promise<void>;
}

export function HQCalibrationSection({
  snapshot,
  loading = false,
  error,
  errorKind,
  nowSecs,
  pal,
  zh,
  wide = false,
  bottomInset = 0,
  busyCategory,
  submittingOmission = false,
  savingFeedbackId,
  savedFeedbackIds,
  onRefresh,
  onOverride,
  onReportOmission,
  onSaveToKB,
}: HQCalibrationSectionProps) {
  const t = (en: string, cn: string) => (zh ? cn : en);
  const [omissionOpen, setOmissionOpen] = useState(false);
  const [what, setWhat] = useState('');
  const [about, setAbout] = useState('neglect');
  const [harm, setHarm] = useState<HQProposalHarmTier>('medium');
  const [why, setWhy] = useState('');

  const availableCategories = useMemo(() => {
    const seen = new Set<string>();
    const list: string[] = [];
    for (const c of CANONICAL_CATEGORIES) {
      seen.add(c);
      list.push(c);
    }
    for (const st of snapshot?.categories ?? []) {
      const k = st.about.trim().toLowerCase();
      if (k && !seen.has(k)) {
        seen.add(k);
        list.push(k);
      }
    }
    return list;
  }, [snapshot?.categories]);

  const controlsDisabled =
    errorKind === 'unsupported' ||
    errorKind === 'unauthorized' ||
    errorKind === 'forbidden';

  const handleSubmitOmission = async () => {
    const trimmedWhat = what.trim();
    if (!trimmedWhat || submittingOmission || controlsDisabled) return;
    const trimmedWhy = why.trim();
    const payload: HQCalibrationOmissionRequest = {
      what: trimmedWhat,
      about,
      harm,
      ...(trimmedWhy ? { why: trimmedWhy } : {}),
    };
    try {
      await onReportOmission(payload);
      setWhat('');
      setWhy('');
      setOmissionOpen(false);
    } catch {
      // Caller owns error presentation; keep draft so user can retry.
    }
  };

  if (loading && !snapshot) {
    return (
      <View testID="hq-calibration-section" style={styles.loadState}>
        <LoadingMark color={pal.fg2} />
        <Text style={[styles.mutedText, { color: pal.fg2 }]}>
          {t('Loading HQ calibration…', '正在加载 HQ 调教数据…')}
        </Text>
      </View>
    );
  }

  if (!snapshot && controlsDisabled) {
    const stateTitle =
      errorKind === 'unsupported'
        ? t('HQ Calibration unavailable', '当前服务器暂不支持 HQ 调教')
        : errorKind === 'unauthorized'
        ? t('Pairing required', '需要重新配对')
        : t('Owner access required', '需要所有者权限');
    const stateBody =
      error ||
      (errorKind === 'unsupported'
        ? t(
            'Upgrade gtmux on the connected host to v1.0.255 or later to tune HQ proactivity and feedback.',
            '请将所连接主机上的 gtmux 升级到 v1.0.255 及以上，以使用 HQ 主动度调教与反馈校准。',
          )
        : errorKind === 'unauthorized'
        ? t(
            'Pairing is no longer accepted. Pair again in Settings to access HQ Calibration.',
            '配对凭据已失效，请前往「设置」重新配对后再使用 HQ 调教。',
          )
        : t(
            'HQ Calibration is only available on an owner connection.',
            'HQ 调教仅对所有者设备开放。',
          ));
    return (
      <View testID="hq-calibration-section" style={styles.loadState}>
        <View
          testID={
            errorKind === 'unsupported'
              ? 'hq-calibration-unsupported'
              : 'hq-calibration-auth-error'
          }
          style={[
            styles.stateCard,
            { backgroundColor: pal.surface, borderColor: pal.divider },
          ]}
        >
          <Text style={[styles.stateTitle, { color: pal.fg }]}>
            {stateTitle}
          </Text>
          <Text style={[styles.mutedText, { color: pal.fg2 }]}>
            {stateBody}
          </Text>
          {onRefresh && (
            <TouchableOpacity
              testID="hq-calibration-retry"
              accessibilityRole="button"
              onPress={onRefresh}
              style={[
                styles.retryBtn,
                styles.stateRetryBtn,
                { borderColor: pal.divider, backgroundColor: pal.bg },
              ]}
            >
              <Text style={[styles.retryText, { color: pal.fg }]}>
                {t('Retry', '重试')}
              </Text>
            </TouchableOpacity>
          )}
        </View>
      </View>
    );
  }

  if (!snapshot && error) {
    return (
      <View testID="hq-calibration-section" style={styles.loadState}>
        <View
          testID="hq-calibration-error"
          style={[
            styles.stateCard,
            { backgroundColor: pal.surface, borderColor: ERRORED_COLOR },
          ]}
        >
          <Text
            accessibilityRole="alert"
            style={[styles.stateTitle, { color: pal.fg }]}
          >
            {t('Could not load HQ calibration', '无法加载 HQ 调教数据')}
          </Text>
          <Text style={[styles.mutedText, { color: ERRORED_COLOR }]}>
            {error}
          </Text>
          {onRefresh && (
            <TouchableOpacity
              testID="hq-calibration-retry"
              accessibilityRole="button"
              onPress={onRefresh}
              style={[
                styles.retryBtn,
                styles.stateRetryBtn,
                { borderColor: pal.divider, backgroundColor: pal.bg },
              ]}
            >
              <Text style={[styles.retryText, { color: pal.fg }]}>
                {t('Retry', '重试')}
              </Text>
            </TouchableOpacity>
          )}
        </View>
      </View>
    );
  }

  const windowDays = snapshot?.window_days ?? 30;
  const tally = snapshot?.tally ?? {
    given: 0,
    taken: 0,
    declined: 0,
    moot: 0,
    open: 0,
    omissions: 0,
  };
  const categories = snapshot?.categories ?? [];
  const recentFeedback = snapshot?.recent_feedback ?? [];
  const clockNow = nowSecs ?? Math.floor(Date.now() / 1000);

  return (
    <ScrollView
      testID="hq-calibration-section"
      keyboardShouldPersistTaps="handled"
      contentContainerStyle={[
        styles.scrollContent,
        wide && styles.scrollContentWide,
        { paddingBottom: 40 + bottomInset },
      ]}
    >
      {!!error && (
        <View
          testID="hq-calibration-error"
          style={[
            styles.errorBox,
            { backgroundColor: pal.surface, borderColor: ERRORED_COLOR },
          ]}
        >
          <Text style={[styles.errorText, { color: ERRORED_COLOR }]}>{error}</Text>
          {onRefresh && (
            <TouchableOpacity
              testID="hq-calibration-retry"
              accessibilityRole="button"
              onPress={onRefresh}
              style={[styles.retryBtn, { borderColor: pal.divider, backgroundColor: pal.bg }]}
            >
              <Text style={[styles.retryText, { color: pal.fg }]}>
                {t('Retry', '重试')}
              </Text>
            </TouchableOpacity>
          )}
        </View>
      )}

      {/* 30-day calibration summary bar */}
      <View
        testID="hq-calibration-summary"
        style={[
          styles.summaryCard,
          { backgroundColor: pal.surface, borderColor: pal.divider },
        ]}
      >
        <View style={styles.summaryHead}>
          <Text style={[styles.sectionEyebrow, { color: pal.fg3 }]}>
            {t(`Last ${windowDays} days`, `近 ${windowDays} 天汇总`)}
          </Text>
          {onRefresh && (
            <TouchableOpacity
              testID="hq-calibration-refresh"
              accessibilityRole="button"
              onPress={onRefresh}
              style={styles.refreshBtn}
            >
              <Text style={[styles.refreshText, { color: BRAND }]}>
                {loading ? t('Refreshing…', '刷新中…') : t('Refresh', '刷新')}
              </Text>
            </TouchableOpacity>
          )}
        </View>
        <View style={styles.summaryGrid}>
          {[
            { key: 'given', label: t('Given', '已建议'), value: tally.given, color: pal.fg },
            { key: 'taken', label: t('Taken', '已采纳'), value: tally.taken, color: StatusColor.idle },
            { key: 'declined', label: t('Declined', '已忽略'), value: tally.declined, color: pal.fg2 },
            {
              key: 'omissions',
              label: t('Omissions', '漏报'),
              value: tally.omissions ?? 0,
              color: (tally.omissions ?? 0) > 0 ? StatusColor.waiting : pal.fg2,
            },
          ].map(metric => (
            <View
              key={metric.key}
              testID={`hq-calibration-stat-${metric.key}`}
              style={[
                styles.metricTile,
                { backgroundColor: pal.bg, borderColor: pal.divider },
              ]}
            >
              <Text style={[styles.metricValue, { color: metric.color }]}>
                {metric.value}
              </Text>
              <Text style={[styles.metricLabel, { color: pal.fg3 }]}>
                {metric.label}
              </Text>
            </View>
          ))}
        </View>
      </View>

      {/* Per-category proactivity controls */}
      <View style={styles.sectionBlock}>
        <Text style={[styles.sectionTitle, { color: pal.fg }]}>
          {t('Category proactivity', '分类主动度调教')}
        </Text>
        <Text style={[styles.sectionSub, { color: pal.fg2 }]}>
          {t(
            'Auto adapts from your approvals and dismissals. Override any category to stay Active or Quiet.',
            '自动模式会根据你的批准与忽略持续校准；也可随时为单个类别锁定提醒或静音。',
          )}
        </Text>
        <View style={[styles.catList, wide && styles.catGridWide]}>
          {categories.map(cat => {
            const decided = cat.taken + cat.declined;
            const rate =
              cat.hasRate || decided > 0
                ? Math.round(
                    (cat.takenRate !== undefined
                      ? cat.takenRate
                      : decided > 0
                      ? cat.taken / decided
                      : 0) * 100,
                  )
                : null;
            const modeBadge = effectiveModeDisplay(cat.effectiveMode, pal, zh);
            const selectedMode = currentOverrideMode(cat);
            const busy = busyCategory === cat.about || controlsDisabled;
            return (
              <View
                key={cat.about}
                testID={`hq-calibration-cat-${cat.about}`}
                style={[
                  styles.catCard,
                  wide && categories.length > 1 && styles.catCardWide,
                  { backgroundColor: pal.surface, borderColor: pal.divider },
                ]}
              >
                <View style={styles.catHeader}>
                  <View style={styles.catTitleWrap}>
                    <Text style={[styles.catTitle, { color: pal.fg }]} numberOfLines={1}>
                      {categoryLabel(cat.about, zh)}
                    </Text>
                    <Text style={[styles.catRatio, { color: pal.fg2 }]}>
                      {rate !== null
                        ? zh
                          ? `采纳率 ${rate}%（${cat.taken}/${decided}）`
                          : `Accepted ${rate}% (${cat.taken}/${decided})`
                        : t('No decided samples yet', '暂无反馈样本')}
                      {(cat.omissions ?? 0) > 0
                        ? zh
                          ? ` · 漏报 ${cat.omissions}`
                          : ` · ${cat.omissions} missed`
                        : ''}
                    </Text>
                  </View>
                  <View
                    testID={`hq-calibration-mode-${cat.about}`}
                    style={[
                      styles.modePill,
                      { backgroundColor: pal.bg, borderColor: modeBadge.borderColor },
                    ]}
                  >
                    <Text style={[styles.modePillText, { color: modeBadge.color }]}>
                      {modeBadge.label}
                    </Text>
                  </View>
                </View>

                {cat.throttleRecovered && (
                  <Text style={[styles.catHint, { color: StatusColor.waiting }]}>
                    {t(
                      'Recovered from auto-throttle after a reported omission.',
                      '因收到漏报反馈，已自动恢复监测。',
                    )}
                  </Text>
                )}

                <View
                  style={[
                    styles.segmentedRow,
                    { backgroundColor: pal.bg, borderColor: pal.divider },
                  ]}
                >
                  {OVERRIDE_MODES.map(opt => {
                    const active = selectedMode === opt.mode;
                    return (
                      <TouchableOpacity
                        key={opt.mode}
                        testID={`hq-calibration-override-${cat.about}-${opt.mode}`}
                        accessibilityRole="button"
                        accessibilityState={{ selected: active }}
                        disabled={busy}
                        onPress={() => onOverride(cat.about, opt.mode)}
                        style={[
                          styles.segmentBtn,
                          active && { backgroundColor: pal.fg },
                          busy && styles.btnDisabled,
                        ]}
                      >
                        <Text
                          style={[
                            styles.segmentBtnText,
                            { color: active ? pal.bg : pal.fg2 },
                          ]}
                        >
                          {zh ? opt.zh : opt.en}
                        </Text>
                      </TouchableOpacity>
                    );
                  })}
                </View>
              </View>
            );
          })}
        </View>
      </View>

      {/* Expandable Report HQ Omission form */}
      <View
        style={[
          styles.omissionCard,
          { backgroundColor: pal.surface, borderColor: pal.divider },
        ]}
      >
        <TouchableOpacity
          testID="hq-calibration-omission-toggle"
          accessibilityRole="button"
          accessibilityState={{ expanded: omissionOpen, disabled: controlsDisabled }}
          disabled={controlsDisabled}
          onPress={() => setOmissionOpen(o => !o)}
          style={[styles.omissionHead, controlsDisabled && styles.btnDisabled]}
        >
          <View style={styles.omissionHeadText}>
            <Text style={[styles.omissionTitle, { color: pal.fg }]}>
              {t('Report HQ Omission', '报告 HQ 漏报')}
            </Text>
            <Text style={[styles.omissionSub, { color: pal.fg2 }]}>
              {t(
                'Tell HQ when it stayed silent on something you had to catch yourself.',
                '当 HQ 遗漏重要问题导致你亲自介入时，记一笔以恢复监测灵敏度。',
              )}
            </Text>
          </View>
          <View style={omissionOpen ? styles.chevUp : undefined}>
            <SIcon name="chevronDown" size={18} color={BRAND} />
          </View>
        </TouchableOpacity>

        {omissionOpen && (
          <View
            testID="hq-calibration-omission-form"
            style={[styles.omissionBody, { borderTopColor: pal.divider }]}
          >
            <Text style={[styles.fieldLabel, { color: pal.fg2 }]}>
              {t('What did HQ miss?', 'HQ 漏报了什么？')}
            </Text>
            <TextInput
              testID="hq-calibration-omission-what"
              value={what}
              editable={!submittingOmission}
              onChangeText={setWhat}
              placeholder={t(
                'e.g. Deploy check failed for 2 hours without alert',
                '例如：部署检查失败 2 小时未提醒',
              )}
              placeholderTextColor={pal.fg3}
              style={[
                styles.textInput,
                { color: pal.fg, backgroundColor: pal.bg, borderColor: pal.divider },
              ]}
            />

            <Text style={[styles.fieldLabel, { color: pal.fg2 }]}>
              {t('Category', '所属类别')}
            </Text>
            <View style={styles.chipWrap}>
              {availableCategories.map(cat => {
                const active = about === cat;
                return (
                  <TouchableOpacity
                    key={cat}
                    testID={`hq-calibration-omission-about-${cat}`}
                    accessibilityRole="button"
                    accessibilityState={{ selected: active }}
                    disabled={submittingOmission}
                    onPress={() => setAbout(cat)}
                    style={[
                      styles.choiceChip,
                      {
                        backgroundColor: active ? pal.fg : pal.bg,
                        borderColor: active ? pal.fg : pal.divider,
                      },
                    ]}
                  >
                    <Text
                      style={[
                        styles.choiceChipText,
                        { color: active ? pal.bg : pal.fg2 },
                      ]}
                    >
                      {categoryShortLabel(cat, zh)}
                    </Text>
                  </TouchableOpacity>
                );
              })}
            </View>

            <Text style={[styles.fieldLabel, { color: pal.fg2 }]}>
              {t('Preventable impact', '可预防影响级别')}
            </Text>
            <View
              style={[
                styles.segmentedRow,
                { backgroundColor: pal.bg, borderColor: pal.divider },
              ]}
            >
              {HARM_TIERS.map(tier => {
                const active = harm === tier;
                return (
                  <TouchableOpacity
                    key={tier}
                    testID={`hq-calibration-omission-harm-${tier}`}
                    accessibilityRole="button"
                    accessibilityState={{ selected: active }}
                    disabled={submittingOmission}
                    onPress={() => setHarm(tier)}
                    style={[
                      styles.segmentBtn,
                      active && {
                        backgroundColor:
                          tier === 'high' ? StatusColor.waiting : pal.fg,
                      },
                    ]}
                  >
                    <Text
                      style={[
                        styles.segmentBtnText,
                        {
                          color: active
                            ? tier === 'high'
                              ? '#FFFFFF'
                              : pal.bg
                            : pal.fg2,
                        },
                      ]}
                    >
                      {harmLabel(tier, zh)}
                    </Text>
                  </TouchableOpacity>
                );
              })}
            </View>

            <Text style={[styles.fieldLabel, { color: pal.fg2 }]}>
              {t('Details (optional)', '补充说明（选填）')}
            </Text>
            <TextInput
              testID="hq-calibration-omission-why"
              value={why}
              editable={!submittingOmission}
              onChangeText={setWhy}
              placeholder={t(
                'Why should HQ catch this next time?',
                '希望 HQ 下次在什么条件下提醒？',
              )}
              placeholderTextColor={pal.fg3}
              style={[
                styles.textInput,
                { color: pal.fg, backgroundColor: pal.bg, borderColor: pal.divider },
              ]}
            />

            <TouchableOpacity
              testID="hq-calibration-omission-submit"
              accessibilityRole="button"
              disabled={!what.trim() || submittingOmission || controlsDisabled}
              onPress={() => {
                handleSubmitOmission().catch(() => {});
              }}
              style={[
                styles.submitBtn,
                { backgroundColor: BRAND },
                (!what.trim() || submittingOmission || controlsDisabled) && styles.btnDisabled,
              ]}
            >
              <Text style={styles.submitBtnText}>
                {submittingOmission
                  ? t('Submitting…', '提交中…')
                  : t('Record omission', '提交漏报反馈')}
              </Text>
            </TouchableOpacity>
          </View>
        )}
      </View>

      {/* Recent feedback list with one-tap Save to KB */}
      <View style={styles.sectionBlock}>
        <Text style={[styles.sectionTitle, { color: pal.fg }]}>
          {t('Recent feedback', '近期反馈')}
        </Text>
        {recentFeedback.length === 0 ? (
          <View
            style={[
              styles.emptyCard,
              { backgroundColor: pal.surface, borderColor: pal.divider },
            ]}
          >
            <Text style={[styles.mutedText, { color: pal.fg2 }]}>
              {t(
                'No recent feedback yet. Dismissals with a reason and reported omissions appear here.',
                '暂无近期反馈。带原因的忽略与漏报记录会显示在这里。',
              )}
            </Text>
          </View>
        ) : (
          <View style={styles.feedbackList}>
            {recentFeedback.map(item => {
              const badge = outcomeDisplay(item.outcome, pal, zh);
              const note = (item.words || item.why || '').trim();
              const isSaved = savedFeedbackIds?.has(item.id) ?? false;
              const isSaving = savingFeedbackId === item.id;
              const stamp = item.markedAt || item.at;
              return (
                <View
                  key={item.id}
                  testID={`hq-calibration-feedback-${item.id}`}
                  style={[
                    styles.feedbackCard,
                    { backgroundColor: pal.surface, borderColor: pal.divider },
                  ]}
                >
                  <View style={styles.feedbackMeta}>
                    <View
                      style={[
                        styles.metaPill,
                        { backgroundColor: pal.bg, borderColor: pal.divider },
                      ]}
                    >
                      <Text style={[styles.metaPillText, { color: badge.color }]}>
                        {badge.label}
                      </Text>
                    </View>
                    {!!item.about && (
                      <View
                        style={[
                          styles.metaPill,
                          { backgroundColor: pal.bg, borderColor: pal.divider },
                        ]}
                      >
                        <Text style={[styles.metaPillText, { color: pal.fg2 }]}>
                          {categoryShortLabel(item.about, zh)}
                        </Text>
                      </View>
                    )}
                    {item.harmTier === 'high' && (
                      <View
                        style={[
                          styles.metaPill,
                          { backgroundColor: pal.bg, borderColor: StatusColor.waiting },
                        ]}
                      >
                        <Text style={[styles.metaPillText, { color: StatusColor.waiting }]}>
                          {t('High impact', '高影响')}
                        </Text>
                      </View>
                    )}
                    {stamp > 0 && (
                      <Text style={[styles.feedbackAge, { color: pal.fg3 }]}>
                        {relativePast(stamp, clockNow, zh)}
                      </Text>
                    )}
                  </View>
                  <Text style={[styles.feedbackWhat, { color: pal.fg }]}>
                    {item.what}
                  </Text>
                  {!!note && (
                    <Text style={[styles.feedbackNote, { color: pal.fg2 }]}>
                      {note}
                    </Text>
                  )}
                  {onSaveToKB && (
                    <View style={styles.feedbackActions}>
                      <TouchableOpacity
                        testID={`hq-calibration-save-kb-${item.id}`}
                        accessibilityRole="button"
                        disabled={isSaved || isSaving || controlsDisabled}
                        onPress={() => onSaveToKB(item)}
                        style={[
                          styles.saveKbBtn,
                          {
                            backgroundColor: pal.bg,
                            borderColor: isSaved ? pal.divider : BRAND,
                          },
                          (isSaved || isSaving || controlsDisabled) && styles.btnDisabled,
                        ]}
                      >
                        <Text
                          style={[
                            styles.saveKbText,
                            { color: isSaved ? pal.fg3 : BRAND },
                          ]}
                        >
                          {isSaved
                            ? t('Saved to KB', '已沉淀为规则')
                            : isSaving
                            ? t('Saving…', '保存中…')
                            : t('Save to KB', '沉淀为规则')}
                        </Text>
                      </TouchableOpacity>
                    </View>
                  )}
                </View>
              );
            })}
          </View>
        )}
      </View>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  loadState: {
    flex: 1,
    padding: 24,
    alignItems: 'center',
    justifyContent: 'center',
    gap: 12,
  },
  stateCard: {
    width: '100%',
    maxWidth: 460,
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 16,
    gap: 10,
  },
  stateTitle: { fontSize: 16, fontWeight: '700' },
  stateRetryBtn: { alignSelf: 'flex-start', marginTop: 4 },
  scrollContent: {
    padding: 16,
    paddingBottom: 40,
    gap: 16,
  },
  scrollContentWide: {
    maxWidth: 920,
    width: '100%',
    alignSelf: 'center',
    paddingHorizontal: 20,
  },
  errorBox: {
    borderWidth: 1,
    borderRadius: 12,
    padding: 12,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 12,
  },
  errorText: { fontSize: 13, lineHeight: 18, flex: 1 },
  retryBtn: {
    minHeight: 44,
    paddingHorizontal: 14,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    justifyContent: 'center',
    alignItems: 'center',
  },
  retryText: { fontSize: 13, fontWeight: '600' },
  summaryCard: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 14,
    gap: 12,
  },
  summaryHead: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
  },
  sectionEyebrow: {
    fontSize: 11,
    fontWeight: '700',
    letterSpacing: 0.5,
    textTransform: 'uppercase',
  },
  refreshBtn: {
    minHeight: 44,
    paddingHorizontal: 8,
    marginVertical: -10,
    justifyContent: 'center',
    alignItems: 'center',
  },
  refreshText: { fontSize: 13, fontWeight: '600' },
  summaryGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
  },
  metricTile: {
    flexGrow: 1,
    flexBasis: '22%',
    minWidth: 72,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    paddingVertical: 10,
    paddingHorizontal: 10,
    alignItems: 'center',
    gap: 2,
  },
  metricValue: {
    fontSize: 18,
    fontWeight: '700',
    fontVariant: ['tabular-nums'],
  },
  metricLabel: { fontSize: 11.5, fontWeight: '500' },
  sectionBlock: { gap: 8 },
  sectionTitle: { fontSize: 16, fontWeight: '700' },
  sectionSub: { fontSize: 12.5, lineHeight: 18 },
  catList: { gap: 10, marginTop: 4 },
  catGridWide: { flexDirection: 'row', flexWrap: 'wrap', gap: 12 },
  catCard: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 14,
    gap: 10,
  },
  catCardWide: { width: '48.8%' },
  catHeader: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    justifyContent: 'space-between',
    gap: 8,
  },
  catTitleWrap: { flex: 1, gap: 2 },
  catTitle: { fontSize: 14.5, fontWeight: '600' },
  catRatio: { fontSize: 12, lineHeight: 16, fontVariant: ['tabular-nums'] },
  modePill: {
    paddingHorizontal: 8,
    paddingVertical: 3,
    borderRadius: 999,
    borderWidth: StyleSheet.hairlineWidth,
  },
  modePillText: { fontSize: 11, fontWeight: '600' },
  catHint: { fontSize: 12, lineHeight: 16 },
  segmentedRow: {
    flexDirection: 'row',
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 3,
    gap: 4,
  },
  segmentBtn: {
    flex: 1,
    minHeight: 44,
    borderRadius: 8,
    justifyContent: 'center',
    alignItems: 'center',
    paddingHorizontal: 8,
  },
  segmentBtnText: { fontSize: 13, fontWeight: '600' },
  btnDisabled: { opacity: 0.5 },
  omissionCard: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    overflow: 'hidden',
  },
  omissionHead: {
    minHeight: 56,
    paddingHorizontal: 14,
    paddingVertical: 12,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 12,
  },
  omissionHeadText: { flex: 1, gap: 2 },
  omissionTitle: { fontSize: 15, fontWeight: '600' },
  omissionSub: { fontSize: 12, lineHeight: 17 },
  chevUp: { transform: [{ rotate: '180deg' }] },
  omissionBody: {
    borderTopWidth: StyleSheet.hairlineWidth,
    padding: 14,
    gap: 10,
  },
  fieldLabel: { fontSize: 12, fontWeight: '600' },
  textInput: {
    minHeight: 44,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 10,
    paddingHorizontal: 12,
    paddingVertical: 10,
    fontSize: 14,
  },
  chipWrap: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
  },
  choiceChip: {
    minHeight: 44,
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    justifyContent: 'center',
    alignItems: 'center',
  },
  choiceChipText: { fontSize: 13, fontWeight: '600' },
  submitBtn: {
    minHeight: 44,
    borderRadius: 10,
    paddingHorizontal: 16,
    paddingVertical: 10,
    justifyContent: 'center',
    alignItems: 'center',
    marginTop: 4,
  },
  submitBtnText: { fontSize: 14, fontWeight: '600', color: '#FFFFFF' },
  emptyCard: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 16,
  },
  mutedText: { fontSize: 13, lineHeight: 19 },
  feedbackList: { gap: 10 },
  feedbackCard: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 14,
    gap: 8,
  },
  feedbackMeta: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: 6,
  },
  metaPill: {
    paddingHorizontal: 8,
    paddingVertical: 2,
    borderRadius: 999,
    borderWidth: StyleSheet.hairlineWidth,
  },
  metaPillText: { fontSize: 11, fontWeight: '600' },
  feedbackAge: { fontSize: 11, marginLeft: 2 },
  feedbackWhat: { fontSize: 14, lineHeight: 20, fontWeight: '600' },
  feedbackNote: { fontSize: 13, lineHeight: 18 },
  feedbackActions: { flexDirection: 'row', justifyContent: 'flex-start', marginTop: 2 },
  saveKbBtn: {
    minHeight: 44,
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    justifyContent: 'center',
    alignItems: 'center',
  },
  saveKbText: { fontSize: 13, fontWeight: '600' },
});
