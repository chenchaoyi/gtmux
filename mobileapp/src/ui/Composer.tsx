import {KeyboardAvoidingView, KeyboardDocked} from './KeyboardAvoidingView';
import {darkCodeBackground} from './codeReading';
// Composer — the Detail input area (MOBILE §4), Moshi-style. Types into the pane
// via POST /api/send (a WRITE, gated by the bearer token).
//
// Layout (MOBILE §4):
//   • Resting (keyboard down): a single horizontally-scrollable row of key pills
//     (agent-aware context shortcuts + control keys + arrows + snippets), sitting
//     ABOVE the home-indicator safe area so the edge pills stay tappable.
//   • Typing (keyboard up): tap ⌨ to reveal a compact input field; on iOS the key
//     row stays above the field with an empty InputAccessoryView (replacing
//     iOS's sparse prev/next/done assistant bar), exactly like Moshi.
//
// Color is never used for status here.

import React, {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {
  Alert,
  Image,
  InputAccessoryView,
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
import {filterInlineSlashItems, parseInlineSlashTrigger} from './slashPopover';
import {LoadingMark} from './LoadingMark';
import {SafeAreaProvider, SafeAreaView, useSafeAreaInsets} from 'react-native-safe-area-context';
import {getDraft, loadDrafts, mutateDrafts, parseDraftKey, putDraft} from '../state/drafts';
import {ChromeText} from './ChromeText';
import Clipboard from '@react-native-clipboard/clipboard';
import {ErrorCode, launchCamera, launchImageLibrary} from 'react-native-image-picker';
import {pick} from '@react-native-documents/picker';
import {SendPayload} from '../api/client';
import type {
  CommandPayload,
  PaneCommand,
  PaneCommandCatalog,
  PaneSkill,
  SendResult,
  UploadFailure,
  UploadProgressCallback,
  UploadResult,
  UploadState,
} from '../api/client';
import {newSendId} from '../api/sendId';
import {CommandPaletteSheet} from './CommandPaletteSheet';
import {libraryVideo} from './libraryVideo';
import {AttachmentUploadStatus} from './AttachmentUploadStatus';
import {Lang} from '../i18n';
import {Diag} from '../diag';
import {TestIds} from '../constants/testIds';
import {KeyBus} from '../keys/bus';
import {useModalEscape} from '../keys/useModalEscape';
import {READING_WIDTH} from './layout';
import {MONO_FONT, Palette, StatusColor} from './theme';
import {ImageMarkup} from './ImageMarkup';
import {MARKUP_FILE} from './markupGeometry';
import {SnippetsModal} from './SnippetsModal';
import {SnippetsPicker} from './SnippetsPicker';
import {AttachSheet} from './AttachSheet';
import {HistoryModal} from './HistoryModal';
import {KeyboardIcon, KeyboardDismissIcon, HistoryIcon, ExpandIcon, FileIcon, VideoIcon, SlashCommandIcon} from './Icons';
import {DisclosureChevron} from './DisclosureChevron';
import {loadSnippets, saveSnippets} from '../state/snippets';
import {HistoryStore, clearScopeHistory, emptyStore, historyFor, loadHistory, pushHistory, removeHistory, saveHistory} from '../state/history';
import {demoInputHistory} from './demoData';
import {Haptics} from '../native/haptics';
import {cameraPermission} from '../native/cameraPermission';
import {clipboardImageUri, releaseClipboardImage} from '../native/clipboardImage';
import {MODAL_ORIENTATIONS} from './modalOrientations';
import {useTerminalKeys, type LoadKeys, type SendKey, type TerminalKeyController} from './terminalKeys';
import {TerminalKeyPanel, TerminalKeyFeedback} from './TerminalKeyPanel';
import {SessionQuestionBanner} from './SessionQuestionBanner';

// iOS docks the key row on the keyboard via this accessory id (so it replaces the
// default assistant bar instead of stacking another sparse row above it).
const ACCESSORY_ID = 'gtmux-composer-keys';

type UploadFn = (uri: string, name: string, type: string, onProgress: UploadProgressCallback) => Promise<UploadResult>;

// uploadAll uploads every staged attachment in order and returns the saved paths, or
// null if ANY upload fails. Crucially it NEVER throws: a rejected upload (a synchronous
// XHR/FormData error) is caught and mapped to null, exactly like a null result. That
// lets the caller reset its `sending` flag unconditionally — without this, a thrown
// upload escaped the send handler, `sending` stayed true, and the send box wedged
// permanently (button disabled + every retry early-returns). Exported for testing.
// dropDoubleSubmit decides whether to drop a send as a duplicate. Only the Return key
// (onSubmitEditing) needs this — iOS fires it twice with blurOnSubmit=false — so a
// button/other send (fromSubmit=false) is NEVER dropped, even within the window. That's
// the fix for legit rapid button sends being swallowed by a blanket time gate.
export function dropDoubleSubmit(fromSubmit: boolean, now: number, lastAt: number, windowMs = 600): boolean {
  return fromSubmit && now - lastAt < windowMs;
}

export async function uploadAll(
  attachments: {id: string; uri: string; name: string; type: string}[],
  onUpload: UploadFn,
  onProgress: (id: string, fraction: number) => void,
  onState?: (id: string, state: UploadState) => void,
  onFailure?: (id: string) => void,
): Promise<{paths: string[]} | {error: UploadFailure}> {
  const out: string[] = [];
  for (const att of attachments) {
    onState?.(att.id, {phase: 'preparing'});
    let r: UploadResult;
    try {
      const observer: UploadProgressCallback = Object.assign((f: number) => onProgress(att.id, f), {
        onState: (state: UploadState) => onState?.(att.id, state),
      });
      r = await onUpload(att.uri, att.name, att.type, observer);
    } catch {
      onFailure?.(att.id);
      return {error: 'failed'};
    }
    if ('error' in r) {onFailure?.(att.id); return {error: r.error};}
    if (typeof r.path !== 'string' || r.path.trim().length === 0) {onFailure?.(att.id); return {error: 'failed'};}
    onState?.(att.id, {phase: 'complete', fraction: 1});
    out.push(r.path);
  }
  return {paths: out};
}

// cameraFailureText is what the composer says when the camera did not open. The picker
// reports a refused permission or a missing camera as a RESULT, not a thrown error, so
// reading only the assets left the sheet closing on nothing at all (simulator, 2026-10-05).
export function cameraFailureText(code: ErrorCode, zh: boolean): string {
  if (code === 'permission') {
    return zh ? '相机权限没开，到「设置 › gtmux」里打开' : 'Camera access is off. Turn it on in Settings › gtmux';
  }
  if (code === 'camera_unavailable') return zh ? '这台设备没有能用的相机' : 'No camera on this device';
  return zh ? '相机没能打开' : 'The camera did not open';
}

// uploadFailureText is what the person reads. A file that is too big will not fit on the
// next tap either, so it must not be told to try again: the way out is a smaller file.
export function uploadFailureText(reason: UploadFailure, zh: boolean): string {
  if (reason === 'too-large') {
    return zh ? '这个文件太大，服务器不收，换个小一点的' : 'Too large for the server to accept. Send a smaller file';
  }
  return zh ? '上传失败，点发送重试' : 'Upload failed. Tap send to retry';
}
const ACCENT = '#06B6D4';

// A staged attachment — picked (and optionally edited) but not yet uploaded. It
// uploads on SEND. `isImage` drives thumbnail vs file-chip rendering.
type Attachment = {id: string; uri: string; name: string; type: string; isImage: boolean};

// A waiting prompt's reply is NOT offered here: the ApprovalCard (shown above the
// composer whenever waiting, from GET /api/options) already renders the agent's
// ACTUAL choices as number chips 1..N. The old hardcoded "1·Yes / 2·Always / 3·No"
// triad here was redundant with that card AND wrong for a plan/question with a
// different option set — so it's removed; the card is the single, accurate reply UI.

// Permanent control-key pills. Tab accepts the agent's highlighted/recommended
// choice or completes its ghost suggestion; ↑/↓ navigate an interactive TUI
// picker (Claude Code's AskUserQuestion); ⏎ then SUBMITS the highlighted line —
// a bare Enter to the pane, NOT the same as Send (↑ in the input row), which only
// submits text typed into the composer field. The order follows that flow:
// navigate (↑/↓) → commit (⏎) → erase (⌫) → interrupt (Ctrl-C) / cancel (Esc).
// (Those pickers get no one-tap ApprovalCard — a number-send can't drive them —
// so the terminal keys ARE the reply path.) ⌫ erases in the pane's own input —
// the fix-a-typo key when driving the agent's prompt directly. The ␣ Space pill
// was REMOVED (2026-08-08, user call): it did nothing useful in practice, and a
// literal space is typable from the composer field anyway.
// Symbol keys use a shared 24pt size within 44pt targets; text keys keep a
// smaller label so Tab, Ctrl-C and Esc remain balanced with those symbols.
const CONTROL_KEYS: {label: string; key: string; glyph?: boolean; spoken?: [string, string]}[] = [
  {label: 'Tab', key: 'Tab'},
  {label: '↑', key: 'Up', glyph: true, spoken: ['Up arrow', '向上']},
  {label: '↓', key: 'Down', glyph: true, spoken: ['Down arrow', '向下']},
  {label: '⏎', key: 'Enter', glyph: true, spoken: ['Return', '回车']},
  {label: '⌫', key: 'BSpace', glyph: true, spoken: ['Backspace', '退格']},
  {label: 'Ctrl-C', key: 'C-c'},
  {label: 'Esc', key: 'Escape'},
];

// A pill in the key row. `glyph` keys are square-ish single symbols; `text` keys size to
// their label. All are filled (surface) with a hairline border.
//
// Declared HERE, not inside Composer: as a function in Composer's body it was a new
// component type on every render, so React unmounted and remounted the whole key row (a
// dozen touchables, their text and icons) on every keystroke and on every re-render the
// screen above caused. With the terminal refreshing every 1.5s, that churn sat on the
// same JS thread every keystroke of a controlled input waits for: typing stuttered while
// the terminal refreshed (2026-10-05; a 09-03 fix only cut the terminal's own re-renders).
function ComposerKey({
  pal,
  children,
  onPress,
  glyph,
  fg,
  activeBg,
  testID,
  icon,
  trailing,
  spoken,
  acknowledged,
  disabled,
}: {
  pal: Palette;
  children: React.ReactNode;
  onPress: () => void;
  glyph?: boolean;
  fg?: string;
  activeBg?: boolean;
  testID?: string;
  icon?: boolean; // render children directly (an SVG), not wrapped in <Text>
  trailing?: React.ReactNode;
  spoken?: string;
  acknowledged?: boolean;
  disabled?: boolean;
}) {
  return (
    <TouchableOpacity
      testID={testID}
      accessibilityRole="button"
      accessibilityState={{disabled: !!disabled}}
      accessibilityLabel={spoken || (typeof children === 'string' ? children : undefined)}
      onPress={onPress}
      disabled={disabled}
      activeOpacity={0.7}
      style={[
        styles.key,
        (icon || glyph) && styles.keyIcon, // symbol keys keep a consistent square target
        trailing ? styles.keyWithTrailing : undefined,
        {
          backgroundColor: activeBg ? ACCENT : acknowledged ? pal.raised : pal.surface,
          borderColor: activeBg || acknowledged ? ACCENT : pal.divider,
        },
      ]}>
      {icon ? (
        children
      ) : (
        <ChromeText allowFontScaling={!glyph} style={[glyph ? styles.keyGlyph : styles.keyText, {color: activeBg ? '#fff' : fg || pal.fg2}]} numberOfLines={1}>
          {children}
        </ChromeText>
      )}
      {trailing}
      {acknowledged && <Text testID={`${testID}-ack`} style={[styles.keyAck, {color: ACCENT}]}>✓</Text>}
    </TouchableOpacity>
  );
}

// Memoized: the screen above re-renders on every terminal refresh, and none of that is
// the composer's business unless one of its props changed (see ComposerKey).
export const Composer = React.memo(function Composer({
  pal,
  lang,
  enabled = true,
  draftOnly = false,
  returnSends = false,
  demo = false,
  draftKey,
  paneId,
  historyScope,
  onSend,
  onUpload,
  prefill,
  restore,
  keyTarget,
  onLoadKeys,
  onSendKey,
  keyController,
  showActions = true,
  composeRequest,
  inputMode = 'chat',
  onLoadCommands,
  onRunCommand,
}: {
  pal: Palette;
  lang: Lang;
  enabled?: boolean;
  /** Local draft editing is allowed while remote chat identity is unconfirmed. */
  draftOnly?: boolean;
  keyTarget?: string;
  onLoadKeys?: LoadKeys;
  onSendKey?: SendKey;
  keyController?: TerminalKeyController;
  showActions?: boolean;
  composeRequest?: number;
  inputMode?: 'chat' | 'terminal';
  onLoadCommands?: () => Promise<PaneCommandCatalog | null>;
  onRunCommand?: (payload: CommandPayload) => Promise<SendResult | void> | void;
  returnSends?: boolean; // D7: when off (default) Return = newline; send via ↑ only
  // In Demo mode the composer must NOT read or write the real input-history store: it
  // holds the actual messages you typed against your Mac, so showing them in Demo leaks
  // them and violates the demo's "never mix in real data" rule. Demo seeds a canned list
  // and persists nothing.
  demo?: boolean;
  /** Server/session-scoped persistence identity; see state/drafts.draftKeyFor. */
  draftKey?: string;
  /** Display-only pane locator, separate from the private persistence identity. */
  paneId?: string;
  /**
   * Which WORK this composer belongs to — the pane's repo, else its tmux session
   * (see state/history.historyScope). Input history is recalled per scope, since
   * 96% of what you type repeats inside one project and never leaves it.
   */
  historyScope?: string;
  /**
   * Text handed in from outside — a board item's quote (board-ask-reply), a pane
   * mention from the radar. Replaces the box and focuses it; `at` changes per hand-off
   * so the same text twice still lands.
   */
  prefill?: {text: string; at: number} | null;
  /** Explicit failure recovery appends to a newer draft and keeps staged files. */
  restore?: {text: string; at: number} | null;
  onSend?: (p: SendPayload) => void;
  onUpload?: (
    uri: string,
    name: string,
    type: string,
    onProgress?: UploadProgressCallback,
  ) => Promise<UploadResult>;
}) {
  const insets = useSafeAreaInsets();
  const [text, setText] = useState('');
  const textRef = useRef(text);
  textRef.current = text;
  // One-shot selection override applied when a prefill lands, then cleared once
  // selection reaches the target caret or after user interaction / settle.
  const [pendingSelection, setPendingSelection] = useState<{start: number; end: number} | undefined>(undefined);
  const pendingSelectionRef = useRef<{start: number; end: number} | undefined>(undefined);
  const prefillSettledRef = useRef(true);
  const lastAppliedPrefillRef = useRef<string | null>(null);
  const [blockedPrefill, setBlockedPrefill] = useState<{text: string; at: number} | null>(null);
  const focusTimersRef = useRef<Set<ReturnType<typeof setTimeout>>>(new Set());
  const blockingPanelOpenRef = useRef(false);
  const fullComposeInputRef = useRef<TextInput>(null);
  const [fullComposeSelection, setFullComposeSelection] = useState<{start: number; end: number} | undefined>(undefined);
  const fullComposeSelectionRef = useRef<{start: number; end: number} | undefined>(undefined);
  const fullComposeSettledRef = useRef(true);
  const clearPendingSelection = useCallback(() => {
    prefillSettledRef.current = true;
    if (pendingSelectionRef.current !== undefined) {
      pendingSelectionRef.current = undefined;
      setPendingSelection(undefined);
    }
  }, []);
  const clearFullComposeSelection = useCallback(() => {
    fullComposeSettledRef.current = true;
    if (fullComposeSelectionRef.current !== undefined) {
      fullComposeSelectionRef.current = undefined;
      setFullComposeSelection(undefined);
    }
  }, []);
  const handleSelectionChange = useCallback(
    (e?: {nativeEvent?: {selection?: {start: number; end: number}}}) => {
      const pending = pendingSelectionRef.current;
      if (!pending) return;
      const sel = e?.nativeEvent?.selection;
      if (!sel) {
        clearPendingSelection();
        return;
      }
      // Native TextInput often emits an intermediate {0, 0} commit right after a
      // controlled prefill value update; preserve the end-caret target until it lands
      // at the target or the user interacts after settle.
      if (
        sel.start === 0 &&
        sel.end === 0 &&
        pending.end > 0 &&
        !prefillSettledRef.current
      ) {
        return;
      }
      clearPendingSelection();
    },
    [clearPendingSelection],
  );
  const handleFullComposeSelectionChange = useCallback(
    (e?: {nativeEvent?: {selection?: {start: number; end: number}}}) => {
      const pending = fullComposeSelectionRef.current;
      if (!pending) return;
      const sel = e?.nativeEvent?.selection;
      if (!sel) {
        clearFullComposeSelection();
        return;
      }
      if (
        sel.start === 0 &&
        sel.end === 0 &&
        pending.end > 0 &&
        !fullComposeSettledRef.current
      ) {
        return;
      }
      clearFullComposeSelection();
    },
    [clearFullComposeSelection],
  );
  const scheduleFocusTimer = useCallback((fn: () => void, ms: number) => {
    const id = setTimeout(() => {
      focusTimersRef.current.delete(id);
      fn();
    }, ms);
    focusTimersRef.current.add(id);
    return id;
  }, []);
  const cancelFocusTimers = useCallback(() => {
    for (const id of focusTimersRef.current) {
      clearTimeout(id);
    }
    focusTimersRef.current.clear();
    clearPendingSelection();
  }, [clearPendingSelection]);
  useEffect(() => () => cancelFocusTimers(), [cancelFocusTimers]);
  const docked = React.useContext(KeyboardDocked);
  const managed = docked !== undefined;
  const [keyboardVisible, setKeyboardVisible] = useState(() =>
    typeof Keyboard.isVisible === 'function' ? Keyboard.isVisible() : false,
  );
  useEffect(() => {
    const showEvents: Array<'keyboardWillShow' | 'keyboardDidShow'> =
      Platform.OS === 'ios' ? ['keyboardWillShow', 'keyboardDidShow'] : ['keyboardDidShow'];
    const hideEvents: Array<'keyboardWillHide' | 'keyboardDidHide'> =
      Platform.OS === 'ios' ? ['keyboardWillHide', 'keyboardDidHide'] : ['keyboardDidHide'];
    const onShow = (e?: {endCoordinates?: {height?: number}}) => {
      const h = e?.endCoordinates?.height;
      setKeyboardVisible(typeof h === 'number' ? h > 0 : true);
    };
    const onHide = () => {
      if (!managed) setKeyboardVisible(false);
      cancelFocusTimers();
    };
    const subs = [
      ...(managed ? [] : showEvents.map(ev => Keyboard.addListener(ev, onShow))),
      ...hideEvents.map(ev => Keyboard.addListener(ev, onHide)),
    ];
    return () => {
      subs.forEach(s => s.remove());
    };
  }, [cancelFocusTimers, managed]);
  // Restoring a draft must never race the typing it is restoring: if the load
  // lands after the first keystroke it would wipe it, so it only applies while
  // the box is still untouched.
  const typed = useRef(false);
  const dirtyRef = useRef(false);
  const draftKeyRef = useRef(draftKey);
  draftKeyRef.current = draftKey;
  const demoRef = useRef(demo);
  demoRef.current = demo;
  const prevDraftKey = useRef<string | undefined>(draftKey);
  const inputRef = useRef<TextInput>(null);
  const ownKeys = useTerminalKeys(keyController ? undefined : keyTarget, enabled, keyController ? undefined : onLoadKeys, keyController ? undefined : onSendKey);
  const terminalKeys = keyController ?? ownKeys;
  useEffect(() => {
    if (!composeRequest) return;
    setComposing(true);
    scheduleFocusTimer(() => {
      if (!blockingPanelOpenRef.current) inputRef.current?.focus();
    }, 50);
    return () => cancelFocusTimers();
  }, [composeRequest, scheduleFocusTimer, cancelFocusTimers]);
  const keyBlocked = terminalKeys.busy || terminalKeys.uncertain;
  const [keysOpen, setKeysOpen] = useState(false);
  const [commandsOpen, setCommandsOpen] = useState(false);
  const [commandsTab, setCommandsTab] = useState<'commands' | 'skills'>('commands');
  const [commandsInitialQuery, setCommandsInitialQuery] = useState('');
  const [commandCatalog, setCommandCatalog] = useState<PaneCommandCatalog | null>(null);
  const [commandsLoading, setCommandsLoading] = useState(false);
  const [commandsError, setCommandsError] = useState<string | null>(null);
  const [selectedSkills, setSelectedSkills] = useState<{slug: string; hint: string; prefix: string}[]>([]);
  const [selectedCommand, setSelectedCommand] = useState<PaneCommand | null>(null);
  const commandsReqSeq = useRef(0);
  const keyTargetRef = useRef(keyTarget);
  keyTargetRef.current = keyTarget;
  const loadCommandsCatalog = useCallback(() => {
    if (!onLoadCommands) return;
    const reqSeq = ++commandsReqSeq.current;
    const reqTarget = keyTargetRef.current;
    setCommandsError(null);
    setCommandsLoading(true);
    void Promise.resolve()
      .then(() => onLoadCommands())
      .then(cat => {
        if (!mounted.current || commandsReqSeq.current !== reqSeq || keyTargetRef.current !== reqTarget) return;
        if (cat) {
          setCommandCatalog(cat);
          setCommandsError(null);
        } else {
          setCommandsError(lang === 'zh' ? '命令目录加载失败，请重试。' : 'Could not load commands. Try again.');
        }
      })
      .catch(() => {
        if (!mounted.current || commandsReqSeq.current !== reqSeq || keyTargetRef.current !== reqTarget) return;
        setCommandsError(lang === 'zh' ? '命令目录加载失败，请重试。' : 'Could not load commands. Try again.');
      })
      .finally(() => {
        if (mounted.current && commandsReqSeq.current === reqSeq && keyTargetRef.current === reqTarget) {
          setCommandsLoading(false);
        }
      });
  }, [lang, onLoadCommands]);
  const openCommands = (tab: 'commands' | 'skills' = 'commands', initialQuery = '') => {
    cancelFocusTimers();
    setCommandsTab(tab);
    setCommandsInitialQuery(initialQuery);
    setCommandsOpen(true);
    loadCommandsCatalog();
  };
  const shouldStageCommand = (cmd: PaneCommand): boolean => {
    const explicitArgs = typeof cmd.arguments === 'string' && cmd.arguments.trim().length > 0;
    if (cmd.requires_confirm || explicitArgs) return false;
    return Boolean(cmd.input_hint || cmd.input_hint_zh || cmd.kind === 'custom');
  };
  const handleSelectCommand = (cmd: PaneCommand) => {
    if (!enabled || !onRunCommand) return;
    const trimmed = textRef.current.trim();
    const isTriggerToken = parseInlineSlashTrigger(trimmed, false) !== null;
    if (shouldStageCommand(cmd)) {
      setSelectedSkills([]);
      setSelectedCommand(cmd);
      if (isTriggerToken) {
        dirtyRef.current = false;
        typed.current = false;
        textRef.current = '';
        setText('');
      }
      setComposing(true);
      scheduleFocusTimer(() => {
        if (!blockingPanelOpenRef.current) inputRef.current?.focus();
      }, 50);
      return;
    }
    const composerArgs = trimmed && !isTriggerToken ? trimmed : '';
    const explicitArgs = typeof cmd.arguments === 'string' && cmd.arguments.trim() ? cmd.arguments.trim() : undefined;
    void onRunCommand({
      kind: (cmd.kind as CommandPayload['kind']) || 'command',
      action: cmd.action,
      slash: cmd.slash,
      arguments: explicitArgs ?? (cmd.input_hint ? composerArgs : undefined),
      send_id: newSendId(),
    });
    if (isTriggerToken || (!explicitArgs && cmd.input_hint && composerArgs)) {
      dirtyRef.current = false;
      typed.current = false;
      textRef.current = '';
      setText('');
    }
  };
  const handleInlineSelectCommand = (cmd: PaneCommand) => {
    if (cmd.requires_confirm) {
      const zh = lang === 'zh';
      Alert.alert(
        zh ? `确认执行 ${cmd.slash}` : `Run ${cmd.slash}?`,
        (zh ? cmd.description_zh || cmd.description : cmd.description) ||
          (zh ? '确定要执行此操作吗？' : 'Are you sure you want to run this command?'),
        [
          {text: zh ? '取消' : 'Cancel', style: 'cancel'},
          {
            text: zh ? `执行 ${cmd.slash}` : `Run ${cmd.slash}`,
            style: 'destructive',
            onPress: () => handleSelectCommand(cmd),
          },
        ],
      );
      return;
    }
    handleSelectCommand(cmd);
  };
  const handleSelectSkill = (skill: PaneSkill, prefix: string) => {
    setSelectedCommand(null);
    setSelectedSkills(cur =>
      cur.some(s => s.slug === skill.slug)
        ? cur
        : [...cur, {slug: skill.slug, hint: skill.argument_hint ?? '', prefix}],
    );
    const trimmed = textRef.current.trim();
    if (parseInlineSlashTrigger(trimmed, false) !== null) {
      dirtyRef.current = false;
      typed.current = false;
      textRef.current = '';
      setText('');
    }
    setComposing(true);
    scheduleFocusTimer(() => {
      if (!blockingPanelOpenRef.current) inputRef.current?.focus();
    }, 50);
  };
  const removeSelectedSkill = (slug: string) => {
    setSelectedSkills(cur => cur.filter(s => s.slug !== slug));
  };
  const focusAfterKeys = useRef(false);
  const finishKeysDismissal = () => {
    if (!focusAfterKeys.current) return;
    focusAfterKeys.current = false;
    inputRef.current?.focus();
  };
  const openKeys = () => { cancelFocusTimers(); focusAfterKeys.current = inputRef.current?.isFocused() ?? false; Keyboard.dismiss(); terminalKeys.refresh(); setKeysOpen(true); };
  const closeKeys = () => setKeysOpen(false);
  useEffect(() => {
    setKeysOpen(false);
    focusAfterKeys.current = false;
    commandsReqSeq.current += 1;
    setCommandsOpen(false);
    setCommandCatalog(null);
    setCommandsLoading(false);
    setCommandsError(null);
    setSelectedSkills([]);
    setSelectedCommand(null);
  }, [keyTarget]);
  const applyPrefillText = useCallback(
    (nextText: string) => {
      cancelFocusTimers();
      setBlockedPrefill(null);
      typed.current = true; // a hand-off outranks a stored draft
      dirtyRef.current = true;
      textRef.current = nextText;
      lastAppliedPrefillRef.current = nextText;
      setText(nextText);
      const end = nextText.length;
      const nextSel = {start: end, end};
      pendingSelectionRef.current = nextSel;
      prefillSettledRef.current = false;
      setPendingSelection(nextSel);
      // The field only exists while composing. A hand-off into the resting key row filled
      // a box nobody could see (simulator, 2026-09-14), so open the box first.
      setComposing(true);
      const applyCaret = (
        input: (TextInput & {setSelection?: (start: number, end: number) => void}) | null,
      ) => {
        if (!input || blockingPanelOpenRef.current) return;
        input.focus();
        input.setSelection?.(end, end);
      };
      // Focus immediately if no sheet is dismissing, then re-ensure focus and end-caret
      // placement once an iOS pageSheet dismissal (~350ms) finishes.
      scheduleFocusTimer(() => {
        applyCaret(
          inputRef.current as (TextInput & {setSelection?: (start: number, end: number) => void}) | null,
        );
      }, 60);
      const settleMs = Platform.OS === 'ios' ? 380 : 120;
      scheduleFocusTimer(() => {
        prefillSettledRef.current = true;
        if (blockingPanelOpenRef.current) return;
        const input = inputRef.current as (TextInput & {setSelection?: (start: number, end: number) => void}) | null;
        if (input && !input.isFocused?.()) {
          applyCaret(input);
          scheduleFocusTimer(() => {
            clearPendingSelection();
          }, 60);
        } else if (pendingSelectionRef.current) {
          input?.setSelection?.(end, end);
          clearPendingSelection();
        }
      }, settleMs);
    },
    [cancelFocusTimers, clearPendingSelection, scheduleFocusTimer],
  );
  const prefillText = prefill?.text;
  const prefillAt = prefill?.at;
  useEffect(() => {
    if (!prefillText) return;
    const existing = textRef.current;
    const hasProtectedDraft =
      existing.trim().length > 0 &&
      existing !== prefillText &&
      existing !== lastAppliedPrefillRef.current;
    if (hasProtectedDraft) {
      setBlockedPrefill({text: prefillText, at: prefillAt ?? Date.now()});
      setComposing(true);
      return;
    }
    applyPrefillText(prefillText);
    return () => {
      cancelFocusTimers();
    };
  }, [prefillAt, prefillText, applyPrefillText, cancelFocusTimers]);
  const restored = useRef<number | undefined>(undefined);
  useEffect(() => {
    if (!restore || restored.current === restore.at) return;
    restored.current = restore.at;
    typed.current = true;
    dirtyRef.current = true;
    if (restore.text) {
      setText(current => {
        const next = current === restore.text ? current : current ? `${current}\n\n${restore.text}` : restore.text;
        textRef.current = next;
        return next;
      });
    }
    setComposing(true);
    scheduleFocusTimer(() => {
      if (!blockingPanelOpenRef.current) inputRef.current?.focus();
    }, 50);
    return () => cancelFocusTimers();
  }, [restore, scheduleFocusTimer, cancelFocusTimers]);
  // Staged attachments (iMessage-style): picked/edited but NOT uploaded yet. They
  // upload on SEND, together with the typed text — never on pick. `sending` guards
  // the upload; `progress` is the per-attachment fraction; `sendError` surfaces a
  // failure so nothing is lost and the user can retry.
  const [attachments, setAttachments] = useState<Attachment[]>([]);
  useEffect(() => {
    const oldKey = prevDraftKey.current;
    const keyChanged = oldKey !== draftKey;
    prevDraftKey.current = draftKey;
    if (keyChanged) {
      const oldParts = parseDraftKey(oldKey);
      const newParts = parseDraftKey(draftKey);
      const sessionResolved =
        !!oldParts &&
        !!newParts &&
        oldParts.server === newParts.server &&
        oldParts.pane === newParts.pane &&
        oldParts.session === '' &&
        newParts.session !== '';
      if (sessionResolved) {
        // Keep in-memory text and staged attachments when a pane binds its session_id.
        if (!demo && oldKey && draftKey) {
          if (typed.current || textRef.current.length > 0) {
            dirtyRef.current = false;
            const snapshot = textRef.current;
            void mutateDrafts(m => {
              const now = Date.now();
              return putDraft(putDraft(m, oldKey, '', now), draftKey, snapshot, now);
            });
            return;
          }
          let alive = true;
          loadDrafts().then(m => {
            const now = Date.now();
            const bound = getDraft(m, draftKey, now);
            const unbound = getDraft(m, oldKey, now);
            const chosen = bound || unbound;
            if (alive && chosen && !typed.current) {
              textRef.current = chosen;
              setText(chosen);
            }
            if (!bound && unbound) {
              void mutateDrafts(cur => putDraft(putDraft(cur, oldKey, '', now), draftKey, unbound, now));
            }
          });
          return () => {
            alive = false;
          };
        }
        return;
      }
      // A later return to the same pane must not revive its old picker.
      if (libraryRead.current) libraryRead.current.cancelled = true;
      if (!demo && oldKey && dirtyRef.current) {
        dirtyRef.current = false;
        const snapshot = textRef.current;
        void mutateDrafts(m => putDraft(m, oldKey, snapshot, Date.now()));
      }
      typed.current = false;
      dirtyRef.current = false;
      textRef.current = '';
      lastAppliedPrefillRef.current = null;
      setBlockedPrefill(null);
      cancelFocusTimers();
      clearPendingSelection();
      setText('');
      setAttachments([]);
      setSelectedSkills([]);
      setSelectedCommand(null);
      setCommandCatalog(null);
      setProgress({});
      setFailedUpload(null);
      setSendError(null);
    }
    if (!draftKey || demo) return;
    let alive = true;
    loadDrafts().then(m => {
      const d = getDraft(m, draftKey, Date.now());
      if (alive && d && !typed.current) {
        textRef.current = d;
        setText(d);
      }
    });
    return () => {
      alive = false;
    };
  }, [draftKey, demo, clearPendingSelection, cancelFocusTimers]);
  // Persisted a beat after you stop typing, not per keystroke: a draft only has
  // to survive leaving the screen, and this runs only when the user actually edited.
  useEffect(() => {
    if (!draftKey || demo || !typed.current || !dirtyRef.current) return;
    const key = draftKey;
    const snapshot = text;
    const id = setTimeout(() => {
      dirtyRef.current = false;
      void mutateDrafts(m => putDraft(m, key, snapshot, Date.now()));
    }, 400);
    return () => clearTimeout(id);
  }, [text, draftKey, demo]);
  // Flush any dirty unsaved draft immediately on unmount before the 400ms timer expires.
  useEffect(() => () => {
    const key = draftKeyRef.current;
    if (key && !demoRef.current && dirtyRef.current) {
      dirtyRef.current = false;
      const snapshot = textRef.current;
      void mutateDrafts(m => putDraft(m, key, snapshot, Date.now()));
    }
  }, []);
  const [sending, setSending] = useState(false);
  const sendInFlight = useRef(false);
  const libraryRead = useRef<{cancelled: boolean} | null>(null);
  const [reading, setReading] = useState<'photo' | 'video' | null>(null);
  const [progress, setProgress] = useState<Record<string, UploadState>>({});
  const [failedUpload, setFailedUpload] = useState<string | null>(null);
  const [sendError, setSendError] = useState<string | null>(null);
  const attachId = useRef(0);
  const [markupUri, setMarkupUri] = useState<string | null>(null);
  const editingImage = useRef(false);
  useEffect(() => {editingImage.current = !!markupUri;}, [markupUri]);
  const clipboardOriginal = useRef<string | null>(null);
  const clipboardReading = useRef(false);
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      if (editingImage.current) Diag.warn('photo.editor.unmounted', 'Composer closed while editing a photo');
      releaseClipboardImage(clipboardOriginal.current);
    };
  }, []);
  // Which STAGED attachment the editor is working on. Null means the image is not staged
  // yet (the paste path), and finishing adds it rather than replacing anything.
  const [markupFor, setMarkupFor] = useState<string | null>(null);
  const focusAfterMarkup = useRef(false);
  const finishMarkupDismissal = () => {
    if (mounted.current && markupUri) {
      Diag.warn('photo.editor.dismissed', 'Photo editor dismissed without Cancel or Done');
      return;
    }
    releaseClipboardImage(clipboardOriginal.current);
    clipboardOriginal.current = null;
    if (!focusAfterMarkup.current) return;
    focusAfterMarkup.current = false;
    inputRef.current?.focus();
  };
  const [snippets, setSnippets] = useState<string[]>([]);
  const [snippetsOpen, setSnippetsOpen] = useState(false); // the picker sheet
  const [manageSnippets, setManageSnippets] = useState(false);
  const [fullCompose, setFullCompose] = useState(false); // B3 ②: full-screen editor
  const [attachOpen, setAttachOpen] = useState(false); // the branded attach bottom sheet
  const [store, setStore] = useState<HistoryStore>(emptyStore);
  const [historyOpen, setHistoryOpen] = useState(false);
  // Moshi-style: the composer rests as a single key row; the text field +
  // keyboard appear only when you tap the ⌨ key (and collapse again with ▾). This
  // keeps the terminal full-height and stops an accidental tap from popping the
  // keyboard. Any action that needs the field (snippets/history/attach) opens it.
  const [composing, setComposing] = useState(false);
  const panelOpen = fullCompose || keysOpen || commandsOpen || attachOpen || !!reading || !!markupUri;
  blockingPanelOpenRef.current = panelOpen;
  const blockingPanelMountedRef = useRef(false);
  useEffect(() => {
    if (!blockingPanelMountedRef.current) {
      blockingPanelMountedRef.current = true;
      return;
    }
    if (panelOpen || !composing) {
      cancelFocusTimers();
    }
  }, [panelOpen, composing, cancelFocusTimers]);
  useEffect(() => {
    if (!fullCompose) {
      clearFullComposeSelection();
      return;
    }
    const end = textRef.current.length;
    const nextSel = {start: end, end};
    fullComposeSelectionRef.current = nextSel;
    fullComposeSettledRef.current = false;
    setFullComposeSelection(nextSel);
    const id = setTimeout(() => {
      fullComposeSettledRef.current = true;
      const input = fullComposeInputRef.current as
        | (TextInput & {setSelection?: (start: number, end: number) => void})
        | null;
      input?.setSelection?.(end, end);
      clearFullComposeSelection();
    }, 60);
    return () => clearTimeout(id);
  }, [fullCompose, clearFullComposeSelection]);
  // A control key may have no visible effect until the remote pane redraws (or at all,
  // for navigation at a boundary). Keep a short in-place acknowledgement after release.
  // This confirms the LOCAL tap; server failures still use the parent's SendFailedBar.
  const [tappedKey, setTappedKey] = useState<string | null>(null);
  const tappedKeyTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => () => {
    if (tappedKeyTimer.current !== null) clearTimeout(tappedKeyTimer.current);
  }, []);
  const openCompose = () => setComposing(true);
  // ⌘K (keys/keymap): open the field, or re-focus it immediately when already open.
  useEffect(() => KeyBus.on('composer.focus', () => {
    setComposing(true);
    inputRef.current?.focus();
  }), []);
  useModalEscape(fullCompose, () => setFullCompose(false));

  useEffect(() => {
    loadSnippets().then(setSnippets);
    if (demo) setStore({scopes: {}, recent: demoInputHistory(lang === 'zh')});
    else loadHistory().then(setStore);
  }, [demo, lang]);

  // In Demo, history persistence is a no-op — typing in the sample world must never
  // reach (or grow) the real input-history store.
  const persistHistory = (next: HistoryStore) => {
    if (!demo) saveHistory(next);
  };
  // What the picker shows: this scope's entries first, the cross-scope tail below.
  const history = historyFor(store, historyScope ?? 'default');
  const updateSnippets = (list: string[]) => {
    setSnippets(list);
    saveSnippets(list);
  };
  // Double-submit guard: iOS fires onSubmitEditing TWICE with blurOnSubmit=false
  // (notably after voice dictation) → the message was sent twice. But the ↑ button
  // fires once per tap, so debouncing it too was WRONG: a legit rapid second message
  // via the button (within 600ms of the last send) got silently dropped — the "text
  // didn't send; tap Return a beat later and it goes" report. So the debounce is now
  // scoped to the Return path only (see dropDoubleSubmit); the button never debounces.
  const lastSubmit = useRef(0);
  const send = (p: SendPayload) => {
    if (enabled && !terminalKeys.isBlocked() && onSend) onSend(p);
  };
  const pressControlKey = (key: string) => {
    if (!enabled || !onSend || terminalKeys.isBlocked()) return;
    if (!terminalKeys.legacy(key)) onSend({key});
    Haptics.select();
    setTappedKey(key);
    if (tappedKeyTimer.current !== null) clearTimeout(tappedKeyTimer.current);
    tappedKeyTimer.current = setTimeout(() => {
      tappedKeyTimer.current = null;
      setTappedKey(null);
    }, 750);
  };
  // Send = upload every staged attachment (with progress), THEN send one message
  // combining the uploaded paths + the typed text. On an upload failure nothing is
  // cleared — the text + attachments stay staged and `sendError` invites a retry.
  // `fromSubmit` = triggered by Return (onSubmitEditing); the ↑ button passes false.
  const sendText = async (fromSubmit = false, keepKeyboard = false): Promise<boolean> => {
    // Disabled remote input must not upload attachments, save send history or
    // clear a local draft when Return/captured callbacks are invoked.
    if (!enabled || !onSend) return false;
    if (terminalKeys.isBlocked()) return false;
    if (sending || sendInFlight.current || libraryRead.current) return false;
    const body = text.trim();
    if (!body && attachments.length === 0 && selectedSkills.length === 0 && !selectedCommand) return false;
    const now = Date.now();
    if (dropDoubleSubmit(fromSubmit, now, lastSubmit.current)) return false;
    if (fromSubmit) lastSubmit.current = now;
    const startDraftKey = draftKeyRef.current;
    const sentAttachmentIDs = new Set(attachments.map(a => a.id));
    const skillsToSend = selectedSkills.slice();
    const commandToSend = selectedCommand;

    let paths: string[] = [];
    if (attachments.length > 0) {
      if (!onUpload) return false;
      sendInFlight.current = true;
      setSending(true);
      setSendError(null);
      setProgress({});
      setFailedUpload(null);
      // Keep captured callbacks out of the upload lane too; state alone updates
      // after render. Always release both guards when the upload settles.
      let uploaded: Awaited<ReturnType<typeof uploadAll>>;
      try {
        uploaded = await uploadAll(attachments, onUpload, (id, f) => {
          if (!mounted.current || draftKeyRef.current !== startDraftKey) return;
          setProgress(p => ({...p, [id]: {phase: f >= 1 ? 'processing' : 'uploading', fraction: f}}));
        }, (id, state) => {
          if (!mounted.current || draftKeyRef.current !== startDraftKey) return;
          setProgress(p => ({...p, [id]: state}));
        }, id => {
          if (!mounted.current || draftKeyRef.current !== startDraftKey) return;
          setFailedUpload(id);
        });
      } finally {
        sendInFlight.current = false;
        if (mounted.current) setSending(false);
      }
      if (!mounted.current || draftKeyRef.current !== startDraftKey) return false;
      if ('error' in uploaded) {
        setSendError(uploadFailureText(uploaded.error, lang === 'zh'));
        return false; // keep text + attachments staged for a retry
      }
      paths = uploaded.paths;
    }

    const parts: string[] = [];
    if (body) parts.push(body);
    if (paths.length) parts.push(paths.join('\n'));
    if (commandToSend && onRunCommand) {
      const argText = parts.join('\n').trim();
      void onRunCommand({
        kind: (commandToSend.kind as CommandPayload['kind']) || 'command',
        action: commandToSend.action,
        slash: commandToSend.slash,
        arguments: argText || undefined,
        send_id: newSendId(),
      });
    } else if (skillsToSend.length > 0 && onRunCommand) {
      void onRunCommand({
        kind: 'skill',
        skills: skillsToSend.map(s => s.slug),
        prompt: parts.join('\n'),
        send_id: newSendId(),
      });
    } else if (
      inputMode !== 'terminal' &&
      onRunCommand &&
      paths.length === 0 &&
      commandCatalog?.commands?.length &&
      body &&
      !body.includes('\n') &&
      !body.includes('\r')
    ) {
      const m = /^\/([A-Za-z0-9._:-]+)(?:\s+([\s\S]+))?$/.exec(body.trim());
      const head = m ? `/${m[1].toLowerCase()}` : '';
      const argPart = m?.[2]?.trim() ?? '';
      const matched = head
        ? commandCatalog.commands.find((c: PaneCommand) => (c.slash || '').trim().toLowerCase() === head)
        : undefined;
      if (matched && (!matched.requires_confirm || !argPart)) {
        if (matched.requires_confirm) {
          handleInlineSelectCommand(matched);
          return false;
        }
        void onRunCommand({
          kind: (matched.kind as CommandPayload['kind']) || 'command',
          action: matched.action,
          slash: matched.slash,
          arguments: argPart || undefined,
          send_id: newSendId(),
        });
      } else {
        send({
          text: parts.join('\n'),
          enter: true,
        });
      }
    } else {
      send({
        text: parts.join('\n'),
        enter: true,
        ...(inputMode === 'terminal' ? {mode: 'terminal'} : {}),
      });
    }
    if (body) {
      setStore(h => {
        const next = pushHistory(h, historyScope ?? 'default', body, Date.now());
        persistHistory(next);
        return next;
      });
    }
    dirtyRef.current = false;
    typed.current = false;
    textRef.current = '';
    lastAppliedPrefillRef.current = null;
    setBlockedPrefill(null);
    cancelFocusTimers();
    clearPendingSelection();
    setText('');
    setSelectedSkills([]);
    setSelectedCommand(null);
    if (draftKey && !demo) {
      const key = draftKey;
      void mutateDrafts(m => putDraft(m, key, '', Date.now()));
    }
    setAttachments(current => current.filter(a => !sentAttachmentIDs.has(a.id)));
    setProgress({});
    setSendError(null);
    // Collapse the soft keyboard once the message is on its way; hardware keyboard
    // ⌘⏎ keeps focus in the composer so back-to-back messages stay fluid on iPad.
    if (!keepKeyboard) Keyboard.dismiss();
    return true;
  };

  // Paste is image-aware: if the clipboard holds an image, open the markup editor
  // (annotate → upload → reference by path); otherwise paste the text string.
  const paste = async () => {
    if (clipboardReading.current) return;
    clipboardReading.current = true;
    let s = '';
    try {
      const uri = await clipboardImageUri();
      if (uri) {
        if (!mounted.current) {releaseClipboardImage(uri);return;}
        clipboardOriginal.current = uri;
        setMarkupUri(uri);
        return;
      }
      try {
        s = await Clipboard.getString();
      } catch {
        return;
      }
    } catch {
      if (mounted.current) setSendError(lang === 'zh' ? '无法读取这张剪贴板图片，请从相册或文件添加。' : 'Could not read this clipboard image. Add it from Photo Library or File.');
      return;
    } finally {clipboardReading.current = false;}
    if (s && mounted.current) {
      typed.current = true;
      dirtyRef.current = true;
      setText(t => {
        const next = t ? t + s : s;
        textRef.current = next;
        return next;
      });
      openCompose();
    }
  };

  // Stage a picked/edited item WITHOUT uploading (upload happens on send). Reveal the
  // input so the thumbnail + field appear together, ready for a caption.
  const addAttachment = (uri: string, name: string, type: string, isImage: boolean) => {
    setAttachments(a => [...a, {id: String(attachId.current++), uri, name, type, isImage}]);
    setSendError(null);
    openCompose();
  };
  const removeAttachment = (id: string) => {
    setAttachments(a => a.filter(x => x.id !== id));
    setProgress(p => {
      const next = {...p};
      delete next[id];
      return next;
    });
    setSendError(null);
  };

  // Attach → a branded bottom sheet (AttachSheet). Nothing uploads until send.
  //
  // One photo retains editor-first. A batch stages together without an editor queue;
  // each thumbnail remains editable in place before Send.
  const editPhoto = (a: {uri?: string}) => {
    if (a.uri) setMarkupUri(a.uri); // markupFor stays null — onDone STAGES it
  };
  const pickLibrary = async (kind: 'photo' | 'video') => {
    if (!mounted.current || draftKey !== draftKeyRef.current || libraryRead.current || sendInFlight.current || sending) return;
    const read = {cancelled: false};
    libraryRead.current = read;
    setReading(kind);
    const zh = lang === 'zh';
    const failure = kind === 'video'
      ? (zh ? '无法读取视频，请重新选择。' : 'Could not read the video. Choose it again.')
      : (zh ? '无法读取照片，请重新选择。' : 'Could not read the photos. Choose them again.');
    try {
      const r = await launchImageLibrary(kind === 'video'
        ? {mediaType: 'video', selectionLimit: 1}
        : {mediaType: 'photo', quality: 0.8, selectionLimit: 0});
      if (!mounted.current || read.cancelled || r.didCancel) return;
      if (r.errorCode) return setSendError(failure);
      if (kind === 'video') {
        const clip = libraryVideo(r.assets);
        if (clip === 'too-large') {
          return setSendError(zh ? '视频超过 30 MB，请剪短后再添加。' : 'Video exceeds 30 MB. Trim it and try again.');
        }
        if (clip === 'unreadable') return setSendError(failure);
        addAttachment(clip.uri, clip.name, clip.type, false);
        return;
      }
      const photos = (r.assets ?? []).filter(a => !!a.uri);
      if (photos.length === 1) editPhoto(photos[0]);
      else if (photos.length > 1) {
        const batch = photos.map(a => ({id: String(attachId.current++), uri: a.uri!, name: a.fileName || 'photo.jpg', type: a.type || 'image/jpeg', isImage: true}));
        setAttachments(a => [...a, ...batch]);
        setSendError(null);
        openCompose();
      }
    } catch {
      if (mounted.current && !read.cancelled) setSendError(failure);
    } finally {
      libraryRead.current = null;
      if (mounted.current) setReading(null);
    }
  };
  const takePhoto = async () => {
    try {
      if (!await cameraPermission()) { setSendError(cameraFailureText('permission', lang === 'zh')); return; }
      const r = await launchCamera({mediaType: 'photo', quality: 0.8, saveToPhotos: false});
      if (r.assets?.[0]) editPhoto(r.assets[0]);
      else if (r.errorCode) setSendError(cameraFailureText(r.errorCode, lang === 'zh'));
    } catch {
      // cancelled or unsupported — ignore.
    }
  };
  const pickFile = async () => {
    try {
      const [f]: any = await pick();
      if (f?.uri) addAttachment(f.uri, f.name ?? 'file', f.type ?? 'application/octet-stream', false);
    } catch {
      // cancelled or unsupported — ignore.
    }
  };

  // The key row (context shortcuts + control keys + arrows + snippets). Always
  // visible — when composing it sits just above the input field, so the special
  // keys AND the ▾ dismiss stay reachable while the keyboard is up.
  // Resting row — decluttered + grouped: ⌨ | Tab ↑ ↓ ⏎ ⌫ Ctrl-C Esc | 常用语▾ 历史.
  // Waiting responses live in the ApprovalCard (real /api/options choices), never
  // as hardcoded keys here. Snippets are a picker (not a flat list); attach/
  // compose/paste live in the input row + attach sheet; directional keypads were
  // removed.
  // Measure the actual pane (including split view). Keep the interrupt key
  // in the next scroll group on phones, with a full target for every key.
  const [keyWidth, setKeyWidth] = useState(0);
  const compactKeys = keyWidth > 0 && keyWidth < 600;
  const firstGroup = keyWidth < 360 ? 4 : 5;
  const controlKey = (k: typeof CONTROL_KEYS[number]) => (
    <ComposerKey pal={pal} key={k.label} glyph={k.glyph} onPress={() => pressControlKey(k.key)}
      spoken={k.spoken?.[lang === 'zh' ? 1 : 0]}
      acknowledged={tappedKey === k.key} disabled={!enabled || !onSend || keyBlocked}
      testID={`${TestIds.composer.controlKey}-${k.key}`}>
      {k.label}
    </ComposerKey>
  );
  const renderKeys = () => (
    <ScrollView
      horizontal
      style={styles.keyScroll}
      onLayout={event => setKeyWidth(Math.floor(event.nativeEvent.layout.width))}
      keyboardShouldPersistTaps="always"
      contentContainerStyle={styles.keys}>
      <View style={[styles.primaryKeys, compactKeys && styles.compactKeys, compactKeys && {minWidth: keyWidth - 16}]}>
        <ComposerKey pal={pal} onPress={() => setComposing(c => !c)} icon activeBg={composing} testID={TestIds.composer.keyboard}
          spoken={composing ? (lang === 'zh' ? '收起键盘' : 'Hide keyboard') : (lang === 'zh' ? '打开键盘' : 'Open keyboard')}>
          {composing ? (
            <KeyboardDismissIcon size={28} color="#fff" />
          ) : (
            <KeyboardIcon size={28} color={pal.fg2} />
          )}
        </ComposerKey>
        <View style={[styles.sep, {backgroundColor: pal.divider}]} />
        <ComposerKey pal={pal} onPress={openKeys} testID="composer-terminal-keys" spoken={lang === 'zh' ? '打开终端按键' : 'Open terminal keys'}>
          {lang === 'zh' ? '按键' : 'Keys'}
        </ComposerKey>
        {CONTROL_KEYS.slice(0, firstGroup).map(controlKey)}
      </View>
      {CONTROL_KEYS.slice(firstGroup).map(controlKey)}
      <View style={[styles.sep, {backgroundColor: pal.divider}]} />
      <ComposerKey
        pal={pal}
        onPress={() => setSnippetsOpen(true)}
        testID={TestIds.composer.snippets}
        trailing={<DisclosureChevron open={snippetsOpen} prose color={pal.fg2} />}>
        {lang === 'zh' ? '常用语' : 'Quick replies'}
      </ComposerKey>
      <ComposerKey pal={pal} onPress={() => setHistoryOpen(true)} icon testID={TestIds.composer.history}
        spoken={lang === 'zh' ? '输入历史' : 'Input history'}>
        <HistoryIcon size={28} color={pal.fg2} />
      </ComposerKey>
    </ScrollView>
  );

  // attach + free input + send — shown while composing (tap ⌨ to reveal). The
  // TextInput auto-focuses on mount so the keyboard rises exactly then; on iOS the
  // reader follows the keyboard frame. Staged
  // attachments show as a thumbnail strip ABOVE the input (the field wraps below),
  // with upload feedback on each thumbnail and a × to remove before sending.
  const canSend =
    !keyBlocked &&
    !reading &&
    (text.trim().length > 0 || attachments.length > 0 || selectedSkills.length > 0 || selectedCommand !== null);
  const inlineTrigger = useMemo(
    () =>
      (onLoadCommands || onRunCommand) && enabled && !commandsOpen
        ? parseInlineSlashTrigger(text, selectedCommand !== null)
        : null,
    [commandsOpen, enabled, onLoadCommands, onRunCommand, selectedCommand, text],
  );
  useEffect(() => {
    if (inlineTrigger && !commandCatalog && !commandsLoading && !commandsError && onLoadCommands) {
      loadCommandsCatalog();
    }
  }, [commandCatalog, commandsError, commandsLoading, inlineTrigger, loadCommandsCatalog, onLoadCommands]);
  const inlineFiltered = useMemo(
    () => (inlineTrigger ? filterInlineSlashItems(commandCatalog, inlineTrigger, 8) : {items: [], totalMatches: 0}),
    [commandCatalog, inlineTrigger],
  );
  const activeSkillHint = selectedSkills.reduce((acc, s) => s.hint || acc, '');
  const activeCommandHint = selectedCommand
    ? (lang === 'zh' ? selectedCommand.input_hint_zh || selectedCommand.input_hint : selectedCommand.input_hint) ||
      (lang === 'zh' ? '可选：输入参数或说明…' : 'Optional arguments or prompt…')
    : '';
  const inputPlaceholder = selectedCommand
    ? activeCommandHint
    : selectedSkills.length > 0
      ? (activeSkillHint || (lang === 'zh' ? '输入要交给技能执行的任务说明…' : 'Describe the task for the selected skill(s)…'))
      : (lang === 'zh' ? '输入消息或 /…' : 'Message or /…');
  const selectedCommandKey = selectedCommand
    ? selectedCommand.action || selectedCommand.slash.replace(/^\//, '')
    : '';
  const renderInputRow = () => (
    <View>
      {(selectedCommand !== null || selectedSkills.length > 0) && (
        <ScrollView
          horizontal
          showsHorizontalScrollIndicator={false}
          keyboardShouldPersistTaps="always"
          testID="composer-skill-chips"
          contentContainerStyle={styles.skillChipStrip}>
          {selectedCommand && (
            <View
              key={`cmd:${selectedCommand.id}`}
              testID={`command-chip-${selectedCommandKey}`}
              style={[styles.skillChip, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <Text style={[styles.skillChipText, {color: pal.fg}]}>{selectedCommand.slash}</Text>
              <TouchableOpacity
                testID={`command-chip-remove-${selectedCommandKey}`}
                accessibilityRole="button"
                accessibilityLabel={lang === 'zh' ? `移除命令 ${selectedCommand.slash}` : `Remove command ${selectedCommand.slash}`}
                hitSlop={{top: 11, bottom: 11, left: 11, right: 11}}
                onPress={() => setSelectedCommand(null)}
                style={styles.skillChipRemove}>
                <Text style={[styles.skillChipRemoveText, {color: pal.fg2}]}>×</Text>
              </TouchableOpacity>
            </View>
          )}
          {selectedSkills.map(sk => (
            <View
              key={sk.slug}
              testID={`skill-chip-${sk.slug}`}
              style={[styles.skillChip, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <Text style={[styles.skillChipText, {color: pal.fg}]}>{`${sk.prefix}${sk.slug}`}</Text>
              <TouchableOpacity
                testID={`skill-chip-remove-${sk.slug}`}
                accessibilityRole="button"
                accessibilityLabel={lang === 'zh' ? `移除技能 ${sk.slug}` : `Remove skill ${sk.slug}`}
                hitSlop={{top: 11, bottom: 11, left: 11, right: 11}}
                onPress={() => removeSelectedSkill(sk.slug)}
                style={styles.skillChipRemove}>
                <Text style={[styles.skillChipRemoveText, {color: pal.fg2}]}>×</Text>
              </TouchableOpacity>
            </View>
          ))}
        </ScrollView>
      )}
      {inlineTrigger && (
        <View
          testID="composer-slash-popover"
          style={[styles.slashPopover, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
          {commandsLoading && !commandCatalog ? (
            <View style={styles.slashStatusRow}>
              <Text style={[styles.slashStatusText, {color: pal.fg2}]}>
                {lang === 'zh' ? '正在加载命令与技能…' : 'Loading commands & skills…'}
              </Text>
            </View>
          ) : commandsError && !commandCatalog ? (
            <View style={styles.slashStatusRow}>
              <Text style={[styles.slashStatusText, {color: pal.fg2}]} numberOfLines={1}>
                {commandsError}
              </Text>
              <TouchableOpacity
                testID="inline-slash-retry"
                accessibilityRole="button"
                onPress={loadCommandsCatalog}
                style={[styles.slashFooterBtn, {backgroundColor: pal.bg, borderColor: pal.divider}]}>
                <Text style={[styles.slashHintText, {color: pal.fg}]}>
                  {lang === 'zh' ? '重试' : 'Retry'}
                </Text>
              </TouchableOpacity>
            </View>
          ) : inlineFiltered.items.length === 0 ? (
            <View style={styles.slashStatusRow}>
              <Text style={[styles.slashStatusText, {color: pal.fg2}]}>
                {lang === 'zh' ? '没有匹配项，可直接发送' : 'No matching items — send directly'}
              </Text>
            </View>
          ) : (
            <ScrollView
              style={styles.slashList}
              keyboardShouldPersistTaps="always"
              nestedScrollEnabled>
              {inlineFiltered.items.map(entry => {
                if (entry.type === 'command') {
                  const cmd = entry.cmd;
                  const cmdKey = cmd.action || cmd.slash.replace(/^\//, '');
                  const desc =
                    lang === 'zh'
                      ? cmd.title_zh || cmd.title || cmd.description_zh || cmd.description
                      : cmd.title || cmd.description;
                  return (
                    <TouchableOpacity
                      key={`cmd:${cmd.id}`}
                      testID={`inline-command-item-${cmdKey}`}
                      accessibilityRole="button"
                      onPress={() => handleInlineSelectCommand(cmd)}
                      style={styles.slashRow}>
                      <Text
                        style={[
                          styles.slashSlug,
                          {color: cmd.requires_confirm ? '#EF4444' : pal.fg},
                        ]}>
                        {cmd.slash}
                      </Text>
                      {cmd.interactive_tui ? (
                        <View style={[styles.slashBadge, {borderColor: pal.divider}]}>
                          <Text style={[styles.slashBadgeText, {color: pal.fg2}]}>TUI</Text>
                        </View>
                      ) : cmd.source === 'project' ? (
                        <View style={[styles.slashBadge, {borderColor: pal.divider}]}>
                          <Text style={[styles.slashBadgeText, {color: pal.fg2}]}>
                            {lang === 'zh' ? '项目' : 'Project'}
                          </Text>
                        </View>
                      ) : null}
                      {!!desc && (
                        <Text style={[styles.slashDesc, {color: pal.fg2}]} numberOfLines={1}>
                          {desc}
                        </Text>
                      )}
                    </TouchableOpacity>
                  );
                }
                const sk = entry.skill;
                return (
                  <TouchableOpacity
                    key={`skill:${sk.slug}`}
                    testID={`inline-skill-item-${sk.slug}`}
                    accessibilityRole="button"
                    onPress={() => handleSelectSkill(sk, entry.prefix)}
                    style={styles.slashRow}>
                    <Text style={[styles.slashSlug, {color: pal.fg}]}>
                      {`${entry.prefix}${sk.slug}`}
                    </Text>
                    <View style={[styles.slashBadge, {borderColor: pal.divider}]}>
                      <Text style={[styles.slashBadgeText, {color: pal.fg2}]}>
                        {lang === 'zh' ? '技能' : 'Skill'}
                      </Text>
                    </View>
                    {!!(sk.description || sk.name) && (
                      <Text style={[styles.slashDesc, {color: pal.fg2}]} numberOfLines={1}>
                        {sk.description || sk.name}
                      </Text>
                    )}
                  </TouchableOpacity>
                );
              })}
            </ScrollView>
          )}
          <View style={[styles.slashFooter, {borderTopColor: pal.divider, backgroundColor: pal.bg}]}>
            <TouchableOpacity
              testID="composer-slash-hint"
              accessibilityRole="button"
              onPress={() =>
                openCommands(
                  inlineTrigger.mode === 'skills' ? 'skills' : 'commands',
                  inlineTrigger.query
                    ? inlineTrigger.mode === 'skills'
                      ? inlineTrigger.query
                      : `/${inlineTrigger.query}`
                    : '',
                )
              }
              style={[styles.slashFooterBtn, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <Text style={[styles.slashHintText, {color: pal.fg}]}>
                {inlineTrigger.mode === 'skills'
                  ? inlineFiltered.totalMatches > inlineFiltered.items.length
                    ? lang === 'zh'
                      ? `查看全部技能（${inlineFiltered.totalMatches}）→`
                      : `Browse all skills (${inlineFiltered.totalMatches}) →`
                    : lang === 'zh'
                      ? '查看全部技能 →'
                      : 'Browse all skills →'
                  : inlineFiltered.totalMatches > inlineFiltered.items.length
                    ? lang === 'zh'
                      ? `查看全部（${inlineFiltered.totalMatches}）→`
                      : `Browse all (${inlineFiltered.totalMatches}) →`
                    : lang === 'zh'
                      ? '查看全部命令与技能 →'
                      : 'Browse all commands & skills →'}
              </Text>
            </TouchableOpacity>
          </View>
        </View>
      )}
      {attachments.length > 0 && (
        <ScrollView
          horizontal
          showsHorizontalScrollIndicator={false}
          keyboardShouldPersistTaps="always"
          contentContainerStyle={styles.thumbStrip}>
          {attachments.map(att => (
            <View key={att.id} testID={`attach-thumbnail-${att.id}`} style={[styles.thumbWrap, {backgroundColor: pal.surface}]}>
              <View style={[styles.thumbPreview, {borderColor: pal.divider}]}>
              {att.isImage ? (
                // Tap to annotate. This is where the markup editor lives now that it is
                // not in front of every photo: on the thing you would annotate.
                <TouchableOpacity
                  activeOpacity={0.8}
                  disabled={sending}
                  style={styles.thumbPreviewButton}
                  testID={`attach-annotate-${att.id}`}
                  accessibilityLabel={lang === 'zh' ? `标注 ${att.name}` : `Annotate ${att.name}`}
                  onPress={() => {
                    setFailedUpload(null);
                    setSendError(null);
                    setMarkupFor(att.id);
                    setMarkupUri(att.uri);
                  }}>
                  <Image source={{uri: att.uri}} style={styles.thumbImg} resizeMode="cover" />
                </TouchableOpacity>
              ) : (
                <View style={styles.thumbFile}>
                  {att.type.startsWith('video/') ? <VideoIcon size={20} color={pal.fg2} /> : <FileIcon size={20} color={pal.fg2} />}
                  <Text numberOfLines={1} style={[styles.thumbName, {color: pal.fg2}]}>
                    {att.name}
                  </Text>
                </View>
              )}
              {(sending || failedUpload != null) && <AttachmentUploadStatus attachment={att} state={progress[att.id]}
                failed={failedUpload === att.id} lang={lang} onRetry={enabled && onSend && onUpload && canSend ? () => {void sendText();} : undefined} />}
              </View>
              {!sending && (
                  <TouchableOpacity
                    onPress={() => {if (failedUpload === att.id) setFailedUpload(null); removeAttachment(att.id);}}
                    testID={`attach-remove-${att.id}`}
                    accessibilityLabel={lang === 'zh' ? `移除 ${att.name}` : `Remove ${att.name}`}
                    style={styles.thumbRemove}>
                    <View pointerEvents="none" style={styles.thumbRemoveMark}><Text style={styles.thumbRemoveX}>×</Text></View>
                  </TouchableOpacity>
              )}
            </View>
          ))}
        </ScrollView>
      )}
      {reading && (
        <Text testID={`composer-${reading}-reading`} accessibilityLiveRegion="polite" style={{color: pal.fg2, fontSize: 12, lineHeight: 18, marginHorizontal: 12, marginBottom: 4}}>
          {reading === 'video'
            ? (lang === 'zh' ? '正在读取视频…' : 'Reading video…')
            : (lang === 'zh' ? '正在读取照片…' : 'Reading photos…')}
        </Text>
      )}
      {blockedPrefill && (
        <View
          testID="composer-prefill-notice"
          style={[styles.prefillNotice, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
          <Text style={[styles.prefillNoticeText, {color: pal.fg2}]}>
            {lang === 'zh'
              ? '已保留当前草稿，未覆盖你正在输入的内容。'
              : 'Kept your current draft instead of replacing it.'}
          </Text>
          <View style={styles.prefillNoticeActions}>
            <TouchableOpacity
              testID="composer-prefill-replace"
              accessibilityRole="button"
              onPress={() => applyPrefillText(blockedPrefill.text)}
              style={[styles.prefillNoticeBtn, {backgroundColor: pal.bg, borderColor: ACCENT}]}>
              <Text style={[styles.prefillNoticeBtnText, {color: ACCENT}]}>
                {lang === 'zh' ? '替换草稿' : 'Replace draft'}
              </Text>
            </TouchableOpacity>
            <TouchableOpacity
              testID="composer-prefill-dismiss"
              accessibilityRole="button"
              onPress={() => setBlockedPrefill(null)}
              style={[styles.prefillNoticeBtn, {backgroundColor: pal.bg, borderColor: pal.divider}]}>
              <Text style={[styles.prefillNoticeBtnText, {color: pal.fg2}]}>
                {lang === 'zh' ? '保留' : 'Keep'}
              </Text>
            </TouchableOpacity>
          </View>
        </View>
      )}
      {sendError && <Text style={[styles.sendError, {color: StatusColor.waiting}]}>{sendError}</Text>}
      {draftOnly && !enabled && <Text testID="composer-draft-only" style={{color: pal.fg2, fontSize: 12, lineHeight: 18, paddingHorizontal: 16, paddingBottom: 6}}>
        {lang === 'zh' ? '会话未关联，暂不能发送。可以先写草稿。' : 'Conversation not linked. You can draft, but cannot send yet.'}
      </Text>}
      <View style={styles.inputRow}>
        <TouchableOpacity
          testID={TestIds.composer.attach}
          accessibilityLabel={lang === 'zh' ? '添加附件' : 'Add attachment'}
          onPress={() => {
            if (blockingPanelOpenRef.current || libraryRead.current || sendInFlight.current) return;
            blockingPanelOpenRef.current = true;
            cancelFocusTimers();
            Keyboard.dismiss();
            inputRef.current?.blur?.();
            setAttachOpen(true);
          }}
          disabled={!enabled || sending || !!reading || !onUpload}
          style={[styles.attach, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
          <Text allowFontScaling={false} style={[styles.attachText, {color: pal.fg2}]}>+</Text>
        </TouchableOpacity>
        {(onLoadCommands || onRunCommand) && (
          <TouchableOpacity
            testID="composer-commands"
            accessibilityRole="button"
            accessibilityLabel={lang === 'zh' ? '命令与技能' : 'Commands and Skills'}
            onPress={() => openCommands('commands')}
            disabled={!enabled || keyBlocked}
            style={[styles.attach, {backgroundColor: pal.surface, borderColor: pal.divider, opacity: !enabled || keyBlocked ? 0.45 : 1}]}>
            <SlashCommandIcon size={18} color={pal.fg2} />
          </TouchableOpacity>
        )}
        <TextInput
        ref={inputRef}
        testID={TestIds.composer.input}
        value={text}
        selection={pendingSelection}
        onSelectionChange={handleSelectionChange}
        onBlur={cancelFocusTimers}
        onChangeText={t => {
          clearPendingSelection();
          if (t.length === 0) lastAppliedPrefillRef.current = null;
          typed.current = true;
          dirtyRef.current = true;
          textRef.current = t;
          setText(t);
        }}
        editable={enabled || draftOnly}
        autoFocus
        placeholder={inputPlaceholder}
        placeholderTextColor={pal.fg3}
        autoCapitalize="none"
        autoCorrect={false}
        keyboardAppearance={darkCodeBackground(pal.bg) ? 'dark' : 'light'}
        inputAccessoryViewID={Platform.OS === 'ios' ? ACCESSORY_ID : undefined}
        // D7 core fix: multiline so Return inserts a newline; sending is the ↑
        // button only (unless the user opted into "Return sends"). Auto-grows
        // 1→~6 lines (minHeight→maxHeight), then scrolls inside. Growth is
        // NATIVE (Fabric auto-sizes an unfixed-height multiline TextInput):
        // the old onContentSizeChange→height math under-counted the padding
        // and lagged a line behind fast input, so a grown box clipped its
        // first line and read sloppy next to the accessory buttons (user
        // report). Native sizing keeps the box exactly content+padding, so
        // the bottom-aligned 44pt circles' centers sit on the LAST LINE's
        // center (12 pad + half a ~20pt line = 22 = circle radius) at every
        // height — the iMessage/WeChat accessory pattern — with no jump.
        multiline
        textAlignVertical="top"
        returnKeyType={returnSends ? 'send' : 'default'}
        onSubmitEditing={returnSends ? () => sendText(true) : undefined}
        onKeyPress={e => {
          // Hardware keyboard ⌘⏎ / Ctrl+⏎ sends immediately without collapsing focus.
          const ne: any = e.nativeEvent;
          if (ne.key === 'Enter' && (ne.metaKey || ne.ctrlKey)) {
            void sendText(true, true);
          }
        }}
        // A multiline field never submits unless told to: `blurOnSubmit={false}` here
        // resolved to 'newline', so with "Return sends" on the key turned blue and still
        // only broke the line (simulator, 2026-10-05). 'submit' sends without typing the
        // newline; sendText then clears the box and collapses the keyboard, as ↑ does.
        submitBehavior={returnSends ? 'submit' : 'newline'}
        style={[
          styles.input,
          {
            backgroundColor: pal.surface,
            borderColor: pal.divider,
            color: pal.fg,
          },
        ]}
      />
      {/* expand to the full-screen editor for long messages */}
      <TouchableOpacity
        onPress={() => {
          cancelFocusTimers();
          setFullCompose(true);
        }}
        testID={TestIds.composer.expand}
        accessibilityRole="button"
        accessibilityLabel={lang === 'zh' ? '展开编辑' : 'Expand editor'}
        style={[styles.expand, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
        <ExpandIcon size={20} color={pal.fg2} />
      </TouchableOpacity>
      <TouchableOpacity
        testID={TestIds.composer.send}
        accessibilityRole="button"
        accessibilityState={{disabled: !enabled || sending || !canSend, ...(sending ? {busy: true} : {})}}
        accessibilityLabel={lang === 'zh' ? '发送' : 'Send'}
        onPress={() => sendText(false)}
        disabled={!enabled || sending || !canSend}
        style={[styles.send, {backgroundColor: canSend ? ACCENT : pal.surface, borderColor: canSend ? ACCENT : pal.divider}]}>
        {sending ? (
          <LoadingMark size="small" color="#fff" highlightColor="#fff" accessible={false} />
        ) : (
          <Text allowFontScaling={false} style={[styles.sendText, {color: canSend ? '#fff' : pal.fgDisabled}]}>↑</Text>
        )}
      </TouchableOpacity>
      </View>
    </View>
  );

  return (
    <View
      testID="composer-wrap"
      style={[
        styles.wrap,
        {
          borderTopColor: pal.divider,
          backgroundColor: pal.bg,
          // Sit above the home indicator whenever the soft keyboard is down;
          // collapse bottom safe-area inset only while the keyboard is shown.
          paddingBottom: !(docked ?? keyboardVisible) ? Math.max(8, insets.bottom) : 8,
        },
        !enabled && styles.disabled,
      ]}>
      {showActions && <SessionQuestionBanner control={terminalKeys} enabled={enabled} pal={pal} lang={lang} />}
      {!keysOpen && <TerminalKeyFeedback control={terminalKeys} pal={pal} lang={lang} />}
      {renderKeys()}
      <TerminalKeyPanel visible={keysOpen} onClose={closeKeys} onDismiss={finishKeysDismissal} control={terminalKeys} enabled={enabled} pane={paneId ?? draftKey} pal={pal} lang={lang} />
      {composing && renderInputRow()}

      {/* An empty accessory replaces (and thus suppresses) iOS's sparse
          prev/next/done assistant bar above the keyboard — the key row above the
          input field already covers those actions. */}
      {Platform.OS === 'ios' && (
        <InputAccessoryView nativeID={ACCESSORY_ID}>
          <View style={styles.accessory} />
        </InputAccessoryView>
      )}

      {/* recall a previously-sent message → load it into the input for editing */}
      <HistoryModal
        visible={historyOpen}
        history={history}
        pal={pal}
        lang={lang}
        scopeLabel={historyScope}
        onPick={h => {
          typed.current = true;
          dirtyRef.current = true;
          setText(t => {
            const next = t ? t + h : h;
            textRef.current = next;
            return next;
          });
          setHistoryOpen(false);
          openCompose();
        }}
        onDelete={i => {
          const gone = history[i];
          if (gone === undefined) return;
          setStore(h => {
            const next = removeHistory(h, historyScope ?? 'default', gone);
            persistHistory(next);
            return next;
          });
        }}
        onClearScope={
          historyScope && (store.scopes[historyScope]?.list.length ?? 0) > 0
            ? () => {
                setStore(h => {
                  const next = clearScopeHistory(h, historyScope);
                  persistHistory(next);
                  return next;
                });
              }
            : undefined
        }
        onClear={() => {
          const next = emptyStore();
          setStore(next);
          persistHistory(next);
        }}
        onClose={() => setHistoryOpen(false)}
      />

      {/* attach → photo / camera / file / paste — branded bottom sheet (icon + label) */}
      <AttachSheet
        visible={attachOpen}
        pal={pal}
        lang={lang}
        onClose={() => setAttachOpen(false)}
        onPhoto={() => pickLibrary('photo')}
        onVideo={() => pickLibrary('video')}
        onCamera={takePhoto}
        onFile={pickFile}
        onPaste={paste}
      />

      {/* pick a snippet to send (or jump to manage) — branded bottom sheet */}
      <SnippetsPicker
        visible={snippetsOpen}
        snippets={snippets}
        pal={pal}
        lang={lang}
        onPick={s => {
          send({text: s, enter: true});
          setSnippetsOpen(false);
        }}
        onManage={() => {
          setSnippetsOpen(false);
          setManageSnippets(true);
        }}
        onClose={() => setSnippetsOpen(false)}
      />

      {/* manage saved snippets */}
      <SnippetsModal
        visible={manageSnippets}
        snippets={snippets}
        pal={pal}
        lang={lang}
        onChange={updateSnippets}
        onClose={() => setManageSnippets(false)}
      />

      <CommandPaletteSheet
        visible={commandsOpen}
        initialTab={commandsTab}
        initialQuery={commandsInitialQuery}
        catalog={commandCatalog}
        loading={commandsLoading}
        error={commandsError}
        onRetry={() => openCommands(commandsTab, commandsInitialQuery)}
        pal={pal}
        lang={lang}
        onClose={() => setCommandsOpen(false)}
        onSelectCommand={handleSelectCommand}
        onSelectSkill={handleSelectSkill}
      />

      {/* B3 ②: full-screen compose — a big monospace editor for long replies.
          Return = newline here too; ⌘⏎ (hardware kbd) or the Send button sends. */}
      <Modal supportedOrientations={MODAL_ORIENTATIONS} visible={fullCompose} animationType="slide" presentationStyle="pageSheet" onRequestClose={() => setFullCompose(false)}>
        <SafeAreaProvider>
          <SafeAreaView style={[styles.fcWrap, {backgroundColor: pal.bg}]}>
            <KeyboardAvoidingView
              style={[styles.fcWrap, styles.fcColumn]}>
              <View style={[styles.fcBar, {borderBottomColor: pal.divider}]}>
                <TouchableOpacity
                  accessibilityRole="button"
                  onPress={() => setFullCompose(false)}
                  hitSlop={{top: 12, bottom: 12, left: 12, right: 12}}
                  style={styles.fcActionBtn}>
                  <ChromeText style={[styles.fcAction, {color: pal.fg2}]}>{lang === 'zh' ? '收起' : 'Done'}</ChromeText>
                </TouchableOpacity>
                <ChromeText style={[styles.fcTitle, {color: pal.fg3}]}>{lang === 'zh' ? '撰写' : 'Compose'}</ChromeText>
                <TouchableOpacity
                  testID="composer-full-send"
                  accessibilityRole="button"
                  accessibilityState={{disabled: !enabled || sending || !canSend}}
                  disabled={!enabled || sending || !canSend}
                  hitSlop={{top: 12, bottom: 12, left: 12, right: 12}}
                  style={[styles.fcActionBtn, styles.fcActionBtnEnd]}
                  onPress={async () => {
                    const ok = await sendText();
                    if (ok) setFullCompose(false);
                  }}>
                  <ChromeText style={[styles.fcAction, {color: enabled && canSend ? ACCENT : pal.fg3, fontWeight: '700'}]}>
                    {sending ? (lang === 'zh' ? '发送中…' : 'Sending…') : (lang === 'zh' ? '发送' : 'Send')}
                  </ChromeText>
                </TouchableOpacity>
              </View>
              {!!sendError && (
                <View testID="composer-full-error" accessibilityRole="alert" style={{paddingHorizontal: 14, paddingVertical: 8, borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: pal.divider}}>
                  <ChromeText style={{color: StatusColor.waiting, fontSize: 12.5}}>{sendError}</ChromeText>
                </View>
              )}
              {(selectedCommand !== null || selectedSkills.length > 0 || attachments.length > 0) && (
                <ScrollView
                  horizontal
                  showsHorizontalScrollIndicator={false}
                  keyboardShouldPersistTaps="always"
                  testID="composer-full-staged"
                  style={[styles.fcStagedWrap, {borderBottomColor: pal.divider, backgroundColor: pal.bg}]}
                  contentContainerStyle={styles.fcStagedStrip}>
                  {selectedCommand && (
                    <View
                      key={`fc-cmd:${selectedCommand.id}`}
                      testID={`composer-full-command-${selectedCommandKey}`}
                      style={[styles.skillChip, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                      <Text style={[styles.skillChipText, {color: pal.fg}]}>{selectedCommand.slash}</Text>
                      <TouchableOpacity
                        testID={`composer-full-command-remove-${selectedCommandKey}`}
                        accessibilityRole="button"
                        accessibilityLabel={lang === 'zh' ? `移除命令 ${selectedCommand.slash}` : `Remove command ${selectedCommand.slash}`}
                        hitSlop={{top: 10, bottom: 10, left: 10, right: 10}}
                        onPress={() => setSelectedCommand(null)}
                        style={styles.skillChipRemove}>
                        <Text style={[styles.skillChipRemoveText, {color: pal.fg2}]}>×</Text>
                      </TouchableOpacity>
                    </View>
                  )}
                  {selectedSkills.map(sk => (
                    <View
                      key={`fc-sk:${sk.slug}`}
                      testID={`composer-full-skill-${sk.slug}`}
                      style={[styles.skillChip, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                      <Text style={[styles.skillChipText, {color: pal.fg}]}>{`${sk.prefix}${sk.slug}`}</Text>
                      <TouchableOpacity
                        testID={`composer-full-skill-remove-${sk.slug}`}
                        accessibilityRole="button"
                        accessibilityLabel={lang === 'zh' ? `移除技能 ${sk.slug}` : `Remove skill ${sk.slug}`}
                        hitSlop={{top: 10, bottom: 10, left: 10, right: 10}}
                        onPress={() => removeSelectedSkill(sk.slug)}
                        style={styles.skillChipRemove}>
                        <Text style={[styles.skillChipRemoveText, {color: pal.fg2}]}>×</Text>
                      </TouchableOpacity>
                    </View>
                  ))}
                  {attachments.map(att => (
                    <View
                      key={`fc-att:${att.id}`}
                      testID={`composer-full-attach-${att.id}`}
                      style={[styles.skillChip, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                      <Text style={[styles.skillChipText, {color: pal.fg}]} numberOfLines={1}>
                        {att.name}
                      </Text>
                      {!sending && (
                        <TouchableOpacity
                          testID={`composer-full-attach-remove-${att.id}`}
                          accessibilityRole="button"
                          accessibilityLabel={lang === 'zh' ? `移除 ${att.name}` : `Remove ${att.name}`}
                          hitSlop={{top: 10, bottom: 10, left: 10, right: 10}}
                          onPress={() => {
                            if (failedUpload === att.id) setFailedUpload(null);
                            removeAttachment(att.id);
                          }}
                          style={styles.skillChipRemove}>
                          <Text style={[styles.skillChipRemoveText, {color: pal.fg2}]}>×</Text>
                        </TouchableOpacity>
                      )}
                    </View>
                  ))}
                </ScrollView>
              )}
              <TextInput
                ref={fullComposeInputRef}
                testID="composer-full-input"
                value={text}
                selection={fullComposeSelection}
                onSelectionChange={handleFullComposeSelectionChange}
                onChangeText={t => {
                  clearPendingSelection();
                  clearFullComposeSelection();
                  if (t.length === 0) lastAppliedPrefillRef.current = null;
                  typed.current = true;
                  dirtyRef.current = true;
                  textRef.current = t;
                  setText(t);
                }}
                editable={enabled || draftOnly}
                multiline
                autoFocus
                textAlignVertical="top"
                placeholder={lang === 'zh' ? '输入…' : 'Type a message…'}
                placeholderTextColor={pal.fg3}
                keyboardAppearance={darkCodeBackground(pal.bg) ? 'dark' : 'light'}
                onKeyPress={e => {
                  // hardware keyboard ⌘⏎ sends (soft keyboard has no modifiers).
                  const ne: any = e.nativeEvent;
                  if (ne.key === 'Enter' && (ne.metaKey || ne.ctrlKey)) {
                    void sendText().then(ok => {
                      if (ok) setFullCompose(false);
                    });
                  }
                }}
                style={[styles.fcInput, {color: pal.fg}]}
              />
            </KeyboardAvoidingView>
          </SafeAreaView>
        </SafeAreaProvider>
      </Modal>

      {/* clipboard-image → annotate → upload → reference by path */}
      <ImageMarkup
        visible={!!markupUri}
        uri={markupUri}
        lang={lang}
        onCancel={() => {
          setMarkupUri(null);
          setMarkupFor(null);
        }}
        onDismiss={finishMarkupDismissal}
        onDone={fileUri => {
          focusAfterMarkup.current = true;
          setComposing(true);
          const editing = markupFor;
          setMarkupUri(null);
          setMarkupFor(null);
          // Editing a staged photo REPLACES it in place. Adding a second thumbnail would
          // send the same picture twice, once with the marks and once without.
          if (editing) {
            setAttachments(a =>
              a.map(x => (x.id === editing ? {...x, uri: fileUri, name: MARKUP_FILE.name, type: MARKUP_FILE.type} : x)),
            );
            return;
          }
          addAttachment(fileUri, MARKUP_FILE.name, MARKUP_FILE.type, true);
        }}
      />
    </View>
  );
});

const styles = StyleSheet.create({
  wrap: {borderTopWidth: StyleSheet.hairlineWidth, paddingHorizontal: 8, paddingTop: 4},
  disabled: {opacity: 0.55},
  keyScroll: {marginHorizontal: -8},
  compactKeys: {marginRight: 8},
  primaryKeys: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 4},
  keys: {flexDirection: 'row', alignItems: 'center', paddingHorizontal: 8, paddingVertical: 4, gap: 4},
  // one unified pill: ≥44pt touch target, filled, pill-rounded (Moshi-like).
  key: {
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 11,
    paddingHorizontal: 8,
    height: 44,
    minWidth: 44,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
  },
  keyIcon: {paddingHorizontal: 6}, // icon keys (keyboard/history): tight box around the glyph
  keyWithTrailing: {gap: 4},
  keyText: {fontSize: 14, fontWeight: '600'},
  keyGlyph: {fontSize: 24, lineHeight: 28, fontWeight: '600'},
  keyAck: {position: 'absolute', top: 1, right: 3, fontSize: 9, fontWeight: '700'},
  sep: {width: StyleSheet.hairlineWidth, height: 24, marginHorizontal: 4},
  accessory: {height: 0}, // empty: only there to suppress iOS's default assistant bar
  inputRow: {flexDirection: 'row', alignItems: 'flex-end', marginTop: 8},
  attach: {width: 44, height: 44, borderRadius: 22, borderWidth: StyleSheet.hairlineWidth, alignItems: 'center', justifyContent: 'center', marginRight: 8},
  attachText: {fontSize: 24, fontWeight: '400', lineHeight: 26},
  // minHeight matches the 44pt accessory circles (single line centers align);
  // maxHeight ≈ 6 lines, then the field scrolls inside. No explicit height —
  // see the auto-grow note at the TextInput.
  input: {flex: 1, minHeight: 44, maxHeight: 132, borderWidth: StyleSheet.hairlineWidth, borderRadius: 11, paddingHorizontal: 12, paddingTop: 12, paddingBottom: 12, fontSize: 15},
  // Full-screen-compose button: its own style (not `attach`) so its gaps stay EVEN —
  // owns the 8pt gap to its left (the input) and lets `send`'s marginLeft own the gap
  // to its right, so + · input · ⤢ · ↑ are all 8pt apart (was 8 · 0 · 16).
  expand: {width: 44, height: 44, borderRadius: 22, borderWidth: StyleSheet.hairlineWidth, alignItems: 'center', justifyContent: 'center', marginLeft: 8},
  fcWrap: {flex: 1},
  fcColumn: {width: '100%', maxWidth: READING_WIDTH, alignSelf: 'center'},
  fcBar: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingHorizontal: 16, paddingVertical: 10, borderBottomWidth: StyleSheet.hairlineWidth},
  fcStagedWrap: {flexGrow: 0, borderBottomWidth: StyleSheet.hairlineWidth},
  fcStagedStrip: {flexDirection: 'row', alignItems: 'center', gap: 6, paddingHorizontal: 16, paddingVertical: 8},
  fcActionBtn: {minHeight: 44, minWidth: 44, justifyContent: 'center'},
  fcActionBtnEnd: {alignItems: 'flex-end'},
  fcTitle: {fontSize: 13, fontWeight: '600'},
  fcAction: {fontSize: 15},
  fcInput: {flex: 1, fontSize: 16, lineHeight: 22, padding: 16, fontFamily: MONO_FONT},
  send: {width: 44, height: 44, borderRadius: 22, borderWidth: StyleSheet.hairlineWidth, alignItems: 'center', justifyContent: 'center', marginLeft: 8},
  sendText: {fontSize: 19, fontWeight: '700'},
  // Staged-attachment thumbnail strip (above the input, so the field wraps below).
  thumbStrip: {flexDirection: 'row', alignItems: 'center', paddingTop: 8, paddingRight: 8},
  thumbWrap: {width: 116, height: 72, borderRadius: 12, marginRight: 8},
  thumbPreview: {width: 72, height: 72, borderRadius: 10, borderWidth: StyleSheet.hairlineWidth, overflow: 'hidden'},
  thumbPreviewButton: {width: '100%', height: '100%'},
  thumbImg: {width: '100%', height: '100%'},
  thumbFile: {flex: 1, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 4},
  thumbName: {fontSize: 8, marginTop: 3, maxWidth: 54},
  // dim overlay with the live upload %, shown per thumbnail during send.
  // the × remove chip, top-right of a thumbnail (hidden while uploading).
  thumbRemove: {position: 'absolute', top: 14, right: 0, width: 44, height: 44, alignItems: 'center', justifyContent: 'center'},
  thumbRemoveMark: {width: 20, height: 20, borderRadius: 10, backgroundColor: 'rgba(0,0,0,0.6)', alignItems: 'center', justifyContent: 'center'},
  thumbRemoveX: {color: '#fff', fontSize: 15, fontWeight: '700', lineHeight: 17},
  skillChipStrip: {flexDirection: 'row', alignItems: 'center', gap: 6, paddingTop: 6, paddingBottom: 2},
  skillChip: {flexDirection: 'row', alignItems: 'center', borderRadius: 999, borderWidth: StyleSheet.hairlineWidth, paddingLeft: 10, paddingRight: 4, paddingVertical: 4, gap: 4},
  skillChipText: {fontFamily: MONO_FONT, fontSize: 12, fontWeight: '600'},
  skillChipRemove: {width: 22, height: 22, alignItems: 'center', justifyContent: 'center'},
  skillChipRemoveText: {fontSize: 15, fontWeight: '700', lineHeight: 17},
  slashPopover: {borderRadius: 12, borderWidth: StyleSheet.hairlineWidth, marginTop: 6, overflow: 'hidden'},
  slashList: {maxHeight: 204, paddingVertical: 4, paddingHorizontal: 4},
  slashRow: {flexDirection: 'row', alignItems: 'center', minHeight: 44, gap: 6, paddingHorizontal: 8, paddingVertical: 8, borderRadius: 8},
  slashSlug: {fontFamily: MONO_FONT, fontSize: 12.5, fontWeight: '700'},
  slashBadge: {borderRadius: 999, borderWidth: StyleSheet.hairlineWidth, paddingHorizontal: 6, paddingVertical: 1},
  slashBadgeText: {fontSize: 10, fontWeight: '600'},
  slashDesc: {flex: 1, fontSize: 12},
  slashStatusRow: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingHorizontal: 10, paddingVertical: 9, gap: 8},
  slashStatusText: {flex: 1, fontSize: 12},
  slashFooter: {flexDirection: 'row', justifyContent: 'flex-end', borderTopWidth: StyleSheet.hairlineWidth, paddingHorizontal: 8, paddingVertical: 6},
  slashFooterBtn: {borderRadius: 8, borderWidth: StyleSheet.hairlineWidth, paddingHorizontal: 10, paddingVertical: 5},
  slashHintText: {fontSize: 12, fontWeight: '600'},
  sendError: {fontSize: 12, fontWeight: '600', marginTop: 8, marginLeft: 2},
  prefillNotice: {
    marginTop: 8,
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
  },
  prefillNoticeText: {fontSize: 12, lineHeight: 17, flex: 1, minWidth: 160},
  prefillNoticeActions: {flexDirection: 'row', alignItems: 'center', gap: 8},
  prefillNoticeBtn: {
    minHeight: 36,
    paddingHorizontal: 10,
    paddingVertical: 6,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
    justifyContent: 'center',
    alignItems: 'center',
  },
  prefillNoticeBtnText: {fontSize: 12, fontWeight: '600'},
});
