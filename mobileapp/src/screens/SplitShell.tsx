// SplitShell — adaptive workspace shell (MOBILE §5): composes RadarPanel with the
// selected reader (`DetailView` / `HQView` / `PaneBrowserView`) and keeps that reader
// mounted as the window crosses the compact ↔ regular boundary. Selecting a different
// item intentionally replaces the reader; resizing, folding, or unfolding does not.
// This file must never grow a list, banner, or header of its own — `shellDrift.test.ts` guards it.

import React, {useContext, useEffect, useMemo, useRef, useState} from 'react';
import {BackHandler, PanResponder, ScrollView, StyleSheet, View} from 'react-native';
import {SafeAreaView, useSafeAreaInsets} from 'react-native-safe-area-context';
import {NavigationContext} from '@react-navigation/native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import {agentId, paneRowToAgent, sameAgent} from '../api/types';
import {useAgents} from '../state/AgentsContext';
import {useApp} from '../state/AppContext';
import {initialSelection, useWorkspace} from '../state/WorkspaceContext';
import {HoverPressable} from '../ui/HoverPressable';
import {SidebarIcon} from '../ui/Icons';
import {hqInspectorFits, sidebarWidth} from '../ui/layout';
import {useWindowDimensions} from '../ui/windowMetrics';
import {useDevicePosture} from '../duo/HingeContext';
import {duoSplitSidebarGeometry} from '../duo/layout';
import {TestIds} from '../constants/testIds';
import {KeyBus} from '../keys/bus';
import {DetailView} from './DetailScreen';
import {HQView} from './HQScreen';
import {PaneBrowserView} from './PaneBrowserScreen';
import {DemoChrome, RadarPanel} from './RadarPanel';
import {RadarReadState} from './RadarReadState';

const SIDEBAR_KEY = 'workspace.sidebarHidden';
export const EDGE_BACK_ZONE_PX = 28;
export const EDGE_BACK_COMMIT_DX = 64;
export const EDGE_BACK_COMMIT_VX = 0.45;

export function shouldTriggerEdgeBackGesture(
  x0: number,
  dx: number,
  dy: number,
  enabled: boolean,
): boolean {
  return enabled && x0 >= 0 && x0 <= EDGE_BACK_ZONE_PX && dx > 14 && dx > Math.abs(dy) * 1.5;
}

export function shouldCommitEdgeBackGesture(dx: number, vx: number): boolean {
  return dx >= EDGE_BACK_COMMIT_DX || (dx >= 28 && vx >= EDGE_BACK_COMMIT_VX);
}

export function SplitShell({demo}: {demo?: DemoChrome} = {}) {
  const {agents, read, conn, isGuest, shareStale, refresh} = useAgents();
  const {pal, lang} = useApp();
  const navigation = useContext(NavigationContext) as {
    navigate: (route: string) => void;
    push?: (route: string, params: object) => void;
    isFocused?: () => boolean;
  } | undefined;
  const {mode, selection, selectionRevision, initialize, select, setInlineReaderVisible} = useWorkspace();
  const regular = mode === 'regular';
  const {width} = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const posture = useDevicePosture();

  const [showList, setShowList] = useState(!regular);
  const wasRegular = useRef(regular);
  const compactHadSelection = useRef(!regular && !!selection);
  const sidebarChanged = useRef(false);
  const [hidden, setHidden] = useState(false);
  const [detailFullscreen, setDetailFullscreen] = useState(false);
  const [detailDuoWorkbench, setDetailDuoWorkbench] = useState(false);

  useEffect(() => {
    // Preserve whether the user was on the list or reader when they expanded.
    // A compact list that had no selection cannot preserve a reader choice.
    if (wasRegular.current && !regular && !compactHadSelection.current) setShowList(!selection);
    if (!regular) compactHadSelection.current = !!selection;
    wasRegular.current = regular;
  }, [regular, selection]);

  useEffect(() => {
    if (selectionRevision) setShowList(false);
  }, [selectionRevision]);

  useEffect(() => {
    if (!regular && !selection) setShowList(true);
  }, [regular, selection]);

  const readerVisible = regular || (!showList && !!selection);
  useEffect(() => {
    setInlineReaderVisible?.(readerVisible);
    return () => {
      setInlineReaderVisible?.(false);
    };
  }, [readerVisible, setInlineReaderVisible]);

  useEffect(() => {
    if (regular || showList || !selection) return;
    const sub = BackHandler.addEventListener('hardwareBackPress', () => {
      if (navigation?.isFocused && !navigation.isFocused()) return false;
      setShowList(true);
      return true;
    });
    return () => sub.remove();
  }, [regular, showList, selection, navigation]);

  useEffect(() => {
    let alive = true;
    AsyncStorage.getItem(SIDEBAR_KEY)
      .then(raw => {
        if (alive && !sidebarChanged.current && raw === '1') setHidden(true);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, []);
  const setSidebar = (h: boolean) => {
    sidebarChanged.current = true;
    setHidden(h);
    AsyncStorage.setItem(SIDEBAR_KEY, h ? '1' : '0').catch(() => {});
  };
  useEffect(() => KeyBus.on('sidebar.toggle', () => setSidebar(!hidden)), [hidden]);

  // Nothing selected yet on a regular canvas: prefer the first ordinary session.
  // Once only — roster changes must not yank the reader or hide the compact list.
  useEffect(() => {
    if (regular && !selection) {
      const first = initialSelection(agents);
      if (first) (initialize ?? select)(first);
    }
  }, [regular, selection, agents, initialize, select]);

  // The selected pane, live: `selection.agent` is the snapshot the row was tapped with,
  // and the main pane's key follows the identity so a switch remounts the detail.
  const selectedPane =
    selection?.kind === 'pane' ? agents.find(a => sameAgent(a, selection.agent)) ?? selection.agent : undefined;
  const selectedPaneKey = selectedPane ? agentId(selectedPane) : '';
  const sidebarSelectedId = selection?.kind === 'pane' && selectedPane ? selectedPaneKey : undefined;

  useEffect(() => {
    setDetailFullscreen(false);
    setDetailDuoWorkbench(false);
  }, [selection?.kind, selectedPaneKey]);

  const effectiveHidden = hidden || detailFullscreen || detailDuoWorkbench;
  const onShowSidebar = regular && hidden && !detailFullscreen && !detailDuoWorkbench ? () => setSidebar(false) : undefined;
  const onCompactBack = regular ? undefined : () => setShowList(true);
  const edgeBackEnabled = useRef(false);
  edgeBackEnabled.current = !regular && !showList && !!selection && !detailFullscreen;
  const edgeBackResponder = useMemo(() => {
    // PanResponder leaves x0 at zero until grant. Using it during
    // negotiation makes any rightward drag look like an edge swipe.
    let startX: number | null = null;
    return PanResponder.create({
      onStartShouldSetPanResponderCapture: ({nativeEvent}) => {
        startX = edgeBackEnabled.current && nativeEvent.touches.length === 1
          ? nativeEvent.pageX : null;
        return false;
      },
      onMoveShouldSetPanResponder: (event, g) => {
        if (event.nativeEvent.touches.length !== 1) startX = null;
        return startX !== null && shouldTriggerEdgeBackGesture(startX, g.dx, g.dy, edgeBackEnabled.current);
      },
      onPanResponderStart: event => {
        if (event.nativeEvent.touches.length !== 1) startX = null;
      },
      onPanResponderRelease: (_evt, g) => {
        if (startX !== null && edgeBackEnabled.current && shouldCommitEdgeBackGesture(g.dx, g.vx)) {
          setShowList(true);
        }
        startX = null;
      },
    });
  }, []);
  const sidebarGeo = duoSplitSidebarGeometry(posture, sidebarWidth(width), insets.left);
  let hasMainHeader = false;

  let main: React.ReactNode;
  if (selection?.kind === 'pane' && selectedPane) {
    hasMainHeader = true;
    main = (
      <DetailView
        key={selectedPaneKey}
        agent={selectedPane}
        layout={regular ? 'regular' : 'compact'}
        initialMode={selection.mode}
        openDiff={selection.openDiff}
        openDiffRequest={selection.openDiff ? selectionRevision : undefined}
        onBack={onCompactBack}
        onShowSidebar={onShowSidebar}
        onFullscreenChange={setDetailFullscreen}
        onDuoWorkbenchChange={setDetailDuoWorkbench}
        onOpenPane={row => {
          const agent = paneRowToAgent(row);
          if (!regular && navigation?.push) navigation.push('Detail', {agent});
          else select({kind: 'pane', agent});
        }}
        onOpenTaskPane={agent => {
          if (!regular && navigation?.push) navigation.push('Detail', {agent});
          else select({kind: 'pane', agent});
        }}
      />
    );
  } else if (selection?.kind === 'hq') {
    hasMainHeader = true;
    const hqPrefill = selection.prefill
      ? {text: selection.prefill, at: selectionRevision || 1}
      : undefined;
    main = (
      <HQView
        key="hq"
        agent={selection.agent}
        prefill={hqPrefill}
        openResource={selection.openResource}
        layout={regular ? 'regular' : 'compact'}
        showInspector={hqInspectorFits(width, effectiveHidden)}
        onBack={onCompactBack}
        onShowSidebar={onShowSidebar}
      />
    );
  } else if (selection?.kind === 'panes') {
    hasMainHeader = true;
    main = (
      <PaneBrowserView
        key="panes"
        layout={regular ? 'regular' : 'compact'}
        onBack={onCompactBack}
        onShowSidebar={onShowSidebar}
      />
    );
  } else {
    main = (
      <ScrollView style={onShowSidebar && styles.belowSidebar} contentContainerStyle={styles.readerState}>
        <RadarReadState
          read={read ?? {hasValue: false, refreshing: false, error: null}}
          conn={conn ?? 'connecting'}
          isGuest={isGuest}
          staleShare={shareStale}
          filtered={false}
          lang={lang}
          pal={pal}
          demo={!!demo}
          hasSessions={agents.length > 0}
          showQuote={false}
          onRetry={() => {void refresh();}}
          onConnections={navigation ? () => navigation.navigate('Servers') : undefined}
          onShowAll={() => {}}
        />
      </ScrollView>
    );
  }

  return (
    <SafeAreaView
      style={[styles.safe, {backgroundColor: pal.bg}]}
      edges={detailFullscreen ? [] : ['left', 'right']}
      testID={TestIds.radar.split}>
      <View style={styles.row}>
        {!(regular && effectiveHidden) && (
          <SafeAreaView
            testID="workspace-list"
            edges={regular && !detailFullscreen ? ['top'] : []}
            style={[
              regular
                ? [
                    styles.sidebar,
                    {width: sidebarGeo.sidebarWidth, borderRightColor: pal.divLoud},
                    sidebarGeo.alignedToCrease && styles.sidebarCreaseEdge,
                  ]
                : styles.main,
              !regular && !showList && styles.hidden,
            ]}>
            <RadarPanel
              variant={regular ? 'sidebar' : 'screen'}
              selectedId={sidebarSelectedId}
              activeSection={selection?.kind === 'hq' ? 'hq' : selection?.kind === 'panes' ? 'panes' : 'pane'}
              onHideSidebar={() => setSidebar(true)}
              demo={demo}
            />
          </SafeAreaView>
        )}
        {regular && !effectiveHidden && sidebarGeo.gutterWidth > 0 && (
          <View
            testID="duo-split-crease-gutter"
            pointerEvents="none"
            style={[styles.creaseGutter, {width: sidebarGeo.gutterWidth, backgroundColor: pal.bg}]}>
            <View style={[styles.creaseHairline, {backgroundColor: pal.divLoud}]} />
          </View>
        )}
        <SafeAreaView
          testID="workspace-reader"
          edges={regular && !detailFullscreen ? ['top'] : []}
          style={[styles.main, !regular && showList && styles.hidden]}
          {...edgeBackResponder.panHandlers}>
          {main}
          {onShowSidebar && !hasMainHeader && (
            <HoverPressable
              testID={TestIds.radar.showSidebar}
              accessibilityRole="button"
              accessibilityLabel={lang === 'zh' ? '显示侧栏' : 'Show sidebar'}
              hoverColor={pal.rowSelected}
              onPress={onShowSidebar}
              style={[styles.showSidebar, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
              <SidebarIcon size={18} color={pal.fg2} />
            </HoverPressable>
          )}
        </SafeAreaView>
      </View>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: {flex: 1},
  row: {flex: 1, flexDirection: 'row'},
  sidebar: {borderRightWidth: StyleSheet.hairlineWidth},
  sidebarCreaseEdge: {borderRightWidth: 0},
  creaseGutter: {alignItems: 'center', justifyContent: 'center'},
  creaseHairline: {width: StyleSheet.hairlineWidth, height: '100%'},
  main: {flex: 1},
  hidden: {display: 'none'},
  readerState: {flexGrow: 1},
  belowSidebar: {marginTop: 56},
  showSidebar: {
    position: 'absolute', left: 10, top: 10, width: 44, height: 44, borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth, alignItems: 'center', justifyContent: 'center', zIndex: 20,
  },
});
