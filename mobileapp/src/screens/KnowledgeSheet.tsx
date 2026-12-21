// KnowledgeSheet — reading and closing out HQ's knowledge base from the phone
// (hq-knowledge-on-phone).
//
// The base is HQ's long-term memory: on this machine 330 entries across 7 topics. A phone
// cannot be a browser for that and should not try. It answers three questions in order,
// and the order is the design:
//
//   1. WHAT DOES IT OWE ME. The promotion queue leads. HQ judged these entries
//      charter-level and wrote an export brief for each; carrying one somewhere durable is
//      the ONLY step of the whole knowledge lifecycle that blocks on a person, and `land`
//      is a fact only that person holds. Oldest first, because the oldest is the one
//      rotting, and marked overdue at the same floor `gtmux doctor` uses.
//   2. WHAT DID IT JUST LEARN. A wrong entry is not inert — it is echoed into every
//      dispatch, so it repeats. Spot-checking recent writes is cheap and is reading, which
//      is what a phone is for.
//   3. WHERE IS EVERYTHING. Topics with counts, empties dropped.
//
// Two actions, both one short line of text: mark a promotion landed, retire a wrong entry.
// Writing an entry is deliberately absent — prose typed on a phone is how a knowledge base
// fills with entries nobody wants to read.
//
// Placement rules live in knowledgeModel.ts and are tested there; this file draws.

import React from 'react';
import {
  defaultKnowledgeReason,
  formatTopicDisplay,
  isStandingKnowledgeUse,
  knowledgeTopicColors,
  knowledgeTopicVisual,
  knowledgeUsage,
  standingRuleScopeCards,
  standingRulesExplanation,
  type StandingRuleScope,
} from './knowledgePresentation';
import {SIcon} from '../ui/SettingsIcons';
import {DisclosureChevron} from '../ui/DisclosureChevron';
import {buildKnowledgeWriteupPrompt} from '../ui/hqPrompt';
import {
  FlatList,
  Keyboard,
  KeyboardAvoidingView,
  Modal,
  Platform,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import {SafeAreaProvider, SafeAreaView} from 'react-native-safe-area-context';
import {HoverPressable} from '../ui/HoverPressable';
import {LoadingMark} from '../ui/LoadingMark';
import {ApiError, KnowledgeAct, KnowledgeEntry, KnowledgeIndex, KnowledgeReviseRequest, KnowledgeReviseResult, KnowledgeRevisionRow} from '../api/client';
import type {
  HQCalibrationFeedbackItem,
  HQCalibrationOmissionRequest,
  HQCalibrationOmissionResponse,
  HQCalibrationOverrideMode,
  HQCalibrationOverrideRequest,
  HQCalibrationSnapshot,
} from '../api/hqWorkspace';
import {HQCalibrationSection, type HQCalibrationErrorKind} from './HQCalibrationSection';
import {KnowledgeEntryReader} from './KnowledgeEntryReader';
import {useKnowledgeEntryRead} from './useKnowledgeEntryRead';
import {BRAND, ERRORED_COLOR, MONO_FONT, Palette, StatusColor} from '../ui/theme';
import {relTime} from './hqZones';
import {SizeClass} from '../ui/layout';
import {KeyBus} from '../keys/bus';
import {useModalEscape} from '../keys/useModalEscape';
import {
  KnowledgeFilter,
  KnowledgeSort,
  KnowledgeView,
  buildKnowledgeView,
  entriesOfTopic,
  filterEntriesByFacet,
  landPrompt,
  withdrawPrompt,
  carryPrompt,
  matchEntries,
  resolveEntry,
  retirePrompt,
  splitTitleKey,
  displayTitle,
} from './knowledgeModel';
import {MODAL_ORIENTATIONS} from '../ui/modalOrientations';

function localizeKnowledgeError(raw: string | undefined, zh: boolean): string {
  const msg = (raw ?? '').trim();
  if (!msg) {
    return zh ? '操作未完成，请稍后重试。' : 'Could not complete this action. Please try again.';
  }
  if (/no pending promotion/i.test(msg)) {
    return zh
      ? '该条目当前没有待确认的规则提议，请刷新后查看。'
      : 'This entry has no pending promotion to land. Refresh and check again.';
  }
  if (/revision|conflict|stale|already landed|changed/i.test(msg)) {
    return zh
      ? '条目内容已变化，请重新打开核对后再试。'
      : 'This entry changed since you opened it. Reopen it and try again.';
  }
  if (/HTTP (404|501|503)\b/i.test(msg)) {
    return zh
      ? '当前主机版本暂不支持此功能，请升级 gtmux 后重试。'
      : 'This feature is not supported on the connected host version. Upgrade gtmux and try again.';
  }
  if (/no live entry|not found/i.test(msg)) {
    return zh ? '未找到对应的有效条目，可能已被归档。' : msg;
  }
  if (/network|fetch|timeout|timed out|aborted/i.test(msg)) {
    return zh
      ? '无法连接服务器，请检查连接后重试。'
      : 'Could not reach the server. Check the connection and try again.';
  }
  if (/HTTP 401\b|unauthorized/i.test(msg)) {
    return zh
      ? '配对凭据已失效，请前往「设置」重新配对。'
      : 'Pairing is no longer accepted. Pair again in Settings.';
  }
  if (/401|403|forbidden/i.test(msg)) {
    return zh
      ? '当前设备没有权限执行此操作。'
      : 'This device is not authorized to perform this action.';
  }
  if (/HTTP 5\d\d\b|^hq\/calibration\b/i.test(msg)) {
    return zh
      ? '服务器未能完成这次操作，请稍后重试。'
      : 'Could not complete this calibration request. Please try again.';
  }
  if (zh && /^[\x20-\x7e]+$/.test(msg)) {
    return '服务器未能完成这次操作，请刷新后重试。';
  }
  return msg;
}

function classifyCalibrationError(
  err: unknown,
  zh: boolean,
): {kind: HQCalibrationErrorKind; message: string} {
  const raw = err instanceof Error ? err.message : undefined;
  const status = err instanceof ApiError ? err.status : undefined;
  if (
    status === 404 ||
    status === 501 ||
    status === 503 ||
    (raw && /HTTP (404|501|503)\b/i.test(raw))
  ) {
    return {
      kind: 'unsupported',
      message: zh
        ? '当前主机版本暂不支持 HQ 调教接口（需要 gtmux v1.0.255 及以上），请升级主机端。'
        : 'HQ Calibration is unavailable on this host version (requires gtmux v1.0.255 or later). Upgrade gtmux on the host.',
    };
  }
  if (status === 401 || (raw && /HTTP 401\b|unauthorized/i.test(raw))) {
    return {
      kind: 'unauthorized',
      message: zh
        ? '配对凭据已失效，请前往「设置」重新配对后再使用 HQ 调教。'
        : 'Pairing is no longer accepted. Pair again in Settings to access HQ Calibration.',
    };
  }
  if (status === 403 || (raw && /HTTP 403\b|forbidden/i.test(raw))) {
    return {
      kind: 'forbidden',
      message: zh
        ? 'HQ 调教仅对所有者设备开放。'
        : 'HQ Calibration requires an owner connection.',
    };
  }
  return {
    kind: 'error',
    message: localizeKnowledgeError(raw, zh),
  };
}

function TopicPill({topic, pal, zh, pillTestID}: {topic: string; pal: Palette; zh: boolean; pillTestID?: string}) {
  const visual = knowledgeTopicVisual(topic);
  const colors = knowledgeTopicColors(topic, pal);
  return (
    <View testID={pillTestID} style={[styles.topicPill, {backgroundColor: colors.bg, borderColor: colors.border}]}>
      <SIcon name={visual.icon} size={12} color={colors.ink} />
      <Text style={[styles.topicPillText, {color: colors.ink}]} numberOfLines={1}>
        {formatTopicDisplay(topic, zh)}
      </Text>
    </View>
  );
}

/**
 * EntryTitle draws HQ's "key + prose" title as what it is: an identifier and a sentence.
 * A title with no key renders as one run, unchanged.
 */
function EntryTitle({title, id, style, lines, wrapStyle}: {
  title: string;
  id: string;
  pal: Palette;
  style: object;
  keyStyle: object;
  lines?: number;
  wrapStyle?: object;
}) {
  const {rest} = splitTitleKey(title, id);
  return <Text style={[style, wrapStyle]} numberOfLines={lines}>{rest}</Text>;
}

// An entry pane REMEMBERS where it was opened from. Back used to always land on the
// index, so opening the fourth entry of a 164-entry topic and coming back put you at the
// top of a different screen — the topic you were reading was simply gone.
type Pane =
  | {kind: 'index'}
  | {kind: 'topic'; name: string}
  | {kind: 'entry'; id: string; from: {kind: 'index'} | {kind: 'topic'; name: string}};
type PendingKind = 'land' | 'retire' | 'withdraw' | 'carry' | 'promote' | 'feedback' | 'dismiss';
type Pending = {
  kind: PendingKind;
  id: string;
  revision?: string;
  sensitive?: boolean;
  scope?: object;
} | null;

const DEFAULT_CAPTURE_TOPICS = ['pitfalls', 'workflows', 'best-practices', 'corrections', 'accounts', 'environment'];

/** How many entries an expanded topic shows before "All N". A glance, not the list. */
const TOPIC_PEEK = 5;

export interface KnowledgeSheetProps {
  visible: boolean;
  index: KnowledgeIndex;
  indexLoading?: boolean;
  indexError?: boolean;
  nowSecs: number;
  pal: Palette;
  zh: boolean;
  onClose: () => void;
  onRefreshIndex?: () => void;
  loadEntry: (id: string, signal?: AbortSignal, opts?: {reveal?: boolean}) => Promise<KnowledgeEntry | null>;
  /** Optional server-side full-text body search backing GET /api/hq/knowledge?q=... */
  searchEntries?: (q: string, signal?: AbortSignal) => Promise<KnowledgeEntry[]>;
  /** Route a revision or candidate write-up prompt back into the HQ composer. */
  onAskHQ?: (prompt: string) => void;
  /** Queue a concise lesson note via POST /api/hq/knowledge/capture. */
  onCapture?: (topic: string, lesson: string) => Promise<{ok: true} | {ok: false; error: string}>;
  /** Optimistic CAS in-place edit via POST /api/hq/knowledge/revise. */
  onRevise?: (req: KnowledgeReviseRequest) => Promise<KnowledgeReviseResult>;
  /** Read-only revision lineage via GET /api/hq/knowledge/history. */
  loadHistory?: (id: string, signal?: AbortSignal) => Promise<KnowledgeRevisionRow[]>;
  /** The actual API client identity; changing servers retires the reader and pending form. */
  readScope?: object;
  /** Open straight onto this entry (hq-acts-readable: an act's row leads here). `at` changes per request. */
  openAt?: {id: string; at: number} | null;
  act: (a: KnowledgeAct) => Promise<{ok: true} | {ok: false; error: string}>;
  /** The shell hosting the sheet: 'regular' shows list | entry side by side. */
  layout?: SizeClass;
  /** Optional initial segment when opening the sheet ('knowledge' | 'calibration'). */
  initialTab?: 'knowledge' | 'calibration';
  /** Monotonic timestamp token so repeated deep-links to a tab re-select it. */
  initialTabAt?: number;
  /** Fetch HQ calibration snapshot (GET /api/hq/calibration). */
  loadCalibration?: (signal?: AbortSignal) => Promise<HQCalibrationSnapshot>;
  /** Update per-category HQ proactivity override (POST /api/hq/calibration/override). */
  onOverrideCalibration?: (req: HQCalibrationOverrideRequest) => Promise<HQCalibrationSnapshot>;
  /** Report an HQ missed alert (POST /api/hq/calibration/omission). */
  onReportOmission?: (req: HQCalibrationOmissionRequest) => Promise<HQCalibrationOmissionResponse>;
}

/** Two-column KnowledgeSheet fits at >= 680pt so iPad portrait pageSheets stay split comfortably. */
export function knowledgeSplitFits(layout: SizeClass, sheetWidth: number): boolean {
  return layout === 'regular' && (sheetWidth === 0 || sheetWidth >= 680);
}

export function KnowledgeSheet({visible, index, nowSecs, pal, zh, onClose, onRefreshIndex, loadEntry, searchEntries, onAskHQ, onCapture, onRevise, loadHistory, act, layout = 'compact', openAt, indexLoading = false, indexError = false, readScope, initialTab, initialTabAt, loadCalibration, onOverrideCalibration, onReportOmission}: KnowledgeSheetProps) {
  // The regular shell (D11): when the presented sheet itself is wide enough (>=680pt),
  // keep the list on the left and the open entry on the right; a narrower sheet
  // falls back to single-column navigation so the reading pane is never cramped.
  const regular = layout === 'regular';
  const [sheetWidth, setSheetWidth] = React.useState(0);
  const split = knowledgeSplitFits(layout, sheetWidth);
  const t = (en: string, cn: string) => (zh ? cn : en);
  const [pane, setPane] = React.useState<Pane>({kind: 'index'});
  const [activeTab, setActiveTab] = React.useState<'knowledge' | 'calibration'>(initialTab ?? 'knowledge');
  const [calibration, setCalibration] = React.useState<HQCalibrationSnapshot | null>(null);
  const [calibrationLoading, setCalibrationLoading] = React.useState(false);
  const [calibrationError, setCalibrationError] = React.useState<string | null>(null);
  const [calibrationErrorKind, setCalibrationErrorKind] = React.useState<HQCalibrationErrorKind | null>(null);
  const [calibrationBusyCategory, setCalibrationBusyCategory] = React.useState<string | null>(null);
  const [calibrationSubmittingOmission, setCalibrationSubmittingOmission] = React.useState(false);
  const [savingFeedbackId, setSavingFeedbackId] = React.useState<string | null>(null);
  const [savedFeedbackIds, setSavedFeedbackIds] = React.useState<Set<string>>(new Set());
  const calibrationSeq = React.useRef(0);
  const calibrationAbort = React.useRef<AbortController | null>(null);
  const loadCalibrationRef = React.useRef(loadCalibration);
  loadCalibrationRef.current = loadCalibration;
  const zhRef = React.useRef(zh);
  zhRef.current = zh;
  const hasLoadCalibration = !!loadCalibration;
  const lastHandledOpenAtRef = React.useRef<number | undefined>(undefined);
  const lastInitialTabAtRef = React.useRef<number | undefined>(undefined);
  const showCalibrationTab = hasLoadCalibration || initialTab === 'calibration';
  const {value: entry, loading, error: entryError, read: readEntry, clear: clearEntry} = useKnowledgeEntryRead(loadEntry, readScope, visible);
  const currentScope = React.useRef({scope: readScope, visible, entry: pane.kind === 'entry' ? pane.id : ''});
  currentScope.current = {scope: readScope, visible, entry: pane.kind === 'entry' ? pane.id : ''};
  const [pending, setPending] = React.useState<Pending>(null);
  // What someone typed. Non-empty replaces the index with results — the index IS the
  // browse affordance, so showing both would be two answers to one question.
  const [query, setQuery] = React.useState('');
  const [sortMode, setSortMode] = React.useState<KnowledgeSort>('recent');
  const [facet, setFacet] = React.useState<KnowledgeFilter>('all');
  const [candidatesOpen, setCandidatesOpen] = React.useState(false);
  const [serverMatches, setServerMatches] = React.useState<{query: string; entries: KnowledgeEntry[]}>({query: '', entries: []});
  const findRef = React.useRef<TextInput>(null);
  React.useEffect(() => {
    if (!visible) return;
    return KeyBus.capture('panes.search', () => {
      setPane(p => (p.kind === 'entry' ? {...p, from: {kind: 'index'}} : {kind: 'index'}));
      requestAnimationFrame(() => findRef.current?.focus());
    });
  }, [visible]);
  // The explainer under "waiting on you" is four lines about what a promotion IS. It is
  // read once; standing there forever it is just height. Closed by default, one tap away.
  const [whyOpen, setWhyOpen] = React.useState(false);
  const [draft, setDraft] = React.useState('');
  const [promoteAudience, setPromoteAudience] = React.useState<StandingRuleScope>('hq');
  const [promoteRepo, setPromoteRepo] = React.useState('');
  const [captureOpen, setCaptureOpen] = React.useState(false);
  const [captureTopic, setCaptureTopic] = React.useState('pitfalls');
  const [captureLesson, setCaptureLesson] = React.useState('');
  const [captureBusy, setCaptureBusy] = React.useState(false);
  const [captureError, setCaptureError] = React.useState<string | null>(null);
  const [syncBusy, setSyncBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [done, setDone] = React.useState<string | null>(null);
  const [busy, setBusy] = React.useState(false);
  const submitting = React.useRef(false);
  const revealedIdsRef = React.useRef<Set<string>>(new Set());

  React.useEffect(() => {
    if (!done) return;
    const timer = setTimeout(() => setDone(null), 3500);
    return () => clearTimeout(timer);
  }, [done]);

  // The act bar is the one thing here you type into, and it sits at the bottom. A
  // KeyboardAvoidingView is the usual answer and it is WRONG inside a pageSheet: it
  // measures against the screen while the sheet is inset from it, so on the simulator it
  // lifted the bar by less than the keyboard and left exactly the input behind. The
  // keyboard's own reported height is in screen coordinates and the sheet is anchored to
  // the screen's bottom edge, so using it directly is both simpler and correct.
  const [kbHeight, setKbHeight] = React.useState(0);
  React.useEffect(() => {
    const showEvent = Platform.OS === 'ios' ? 'keyboardWillShow' : 'keyboardDidShow';
    const hideEvent = Platform.OS === 'ios' ? 'keyboardWillHide' : 'keyboardDidHide';
    const show = Keyboard.addListener(showEvent, e => setKbHeight(e.endCoordinates.height));
    const hide = Keyboard.addListener(hideEvent, () => setKbHeight(0));
    return () => {
      show.remove();
      hide.remove();
    };
  }, []);

  const view: KnowledgeView = React.useMemo(() => buildKnowledgeView(index, nowSecs), [index, nowSecs]);
  const listPane: Pane = pane.kind === 'entry' ? pane.from : pane;
  const scopedEntries = React.useMemo(
    () => (listPane.kind === 'topic' ? entriesOfTopic(view, listPane.name) : filterEntriesByFacet(view.entries, facet)),
    [view, listPane, facet],
  );
  const localResults = React.useMemo(() => matchEntries(scopedEntries, query), [scopedEntries, query]);
  const searching = query.trim() !== '';

  // Debounced server-side body search so keywords inside entry bodies also surface.
  React.useEffect(() => {
    const trimmed = query.trim();
    if (!visible || !searchEntries || trimmed.length < 2) {
      setServerMatches({query: '', entries: []});
      return;
    }
    const controller = new AbortController();
    const timer = setTimeout(() => {
      searchEntries(trimmed, controller.signal)
        .then(found => {
          if (!controller.signal.aborted) setServerMatches({query: trimmed, entries: found});
        })
        .catch(() => {});
    }, 220);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [query, visible, searchEntries, readScope]);

  const {results, bodyMatchedIds} = React.useMemo(() => {
    const trimmed = query.trim();
    if (!trimmed) return {results: [] as KnowledgeEntry[], bodyMatchedIds: new Set<string>()};
    const seen = new Set(localResults.map(e => e.id));
    const merged = [...localResults];
    const bodyIds = new Set<string>();
    if (serverMatches.query === trimmed) {
      const allowed = new Set(scopedEntries.map(e => e.id));
      for (const item of serverMatches.entries) {
        if (!seen.has(item.id) && (listPane.kind !== 'topic' && facet === 'all' || allowed.has(item.id))) {
          seen.add(item.id);
          bodyIds.add(item.id);
          merged.push(item);
        }
      }
    }
    return {results: merged, bodyMatchedIds: bodyIds};
  }, [query, localResults, serverMatches, scopedEntries, listPane.kind, facet]);

  // Where each pane was scrolled to, so coming back puts you where you left.
  //
  // Index/topic offsets survive the dedicated entry reader. The regular list keeps
  // its own offset while another entry is chosen in the adjacent reading column.
  const scroller = React.useRef<ScrollView>(null);
  const flatScroller = React.useRef<FlatList<KnowledgeEntry>>(null);
  const offsets = React.useRef<Record<string, number>>({});
  const paneKey = (p: Pane) => (p.kind === 'topic' ? 'topic:' + p.name : p.kind);
  const here = paneKey(split && pane.kind === 'entry' ? pane.from : pane);
  React.useEffect(() => {
    const y = offsets.current[here] ?? 0;
    const id = requestAnimationFrame(() => {
      scroller.current?.scrollTo({y, animated: false});
      flatScroller.current?.scrollToOffset({offset: y, animated: false});
    });
    return () => cancelAnimationFrame(id);
  }, [here]);

  // Back goes where you came FROM, not to the top of the index.
  const goBack = React.useCallback(() => {
    if (split) {
      // Return the left column from a topic back to the index while keeping any open entry visible.
      setPane(p => (p.kind === 'entry' ? {...p, from: {kind: 'index'}} : {kind: 'index'}));
      return;
    }
    clearEntry();
    setPane(p => (p.kind === 'entry' ? p.from : {kind: 'index'}));
  }, [clearEntry, split]);

  // Which topics are expanded in the index. A topic is a list you want to glance into,
  // and drilling in for a look cost a screen change and lost your place in the index.
  const [openTopics, setOpenTopics] = React.useState<Set<string>>(new Set());
  const toggleTopic = React.useCallback((name: string) => {
    setOpenTopics(prev => {
      const next = new Set(prev);
      if (!next.delete(name)) next.add(name);
      return next;
    });
  }, []);

  // Opening the sheet always starts at the top. Resuming where a previous visit left off
  // would put a reader inside one entry with no memory of why.
  React.useEffect(() => {
    clearEntry();
    revealedIdsRef.current.clear();
    setPending(null);
    calibrationAbort.current?.abort();
    calibrationAbort.current = null;
    setCalibration(null);
    setCalibrationLoading(false);
    setCalibrationError(null);
    setCalibrationErrorKind(null);
    setCalibrationBusyCategory(null);
    setCalibrationSubmittingOmission(false);
    setSavingFeedbackId(null);
    setSavedFeedbackIds(new Set());
    if (!visible) return;
    const useInitialTab =
      !!initialTab &&
      (initialTabAt === undefined || lastInitialTabAtRef.current !== initialTabAt);
    if (useInitialTab && initialTabAt !== undefined) {
      lastInitialTabAtRef.current = initialTabAt;
    }
    setActiveTab(useInitialTab ? initialTab : 'knowledge');
    setPane({kind: 'index'});
    setQuery('');
    setSortMode('recent');
    setFacet('all');
    setCandidatesOpen(false);
    setServerMatches({query: '', entries: []});
    setWhyOpen(false);
    setPending(null);
    setCaptureOpen(false);
    setCaptureLesson('');
    setCaptureError(null);
    setError(null);
    setDone(null);
  }, [visible, readScope, clearEntry]); // eslint-disable-line react-hooks/exhaustive-deps

  React.useEffect(() => {
    if (!visible || !initialTab) return;
    if (initialTabAt !== undefined && lastInitialTabAtRef.current === initialTabAt) return;
    if (initialTabAt !== undefined) {
      lastInitialTabAtRef.current = initialTabAt;
    }
    setActiveTab(initialTab);
  }, [visible, initialTab, initialTabAt]);

  const applyCalibrationSnapshot = React.useCallback((snap: HQCalibrationSnapshot) => {
    setCalibration(snap);
    setCalibrationError(null);
    setCalibrationErrorKind(null);
    const liveFeedbackIds = new Set((snap.recent_feedback ?? []).map(item => item.id));
    setSavedFeedbackIds(prev => {
      if (prev.size === 0) return prev;
      let changed = false;
      const next = new Set<string>();
      for (const id of prev) {
        if (liveFeedbackIds.has(id)) next.add(id);
        else changed = true;
      }
      return changed ? next : prev;
    });
  }, []);

  const fetchCalibration = React.useCallback(() => {
    const loader = loadCalibrationRef.current;
    if (!loader) return;
    calibrationAbort.current?.abort();
    const controller = new AbortController();
    calibrationAbort.current = controller;
    const seq = ++calibrationSeq.current;
    const scope = readScope;
    setCalibrationLoading(true);
    setCalibrationError(null);
    setCalibrationErrorKind(null);
    loader(controller.signal)
      .then(snap => {
        if (controller.signal.aborted || calibrationSeq.current !== seq || currentScope.current.scope !== scope) return;
        applyCalibrationSnapshot(snap);
      })
      .catch(err => {
        if (controller.signal.aborted || calibrationSeq.current !== seq || currentScope.current.scope !== scope) return;
        const classified = classifyCalibrationError(err, zhRef.current);
        setCalibrationErrorKind(classified.kind);
        setCalibrationError(classified.message);
      })
      .finally(() => {
        if (calibrationSeq.current === seq) setCalibrationLoading(false);
      });
  }, [applyCalibrationSnapshot, readScope]);

  React.useEffect(() => {
    if (!visible || activeTab !== 'calibration' || !hasLoadCalibration) return;
    fetchCalibration();
    return () => {
      calibrationAbort.current?.abort();
      calibrationAbort.current = null;
    };
  }, [visible, activeTab, hasLoadCalibration, fetchCalibration]);

  const handleCalibrationOverride = React.useCallback(
    async (about: string, mode: HQCalibrationOverrideMode) => {
      if (!onOverrideCalibration || calibrationBusyCategory) return;
      const scope = readScope;
      setCalibrationBusyCategory(about);
      setCalibrationError(null);
      try {
        const nextSnap = await onOverrideCalibration({about, mode});
        if (!currentScope.current.visible || currentScope.current.scope !== scope) return;
        applyCalibrationSnapshot(nextSnap);
        setDone(zh ? '已更新 HQ 主动度设置' : 'HQ calibration updated');
      } catch (err) {
        if (!currentScope.current.visible || currentScope.current.scope !== scope) return;
        const classified = classifyCalibrationError(err, zh);
        if (classified.kind !== 'error') {
          setCalibrationErrorKind(classified.kind);
        }
        setCalibrationError(classified.message);
      } finally {
        if (currentScope.current.scope === scope) setCalibrationBusyCategory(null);
      }
    },
    [applyCalibrationSnapshot, onOverrideCalibration, calibrationBusyCategory, readScope, zh],
  );

  const handleCalibrationOmission = React.useCallback(
    async (req: HQCalibrationOmissionRequest) => {
      if (!onReportOmission || calibrationSubmittingOmission) return;
      const scope = readScope;
      setCalibrationSubmittingOmission(true);
      setCalibrationError(null);
      try {
        const res = await onReportOmission(req);
        if (!currentScope.current.visible || currentScope.current.scope !== scope) return;
        applyCalibrationSnapshot(res.snapshot);
        setDone(zh ? '已记录 HQ 漏报反馈' : 'Omission recorded for HQ calibration');
      } catch (err) {
        if (!currentScope.current.visible || currentScope.current.scope !== scope) return;
        const classified = classifyCalibrationError(err, zh);
        if (classified.kind !== 'error') {
          setCalibrationErrorKind(classified.kind);
        }
        setCalibrationError(classified.message);
        throw err;
      } finally {
        if (currentScope.current.scope === scope) setCalibrationSubmittingOmission(false);
      }
    },
    [applyCalibrationSnapshot, onReportOmission, calibrationSubmittingOmission, readScope, zh],
  );

  const handleSaveFeedbackToKB = React.useCallback(
    async (item: HQCalibrationFeedbackItem) => {
      if (!onCapture || savingFeedbackId) return;
      const scope = readScope;
      const category = (item.about || 'general').trim();
      const prefix =
        item.outcome === 'omission'
          ? `HQ omission (${category}): ${item.what}`
          : `HQ feedback (${category}, ${item.outcome || 'note'}): ${item.what}`;
      const detail = (item.words || item.why || '').trim();
      const lesson = detail ? `${prefix} — ${detail}` : prefix;
      const topic = item.outcome === 'taken' ? 'best-practices' : 'corrections';
      const topicLabel = formatTopicDisplay(topic, zh);
      setSavingFeedbackId(item.id);
      setCalibrationError(null);
      try {
        const res = await onCapture(topic, lesson);
        if (!currentScope.current.visible || currentScope.current.scope !== scope) return;
        if (res.ok) {
          setSavedFeedbackIds(prev => {
            const next = new Set(prev);
            next.add(item.id);
            return next;
          });
          setDone(zh ? `已沉淀为规则（${topicLabel}）` : `Saved to KB (${topicLabel})`);
        } else {
          setCalibrationError(localizeKnowledgeError(res.error, zh));
        }
      } catch (err) {
        if (!currentScope.current.visible || currentScope.current.scope !== scope) return;
        setCalibrationError(localizeKnowledgeError(err instanceof Error ? err.message : undefined, zh));
      } finally {
        if (currentScope.current.scope === scope) setSavingFeedbackId(null);
      }
    },
    [onCapture, savingFeedbackId, readScope, zh],
  );

  const entriesById = React.useMemo(() => new Map(view.entries.map(e => [e.id, e])), [view.entries]);
  const reloadEntry = React.useCallback(
    (id: string) => {
      const meta = entriesById.get(id);
      const isSens = !!(meta?.sensitive || meta?.encrypted || (entry?.id === id && (entry.sensitive || entry.encrypted)));
      if (isSens) {
        readEntry(id, true, revealedIdsRef.current.has(id));
      } else {
        readEntry(id, true);
      }
    },
    [entriesById, entry, readEntry],
  );
  const openEntry = React.useCallback(
    async (id: string) => {
      setPane(prev => ({kind: 'entry', id, from: prev.kind === 'entry' ? prev.from : prev.kind === 'topic' ? {kind: 'topic', name: prev.name} : {kind: 'index'}}));
      const meta = entriesById.get(id);
      if (meta && (meta.sensitive || meta.encrypted)) {
        readEntry(id, false, revealedIdsRef.current.has(id));
      } else {
        readEntry(id);
      }
    },
    [readEntry, entriesById],
  );

  React.useEffect(() => {
    if (!visible || !openAt?.id) return;
    if (lastHandledOpenAtRef.current === openAt.at) return;
    lastHandledOpenAtRef.current = openAt.at;
    setActiveTab('knowledge');
    void openEntry(openAt.id);
  }, [openAt?.at, openAt?.id, visible, openEntry]);

  const submit = React.useCallback(async () => {
    if (!pending || pending.scope !== readScope || submitting.current
      || !currentScope.current.visible || currentScope.current.scope !== readScope) return;
    if (pending.kind !== 'dismiss' && currentScope.current.entry !== pending.id) return;
    // Only `land` requires an explicit factual destination (--ref); all `--why` actions use
    // an optional note and fall back to a clean default audit reason when blank.
    if (pending.kind === 'land' && draft.trim() === '') return;
    if (pending.kind === 'promote' && !pending.sensitive && promoteAudience === 'repo' && promoteRepo.trim() === '') return;
    const note = draft.trim();
    const a: KnowledgeAct =
      pending.kind === 'land'
        ? {op: 'land', id: pending.id, ref: note, revision: pending.revision ?? ''}
        : pending.kind === 'retire'
          ? {op: 'retire', id: pending.id, why: note || defaultKnowledgeReason('retire')}
          : pending.kind === 'withdraw'
            ? {op: 'withdraw', id: pending.id, why: note || defaultKnowledgeReason('withdraw')}
            : pending.kind === 'dismiss'
              ? {op: 'dismiss', id: pending.id, why: note || defaultKnowledgeReason('dismiss')}
              : pending.kind === 'feedback'
                ? {
                    op: 'promote',
                    id: pending.id,
                    audience: 'everyone',
                    why: note || defaultKnowledgeReason('feedback'),
                    carry_now: false,
                  }
                : pending.kind === 'promote'
                  ? {
                      op: 'promote',
                      id: pending.id,
                      audience: pending.sensitive ? 'hq' : promoteAudience,
                      ...(promoteAudience === 'repo' && !pending.sensitive ? {repo: promoteRepo.trim()} : {}),
                      why: note || defaultKnowledgeReason('promote', pending.sensitive ? 'hq' : promoteAudience),
                      carry_now: !pending.sensitive,
                    }
                  : {op: 'carry', id: pending.id};
    submitting.current = true;
    setBusy(true);
    let applied = false;
    try {
    const r = await act(a);
    if (!currentScope.current.visible || currentScope.current.scope !== readScope) return;
    if (pending.kind !== 'dismiss' && currentScope.current.entry !== pending.id) return;
    if (!r.ok) {
      setError(localizeKnowledgeError(r.error, zh));
      return;
    }
    applied = true;
    setPending(null);
    setDraft('');
    setError(null);
    setDone(
      pending.kind === 'land' || pending.kind === 'carry'
        ? zh ? '已记录应用结果' : 'Application recorded'
        : pending.kind === 'feedback'
          ? zh ? '已生成反馈草稿' : 'Feedback draft ready'
          : pending.kind === 'promote'
            ? (a.op === 'promote' && a.carry_now
                ? (zh ? '已设为常驻规则并写入' : 'Rule promoted and applied')
                : (zh ? '已设为 HQ 规则' : 'HQ rule saved'))
            : pending.kind === 'dismiss'
              ? zh ? '已忽略该待整理笔记' : 'Captured note dismissed'
              : pending.kind === 'withdraw'
                ? zh ? '已取消本次安排' : 'Plan cancelled'
                : zh ? '已标记为不再适用' : 'Marked as no longer applicable',
    );
    // A retired entry is gone from the live set, so there is nothing left to look at.
    if (pending.kind === 'retire') {clearEntry(); setPane({kind: 'index'});}
    else if (pending.kind !== 'dismiss') reloadEntry(pending.id);
    } catch {
      if (!currentScope.current.visible || currentScope.current.scope !== readScope) return;
      if (applied) setDone(zh ? '应用记录已保存，内容暂未刷新，请重新打开条目。' : 'Application saved. Reopen the entry to refresh its content.');
      else setError(zh ? '请求未完成，请先刷新核对记录，再决定是否重试。' : 'The request did not complete. Refresh and check the record before retrying.');
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }, [act, draft, pending, promoteAudience, promoteRepo, zh, readScope, clearEntry, reloadEntry]);

  const handleConfirmEntry = React.useCallback(async (id: string) => {
    if (busy || submitting.current) return;
    submitting.current = true;
    setBusy(true);
    try {
      const r = await act({op: 'confirm', id});
      if (!currentScope.current.visible || currentScope.current.scope !== readScope) return;
      if (!r.ok) {
        setError(localizeKnowledgeError(r.error, zh));
        return;
      }
      setDone(zh ? '已确认为正式知识条目' : 'Hypothesis confirmed');
      reloadEntry(id);
    } catch {
      if (currentScope.current.visible && currentScope.current.scope === readScope) {
        setError(zh ? '确认失败，请稍后重试。' : 'Could not confirm this entry. Please try again.');
      }
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }, [act, busy, reloadEntry, readScope, zh]);

  const handleSyncAgents = React.useCallback(async () => {
    if (syncBusy) return;
    setSyncBusy(true);
    try {
      const r = await act({op: 'sync'});
      if (!currentScope.current.visible || currentScope.current.scope !== readScope) return;
      if (!r.ok) {
        setDone(localizeKnowledgeError(r.error, zh));
        return;
      }
      setDone(zh ? '本机 Agent 规则已同步' : 'Local agent rules synced');
    } catch {
      if (currentScope.current.visible && currentScope.current.scope === readScope) {
        setDone(zh ? '同步未能完成，请重试' : 'Sync did not complete. Please retry.');
      }
    } finally {
      setSyncBusy(false);
    }
  }, [act, readScope, syncBusy, zh]);

  const submitCapture = React.useCallback(async () => {
    const clean = captureLesson.trim();
    if (!onCapture || !clean || captureBusy) return;
    setCaptureBusy(true);
    setCaptureError(null);
    try {
      const r = await onCapture(captureTopic, clean);
      if (!currentScope.current.visible || currentScope.current.scope !== readScope) return;
      if (!r.ok) {
        setCaptureError(localizeKnowledgeError(r.error, zh));
        return;
      }
      setCaptureLesson('');
      setCaptureOpen(false);
      setDone(zh ? '已记录，等待 HQ 整理入库' : 'Captured note for HQ');
    } catch {
      if (currentScope.current.visible && currentScope.current.scope === readScope) {
        setCaptureError(zh ? '保存失败，请稍后重试。' : 'Could not save note. Please try again.');
      }
    } finally {
      setCaptureBusy(false);
    }
  }, [captureBusy, captureLesson, captureTopic, onCapture, readScope, zh]);

  const ageOf = (secs?: number) => (secs ? relTime(secs, nowSecs) + (zh ? '前' : ' ago') : '');
  const activePending = pending && pending.scope === readScope
    && (pending.kind === 'dismiss' || (pane.kind === 'entry' && pending.id === pane.id))
    ? pending
    : null;
  const selectedEntryId = split && pane.kind === 'entry' ? pane.id : undefined;
  useModalEscape(visible, () => {
    if (activePending) {
      setPending(null);
      setError(null);
    } else if (captureOpen) {
      setCaptureOpen(false);
      setCaptureError(null);
    } else {
      onClose();
    }
  });
  const handleReviseEntry = React.useCallback(async (req: KnowledgeReviseRequest): Promise<KnowledgeReviseResult> => {
    if (!onRevise) return {ok: false, error: zh ? '当前不可编辑。' : 'Editing unavailable.'};
    const r = await onRevise(req);
    if (!currentScope.current.visible || currentScope.current.scope !== readScope) return r;
    if (r.ok) {
      const pendingCarriers = Array.isArray(r.pending_carriers) ? r.pending_carriers : [];
      setDone(
        pendingCarriers.length > 0
          ? (zh ? '修订已保存，请刷新本机常驻规则文件' : 'Revision saved. Refresh local agent rules when ready.')
          : (zh ? '修订已保存' : 'Revision saved'),
      );
      reloadEntry(req.id);
    }
    return r;
  }, [onRevise, readScope, reloadEntry, zh]);

  const reader = <KnowledgeEntryReader entry={entry} loading={loading} error={entryError} pal={pal} zh={zh} scope={readScope}
    actionPending={!!activePending} ageOf={ageOf} onRetry={() => {if (pane.kind === 'entry') reloadEntry(pane.id);}}
    onReveal={id => {revealedIdsRef.current.add(id); readEntry(id, true, true);}}
    onOpenEntry={id => {void openEntry(id);}}
    onAskHQ={onAskHQ}
    onRevise={onRevise ? handleReviseEntry : undefined}
    loadHistory={loadHistory}
    onConfirm={id => {void handleConfirmEntry(id);}}
    onPromote={e => {
      const sens = !!(e.sensitive || e.encrypted);
      setPromoteAudience(sens ? 'hq' : (e.audience === 'machine' || e.audience === 'repo' ? e.audience : 'hq'));
      setPromoteRepo(e.audience_repo ?? '');
      setDraft('');
      setError(null);
      setPending({kind: 'promote', id: e.id, revision: e.revision, sensitive: sens, scope: readScope});
    }}
    onFeedback={e => {
      setDraft('');
      setError(null);
      setPending({kind: 'feedback', id: e.id, revision: e.revision, sensitive: false, scope: readScope});
    }}
    onAct={(kind, id, revision) => {setPending({kind, id, revision, scope: readScope}); setDraft(''); setError(null);}} />;

  const headerPane = split ? listPane : pane;
  const showBack = split ? listPane.kind === 'topic' : pane.kind !== 'index';
  const listColWidth = sheetWidth > 0 ? Math.min(300, Math.round(sheetWidth * 0.36)) : 300;
  const hasSensitive = React.useMemo(() => view.entries.some(e => !!e.sensitive || !!e.encrypted), [view.entries]);
  const inboxCount = view.promotions.length + view.candidates.pending;
  const hasInbox = inboxCount > 0;
  const filterChips: Array<{key: KnowledgeFilter; label: string}> = [
    {key: 'all', label: t('All', '全部')},
    ...(hasInbox || facet === 'inbox' ? [{key: 'inbox' as const, label: zh ? `待处理 (${inboxCount})` : `Inbox (${inboxCount})`}] : []),
    {key: 'rules', label: t('Standing rules', '常驻规则')},
    {key: 'hits', label: t('Most used', '高频命中')},
    ...(hasSensitive || facet === 'sensitive' ? [{key: 'sensitive' as const, label: t('Vault', '隐私保险库')}] : []),
  ];
  const findBar = !indexLoading && !indexError && (
    <View testID="knowledge-find-bar" style={[styles.findWrap, {backgroundColor: pal.bg, borderBottomColor: pal.divider}]}>
      <View style={[styles.find, {backgroundColor: pal.surface}]}>
        <Text style={[styles.findIcon, {color: pal.fg3}]}>⌕</Text>
        <TextInput
          ref={findRef}
          testID="knowledge-find"
          accessibilityLabel={t('Search knowledge base', '搜索知识库')}
          value={query}
          onChangeText={setQuery}
          placeholder={
            listPane.kind === 'topic'
              ? zh
                ? `在「${formatTopicDisplay(listPane.name, true)}」中找`
                : `Find in ${formatTopicDisplay(listPane.name, false)}`
              : zh
              ? `在 ${view.entries.length} 条里找`
              : `Find in ${view.entries.length} entr${view.entries.length === 1 ? 'y' : 'ies'}`
          }
          placeholderTextColor={pal.fg3}
          autoCorrect={false}
          autoCapitalize="none"
          style={[styles.findInput, {color: pal.fg}]}
        />
        {searching && (
          <TouchableOpacity testID="knowledge-find-clear" accessibilityRole="button" accessibilityLabel={t('Clear search', '清除搜索')} onPress={() => setQuery('')} hitSlop={hit}>
            <Text style={[styles.findIcon, {color: pal.fg3}]}>✕</Text>
          </TouchableOpacity>
        )}
      </View>
      {listPane.kind === 'index' && (view.entries.length > 0 || view.candidates.pending > 0) && (
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.chipRow}>
          {filterChips.map(chip => {
            const active = facet === chip.key;
            return (
              <TouchableOpacity
                key={chip.key}
                testID={`knowledge-filter-${chip.key}`}
                accessibilityRole="button"
                accessibilityState={{selected: active}}
                onPress={() => setFacet(chip.key)}
                style={[
                  styles.chip,
                  {
                    backgroundColor: active ? pal.fg : pal.surface,
                    borderColor: active ? pal.fg : pal.divider,
                  },
                ]}
              >
                <Text style={[styles.chipText, {color: active ? pal.bg : pal.fg2}]}>{chip.label}</Text>
              </TouchableOpacity>
            );
          })}
        </ScrollView>
      )}
      {listPane.kind === 'index' && facet === 'rules' && (
        <View testID="knowledge-standing-rules-banner" style={[styles.rulesBanner, {borderTopColor: pal.divider, backgroundColor: pal.surface}]}>
          <Text style={[styles.rulesBannerText, {color: pal.fg2}]}>
            {standingRulesExplanation(zh)}
          </Text>
          <View style={styles.rulesBannerRow}>
            <TouchableOpacity
              testID="knowledge-sync-btn"
              accessibilityRole="button"
              disabled={syncBusy}
              onPress={() => {void handleSyncAgents();}}
              style={[styles.syncBtn, {borderColor: pal.divider, backgroundColor: pal.bg}]}
            >
              <Text style={[styles.syncBtnText, {color: pal.fg}]}>
                {syncBusy ? t('Syncing…', '同步中…') : t('Sync local agents', '同步本机 Agent')}
              </Text>
            </TouchableOpacity>
          </View>
        </View>
      )}
    </View>
  );

  const captureTopics = React.useMemo(() => {
    const seen = new Set<string>();
    const list: string[] = [];
    for (const tp of index.topics ?? []) {
      if (tp.name && !seen.has(tp.name)) { seen.add(tp.name); list.push(tp.name); }
    }
    for (const name of DEFAULT_CAPTURE_TOPICS) {
      if (!seen.has(name)) { seen.add(name); list.push(name); }
    }
    return list;
  }, [index.topics]);

  const captureBar = onCapture && captureOpen && (
    <View testID="knowledge-capture-bar" style={[styles.captureBar, {backgroundColor: pal.surface, borderBottomColor: pal.divider}]}>
      <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.captureTopicRow}>
        {captureTopics.map(tp => {
          const active = captureTopic === tp;
          return (
            <TouchableOpacity
              key={tp}
              testID={`knowledge-capture-topic-${tp}`}
              accessibilityRole="button"
              accessibilityState={{selected: active}}
              onPress={() => setCaptureTopic(tp)}
              style={[
                styles.chip,
                {
                  backgroundColor: active ? pal.fg : pal.bg,
                  borderColor: active ? pal.fg : pal.divider,
                },
              ]}
            >
              <Text style={[styles.chipText, {color: active ? pal.bg : pal.fg2}]}>{formatTopicDisplay(tp, zh)}</Text>
            </TouchableOpacity>
          );
        })}
      </ScrollView>
      <View style={styles.captureRow}>
        <TextInput
          testID="knowledge-capture-input"
          value={captureLesson}
          editable={!captureBusy}
          onChangeText={setCaptureLesson}
          placeholder={t('Concise lesson or pitfall for HQ…', '写一句简明经验，交由 HQ 整理入库…')}
          placeholderTextColor={pal.fg3}
          returnKeyType="done"
          onSubmitEditing={() => {void submitCapture();}}
          style={[styles.captureInput, {color: pal.fg, borderColor: pal.divider, backgroundColor: pal.bg}]}
        />
        <TouchableOpacity
          testID="knowledge-capture-submit"
          accessibilityRole="button"
          disabled={captureBusy || captureLesson.trim() === ''}
          onPress={() => {void submitCapture();}}
          style={[styles.captureSaveBtn, {backgroundColor: pal.fg}, (captureBusy || captureLesson.trim() === '') && styles.actBtnOff]}
        >
          <Text style={[styles.captureSaveText, {color: pal.bg}]}>
            {captureBusy ? t('Saving…', '保存中…') : t('Save', '保存')}
          </Text>
        </TouchableOpacity>
      </View>
      {!!captureError && <Text style={[styles.actError, {color: ERRORED_COLOR}]}>{captureError}</Text>}
    </View>
  );

  const isCalibration = activeTab === 'calibration';
  const handleRequestClose = React.useCallback(() => {
    if (activePending) {
      setPending(null);
      setError(null);
      return;
    }
    if (captureOpen) {
      setCaptureOpen(false);
      setCaptureError(null);
      return;
    }
    if (showBack && !isCalibration) {
      goBack();
      return;
    }
    onClose();
  }, [activePending, captureOpen, showBack, isCalibration, goBack, onClose]);
  if (!visible) {
    return (
      <Modal
        supportedOrientations={MODAL_ORIENTATIONS}
        visible={false}
        animationType="slide"
        presentationStyle="pageSheet"
        onRequestClose={handleRequestClose}
      />
    );
  }
  const sheetBody = (
      <View
        testID="knowledge-root"
        style={[styles.root, {backgroundColor: pal.bg}]}
        onLayout={e => {
          const w = Math.floor(e.nativeEvent.layout.width);
          if (w > 0 && Math.abs(w - sheetWidth) > 2) setSheetWidth(w);
        }}>
        <View style={[styles.head, {borderBottomColor: pal.divider}]}>
          {!isCalibration && showBack ? (
            <TouchableOpacity accessibilityRole="button" testID="knowledge-back" accessibilityLabel={zh ? '返回' : 'Back'} onPress={goBack} hitSlop={hit}>
              <Text style={[styles.back, {color: pal.fg2}]}>‹</Text>
            </TouchableOpacity>
          ) : null}
          <View style={styles.headText}>
            <View style={styles.headTitleRow}>
              {!isCalibration && headerPane.kind === 'topic' && (
                <SIcon
                  name={knowledgeTopicVisual(headerPane.name).icon}
                  size={17}
                  color={knowledgeTopicColors(headerPane.name, pal).ink}
                />
              )}
              <Text style={[styles.title, {color: pal.fg}]} numberOfLines={1}>
                {isCalibration
                  ? t('HQ Calibration', 'HQ 调教')
                  : headerPane.kind === 'topic'
                  ? formatTopicDisplay(headerPane.name, zh)
                  : t('Knowledge', '知识库')}
              </Text>
            </View>
            <Text style={[styles.sub, {color: pal.fg3}]} numberOfLines={1}>
              {isCalibration
                ? t('Tune proactivity & feedback', '调教主动度与反馈校准')
                : indexLoading || indexError ? '' : headerPane.kind === 'index'
                ? zh
                  ? `${view.entries.length} 条 · ${view.topics.length} 个主题`
                  : `${view.entries.length} entr${view.entries.length === 1 ? 'y' : 'ies'} · ${view.topics.length} topic${view.topics.length === 1 ? '' : 's'}`
                : headerPane.kind === 'topic'
                  ? `${entriesOfTopic(view, headerPane.name).length}`
                  : (entry ? formatTopicDisplay(entry.topic, zh) : '')}
            </Text>
          </View>
          {!isCalibration && onCapture && (
            <TouchableOpacity
              testID="knowledge-capture-toggle"
              accessibilityRole="button"
              accessibilityLabel={t('Capture note', '随手记录')}
              accessibilityState={{expanded: captureOpen}}
              style={[styles.captureToggleBtn, {borderColor: pal.divider, backgroundColor: captureOpen ? pal.fg : pal.surface}]}
              onPress={() => {
                setCaptureError(null);
                setCaptureOpen(o => !o);
              }}
              hitSlop={hit}
            >
              <Text style={[styles.captureToggleText, {color: captureOpen ? pal.bg : pal.fg}]}>+</Text>
            </TouchableOpacity>
          )}
          <TouchableOpacity testID="knowledge-close" accessibilityRole="button" accessibilityLabel={t('Close knowledge base', '关闭知识库')} style={styles.closeTarget} onPress={onClose} hitSlop={hit}>
            <Text style={[styles.close, {color: pal.fg2}]}>✕</Text>
          </TouchableOpacity>
        </View>

        {showCalibrationTab && (
          <View
            testID="knowledge-tab-bar"
            style={[styles.tabBarWrap, {backgroundColor: pal.bg, borderBottomColor: pal.divider}]}
          >
            <View style={[styles.tabTrack, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <TouchableOpacity
                testID="knowledge-tab-knowledge"
                accessibilityRole="button"
                accessibilityState={{selected: !isCalibration}}
                onPress={() => setActiveTab('knowledge')}
                style={[styles.tabBtn, !isCalibration && {backgroundColor: pal.fg}]}
              >
                <Text style={[styles.tabBtnText, {color: !isCalibration ? pal.bg : pal.fg2}]}>
                  {t('Knowledge', '知识库')}
                </Text>
              </TouchableOpacity>
              <TouchableOpacity
                testID="knowledge-tab-calibration"
                accessibilityRole="button"
                accessibilityState={{selected: isCalibration}}
                onPress={() => setActiveTab('calibration')}
                style={[styles.tabBtn, isCalibration && {backgroundColor: pal.fg}]}
              >
                <Text style={[styles.tabBtnText, {color: isCalibration ? pal.bg : pal.fg2}]}>
                  {t('HQ Calibration', 'HQ 调教')}
                </Text>
              </TouchableOpacity>
            </View>
          </View>
        )}

        {!isCalibration && captureBar}

        {/* Single-column mode renders the search bar under the header; split mode places it inside listCol. */}
        {!isCalibration && !split && (pane.kind === 'index' || pane.kind === 'topic') && findBar}

        {done ? (
          <View style={[styles.toast, {backgroundColor: pal.surface, borderBottomColor: pal.divider}]}>
            <Text style={[styles.toastText, {color: StatusColor.idle}]}>✓ {done}</Text>
            <TouchableOpacity accessibilityRole="button" accessibilityLabel={t('Dismiss notice', '关闭提示')} onPress={() => setDone(null)} hitSlop={hit}>
              <Text style={{color: pal.fg3, fontSize: 13}}>✕</Text>
            </TouchableOpacity>
          </View>
        ) : null}

        {isCalibration ? (
          <HQCalibrationSection
            snapshot={calibration}
            loading={calibrationLoading}
            error={calibrationError}
            errorKind={calibrationErrorKind}
            nowSecs={nowSecs}
            pal={pal}
            zh={zh}
            wide={split}
            bottomInset={Platform.OS === 'ios' && !regular ? kbHeight : 0}
            busyCategory={calibrationBusyCategory}
            submittingOmission={calibrationSubmittingOmission}
            savingFeedbackId={savingFeedbackId}
            savedFeedbackIds={savedFeedbackIds}
            onRefresh={hasLoadCalibration ? fetchCalibration : undefined}
            onOverride={handleCalibrationOverride}
            onReportOmission={handleCalibrationOmission}
            onSaveToKB={onCapture ? handleSaveFeedbackToKB : undefined}
          />
        ) : indexLoading || indexError ? <View testID="knowledge-load-state" style={styles.loadState}>
          {indexLoading && <LoadingMark color={pal.fg2} />}
          <Text accessibilityRole={indexError ? 'alert' : undefined} style={{color: pal.fg2}}>{indexLoading ? t('Loading knowledge base…', '正在加载知识库…') : t('Could not load knowledge base. Retrying…', '无法加载知识库，正在重试…')}</Text>
          {indexError && onRefreshIndex && (
            <TouchableOpacity testID="knowledge-index-retry" accessibilityRole="button" onPress={onRefreshIndex} style={[styles.retryBtn, {borderColor: pal.divider}]}>
              <Text style={{color: pal.fg, fontSize: 14, fontWeight: '600'}}>{t('Retry', '重试')}</Text>
            </TouchableOpacity>
          )}
        </View> : split ? (
          <View testID="knowledge-split" style={styles.columns}>
            <View testID="knowledge-list-col" style={[styles.listCol, {width: listColWidth, borderRightColor: pal.divLoud}]}>
              {(listPane.kind === 'index' || listPane.kind === 'topic') && findBar}
              {((searching && results.length > 0) || (listPane.kind === 'topic' && !searching) || (listPane.kind === 'index' && !searching && facet !== 'all' && scopedEntries.length > 0)) ? (
                <VirtualizedEntryList
                  listRef={flatScroller}
                  entries={searching ? results : scopedEntries}
                  bodyMatchedIds={searching ? bodyMatchedIds : undefined}
                  hideTopicPill={listPane.kind === 'topic'}
                  selectedId={selectedEntryId}
                  pal={pal}
                  zh={zh}
                  ageOf={ageOf}
                  onOpen={openEntry}
                  footer={!searching && listPane.kind === 'index' && facet === 'inbox' && view.candidates.pending > 0 ? (
                    <CandidatesCard
                      view={view}
                      pal={pal}
                      zh={zh}
                      t={t}
                      ageOf={ageOf}
                      candidatesOpen={candidatesOpen}
                      onToggleCandidates={() => setCandidatesOpen(o => !o)}
                      onDismissCandidate={key => {
                        setDraft('');
                        setError(null);
                        setPending({kind: 'dismiss', id: key, scope: readScope});
                      }}
                      onAskHQ={onAskHQ}
                    />
                  ) : null}
                  onScrollY={y => {
                    offsets.current[here] = y;
                  }}
                />
              ) : (
                <ScrollView
                  ref={scroller}
                  keyboardShouldPersistTaps="handled"
                  contentContainerStyle={styles.body}
                  scrollEventThrottle={64}
                  onScroll={e => {
                    offsets.current[here] = e.nativeEvent.contentOffset.y;
                  }}>
                  {searching && (
                    <Text testID="knowledge-find-none" style={[styles.foot, {color: pal.fg3}]}>
                      {zh ? `没有匹配「${query.trim()}」的条目` : `Nothing matches “${query.trim()}”`}
                    </Text>
                  )}
                  {!searching && listPane.kind === 'index' && facet !== 'all' && (
                    facet === 'inbox' && view.candidates.pending > 0 ? (
                      <CandidatesCard
                        view={view}
                        pal={pal}
                        zh={zh}
                        t={t}
                        ageOf={ageOf}
                        candidatesOpen={candidatesOpen}
                        onToggleCandidates={() => setCandidatesOpen(o => !o)}
                        onDismissCandidate={key => {
                          setDraft('');
                          setError(null);
                          setPending({kind: 'dismiss', id: key, scope: readScope});
                        }}
                        onAskHQ={onAskHQ}
                      />
                    ) : (
                      <Text testID="knowledge-filter-none" style={[styles.foot, {color: pal.fg3}]}>
                        {t('No entries match this filter.', '当前筛选条件下没有条目。')}
                      </Text>
                    )
                  )}
                  {listPane.kind === 'index' && !searching && facet === 'all' && (
                    <IndexPane
                      view={view}
                      selectedId={selectedEntryId}
                      pal={pal}
                      zh={zh}
                      t={t}
                      ageOf={ageOf}
                      sortMode={sortMode}
                      onSortMode={setSortMode}
                      candidatesOpen={candidatesOpen}
                      onToggleCandidates={() => setCandidatesOpen(o => !o)}
                      onDismissCandidate={key => {
                        setDraft('');
                        setError(null);
                        setPending({kind: 'dismiss', id: key, scope: readScope});
                      }}
                      onAskHQ={onAskHQ}
                      onOpen={openEntry}
                      onTopic={n => { setQuery(''); setPane({kind: 'topic', name: n}); }}
                      openTopics={openTopics}
                      onToggleTopic={toggleTopic}
                      whyOpen={whyOpen}
                      onToggleWhy={() => setWhyOpen(o => !o)}
                    />
                  )}
                </ScrollView>
              )}
            </View>
            <View style={styles.entryCol}>
              {pane.kind === 'entry' ? reader : (
                <View style={styles.emptyBox}>
                  <Text style={[styles.empty, {color: pal.fg3}]}>{t('Pick an entry to read it here.', '选一条，在这里读。')}</Text>
                </View>
              )}
            </View>
          </View>
        ) : pane.kind === 'entry' ? reader : (
          ((searching && results.length > 0) || (pane.kind === 'topic' && !searching) || (pane.kind === 'index' && !searching && facet !== 'all' && scopedEntries.length > 0)) ? (
            <VirtualizedEntryList
              listRef={flatScroller}
              entries={searching ? results : scopedEntries}
              bodyMatchedIds={searching ? bodyMatchedIds : undefined}
              hideTopicPill={pane.kind === 'topic'}
              pal={pal}
              zh={zh}
              ageOf={ageOf}
              onOpen={openEntry}
              footer={!searching && pane.kind === 'index' && facet === 'inbox' && view.candidates.pending > 0 ? (
                <CandidatesCard
                  view={view}
                  pal={pal}
                  zh={zh}
                  t={t}
                  ageOf={ageOf}
                  candidatesOpen={candidatesOpen}
                  onToggleCandidates={() => setCandidatesOpen(o => !o)}
                  onDismissCandidate={key => {
                    setDraft('');
                    setError(null);
                    setPending({kind: 'dismiss', id: key, scope: readScope});
                  }}
                  onAskHQ={onAskHQ}
                />
              ) : null}
              onScrollY={y => {
                offsets.current[here] = y;
              }}
            />
          ) : (
            <ScrollView
              ref={scroller}
              keyboardShouldPersistTaps="handled"
              contentContainerStyle={styles.body}
              scrollEventThrottle={64}
              onScroll={e => {
                offsets.current[here] = e.nativeEvent.contentOffset.y;
              }}>
              {searching && (
                <Text testID="knowledge-find-none" style={[styles.foot, {color: pal.fg3}]}>
                  {zh ? `没有匹配「${query.trim()}」的条目` : `Nothing matches “${query.trim()}”`}
                </Text>
              )}
              {!searching && pane.kind === 'index' && facet !== 'all' && (
                facet === 'inbox' && view.candidates.pending > 0 ? (
                  <CandidatesCard
                    view={view}
                    pal={pal}
                    zh={zh}
                    t={t}
                    ageOf={ageOf}
                    candidatesOpen={candidatesOpen}
                    onToggleCandidates={() => setCandidatesOpen(o => !o)}
                    onDismissCandidate={key => {
                      setDraft('');
                      setError(null);
                      setPending({kind: 'dismiss', id: key, scope: readScope});
                    }}
                    onAskHQ={onAskHQ}
                  />
                ) : (
                  <Text testID="knowledge-filter-none" style={[styles.foot, {color: pal.fg3}]}>
                    {t('No entries match this filter.', '当前筛选条件下没有条目。')}
                  </Text>
                )
              )}
              {pane.kind === 'index' && !searching && facet === 'all' && (
                <IndexPane
                  view={view}
                  pal={pal}
                  zh={zh}
                  t={t}
                  ageOf={ageOf}
                  sortMode={sortMode}
                  onSortMode={setSortMode}
                  candidatesOpen={candidatesOpen}
                  onToggleCandidates={() => setCandidatesOpen(o => !o)}
                  onDismissCandidate={key => {
                    setDraft('');
                    setError(null);
                    setPending({kind: 'dismiss', id: key, scope: readScope});
                  }}
                  onAskHQ={onAskHQ}
                  onOpen={openEntry}
                  onTopic={n => { setQuery(''); setPane({kind: 'topic', name: n}); }}
                  openTopics={openTopics}
                  onToggleTopic={toggleTopic}
                  whyOpen={whyOpen}
                  onToggleWhy={() => setWhyOpen(o => !o)}
                />
              )}
            </ScrollView>
          )
        )}

        {!isCalibration && activePending ? (
          <ActBar
            bottom={Platform.OS === 'ios' && !regular ? kbHeight : 0}
            kind={activePending.kind}
            sensitive={!!activePending.sensitive}
            audience={promoteAudience}
            repo={promoteRepo}
            busy={busy}
            pal={pal}
            zh={zh}
            t={t}
            draft={draft}
            error={error}
            onAudience={setPromoteAudience}
            onRepo={setPromoteRepo}
            onDraft={setDraft}
            onCancel={() => {
              setPending(null);
              setError(null);
            }}
            onSubmit={submit}
          />
        ) : null}
      </View>
  );

  return (
    <Modal supportedOrientations={MODAL_ORIENTATIONS} visible={visible} animationType="slide" presentationStyle="pageSheet" onRequestClose={handleRequestClose}>
      <SafeAreaProvider>
        <SafeAreaView testID="knowledge-sheet-safe-area" edges={['top', 'bottom', 'left', 'right']} style={[styles.root, {backgroundColor: pal.bg}]}>
          {regular ? (
            <KeyboardAvoidingView style={styles.root} behavior={Platform.OS === 'ios' ? 'padding' : 'height'}>
              {sheetBody}
            </KeyboardAvoidingView>
          ) : sheetBody}
        </SafeAreaView>
      </SafeAreaProvider>
    </Modal>
  );
}

/** The index: what is owed, what is new, where everything is. */
function IndexPane({
  view, selectedId, pal, zh, t, ageOf, sortMode, onSortMode, candidatesOpen, onToggleCandidates, onDismissCandidate, onAskHQ, onOpen, onTopic, openTopics, onToggleTopic, whyOpen, onToggleWhy,
}: {
  view: KnowledgeView;
  selectedId?: string;
  pal: Palette;
  zh: boolean;
  t: (en: string, cn: string) => string;
  ageOf: (s?: number) => string;
  sortMode: KnowledgeSort;
  onSortMode: (mode: KnowledgeSort) => void;
  candidatesOpen: boolean;
  onToggleCandidates: () => void;
  onDismissCandidate?: (key: string) => void;
  onAskHQ?: (prompt: string) => void;
  onOpen: (id: string) => void;
  onTopic: (name: string) => void;
  openTopics: Set<string>;
  onToggleTopic: (name: string) => void;
  /** The four-line explainer under "waiting on you": read once, then it is just height. */
  whyOpen: boolean;
  onToggleWhy: () => void;
}) {
  if (view.empty) {
    return (
      <View style={styles.emptyBox}>
        <Text style={[styles.empty, {color: pal.fg3}]}>
          {t(
            'Nothing recorded yet. HQ writes an entry here when it decides a lesson is worth keeping.',
            '还没有记录。HQ 觉得某条经验值得留下时，就会写进这里。',
          )}
        </Text>
      </View>
    );
  }
  return (
    <>
      {view.promotions.length > 0 && (
        <View testID="knowledge-promotions">
          <SectionLabel pal={pal} text={t('Pending actions', '待处理')} count={view.promotions.length} accent={view.promotions.some(p => p.overdue)} />
          {/* What a promotion IS, said where it matters. This base is one of THREE places
              a rule can live — the shipped charter, the operator's own LOCAL.md, and this
              machine's ledger — and a reader who takes it for all three files a lesson
              everyone needed on one machine. The commander asked exactly that question
              on 2026-09-05: "I thought the knowledge base was local personal information,
              and this looks like a general improvement".
              docs/design/knowledge-layers.md is the long form. */}
          <>
                <TouchableOpacity accessibilityRole="button"
                  testID="knowledge-why"
                  accessibilityLabel={t('Usage guide', '使用说明')}
                  accessibilityState={{expanded: whyOpen}}
                  activeOpacity={0.6}
                  onPress={() => onToggleWhy()}
                  hitSlop={hit}
                  style={styles.whyBtn}>
                  <Text style={[styles.whyLink, {color: pal.fg2}]}>
                    {zh ? '使用说明' : 'Usage guide'}
                  </Text>
                  <DisclosureChevron open={whyOpen} prose color={pal.fg2} />
                </TouchableOpacity>
                {whyOpen && <Text style={[styles.sectionNote, {color: pal.fg3}]}>
            {zh
              ? '这些条目已有使用方案。打开条目后，完成指令写入，或提交产品反馈并记录结果。'
              : 'These entries have a saved use plan. Open one to write the instructions or submit and record product feedback.'}
          </Text>}
              </>
          {view.promotions.map(p => (
            <TouchableOpacity accessibilityRole="button"
              key={p.entry.id}
              testID={`knowledge-promotion-${p.entry.id}`}
              activeOpacity={0.6}
              onPress={() => onOpen(p.entry.id)}
              style={[styles.card, {borderColor: p.overdue ? ERRORED_COLOR : pal.divider, backgroundColor: pal.surface}]}>
              <View style={styles.cardHead}>
                <EntryTitle
                  title={displayTitle(p.entry, zh)}
                  id={p.entry.id}
                  pal={pal}
                  wrapStyle={styles.grow}
                  style={[styles.cardTitle, {color: pal.fg}]}
                  keyStyle={styles.titleKey}
                  lines={2}
                />
                <Text style={[styles.cardAge, {color: p.overdue ? ERRORED_COLOR : pal.fg3}]}>
                  {p.overdue ? (zh ? '逾期 ' : 'overdue · ') : ''}
                  {ageOf(p.entry.promoted_at)}
                </Text>
              </View>
              <View style={styles.cardMetaRow}>
                {!!p.entry.topic && <TopicPill topic={p.entry.topic} pal={pal} zh={zh} pillTestID={`knowledge-topic-pill-${p.entry.id}`} />}
                <Text style={[styles.cardTarget, {color: pal.fg2}]}>{knowledgeUsage(p.entry, zh).line}</Text>
              </View>
              {!!p.entry.promote_why && (
                <Text style={[styles.cardWhy, {color: pal.fg2}]} numberOfLines={2}>
                  {p.entry.promote_why}
                </Text>
              )}
              {!!p.entry.promote_target && (
                <Text style={[styles.cardTarget, {color: pal.fg3}]} numberOfLines={1}>
                  → {p.entry.promote_target}
                </Text>
              )}
            </TouchableOpacity>
          ))}
        </View>
      )}

      {view.entries.length > 0 && (
        <>
          <View style={styles.secHeaderRow}>
            <SectionLabel pal={pal} text={sortMode === 'hits' ? t('most used', '最常用') : t('newest', '最近')} />
            <View style={[styles.sortGroup, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <TouchableOpacity
                testID="knowledge-sort-recent"
                accessibilityRole="button"
                accessibilityState={{selected: sortMode === 'recent'}}
                onPress={() => onSortMode('recent')}
                style={[styles.sortBtn, sortMode === 'recent' && {backgroundColor: pal.raised}]}
              >
                <Text style={[styles.sortBtnText, {color: sortMode === 'recent' ? pal.fg : pal.fg3}]}>
                  {t('Recent', '最近')}
                </Text>
              </TouchableOpacity>
              <TouchableOpacity
                testID="knowledge-sort-hits"
                accessibilityRole="button"
                accessibilityState={{selected: sortMode === 'hits'}}
                onPress={() => onSortMode('hits')}
                style={[styles.sortBtn, sortMode === 'hits' && {backgroundColor: pal.raised}]}
              >
                <Text style={[styles.sortBtnText, {color: sortMode === 'hits' ? pal.fg : pal.fg3}]}>
                  {t('Most used', '最常用')}
                </Text>
              </TouchableOpacity>
            </View>
          </View>
          {/* Newest is a VIEW, not a bucket. Every one of these entries also sits under its
              own topic below, and the topic counts add up to the total in the header — which
              the screen never said, so the reader's honest question was "are these in a topic
              at all?" (2026-09-07). One line answers it. */}
          <Text style={[styles.sectionNote, {color: pal.fg3}]}>
            {sortMode === 'hits'
              ? t('Most frequently referenced entries across all topics.', '全部主题中被引用次数最多的核心条目。')
              : t('Recent entries across all topics; also available under their topics.',
                  '显示全部主题的最新条目，也可按下方主题浏览。')}
          </Text>
          <EntryList entries={sortMode === 'hits' ? view.mostUsed : view.recent} selectedId={selectedId} pal={pal} zh={zh} ageOf={ageOf} onOpen={onOpen} />

          <SectionLabel pal={pal} text={t('topics', '主题')} />
          {view.topics.map(tp => {
            const open = openTopics.has(tp.name);
            // Expanded shows the newest few IN PLACE. Glancing into a topic used to cost a
            // screen change and your place in the index; the full list is still one tap away,
            // and inlining 179 rows would only move the problem.
            const peek = entriesOfTopic(view, tp.name).slice(0, TOPIC_PEEK);
            const topicLabel = formatTopicDisplay(tp.name, zh);
            const topicVisual = knowledgeTopicVisual(tp.name);
            const topicColors = knowledgeTopicColors(tp.name, pal);
            return (
              <View key={tp.name}>
                <HoverPressable accessibilityRole="button"
                  testID={`knowledge-topic-${tp.name}`}
                  accessibilityLabel={zh ? `主题：${topicLabel}` : `Topic: ${topicLabel}`}
                  accessibilityState={{expanded: open}}
                  hoverColor={pal.rowSelected}
                  activeOpacity={0.6}
                  onPress={() => onToggleTopic(tp.name)}
                  style={[styles.row, {borderBottomColor: pal.divider}]}>
                  <View testID={`knowledge-topic-icon-${tp.name}`} style={[styles.topicRowIcon, {backgroundColor: topicColors.bg, borderColor: topicColors.border}]}>
                    <SIcon name={topicVisual.icon} size={15} color={topicColors.ink} />
                  </View>
                  <Text style={[styles.rowTitle, styles.topicRowTitle, {color: pal.fg}]} numberOfLines={1}>
                    {topicLabel}
                  </Text>
                  <Text style={[styles.rowMeta, {color: pal.fg3}]}>{tp.count}</Text>
                  <DisclosureChevron open={open} color={pal.fg3} />
                </HoverPressable>
                {open && (
                  <View style={styles.peek}>
                    <EntryList entries={peek} hideTopicPill selectedId={selectedId} pal={pal} zh={zh} ageOf={ageOf} onOpen={onOpen} />
                    {tp.count > peek.length && (
                      <HoverPressable accessibilityRole="button"
                        testID={`knowledge-topic-all-${tp.name}`}
                        accessibilityLabel={zh ? `查看 ${topicLabel} 的全部条目` : `View all in ${topicLabel}`}
                        hoverColor={pal.rowSelected}
                        activeOpacity={0.6}
                        onPress={() => onTopic(tp.name)}
                        style={[styles.row, {borderBottomColor: pal.divider}]}>
                        <Text style={[styles.rowTitle, {color: pal.fg2}]} numberOfLines={1}>
                          {zh ? `全部 ${tp.count} 条` : `All ${tp.count}`}
                        </Text>
                        <Text style={[styles.chev, {color: pal.fg3}]}>›</Text>
                      </HoverPressable>
                    )}
                  </View>
                )}
              </View>
            );
          })}
        </>
      )}

      {view.candidates.pending > 0 && (
        <CandidatesCard
          view={view}
          pal={pal}
          zh={zh}
          t={t}
          ageOf={ageOf}
          candidatesOpen={candidatesOpen}
          onToggleCandidates={onToggleCandidates}
          onDismissCandidate={onDismissCandidate}
          onAskHQ={onAskHQ}
        />
      )}
    </>
  );
}

function CandidatesCard({
  view, pal, zh, t, ageOf, candidatesOpen, onToggleCandidates, onDismissCandidate, onAskHQ,
}: {
  view: KnowledgeView;
  pal: Palette;
  zh: boolean;
  t: (en: string, cn: string) => string;
  ageOf: (s?: number) => string;
  candidatesOpen: boolean;
  onToggleCandidates: () => void;
  onDismissCandidate?: (key: string) => void;
  onAskHQ?: (prompt: string) => void;
}) {
  return (
    <View style={[styles.candCard, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
      <TouchableOpacity
        testID="knowledge-candidates-toggle"
        accessibilityRole="button"
        accessibilityState={{expanded: candidatesOpen}}
        onPress={onToggleCandidates}
        style={styles.candHead}
      >
        <Text style={[styles.candTitle, {color: pal.fg2}]}>
          {zh
            ? `${view.candidates.pending} 条候选等 HQ 整理成条目`
            : `${view.candidates.pending} captured notes waiting for HQ to write up`}
        </Text>
        <DisclosureChevron open={candidatesOpen} color={pal.fg3} />
      </TouchableOpacity>
      {candidatesOpen && (
        <View testID="knowledge-candidates-list" style={[styles.candBody, {borderTopColor: pal.divider}]}>
          {view.candidateItems.length > 0 ? (
            view.candidateItems.map(item => (
              <View key={item.key + ':' + item.at} style={styles.candItem}>
                <Text style={[styles.candLesson, {color: pal.fg}]} numberOfLines={2}>
                  {item.lesson}
                </Text>
                <View style={styles.candMetaRow}>
                  {!!item.topic && <TopicPill topic={item.topic} pal={pal} zh={zh} />}
                  <Text style={[styles.candMeta, {color: pal.fg3, flex: 1}]} numberOfLines={1}>
                    {[item.at ? ageOf(item.at) : '', item.pane || ''].filter(Boolean).join(' · ')}
                  </Text>
                  {onDismissCandidate && item.key ? (
                    <TouchableOpacity
                      testID={`knowledge-candidate-dismiss-${item.key}`}
                      accessibilityRole="button"
                      onPress={() => onDismissCandidate(item.key)}
                      hitSlop={hit}
                    >
                      <Text style={[styles.candDismissText, {color: pal.fg2}]}>{t('Dismiss', '忽略')}</Text>
                    </TouchableOpacity>
                  ) : null}
                </View>
              </View>
            ))
          ) : (
            <Text style={[styles.candMeta, {color: pal.fg3}]}>
              {t('Pending notes are queued on the host for HQ review.', '待整理笔记已保存在本机队列中，等待 HQ 整理。')}
            </Text>
          )}
          {onAskHQ && (
            <TouchableOpacity
              testID="knowledge-candidates-ask-hq"
              accessibilityRole="button"
              onPress={() =>
                onAskHQ(
                  buildKnowledgeWriteupPrompt({
                    pendingCount: view.candidates.pending,
                    zh,
                  }),
                )
              }
              style={[styles.candAction, {borderColor: BRAND}]}
            >
              <Text style={[styles.candActionText, {color: BRAND}]}>
                {t('Ask HQ to write up', '请 HQ 立即整理')}
              </Text>
            </TouchableOpacity>
          )}
        </View>
      )}
    </View>
  );
}

function EntryRow({
  entry: e, selected = false, bodyMatched = false, hideTopicPill = false, pal, zh, ageOf, onOpen,
}: {
  entry: KnowledgeEntry;
  selected?: boolean;
  bodyMatched?: boolean;
  hideTopicPill?: boolean;
  pal: Palette;
  zh: boolean;
  ageOf: (s?: number) => string;
  onOpen: (id: string) => void;
}) {
  const resolved = resolveEntry(e, zh);
  const standingUse = isStandingKnowledgeUse(e);
  const hitsLabel = (e.hits ?? 0) >= 2 ? `×${e.hits}` : '';
  const isPrivate = !!(e.sensitive || e.encrypted);
  const preview = isPrivate
    ? ''
    : (zh && e.alt_lang === 'zh' && e.alt_snippet ? e.alt_snippet : !zh && e.alt_lang === 'en' && e.alt_snippet ? e.alt_snippet : (e.snippet ?? '')).trim();
  const metaParts = [
    isPrivate ? (zh ? '🔒 隐私' : '🔒 Vault') : '',
    e.at ? ageOf(e.at) : '',
    hitsLabel,
  ].filter(Boolean);
  return (
    <HoverPressable accessibilityRole="button"
      testID={`knowledge-entry-${e.id}`}
      accessibilityLabel={displayTitle(e, zh)}
      accessibilityState={{selected}}
      hoverColor={pal.rowSelected}
      activeOpacity={0.6}
      onPress={() => onOpen(e.id)}
      style={[styles.row, {borderBottomColor: pal.divider}, selected && {backgroundColor: pal.rowSelected}]}>
      {selected && <View style={[styles.rowAccent, {backgroundColor: pal.fg}]} />}
      <View style={styles.rowText}>
        <EntryTitle
          title={resolved.title}
          id={e.id}
          pal={pal}
          style={[styles.rowTitle, {color: pal.fg}]}
          keyStyle={styles.titleKey}
          lines={2}
        />
        {!!preview && (
          <Text style={[styles.rowSnippet, {color: pal.fg2}]} numberOfLines={1}>
            {preview}
          </Text>
        )}
        <View style={styles.rowMetaWrap}>
          {!hideTopicPill && !!e.topic && (
            <TopicPill topic={e.topic} pal={pal} zh={zh} pillTestID={`knowledge-topic-pill-${e.id}`} />
          )}
          {metaParts.length > 0 && (
            <Text style={[styles.rowMeta, {color: pal.fg3}]} numberOfLines={1}>
              {metaParts.join(' · ')}
            </Text>
          )}
          {!!resolved.tag && (
            <View testID={`knowledge-lang-${e.id}`} style={[styles.metaPill, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <Text style={[styles.metaPillText, {color: pal.fg3}]}>{resolved.tag.toUpperCase()}</Text>
            </View>
          )}
          {standingUse && (
            <View testID={`knowledge-use-${e.id}`} style={[styles.metaPill, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <Text style={[styles.metaPillText, {color: pal.fg2}]} numberOfLines={1}>
                {knowledgeUsage(e, zh).line}
              </Text>
            </View>
          )}
          {bodyMatched && (
            <View testID={`knowledge-body-match-${e.id}`} style={[styles.metaPill, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <Text style={[styles.metaPillText, {color: pal.fg2}]}>
                {zh ? '命中正文' : 'Matched in body'}
              </Text>
            </View>
          )}
        </View>
      </View>
      <Text style={[styles.chev, {color: pal.fg3}]}>›</Text>
    </HoverPressable>
  );
}

function EntryList({
  entries, selectedId, bodyMatchedIds, hideTopicPill = false, pal, zh, ageOf, onOpen,
}: {
  entries: KnowledgeEntry[];
  selectedId?: string;
  bodyMatchedIds?: Set<string>;
  hideTopicPill?: boolean;
  pal: Palette;
  zh: boolean;
  ageOf: (s?: number) => string;
  onOpen: (id: string) => void;
}) {
  return (
    <>
      {entries.map(e => (
        <EntryRow key={e.id} entry={e} selected={selectedId === e.id} bodyMatched={bodyMatchedIds?.has(e.id)} hideTopicPill={hideTopicPill} pal={pal} zh={zh} ageOf={ageOf} onOpen={onOpen} />
      ))}
    </>
  );
}

function VirtualizedEntryList({
  listRef, entries, selectedId, bodyMatchedIds, hideTopicPill = false, pal, zh, ageOf, onOpen, onScrollY, footer,
}: {
  listRef: React.RefObject<FlatList<KnowledgeEntry> | null>;
  entries: KnowledgeEntry[];
  selectedId?: string;
  bodyMatchedIds?: Set<string>;
  hideTopicPill?: boolean;
  pal: Palette;
  zh: boolean;
  ageOf: (s?: number) => string;
  onOpen: (id: string) => void;
  onScrollY: (y: number) => void;
  footer?: React.ReactElement | null;
}) {
  return (
    <FlatList
      ref={listRef}
      testID="knowledge-entry-list"
      data={entries}
      keyExtractor={e => e.id}
      renderItem={({item}) => (
        <EntryRow entry={item} selected={selectedId === item.id} bodyMatched={bodyMatchedIds?.has(item.id)} hideTopicPill={hideTopicPill} pal={pal} zh={zh} ageOf={ageOf} onOpen={onOpen} />
      )}
      ListFooterComponent={footer}
      initialNumToRender={20}
      maxToRenderPerBatch={20}
      windowSize={7}
      removeClippedSubviews={Platform.OS === 'android'}
      keyboardShouldPersistTaps="handled"
      contentContainerStyle={styles.body}
      scrollEventThrottle={64}
      onScroll={e => onScrollY(e.nativeEvent.contentOffset.y)}
    />
  );
}

/** The confirmation bar for knowledge actions. Notes are optional on all `--why` actions. */
function ActBar({
  kind, sensitive, audience, repo, pal, zh, t, draft, error, bottom, busy, onAudience, onRepo, onDraft, onCancel, onSubmit,
}: {
  kind: PendingKind;
  sensitive?: boolean;
  audience: StandingRuleScope;
  repo: string;
  busy: boolean;
  /** Keyboard height, so the bar clears it. */
  bottom: number;
  pal: Palette;
  zh: boolean;
  t: (en: string, cn: string) => string;
  draft: string;
  error: string | null;
  onAudience: (a: StandingRuleScope) => void;
  onRepo: (s: string) => void;
  onDraft: (s: string) => void;
  onCancel: () => void;
  onSubmit: () => void;
}) {
  const p =
    kind === 'land'
      ? landPrompt(zh)
      : kind === 'retire'
        ? {
            ...retirePrompt(zh),
            placeholder: t('Note (optional, e.g. fixed in a newer release)', '备注（选填，例如：已在新版本修复）'),
          }
        : kind === 'withdraw'
          ? {
              ...withdrawPrompt(zh),
              placeholder: t('Note (optional, e.g. only true on this machine)', '备注（选填，例如：只在这台机器成立）'),
            }
          : kind === 'dismiss'
            ? {
                title: t('Dismiss captured note', '忽略待整理笔记'),
                hint: t('Removes this note from the inbox queue while keeping an audit record.', '将从待整理队列移除，并在台账中保留记录。'),
                placeholder: t('Note (optional, e.g. already covered)', '备注（选填，例如：已被现有条目覆盖）'),
              }
            : kind === 'feedback'
              ? {
                  title: t('Send feedback to gtmux', '向 gtmux 提改进建议'),
                  hint: t('Prepares a prefilled GitHub Issue draft containing only this entry. Nothing is published until you review and submit it.', '生成仅含本条内容的 GitHub Issue 草稿，等你审阅确认后才会提交，不会上传其他知识。'),
                  placeholder: t('Note (optional)', '备注（选填）'),
                }
              : kind === 'promote'
                ? {
                    title: t('Standing rule scope', '设为常驻规则'),
                    hint: t('Choose where this rule should load automatically.', '选择这条规则在哪些会话中自动生效。'),
                    placeholder: t('Note (optional, e.g. prevents repeating the same mistake)', '备注（选填，例如：避免反复踩同一个坑）'),
                  }
                : carryPrompt(zh);
  const scopes = standingRuleScopeCards(!!sensitive, zh);
  const needsRepo = kind === 'promote' && !sensitive && audience === 'repo';
  // Only `land` requires explicit text (--ref); all `--why` actions enable submit immediately.
  const ready = !busy && (kind !== 'land' || draft.trim() !== '') && (!needsRepo || repo.trim() !== '');
  return (
    <View
      testID="knowledge-act-bar"
      style={[styles.actBar, {borderTopColor: pal.divider, backgroundColor: pal.bg, paddingBottom: bottom > 0 ? bottom + 10 : 20}]}>
      <View style={styles.actHead}>
        <Text style={[styles.actTitle, {color: pal.fg}]} numberOfLines={1}>
          {p.title}
        </Text>
        <TouchableOpacity accessibilityRole="button" testID="knowledge-act-cancel" disabled={busy} onPress={onCancel} hitSlop={hit} style={styles.actBtn}>
          <Text style={[styles.actBtnText, {color: pal.fg3}]}>{t('Cancel', '取消')}</Text>
        </TouchableOpacity>
        <TouchableOpacity accessibilityRole="button"
          testID="knowledge-act-submit"
          onPress={onSubmit}
          disabled={!ready}
          hitSlop={hit}
          style={[styles.actBtn, !ready && styles.actBtnOff]}>
          <Text style={[styles.actBtnText, {color: StatusColor.working}]}>
            {busy
              ? t('Working…', '处理中…')
              : kind === 'carry'
                ? t('Write instructions', '写入指令')
                : kind === 'promote'
                  ? (sensitive ? t('Save HQ rule', '设为 HQ 规则') : t('Apply rule', '应用规则'))
                  : kind === 'feedback'
                    ? t('Prepare draft', '生成草稿')
                    : kind === 'retire'
                      ? t('Retire', '确认过时')
                      : kind === 'dismiss'
                        ? t('Dismiss', '确认忽略')
                        : t('Save record', '保存记录')}
          </Text>
        </TouchableOpacity>
      </View>
      <Text style={[styles.actHint, {color: pal.fg3}]}>{p.hint}</Text>
      {kind === 'promote' && (
        <View style={styles.promoteOpts}>
          <View testID="knowledge-promote-scopes" style={styles.scopeCards}>
            {scopes.map(sc => {
              const active = (sensitive ? 'hq' : audience) === sc.key;
              return (
                <TouchableOpacity
                  key={sc.key}
                  testID={`knowledge-promote-scope-${sc.key}`}
                  accessibilityRole="button"
                  accessibilityState={{selected: active}}
                  disabled={busy}
                  onPress={() => onAudience(sc.key)}
                  style={[
                    styles.scopeCard,
                    {
                      backgroundColor: active ? pal.rowSelected : pal.surface,
                      borderColor: active ? StatusColor.working : pal.divider,
                    },
                  ]}
                >
                  <Text style={[styles.scopeCardTitle, {color: pal.fg}]}>{sc.title}</Text>
                  <Text style={[styles.scopeCardDesc, {color: pal.fg2}]} numberOfLines={2}>{sc.subtitle}</Text>
                </TouchableOpacity>
              );
            })}
          </View>
          {sensitive && (
            <Text style={[styles.actHint, {color: pal.fg3}]}>
              {t('Sensitive entries stay encrypted on this host and can only apply to HQ.', '敏感条目仅在本机加密保存，只能设为 HQ 固定规则。')}
            </Text>
          )}
          {needsRepo && (
            <TextInput
              testID="knowledge-promote-repo"
              value={repo}
              editable={!busy}
              onChangeText={onRepo}
              placeholder={t('Repository path (e.g. /Users/me/project)', '仓库路径（例如 /Users/me/project）')}
              placeholderTextColor={pal.fg3}
              style={[styles.actInput, {color: pal.fg, borderColor: pal.divider, backgroundColor: pal.surface}]}
            />
          )}
          <Text style={[styles.actFoot, {color: pal.fg3}]}>
            {sensitive
              ? t('Encrypted entries stay in the local vault and are not written in plaintext to LOCAL.md.', '加密条目保留在隐私保险库中，不会以明文写入 LOCAL.md。')
              : t('New sessions pick up the change automatically; running sessions need a restart.', '新会话自动生效；运行中的会话重开后生效。')}
          </Text>
        </View>
      )}
      {!!error && <Text style={[styles.actError, {color: ERRORED_COLOR}]}>{error}</Text>}
      {kind !== 'carry' && (
      <TextInput
        testID="knowledge-act-input"
        value={draft}
        editable={!busy}
        onChangeText={onDraft}
        placeholder={p.placeholder}
        placeholderTextColor={pal.fg3}
        autoFocus={kind === 'land'}
        returnKeyType="done"
        onSubmitEditing={() => ready && onSubmit()}
        style={[styles.actInput, {color: pal.fg, borderColor: pal.divider, backgroundColor: pal.surface}]}
      />
      )}
    </View>
  );
}

function SectionLabel({pal, text, count, accent}: {pal: Palette; text: string; count?: number; accent?: boolean}) {
  return (
    <View style={styles.secRow}>
      <Text style={[styles.sec, {color: accent ? ERRORED_COLOR : pal.fg3}]}>{text}</Text>
      {count != null && <Text style={[styles.secCount, {color: accent ? ERRORED_COLOR : pal.fg3}]}>{count}</Text>}
    </View>
  );
}

const hit = {top: 10, bottom: 10, left: 10, right: 10};

const styles = StyleSheet.create({
  loadState: {flex: 1, padding: 24, alignItems: 'center', justifyContent: 'center', gap: 12},
  columns: {flex: 1, flexDirection: 'row', minHeight: 0},
  listCol: {width: 340, borderRightWidth: StyleSheet.hairlineWidth},
  entryCol: {flex: 1},
  whyBtn: {flexDirection: 'row', alignItems: 'center', gap: 4, paddingHorizontal: 14, paddingBottom: 8, marginTop: -2},
  whyLink: {fontSize: 11.5},
  findWrap: {borderBottomWidth: StyleSheet.hairlineWidth, paddingVertical: 10, gap: 8},
  find: {flexDirection: 'row', alignItems: 'center', gap: 7, marginHorizontal: 14,
    height: 36, paddingHorizontal: 10, borderRadius: 9},
  findIcon: {fontSize: 14},
  findInput: {flex: 1, fontSize: 14, padding: 0},
  chipRow: {paddingHorizontal: 14, gap: 7, alignItems: 'center'},
  chip: {paddingHorizontal: 11, paddingVertical: 5, borderRadius: 14, borderWidth: StyleSheet.hairlineWidth},
  chipText: {fontSize: 12, fontWeight: '600'},
  secHeaderRow: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingRight: 14},
  sortGroup: {flexDirection: 'row', borderRadius: 8, borderWidth: StyleSheet.hairlineWidth, padding: 2, marginTop: 10},
  sortBtn: {paddingHorizontal: 9, paddingVertical: 4, borderRadius: 6},
  sortBtnText: {fontSize: 11.5, fontWeight: '600'},
  rowMetaWrap: {flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: 6, marginTop: 4},
  topicPill: {flexDirection: 'row', alignItems: 'center', gap: 4, paddingHorizontal: 7, paddingVertical: 2, borderRadius: 999, borderWidth: StyleSheet.hairlineWidth, maxWidth: '100%'},
  topicPillText: {fontSize: 11, fontWeight: '600', flexShrink: 1},
  topicRowIcon: {width: 26, height: 26, borderRadius: 7, borderWidth: StyleSheet.hairlineWidth, alignItems: 'center', justifyContent: 'center'},
  topicRowTitle: {flex: 1},
  headTitleRow: {flexDirection: 'row', alignItems: 'center', gap: 6},
  cardMetaRow: {flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: 6},
  metaPill: {paddingHorizontal: 6, paddingVertical: 1.5, borderRadius: 5, borderWidth: StyleSheet.hairlineWidth},
  metaPillText: {fontSize: 10.5, fontWeight: '600'},
  candCard: {marginHorizontal: 14, marginTop: 16, borderRadius: 12, borderWidth: StyleSheet.hairlineWidth, overflow: 'hidden'},
  candHead: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingHorizontal: 12, paddingVertical: 11, gap: 8},
  candTitle: {flex: 1, fontSize: 12.5, fontWeight: '500'},
  candBody: {borderTopWidth: StyleSheet.hairlineWidth, padding: 12, gap: 10},
  candItem: {gap: 2},
  candLesson: {fontSize: 13, lineHeight: 18},
  candMeta: {fontSize: 11.5},
  candAction: {alignSelf: 'flex-start', paddingHorizontal: 12, paddingVertical: 7, borderRadius: 8, borderWidth: StyleSheet.hairlineWidth},
  candActionText: {fontSize: 12.5, fontWeight: '600'},
  peek: {paddingLeft: 12},
  root: {flex: 1},
  head: {flexDirection: 'row', alignItems: 'center', gap: 10, paddingHorizontal: 14, paddingVertical: 11, borderBottomWidth: StyleSheet.hairlineWidth},
  tabBarWrap: {paddingHorizontal: 14, paddingVertical: 10, borderBottomWidth: StyleSheet.hairlineWidth},
  tabTrack: {flexDirection: 'row', borderRadius: 10, borderWidth: StyleSheet.hairlineWidth, padding: 3, gap: 4},
  tabBtn: {flex: 1, minHeight: 44, borderRadius: 8, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 12},
  tabBtnText: {fontSize: 13.5, fontWeight: '600'},
  headText: {flex: 1},
  back: {fontSize: 28, fontWeight: '300', marginTop: -4},
  title: {fontSize: 17, fontWeight: '700'},
  sub: {fontSize: 12, marginTop: 1},
  closeTarget: {minWidth: 44, minHeight: 44, alignItems: 'center', justifyContent: 'center'},
  close: {fontSize: 17, fontWeight: '600'},

  toast: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingHorizontal: 14, paddingVertical: 8, borderBottomWidth: StyleSheet.hairlineWidth},
  toastText: {fontSize: 13, fontWeight: '600', flex: 1},
  retryBtn: {paddingHorizontal: 14, paddingVertical: 8, borderRadius: 8, borderWidth: StyleSheet.hairlineWidth},

  body: {paddingBottom: 40},
  secRow: {flexDirection: 'row', alignItems: 'center', gap: 7, paddingHorizontal: 14, paddingTop: 18, paddingBottom: 7},
  sectionNote: {fontSize: 11.5, lineHeight: 17, paddingHorizontal: 14, paddingBottom: 9},
  sec: {fontSize: 10.5, fontWeight: '700', letterSpacing: 0.5, textTransform: 'uppercase'},
  secCount: {fontSize: 10.5, fontWeight: '700'},

  card: {marginHorizontal: 14, marginBottom: 9, borderWidth: 1, borderRadius: 12, padding: 12, gap: 5},
  cardHead: {flexDirection: 'row', alignItems: 'flex-start', gap: 10},
  grow: {flex: 1},
  cardTitle: {fontSize: 14.5, fontWeight: '600', lineHeight: 20},
  cardAge: {fontSize: 11, fontWeight: '600'},
  titleKey: {fontFamily: MONO_FONT, fontSize: 10.5, lineHeight: 15, marginBottom: 1},
  cardWhy: {fontSize: 12.5, lineHeight: 18},
  cardTarget: {fontSize: 12},

  row: {position: 'relative', flexDirection: 'row', alignItems: 'center', gap: 10, paddingHorizontal: 14, paddingVertical: 11, borderBottomWidth: StyleSheet.hairlineWidth},
  rowAccent: {position: 'absolute', left: 0, top: 6, bottom: 6, width: 3, borderRadius: 1.5, backgroundColor: BRAND},
  rowText: {flex: 1},
  rowTitle: {fontSize: 14, lineHeight: 19},
  rowSnippet: {fontSize: 12.5, lineHeight: 17, marginTop: 2},
  rowMeta: {fontSize: 11.5, marginTop: 2},
  chev: {fontSize: 16},

  foot: {fontSize: 12, paddingHorizontal: 14, paddingTop: 16},
  emptyBox: {padding: 24},
  empty: {fontSize: 13.5, lineHeight: 20, textAlign: 'center'},

  actBar: {paddingHorizontal: 14, paddingTop: 12, borderTopWidth: StyleSheet.hairlineWidth, gap: 7},
  actTitle: {flex: 1, fontSize: 14, fontWeight: '700'},
  actHint: {fontSize: 12, lineHeight: 17},
  actInput: {borderWidth: StyleSheet.hairlineWidth, borderRadius: 9, paddingHorizontal: 11, paddingVertical: 10, fontSize: 14.5},
  actError: {fontSize: 12.5, lineHeight: 17},
  actHead: {flexDirection: 'row', alignItems: 'center', gap: 4},
  actBtn: {paddingHorizontal: 14, paddingVertical: 8},
  actBtnOff: {opacity: 0.4},
  actBtnText: {fontSize: 14.5, fontWeight: '600'},
  captureToggleBtn: {width: 32, height: 32, borderRadius: 8, borderWidth: StyleSheet.hairlineWidth, alignItems: 'center', justifyContent: 'center'},
  captureToggleText: {fontSize: 19, lineHeight: 21, fontWeight: '500'},
  captureBar: {paddingHorizontal: 14, paddingVertical: 10, borderBottomWidth: StyleSheet.hairlineWidth, gap: 8},
  captureTopicRow: {gap: 6, alignItems: 'center'},
  captureRow: {flexDirection: 'row', alignItems: 'center', gap: 8},
  captureInput: {flex: 1, borderWidth: StyleSheet.hairlineWidth, borderRadius: 8, paddingHorizontal: 10, paddingVertical: 8, fontSize: 13.5},
  captureSaveBtn: {paddingHorizontal: 13, paddingVertical: 8, borderRadius: 8},
  captureSaveText: {fontSize: 13, fontWeight: '600'},
  rulesBanner: {paddingHorizontal: 14, paddingVertical: 9, borderTopWidth: StyleSheet.hairlineWidth, gap: 7},
  rulesBannerText: {fontSize: 12, lineHeight: 17},
  rulesBannerRow: {flexDirection: 'row', alignItems: 'center', justifyContent: 'flex-end'},
  syncBtn: {paddingHorizontal: 10, paddingVertical: 5, borderRadius: 7, borderWidth: StyleSheet.hairlineWidth},
  syncBtnText: {fontSize: 12, fontWeight: '600'},
  candMetaRow: {flexDirection: 'row', alignItems: 'center', gap: 8},
  candDismissText: {fontSize: 12, fontWeight: '600'},
  promoteOpts: {gap: 8},
  scopeCards: {gap: 7},
  scopeCard: {paddingHorizontal: 11, paddingVertical: 9, borderRadius: 9, borderWidth: 1, gap: 2},
  scopeCardTitle: {fontSize: 13.5, fontWeight: '600'},
  scopeCardDesc: {fontSize: 12, lineHeight: 16},
  actFoot: {fontSize: 11.5, lineHeight: 16},
});
