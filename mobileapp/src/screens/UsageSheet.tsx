// UsageSheet — where the phone and iPad show usage, limits, and multi-agent comparison (MOBILE §17.2).
//
// Provider capacity, recorded output and session detail use distinct units.
// Amber remains the core's verdict; this view does not infer billing or freshness.

import React, {useEffect, useMemo, useRef, useState} from 'react';
import {Modal, ScrollView, StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import {SafeAreaProvider, SafeAreaView} from 'react-native-safe-area-context';
import Clipboard from '@react-native-clipboard/clipboard';
import {LoadingMark} from '../ui/LoadingMark';
import {UsageReport} from '../api/client';
import {Agent} from '../api/types';
import {AgentAvatar} from '../ui/AgentAvatar';
import {Lang} from '../i18n';
import {BRAND, Palette, ERRORED_COLOR} from '../ui/theme';
import {SizeClass} from '../ui/layout';
import {
  ACTIVITY_RAMP,
  ActivityMode,
  activityView,
  agentNames,
  buildAgentComparison,
  buildUsageView,
  compactTok,
  dayReadout,
  discoverUsageAgents,
  machineConditions,
  machineLines,
  machineOrphans,
  machineProcesses,
  MachineProcessSort,
  machineWarn,
  quotaResetCaption,
  quotaWindowLabel,
  scopeUsageReport,
  sessionCount,
  showQuotaLead,
  splitSessions,
  tightestWindow,
  tokensView,
  UsageAgentChoice,
} from './usageModel';
import {UsageAccounts} from './UsageAccounts';
import {UsageComparison} from './UsageComparison';
import {MachineIcon, machineKind} from '../ui/MachineIcon';
import {MODAL_ORIENTATIONS} from '../ui/modalOrientations';
import {type UsageFailure} from './usageFailure';
import {loadHiddenUsageAgents, saveHiddenUsageAgents} from '../storage/usagePrefs';

const hit = {top: 10, bottom: 10, left: 10, right: 10};

export function UsageSheet({
  visible,
  usage,
  agents = [],
  pal,
  lang,
  onClose,
  onDismiss,
  onOpenPane,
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
  onDismiss?: () => void;
  onOpenPane?: (paneId: string) => void;
}) {
  const zh = lang === 'zh';
  const t = (en: string, cn: string) => (zh ? cn : en);
  const nowSecs = Math.floor(Date.now() / 1000);

  // Persistent agent visibility + ephemeral focus chips.
  const [hiddenAgents, setHiddenAgents] = useState<string[]>([]);
  const [focusedAgents, setFocusedAgents] = useState<string[]>([]);
  const [pickerOpen, setPickerOpen] = useState(false);

  useEffect(() => {
    let mounted = true;
    loadHiddenUsageAgents().then(saved => {
      if (mounted && saved && saved.length > 0) {
        setHiddenAgents(saved);
      }
    });
    return () => {
      mounted = false;
    };
  }, []);

  const allChoices = useMemo(() => discoverUsageAgents(usage), [usage]);
  const hiddenSet = useMemo(() => new Set(hiddenAgents), [hiddenAgents]);
  const visibleChoices = useMemo(
    () => allChoices.filter(c => !hiddenSet.has(c.key)),
    [allChoices, hiddenSet],
  );
  const chipChoices = useMemo(() => {
    const withData = visibleChoices.filter(c => c.hasData);
    return withData.length > 0 ? withData : visibleChoices;
  }, [visibleChoices]);

  const activeFocus = useMemo(
    () => focusedAgents.filter(k => !hiddenSet.has(k) && allChoices.some(c => c.key === k)),
    [focusedAgents, hiddenSet, allChoices],
  );

  const allowedSet = useMemo<Set<string> | null>(() => {
    if (activeFocus.length > 0) {
      return new Set(activeFocus);
    }
    if (hiddenSet.size > 0 && allChoices.length > 0) {
      return new Set(visibleChoices.map(c => c.key));
    }
    return null;
  }, [activeFocus, hiddenSet, allChoices, visibleChoices]);

  const scopedUsage = useMemo(
    () => scopeUsageReport(usage, allowedSet, nowSecs),
    [usage, allowedSet, nowSecs],
  );

  const togglePersistentAgent = (key: string) => {
    setHiddenAgents(prev => {
      const s = new Set(prev);
      if (s.has(key)) {
        s.delete(key);
      } else {
        // Keep at least one agent visible so the user never empties the entire sheet accidentally.
        const remainingVisible = allChoices.filter(c => !s.has(c.key) && c.key !== key);
        if (remainingVisible.length === 0) return prev;
        s.add(key);
      }
      const next = Array.from(s);
      saveHiddenUsageAgents(next);
      return next;
    });
    setFocusedAgents(prev => prev.filter(x => x !== key));
  };

  const selectAllAgents = () => {
    setHiddenAgents([]);
    setFocusedAgents([]);
    saveHiddenUsageAgents([]);
  };

  const selectDataAgentsOnly = () => {
    const withoutData = allChoices.filter(c => !c.hasData).map(c => c.key);
    if (withoutData.length === allChoices.length) return;
    setHiddenAgents(withoutData);
    setFocusedAgents([]);
    saveHiddenUsageAgents(withoutData);
  };

  const toggleFocusChip = (key: string) => {
    setFocusedAgents(prev => {
      const clean = prev.filter(k => !hiddenSet.has(k));
      if (clean.includes(key)) {
        return clean.filter(k => k !== key);
      }
      return [...clean, key];
    });
  };

  const v = buildUsageView(scopedUsage);
  const names = agentNames(usage);
  const byPane = new Map(agents.map(a => [a.pane_id, a]));

  const tokens = tokensView(scopedUsage?.history, zh);
  const comparison = useMemo(() => buildAgentComparison(scopedUsage, nowSecs, zh), [scopedUsage, nowSecs, zh]);
  const [mode, setMode] = useState<ActivityMode>('day');
  const [picked, setPicked] = useState('');
  const [heatWidth, setHeatWidth] = useState(0);
  const maxWeeks = layout === 'regular' ? 44 : 26;
  const weeks = heatWidth > 0
    ? Math.max(12, Math.min(maxWeeks, Math.floor((heatWidth - 28 - 26 + 3) / 16)))
    : layout === 'regular' ? 44 : 20;
  const activity = activityView(scopedUsage?.history, zh, weeks, nowSecs);
  const dark = pal.bg !== '#F2F2F7';
  const ramp = dark ? ACTIVITY_RAMP.dark : ACTIVITY_RAMP.light;
  const todayKey = activity?.rows.flatMap(r => r.cells).find(c => c.today)?.date ?? '';
  const readout = dayReadout(scopedUsage?.history, picked || todayKey, zh);
  const tight = tightestWindow(scopedUsage, zh);
  const quotaLead = tight && showQuotaLead(v.windows);
  const tightReset = tight ? quotaResetCaption(tight.resetAt, tight.resetUnix, nowSecs, zh) : '';
  const mWarn = machineWarn(v.machine, zh);
  const {shown, rest, restTok} = splitSessions(v.sessions);
  const [procSort, setProcSort] = useState<MachineProcessSort>('rss');
  const [showAllProcs, setShowAllProcs] = useState(false);
  const [showIdleShells, setShowIdleShells] = useState(false);
  const [copiedPid, setCopiedPid] = useState<number | null>(null);
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => () => {
    if (copyTimerRef.current) clearTimeout(copyTimerRef.current);
  }, []);
  const copyOrphanCommand = (pid: number, command: string) => {
    Clipboard.setString(command);
    setCopiedPid(pid);
    if (copyTimerRef.current) clearTimeout(copyTimerRef.current);
    copyTimerRef.current = setTimeout(() => setCopiedPid(null), 1800);
  };
  const mLines = machineLines(v.machine, zh);
  const machineBanner = machineConditions(v.machine, zh);
  const procView = useMemo(
    () => machineProcesses(usage?.resource, agents, procSort, zh),
    [usage?.resource, agents, procSort, zh],
  );
  const orphanRows = useMemo(
    () => machineOrphans(usage?.resource?.orphans, zh),
    [usage?.resource?.orphans, zh],
  );
  const compactLimit = layout === 'compact' && !showAllProcs ? 3 : procView.activeRows.length;
  const visibleProcs = procView.activeRows.slice(0, compactLimit);
  const hiddenProcCount = Math.max(0, procView.activeRows.length - visibleProcs.length);
  const hasMachine =
    mLines.length > 0 ||
    procView.activeRows.length > 0 ||
    procView.idleShellRows.length > 0 ||
    orphanRows.length > 0;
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

  const agentOf = (paneId: string, label: string): Agent =>
    (paneId ? byPane.get(paneId) : undefined) ?? ({agent: label, icon: label} as Agent);
  const avatarFor = (key: string, display?: string): Agent => {
    const label = display || names[key] || key;
    for (const a of agents) if ((a.agent ?? '') === label) return {...a, icon: a.icon || key};
    return {agent: label, icon: key} as Agent;
  };

  const capabilityCaption = (c: UsageAgentChoice): string => {
    const caps: string[] = [];
    if (c.account === 'quota') caps.push(t('Quota', '订阅额度'));
    else if (c.account === 'balance') caps.push(t('Balance', '账户余额'));
    if (c.tokens) caps.push(t('Tokens & ctx', 'Token 与上下文'));
    if (caps.length === 0) caps.push(t('Status only', '仅会话状态'));
    return caps.join(' · ');
  };

  const showScopeBar = allChoices.length >= 2 || hiddenAgents.length > 0;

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
        <View style={[styles.head, {borderBottomColor: pal.divider}]}>
          <View style={styles.mid}>
            <Text style={[styles.title, {color: pal.fg}]}>{t('Usage', '用量')}</Text>
            {allowedSet ? (
              <Text style={[styles.sub, {color: pal.fg3}]} numberOfLines={1}>
                {t(
                  `Showing ${allowedSet.size} of ${allChoices.length} agents`,
                  `当前展示 ${allowedSet.size} / ${allChoices.length} 个 Agent`,
                )}
              </Text>
            ) : null}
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

          {/* Agent scope selector: quick multi-select filter chips + persistent visibility tray. */}
          {showScopeBar && (
            <View testID="usage-agent-filter" style={styles.scopeWrap}>
              <View style={styles.scopeBar}>
                <ScrollView
                  horizontal
                  showsHorizontalScrollIndicator={false}
                  contentContainerStyle={styles.scopeChips}>
                  <TouchableOpacity
                    testID="usage-agent-chip-all"
                    accessibilityRole="button"
                    accessibilityState={{selected: activeFocus.length === 0}}
                    accessibilityLabel={t('Show all enabled agents', '显示全部已启用 Agent')}
                    onPress={() => setFocusedAgents([])}
                    style={[
                      styles.scopeChip,
                      {borderColor: pal.divider, backgroundColor: pal.surface},
                      activeFocus.length === 0 && {backgroundColor: pal.rowSelected, borderColor: pal.fg3},
                    ]}>
                    <Text style={[styles.scopeChipText, {color: activeFocus.length === 0 ? pal.fg : pal.fg2}]}>
                      {t('All', '全部')}
                    </Text>
                  </TouchableOpacity>

                  {chipChoices.map(c => {
                    const selected = activeFocus.includes(c.key);
                    return (
                      <TouchableOpacity
                        key={c.key}
                        testID={`usage-agent-chip-${c.key}`}
                        accessibilityRole="button"
                        accessibilityState={{selected}}
                        accessibilityLabel={c.name}
                        onPress={() => toggleFocusChip(c.key)}
                        style={[
                          styles.scopeChip,
                          {borderColor: pal.divider, backgroundColor: pal.surface},
                          selected && {backgroundColor: pal.rowSelected, borderColor: pal.fg3},
                        ]}>
                        <AgentAvatar agent={avatarFor(c.key, c.name)} size={15} radius={4} bg={pal.raised} fg={pal.fg3} />
                        <Text style={[styles.scopeChipText, {color: selected ? pal.fg : pal.fg2}]} numberOfLines={1}>
                          {c.name}
                        </Text>
                        {c.tightestPct !== undefined ? (
                          <Text
                            style={[
                              styles.scopeChipMeta,
                              {color: c.tier ? ERRORED_COLOR : pal.fg3},
                            ]}>
                            {`${c.tightestPct}%`}
                          </Text>
                        ) : null}
                      </TouchableOpacity>
                    );
                  })}
                </ScrollView>

                <TouchableOpacity
                  testID="usage-agent-picker-toggle"
                  accessibilityRole="button"
                  accessibilityState={{expanded: pickerOpen}}
                  accessibilityLabel={t('Choose visible agents', '选择要展示的 Agent')}
                  onPress={() => setPickerOpen(x => !x)}
                  style={[
                    styles.manageBtn,
                    {borderColor: pal.divider, backgroundColor: pickerOpen ? pal.rowSelected : pal.surface},
                  ]}>
                  <Text style={[styles.manageBtnText, {color: pickerOpen ? pal.fg : BRAND}]}>
                    {hiddenAgents.length > 0
                      ? t(`Agents (${visibleChoices.length}/${allChoices.length})`, `筛选 (${visibleChoices.length}/${allChoices.length})`)
                      : t('Agents', '选择 Agent')}
                  </Text>
                </TouchableOpacity>
              </View>

              {pickerOpen && (
                <View
                  testID="usage-agent-picker-panel"
                  style={[styles.pickerCard, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                  <View style={styles.pickerHead}>
                    <Text style={[styles.pickerTitle, {color: pal.fg}]}>
                      {t('Displayed agents', '选择展示的 Agent')}
                    </Text>
                    <View style={styles.pickerActions}>
                      <TouchableOpacity
                        testID="usage-agent-select-active"
                        accessibilityRole="button"
                        accessibilityLabel={t('Select agents with usage data', '仅选有数据的 Agent')}
                        onPress={selectDataAgentsOnly}
                        hitSlop={hit}>
                        <Text style={[styles.pickerActionText, {color: BRAND}]}>
                          {t('Active only', '仅选有数据')}
                        </Text>
                      </TouchableOpacity>
                      <TouchableOpacity
                        testID="usage-agent-select-all"
                        accessibilityRole="button"
                        accessibilityLabel={t('Select all agents', '全选所有 Agent')}
                        onPress={selectAllAgents}
                        hitSlop={hit}>
                        <Text style={[styles.pickerActionText, {color: BRAND}]}>
                          {t('Select all', '全选')}
                        </Text>
                      </TouchableOpacity>
                    </View>
                  </View>
                  <Text style={[styles.pickerSub, {color: pal.fg3}]}>
                    {t(
                      'Saved on this device. Limits, token charts, comparison, and sessions follow your selection.',
                      '保存在当前设备；额度、图表、对比分析与会话列表会同步按所选 Agent 过滤。',
                    )}
                  </Text>
                  {allChoices.map(c => {
                    const checked = !hiddenSet.has(c.key);
                    return (
                      <TouchableOpacity
                        key={c.key}
                        testID={`usage-agent-toggle-${c.key}`}
                        accessibilityRole="checkbox"
                        accessibilityState={{checked}}
                        accessibilityLabel={c.name}
                        onPress={() => togglePersistentAgent(c.key)}
                        style={[styles.pickerRow, {borderTopColor: pal.divider}]}>
                        <View
                          style={[
                            styles.checkbox,
                            {borderColor: checked ? BRAND : pal.fg3, backgroundColor: checked ? BRAND : 'transparent'},
                          ]}>
                          {checked ? <Text style={styles.checkmark}>✓</Text> : null}
                        </View>
                        <AgentAvatar agent={avatarFor(c.key, c.name)} size={18} radius={5} bg={pal.raised} fg={pal.fg3} />
                        <View style={styles.pickerRowMid}>
                          <Text style={[styles.pickerName, {color: pal.fg}]} numberOfLines={1}>
                            {c.name}
                          </Text>
                          <Text style={[styles.pickerMeta, {color: pal.fg3}]} numberOfLines={1}>
                            {capabilityCaption(c)}
                          </Text>
                        </View>
                        {c.weekOut > 0 ? (
                          <Text style={[styles.pickerStat, {color: pal.fg2}]}>{compactTok(c.weekOut)}</Text>
                        ) : c.tightestPct !== undefined ? (
                          <Text style={[styles.pickerStat, {color: pal.fg2}]}>{`${c.tightestPct}%`}</Text>
                        ) : null}
                      </TouchableOpacity>
                    );
                  })}
                </View>
              )}
            </View>
          )}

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

          <UsageAccounts usage={scopedUsage} pal={pal} zh={zh} dark={dark} now={nowSecs} avatarFor={avatarFor} />

          {tokens ? (
            <>
              <Section pal={pal} text={t('Output tokens', '输出 Token')} />
              <Text style={[styles.note, {color: pal.fg3}]}>{t('Recorded conversations · local days', '已记录的对话 · 按当地日期')}</Text>
              {activity ? (
                <>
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
                                    accessibilityLabel={dayReadout(scopedUsage?.history, c.date, zh) || c.date}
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
                      <View style={styles.weekMonths}>
                        {activity.weekBars.map((b, i) =>
                          b.month ? (
                            <Text key={b.start} style={[styles.weekMonth, {left: `${(i / activity.weeks) * 100}%`, color: pal.fg3}]} numberOfLines={1}>
                              {b.month}
                            </Text>
                          ) : null,
                        )}
                      </View>
                      {activity.weekBars.length > 0 && (
                        <Text style={[styles.readout, {color: pal.fg2}]} numberOfLines={1}>
                          {(() => {
                            const top = activity.weekBars.reduce((a, b) => (b.out > a.out ? b : a));
                            const d = new Date(top.start + 'T12:00:00');
                            const when = zh ? `${d.getMonth() + 1}月${d.getDate()}日` : `${['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][d.getMonth()]} ${d.getDate()}`;
                            return t(`week of ${when} highest · ${compactTok(top.out)} · ringed = this week`, `${when}那周最高 · ${compactTok(top.out)} · 描边的是本周`);
                          })()}
                        </Text>
                      )}
                    </View>
                  )}
                  {mode === 'cum' && (
                    <View style={styles.heat} testID="usage-cumulative">
                      <View style={styles.cumBox}>
                        {activity.cumulative.map((val, i) => (
                          <View
                            key={i}
                            style={[styles.cumCol, {height: `${Math.max(2, Math.round(val * 100))}%`, backgroundColor: ramp[3]}]}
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
              <UsageComparison comparison={comparison} pal={pal} zh={zh} dark={dark} avatarFor={avatarFor} />
            </>
          ) : comparison && comparison.rows.length > 1 ? (
            <UsageComparison comparison={comparison} pal={pal} zh={zh} dark={dark} avatarFor={avatarFor} />
          ) : null}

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
                  onPress={() => setRestOpen(x => !x)}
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

          {hasMachine && (
            <>
              <Section pal={pal} text={t('Machine', '机器')} />
              {machineBanner && (
                <View
                  testID="usage-machine-summary"
                  style={[
                    styles.machineBanner,
                    {
                      borderColor: machineBanner.tone === 'plain' ? pal.divider : ERRORED_COLOR,
                      backgroundColor: machineBanner.tone === 'plain' ? pal.surface : AMBER_WASH,
                    },
                  ]}>
                  <Text
                    style={[
                      styles.machineBannerText,
                      {color: machineBanner.tone === 'plain' ? pal.fg2 : ERRORED_COLOR},
                    ]}>
                    {machineBanner.text}
                  </Text>
                </View>
              )}
              {mLines.map(m => {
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
                    {m.warn ? <Text style={[styles.glyph, {color: ERRORED_COLOR}]}>⚠</Text> : null}
                    <Text style={[styles.pct, {color: m.warn ? ERRORED_COLOR : pal.fg}]}>{m.value}</Text>
                  </View>
                );
              })}

              {(procView.activeRows.length > 0 || procView.idleShellRows.length > 0) && (
                <View style={styles.procBlock} testID="usage-machine-processes">
                  <View style={styles.procHead}>
                    <View style={styles.mid}>
                      <Text style={[styles.procTitle, {color: pal.fg2}]}>
                        {t('Session processes', '会话进程')}
                      </Text>
                      <Text style={[styles.procMeta, {color: pal.fg3}]}>
                        {t(
                          `Total ${procView.formattedTotalRSS} · CPU ${procView.totalCPU.toFixed(0)}%`,
                          `合计 ${procView.formattedTotalRSS} · CPU ${procView.totalCPU.toFixed(0)}%`,
                        )}
                      </Text>
                    </View>
                    <View style={styles.sortChips}>
                      {(['rss', 'cpu'] as const).map(key => {
                        const active = procSort === key;
                        return (
                          <TouchableOpacity
                            key={key}
                            testID={`usage-proc-sort-${key}`}
                            accessibilityRole="button"
                            accessibilityState={{selected: active}}
                            onPress={() => setProcSort(key)}
                            style={[
                              styles.sortChip,
                              {
                                borderColor: active ? BRAND : pal.divider,
                                backgroundColor: active ? BRAND : pal.surface,
                              },
                            ]}>
                            <Text style={[styles.sortChipText, {color: active ? '#FFF' : pal.fg2}]}>
                              {key === 'rss' ? t('Memory', '内存') : 'CPU'}
                            </Text>
                          </TouchableOpacity>
                        );
                      })}
                    </View>
                  </View>

                  {visibleProcs.map(row => {
                    const rowAvatar = agentOf(row.pane, row.agent || row.title);
                    const content = (
                      <>
                        <AgentAvatar agent={rowAvatar} size={20} radius={6} bg={pal.surface} fg={pal.fg3} />
                        <View style={styles.mid}>
                          <Text style={[styles.loc, {color: pal.fg}]} numberOfLines={1}>
                            {row.title}
                          </Text>
                          <Text style={[styles.sessionSub, {color: pal.fg3}]} numberOfLines={1}>
                            {row.subtitle}
                          </Text>
                          {row.procSummary ? (
                            <Text style={[styles.procDrilldown, {color: pal.fg3}]} numberOfLines={1}>
                              {row.procSummary}
                            </Text>
                          ) : null}
                        </View>
                        <View style={styles.procMetrics}>
                          <Text style={[styles.pct, {color: pal.fg}]}>{row.formattedRSS}</Text>
                          <Text style={[styles.procCpu, {color: pal.fg3}]}>{row.cpu.toFixed(0)}%</Text>
                        </View>
                      </>
                    );
                    if (onOpenPane) {
                      return (
                        <TouchableOpacity
                          key={row.pane}
                          testID={`usage-proc-${row.pane}`}
                          accessibilityRole="button"
                          onPress={() => onOpenPane(row.pane)}
                          style={[styles.procRow, {borderColor: pal.divider}]}>
                          {content}
                        </TouchableOpacity>
                      );
                    }
                    return (
                      <View
                        key={row.pane}
                        testID={`usage-proc-${row.pane}`}
                        style={[styles.procRow, {borderColor: pal.divider}]}>
                        {content}
                      </View>
                    );
                  })}

                  {layout === 'compact' && (hiddenProcCount > 0 || showAllProcs) && procView.activeRows.length > 3 && (
                    <TouchableOpacity
                      testID="usage-proc-toggle-all"
                      accessibilityRole="button"
                      accessibilityState={{expanded: showAllProcs}}
                      onPress={() => setShowAllProcs(x => !x)}
                      style={[styles.rest, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                      <Text style={[styles.restText, {color: pal.fg2}]}>
                        {showAllProcs
                          ? t('Show top 3', '收起为前 3 项')
                          : t(`Show all ${procView.activeRows.length} sessions`, `查看全部 ${procView.activeRows.length} 个会话`)}
                      </Text>
                      <Text style={[styles.restChevron, {color: pal.fg3}]}>{showAllProcs ? '⌃' : '⌄'}</Text>
                    </TouchableOpacity>
                  )}

                  {procView.idleShellRows.length > 0 && (
                    <>
                      <TouchableOpacity
                        testID="usage-proc-idle-toggle"
                        accessibilityRole="button"
                        accessibilityState={{expanded: showIdleShells}}
                        onPress={() => setShowIdleShells(x => !x)}
                        style={[styles.rest, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                        <Text style={[styles.restText, {color: pal.fg2}]}>
                          {showIdleShells
                            ? t('Hide idle shells', '收起空闲终端')
                            : t(
                                `${procView.idleShellRows.length} idle shell(s) (0 MB)`,
                                `${procView.idleShellRows.length} 个空闲终端（0 MB）`,
                              )}
                        </Text>
                        <Text style={[styles.restChevron, {color: pal.fg3}]}>{showIdleShells ? '⌃' : '⌄'}</Text>
                      </TouchableOpacity>
                      {showIdleShells && procView.idleShellRows.map(row => (
                        <View
                          key={row.pane}
                          testID={`usage-proc-idle-${row.pane}`}
                          style={[styles.procRow, {borderColor: pal.divider}]}>
                          <View style={styles.mid}>
                            <Text style={[styles.rowKey, {color: pal.fg2}]} numberOfLines={1}>
                              {row.title}
                            </Text>
                            <Text style={[styles.sessionSub, {color: pal.fg3}]} numberOfLines={1}>
                              {row.subtitle}
                            </Text>
                          </View>
                          <Text style={[styles.procCpu, {color: pal.fg3}]}>{row.formattedRSS}</Text>
                        </View>
                      ))}
                    </>
                  )}
                </View>
              )}

              {orphanRows.length > 0 && (
                <View style={styles.orphanBlock} testID="usage-machine-orphans">
                  <Text style={[styles.procTitle, {color: pal.fg2}]}>
                    {t(`Orphan processes (${orphanRows.length})`, `孤儿进程（${orphanRows.length}）`)}
                  </Text>
                  {orphanRows.map(o => {
                    const copied = copiedPid === o.pid;
                    return (
                      <View
                        key={o.pid}
                        testID={`usage-orphan-${o.pid}`}
                        style={[styles.orphanCard, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                        <View style={styles.orphanTop}>
                          <View style={styles.mid}>
                            <Text style={[styles.loc, {color: pal.fg}]} numberOfLines={1}>
                              {o.comm}
                            </Text>
                            <Text style={[styles.sessionSub, {color: pal.fg3}]}>
                              {`${o.kindLabel} · PID ${o.pid} · ${o.formattedRSS}`}
                            </Text>
                          </View>
                          <TouchableOpacity
                            testID={`usage-orphan-copy-${o.pid}`}
                            accessibilityRole="button"
                            accessibilityLabel={t(`Copy command ${o.command}`, `复制命令 ${o.command}`)}
                            onPress={() => copyOrphanCommand(o.pid, o.command)}
                            style={[
                              styles.copyChip,
                              {borderColor: copied ? BRAND : pal.divider, backgroundColor: pal.raised},
                            ]}>
                            <Text style={[styles.copyChipText, {color: copied ? BRAND : pal.fg}]}>
                              {copied ? t('Copied', '已复制') : t('Copy', '复制')}
                            </Text>
                          </TouchableOpacity>
                        </View>
                        <Text style={[styles.orphanDesc, {color: pal.fg2}]}>{o.description}</Text>
                        <Text selectable style={[styles.orphanCmd, {color: pal.fg, backgroundColor: pal.raised}]}>
                          {o.command}
                        </Text>
                      </View>
                    );
                  })}
                </View>
              )}
            </>
          )}

          {v.windows.length === 0 && v.sessions.length === 0 && !(scopedUsage?.limits?.balances?.length) && !tokens && !hasMachine && (
            <Text style={[styles.empty, {color: pal.fg3}]}>
              {allowedSet
                ? t(
                    'No usage or limits recorded for the selected agents yet.',
                    '所选 Agent 暂无已记录的用量或额度数据。',
                  )
                : t('No usage reported yet. It fills in as your agents run.', '还没有用量数据。agent 跑起来就会有。')}
            </Text>
          )}
        </ScrollView>}
      </SafeAreaView>
      </SafeAreaProvider>
    </Modal>
  );
}

function Section({pal, text}: {pal: Palette; text: string}) {
  return <Text style={[styles.section, {color: pal.fg3}]}>{text}</Text>;
}

const AMBER_WASH = 'rgba(245,158,11,0.07)';

const styles = StyleSheet.create({
  scopeWrap: {paddingTop: 10, gap: 8},
  scopeBar: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 14,
    gap: 8,
  },
  scopeChips: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingRight: 4,
  },
  scopeChip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    minHeight: 32,
    paddingHorizontal: 10,
    paddingVertical: 5,
    borderRadius: 16,
    borderWidth: StyleSheet.hairlineWidth,
  },
  scopeChipText: {fontSize: 12, fontWeight: '600'},
  scopeChipMeta: {fontSize: 11, fontWeight: '600', fontVariant: ['tabular-nums']},
  manageBtn: {
    minHeight: 32,
    justifyContent: 'center',
    paddingHorizontal: 10,
    paddingVertical: 5,
    borderRadius: 16,
    borderWidth: StyleSheet.hairlineWidth,
  },
  manageBtnText: {fontSize: 12, fontWeight: '600'},
  pickerCard: {
    marginHorizontal: 14,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 12,
    padding: 12,
    gap: 6,
  },
  pickerHead: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
  },
  pickerTitle: {fontSize: 13.5, fontWeight: '700'},
  pickerActions: {flexDirection: 'row', alignItems: 'center', gap: 12},
  pickerActionText: {fontSize: 12, fontWeight: '600'},
  pickerSub: {fontSize: 11.5, lineHeight: 16, marginBottom: 2},
  pickerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 9,
    minHeight: 42,
    paddingVertical: 6,
    borderTopWidth: StyleSheet.hairlineWidth,
  },
  checkbox: {
    width: 18,
    height: 18,
    borderRadius: 5,
    borderWidth: 1.5,
    alignItems: 'center',
    justifyContent: 'center',
  },
  checkmark: {color: '#FFFFFF', fontSize: 11, fontWeight: '800'},
  pickerRowMid: {flex: 1, minWidth: 0, gap: 1},
  pickerName: {fontSize: 13, fontWeight: '600'},
  pickerMeta: {fontSize: 11},
  pickerStat: {fontSize: 12, fontWeight: '600', fontVariant: ['tabular-nums']},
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
  rowKey: {flex: 1, fontSize: 13},
  pct: {fontSize: 13.5, fontWeight: '600', fontVariant: ['tabular-nums']},
  session: {flexDirection: 'row', alignItems: 'center', gap: 9, paddingHorizontal: 14, paddingVertical: 8},
  sessionSub: {fontSize: 11.5, marginTop: 2, fontVariant: ['tabular-nums']},
  glyph: {fontSize: 12, width: 13, textAlign: 'center'},
  machine: {flexDirection: 'row', alignItems: 'center', gap: 10, paddingHorizontal: 14, paddingVertical: 8},
  note: {fontSize: 11.5, paddingHorizontal: 14, paddingBottom: 6, lineHeight: 16},
  tokensHead: {flexDirection: 'row', alignItems: 'flex-end', gap: 18, paddingHorizontal: 14, paddingBottom: 6},
  tokensFig: {fontSize: 22, fontWeight: '700', letterSpacing: -0.3, fontVariant: ['tabular-nums']},
  tokensKey: {fontSize: 10.5, marginTop: 1},
  bars: {flexDirection: 'row', alignItems: 'flex-end', gap: 8, paddingHorizontal: 14, paddingTop: 4, paddingBottom: 6, height: 92, maxWidth: 520},
  barCol: {flex: 1, alignItems: 'center', gap: 3},
  barLabel: {fontSize: 9.5, fontVariant: ['tabular-nums']},
  barTrack: {height: 56, width: '100%', justifyContent: 'flex-end'},
  bar: {width: '100%', borderRadius: 2},
  barDay: {fontSize: 9.5},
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
  empty: {fontSize: 13, paddingHorizontal: 14, paddingTop: 24},
  machineBanner: {
    marginHorizontal: 14,
    marginBottom: 8,
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
  },
  machineBannerText: {fontSize: 12.5, fontWeight: '600', lineHeight: 17},
  procBlock: {paddingTop: 10},
  procHead: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 10,
    paddingHorizontal: 14,
    paddingBottom: 6,
  },
  procTitle: {fontSize: 12, fontWeight: '700'},
  procMeta: {fontSize: 11, marginTop: 2, fontVariant: ['tabular-nums']},
  sortChips: {flexDirection: 'row', alignItems: 'center', gap: 6},
  sortChip: {
    minHeight: 28,
    justifyContent: 'center',
    paddingHorizontal: 10,
    paddingVertical: 4,
    borderRadius: 14,
    borderWidth: StyleSheet.hairlineWidth,
  },
  sortChipText: {fontSize: 11.5, fontWeight: '600'},
  procRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 9,
    paddingHorizontal: 14,
    paddingVertical: 8,
    borderTopWidth: StyleSheet.hairlineWidth,
  },
  procDrilldown: {fontSize: 11, marginTop: 2, fontVariant: ['tabular-nums']},
  procMetrics: {alignItems: 'flex-end'},
  procCpu: {fontSize: 11, marginTop: 2, fontVariant: ['tabular-nums']},
  orphanBlock: {paddingHorizontal: 14, paddingTop: 12, gap: 8},
  orphanCard: {
    padding: 10,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    gap: 6,
  },
  orphanTop: {flexDirection: 'row', alignItems: 'center', gap: 8},
  orphanDesc: {fontSize: 12, lineHeight: 17},
  orphanCmd: {
    fontSize: 11.5,
    fontFamily: 'Menlo',
    paddingHorizontal: 8,
    paddingVertical: 6,
    borderRadius: 6,
  },
  copyChip: {
    minHeight: 30,
    justifyContent: 'center',
    paddingHorizontal: 10,
    paddingVertical: 4,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
  },
  copyChipText: {fontSize: 12, fontWeight: '600'},
});
