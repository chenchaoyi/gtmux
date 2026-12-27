import {KeyboardAvoidingView} from '../ui/KeyboardAvoidingView';
import {useLivePaneSource} from './useLivePaneSource';
import {ConversationReadError, paneReadProblem, type PaneReadProblem} from '../api/client';
import {newSendId} from '../api/sendId';
import type {SendDelivery} from '../ui/sendReceipt';
// DetailScreen — a read-only view of one pane's current screen (MOBILE §4), in
// COLOR. It polls /api/pane (now `tmux capture-pane -e`) every ~1.5s and renders
// the ANSI output with a native SGR parser into colored <Text> spans — offline
// over VPN, no webview/xterm needed. Narrow-screen controls: A−/A+ font size, a
// terminal display menu, and a jump-to-bottom FAB. (The phone-side "Focus on Mac"
// action was removed in #85 — little value when you're remote.)

import {DesktopConversationView} from './DesktopConversationView';
import {ChromeText} from '../ui/ChromeText';
import {CHROME_MAX_SCALE} from '../ui/textScale';
import React, {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {NavigationContext} from '@react-navigation/native';
import {
  Alert,
  Animated,
  AppState,
  Keyboard,
  ScrollView,
  StatusBar,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import {Edge, SafeAreaView, useSafeAreaInsets} from 'react-native-safe-area-context';
import AsyncStorage from '@react-native-async-storage/async-storage';
import {Agent, canReadConversation, nativeReadOnlyNotice, paneLabel, sameAgent, PaneRow, paneRowToAgent, primary, secondary, TermTheme} from '../api/types';
import {Debug} from '../debug';
import {type CommandPayload, isAuthError, SendPayload, TranscriptTurn} from '../api/client';
import {useAgents} from '../state/AgentsContext';
import {createReadTask, startReadPolling, useScreenFocused} from '../state/readTask';
import {noteChatEchoReceipt, beginChatEcho, chatEchoRecorded, type PendingChatEcho} from './pendingChatEcho';
import {paneEchoConfirmed, verifySendStatus} from './sendReconcile';
import {useApp} from '../state/AppContext';
import {StatusBadge} from '../ui/StatusBadge';
import {AgentAvatar} from '../ui/AgentAvatar';
import {detailHeaderAlertBody, detailHeaderStatusText, detailHeaderSubtitle} from './detailHeaderBg';
import {AnsiLine} from '../ui/ansi';
import {MOBILE_SCROLLBACK_LINES, hasPaneOutput} from '../ui/term';
import {makeLineCache, parsePaneTextCached} from '../ui/termLineCache';
import {Composer} from '../ui/Composer';
import {ExitFullScreenIcon} from '../ui/Icons';
import {ChatView, type ChatJumpTarget} from '../ui/ChatView';
import {
  type ChatCommandReceipt,
  COMMAND_RECEIPT_DONE_TTL_MS,
  countPersistedCommandTurns,
  extractPaneCommandOutput,
  formatCommandDisplay,
  isDoneReceiptRetired,
  isInteractiveCommand,
  tailConversationalTurnKey,
} from '../ui/commandReceipt';
import {LIVE_INITIAL_TAIL_LINES} from '../ui/LiveProgress';
import {SessionReset} from '../ui/chatWindow';
import {SendFailedBar} from '../ui/SendFailedBar';
import {useSendRecovery} from '../ui/useSendRecovery';
import {busyNote, classifySendFailure} from '../ui/sendFailure';
import {BrandLoader} from '../ui/BrandLoader';
import {SessionInteractionCard} from '../ui/SessionInteractionCard';
import {usePaneInteraction} from '../state/usePaneInteraction';
import {useTerminalKeys} from '../ui/terminalKeys';
import {SessionQuestionBanner} from '../ui/SessionQuestionBanner';
import {RunningRow} from '../ui/RunningRow';
import {TasksSheet} from '../ui/TasksSheet';
import {type BackgroundTask, elapsed, showRow, tally} from '../api/backgroundTasks';
import {SessionDisplayMenu} from '../ui/SessionDisplayMenu';
import {NativeTerm, TerminalLayout, TERM_BG} from '../ui/NativeTerm';
import {hasCodexCutRow, splitCodexPinned} from '../ui/codexPinned';
import {PinnedPrompt} from '../ui/PinnedPrompt';
import {DiffModal} from '../ui/DiffModal';
import {SessionToolsMenu} from '../ui/SessionToolsMenu';
import {TraceModal, type TraceJumpTarget} from '../trace/TraceModal';
import {agentLabel} from './PaneBrowserScreen';
import {BRAND, StatusColor, paletteFor} from '../ui/theme';
import {TestIds} from '../constants/testIds';
import {READING_WIDTH, SizeClass} from '../ui/layout';
import {useDevicePosture} from '../duo/HingeContext';
import {shouldUseDuoDualScreen, shouldUseDuoTabletop} from '../duo/layout';
import {DuoWorkbenchToggle} from '../duo/DuoWorkbenchToggle';
import {DuoDualPaneView} from '../duo/DuoDualPaneView';
import {DuoTabletopLayout} from '../duo/DuoTabletopLayout';
import {HoverPressable} from '../ui/HoverPressable';
import {BookmarkIcon, SidebarIcon} from '../ui/Icons';
import {KeyBus} from '../keys/bus';
import {draftKeyFor} from '../state/drafts';
import {historyScope} from '../state/history';
import {CHROME_ANIM_MS, ChromeState, chromeDecision} from '../ui/liveEdge';
import {adjustSessionFont, restoreSessionFont, restoreTerminalLayout, MIN_SESSION_FONT, MAX_SESSION_FONT, DEFAULT_SESSION_FONT, SESSION_FONT_KEY, LEGACY_FONT_KEY, TERMINAL_LAYOUT_KEY} from '../ui/fontSettings';
import {useKeyboardChrome} from '../ui/useKeyboardChrome';
import {ScreenErrorBoundary} from '../ui/ErrorBoundary';

// Shared by BOTH the terminal renderer and the chat view (A−/A+ adjusts both, in
// either mode) so switching modes never jumps the text size. Middle = default.
// An active Codex turn can publish several commentary messages before its final
// answer. Poll the conditional transcript promptly while working; ease off when idle.
// Unchanged requests are 304s with no body.
const CHAT_ACTIVE_POLL_MS = 2000;
const CHAT_IDLE_POLL_MS = 8000;
// The terminal's log refresh while Codex's cut prompt row is unexplained (see unmatchedCut).
const CODEX_PIN_REFRESH_MS = 4000;

// What the chat view's live card reads while chat has never been opened: nothing.
const NO_LINES: AnsiLine[] = [];
const EMPTY_TURNS: TranscriptTurn[] = [];
/** Two small poll results with the same content, so a poll can keep the old array. */
function sameJSON(a: unknown, b: unknown): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}

type DetailMode = 'chat' | 'terminal';
const MODE_KEY = (paneId: string) => `detail.mode.${paneId}`;
// Font size is a GLOBAL config (not per-pane): shared by both chat + terminal and
// remembered across panes/sessions, so A−/A+ in either mode adjusts both and sticks.

// The terminal-loading overlay ("Still connecting… slow network") renders ON the
// terminal, which is ALWAYS dark (#17171a) regardless of the app theme — so its
// colors are FIXED light-on-dark, never theme (pal.fg is near-black in light mode
// and made this text invisible on the dark terminal, a bug reported repeatedly).
// Kept clearly legible (not the faint 0.5 default) since it's a "please wait" line.
const TERM_LOADER_LABEL = 'rgba(235,235,245,0.78)';
const TERM_LOADER_MARK = 'rgba(235,235,245,0.34)';

// DetailScreen is the stack route (compact); it wraps the presentational
// DetailView, which the iPad split-view also renders directly in its main pane.
/**
 * Which safe-area edges the detail view applies.
 *
 * Full-screen drops the TOP one. The status bar is already hidden there, so the inset was
 * ~59pt reserved for nothing at the top of a view whose entire purpose is reading space —
 * a complaint the operator had to make twice (2026-09-07). The floating exit control
 * positions itself off the raw inset instead, so it still clears the Dynamic Island.
 *
 * The HORIZONTAL edges stay in BOTH modes: in landscape the notch is on a side, and
 * without them the terminal and the chat run underneath it. They are 0 in portrait.
 */
export function safeAreaEdges(fullscreen: boolean, regular = false): Edge[] {
  return fullscreen || regular ? ['left', 'right'] : ['top', 'left', 'right'];
}

export function DetailScreen({route, navigation}: any) {
  return (
    <DetailView
      agent={route.params.agent}
      initialMode={route.params.mode}
      openDiff={route.params.openDiff}
      openDiffRequest={route.params.openDiff ? 1 : undefined}
      onBack={() => navigation.goBack()}
      onOpenPane={row => navigation.push('Detail', {agent: paneRowToAgent(row)})}
      onOpenTaskPane={a => navigation.push('Detail', {agent: a})}
    />
  );
}

export function DetailView(props: Parameters<typeof PaneDetailView>[0]) {
  const {pal, lang} = useApp();
  const resetKey = props.agent.pane_id || props.agent.session_id || props.agent.home_id || 'detail';
  const content = canReadConversation(props.agent) ? (
    <DesktopConversationView
      agent={props.agent}
      layout={props.layout}
      onBack={props.onBack}
      onShowSidebar={props.onShowSidebar}
      onFullscreenChange={props.onFullscreenChange}
    />
  ) : (
    <PaneDetailView {...props} />
  );
  return (
    <ScreenErrorBoundary name="DetailScreen" pal={pal} lang={lang} resetKey={resetKey}>
      {content}
    </ScreenErrorBoundary>
  );
}

const DUO_DUAL_WORKBENCH_KEY = 'duo.dualWorkbench';

function PaneDetailView({
  agent,
  onBack,
  onShowSidebar,
  onFullscreenChange,
  onDuoWorkbenchChange,
  layout = 'compact',
  initialMode,
  openDiff,
  openDiffRequest,
  onOpenPane,
  onOpenTaskPane,
}: {
  agent: Agent;
  onBack?: () => void;
  onShowSidebar?: () => void;
  onFullscreenChange?: (fullscreen: boolean) => void;
  onDuoWorkbenchChange?: (active: boolean) => void;
  layout?: SizeClass;
  initialMode?: DetailMode;
  openDiff?: boolean;
  openDiffRequest?: number;
  onOpenPane?: (row: PaneRow) => void;
  /** Go to a task's pane from the background-tasks sheet (chat-background-tasks). */
  onOpenTaskPane?: (agent: Agent) => void;
}) {
  // In full-screen the container drops its top edge so content uses the whole screen,
  // which means the floating exit control has to clear the Dynamic Island on its own.
  const insets = useSafeAreaInsets();
  const {client, agents, conn, isGuest, inputPanes, demo, refresh} = useAgents();
  const {pal, lang, fontPref, mac, returnSends, defaultDetailMode} = useApp();
  // The regular shell means we're the iPad's main pane (never a phone, in either
  // orientation — see ui/layout). The chat caps at a reading width there, and the
  // connection chip the sidebar already shows is dropped.
  const isWide = layout === 'regular';
  // `agent` is a static snapshot from the navigation params; resolve the LIVE agent
  // from the polled store (by pane, or a native row by its conversation id) so the header
  // badge/status follow status changes (working→waiting→idle) while you're on this screen.
  // Fall back to the snapshot if it's momentarily absent from the list (e.g. between polls
  // / pane just closed). Matching a native row by its empty pane_id took the FIRST native
  // session's state, adoptable included (%12, 2026-10-06).
  // Keep the previous Agent object when the matched row's fields are unchanged so
  // periodic SSE refreshes for other panes do not churn memoized session subtrees.
  const matchedLive = agents.find(a => sameAgent(a, agent)) ?? agent;
  const stableLiveRef = useRef<Agent>(matchedLive);
  if (stableLiveRef.current !== matchedLive && !sameJSON(stableLiveRef.current, matchedLive)) {
    stableLiveRef.current = matchedLive;
  }
  const live = stableLiveRef.current;
  // A PLAIN pane (tiered-pane-control): a tmux pane with no coding agent — opened
  // from a neighbor strip / the browser. It has no chat transcript, so the Chat tab
  // is meaningless: only the live terminal makes sense. `live.agent` is empty for a
  // plain pane (it isn't in the agents list, so `live` is the paneRowToAgent snapshot).
  const isPlainPane = live.source === 'tmux' && !live.agent;
  // NATIVE session defense-in-depth: the radar list and the push deep-link both
  // gate native rows away from this screen, but if one ever lands here anyway,
  // never offer input — a native session has no tmux pane, so a send can only fail.
  const isNative = live.source === 'native';
  // Neighbor panes (tiered-pane-control): the OTHER panes in this pane's tmux
  // session — the shell next to your agent, a dev server, a log tail. Tapping one
  // opens it in Detail (any pane is view/typeable). Guests without extra shared panes
  // just see none. Fetched off /api/panes (a convenience surface — [] on failure).
  const [neighbors, setNeighbors] = useState<PaneRow[]>([]);

  // What HQ dispatched and whether it is still running (chat-background-tasks). Only in
  // HQ's chat: HQ is the one that dispatches, so "what is running in the background" is
  // its context. A worker pane IS one of the running things, and listing it inside its
  // own conversation says nothing. Owner-only at the server, so a guest reads [] and the
  // row never appears.
  const isHQ = live.role === 'supervisor';
  const focused = useScreenFocused();
  const autoClearedKey = useRef<string>('');
  const [reviewOverride, setReviewOverride] = useState<{pane: string; value: boolean} | null>(null);
  const isFlagged = reviewOverride && reviewOverride.pane === live.pane_id ? reviewOverride.value : !!live.needs_review;
  useEffect(() => {
    setReviewOverride(null);
  }, [live.pane_id, live.needs_review, live.review_source]);
  useEffect(() => {
    if (isGuest || isNative || !live.pane_id || !live.needs_review || live.review_source !== 'auto') return;
    const key = `${client.base}|${live.pane_id}|${live.review_at ?? 0}`;
    if (autoClearedKey.current === key) return;
    autoClearedKey.current = key;
    if (typeof client.setReviewFlag !== 'function') return;
    client.setReviewFlag(live.pane_id, 'auto_clear')
      .then(ok => {
        if (ok) {
          setReviewOverride({pane: live.pane_id, value: false});
          refresh?.();
        }
      })
      .catch(() => {});
  }, [client, isGuest, isNative, live.pane_id, live.needs_review, live.review_source, live.review_at, refresh]);
  const toggleReviewFlag = useCallback(() => {
    if (isGuest || isNative || !live.pane_id || typeof client.setReviewFlag !== 'function') return;
    const next = !isFlagged;
    const action = next ? 'mark' : 'clear';
    setReviewOverride({pane: live.pane_id, value: next});
    client.setReviewFlag(live.pane_id, action)
      .then(ok => {
        if (ok) refresh?.();
        else setReviewOverride(null);
      })
      .catch(() => setReviewOverride(null));
  }, [client, isGuest, isNative, live.pane_id, isFlagged, refresh]);
  const [tasks, setTasks] = useState<BackgroundTask[]>([]);
  const [tasksOpen, setTasksOpen] = useState(false);
  useEffect(() => {
    if (!isHQ) {
      setTasks([]);
      return;
    }
    if (!focused) return;
    // 20s: the ledger moves when work is dispatched or a pane changes state, neither of
    // which is per-second. The pane poll already carries the conversation itself.
    return startReadPolling(
      createReadTask(signal => client.tasks(signal), setTasks),
      20_000,
    );
  }, [isHQ, client, focused]);
  const taskTally = useMemo(() => tally(tasks), [tasks]);
  const [neighborH, setNeighborH] = useState(0); // measured once, for the collapse animation
  const [ctlH, setCtlH] = useState(0); // the controls row — folds with the rest (see below)

  // Connection, as it appears in the header's subtitle: a dot always, a word only when
  // something is wrong. On iPad the split-view sidebar already shows it, and in the demo
  // there is no connection to show — both keep the dot off rather than inventing one.
  const connDot =
    demo || isWide
      ? null
      : conn === 'live'
      ? StatusColor.idle
      : conn === 'offline' || conn === 'unauthorized'
      ? StatusColor.waiting
      : '#F59E0B';
  // D9 says the connection is "server name + a status dot". The name is kept, but only
  // where it earns its width: when the link is healthy the dot says everything and the
  // subtitle's own words (agent · state · pane) are what the reader came for; when it is
  // NOT healthy, WHICH Mac went quiet is the first thing they need, so the name appears
  // with the word. This is a deliberate narrowing of D9 for a subtitle that has to fit on
  // a phone — recorded in MOBILE.md rather than left as a silent deviation.
  const connWord = (() => {
    if (demo || isWide || conn === 'live') return '';
    const where = mac?.name ? mac.name + ' ' : '';
    // A Mac that refused this phone is not coming back on a retry, so it is never
    // "reconnecting": it says what the radar's banner says.
    return conn === 'offline'
      ? (lang === 'zh' ? `${where}离线 · ` : `${where}offline · `)
      : conn === 'unauthorized'
      ? (lang === 'zh' ? `${where}访问被拒 · ` : `${where}access rejected · `)
      : (lang === 'zh' ? `${where}重连中 · ` : `${where}reconnecting · `);
  })();
  const [text, setText] = useState('');
  const [cursor, setCursor] = useState<{x: number; up: number; visible: boolean} | undefined>();
  // The tmux pane's width, which tells Codex's cut prompt row from a row that merely ends in
  // "…" (ui/codexPinned). Absent on a Mac server older than v1.0.53.
  const [paneCols, setPaneCols] = useState<number | undefined>();
  const [theme, setTheme] = useState<TermTheme | undefined>();
  const [loading, setLoading] = useState(true);
  // Auto-hide the header info block to reclaim space while you browse history /
  // scrollback (i.e. away from the live tail); reveal it when you flick back to the
  // bottom. `collapse` 0 = shown, 1 = hidden; the three block heights are measured once
  // for the height animation. Driven by ChatView/NativeTerm's onLiveEdge, which reports a
  // DISTANCE from the tail — the threshold that keeps this stable depends on how tall the
  // chrome is, and only this side knows that. The rule is `ui/liveEdge`.
  const scrollCollapse = useRef(new Animated.Value(0)).current;
  const {collapse, keyboardVisible} = useKeyboardChrome(scrollCollapse);
  const [headerH, setHeaderH] = useState(0);
  const [questionBannerH, setQuestionBannerH] = useState(0);
  // All three blocks fold on one driver, so the height the decision needs is their SUM:
  // that is what the viewport gains and loses, and therefore what the hysteresis has to
  // clear. Measured on a real page it is ~117pt against a 40pt "at the tail" threshold,
  // which is why the old boolean could not help oscillating.
  // How tall the floating chrome is. Two consumers: the distance it slides out by, and
  // the constant top padding the scroll content carries so its OLDEST line can still be
  // scrolled clear of it. Only count a band that is actually on screen — the heights are
  // measured once and kept, so an emptied strip would otherwise still be charged for its
  // height.
  const chromeH = headerH + (neighbors.length > 0 && onOpenPane ? neighborH : 0) + ctlH;

  const chrome = useRef<ChromeState>({hidden: false, settledAt: 0});
  const lastGap = useRef(0);
  const runEdge = useCallback(
    (gap: number) => {
      const d = chromeDecision(chrome.current, {gap, now: Date.now()});
      if (Debug.logNet) {
        Debug.record({event: 'edge', gap: +gap.toFixed(1), chromeH, was: chrome.current.hidden, hidden: d.hidden, change: d.change});
      }
      if (!d.change) return;
      chrome.current = d;
      Animated.timing(scrollCollapse, {
        toValue: d.hidden ? 1 : 0,
        duration: CHROME_ANIM_MS,
        // Transform + opacity only, so the fold runs on the UI thread: it can no
        // longer be delayed by whatever JS is busy rendering a live pane.
        useNativeDriver: true,
      }).start(({finished}) => {
        // Re-ask with the newest reading. Everything that arrived mid-flight was ignored
        // on purpose (the layout was still moving), so without this a genuine change made
        // during the animation would wait for another scroll event — and on a finger that
        // has already lifted there is no other scroll event.
        if (finished) runEdge(lastGap.current);
      });
    },
    [scrollCollapse, chromeH],
  );
  // BOTH mode layers stay mounted (switching must be instant), so both keep reporting —
  // and the hidden one reports its OWN tail. Measured on 2026-09-05: browsing terminal
  // scrollback produced an alternating stream of `gap=258` from the terminal and `gap=0`
  // from the chat sitting at its tail behind it, and the chrome unfolded on the chat's
  // reading while the reader was a thousand points deep in history. One driver, so only
  // the mode you are looking at may drive it.
  const modeRef = useRef<DetailMode>('terminal');
  const edgeFrom = useCallback(
    (source: DetailMode) => (gap: number) => {
      if (modeRef.current !== source) return;
      lastGap.current = gap;
      runEdge(gap);
    },
    [runEdge],
  );
  const chatEdge = useMemo(() => edgeFrom('chat'), [edgeFrom]);
  const termEdge = useMemo(() => edgeFrom('terminal'), [edgeFrom]);
  const [fontSize, setFontSize] = useState(DEFAULT_SESSION_FONT);
  const [fontReady, setFontReady] = useState(false);
  const [terminalLayout, setTerminalLayout] = useState<TerminalLayout>('fit');
  const [terminalSelection, setTerminalSelection] = useState(false);
  const [fullscreen, setFullscreen] = useState(false);
  const posture = useDevicePosture();
  const [duoDualPref, setDuoDualPref] = useState(false);
  useEffect(() => {
    AsyncStorage.getItem(DUO_DUAL_WORKBENCH_KEY).then(raw => {
      if (raw === '1') setDuoDualPref(true);
    }).catch(() => {});
  }, []);
  const toggleDuoDual = useCallback(() => {
    setDuoDualPref(prev => {
      const next = !prev;
      AsyncStorage.setItem(DUO_DUAL_WORKBENCH_KEY, next ? '1' : '0').catch(() => {});
      return next;
    });
  }, []);
  const duoDualActive = shouldUseDuoDualScreen(posture, duoDualPref, isPlainPane, isNative, fullscreen);
  const duoTabletopActive = shouldUseDuoTabletop(posture, fullscreen);
  const [pendingPrompt, setPendingPrompt] = useState('');
  const [pendingDelivered, setPendingDelivered] = useState(false);
  const [pendingDelivery, setPendingDelivery] = useState<SendDelivery | undefined>();
  const pendingEcho = useRef<PendingChatEcho | null>(null);
  const echoAttempts = useRef(new Map<string, PendingChatEcho>());
  const paneBeforeSend = useRef(new Map<string, string>());
  const latestPaneText = useRef('');

  const [diffOpen, setDiffOpen] = useState(!!openDiff);
  const [traceOpen, setTraceOpen] = useState(false);
  const [chatJumpTarget, setChatJumpTarget] = useState<ChatJumpTarget | null>(null);
  const jumpSeq = useRef(0);
  useEffect(() => {
    if (openDiff || openDiffRequest) setDiffOpen(true);
  }, [openDiff, openDiffRequest]);
  // When an approval choice was just tapped (epoch ms). For a short settle window
  // after, the options poll ignores what it parses: the pane is mid-transition, so a
  // capture catches transient/redrawing frames (the just-answered menu lingering, or
  // a half-rendered "1234") that would flicker the card back up. Once the window
  // passes, polling resumes and a genuinely new menu shows normally.
  const answeredAt = useRef(0);
  const [slow, setSlow] = useState(false); // D8: pane taking >3s to first paint
  // Chat transcript lives HERE (DetailScreen stays mounted across mode switches) so
  // flipping 终端→对话 shows the cached history instantly instead of re-fetching +
  // spinning every time. Polled on status/prompt change; turns are never cleared.
  const chatIdentity = useMemo(() => ({client, pane: agent.pane_id, session: live.session_id, home: live.home_id, agent: live.agent, observation: JSON.stringify([live.observed_conversation?.session_id, live.observed_conversation?.home_id, live.observed_conversation?.state])}), [client, agent.pane_id, live.session_id, live.home_id, live.agent, live.observed_conversation?.session_id, live.observed_conversation?.home_id, live.observed_conversation?.state]);
  const [chatRecord, setChatRecord] = useState<{identity: typeof chatIdentity; turns: TranscriptTurn[]; dropped: number; reset?: SessionReset; loaded: boolean; failed?: boolean; retryBinding?: boolean; associationFailed?: boolean; readOnlyHistory?: boolean}>({identity: chatIdentity, turns: [], dropped: 0, loaded: false});
  const turns = chatRecord.identity === chatIdentity ? chatRecord.turns : EMPTY_TURNS;
  const turnsRef = useRef(turns);
  turnsRef.current = turns;
  const {source: paneReadIdentity, pending: liveBindingPending} = useLivePaneSource(
    client, live, chatRecord.identity === chatIdentity ? chatRecord : undefined);
  const [captureIdentity, setCaptureIdentity] = useState<typeof paneReadIdentity>();
  latestPaneText.current = captureIdentity === paneReadIdentity ? text : '';
  const [paneFailure, setPaneFailure] = useState<{scope: typeof paneReadIdentity; reason: PaneReadProblem}>();
  const liveProblem = paneFailure?.scope === paneReadIdentity ? paneFailure.reason : undefined;
  const latestTurns = useRef(turns); latestTurns.current = turns;
  // Retire the optimistic row in this commit, before passive effect cleanup.
  const visiblePendingPrompt = pendingEcho.current && !chatEchoRecorded(pendingEcho.current, turns) ? pendingPrompt : '';
  useEffect(() => {
    if (pendingEcho.current && chatEchoRecorded(pendingEcho.current, turns)) {
      pendingEcho.current = null; setPendingPrompt(''); setBusyHint(null);
    }
  }, [turns, pendingPrompt]);
  useEffect(() => {pendingEcho.current = null; echoAttempts.current.clear(); paneBeforeSend.current.clear(); setPendingPrompt(''); setPendingDelivered(false); setBusyHint(null);}, [client, chatIdentity]);
  const historyReadOnly = (chatRecord.identity === chatIdentity && !!chatRecord.readOnlyHistory) || !!live.observed_conversation;
  const chatLoaded = chatRecord.identity === chatIdentity && chatRecord.loaded;
  const chatLoadedRef = useRef(chatLoaded);
  chatLoadedRef.current = chatLoaded;
  const chatFailed = chatRecord.identity === chatIdentity && !!chatRecord.failed;
  const chatAssociationFailed = chatRecord.identity === chatIdentity && !!chatRecord.associationFailed;
  // How many OLDER turns the server left out to bound the payload — shown by ChatView so
  // a truncated history never reads as the whole conversation (transcript-render-bounds).
  const droppedTurns = chatRecord.identity === chatIdentity ? chatRecord.dropped : 0;
  // Set when this session began with a `/clear`/`/new` — the chat then holds the whole
  // conversation and still isn't the whole story, so the view says where it restarts.
  const sessionReset = chatRecord.identity === chatIdentity ? chatRecord.reset : undefined;
  const recovery = useSendRecovery(chatIdentity);
  const failure = recovery.failure;
  const failedSend = failure?.payload;
  // Auto-reconcile an unconfirmed send notice once subsequent transcript turns or
  // live terminal output confirm the message actually landed.
  useEffect(() => {
    if (!failure || !failedSend || failure.retrying || !failedSend.text) return;
    if (classifySendFailure(failure.reason, failure.status, failure.code) !== 'unconfirmed') return;
    const sendId = failedSend.send_id;
    const echo = sendId ? echoAttempts.current.get(sendId) : undefined;
    if (echo && chatEchoRecorded(echo, turns)) {
      recovery.clear(failure);
      return;
    }
    if (captureIdentity === paneReadIdentity && text) {
      const before = (sendId && paneBeforeSend.current.get(sendId)) ?? '';
      if (paneEchoConfirmed(failedSend.text, before, text, live.status === 'working')) {
        recovery.clear(failure);
      }
    }
  }, [failure, failedSend, turns, text, captureIdentity, paneReadIdentity, live.status, recovery]);
  // Outside the navigator (the demo) there is nowhere to pair again, and it is not offered.
  const navigation = React.useContext(NavigationContext) as {navigate: (r: string) => void} | undefined;
  // A short receipt, not a queue/liveness indicator. A continuous working turn
  // may already have consumed this message without ever becoming idle.
  const [busyHint, setBusyHint] = useState<{id: string; text: string} | null>(null);
  const sendAttempt = useRef(0);
  // B1: 对话 ↔ 终端. Initial mode = the global "default mode" setting (B2, default
  // 终端 — preserves the established read-the-pane behavior; 对话 is a visible-
  // screen glance, not a full transcript), overridden by this pane's own
  // remembered choice if it has one.
  // An explicit route mode (the HQ card opens CHAT — talking to the supervisor is
  // the point) beats the global default.
  const [mode, setMode] = useState<DetailMode>(initialMode ?? defaultDetailMode);
  const historyReadOnlyRef = useRef(false); historyReadOnlyRef.current = mode === 'chat' && historyReadOnly;
  modeRef.current = mode; // only the layer you are looking at may drive the chrome (above)
  // Each view (terminal = hundreds of dual-layer <Text> rows; chat = many markdown
  // turns) is expensive to MOUNT, so we keep BOTH mounted once visited and just
  // toggle visibility with display:none — a switch is then instant (no re-mount, no
  // re-parse) and even preserves each view's scroll position. `seen{Chat,Term}`
  // lazily mounts a view the first time its mode is opened (no upfront cost for a
  // mode you never visit); the spinner below only covers that one first mount.
  const [seenChat, setSeenChat] = useState((initialMode ?? defaultDetailMode) === 'chat');
  const [seenTerm, setSeenTerm] = useState((initialMode ?? defaultDetailMode) === 'terminal');
  const [switching, setSwitching] = useState(false);

  useEffect(() => {
    if (!busyHint) return;
    if (live.status !== 'working') { setBusyHint(null); return; }
    const timer = setTimeout(() => setBusyHint(null), 6000);
    return () => clearTimeout(timer);
  }, [busyHint, live.status]);

  useEffect(() => {
    if (mode === 'chat') setSeenChat(true);
    else setSeenTerm(true);
    scrollCollapse.setValue(0); // keyboard visibility still takes precedence
    chrome.current = {hidden: false, settledAt: 0};
    lastGap.current = 0;
    if (Debug.logNet) Debug.record({event: 'edge-reset', mode});
  }, [mode, scrollCollapse]);

  // A plain pane has no chat — force Terminal (the Chat/Terminal segmented is hidden
  // for it below), so opening a shell/dev-server pane lands on its live screen.
  useEffect(() => {
    if (isPlainPane && mode !== 'terminal') setMode('terminal');
  }, [isPlainPane, mode]);

  useEffect(() => {
    let alive = true;
    AsyncStorage.getItem(MODE_KEY(agent.pane_id)).then(v => {
      if (alive && (v === 'chat' || v === 'terminal')) setMode(v);
    }).catch(() => {});
    return () => {
      alive = false;
    };
  }, [agent.pane_id]);

  // The keyboard's chat/terminal and text-size commands (keys/keymap), while mounted.
  useEffect(() => {
    const offs = [
      KeyBus.on('mode.chat', () => pickModeRef.current('chat')),
      KeyBus.on('mode.terminal', () => pickModeRef.current('terminal')),
      KeyBus.on('font.up', () => setFontSize(n => adjustSessionFont(n, 1))),
      KeyBus.on('font.down', () => setFontSize(n => adjustSessionFont(n, -1))),
    ];
    return () => offs.forEach(off => off());
  }, []);
  const modeTimersRef = useRef<{
    raf1: number | null;
    raf2: number | null;
    switchTimer: ReturnType<typeof setTimeout> | null;
  }>({raf1: null, raf2: null, switchTimer: null});
  const bumpTimersRef = useRef<Set<ReturnType<typeof setTimeout>>>(new Set());
  const clearModeTimers = useCallback(() => {
    const t = modeTimersRef.current;
    if (t.raf1 !== null) {
      cancelAnimationFrame(t.raf1);
      t.raf1 = null;
    }
    if (t.raf2 !== null) {
      cancelAnimationFrame(t.raf2);
      t.raf2 = null;
    }
    if (t.switchTimer !== null) {
      clearTimeout(t.switchTimer);
      t.switchTimer = null;
    }
  }, []);
  useEffect(() => () => {
    clearModeTimers();
    for (const id of bumpTimersRef.current) {
      clearTimeout(id);
    }
    bumpTimersRef.current.clear();
  }, [clearModeTimers]);
  const pickModeRef = useRef<(m: DetailMode) => void>(() => {});
  const pickMode = (m: DetailMode, persist = true) => {
    if (m === mode) return;
    if (persist) AsyncStorage.setItem(MODE_KEY(agent.pane_id), m).catch(() => {});
    // full-screen carries across modes now (both chat and terminal support it).
    // Show the spinner on every switch so the composite swap never flickers.
    clearModeTimers();
    setSwitching(true);
    modeTimersRef.current.raf1 = requestAnimationFrame(() => {
      modeTimersRef.current.raf1 = null;
      modeTimersRef.current.raf2 = requestAnimationFrame(() => {
        modeTimersRef.current.raf2 = null;
        setMode(m);
        modeTimersRef.current.switchTimer = setTimeout(() => {
          modeTimersRef.current.switchTimer = null;
          setSwitching(false);
        }, 280);
      });
    });
  };
  pickModeRef.current = pickMode;

  // D8: upgrade the loading copy if the first frame is slow to arrive.
  useEffect(() => {
    if (!loading) {
      setSlow(false);
      return;
    }
    const id = setTimeout(() => setSlow(true), 3000);
    return () => clearTimeout(id);
  }, [loading]);

  // Fetch the host terminal's appearance once so the pane matches it (global, not per-pane).
  useEffect(() => {
    let alive = true;
    client.theme().then(t => { if (alive && t) setTheme(t); }).catch(() => {});
    return () => { alive = false; };
  }, [client]);

  // Load remembered global font size and terminal layout once; persist on change.
  useEffect(() => {
    let alive = true;
    Promise.all([
      AsyncStorage.getItem(SESSION_FONT_KEY),
      AsyncStorage.getItem(LEGACY_FONT_KEY),
      AsyncStorage.getItem(TERMINAL_LAYOUT_KEY),
    ]).then(([value, legacy, layoutValue]) => {
      if (alive) {
        setFontSize(restoreSessionFont(value, legacy));
        if (layoutValue !== null) setTerminalLayout(restoreTerminalLayout(layoutValue));
        setFontReady(true);
      }
    }).catch(() => { if (alive) setFontReady(true); });
    return () => { alive = false; };
  }, []);
  useEffect(() => { if (fontReady) AsyncStorage.setItem(SESSION_FONT_KEY, String(fontSize)).catch(() => {}); }, [fontReady, fontSize]);
  const changeTerminalLayout = useCallback((next: TerminalLayout) => {
    setTerminalLayout(next);
    AsyncStorage.setItem(TERMINAL_LAYOUT_KEY, next).catch(() => {});
  }, []);
  const smaller = () => setFontSize(n => adjustSessionFont(n, -1));
  const bigger = () => setFontSize(n => adjustSessionFont(n, 1));

  const captureGeneration = useRef(0);
  const paneRead = useRef<ReturnType<typeof createReadTask> | null>(null);
  const loadPane = useCallback(() => paneRead.current?.run(), []);

  // Late safety polls for a redraw slower than the server's post-send settle (the
  // snapshot below already covers the common case in ONE round-trip). The base 1.5s
  // poll keeps running regardless.
  const bumpPane = useCallback(() => {
    [300, 750].forEach(d => {
      const id = setTimeout(() => {
        bumpTimersRef.current.delete(id);
        loadPane();
      }, d);
      bumpTimersRef.current.add(id);
    });
  }, [loadPane]);

  // sendPane = type into the pane. /api/send now returns the post-send screen, so
  // we render the echo straight from its response — one round-trip instead of two
  // (the big win over a remote tunnel). Late bumps catch a slow TUI redraw.
  const sendPane = useCallback(
    (payload: SendPayload) => {
      if (historyReadOnlyRef.current) return;
      // Attach a client idempotency token the FIRST time. A Retry re-sends this SAME
      // payload object (send_id preserved), so an ambiguous network failure — where the
      // send may have landed on the Mac but the response never came back — can be retried
      // without double-sending: the server no-ops a send_id that already landed.
      const p: SendPayload = payload.send_id ? payload : {...payload, send_id: newSendId()};
      if (!recovery.begin(p)) return;
      if (p.text) {
        setCommandReceipts(prev =>
          prev.some(item => item.status === 'done') ? prev.filter(item => item.status !== 'done') : prev,
        );
        const echo = echoAttempts.current.get(p.send_id!) ?? beginChatEcho(p.send_id!, p.text, latestTurns.current);
        echoAttempts.current.set(echo.id, echo);
        if (echoAttempts.current.size > 16) echoAttempts.current.delete(echoAttempts.current.keys().next().value!);
        if (!paneBeforeSend.current.has(p.send_id!)) {
          paneBeforeSend.current.set(p.send_id!, latestPaneText.current);
          if (paneBeforeSend.current.size > 16) paneBeforeSend.current.delete(paneBeforeSend.current.keys().next().value!);
        }
        pendingEcho.current = chatEchoRecorded(echo, latestTurns.current) ? null : echo;
        setPendingPrompt(pendingEcho.current?.text ?? ''); setPendingDelivered(false); setPendingDelivery(undefined);
      }
      const clearEcho = () => {
        if (pendingEcho.current?.id !== p.send_id) return;
        pendingEcho.current = null; setPendingPrompt('');
      };
      setBusyHint(null);
      const attempt = ++sendAttempt.current;
      // sendResult keeps the server's own refusal, which is what lets the bar say
      // WHICH refusal it was. The old `send` returned null for all of them.
      const lane = paneRead.current;
      const generation = captureGeneration.current;
      const isActiveAttempt = () =>
        recovery.isCurrent() && !!lane?.isActive() && paneRead.current === lane &&
        (attempt === sendAttempt.current || pendingEcho.current?.id === p.send_id);
      const settleAccepted = (
        delivery?: SendDelivery,
        snap?: {text?: string; cols?: number; cursor?: {x: number; up: number; visible: boolean}} | null,
        commandMeta?: {command: string; output?: string},
      ) => {
        recovery.accept(p);
        if (commandMeta?.command) {
          if (pendingEcho.current?.id === p.send_id) {
            pendingEcho.current = null;
            setPendingPrompt('');
            setPendingDelivered(false);
            setPendingDelivery(undefined);
          }
          const resolvedCmd = commandMeta.command;
          const beforeText = (p.send_id && paneBeforeSend.current.get(p.send_id)) ?? '';
          const output =
            commandMeta.output ||
            (beforeText && snap?.text ? extractPaneCommandOutput(beforeText, snap.text, resolvedCmd) : '');
          const interactive = isInteractiveCommand({kind: 'tui', slash: resolvedCmd});
          const now = Date.now();
          const entry: ChatCommandReceipt = {
            id: p.send_id ?? newSendId(),
            command: resolvedCmd,
            output,
            status: 'done',
            at: now,
            completedAt: now,
            interactive,
            priorPersisted: countPersistedCommandTurns(turnsRef.current, resolvedCmd),
            priorTailTurnKey: chatLoadedRef.current ? tailConversationalTurnKey(turnsRef.current) : undefined,
          };
          setCommandReceipts(prev => [...prev.filter(item => item.status !== 'done').slice(-19), entry]);
          if (interactive) {
            setChatLiveOpen(true);
            setOpenLiveSeq(s => s + 1);
          }
          receiptRefresh.current();
        } else if (pendingEcho.current?.id === p.send_id) {
          noteChatEchoReceipt(pendingEcho.current!, delivery);
          setPendingDelivered(true); setPendingDelivery(delivery); receiptRefresh.current();
          const note = busyNote(live.status, lang === 'zh');
          // A late receipt cannot resurrect a notice after transcript confirmation
          // or replace feedback for a newer submission/control key.
          if (attempt === sendAttempt.current && note) setBusyHint({id: p.send_id!, text: note});
        }
        // A late receipt can settle its message after a newer control key, but
        // its older capture must not invalidate or replace the current screen.
        if (attempt !== sendAttempt.current || generation !== captureGeneration.current) return;
        // Retire a capture started before this accepted send.
        lane?.invalidate();
        if (snap?.text) {
          setText(prev => (prev === snap.text ? prev : snap.text!));
          if (snap.cols) setPaneCols(snap.cols);
          if (snap.cursor) setCursor(snap.cursor);
        }
      };
      const recordOrVerifyUnconfirmed = (reason: string, status?: number, code?: Parameters<typeof recovery.record>[3]) => {
        if (classifySendFailure(reason, status, code) === 'unconfirmed' && p.send_id && typeof client.sendStatus === 'function') {
          if (attempt === sendAttempt.current) {
            setBusyHint({id: p.send_id, text: lang === 'zh' ? '正在核对是否送达…' : 'Checking delivery…'});
          }
          verifySendStatus(client, agent.pane_id, p.send_id, isActiveAttempt).then(res => {
            if (!isActiveAttempt()) return;
            setBusyHint(prev => (prev?.id === p.send_id ? null : prev));
            if (res.confirmed) {
              settleAccepted(res.delivery);
              bumpPane();
              return;
            }
            if (!recovery.record(p, reason, status, code)) return;
            clearEcho();
          });
          return;
        }
        if (!recovery.record(p, reason, status, code)) return;
        clearEcho();
      };
      client
        .sendResult(agent.pane_id, p)
        .then(r => {
          if (!isActiveAttempt()) return;
          if (!r.ok) {
            // KEEP the text: a silently dropped message is the one failure the user
            // can't recover from without retyping.
            recordOrVerifyUnconfirmed(r.reason, r.status, r.code);
            // Authority failures restore through the same scoped append-only lane.
            return;
          }
          settleAccepted(
            r.delivery,
            r.pane,
            r.command ? {command: r.command, output: r.output} : undefined,
          );
        })
        .catch(() => {
          if (!isActiveAttempt()) return;
          recordOrVerifyUnconfirmed(
            lang === 'zh'
              ? '发送结果未确认，请先查看对话。'
              : 'Send status unknown. Check the conversation before retrying.',
            undefined,
            'outcome-unconfirmed',
          );
        })
        .finally(bumpPane);
    },
    [client, agent.pane_id, bumpPane, live.status, lang, recovery],
  );

  const onLoadCommands = useCallback(
    () => client.paneCommands(agent.pane_id),
    [client, agent.pane_id],
  );

  const [commandReceipts, setCommandReceipts] = useState<ChatCommandReceipt[]>([]);
  const [openLiveSeq, setOpenLiveSeq] = useState(0);
  const textRef = useRef(text);
  textRef.current = text;
  const commandMountedRef = useRef(true);
  const chatIdentityRef = useRef(chatIdentity);
  chatIdentityRef.current = chatIdentity;
  useEffect(() => {
    commandMountedRef.current = true;
    return () => {
      commandMountedRef.current = false;
    };
  }, []);
  const cmdScopeKey = `${client.base}|${agent.pane_id}`;
  useEffect(() => {
    setCommandReceipts([]);
  }, [cmdScopeKey, chatIdentity]);

  useEffect(() => {
    if (!chatLoaded || commandReceipts.length === 0) return;
    const tailKey = tailConversationalTurnKey(turns);
    if (commandReceipts.some(r => r.priorTailTurnKey === undefined)) {
      setCommandReceipts(prev =>
        prev.map(r => (r.priorTailTurnKey === undefined ? {...r, priorTailTurnKey: tailKey} : r)),
      );
      return;
    }
    const conversational = turns.filter(t => t.kind !== 'command');
    const now = Date.now();
    if (commandReceipts.some(r => isDoneReceiptRetired(r, conversational, now))) {
      setCommandReceipts(prev => prev.filter(r => !isDoneReceiptRetired(r, conversational, now)));
    }
  }, [chatLoaded, turns, commandReceipts]);

  useEffect(() => {
    let nextExpiry = Infinity;
    for (const item of commandReceipts) {
      if (item.status === 'done' && !item.pinned && typeof item.completedAt === 'number') {
        const exp = item.completedAt + COMMAND_RECEIPT_DONE_TTL_MS;
        if (exp < nextExpiry) nextExpiry = exp;
      }
    }
    if (!Number.isFinite(nextExpiry)) return;
    const delay = Math.max(0, nextExpiry - Date.now());
    const timer = setTimeout(() => {
      const cutoff = Date.now();
      setCommandReceipts(prev =>
        prev.filter(
          item =>
            !(
              item.status === 'done' &&
              !item.pinned &&
              typeof item.completedAt === 'number' &&
              cutoff - item.completedAt >= COMMAND_RECEIPT_DONE_TTL_MS
            ),
        ),
      );
    }, delay);
    return () => clearTimeout(timer);
  }, [commandReceipts]);

  const onDismissCommandReceipt = useCallback((receiptId: string) => {
    setCommandReceipts(prev => prev.filter(item => item.id !== receiptId));
  }, []);

  const onPinCommandReceipt = useCallback((receiptId: string, pinned: boolean) => {
    setCommandReceipts(prev =>
      prev.map(item => (item.id === receiptId ? {...item, pinned} : item)),
    );
  }, []);

  const onRunCommand = useCallback(
    async (payload: CommandPayload) => {
      if (historyReadOnlyRef.current) return;
      const activeIdentity = chatIdentity;
      const isSkill = payload.kind === 'skill';
      const sendId = payload.send_id ?? newSendId();
      const requestPayload = payload.send_id ? payload : {...payload, send_id: sendId};
      const cmdLabel = !isSkill ? formatCommandDisplay(requestPayload) : '';
      const interactive = !isSkill && isInteractiveCommand(requestPayload);
      const beforeText = textRef.current;
      const fallbackPayload: SendPayload = {
        text: requestPayload.prompt || requestPayload.slash || requestPayload.action || '',
        enter: true,
        send_id: sendId,
      };
      if (!isSkill && cmdLabel) {
        const entry: ChatCommandReceipt = {
          id: sendId,
          command: cmdLabel,
          status: 'running',
          at: Date.now(),
          interactive,
          priorPersisted: countPersistedCommandTurns(turnsRef.current, cmdLabel),
          priorTailTurnKey: chatLoadedRef.current ? tailConversationalTurnKey(turnsRef.current) : undefined,
        };
        setCommandReceipts(prev => [...prev.filter(item => item.status !== 'done').slice(-19), entry]);
      }
      let r: Awaited<ReturnType<typeof client.runCommandResult>>;
      try {
        r = await client.runCommandResult(agent.pane_id, requestPayload);
      } catch {
        if (!commandMountedRef.current || chatIdentityRef.current !== activeIdentity) return undefined;
        const reason = lang === 'zh'
          ? '命令执行结果未确认，请先查看对话。'
          : 'Command status unknown. Check the conversation before retrying.';
        if (!isSkill && cmdLabel) {
          setCommandReceipts(prev =>
            prev.map(item => (item.id === sendId ? {...item, status: 'failed', error: reason} : item)),
          );
        }
        recovery.record(fallbackPayload, reason, undefined, 'outcome-unconfirmed');
        return {ok: false as const, status: 0, reason, code: 'outcome-unconfirmed' as const};
      }
      if (!commandMountedRef.current || chatIdentityRef.current !== activeIdentity) return r;
      if (!r.ok) {
        if (!isSkill && cmdLabel) {
          setCommandReceipts(prev =>
            prev.map(item => (item.id === sendId ? {...item, status: 'failed', error: r.reason} : item)),
          );
        }
        recovery.record(fallbackPayload, r.reason, r.status, r.code);
        return r;
      }
      const snap = r.pane;
      if (snap?.text) {
        setText(prev => (prev === snap.text ? prev : snap.text));
        if (snap.cols) setPaneCols(snap.cols);
        if (snap.cursor) setCursor(snap.cursor);
      }
      if (!isSkill && cmdLabel) {
        const resolvedCmd = r.command || cmdLabel;
        const output = r.output
          || (!r.command && beforeText ? extractPaneCommandOutput(beforeText, snap?.text || '', resolvedCmd) : '');
        const settledAt = Date.now();
        setCommandReceipts(prev =>
          prev.map(item =>
            item.id === sendId
              ? {...item, command: resolvedCmd, output, status: 'done', completedAt: settledAt}
              : item,
          ),
        );
        if (interactive) {
          setChatLiveOpen(true);
          setOpenLiveSeq(s => s + 1);
        }
      }
      receiptRefresh.current();
      bumpPane();
      return r;
    },
    [client, agent.pane_id, chatIdentity, bumpPane, recovery, lang],
  );

  const [chatLiveOpen, setChatLiveOpen] = useState(false);
  const [chatLiveFull, setChatLiveFull] = useState(false);
  const needPanePoll = mode === 'terminal' || duoDualActive || (seenChat && (live.status === 'working' || chatLiveOpen));

  useEffect(() => {
    setCaptureIdentity(undefined);
  }, [client, agent.pane_id, paneReadIdentity]);

  useEffect(() => {
    if (!focused) {
      paneRead.current = null;
      return;
    }
    const task = createReadTask(signal => client.pane(agent.pane_id, signal), r => {
      // Skip the update when the screen is unchanged so a re-render doesn't
      // clobber an in-progress text selection (React bails on an equal value).
      setText(prev => (prev === (r.text || '') ? prev : r.text || ''));
      setPaneCols(r.cols);
      // Same for the cursor: r.cursor is a fresh object every poll, so setting
      // it unconditionally re-rendered the terminal every 1.5s and wiped any
      // active selection. Keep the previous object when the values are equal.
      setCursor(prev => {
        const c = r.cursor;
        if (prev === c) return prev;
        if (prev && c && prev.x === c.x && prev.up === c.up && prev.visible === c.visible) return prev;
        return c;
      });
      setCaptureIdentity(paneReadIdentity); setPaneFailure(undefined);
    }, {onError: error => {
      const reason = paneReadProblem(error);
      if (reason) {
        setPaneFailure({scope: paneReadIdentity, reason});
        captureGeneration.current++;
        setCaptureIdentity(undefined);
        setText('');
        setCursor(undefined);
        setPaneCols(undefined);
      }
    }, onSettled: () => setLoading(false)});
    paneRead.current = task;
    if (AppState.currentState !== 'background' && AppState.currentState !== 'inactive') {
      task.run();
    }
    return () => {task.dispose(); if (paneRead.current === task) paneRead.current = null;};
  }, [client, agent.pane_id, paneReadIdentity, focused]);

  // Continuous 1.5s pane capture is only needed when the terminal or live tail is visible
  // or the pane is actively working. Keeping it paused in idle Chat avoids waking JS and
  // the hidden terminal subtree when nothing can change.
  useEffect(() => {
    if (!focused || !needPanePoll) return;
    let active = AppState.currentState !== 'background' && AppState.currentState !== 'inactive';
    const pull = () => {
      if (active) paneRead.current?.run();
    };
    const sub = AppState.addEventListener('change', state => {
      const next = state === 'active';
      if (next === active) return;
      active = next;
      if (active) pull();
      else paneRead.current?.invalidate();
    });
    pull();
    const timer = setInterval(pull, 1500);
    return () => {
      clearInterval(timer);
      sub.remove();
      paneRead.current?.invalidate();
    };
  }, [focused, needPanePoll, client, agent.pane_id, paneReadIdentity]);

  // The composer's callbacks keep their identity across renders, so the memoized
  // Composer skips the re-render every terminal refresh causes (see ComposerKey). They
  // read the latest sendPane through a ref rather than depending on it.
  const sendRef = useRef(sendPane);
  sendRef.current = sendPane;
  const onComposerSend = useCallback((p: SendPayload) => {
    sendRef.current(p);
  }, []);
  const onLoadKeys = useCallback((version?: number, boot?: string) => client.inputCapabilities(agent.pane_id, version, boot), [client, agent.pane_id]);
  const onSendKey = useCallback(async (p: SendPayload) => {
    const lane = paneRead.current;
    const generation = captureGeneration.current;
    const attempt = ++sendAttempt.current;
    const r = await client.sendResult(agent.pane_id, p);
    if (generation === captureGeneration.current && attempt === sendAttempt.current && r.ok && r.pane && lane?.isActive() && paneRead.current === lane) {
      lane.invalidate();
      if (typeof r.pane.text === 'string') setText(r.pane.text);
      if (r.pane.cols) setPaneCols(r.pane.cols);
      if (r.pane.cursor) setCursor(r.pane.cursor);
    }
    if (r.ok) interactionRefresh.current();
    return r;
  }, [client, agent.pane_id]);
  const onComposerUpload = useCallback(
    (uri: string, name: string, type: string, onProgress?: (fraction: number) => void) => client.upload(uri, name, type, onProgress, agent.pane_id),
    [client, agent.pane_id],
  );

  const inputEnabled = !isNative && !(mode === 'chat' && historyReadOnly) && (!isGuest || inputPanes.includes(agent.pane_id));
  const interaction = usePaneInteraction(client, agent.pane_id, focused && !isNative && live.status === 'waiting', answeredAt);
  const refreshInteraction = interaction.refresh;
  const interactionRefresh = useRef(refreshInteraction); interactionRefresh.current = refreshInteraction;
  const keyControl = useTerminalKeys(isNative ? undefined : `${client.base}|${agent.pane_id}`, inputEnabled, onLoadKeys, onSendKey);
  const showQuestionBanner = !fullscreen && !isNative && !!keyControl.cap?.actions.length;
  const questionInset = showQuestionBanner ? questionBannerH : 0;
  useEffect(() => { if (focused) refreshInteraction(); }, [mode, refreshInteraction, focused]);

  // Fetch the transcript on mount + when the status flips or a prompt is sent (a turn
  // likely completed) — AND on a slow poll for as long as the chat is on screen.
  //
  // The status flip used to be the only trigger, which fails exactly when it matters:
  // a pane whose status is itself frozen can never flip, so on 2026-08-18 a reader sat
  // in front of five-hour-old history on a pane that had been working the whole time
  // (the binding that fed it had gone stale — see paneidentity.go). A view that can
  // only refresh when something else notices a change is not refreshing.
  //
  // The poll is cheap by construction: the request is conditional on the ETag the last
  // response carried, so an unchanged conversation costs a 304 with no body. `turns` is
  // never cleared, so a background refetch swaps in fresh history without flashing the
  // spinner — and a mode switch is instant.
  const [reload, setReload] = useState<{identity: typeof chatIdentity; busy: boolean; attempted: boolean}>({identity: chatIdentity, busy: false, attempted: false});
  const retrying = reload.identity === chatIdentity && reload.busy;
  const retryFailed = reload.identity === chatIdentity && reload.attempted && !reload.busy && chatFailed;
  const receiptRefresh = useRef<() => void>(() => {});
  const etagRef = useRef<string | undefined>(undefined);
  const etagIdentity = useRef(chatIdentity);
  if (etagIdentity.current !== chatIdentity) {etagIdentity.current = chatIdentity; etagRef.current = undefined;}
  useEffect(() => {setChatRecord({identity: chatIdentity, turns: [], dropped: 0, loaded: false}); setTraceOpen(false); setDiffOpen(false);}, [chatIdentity]);
  // The latest loader and when it last ran, for the Codex refresh below.
  const loadTurnsRef = useRef<() => void>(() => {});
  const retryTurnsRef = useRef<() => void>(() => {});
  const turnsAtRef = useRef(0);
  const pollTranscript = mode === 'chat' || traceOpen;
  useEffect(() => {
    if (!focused) {
      loadTurnsRef.current = () => {};
      receiptRefresh.current = () => {};
      retryTurnsRef.current = () => {};
      return;
    }
    const task = createReadTask(
      signal => {
        turnsAtRef.current = Date.now();
        return client.transcript(agent.pane_id, etagRef.current, 0, signal, true, true);
      }, ({turns: ts, dropped, reset, etag, unchanged, readOnlyHistory}) => {
        if (etagIdentity.current !== chatIdentity) return;
        etagRef.current = etag;
        setChatRecord(previous => {
          if (unchanged && previous.identity === chatIdentity) {
            if (
              previous.loaded &&
              !previous.failed &&
              !previous.associationFailed &&
              previous.readOnlyHistory === readOnlyHistory
            ) {
              return previous;
            }
            return {...previous, loaded: true, failed: false, associationFailed: false, readOnlyHistory};
          }
          return {identity: chatIdentity, turns: ts, dropped, reset, loaded: true, readOnlyHistory};
        });
      }, {onError: error => {
        if (etagIdentity.current !== chatIdentity) return;
        const retryBinding = error instanceof ConversationReadError && error.status === 503;
        const association = error instanceof ConversationReadError && error.association;
        if (association) etagRef.current = undefined;
        if (isAuthError(error)) {
          etagRef.current = undefined;
          setTraceOpen(false); setDiffOpen(false);
          setChatRecord({identity: chatIdentity, turns: [], dropped: 0, loaded: true, failed: true, associationFailed: association});
        } else setChatRecord(previous => previous.identity === chatIdentity ? {...previous, loaded: true, failed: true, retryBinding, associationFailed: association} : {identity: chatIdentity, turns: [], dropped: 0, loaded: true, failed: true, retryBinding, associationFailed: association});
      }, onSettled: () => setReload(prev => prev.identity === chatIdentity ? {...prev, busy: false} : prev)},
    );
    // A page refusal may have retired the hook's snapshot while this parent
    // still has its ETag. Explicit Retry must fetch a body, even for quiet chat.
    loadTurnsRef.current = task.run;
    receiptRefresh.current = () => {task.invalidate(); etagRef.current = undefined; task.run();};
    retryTurnsRef.current = () => {setReload({identity: chatIdentity, busy: true, attempted: true}); task.invalidate(); etagRef.current = undefined; task.run();};
    if (pollTranscript) return startReadPolling(task, live.status === 'working' ? CHAT_ACTIVE_POLL_MS : CHAT_IDLE_POLL_MS);
    if (AppState.currentState !== 'background' && AppState.currentState !== 'inactive') task.run();
    return task.dispose;
  }, [client, agent.pane_id, chatIdentity, live.status, pendingPrompt, pollTranscript, focused]);

  // Parse only the compact tail while Live View is collapsed so opening paints frame 1
  // immediately with zero parse stall, then hydrate the full scrollback via transition.
  useEffect(() => {
    if (!chatLiveOpen) {
      setChatLiveFull(false);
      return;
    }
    const id = requestAnimationFrame(() => {
      React.startTransition(() => setChatLiveFull(true));
    });
    return () => cancelAnimationFrame(id);
  }, [chatLiveOpen]);
  const chatLineCache = useRef(makeLineCache());
  const hasLiveOutput = useMemo(
    () => captureIdentity === paneReadIdentity && hasPaneOutput(text),
    [text, captureIdentity, paneReadIdentity],
  );
  const needChatLines = seenChat && (mode === 'chat' || duoDualActive) && captureIdentity === paneReadIdentity && (live.status === 'working' || chatLiveOpen);
  const chatLineLimit = chatLiveOpen && chatLiveFull ? MOBILE_SCROLLBACK_LINES : LIVE_INITIAL_TAIL_LINES;
  const lines: AnsiLine[] = useMemo(
    () => (needChatLines ? parsePaneTextCached(text, chatLineCache.current, {}, chatLineLimit) : NO_LINES),
    [needChatLines, text, chatLineLimit],
  );

  useEffect(() => {
    if (duoDualActive) {
      setSeenChat(true);
      setSeenTerm(true);
    }
  }, [duoDualActive]);

  // Memoize the two HEAVY views by their real data deps so a mode switch (which
  // changes only `mode`/`switching`, not these deps) reuses the SAME element refs
  // → React skips reconciling their trees entirely → the switch is instant. Without
  // this, every setState (the switch itself AND each 1.5s poll) re-ran both render
  // trees in JS even when nothing changed — that was the "停顿 on unchanging content".
  // Memoize native-driven Animated interpolations so idle re-renders do not recreate
  // AnimatedInterpolation nodes on every parent update (RN 0.86 native animated graph).
  const chatControlsShift = useMemo(
    () => collapse.interpolate({inputRange: [0, 1], outputRange: [0, -chromeH]}),
    [collapse, chromeH],
  );
  const chatEl = useMemo(
    () => (
      <ChatView liveSource={paneReadIdentity} liveBindingPending={liveBindingPending} liveProblem={liveProblem} readOnlyHistory={historyReadOnly} client={isGuest ? undefined : client} agent={live} lines={lines} hasLiveOutput={hasLiveOutput} onLiveOpenChange={setChatLiveOpen} status={live.status} fontSize={fontSize} pal={pal} lang={lang} turns={turns} droppedTurns={droppedTurns} sessionReset={sessionReset} workingSince={live.since} loading={!chatLoaded} failed={chatFailed} associationFailed={chatAssociationFailed} onOpenTerminal={isNative ? undefined : () => pickModeRef.current('terminal')} onRetry={() => retryTurnsRef.current()} onRetryTurn={inputEnabled && !isNative ? () => sendPane({text: lang === 'zh' ? '继续' : 'continue', enter: true}) : undefined} pendingPrompt={visiblePendingPrompt} pendingEcho={pendingEcho.current ?? undefined} retrying={retrying} retryFailed={retryFailed} pendingDelivered={pendingDelivered} pendingDelivery={pendingDelivery} fontPref={fontPref} onLiveEdge={chatEdge} topPad={chromeH + questionInset} controlsTop={fullscreen ? insets.top : chromeH + questionInset} controlsShift={fullscreen ? undefined : chatControlsShift} maxWidth={isWide && !duoDualActive ? READING_WIDTH : undefined} jumpTarget={chatJumpTarget} commandReceipts={commandReceipts} onDismissCommandReceipt={onDismissCommandReceipt} onPinCommandReceipt={onPinCommandReceipt} openLiveSeq={openLiveSeq} />
    ),
    [client, isGuest, isNative, live, liveProblem, liveBindingPending, paneReadIdentity, lines, hasLiveOutput, fontSize, pal, lang, turns, droppedTurns, sessionReset, chatLoaded, chatFailed, chatAssociationFailed, historyReadOnly, inputEnabled, sendPane, visiblePendingPrompt, retrying, retryFailed, pendingDelivered, pendingDelivery, fontPref, chatEdge, chromeH, questionInset, duoDualActive, fullscreen, insets.top, isWide, chatControlsShift, chatJumpTarget, commandReceipts, onDismissCommandReceipt, onPinCommandReceipt, openLiveSeq],
  );
  // Codex pins the prompt of the turn on screen to the top row, cut to the pane's width
  // (ui/codexPinned). When that row is recognised, the full prompt from the conversation
  // log takes a bar at the bottom of the chrome and the cut row leaves the terminal;
  // anything unrecognised renders exactly as captured. Not in full screen: the chrome, and
  // the bar, are gone.
  //
  // Only prompts Codex has received: a send still on its way is not what it is working on,
  // and naming it would be naming the wrong task.
  const prompts = useMemo(() => turns.map(t => t.prompt), [turns]);
  const pinned = useMemo(
    () => (fullscreen ? null : splitCodexPinned(text, live.agent, prompts, paneCols)),
    [fullscreen, text, live.agent, prompts, paneCols],
  );
  // The row is on screen but no prompt explains it: Codex went straight on to the next turn
  // without a status change to refetch on, or wrote that prompt to its log after the last
  // fetch. The terminal does not poll the log, so ask for it here — at most once per
  // CODEX_PIN_REFRESH_MS, and only while such a row is showing. The request is conditional
  // on the last ETag, so an unchanged log costs a 304.
  const unmatchedCut = focused && mode === 'terminal' && !fullscreen && !pinned && hasCodexCutRow(text, live.agent, paneCols);
  useEffect(() => {
    if (!unmatchedCut) return;
    const tick = () => {
      if (AppState.currentState === 'background' || AppState.currentState === 'inactive') return;
      if (Date.now() - turnsAtRef.current >= CODEX_PIN_REFRESH_MS) loadTurnsRef.current();
    };
    tick();
    // Checked each second, so a fetch that just ran (a status flip, a send) is not repeated.
    const id = setInterval(tick, 1000);
    return () => clearInterval(id);
  }, [unmatchedCut]);
  const [pinH, setPinH] = useState(0);
  const onPinHeight = useCallback((h: number) => setPinH(prev => (prev === h ? prev : h)), []);
  const termText = pinned ? pinned.text : text;
  const termTopPad = chromeH + questionInset + (pinned ? pinH : 0);
  // The chrome slides out by its whole height, the bar included while it is showing.
  const chromeSlide = chromeH + (pinned && mode === 'terminal' ? pinH : 0);
  const questionDockTranslateY = useMemo(
    () => collapse.interpolate({inputRange: [0, 1], outputRange: [chromeSlide, 0]}),
    [collapse, chromeSlide],
  );
  const chromeOpacity = useMemo(
    () => collapse.interpolate({inputRange: [0, 1], outputRange: [1, 0]}),
    [collapse],
  );
  const chromeTranslateY = useMemo(
    () => collapse.interpolate({inputRange: [0, 1], outputRange: [0, -chromeSlide]}),
    [collapse, chromeSlide],
  );
  const termEl = useMemo(
    () => <NativeTerm text={termText} paneCols={paneCols} layout={terminalLayout} onSelectionChange={setTerminalSelection} fontSize={fontSize} cursor={cursor} theme={theme} fontPref={fontPref} lang={lang} onLiveEdge={termEdge} topPad={termTopPad} />,
    [termText, paneCols, terminalLayout, fontSize, cursor, theme, fontPref, lang, termEdge, termTopPad],
  );

  // Load the sibling panes in this pane's session, refreshed on a slow cadence
  // (siblings change on a human timescale). Demo mode has no server → skip.
  useEffect(() => {
    if (demo || !focused) return;
    return startReadPolling(
      createReadTask(
        signal => client.panes(signal),
        rows => {
          const next = rows.filter(r => r.session === live.session && r.pane_id !== live.pane_id);
          setNeighbors(prev => (sameJSON(prev, next) ? prev : next));
        },
      ),
      5000,
    );
  }, [client, demo, live.session, live.pane_id, focused]);

  // Full-screen TERMINAL keeps the top safe-area inset (the exit pill must clear
  // the notch), but the inset strip must be painted the TERMINAL's dark, not the
  // app theme — in light mode pal.bg drew a light band above the always-dark pane
  // (the recurring hardcoded-dark-surface trap, in backdrop form). Chat is themed
  // like the page, so its full-screen backdrop stays pal.bg.
  useEffect(() => {
    onFullscreenChange?.(fullscreen);
  }, [fullscreen, onFullscreenChange]);

  useEffect(() => {
    onDuoWorkbenchChange?.(duoDualActive);
    return () => { onDuoWorkbenchChange?.(false); };
  }, [duoDualActive, onDuoWorkbenchChange]);

  const backdrop = fullscreen && mode === 'terminal' ? theme?.background || TERM_BG : pal.bg;
  const dockWide = isWide && mode === 'chat' && !duoDualActive && !duoTabletopActive;

  const termPaneContent = (
    <>
      {termEl}
      {/* D8: pane-loading feedback (until the first frame arrives) */}
      {loading && !text && (
        <View style={styles.loadingOverlay}>
          <BrandLoader
            size={40}
            // This overlay sits ON the terminal, which is ALWAYS dark (#17171a),
            // regardless of the app's light/dark theme. So it must use FIXED
            // on-dark colors — NOT pal.fg/pal.fg2, which are near-black in light
            // mode and made "Still connecting…" invisible on the dark terminal
            // (the recurring dark-surface trap). Do not swap these back to pal.*.
            neutral={TERM_LOADER_MARK}
            label={
              slow
                ? lang === 'zh' ? '仍在连接…网络较慢' : 'Still connecting… slow network'
                : lang === 'zh' ? '正在拉取屏幕…' : 'Loading screen…'
            }
            labelColor={TERM_LOADER_LABEL}
          />
        </View>
      )}
    </>
  );

  const mainStackEl = (
      <View style={styles.stack}>
        {/* body: Chat (glance) + Terminal (raw TUI). Both stay mounted once visited so
            switching is an instant compositor toggle. On unfolded flat-landscape iPhone Duo,
            DuoDualPaneView displays both side-by-side across the physical center crease. */}
        <View style={styles.body}>
      {duoDualActive ? (
        <DuoDualPaneView
          posture={posture}
          pal={pal}
          lang={lang}
          badgeTop={chromeH + questionInset}
          primary={chatEl}
          secondary={<View style={styles.safe} testID={TestIds.detail.pane}>{termPaneContent}</View>}
        />
      ) : (
        <>
      {seenChat && (
        <View
          style={[styles.layer, mode === 'chat' ? styles.layerOn : styles.layerOff]}
          pointerEvents={mode === 'chat' ? 'auto' : 'none'}>
          {chatEl}
        </View>
      )}
      {seenTerm && (
      /* pane screen (colored) — native RN <Text> renderer (selectable, no keyboard) */
      <View
        style={[styles.layer, mode === 'terminal' ? styles.layerOn : styles.layerOff]}
        pointerEvents={mode === 'terminal' ? 'auto' : 'none'}
        testID={TestIds.detail.pane}>
        {termPaneContent}
      </View>
      )}
        </>
      )}
      {/* mode-switch loader — only the FIRST mount of a mode is slow (subsequent
          switches are an instant opacity toggle), so it covers just that. */}
      {switching && (
        <View style={[styles.loadingOverlay, {backgroundColor: pal.bg, zIndex: 5}]} pointerEvents="none">
          <BrandLoader size={40} neutral={pal.fg2} />
        </View>
      )}
      {/* full-screen exit pill — at body level so it floats over EITHER mode (the
          top chrome is hidden in full-screen; this is the way back). */}
      {fullscreen && (
        <View pointerEvents="box-none" style={[styles.fsBar, mode === 'chat' && styles.fsChatBar, {top: insets.top}]}>
          {/* An ICON, not a labelled pill. The pill was the width of its sentence and sat
              a long way down the screen, which is a lot of chrome to carry for a control
              you use once. Four arrows pulling inward say the same thing wordlessly, and
              the words stay in the accessibility label where a screen reader still gets
              them. The brand cyan is the whole point of the colour: it has to be findable
              against a full screen of terminal output. */}
          <SessionToolsMenu presentation="direct" pal={mode === 'chat' ? pal : paletteFor('dark')} lang={lang}
            onTrace={!isPlainPane && !isNative ? () => {Keyboard.dismiss(); setTraceOpen(true);} : undefined}
            onDiff={!isNative && !!live.pane_id ? () => {Keyboard.dismiss(); setDiffOpen(true);} : undefined} />
          <FsBtn
            bare
            pal={mode === 'chat' ? pal : undefined}
            label={lang === 'zh' ? '退出全屏' : 'Exit full screen'}
            onPress={() => setFullscreen(false)}
            testID={TestIds.detail.fsExit}
          />
        </View>
      )}
        </View>
      {showQuestionBanner && <Animated.View testID="session-question-dock"
        onLayout={e => { const height = e.nativeEvent.layout.height; setQuestionBannerH(h => Math.abs(h - height) > 1 ? height : h); }}
        style={[styles.questionDock, {transform: [{translateY: questionDockTranslateY}]}]}>
        <SessionQuestionBanner control={keyControl} enabled={inputEnabled} pal={pal} lang={lang}
          onOpen={action => {
            if (action.id === 'codex.view-question') {
              Keyboard.dismiss();
              pickMode('terminal', false);
            }
          }} />
      </Animated.View>}
      {!fullscreen && (
        <Animated.View
          pointerEvents={keyboardVisible ? 'none' : 'box-none'}
          accessibilityElementsHidden={keyboardVisible}
          importantForAccessibility={keyboardVisible ? 'no-hide-descendants' : 'auto'}
          style={[
            styles.chrome,
            {
              // Opaque, because it FLOATS: the terminal scrolls underneath it, and without
              // its own ground the title and the controls read on top of scrollback.
              backgroundColor: pal.bg,
              opacity: chromeOpacity,
              transform: [{translateY: chromeTranslateY}],
            },
          ]}>
      {/* header: back · badge · title/sub. Auto-collapses to reclaim space while you
          browse history/scrollback; reveals on flicking back to the live tail. */}
      {!fullscreen && (
        <View
          onLayout={e => {
            // Measure ONCE at natural height (collapse starts at 0=shown). Never
            // re-measure — a layout during collapse would clobber it with a shrunken
            // value and the header would only re-expand partway.
            const h = e.nativeEvent.layout.height;
            if (headerH === 0 && h > 0) setHeaderH(h);
          }}
          style={[styles.header, {borderBottomColor: pal.divider}]}>
          {onShowSidebar && (
            <HoverPressable
              testID={TestIds.radar.showSidebar}
              accessibilityRole="button"
              accessibilityLabel={lang === 'zh' ? '显示侧栏' : 'Show sidebar'}
              hoverColor={pal.rowSelected}
              onPress={onShowSidebar}
              style={styles.sidebarBtn}>
              <SidebarIcon size={19} color={pal.fg2} />
            </HoverPressable>
          )}
          {onBack && (
            <TouchableOpacity
              testID={TestIds.detail.back}
              accessibilityRole="button"
              accessibilityLabel={lang === 'zh' ? '返回' : 'Back'}
              onPress={onBack}
              hitSlop={hit}
              style={styles.back}>
              <ChromeText allowFontScaling={false} style={[styles.backText, {color: pal.fg2}]}>‹</ChromeText>
            </TouchableOpacity>
          )}
          <View
            accessible
            accessibilityLabel={[live.agent, detailHeaderStatusText(live, lang)].filter(Boolean).join(', ')}
            style={styles.avatarWrap}>
            <AgentAvatar agent={live} size={26} radius={7} bg={pal.surface} fg={pal.fg2} border={pal.divider} />
            <View style={styles.headerBadge}>
              <StatusBadge status={live.status} size={15} errored={!!live.error} bg={!!live.bg} />
            </View>
          </View>
          {/* The title is 1-line for space; tap it to read the FULL task (and error)
              in an alert — the row/header stay compact but nothing is unreachable. */}
          <TouchableOpacity
            activeOpacity={0.6}
            accessibilityRole="button"
            accessibilityLabel={`${lang === 'zh' ? '查看完整标题' : 'Show full title'}, ${primary(live)}`}
            style={styles.headerText}
            onPress={() => {
              Alert.alert(live.agent || 'Agent', detailHeaderAlertBody(live), [{text: lang === 'zh' ? '关闭' : 'Close'}]);
            }}>
            <ChromeText style={[styles.title, {color: pal.fg}]} numberOfLines={1}>
              {primary(live)}
            </ChromeText>
            {/* The connection lives HERE now, as a dot in front of the line that already
                describes this pane. It used to own the left half of a band of its own —
                a whole row's height for a state that is green almost always. The word
                only appears when the state is abnormal, exactly as before (D9). */}
            <View style={styles.subRow}>
              {connDot !== null && <View style={[styles.liveDot, {backgroundColor: connDot}]} />}
              <ChromeText style={[styles.sub, {color: pal.fg3}]} numberOfLines={1}>
                {connWord}
                {detailHeaderSubtitle(live, lang, secondary(live, lang))}
              </ChromeText>
            </View>
          </TouchableOpacity>
          {!isGuest && !isNative && !!live.pane_id && (
            <TouchableOpacity
              testID={TestIds.detail.reviewToggle}
              accessibilityRole="button"
              accessibilityLabel={
                isFlagged
                  ? (lang === 'zh' ? '标为已看' : 'Mark as read')
                  : (lang === 'zh' ? '标为待回看' : 'Mark as unread')
              }
              accessibilityState={{selected: isFlagged}}
              onPress={toggleReviewFlag}
              hitSlop={hit}
              style={styles.sidebarBtn}>
              <BookmarkIcon size={18} color={isFlagged ? StatusColor.working : pal.fg2} filled={isFlagged} />
            </TouchableOpacity>
          )}
        </View>
      )}

      {/* Neighbor panes (tiered-pane-control): the other panes in this session —
          tap to open one (its live screen + input). Hidden when there are none or
          in full-screen. Auto-collapses on scroll-away (same `collapse` driver as
          the header) so it doesn't eat space while you read scrollback. */}
      {!fullscreen && onOpenPane && neighbors.length > 0 && (
          <ScrollView
            horizontal
            showsHorizontalScrollIndicator={false}
            onLayout={e => {
              const h = e.nativeEvent.layout.height;
              if (neighborH === 0 && h > 0) setNeighborH(h);
            }}
            style={[styles.neighborStrip, {borderBottomColor: pal.divider}]}
            contentContainerStyle={styles.neighborContent}>
            {neighbors.map(n => (
              <TouchableOpacity
                key={n.pane_id}
                onPress={() => onOpenPane(n)}
                style={[styles.neighborChip, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                {/* WHICH KIND, by the same token the radar uses: an agent pane wears its
                    own icon, a plain one the $_ monogram AgentAvatar falls back to. A ▸/›
                    pair said the same thing in two glyphs a reader has to learn. */}
                <AgentAvatar
                  agent={paneRowToAgent(n)}
                  size={16}
                  radius={4}
                  bg={pal.bg}
                  fg={pal.fg3}
                  border={pal.divider}
                />
                <Text style={[styles.neighborLabel, {color: pal.fg2}]} numberOfLines={1}>
                  {/* agentLabel, not `agent || command`: a Claude 2.x pane's command is
                      its VERSION string (#659) — join the live radar name first. A plain
                      pane gets a NAME rather than its command: three sibling shells all
                      read "bash", which is true and identifies nothing (api/types
                      paneLabel). */}
                  {n.tier === 'agent' ? agentLabel(n, agents.find(a => a.pane_id === n.pane_id)) : paneLabel(n)}
                </Text>
                <Text style={[styles.neighborLoc, {color: pal.fg3}]}>{n.pane_id}</Text>
              </TouchableOpacity>
            ))}
          </ScrollView>
      )}

      {/* controls: Chat/Terminal · display settings · full-screen
          Folds with the header, the neighbour strip and the segmented — the SAME driver,
          so one gesture folds all of the top chrome. It was the one band left out, which
          made the rule above ("一个手势,顶部 chrome 全部一起折") untrue on the screen:
          reading history gave back three bands and kept a fourth (2026-09-09 user report,
          measuring ~34pt of a ~180pt stack).
          Its height is counted in `chromeH` above, which is what keeps the fold/reveal
          arithmetic sound — the thresholds are derived from the height being switched, so
          a band that folds without being counted would reopen the oscillation that
          `liveEdge` exists to make impossible. */}
      {!fullscreen && (
        <View
          onLayout={e => {
            // Measure ONCE at natural height, like the other bands: a re-measure during
            // the fold would capture a shrunken value and shrink the threshold with it.
            const h = e.nativeEvent.layout.height;
            if (ctlH === 0 && h > 0) setCtlH(h);
          }}
          style={[styles.controls, {borderBottomColor: pal.divider}]}>
          {/* The segmented moved in here: two controls rows were one row of controls
              wearing two dividers. Chat/Terminal on the left at its natural width, the
              per-mode controls on the right (2026-09-09 — the top chrome was four bands,
              155pt, 21% of the usable screen).
              The DEMO chip stays on this row: it is a warning about the whole screen, and
              it must not be mistaken for this pane's own state. */}
          {isPlainPane ? (
            <View style={styles.live} />
          ) : (
            <View style={[styles.seg, styles.segInline, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <Seg
                label={lang === 'zh' ? '对话' : 'Chat'}
                active={mode === 'chat'}
                onPress={() => pickMode('chat')}
                testID={TestIds.detail.modeChat}
                pal={pal}
              />
              <Seg
                label={lang === 'zh' ? '终端' : 'Terminal'}
                active={mode === 'terminal'}
                onPress={() => pickMode('terminal')}
                testID={TestIds.detail.modeTerminal}
                pal={pal}
              />
            </View>
          )}
          {demo && !Debug.shotMode && (
            <View style={styles.live}>
              <View style={[styles.demoPill, {borderColor: StatusColor.working}]}>
                <Text style={[styles.demoPillText, {color: StatusColor.working}]} maxFontSizeMultiplier={CHROME_MAX_SCALE}>DEMO</Text>
              </View>
              <ChromeText style={[styles.ctlText, {color: pal.fg3}]} numberOfLines={1} maxFontSizeMultiplier={CHROME_MAX_SCALE}>
                {lang === 'zh' ? ' 样例数据' : ' sample data'}
              </ChromeText>
            </View>
          )}
          <View style={styles.ctlRight}>
            <DuoWorkbenchToggle
              posture={posture}
              active={duoDualActive}
              isPlainPane={isPlainPane}
              isNative={isNative}
              pal={pal}
              lang={lang}
              onToggle={toggleDuoDual}
            />
            <SessionToolsMenu pal={pal} lang={lang}
              onTrace={!isPlainPane && !isNative ? () => {Keyboard.dismiss(); setTraceOpen(true);} : undefined}
              onDiff={!isNative && !!live.pane_id ? () => {Keyboard.dismiss(); setDiffOpen(true);} : undefined} />
            {/* font size + full-screen both apply to either mode (consistent behavior). */}
            <SessionDisplayMenu pal={pal} lang={lang} mode={mode} layout={terminalLayout} onLayoutChange={changeTerminalLayout}
              selectionActive={mode === 'terminal' && terminalSelection} smaller={smaller} bigger={bigger} fontSize={fontSize}
              canShrink={fontSize > MIN_SESSION_FONT} canGrow={fontSize < MAX_SESSION_FONT} />
            <Ctl
              pal={pal}
              label="⛶"
              a11yLabel={lang === 'zh' ? '全屏' : 'Full screen'}
              glyph
              onPress={() => setFullscreen(true)}
              testID={TestIds.detail.fullscreen}
            />
          </View>
        </View>
      )}
      {!fullscreen && pinned && mode === 'terminal' && (
        <PinnedPrompt prompt={pinned.prompt} pal={pal} lang={lang} onHeight={onPinHeight} />
      )}

        </Animated.View>
      )}
      </View>
  );

  const bottomDockEl = (
      <View style={dockWide ? styles.dockColumn : undefined}>
      {isHQ && showRow(taskTally) && (
        <RunningRow tally={taskTally} lang={lang} restColor={pal.fg2} onOpen={() => setTasksOpen(true)} />
      )}

      {!isNative && live.status === 'waiting' && <SessionInteractionCard
        scope={`${client.base}|${agent.pane_id}`}
        snapshot={interaction.snapshot} loading={interaction.loading} failed={interaction.failed}
        enabled={inputEnabled} control={keyControl} pal={pal} lang={lang} onRetry={interaction.refresh}
        onReply={n => {
          if (!inputEnabled || keyControl.isBlocked() || Date.now() - answeredAt.current < 1500) return;
          interaction.answered();
          keyControl.digit(n);
        }}
      />}

      {/* input — types into the pane via POST /api/send (MOBILE §4). A guest may type
          only into a pane on the host's input allowlist; a view-only pane is read-only
          (the server would 403 the send anyway — this just makes it visible). */}
      {/* Brief terminal-delivery feedback; persistent recovery belongs to failures below. */}
      {!failedSend && !!busyHint && (
        <Text testID="send-busy-note" style={[styles.busyNote, {color: pal.fg3}]} numberOfLines={2}>
          {busyHint.text}
        </Text>
      )}
      {failure && failedSend && (
        <SendFailedBar
          text={failedSend.text ?? failedSend.key ?? ''}
          reason={failure.reason}
          status={failure.status}
          code={failure.code}
          retrying={failure.retrying}
          canEdit={!!failedSend.text}
          canRetry={!historyReadOnly}
          agentWorking={live.status === 'working'}
          pal={pal}
          lang={lang}
          onRetry={() => recovery.retry(failure, sendPane)}
          onBackToRadar={onBack}
          onPairAgain={navigation ? () => navigation.navigate('Servers') : undefined}
          onViewTerminal={!isNative && mode !== 'terminal' ? () => pickMode('terminal') : undefined}
          onDismiss={() => recovery.edit(failure)}
          onClear={() => recovery.clear(failure)}
        />
      )}
      {/* Full-screen = a READING mode (阅读空间最大化): only the content shows —
          the composer/key row (and the native read-only notice) hide with the rest
          of the chrome and return on exit. The ApprovalCard/SendFailedBar above are
          exceptional-state alerts, not chrome, so they still surface. */}
      {fullscreen ? null : isNative ? (
        <Text
          testID="native-read-only"
          style={{
            color: pal.fg3,
            fontSize: 12,
            textAlign: 'center',
            paddingTop: 10,
            paddingBottom: Math.max(10, insets.bottom),
          }}>
          {nativeReadOnlyNotice(live, lang)}
        </Text>
      ) : (
        <Composer
          pal={pal}
          lang={lang}
          demo={demo}
          key={draftKeyFor(client.base, live.pane_id || agent.pane_id)}
          draftKey={draftKeyFor(client.base, live.pane_id || agent.pane_id, live.session_id || live.observed_conversation?.session_id)}
          paneId={live.pane_id || agent.pane_id}
          historyScope={historyScope(live)}
          enabled={inputEnabled}
          draftOnly={mode === 'chat' && historyReadOnly}
          keyController={keyControl}
          showActions={false}
          returnSends={returnSends}
          restore={recovery.restore}
          onSend={onComposerSend}
          inputMode={mode === 'terminal' ? 'terminal' : 'chat'}
          onLoadCommands={onLoadCommands}
          onRunCommand={onRunCommand}
          keyTarget={`${client.base}|${agent.pane_id}`}
          onLoadKeys={onLoadKeys}
          onSendKey={onSendKey}
          onUpload={onComposerUpload}
        />
      )}
      </View>
  );

  return (
    <KeyboardAvoidingView
      testID={TestIds.detail.screen}
      style={[styles.safe, {backgroundColor: backdrop}]}>
      <StatusBar hidden={fullscreen} />
      <SafeAreaView style={styles.safe} edges={safeAreaEdges(fullscreen, isWide)}>
      {duoTabletopActive ? (
        <DuoTabletopLayout
          posture={posture}
          pal={pal}
          lang={lang}
          topContent={mainStackEl}
          bottomControls={bottomDockEl}
          inputEnabled={inputEnabled}
          keyEnabled={key => !keyControl.busy && !keyControl.uncertain &&
            (!keyControl.cap || !!keyControl.cap.legacy_events?.[key])}
          onSendQuickKey={keyControl.legacy}
        />
      ) : (
        <>
          {mainStackEl}
          {bottomDockEl}
        </>
      )}

      {/* "what did the agent change" — git diff of the pane's cwd */}
      <TasksSheet
        visible={tasksOpen}
        tasks={tasks}
        pal={pal}
        lang={lang}
        nowSec={Math.floor(Date.now() / 1000)}
        age={elapsed}
        onClose={() => setTasksOpen(false)}
        onOpenPane={pane => {
          // The sheet knows a pane id; the navigator wants the Agent row. Resolve it from
          // the roster already in hand rather than synthesising one, so the target screen
          // opens with the same data the radar would have given it.
          const found = agents.find(a => a.pane_id === pane);
          setTasksOpen(false);
          if (found) onOpenTaskPane?.(found);
        }}
      />

      <TraceModal
        visible={traceOpen && !isPlainPane && !isNative}
        agent={live}
        client={isGuest ? undefined : client}
        turns={turns}
        loading={!chatLoaded}
        failed={chatFailed}
        retrying={retrying}
        retryFailed={retryFailed}
        onRetry={() => retryTurnsRef.current()}
        dropped={droppedTurns}
        pal={pal}
        lang={lang}
        fontSize={fontSize}
        onClose={() => setTraceOpen(false)}
        onJumpToTurn={(target: TraceJumpTarget) => {
          setTraceOpen(false);
          if (modeRef.current !== 'chat') pickModeRef.current('chat');
          setChatJumpTarget({
            recordId: target.recordId,
            turnOrdinal: target.turnOrdinal,
            sourceIndex: target.sourceIndex,
            seq: ++jumpSeq.current,
          });
        }}
      />
      <DiffModal
        fontSize={fontSize}
        visible={diffOpen}
        paneId={agent.pane_id}
        client={client}
        pal={pal}
        lang={lang}
        onClose={() => setDiffOpen(false)}
      />
      </SafeAreaView>
    </KeyboardAvoidingView>
  );
}

// Seg — one segment of the 对话/终端 toggle (B1). Its label, like the control pills
// beside it, stops growing at CHROME_MAX_SCALE (see ui/textScale).
function Seg({
  label,
  active,
  onPress,
  testID,
  pal,
}: {
  label: string;
  active: boolean;
  onPress: () => void;
  testID: string;
  pal: any;
}) {
  return (
    <TouchableOpacity
      testID={testID}
      accessibilityLabel={label}
      accessibilityRole="button"
      accessibilityState={{selected: active}}
      onPress={onPress}
      activeOpacity={0.8}
      style={[styles.segBtn, active && {backgroundColor: pal.bg}]}>
      <ChromeText style={[styles.segText, {color: active ? pal.fg : pal.fg3}]} numberOfLines={1} maxFontSizeMultiplier={CHROME_MAX_SCALE}>
        {label}
      </ChromeText>
    </TouchableOpacity>
  );
}

function Ctl({
  pal,
  label,
  a11yLabel,
  onPress,
  testID,
  glyph,
}: {
  pal: any;
  label: string;
  a11yLabel?: string;
  onPress: () => void;
  testID?: string;
  glyph?: boolean;
}) {
  return (
    <TouchableOpacity
      testID={testID}
      accessibilityRole="button"
      accessibilityLabel={a11yLabel ?? label}
      hitSlop={hit}
      onPress={onPress}
      style={[styles.ctl, glyph && styles.ctlGlyphBtn, {borderColor: pal.divider}]}>
      <ChromeText
        style={[glyph ? styles.ctlGlyphText : styles.ctlText, {color: pal.fg2}]}
        numberOfLines={1}
        maxFontSizeMultiplier={CHROME_MAX_SCALE}>
        {label}
      </ChromeText>
    </TouchableOpacity>
  );
}

// FsBtn — a button in the floating full-screen control pill.
function FsBtn({label, onPress, testID, bare = false, pal}: {label: string; onPress: () => void; testID?: string; bare?: boolean; pal?: any}) {
  const themedBare = bare && pal ? {backgroundColor: pal.surface, borderColor: pal.divider, borderWidth: StyleSheet.hairlineWidth} : undefined;
  return (
    <TouchableOpacity
      testID={testID}
      accessibilityLabel={label}
      accessibilityRole="button"
      onPress={onPress}
      style={[styles.fsBtn, bare && styles.fsBareBtn, themedBare]}
      hitSlop={hit}>
      <ExitFullScreenIcon size={bare ? 20 : 15} color={FS_ACCENT} />
    </TouchableOpacity>
  );
}

const hit = {top: 10, bottom: 10, left: 10, right: 10};

// The brand cyan, fixed. This control floats over a full screen of terminal output, so it
// takes its colour from the brand rather than the palette — which in light mode would be
// near-black on a chip that is always dark, i.e. invisible.
const FS_ACCENT = BRAND;

const styles = StyleSheet.create({
  safe: {flex: 1},
  sidebarBtn: {width: 44, height: 44, borderRadius: 10, alignItems: 'center', justifyContent: 'center', marginRight: 2},
  dockColumn: {width: '100%', maxWidth: READING_WIDTH, alignSelf: 'center'},
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 12,
    paddingBottom: 6,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  back: {paddingRight: 6},
  backText: {fontSize: 28, fontWeight: '300', lineHeight: 28},
  avatarWrap: {marginHorizontal: 8, marginLeft: 4},
  headerBadge: {position: 'absolute', right: -3, bottom: -3},
  headerText: {flex: 1, minWidth: 0},
  title: {fontSize: 15, fontWeight: '700'},
  sub: {fontSize: 11.5, marginTop: 1, flexShrink: 1},
  subRow: {flexDirection: 'row', alignItems: 'center', gap: 5, marginTop: 1},
  // The segmented shares its row with the controls now, so it takes the space it needs
  // rather than the whole width: a two-way toggle at ~46% is still a pair of ~80pt
  // targets, and the row it used to have back is 40pt of terminal.
  segInline: {flexShrink: 0, minWidth: 150, maxWidth: 210, flexGrow: 1},
  controls: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 12,
    paddingVertical: 5,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  neighborStrip: {flexGrow: 0, borderBottomWidth: StyleSheet.hairlineWidth},
  neighborContent: {paddingHorizontal: 10, paddingVertical: 6, gap: 6},
  neighborChip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 7,
    paddingHorizontal: 8,
    paddingVertical: 4,
    maxWidth: 180,
  },
  neighborLabel: {fontSize: 11, flexShrink: 1},
  neighborLoc: {fontSize: 9, fontVariant: ['tabular-nums']},
  busyNote: {fontSize: 11.5, lineHeight: 16, paddingHorizontal: 14, paddingTop: 10, paddingBottom: 8},
  seg: {flexDirection: 'row', borderRadius: 9, borderWidth: StyleSheet.hairlineWidth, padding: 2},
  segBtn: {flex: 1, alignItems: 'center', paddingVertical: 5, borderRadius: 7},
  segText: {fontSize: 13, fontWeight: '600'},
  live: {flexDirection: 'row', alignItems: 'center', flexShrink: 1, minWidth: 0, marginRight: 8},
  liveDot: {width: 6, height: 6, borderRadius: 3, marginRight: 5},
  demoPill: {borderWidth: 1, borderRadius: 5, paddingHorizontal: 5, paddingVertical: 0},
  demoPillText: {fontSize: 9.5, fontWeight: '700', letterSpacing: 0.06},
  ctlRight: {flexDirection: 'row', alignItems: 'center'},
  ctl: {borderWidth: StyleSheet.hairlineWidth, borderRadius: 7, paddingHorizontal: 9, paddingVertical: 3, marginLeft: 7},
  ctlText: {fontSize: 11.5, fontWeight: '600'},
  // Fullscreen ⛶ is a glyph, not text — render it bigger + in a tighter box so it
  // doesn't look dwarfed next to the A−/A+ text buttons.
  ctlGlyphBtn: {paddingHorizontal: 6, paddingVertical: 1},
  ctlGlyphText: {fontSize: 18, fontWeight: '400', lineHeight: 20},
  // The stack is the whole scrolling region; the chrome floats inside it, clipped so a
  // folded band cannot take a tap from the top of the terminal.
  stack: {flex: 1, overflow: 'hidden'},
  questionDock: {position: 'absolute', top: 0, left: 0, right: 0, zIndex: 11},
  // zIndex is NOT optional here. The body's visible layer carries `zIndex: 1` (it is how
  // the two modes stack), and that was enough to paint the terminal OVER the chrome: the
  // bands were laid out at the right place the whole time — the e2e dump had the back
  // button at y=65 — and simply never appeared, which reads exactly like "it folded and
  // never came back" (2026-09-10).
  chrome: {position: 'absolute', top: 0, left: 0, right: 0, zIndex: 10},
  body: {flex: 1},
  // Stacked, always-laid-out mode layers (see the body comment). Toggling opacity/
  // zIndex never relayouts — that's what makes switching instant after first mount.
  layer: {position: 'absolute', top: 0, left: 0, right: 0, bottom: 0},
  layerOn: {opacity: 1, zIndex: 1},
  layerOff: {opacity: 0, zIndex: 0},
  loadingOverlay: {position: 'absolute', top: 0, left: 0, right: 0, bottom: 0, alignItems: 'center', justifyContent: 'center', gap: 10},
  // The way OUT of full screen sits on top of arbitrary terminal output, so it cannot
  // borrow contrast from what is behind it. It used to: a translucent fill let the
  // terminal's own text show through the chip and a hairline at 0.14 alpha barely drew
  // an edge, so the control read as part of the screen it was floating over. Now the
  // fill is OPAQUE, the edge is a real line, and a shadow lifts it off — the same chip
  // is legible over a dense wall of text and over an empty pane, in a dark terminal
  // theme or a light one.
  fsBar: {
    position: 'absolute', left: 10, zIndex: 10,
    flexDirection: 'row', alignItems: 'center', gap: 6,
    backgroundColor: 'transparent',
  },
  fsChatBar: {backgroundColor: 'transparent'},
  fsBareBtn: {width:48, height:48, borderRadius:24, backgroundColor:'#1C1C1F'},
  fsBtn: {width: 28, height: 28, alignItems: 'center', justifyContent: 'center'},
});
