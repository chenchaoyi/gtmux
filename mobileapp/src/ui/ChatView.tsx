import type {SendDelivery} from './sendReceipt';
import {MessageReceipt} from './MessageReceipt';
import {ReadingPaletteContext, useReadingPalette, readingColors} from './ReadingPalette';
import type {Palette} from './theme';
// ChatView — 对话模式 (B1 / mockup §10): a glance-friendly conversation view.
// It shows the REAL chat history (GET /api/transcript): each turn = your prompt,
// the agent's collapsed middle steps (tap to expand), and its final response.
// Below the history, a compact working row opens the current screen on demand.
// Switch to Terminal for the full raw TUI + scrollback.
//
// History comes from the agent's on-disk session log (parsed server-side by that
// agent's transcript reader), so it survives across the visible-screen window that
// `capture-pane` alone can't reconstruct. It's available once the pane has a
// resume record (the gtmux hooks capture the agent + session id).

import React, {useMemo, useState} from 'react';
import {Alert, Animated, Platform, ScrollView, StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import {AnsiLine} from './ansi';
import {chatInset, participantSize, replyInsets} from './chatLayout';
import {AgentAvatar} from './AgentAvatar';
import {MessageActions, ReplyActions} from './ReplyActions';
import {ParticipantProfileModal} from './ParticipantProfileModal';
import {ProfileTarget, turnIdentity} from './participantProfile';
import {isSystemWakePrompt, type GtmuxClient, type PaneReadProblem} from '../api/client';
import {CopyableText, CopyFeedbackContext} from './CopyableText';
import {TextSelectionContext} from './RangeText';
import Clipboard from '@react-native-clipboard/clipboard';
import {nativeDocumentPreview} from '../documents/nativePreview';
import {useAndroidTextSelection} from '../native/useTextSelection';
import {DocumentError, documentErrorMessage} from '../documents/references';
import {nativeWebPreview} from '../preview/nativeWebPreview';
import {WebPreviewError, webPreviewErrorMessage} from '../preview/localhostUrl';
import {JumpToBottom} from './JumpToBottom';
import {SenderAvatar} from './SenderAvatar';
import {TimeSeparator} from './TimeSeparator';
import {UserAvatar} from './UserAvatar';
import {MarkdownView} from './MarkdownView';
import {separatorLabels} from './time';
import {nativeFontFamily} from './term';
import {BrandLoader} from './BrandLoader';
import {ChromeText} from './ChromeText';
import {Chevron, CloseIcon} from './Icons';
import {DisclosureChevron} from './DisclosureChevron';
import {COLLAPSED_LIVE_ROW_HEIGHT, LiveProgress} from './LiveProgress';
import {segmentKey, stepsOpen} from './chatSteps';
import {ToolSteps} from './ToolSteps';
import {Agent, StatusName} from '../api/types';
import {TranscriptSegment, TranscriptTurn} from '../api/client';
import {statusLabel, Lang} from '../i18n';
import {StatusColor, ERRORED_COLOR, paletteFor} from './theme';
import {Act} from '../screens/hqActsModel';
import {ConsoleRow, placeActs} from './consoleActs';
import {TestIds} from '../constants/testIds';
import {CHAT_WINDOW, SessionReset, canLoadMore, earlierLabel, nextWindow, windowedTurns} from './chatWindow';
import {edgeDistance} from './liveEdge';
import {useChatHistory} from './useChatHistory';
import {ReadFeedback} from './ReadFeedback';
import {beginChatEcho, chatEchoRecord, type PendingChatEcho} from '../screens/pendingChatEcho';
import {type ChatCommandReceipt, visibleCommandReceipts} from './commandReceipt';

export interface ChatJumpTarget {
  recordId?: string;
  turnOrdinal?: number;
  sourceIndex?: number;
  seq: number;
}

interface Props {
  client?: GtmuxClient;
  agent: Agent;
  lines: AnsiLine[];
  status: StatusName;
  fontSize: number;
  pal: any;
  lang: Lang;
  // Transcript is fetched + cached by DetailScreen (survives mode switches), passed
  // in here so 终端→对话 shows instantly instead of re-fetching every mount.
  turns: TranscriptTurn[];
  // How many OLDER turns the server dropped to bound the payload — folded into the one
  // "earlier turns not shown" line so a truncated history is never passed off as whole.
  droppedTurns?: number;
  // Set when this session BEGAN by starting the conversation over (`/clear`, `/new`,
  // `gtmux hq --rotate`). Nothing is truncated then — the history simply restarts here,
  // and saying so is what keeps a cleared conversation from reading as a broken app.
  sessionReset?: SessionReset;
  // hq-console-history: the server knows a session before the oldest one shown; tapping
  // the seam asks for it. Absent on a surface with no chain (a worker's Detail).
  earlierAvailable?: boolean;
  onLoadEarlier?: () => void;
  // hq-work direction A: what gtmux recorded, drawn between the bubbles at the moment it
  // happened — the audit beside the claim it checks. `onOpenAct` follows a row's link
  // (the pane a dispatch went to, the knowledge entry a lesson wrote).
  acts?: Act[];
  /** The session's start (unix seconds), the floor for the acts shown; 0 when unknown. */
  actsSince?: number;
  onOpenAct?: (link: NonNullable<Act['link']>) => void;
  loading: boolean;
  failed?: boolean;
  associationFailed?: boolean;
  readOnlyHistory?: boolean;
  liveProblem?: PaneReadProblem;
  liveSource?: {generation: number};
  liveBindingPending?: boolean;
  onRetry?: () => void;
  onRetryTurn?: () => void;
  onOpenTerminal?: () => void;
  retrying?: boolean;
  retryFailed?: boolean;
  pendingEcho?: PendingChatEcho;
  /** Desktop reader: no terminal fallback or suggestion to type in this view. */
  readOnly?: boolean;
  // The just-sent prompt, echoed optimistically as a trailing bubble until the
  // transcript refetch catches up — so sending feels instant over the tunnel.
  pendingPrompt?: string;
  pendingDelivered?: boolean;
  pendingDelivery?: SendDelivery;
  // Font-family config (same value the terminal uses), so chat text matches the
  // terminal font — resolved via the shared nativeFontFamily().
  fontPref?: string;
  workingSince?: number;
  hasLiveOutput?: boolean;
  onLiveOpenChange?: (open: boolean) => void;
  onLiveEdge?: (gap: number) => void;
  /** The host installs a "move the offset by dy" function here — see NativeTerm's copy. */
  /** Constant top padding, the height of the host's floating chrome. */
  topPad?: number;
  /** Full-screen fixed controls clear the top safe area independently of content. */
  controlsTop?: number;
  /**
   * Out of full screen, the host's chrome floats over the top of this view and slides out
   * as you read. The collapse bar sits just under it (controlsTop = the chrome's height) and
   * moves with it by this offset, so the bar is never under the chrome nor left behind.
   */
  controlsShift?: Animated.AnimatedInterpolation<number>;
  /** A reading width on a wide canvas: the content column centres at this width while the
   * scroll view keeps the whole pane (MOBILE §5). */
  maxWidth?: number;
  /** Optional turn jump requested from Trace inspector. */
  jumpTarget?: ChatJumpTarget | null;
  /** In-session slash-command execution receipts rendered inline until persisted in transcript. */
  commandReceipts?: ChatCommandReceipt[];
  /** Dismisses one settled live command receipt by id. */
  onDismissCommandReceipt?: (id: string) => void;
  /** Pins or unpins a live command receipt while multi-line output is expanded so TTL pauses. */
  onPinCommandReceipt?: (id: string, pinned: boolean) => void;
  /** Incrementing token requesting ChatView to open its inline live terminal disclosure (e.g. for interactive TUI commands). */
  openLiveSeq?: number;
}

// Android range-selection tint; iOS Copy feedback is owned by CopyableText.
const SEL_COLOR = 'rgba(52,120,247,0.5)';
const hitSlop = {top: 8, bottom: 8, left: 12, right: 12};

function dotColor(status: StatusName): string {
  return status === 'waiting'
    ? StatusColor.waiting
    : status === 'working'
    ? StatusColor.working
    : status === 'idle'
    ? StatusColor.idle
    : StatusColor.running;
}

function agentForTurn(turn: TranscriptTurn, current: Agent): Agent {
  if (!turn.agent) return current; // transcripts from an older server
  const names: Record<string, string> = {claude: 'Claude Code', codex: 'Codex', kimi: 'Kimi Code', opencode: 'OpenCode', dsh: 'DeepSeek Harness'};
  const name = names[turn.agent.toLowerCase()] ?? turn.agent;
  return {...current, agent: name, icon: turn.agent};
}


// thinkingLabel says the agent is working AND for how long. The duration is the point:
// "working" alone can't distinguish a turn that's thinking from one that has hung, and
// only one of those is worth interrupting. Falls back to the bare state when we don't
// know when the turn started, rather than inventing an elapsed time.
export function thinkingLabel(since: number | undefined, nowSec: number, lang: Lang): string {
  const base = lang === 'zh' ? '正在思考' : 'Thinking';
  const el = elapsedText(since, nowSec);
  return el ? `${base}… ${el}` : `${base}…`;
}

// elapsedText is how long the turn has been running, or undefined when its start is not
// known (never a made-up duration).
export function elapsedText(since: number | undefined, nowSec: number): string | undefined {
  if (!since || since <= 0 || nowSec < since) return undefined;
  const s = nowSec - since;
  return s < 60 ? `${s}s` : s < 3600 ? `${Math.floor(s / 60)}m${s % 60}s` : `${Math.floor(s / 3600)}h${Math.floor((s % 3600) / 60)}m`;
}

export function backgroundTaskLabel(
  count: number | undefined,
  lang: Lang,
  items?: Agent['bg_items'],
): string {
  const n = count && count > 1 ? count : (items && items.length > 1 ? items.length : 1);
  const allSubagents = !!(items && items.length > 0 && items.every(i => i.kind === 'subagent'));
  if (allSubagents) {
    if (lang === 'zh') {
      return n > 1 ? `⧗ ${n} 个子代理并行运行中` : '⧗ 子代理运行中';
    }
    return n > 1 ? `⧗ ${n} subagents running` : '⧗ Subagent running';
  }
  if (lang === 'zh') {
    return n > 1 ? `⧗ ${n} 个后台任务运行中` : '⧗ 后台任务运行中';
  }
  return n > 1 ? `⧗ ${n} background tasks running` : '⧗ Background task running';
}

// Deduplicate server-observed TUI queued prompts (which may be truncated with `...`)
// against both the local optimistic pendingPrompt and the active trailing persisted turn
// so a just-dequeued prompt never renders twice while radar catches up.
export function visibleQueuedPrompts(
  queued: string[] | undefined,
  pendingPrompt?: string,
  activePersistedPrompt?: string,
): string[] {
  if (!queued || queued.length === 0) return [];
  const norm = (s: string) => s.replace(/\s+/g, ' ').replace(/(?:\.\.\.|…)+$/, '').trim();
  const seen = [pendingPrompt, activePersistedPrompt].map(s => (s ? norm(s) : '')).filter(Boolean);
  return queued.filter(item => {
    const qNorm = norm(item);
    if (!qNorm) return false;
    if (seen.length === 0) return true;
    return !seen.some(s => s.startsWith(qNorm) || qNorm.startsWith(s));
  });
}

export function ChatView({client, readOnly = false, agent, lines, status, fontSize, pal, lang, turns: recentTurns, droppedTurns = 0, sessionReset, earlierAvailable, onLoadEarlier, acts, actsSince = 0, onOpenAct, loading, failed = false, associationFailed = false, readOnlyHistory = false, liveProblem, liveSource, liveBindingPending = false, onRetry, onRetryTurn, onOpenTerminal, retrying = false, retryFailed = false, pendingEcho, pendingPrompt, pendingDelivered = false, pendingDelivery, fontPref, workingSince, hasLiveOutput, onLiveOpenChange, onLiveEdge, topPad = 0, controlsTop, controlsShift, maxWidth, jumpTarget, commandReceipts, onDismissCommandReceipt, onPinCommandReceipt, openLiveSeq}: Props) {
  const styles = useMemo(() => makeStyles(pal), [pal]);
  const {markdown: MD_COLORS, userMarkdown: USER_MD_COLORS} = useMemo(() => readingColors(pal), [pal]);
  const CHAT_FG = pal.fg, CHAT_FG_DIM = pal.fg2;
  // Radar timestamps and temporary status changes are observations, not a new reader.
  const conversationReadOnly = readOnly || readOnlyHistory;
  const chatScope = JSON.stringify([client?.base, agent.pane_id, agent.home_id, agent.session_id]);
  const liveScope = JSON.stringify([client?.base, agent.pane_id, agent.agent,
    liveSource ? liveSource.generation : [agent.observed_conversation?.home_id ?? agent.home_id,
      agent.observed_conversation?.session_id ?? agent.session_id]]);
  const [liveDisclosure, setLiveDisclosure] = useState({scope: liveScope, open: false});
  const liveOpen = liveDisclosure.scope === liveScope && liveDisclosure.open;
  React.useEffect(() => {setLiveDisclosure(prev => prev.scope === liveScope ? prev : {scope: liveScope, open: false});}, [liveScope]);
  const lastOpenLiveSeq = React.useRef(0);
  React.useEffect(() => {
    if (openLiveSeq && openLiveSeq !== lastOpenLiveSeq.current) {
      lastOpenLiveSeq.current = openLiveSeq;
      setLiveDisclosure({scope: liveScope, open: true});
    }
  }, [openLiveSeq, liveScope]);
  React.useEffect(() => {onLiveOpenChange?.(liveOpen);}, [liveOpen, onLiveOpenChange]);
  const liveSize = React.useRef<{scope: string; height?: number}>({scope: liveScope});
  if (liveSize.current.scope !== liveScope) liveSize.current = {scope: liveScope};
  const [viewportHeight, setViewportHeight] = useState<number>();
  const [viewportWidth, setViewportWidth] = useState<number>();
  const [highlightedTurn, setHighlightedTurn] = useState<string | null>(null);
  const turnOffsets = React.useRef<Record<string, number>>({});
  const pendingJumpKey = React.useRef<string | null>(null);
  const highlightTimer = React.useRef<ReturnType<typeof setTimeout> | null>(null);
  const [liveRowHeight, setLiveRowHeight] = useState(COLLAPSED_LIVE_ROW_HEIGHT);
  const [profileTarget, setProfileTarget] = useState<ProfileTarget | null>(null);
  const avatar = React.useCallback((content: React.ReactNode, target: ProfileTarget, placement?: 'incoming' | 'outgoing') => <TouchableOpacity testID="participant-avatar" accessibilityRole="button" accessibilityLabel={lang === 'zh' ? '查看参与者资料' : 'View participant profile'} style={[styles.avatarButton, !!placement && styles.messageAvatar]} onPress={() => setProfileTarget(target)}>{content}</TouchableOpacity>, [lang, styles]);
  const fontFamily = nativeFontFamily(fontPref, Platform.OS); // match the terminal font (shared resolver)
  const [expanded, setExpanded] = React.useState<Record<string, boolean>>({}); // per step-group
  const stepToggles = React.useRef<{scope: string; map: Map<string, () => void>}>({scope: chatScope, map: new Map()});
  if (stepToggles.current.scope !== chatScope) stepToggles.current = {scope: chatScope, map: new Map()};
  const stepToggleFor = React.useCallback((key: string) => {
    let fn = stepToggles.current.map.get(key);
    if (!fn) {
      fn = () => setExpanded(e => ({...e, [key]: !stepsOpen(e[key])}));
      stepToggles.current.map.set(key, fn);
    }
    return fn;
  }, []);
  const scrollRef = React.useRef<ScrollView>(null);
  const offRef = React.useRef(0);
  const contentHeight = React.useRef(0);
  const prependAnchor = React.useRef<{height: number; y: number} | undefined>(undefined);
  const historyOperation = React.useRef(0);
  const history = useChatHistory(client, agent, recentTurns, () => {prependAnchor.current = {height: contentHeight.current, y: offRef.current};});
  const turns = history.turns;
  // Keep the optimistic turn's React key when its source record first arrives.
  // This is a bounded presentation alias, never send/association authority.
  const echoRows = React.useRef<{scope: string; pending?: PendingChatEcho; aliases: Map<string, {key: string; prompt: string}>}>({scope: chatScope, aliases: new Map()});
  if (echoRows.current.scope !== chatScope) echoRows.current = {scope: chatScope, aliases: new Map()};
  const echoState = echoRows.current;
  if (pendingPrompt && (!echoState.pending || echoState.pending.text !== pendingPrompt || pendingEcho && echoState.pending.id !== pendingEcho.id)) {
    echoState.pending = pendingEcho ?? beginChatEcho(`local:${Date.now()}`, pendingPrompt, recentTurns);
  }
  let pendingKey: string | undefined;
  if (echoState.pending) {
    // The parent captured its occurrence baseline from this same recent window.
    // A newly loaded earlier page is display history, never evidence of a send.
    const index = chatEchoRecord(echoState.pending, recentTurns);
    if (index >= 0) {
      echoState.aliases.set(turnIdentity(recentTurns[index], index), {key: `echo:${echoState.pending.id}`, prompt: echoState.pending.text});
      while (echoState.aliases.size > 16) echoState.aliases.delete(echoState.aliases.keys().next().value!);
      echoState.pending = undefined;
    } else if (pendingPrompt) pendingKey = `echo:${echoState.pending.id}`;
    else echoState.pending = undefined;
  }
  const historyDropped = turns[0]?.turn_ordinal ? Math.max(0, turns[0].turn_ordinal - 1) : droppedTurns;
  const frames = React.useRef<Set<number>>(new Set());
  const busyTimer = React.useRef<ReturnType<typeof setTimeout> | null>(null);
  const scheduleFrame = (callback: () => void) => {
    const id = requestAnimationFrame(() => {
      frames.current.delete(id);
      callback();
    });
    frames.current.add(id);
  };
  React.useEffect(() => () => {
    for (const id of frames.current) cancelAnimationFrame(id);
    frames.current.clear();
    if (busyTimer.current !== null) clearTimeout(busyTimer.current);
    if (highlightTimer.current !== null) clearTimeout(highlightTimer.current);
  }, []);

  const selectedText = React.useRef(new Set<string>());
  const trackSelection = React.useCallback((id: string, active: boolean) => {
    if (active) selectedText.current.add(id); else selectedText.current.delete(id);
  }, []);
  useAndroidTextSelection(active => trackSelection('android-system-selection', active));
  const openFile = React.useCallback((reference: string, session: string) => {
    const zh = lang === 'zh';
    const showFailure = (error: unknown) => {
      const reason = error instanceof DocumentError ? error.reason : 'failed';
      Alert.alert(zh ? '文件预览' : 'File preview', documentErrorMessage(reason, zh), [
        {text: zh ? '复制路径' : 'Copy path', onPress: () => Clipboard.setString(reference)},
        {text: zh ? '关闭' : 'Close', style: 'cancel'},
      ]);
    };
    try {
      if (!client) throw new DocumentError('unsupported');
      nativeDocumentPreview.open({...client.documentRequest(reference, session, agent.home_id ?? '', lang), appearance: pal.bg === paletteFor('dark').bg ? 'dark' : 'light'}).catch(showFailure);
    } catch (error) { showFailure(error); }
  }, [lang, client, agent.home_id, pal.bg]);
  const openPreview = React.useCallback((url: string) => {
    const zh = lang === 'zh';
    const showFailure = (error: unknown) => {
      const reason = error instanceof WebPreviewError ? error.reason : 'failed';
      Alert.alert(zh ? '本地服务预览' : 'Local preview', webPreviewErrorMessage(reason, zh), [
        {text: zh ? '复制地址' : 'Copy URL', onPress: () => Clipboard.setString(url)},
        {text: zh ? '关闭' : 'Close', style: 'cancel'},
      ]);
    };
    try {
      if (!client) throw new WebPreviewError('forbidden');
      nativeWebPreview.open({...client.webPreviewRequest(url, lang), appearance: pal.bg === paletteFor('dark').bg ? 'dark' : 'light'}).catch(showFailure);
    } catch (error) { showFailure(error); }
  }, [lang, client, pal.bg]);

  // Show the jump-to-bottom FAB once you've scrolled up away from the live tail.
  const [atBottom, setAtBottom] = React.useState(true);
  // Following the live tail is the USER's intent, so only the user may withdraw it —
  // the same rule NativeTerm arrived at, and for the same reason. Deciding it from the
  // geometry alone ("is the tail within 60pt") breaks the moment the host reveals its
  // chrome: that costs ~117pt of viewport, which is more than the threshold, so a reader
  // sitting AT the tail was reclassified as away — the pin below stopped compensating
  // halfway through the reveal and the jump-to-bottom arrow appeared under a finger that
  // had never left the bottom.
  const stick = React.useRef(true);
  const dragging = React.useRef(false);
  // The last reported distance from the tail, so a re-publish (below) can repeat it.
  const gapRef = React.useRef(0);
  const onScroll = (e: any) => {
    const {contentOffset, contentSize, layoutMeasurement} = e.nativeEvent;
    offRef.current = contentOffset.y;
    const gap = contentSize.height - contentOffset.y - layoutMeasurement.height;
    // What the host's chrome hears is the distance from the nearer edge it belongs at —
    // the tail, or the padding band at the top (ui/liveEdge.edgeDistance). Following the
    // tail below still reads the tail alone.
    const edge = edgeDistance(gap, contentOffset.y, topPad);
    gapRef.current = edge;
    // Arriving at the tail always resumes following, whoever caused it; leaving it counts
    // only under a finger.
    if (gap < 60 && !hiddenAfter) stick.current = true;
    else if (dragging.current || hiddenAfter) stick.current = false;
    setAtBottom(stick.current);
    onLiveEdge?.(edge);
  };
  // When the VIEWPORT changes while we're at the tail — e.g. a host header collapsing
  // in/out above us shrinks/grows this ScrollView — re-pin to the bottom. Without this,
  // showing the header at the tail pushed the newest up, atBottom flipped false, the
  // header hid, the viewport grew back… an endless loop. Pinning keeps atBottom true so
  // the header stays put at the live tail.
  const onBodyLayout = () => {
    if (stick.current && !selectedText.current.size) scheduleFrame(() => { if (!selectedText.current.size) scrollRef.current?.scrollToEnd({animated: false}); });
  };
  // No `onLiveEdge(0)` here. Announcing arrival before arriving is a lie the host acts
  // on: it unfolds the chrome, and the fold's own scroll writes used to cancel the
  // animation below, so the arrow flashed the chrome and went nowhere (2026-09-10). The
  // scroll's own frames report the arrival.
  const jumpToBottom = () => {
    historyOperation.current++;
    prependAnchor.current = undefined;
    history.jumpToRecent();
    setHistoryEnd(undefined);
    setWindowSize(CHAT_WINDOW);
    scrollRef.current?.scrollToEnd({animated: true});
    stick.current = true;
    gapRef.current = 0;
    setAtBottom(true);
  };

  // Collapse/expand all agent replies — so you can scan prompts to find a turn, then
  // open just that one. `collapsedAll` is the default; `turnOpen[i]` overrides a
  // single turn while collapsed. This state lives in ChatView (kept mounted across
  // mode switches), so the collapse layout persists when you flip 终端↔对话.
  const [collapsedAll, setCollapsedAll] = React.useState(false);
  // Only the newest turns are MOUNTED. Rendering a long session whole is what killed the
  // app on switching to Chat — see chatWindow.ts for the measurements.
  const [windowSize, setWindowSize] = React.useState(CHAT_WINDOW);
  const [historyEnd, setHistoryEnd] = React.useState<{scope: string; id: string} | undefined>();
  React.useEffect(() => {historyOperation.current++; prependAnchor.current = undefined; setHistoryEnd(undefined); setWindowSize(CHAT_WINDOW);}, [client, chatScope, agent.agent]);
  const [turnOpen, setTurnOpen] = React.useState<Record<string, boolean>>({});
  // A very long USER prompt (e.g. a pasted context dump) is auto-collapsed to a few
  // lines with a tap-to-expand toggle, so it doesn't bury the conversation. A prompt
  // HQ sent is never collapsed.
  const [promptOpen, setPromptOpen] = React.useState<Record<string, boolean>>({});
  const togglePrompt = React.useCallback((i: string) => setPromptOpen(o => ({...o, [i]: !o[i]})), []);
  // collapse/expand-ALL re-renders every turn (expand rebuilds all markdown), which
  // blocks JS for a beat — show the branded loader over it (it animates natively, so
  // it stays smooth through the hitch). Defer the state change one frame so the
  // loader paints first, then hold it a perceptible minimum.
  const [busy, setBusy] = React.useState(false);
  const runBusy = (fn: () => void) => {
    setBusy(true);
    scheduleFrame(() =>
      scheduleFrame(() => {
        fn();
        if (busyTimer.current !== null) clearTimeout(busyTimer.current);
        busyTimer.current = setTimeout(() => {
          busyTimer.current = null;
          setBusy(false);
        }, 260);
      }),
    );
  };
  const collapseAll = () => runBusy(() => {
    setCollapsedAll(true);
    setTurnOpen({});
  });
  const expandAll = () => runBusy(() => {
    setCollapsedAll(false);
    setTurnOpen({});
  });
  const toggleTurn = React.useCallback((key: string, open: boolean) => setTurnOpen(o => ({...o, [key]: !open})), []);

  React.useEffect(() => {
    if (!jumpTarget || !turns.length) return;
    let targetIndex = -1;
    if (jumpTarget.recordId) {
      targetIndex = turns.findIndex(t => t.record_id === jumpTarget.recordId);
    }
    if (targetIndex < 0 && jumpTarget.turnOrdinal) {
      targetIndex = turns.findIndex(t => t.turn_ordinal === jumpTarget.turnOrdinal);
    }
    if (targetIndex < 0 && jumpTarget.sourceIndex !== undefined && jumpTarget.sourceIndex >= 0 && jumpTarget.sourceIndex < turns.length) {
      targetIndex = jumpTarget.sourceIndex;
    }
    if (targetIndex < 0) return;
    const sourceKey = turnIdentity(turns[targetIndex], targetIndex);
    const targetKey = echoState.aliases.get(sourceKey)?.key ?? sourceKey;
    stick.current = false;
    setAtBottom(false);
    setHistoryEnd(undefined);
    const neededWindow = turns.length - targetIndex;
    setWindowSize(current => Math.max(current, neededWindow));
    setTurnOpen(o => ({...o, [targetKey]: true}));
    setHighlightedTurn(targetKey);
    if (highlightTimer.current !== null) clearTimeout(highlightTimer.current);
    highlightTimer.current = setTimeout(() => {
      highlightTimer.current = null;
      setHighlightedTurn(null);
    }, 1800);
    const knownY = turnOffsets.current[targetKey];
    if (knownY !== undefined) {
      pendingJumpKey.current = null;
      scrollRef.current?.scrollTo({y: Math.max(0, knownY - Math.max(topPad, controlsTop ?? 0) - 12), animated: true});
    } else {
      pendingJumpKey.current = targetKey;
    }
  }, [jumpTarget, turns, echoState, topPad, controlsTop]);

  // Follow the newest turn — but ONLY if you were already at the tail.
  //
  // This used to scroll to the bottom on every new turn unconditionally, and to declare
  // itself at the bottom while doing it. Two things went wrong during a live conversation,
  // which is exactly when turns arrive: it yanked you out of the history you had scrolled
  // up to read, and it set `atBottom` behind the host's back — the host had folded its
  // chrome because you were away, this said you were not, and nothing told the host. The
  // two then disagreed until the next scroll frame flipped one of them. Following the tail
  // is for a reader who is AT the tail; for anyone else it is an interruption.
  React.useEffect(() => {
    if (!stick.current || selectedText.current.size) return;
    scheduleFrame(() => { if (!selectedText.current.size) scrollRef.current?.scrollToEnd({animated: false}); });
    gapRef.current = 0;
    onLiveEdge?.(0);
  }, [turns.length, onLiveEdge]);

  // Where the conversation BROKE — the first turn with a clock, a day change, or a gap
  // (chat-time-separator). Not once a minute: the label carries HH:MM, so the old
  // "show it when it changed" rule put a timestamp above nearly every turn, which marks
  // nothing for a reader scrolling back to find where they left off.
  const timeLabels = React.useMemo(
    () => separatorLabels(turns.map(t => t.time), lang),
    [turns, lang],
  );

  // The MOUNTED slice. `offset` maps a windowed index back to its real turn index, so
  // the per-turn state maps (turnOpen / promptOpen / timeLabels) stay correct.
  const savedEnd = historyEnd?.scope === chatScope ? turns.findIndex(t => t.record_id === historyEnd.id) : -1;
  const freezeAtEnd = savedEnd >= 0 && turns.length > windowSize && !stick.current;
  // Reading a full older window freezes its live edge rather than unmounting the
  // oldest visible record whenever new turns arrive. Jump to bottom resumes live.
  const visibleTurns = useMemo(
    () => (freezeAtEnd ? turns.slice(0, savedEnd + 1) : turns),
    [freezeAtEnd, savedEnd, turns],
  );
  const hiddenAfter = turns.length - visibleTurns.length;
  const {shown, hiddenHere} = useMemo(() => windowedTurns(visibleTurns, windowSize), [visibleTurns, windowSize]);
  const displayTurns: TranscriptTurn[] = useMemo(
    () => (pendingKey ? [...shown, {prompt: pendingPrompt!, response: ''}] : shown),
    [pendingKey, pendingPrompt, shown],
  );
  const offset = visibleTurns.length - shown.length;
  // The recorded acts, placed against the MOUNTED turns (an act older than the oldest
  // mounted turn waits with the history it belongs to).
  const placed = useMemo(() => placeActs(shown, acts ?? [], actsSince), [shown, acts, actsSince]);
  const [foldOpen, setFoldOpen] = useState<Record<string, boolean>>({});
  const actRows = React.useCallback((rows: ConsoleRow[]) =>
    rows.map((r, rowIdx) => {
      if (r.kind === 'act') return <ActLine key={`a${r.act.ts}-${r.act.kind}-${rowIdx}`} act={r.act} onOpen={onOpenAct} />;
      const k = `f${r.ts}${r.verb}-${rowIdx}`;
      if (foldOpen[k]) return r.acts.map((a, idx) => <ActLine key={`a${a.ts}-${a.kind}-${idx}`} act={a} onOpen={onOpenAct} />);
      return (
        <TouchableOpacity key={k} testID="chat-act-fold" onPress={() => setFoldOpen((o: Record<string, boolean>) => ({...o, [k]: true}))} activeOpacity={0.6} style={styles.actRow}>
          <Text style={styles.actTime}>{hhmmOf(r.ts)}</Text>
          <View style={[styles.actDot, {backgroundColor: CHAT_FG_DIM}]} />
          <Text style={styles.actVerb}>{r.verb}</Text>
          <Text style={styles.actDetail}>×{r.n} ›</Text>
        </TouchableOpacity>
      );
    }), [onOpenAct, foldOpen, styles, CHAT_FG_DIM]);
  const canPage = !history.loading && (canLoadMore(hiddenHere) || history.available);
  const earlier = !hiddenHere && history.available
    ? (history.loading ? (lang === 'zh' ? '正在载入更早的对话…' : 'Loading earlier turns…') : (lang === 'zh' ? `载入更早的对话${historyDropped ? `（还有 ${historyDropped} 轮）` : ''}` : `Load earlier turns${historyDropped ? ` (${historyDropped} more)` : ''}`))
    : earlierLabel(hiddenHere, historyDropped, lang === 'zh', sessionReset);

  const lineHeight = Math.round(fontSize * 1.4);
  const sub =
    status === 'waiting'
      ? lang === 'zh'
        ? (readOnlyHistory ? '请在终端处理' : readOnly ? '请在原客户端处理' : '等你回应，用下面的审批卡，或直接输入')
        : (readOnlyHistory ? 'Continue in Terminal' : readOnly ? 'Continue in the original client' : 'Waiting on you. Use the approval card below, or type')
      : status === 'working'
      ? lang === 'zh'
        ? '正在运行…'
        : 'Working…'
      : statusLabel(status, lang);

  const liveShown = useMemo(() => {
    let end = lines.length;
    while (end > 0 && lines[end - 1].every(span => !span.text.trim())) end--;
    return end === lines.length ? lines : lines.slice(0, end);
  }, [lines]);

  const inspectAvailable = !readOnly && !!agent.pane_id && agent.source !== 'native';
  const liveOverlay = inspectAvailable && liveOpen;
  // Share the first row with the floating fold button when the identity fits.
  // Narrow panes retain a separate row. Keep the live panel height independent.
  const floatingFold = controlsTop !== undefined && turns.length > 0;
  const shareFoldRow = floatingFold && (viewportWidth ?? 0) >= 320;
  const foldInset = floatingFold && !shareFoldRow ? 44 : 0;
  const liveHeightLimit = viewportHeight === undefined ? undefined
    : Math.max(0, viewportHeight - Math.max(topPad, controlsTop ?? 0) - (floatingFold ? 44 : 0) - LIVE_PANEL_INSET);
  const toggleLiveOverlay = React.useCallback(() => {
    const nextOpen = !liveOpen;
    setLiveDisclosure({scope: liveScope, open: nextOpen});
    // Notify the parent synchronously inside the press handler so React batches
    // disclosure open + live pane line parsing into one commit instead of two.
    onLiveOpenChange?.(nextOpen);
  }, [liveOpen, liveScope, onLiveOpenChange]);
  const openLiveOverlay = React.useCallback(() => {
    setLiveDisclosure({scope: liveScope, open: true});
    onLiveOpenChange?.(true);
  }, [liveScope, onLiveOpenChange]);
  const receiptExpiresAt = pendingEcho?.receiptExpiresAt;
  // Decouple Markdown/ToolSteps turn reconciliation from live pane updates and Live View
  // open/close state so toggling or polling live output never re-renders the chat history.
  const turnsTree = useMemo(() => (
    <>
      {displayTurns.map((t, w) => {
        const isPending = w === shown.length;
        const i = w + offset; // the turn's REAL index — per-turn state is keyed by it
        // each segment = one assistant message's text bubble + the tool steps that
        // ran after it; rendering them in order puts intermediate process BETWEEN
        // separate speech bubbles. Fall back to the joined response when no segments.
        const segs: TranscriptSegment[] = (t.segments?.length ? t.segments : t.response ? [{text: t.response}] : []).filter(segment => !!segment.text || !!segment.steps?.length);
        const firstText = segs.findIndex(s => !!s.text); // first reply bubble (preview + hasReply)
        const lastText = segs.reduce((last, seg, index) => seg.text ? index : last, -1);
        const hasReply = firstText !== -1;
        const sourceKey = turnIdentity(t, i);
        const alias = echoState.aliases.get(sourceKey);
        const turnKey = isPending ? pendingKey! : alias?.key ?? sourceKey;
        const displayedPrompt = alias?.prompt ?? t.prompt;
        const open = turnOpen[turnKey] ?? !collapsedAll; // collapsed turns hide the reply
        const toggleReply = () => toggleTurn(turnKey, open);
        // one-line reply preview, shown next to the toggle while collapsed so a
        // promptless turn is still locatable.
        const preview = !open && hasReply ? (segs[firstText].text || '').replace(/\s*\n+\s*/g, ' ').trim().slice(0, 140) : '';
        // The seam between two sessions: the turn that began a new one says so above
        // itself, so a stitched history never reads as one unbroken conversation. Only
        // BETWEEN two shown turns: at the top of the view the session-start line above
        // already says "this conversation starts at 11:17 (/clear)", and a seam under it
        // said the same thing again (seen 2026-09-16).
        const seam = t.session_break && w > 0
          ? (() => {
              const cmd = t.session_break!.kind === 'new' ? '/new' : '/clear';
              const at = t.session_break!.at ? new Date(t.session_break!.at * 1000) : null;
              const hm = at ? `${String(at.getHours()).padStart(2, '0')}:${String(at.getMinutes()).padStart(2, '0')}` : '';
              const previous = turns[i - 1]?.agent;
              if (previous && t.agent && previous !== t.agent) {
                const name = agentForTurn(t, agent).agent;
                return lang === 'zh' ? `— 切换为 ${name}${hm ? ' · ' + hm : ''} —` : `— switched to ${name}${hm ? ' · ' + hm : ''} —`;
              }
              return lang === 'zh' ? `— 新一段对话 · ${hm ? hm + ' ' : ''}${cmd} —` : `— new session · ${hm ? hm + ' ' : ''}${cmd} —`;
            })()
          : '';
        return (
          <View
            key={turnKey}
            testID={highlightedTurn === turnKey ? 'chat-turn-highlighted' : undefined}
            onLayout={event => {
              const y = event.nativeEvent.layout.y;
              turnOffsets.current[turnKey] = y;
              if (pendingJumpKey.current === turnKey) {
                pendingJumpKey.current = null;
                scrollRef.current?.scrollTo({y: Math.max(0, y - Math.max(topPad, controlsTop ?? 0) - 12), animated: true});
              }
            }}
            style={[styles.turn, highlightedTurn === turnKey && styles.turnHighlighted]}>
            {!isPending && actRows(placed.before[w])}
            {!!seam && (
              <View testID="chat-session-seam" style={styles.seamRow}>
                <Text style={styles.seamText}>{seam}</Text>
              </View>
            )}
            {!isPending && !!timeLabels[i] && <TimeSeparator label={timeLabels[i]} testID={TestIds.detail.timeSeparator} />}
            {!isPending && t.kind === 'command' ? (
              <CommandEventRow
                testID="chat-command-row"
                command={t.prompt}
                output={segs.map(seg => seg.text || '').filter(Boolean).join('\n') || t.response}
                status="done"
                fontFamily={fontFamily}
                pal={pal}
                lang={lang}
                styles={styles}
              />
            ) : (
            <>
            {!!t.prompt && (() => {
              if (!isPending && isSystemWakePrompt(t.prompt, t.from)) {
                const nLines = displayedPrompt.split('\n').length;
                const wakeLong = displayedPrompt.length > 220 || nLines > 3;
                const wakeCollapsed = wakeLong && !promptOpen[turnKey];
                return (
                  <View testID="chat-system-wake" style={styles.systemWakeCard}>
                    <View style={styles.systemWakeHead}>
                      <View style={styles.systemWakeDot} />
                      <Text style={styles.systemWakeBadge} numberOfLines={1}>
                        {lang === 'zh' ? 'gtmux · 系统唤醒' : 'gtmux · System wake'}
                      </Text>
                      {wakeLong && (
                        <TouchableOpacity
                          onPress={() => togglePrompt(turnKey)}
                          activeOpacity={0.7}
                          hitSlop={{top: 10, bottom: 10, left: 10, right: 10}}
                          style={styles.systemWakeToggle}>
                          <Text style={styles.systemWakeToggleText}>
                            {promptOpen[turnKey]
                              ? lang === 'zh' ? '收起' : 'Collapse'
                              : lang === 'zh' ? '展开' : 'Expand'}
                          </Text>
                        </TouchableOpacity>
                      )}
                    </View>
                    <CopyableText
                      lang={lang}
                      selectable
                      selectionColor={SEL_COLOR}
                      numberOfLines={wakeCollapsed ? 3 : undefined}
                      style={[styles.systemWakeText, {fontFamily, fontSize: Math.max(11, fontSize - 1.5), lineHeight: Math.max(16, lineHeight - 2)}]}>
                      {displayedPrompt}
                    </CopyableText>
                  </View>
                );
              }
              const nLines = displayedPrompt.split('\n').length;
              // HQ's messages are instructions the reader is here to read, never a pasted
              // dump: they are shown whole (2026-10-04, a 9-line HQ relay hid its ask
              // behind "…").
              const long = t.from?.kind !== 'hq' && (displayedPrompt.length > 600 || nLines > 12);
              const collapsed = long && !promptOpen[turnKey];
              return (
                <>
                  <View testID="chat-user-row" style={styles.userRow}>
                    <View testID="chat-user-bubble" style={[styles.userBubble, !collapsed && styles.markdownBubble, isPending && !pendingDelivered && styles.userBubblePending]}>
                      <View pointerEvents="none" testID="chat-outgoing-pointer" style={[styles.pointer, styles.outgoing]} />
                      {collapsed ? (
                        <CopyableText lang={lang} selectable selectionColor={SEL_COLOR} numberOfLines={8}
                          style={[styles.userText, {fontFamily, fontSize, lineHeight}]}>
                          {displayedPrompt}
                        </CopyableText>
                      ) : (
                        <MarkdownView openFile={ref => openFile(ref, t.session_id || agent.session_id || '')} openPreview={client ? openPreview : undefined} source={displayedPrompt} colors={USER_MD_COLORS} fontSize={fontSize}
                          fontFamily={fontFamily} lang={lang} selectable selectionColor={SEL_COLOR} />
                      )}
                    </View>
                    <View testID="chat-user-avatar" style={styles.userIdentity}>
                      {avatar(t.from ? <SenderAvatar from={t.from} size={26} /> : <UserAvatar size={26} />, t.from ? {kind: 'sender', agent, sender: t.from, turn: t} : {kind: 'human', agent}, 'outgoing')}
                      {isPending && <MessageReceipt key={pendingKey} delivery={pendingDelivery} delivered={pendingDelivered} expiresAt={receiptExpiresAt} zh={lang === 'zh'} />}
                    </View>
                  </View>
                  {/* Whose words these are. Only ever shown when it was NOT the reader,
                      so an ordinary conversation gains no chrome (who-sent-this-turn). */}
                  {!!t.from && (
                    <Text style={styles.sender} numberOfLines={1}>
                      {t.from.kind === 'hq'
                        ? lang === 'zh' ? 'HQ 发来的' : 'from HQ'
                        : lang === 'zh' ? `${t.from.label} 派来的` : `from ${t.from.label}`}
                    </Text>
                  )}
                  <MessageActions text={displayedPrompt} lang={lang} outgoing />
                  {long && (
                    <TouchableOpacity onPress={() => togglePrompt(turnKey)} activeOpacity={0.7} style={styles.userToggle}>
                      <DisclosureChevron open={!!promptOpen[turnKey]} prose color={pal.fg2} />
                      <Text style={styles.userToggleText}>
                        {promptOpen[turnKey]
                          ? lang === 'zh' ? '收起' : 'Collapse'
                          : lang === 'zh' ? `展开全部（${nLines} 行）` : `Show all (${nLines} lines)`}
                      </Text>
                    </TouchableOpacity>
                  )}
                </>
              );
            })()}

            {/* COLLAPSED: keep the agent avatar + a tappable preview bubble, so a
                collapsed turn still reads as a normal conversation row (just short). */}
            {hasReply && !open && (
              <View style={styles.agentRow}>
                {avatar(<AgentAvatar agent={agentForTurn(t, agent)} size={26} radius={7} bg={pal.surface} fg={pal.fg2} />, {kind: 'agent', agent: agentForTurn(t, agent), turn: t}, 'incoming')}
                <TouchableOpacity style={[styles.agentBubble, styles.collapsedBubble]} testID={TestIds.detail.collapsedReply} onPress={() => toggleTurn(turnKey, open)} activeOpacity={0.7} accessibilityRole="button" accessibilityLabel={lang === 'zh' ? '展开本轮' : 'Expand this reply'}>
                  <View pointerEvents="none" testID="chat-incoming-pointer" style={[styles.pointer, styles.incoming, styles.collapsedPointer]} />
                  <Text style={[styles.collapsedPreview, {fontFamily, fontSize: fontSize - 0.5}]} numberOfLines={2}>{preview}</Text>
                </TouchableOpacity>
              </View>
            )}

            {open &&
            segs.map((seg, k) => {
              const key = segmentKey(t, k, i); // by the TURN, not its position (chatSteps)
              return (
                <View key={k} style={styles.segBlock}>
                  {!!seg.text && (
                    <View style={styles.agentRow}>
                      {/* every agent bubble carries the avatar — a turn can split into
                          many bubbles across tool calls; one-per-turn left the
                          follow-ups looking orphaned. */}
                      {avatar(<AgentAvatar agent={agentForTurn(t, agent)} size={26} radius={7} bg={pal.surface} fg={pal.fg2} />, {kind: 'agent', agent: agentForTurn(t, agent), turn: t}, 'incoming')}
                      <View style={[styles.agentBubble, styles.markdownBubble]}>
                        <View pointerEvents="none" testID="chat-incoming-pointer" style={[styles.pointer, styles.incoming]} />
                        <MarkdownView openFile={ref => openFile(ref, t.session_id || agent.session_id || '')} openPreview={client ? openPreview : undefined} source={seg.text} colors={MD_COLORS} fontSize={fontSize} fontFamily={fontFamily} lang={lang} selectable selectionColor={SEL_COLOR} />
                      </View>
                    </View>
                  )}
                  {!!seg.text && <ReplyActions text={seg.text} lang={lang}
                    onToggle={k === lastText ? toggleReply : undefined} />}
                  {!!seg.steps?.length && (() => {
                    const stepsShown = stepsOpen(expanded[key]);
                    return (
                    <ToolSteps client={client} session={t.session_id || agent.session_id} home={agent.home_id} steps={seg.steps} open={stepsShown} lang={lang} fontSize={fontSize}
                      onToggle={stepToggleFor(key)} />
                    );
                  })()}
                </View>
              );
            })}

            {!open && hasReply && <ReplyActions text={segs[firstText].text!} lang={lang} open={false} onToggle={toggleReply} />}
            </>
            )}

          </View>
        );
      })}
      {actRows(placed.after)}
    </>
  ), [
    displayTurns, shown.length, offset, turns, echoState, pendingKey, pendingDelivered, pendingDelivery, receiptExpiresAt,
    turnOpen, collapsedAll, lang, toggleTurn, agent, styles, actRows, placed, timeLabels, promptOpen,
    fontFamily, fontSize, lineHeight, openFile, openPreview, USER_MD_COLORS, avatar, togglePrompt, pal,
    MD_COLORS, expanded, client, stepToggleFor, highlightedTurn, topPad, controlsTop,
  ]);

  const errorBanner = agent.error && !liveOverlay ? (
    <View testID="chat-error-card" accessibilityRole="alert" style={styles.errorCard}>
      <ChromeText style={styles.errorTitle}>
        {lang === 'zh' ? '⚠ 上一轮执行异常中断' : '⚠ Previous turn ended with an error'}
      </ChromeText>
      {!!agent.error_text && (
        <Text selectable style={[styles.errorDetail, {fontFamily}]}>
          {agent.error_text}
        </Text>
      )}
      {((!conversationReadOnly && onRetryTurn) || (onOpenTerminal && !readOnly)) && (
        <View style={styles.errorActions}>
          {!conversationReadOnly && onRetryTurn && (
            <TouchableOpacity
              testID="chat-error-retry"
              accessibilityRole="button"
              accessibilityLabel={lang === 'zh' ? '重试继续' : 'Retry'}
              onPress={onRetryTurn}
              activeOpacity={0.7}
              style={styles.errorBtnPrimary}>
              <ChromeText style={styles.errorBtnPrimaryText}>
                {lang === 'zh' ? '重试（继续）' : 'Retry'}
              </ChromeText>
            </TouchableOpacity>
          )}
          {onOpenTerminal && !readOnly && (
            <TouchableOpacity
              testID="chat-error-terminal"
              accessibilityRole="button"
              accessibilityLabel={lang === 'zh' ? '查看终端' : 'View Terminal'}
              onPress={onOpenTerminal}
              activeOpacity={0.7}
              style={styles.errorBtnSecondary}>
              <ChromeText style={styles.errorBtnSecondaryText}>
                {lang === 'zh' ? '查看终端' : 'View Terminal'}
              </ChromeText>
            </TouchableOpacity>
          )}
        </View>
      )}
    </View>
  ) : null;

  const bgItems = agent.bg && agent.bg_items && agent.bg_items.length > 0 ? agent.bg_items : undefined;
  const bgTitle = agent.bg ? backgroundTaskLabel(agent.bg_count, lang, bgItems) : '';
  const bgSpokenSummary = bgItems
    ? bgItems.map(it => (it.detail ? `${it.label} (${it.detail})` : it.label)).join(', ')
    : agent.bg_text;
  const bgBannerContent = agent.bg && (
    <>
      <View style={styles.bgHeader}>
        <ChromeText style={styles.bgTitle} numberOfLines={1}>{bgTitle}</ChromeText>
        {inspectAvailable && status !== 'working' && (
          <View style={styles.bgAction}>
            <ChromeText style={styles.bgActionText}>{lang === 'zh' ? '查看实时画面' : 'Live view'}</ChromeText>
            <Chevron open={false} size={13} color={readingColors(pal).link} />
          </View>
        )}
      </View>
      {bgItems ? (
        <View style={styles.bgItemList}>
          {bgItems.map((item, idx) => (
            <View key={`bg-item:${idx}:${item.label}`} testID="chat-bg-item" style={styles.bgItemRow}>
              <View style={styles.bgItemDot} />
              <View style={styles.bgItemTextWrap}>
                <Text style={styles.bgItemLabel} numberOfLines={1} ellipsizeMode="tail">
                  {item.label}
                </Text>
                {!!item.detail && (
                  <Text style={[styles.bgItemDetail, {fontFamily}]} numberOfLines={1} ellipsizeMode="tail">
                    {item.detail}
                  </Text>
                )}
              </View>
            </View>
          ))}
        </View>
      ) : !!agent.bg_text && (
        <Text style={[styles.bgDetail, {fontFamily}]} numberOfLines={2} ellipsizeMode="tail">
          {agent.bg_text}
        </Text>
      )}
    </>
  );
  const bgBanner = agent.bg && !liveOverlay ? (
    inspectAvailable ? (
      <TouchableOpacity
        testID={TestIds.detail.chatBackground}
        accessibilityRole="button"
        accessibilityLabel={[bgTitle, bgSpokenSummary, lang === 'zh' ? '展开实时画面' : 'Show live view'].filter(Boolean).join(', ')}
        onPress={toggleLiveOverlay}
        activeOpacity={0.7}
        style={styles.bgCard}>
        {bgBannerContent}
      </TouchableOpacity>
    ) : (
      <View
        testID={TestIds.detail.chatBackground}
        accessible
        accessibilityLabel={[bgTitle, bgSpokenSummary].filter(Boolean).join(', ')}
        style={styles.bgCard}>
        {bgBannerContent}
      </View>
    )
  ) : null;

  const visibleReceipts = useMemo(
    () => visibleCommandReceipts(commandReceipts, recentTurns),
    [commandReceipts, recentTurns],
  );
  const commandReceiptsList = visibleReceipts.length > 0 ? (
    <View testID="chat-command-receipts" style={styles.cmdList}>
      {visibleReceipts.map(receipt => (
        <CommandEventRow
          key={receipt.id}
          testID="chat-command-receipt"
          command={receipt.command}
          output={receipt.output}
          status={receipt.status}
          error={receipt.error}
          interactive={receipt.interactive}
          fontFamily={fontFamily}
          pal={pal}
          lang={lang}
          styles={styles}
          onOpenLive={inspectAvailable ? openLiveOverlay : undefined}
          onOpenTerminal={onOpenTerminal && !readOnly ? onOpenTerminal : undefined}
          onDismiss={onDismissCommandReceipt ? () => onDismissCommandReceipt(receipt.id) : undefined}
          onExpandedChange={onPinCommandReceipt ? isExpanded => onPinCommandReceipt(receipt.id, isExpanded) : undefined}
        />
      ))}
    </View>
  ) : null;

  const activePersistedPrompt = useMemo(() => {
    const last = turns.length > 0 ? turns[turns.length - 1] : undefined;
    if (!last || !last.prompt) return undefined;
    const hasReply = Boolean(
      (last.response && last.response.trim()) ||
        (last.segments && last.segments.some(s => s.text && s.text.trim())),
    );
    return !hasReply || status === 'working' ? last.prompt : undefined;
  }, [status, turns]);
  const queuedPrompts = useMemo(
    () => visibleQueuedPrompts(agent.queued_prompts, pendingKey ? pendingPrompt : undefined, activePersistedPrompt),
    [activePersistedPrompt, agent.queued_prompts, pendingKey, pendingPrompt],
  );
  const queuedBanner = queuedPrompts.length > 0 ? (
    <View testID="chat-queued-prompts" style={styles.queuedList}>
      {queuedPrompts.map((promptText, idx) => (
        <View key={`queued:${idx}:${promptText.slice(0, 24)}`} testID="chat-queued-prompt" style={styles.turn}>
          <View testID="chat-user-row" style={styles.userRow}>
            <View testID="chat-user-bubble" style={[styles.userBubble, styles.markdownBubble, styles.userBubblePending]}>
              <View pointerEvents="none" testID="chat-outgoing-pointer" style={[styles.pointer, styles.outgoing]} />
              <MarkdownView
                openFile={ref => openFile(ref, agent.session_id || '')}
                openPreview={client ? openPreview : undefined}
                source={promptText}
                colors={USER_MD_COLORS}
                fontSize={fontSize}
                fontFamily={fontFamily}
                lang={lang}
                selectable
                selectionColor={SEL_COLOR}
              />
            </View>
            <View testID="chat-user-avatar" style={styles.userIdentity}>
              {avatar(<UserAvatar size={26} />, {kind: 'human', agent}, 'outgoing')}
              <MessageReceipt delivery="queued" delivered zh={lang === 'zh'} />
            </View>
          </View>
          <MessageActions text={promptText} lang={lang} outgoing />
        </View>
      ))}
    </View>
  ) : null;

  const liveProgress = (status === 'working' || liveOverlay) && <LiveProgress key={liveScope}
    open={liveOverlay} onToggle={toggleLiveOverlay}
    heightLimit={liveHeightLimit} savedHeight={liveSize.current.height}
    onResize={height => {if (liveSize.current.scope === liveScope) liveSize.current.height = height;}}
    label={status !== 'working' ? (agent.bg ? bgTitle : statusLabel(status, lang)) : undefined}
    workingSince={workingSince}
    hasLiveOutput={hasLiveOutput ?? liveShown.length > 0}
    inspectAvailable={inspectAvailable} working={status === 'working'}
    sourceLabel={readOnlyHistory ? (lang === 'zh' ? `当前 pane ${agent.pane_id} · 历史对话关联待确认` : `Current pane ${agent.pane_id} · History association unconfirmed`) : undefined}
    problem={liveProblem} lines={liveShown} fontSize={fontSize} fontFamily={fontFamily} lang={lang} />;

  return (
    <ReadingPaletteContext.Provider value={pal}>
    <CopyFeedbackContext.Provider value>
    <TextSelectionContext.Provider value={trackSelection}>
    <View style={styles.root}>
      {/* FIXED one-tap collapse / expand-all bar (outside the scroll, so it's always
          reachable even after the chat auto-scrolls to the latest turn). */}
      {turns.length > 0 && (
        <Animated.View
          testID="chat-collapse-bar"
          pointerEvents="box-none"
          style={[
            styles.collapseBar,
            controlsTop !== undefined && [styles.collapseBarFloating, {top: controlsTop},
              maxWidth && viewportWidth && viewportWidth > maxWidth ? {right: (viewportWidth - maxWidth) / 2 + 14} : null],
            // Under the chrome (not in full screen) it rides the chrome's slide. It used to
            // stay in the flow at the top of the chat, under the chrome (%6, 2026-10-06).
            // Keep an identity transform when leaving the native animation. Fabric
            // must not receive transform:null while a synchronous native patch is held.
            {transform: [{translateY: controlsShift ?? 0}]},
          ]}>
          <TouchableOpacity testID={TestIds.detail.collapseAll} accessibilityRole="button" accessibilityLabel={collapsedAll ? (lang === 'zh' ? '展开全部' : 'Expand all') : (lang === 'zh' ? '折叠全部' : 'Collapse all')} onPress={collapsedAll ? expandAll : collapseAll} activeOpacity={0.7} hitSlop={hitSlop} style={styles.globalFold}>
            <View testID="chat-collapse-pill" style={controlsTop !== undefined ? styles.collapseBarPill : undefined}>
              <ChromeText style={styles.collapseBarText}>{collapsedAll ? (lang === 'zh' ? '展开全部' : 'Expand all') : (lang === 'zh' ? '折叠全部' : 'Collapse all')}</ChromeText>
            </View>
          </TouchableOpacity>
        </Animated.View>
      )}
    <View style={styles.body}>
    <ScrollView
      ref={scrollRef}
      testID={TestIds.detail.chat}
      style={styles.body}
      contentContainerStyle={[styles.content, (topPad > 0 || controlsTop !== undefined) && {paddingTop: Math.max(topPad, controlsTop ?? 0) + foldInset}, maxWidth ? {maxWidth, width: '100%', alignSelf: 'center'} : null]}
      onScroll={onScroll}
      onScrollBeginDrag={() => {
        dragging.current = true;
      }}
      onScrollEndDrag={() => {
        // Momentum needs no special case any more: the chrome floats, so a fold during
        // the glide moves nothing that the glide is also moving.
        dragging.current = false;
        onLiveEdge?.(gapRef.current); // no other scroll event will carry the answer
      }}
      onMomentumScrollEnd={() => {
        onLiveEdge?.(gapRef.current);
      }}
      onLayout={event => {
        setViewportHeight(Math.floor(event.nativeEvent.layout.height));
        setViewportWidth(Math.floor(event.nativeEvent.layout.width));
        onBodyLayout();
      }}
      // The CONTENT can change size under a reader at the tail too — the host's `topPad`
      // grows when its chrome is measured or its disclosure opens, which pushes the whole
      // content down by that much and leaves the tail that far below the viewport. A
      // reader who is following the tail keeps following it.
      onContentSizeChange={(_width, height) => {
        const anchor = prependAnchor.current;
        contentHeight.current = height;
        if (anchor) {prependAnchor.current = undefined; scrollRef.current?.scrollTo({y: Math.max(0, anchor.y + height - anchor.height), animated: false});}
        else onBodyLayout();
      }}
      scrollEventThrottle={16}>
      {/* current-state row: avatar + agent + status dot */}
      <View style={[styles.stateRow, shareFoldRow && styles.stateWithFold]}>
        {avatar(<AgentAvatar agent={agent} size={26} radius={7} bg={pal.surface} fg={pal.fg2} />, {kind: 'agent', agent})}
        <View style={styles.stateText}>
          <Text style={[styles.agentName, {color: CHAT_FG}]} numberOfLines={1}>
            {agent.agent}
          </Text>
          <View style={styles.statusLine}>
            <View style={[styles.dot, {backgroundColor: dotColor(status)}]} />
            <Text style={[styles.statusText, {color: pal.fg2}]} numberOfLines={1}>
              {sub}
            </Text>
          </View>
        </View>
      </View>

      {loading && turns.length === 0 && (
        <View style={styles.center}>
          <BrandLoader size={36} neutral={pal.fg3} />
          <Text style={styles.earlierText}>{lang === 'zh' ? '正在载入最近的对话…' : 'Loading recent conversation…'}</Text>
        </View>
      )}

      {readOnlyHistory && <Text testID="history-read-only" accessibilityRole="text" style={styles.earlierText}>{lang === 'zh' ? '上次关联的对话 · 只读' : 'Last-known conversation · Read only'}</Text>}
      {associationFailed && !history.denied && turns.length === 0 && (!!pendingPrompt || queuedPrompts.length > 0) ? (
        <Text testID="chat-awaiting-record" accessibilityRole="text" style={[styles.empty, {color: pal.fg2}]}>
          {lang === 'zh' ? '正在等待生成首条对话记录…' : 'Waiting for the first conversation record…'}
        </Text>
      ) : associationFailed && !history.denied && turns.length === 0 ? (
        <ReadFeedback testID="chat-read-error" zh={lang === 'zh'}
          title={lang === 'zh' ? '新对话' : 'New conversation'}
          label={lang === 'zh'
            ? (conversationReadOnly
              ? '尚未读取到对话记录。如果会话刚启动，待产生首条消息后刷新即可查看。'
              : '尚未读取到对话记录。如果会话刚启动，发送消息即可开始，或先查看终端。')
            : (conversationReadOnly
              ? 'No conversation record linked yet. If this session just started, refresh once its first message appears.'
              : 'No conversation record linked yet. If this session just started, send a message to begin, or view the terminal.')}
          retryLabel={lang === 'zh' ? '刷新' : 'Refresh'}
          retryFailedLabel={lang === 'zh'
            ? '暂未检测到对话记录，发送首条消息后会自动显示。'
            : 'Still no conversation record yet — it appears once the first message is sent.'}
          onRetry={onRetry} busy={retrying} retryFailed={retryFailed}
          secondary={onOpenTerminal && !readOnly ? {label: lang === 'zh' ? '查看终端' : 'View Terminal', onPress: onOpenTerminal, testID: 'chat-open-terminal'} : undefined} />
      ) : (failed || associationFailed || history.denied) ? (
        <ReadFeedback testID="chat-read-error" zh={lang === 'zh'}
          title={turns.length ? (lang === 'zh' ? '刷新中断' : 'Refresh interrupted') : (lang === 'zh' ? '对话暂不可用' : 'Conversation unavailable')}
          label={lang === 'zh' ? (turns.length ? '暂时无法更新对话。' : '暂时无法载入对话。') : (turns.length ? 'Could not update conversation.' : 'Could not load conversation.')}
          onRetry={onRetry} busy={retrying} retryFailed={retryFailed}
          secondary={onOpenTerminal && !readOnly ? {label: lang === 'zh' ? '查看终端' : 'View Terminal', onPress: onOpenTerminal, testID: 'chat-open-terminal'} : undefined} />
      ) : null}

      {agent.role === 'supervisor'  && turns.length > 0 && turns.every(t => !t.prompt) && (
        <View style={styles.seamRow}>
          <Text style={styles.seamText}>
            {lang === 'zh' ? '这段 HQ 只有自动唤醒，没有手动输入。' : 'This HQ session has automatic wake-ups, with no manual messages.'}
          </Text>
        </View>
      )}

      {!loading && !failed && !associationFailed && !history.failed && turns.length === 0 && queuedPrompts.length === 0 && visibleReceipts.length === 0 && (
        <Text style={[styles.empty, {color: pal.fg2}]}>
          {lang === 'zh'
            ? (conversationReadOnly ? '暂无消息。' : '暂无对话，开始聊聊吧。')
            : (conversationReadOnly ? 'No messages yet.' : 'No messages yet. Start a conversation.')}
        </Text>
      )}

      {onOpenTerminal && !readOnly && !failed && !associationFailed && !history.denied && !loading && turns.length === 0 && <TouchableOpacity testID="chat-open-terminal" accessibilityRole="button" onPress={onOpenTerminal} style={styles.terminalLink}>
        <Text style={styles.terminalLinkText}>{lang === 'zh' ? '查看终端' : 'View Terminal'}</Text>
      </TouchableOpacity>}

      {/* Only the newest turns are mounted; older ones are one tap away (or, when the
          server dropped them to bound the payload, disclosed as not loadable). Without
          this the view mounted every turn of a long session at once and the app was
          killed for memory on switching to Chat. */}
      {/* The session before the oldest one shown, one tap away (hq-console-history). A
          `/clear` used to be a wall the reader stood at; the earlier conversation was
          always on disk and the HQ session chain says which log it is. */}
      {earlierAvailable && onLoadEarlier && !hiddenHere && !history.available && (
        <TouchableOpacity
          testID={TestIds.detail.chatEarlierSession}
          accessibilityLabel={lang === 'zh' ? '载入上一段对话' : 'Load the earlier session'}
          onPress={onLoadEarlier}
          activeOpacity={0.7}
          style={styles.earlierRow}>
          <View style={styles.earlierIcon}><Chevron size={16} color={pal.fg2} /></View>
          <Text style={styles.earlierText}>{lang === 'zh' ? '载入上一段对话' : 'Load the earlier session'}</Text>
        </TouchableOpacity>
      )}
      {!!earlier && (
        <TouchableOpacity
          testID={TestIds.detail.chatEarlier}
          accessibilityRole={canPage ? 'button' : 'text'}
          accessibilityLabel={earlier}
          disabled={!canPage}
          onPress={() => {
            stick.current = false;
            setAtBottom(false);
            const last = visibleTurns[visibleTurns.length - 1]?.record_id;
            if (last) setHistoryEnd({scope: chatScope, id: last});
            if (hiddenHere) {prependAnchor.current = {height: contentHeight.current, y: offRef.current}; setWindowSize(n => nextWindow(n, turns.length));}
            else {const operation = historyOperation.current; history.load().then(count => {if (count && operation === historyOperation.current) setWindowSize(n => Math.max(n, Math.min(n, visibleTurns.length) + Math.min(count, CHAT_WINDOW)));});}
          }}
          activeOpacity={0.7}
          style={styles.earlierRow}>
          {canPage && <View style={styles.earlierIcon}><Chevron size={16} color={pal.fg2} /></View>}
          <Text style={styles.earlierText}>{earlier}</Text>
        </TouchableOpacity>
      )}

      {history.failed && !history.denied && <Text testID="chat-history-error" style={styles.earlierText}>{lang === 'zh' ? '未能加载更早的消息。' : 'Earlier history could not be loaded.'}</Text>}

      {/* the conversation: prompt → interleaved (text bubble / step group) segments */}
      {turnsTree}

      {/* Lightweight inline slash-command receipts for commands executed in this session. */}
      {commandReceiptsList}

      {/* Trailing error card when the previous turn died on an API/agent error. */}
      {errorBanner}

      {/* In-flight background task indicator (amber modifier, tappable to inspect live output). */}
      {bgBanner}

      {/* Queued user messages observed inside Antigravity's TUI while a turn is active. */}
      {queuedBanner}
    </ScrollView>
      {/* branded loader over the list while collapse/expand-all re-renders. */}
      {busy && (
        <View style={styles.busyOverlay} pointerEvents="none">
          <BrandLoader size={40} neutral={pal.fg3} />
        </View>
      )}
      <JumpToBottom
        visible={!liveOverlay && (!atBottom || hiddenAfter > 0 || history.disconnected) && turns.length > 0}
        onPress={jumpToBottom}
        lang={lang}
        pal={pal}
        rightOffset={maxWidth && viewportWidth && viewportWidth > maxWidth ? Math.floor((viewportWidth - maxWidth) / 2) + 16 : undefined}
      />
    </View>
      {/* Reserve the same footer height while the expanded panel covers the chat. */}
      {liveProgress && <View testID="chat-live-anchor" style={[styles.liveRow, liveOverlay && {height: liveRowHeight}]}
        onLayout={liveOverlay ? undefined : event => setLiveRowHeight(event.nativeEvent.layout.height)}>
        {!liveOverlay && liveProgress}
      </View>}

      {liveOverlay && <View testID="chat-live-overlay" pointerEvents={liveBindingPending ? 'none' : 'box-none'}
        accessibilityElementsHidden={liveBindingPending}
        importantForAccessibility={liveBindingPending ? 'no-hide-descendants' : 'auto'}
        style={[styles.liveOverlay, liveBindingPending && styles.pendingBinding]}>
        <View style={maxWidth ? {width: '100%', maxWidth: maxWidth - 2 * LIVE_PANEL_INSET, alignSelf: 'center'} : undefined}>
          {liveProgress}
        </View>
      </View>}
      {profileTarget && <ParticipantProfileModal key={`${profileTarget.kind}:${profileTarget.turn?.session_id ?? ''}:${profileTarget.turn?.time ?? ''}`} target={profileTarget} client={client} lang={lang} onClose={() => setProfileTarget(null)} />}
    </View>
    </TextSelectionContext.Provider>
    </CopyFeedbackContext.Provider>
    </ReadingPaletteContext.Provider>
  );
}

const LIVE_PANEL_INSET = 10;

const makeStyles = (pal: Palette) => StyleSheet.create({
  root: {flex: 1, backgroundColor: pal.bg},
  avatarButton: {width: participantSize, height: participantSize, alignItems: 'center', justifyContent: 'center'},
  globalFold: {minWidth: 44, minHeight: 44, paddingHorizontal: 4, alignItems: 'center', justifyContent: 'center'},
  body: {flex: 1, backgroundColor: pal.bg},
  content: {paddingHorizontal: chatInset, paddingVertical: 8, gap: 4},
  liveRow: {marginTop: 6},
  queuedList: {gap: 8, marginTop: 4},
  bgCard: {
    marginTop: 2,
    minHeight: 44,
    justifyContent: 'center',
    gap: 4,
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: 11,
    borderWidth: 1,
    borderColor: 'rgba(245,158,11,0.34)',
    backgroundColor: pal.surface,
  },
  bgHeader: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 8},
  bgTitle: {flex: 1, fontSize: 12.5, fontWeight: '600', color: ERRORED_COLOR},
  bgAction: {flexDirection: 'row', alignItems: 'center', gap: 3, flexShrink: 0},
  bgActionText: {fontSize: 12, fontWeight: '500', color: readingColors(pal).link},
  bgDetail: {fontSize: 11.5, lineHeight: 16, color: pal.fg2},
  bgItemList: {gap: 5, marginTop: 2},
  bgItemRow: {flexDirection: 'row', alignItems: 'flex-start', gap: 7},
  bgItemDot: {width: 6, height: 6, borderRadius: 3, backgroundColor: ERRORED_COLOR, marginTop: 5, flexShrink: 0},
  bgItemTextWrap: {flex: 1, minWidth: 0, gap: 1},
  bgItemLabel: {fontSize: 12, fontWeight: '500', lineHeight: 16, color: pal.fg},
  bgItemDetail: {fontSize: 11, lineHeight: 15, color: pal.fg3},
  errorCard: {
    ...replyInsets,
    marginTop: 2,
    gap: 6,
    paddingHorizontal: 12,
    paddingVertical: 10,
    borderRadius: 11,
    borderWidth: 1,
    borderColor: 'rgba(245,158,11,0.45)',
    backgroundColor: pal.surface,
  },
  errorTitle: {fontSize: 13, fontWeight: '700', color: ERRORED_COLOR},
  errorDetail: {fontSize: 12, lineHeight: 17, color: pal.fg},
  errorActions: {flexDirection: 'row', flexWrap: 'wrap', gap: 8, marginTop: 2},
  errorBtnPrimary: {
    minHeight: 36,
    paddingHorizontal: 12,
    borderRadius: 8,
    borderWidth: 1,
    borderColor: 'rgba(245,158,11,0.55)',
    backgroundColor: 'rgba(245,158,11,0.12)',
    alignItems: 'center',
    justifyContent: 'center',
  },
  errorBtnPrimaryText: {fontSize: 12.5, fontWeight: '600', color: ERRORED_COLOR},
  errorBtnSecondary: {
    minHeight: 36,
    paddingHorizontal: 12,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: pal.divider,
    backgroundColor: pal.raised,
    alignItems: 'center',
    justifyContent: 'center',
  },
  errorBtnSecondaryText: {fontSize: 12.5, fontWeight: '500', color: readingColors(pal).link},
  pendingBinding: {opacity: 0},
  liveOverlay: {position: 'absolute', left: LIVE_PANEL_INSET, right: LIVE_PANEL_INSET, bottom: LIVE_PANEL_INSET, zIndex: 1},
  terminalLink: {alignSelf: 'center', minHeight: 44, paddingHorizontal: 16, justifyContent: 'center'},
  terminalLinkText: {color: readingColors(pal).link, fontSize: 14, fontWeight: '500'},
  center: {paddingVertical: 24, alignItems: 'center'},
  empty: {fontSize: 12.5, textAlign: 'center', lineHeight: 19, paddingHorizontal: 16, paddingVertical: 20},
  stateRow: {flexDirection: 'row', alignItems: 'center', marginLeft: -chatInset},
  stateWithFold: {paddingRight: 144},
  // fixed collapse/expand-all bar above the scroll — right-aligned, quiet.
  earlierRow: {flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: 4, minHeight: 44, paddingHorizontal: 12, paddingVertical: 4},
  earlierIcon: {transform: [{rotate: '-90deg'}]},
  // An act between the bubbles: small, dim, one line — the record, not the speech.
  actRow: {flexDirection: 'row', alignItems: 'baseline', gap: 7, paddingHorizontal: participantSize, minHeight: 44, paddingVertical: 8},
  actTime: {fontSize: 10.5, color: pal.fg2, fontVariant: ['tabular-nums'], width: 36},
  actDot: {width: 5, height: 5, borderRadius: 1.5, position: 'relative', top: -1},
  actVerb: {fontSize: 12, fontWeight: '600', color: pal.fg},
  actDetail: {flex: 1, fontSize: 12, color: pal.fg2},
  actOutcome: {fontSize: 11, color: pal.fg2},
  seamRow: {alignItems: 'center', paddingVertical: 4, paddingHorizontal: 12},
  seamText: {fontSize: 11.5, color: pal.fg2, textAlign: 'center', fontVariant: ['tabular-nums']},
  earlierText: {flexShrink: 1, fontSize: 12, color: pal.fg2, textAlign: 'center'},
  collapseBar: {flexDirection: 'row', justifyContent: 'flex-end', paddingHorizontal: 14, paddingVertical: 4},
  collapseBarFloating: {position: 'absolute', right: 14, height: 44, zIndex: 2, backgroundColor: 'transparent', paddingHorizontal: 0, paddingVertical: 0},
  collapseBarPill: {
    backgroundColor: pal.surface,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: pal.divider,
    borderRadius: 14,
    paddingHorizontal: 10,
    paddingVertical: 4,
  },
  collapseBarText: {fontSize: 12.5, color: readingColors(pal).link, fontWeight: '600'},
  // per-turn reply toggle shown while collapsed (chevron + preview).
  replyToggle: {alignSelf: 'flex-start', marginLeft: 35, paddingVertical: 3, maxWidth: '88%'},
  replyToggleText: {fontSize: 12.5, color: pal.fg2},
  stateText: {flex: 1, minWidth: 0},
  agentName: {fontSize: 13.5, fontWeight: '700'},
  statusLine: {flexDirection: 'row', alignItems: 'center', marginTop: 2},
  dot: {width: 6, height: 6, borderRadius: 3, marginRight: 5},
  statusText: {fontSize: 12, flexShrink: 1},

  turn: {gap: 4, marginHorizontal: -chatInset},
  turnHighlighted: {
    borderRadius: 12,
    backgroundColor: pal.rowSelected,
    paddingVertical: 4,
  },
  // centered time separator above a turn (chat-app style), deliberately quiet.
  timeLabel: {fontSize: 10.5, color: pal.fg2, textAlign: 'center', alignSelf: 'center', letterSpacing: 0.3, marginTop: 2},
  // user prompt — right-aligned accent bubble + the human avatar on the right.
  userIdentity: {width: 44, height: 44},
  messageAvatar: {paddingTop: 4, justifyContent: 'flex-start'},
  userRow: {marginBottom: 8, flexDirection: 'row', justifyContent: 'flex-end', alignItems: 'flex-start', gap: 0},
  userBubble: {
    maxWidth: '82%', flexShrink: 1,
    backgroundColor: readingColors(pal).userBg,
    borderRadius: 13,
    paddingHorizontal: 10,
    paddingVertical: 8,
  },
  // The pointer stays inside the avatar gutter and never takes touch focus.
  pointer: {position: 'absolute', width: 10, height: 10, top: 12, transform: [{rotate: '45deg'}]},
  outgoing: {right: -4, backgroundColor: readingColors(pal).userBg},
  incoming: {left: -4, backgroundColor: pal.surface},
  collapsedPointer: {backgroundColor: pal.raised},
  userBubblePending: {opacity: 0.55},
  userText: {color: readingColors(pal).userMarkdown.text, fontSize: 14, lineHeight: 20},
  // gtmux system-injected wake/control signal — muted full-width notice, never a human bubble.
  systemWakeCard: {
    ...replyInsets,
    paddingHorizontal: 10,
    paddingVertical: 8,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: pal.divider,
    backgroundColor: pal.surface,
    gap: 4,
  },
  systemWakeHead: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
  systemWakeDot: {
    width: 6,
    height: 6,
    borderRadius: 3,
    backgroundColor: pal.fg2,
  },
  systemWakeBadge: {
    flex: 1,
    fontSize: 11,
    fontWeight: '600',
    color: pal.fg2,
  },
  systemWakeToggle: {
    paddingHorizontal: 4,
    paddingVertical: 2,
  },
  systemWakeToggleText: {
    fontSize: 11,
    fontWeight: '600',
    color: readingColors(pal).link,
  },
  systemWakeText: {
    color: pal.fg2,
  },
  // expand/collapse toggle for an auto-collapsed long prompt — right-aligned under
  // the bubble (marginRight = avatar target).
  userToggle: {flexDirection: 'row', alignItems: 'center', gap: 4, alignSelf: 'flex-end', marginRight: participantSize, marginTop: 3, paddingVertical: 2},
  userToggleText: {fontSize: 12.5, color: pal.fg2, fontWeight: '600'},
  sender: {fontSize: 11.5, color: pal.fg2, textAlign: 'right', marginTop: 3, marginRight: participantSize},

  // One reply segment groups its text, actions and trailing Activity target.
  segBlock: {gap: 0},

  // agent reply bubble — left, avatar on every bubble.
  agentRow: {flexDirection: 'row', marginRight: participantSize, alignItems: 'flex-start'},
  agentBubble: {
    flex: 1,
    backgroundColor: pal.surface,
    borderRadius: 13,
    paddingHorizontal: 10,
    paddingVertical: 8,
  },
  // Markdown blocks already provide the bottom inset; do not add it twice.
  markdownBubble: {paddingBottom: 0},
  // collapsed agent bubble — a quieter, truncated version of agentBubble.
  collapsedBubble: {backgroundColor: pal.raised, paddingVertical: 8},
  collapsedPreview: {color: pal.fg2},
  collapsedHint: {fontSize: 10.5, color: readingColors(pal).link, marginTop: 4, fontWeight: '600'},
  busyOverlay: {
    position: 'absolute',
    top: 0,
    left: 0,
    right: 0,
    bottom: 0,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: pal.bg, opacity: 0.85,
  },
  cmdList: {gap: 8, marginTop: 4},
  cmdRow: {
    backgroundColor: pal.surface,
    borderColor: pal.divider,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 10,
    paddingHorizontal: 11,
    paddingVertical: 8,
    gap: 5,
  },
  cmdHead: {flexDirection: 'row', alignItems: 'center', gap: 6},
  cmdPrefix: {fontSize: 12.5, fontWeight: '700', color: pal.fg3},
  cmdText: {flex: 1, fontSize: 13, fontWeight: '600', color: pal.fg},
  cmdStatus: {fontSize: 11.5, fontWeight: '600', color: pal.fg3},
  cmdStatusErr: {color: ERRORED_COLOR},
  cmdDismiss: {padding: 2, marginLeft: 2, alignItems: 'center', justifyContent: 'center'},
  cmdOutRow: {flexDirection: 'row', alignItems: 'flex-start', gap: 6, paddingLeft: 4},
  cmdBranch: {fontSize: 12, color: pal.fg3, lineHeight: 18},
  cmdOutText: {flex: 1, fontSize: 12.5, lineHeight: 18, color: pal.fg2},
  cmdFooter: {flexDirection: 'row', alignItems: 'center', gap: 12, paddingLeft: 16},
  cmdLinkRow: {flexDirection: 'row', alignItems: 'center', gap: 2},
  cmdLink: {fontSize: 11.5, fontWeight: '600', color: pal.fg2},


});

function CommandEventRow({
  testID,
  command,
  output,
  status,
  error,
  interactive,
  fontFamily,
  pal,
  lang,
  styles,
  onOpenLive,
  onOpenTerminal,
  onDismiss,
  onExpandedChange,
}: {
  testID: string;
  command: string;
  output?: string;
  status: 'running' | 'done' | 'failed';
  error?: string;
  interactive?: boolean;
  fontFamily: string;
  pal: Palette;
  lang: Lang;
  styles: ReturnType<typeof makeStyles>;
  onOpenLive?: () => void;
  onOpenTerminal?: () => void;
  onDismiss?: () => void;
  onExpandedChange?: (expanded: boolean) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const body = (status === 'failed' ? error || '' : output || '').trim();
  const lines = body ? body.split('\n') : [];
  const canCollapse = lines.length > 3 || body.length > 220;
  const shownText = !expanded && canCollapse ? `${lines.slice(0, 3).join('\n')}` : body;
  const statusText =
    status === 'running'
      ? lang === 'zh' ? '执行中…' : 'Running…'
      : status === 'failed'
      ? lang === 'zh' ? '未执行' : 'Failed'
      : '✓';
  return (
    <View testID={testID} style={styles.cmdRow}>
      <View style={styles.cmdHead}>
        <Text style={[styles.cmdPrefix, {fontFamily}]}>&gt;</Text>
        <Text selectable style={[styles.cmdText, {fontFamily}]} numberOfLines={2}>
          {command}
        </Text>
        <Text style={[styles.cmdStatus, status === 'failed' && styles.cmdStatusErr]}>{statusText}</Text>
        {onDismiss && status !== 'running' && (
          <TouchableOpacity
            testID="chat-command-dismiss"
            accessibilityRole="button"
            accessibilityLabel={lang === 'zh' ? '关闭命令回执' : 'Dismiss command receipt'}
            onPress={onDismiss}
            hitSlop={hitSlop}
            style={styles.cmdDismiss}>
            <CloseIcon size={14} color={pal.fg3} />
          </TouchableOpacity>
        )}
      </View>
      {!!shownText && (
        <View style={styles.cmdOutRow}>
          <Text style={[styles.cmdBranch, {fontFamily}]}>└</Text>
          <Text
            selectable
            style={[styles.cmdOutText, {fontFamily}, status === 'failed' && styles.cmdStatusErr]}
            numberOfLines={!expanded && canCollapse ? 3 : undefined}>
            {shownText}
          </Text>
        </View>
      )}
      {!shownText && status === 'done' && (
        <View style={styles.cmdOutRow}>
          <Text style={[styles.cmdBranch, {fontFamily}]}>└</Text>
          <Text style={styles.cmdOutText}>
            {interactive
              ? lang === 'zh' ? '已打开实时画面' : 'Opened live view'
              : lang === 'zh' ? '命令已执行' : 'Command executed'}
          </Text>
        </View>
      )}
      {(canCollapse || (interactive && onOpenLive) || ((interactive || !shownText) && onOpenTerminal)) && (
        <View style={styles.cmdFooter}>
          {canCollapse && (
            <TouchableOpacity
              testID="chat-command-expand"
              accessibilityRole="button"
              onPress={() => {
                const next = !expanded;
                setExpanded(next);
                onExpandedChange?.(next);
              }}
              hitSlop={hitSlop}>
              <Text style={styles.cmdLink}>
                {expanded
                  ? lang === 'zh' ? '收起' : 'Collapse'
                  : lang === 'zh' ? `展开全部（${lines.length} 行）` : `Show all (${lines.length} lines)`}
              </Text>
            </TouchableOpacity>
          )}
          {interactive && onOpenLive && (
            <TouchableOpacity
              testID="chat-command-live"
              accessibilityRole="button"
              onPress={onOpenLive}
              hitSlop={hitSlop}
              style={styles.cmdLinkRow}>
              <Text style={[styles.cmdLink, {color: readingColors(pal).link}]}>
                {lang === 'zh' ? '实时画面' : 'Live view'}
              </Text>
              <Chevron size={14} color={readingColors(pal).link} />
            </TouchableOpacity>
          )}
          {(interactive || !shownText) && onOpenTerminal && (
            <TouchableOpacity
              testID="chat-command-terminal"
              accessibilityRole="button"
              onPress={onOpenTerminal}
              hitSlop={hitSlop}
              style={styles.cmdLinkRow}>
              <Text style={styles.cmdLink}>
                {lang === 'zh' ? '查看终端' : 'View Terminal'}
              </Text>
              <Chevron size={14} color={pal.fg2} />
            </TouchableOpacity>
          )}
        </View>
      )}
    </View>
  );
}

/** hhmmOf is a unix second as HH:MM in the reader's clock. */
function hhmmOf(secs: number): string {
  const d = new Date(secs * 1000);
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

/** ActLine is one recorded act: time · dot · verb · detail · outcome, tappable when it leads somewhere. */
function ActLine({act, onOpen}: {act: Act; onOpen?: (link: NonNullable<Act['link']>) => void}) {
  const pal = useReadingPalette();
  const styles = useMemo(() => makeStyles(pal), [pal]);
  const dot = act.alarm ? ERRORED_COLOR : act.link?.kind === 'pane' ? StatusColor.working : pal.fg2;
  const open = act.link && onOpen ? () => onOpen(act.link!) : undefined;
  const target = act.target ? ` → ${act.target}` : '';
  return (
    <TouchableOpacity testID="chat-act" onPress={open} disabled={!open} activeOpacity={0.6} style={styles.actRow}>
      <Text style={styles.actTime}>{hhmmOf(act.ts)}</Text>
      <View style={[styles.actDot, {backgroundColor: dot}]} />
      <Text style={[styles.actVerb, act.alarm && {color: ERRORED_COLOR}]}>{act.verb + target}</Text>
      <Text style={styles.actDetail} numberOfLines={1}>
        {act.detail}
      </Text>
      {(act.outcome || open) && <Text style={styles.actOutcome}>{[act.outcome, open ? '›' : ''].filter(Boolean).join(' ')}</Text>}
    </TouchableOpacity>
  );
}
