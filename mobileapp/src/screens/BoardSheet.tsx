// BoardSheet — executive Situation Board sheet with structured live-fleet posture,
// inline decision actions, chronological handoff timeline, Raw Markdown toggle,
// and graceful outline fallback for older servers.

import React, {useDeferredValue, useEffect, useMemo, useRef, useState} from 'react';
import {
  Modal,
  Platform,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
  useWindowDimensions,
} from 'react-native';
import {useSafeAreaInsets} from 'react-native-safe-area-context';
import {
  BoardDecision,
  BoardPaneItem,
  HQBoard,
  normalizeBoardStructured,
} from '../api/client';
import {Agent} from '../api/types';
import {useModalEscape} from '../keys/useModalEscape';
import {darkCodeBackground} from '../ui/codeReading';
import {DisclosureChevron} from '../ui/DisclosureChevron';
import {buildBoardRefreshPrompt} from '../ui/hqPrompt';
import {CheckIcon, ReloadIcon, SearchIcon} from '../ui/Icons';
import {READING_WIDTH} from '../ui/layout';
import {LoadingMark} from '../ui/LoadingMark';
import {MarkdownView, MdColors} from '../ui/MarkdownView';
import {MODAL_ORIENTATIONS} from '../ui/modalOrientations';
import {readingColors} from '../ui/ReadingPalette';
import {SIcon} from '../ui/SettingsIcons';
import {ERRORED_COLOR, MONO_FONT, Palette, StatusColor} from '../ui/theme';
import {
  BoardFilter,
  decisionToAskItem,
  extractBoardLivePanes,
  filterBoardLivePanes,
  filterBoardOutline,
  filterStructuredBoard,
  formatBoardAgeSec,
  partitionBoardPanes,
} from './boardModel';
import {
  AskItem,
  askItems,
  boardOutline,
  BoardSection,
  findAsk,
  parseBoardSections,
  sectionCount,
} from './boardSections';

const hit = {top: 8, bottom: 8, left: 8, right: 8};
const chipHit = {top: 4, bottom: 4, left: 4, right: 4};

interface SemanticTones {
  dangerBg: string;
  dangerBorder: string;
  dangerFg: string;
  dangerFill: string;
  dangerOnFill: string;
  warnBg: string;
  warnBorder: string;
  warnFg: string;
  activeBg: string;
  activeBorder: string;
  activeFg: string;
  okBg: string;
  okBorder: string;
  okFg: string;
  chipBg: string;
  chipFg: string;
}

/**
 * WCAG AA semantic colors (>= 4.5:1 text contrast on both light and dark surfaces).
 */
export function boardSemanticTones(pal: Palette): SemanticTones {
  const dark = darkCodeBackground(pal.bg);
  if (dark) {
    return {
      dangerBg: '#2A1618',
      dangerBorder: 'rgba(248,113,113,0.42)',
      dangerFg: '#FCA5A5',
      dangerFill: '#DC2626',
      dangerOnFill: '#FFFFFF',
      warnBg: '#282012',
      warnBorder: 'rgba(251,191,36,0.40)',
      warnFg: '#FCD34D',
      activeBg: '#10242A',
      activeBorder: 'rgba(34,211,238,0.38)',
      activeFg: '#67E8F9',
      okBg: '#11251A',
      okBorder: 'rgba(74,222,128,0.36)',
      okFg: '#86EFAC',
      chipBg: pal.raised,
      chipFg: pal.fg2,
    };
  }
  return {
    dangerBg: '#FEF2F2',
    dangerBorder: '#FCA5A5',
    dangerFg: '#B91C1C',
    dangerFill: '#B91C1C',
    dangerOnFill: '#FFFFFF',
    warnBg: '#FFFBEB',
    warnBorder: '#F59E0B',
    warnFg: '#92400E',
    activeBg: '#ECFEFF',
    activeBorder: '#67E8F9',
    activeFg: '#0E7490',
    okBg: '#F0FDF4',
    okBorder: '#86EFAC',
    okFg: '#166534',
    chipBg: '#E8E8ED',
    chipFg: '#3A3A44',
  };
}

export function boardMdColors(pal: Palette): MdColors {
  return {
    text: pal.fg,
    dim: pal.fg2,
    code: pal.fg,
    codeBg: pal.surface,
    border: pal.divider,
    link: readingColors(pal).link,
  };
}

function paneDotColor(pane: BoardPaneItem): string {
  if (pane.live_error || pane.live_status === 'errored') return ERRORED_COLOR;
  if (pane.category === 'attention' || pane.live_status === 'waiting') return StatusColor.waiting;
  if (pane.category === 'active' || pane.live_status === 'working') return StatusColor.working;
  if (pane.category === 'supervisor') return StatusColor.working;
  if (pane.category === 'idle' || pane.live_status === 'idle') return StatusColor.idle;
  return StatusColor.running;
}

function untrackedDotColor(status?: string): string {
  if (status === 'waiting') return StatusColor.waiting;
  if (status === 'working') return StatusColor.working;
  if (status === 'idle') return StatusColor.idle;
  return StatusColor.running;
}

export interface BoardSheetProps {
  visible: boolean;
  /** Optional full HQBoard payload (structured + raw text). */
  board?: HQBoard | null;
  /** Pre-parsed markdown outline sections (legacy fallback when structured is absent). */
  sections: BoardSection[];
  /** Already-formatted age of the board, e.g. "50m ago". */
  age: string;
  /** True while the initial board read is still in flight. */
  loading?: boolean;
  /** True when the last board read failed. */
  error?: boolean;
  pal: Palette;
  zh: boolean;
  onClose: () => void;
  /** Optional iOS modal onDismiss hook so deferred navigation runs cleanly after dismissal. */
  onDismiss?: () => void;
  /**
   * Decision handoff: either accept HQ's recommendation (`accept`) or compose a custom
   * reply in the HQ console (`compose`). Absent, decision cards are read-only.
   */
  onTell?: (item: AskItem, mode: 'accept' | 'compose') => void;
  /** Optional HQ prompt handoff (e.g. "Ask HQ to update board"). */
  onAskHQ?: (prompt: string) => void;
  /** Optional live agents list to resolve status dots and live pane jump targets. */
  agents?: Agent[];
  /** Jump directly from a board pane reference to its session. */
  onOpenPane?: (paneId: string) => void;
  /** Optional refresh callback for pull-to-refresh, header refresh, and error Retry. */
  onRefresh?: () => void;
  refreshing?: boolean;
  /** Optional in-app file & localhost dev server preview handlers. */
  openFile?: (reference: string) => void;
  openPreview?: (url: string) => void;
}

export function BoardSheet({
  visible,
  board,
  sections,
  age,
  loading = false,
  error = false,
  pal,
  zh,
  onClose,
  onDismiss,
  onTell,
  onAskHQ,
  agents,
  onOpenPane,
  onRefresh,
  refreshing = false,
  openFile,
  openPreview,
}: BoardSheetProps) {
  const t = (en: string, cn: string) => (zh ? cn : en);
  const insets = useSafeAreaInsets();
  const {width: windowWidth} = useWindowDimensions();
  const [containerWidth, setContainerWidth] = useState(0);
  const effectiveWidth = containerWidth > 0 ? containerWidth : windowWidth;
  const wide = effectiveWidth >= READING_WIDTH + 48;
  const kpiTwoCol = effectiveWidth < 520;
  useModalEscape(visible, onClose);

  const structured = useMemo(
    () => (board?.structured ? normalizeBoardStructured(board.structured) ?? null : null),
    [board?.structured],
  );
  const rawText = board?.text ?? '';
  const hasStructured = Boolean(structured);

  const [mode, setMode] = useState<'briefing' | 'raw'>('briefing');
  const [filter, setFilter] = useState<BoardFilter>('all');
  const [query, setQuery] = useState('');
  const deferredQuery = useDeferredValue(query);

  // Legacy outline expansion state.
  const [open, setOpen] = useState<Set<string>>(new Set());
  const [searchToggled, setSearchToggled] = useState<Set<string>>(new Set());

  // Structured executive expansion states.
  const [expandedPanes, setExpandedPanes] = useState<Set<string>>(new Set());
  const [searchPaneToggled, setSearchPaneToggled] = useState<Set<string>>(new Set());
  const [openHandoffGroups, setOpenHandoffGroups] = useState<Set<string>>(new Set());
  const [searchHandoffGroupToggled, setSearchHandoffGroupToggled] = useState<Set<string>>(new Set());
  const [expandedHandoffEntries, setExpandedHandoffEntries] = useState<Set<string>>(new Set());
  const [searchHandoffEntryToggled, setSearchHandoffEntryToggled] = useState<Set<string>>(new Set());
  const [openStanding, setOpenStanding] = useState<Set<string>>(new Set());
  const [shellOpen, setShellOpen] = useState(false);
  const [reapedOpen, setReapedOpen] = useState(false);

  const tones = useMemo(() => boardSemanticTones(pal), [pal]);
  const mdColors = useMemo(() => boardMdColors(pal), [pal]);

  // Legacy markdown outline derivation (deferred while modal is closed).
  const effectiveSections = useMemo(
    () =>
      !visible
        ? []
        : sections.length > 0
        ? sections
        : rawText
        ? parseBoardSections(rawText)
        : [],
    [visible, sections, rawText],
  );
  const ask = useMemo(() => (visible ? findAsk(effectiveSections) : null), [visible, effectiveSections]);
  const outline = useMemo(() => (visible ? boardOutline(effectiveSections) : []), [visible, effectiveSections]);
  const items = useMemo(() => (visible && ask ? askItems(ask.body) : []), [visible, ask]);

  const hasOpenPane = Boolean(onOpenPane);
  const livePanes = useMemo(
    () => (visible && hasOpenPane ? extractBoardLivePanes(effectiveSections, agents) : []),
    [visible, effectiveSections, agents, hasOpenPane],
  );
  const livePaneIds = useMemo(() => {
    const ids = new Set<string>();
    if (!visible) return ids;
    for (const p of livePanes) ids.add(p.paneId);
    if (agents) {
      for (const a of agents) {
        if (a.pane_id && a.role !== 'supervisor' && a.source !== 'native') {
          ids.add(a.pane_id);
        }
      }
    }
    if (structured) {
      for (const p of structured.panes ?? []) {
        if (p.pane_id && p.live_present && p.category !== 'supervisor' && p.live_role !== 'supervisor') {
          ids.add(p.pane_id);
        }
      }
      for (const u of structured.untracked_panes ?? []) {
        if (u.pane_id && u.role !== 'supervisor') ids.add(u.pane_id);
      }
    }
    return ids;
  }, [visible, livePanes, agents, structured]);

  const searching = deferredQuery.trim() !== '';
  const filteredLegacy = useMemo(
    () => filterBoardOutline(outline, ask, items, deferredQuery),
    [outline, ask, items, deferredQuery],
  );
  const shownLivePanes = useMemo(
    () => (searching ? filterBoardLivePanes(livePanes, deferredQuery) : livePanes),
    [livePanes, searching, deferredQuery],
  );

  const structuredPartition = useMemo(
    () => (visible && structured ? partitionBoardPanes(structured) : null),
    [visible, structured],
  );
  const filteredStructured = useMemo(
    () => (visible && structured ? filterStructuredBoard(structured, filter, deferredQuery) : null),
    [visible, structured, filter, deferredQuery],
  );

  // Reset transient filters on close; seed default expanded sections once per open visit.
  const seededLegacy = useRef(false);
  const seededHandoffs = useRef(false);
  useEffect(() => {
    if (!visible) {
      seededLegacy.current = false;
      seededHandoffs.current = false;
      setMode('briefing');
      setFilter('all');
      setQuery('');
      setSearchToggled(new Set());
      setSearchPaneToggled(new Set());
      setSearchHandoffGroupToggled(new Set());
      setSearchHandoffEntryToggled(new Set());
      setShellOpen(false);
      setReapedOpen(false);
    }
  }, [visible]);

  useEffect(() => {
    if (!visible || seededLegacy.current) return;
    const first = outline.find(x => x.title !== '');
    if (!first) return;
    seededLegacy.current = true;
    setOpen(new Set([first.key]));
  }, [visible, outline]);

  useEffect(() => {
    if (!visible || seededHandoffs.current || !structured) return;
    const firstGroup = structured.handoffs?.[0];
    if (!firstGroup) return;
    seededHandoffs.current = true;
    setOpenHandoffGroups(new Set([firstGroup.id]));
  }, [visible, structured]);

  useEffect(() => {
    setSearchToggled(new Set());
    setSearchPaneToggled(new Set());
    setSearchHandoffGroupToggled(new Set());
    setSearchHandoffEntryToggled(new Set());
  }, [deferredQuery]);

  const toggleLegacy = (k: string) => {
    const setter = searching ? setSearchToggled : setOpen;
    setter(prev => {
      const next = new Set(prev);
      next.has(k) ? next.delete(k) : next.add(k);
      return next;
    });
  };

  const toggleChildren = (children: BoardSection[], allOpen: boolean) =>
    setOpen(prev => {
      const next = new Set(prev);
      for (const kid of children) {
        if (allOpen) next.delete(kid.key);
        else next.add(kid.key);
      }
      return next;
    });

  const isLegacyOpen = (key: string) =>
    searching
      ? filteredLegacy.autoOpenKeys.has(key) !== searchToggled.has(key)
      : open.has(key);

  const isPaneExpanded = (id: string) =>
    searching
      ? (filteredStructured?.autoExpandPaneIds.has(id) ?? false) !== searchPaneToggled.has(id)
      : expandedPanes.has(id);

  const togglePane = (id: string) => {
    const setter = searching ? setSearchPaneToggled : setExpandedPanes;
    setter(prev => {
      const next = new Set(prev);
      next.has(id) ? next.delete(id) : next.add(id);
      return next;
    });
  };

  const isHandoffGroupOpen = (id: string) =>
    searching
      ? (filteredStructured?.autoExpandHandoffGroupIds.has(id) ?? false) !==
        searchHandoffGroupToggled.has(id)
      : openHandoffGroups.has(id);

  const toggleHandoffGroup = (id: string) => {
    const setter = searching ? setSearchHandoffGroupToggled : setOpenHandoffGroups;
    setter(prev => {
      const next = new Set(prev);
      next.has(id) ? next.delete(id) : next.add(id);
      return next;
    });
  };

  const isHandoffEntryOpen = (id: string) =>
    searching
      ? (filteredStructured?.autoExpandHandoffEntryIds.has(id) ?? false) !==
        searchHandoffEntryToggled.has(id)
      : expandedHandoffEntries.has(id);

  const toggleHandoffEntry = (id: string) => {
    const setter = searching ? setSearchHandoffEntryToggled : setExpandedHandoffEntries;
    setter(prev => {
      const next = new Set(prev);
      next.has(id) ? next.delete(id) : next.add(id);
      return next;
    });
  };

  const toggleStanding = (id: string) => {
    setOpenStanding(prev => {
      const next = new Set(prev);
      next.has(id) ? next.delete(id) : next.add(id);
      return next;
    });
  };

  const hasLegacyContent = (!!ask && ask.body.trim() !== '') || outline.length > 0;
  const hasContent = hasStructured || hasLegacyContent || rawText.trim() !== '';

  const showAskLegacy =
    !!ask &&
    ask.body.trim() !== '' &&
    (searching ? filteredLegacy.askItems.length > 0 || filteredLegacy.askBodyMatched : true);
  const shownAskItems = searching ? filteredLegacy.askItems : items;
  const shownOutline = searching ? filteredLegacy.outline : outline;

  const freshnessAge =
    age || (structured ? formatBoardAgeSec(structured.freshness.age_sec, zh) : '');
  const freshnessWarn = Boolean(structured?.freshness.stale || structured?.freshness.oversize);
  const hasDrift = Boolean(
    structured && (structured.fleet.drift_untracked > 0 || structured.fleet.drift_gone > 0),
  );
  const showReconcileUrgent = Boolean(structured && (structured.freshness.stale || hasDrift));

  const reconcilePrompt = buildBoardRefreshPrompt(zh);

  // On iOS pageSheet modals, the system already insets the top edge; Android modals are
  // full-screen and need top safe-area padding so the header clears the status bar.
  const topInset = Platform.OS === 'android' ? insets.top : 0;

  const renderDecisionButtons = (
    idKey: string,
    item: AskItem,
    hasSuggestion: boolean,
  ) => {
    if (!onTell) return null;
    return (
      <View style={styles.decisionActions}>
        {hasSuggestion && (
          <TouchableOpacity
            testID={`hq-board-decision-accept-${idKey}`}
            accessibilityRole="button"
            accessibilityLabel={t(
              `Accept recommendation for item ${item.n}`,
              `按建议办第 ${item.n} 条`,
            )}
            activeOpacity={0.75}
            onPress={() => onTell(item, 'accept')}
            style={[
              styles.decisionPrimaryBtn,
              {backgroundColor: tones.dangerFill},
            ]}>
            <CheckIcon size={14} color={tones.dangerOnFill} />
            <Text style={[styles.decisionPrimaryText, {color: tones.dangerOnFill}]}>
              {t('Accept recommendation', '按建议办')}
            </Text>
          </TouchableOpacity>
        )}
        <TouchableOpacity
          testID={`hq-board-decision-reply-${idKey}`}
          accessibilityRole="button"
          accessibilityLabel={t(`Reply to HQ about item ${item.n}`, `回复 HQ 第 ${item.n} 条`)}
          activeOpacity={0.7}
          onPress={() => onTell(item, 'compose')}
          style={[
            styles.decisionSecondaryBtn,
            {backgroundColor: pal.surface, borderColor: tones.dangerBorder},
          ]}>
          <Text style={[styles.decisionSecondaryText, {color: tones.dangerFg}]}>
            {t('Reply', '回复 HQ')}
          </Text>
        </TouchableOpacity>
      </View>
    );
  };

  const renderStructuredDecision = (decision: BoardDecision) => {
    const askItem = decisionToAskItem(decision);
    return (
      <View
        key={decision.id}
        testID={`hq-board-decision-${decision.number}`}
        style={[
          styles.decisionCard,
          {backgroundColor: pal.surface, borderColor: tones.dangerBorder},
        ]}>
        <View style={styles.decisionMetaRow}>
          <View style={[styles.decisionNumBadge, {backgroundColor: tones.dangerBg, borderColor: tones.dangerBorder}]}>
            <Text style={[styles.decisionNumText, {color: tones.dangerFg}]}>#{decision.number}</Text>
          </View>
          {!!decision.group && (
            <View style={[styles.metaPill, {backgroundColor: tones.chipBg}]}>
              <Text style={[styles.metaPillText, {color: tones.chipFg}]} numberOfLines={1}>
                {decision.group}
              </Text>
            </View>
          )}
        </View>
        <Text style={[styles.decisionHeadline, {color: pal.fg}]}>{decision.headline}</Text>
        {!!decision.detail && (
          <Text style={[styles.decisionDetail, {color: pal.fg2}]}>{decision.detail}</Text>
        )}
        {renderDecisionButtons(String(decision.number), askItem, Boolean(decision.has_suggestion))}
      </View>
    );
  };

  const renderPaneCard = (pane: BoardPaneItem) => {
    const expanded = isPaneExpanded(pane.id);
    const keyId = pane.pane_id || pane.id;
    const dotColor = paneDotColor(pane);
    const canJump =
      Boolean(onOpenPane) &&
      Boolean(pane.pane_id) &&
      pane.live_present &&
      pane.category !== 'supervisor' &&
      pane.live_role !== 'supervisor';
    const title = pane.loc || pane.doing || pane.pane_id || t('Pane', '窗格');
    const preview = pane.headline || pane.state || pane.doing;
    const statusBadge =
      pane.category === 'gone'
        ? {label: t('Not running', '已退出'), bg: tones.warnBg, fg: tones.warnFg, border: tones.warnBorder}
        : pane.live_error || pane.live_status === 'errored'
        ? {label: t('Error', '异常'), bg: tones.dangerBg, fg: tones.dangerFg, border: tones.dangerBorder}
        : pane.live_status === 'waiting' || pane.category === 'attention'
        ? {label: t('Waiting', '等待输入'), bg: tones.dangerBg, fg: tones.dangerFg, border: tones.dangerBorder}
        : pane.live_status === 'working' || pane.category === 'active'
        ? {label: t('Working', '运行中'), bg: tones.activeBg, fg: tones.activeFg, border: tones.activeBorder}
        : pane.category === 'supervisor'
        ? {label: 'HQ', bg: tones.activeBg, fg: tones.activeFg, border: tones.activeBorder}
        : null;

    return (
      <View
        key={pane.id}
        testID={`hq-board-pane-${keyId}`}
        style={[
          styles.paneCard,
          {
            backgroundColor: pal.surface,
            borderColor:
              pane.category === 'attention' || pane.live_status === 'waiting'
                ? tones.dangerBorder
                : pal.divider,
          },
        ]}>
        <View style={styles.paneHeadRow}>
          <TouchableOpacity
            testID={`hq-board-pane-toggle-${keyId}`}
            accessibilityRole="button"
            accessibilityState={{expanded}}
            accessibilityLabel={title}
            activeOpacity={0.65}
            onPress={() => togglePane(pane.id)}
            style={styles.paneToggleArea}>
            <DisclosureChevron open={expanded} color={pal.fg2} />
            <View style={[styles.paneDot, {backgroundColor: dotColor}]} />
            {pane.pane_id ? (
              <View style={[styles.monoPill, {backgroundColor: tones.chipBg, borderColor: pal.divider}]}>
                <Text style={[styles.monoPillText, {color: pal.fg}]}>{pane.pane_id}</Text>
              </View>
            ) : pane.pane_ids && pane.pane_ids.length > 1 ? (
              <View style={[styles.monoPill, {backgroundColor: tones.chipBg, borderColor: pal.divider}]}>
                <Text style={[styles.monoPillText, {color: pal.fg}]}>
                  {t(`${pane.pane_ids.length} panes`, `${pane.pane_ids.length} 窗格`)}
                </Text>
              </View>
            ) : null}
            <View style={styles.paneTitleCol}>
              <View style={styles.paneTitleLine}>
                <Text style={[styles.paneTitle, {color: pal.fg}]} numberOfLines={1}>
                  {title}
                </Text>
                {!!pane.live_agent && (
                  <View style={[styles.metaPill, {backgroundColor: tones.chipBg}]}>
                    <Text style={[styles.metaPillText, {color: tones.chipFg}]} numberOfLines={1}>
                      {pane.live_agent}
                    </Text>
                  </View>
                )}
                {statusBadge && (
                  <View
                    style={[
                      styles.statusBadge,
                      {backgroundColor: statusBadge.bg, borderColor: statusBadge.border},
                    ]}>
                    <Text style={[styles.statusBadgeText, {color: statusBadge.fg}]}>
                      {statusBadge.label}
                    </Text>
                  </View>
                )}
              </View>
              {!!preview && !expanded && (
                <Text style={[styles.panePreview, {color: pal.fg2}]} numberOfLines={2}>
                  {preview}
                </Text>
              )}
            </View>
          </TouchableOpacity>

          {canJump && pane.pane_id && (
            <TouchableOpacity
              testID={`hq-board-jump-${pane.pane_id}`}
              accessibilityRole="button"
              accessibilityLabel={t(`Open pane ${pane.pane_id}`, `打开窗格 ${pane.pane_id}`)}
              activeOpacity={0.65}
              hitSlop={chipHit}
              onPress={() => onOpenPane?.(pane.pane_id!)}
              style={[
                styles.jumpBtn,
                {backgroundColor: tones.activeBg, borderColor: tones.activeBorder},
              ]}>
              <Text style={[styles.jumpBtnText, {color: tones.activeFg}]}>
                {t(`Open ${pane.pane_id}`, `打开 ${pane.pane_id}`)}
              </Text>
              <DisclosureChevron open={false} color={tones.activeFg} />
            </TouchableOpacity>
          )}
        </View>

        {expanded && (
          <View
            testID={`hq-board-pane-detail-${keyId}`}
            style={[styles.paneDetail, {borderTopColor: pal.divider}]}>
            {!!pane.doing && pane.doing !== title && (
              <View style={styles.detailRow}>
                <Text style={[styles.detailLabel, {color: pal.fg3}]}>{t('Task', '任务')}</Text>
                <Text style={[styles.detailValue, {color: pal.fg}]}>{pane.doing}</Text>
              </View>
            )}
            {!!pane.state && (
              <View style={styles.detailRow}>
                <Text style={[styles.detailLabel, {color: pal.fg3}]}>{t('State', '状态')}</Text>
                <Text style={[styles.detailValue, {color: pal.fg}]}>{pane.state}</Text>
              </View>
            )}
            {!!pane.dispatched_by && (
              <View style={styles.detailRow}>
                <Text style={[styles.detailLabel, {color: pal.fg3}]}>
                  {t('Dispatched by', '派发来源')}
                </Text>
                <Text style={[styles.detailValue, {color: pal.fg2}]}>{pane.dispatched_by}</Text>
              </View>
            )}
            {!!pane.your_call && (
              <View
                style={[
                  styles.callNote,
                  {backgroundColor: tones.dangerBg, borderColor: tones.dangerBorder},
                ]}>
                <Text style={[styles.callNoteLabel, {color: tones.dangerFg}]}>
                  {t('Your call', '等你决定')}
                </Text>
                <Text style={[styles.callNoteBody, {color: pal.fg}]}>{pane.your_call}</Text>
              </View>
            )}
            {!!pane.live_error && (
              <View
                style={[
                  styles.callNote,
                  {backgroundColor: tones.warnBg, borderColor: tones.warnBorder},
                ]}>
                <Text style={[styles.callNoteLabel, {color: tones.warnFg}]}>
                  {t('Turn error', '异常输出')}
                </Text>
                <Text style={[styles.callNoteBody, {color: pal.fg}]}>{pane.live_error}</Text>
              </View>
            )}
            {!!pane.lesson && (
              <View style={styles.detailRow}>
                <Text style={[styles.detailLabel, {color: pal.fg3}]}>{t('Note', '备注')}</Text>
                <Text style={[styles.detailValue, {color: pal.fg2}]}>{pane.lesson}</Text>
              </View>
            )}
          </View>
        )}
      </View>
    );
  };

  const renderExecutiveView = () => {
    if (!structured || !filteredStructured || !structuredPartition) return null;
    const {fleet, freshness} = structured;
    const attentionCount =
      Math.max(structured.decisions.length, fleet.decisions) + fleet.waiting + fleet.errored;
    const healthTier = fleet.resource_tier || 'normal';
    const healthBg =
      healthTier === 'red'
        ? tones.dangerBg
        : healthTier === 'amber'
        ? tones.warnBg
        : pal.surface;
    const healthBorder =
      healthTier === 'red'
        ? tones.dangerBorder
        : healthTier === 'amber'
        ? tones.warnBorder
        : pal.divider;
    const healthValColor =
      healthTier === 'red'
        ? tones.dangerFg
        : healthTier === 'amber'
        ? tones.warnFg
        : tones.okFg;
    const healthValue =
      fleet.resource_summary ||
      (healthTier === 'red'
        ? t('Under pressure', '资源告急')
        : healthTier === 'amber'
        ? t('Watch', '需关注')
        : t('Healthy', '正常'));

    const showShellDrawer = filteredStructured.shellPanes.length > 0;
    const showReapedDrawer = filteredStructured.reapedPanes.length > 0;
    const isShellOpen = searching ? filteredStructured.autoExpandShell : shellOpen;
    const isReapedOpen = searching ? filteredStructured.autoExpandReaped : reapedOpen;

    return (
      <View testID="hq-board-executive" style={styles.execWrap}>
        {/* KPI Strip */}
        <View testID="hq-board-kpi-strip" style={[styles.kpiGrid, !kpiTwoCol && styles.kpiRow]}>
          <TouchableOpacity
            testID="hq-board-kpi-attention"
            accessibilityRole="button"
            accessibilityState={{selected: filter === 'attention'}}
            activeOpacity={0.7}
            onPress={() => setFilter(prev => (prev === 'attention' ? 'all' : 'attention'))}
            style={[
              styles.kpiTile,
              kpiTwoCol ? styles.kpiHalf : styles.kpiQuarter,
              {
                backgroundColor: attentionCount > 0 ? tones.dangerBg : pal.surface,
                borderColor:
                  filter === 'attention'
                    ? tones.dangerFill
                    : attentionCount > 0
                    ? tones.dangerBorder
                    : pal.divider,
              },
            ]}>
            <Text style={[styles.kpiLabel, {color: attentionCount > 0 ? tones.dangerFg : pal.fg2}]}>
              {t('Needs You', '待你处理')}
            </Text>
            <Text style={[styles.kpiVal, {color: attentionCount > 0 ? tones.dangerFg : pal.fg}]}>
              {attentionCount}
            </Text>
          </TouchableOpacity>

          <TouchableOpacity
            testID="hq-board-kpi-active"
            accessibilityRole="button"
            accessibilityState={{selected: filter === 'active'}}
            activeOpacity={0.7}
            onPress={() => setFilter(prev => (prev === 'active' ? 'all' : 'active'))}
            style={[
              styles.kpiTile,
              kpiTwoCol ? styles.kpiHalf : styles.kpiQuarter,
              {
                backgroundColor: fleet.working > 0 ? tones.activeBg : pal.surface,
                borderColor:
                  filter === 'active'
                    ? tones.activeFg
                    : fleet.working > 0
                    ? tones.activeBorder
                    : pal.divider,
              },
            ]}>
            <Text style={[styles.kpiLabel, {color: fleet.working > 0 ? tones.activeFg : pal.fg2}]}>
              {t('Active', '运行中')}
            </Text>
            <Text style={[styles.kpiVal, {color: fleet.working > 0 ? tones.activeFg : pal.fg}]}>
              {fleet.working}
            </Text>
          </TouchableOpacity>

          <TouchableOpacity
            testID="hq-board-kpi-idle"
            accessibilityRole="button"
            accessibilityState={{selected: filter === 'idle'}}
            activeOpacity={0.7}
            onPress={() => setFilter(prev => (prev === 'idle' ? 'all' : 'idle'))}
            style={[
              styles.kpiTile,
              kpiTwoCol ? styles.kpiHalf : styles.kpiQuarter,
              {
                backgroundColor: pal.surface,
                borderColor: filter === 'idle' ? pal.fg2 : pal.divider,
              },
            ]}>
            <Text style={[styles.kpiLabel, {color: pal.fg2}]}>{t('Idle', '空闲')}</Text>
            <Text style={[styles.kpiVal, {color: pal.fg}]}>{fleet.idle}</Text>
          </TouchableOpacity>

          <View
            testID="hq-board-kpi-health"
            style={[
              styles.kpiTile,
              kpiTwoCol ? styles.kpiHalf : styles.kpiQuarter,
              {backgroundColor: healthBg, borderColor: healthBorder},
            ]}>
            <Text style={[styles.kpiLabel, {color: healthTier === 'normal' ? pal.fg2 : healthValColor}]}>
              {t('System Health', '本机健康')}
            </Text>
            <Text
              style={[styles.kpiHealthVal, {color: healthValColor}]}
              numberOfLines={2}>
              {healthValue}
            </Text>
          </View>
        </View>

        {/* Stale / Drift Reconcile Callout */}
        {showReconcileUrgent && onAskHQ && (
          <View
            testID="hq-board-reconcile-banner"
            style={[
              styles.reconcileBanner,
              {backgroundColor: tones.warnBg, borderColor: tones.warnBorder},
            ]}>
            <View style={styles.reconcileTextCol}>
              <Text style={[styles.reconcileTitle, {color: tones.warnFg}]}>
                {freshness.stale
                  ? t('Board snapshot may be stale', '态势板可能已过期')
                  : t('Live fleet differs from board', '在线窗格与态势板存在差异')}
              </Text>
              <Text style={[styles.reconcileSub, {color: pal.fg2}]}>
                {hasDrift
                  ? t(
                      `${fleet.drift_untracked} untracked · ${fleet.drift_gone} no longer running`,
                      `${fleet.drift_untracked} 个未入板 · ${fleet.drift_gone} 个已退出`,
                    )
                  : freshnessAge}
              </Text>
            </View>
            <TouchableOpacity
              testID="hq-board-reconcile"
              accessibilityRole="button"
              activeOpacity={0.7}
              onPress={() => onAskHQ(reconcilePrompt)}
              style={[
                styles.reconcileBtn,
                {backgroundColor: pal.surface, borderColor: tones.warnBorder},
              ]}>
              <Text style={[styles.reconcileBtnText, {color: tones.warnFg}]}>
                {t('Ask HQ to update board', '请 HQ 刷新态势板')}
              </Text>
            </TouchableOpacity>
          </View>
        )}

        {!filteredStructured.hasMatches && (
          <Text testID="hq-board-no-matches" style={[styles.sub, styles.emptyText, {color: pal.fg2}]}>
            {t('No matching board entries.', '没有找到匹配的态势板内容。')}
          </Text>
        )}

        {/* Zone A — Needs Your Decision */}
        {filteredStructured.decisions.length > 0 && (
          <View
            testID="hq-board-decisions"
            style={[
              styles.decisionZone,
              {backgroundColor: tones.dangerBg, borderColor: tones.dangerBorder},
            ]}>
            <View style={styles.zoneHeadRow}>
              <Text style={[styles.zoneLabel, {color: tones.dangerFg}]}>
                {t('NEEDS YOUR DECISION', '还等你定的')}
              </Text>
              <View style={[styles.countBox, {borderColor: tones.dangerBorder, backgroundColor: pal.surface}]}>
                <Text style={[styles.count, {color: tones.dangerFg}]}>
                  {filteredStructured.decisions.length}
                </Text>
              </View>
            </View>
            <View style={styles.decisionList}>
              {filteredStructured.decisions.map(renderStructuredDecision)}
            </View>
          </View>
        )}

        {/* Zone B — Live Fleet Posture */}
        {(filteredStructured.primaryPanes.length > 0 ||
          showShellDrawer ||
          showReapedDrawer ||
          filteredStructured.untrackedPanes.length > 0) && (
          <View testID="hq-board-fleet" style={styles.zoneSection}>
            <View style={styles.zoneHeadRow}>
              <Text style={[styles.zoneHeading, {color: pal.fg}]}>
                {t('Live Fleet Posture', '在线舰队态势')}
              </Text>
              <View style={[styles.countBox, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                <Text style={[styles.count, {color: pal.fg2}]}>
                  {filteredStructured.primaryPanes.length}
                </Text>
              </View>
            </View>

            <View style={styles.cardStack}>
              {filteredStructured.primaryPanes.map(renderPaneCard)}
            </View>

            {/* Drift strip: live panes not yet tracked on board */}
            {filteredStructured.untrackedPanes.length > 0 && (
              <View
                testID="hq-board-untracked"
                style={[
                  styles.untrackedBox,
                  {backgroundColor: pal.surface, borderColor: pal.divider},
                ]}>
                <Text style={[styles.untrackedHead, {color: pal.fg2}]}>
                  {t(
                    `Not yet on board (${filteredStructured.untrackedPanes.length})`,
                    `尚未写入态势板 (${filteredStructured.untrackedPanes.length})`,
                  )}
                </Text>
                <View style={styles.untrackedChips}>
                  {filteredStructured.untrackedPanes.map(u => {
                    const tappable = Boolean(onOpenPane) && u.role !== 'supervisor';
                    const chipContent = (
                      <>
                        <View style={[styles.paneDot, {backgroundColor: untrackedDotColor(u.status)}]} />
                        <Text style={[styles.paneChipId, {color: pal.fg}]}>{u.pane_id}</Text>
                        <Text style={[styles.paneChipLabel, {color: pal.fg2}]} numberOfLines={1}>
                          {u.loc || u.agent || u.task || u.pane_id}
                        </Text>
                      </>
                    );
                    return tappable ? (
                      <TouchableOpacity
                        key={u.pane_id}
                        testID={`hq-board-untracked-${u.pane_id}`}
                        accessibilityRole="button"
                        accessibilityLabel={t(`Open untracked pane ${u.pane_id}`, `打开窗格 ${u.pane_id}`)}
                        activeOpacity={0.65}
                        onPress={() => onOpenPane?.(u.pane_id)}
                        style={[
                          styles.untrackedChip,
                          {backgroundColor: pal.raised, borderColor: pal.divider},
                        ]}>
                        {chipContent}
                      </TouchableOpacity>
                    ) : (
                      <View
                        key={u.pane_id}
                        style={[
                          styles.untrackedChip,
                          {backgroundColor: pal.raised, borderColor: pal.divider},
                        ]}>
                        {chipContent}
                      </View>
                    );
                  })}
                </View>
              </View>
            )}

            {/* Collapsed Shell & utility drawer */}
            {showShellDrawer && (
              <View style={[styles.drawerWrap, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                <TouchableOpacity
                  testID="hq-board-shell-drawer"
                  accessibilityRole="button"
                  accessibilityState={{expanded: isShellOpen}}
                  activeOpacity={0.65}
                  onPress={() => setShellOpen(v => !v)}
                  style={styles.drawerHead}>
                  <DisclosureChevron open={isShellOpen} color={pal.fg2} />
                  <Text style={[styles.drawerTitle, {color: pal.fg2}]}>
                    {t(
                      `Shell & utility (${filteredStructured.shellPanes.length})`,
                      `终端与工具窗格 (${filteredStructured.shellPanes.length})`,
                    )}
                  </Text>
                </TouchableOpacity>
                {isShellOpen && (
                  <View style={styles.drawerBody}>
                    {filteredStructured.shellPanes.map(renderPaneCard)}
                  </View>
                )}
              </View>
            )}

            {/* Collapsed Reaped drawer */}
            {showReapedDrawer && (
              <View style={[styles.drawerWrap, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                <TouchableOpacity
                  testID="hq-board-reaped-drawer"
                  accessibilityRole="button"
                  accessibilityState={{expanded: isReapedOpen}}
                  activeOpacity={0.65}
                  onPress={() => setReapedOpen(v => !v)}
                  style={styles.drawerHead}>
                  <DisclosureChevron open={isReapedOpen} color={pal.fg2} />
                  <Text style={[styles.drawerTitle, {color: pal.fg2}]}>
                    {t(
                      `Reaped (${filteredStructured.reapedPanes.length})`,
                      `已回收 (${filteredStructured.reapedPanes.length})`,
                    )}
                  </Text>
                </TouchableOpacity>
                {isReapedOpen && (
                  <View style={styles.drawerBody}>
                    {filteredStructured.reapedPanes.map(renderPaneCard)}
                  </View>
                )}
              </View>
            )}
          </View>
        )}

        {/* Zone C — Recent Handoffs */}
        {filteredStructured.handoffs.length > 0 && (
          <View testID="hq-board-handoffs" style={styles.zoneSection}>
            <View style={styles.zoneHeadRow}>
              <Text style={[styles.zoneHeading, {color: pal.fg}]}>
                {t('Recent Handoffs', '近期交接记录')}
              </Text>
              <View style={[styles.countBox, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                <Text style={[styles.count, {color: pal.fg2}]}>
                  {filteredStructured.handoffs.length}
                </Text>
              </View>
            </View>

            <View style={styles.cardStack}>
              {filteredStructured.handoffs.map(group => {
                const groupOpen = isHandoffGroupOpen(group.id);
                const groupEntries = Array.isArray(group.entries) ? group.entries : [];
                const entryCount = groupEntries.length;
                return (
                  <View
                    key={group.id}
                    style={[
                      styles.handoffGroup,
                      {backgroundColor: pal.surface, borderColor: pal.divider},
                    ]}>
                    <TouchableOpacity
                      testID={`hq-board-handoff-group-${group.id}`}
                      accessibilityRole="button"
                      accessibilityState={{expanded: groupOpen}}
                      accessibilityLabel={group.title}
                      activeOpacity={0.65}
                      onPress={() => toggleHandoffGroup(group.id)}
                      style={styles.handoffGroupHead}>
                      <DisclosureChevron open={groupOpen} color={pal.fg2} />
                      <Text style={[styles.handoffGroupTitle, {color: pal.fg}]} numberOfLines={2}>
                        {group.title}
                      </Text>
                      {entryCount > 0 && (
                        <View style={[styles.countBox, {borderColor: pal.divider, backgroundColor: pal.raised}]}>
                          <Text style={[styles.count, {color: pal.fg2}]}>{entryCount}</Text>
                        </View>
                      )}
                    </TouchableOpacity>

                    {groupOpen && (
                      <View style={[styles.handoffGroupBody, {borderTopColor: pal.divider}]}>
                        {groupEntries.map((entry, idx) => {
                          const entryOpen = isHandoffEntryOpen(entry.id);
                          const hasBody = Boolean(entry.body && entry.body.trim() !== '');
                          return (
                            <View
                              key={entry.id}
                              style={[
                                styles.handoffEntry,
                                idx > 0 && {
                                  borderTopWidth: StyleSheet.hairlineWidth,
                                  borderTopColor: pal.divider,
                                },
                              ]}>
                              <TouchableOpacity
                                testID={`hq-board-handoff-entry-${entry.id}`}
                                accessibilityRole="button"
                                accessibilityState={{expanded: hasBody ? entryOpen : undefined}}
                                activeOpacity={hasBody ? 0.65 : 1}
                                disabled={!hasBody}
                                onPress={() => hasBody && toggleHandoffEntry(entry.id)}
                                style={styles.handoffEntryHead}>
                                {!!entry.time && (
                                  <View style={[styles.timePill, {backgroundColor: tones.chipBg}]}>
                                    <Text style={[styles.timePillText, {color: pal.fg}]}>
                                      {entry.time}
                                    </Text>
                                  </View>
                                )}
                                <Text style={[styles.handoffHeadline, {color: pal.fg}]}>
                                  {entry.headline}
                                </Text>
                                {hasBody && (
                                  <DisclosureChevron open={entryOpen} color={pal.fg2} />
                                )}
                              </TouchableOpacity>

                              {entry.panes && entry.panes.length > 0 && (
                                <View style={styles.handoffPanesRow}>
                                  {entry.panes.map(pid => {
                                    const clickable = Boolean(onOpenPane) && livePaneIds.has(pid);
                                    return clickable ? (
                                      <TouchableOpacity
                                        key={pid}
                                        testID={`hq-board-handoff-pane-${entry.id}-${pid}`}
                                        accessibilityRole="button"
                                        accessibilityLabel={t(`Open pane ${pid}`, `打开窗格 ${pid}`)}
                                        activeOpacity={0.65}
                                        hitSlop={chipHit}
                                        onPress={() => onOpenPane?.(pid)}
                                        style={[
                                          styles.monoPill,
                                          {backgroundColor: tones.activeBg, borderColor: tones.activeBorder},
                                        ]}>
                                        <Text style={[styles.monoPillText, {color: tones.activeFg}]}>
                                          {pid}
                                        </Text>
                                      </TouchableOpacity>
                                    ) : (
                                      <View
                                        key={pid}
                                        style={[
                                          styles.monoPill,
                                          {backgroundColor: tones.chipBg, borderColor: pal.divider},
                                        ]}>
                                        <Text style={[styles.monoPillText, {color: tones.chipFg}]}>
                                          {pid}
                                        </Text>
                                      </View>
                                    );
                                  })}
                                </View>
                              )}

                              {hasBody && entryOpen && (
                                <View
                                  testID={`hq-board-handoff-body-${entry.id}`}
                                  style={styles.handoffEntryBody}>
                                  <MarkdownView
                                    source={entry.body!}
                                    colors={mdColors}
                                    fontSize={13.5}
                                    lang={zh ? 'zh' : 'en'}
                                    selectable
                                    calmEmphasis
                                    openFile={openFile}
                                    openPreview={openPreview}
                                    onOpenPane={onOpenPane}
                                    livePaneIds={livePaneIds}
                                  />
                                </View>
                              )}
                            </View>
                          );
                        })}

                        {!!group.body && group.body.trim() !== '' && (
                          <View style={styles.handoffRawGroupBody}>
                            <MarkdownView
                              source={group.body}
                              colors={mdColors}
                              fontSize={13.5}
                              lang={zh ? 'zh' : 'en'}
                              selectable
                              calmEmphasis
                              openFile={openFile}
                              openPreview={openPreview}
                              onOpenPane={onOpenPane}
                              livePaneIds={livePaneIds}
                            />
                          </View>
                        )}
                      </View>
                    )}
                  </View>
                );
              })}
            </View>
          </View>
        )}

        {/* Zone D — Standing Context & Extra Sections */}
        {(filteredStructured.standing.length > 0 ||
          filteredStructured.extraSections.length > 0) && (
          <View testID="hq-board-standing" style={styles.zoneSection}>
            <View style={styles.zoneHeadRow}>
              <Text style={[styles.zoneHeading, {color: pal.fg}]}>
                {t('Standing Context', '常备边界')}
              </Text>
            </View>

            {filteredStructured.standing.length > 0 && (
              <View style={styles.cardStack}>
                {filteredStructured.standing.map(item => {
                  const isItemOpen = searching || openStanding.has(item.id);
                  return (
                    <View
                      key={item.id}
                      style={[
                        styles.standingCard,
                        {backgroundColor: pal.surface, borderColor: pal.divider},
                      ]}>
                      <TouchableOpacity
                        testID={`hq-board-standing-${item.id}`}
                        accessibilityRole="button"
                        accessibilityState={{expanded: isItemOpen}}
                        activeOpacity={0.65}
                        onPress={() => toggleStanding(item.id)}
                        style={styles.standingHead}>
                        <DisclosureChevron open={isItemOpen} color={pal.fg2} />
                        <Text style={[styles.standingLabel, {color: pal.fg}]} numberOfLines={2}>
                          {item.label}
                        </Text>
                      </TouchableOpacity>
                      {isItemOpen && (
                        <View style={[styles.standingBody, {borderTopColor: pal.divider}]}>
                          <MarkdownView
                            source={item.body}
                            colors={mdColors}
                            fontSize={13.5}
                            lang={zh ? 'zh' : 'en'}
                            selectable
                            calmEmphasis
                            openFile={openFile}
                            openPreview={openPreview}
                            onOpenPane={onOpenPane}
                            livePaneIds={livePaneIds}
                          />
                        </View>
                      )}
                    </View>
                  );
                })}
              </View>
            )}

            {filteredStructured.extraSections.map(sec => (
              <View
                key={sec.id}
                style={[
                  styles.extraCard,
                  {backgroundColor: pal.surface, borderColor: pal.divider},
                ]}>
                <Text style={[styles.extraTitle, {color: pal.fg}]}>{sec.title}</Text>
                <MarkdownView
                  source={sec.body}
                  colors={mdColors}
                  fontSize={13.5}
                  lang={zh ? 'zh' : 'en'}
                  selectable
                  calmEmphasis
                  foldRows
                  openFile={openFile}
                  openPreview={openPreview}
                  onOpenPane={onOpenPane}
                  livePaneIds={livePaneIds}
                />
              </View>
            ))}
          </View>
        )}

        {/* Footer Reconcile Shortcut when not already shown as urgent banner */}
        {!showReconcileUrgent && onAskHQ && (
          <View style={styles.footerRow}>
            <TouchableOpacity
              testID="hq-board-reconcile"
              accessibilityRole="button"
              activeOpacity={0.7}
              onPress={() => onAskHQ(reconcilePrompt)}
              style={[
                styles.footerBtn,
                {backgroundColor: pal.surface, borderColor: pal.divider},
              ]}>
              <ReloadIcon size={15} color={pal.fg2} />
              <Text style={[styles.footerBtnText, {color: pal.fg}]}>
                {t('Ask HQ to update board', '请 HQ 刷新态势板')}
              </Text>
            </TouchableOpacity>
          </View>
        )}
      </View>
    );
  };

  const renderRawView = () => (
    <View testID="hq-board-raw" style={[styles.rawCard, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
      <MarkdownView
        source={rawText}
        colors={mdColors}
        fontSize={14}
        lang={zh ? 'zh' : 'en'}
        selectable
        calmEmphasis
        foldRows
        openFile={openFile}
        openPreview={openPreview}
        onOpenPane={onOpenPane}
        livePaneIds={livePaneIds}
      />
    </View>
  );

  const renderLegacyOutline = () => (
    <>
      {shownLivePanes.length > 0 && onOpenPane && (
        <ScrollView
          horizontal
          showsHorizontalScrollIndicator={false}
          testID="hq-board-live-panes"
          contentContainerStyle={styles.paneStrip}>
          {shownLivePanes.map(p => {
            const dotColor = p.errored && p.status === 'idle' ? ERRORED_COLOR : StatusColor[p.status];
            return (
              <TouchableOpacity
                key={p.paneId}
                testID={`hq-board-pane-${p.paneId}`}
                accessibilityRole="button"
                accessibilityLabel={t(`Open pane ${p.paneId} ${p.label}`, `打开窗格 ${p.paneId} ${p.label}`)}
                activeOpacity={0.65}
                hitSlop={chipHit}
                onPress={() => onOpenPane(p.paneId)}
                style={[
                  styles.paneChip,
                  p.status === 'waiting'
                    ? {backgroundColor: tones.dangerBg, borderColor: tones.dangerBorder}
                    : {backgroundColor: pal.surface, borderColor: pal.divider},
                ]}>
                <View style={[styles.paneDot, {backgroundColor: dotColor}]} />
                <Text style={[styles.paneChipId, {color: pal.fg}]}>{p.paneId}</Text>
                <Text style={[styles.paneChipLabel, {color: pal.fg2}]} numberOfLines={1}>
                  {p.label}
                </Text>
              </TouchableOpacity>
            );
          })}
        </ScrollView>
      )}

      {searching && !showAskLegacy && shownOutline.length === 0 && shownLivePanes.length === 0 && (
        <Text testID="hq-board-no-matches" style={[styles.sub, styles.emptyText, {color: pal.fg2}]}>
          {t('No matching board entries.', '没有找到匹配的态势板内容。')}
        </Text>
      )}

      {showAskLegacy && ask && (
        <View
          testID="hq-board-ask"
          style={[
            styles.ask,
            {backgroundColor: tones.dangerBg, borderColor: tones.dangerBorder},
          ]}>
          <Text style={[styles.askHead, {color: tones.dangerFg}]} numberOfLines={1}>
            {ask.title.replace(/^#+\s*/, '').toUpperCase()}
          </Text>
          {items.length === 0 ? (
            <MarkdownView
              source={ask.body}
              colors={mdColors}
              fontSize={14}
              lang={zh ? 'zh' : 'en'}
              selectable
              calmEmphasis
              foldRows
              clampProse
              openFile={openFile}
              openPreview={openPreview}
            />
          ) : (
            shownAskItems.map((item, i) => (
              <View key={item.n + ':' + i}>
                {(i === 0 || shownAskItems[i - 1].group !== item.group) && item.group !== '' && (
                  <Text style={[styles.askGroup, {color: tones.dangerFg}]}>
                    {item.group.replace(/`/g, '')}
                  </Text>
                )}
                <View
                  testID={`hq-board-ask-${item.n}`}
                  style={[styles.askItem, {borderTopColor: tones.dangerBorder}]}>
                  <View style={styles.askRowTop}>
                    <Text style={[styles.askNum, {color: tones.dangerFg}]}>#{item.n}</Text>
                    <View style={styles.askBody}>
                      <MarkdownView
                        source={item.text}
                        colors={mdColors}
                        fontSize={14}
                        lang={zh ? 'zh' : 'en'}
                        selectable
                        calmEmphasis
                        openFile={openFile}
                        openPreview={openPreview}
                      />
                    </View>
                  </View>
                  {renderDecisionButtons(item.n, item, item.suggests)}
                </View>
              </View>
            ))
          )}
        </View>
      )}

      {shownOutline.map((sec, i) => {
        const secOpen = isLegacyOpen(sec.key);
        const n = sectionCount(sec.body) ?? (sec.children.length > 0 ? sec.children.length : null);
        const allKidsOpen =
          sec.children.length >= 2 && sec.children.every(kid => isLegacyOpen(kid.key));
        return (
          <View key={sec.key} style={[styles.sec, {borderColor: pal.divider}]}>
            {sec.title !== '' && (
              <TouchableOpacity
                testID={`hq-board-section-${i}`}
                accessibilityRole="button"
                accessibilityState={{expanded: secOpen}}
                accessibilityLabel={sec.title}
                activeOpacity={0.6}
                onPress={() => toggleLegacy(sec.key)}
                style={styles.secHead}>
                <Text style={[styles.secTitle, {color: pal.fg}]} numberOfLines={secOpen ? undefined : 2}>
                  {sec.title}
                </Text>
                {n == null ? null : (
                  <View style={[styles.countBox, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                    <Text style={[styles.count, {color: pal.fg2}]}>{n}</Text>
                  </View>
                )}
                <DisclosureChevron open={secOpen} color={pal.fg2} />
              </TouchableOpacity>
            )}
            {(secOpen || sec.title === '') && (
              <View style={sec.title === '' ? undefined : styles.secBody}>
                {sec.body !== '' && (
                  <MarkdownView
                    source={sec.body}
                    colors={mdColors}
                    fontSize={14}
                    lang={zh ? 'zh' : 'en'}
                    selectable
                    calmEmphasis
                    foldRows
                    clampProse
                    openFile={openFile}
                    openPreview={openPreview}
                    onOpenPane={onOpenPane}
                    livePaneIds={livePaneIds}
                  />
                )}
                {sec.children.length >= 2 && !searching && (
                  <View style={styles.bulkRow}>
                    <TouchableOpacity
                      testID={`hq-board-expand-all-${i}`}
                      accessibilityRole="button"
                      accessibilityLabel={
                        allKidsOpen
                          ? t('Collapse all entries', '全部收起')
                          : t('Expand all entries', '展开全部')
                      }
                      activeOpacity={0.6}
                      onPress={() => toggleChildren(sec.children, allKidsOpen)}
                      hitSlop={hit}
                      style={styles.bulkBtn}>
                      <Text style={[styles.bulkText, {color: mdColors.link}]}>
                        {allKidsOpen ? t('Collapse all', '全部收起') : t('Expand all', '展开全部')}
                      </Text>
                    </TouchableOpacity>
                  </View>
                )}
                {sec.children.map((kid, k) => {
                  const kidOpen = isLegacyOpen(kid.key);
                  const kidCount = sectionCount(kid.body);
                  return (
                    <View key={kid.key} style={[styles.kid, {borderTopColor: pal.divider}]}>
                      <TouchableOpacity
                        testID={`hq-board-entry-${i}-${k}`}
                        accessibilityRole="button"
                        accessibilityState={{expanded: kidOpen}}
                        accessibilityLabel={kid.title}
                        activeOpacity={0.6}
                        onPress={() => toggleLegacy(kid.key)}
                        style={styles.kidHead}>
                        <Text
                          style={[styles.kidTitle, {color: pal.fg}]}
                          numberOfLines={kidOpen ? undefined : 2}>
                          {kid.title}
                        </Text>
                        {kidCount == null ? null : (
                          <View style={[styles.countBox, {borderColor: pal.divider, backgroundColor: pal.surface}]}>
                            <Text style={[styles.count, {color: pal.fg2}]}>{kidCount}</Text>
                          </View>
                        )}
                        <DisclosureChevron open={kidOpen} color={pal.fg2} />
                      </TouchableOpacity>
                      {kidOpen && (
                        <View style={styles.kidBody}>
                          <MarkdownView
                            source={kid.body}
                            colors={mdColors}
                            fontSize={14}
                            lang={zh ? 'zh' : 'en'}
                            selectable
                            calmEmphasis
                            foldRows
                            openFile={openFile}
                            openPreview={openPreview}
                            onOpenPane={onOpenPane}
                            livePaneIds={livePaneIds}
                          />
                        </View>
                      )}
                    </View>
                  );
                })}
              </View>
            )}
          </View>
        );
      })}
    </>
  );

  const filterPills: Array<{key: BoardFilter; label: string; count?: number}> = structured
    ? [
        {key: 'all', label: t('All', '全部')},
        {
          key: 'attention',
          label: t('Attention', '待处理'),
          count:
            Math.max(structured.decisions.length, structured.fleet.decisions) +
            structured.fleet.waiting +
            structured.fleet.errored,
        },
        {key: 'active', label: t('Active', '运行中'), count: structured.fleet.working},
        {key: 'idle', label: t('Idle', '空闲'), count: structured.fleet.idle},
        {key: 'handoffs', label: t('Handoffs', '交接'), count: structured.handoffs.length},
      ]
    : [];

  return (
    <Modal
      supportedOrientations={MODAL_ORIENTATIONS}
      visible={visible}
      animationType="slide"
      presentationStyle="pageSheet"
      onDismiss={onDismiss}
      onRequestClose={onClose}>
      {visible ? (
      <View
        onLayout={e => {
          const w = e.nativeEvent.layout.width;
          if (w > 0 && Math.abs(w - containerWidth) > 2) setContainerWidth(w);
        }}
        style={[
          styles.root,
          {
            backgroundColor: pal.bg,
            paddingTop: topInset,
            paddingLeft: insets.left,
            paddingRight: insets.right,
          },
        ]}>
        {/* Header with symmetric vertical padding */}
        <View style={[styles.head, {backgroundColor: pal.bg, borderBottomColor: pal.divider}]}>
          <View style={styles.mid}>
            <Text accessibilityRole="header" style={[styles.title, {color: pal.fg}]}>
              {t('Situation Board', '态势板')}
            </Text>
            {hasStructured ? (
              <View style={styles.freshnessRow}>
                <View
                  testID="hq-board-freshness"
                  style={[
                    styles.freshnessBadge,
                    {
                      backgroundColor: freshnessWarn ? tones.warnBg : tones.okBg,
                      borderColor: freshnessWarn ? tones.warnBorder : tones.okBorder,
                    },
                  ]}>
                  <View
                    style={[
                      styles.freshnessDot,
                      {backgroundColor: freshnessWarn ? ERRORED_COLOR : StatusColor.idle},
                    ]}
                  />
                  <Text
                    style={[
                      styles.freshnessText,
                      {color: freshnessWarn ? tones.warnFg : tones.okFg},
                    ]}
                    numberOfLines={1}>
                    {freshnessAge}
                    {structured?.freshness.stale ? ` · ${t('Stale', '已过期')}` : ''}
                    {structured?.freshness.oversize ? ` · ${t('Oversize', '偏大')}` : ''}
                  </Text>
                </View>
              </View>
            ) : (
              <Text style={[styles.sub, {color: pal.fg2}]} numberOfLines={1}>
                {age}
                {age ? ' · ' : ''}
                {t('read-only', '只读')}
              </Text>
            )}
          </View>

          <View style={styles.headActions}>
            {onRefresh && (
              <TouchableOpacity
                testID="hq-board-refresh"
                accessibilityRole="button"
                accessibilityLabel={t('Refresh situation board', '刷新态势板')}
                activeOpacity={0.65}
                onPress={onRefresh}
                hitSlop={hit}
                style={[styles.iconBtn, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                <ReloadIcon size={16} color={pal.fg2} />
              </TouchableOpacity>
            )}
            <TouchableOpacity
              testID="hq-board-close"
              accessibilityRole="button"
              accessibilityLabel={t('Close situation board', '关闭态势板')}
              activeOpacity={0.7}
              onPress={onClose}
              hitSlop={hit}
              style={[styles.close, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <Text style={[styles.closeText, {color: pal.fg}]}>{t('Done', '完成')}</Text>
            </TouchableOpacity>
          </View>
        </View>

        {/* Toolbar: Mode toggle + Search + Filter pills */}
        {hasContent && (
          <View style={[styles.toolbarWrap, {backgroundColor: pal.bg, borderBottomColor: pal.divider}]}>
            <View style={[styles.toolbarInner, wide && styles.centered]}>
              {hasStructured && rawText.trim() !== '' && (
                <View
                  testID="hq-board-mode-toggle"
                  accessibilityRole="tablist"
                  style={[styles.segTrack, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                  <TouchableOpacity
                    testID="hq-board-mode-briefing"
                    accessibilityRole="tab"
                    accessibilityState={{selected: mode === 'briefing'}}
                    activeOpacity={0.7}
                    onPress={() => setMode('briefing')}
                    style={[
                      styles.segBtn,
                      mode === 'briefing' && {backgroundColor: pal.raised, borderColor: pal.divider},
                    ]}>
                    <Text
                      style={[
                        styles.segText,
                        mode === 'briefing' ? styles.weightBold : styles.weightMedium,
                        {color: mode === 'briefing' ? pal.fg : pal.fg2},
                      ]}>
                      {t('Briefing', '简报')}
                    </Text>
                  </TouchableOpacity>
                  <TouchableOpacity
                    testID="hq-board-mode-raw"
                    accessibilityRole="tab"
                    accessibilityState={{selected: mode === 'raw'}}
                    activeOpacity={0.7}
                    onPress={() => setMode('raw')}
                    style={[
                      styles.segBtn,
                      mode === 'raw' && {backgroundColor: pal.raised, borderColor: pal.divider},
                    ]}>
                    <Text
                      style={[
                        styles.segText,
                        mode === 'raw' ? styles.weightBold : styles.weightMedium,
                        {color: mode === 'raw' ? pal.fg : pal.fg2},
                      ]}>
                      {t('Raw', '原文')}
                    </Text>
                  </TouchableOpacity>
                </View>
              )}

              {(!hasStructured || mode === 'briefing') && (
                <View style={[styles.searchBox, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                  <SearchIcon size={16} color={pal.fg3} />
                  <TextInput
                    testID="hq-board-search"
                    accessibilityLabel={t('Filter situation board', '搜索态势板')}
                    value={query}
                    onChangeText={setQuery}
                    placeholder={t('Filter panes, projects, or notes…', '搜索窗格、项目或交接记录…')}
                    placeholderTextColor={pal.fg3}
                    returnKeyType="search"
                    autoCapitalize="none"
                    autoCorrect={false}
                    style={[styles.searchInput, {color: pal.fg}]}
                  />
                  {query.length > 0 && (
                    <TouchableOpacity
                      testID="hq-board-search-clear"
                      accessibilityRole="button"
                      accessibilityLabel={t('Clear filter', '清除搜索')}
                      onPress={() => setQuery('')}
                      hitSlop={hit}
                      style={styles.clearBtn}>
                      <Text style={[styles.clearText, {color: pal.fg2}]}>{t('Clear', '清除')}</Text>
                    </TouchableOpacity>
                  )}
                </View>
              )}

              {hasStructured && mode === 'briefing' && (
                <ScrollView
                  horizontal
                  showsHorizontalScrollIndicator={false}
                  contentContainerStyle={styles.filterRow}>
                  {filterPills.map(pill => {
                    const active = filter === pill.key;
                    const isDangerPill = pill.key === 'attention' && (pill.count ?? 0) > 0;
                    return (
                      <TouchableOpacity
                        key={pill.key}
                        testID={`hq-board-filter-${pill.key}`}
                        accessibilityRole="button"
                        accessibilityState={{selected: active}}
                        activeOpacity={0.7}
                        onPress={() => setFilter(pill.key)}
                        style={[
                          styles.filterPill,
                          {
                            backgroundColor: active
                              ? isDangerPill
                                ? tones.dangerBg
                                : pal.raised
                              : pal.surface,
                            borderColor: active
                              ? isDangerPill
                                ? tones.dangerBorder
                                : pal.fg3
                              : pal.divider,
                          },
                        ]}>
                        <Text
                          style={[
                            styles.filterPillText,
                            active ? styles.weightBold : styles.weightMedium,
                            {
                              color: active
                                ? isDangerPill
                                  ? tones.dangerFg
                                  : pal.fg
                                : pal.fg2,
                            },
                          ]}>
                          {pill.label}
                        </Text>
                        {typeof pill.count === 'number' && pill.count > 0 && (
                          <Text
                            style={[
                              styles.filterCount,
                              {color: isDangerPill ? tones.dangerFg : pal.fg3},
                            ]}>
                            {pill.count}
                          </Text>
                        )}
                      </TouchableOpacity>
                    );
                  })}
                </ScrollView>
              )}
            </View>
          </View>
        )}

        <ScrollView
          keyboardShouldPersistTaps="handled"
          keyboardDismissMode="on-drag"
          refreshControl={
            onRefresh ? (
              <RefreshControl
                refreshing={refreshing}
                onRefresh={onRefresh}
                tintColor={pal.fg2}
              />
            ) : undefined
          }
          contentContainerStyle={[
            styles.pad,
            {paddingBottom: Math.max(24, insets.bottom + 16)},
          ]}>
          <View style={wide ? styles.centered : undefined}>
            {/* Inline Error Banner when cached content exists */}
            {error && hasContent && (
              <View
                testID="hq-board-error-banner"
                style={[
                  styles.errorBanner,
                  {backgroundColor: tones.dangerBg, borderColor: tones.dangerBorder},
                ]}>
                <SIcon name="topicPitfalls" size={18} color={tones.dangerFg} />
                <Text style={[styles.errorBannerText, {color: tones.dangerFg}]}>
                  {t('Couldn’t refresh. Showing the last update.', '刷新失败，保留上次内容。')}
                </Text>
                {onRefresh && (
                  <TouchableOpacity
                    testID="hq-board-retry"
                    accessibilityRole="button"
                    activeOpacity={0.7}
                    onPress={onRefresh}
                    style={[
                      styles.retryBtn,
                      {backgroundColor: pal.surface, borderColor: tones.dangerBorder},
                    ]}>
                    <Text style={[styles.retryBtnText, {color: tones.dangerFg}]}>
                      {t('Retry', '重试')}
                    </Text>
                  </TouchableOpacity>
                )}
              </View>
            )}

            {/* Explicit Loading state (never flash empty) */}
            {loading && !hasContent && !error && (
              <View testID="hq-board-loading" style={styles.stateBox}>
                <LoadingMark
                  size={28}
                  color={pal.fg2}
                  accessibilityLabel={t('Loading situation board', '正在加载态势板')}
                />
                <Text style={[styles.stateTitle, {color: pal.fg2}]}>
                  {t('Loading situation board…', '正在加载态势板…')}
                </Text>
              </View>
            )}

            {/* Explicit Error state with Retry */}
            {error && !hasContent && (
              <View
                testID="hq-board-error"
                style={[
                  styles.errorCard,
                  {backgroundColor: tones.dangerBg, borderColor: tones.dangerBorder},
                ]}>
                <SIcon name="topicPitfalls" size={24} color={tones.dangerFg} />
                <Text style={[styles.errorCardTitle, {color: tones.dangerFg}]}>
                  {t('Couldn’t load situation board', '暂时无法加载态势板')}
                </Text>
                <Text style={[styles.errorCardSub, {color: pal.fg2}]}>
                  {t(
                    'Check your connection to the host server and try again.',
                    '请检查与主机的连接后重试。',
                  )}
                </Text>
                {onRefresh && (
                  <TouchableOpacity
                    testID="hq-board-retry"
                    accessibilityRole="button"
                    activeOpacity={0.75}
                    onPress={onRefresh}
                    style={[
                      styles.errorCardBtn,
                      {backgroundColor: tones.dangerFill},
                    ]}>
                    <Text style={[styles.errorCardBtnText, {color: tones.dangerOnFill}]}>
                      {t('Retry', '重试')}
                    </Text>
                  </TouchableOpacity>
                )}
              </View>
            )}

            {/* True Empty State (only after settled without error) */}
            {!loading && !error && !hasContent && (
              <Text testID="hq-board-empty" style={[styles.sub, styles.emptyText, {color: pal.fg2}]}>
                {t('No situation board notes yet.', '态势板暂时没有记录。')}
              </Text>
            )}

            {/* Body: Structured Briefing / Raw / Legacy Outline */}
            {hasContent &&
              (hasStructured
                ? mode === 'raw'
                  ? renderRawView()
                  : renderExecutiveView()
                : renderLegacyOutline())}
          </View>
        </ScrollView>
      </View>
      ) : null}
    </Modal>
  );
}

export {parseBoardSections};

const styles = StyleSheet.create({
  root: {flex: 1},
  centered: {width: '100%', maxWidth: READING_WIDTH, alignSelf: 'center'},
  head: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 16,
    paddingVertical: 12,
    gap: 12,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  mid: {flex: 1, minWidth: 0},
  title: {fontSize: 17, fontWeight: '700'},
  sub: {fontSize: 12, marginTop: 4},
  freshnessRow: {flexDirection: 'row', alignItems: 'center', flexWrap: 'wrap', marginTop: 4},
  freshnessBadge: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: 8,
    paddingVertical: 3,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
  },
  freshnessDot: {width: 6, height: 6, borderRadius: 3},
  freshnessText: {fontSize: 11.5, fontWeight: '600'},
  headActions: {flexDirection: 'row', alignItems: 'center', gap: 8},
  iconBtn: {
    width: 36,
    height: 36,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
  close: {
    minHeight: 36,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 8,
    paddingHorizontal: 12,
    paddingVertical: 8,
    alignItems: 'center',
    justifyContent: 'center',
  },
  closeText: {fontSize: 13, fontWeight: '600'},

  toolbarWrap: {
    paddingHorizontal: 16,
    paddingVertical: 10,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  toolbarInner: {width: '100%', gap: 8},
  segTrack: {
    flexDirection: 'row',
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 3,
    gap: 4,
  },
  segBtn: {
    flex: 1,
    minHeight: 32,
    borderRadius: 7,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: 'transparent',
    alignItems: 'center',
    justifyContent: 'center',
    paddingVertical: 6,
  },
  segText: {fontSize: 13},
  weightBold: {fontWeight: '700'},
  weightMedium: {fontWeight: '500'},
  searchBox: {
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 10,
    paddingHorizontal: 12,
    minHeight: 40,
    gap: 8,
  },
  searchInput: {flex: 1, fontSize: 14, paddingVertical: 8},
  clearBtn: {paddingHorizontal: 4, paddingVertical: 4},
  clearText: {fontSize: 12.5, fontWeight: '600'},
  filterRow: {flexDirection: 'row', alignItems: 'center', gap: 8},
  filterPill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    minHeight: 34,
    paddingHorizontal: 12,
    paddingVertical: 6,
    borderRadius: 16,
    borderWidth: StyleSheet.hairlineWidth,
  },
  filterPillText: {fontSize: 12.5},
  filterCount: {fontSize: 11.5, fontVariant: ['tabular-nums'], fontWeight: '600'},

  pad: {paddingHorizontal: 16, paddingVertical: 12},
  emptyText: {textAlign: 'center', paddingVertical: 32},

  stateBox: {
    alignItems: 'center',
    justifyContent: 'center',
    paddingVertical: 48,
    gap: 12,
  },
  stateTitle: {fontSize: 14, fontWeight: '500'},
  errorCard: {
    borderWidth: 1,
    borderRadius: 14,
    padding: 20,
    alignItems: 'center',
    gap: 8,
    marginVertical: 16,
  },
  errorCardTitle: {fontSize: 15, fontWeight: '700', textAlign: 'center'},
  errorCardSub: {fontSize: 13, lineHeight: 19, textAlign: 'center'},
  errorCardBtn: {
    marginTop: 8,
    minHeight: 44,
    paddingHorizontal: 20,
    paddingVertical: 10,
    borderRadius: 10,
    alignItems: 'center',
    justifyContent: 'center',
  },
  errorCardBtnText: {fontSize: 14, fontWeight: '700'},
  errorBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    borderWidth: 1,
    borderRadius: 12,
    paddingHorizontal: 12,
    paddingVertical: 10,
    marginBottom: 12,
  },
  errorBannerText: {flex: 1, fontSize: 13, fontWeight: '600'},
  retryBtn: {
    minHeight: 34,
    paddingHorizontal: 12,
    paddingVertical: 6,
    borderRadius: 8,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  retryBtnText: {fontSize: 12.5, fontWeight: '700'},

  execWrap: {gap: 16},
  kpiGrid: {flexDirection: 'row', flexWrap: 'wrap', gap: 8},
  kpiRow: {flexWrap: 'nowrap'},
  kpiTile: {
    borderRadius: 12,
    borderWidth: 1,
    paddingHorizontal: 12,
    paddingVertical: 10,
    minHeight: 68,
    justifyContent: 'space-between',
    gap: 4,
  },
  kpiHalf: {flexGrow: 1, flexBasis: '47%', minWidth: 0},
  kpiQuarter: {flex: 1, minWidth: 0},
  kpiLabel: {fontSize: 11.5, fontWeight: '600'},
  kpiVal: {fontSize: 22, fontWeight: '700', fontVariant: ['tabular-nums']},
  kpiHealthVal: {fontSize: 13.5, lineHeight: 18, fontWeight: '700'},

  reconcileBanner: {
    borderWidth: 1,
    borderRadius: 12,
    padding: 12,
    flexDirection: 'row',
    alignItems: 'center',
    flexWrap: 'wrap',
    gap: 10,
  },
  reconcileTextCol: {flex: 1, minWidth: 180, gap: 2},
  reconcileTitle: {fontSize: 13, fontWeight: '700'},
  reconcileSub: {fontSize: 12},
  reconcileBtn: {
    minHeight: 36,
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: 8,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  reconcileBtnText: {fontSize: 12.5, fontWeight: '700'},

  decisionZone: {
    borderWidth: 1,
    borderRadius: 14,
    padding: 12,
    gap: 10,
  },
  decisionList: {gap: 10},
  decisionCard: {
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 10,
    padding: 12,
    gap: 8,
  },
  decisionMetaRow: {flexDirection: 'row', alignItems: 'center', flexWrap: 'wrap', gap: 8},
  decisionNumBadge: {
    paddingHorizontal: 7,
    paddingVertical: 2,
    borderRadius: 6,
    borderWidth: StyleSheet.hairlineWidth,
  },
  decisionNumText: {fontSize: 11.5, fontWeight: '700', fontFamily: MONO_FONT},
  decisionHeadline: {fontSize: 14.5, lineHeight: 20, fontWeight: '700'},
  decisionDetail: {fontSize: 13, lineHeight: 19},
  decisionActions: {
    flexDirection: 'row',
    alignItems: 'center',
    flexWrap: 'wrap',
    gap: 8,
    marginTop: 4,
  },
  decisionPrimaryBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
    minHeight: 40,
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: 9,
  },
  decisionPrimaryText: {fontSize: 13, fontWeight: '700'},
  decisionSecondaryBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    minHeight: 40,
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: 9,
    borderWidth: 1,
  },
  decisionSecondaryText: {fontSize: 13, fontWeight: '700'},

  zoneSection: {gap: 10},
  zoneHeadRow: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 8},
  zoneLabel: {fontSize: 11.5, fontWeight: '700', letterSpacing: 0.6},
  zoneHeading: {fontSize: 15, fontWeight: '700'},
  cardStack: {gap: 8},

  paneCard: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    overflow: 'hidden',
  },
  paneHeadRow: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingRight: 10,
    gap: 8,
  },
  paneToggleArea: {
    flex: 1,
    minWidth: 0,
    minHeight: 48,
    flexDirection: 'row',
    alignItems: 'center',
    paddingLeft: 12,
    paddingVertical: 10,
    gap: 8,
  },
  paneTitleCol: {flex: 1, minWidth: 0, gap: 4},
  paneTitleLine: {flexDirection: 'row', alignItems: 'center', flexWrap: 'wrap', gap: 6},
  paneTitle: {fontSize: 14, fontWeight: '700', flexShrink: 1},
  panePreview: {fontSize: 12.5, lineHeight: 18},
  monoPill: {
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: 6,
    borderWidth: StyleSheet.hairlineWidth,
  },
  monoPillText: {fontSize: 11, fontWeight: '700', fontFamily: MONO_FONT},
  metaPill: {
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: 6,
  },
  metaPillText: {fontSize: 11, fontWeight: '600'},
  statusBadge: {
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: 6,
    borderWidth: StyleSheet.hairlineWidth,
  },
  statusBadgeText: {fontSize: 11, fontWeight: '700'},
  jumpBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    minHeight: 34,
    paddingHorizontal: 10,
    paddingVertical: 6,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
  },
  jumpBtnText: {fontSize: 12, fontWeight: '700', fontFamily: MONO_FONT},
  paneDetail: {
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 12,
    paddingVertical: 10,
    gap: 8,
  },
  detailRow: {gap: 2},
  detailLabel: {fontSize: 11, fontWeight: '700', textTransform: 'uppercase', letterSpacing: 0.4},
  detailValue: {fontSize: 13.5, lineHeight: 19},
  callNote: {
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 8,
    padding: 10,
    gap: 4,
  },
  callNoteLabel: {fontSize: 11.5, fontWeight: '700'},
  callNoteBody: {fontSize: 13.5, lineHeight: 19},

  untrackedBox: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 12,
    gap: 8,
  },
  untrackedHead: {fontSize: 12, fontWeight: '700'},
  untrackedChips: {flexDirection: 'row', flexWrap: 'wrap', gap: 8},
  untrackedChip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: 10,
    paddingVertical: 6,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
    maxWidth: 220,
  },

  drawerWrap: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    overflow: 'hidden',
  },
  drawerHead: {
    flexDirection: 'row',
    alignItems: 'center',
    minHeight: 44,
    paddingHorizontal: 12,
    paddingVertical: 10,
    gap: 8,
  },
  drawerTitle: {flex: 1, fontSize: 13, fontWeight: '600'},
  drawerBody: {paddingHorizontal: 10, paddingBottom: 10, gap: 8},

  handoffGroup: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    overflow: 'hidden',
  },
  handoffGroupHead: {
    flexDirection: 'row',
    alignItems: 'center',
    minHeight: 48,
    paddingHorizontal: 12,
    paddingVertical: 10,
    gap: 8,
  },
  handoffGroupTitle: {flex: 1, minWidth: 0, fontSize: 14, fontWeight: '700'},
  handoffGroupBody: {borderTopWidth: StyleSheet.hairlineWidth},
  handoffEntry: {paddingHorizontal: 12, paddingVertical: 10, gap: 8},
  handoffEntryHead: {
    flexDirection: 'row',
    alignItems: 'center',
    minHeight: 32,
    gap: 8,
  },
  timePill: {
    paddingHorizontal: 7,
    paddingVertical: 2,
    borderRadius: 6,
  },
  timePillText: {fontSize: 11.5, fontWeight: '700', fontFamily: MONO_FONT},
  handoffHeadline: {flex: 1, minWidth: 0, fontSize: 13.5, lineHeight: 19, fontWeight: '600'},
  handoffPanesRow: {flexDirection: 'row', flexWrap: 'wrap', gap: 6, paddingLeft: 4},
  handoffEntryBody: {paddingTop: 4},
  handoffRawGroupBody: {paddingHorizontal: 12, paddingVertical: 10},

  standingCard: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    overflow: 'hidden',
  },
  standingHead: {
    flexDirection: 'row',
    alignItems: 'center',
    minHeight: 44,
    paddingHorizontal: 12,
    paddingVertical: 10,
    gap: 8,
  },
  standingLabel: {flex: 1, minWidth: 0, fontSize: 13.5, fontWeight: '700'},
  standingBody: {
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: 12,
    paddingVertical: 10,
  },
  extraCard: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 12,
    gap: 8,
  },
  extraTitle: {fontSize: 14, fontWeight: '700'},

  footerRow: {alignItems: 'center', paddingTop: 4},
  footerBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
    minHeight: 44,
    paddingHorizontal: 16,
    paddingVertical: 10,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
  },
  footerBtnText: {fontSize: 13, fontWeight: '600'},

  rawCard: {
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 14,
  },

  // Legacy outline styles
  ask: {
    borderWidth: 1,
    borderRadius: 12,
    paddingHorizontal: 12,
    paddingVertical: 10,
    marginBottom: 12,
    gap: 6,
  },
  askHead: {fontSize: 11, fontWeight: '700', letterSpacing: 0.6},
  askGroup: {fontSize: 12, fontWeight: '700', paddingTop: 8, paddingBottom: 4},
  askItem: {
    paddingVertical: 10,
    borderTopWidth: StyleSheet.hairlineWidth,
    gap: 8,
  },
  askRowTop: {flexDirection: 'row', alignItems: 'flex-start', gap: 8},
  askNum: {fontSize: 12.5, fontWeight: '700', fontFamily: MONO_FONT, paddingTop: 2},
  askBody: {flex: 1, minWidth: 0},
  paneStrip: {gap: 8, paddingBottom: 12},
  paneChip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: 10,
    paddingVertical: 7,
    minHeight: 36,
    borderRadius: 9,
    borderWidth: StyleSheet.hairlineWidth,
    maxWidth: 190,
  },
  paneDot: {width: 7, height: 7, borderRadius: 4},
  paneChipId: {fontSize: 12, fontWeight: '700', fontVariant: ['tabular-nums']},
  paneChipLabel: {fontSize: 12, flexShrink: 1},
  sec: {borderTopWidth: StyleSheet.hairlineWidth, paddingTop: 2},
  secHead: {flexDirection: 'row', alignItems: 'center', minHeight: 52, paddingVertical: 12, gap: 10},
  secTitle: {flex: 1, minWidth: 0, fontSize: 16, fontWeight: '700', lineHeight: 22},
  count: {fontSize: 11, fontWeight: '600', fontVariant: ['tabular-nums']},
  countBox: {
    minWidth: 24,
    alignItems: 'center',
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
  },
  secBody: {paddingBottom: 10},
  bulkRow: {flexDirection: 'row', justifyContent: 'flex-end', paddingBottom: 4},
  bulkBtn: {paddingVertical: 4, paddingHorizontal: 4},
  bulkText: {fontSize: 12, fontWeight: '600'},
  kid: {borderTopWidth: StyleSheet.hairlineWidth, marginLeft: 12},
  kidHead: {flexDirection: 'row', alignItems: 'center', minHeight: 48, paddingVertical: 12, gap: 10},
  kidTitle: {flex: 1, minWidth: 0, fontSize: 14, fontWeight: '600', lineHeight: 20},
  kidBody: {paddingBottom: 8},
});
