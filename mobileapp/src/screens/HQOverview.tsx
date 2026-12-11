import React, { useEffect, useMemo, useState } from 'react';
import { StyleSheet, Text, TextInput, TouchableOpacity, View } from 'react-native';
import {
  canAlwaysAllowProposal,
  type HQOverviewItem,
  type HQProposal,
  type HQProposalAction,
  type HQWorkspace,
} from '../api/hqWorkspace';
import { BRAND, StatusColor, type Palette } from '../ui/theme';
import { relativePast, updatedAgo } from './hqZones';
import { isHeldMatter, recentChange, matterPreview } from './hqWorkspaceModel';
import { HQBriefCard } from './HQBriefCard';
import { SIcon } from '../ui/SettingsIcons';
import { HQWorkspaceStyles as s } from './hqWorkspaceStyles';

function proposalCategoryLabel(category: HQProposal['category'], zh: boolean): string {
  switch (category) {
    case 'neglect':
      return zh ? '待跟进' : 'Stalled';
    case 'momentum':
      return zh ? '顺势推进' : 'Next step';
    case 'hygiene':
      return zh ? '环境清理' : 'Hygiene';
    case 'autonomy_upgrade':
      return zh ? '升格授权' : 'Auto-allow';
    default:
      return String(category);
  }
}

export function HQOverview({
  data,
  pal,
  zh,
  wide,
  onMatter,
  onProposalAct,
  onOpenCalibration,
  busyProposalId,
  proposalError,
}: {
  data: HQWorkspace;
  pal: Palette;
  zh: boolean;
  wide?: boolean;
  onMatter: (id: string) => void;
  onProposalAct?: (
    proposal: HQProposal,
    action: HQProposalAction,
    reason?: string,
  ) => void | boolean | Promise<void | boolean>;
  onOpenCalibration?: () => void;
  busyProposalId?: string | null;
  proposalError?: string | null;
}) {
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const [reasonOpenIds, setReasonOpenIds] = useState<Set<string>>(new Set());
  const [dismissReasons, setDismissReasons] = useState<Record<string, string>>({});
  const t = (en: string, cn: string) => (zh ? cn : en);
  const proposals = useMemo(
    () => (Array.isArray(data.overview.proposals) ? data.overview.proposals : []),
    [data.overview.proposals],
  );
  // Prune stale dismiss reason drafts when proposals are removed or refreshed away.
  useEffect(() => {
    const liveIds = new Set(proposals.map(p => p.id));
    setDismissReasons(prev => {
      const keys = Object.keys(prev);
      if (keys.every(k => liveIds.has(k))) return prev;
      const next: Record<string, string> = {};
      for (const k of keys) {
        if (liveIds.has(k)) next[k] = prev[k];
      }
      return next;
    });
    setReasonOpenIds(prev => {
      if (prev.size === 0) return prev;
      let changed = false;
      const next = new Set<string>();
      for (const id of prev) {
        if (liveIds.has(id)) next.add(id);
        else changed = true;
      }
      return changed ? next : prev;
    });
  }, [proposals]);
  const matters = useMemo(
    () => new Map(data.matters.filter(m => !m.merged_into).map(m => [m.id, m])),
    [data.matters],
  );
  const groups = [
    {
      key: 'needs-input',
      title: t('Needs input · Blocking', '待你处理 · 阻塞待决'),
      items:
        data.overview.human_input ??
        data.overview.needs_input.filter(i => {
          const m = matters.get(i.matter_id);
          return !!m?.user_input && !m.user_input.answer_id;
        }),
      empty: t('No decisions waiting for you.', '暂时没有需要你决定的事。'),
    },
    {
      key: 'open',
      title: t('Following', '正在跟进'),
      items: data.overview.following,
      empty: t('No ongoing matters.', '暂无正在跟进的事项。'),
    },
    {
      key: 'awaiting-hq',
      title: t('HQ follow-up', '由 HQ 跟进'),
      items: data.overview.awaiting_hq ?? [],
      empty: t('No follow-up waiting.', '暂无待核对事项。'),
    },
  ].map(group => {
    const all = [...matters.values()].filter(m =>
      group.key === 'awaiting-hq'
        ? m.state === 'needs-input' &&
          (!m.user_input || !!m.user_input.answer_id)
        : group.key === 'needs-input'
        ? m.state === 'needs-input' && !!m.user_input && !m.user_input.answer_id
        : group.key === 'open'
        ? m.state === 'open' && !isHeldMatter(m, data.conversations)
        : m.state === group.key,
    );
    const preview: HQOverviewItem[] = group.items.filter(i => all.some(m => m.id === i.matter_id));
    const initial = preview.length ? preview : all.slice(0, 3).map(m => ({ matter_id: m.id }));
    const items = expanded.has(group.key)
      ? all.map(m => preview.find(i => i.matter_id === m.id) ?? { matter_id: m.id })
      : initial;
    return { ...group, all, items, previewCount: initial.length };
  });
  const blockingGroup = groups[0];
  const ongoingGroups = groups.slice(1);
  const onHoldAll = [...matters.values()].filter(m => isHeldMatter(m, data.conversations));
  const onHoldOpen = expanded.has('on-hold');
  const onHoldPreview = (data.overview.on_hold ?? []).filter(i =>
    onHoldAll.some(m => m.id === i.matter_id),
  );
  const onHoldItems: HQOverviewItem[] = onHoldOpen
    ? onHoldAll.map(
        m => onHoldPreview.find(i => i.matter_id === m.id) ?? { matter_id: m.id },
      )
    : [];
  const toggle = (key: string) =>
    setExpanded(prev => {
      const next = new Set(prev);
      next.has(key) ? next.delete(key) : next.add(key);
      return next;
    });
  const toggleReasonInput = (proposalId: string) =>
    setReasonOpenIds(prev => {
      const next = new Set(prev);
      next.has(proposalId) ? next.delete(proposalId) : next.add(proposalId);
      return next;
    });
  const handleDismissProposal = async (proposal: HQProposal) => {
    if (!onProposalAct || busyProposalId) return;
    const trimmedReason = (dismissReasons[proposal.id] ?? '').trim();
    try {
      const result = trimmedReason
        ? await onProposalAct(proposal, 'dismiss', trimmedReason)
        : await onProposalAct(proposal, 'dismiss');
      if (result === false) return;
    } catch {
      return;
    }
    setDismissReasons(prev => {
      if (!(proposal.id in prev)) return prev;
      const next = { ...prev };
      delete next[proposal.id];
      return next;
    });
    setReasonOpenIds(prev => {
      if (!prev.has(proposal.id)) return prev;
      const next = new Set(prev);
      next.delete(proposal.id);
      return next;
    });
  };
  const card = (item: HQOverviewItem, solo: boolean, compactStamp = false) => {
    const matter = matters.get(item.matter_id);
    if (!matter) return null;
    const assessment = matterPreview(matter.assessment ?? '');
    const byline =
      !assessment && item.preview?.at
        ? `${t('HQ update', 'HQ 进展')} · ${relativePast(
            item.preview.at,
            data.overview.generated_at,
            zh,
          )}`
        : matter.updated_at
        ? updatedAgo(matter.updated_at, data.overview.generated_at, zh)
        : undefined;
    return (
      <HQBriefCard
        key={matter.id}
        testID={`hq-matter-${matter.id}`}
        matter={matter}
        preview={item.preview?.body}
        pal={pal}
        zh={zh}
        wide={wide}
        solo={solo}
        compactStamp={compactStamp}
        conversations={data.conversations}
        byline={byline}
        onPress={() => onMatter(matter.id)}
      />
    );
  };
  const more = (group: (typeof groups)[number]) => {
    if (group.all.length <= group.previewCount) return null;
    const open = expanded.has(group.key);
    const label = open ? t('Show less', '收起') : t(
      `Show ${group.all.length - group.items.length} more`,
      `展开剩余 ${group.all.length - group.items.length} 项`,
    );
    return (
      <TouchableOpacity
        testID={`hq-overview-more-${group.key}`}
        accessibilityRole="button"
        accessibilityLabel={`${label} · ${group.title}`}
        accessibilityState={{ expanded: open }}
        onPress={() => toggle(group.key)}
        style={[styles.more, {backgroundColor: pal.surface, borderColor: pal.divider}]}
      >
        <View style={styles.moreText}>
          <Text style={[s.buttonText, {color: pal.fg, fontWeight: '600'}]}>{label}</Text>
          <Text style={[s.footnote, styles.moreCaption, {color: pal.fg2}]}>
            {t(`Showing ${group.items.length} of ${group.all.length} · ${group.title}`,
              `已显示 ${group.items.length} / ${group.all.length} 项 · ${group.title}`)}
          </Text>
        </View>
        <View style={open ? styles.up : undefined}>
          <SIcon name="chevronDown" size={22} color={BRAND} />
        </View>
      </TouchableOpacity>
    );
  };
  const renderGroup = (group: (typeof groups)[number]) => (
    <View key={group.key} testID={`hq-group-${group.key}`}>
      <View style={s.sectionHead}>
        <Text accessibilityRole="header" style={[s.sectionTitle, {color: pal.fg}]}>{group.title}</Text>
        <Text style={[s.count, {color: pal.fg2}]}>{group.items.length} / {group.all.length}</Text>
      </View>
      <View style={[styles.cards, wide && styles.currentGrid]}>
        {group.items.length === 0 && <Text style={[s.empty, {color: pal.fg2}]}>{group.empty}</Text>}
        {group.items.map(item => card(item, group.items.length === 1, group.key === 'needs-input'))}
      </View>
      {more(group)}
    </View>
  );
  return (
    <>
      {renderGroup(blockingGroup)}
      {proposals.length > 0 ? (
        <View testID="hq-proposals-section" style={styles.proposalsSection}>
          <View style={s.sectionHead}>
            <View style={styles.proposalTitleRow}>
              <Text accessibilityRole="header" style={[s.sectionTitle, {color: pal.fg}]}>
                {t('HQ Suggestions', 'HQ 建议')}
              </Text>
              <Text style={[s.count, {color: pal.fg2}]}>{proposals.length}</Text>
            </View>
            {onOpenCalibration && (
              <TouchableOpacity
                testID="hq-open-calibration"
                accessibilityRole="button"
                onPress={onOpenCalibration}
                style={styles.tuneLink}
              >
                <Text style={[styles.tuneLinkText, {color: BRAND}]}>
                  {t('Tune HQ', '调教 HQ')}
                </Text>
              </TouchableOpacity>
            )}
          </View>
          <Text style={[styles.proposalsSubtitle, {color: pal.fg2}]}>
            {t('Non-blocking · act when convenient', '非阻塞 · 方便时处理')}
          </Text>
          {!!proposalError && (
            <Text testID="hq-proposals-error" style={[styles.proposalError, {color: StatusColor.waiting}]}>
              {proposalError}
            </Text>
          )}
          <View style={[styles.cards, wide && styles.currentGrid]}>
            {proposals.map(proposal => {
              const busy = busyProposalId === proposal.id;
              const irreversible = proposal.reversibility === 'irreversible';
              const showAlways = canAlwaysAllowProposal(proposal);
              const reasonOpen = reasonOpenIds.has(proposal.id);
              const reasonDraft = dismissReasons[proposal.id] ?? '';
              return (
                <View
                  key={proposal.id}
                  testID={`hq-proposal-${proposal.id}`}
                  style={[
                    styles.proposalCard,
                    wide && proposals.length > 1 && styles.proposalCardWide,
                    {backgroundColor: pal.surface, borderColor: pal.divider},
                  ]}
                >
                  <View style={styles.proposalMeta}>
                    <View style={[styles.proposalPill, {borderColor: pal.divider, backgroundColor: pal.bg}]}>
                      <Text style={[styles.proposalPillText, {color: pal.fg2}]}>
                        {proposalCategoryLabel(proposal.category, zh)}
                      </Text>
                    </View>
                    <View style={[styles.proposalPill, {borderColor: pal.divider, backgroundColor: pal.bg}]}>
                      <Text style={[styles.proposalPillText, {color: pal.fg}]}>
                        {proposal.autonomy_level}
                      </Text>
                    </View>
                    {proposal.harm_tier === 'high' && (
                      <View
                        testID={`hq-proposal-harm-${proposal.id}`}
                        style={[
                          styles.proposalPill,
                          {borderColor: StatusColor.waiting, backgroundColor: pal.bg},
                        ]}
                      >
                        <Text style={[styles.proposalPillText, {color: StatusColor.waiting}]}>
                          {t('High impact', '高影响')}
                        </Text>
                      </View>
                    )}
                    <View
                      style={[
                        styles.proposalPill,
                        {
                          borderColor: irreversible ? StatusColor.waiting : pal.divider,
                          backgroundColor: pal.bg,
                        },
                      ]}
                    >
                      <Text
                        style={[
                          styles.proposalPillText,
                          {color: irreversible ? StatusColor.waiting : pal.fg2},
                        ]}
                      >
                        {irreversible ? t('Irreversible', '不可逆') : t('Reversible', '可逆')}
                      </Text>
                    </View>
                    {!!proposal.project && (
                      <View style={[styles.proposalPill, {borderColor: pal.divider, backgroundColor: pal.bg}]}>
                        <Text style={[styles.proposalPillText, {color: pal.fg2}]}>
                          {proposal.project}
                        </Text>
                      </View>
                    )}
                    {proposal.created_at > 0 && (
                      <Text style={[styles.proposalAge, {color: pal.fg2}]}>
                        {relativePast(proposal.created_at, data.overview.generated_at, zh)}
                      </Text>
                    )}
                  </View>
                  <Text style={[styles.proposalSummary, {color: pal.fg}]}>{proposal.summary}</Text>
                  {!!proposal.why_now && (
                    <Text style={[styles.proposalDetail, {color: pal.fg2}]}>
                      {t('Why now: ', '为何现在：')}
                      {proposal.why_now}
                    </Text>
                  )}
                  {!!proposal.proposed_action && (
                    <Text style={[styles.proposalDetail, {color: pal.fg2}]}>
                      {t('Action: ', '拟执行：')}
                      {proposal.proposed_action}
                    </Text>
                  )}
                  {reasonOpen && (
                    <TextInput
                      testID={`hq-proposal-reason-${proposal.id}`}
                      accessibilityLabel={t('Optional reason for dismissing', '可选的忽略原因')}
                      value={reasonDraft}
                      editable={!busy}
                      onChangeText={val =>
                        setDismissReasons(prev => ({ ...prev, [proposal.id]: val }))
                      }
                      placeholder={t(
                        'Optional reason for HQ calibration…',
                        '可选：写下忽略原因，帮助调教 HQ…',
                      )}
                      placeholderTextColor={pal.fg3}
                      returnKeyType="done"
                      style={[
                        styles.reasonInput,
                        {
                          color: pal.fg,
                          backgroundColor: pal.bg,
                          borderColor: pal.divider,
                        },
                      ]}
                    />
                  )}
                  <View style={styles.proposalActions}>
                    <TouchableOpacity
                      testID={`hq-proposal-act-${proposal.id}-approve`}
                      accessibilityRole="button"
                      disabled={busy}
                      onPress={() => onProposalAct?.(proposal, 'approve')}
                      style={[
                        styles.proposalBtn,
                        styles.proposalBtnPrimary,
                        {backgroundColor: BRAND, borderColor: BRAND},
                        busy && styles.proposalBtnDisabled,
                      ]}
                    >
                      <Text style={styles.proposalBtnPrimaryText}>{t('Approve', '批准')}</Text>
                    </TouchableOpacity>
                    <TouchableOpacity
                      testID={`hq-proposal-act-${proposal.id}-defer`}
                      accessibilityRole="button"
                      disabled={busy}
                      onPress={() => onProposalAct?.(proposal, 'defer')}
                      style={[
                        styles.proposalBtn,
                        {backgroundColor: pal.bg, borderColor: pal.divider},
                        busy && styles.proposalBtnDisabled,
                      ]}
                    >
                      <Text style={[styles.proposalBtnText, {color: pal.fg}]}>
                        {t('Snooze', '稍后再说')}
                      </Text>
                    </TouchableOpacity>
                    <TouchableOpacity
                      testID={`hq-proposal-act-${proposal.id}-dismiss`}
                      accessibilityRole="button"
                      disabled={busy}
                      onPress={() => {
                        void handleDismissProposal(proposal);
                      }}
                      style={[
                        styles.proposalBtn,
                        {backgroundColor: pal.bg, borderColor: pal.divider},
                        busy && styles.proposalBtnDisabled,
                      ]}
                    >
                      <Text style={[styles.proposalBtnText, {color: pal.fg2}]}>
                        {t('Dismiss', '忽略')}
                      </Text>
                    </TouchableOpacity>
                    {showAlways && (
                      <TouchableOpacity
                        testID={`hq-proposal-act-${proposal.id}-always`}
                        accessibilityRole="button"
                        disabled={busy}
                        onPress={() => onProposalAct?.(proposal, 'always')}
                        style={[
                          styles.proposalBtn,
                          {backgroundColor: pal.bg, borderColor: BRAND},
                          busy && styles.proposalBtnDisabled,
                        ]}
                      >
                        <Text style={[styles.proposalBtnText, {color: BRAND}]}>
                          {t('Always allow', '同类自动允许')}
                        </Text>
                      </TouchableOpacity>
                    )}
                    <TouchableOpacity
                      testID={`hq-proposal-reason-toggle-${proposal.id}`}
                      accessibilityRole="button"
                      accessibilityState={{ expanded: reasonOpen }}
                      disabled={busy}
                      onPress={() => toggleReasonInput(proposal.id)}
                      style={[
                        styles.reasonToggleBtn,
                        {
                          backgroundColor: reasonOpen ? pal.rowSelected : pal.surface,
                          borderColor: pal.divider,
                        },
                        busy && styles.proposalBtnDisabled,
                      ]}
                    >
                      <Text style={[styles.reasonToggleText, {color: pal.fg2}]}>
                        {reasonOpen ? t('Hide reason', '收起原因') : t('Add reason', '写原因')}
                      </Text>
                    </TouchableOpacity>
                  </View>
                </View>
              );
            })}
          </View>
        </View>
      ) : onOpenCalibration ? (
        <View
          testID="hq-proposals-tune-bar"
          style={[
            styles.tuneEmptyBar,
            {backgroundColor: pal.surface, borderColor: pal.divider},
          ]}
        >
          <View style={styles.tuneEmptyText}>
            <Text style={[styles.tuneEmptyTitle, {color: pal.fg}]}>
              {t('HQ Suggestions', 'HQ 建议')}
            </Text>
            <Text style={[styles.tuneEmptySub, {color: pal.fg2}]}>
              {t('All clear · adjust proactivity anytime', '暂无待处理建议 · 可随时调教主动度')}
            </Text>
          </View>
          <TouchableOpacity
            testID="hq-open-calibration"
            accessibilityRole="button"
            onPress={onOpenCalibration}
            style={styles.tuneLink}
          >
            <Text style={[styles.tuneLinkText, {color: BRAND}]}>
              {t('Tune HQ', '调教 HQ')}
            </Text>
          </TouchableOpacity>
        </View>
      ) : null}
      {ongoingGroups.map(renderGroup)}
      {onHoldAll.length > 0 && (
        <View key="on-hold">
          <TouchableOpacity
            testID="hq-overview-toggle-on-hold"
            accessibilityRole="button"
            accessibilityLabel={t(
              `On hold (${onHoldAll.length})`,
              `等待与暂缓 (${onHoldAll.length})`,
            )}
            accessibilityState={{ expanded: onHoldOpen }}
            onPress={() => toggle('on-hold')}
            style={[
              styles.more,
              { backgroundColor: pal.surface, borderColor: pal.divider },
            ]}
          >
            <View style={styles.moreText}>
              <Text style={[s.buttonText, { color: pal.fg, fontWeight: '600' }]}>
                {t('On hold', '等待与暂缓')}
              </Text>
              <Text style={[s.footnote, styles.moreCaption, { color: pal.fg2 }]}>
                {onHoldOpen
                  ? t(
                      `Showing all ${onHoldAll.length} paused or externally waiting matters`,
                      `已展开全部 ${onHoldAll.length} 项等待外部或暂缓事项`,
                    )
                  : t(
                      `${onHoldAll.length} paused or externally waiting · Tap to inspect`,
                      `${onHoldAll.length} 项等待外部或已暂缓 · 点击展开查看`,
                    )}
              </Text>
            </View>
            <View style={onHoldOpen ? styles.up : undefined}>
              <SIcon name="chevronDown" size={22} color={BRAND} />
            </View>
          </TouchableOpacity>
          {onHoldOpen && (
            <View style={[styles.cards, styles.onHoldCards, wide && styles.currentGrid]}>
              {onHoldItems.map(item => card(item, onHoldItems.length === 1))}
            </View>
          )}
        </View>
      )}
      <View style={s.sectionHead}>
        <Text
          accessibilityRole="header"
          style={[s.sectionTitle, { color: pal.fg }]}
        >
          {t('Last 24 hours', '最近 24 小时')}
        </Text>
      </View>
      <View style={[styles.cards, wide && styles.currentGrid]}>
        {data.overview.recent.length === 0 && (
          <Text style={[s.empty, { color: pal.fg2 }]}>
            {t('No recent changes.', '暂无新动态。')}
          </Text>
        )}
        {data.overview.recent.map(change => {
          const matter = matters.get(change.matter_id);
          return matter ? (
            <HQBriefCard
              key={change.seq}
              matter={matter}
              pal={pal}
              zh={zh}
              wide={wide}
              solo={data.overview.recent.length === 1}
              byline={`${recentChange(
                change.kind,
                change.state,
                zh,
              )} · ${relativePast(change.at, data.overview.generated_at, zh)}`}
              onPress={() => onMatter(matter.id)}
            />
          ) : null;
        })}
      </View>
      {data.overview.recent_total > data.overview.recent.length && (
        <Text style={[s.footnote, { color: pal.fg2 }]}>
          {t(
            `Latest ${data.overview.recent.length} of ${data.overview.recent_total} updated matters`,
            `最近 ${data.overview.recent.length} 项 · 共 ${data.overview.recent_total} 项有更新`,
          )}
        </Text>
      )}
    </>
  );
}
const styles = StyleSheet.create({
  cards: { gap: 10 },
  onHoldCards: { marginTop: 10 },
  currentGrid: { flexDirection: 'row', flexWrap: 'wrap', gap: 12 },
  proposalsSection: { marginBottom: 8 },
  proposalTitleRow: { flexDirection: 'row', alignItems: 'center', gap: 8, flexShrink: 1 },
  tuneLink: {
    minHeight: 44,
    paddingHorizontal: 8,
    justifyContent: 'center',
    alignItems: 'center',
  },
  tuneLinkText: { fontSize: 13, fontWeight: '600' },
  tuneEmptyBar: {
    marginTop: 14,
    marginBottom: 4,
    paddingVertical: 10,
    paddingHorizontal: 14,
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 12,
  },
  tuneEmptyText: { flex: 1, minWidth: 0, gap: 2 },
  tuneEmptyTitle: { fontSize: 14, fontWeight: '600' },
  tuneEmptySub: { fontSize: 12, lineHeight: 16 },
  proposalsSubtitle: { fontSize: 12, lineHeight: 16, marginTop: 0, marginBottom: 10 },
  proposalError: { fontSize: 12, lineHeight: 16, marginBottom: 8 },
  proposalCard: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 14,
    gap: 8,
  },
  proposalCardWide: { width: '48.8%' },
  proposalMeta: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: 6 },
  proposalPill: {
    paddingHorizontal: 8,
    paddingVertical: 2,
    borderRadius: 999,
    borderWidth: StyleSheet.hairlineWidth,
  },
  proposalPillText: { fontSize: 11, fontWeight: '600' },
  proposalAge: { fontSize: 11, marginLeft: 2 },
  proposalSummary: { fontSize: 15, lineHeight: 21, fontWeight: '600' },
  proposalDetail: { fontSize: 13, lineHeight: 18 },
  reasonInput: {
    minHeight: 44,
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    fontSize: 13,
  },
  proposalActions: { flexDirection: 'row', flexWrap: 'wrap', gap: 8, marginTop: 4 },
  proposalBtn: {
    minHeight: 44,
    paddingHorizontal: 12,
    paddingVertical: 10,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    justifyContent: 'center',
    alignItems: 'center',
  },
  proposalBtnPrimary: { borderWidth: 1 },
  proposalBtnDisabled: { opacity: 0.5 },
  proposalBtnText: { fontSize: 13, fontWeight: '600' },
  proposalBtnPrimaryText: { fontSize: 13, fontWeight: '600', color: '#FFFFFF' },
  reasonToggleBtn: {
    minHeight: 44,
    paddingHorizontal: 10,
    paddingVertical: 10,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    justifyContent: 'center',
    alignItems: 'center',
  },
  reasonToggleText: { fontSize: 12.5, fontWeight: '600' },
  more: {minHeight: 56, marginTop: 10, paddingVertical: 10, paddingHorizontal: 14, borderWidth: StyleSheet.hairlineWidth, borderRadius: 12, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 12},
  moreText: {flex: 1, gap: 3},
  moreCaption: {textAlign: 'left', marginTop: 0},
  up: {transform: [{rotate: '180deg'}]},
});
