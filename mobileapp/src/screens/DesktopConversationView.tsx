import React, {useCallback, useContext, useEffect, useRef, useState} from 'react';
import {AppState, StatusBar, StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import {NavigationContext} from '@react-navigation/native';
import {SafeAreaView, useSafeAreaInsets} from 'react-native-safe-area-context';
import {Agent, sameAgent} from '../api/types';
import {useApp} from '../state/AppContext';
import {useAgents} from '../state/AgentsContext';
import {useDesktopTranscript} from '../state/useDesktopTranscript';
import {ChatView, type ChatJumpTarget} from '../ui/ChatView';
import {ChromeText} from '../ui/ChromeText';
import {CHROME_MAX_SCALE} from '../ui/textScale';
import {ConversationReload} from '../ui/ConversationReload';
import {ExitFullScreenIcon} from '../ui/Icons';
import {SessionDisplayMenu} from '../ui/SessionDisplayMenu';
import {SessionToolsMenu} from '../ui/SessionToolsMenu';
import {ExternalConversationDetails, ExternalConversationHeader} from '../ui/ExternalConversationHeader';
import {TraceModal, type TraceJumpTarget} from '../trace/TraceModal';
import {BRAND} from '../ui/theme';
import {TestIds} from '../constants/testIds';
import {READING_WIDTH, SizeClass} from '../ui/layout';
import {KeyBus} from '../keys/bus';
import {adjustSessionFont, DEFAULT_SESSION_FONT, LEGACY_FONT_KEY, MAX_SESSION_FONT, MIN_SESSION_FONT, restoreSessionFont, SESSION_FONT_KEY} from '../ui/fontSettings';

export function DesktopConversationView({
  agent,
  onBack,
  onShowSidebar,
  onFullscreenChange,
  layout = 'compact',
}: {
  agent: Agent;
  onBack?: () => void;
  onShowSidebar?: () => void;
  onFullscreenChange?: (fullscreen: boolean) => void;
  layout?: SizeClass;
}) {
  const insets = useSafeAreaInsets();
  const {client, agents, isGuest, demo} = useAgents();
  const {pal, lang, fontPref} = useApp();
  const navigation = useContext(NavigationContext);
  const [focused, setFocused] = useState(navigation?.isFocused() ?? true);
  const [active, setActive] = useState(AppState.currentState == null || AppState.currentState === 'active');
  useEffect(() => {
    const subscription = AppState.addEventListener('change', value => setActive(value === 'active'));
    return () => subscription.remove();
  }, []);
  useEffect(() => {
    if (!navigation) return;
    const focus = navigation.addListener('focus', () => setFocused(true));
    const blur = navigation.addListener('blur', () => setFocused(false));
    return () => {focus(); blur();};
  }, [navigation]);
  const live = agents.find(row => sameAgent(row, agent)) ?? agent;
  const state = useDesktopTranscript(client, agent.session_id ?? '', active && focused && !isGuest, agent.home_id);
  const [traceOpen, setTraceOpen] = useState(false);
  const [detailsOpen, setDetailsOpen] = useState(false);
  const [fullscreen, setFullscreen] = useState(false);
  const [chatJumpTarget, setChatJumpTarget] = useState<ChatJumpTarget | null>(null);
  const jumpSeq = useRef(0);
  const [fontSize, setFontSize] = useState(DEFAULT_SESSION_FONT);
  useEffect(() => {
    onFullscreenChange?.(fullscreen);
  }, [fullscreen, onFullscreenChange]);
  const smaller = useCallback(() => {
    setFontSize(s => {
      const next = adjustSessionFont(s, -1);
      AsyncStorage.setItem(SESSION_FONT_KEY, String(next)).catch(() => {});
      return next;
    });
  }, []);
  const bigger = useCallback(() => {
    setFontSize(s => {
      const next = adjustSessionFont(s, 1);
      AsyncStorage.setItem(SESSION_FONT_KEY, String(next)).catch(() => {});
      return next;
    });
  }, []);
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
    const up = KeyBus.on('font.up', bigger);
    const down = KeyBus.on('font.down', smaller);
    return () => {
      up();
      down();
    };
  }, [bigger, smaller]);
  useEffect(() => {setTraceOpen(false); setDetailsOpen(false); setFullscreen(false);}, [client, agent.session_id, agent.home_id, isGuest]);
  useEffect(() => {if (state.error === 401 || state.error === 403) {setTraceOpen(false); setDetailsOpen(false);}}, [state.error]);
  const zh = lang === 'zh';
  const wide = layout === 'regular';
  const failed = state.error !== undefined;
  const message = isGuest ? (zh ? '此会话仅限已配对设备查看。' : 'Pair this device to read the conversation.')
    : state.error === 404 || state.error === 503 ? (zh ? '请更新服务器上的 gtmux 后查看对话。' : 'Update gtmux on the server to read conversations.')
    : state.error === 422 ? (zh ? '此对话已不可用。' : 'This conversation is no longer available.')
    : (zh ? '暂时无法更新对话。' : 'Could not update the conversation.');
  return <SafeAreaView edges={fullscreen || wide ? ['left', 'right'] : ['top', 'left', 'right']} style={[styles.root, {backgroundColor: pal.bg}]}>
    <StatusBar hidden={fullscreen} />
    {!fullscreen && <ExternalConversationHeader agent={live} pal={pal} lang={lang} demo={demo} onBack={onBack} onShowSidebar={onShowSidebar} onDetails={() => setDetailsOpen(true)}>
      <View style={styles.actions}>
        <SessionToolsMenu pal={pal} lang={lang} onTrace={!isGuest ? () => setTraceOpen(true) : undefined} />
        <SessionDisplayMenu
          pal={pal}
          lang={lang}
          mode="chat"
          selectionActive={false}
          smaller={smaller}
          bigger={bigger}
          fontSize={fontSize}
          canShrink={fontSize > MIN_SESSION_FONT}
          canGrow={fontSize < MAX_SESSION_FONT}
        />
        <TouchableOpacity
          testID={TestIds.detail.fullscreen}
          accessibilityRole="button"
          accessibilityLabel={zh ? '全屏' : 'Full screen'}
          hitSlop={hit}
          onPress={() => setFullscreen(true)}
          style={[styles.fsToggle, {borderColor: pal.divider}]}
        >
          <ChromeText style={[styles.fsGlyph, {color: pal.fg2}]} numberOfLines={1} maxFontSizeMultiplier={CHROME_MAX_SCALE}>⛶</ChromeText>
        </TouchableOpacity>
      </View>
    </ExternalConversationHeader>}
    {fullscreen && (
      <View pointerEvents="box-none" style={[styles.fsBar, {top: insets.top}]}>
        <SessionToolsMenu presentation="direct" pal={pal} lang={lang} onTrace={!isGuest ? () => setTraceOpen(true) : undefined} />
        <TouchableOpacity
          testID={TestIds.detail.fsExit}
          accessibilityRole="button"
          accessibilityLabel={zh ? '退出全屏' : 'Exit full screen'}
          onPress={() => setFullscreen(false)}
          hitSlop={hit}
          style={[styles.fsExitBtn, {backgroundColor: pal.surface, borderColor: pal.divider}]}
        >
          <ExitFullScreenIcon size={20} color={BRAND} />
        </TouchableOpacity>
      </View>
    )}
    {detailsOpen && <ExternalConversationDetails agent={live} pal={pal} lang={lang} onClose={() => setDetailsOpen(false)} />}
    {(failed || isGuest) && <View testID="desktop-transcript-error" style={[styles.error, {backgroundColor: pal.surface}]}>
      <Text style={[styles.message, {color: pal.fg}]}>{message}</Text>
      {!isGuest && <ConversationReload noteColor={pal.fg2} onRetry={state.retry} busy={state.retrying} failed={state.retryFailed} zh={zh}/>}
    </View>}
    {!isGuest && (!failed || state.turns.length > 0) && <ChatView client={client} key={`${client.base}:${agent.home_id ?? ""}:${agent.session_id}`} readOnly agent={live} lines={[]} status={live.status} fontSize={fontSize} fontPref={fontPref} pal={pal} lang={lang} turns={state.turns} droppedTurns={state.dropped} loading={state.loading} workingSince={live.since} controlsTop={fullscreen ? insets.top : undefined} maxWidth={wide ? READING_WIDTH : undefined} jumpTarget={chatJumpTarget} />}
    <TraceModal
      visible={traceOpen && !isGuest}
      agent={live}
      client={client}
      turns={state.turns}
      loading={state.loading}
      failed={failed}
      retrying={state.retrying}
      retryFailed={state.retryFailed}
      onRetry={state.retry}
      dropped={state.dropped}
      pal={pal}
      lang={lang}
      fontSize={fontSize}
      onClose={() => setTraceOpen(false)}
      onJumpToTurn={(target: TraceJumpTarget) => {
        setTraceOpen(false);
        setChatJumpTarget({
          recordId: target.recordId,
          turnOrdinal: target.turnOrdinal,
          sourceIndex: target.sourceIndex,
          seq: ++jumpSeq.current,
        });
      }}
    />
  </SafeAreaView>;
}
const hit = {top: 10, bottom: 10, left: 10, right: 10};
const styles = StyleSheet.create({
  root: {flex: 1},
  actions: {flexDirection: 'row', alignItems: 'center'},
  fsToggle: {borderWidth: StyleSheet.hairlineWidth, borderRadius: 7, paddingHorizontal: 6, paddingVertical: 1, marginLeft: 4},
  fsGlyph: {fontSize: 18, fontWeight: '400', lineHeight: 20},
  fsBar: {position: 'absolute', left: 10, zIndex: 10, flexDirection: 'row', alignItems: 'center', gap: 6, backgroundColor: 'transparent'},
  fsExitBtn: {width: 48, height: 48, borderRadius: 24, borderWidth: StyleSheet.hairlineWidth, alignItems: 'center', justifyContent: 'center'},
  error: {padding: 14, flexDirection: 'row', gap: 12, alignItems: 'center'},
  message: {flex: 1, fontSize: 13},
});
