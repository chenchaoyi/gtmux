// gtmux mobile — root. AppProvider (lang + paired Mac) → either Pairing (no Mac)
// or AgentsProvider + a Radar→Detail→Settings stack. The status language mirrors
// the macOS menu-bar app (see src/ui/StatusBadge.tsx + theme.ts).

import {
  DarkTheme,
  DefaultTheme,
  NavigationContainer,
  StackActions,
  useNavigationContainerRef,
} from '@react-navigation/native';
import {createNativeStackNavigator} from '@react-navigation/native-stack';
import {APP_STACK_OPTIONS, sessionStackOptions} from './src/navigationOptions';
import React, {useEffect, useRef} from 'react';
import {Alert, Linking, Platform, StatusBar} from 'react-native';
import {SafeAreaProvider} from 'react-native-safe-area-context';
import {Agent, Alert as AlertType, canReadConversation, isAdoptable} from './src/api/types';
import {GtmuxClient} from './src/api/client';
import {AlertBanner} from './src/ui/AlertBanner';
import {Splash} from './src/ui/Splash';
import {WhatsNewModal} from './src/ui/WhatsNewModal';
import {ReleaseNote} from './src/releaseNotes';
import {shouldUseInlineSplitShell, useSizeClass} from './src/ui/layout';
import {WindowMetricsProvider} from './src/ui/windowMetrics';
import {WorkspaceSurface} from './src/ui/WorkspaceSurface';
import {HingeProvider, useHingeState} from './src/duo/HingeContext';
import {getPushToken, loadPushToken, PushReplyMeta, PushTapMeta, setActiveNotificationTarget, setupPush} from './src/push';
import {visibleNotificationPane} from './src/push/activeTarget';
import {parsePaneDeepLink} from './src/push/deepLink';
import {Debug} from './src/debug';
import {DetailScreen} from './src/screens/DetailScreen';
import {HQScreen} from './src/screens/HQScreen';
import {requestHQDestination, type HQDestination} from './src/screens/HQWorkspaceView';
import {ManageMacScreen} from './src/screens/ManageMacScreen';
import {RouteScreen} from './src/screens/RouteScreen';
import {AccessHistoryScreen} from './src/screens/AccessHistoryScreen';
import {DiagScreen} from './src/screens/DiagScreen';
import {PaneBrowserScreen} from './src/screens/PaneBrowserScreen';
import {RadarScreen} from './src/screens/RadarScreen';
import {ServersScreen} from './src/screens/ServersScreen';
import {SettingsScreen} from './src/screens/SettingsScreen';
import {SplitShell} from './src/screens/SplitShell';
import {AgentsProvider, useAgents} from './src/state/AgentsContext';
import {sizeClassTransitionAction, WorkspaceProvider, useWorkspace} from './src/state/WorkspaceContext';
import {KeyCommandBridge} from './src/keys/KeyCommandBridge';
import {AppProvider, useApp} from './src/state/AppContext';
import {sourceForPush} from './src/pairing/store';
import {mayNotify} from './src/push/sync';
import {markSeen, notesSince, readSeen} from './src/state/whatsnew';
import {APP_VERSION} from './src/version';
import {UsageWidgetBridge, useUsageWidgetContext} from './src/usage/UsageWidgetBridge';

const Stack = createNativeStackNavigator();

// WhatsNew shows the notes for every version the reader crossed, ONCE after an update —
// the phone's `gtmux whatsnew`. It lives at the root rather than on a screen so it is not
// tied to where the user happens to land, and it renders NOTHING until the stored "last
// seen" version has been read: deciding before the read would flash a changelog at someone
// who had already dismissed it.
function WhatsNew() {
  const {pal, lang} = useApp();
  const [entries, setEntries] = React.useState<ReleaseNote[]>([]);
  useEffect(() => {
    let live = true;
    (async () => {
      if (Debug.skipWhatsNew) {
        void markSeen(); // a test run: seen, silently (Debug.skipWhatsNew)
        return;
      }
      const seen = await readSeen();
      if (!live) return;
      const due = notesSince(seen, APP_VERSION);
      if (due.length > 0) {
        setEntries(due);
      } else if (seen !== APP_VERSION) {
        // A fresh install, or a version with nothing archived to tell a phone user (a
        // CLI-only release): record it silently so the NEXT update is what greets them.
        void markSeen();
      }
    })();
    return () => {
      live = false;
    };
    // Once per launch on purpose: re-running on a language switch would re-open a
    // changelog the user just dismissed.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  return (
    <WhatsNewModal
      visible={entries.length > 0}
      entries={entries}
      pal={pal}
      lang={lang}
      onClose={() => {
        setEntries([]);
        void markSeen();
      }}
    />
  );
}

const DETAIL_OPTIONS = sessionStackOptions(Platform.OS, Platform.Version);

function useInlineSplitShell(): boolean {
  const sizeClass = useSizeClass();
  const hinge = useHingeState();
  const isPad = Platform.OS === 'ios' && Boolean((Platform as {isPad?: boolean}).isPad);
  return shouldUseInlineSplitShell({sizeClass, isPad, hingeAvailable: hinge.available});
}

// RadarRoute uses NativeStackNavigator on ordinary single-screen phones so native edge
// swipe-back works untouched, and hosts the mounted SplitShell on iPads, regular windows,
// and foldable hinge devices so resizes and fold transitions never unmount the active reader.
function RadarRoute() {
  return useInlineSplitShell() ? <SplitShell /> : <RadarScreen />;
}

type PaneIntent = {
  generation: number;
  target: string;
  pane: string;
  sessionId?: string;
  homeId?: string;
  kind?: string;
  settled: boolean;
};

// Notification ownership outlives the mac.url-keyed workspace. Selection is
// persisted asynchronously: neither the old bridge nor a stale completion may
// spend a new server's intent during that interval.
function usePaneIntent() {
  const app = useApp();
  const appRef = useRef(app);
  appRef.current = app;
  const [pending, setPending] = React.useState<PaneIntent | null>(null);
  const current = useRef<PaneIntent | null>(null);
  const generation = useRef(0);
  const selections = useRef(0);
  const live = useRef(true);
  const publish = React.useCallback((next: PaneIntent | null) => {
    current.current = next;
    setPending(next);
  }, []);
  useEffect(() => {
    live.current = true;
    return () => {live.current = false; current.current = null;};
  }, []);
  const request = React.useCallback((pane: string, target: string, sessionId?: string, homeId?: string, kind?: string) => {
    if (!live.current) return;
    // A newer tap for the current server must still queue behind an older
    // foreign selection, otherwise that write would switch away underneath it.
    const switching = target !== appRef.current.activeUrl || selections.current > 0;
    const intent: PaneIntent = {
      generation: ++generation.current,
      target,
      pane,
      ...(sessionId ? {sessionId} : {}),
      ...(homeId ? {homeId} : {}),
      ...(kind ? {kind} : {}),
      settled: !switching,
    };
    publish(intent);
    if (!switching) return;
    selections.current++;
    void appRef.current.selectServer(target).then(() => {
      if (live.current && current.current?.generation === intent.generation) {
        publish({...intent, settled: true});
      }
    }, () => {
      if (live.current && current.current?.generation === intent.generation) publish(null);
    }).finally(() => {selections.current--;});
  }, [publish]);
  const take = React.useCallback((intent: PaneIntent, workspace: string | null) => {
    if (!live.current || current.current?.generation !== intent.generation ||
        !current.current.settled || intent.target !== workspace || appRef.current.activeUrl !== workspace) return false;
    publish(null); // clear before navigation/ready can re-enter
    return true;
  }, [publish]);
  React.useLayoutEffect(() => {
    // Observe committed user departure/disconnect; do not resurrect on revisit.
    // In-flight selectServer writes retain their original AppContext ordering.
    if (current.current?.settled && current.current.target !== app.activeUrl) publish(null);
  }, [app.activeUrl, pending, publish]);
  return {pending, request, take};
}

// RootPushListener stays mounted at Root even when no active Mac is open
// (ServersScreen or headless background quick-reply launch), so taps,
// Live Activity gtmux://pane deep links, and inline replies always execute.
function RootPushListener({handoff}: {handoff: ReturnType<typeof usePaneIntent>}) {
  const {pushEnabled, servers, setPushToken, setServerPushEnabled, lang} = useApp();
  const serversRef = useRef(servers);
  serversRef.current = servers;
  const handoffRef = useRef(handoff);
  handoffRef.current = handoff;
  const setServerPushRef = useRef(setServerPushEnabled);
  setServerPushRef.current = setServerPushEnabled;
  const langRef = useRef(lang);
  langRef.current = lang;
  const snoozeTimers = useRef<Map<string, ReturnType<typeof setTimeout>>>(new Map());
  const live = useRef(true);

  useEffect(() => {
    live.current = true;
    const timers = snoozeTimers.current;
    return () => {
      live.current = false;
      for (const id of timers.values()) clearTimeout(id);
      timers.clear();
    };
  }, []);

  const onTap = (pane: string, server?: string, meta?: PushTapMeta) => {
    if (!live.current) return;
    if (pane === 'gtmux-test') return;
    const source = sourceForPush(serversRef.current, server ?? '', meta?.serverId);
    if (!source) {
      Alert.alert(langRef.current === 'zh' ? '无法确认这条通知来自哪台已保存的服务器' : 'Could not match this notification to a saved server');
      return;
    }
    handoffRef.current.request(pane, source.url, meta?.sessionId, meta?.homeId, meta?.kind);
  };

  const onQuickReply = async (pane: string, server: string | undefined, value: string, meta?: PushReplyMeta) => {
    const target = sourceForPush(serversRef.current, server ?? '', meta?.serverId);
    if (Debug.logNet) Debug.record({event: 'push-quick-reply', at: Date.now(), matched: !!target, action: meta?.action ?? ''});
    if (!target) return;

    const candidates = [target.url, ...(target.alts ?? []).filter(u => u && u !== target.url)];

    if (meta?.action === 'SNOOZE_30M') {
      const currentPushToken = getPushToken() ?? (await loadPushToken().catch(() => null)) ?? undefined;
      let unsupported = false;
      for (const url of candidates) {
        const res = await new GtmuxClient(url, target.token)
          .snoozePush(30 * 60, currentPushToken)
          .catch(() => ({ok: false as const, status: 0, unsupported: false}));
        if (res.ok) {
          const prev = snoozeTimers.current.get(target.url);
          if (prev) {
            clearTimeout(prev);
            snoozeTimers.current.delete(target.url);
          }
          if (Debug.logNet) Debug.record({event: 'push-snooze-ok', at: Date.now(), snoozeUntil: res.snoozeUntil ?? 0});
          return;
        }
        if (res.unsupported) {
          unsupported = true;
          break;
        }
        // 400 / 401 / 403 are authoritative server answers — stop trying alts without unregistering push.
        if (res.status && res.status >= 400 && res.status < 500) {
          if (Debug.logNet) Debug.record({event: 'push-snooze-refused', at: Date.now(), status: res.status});
          return;
        }
      }
      if (!unsupported) {
        if (Debug.logNet) Debug.record({event: 'push-snooze-failed', at: Date.now()});
        return;
      }
      // Backward-compatible fallback for older Macs without POST /api/push/snooze.
      const prev = snoozeTimers.current.get(target.url);
      if (prev) clearTimeout(prev);
      await setServerPushRef.current(target.url, false).catch(() => {});
      const timer = setTimeout(() => {
        snoozeTimers.current.delete(target.url);
        void setServerPushRef.current(target.url, true).catch(() => {});
      }, 30 * 60_000);
      snoozeTimers.current.set(target.url, timer);
      return;
    }

    const payload = {
      text: value,
      ...(meta?.enter ? {enter: true} : {}),
      ...(meta?.promptId ? {prompt_id: meta.promptId} : {}),
    };
    for (const url of candidates) {
      const res = await new GtmuxClient(url, target.token).sendResult(pane, payload).catch(() => ({ok: false as const, status: 0, reason: 'network'}));
      if (res.ok) {
        if (Debug.logNet) Debug.record({event: 'push-send-ok', at: Date.now()});
        return;
      }
      // 409 prompt-changed / 401 / 403 / 400 are authoritative server answers — stop trying alts.
      if (res.status && res.status >= 400 && res.status < 500) {
        if (Debug.logNet) Debug.record({event: 'push-send-refused', at: Date.now(), status: res.status});
        return;
      }
    }
    if (Debug.logNet) Debug.record({event: 'push-send-failed', at: Date.now()});
  };

  useEffect(() => {
    if (Debug.noPush) return;
    let teardown: (() => void) | undefined;
    let cancelled = false;
    const lifecycle = new AbortController();
    setupPush(onTap, setPushToken, onQuickReply, pushEnabled, lifecycle.signal)
      .then(t => {
        if (cancelled) t();
        else teardown = t;
      })
      .catch(() => {});
    return () => {
      cancelled = true;
      lifecycle.abort();
      teardown?.();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pushEnabled]);

  // Handle Live Activity Lock Screen / Dynamic Island deep links (`gtmux://pane?...`).
  useEffect(() => {
    const handleUrl = (url: string | null) => {
      if (!url || !live.current) return;
      const parsed = parsePaneDeepLink(url);
      if (!parsed) return;
      const source = sourceForPush(serversRef.current, parsed.server ?? '', parsed.serverId);
      if (!source) return;
      handoffRef.current.request(parsed.pane, source.url);
    };
    Linking.getInitialURL?.().then(handleUrl).catch(() => {});
    const sub = Linking.addEventListener?.('url', e => handleUrl(e.url));
    return () => sub?.remove?.();
  }, []);

  return null;
}

export function parseHQHighlightTarget(
  pane: string,
  kind?: string,
): Omit<HQDestination, 'at'> | null {
  if (pane.startsWith('hq:matter:')) {
    const id = pane.slice('hq:matter:'.length).trim();
    return id ? {kind: 'matter', id} : {kind: 'overview'};
  }
  if (pane.startsWith('hq:proposal:')) {
    const id = pane.slice('hq:proposal:'.length).trim();
    return id ? {kind: 'proposal', id} : {kind: 'overview'};
  }
  if (pane.startsWith('hq:')) {
    return {kind: 'overview'};
  }
  if (!pane && kind === 'hq-highlight') {
    return {kind: 'overview'};
  }
  return null;
}

// Shared helper for opening a pane, readable desktop conversation, or HQ highlight
// destination from a push tap or an in-app alert banner.
export function openWorkspacePane(
  agents: Agent[],
  select: ReturnType<typeof useWorkspace>['select'],
  lang: string,
  pane: string,
  sessionId?: string,
  homeId?: string,
  kind?: string,
) {
  const hqTarget =
    pane.startsWith('hq:') || (!pane && !sessionId && kind === 'hq-highlight')
      ? parseHQHighlightTarget(pane, kind)
      : null;
  if (hqTarget) {
    requestHQDestination(hqTarget);
    const supervisor = agents.find(a => a.role === 'supervisor');
    const hqAgent: Agent = supervisor ?? {
      pane_id: '',
      session: 'hq',
      window: '',
      pane: '',
      loc: '',
      agent: 'HQ',
      role: 'supervisor',
      status: 'idle',
      task: '',
      latest: false,
      activity: false,
      source: 'tmux',
    };
    select({kind: 'hq', agent: hqAgent});
    return;
  }
  if (!pane && !sessionId) return;
  const found = agents.find(a =>
    (pane && a.pane_id === pane) ||
    (!pane && sessionId && a.session_id === sessionId && (!homeId || a.home_id === homeId)),
  );
  if (found?.source === 'native' || (!pane && sessionId)) {
    if (found && canReadConversation(found) && found.session_id) {
      select({kind: 'pane', agent: found});
      return;
    }
    if (!found && sessionId) {
      // Hydrate as a native placeholder if agents haven't loaded yet.
      const nativePlaceholder: Agent = {
        pane_id: '', session: '', window: '', pane: '', loc: '', agent: '',
        status: 'working', task: '', latest: false, activity: false, source: 'native',
        session_id: sessionId, ...(homeId ? {home_id: homeId} : {}), can_read_conversation: true,
      };
      select({kind: 'pane', agent: nativePlaceholder});
      return;
    }
    const adoptable = found ? isAdoptable(found) : false;
    Alert.alert(
      lang === 'zh' ? '外部会话（不在 tmux）' : 'External session (not in tmux)',
      lang === 'zh'
        ? adoptable
          ? '这个会话运行在外部客户端或普通终端窗口中，当前设备无法直接查看终端画面或输入。若要远程控制，可在服务器上用 gtmux adopt 加会话 ID 转入 tmux。'
          : '这个会话运行在外部客户端或普通终端窗口中，当前设备只能感知状态，无法查看画面或输入。'
        : adoptable
        ? 'This session runs outside tmux, so this device cannot view its screen or send input directly. To control it remotely, move it into tmux on the server with gtmux adopt.'
        : 'This session runs outside tmux, so this device can only see its status and cannot view its screen or send input.',
    );
    return;
  }
  const agent: Agent =
    found ?? {
      pane_id: pane, session: '', window: '', pane: '', loc: '', agent: '',
      status: 'working', task: '', latest: false, activity: false, source: 'tmux',
    };
  select(agent.role === 'supervisor' ? {kind: 'hq', agent} : {kind: 'pane', agent});
}

// WorkspacePushConsumer runs in WorkspaceSurface's headless background slot to consume
// queued pane intents and push active-target state to native foreground suppression.
// It renders null so no visual UI ever mounts outside SafeAreaProvider.
export function WorkspacePushConsumer({
  navRef,
  handoff,
  inlineSplit = false,
}: {
  navRef: any;
  handoff: ReturnType<typeof usePaneIntent>;
  inlineSplit?: boolean;
}) {
  const {agents} = useAgents();
  const {mac, activeUrl, lang} = useApp();
  const {select, selection, inlineReaderVisible = false} = useWorkspace();
  const selectRef = useRef(select);
  selectRef.current = select;
  const activeUrlRef = useRef(activeUrl);
  activeUrlRef.current = activeUrl;
  const agentsRef = useRef(agents);
  agentsRef.current = agents;
  const langRef = useRef(lang);
  langRef.current = lang;

  const [activeRoute, setActiveRoute] = React.useState<{name?: string; params?: Record<string, unknown>}>(() => {
    if (!navRef?.isReady?.()) return {};
    const route = navRef.getCurrentRoute?.();
    return route ? {name: route.name, params: route.params} : {};
  });

  useEffect(() => {
    const syncRoute = () => {
      if (!navRef?.isReady?.()) {
        setActiveRoute(prev => (prev.name === undefined && prev.params === undefined ? prev : {}));
        return;
      }
      const route = navRef.getCurrentRoute?.();
      const next = route ? {name: route.name, params: route.params} : {};
      setActiveRoute(prev => (prev.name === next.name && prev.params === next.params ? prev : next));
    };
    syncRoute();
    const unsubReady = navRef?.addListener?.('ready', syncRoute);
    const unsubState = navRef?.addListener?.('state', syncRoute);
    return () => {
      unsubReady?.();
      unsubState?.();
    };
  }, [navRef]);

  // Report the currently visible (server, pane) to native so iOS/Android suppress
  // redundant system banners ONLY when that exact pane/HQ view is actually on screen.
  useEffect(() => {
    const activePane = visibleNotificationPane({
      routeName: activeRoute.name,
      routeParams: activeRoute.params,
      inlineSplit,
      inlineReaderVisible,
      selection,
    });
    if (activePane) {
      setActiveNotificationTarget(mac?.serverId ?? '', mac?.macName ?? mac?.name ?? '', activePane);
    } else {
      setActiveNotificationTarget('', '', '');
    }
    return () => {
      setActiveNotificationTarget('', '', '');
    };
  }, [mac?.serverId, mac?.macName, mac?.name, activeRoute, inlineSplit, inlineReaderVisible, selection]);

  const handoffRef = useRef(handoff);
  handoffRef.current = handoff;
  const bridgeLive = useRef(true);
  const flushPane = React.useCallback(() => {
    const intent = handoffRef.current.pending;
    if (!bridgeLive.current || !navRef.isReady() || !intent) return;
    if (handoffRef.current.take(intent, activeUrlRef.current)) {
      openWorkspacePane(agentsRef.current, selectRef.current, langRef.current, intent.pane, intent.sessionId, intent.homeId, intent.kind);
    }
  }, [navRef]);
  useEffect(() => {
    bridgeLive.current = true;
    const unsubscribe = navRef.addListener('ready', flushPane);
    flushPane();
    return () => {bridgeLive.current = false; unsubscribe();};
  }, [navRef, flushPane]);
  useEffect(() => {flushPane();}, [handoff.pending, flushPane]);

  return null;
}

// WorkspaceAlertBanner renders inside WorkspaceSurface (inside SafeAreaProvider, above
// NavigationContainer) so SSE alert banners have valid safe-area insets and visible z-order.
function WorkspaceAlertBanner() {
  const {agents, banner = null, dismissBanner} = useAgents();
  const {lang, t} = useApp();
  const {select} = useWorkspace();
  if (!banner) return null;
  const onBannerPress = (alert: AlertType) => {
    if (alert.pane || alert.session_id) {
      openWorkspacePane(agents, select, lang, alert.pane, alert.session_id, alert.home_id);
    }
  };
  return <AlertBanner alert={banner} t={t} onPress={onBannerPress} onDismiss={() => dismissBanner?.()} />;
}

function SizeClassSync({navRef, inlineSelection}: {navRef: any; inlineSelection: boolean}) {
  const {mode, selection} = useWorkspace();
  const prevMode = useRef(mode);
  const selectionRef = useRef(selection);
  selectionRef.current = selection;

  useEffect(() => {
    const previous = prevMode.current;
    prevMode.current = mode;
    if (previous === mode || !navRef.isReady?.()) return;
    const currentRoute = navRef.getCurrentRoute?.()?.name;
    const action = sizeClassTransitionAction(previous, mode, selectionRef.current, currentRoute);
    if (action.kind === 'popToRadar') {
      navRef.dispatch(StackActions.popToTop());
    } else if (!inlineSelection && action.kind === 'openSelection') {
      navRef.navigate(action.route, action.params);
    }
  }, [mode, inlineSelection, navRef]);

  return null;
}

function Root() {
  const {ready, mac, pal, lang, scheme, rememberAddresses, rememberServerId, followMove, removeServer, t, pushEnabled, pushKinds} = useApp();
  const navRef = useNavigationContainerRef();
  const paneIntent = usePaneIntent();
  const sizeClass = useSizeClass();
  const inlineSplit = useInlineSplitShell();
  useUsageWidgetContext();
  // Inline selections keep the active reader mounted in SplitShell; if the user is
  // currently on a secondary stack screen (e.g. Settings or a pushed neighbor pane),
  // pop back to Radar so the selected item is immediately visible.
  const returnToWorkspace = React.useCallback(() => {
    if (!navRef.isReady?.()) return;
    if ((navRef as any).getCurrentRoute?.()?.name !== 'Radar') {
      navRef.dispatch(StackActions.popToTop());
    }
  }, [navRef]);
  const navigateSel = React.useCallback((route: string, params?: Record<string, unknown>) => {
    (navRef as any).navigate(route, params);
  }, [navRef]);

  // Restore settings with the shared launch identity. The capture flag is only
  // supplied to an isolated UI-test app; ordinary startup has no minimum delay.
  if (!ready || Debug.showSplash) {
    return <SafeAreaProvider><Splash pal={pal} lang={lang} /></SafeAreaProvider>;
  }

  // Keep RootPushListener in one stable tree position across mac null/non-null
  // transitions so active snooze timers and push subscriptions are never wiped.
  // key={mac.url}: switching to another Mac fully remounts the agent store +
  // navigator with the new base/token (no stale SSE / selection bleed-over).
  return (
    <>
      <RootPushListener handoff={paneIntent} />
      {!mac ? (
        <SafeAreaProvider>
          <ServersScreen />
        </SafeAreaProvider>
      ) : (
        <AgentsProvider
          key={mac.url}
          base={mac.url}
          token={mac.token}
          name={mac.name}
          serverId={mac.serverId}
          scope={mac.scope}
          liveActivity={mayNotify(pushEnabled, pushKinds, mac)}
          alts={mac.alts}
          onAddresses={(list, route) => void rememberAddresses(mac.url, list, route)}
          onServerId={id => void rememberServerId(mac.url, id)}
          onMoved={to => void followMove(mac.url, to)}
          onRevoked={
            mac.scope === 'guest'
              ? () => {
                  Alert.alert(t('guestRevokedTitle'), t('guestRevokedBody').replace('{name}', mac.name));
                  void removeServer(mac.url);
                }
              : undefined
          }>
          <WorkspaceProvider mode={sizeClass} navigate={navigateSel} inlineSelection={inlineSplit} onInlineSelect={inlineSplit ? returnToWorkspace : undefined}>
          <WorkspaceSurface background={<WorkspacePushConsumer navRef={navRef} handoff={paneIntent} inlineSplit={inlineSplit} />}>
          <SizeClassSync navRef={navRef} inlineSelection={inlineSplit} />
          <KeyCommandBridge navRef={navRef} />
          <UsageWidgetBridge />
          <WhatsNew />
          <NavigationContainer ref={navRef} theme={scheme === 'dark' ? DarkTheme : DefaultTheme}>
            <Stack.Navigator screenOptions={APP_STACK_OPTIONS}>
              <Stack.Screen name="Radar" component={RadarRoute} />
              <Stack.Screen name="Detail" component={DetailScreen} options={DETAIL_OPTIONS} />
              <Stack.Screen name="Panes" component={PaneBrowserScreen} />
              <Stack.Screen name="HQ" component={HQScreen} />
              <Stack.Screen name="Servers" component={ServersScreen} />
              <Stack.Screen name="Settings" component={SettingsScreen} />
              <Stack.Screen name="ManageMac" component={ManageMacScreen} />
              <Stack.Screen name="Route" component={RouteScreen} />
              <Stack.Screen name="AccessHistory" component={AccessHistoryScreen} />
              <Stack.Screen name="Diag" component={DiagScreen} />
            </Stack.Navigator>
          </NavigationContainer>
          <WorkspaceAlertBanner />
          </WorkspaceSurface>
          </WorkspaceProvider>
        </AgentsProvider>
      )}
    </>
  );
}

// ThemedStatusBar lives inside AppProvider so it follows the effective theme
// (the user's System/Light/Dark override), not just the raw system scheme.
function ThemedStatusBar() {
  const {scheme} = useApp();
  return <StatusBar barStyle={scheme === 'dark' ? 'light-content' : 'dark-content'} />;
}

export default function App() {
  return (
    <WindowMetricsProvider>
      <HingeProvider>
        <AppProvider>
          <ThemedStatusBar />
          <Root />
        </AppProvider>
      </HingeProvider>
    </WindowMetricsProvider>
  );
}
