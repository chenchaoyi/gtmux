import {KeyboardAvoidingView} from '../ui/KeyboardAvoidingView';
import {useLivePaneSource} from './useLivePaneSource';
import {NavigationContext} from '@react-navigation/native';
import {ConversationReadError, paneReadProblem, type PaneReadProblem} from '../api/client';
import {newSendId} from '../api/sendId';
import {noteChatEchoReceipt, beginChatEcho, chatEchoRecorded, type PendingChatEcho} from './pendingChatEcho';
import type {SendDelivery} from '../ui/sendReceipt';
import {HQWorkspaceView} from './HQWorkspaceView';
import {ScreenErrorBoundary} from '../ui/ErrorBoundary';
// HQ opens the shared matter overview when supported. HQConsoleView retains the
// existing mediated input, live transcript, decisions and resource readers; it is
// also the complete fallback for older servers. No direct worker send is added.

import React, {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {Alert, Animated, AppState, View, Text, ScrollView, TouchableOpacity, StyleSheet, Keyboard, Platform} from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import Clipboard from '@react-native-clipboard/clipboard';
import {SafeAreaView} from 'react-native-safe-area-context';
import {Agent} from '../api/types';
import {Debug} from '../debug';
import {ApiError, type CommandPayload, DigestRow, HQBoard, HQEvent, InsightsReport, isAuthError, KnowledgeIndex, SendPayload, TranscriptTurn, UsageReport} from '../api/client';
import type {HQCalibrationOmissionRequest, HQCalibrationOverrideRequest} from '../api/hqWorkspace';
import {useAgents} from '../state/AgentsContext';
import {createReadTask, startReadPolling, useScreenFocused} from '../state/readTask';
import {useApp} from '../state/AppContext';
import {ERRORED_COLOR, paletteFor, StatusColor} from '../ui/theme';
import {adjustSessionFont, DEFAULT_SESSION_FONT, LEGACY_FONT_KEY, restoreSessionFont, SESSION_FONT_KEY} from '../ui/fontSettings';
import {Composer} from '../ui/Composer';
import type {HQPrefill} from '../ui/hqPrompt';
import {draftKeyFor} from '../state/drafts';
import {historyScope} from '../state/history';
import {acts, tally} from './hqActsModel';
import {AnsiLine} from '../ui/ansi';
import {MOBILE_SCROLLBACK_LINES, hasPaneOutput} from '../ui/term';
import {makeLineCache, parsePaneTextCached} from '../ui/termLineCache';
import {SessionReset} from '../ui/chatWindow';
import {ChatView, type ChatJumpTarget} from '../ui/ChatView';
import {LIVE_INITIAL_TAIL_LINES} from '../ui/LiveProgress';
import {SessionToolsMenu} from '../ui/SessionToolsMenu';
import {TraceModal, type TraceJumpTarget} from '../trace/TraceModal';
import {DiffModal} from '../ui/DiffModal';
import {LiveTerminalModal} from '../ui/LiveTerminalModal';
import {SessionInteractionCard} from '../ui/SessionInteractionCard';
import {usePaneInteraction} from '../state/usePaneInteraction';
import {useTerminalKeys} from '../ui/terminalKeys';
import {CHROME_ANIM_MS, ChromeState, chromeDecision} from '../ui/liveEdge';
import {useKeyboardChrome} from '../ui/useKeyboardChrome';
import {HQ_INSPECTOR_WIDTH, READING_WIDTH, SizeClass} from '../ui/layout';
import {KeyBus} from '../keys/bus';
import {nativeDocumentPreview} from '../documents/nativePreview';
import {DocumentError, documentErrorMessage} from '../documents/references';
import {nativeWebPreview} from '../preview/nativeWebPreview';
import {WebPreviewError, webPreviewErrorMessage} from '../preview/localhostUrl';
import {BoardSheet} from './BoardSheet';
import {InsightsSheet} from './InsightsSheet';
import {KnowledgeSheet} from './KnowledgeSheet';
import {UsageSheet} from './UsageSheet';
import {knowledgeValue, knowledgeOverdue} from './knowledgeModel';
import {SendFailedBar} from '../ui/SendFailedBar';
import {useSendRecovery} from '../ui/useSendRecovery';
import {classifySendFailure} from '../ui/sendFailure';
import {paneEchoConfirmed, verifySendStatus} from './sendReconcile';
import type {SendFailureCode} from '../api/sendFailureCode';
import {RunningRow} from '../ui/RunningRow';
import {TasksSheet} from '../ui/TasksSheet';
import {HQActsSheet} from './HQActsSheet';
import {BackgroundTask, elapsed, showRow, tally as taskTally} from '../api/backgroundTasks';
import {HQResourceRequest, useWorkspace} from '../state/WorkspaceContext';
import {AskItem, askQuote, parseBoardSections} from './boardSections';
import {acts as supervisorActs} from './hqActsModel';
import {HQHeader} from './HQHeader';
import {consoleHeaderModel, type HQMatterCounts} from './hqWorkspaceModel';
import {ResourceState, WindowPct, headerModel, insightsDoorValue, usageDoorValue} from './hqHeaderModel';
import {machineWarn} from './usageModel';
import {usageFailure, USAGE_READ_TIMEOUT_MS, type UsageFailure} from './usageFailure';
import {
  Zone,
  running,
  assessment,
  askOf,
  boardAge,
  decisions,
  initialZone,
  relTime,
  sessionName,
  windowNo,
} from './hqZones';

const hit = {top: 14, bottom: 14, left: 14, right: 14};

/** The phone's route: the view with a back button. The iPad's main pane renders HQView. */
export function HQScreen({route, navigation}: any) {
  return (
    <HQView
      agent={route.params.agent}
      prefill={route.params.prefill}
      openResource={route.params.openResource}
      initialMatterId={route.params.initialMatterId}
      onBack={() => navigation.goBack()}
    />
  );
}

// How often the visible console re-reads its transcript (conditionally: a 304 when
// nothing changed).
const EMPTY_KNOWLEDGE: KnowledgeIndex = {
  entries: [], topics: [], promotions: {pending: 0}, candidates: {pending: 0},
};
const EMPTY_TURNS: TranscriptTurn[] = [];
const HQ_ACTIVE_POLL_MS = 4000;
const HQ_IDLE_POLL_MS = 8000;

export function HQView(
  props: React.ComponentProps<typeof HQConsoleView> & {initialMatterId?: string},
) {
  const {pal, lang} = useApp();
  return (
    <ScreenErrorBoundary name="HQScreen" pal={pal} lang={lang} resetKey={props.agent.pane_id}>
      <HQWorkspaceView {...props} renderConsole={renderHQConsole} />
    </ScreenErrorBoundary>
  );
}
const renderHQConsole = (props: React.ComponentProps<typeof HQConsoleView>) => <HQConsoleView {...props} />;

export function HQConsoleView({agent: hq, prefill: prefillProp, onBack, onShowSidebar, layout = 'compact', showInspector = true, openResource, onResourceExit, workspaceMode = false, matterSummary, initialBoard, initialBoardLoading, initialBoardError, initialInsights, initialInsightsUnsupported}: {agent: Agent; prefill?: string | HQPrefill; onBack?: () => void; onShowSidebar?: () => void; layout?: SizeClass; showInspector?: boolean; openResource?: HQResourceRequest; onResourceExit?: (destination: 'overview' | 'console') => void; workspaceMode?: boolean; matterSummary?: HQMatterCounts; initialBoard?: HQBoard; initialBoardLoading?: boolean; initialBoardError?: boolean; initialInsights?: InsightsReport | null; initialInsightsUnsupported?: boolean}) {
  const {select} = useWorkspace();
  // A regular shell keeps a fixed, non-folding header and reading-width chat/composer even
  // in portrait or workspace mode; `regular` tracks whether the side inspector also fits.
  const isRegular = layout === 'regular';
  const regular = isRegular && showInspector;
  const {client, agents, conn, demo, isGuest} = useAgents();
  const {pal, lang, fontPref, returnSends} = useApp();
  const [chatJumpTarget, setChatJumpTarget] = useState<ChatJumpTarget | null>(null);
  const jumpSeq = useRef(0);
  const live = useMemo(() => agents.find(a => a.pane_id === hq.pane_id) ?? hq, [agents, hq]);
  const zh = lang === 'zh';
  const t = (en: string, cn: string) => (zh ? cn : en);

  const [digest, setDigest] = useState<DigestRow[]>([]);
  const [week, setWeek] = useState<WindowPct[]>([]);
  const [tokens, setTokens] = useState<{today_out?: number; week_out?: number} | null>(null);
  const [usageFull, setUsageFull] = useState<UsageReport | null>(null);
  const [usageProblem, setUsageProblem] = useState<UsageFailure | null>(null);
  const [usageUnsupported, setUsageUnsupported] = useState(false);
  const [usageReadAt, setUsageReadAt] = useState(0);
  const retryUsage = useRef<() => void>(() => {});
  const refreshKnowledgeRef = useRef<() => void>(() => {});
  const refreshBoardRef = useRef<() => void>(() => {});
  const [boardRefreshing, setBoardRefreshing] = useState(false);
  const [usageOpen, setUsageOpen] = useState(openResource?.page === 'usage');
  const [insightsOpen, setInsightsOpen] = useState(openResource?.page === 'insights');
  const [insightsReport, setInsightsReport] = useState<InsightsReport | null>(() => initialInsights ?? null);
  const [insightsUnsupported, setInsightsUnsupported] = useState<boolean>(() => Boolean(initialInsightsUnsupported));
  const [res, setRes] = useState<ResourceState | null>(null);
  const [board, setBoard] = useState<HQBoard | null>(() => initialBoard ?? null);
  const boardRef = useRef<HQBoard | null>(board);
  boardRef.current = board;
  // The three doors' first fetch: a door still pending draws as a loading tile in place,
  // so the header does not assemble itself one tile at a time in front of the reader.
  const [doorsFailed, setDoorsFailed] = useState({
    board: Boolean(initialBoardError),
    knowledge: false,
    usage: false,
  });
  const [doorsPending, setDoorsPending] = useState({
    board: !demo && (initialBoardLoading ?? initialBoard === undefined),
    knowledge: !demo,
    usage: !demo,
  });
  const settle = (k: 'board' | 'knowledge' | 'usage') => setDoorsPending(p => (p[k] ? {...p, [k]: false} : p));
  const boardClientRef = useRef(client);
  useEffect(() => {
    if (boardClientRef.current !== client) {
      boardClientRef.current = client;
      setBoard(initialBoard ?? null);
      setDoorsFailed(p => ({...p, board: Boolean(initialBoardError)}));
      setDoorsPending(p => ({
        ...p,
        board: !demo && (initialBoardLoading ?? initialBoard === undefined),
      }));
      setInsightsReport(initialInsights ?? null);
      setInsightsUnsupported(Boolean(initialInsightsUnsupported));
    } else {
      if (initialBoard && board === null) {
        setBoard(initialBoard);
        setDoorsFailed(p => ({...p, board: false}));
        setDoorsPending(p => ({...p, board: false}));
      }
      if (initialInsights && insightsReport === null) {
        setInsightsReport(initialInsights);
        setInsightsUnsupported(false);
      } else if (initialInsightsUnsupported && !insightsReport) {
        setInsightsUnsupported(true);
      }
    }
  }, [client, initialBoard, initialBoardLoading, initialBoardError, initialInsights, initialInsightsUnsupported, demo, board, insightsReport]);
  // The supervisor's own acts (a separate, narrowed feed — see the poll below).
  const [actFeed, setActFeed] = useState<HQEvent[]>([]);
  const [traceOpen, setTraceOpen] = useState(false), [diffOpen, setDiffOpen] = useState(false), [terminalOpen, setTerminalOpen] = useState(false);
  const answeredAt = useRef(0);
  const [fontSize, setFontSize] = useState(DEFAULT_SESSION_FONT);
  useEffect(() => {
    let alive = true;
    Promise.all([AsyncStorage.getItem(SESSION_FONT_KEY), AsyncStorage.getItem(LEGACY_FONT_KEY)])
      .then(([val, legacy]) => {
        if (alive) setFontSize(restoreSessionFont(val, legacy));
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, []);
  useEffect(() => {
    const up = KeyBus.on('font.up', () => {
      setFontSize(s => {
        const next = adjustSessionFont(s, 1);
        AsyncStorage.setItem(SESSION_FONT_KEY, String(next)).catch(() => {});
        return next;
      });
    });
    const down = KeyBus.on('font.down', () => {
      setFontSize(s => {
        const next = adjustSessionFont(s, -1);
        AsyncStorage.setItem(SESSION_FONT_KEY, String(next)).catch(() => {});
        return next;
      });
    });
    return () => {
      up();
      down();
    };
  }, []);
  const chatIdentity = useMemo(() => ({client, pane: hq.pane_id, session: live.session_id, home: live.home_id, agent: live.agent, observation: JSON.stringify([live.observed_conversation?.session_id, live.observed_conversation?.home_id, live.observed_conversation?.state])}), [client, hq.pane_id, live.session_id, live.home_id, live.agent, live.observed_conversation?.session_id, live.observed_conversation?.home_id, live.observed_conversation?.state]);
  const [chatRecord, setChatRecord] = useState<{identity: typeof chatIdentity; turns: TranscriptTurn[]; reset?: SessionReset; includesEarlier?: boolean; loaded: boolean; failed?: boolean; retryBinding?: boolean; associationFailed?: boolean; readOnlyHistory?: boolean; earlierAvailable: boolean}>({identity: chatIdentity, turns: [], loaded: false, earlierAvailable: false});
  const historyReadOnly = (chatRecord.identity === chatIdentity && !!chatRecord.readOnlyHistory) || !!live.observed_conversation;
  const historyReadOnlyRef = useRef(false); historyReadOnlyRef.current = historyReadOnly;
  const turns = chatRecord.identity === chatIdentity ? chatRecord.turns : EMPTY_TURNS;
  const latestTurns = useRef(turns); latestTurns.current = turns;
  const sendIdentity = useRef(chatIdentity); sendIdentity.current = chatIdentity;
  const sendMounted = useRef(true);
  useEffect(() => {sendMounted.current = true; return () => {sendMounted.current = false;};}, []);
  const sendAttempt = useRef(0);
  const pendingAttempt = useRef(0);
  const pendingEcho = useRef<PendingChatEcho | null>(null);
  const echoAttempts = useRef(new Map<string, PendingChatEcho>());
  // Set when the supervisor's session began with a `/clear`/`/new` — including the
  // `gtmux hq --rotate` HQ performs on itself. The console then shows this shift whole
  // and the shift before it not at all, which without a word reads as a broken app: on
  // 2026-08-09 a cleared 400-turn shift showed three bubbles and cost a diagnosis.
  const sessionReset = chatRecord.identity === chatIdentity && !chatRecord.includesEarlier ? chatRecord.reset : undefined;
  const loaded = chatRecord.identity === chatIdentity && chatRecord.loaded;
  const [pending, setPending] = useState<string | undefined>();
  const [pendingDelivered, setPendingDelivered] = useState(false);
  const [pendingDelivery, setPendingDelivery] = useState<SendDelivery | undefined>();
  // Retire the optimistic row in this commit, before passive effect cleanup.
  const visiblePendingPrompt = pendingEcho.current && !chatEchoRecorded(pendingEcho.current, turns) ? pending : undefined;
  const incomingPrefillText = typeof prefillProp === 'string' ? prefillProp : prefillProp?.text;
  const incomingPrefillAt = typeof prefillProp === 'string' ? undefined : prefillProp?.at;
  const [selected, setSelected] = useState<DigestRow | null>(null);
  const [zone, setZone] = useState<Zone | null>(() => (incomingPrefillText ? 'console' : null)); // null until the first digest picks it
  const [boardOpen, setBoardOpen] = useState(openResource?.page === 'board');
  const [tasks, setTasks] = useState<BackgroundTask[]>([]);
  const [tasksOpen, setTasksOpen] = useState(false);
  // The "HQ did" row's list. The row switched to the Console, which was usually the zone
  // already open, so a tap changed nothing the reader could see (2026-10-05).
  const [actsOpen, setActsOpen] = useState(false);
  const runningTasks = useMemo(() => taskTally(tasks), [tasks]);
  // The knowledge base —HQ's long-term memory, beside the board's working memory
  // (hq-knowledge-on-phone). Polled with the rest: the promotion queue is a debt whose
  // count belongs on the header row, so it cannot wait until the sheet is opened.
  const [knowledgeSnapshot, setKnowledgeSnapshot] = useState<{owner: typeof client; value: KnowledgeIndex}>();
  const knowledge = knowledgeSnapshot?.owner === client ? knowledgeSnapshot.value : EMPTY_KNOWLEDGE;
  const [knowledgeOpen, setKnowledgeOpen] = useState(openResource?.page === 'knowledge');
  const [knowledgeTabOverride, setKnowledgeTabOverride] = useState<{tab?: 'knowledge' | 'calibration'; at?: number} | null>(() =>
    openResource?.page === 'knowledge' ? {tab: openResource.tab, at: openResource.at} : null,
  );
  useEffect(() => {
    if (!openResource) return;
    setBoardOpen(openResource.page === 'board');
    setUsageOpen(openResource.page === 'usage');
    setKnowledgeOpen(openResource.page === 'knowledge');
    setKnowledgeTabOverride(
      openResource.page === 'knowledge' ? {tab: openResource.tab, at: openResource.at} : null,
    );
    setInsightsOpen(openResource.page === 'insights');
  }, [openResource]);
  const [knowledgeOpenAt, setKnowledgeOpenAt] = useState<{id: string; at: number} | null>(null);
  // esc (keys/keymap) closes whichever sheet is open.
  useEffect(
    () =>
      KeyBus.on('sheet.close', () => {
        setKnowledgeOpen(false);
        setKnowledgeOpenAt(null);
        setKnowledgeTabOverride(null);
        setBoardOpen(false);
        setUsageOpen(false);
        setInsightsOpen(false);
        setTasksOpen(false);
        setTerminalOpen(false);
        if (openResource) onResourceExit?.('overview');
      }),
    [openResource, onResourceExit],
  );
  // The board's outline. Parsed here because the sheet is unmounted until opened, and
  // re-parsing 48k characters on every open would be work the poll already did.
  const boardSections = useMemo(() => parseBoardSections(board?.text ?? ''), [board?.text]);
  // The assessment headline is the supervisor's synthesized conclusion — it can run
  // long. Collapsed to 2 lines by default; tapping it expands to the full text so it
  // is never stranded truncated with no way to read the rest.
  // The verdict's disclosure — everything the old header showed standing.
  const [briefOpen, setBriefOpen] = useState(false);
  // Collapsing top (like the terminal/Detail header): the header (verdict, counts, the
  // three doors) and the zone tabs hide as you scroll into a zone's body, reclaiming the
  // height for content, and reappear at the top. `collapse` 0 = shown, 1 = hidden.
  //
  // THE TOP CHROME FLOATS, exactly as Detail's does since 2026-09-10: it is drawn over the
  // zone rather than above it in the column, and folds by sliding out on `translateY`, so
  // the scroll view underneath keeps one frame for its whole life. This page kept
  // animating the chrome's HEIGHT for a month longer, and on 2026-09-12 the user found the
  // consequence Detail had already been cured of: a small upward scroll folded the header,
  // the viewport grew by the header's height, the console's distance from its tail shrank
  // by the same amount and asked for the header back, which shrank the viewport again —
  // fold, unfold, fold, until a scroll longer than the header out-ran it ("轻轻滑动一下…
  // 反复折叠展开来回换，只有上滑比较大一截的时候才会稳定"). No decision rule can fix a
  // measurement that the decision itself changes; see `ui/liveEdge`.
  //
  // The content underneath carries a constant top padding of `chromeH`, so the oldest
  // line can still be scrolled clear of the chrome.
  const scrollCollapse = useRef(new Animated.Value(0)).current;
  const {collapse, keyboardVisible} = useKeyboardChrome(scrollCollapse);
  const [headerH, setHeaderH] = useState(0);
  const [tabsH, setTabsH] = useState(0);
  // Both bands fold on one driver, so the distance the chrome slides out — and the padding
  // the content carries — is their SUM. A band folded but not counted would slide only
  // partway out, or leave content starting underneath it.
  const chromeH = headerH + (workspaceMode ? 0 : tabsH);
  const chrome = useRef<ChromeState>({hidden: false, settledAt: 0});
  const lastGap = useRef(0);
  // One rule, shared with Detail: `ui/liveEdge`. No decision is taken from a frame
  // measured mid-animation; the newest reading is re-asked when the animation ends.
  const runEdge = useCallback(
    (gap: number) => {
      const d = chromeDecision(chrome.current, {gap, now: Date.now()});
      if (!d.change) return;
      chrome.current = d;
      Animated.timing(scrollCollapse, {
        toValue: d.hidden ? 1 : 0,
        duration: CHROME_ANIM_MS,
        // Transform + opacity only, so the fold runs on the UI thread.
        useNativeDriver: true,
      }).start(({finished}) => {
        if (finished) runEdge(lastGap.current); // answer whatever arrived mid-flight
      });
    },
    [scrollCollapse],
  );
  const onLiveEdge = useCallback(
    (gap: number) => {
      lastGap.current = gap;
      runEdge(gap);
    },
    [runEdge],
  );
  // Top-anchored zones (calls / HQ's work) do NOT fold. Their content starts under the
  // chrome and reads downward, so a fold at 72pt would leave a blank band the rest of the
  // chrome's height above the first row (seen on the simulator, 2026-09-12). The chrome
  // instead scrolls away WITH the content, in step, clamped at its own height — a plain
  // scrolling header — and comes back the same way. Driven on the UI thread from the
  // zone's own offset; no decision, so nothing to flicker.
  const zoneOffset = useRef(new Animated.Value(0)).current;
  const onZoneScroll = useMemo(
    () => Animated.event([{nativeEvent: {contentOffset: {y: zoneOffset}}}], {useNativeDriver: true}),
    [zoneOffset],
  );
  const [now, setNow] = useState(() => Math.floor(Date.now() / 1000));
  // The HQ pane's live screen. Without it the console had NO progress surface: your
  // prompt echoed, then nothing until the reply landed, so a long turn was
  // indistinguishable from a dead app. ChatView renders it as the same "live" card the
  // worker Detail has —HQ was the only place passing an empty screen.
  const captureGeneration = useRef(0);
  const [paneText, setPaneText] = useState('');
  const {source: paneReadIdentity, pending: liveBindingPending} = useLivePaneSource(
    client, live, chatRecord.identity === chatIdentity ? chatRecord : undefined);
  const [captureIdentity, setCaptureIdentity] = useState<typeof paneReadIdentity>();
  const [paneFailure, setPaneFailure] = useState<{scope: typeof paneReadIdentity; reason: PaneReadProblem}>();
  const liveProblem = paneFailure?.scope === paneReadIdentity ? paneFailure.reason : undefined;
  const navigation = React.useContext(NavigationContext) as {navigate: (route: string) => void} | undefined;
  const focused = useScreenFocused();
  const recovery = useSendRecovery(chatIdentity);
  const failure = recovery.failure;
  const failedSend = failure?.payload;
  useEffect(() => {
    pendingEcho.current = null; echoAttempts.current.clear();
    setPending(undefined); setPendingDelivered(false); setPendingDelivery(undefined);
  }, [chatIdentity]);

  // The live supervisor row (status can change) — fall back to the route agent.


  useEffect(() => {
    if (!focused) return;
    return startReadPolling(createReadTask(
      signal => client.tasks(signal), setTasks,
    ), 20_000);
  }, [client, focused]);

  // Each resource owns one read lane. Slow resources (usage, board, knowledge)
  // poll at 30s; live fleet context (digest, events) polls at 6s only when shown.
  useEffect(() => {
    if (!focused) {
      retryUsage.current = () => {};
      return;
    }
    const usageTask = createReadTask(signal => client.usage(signal), u => {
      setDoorsFailed(p => ({...p, usage: false}));
      setUsageProblem(null);
      setUsageUnsupported(u === null);
      setUsageFull(u);
      if (u) setUsageReadAt(Date.now());
      setWeek((u?.limits?.windows ?? []).filter(x => !x.stale).map(x => ({label: x.label, pct: x.pct_used, agent: x.agent})));
      setTokens(u?.history ? {today_out: u.history.today_out, week_out: u.history.week_out} : null);
      const m = u?.resource?.machine;
      setRes(m ? {warn: machineWarn(m, zh) || m.warn, diskGB: m.disk_free_gb, memTier: m.mem_tier, tier: m.tier} : null);
    }, {timeoutMs: USAGE_READ_TIMEOUT_MS,
      onError: error => {setUsageProblem(usageFailure(error)); setDoorsFailed(p => ({...p, usage: true}));},
      onSettled: () => settle('usage')});
    retryUsage.current = () => {
      setUsageProblem(null);
      setDoorsFailed(p => ({...p, usage: false}));
      setDoorsPending(p => ({...p, usage: true}));
      usageTask.run();
    };
    const boardTask = createReadTask(
      signal => client.hqBoard(signal),
      next => {
        setBoard(next);
        setDoorsFailed(p => ({...p, board: false}));
      },
      {
        onError: () => setDoorsFailed(p => ({...p, board: true})),
        onSettled: () => {settle('board'); setBoardRefreshing(false);},
      },
    );
    refreshBoardRef.current = () => {
      setBoardRefreshing(true);
      setDoorsFailed(p => ({...p, board: false}));
      if (boardRef.current === null) setDoorsPending(p => ({...p, board: true}));
      boardTask.run();
    };
    const appStateSub = AppState.addEventListener('change', state => {
      if (state !== 'active') setBoardRefreshing(false);
    });
    const knowledgeTask = createReadTask(signal => client.hqKnowledge(signal), k => {
      setKnowledgeSnapshot({owner: client, value: k});
      setDoorsFailed(p => ({...p, knowledge: false}));
    }, {onError: () => setDoorsFailed(p => ({...p, knowledge: true})), onSettled: () => settle('knowledge')});
    refreshKnowledgeRef.current = () => {
      knowledgeTask.invalidate();
      setDoorsFailed(p => ({...p, knowledge: false}));
      knowledgeTask.run();
    };
    const resourceTasks = [usageTask, boardTask, knowledgeTask];
    if (typeof client.insights === 'function') {
      resourceTasks.push(
        createReadTask(
          async signal => {
            try {
              return await client.insights({days: 30}, signal);
            } catch (err) {
              if (err instanceof ApiError && (err.status === 404 || err.status === 501 || err.status === 503)) {
                return null;
              }
              throw err;
            }
          },
          rep => {
            if (rep === null) {
              setInsightsUnsupported(true);
              setInsightsReport(null);
            } else {
              setInsightsUnsupported(false);
              setInsightsReport(rep);
            }
          },
        ),
      );
    }
    const stops = resourceTasks.map(task => startReadPolling(task, 30_000));
    return () => {
      retryUsage.current = () => {};
      refreshKnowledgeRef.current = () => {};
      refreshBoardRef.current = () => {};
      setBoardRefreshing(false);
      appStateSub.remove();
      stops.forEach(stop => stop());
    };
  }, [client, zh, focused]);

  useEffect(() => {
    if (!focused || workspaceMode) return;
    const contextTasks = [
      createReadTask(signal => client.digest(signal), setDigest),
      createReadTask(signal => client.hqEvents('', 200, true, signal), setActFeed),
    ];
    const stops = contextTasks.map(task => startReadPolling(task, 6_000));
    return () => {stops.forEach(stop => stop());};
  }, [client, focused, workspaceMode]);

  useEffect(() => {
    if (!focused) return;
    let active = AppState.currentState !== 'background' && AppState.currentState !== 'inactive';
    const tick = () => {if (active) setNow(Math.floor(Date.now() / 1000));};
    const sub = AppState.addEventListener('change', state => {
      active = state === 'active';
      if (active) tick();
    });
    const clock = setInterval(tick, 3000);
    return () => {clearInterval(clock); sub.remove();};
  }, [focused]);

  useEffect(() => {
    if (!hq.pane_id || !focused) return;
    return startReadPolling(createReadTask(
      signal => client.pane(hq.pane_id, signal), p => {setPaneText(p.text ?? ''); setCaptureIdentity(paneReadIdentity); setPaneFailure(undefined);},
      {onError: error => {
        const reason = paneReadProblem(error);
        if (reason) {
          setPaneFailure({scope: paneReadIdentity, reason});
          captureGeneration.current++;
          setCaptureIdentity(undefined);
          setPaneText('');
        }
      }},
    ), live.status === 'working' ? 1500 : 8000);
  }, [client, hq.pane_id, live.status, paneReadIdentity, focused]);

  const [hqLiveOpen, setHqLiveOpen] = useState(false);
  const hqLineCache = useRef(makeLineCache());
  const hqHasLiveOutput = useMemo(
    () => captureIdentity === paneReadIdentity && hasPaneOutput(paneText),
    [paneText, captureIdentity, paneReadIdentity],
  );

  // How many earlier sessions the reader has asked to see (hq-console-history: a
  // `/clear` used to be the end of the visible past; now it is a seam), and whether the
  // serve knows one more before the oldest shown.
  const [earlier, setEarlier] = useState(0);
  const [earlierLoading, setEarlierLoading] = useState(false);
  const loadEarlier = useCallback(() => {setEarlierLoading(busy => {if (busy) return busy; setEarlier(n => n + 1); return true;});}, []);
  const earlierAvailable = chatRecord.identity === chatIdentity && chatRecord.earlierAvailable;
  // The HQ conversation transcript: on mount, on a status flip or a command, AND on a
  // slow poll for as long as the console is on screen, whatever the status. It used to
  // poll only while working, so an idle or waiting HQ whose conversation moved without a
  // status change showed the old reply until something else flipped (%12, 2026-10-06);
  // the chat-transcript spec asks for a refresh that needs no status change, and the
  // worker Detail already polls this way. Conditional on the last ETag, so an unchanged
  // conversation costs a 304; one request at a time; nothing is set after unmount.
  const [reload, setReload] = useState<{identity: typeof chatIdentity; busy: boolean; attempted: boolean}>({identity: chatIdentity, busy: false, attempted: false});
  const retrying = reload.identity === chatIdentity && reload.busy;
  const retryFailed = reload.identity === chatIdentity && reload.attempted && !reload.busy && !!chatRecord.failed;
  const etagRef = useRef<string | undefined>(undefined);
  const etagIdentity = useRef(chatIdentity);
  if (etagIdentity.current !== chatIdentity) {etagIdentity.current = chatIdentity; etagRef.current = undefined;}
  useEffect(() => {setChatRecord({identity: chatIdentity, turns: [], loaded: false, earlierAvailable: false}); setEarlier(0); setEarlierLoading(false); setTraceOpen(false); setDiffOpen(false); setTerminalOpen(false);}, [chatIdentity]);
  const receiptRefresh = useRef<() => void>(() => {});
  const traceRetry = useRef<() => void>(() => {});
  useEffect(() => {
    if (!focused) {
      receiptRefresh.current = () => {};
      traceRetry.current = () => {};
      return;
    }
    const task = createReadTask(
      signal => client.transcript(hq.pane_id, etagRef.current, earlier, signal, true, true),
      ({turns: ts, reset, etag, unchanged, earlierAvailable: more, readOnlyHistory}) => {
        if (etagIdentity.current !== chatIdentity) return;
        etagRef.current = etag;
        setChatRecord(previous => {
          if (unchanged && previous.identity === chatIdentity) {
            const nextMore = !!more;
            if (
              previous.loaded &&
              !previous.failed &&
              !previous.associationFailed &&
              previous.earlierAvailable === nextMore &&
              previous.readOnlyHistory === readOnlyHistory
            ) {
              return previous;
            }
            return {...previous, loaded: true, failed: false, associationFailed: false, earlierAvailable: nextMore, readOnlyHistory};
          }
          return {identity: chatIdentity, turns: ts, reset, includesEarlier: earlier > 0, loaded: true, earlierAvailable: !!more, readOnlyHistory};
        });
      }, {onError: error => {
        if (etagIdentity.current !== chatIdentity) return;
        const retryBinding = error instanceof ConversationReadError && error.status === 503;
        const association = error instanceof ConversationReadError && error.association;
        if (association) etagRef.current = undefined;
        if (isAuthError(error)) {
          etagRef.current = undefined;
          setTraceOpen(false); setDiffOpen(false); setTerminalOpen(false);
          setChatRecord({identity: chatIdentity, turns: [], loaded: true, failed: true, associationFailed: association, earlierAvailable: false});
        } else setChatRecord(previous => previous.identity === chatIdentity ? {...previous, loaded: true, failed: true, retryBinding, associationFailed: association} : {identity: chatIdentity, turns: [], loaded: true, failed: true, retryBinding, associationFailed: association, earlierAvailable: false});
      }, onSettled: () => {setEarlierLoading(false); setReload(prev => prev.identity === chatIdentity ? {...prev, busy: false} : prev);}},
    );
    receiptRefresh.current = () => {task.invalidate(); etagRef.current = undefined; task.run();};
    // Retry replaces a pending conditional read and requests a fresh body;
    // normal polling can still reuse the quiet conversation's ETag.
    traceRetry.current = () => {setReload({identity: chatIdentity, busy: true, attempted: true}); task.invalidate(); etagRef.current = undefined; task.run();};
    return startReadPolling(task, live.status === 'working' ? HQ_ACTIVE_POLL_MS : HQ_IDLE_POLL_MS);
  },
  [client, hq.pane_id, chatIdentity, live.status, pending, earlier, focused]);

  // The shared echo model requires a new recorded occurrence. Old identical
  // prompts in the transcript cannot confirm this new send or its manual retry.
  useEffect(() => {
    const echo = pendingEcho.current;
    if (echo && chatEchoRecorded(echo, turns)) {
      pendingEcho.current = null; setPending(undefined);
    }
  }, [turns, pending]);
  const paneBeforeSend = useRef(new Map<string, string>());
  const latestPaneText = useRef('');
  latestPaneText.current = captureIdentity === paneReadIdentity ? paneText : '';
  useEffect(() => { paneBeforeSend.current.clear(); }, [client, chatIdentity]);
  useEffect(() => {
    if (!failure || !failedSend || failure.retrying || !failedSend.text) return;
    if (classifySendFailure(failure.reason, failure.status, failure.code) !== 'unconfirmed') return;
    const sendId = failedSend.send_id;
    const echo = sendId ? echoAttempts.current.get(sendId) : undefined;
    if (echo && chatEchoRecorded(echo, turns)) {
      recovery.clear(failure);
      return;
    }
    if (captureIdentity === paneReadIdentity && paneText) {
      const before = (sendId && paneBeforeSend.current.get(sendId)) ?? '';
      if (paneEchoConfirmed(failedSend.text, before, paneText, live.status === 'working')) {
        recovery.clear(failure);
      }
    }
  }, [failure, failedSend, turns, paneText, captureIdentity, paneReadIdentity, live.status, recovery]);

  const calls = useMemo(() => decisions(digest), [digest]);
  const working = useMemo(() => running(digest), [digest]);
  const actList = useMemo(() => supervisorActs(actFeed, zh), [actFeed, zh]);

  // Land on the block when there is one — that's why you opened HQ. Decided ONCE, from
  // the first digest that arrives, so a later state change never yanks the zone out from
  // under the user mid-read.
  useEffect(() => {
    if (!workspaceMode && zone === null && digest.length > 0) setZone(initialZone(digest));
  }, [digest, zone, workspaceMode]);
  const activeZone: Zone = workspaceMode ? 'console' : zone ?? 'console';

  // Reveal the top when switching zones — each zone starts at its resting edge, so a
  // stale collapsed state from the previous zone would hide the header with nothing
  // scrolled.
  useEffect(() => {
    scrollCollapse.setValue(0);
    zoneOffset.setValue(0); // the new zone's scroll view mounts at 0
    chrome.current = {hidden: false, settledAt: 0}; // don't carry a fold across a zone switch
    lastGap.current = 0;
  }, [activeZone, scrollCollapse, zoneOffset]);


  // The shared Composer has both text and terminal control keys. Dropping key-only
  // payloads here made the HQ row look tappable while every key was a no-op.
  const sendHQ = useCallback(
    (input: SendPayload) => {
      if (historyReadOnlyRef.current || !sendMounted.current || sendIdentity.current !== chatIdentity) return;
      const body = input.text?.trim() ?? '';
      if (!body && !input.key) return;
      const payload: SendPayload = input.key ? {key: input.key, send_id: input.send_id ?? newSendId()} : {text: body, enter: input.enter ?? true, send_id: input.send_id ?? newSendId()};
      if (!recovery.begin(payload)) return;
      const attempt = ++sendAttempt.current;
      const generation = captureGeneration.current;
      if (body) {
        const echo = echoAttempts.current.get(payload.send_id!) ?? beginChatEcho(payload.send_id!, body, latestTurns.current);
        echoAttempts.current.set(echo.id, echo);
        if (echoAttempts.current.size > 16) echoAttempts.current.delete(echoAttempts.current.keys().next().value!);
        if (!paneBeforeSend.current.has(payload.send_id!)) {
          paneBeforeSend.current.set(payload.send_id!, latestPaneText.current);
          if (paneBeforeSend.current.size > 16) paneBeforeSend.current.delete(paneBeforeSend.current.keys().next().value!);
        }
        pendingEcho.current = chatEchoRecorded(echo, latestTurns.current) ? null : echo;
        pendingAttempt.current = attempt;
        setPending(pendingEcho.current?.text); setPendingDelivered(false); setPendingDelivery(undefined);
      }
      setZone('console');
      const current = () => recovery.isCurrent() && sendMounted.current && sendIdentity.current === chatIdentity;
      const currentEcho = () => pendingEcho.current?.id === payload.send_id && pendingAttempt.current === attempt;
      const currentResult = () => current() && (attempt === sendAttempt.current || currentEcho());
      const acceptDelivered = (delivery?: SendDelivery, paneSnap?: {text?: string} | null) => {
        recovery.accept(payload);
        if (currentEcho()) {noteChatEchoReceipt(pendingEcho.current!, delivery); setPendingDelivered(true); setPendingDelivery(delivery); receiptRefresh.current();}
        // Receipt settlement and the terminal capture are separate generations.
        if (generation === captureGeneration.current && attempt === sendAttempt.current && paneSnap) setPaneText(paneSnap.text ?? '');
      };
      const fail = (reason: string, status?: number, code?: SendFailureCode) => {
        if (!currentResult()) return;
        if (classifySendFailure(reason, status, code) === 'unconfirmed' && payload.send_id && typeof client.sendStatus === 'function') {
          verifySendStatus(client, hq.pane_id, payload.send_id, currentResult).then(statusRes => {
            if (!currentResult()) return;
            if (statusRes.confirmed) {
              acceptDelivered(statusRes.delivery);
              return;
            }
            if (!recovery.record(payload, reason, status, code)) return;
            if (currentEcho()) {pendingEcho.current = null; setPending(undefined);}
          });
          return;
        }
        if (!recovery.record(payload, reason, status, code)) return;
        if (currentEcho()) {pendingEcho.current = null; setPending(undefined);}
      };
      client.sendResult(hq.pane_id, payload).then(result => {
        if (!currentResult()) return;
        if (!result.ok) {fail(result.reason, result.status, result.code); return;}
        acceptDelivered(result.delivery, result.pane);
      }).catch(() => fail(zh
        ? '发送结果未确认，请先查看对话。'
        : 'Send status unknown. Check the conversation before retrying.', undefined, 'outcome-unconfirmed'));
    },
    [client, hq.pane_id, chatIdentity, zh, recovery],
  );
  const onComposerUpload = useCallback(
    (uri: string, name: string, type: string, onProgress?: (fraction: number) => void) => client.upload(uri, name, type, onProgress, hq.pane_id),
    [client, hq.pane_id],
  );
  const onLoadKeys = useCallback((version?: number, boot?: string) => client.inputCapabilities(hq.pane_id, version, boot), [client, hq.pane_id]);
  const onLoadCommands = useCallback(() => client.paneCommands(hq.pane_id), [client, hq.pane_id]);
  const onRunCommand = useCallback(
    async (payload: CommandPayload) => {
      if (historyReadOnlyRef.current || !sendMounted.current || sendIdentity.current !== chatIdentity) return;
      const sendId = payload.send_id ?? newSendId();
      const requestPayload = payload.send_id ? payload : {...payload, send_id: sendId};
      const fallbackPayload: SendPayload = {
        text: requestPayload.prompt || requestPayload.slash || requestPayload.action || '',
        enter: true,
        send_id: sendId,
      };
      let r: Awaited<ReturnType<typeof client.runCommandResult>>;
      try {
        r = await client.runCommandResult(hq.pane_id, requestPayload);
      } catch {
        if (!sendMounted.current || sendIdentity.current !== chatIdentity) return undefined;
        const reason = zh
          ? '命令执行结果未确认，请先查看对话。'
          : 'Command status unknown. Check the conversation before retrying.';
        recovery.record(fallbackPayload, reason, undefined, 'outcome-unconfirmed');
        return {ok: false as const, status: 0, reason, code: 'outcome-unconfirmed' as const};
      }
      if (!sendMounted.current || sendIdentity.current !== chatIdentity) return r;
      if (!r.ok) {
        recovery.record(fallbackPayload, r.reason, r.status, r.code);
        return r;
      }
      if (r.pane?.text) setPaneText(r.pane.text);
      receiptRefresh.current();
      return r;
    },
    [client, hq.pane_id, chatIdentity, recovery, zh],
  );
  const onSendKey = useCallback(async (payload: SendPayload) => {
    if (!sendMounted.current || sendIdentity.current !== chatIdentity) {
      return {ok: false as const, reason: zh ? '输入目标已切换' : 'Input target changed'};
    }
    const attempt = ++sendAttempt.current;
    const generation = captureGeneration.current;
    const result = await client.sendResult(hq.pane_id, payload);
    if (sendMounted.current && sendIdentity.current === chatIdentity && generation === captureGeneration.current && attempt === sendAttempt.current && result.ok && result.pane) setPaneText(result.pane.text ?? '');
    return result;
  }, [client, hq.pane_id, chatIdentity, zh]);
  const hqInputEnabled = !historyReadOnly && !isGuest;
  const keyControl = useTerminalKeys(`${client.base}|${hq.pane_id}`, hqInputEnabled && !!hq.pane_id, onLoadKeys, onSendKey);
  const interaction = usePaneInteraction(client, hq.pane_id, focused && !!hq.pane_id && live.status === 'waiting', answeredAt);
  const openTerminal = useCallback(() => {
    Keyboard.dismiss();
    setTerminalOpen(true);
  }, []);
  const command = useCallback((text: string) => sendHQ({text, enter: true}), [sendHQ]);
  const prefillSeq = useRef(0);
  const nextPrefillAt = useCallback(() => {
    const next = Math.max(Date.now(), prefillSeq.current + 1);
    prefillSeq.current = next;
    return next;
  }, []);
  // What the composer opens with: the radar's pane mention on arrival, or a board
  // item's quote when the commander chose to word a decision himself (board-ask-reply).
  const [prefill, setPrefill] = useState<HQPrefill | null>(() =>
    incomingPrefillText ? {text: incomingPrefillText, at: incomingPrefillAt ?? nextPrefillAt()} : null,
  );
  const prevIncomingPrefill = useRef<{text?: string; at?: number}>({
    text: incomingPrefillText,
    at: incomingPrefillAt,
  });
  useEffect(() => {
    const prev = prevIncomingPrefill.current;
    if (incomingPrefillText === prev.text && incomingPrefillAt === prev.at) return;
    prevIncomingPrefill.current = {text: incomingPrefillText, at: incomingPrefillAt};
    if (incomingPrefillText) {
      setZone('console');
      setPrefill({text: incomingPrefillText, at: incomingPrefillAt ?? nextPrefillAt()});
    }
  }, [incomingPrefillText, incomingPrefillAt, nextPrefillAt]);
  const tellHQ = useCallback(
    (item: AskItem, mode: 'accept' | 'compose') => {
      setBoardOpen(false);
      setZone('console');
      onResourceExit?.('console');
      const quote = askQuote(item, zh);
      if (mode === 'accept') {
        command(quote + (zh ? '按你的建议办。' : 'Do as you suggest.'));
      } else {
        setPrefill({text: quote, at: nextPrefillAt()});
      }
    },
    [command, zh, onResourceExit, nextPrefillAt],
  );

  // Open a worker's own Detail — the ONLY place direct input to a worker lives.
  const openWorker = useCallback(
    (row: DigestRow) => {
      const a = agents.find(x => x.pane_id === row.pane_id);
      if (a) select({kind: 'pane', agent: a});
    },
    [agents, select],
  );

  // Quick-command chips: per-selected-target when a decision card is picked, else fleet-wide.
  const chips: {label: string; cmd: string}[] = selected
    ? [
        {label: t('Suggest reply', '回复建议'), cmd: t(`${selected.loc} is waiting. Recommend a reply.`, `${selected.loc} 在等你，给我一个回复建议。`)},
        {label: t('Inspect', '看它在干嘛'), cmd: t(`What is ${selected.loc} doing right now?`, `${selected.loc} 现在在干什么？`)},
        {label: t('Continue it', '让它继续'), cmd: t(`Tell ${selected.loc} to continue.`, `让 ${selected.loc} 继续。`)},
      ]
    : [
        {label: t('Brief', '简报'), cmd: t('Give me a one-line brief of every session, the ones needing me first.', '用一句话说说所有会话，先说需要我的。')},
        {label: t('Pending sessions', '待处理会话'), cmd: t('Which agents are waiting on me, and what for?', '哪些 agent 在等我？分别在等什么？')},
        {label: t("What's important", '要事'), cmd: t('What are the important events I should know about?', '有哪些我该知道的要紧事？')},
        {label: t('Pending decisions', '待确认事项'), cmd: t('What needs my decision right now?', '现在有什么需要我拍板的？')},
      ];

  const tabs: {key: Zone; label: string; badge?: string; dot?: boolean}[] = [
    {key: 'calls', label: t('Waiting sessions', '等待输入的会话'), badge: calls.length > 0 ? String(calls.length) : undefined},
    ...(regular ? [] : [{key: 'console' as Zone, label: t('Console', '对话')}]),
  ];

  // The "your call" zone's body, rendered once: the phone scrolls it as a zone, the
  // regular shell shows it in the inspector.
  const callsBody = workspaceMode ? null : (
    <>
            {calls.length === 0 ? (
              /* The quiet state is the COMMON state, and it was one grey sentence over an
                 empty screen — this zone saying nothing at the moment it is most often
                 read (user report, 2026-09-09). Say the thing that is true, then show
                 what IS happening: the lines that are running do not need you, but they
                 are where the money is going. */
              <View testID="hq-calls-quiet" style={styles.quiet}>
                <Text style={[styles.quietTitle, {color: pal.fg}]}>
                  {t('No sessions need attention', '暂无待处理会话')}
                </Text>
                {working.length > 0 ? (
                  <>
                    <Text style={[styles.quietSub, {color: pal.fg2}]}>
                      {zh
                        ? `当前有 ${working.length} 个会话正在运行。`
                        : `${working.length} sessions are currently running.`}
                    </Text>
                    <View style={[styles.quietList, {backgroundColor: pal.surface}]}>
                      {working.slice(0, 5).map((r, i) => (
                        <TouchableOpacity
                          key={r.pane_id || r.loc}
                          testID={`hq-quiet-${r.loc}`}
                          accessibilityRole="button"
                          activeOpacity={0.6}
                          onPress={() => openWorker(r)}
                          style={[styles.quietRow, i > 0 && {borderTopColor: pal.divider, borderTopWidth: StyleSheet.hairlineWidth}]}>
                          <View style={[styles.rowDot, {backgroundColor: StatusColor.working}]} />
                          <Text style={[styles.quietName, {color: pal.fg}]} numberOfLines={1}>
                            {sessionName(r)}
                          </Text>
                          <Text style={[styles.quietSince, {color: pal.fg3}]}>{relTime(r.since, now)}</Text>
                        </TouchableOpacity>
                      ))}
                    </View>
                  </>
                ) : (
                  <Text style={[styles.quietSub, {color: pal.fg2}]}>
                    {t('All sessions are idle.', '当前所有会话均为空闲。')}
                  </Text>
                )}
                <TouchableOpacity
                  testID="hq-quiet-ask"
                  accessibilityRole="button"
                  activeOpacity={0.8}
                  onPress={() => command(t('What is the situation right now?', '现在什么情况？'))}
                  style={[styles.quietAsk, {borderColor: StatusColor.working}]}>
                  <Text style={[styles.quietAskText, {color: StatusColor.working}]}>
                    {t('Ask HQ what the situation is', '问 HQ 现在什么情况')}
                  </Text>
                </TouchableOpacity>
              </View>
            ) : (
              calls.map(row => {
                const sel = selected?.pane_id === row.pane_id;
                const win = windowNo(row);
                return (
                  <View
                    key={row.pane_id || row.loc}
                    testID={`hq-call-${row.loc}`}
                    style={[
                      styles.card,
                      {backgroundColor: pal.surface, borderColor: sel ? ERRORED_COLOR : pal.divider, borderWidth: sel ? 1.5 : StyleSheet.hairlineWidth},
                    ]}>
                    <TouchableOpacity
                      testID={`hq-call-select-${row.loc}`}
                      accessibilityRole="button"
                      accessibilityState={{selected: sel}}
                      activeOpacity={0.8}
                      onPress={() => setSelected(sel ? null : row)}>
                      <View style={styles.cardHead}>
                        <View style={[styles.rowDot, {backgroundColor: StatusColor.waiting}]} />
                        {win !== '' && <Text style={[styles.win, {color: pal.fg3, borderColor: pal.divider}]}>w{win}</Text>}
                        <Text style={[styles.cardTitle, {color: pal.fg}]} numberOfLines={1}>
                          {sessionName(row)} <Text style={{color: pal.fg3, fontWeight: '400'}}>{row.agent}</Text>
                        </Text>
                        <Text style={[styles.cardSince, {color: pal.fg3}]}>{relTime(row.since, now)}</Text>
                      </View>
                      {/* The ask IS the decision — the body of the card, not a footnote. */}
                      <Text style={[styles.ask, {color: pal.fg}]}>{askOf(row, zh)}</Text>
                      {row.goal && row.ask ? (
                        <Text style={[styles.cardGoal, {color: pal.fg3}]} numberOfLines={1}>
                          ↳ {row.goal}
                        </Text>
                      ) : null}
                    </TouchableOpacity>
                    <View style={styles.actions}>
                      <TouchableOpacity
                        testID={`hq-call-open-${row.loc}`}
                        accessibilityRole="button"
                        style={[styles.action, styles.actionPrimary, {borderColor: StatusColor.working}]}
                        onPress={() => openWorker(row)}>
                        <Text style={[styles.actionText, {color: StatusColor.working, fontWeight: '600'}]}>
                          {t('Open session', '打开会话')}
                        </Text>
                      </TouchableOpacity>
                      <TouchableOpacity
                        testID={`hq-call-ask-${row.loc}`}
                        accessibilityRole="button"
                        style={[styles.action, {borderColor: pal.divider}]}
                        onPress={() =>
                          command(
                            t(
                              `${row.loc} is waiting on me. What should I answer, and why?`,
                              `${row.loc} 在等我拍板，我该怎么回复？为什么？`,
                            ),
                          )
                        }>
                        <Text style={[styles.actionText, {color: pal.fg}]}>{t('Ask HQ', '问 HQ')}</Text>
                      </TouchableOpacity>
                    </View>
                  </View>
                );
              })
            )}
    </>
  );
  // Where a recorded act leads (hq-work direction A): the pane a dispatch went to, or
  // the knowledge entry a lesson wrote.
  const openAct = useCallback((link: {kind: 'pane'; id: string} | {kind: 'entry'; id: string}) => {
    if (link.kind === 'pane') {
      const a = agents.find(x => x.pane_id === link.id && x.role !== 'supervisor' && x.source !== 'native');
      if (a) select({kind: 'pane', agent: a});
    } else {
      setKnowledgeTabOverride(null);
      setKnowledgeOpenAt({id: link.id, at: Date.now()});
      setKnowledgeOpen(true);
    }
  }, [agents, select]);
  const pendingBoardPaneRef = useRef<Agent | null>(null);
  const pendingUsagePaneRef = useRef<Agent | null>(null);
  const selectRef = useRef(select);
  selectRef.current = select;
  useEffect(
    () => () => {
      const target = pendingBoardPaneRef.current ?? pendingUsagePaneRef.current;
      pendingBoardPaneRef.current = null;
      pendingUsagePaneRef.current = null;
      if (target) selectRef.current({kind: 'pane', agent: target});
    },
    [],
  );
  const onBoardOpenPane = useCallback((pane: string) => {
    const target = agents.find(x => x.pane_id === pane && x.role !== 'supervisor' && x.source !== 'native');
    if (!target) return;
    if (Platform.OS === 'ios') {
      pendingBoardPaneRef.current = target;
      setBoardOpen(false);
      if (openResource?.page === 'board') onResourceExit?.('overview');
    } else {
      setBoardOpen(false);
      if (openResource?.page === 'board') onResourceExit?.('overview');
      select({kind: 'pane', agent: target});
    }
  }, [agents, openResource?.page, onResourceExit, select]);
  const onBoardDismiss = useCallback(() => {
    const target = pendingBoardPaneRef.current;
    pendingBoardPaneRef.current = null;
    if (target) select({kind: 'pane', agent: target});
  }, [select]);
  const onBoardAskHQ = useCallback((prompt: string) => {
    setBoardOpen(false);
    setZone('console');
    onResourceExit?.('console');
    setPrefill({text: prompt, at: nextPrefillAt()});
  }, [onResourceExit, nextPrefillAt]);
  const onInsightsAskHQ = useCallback((prompt: string) => {
    setInsightsOpen(false);
    setZone('console');
    onResourceExit?.('console');
    setPrefill({text: prompt, at: nextPrefillAt()});
  }, [onResourceExit, nextPrefillAt]);
  const onUsageOpenPane = useCallback((pane: string) => {
    const target = agents.find(x => x.pane_id === pane && x.role !== 'supervisor' && x.source !== 'native');
    if (!target) return;
    if (Platform.OS === 'ios') {
      pendingUsagePaneRef.current = target;
      setUsageOpen(false);
      if (openResource?.page === 'usage') onResourceExit?.('overview');
    } else {
      setUsageOpen(false);
      if (openResource?.page === 'usage') onResourceExit?.('overview');
      select({kind: 'pane', agent: target});
    }
  }, [agents, openResource?.page, onResourceExit, select]);
  const onUsageDismiss = useCallback(() => {
    const target = pendingUsagePaneRef.current;
    pendingUsagePaneRef.current = null;
    if (target) select({kind: 'pane', agent: target});
  }, [select]);
  const onBoardRefresh = useCallback(() => refreshBoardRef.current(), []);
  const onBoardClose = useCallback(() => {
    setBoardOpen(false);
    if (openResource?.page === 'board') onResourceExit?.('overview');
  }, [openResource?.page, onResourceExit]);
  const boardAppearance = pal.bg === paletteFor('dark').bg ? 'dark' : 'light';
  const boardSessionId = live.session_id || live.observed_conversation?.session_id || '';
  const boardHomeId = live.home_id || live.observed_conversation?.home_id || '';
  const onBoardOpenFile = useCallback((reference: string) => {
    const showFailure = (error: unknown) => {
      const reason = error instanceof DocumentError ? error.reason : 'failed';
      Alert.alert(zh ? '文件预览' : 'File preview', documentErrorMessage(reason, zh), [
        {text: zh ? '复制路径' : 'Copy path', onPress: () => Clipboard.setString(reference)},
        {text: zh ? '关闭' : 'Close', style: 'cancel'},
      ]);
    };
    try {
      nativeDocumentPreview
        .open({
          ...client.documentRequest(reference, boardSessionId, boardHomeId, lang),
          appearance: boardAppearance,
        })
        .catch(showFailure);
    } catch (error) {
      showFailure(error);
    }
  }, [client, boardSessionId, boardHomeId, lang, boardAppearance, zh]);
  const onBoardOpenPreview = useCallback((url: string) => {
    const showFailure = (error: unknown) => {
      const reason = error instanceof WebPreviewError ? error.reason : 'failed';
      Alert.alert(zh ? '本地服务预览' : 'Local preview', webPreviewErrorMessage(reason, zh), [
        {text: zh ? '复制地址' : 'Copy URL', onPress: () => Clipboard.setString(url)},
        {text: zh ? '关闭' : 'Close', style: 'cancel'},
      ]);
    };
    try {
      nativeWebPreview
        .open({
          ...client.webPreviewRequest(url, lang),
          appearance: boardAppearance,
        })
        .catch(showFailure);
    } catch (error) {
      showFailure(error);
    }
  }, [client, lang, boardAppearance, zh]);
  const onRetryConsole = useCallback(() => traceRetry.current(), []);
  const searchKnowledgeEntries = useCallback(
    (q: string, signal?: AbortSignal) => client.hqKnowledgeSearch(q, signal),
    [client],
  );
  const loadKnowledgeHistory = useCallback(
    (id: string, signal?: AbortSignal) => client.hqKnowledgeHistory(id, signal),
    [client],
  );
  const loadCalibrationFn = useCallback(
    (signal?: AbortSignal) => client.hqCalibration(signal),
    [client],
  );
  const onOverrideCalibrationFn = useCallback(
    (req: HQCalibrationOverrideRequest) => client.hqCalibrationOverride(req),
    [client],
  );
  const onReportOmissionFn = useCallback(
    (req: HQCalibrationOmissionRequest) => client.hqCalibrationOmission(req),
    [client],
  );
  const [hqLiveFull, setHqLiveFull] = useState(false);
  useEffect(() => {
    if (!hqLiveOpen) {
      setHqLiveFull(false);
      return;
    }
    const id = requestAnimationFrame(() => {
      React.startTransition(() => setHqLiveFull(true));
    });
    return () => cancelAnimationFrame(id);
  }, [hqLiveOpen]);
  const showConsole = (regular && !workspaceMode) || activeZone === 'console';
  const needHqLines = showConsole && captureIdentity === paneReadIdentity && (live.status === 'working' || hqLiveOpen);
  const hqLineLimit = hqLiveOpen && hqLiveFull ? MOBILE_SCROLLBACK_LINES : LIVE_INITIAL_TAIL_LINES;
  const hqPaneLines: AnsiLine[] = useMemo(
    () => (needHqLines ? parsePaneTextCached(paneText, hqLineCache.current, {}, hqLineLimit) : []),
    [needHqLines, paneText, hqLineLimit],
  );
  const consoleTopPad = isRegular ? 0 : chromeH;
  const consoleShift = useMemo(
    () => consoleTopPad > 0 ? collapse.interpolate({inputRange: [0, 1], outputRange: [0, -consoleTopPad]}) : undefined,
    [collapse, consoleTopPad],
  );
  const consoleOnEdge = isRegular ? undefined : onLiveEdge;
  const chatAssociationFailed = chatRecord.identity === chatIdentity && chatRecord.associationFailed;
  const chatFailed = chatRecord.identity === chatIdentity && chatRecord.failed;
  const actsSince = earlier > 0 ? 0 : sessionReset?.at ?? 0;
  const consoleActs = workspaceMode ? undefined : actList;
  const pendingEchoSnapshot = pendingEcho.current ?? undefined;
  const consoleNode = useMemo(
    () => (
      <ChatView liveSource={paneReadIdentity} liveBindingPending={liveBindingPending} liveProblem={liveProblem} readOnlyHistory={historyReadOnly} client={isGuest ? undefined : client}
                agent={live}
                lines={hqPaneLines}
                hasLiveOutput={hqHasLiveOutput}
                onLiveOpenChange={setHqLiveOpen}
                status={live.status}
                workingSince={live.since}
                fontSize={fontSize}
                fontPref={fontPref}
                pal={pal}
                lang={lang}
                turns={turns}
                jumpTarget={chatJumpTarget}
                sessionReset={sessionReset}
                earlierAvailable={earlierAvailable}
                onLoadEarlier={loadEarlier}
                acts={consoleActs}
                actsSince={actsSince}
                onOpenAct={openAct}
                loading={!loaded}
                associationFailed={chatAssociationFailed}
                failed={chatFailed}
                onRetry={onRetryConsole}
                onOpenTerminal={hq.pane_id ? openTerminal : undefined}
                onRetryTurn={hqInputEnabled && hq.pane_id ? () => command(zh ? '继续' : 'continue') : undefined}
                pendingPrompt={visiblePendingPrompt}
                pendingEcho={pendingEchoSnapshot}
                retrying={retrying} retryFailed={retryFailed}
                pendingDelivered={pendingDelivered}
                pendingDelivery={pendingDelivery}
                // Header shows at the live tail (newest), hides when you scroll up into
                // history. The old loop (showing the header bumped you off the bottom →
                // it re-hid → …) is broken in ChatView: it re-pins to the bottom when its
                // viewport changes while at the tail, so atBottom stays true and the header
                // stays put.
                onLiveEdge={consoleOnEdge}
                topPad={consoleTopPad}
                controlsTop={consoleTopPad}
                controlsShift={consoleShift}
                maxWidth={isRegular ? READING_WIDTH : undefined}
              />
    ),
    [paneReadIdentity, liveBindingPending, liveProblem, historyReadOnly, isGuest, client, live, hqPaneLines, hqHasLiveOutput, fontSize, fontPref, pal, lang, turns, chatJumpTarget, sessionReset, earlierAvailable, loadEarlier, consoleActs, actsSince, openAct, loaded, chatAssociationFailed, chatFailed, onRetryConsole, hq.pane_id, openTerminal, hqInputEnabled, command, zh, visiblePendingPrompt, pendingEchoSnapshot, retrying, retryFailed, pendingDelivered, pendingDelivery, consoleOnEdge, consoleTopPad, consoleShift, isRegular],
  );
  const consoleEl = (_topPad: number, _onEdge?: (gap: number) => void) => consoleNode;
  const composerEl = (
    <View style={isRegular ? styles.composerWide : undefined}>
        {!keyboardVisible && showRow(runningTasks) && (
          <RunningRow tally={runningTasks} lang={lang} restColor={pal.fg2} onOpen={() => setTasksOpen(true)} />
        )}
        {!keyboardVisible && <View style={styles.chips}>
          {selected && (
            <View style={[styles.selPill, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <Text style={[styles.selText, {color: pal.fg2}]} numberOfLines={1}>
                ▸ {selected.loc}
              </Text>
              <TouchableOpacity accessibilityRole="button" accessibilityLabel={t('Clear selected session', '取消选择会话')} onPress={() => setSelected(null)} hitSlop={hit}>
                <Text style={{color: pal.fg3}}>×</Text>
              </TouchableOpacity>
            </View>
          )}
          <ScrollView horizontal contentContainerStyle={styles.chipList} keyboardShouldPersistTaps="handled">
            {chips.map(c => (
              <TouchableOpacity
                key={c.label}
                testID={`hq-chip-${c.label}`}
                accessibilityRole="button"
                style={styles.chip}
                onPress={() => command(c.cmd)}>
                <View style={[styles.chipFace, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                  <Text style={[styles.chipText, {color: pal.fg}]}>{c.label}</Text>
                </View>
              </TouchableOpacity>
            ))}
          </ScrollView>
        </View>}
        {!!hq.pane_id && live.status === 'waiting' && (
          <SessionInteractionCard
            scope={`${client.base}|${hq.pane_id}`}
            snapshot={interaction.snapshot}
            loading={interaction.loading}
            failed={interaction.failed}
            enabled={hqInputEnabled}
            control={keyControl}
            pal={pal}
            lang={lang}
            onRetry={interaction.refresh}
            onReply={n => {
              if (!hqInputEnabled || keyControl.isBlocked() || Date.now() - answeredAt.current < 1500) return;
              interaction.answered();
              keyControl.digit(n);
            }}
          />
        )}
        {failure && failedSend && (
          <SendFailedBar
            text={failedSend.text ?? failedSend.key ?? ''}
            reason={failure.reason}
            status={failure.status}
            code={failure.code}
            retrying={failure.retrying}
            pal={pal}
            lang={lang}
            onRetry={() => recovery.retry(failure, sendHQ)}
            onBackToRadar={onBack}
            onPairAgain={navigation ? () => navigation.navigate('Servers') : undefined}
            onViewTerminal={hq.pane_id ? openTerminal : undefined}
            canEdit={!!failedSend.text}
            canRetry={hqInputEnabled}
            agentWorking={live.status === 'working'}
            onDismiss={() => recovery.edit(failure)}
            onClear={() => recovery.clear(failure)}
          />
        )}
        <Composer
            enabled={hqInputEnabled}
            draftOnly={historyReadOnly}
            returnSends={returnSends}
            pal={pal}
            lang={lang}
            demo={demo}
            key={draftKeyFor(client.base, hq.pane_id)}
            draftKey={draftKeyFor(client.base, hq.pane_id, live.session_id || live.observed_conversation?.session_id)}
            paneId={hq.pane_id}
            historyScope={historyScope(hq)}
            onSend={sendHQ}
            onUpload={onComposerUpload}
            onLoadCommands={onLoadCommands}
            onRunCommand={onRunCommand}
            keyTarget={`${client.base}|${hq.pane_id}`}
            keyController={keyControl}
            onLoadKeys={onLoadKeys}
            onSendKey={onSendKey}
            prefill={prefill}
            restore={recovery.restore}
          />
    </View>
  );
  const headerEl = (
    <HQHeader
            showContext={!workspaceMode}
            model={consoleHeaderModel(headerModel({
              verdict: assessment(digest, zh),
              urgent: calls.length > 0,
              digest,
              turns,
              week,
              res,
              // What HQ did in the last day — its own acts, already ranked by the
              // zone that lists them, so the header and that zone cannot disagree.
              did: tally(acts(actFeed, zh), now, 24 * 3600),
              owed: {
                pending: knowledge.promotions?.pending ?? 0,
                oldestLabel: knowledge.promotions?.oldest_sec
                  ? relTime(now - knowledge.promotions.oldest_sec, now)
                  : undefined,
                overdue: knowledgeOverdue(knowledge),
              },
              nowSecs: now,
              zh,
            }), workspaceMode, matterSummary, zh)}
            conn={conn}
            demo={demo && !Debug.shotMode}
            boardValue={board?.exists ? boardAge(board.updated_at, now, zh) : null}
            usageValue={usageDoorValue(week, zh, tokens)}
            insightsValue={insightsDoorValue(insightsReport?.summary, zh)}
            open={briefOpen}
            onToggle={() => setBriefOpen(v => !v)}
            onOpenActs={() => setActsOpen(true)}
            onOpenUsage={() => setUsageOpen(true)}
            onOpenInsights={() => setInsightsOpen(true)}
            onBack={onBack}
            onShowSidebar={onShowSidebar}
            backLabel={workspaceMode ? t('Overview', '总览') : undefined}
            pendingMatters={workspaceMode ? matterSummary?.needsInput : undefined}
            tools={regular || activeZone === 'console' ? <SessionToolsMenu pal={pal} lang={lang} onTrace={() => {Keyboard.dismiss(); setTraceOpen(true);}} onDiff={live.branch ? () => {Keyboard.dismiss(); setDiffOpen(true);} : undefined} onTerminal={hq.pane_id ? openTerminal : undefined} /> : undefined}
            onOpenBoard={() => setBoardOpen(true)}
            knowledgeValue={knowledgeValue(knowledge, zh)}
            pending={doorsPending}
            onOpenKnowledge={() => {
              setKnowledgeOpenAt(null);
              setKnowledgeTabOverride(null);
              setKnowledgeOpen(true);
            }}
            pal={pal}
            zh={zh}
          />
  );
  const tabsEl = workspaceMode ? null : (
    <View
          onLayout={e => {
            const h = e.nativeEvent.layout.height;
            if (tabsH === 0 && h > 0) setTabsH(h);
          }}
          style={[styles.tabs, {borderBottomColor: pal.divider}]}>
          {tabs.map(tab => {
            const on = tab.key === activeZone;
            return (
              <TouchableOpacity
                key={tab.key}
                testID={`hq-tab-${tab.key}`}
                accessibilityRole="tab"
                accessibilityState={{selected: on}}
                hitSlop={{top: 6, bottom: 6, left: 6, right: 6}}
                style={[
                  styles.tab,
                  {backgroundColor: pal.surface, borderColor: 'transparent'},
                  on && (tab.badge
                    ? {backgroundColor: 'rgba(239,68,68,0.14)', borderColor: StatusColor.waiting}
                    : {backgroundColor: pal.rowSelected ?? pal.surface, borderColor: pal.divider}),
                ]}
                onPress={() => setZone(tab.key)}>
                <Text style={[styles.tabText, {color: on ? pal.fg : pal.fg3, fontWeight: on ? '700' : '500'}]}>
                  {tab.label}
                </Text>
                {tab.badge && (
                  <View style={[styles.badge, {backgroundColor: ERRORED_COLOR}]}>
                    <Text style={styles.badgeText}>{tab.badge}</Text>
                  </View>
                )}
                {tab.dot && <View style={[styles.tabDot, {backgroundColor: StatusColor.working}]} />}
              </TouchableOpacity>
            );
          })}
        </View>
  );
  const sheetsEl = (
    <>
      <TraceModal
        visible={traceOpen}
        agent={live}
        client={isGuest ? undefined : client}
        turns={turns}
        loading={!loaded}
        failed={chatRecord.identity === chatIdentity && chatRecord.failed}
        retrying={retrying}
        retryFailed={retryFailed}
        onRetry={() => traceRetry.current()}
        earlierAvailable={earlierAvailable}
        loadingEarlier={earlierLoading}
        onLoadEarlier={loadEarlier}
        pal={pal}
        lang={lang}
        fontSize={fontSize}
        onClose={() => setTraceOpen(false)}
        onJumpToTurn={(target: TraceJumpTarget) => {
          setTraceOpen(false);
          setZone('console');
          setChatJumpTarget({
            recordId: target.recordId,
            turnOrdinal: target.turnOrdinal,
            sourceIndex: target.sourceIndex,
            seq: ++jumpSeq.current,
          });
        }}
      />
      <DiffModal fontSize={fontSize} visible={diffOpen} paneId={hq.pane_id} client={client} pal={pal} lang={lang} onClose={() => setDiffOpen(false)} />
      <LiveTerminalModal visible={terminalOpen} paneId={hq.pane_id} title="HQ" initialText={paneText} fontSize={fontSize} client={client} canInput={hqInputEnabled} keyControl={keyControl} onSendKey={onSendKey} onPaneText={setPaneText} pal={pal} lang={lang} onClose={() => setTerminalOpen(false)} />
      {/* The situation board, read-only — the supervisor's own working memory. */}
      {/* The situation board, read-only.
          `pageSheet`, not a full-screen modal. A Modal renders in its OWN native
          hierarchy, where SafeAreaView resolves every inset to ZERO — so the header and
          its close control were drawn UNDERNEATH the system status bar, overlapping the
          clock and the battery, and the ✕ could not reliably be tapped. A page sheet is
          laid out below the status bar by iOS itself, and it adds a second way out
          (swipe down) so leaving never depends on hitting one glyph. */}
      <KnowledgeSheet
        layout={layout}
        visible={knowledgeOpen}
        index={knowledge}
        indexLoading={doorsPending.knowledge}
        indexError={doorsFailed.knowledge && knowledge.entries.length === 0}
        nowSecs={now}
        pal={pal}
        zh={zh}
        initialTab={knowledgeTabOverride?.tab}
        initialTabAt={knowledgeTabOverride?.at}
        onClose={() => {
          setKnowledgeOpen(false);
          setKnowledgeOpenAt(null);
          setKnowledgeTabOverride(null);
          if (openResource?.page === 'knowledge') onResourceExit?.('overview');
        }}
        onRefreshIndex={demo ? undefined : () => refreshKnowledgeRef.current()}
        openAt={knowledgeOpenAt}
        readScope={client}
        loadEntry={(id, signal, opts) => client.hqKnowledgeEntry(id, signal, opts)}
        searchEntries={demo ? undefined : searchKnowledgeEntries}
        loadCalibration={
          typeof client.hqCalibration === 'function' ? loadCalibrationFn : undefined
        }
        onOverrideCalibration={
          typeof client.hqCalibrationOverride === 'function'
            ? onOverrideCalibrationFn
            : undefined
        }
        onReportOmission={
          typeof client.hqCalibrationOmission === 'function'
            ? onReportOmissionFn
            : undefined
        }
        onAskHQ={demo ? undefined : text => {
          setKnowledgeOpen(false);
          setKnowledgeOpenAt(null);
          setKnowledgeTabOverride(null);
          setZone('console');
          onResourceExit?.('console');
          setPrefill({text, at: nextPrefillAt()});
        }}
        onCapture={demo ? undefined : async (topic, lesson) => {
          const r = await client.hqKnowledgeCapture(topic, lesson);
          if (r.ok) refreshKnowledgeRef.current();
          return r;
        }}
        onRevise={demo ? undefined : async req => {
          const r = await client.hqKnowledgeRevise(req);
          if (r.ok) refreshKnowledgeRef.current();
          return r;
        }}
        loadHistory={demo ? undefined : loadKnowledgeHistory}
        act={async a => {
          const r = await client.hqKnowledgeAct(a);
          // A mutation changes the base, so the index a reader is looking at is stale the
          // moment it succeeds — refetch rather than patching a copy locally.
          if (r.ok) refreshKnowledgeRef.current();
          return r;
        }}
      />

      <UsageSheet
        visible={usageOpen}
        usage={usageFull}
        loading={doorsPending.usage}
        loadError={doorsFailed.usage}
        failure={usageProblem}
        unsupported={usageUnsupported}
        lastReadAt={usageReadAt}
        onRetry={() => retryUsage.current()}
        agents={agents}
        pal={pal}
        lang={lang}
        layout={layout}
        onOpenPane={onUsageOpenPane}
        onDismiss={onUsageDismiss}
        onClose={() => {setUsageOpen(false); if (openResource?.page === 'usage') onResourceExit?.('overview');}}
      />

      <BoardSheet
        visible={boardOpen}
        board={board}
        sections={boardSections}
        age={board?.exists ? boardAge(board.updated_at, now, zh) : ''}
        loading={doorsPending.board}
        error={doorsFailed.board}
        pal={pal}
        zh={zh}
        agents={agents}
        onOpenPane={onBoardOpenPane}
        onDismiss={onBoardDismiss}
        onRefresh={demo ? undefined : onBoardRefresh}
        refreshing={boardRefreshing}
        openFile={demo || isGuest ? undefined : onBoardOpenFile}
        openPreview={demo || isGuest ? undefined : onBoardOpenPreview}
        onClose={onBoardClose}
        onTell={demo ? undefined : tellHQ}
        onAskHQ={demo ? undefined : onBoardAskHQ}
      />
      <InsightsSheet
        visible={insightsOpen}
        layout={layout}
        client={client}
        initialReport={insightsReport}
        unsupported={insightsUnsupported}
        pal={pal}
        zh={zh}
        onDiscussWithHQ={onInsightsAskHQ}
        onClose={() => {
          setInsightsOpen(false);
          if (openResource?.page === 'insights') onResourceExit?.('overview');
        }}
      />
      <HQActsSheet
        visible={actsOpen}
        layout={layout}
        acts={actList}
        now={now}
        pal={pal}
        zh={zh}
        onClose={() => setActsOpen(false)}
        onOpenPane={pane => {
          setActsOpen(false);
          openAct({kind: 'pane', id: pane});
        }}
        onOpenEntry={id => {
          setActsOpen(false);
          openAct({kind: 'entry', id});
        }}
      />
      <TasksSheet
        visible={tasksOpen}
        tasks={tasks}
        pal={pal}
        lang={lang}
        nowSec={now}
        age={elapsed}
        onClose={() => setTasksOpen(false)}
        onOpenPane={pane => {
          const agent = agents.find(a => a.pane_id === pane);
          if (!agent) return;
          setTasksOpen(false);
          select({kind: 'pane', agent});
        }}
      />
    </>
  );

  // Memoize native-driven interpolations so idle re-renders do not recreate Animated nodes.
  const hqChromeOpacity = useMemo(
    () => collapse.interpolate({inputRange: [0, 1], outputRange: [1, 0]}),
    [collapse],
  );
  const hqChromeTranslateY = useMemo(
    () => Animated.add(
      collapse.interpolate({inputRange: [0, 1], outputRange: [0, -chromeH]}),
      zoneOffset.interpolate({inputRange: [0, Math.max(chromeH, 1)], outputRange: [0, -Math.max(chromeH, 1)], extrapolate: 'clamp'}),
    ),
    [collapse, zoneOffset, chromeH],
  );

  // The keyboard avoider is the OUTERMOST view, above the SafeAreaView, as on Detail.
  // Nested inside it, RN measures the avoider's frame relative to its parent and so
  // under-pads by everything above it (the status-bar inset, here): the key row stopped
  // at the keyboard and the text field sat UNDER it. On the simulator (2026-09-15) the
  // HQ composer opened with nothing to type into, on every zone.
  if (isRegular) {
    return (
      <KeyboardAvoidingView style={styles.flex}>
      <SafeAreaView style={[styles.root, {backgroundColor: pal.bg}]} edges={['left', 'right']}>
        {headerEl}
        {regular && !workspaceMode ? (
          <View style={styles.wide}>
            <View style={styles.flex}>
              <View style={styles.flex}>{consoleEl(0)}</View>
              {composerEl}
            </View>
            <View testID="hq-inspector" style={[styles.inspector, {borderLeftColor: pal.divLoud}]}>
              <ScrollView style={styles.flex} keyboardShouldPersistTaps="handled" contentContainerStyle={styles.pad}>
                {callsBody}
              </ScrollView>
            </View>
          </View>
        ) : (
          <View style={styles.flex}>
            {tabsEl}
            {activeZone === 'calls' && (
              <ScrollView style={styles.flex} keyboardShouldPersistTaps="handled" contentContainerStyle={styles.pad}>
                {callsBody}
              </ScrollView>
            )}
            {activeZone === 'console' && <View style={styles.flex}>{consoleEl(0)}</View>}
            {composerEl}
          </View>
        )}
        {sheetsEl}
      </SafeAreaView>
      </KeyboardAvoidingView>
    );
  }

  return (
    <KeyboardAvoidingView style={styles.flex}>
    <SafeAreaView style={[styles.root, {backgroundColor: pal.bg}]} edges={['top', 'left', 'right']}>
      {/* The stack: the zone underneath, the floating chrome over it (drawn last, so it
          is on top). See the collapse driver above for why the chrome does not live in
          the column. */}
      <View style={styles.stack}>
      <View style={styles.flex}>
        {/* YOUR CALL — one decision card per blocked session. */}
        {activeZone === 'calls' && (
          <Animated.ScrollView style={styles.flex} keyboardShouldPersistTaps="handled" contentContainerStyle={[styles.pad, {paddingTop: chromeH + styles.pad.paddingVertical}]} onScroll={onZoneScroll} scrollEventThrottle={16}>
            {callsBody}
          </Animated.ScrollView>
        )}

        {/* CONSOLE — the conversation with gtmux HQ. */}
        {activeZone === 'console' && <View style={styles.flex}>{consoleEl(chromeH, onLiveEdge)}</View>}

        {/* Quick-command chips + command bar — available on every zone. */}
        {composerEl}
      </View>

      <Animated.View
        testID="hq-chrome"
        pointerEvents={keyboardVisible ? 'none' : 'box-none'}
        accessibilityElementsHidden={keyboardVisible}
        importantForAccessibility={keyboardVisible ? 'no-hide-descendants' : 'auto'}
        style={[
          styles.chrome,
          {
            // Opaque, because it FLOATS: the zone scrolls underneath it.
            backgroundColor: pal.bg,
            opacity: hqChromeOpacity,
            // Two drivers, one at a time: the console's fold (collapse), or a top-anchored
            // zone's scroll offset (zoneOffset). The other is 0 whenever this one moves.
            transform: [{translateY: hqChromeTranslateY}],
          },
        ]}>
        {/* The header measures its NATURAL height on every layout while shown (not once):
            the assessment text arrives after mount and can grow to two lines, and the
            disclosure opens in place. Not while hidden — the chrome is off screen then,
            and a re-sync when it comes back is enough. */}
        <View
          onLayout={e => {
            if (chrome.current.hidden) return;
            const h = e.nativeEvent.layout.height;
            if (h > 0 && Math.abs(h - headerH) > 1) setHeaderH(h);
          }}>
          {headerEl}
        </View>

        {/* Zone selector — each tab carries its own signal so a hidden zone still reports
            itself. Folds with the header on the same driver: one gesture, all of the top
            chrome, as on Detail. Measured once at natural height. */}
        {tabsEl}
      </Animated.View>
      </View>

      {sheetsEl}
    </SafeAreaView>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  root: {flex: 1},
  flex: {flex: 1},
  // Clipped: the chrome slides up out of this box, and without the clip a partly scrolled
  // header shows through the status bar (the title under the clock, 2026-09-12).
  stack: {flex: 1, overflow: 'hidden'},
  // The regular shell: console column + inspector (D5).
  wide: {flex: 1, flexDirection: 'row', minHeight: 0},
  composerWide: {width: '100%', maxWidth: READING_WIDTH, alignSelf: 'center'},
  inspector: {width: HQ_INSPECTOR_WIDTH, borderLeftWidth: StyleSheet.hairlineWidth},
  chrome: {position: 'absolute', top: 0, left: 0, right: 0, zIndex: 10},
  pad: {paddingHorizontal: 14, paddingVertical: 10},

  // Pills, not a three-up underline bar. The three are different KINDS of thing — a
  // queue, a log, a conversation — and only the queue is ever urgent; the active pill
  // carries that, in the status language the rest of the product uses.
  tabs: {flexDirection: 'row', gap: 8, paddingHorizontal: 14, paddingTop: 9, paddingBottom: 9,
    borderBottomWidth: StyleSheet.hairlineWidth},
  tab: {flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: 6,
    minHeight: 32, paddingHorizontal: 12, borderRadius: 16, borderWidth: 1},
  tabText: {fontSize: 13},
  badge: {minWidth: 18, height: 18, borderRadius: 9, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 5},
  badgeText: {fontSize: 10.5, fontWeight: '700', color: '#1A1206'},
  tabDot: {width: 6, height: 6, borderRadius: 3, marginLeft: 6},

  card: {borderRadius: 12, padding: 12, marginBottom: 10},
  cardHead: {flexDirection: 'row', alignItems: 'center'},
  rowDot: {width: 8, height: 8, borderRadius: 2, marginRight: 8}, // square = waiting (状态三重编码)
  win: {fontSize: 10, fontWeight: '700', paddingHorizontal: 4, borderWidth: StyleSheet.hairlineWidth, borderRadius: 4, marginRight: 8, overflow: 'hidden'},
  cardTitle: {flex: 1, fontSize: 13.5, fontWeight: '700'},
  cardSince: {fontSize: 11, marginLeft: 8, fontVariant: ['tabular-nums']},
  ask: {fontSize: 14, lineHeight: 20, marginTop: 8, fontWeight: '500'},
  cardGoal: {fontSize: 11.5, marginTop: 5},
  actions: {flexDirection: 'row', marginTop: 11, gap: 8},
  // 44pt, the floor for a hit target. These were ~30pt (paddingVertical 8 around 13pt
  // text) on the card that carries the page's whole purpose — the one thing you came to
  // do (user report, 2026-09-09).
  action: {flex: 1, minHeight: 44, alignItems: 'center', justifyContent: 'center',
    borderRadius: 10, borderWidth: StyleSheet.hairlineWidth},
  actionPrimary: {borderWidth: 1},
  actionText: {fontSize: 12.5, fontWeight: '600'},

  quiet: {paddingTop: 18, gap: 12},
  quietTitle: {fontSize: 15, fontWeight: '600', textAlign: 'center'},
  quietSub: {fontSize: 13, lineHeight: 19, textAlign: 'center', paddingHorizontal: 6},
  quietList: {borderRadius: 12, overflow: 'hidden'},
  quietRow: {flexDirection: 'row', alignItems: 'center', gap: 9, minHeight: 44, paddingHorizontal: 13},
  quietName: {flex: 1, fontSize: 13.5},
  quietSince: {fontSize: 11.5},
  quietAsk: {minHeight: 44, alignItems: 'center', justifyContent: 'center', borderRadius: 11, borderWidth: 1},
  quietAskText: {fontSize: 14, fontWeight: '600'},
  chips: {paddingVertical: 4, gap: 4},
  selPill: {marginHorizontal: 8, flexDirection: 'row', alignItems: 'center', alignSelf: 'flex-start', paddingHorizontal: 8, paddingVertical: 3, borderRadius: 8, borderWidth: StyleSheet.hairlineWidth, marginBottom: 6, gap: 8, maxWidth: '70%'},
  selText: {fontSize: 12},
  chipList: {paddingHorizontal: 8, gap: 8},
  chip: {justifyContent: 'center', minHeight: 44},
  chipFace: {paddingHorizontal: 12, paddingVertical: 8, borderRadius: 16, borderWidth: StyleSheet.hairlineWidth},
  chipText: {fontSize: 13, fontWeight: '600'},
});
