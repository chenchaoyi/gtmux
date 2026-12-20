import {canReadConversation} from '../api/types';
// RadarPanel — the agent list, ONCE (change ipad-universal-app, D3).
//
// The phone's radar screen and the iPad's sidebar are this one component. They differ
// by props only: `variant` ('screen' floats the HQ disc over the list and owns the safe
// area; 'sidebar' carries the HQ card in its header, a hide button, and the selected row's
// accent). Opening a row, HQ or All panes goes through the workspace (`select`), which
// the shell turns into navigation (phone) or a main-pane change (iPad) — the panel never
// knows which. Before this, `SplitScreen` was a copy of this file's chrome, and every
// radar change since 2026-07 landed on the phone only.
//
// Initial fetch + SSE-driven refetch (via AgentsContext), pull-to-refresh, and an in-app
// alert banner. Status language mirrors the menu-bar app.

import React, {useEffect, useRef, useState} from 'react';
import {StyleSheet, Text, TouchableOpacity, useWindowDimensions, View} from 'react-native';
import {SafeAreaView, useSafeAreaInsets} from 'react-native-safe-area-context';
import {HoverPressable} from '../ui/HoverPressable';
import {NavigationContext} from '@react-navigation/native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import {SectionKey} from '../api/types';
import type {ServerMode} from '../api/types';
import {useAgents} from '../state/AgentsContext';
import {createReadTask, startReadPolling, useScreenFocused} from '../state/readTask';
import {USAGE_READ_TIMEOUT_MS} from './usageFailure';
import {Agent} from '../api/types';
import {useApp} from '../state/AppContext';
import {Debug} from '../debug';
import {ChromeText} from '../ui/ChromeText';
import {RadarReadState} from './RadarReadState';
import {isWorkerRow} from '../state/activityItems';
import {PanesIcon} from '../ui/Icons';
import {DISC_CLEARANCE, HQDisc} from '../ui/HQDisc';
import {HQCard} from '../ui/HQCard';
import {SidebarIcon} from '../ui/Icons';
import {useWorkspace} from '../state/WorkspaceContext';
import {OfflineBanner} from '../ui/OfflineBanner';
import {SectionList} from '../ui/SectionList';
import {SessionFollowSheet} from '../ui/SessionFollowSheet';
import {RowSheet} from '../ui/RowSheet';
import {askHQPromptForPane} from '../ui/rowSheetModel';
import {RadarSummary} from '../ui/RadarSummary';
import {SettingsIcon} from '../ui/SettingsIcon';
import {BRAND, StatusColor, counts} from '../ui/theme';
import {SIcon} from '../ui/SettingsIcons';
import {NewSessionAction} from '../ui/NewSessionAction';
import {TestIds} from '../constants/testIds';
import {RADAR_COLLAPSED_KEY} from '../state/uiState';
import {radarTitleLayout} from './radarHeader';

const COLLAPSED_KEY = RADAR_COLLAPSED_KEY;

export type RadarVariant = 'screen' | 'sidebar';

/** The demo's two affordances the real radar does not have (MOBILE §18): a way out, and
 * the "pair your Mac" call to action. Their presence is what makes a panel a demo. */
export interface DemoChrome {
  onExit: () => void;
  onPair: () => void;
}

export function RadarPanel({
  variant,
  selectedId,
  activeSection,
  onHideSidebar,
  demo: demoChrome,
}: {
  variant: RadarVariant;
  /** The row wearing the accent bar (sidebar). */
  selectedId?: string;
  /** Which sidebar top-level surface is active on the regular shell ('hq' | 'panes' | 'pane'). */
  activeSection?: 'hq' | 'panes' | 'pane';
  /** The sidebar's hide button (regular shell only). */
  onHideSidebar?: () => void;
  /** Present in demo mode: the same panel over the fake client, plus the demo's exit and
   * pairing controls. The demo renders OUTSIDE the navigator, so nothing here may need one. */
  demo?: DemoChrome;
}) {
  // Outside the navigator (the demo) this is undefined and the routes it reaches — Servers,
  // Settings — are not offered; inside, it is the screen's own navigation.
  const navigation = React.useContext(NavigationContext) as {navigate: (r: string, p?: unknown) => void} | undefined;
  const insets = useSafeAreaInsets();
  const focused = useScreenFocused();
  const {select, cursor} = useWorkspace();
  const sidebar = variant === 'sidebar';
  // The long-press sheet. The row IS the whole state (null = closed), so a stale sheet
  // cannot linger after a refresh replaces the list.
  const [followAgent, setFollowAgent] = useState<Agent | null>(null);
  const [sheetAgent, setSheetAgent] = useState<Agent | null>(null);
  const {agents, conn, lastUpdated, refresh, isGuest, shareStale, client, serverModeRev = 0, read} = useAgents();
  const {t, pal, lang, mac} = useApp();
  const listRead = read ?? {hasValue: false, refreshing: conn === 'connecting', error: conn === 'unauthorized' ? 'access' as const : conn === 'offline' ? 'failed' as const : null};
  const pullOwner = useRef<object | null>(null);
  const pullDeadline = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => {
    pullOwner.current = null; setRefreshing(false);
    return () => {
      pullOwner.current = null;
      if (pullDeadline.current !== null) clearTimeout(pullDeadline.current);
      pullDeadline.current = null;
    };
  }, [client]);
  const staleShare = isGuest && shareStale;
  const shareStaleText = lang === 'zh' ? '分享授权已失效，请联系所有者重新授权。' : 'Share access has expired. Ask the owner to grant access again.';
  const [desktopFocus, setDesktopFocus] = useState(true);
  useEffect(() => {
    let alive = true;
    setDesktopFocus(true); // Older servers have no capability field.
    if (!isGuest && !demoChrome) client.host().then(answer => {
      if (alive && answer.ok) setDesktopFocus(answer.info.capabilities?.desktop_focus !== false);
    }).catch(() => {});
    return () => { alive = false; };
  }, [client, isGuest, demoChrome]);
  useEffect(() => { setFollowAgent(null); setSheetAgent(null); }, [client]);
  const [refreshing, setRefreshing] = useState(false);
  // Genuine resource BOTTLENECK (the machine's "red" tier: disk critically low / memory
  // critical / load pinned) feeds the HQ disc's red "resource" state. A soft "amber"
  // heads-up (e.g. 37GB free — below the amber line but nowhere near empty) does NOT
  // redden the disc: red is reserved for "act now / needs your call", so a background
  // disk note must not read like a session waiting on you (低噪). Polled slowly (it
  // changes on a human/machine cadence, not per frame), owner only — /api/usage is an
  // owner surface. `false` = no bottleneck.
  const [resCrit, setResCrit] = useState(false);
  useEffect(() => {
    if (isGuest || demoChrome || !focused) return;
    const task = createReadTask(
      signal => client.usage(signal),
      u => setResCrit(u?.resource?.machine?.tier === 'red'),
      {timeoutMs: USAGE_READ_TIMEOUT_MS},
    );
    return startReadPolling(task, 25_000);
  }, [client, isGuest, demoChrome, focused]);
  // Collapsed sections persist across launches (MOBILE §3).
  const [collapsed, setCollapsed] = useState<Set<SectionKey>>(new Set());
  // "Waiting only" narrows the list to the panes needing you (MOBILE §3/§8) — a fast
  // triage lever when many agents are running. Session-scoped (not persisted): it's a
  // transient filter, and auto-clears itself once nothing is waiting (see below).
  const [waitingOnly, setWaitingOnly] = useState(false);

  useEffect(() => {
    let alive = true;
    AsyncStorage.getItem(COLLAPSED_KEY)
      .then(raw => {
        if (!alive || !raw) return;
        try {
          const validKeys = new Set<string>(['waiting', 'working', 'idle', 'running', 'native', 'watched', 'errored', 'desktop']);
          const parsed = (JSON.parse(raw) as string[]).filter(k => validKeys.has(k)) as SectionKey[];
          setCollapsed(new Set(parsed));
        } catch {}
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, []);

  const onToggle = (st: SectionKey) => {
    setCollapsed(prev => {
      const next = new Set(prev);
      next.has(st) ? next.delete(st) : next.add(st);
      AsyncStorage.setItem(COLLAPSED_KEY, JSON.stringify([...next])).catch(() => {});
      return next;
    });
  };

  const c = counts(agents);
  // Auto-clear the filter once nothing is waiting, so it never strands the user on an
  // empty list after they answer the last pane.
  useEffect(() => {
    if (waitingOnly && c.waiting === 0) setWaitingOnly(false);
  }, [waitingOnly, c.waiting]);
  // The list the sections are built from — narrowed to waiting when the filter is on.
  const shown = waitingOnly ? agents.filter(a => a.status === 'waiting') : agents;

  const onRefresh = async () => {
    if (pullOwner.current !== null) return;
    // Probe (debug builds only): did the pull actually reach the list? A collapsed
    // radar is shorter than the screen, and a list sized to its content leaves the
    // blank half unreachable — see ui/SectionList.test.tsx.
    if (Debug.logNet) Debug.record({event: 'radar-refresh'});
    const owner = {}; pullOwner.current = owner;
    setRefreshing(true);
    // This action's budget starts at the tap, including time queued behind a
    // background read. Expiry releases feedback, not the shared read lane.
    const deadline = new Promise<void>(resolve => {pullDeadline.current = setTimeout(resolve, 15_000);});
    try {await Promise.race([refresh(), deadline]);} finally {
      if (pullOwner.current === owner) {
        pullOwner.current = null;
        if (pullDeadline.current !== null) clearTimeout(pullDeadline.current);
        pullDeadline.current = null;
        setRefreshing(false);
      }
    }
  };

  // The supervisor (中控) is the meta-layer, so on the phone it renders as a FLOATING
  // DISC over the list (ui/HQDisc), NOT a section row (theme.sections excludes role
  // rows) and NOT a top card (which read too much like a session). Tap → HQScreen;
  // absent → no disc (starting one needs the Mac; no dead control).
  const hq = agents.find(a => a.role === 'supervisor');
  // The disc floats over the phone radar for the owner; the list leaves room to scroll
  // clear of it (SectionList floatClearance).
  const showDisc = !sidebar && !isGuest && (!!hq || conn === 'live');

  // Server mode is a MACHINE state, not an agent state, so it never becomes a radar
  // row — it rides the header as a quiet chip, present only while true. This is the
  // "you can always tell" half of the feature: the menu bar has its own indicator,
  // and the phone needs one too, or a user away from their Mac has no way to know
  // it is being kept awake. Read at once when the Mac says it changed (serverModeRev) or
  // the stream came back; the slow poll stays as the fallback, since that hint is not
  // guaranteed to arrive (a Mac that sleeps takes the stream with it).
  const [srv, setSrv] = useState<ServerMode | null>(null);
  useEffect(() => {
    // The demo's client deliberately does not answer host-state calls (demoClient
    // `NotInDemo`): a stub that looked like a Mac would be worse than no call.
    if (demoChrome || !focused) return;
    const task = createReadTask(
      signal => (signal ? client.serverMode(signal) : client.serverMode()),
      m => setSrv(m),
    );
    return startReadPolling(task, 30_000);
  }, [client, demoChrome, serverModeRev, focused]);
  const srvOn = !!srv && (srv.system_disablesleep || srv.state === 'lapsed');

  // In the SIDEBAR the header's one row has to hold the Mac's name, a switch chip, a
  // status dot and three buttons inside 320pt, and the name is what loses: "ccy-MBP2024"
  // came out as "ccy…", a chip whose whole job is to say WHICH Mac saying three letters.
  // So on that shell the name takes a line of its own and the controls sit under it,
  // right-aligned — the shape an iPadOS sidebar uses anyway.
  const stacked = !!sidebar;
  const {width: windowWidth, fontScale} = useWindowDimensions();
  const titleText = demoChrome && !Debug.shotMode ? (lang === 'zh' ? '演示' : 'Demo') : mac?.name || 'gtmux';
  const titleLayout = radarTitleLayout(titleText, {
    sidebar,
    reconnecting: String(conn) === 'reconnecting',
    windowWidth,
    fontScale,
  });
  const Header = (
    <View style={styles.header}>
      <View style={[styles.headerTop, stacked && styles.headerStacked]}>
        {/* The title is the switch: "● <name> ⌄". The connection dot leads the name, a
            brand chevron follows it, and the run is one target into the Servers page.
            A grey ⇄ square between the name and the dot went unnoticed (2026-10-05,
            servers-reachability). The dot stays its own accessibility element (the
            e2e reads "Connection: …" off it); the chip's hit area reaches over it. */}
        <View style={styles.titleRun}>
          <ConnDot conn={conn} t={t} pal={pal} lang={lang} awake={srvOn} />
          <TouchableOpacity
            testID={TestIds.radar.serverChip}
            accessibilityLabel={lang === 'zh' ? `切换服务器：${mac?.name || 'gtmux'}` : `Switch server: ${mac?.name || 'gtmux'}`}
            style={styles.serverChip}
            disabled={!!demoChrome}
            onPress={() => navigation?.navigate('Servers')}
            hitSlop={titleHit}>
            {/* Adaptive title sizing: fits medium-long machine names on one line, then
                wraps cleanly into two compact lines inside the 40pt button height with
                middle ellipsis so distinguishing suffixes stay readable. */}
            <ChromeText
              style={[
                styles.brand,
                sidebar && styles.brandNarrow,
                {fontSize: titleLayout.fontSize, lineHeight: titleLayout.lineHeight, color: pal.fg},
              ]}
              numberOfLines={titleLayout.numberOfLines}
              ellipsizeMode={titleLayout.ellipsizeMode}
              adjustsFontSizeToFit={titleLayout.adjustsFontSizeToFit}
              minimumFontScale={titleLayout.minimumFontScale}>
              {titleText}
            </ChromeText>
            {!demoChrome && (
              <View style={styles.chevron} testID="radar-switch-chevron">
                <SIcon name="chevronDown" size={sidebar ? 16 : 18} color={BRAND} />
              </View>
            )}
          </TouchableOpacity>
        </View>
        <View style={[styles.headerRight, stacked && styles.headerRightStacked]}>
          {/* Browse ALL panes (tiered-pane-control): the opt-in secondary surface —
              reach a pane in a session with no agent. Kept off the radar itself so the
              agent-first list stays clean. Guests reach only their shared panes. */}
          {/* Each button owns a 40pt square and NOTHING claims space outside it. These
              two used to sit 14pt apart with 10pt of hitSlop on every side, so their
              touch areas OVERLAPPED by 6pt in the middle — and the overlap belonged to
              whichever came last in the tree, so aiming at the right half of "all panes"
              opened Settings instead. A gap you can see is not a gap you can hit. */}
          {!demoChrome && <NewSessionAction />}
          <HoverPressable
            testID={TestIds.radar.panes}
            accessibilityRole="button"
            accessibilityLabel={lang === 'zh' ? '所有 pane' : 'All panes'}
            accessibilityState={sidebar ? {selected: activeSection === 'panes'} : undefined}
            hoverColor={pal.rowSelected}
            onPress={() => select({kind: 'panes'})}
            style={[
              styles.headBtn,
              sidebar && activeSection === 'panes' && {backgroundColor: pal.rowSelected, borderRadius: 10},
            ]}>
            <PanesIcon size={19} color={sidebar && activeSection === 'panes' ? BRAND : pal.fg2} />
          </HoverPressable>
          {sidebar && onHideSidebar && (
            <HoverPressable
              testID={TestIds.radar.hideSidebar}
              accessibilityRole="button"
              accessibilityLabel={lang === 'zh' ? '收起侧栏' : 'Hide sidebar'}
              hoverColor={pal.rowSelected}
              onPress={onHideSidebar}
              style={[styles.headBtn, styles.headBtnHover]}>
              <SidebarIcon size={19} color={pal.fg2} />
            </HoverPressable>
          )}
          {demoChrome && Debug.shotMode ? null : demoChrome ? (
            <HoverPressable
              onPress={demoChrome.onExit}
              hoverColor={pal.rowSelected}
              style={[styles.headBtn, styles.headBtnHover]}
              accessibilityRole="button"
              accessibilityLabel={lang === 'zh' ? '关闭演示' : 'Close demo'}>
              <ChromeText style={[styles.closeDemo, {color: pal.fg3}]}>✕</ChromeText>
            </HoverPressable>
          ) : (
            <HoverPressable
              testID={TestIds.radar.settings}
              accessibilityRole="button"
              accessibilityLabel={lang === 'zh' ? '设置' : 'Settings'}
              hoverColor={pal.rowSelected}
              onPress={() => navigation?.navigate('Settings')}
              style={[styles.headBtn, styles.headBtnHover]}>
              <SettingsIcon size={20} color={pal.fg2} />
            </HoverPressable>
          )}
        </View>
      </View>
      {listRead.hasValue && <RadarSummary
        c={c}
        lang={lang}
        pal={pal}
        waitingOnly={waitingOnly}
        onToggleWaitingOnly={() => setWaitingOnly(v => !v)}
      />}
      {/* Demo: the sample-data banner, always shown in the shipped demo (App Review requires
          it), hidden in SHOT_MODE for clean store captures. */}
      {demoChrome && !Debug.shotMode && (
        <View style={styles.demoBanner}>
          <ChromeText style={[styles.demoChip, {color: StatusColor.working, borderColor: StatusColor.working}]}>DEMO</ChromeText>
          <Text style={[styles.demoBannerText, {color: pal.fg3}]} numberOfLines={2}>
            {lang === 'zh' ? '演示数据。每一屏都能点，配对你的服务器就能看到你自己的。' : 'Sample data. Every screen works; pair your server to see your own.'}
          </Text>
        </View>
      )}
      {/* The sidebar keeps the framed HQ card (a floating disc suits a phone list, a
          resident column suits a card); the phone floats the disc below. Show a quiet
          not-started card once live on iPad too so HQ discoverability matches phone. */}
      {sidebar && !isGuest && (hq || conn === 'live') && (
        <HQCard
          hq={hq}
          agents={agents}
          pal={pal}
          lang={lang}
          resourceCritical={resCrit}
          selected={activeSection === 'hq'}
          onPress={hq ? () => select({kind: 'hq', agent: hq}) : undefined}
          onKnowledge={hq ? () => select({kind: 'hq', agent: hq, openResource: {page: 'knowledge', at: Date.now()}}) : undefined}
        />
      )}
    </View>
  );

  const Empty = <RadarReadState read={listRead} conn={conn} isGuest={isGuest} staleShare={staleShare}
    filtered={waitingOnly && agents.some(isWorkerRow)} lang={lang} pal={pal} demo={!!demoChrome}
    onRetry={() => {void onRefresh();}} onConnections={navigation ? () => navigation.navigate('Servers') : undefined}
    onShowAll={() => setWaitingOnly(false)} />;

  // The screen owns its safe area; the sidebar sits inside the shell's.
  const Root: React.ComponentType<any> = sidebar ? View : SafeAreaView;
  const rootProps = sidebar ? {} : {edges: ['top']};
  const cachedIssue = listRead.hasValue && (!!listRead.error || conn === 'offline' || conn === 'unauthorized');
  const cachedAccess = listRead.error === 'access' || conn === 'unauthorized';
  return (
    <Root style={[styles.safe, {backgroundColor: pal.bg}]} {...rootProps} testID={TestIds.radar.screen}>
      {cachedIssue && <OfflineBanner serverName={mac?.name} lastUpdated={lastUpdated} lang={lang} pal={pal}
        kind={listRead.error ?? (cachedAccess ? 'access' : 'offline')} isGuest={isGuest}
        retrying={!cachedAccess && refreshing}
        actionLabel={cachedAccess ? (lang === 'zh' ? '连接设置' : 'Connections') : undefined}
        onRetry={cachedAccess ? (!isGuest && navigation ? () => navigation.navigate('Servers') : undefined) : onRefresh} />}
      {isGuest && (
        <View
          testID="radar-guest-banner"
          style={[styles.guestBanner, {backgroundColor: pal.surface, borderBottomColor: pal.divider}]}>
          <Text style={[styles.guestBannerText, {color: pal.fg2}]} numberOfLines={1}>
            {lang === 'zh'
              ? `以访客身份连到 ${mac?.name || '服务器'}${listRead.hasValue ? ` · ${agents.length} 个会话` : ''}`
              : `Guest on ${mac?.name || 'server'}${listRead.hasValue ? ` · ${agents.length} session${agents.length === 1 ? '' : 's'}` : ''}`}
          </Text>
          {staleShare && <Text style={[styles.guestBannerText, {color: pal.fg2}]}>{shareStaleText}</Text>}
        </View>
      )}
      <SectionList
        agents={shown}
        pal={pal}
        lang={lang}
        onPressAgent={a => { if (canReadConversation(a) && a.session_id && !isGuest) select({kind: 'pane', agent: a}); else if (a.source !== 'native') select({kind: 'pane', agent: a}); }}
        onLongPressAgent={setSheetAgent}
        refreshing={refreshing}
        onRefresh={onRefresh}
        collapsed={collapsed}
        onToggle={onToggle}
        selectedId={sidebar ? selectedId : cursor ?? undefined}
        ListHeaderComponent={Header}
        ListEmptyComponent={Empty}
        stale={conn === 'offline' || conn === 'unauthorized' || !!listRead.error}
        floatClearance={showDisc ? DISC_CLEARANCE : 0}
        isGuest={isGuest}
        onClearAllReview={!isGuest ? () => {
          client.setReviewFlag(null, 'clear_all').then(ok => { if (ok) refresh(); }).catch(() => {});
        } : undefined}
      />
      {followAgent && <SessionFollowSheet key={`${mac?.url}:${followAgent.session_id}`} agent={followAgent} client={client} lang={lang} pal={pal} onClose={() => setFollowAgent(null)} onSaved={() => { refresh(); }} />}
      <RowSheet
        onFollow={!isGuest && !demoChrome ? a => setFollowAgent(a) : undefined}
        onToggleReview={!isGuest ? a => {
          const action = a.needs_review ? 'clear' : 'mark';
          client.setReviewFlag(a.pane_id, action).then(ok => { if (ok) refresh(); }).catch(() => {});
        } : undefined}
        agent={sheetAgent}
        pal={pal}
        lang={lang}
        onClose={() => setSheetAgent(null)}
        onJump={!demoChrome && desktopFocus ? a => { client.focus(a.pane_id).catch(() => {}); } : undefined}
        onDiff={a => select({kind: 'pane', agent: a, openDiff: true})}
        loadOptions={a => client.options(a.pane_id)}
        onAct={(a, act) => {
          // Every talking action lands here. A numbered choice is a KEYSTROKE (an agent's
          // menu commits on the digit, and a bracketed paste of "1" selects nothing);
          // "stop" is Escape; the rest are text. `reply` with no number has nothing to
          // send yet, so it opens the session where the composer lives.
          if (act.kind === 'option' && act.n) {
            client.send(a.pane_id, {text: String(act.n)}).catch(() => {});
          } else if (act.kind === 'continue') {
            client.send(a.pane_id, {text: lang === 'zh' ? '继续' : 'continue', enter: true}).catch(() => {});
          } else if (act.kind === 'stop') {
            client.send(a.pane_id, {key: 'Escape'}).catch(() => {});
          } else if (act.kind === 'ask-hq') {
            if (hq) select({kind: 'hq', agent: hq, prefill: askHQPromptForPane(a.pane_id, lang)});
          } else {
            select({kind: 'pane', agent: a});
          }
        }}
      />
      {/* HQ floats over the list as a disc (the meta-layer, above the fleet) — always
          reachable, never scrolls away. Owner-only (a guest has no HQ). Shown even when
          HQ isn't started yet (a grey disc that explains how to start it), but only once
          connected so it doesn't flash "not started" mid-connect. */}
      {demoChrome && !Debug.shotMode && (
        <TouchableOpacity
          style={[styles.cta, {backgroundColor: StatusColor.working, marginBottom: Math.max(12, insets.bottom)}]}
          onPress={demoChrome.onPair}
          accessibilityRole="button"
          accessibilityLabel={lang === 'zh' ? '配对你的服务器' : 'Pair your server'}>
          <ChromeText style={styles.ctaText}>{lang === 'zh' ? '配对你的服务器' : 'Pair your server'}</ChromeText>
        </TouchableOpacity>
      )}
      {showDisc && (
        <HQDisc
          key={mac?.url ?? 'demo'}
          hq={hq}
          agents={agents}
          pal={pal}
          lang={lang}
          resourceCritical={resCrit}
          onOpen={() => hq && select({kind: 'hq', agent: hq})}
          onShortcut={hq ? page => select({kind: 'hq', agent: hq, openResource: {page, at: Date.now()}}) : undefined}
        />
      )}
    </Root>
  );
}

function ConnDot({conn, t, lang, awake}: any) {
  // D9: server name (shown in the chip) + a status dot — no "live" word; only an
  // abnormal state adds text (amber reconnecting / red offline / red rejected).
  const isRed = conn === 'offline' || conn === 'unauthorized';
  const color = conn === 'live' ? StatusColor.idle : isRed ? StatusColor.waiting : '#F59E0B';
  // The WORD appears only for a state nothing else announces. offline and unauthorized
  // each already own a full-width banner directly above this row — saying it twice cost
  // the header's width, squeezing the Mac's name to "Dev MBP…" and crowding the
  // buttons beside it. Reconnecting has no banner, so it keeps its word.
  const label = conn === 'reconnecting' ? t('reconnecting') : '';
  // A meaningful VoiceOver label for the status dot (the coloured dot alone is
  // invisible to screen readers).
  const a11y =
    conn === 'live' ? (lang === 'zh' ? '已连接' : 'connected') :
    conn === 'unauthorized' ? (lang === 'zh' ? '访问被拒' : 'access rejected') :
    conn === 'offline' ? (lang === 'zh' ? '离线' : 'offline') :
    (lang === 'zh' ? '重连中' : 'reconnecting');
  return (
    <View
      style={styles.conn}
      // `accessible` is what turns this into an element a screen reader can land on.
      // Without it RN leaves the View transparent to accessibility on iOS and the label
      // below never reaches the tree at all — measured 2026-09-04: the whole radar header
      // exposed `radar-server-chip` and no "Connection:" node anywhere. The connection
      // state was then carried by the coloured dot ALONE, which is the one channel a
      // screen-reader user does not have.
      accessible
      accessibilityRole="text"
      accessibilityLabel={
        (lang === 'zh' ? '连接：' : 'Connection: ') + a11y +
        (awake ? (lang === 'zh' ? '，服务器模式开启' : ', server mode on') : '')
      }>
      <View style={[styles.connDot, {backgroundColor: color}]} />
      {/* Server mode: a hairline ring around the connection dot, present only while
          it is on. Read-only by design — enabling needs a password typed at the Mac,
          and a switch that can only turn it off is not offered (MOBILE §18), though
          the owner API can request a stand-down without a prompt. So the phone SHOWS
          the state and never touches it. */}
      {awake ? <View style={[styles.connAwake, {borderColor: color}]} /> : null}
      {/* The word is shown only for an abnormal state (reconnecting/offline/rejected);
          color it with the STATE color (amber/red, same as the dot) so it is actually
          READABLE and severity-coded — pal.fg3 (34% opacity) rendered it nearly invisible. */}
      {label ? <ChromeText style={[styles.connText, {color}]}>{label}</ChromeText> : null}
    </View>
  );
}

// The title's target reaches left over the connection dot before the name.
const titleHit = {top: 10, bottom: 10, left: 22, right: 10};

const styles = StyleSheet.create({
  safe: {flex: 1},
  header: {paddingHorizontal: 14, paddingTop: 8, paddingBottom: 4},
  headerTop: {flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between'},
  titleRun: {flexDirection: 'row', alignItems: 'center', flexShrink: 1, minWidth: 0, marginRight: 4},
  serverChip: {flexDirection: 'row', alignItems: 'center', flexShrink: 1, minWidth: 0},
  chevron: {marginLeft: 3, marginTop: 1, flexShrink: 0},
  brand: {fontSize: 20, fontWeight: '800', flexShrink: 1},
  brandNarrow: {fontSize: 18},
  headerRight: {flexDirection: 'row', alignItems: 'center'},
  // the sidebar's two-line header: name on one line, controls under it
  headerStacked: {flexDirection: 'column', alignItems: 'stretch', gap: 2},
  headerRightStacked: {justifyContent: 'flex-end', marginTop: -2},
  // 40pt square, centred icon, 4pt apart: a finger-sized target that cannot overlap its
  // neighbour. (iOS asks for 44; 40 is what the header's height allows, and the two no
  // longer fight each other for the space between them.)
  headBtn: {width: 40, height: 40, alignItems: 'center', justifyContent: 'center', marginLeft: 4},
  headBtnHover: {borderRadius: 10},
  conn: {flexDirection: 'row', alignItems: 'center'},
  connDot: {width: 7, height: 7, borderRadius: 3.5, marginRight: 5},
  // A ring OUTSIDE the dot: same colour, so it reads as the same indicator in a
  // different state rather than as a second thing to decode.
  connAwake: {
    position: 'absolute', left: -3, top: -3, width: 13, height: 13,
    borderRadius: 6.5, borderWidth: 1, opacity: 0.75,
  },
  connText: {fontSize: 11},
  guestBanner: {paddingHorizontal: 16, paddingVertical: 7, borderBottomWidth: 1},
  guestBannerText: {fontSize: 12, fontWeight: '600'},
  banner: {paddingHorizontal: 14, paddingVertical: 10},
  bannerText: {color: '#fff', fontSize: 13, fontWeight: '600'},
  closeDemo: {fontSize: 20, fontWeight: '400'},
  demoBanner: {flexDirection: 'row', alignItems: 'center', gap: 8, paddingTop: 6, paddingBottom: 2},
  demoChip: {fontSize: 10, fontWeight: '800', letterSpacing: 0.6, borderWidth: 1, borderRadius: 5, paddingHorizontal: 5, paddingVertical: 1, overflow: 'hidden'},
  demoBannerText: {flex: 1, fontSize: 12, lineHeight: 16},
  cta: {marginHorizontal: 14, marginBottom: 12, paddingVertical: 12, borderRadius: 12, alignItems: 'center'},
  ctaText: {color: '#fff', fontSize: 15, fontWeight: '700'},
});
