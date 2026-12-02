import React, {
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import {
  AccessibilityInfo,
  Alert,
  FlatList,
  findNodeHandle,
  Keyboard,
  Modal,
  Platform,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import {LoadingMark} from '../ui/LoadingMark';
import { SafeAreaProvider, SafeAreaView } from 'react-native-safe-area-context';
import Clipboard from '@react-native-clipboard/clipboard';
import Svg, { Path } from 'react-native-svg';
import { ApiError, GtmuxClient, TranscriptTurn } from '../api/client';
import { Agent, primary } from '../api/types';
import { Lang, statusLabel } from '../i18n';
import { useModalEscape } from '../keys/useModalEscape';
import { Palette, BRAND } from '../ui/theme';
import { readingColors } from '../ui/ReadingPalette';
import { AnchoredMenu, MenuAnchor, MenuItem } from '../ui/AnchoredMenu';
import { MODAL_ORIENTATIONS } from '../ui/modalOrientations';
import { useTraceSplit } from '../ui/layout';
import { AgentAvatar } from '../ui/AgentAvatar';
import { UserAvatar } from '../ui/UserAvatar';
import { SenderAvatar } from '../ui/SenderAvatar';
import { ParticipantProfileModal } from '../ui/ParticipantProfileModal';
import { ProfileTarget } from '../ui/participantProfile';
import { MarkdownView } from '../ui/MarkdownView';
import { CodeText } from '../ui/CodeText';
import { CodeBlock } from '../ui/CodeBlock';
import { ToolCallDetails } from '../ui/ToolCallDetails';
import { callRaw, displayWorkdir } from '../ui/toolPresentation';
import { recordedStep } from './presentation';
import { useToolInput } from '../ui/useToolInput';
import { darkCodeBackground, toolCodeHint } from '../ui/codeReading';
import { CopyFeedbackContext } from '../ui/CopyableText';
import { ArrowToBottomIcon, CopyIcon, SearchIcon, Chevron } from '../ui/Icons';
import { ChromeText } from '../ui/ChromeText';
import {ConversationReload} from '../ui/ConversationReload';
import { SIcon } from '../ui/SettingsIcons';
import { StatusBadge } from '../ui/StatusBadge';
import { nativeDocumentPreview } from '../documents/nativePreview';
import { DocumentError, documentErrorMessage } from '../documents/references';
import { nativeWebPreview } from '../preview/nativeWebPreview';
import { WebPreviewError, webPreviewErrorMessage } from '../preview/localhostUrl';
import {
  build,
  mergeHistory,
  prependHistory,
  filter,
  groupTurns,
  overview,
  sourceInfo,
  overviewFacts,
  previewText,
  TraceEvent,
  TraceKind,
} from './model';
import { timelineRows, TimelineRow } from './timeline';
import {
  TraceTimelineRow,
  traceEventLabel,
  traceEventPreview,
} from './TraceTimelineRow';

export type TraceJumpTarget = {
  recordId?: string;
  turnOrdinal?: number;
  sourceIndex: number;
  turnKey: string;
};

type Props = {
  visible: boolean;
  agent: Agent;
  client?: GtmuxClient;
  turns: TranscriptTurn[];
  loading: boolean;
  dropped?: number;
  pal: Palette;
  lang: Lang;
  fontSize?: number;
  onClose: () => void;
  onJumpToTurn?: (target: TraceJumpTarget) => void;
  failed?: boolean;
  onRetry?: () => void;
  retrying?: boolean;
  retryFailed?: boolean;
  earlierAvailable?: boolean;
  loadingEarlier?: boolean;
  onLoadEarlier?: () => void;
};
type Selection = { event: TraceEvent; turn: TranscriptTurn };
import {
  traceKindLabels as kindLabels,
  traceDetailLabels,
  traceWindowLabel,
  traceDetailMetadata,
} from './presentation';
const NO_TURNS: TranscriptTurn[] = [];
export function TraceModal(props: Props) {
  const [retained, setRetained] = useState(props.visible);
  const visible = useRef(props.visible);
  visible.current = props.visible;
  useLayoutEffect(() => {
    if (props.visible) setRetained(true);
    else if (Platform.OS !== 'ios') setRetained(false);
  }, [props.visible]);
  // The modal owns no reader: its parent supplies the existing transcript subscription.
  // Native modals need their own safe-area root, as in the pairing scanner.
  return (
    <Modal
      supportedOrientations={MODAL_ORIENTATIONS}
      visible={props.visible}
      animationType="slide"
      backdropColor={props.pal.bg}
      onDismiss={() => {
        if (!visible.current) setRetained(false);
      }}
      onRequestClose={props.onClose}
    >
      {(props.visible || retained) && (
        <SafeAreaProvider
          style={[styles.root, { backgroundColor: props.pal.bg }]}
        >
          <TraceReader {...props} />
        </SafeAreaProvider>
      )}
    </Modal>
  );
}
export function TraceReader({
  visible: readerVisible,
  agent,
  client,
  turns = NO_TURNS,
  loading,
  dropped = 0,
  pal,
  lang,
  fontSize = 15,
  onClose,
  onJumpToTurn,
  failed,
  onRetry,
  retrying,
  retryFailed,
  earlierAvailable,
  loadingEarlier,
  onLoadEarlier,
}: Props) {
  const zh = lang === 'zh',
    [width, setWidth] = useState(0),
    split = useTraceSplit(width);
  const [query, setQuery] = useState(''),
    [kind, setKind] = useState<TraceKind | 'all'>('all'),
    [session, setSession] = useState('all');
  const [selection, setSelection] = useState<Selection | null>(null),
    [detailsOpen, setDetailsOpen] = useState(false),
    [detailTab, setDetailTab] = useState<
      'overview' | 'preview' | 'raw' | 'origin'
    >('preview');
  const [atTail, setAtTail] = useState(true),
    [searchOpen, setSearchOpen] = useState(false),
    [expandedTurns, setExpandedTurns] = useState<Record<string, boolean>>({}),
    [expandedCalls, setExpandedCalls] = useState<Record<string, boolean>>({}),
    [profile, setProfile] = useState<ProfileTarget | null>(null),
    [copied, setCopied] = useState(false);
  const [turnDefault, setTurnDefault] = useState<boolean | undefined>(),
    [callDefault, setCallDefault] = useState<boolean | undefined>();
  const rows = useRef(new Map<string, View>()),
    searchRef = useRef<TextInput>(null);
  const list = useRef<FlatList<TimelineRow>>(null),
    stick = useRef(true),
    disclosureHold = useRef(false),
    dragging = useRef(false),
    gapRef = useRef(0),
    tailFrame = useRef<number | null>(null),
    copyTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const scope = JSON.stringify([
    agent.pane_id,
    agent.session_id,
    agent.home_id,
    agent.agent,
  ]);
  const [identity, setIdentity] = useState({ client, scope });
  const sameIdentity = identity.client === client && identity.scope === scope;
  useEffect(() => {
    setIdentity({ client, scope });
    setSelection(null);
    setDetailsOpen(false);
    setProfile(null);
    setQuery('');
    setKind('all');
    setSession('all');
    setSearchOpen(false);
    setExpandedTurns({});
    setExpandedCalls({});
    setTurnDefault(undefined);
    setCallDefault(undefined);
    stick.current = true;
    disclosureHold.current = false;
    setAtTail(true);
    if (tailFrame.current !== null) cancelAnimationFrame(tailFrame.current);
  }, [client, scope]);
  useEffect(
    () => () => {
      clearTimeout(copyTimer.current);
      if (tailFrame.current !== null) cancelAnimationFrame(tailFrame.current);
    },
    [],
  );
  const [pageHistory, setHistory] = useState<{
    scope: string;
    client?: GtmuxClient;
    turns: TranscriptTurn[];
  }>({ scope, client, turns: [] });
  const [historyLoading, setHistoryLoading] = useState(false);
  const [historyError, setHistoryError] = useState(false);
  const [historyChanged, setHistoryChanged] = useState(false);
  const historyRequest = useRef<AbortController | null>(null);
  useEffect(() => {
    setHistory({ scope, client, turns: [] });
    setHistoryLoading(false);
    setHistoryError(false);
    setHistoryChanged(false);
    return () => {
      historyRequest.current?.abort();
      historyRequest.current = null;
    };
  }, [scope, client]);
  useEffect(() => {
    if (!readerVisible) {
      historyRequest.current?.abort();
      historyRequest.current = null;
      setHistoryLoading(false);
    }
  }, [readerVisible]);
  const historyWindow = useMemo(
    () =>
      mergeHistory(
        pageHistory.scope === scope && pageHistory.client === client
          ? pageHistory.turns
          : NO_TURNS,
        sameIdentity ? turns : NO_TURNS,
      ),
    [pageHistory, scope, client, sameIdentity, turns],
  );
  const safeTurns = historyWindow.turns;
  const before = safeTurns[0]?.history_before;
  const remaining = safeTurns[0]?.turn_ordinal
    ? safeTurns[0].turn_ordinal! - 1
    : dropped;
  const loadHistory = async () => {
    if (!client || !before || historyRequest.current) return;
    const request = new AbortController();
    historyRequest.current = request;
    setHistoryLoading(true);
    setHistoryError(false);
    setHistoryChanged(false);
    stick.current = false;
    disclosureHold.current = true;
    setAtTail(false);
    try {
      const page = await client.traceHistory(agent, before, request.signal);
      if (request.signal.aborted || historyRequest.current !== request) return;
      setHistory({ scope, client, turns: prependHistory(page, safeTurns) });
    } catch (error) {
      if (!request.signal.aborted && historyRequest.current === request) {
        setHistoryError(true);
        setHistoryChanged(error instanceof ApiError && error.status === 409);
      }
    } finally {
      if (historyRequest.current === request) {
        historyRequest.current = null;
        setHistoryLoading(false);
      }
    }
  };
  const index = useMemo(
    () =>
      build(safeTurns, {
        pane_id: agent.pane_id,
        session_id: agent.session_id,
        home_id: agent.home_id,
        agent: agent.agent,
      }),
    [safeTurns, agent.pane_id, agent.session_id, agent.home_id, agent.agent],
  );
  const events = useMemo(
    () => filter(index.events, query, kind, session),
    [index, query, kind, session],
  );
  const groups = useMemo(() => groupTurns(events), [events]);
  const searching = !!query.trim() || kind !== 'all' || session !== 'all';
  const latestGroup = groups.at(-1);
  const timeline = useMemo(
    () =>
      timelineRows(groups, expandedTurns, expandedCalls, searching, {
        turns: turnDefault,
        calls: callDefault,
      }),
    [groups, expandedTurns, expandedCalls, searching, turnDefault, callDefault],
  );
  const allTurnsOpen =
    groups.length > 0 &&
    groups.every(group => expandedTurns[group.key] ?? turnDefault ?? false);
  const callBatches = timelineRows(groups, {}, expandedCalls, false, {
    turns: true,
    calls: callDefault,
  }).filter(row => row.type === 'calls');
  const allCallsOpen = callBatches.every(
    row => row.type === 'calls' && row.open,
  );
  function foldAll(level: 'turns' | 'calls') {
    disclosureHold.current = true;
    stopFollowing();
    if (level === 'turns') {
      setTurnDefault(!allTurnsOpen);
      setExpandedTurns({});
    } else {
      setCallDefault(!allCallsOpen);
      setExpandedCalls({});
    }
  }
  const latestEvent = latestGroup?.events.at(-1);
  function stopFollowing() {
    stick.current = false;
    setAtTail(false);
    if (tailFrame.current !== null) cancelAnimationFrame(tailFrame.current);
  }
  function pinTail() {
    if (!stick.current || searching || detailsOpen || !sameIdentity) return;
    if (tailFrame.current !== null) cancelAnimationFrame(tailFrame.current);
    tailFrame.current = requestAnimationFrame(() => {
      tailFrame.current = null;
      if (stick.current && !dragging.current)
        list.current?.scrollToEnd({ animated: false });
    });
  }
  function jumpLatest() {
    disclosureHold.current = false;
    if (latestGroup)
      setExpandedTurns(value => ({ ...value, [latestGroup.key]: true }));
    stick.current = true;
    setAtTail(true);
    pinTail();
  }
  function toggleTimeline(
    row: Extract<TimelineRow, { type: 'turn' | 'calls' }>,
  ) {
    disclosureHold.current = true;
    stopFollowing();
    if (row.type === 'turn')
      setExpandedTurns(value => ({ ...value, [row.group.key]: !row.open }));
    else setExpandedCalls(value => ({ ...value, [row.key]: !row.open }));
  }
  const current =
    selection && index.events.find(event => event.key === selection.event.key);
  const selectedStep = selection?.event.step;
  const {
    step: fullStep,
    loading: inputLoading,
    failed: inputFailed,
    retry: retryInput,
  } = useToolInput(
    selectedStep
      ? {
          kind: 'tool',
          title: selection!.event.title,
          input: selectedStep.input,
          input_kind: selectedStep.inputKind,
          details_truncated: selectedStep.truncated,
          input_ref: selectedStep.inputRef,
          workdir: selectedStep.workdir,
          operation: selectedStep.operation,
          call: selectedStep.call,
        }
      : undefined,
    detailsOpen ? client : undefined,
    selection?.event.session || agent.session_id,
    agent.home_id,
  );
  const selectedFull =
    fullStep &&
    selectedStep &&
    !fullStep.details_truncated &&
    (selectedStep?.truncated || fullStep.call?.loaded)
      ? {
          ...selection!,
          event: {
            ...selection!.event,
            body: fullStep.input || '',
            step: {
              ...selectedStep,
              input: fullStep.input || '',
              workdir: fullStep.workdir || '',
              truncated: false,
              call: fullStep.call,
            },
          },
        }
      : selection;
  const chosen = sameIdentity && current ? selectedFull : null;
  const showDetails = detailsOpen && !!chosen;
  useModalEscape(
    readerVisible && !profile,
    showDetails ? closeDetail : onClose,
  );
  const history = session !== 'all' && session !== index.sessions.at(-1)?.key;
  useEffect(() => {
    if (selection && !current) {
      setSelection(null);
      setDetailsOpen(false);
      setProfile(null);
    }
  }, [current, selection]);
  useEffect(() => {
    if (
      session !== 'all' &&
      !index.sessions.some(value => value.key === session)
    )
      setSession('all');
  }, [index.sessions, session]);
  function select(event: TraceEvent) {
    Keyboard.dismiss();
    stopFollowing();
    setSelection({ event, turn: safeTurns[event.sourceIndex] });
    setDetailsOpen(true);
    setDetailTab('preview');
    setCopied(false);
  }
  function closeDetail() {
    setDetailsOpen(false);
    requestAnimationFrame(() => {
      const target = findNodeHandle(
        chosen
          ? rows.current.get(chosen.event.key) ||
              rows.current.get('turn:' + chosen.event.turnKey) ||
              searchRef.current
          : searchRef.current,
      );
      if (target) AccessibilityInfo.setAccessibilityFocus(target);
    });
  }
  function changeFilter(action: () => void) {
    action();
    list.current?.scrollToOffset({ offset: 0, animated: false });
    stopFollowing();
    setDetailsOpen(false);
  }
  async function openFile(reference: string) {
    if (!client || !chosen) return;
    try {
      await nativeDocumentPreview.open({
        ...client.documentRequest(
          reference,
          chosen.event.session,
          agent.home_id || '',
          lang,
        ),
        appearance: darkCodeBackground(pal.bg) ? 'dark' : 'light',
      });
    } catch (error) {
      Alert.alert(
        zh ? '无法打开文件' : 'Could not open file',
        documentErrorMessage(
          error instanceof DocumentError ? error.reason : 'failed',
          zh,
        ),
        [
          {
            text: zh ? '复制路径' : 'Copy path',
            onPress: () => Clipboard.setString(reference),
          },
          { text: zh ? '关闭' : 'Close', style: 'cancel' },
        ],
      );
    }
  }
  async function openPreview(url: string) {
    if (!client) return;
    try {
      await nativeWebPreview.open({
        ...client.webPreviewRequest(url, lang),
        appearance: darkCodeBackground(pal.bg) ? 'dark' : 'light',
      });
    } catch (error) {
      Alert.alert(
        zh ? '本地服务预览' : 'Local preview',
        webPreviewErrorMessage(
          error instanceof WebPreviewError ? error.reason : 'failed',
          zh,
        ),
        [
          {
            text: zh ? '复制地址' : 'Copy URL',
            onPress: () => Clipboard.setString(url),
          },
          { text: zh ? '关闭' : 'Close', style: 'cancel' },
        ],
      );
    }
  }
  function openProfile() {
    if (!chosen) return;
    const event = chosen.event;
    setProfile({
      kind: event.kind === 'user' ? (event.from ? 'sender' : 'human') : 'agent',
      agent: { ...agent, agent: event.agent },
      turn: chosen.turn,
      sender: event.from ?? undefined,
    });
  }
  function copy() {
    if (!chosen) return;
    const value =
      detailTab === 'origin'
        ? JSON.stringify(sourceInfo(chosen.event), null, 2)
        : chosen.event.kind === 'tool' && chosen.event.step?.call?.loaded
        ? callRaw(recordedStep(chosen.event))
        : chosen.event.body || chosen.event.title;
    if (!value) return;
    try {
      Clipboard.setString(value);
    } catch {
      setCopied(false);
      Alert.alert(
        zh ? '无法复制' : 'Could not copy',
        zh ? '请稍后重试。' : 'Please try again.',
      );
      return;
    }
    setCopied(true);
    clearTimeout(copyTimer.current);
    copyTimer.current = setTimeout(() => setCopied(false), 1600);
    AccessibilityInfo.announceForAccessibility(zh ? '已复制' : 'Copied');
  }
  const linkColor = readingColors(pal).link;
  const colors = {
    text: pal.fg,
    dim: pal.fg2,
    code: pal.fg,
    codeBg: pal.raised,
    border: pal.divider,
    link: linkColor,
  };
  const buckets = useMemo(
    () => (events.length >= 2 ? overview(events, 60) : []),
    [events],
  );
  function jumpToBucket(fromIndex: number) {
    const targetEvent = events[fromIndex];
    if (!targetEvent) return;
    disclosureHold.current = true;
    stopFollowing();
    const rowIndex = timeline.findIndex(
      row =>
        (row.type === 'event' && row.event.key === targetEvent.key) ||
        (row.type === 'turn' && row.group.key === targetEvent.turnKey),
    );
    if (rowIndex >= 0) {
      list.current?.scrollToIndex({
        index: rowIndex,
        animated: true,
        viewPosition: 0.15,
      });
    }
  }
  const changed =
    !!chosen &&
    !!current &&
    (selection!.event.body !== current.body ||
      JSON.stringify(selection!.event.step) !== JSON.stringify(current.step) ||
      JSON.stringify(selection!.event.context) !==
        JSON.stringify(current.context));
  const twoColumns = split && showDetails;
  const listVisible = twoColumns || !showDetails;
  const detailBack = (
    <TouchableOpacity
      key="trace-detail-nav"
      testID="trace-detail-close"
      accessibilityRole="button"
      accessibilityLabel={
        twoColumns
          ? zh
            ? '收起详情'
            : 'Hide details'
          : zh
          ? '返回轨迹'
          : 'Back to trace'
      }
      onPress={closeDetail}
      style={styles.iconButton}
    >
      <DetailBackIcon color={pal.fg2} split={twoColumns} />
    </TouchableOpacity>
  );
  const turnTime = chosen ? validTime(chosen.event.time, lang) : '';
  return (
    <SafeAreaView
      accessibilityViewIsModal
      onAccessibilityEscape={showDetails ? closeDetail : onClose}
      edges={['top', 'bottom', 'left', 'right']}
      style={[styles.root, { backgroundColor: pal.bg }]}
      onLayout={event => setWidth(event.nativeEvent.layout.width)}
    >
      <View style={[styles.header, { borderBottomColor: pal.divider }]}>
        <View style={styles.flex}>
          <ChromeText
            testID="trace-session-title"
            accessibilityRole="header"
            numberOfLines={split ? 2 : 1}
            style={[
              styles.title,
              !split && styles.compactTitle,
              { color: pal.fg },
            ]}
          >
            {primary(agent) || (zh ? '轨迹' : 'Trace')}
          </ChromeText>
          <ChromeText
            numberOfLines={1}
            style={[styles.caption, { color: pal.fg2 }]}
          >
            {zh ? '轨迹' : 'Trace'}
          </ChromeText>
        </View>
        {listVisible && (
          <TouchableOpacity
            testID="trace-search-toggle"
            accessibilityRole="button"
            accessibilityLabel={zh ? '搜索轨迹' : 'Search trace'}
            accessibilityState={{ expanded: searchOpen }}
            onPress={() => {
              setSearchOpen(value => !value);
            }}
            style={styles.iconButton}
          >
            <SearchIcon size={22} color={query ? BRAND : pal.fg2} />
          </TouchableOpacity>
        )}
        <TouchableOpacity
          testID="trace-close"
          accessibilityRole="button"
          accessibilityLabel={zh ? '关闭轨迹' : 'Close trace'}
          onPress={onClose}
          style={styles.iconButton}
        >
          <CloseIcon color={pal.fg2} />
        </TouchableOpacity>
      </View>
      {listVisible && latestEvent && (
        <View
          testID="trace-progress"
          style={[
            styles.progress,
            { backgroundColor: pal.surface, borderColor: pal.divider },
          ]}
        >
          <View style={styles.progressHead}>
            {!history && !searching && (
              <StatusBadge
                status={agent.status}
                size={18}
                errored={agent.status === 'idle' && !!agent.error}
              />
            )}
            <ChromeText style={[styles.progressTitle, { color: pal.fg }]}>
              {searching && !history
                ? zh
                  ? '筛选结果'
                  : 'Filtered records'
                : history
                ? zh
                  ? '历史会话'
                  : 'History'
                : statusLabel(
                    agent.status === 'idle' && agent.error
                      ? 'errored'
                      : agent.status,
                    lang,
                  )}{' '}
              · {zh ? `第 ${latestEvent.turn} 轮` : `Turn ${latestEvent.turn}`}
            </ChromeText>
            <ChromeText
              numberOfLines={1}
              style={[styles.caption, styles.flex, { color: pal.fg2 }]}
            >
              {traceEventLabel(latestEvent, lang)}
            </ChromeText>
          </View>
          <ChromeText
            testID="trace-progress-session"
            numberOfLines={1}
            style={[styles.progressText, { color: pal.fg }]}
          >
            {primary(agent)}
          </ChromeText>
        </View>
      )}
      {listVisible && (
        <View style={styles.toolbar}>
          {searchOpen && (
            <TextInput
              ref={searchRef}
              testID="trace-search"
              accessibilityLabel={zh ? '搜索轨迹' : 'Search trace'}
              placeholder={zh ? '搜索轨迹' : 'Search trace'}
              placeholderTextColor={pal.fg2}
              value={query}
              onChangeText={value => changeFilter(() => setQuery(value))}
              style={[
                styles.search,
                {
                  backgroundColor: pal.surface,
                  color: pal.fg,
                  borderColor: pal.divider,
                },
              ]}
              returnKeyType="search"
              autoCorrect={false}
              clearButtonMode="while-editing"
            />
          )}
          <ChromeText
            testID="trace-count"
            style={[styles.caption, styles.flex, { color: pal.fg2 }]}
          >
            {traceWindowLabel(events, lang)}
          </ChromeText>
          {(['turns', 'calls'] as const).map(level => {
            const open = level === 'turns' ? allTurnsOpen : allCallsOpen;
            const name =
              level === 'turns'
                ? zh
                  ? '轮次'
                  : 'Turns'
                : zh
                ? '调用'
                : 'Calls';
            const disabled =
              searching ||
              !groups.length ||
              (level === 'calls' && !groups.some(group => group.calls));
            return (
              <TouchableOpacity
                key={level}
                testID={'trace-fold-' + level}
                accessibilityRole="button"
                accessibilityLabel={
                  zh
                    ? `${open ? '收起' : '展开'}所有${name}`
                    : `${
                        open ? 'Collapse' : 'Expand'
                      } all ${name.toLowerCase()}`
                }
                accessibilityState={{ expanded: open, disabled }}
                disabled={disabled}
                onPress={() => foldAll(level)}
                style={[styles.foldButton, { opacity: disabled ? 0.45 : 1 }]}
              >
                <Chevron open={open} size={16} color={pal.fg2} />
                <ChromeText numberOfLines={1} style={{ color: pal.fg }}>
                  {name}
                </ChromeText>
              </TouchableOpacity>
            );
          })}
          <FilterMenu
            label={(() => {
              if (kind === 'all' && session === 'all') {
                return zh ? '筛选' : 'Filter';
              }
              const sessionIndex =
                session === 'all'
                  ? -1
                  : index.sessions.findIndex(v => v.key === session);
              const sessionLabel =
                sessionIndex >= 0
                  ? (zh ? '会话 ' : 'Session ') + (sessionIndex + 1)
                  : '';
              if (kind === 'all' && sessionLabel) {
                return sessionLabel;
              }
              if (sessionLabel) {
                return `${kindLabels[kind][zh ? 1 : 0]} · ${sessionLabel}`;
              }
              return kindLabels[kind][zh ? 1 : 0];
            })()}
            pal={pal}
            lang={lang}
            testID="trace-kind"
            sectionLabels={
              index.sessions.length > 1
                ? [zh ? '记录类型' : 'Record type', zh ? '会话' : 'Session']
                : undefined
            }
            sections={
              index.sessions.length > 1
                ? [
                    Object.entries(kindLabels).map(([value, names]) => ({
                      key: 'kind-' + value,
                      label: names[zh ? 1 : 0],
                      icon: 'history' as const,
                      selected: value === kind,
                      onPress: () =>
                        changeFilter(() => setKind(value as TraceKind | 'all')),
                    })),
                    [
                      {
                        key: 'session-all',
                        label: zh ? '全部会话' : 'All sessions',
                        icon: 'history' as const,
                        selected: session === 'all',
                        onPress: () => changeFilter(() => setSession('all')),
                      },
                      ...index.sessions.map((value, i) => ({
                        key: 'session-' + value.key,
                        label:
                          value.agent +
                          ' · ' +
                          (zh ? '会话 ' : 'Session ') +
                          (i + 1),
                        icon: 'history' as const,
                        selected: value.key === session,
                        onPress: () =>
                          changeFilter(() => setSession(value.key)),
                      })),
                    ],
                  ]
                : [
                    Object.entries(kindLabels).map(([value, names]) => ({
                      key: 'kind-' + value,
                      label: names[zh ? 1 : 0],
                      icon: 'history' as const,
                      selected: value === kind,
                      onPress: () =>
                        changeFilter(() => setKind(value as TraceKind | 'all')),
                    })),
                  ]
            }
          />
        </View>
      )}
      {listVisible && buckets.length >= 2 && (
        <View
          testID="trace-overview"
          accessibilityLabel={zh ? '时间线概览' : 'Timeline overview'}
          style={[
            styles.overview,
            { backgroundColor: pal.surface, borderColor: pal.divider },
          ]}
        >
          {buckets.map((bucket, idx) => {
            const isDark = darkCodeBackground(pal.surface);
            const dominant = bucket.dominant;
            const barColor =
              dominant === 'user'
                ? linkColor
                : dominant === 'assistant'
                ? isDark
                  ? '#B4A3D2'
                  : '#7555A1'
                : dominant === 'tool'
                ? isDark
                  ? '#C5B897'
                  : '#8B6424'
                : pal.fg3;
            const barHeight =
              dominant === 'user'
                ? 14
                : dominant === 'assistant'
                ? 11
                : dominant === 'tool'
                ? 8
                : 6;
            return (
              <TouchableOpacity
                key={`${bucket.from}-${idx}`}
                testID={`trace-overview-bucket-${idx}`}
                accessibilityRole="button"
                accessibilityLabel={
                  zh
                    ? `跳到第 ${bucket.from + 1} 条记录`
                    : `Jump to record ${bucket.from + 1}`
                }
                onPress={() => jumpToBucket(bucket.from)}
                style={styles.overviewHit}
              >
                <View
                  style={[
                    styles.overviewBar,
                    {
                      height: barHeight,
                      backgroundColor: barColor,
                      opacity:
                        chosen &&
                        chosen.event.sourceIndex >= bucket.from &&
                        chosen.event.sourceIndex < bucket.to
                          ? 1
                          : 0.72,
                    },
                  ]}
                />
              </TouchableOpacity>
            );
          })}
        </View>
      )}
      {listVisible && remaining > 0 && (
        <View style={styles.historyBar}>
          <ChromeText style={{ color: pal.fg2 }}>
            {zh ? `还有 ${remaining} 轮更早记录` : `${remaining} earlier turns`}
          </ChromeText>
          {before && client && !historyChanged && (
            <TouchableOpacity
              testID="trace-history-earlier"
              accessibilityRole="button"
              disabled={historyLoading}
              accessibilityState={{
                disabled: historyLoading,
                busy: historyLoading,
              }}
              onPress={loadHistory}
              style={styles.historyAction}
            >
              <ChromeText style={{ color: BRAND }}>
                {historyLoading
                  ? zh
                    ? '正在加载…'
                    : 'Loading…'
                  : historyError
                  ? zh
                    ? '重试'
                    : 'Retry'
                  : zh
                  ? '加载更早记录'
                  : 'Load earlier records'}
              </ChromeText>
            </TouchableOpacity>
          )}
          {historyError && (
            <ChromeText accessibilityRole="alert" style={{ color: pal.fg2 }}>
              {zh
                ? historyChanged
                  ? '源记录已更新，当前阅读位置已保留。'
                  : '暂时无法加载，当前记录已保留。'
                : historyChanged
                ? 'Source records changed. Your position is kept.'
                : 'Could not load. Current records are kept.'}
            </ChromeText>
          )}
        </View>
      )}
      {listVisible && (historyWindow.gap || historyChanged) && (
        <TouchableOpacity
          testID="trace-history-latest"
          accessibilityRole="button"
          style={styles.loadEarlier}
          onPress={() => {
            setHistory({ scope, client, turns: [] });
            setHistoryError(false);
            setHistoryChanged(false);
            setSelection(null);
            onRetry?.();
            stick.current = true;
            disclosureHold.current = false;
          }}
        >
          <ChromeText style={{ color: BRAND }}>
            {zh ? '记录已更新 · 查看最新记录' : 'Records updated · View latest'}
          </ChromeText>
        </TouchableOpacity>
      )}
      {listVisible && earlierAvailable && onLoadEarlier && (
        <TouchableOpacity
          testID="trace-load-earlier"
          accessibilityRole="button"
          accessibilityState={{ disabled: !!loadingEarlier }}
          disabled={loadingEarlier}
          onPress={onLoadEarlier}
          style={styles.loadEarlier}
        >
          <ChromeText style={{ color: pal.fg2 }}>
            {loadingEarlier
              ? zh
                ? '正在加载…'
                : 'Loading…'
              : zh
              ? '加载更早会话'
              : 'Load earlier sessions'}
          </ChromeText>
        </TouchableOpacity>
      )}
      {failed && (
        <View style={styles.errorBar}>
          <ChromeText style={[styles.flex, styles.notice, { color: pal.fg2 }]}>
            {index.events.length
              ? zh
                ? '更新失败，当前显示上次加载的记录。'
                : 'Could not update. Showing loaded records.'
              : zh
              ? '暂时无法读取轨迹。'
              : 'Could not load trace records.'}
          </ChromeText>
          {onRetry && <ConversationReload noteColor={pal.fg2} testID="trace-read-retry" onRetry={onRetry} busy={retrying} failed={retryFailed} zh={zh} />}
        </View>
      )}
      <View
        testID="trace-body"
        style={[styles.body, twoColumns && styles.split]}
      >
        <View
          testID="trace-list-pane"
          style={[
            twoColumns ? styles.splitList : styles.listPane,
            { borderRightColor: pal.divider },
          ]}
        >
          <FlatList
            ref={list}
            accessibilityElementsHidden={!listVisible}
            importantForAccessibility={
              listVisible ? 'auto' : 'no-hide-descendants'
            }
            pointerEvents={listVisible ? 'auto' : 'none'}
            testID="trace-list"
            data={timeline}
            keyExtractor={row => row.key}
            keyboardShouldPersistTaps="handled"
            style={[styles.list, !listVisible && styles.covered]}
            maintainVisibleContentPosition={{ minIndexForVisible: 0 }}
            initialNumToRender={14}
            maxToRenderPerBatch={16}
            windowSize={7}
            onScrollBeginDrag={() => {
              disclosureHold.current = false;
              dragging.current = true;
              stopFollowing();
            }}
            onScrollEndDrag={() => {
              dragging.current = false;
              if (gapRef.current < 60 && !searching) {
                stick.current = true;
                setAtTail(true);
              }
            }}
            onMomentumScrollBegin={() => {
              dragging.current = true;
            }}
            onMomentumScrollEnd={() => {
              dragging.current = false;
            }}
            onScroll={event => {
              const { contentOffset, contentSize, layoutMeasurement } =
                event.nativeEvent;
              gapRef.current =
                contentSize.height - contentOffset.y - layoutMeasurement.height;
              if (
                gapRef.current < 60 &&
                !searching &&
                !detailsOpen &&
                !disclosureHold.current
              ) {
                stick.current = true;
                setAtTail(true);
              } else if (dragging.current) stopFollowing();
            }}
            scrollEventThrottle={16}
            onContentSizeChange={pinTail}
            onLayout={pinTail}
            onScrollToIndexFailed={info => {
              list.current?.scrollToOffset({
                offset: Math.max(0, info.averageItemLength * info.index),
                animated: false,
              });
            }}
            ListEmptyComponent={
              loading ? (
                <LoadingMark color={pal.fg2} style={styles.empty} />
              ) : failed ? null : (
                <ChromeText style={[styles.empty, { color: pal.fg2 }]}>
                  {kind === 'context' &&
                  !index.events.some(event => event.kind === 'context')
                    ? zh
                      ? '此会话记录未包含可读取的上下文'
                      : 'No readable context was recorded in this conversation log'
                    : query || kind !== 'all' || session !== 'all'
                    ? zh
                      ? '没有匹配的记录'
                      : 'No matching records'
                    : zh
                    ? '暂无会话记录'
                    : 'No conversation records yet'}
                </ChromeText>
              )
            }
            renderItem={({ item }) => (
              <TraceTimelineRow
                row={item}
                sessionNumber={
                  item.type === 'turn' && index.sessions.length > 1
                    ? index.sessions.findIndex(
                        value => value.key === item.group.sessionKey,
                      ) + 1
                    : undefined
                }
                pal={pal}
                lang={lang}
                selected={chosen?.event.key || ''}
                onSelect={select}
                onToggle={toggleTimeline}
                foldingDisabled={searching}
                onRef={(key, node) => {
                  if (node) rows.current.set(key, node);
                  else rows.current.delete(key);
                }}
              />
            )}
          />
        </View>
        {!atTail && !searching && !showDetails && !!events.length && (
          <TouchableOpacity
            testID="trace-latest"
            accessibilityRole="button"
            accessibilityLabel={zh ? '回到最新记录' : 'Jump to latest'}
            onPress={jumpLatest}
            style={[
              styles.latest,
              { backgroundColor: pal.surface, borderColor: pal.divider },
            ]}
          >
            <ArrowToBottomIcon size={22} color={BRAND} />
          </TouchableOpacity>
        )}
        {showDetails && chosen && (
          <View
            testID="trace-detail"
            style={[
              styles.detail,
              !twoColumns && styles.detailOverlay,
              { backgroundColor: pal.surface },
            ]}
          >
            {(inputLoading || inputFailed) && (
              <TouchableOpacity
                testID="trace-input-state"
                disabled={!inputFailed}
                onPress={retryInput}
                accessibilityRole={inputFailed ? 'button' : 'text'}
                style={{
                  minHeight: 44,
                  justifyContent: 'center',
                  paddingHorizontal: 16,
                }}
              >
                <Text style={{ color: pal.fg2 }}>
                  {inputLoading
                    ? zh
                      ? '读取完整输入…'
                      : 'Loading full input…'
                    : zh
                    ? '读取失败，点此重试'
                    : 'Could not load. Tap to retry.'}
                </Text>
              </TouchableOpacity>
            )}
            <View style={styles.detailHeader}>
              {!twoColumns && detailBack}
              <TouchableOpacity
                testID="trace-profile"
                accessibilityRole="button"
                accessibilityLabel={
                  chosen.event.kind === 'context'
                    ? zh
                      ? '查看来源'
                      : 'View source'
                    : zh
                    ? '查看说话人资料'
                    : 'View speaker profile'
                }
                onPress={
                  chosen.event.kind === 'context'
                    ? () => setDetailTab('origin')
                    : openProfile
                }
                style={styles.iconButton}
              >
                {chosen.event.kind === 'context' ? (
                  <SIcon name="info" size={24} color={pal.fg2} />
                ) : chosen.event.kind === 'user' ? (
                  chosen.event.from ? (
                    <SenderAvatar from={chosen.event.from} size={28} />
                  ) : (
                    <UserAvatar size={28} />
                  )
                ) : (
                  <AgentAvatar
                    agent={{ ...agent, agent: chosen.event.agent }}
                    size={28}
                    radius={7}
                    bg={pal.raised}
                    fg={pal.fg}
                  />
                )}
              </TouchableOpacity>
              <ChromeText
                numberOfLines={2}
                style={[styles.recordTitle, styles.flex, { color: pal.fg }]}
              >
                {traceEventLabel(chosen.event, lang)}
              </ChromeText>
              {onJumpToTurn && (
                <TouchableOpacity
                  testID="trace-jump-chat"
                  accessibilityRole="button"
                  accessibilityLabel={zh ? '跳到对话' : 'Jump to chat'}
                  onPress={() =>
                    onJumpToTurn({
                      recordId: chosen.turn?.record_id,
                      turnOrdinal:
                        chosen.turn?.turn_ordinal ?? chosen.event.turn,
                      sourceIndex: chosen.event.sourceIndex,
                      turnKey: chosen.event.turnKey,
                    })
                  }
                  style={[
                    styles.jumpChat,
                    { borderColor: pal.divider, backgroundColor: pal.raised },
                  ]}
                >
                  <ChromeText
                    numberOfLines={1}
                    style={[styles.jumpChatText, { color: linkColor }]}
                  >
                    {zh ? '跳到对话' : 'Jump to chat'}
                  </ChromeText>
                </TouchableOpacity>
              )}
              <TouchableOpacity
                testID="trace-copy"
                disabled={
                  inputLoading ||
                  inputFailed ||
                  !!chosen.event.step?.truncated ||
                  !!(chosen.event.step?.call && !chosen.event.step.call.loaded)
                }
                accessibilityRole="button"
                accessibilityLabel={zh ? '复制' : 'Copy'}
                onPress={copy}
                style={styles.iconButton}
              >
                <CopyIcon color={pal.fg2} size={22} />
              </TouchableOpacity>
              {twoColumns && detailBack}
            </View>
            {copied && (
              <ChromeText
                accessibilityLiveRegion="polite"
                style={[styles.notice, { color: pal.fg2 }]}
              >
                {zh ? '已复制' : 'Copied'}
              </ChromeText>
            )}
            <View accessibilityRole="tablist" style={styles.detailTabs}>
              {(['overview', 'preview', 'raw', 'origin'] as const).map(
                (tab, i) => (
                  <TouchableOpacity
                    key={tab}
                    testID={'trace-tab-' + tab}
                    accessibilityRole="tab"
                    accessibilityState={{ selected: tab === detailTab }}
                    onPress={() => setDetailTab(tab)}
                    style={[
                      styles.detailTab,
                      {
                        borderBottomColor:
                          tab === detailTab ? BRAND : 'transparent',
                      },
                    ]}
                  >
                    <ChromeText
                      style={{ color: tab === detailTab ? BRAND : pal.fg2 }}
                    >
                      {Object.values(traceDetailLabels)[i][zh ? 1 : 0]}
                    </ChromeText>
                  </TouchableOpacity>
                ),
              )}
            </View>
            <ScrollView
              testID="trace-detail-scroll"
              style={styles.flex}
              contentContainerStyle={styles.detailContent}
              keyboardShouldPersistTaps="handled"
            >
              <Text selectable style={[styles.meta, { color: pal.fg2 }]}>
                {traceDetailMetadata(chosen.event, lang, turnTime)}
              </Text>
              {!!chosen.event.step?.workdir && (
                <Text selectable style={[styles.meta, { color: pal.fg2 }]}>
                  {zh ? '工作目录：' : 'Working directory: '}
                  {displayWorkdir(chosen.event.step.workdir)}
                </Text>
              )}
              {(detailTab === 'overview' || detailTab === 'origin') &&
                (chosen.event.step?.truncated ||
                  chosen.event.context?.truncated) && (
                  <ChromeText style={[styles.notice, { color: pal.fg2 }]}>
                    {zh
                      ? '内容较长，仅显示已记录的部分。'
                      : 'Only the recorded portion is available.'}
                  </ChromeText>
                )}
              {(detailTab === 'overview' || detailTab === 'origin') &&
                chosen.event.step &&
                !chosen.event.step.input &&
                !chosen.event.step.call && (
                  <ChromeText style={[styles.notice, { color: pal.fg2 }]}>
                    {zh
                      ? '此调用仅记录了摘要。'
                      : 'Only a call summary was recorded.'}
                  </ChromeText>
                )}
              {changed && (
                <TouchableOpacity
                  testID="trace-update-detail"
                  accessibilityRole="button"
                  onPress={() => {
                    setSelection({
                      event: current!,
                      turn: safeTurns[current!.sourceIndex],
                    });
                    setCopied(false);
                  }}
                  style={styles.update}
                >
                  <ChromeText style={{ color: BRAND }}>
                    {zh ? '有新内容，更新详情' : 'New content · Update details'}
                  </ChromeText>
                </TouchableOpacity>
              )}
              <CopyFeedbackContext.Provider value>
                {detailTab === 'overview' ? (
                  <View testID="trace-overview-facts" style={{ gap: 12 }}>
                    {overviewFacts(chosen.event, lang).map(fact => (
                      <View key={fact.label}>
                        <ChromeText style={{ color: pal.fg2 }}>
                          {fact.label}
                        </ChromeText>
                        <Text
                          selectable
                          style={{
                            color: pal.fg,
                            fontSize,
                            lineHeight: fontSize * 1.6,
                          }}
                        >
                          {fact.value}
                        </Text>
                      </View>
                    ))}
                    <Text
                      selectable
                      numberOfLines={4}
                      style={{ color: pal.fg, fontSize }}
                    >
                      {traceEventPreview(chosen.event, lang)}
                    </Text>
                  </View>
                ) : detailTab === 'origin' ? (
                  <View testID="trace-origin">
                    <CodeText
                      source={JSON.stringify(sourceInfo(chosen.event), null, 2)}
                      hint="json"
                      dark={darkCodeBackground(pal.surface)}
                      lang={lang}
                      fontSize={Math.max(12, fontSize - 1)}
                    />
                  </View>
                ) : chosen.event.kind === 'tool' && chosen.event.step?.call ? (
                  <ToolCallDetails
                    key={chosen.event.key}
                    step={recordedStep(chosen.event)}
                    lang={lang}
                    dark={darkCodeBackground(pal.surface)}
                    fontSize={Math.max(12, fontSize - 1)}
                    raw={detailTab === 'raw'}
                    disabled={
                      inputLoading ||
                      inputFailed ||
                      !chosen.event.step.call.loaded
                    }
                  />
                ) : chosen.event.kind === 'tool' ||
                  (chosen.event.kind === 'context' &&
                    chosen.event.title === 'Environment') ||
                  detailTab === 'raw' ? (
                  <CodeBlock
                    key={chosen.event.key + ':' + detailTab}
                    source={chosen.event.body}
                    title={chosen.event.title}
                    hint={
                      detailTab === 'raw'
                        ? 'text'
                        : toolCodeHint(
                            chosen.event.title,
                            chosen.event.step?.inputKind,
                            chosen.event.step?.operation,
                          )
                    }
                    dark={darkCodeBackground(pal.surface)}
                    lang={lang}
                    fontSize={Math.max(12, fontSize - 1)}
                    disabled={
                      inputLoading ||
                      inputFailed ||
                      !!chosen.event.step?.truncated ||
                      !!(
                        chosen.event.step?.call &&
                        !chosen.event.step.call.loaded
                      )
                    }
                    allowFormat={detailTab === 'preview'}
                    allowEmbedded={detailTab === 'preview'}
                    initialFormatted={detailTab === 'preview'}
                    testIDPrefix="trace-code"
                    textTestID="trace-source"
                    showCopy={false}
                  />
                ) : (
                  <MarkdownView
                    source={previewText(chosen.event)}
                    colors={colors}
                    fontSize={fontSize}
                    selectable
                    lang={lang}
                    openFile={client ? openFile : undefined}
                    openPreview={client ? openPreview : undefined}
                  />
                )}
              </CopyFeedbackContext.Provider>
            </ScrollView>
          </View>
        )}
      </View>
      {profile && sameIdentity && chosen && (
        <ParticipantProfileModal
          target={profile}
          client={client}
          lang={lang}
          onClose={() => setProfile(null)}
        />
      )}
    </SafeAreaView>
  );
}
function validTime(value: string, lang: Lang) {
  const date = new Date(value);
  return value && !isNaN(date.getTime())
    ? date.toLocaleString(lang === 'zh' ? 'zh-CN' : 'en-US')
    : '';
}
function DetailBackIcon({ color, split }: { color: string; split: boolean }) {
  return (
    <Svg width={22} height={22} viewBox="0 0 24 24">
      <Path
        d={split ? 'm9 6 6 6-6 6' : 'm15 6-6 6 6 6'}
        stroke={color}
        fill="none"
        strokeWidth={1.8}
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </Svg>
  );
}
function CloseIcon({ color }: { color: string }) {
  return (
    <Svg width={22} height={22} viewBox="0 0 24 24" fill="none">
      <Path
        d="m6 6 12 12M6 18 18 6"
        stroke={color}
        strokeWidth={1.8}
        strokeLinecap="round"
      />
    </Svg>
  );
}
function FilterMenu({
  label,
  sections,
  sectionLabels,
  pal,
  lang,
  testID,
}: {
  label: string;
  sections: MenuItem[][];
  sectionLabels?: string[];
  pal: Palette;
  lang: Lang;
  testID: string;
}) {
  const ref = useRef<View>(null),
    [visible, setVisible] = useState(false),
    [anchor, setAnchor] = useState<MenuAnchor | null>(null);
  return (
    <>
      <TouchableOpacity
        ref={ref}
        testID={testID}
        accessibilityRole="button"
        accessibilityLabel={label}
        style={[
          styles.pill,
          { backgroundColor: pal.surface, borderColor: pal.divider },
        ]}
        onPress={() => {
          setAnchor(null);
          ref.current?.measureInWindow((x, y, width, height) =>
            setAnchor({ x, y, width, height }),
          );
          setVisible(true);
        }}
      >
        <ChromeText numberOfLines={1} style={{ color: pal.fg2 }}>
          {label}
        </ChromeText>
        <SIcon name="chevronDown" size={16} color={pal.fg2} />
      </TouchableOpacity>
      <AnchoredMenu
        visible={visible}
        anchor={anchor}
        title={label}
        sections={sections}
        sectionLabels={sectionLabels}
        pal={pal}
        closeLabel={lang === 'zh' ? '关闭' : 'Close'}
        onClose={() => setVisible(false)}
      />
    </>
  );
}
const styles = StyleSheet.create({
  progress: {
    marginHorizontal: 12,
    marginTop: 10,
    padding: 12,
    borderRadius: 12,
    borderWidth: StyleSheet.hairlineWidth,
    gap: 6,
  },
  progressHead: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  progressTitle: { fontSize: 13, fontWeight: '600', flexShrink: 1 },
  progressText: { fontSize: 14, lineHeight: 21, minHeight: 29 },
  latest: {
    position: 'absolute',
    right: 16,
    bottom: 16,
    width: 44,
    height: 44,
    borderRadius: 22,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  errorBar: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 8,
  },
  root: { flex: 1 },
  flex: { flex: 1, minWidth: 0 },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    paddingHorizontal: 16,
    paddingVertical: 8,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  title: { fontSize: 20, fontWeight: '600' },
  compactTitle: { fontSize: 16 },
  caption: { fontSize: 12, lineHeight: 18 },
  iconButton: {
    width: 44,
    height: 44,
    alignItems: 'center',
    justifyContent: 'center',
  },
  foldButton: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    minHeight: 44,
    paddingHorizontal: 6,
  },
  toolbar: {
    paddingHorizontal: 12,
    paddingVertical: 6,
    gap: 8,
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
  },
  overview: {
    marginHorizontal: 12,
    marginBottom: 6,
    height: 18,
    borderRadius: 6,
    borderWidth: StyleSheet.hairlineWidth,
    flexDirection: 'row',
    alignItems: 'stretch',
    overflow: 'hidden',
    paddingHorizontal: 2,
    paddingVertical: 2,
    gap: 1,
  },
  overviewHit: { flex: 1, minWidth: 2, justifyContent: 'flex-end' },
  overviewBar: { width: '100%', borderRadius: 2 },
  jumpChat: {
    minHeight: 34,
    paddingHorizontal: 10,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
    alignItems: 'center',
    justifyContent: 'center',
  },
  jumpChatText: { fontSize: 12, fontWeight: '600' },
  search: {
    flexBasis: '100%',
    minHeight: 44,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 10,
    paddingHorizontal: 14,
    fontSize: 15,
  },
  pill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    minHeight: 44,
    maxWidth: '100%',
    paddingHorizontal: 14,
    paddingVertical: 10,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 8,
    justifyContent: 'center',
  },
  notice: {
    fontSize: 12,
    lineHeight: 18,
    paddingHorizontal: 14,
    paddingVertical: 8,
  },
  body: { flex: 1, minHeight: 0 },
  split: { flexDirection: 'row' },
  list: { flex: 1 },
  listPane: { flex: 1, minWidth: 0, minHeight: 0 },
  covered: { opacity: 0 },
  detailOverlay: { position: 'absolute', top: 0, left: 0, right: 0, bottom: 0 },
  splitList: {
    flexGrow: 0,
    flexShrink: 0,
    width: 320,
    minWidth: 320,
    maxWidth: 320,
    borderRightWidth: StyleSheet.hairlineWidth,
  },
  record: {
    paddingHorizontal: 16,
    paddingVertical: 14,
    gap: 5,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  recordHead: { flexDirection: 'row', gap: 10, alignItems: 'center' },
  kind: { fontSize: 11, fontWeight: '600' },
  recordTitle: { fontSize: 15, fontWeight: '600', lineHeight: 22 },
  preview: { fontSize: 13, lineHeight: 20 },
  detail: { flex: 1, minWidth: 0 },
  detailHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    padding: 8,
  },
  detailContent: { padding: 16, paddingBottom: 36 },
  meta: { fontSize: 12, lineHeight: 20, marginBottom: 8 },
  detailTabs: { flexDirection: 'row', flexWrap: 'wrap', marginVertical: 8 },
  detailTab: {
    minHeight: 44,
    paddingHorizontal: 10,
    justifyContent: 'center',
    borderBottomWidth: 2,
  },
  source: { lineHeight: 24 },
  mono: { fontFamily: Platform.OS === 'ios' ? 'Menlo' : 'monospace' },
  sourceBlock: { width: '100%', minWidth: 0 },
  update: { minHeight: 44, justifyContent: 'center', paddingVertical: 10 },
  historyBar: {
    minHeight: 44,
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 16,
    gap: 8,
  },
  historyAction: {
    minHeight: 44,
    paddingHorizontal: 8,
    justifyContent: 'center',
  },
  loadEarlier: {
    minHeight: 44,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 16,
  },
  empty: { margin: 24, textAlign: 'center', fontSize: 14, lineHeight: 22 },
});
