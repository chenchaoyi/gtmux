// Shared matter data, with a compact landing page and the existing HQ console.
import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  BackHandler,
  Platform,
  RefreshControl,
  ScrollView,
  Text,
  TouchableOpacity,
  View,
  useWindowDimensions,
} from 'react-native';
import {LoadingMark} from '../ui/LoadingMark';
import { SafeAreaView } from 'react-native-safe-area-context';
import type { Agent } from '../api/types';
import { type HQBoard, type InsightsReport, isAuthError } from '../api/client';
import type {
  HQProposal,
  HQProposalAction,
  HQWorkspace,
} from '../api/hqWorkspace';
import { useAgents } from '../state/AgentsContext';
import { useApp } from '../state/AppContext';
import type { HQResourceRequest } from '../state/WorkspaceContext';
import { createReadTask, startReadPolling, useScreenFocused } from '../state/readTask';
import { draftKeyFor } from '../state/drafts';
import { HQAvatar } from '../ui/HQAvatar';
import { ChromeText } from '../ui/ChromeText';
import { HoverPressable } from '../ui/HoverPressable';
import { SidebarIcon } from '../ui/Icons';
import type { HQPrefill } from '../ui/hqPrompt';
import { TestIds } from '../constants/testIds';
import type { SizeClass } from '../ui/layout';
import { HQOverview } from './HQOverview';
import { HQMatterSheet } from './HQMatterSheet';
import { HQResourceCards } from './HQResourceCards';
import { useHQResourceSummaries } from './useHQResourceSummaries';
import { workspaceCounts, type HQMatterCounts } from './hqWorkspaceModel';
import { HQWorkspaceStyles as s } from './hqWorkspaceStyles';

export type HQDestination = {
  kind: 'overview' | 'proposal' | 'matter';
  id?: string;
  at: number;
};

const hqDestListeners = new Set<(dest: HQDestination) => void>();
let pendingHQDest: HQDestination | null = null;

export function requestHQDestination(dest: Omit<HQDestination, 'at'>): void {
  const stamped: HQDestination = { ...dest, at: Date.now() };
  if (hqDestListeners.size === 0) {
    pendingHQDest = stamped;
    return;
  }
  pendingHQDest = null;
  hqDestListeners.forEach(listener => listener(stamped));
}

export function clearPendingHQDestinationForTesting(): void {
  pendingHQDest = null;
}

type Props = {
  agent: Agent;
  prefill?: string | HQPrefill;
  onBack?: () => void;
  onShowSidebar?: () => void;
  layout?: SizeClass;
  showInspector?: boolean;
  openResource?: HQResourceRequest;
  initialMatterId?: string;
  onResourceExit?: (destination: 'overview' | 'console') => void;
  workspaceMode?: boolean;
  matterSummary?: HQMatterCounts;
  initialBoard?: HQBoard;
  initialBoardLoading?: boolean;
  initialBoardError?: boolean;
  initialInsights?: InsightsReport | null;
  initialInsightsUnsupported?: boolean;
};
export function HQWorkspaceView(
  props: Props & { renderConsole: (props: Props) => React.ReactNode },
) {
  const { client, isGuest } = useAgents();
  const navigationIdentity = draftKeyFor(
    client.base,
    props.agent.pane_id,
    props.agent.session_id,
  );
  const [navigationOwner, setNavigationOwner] = useState(navigationIdentity);
  const navigationCurrent = navigationOwner === navigationIdentity;
  const { pal, lang } = useApp();
  const { fontScale } = useWindowDimensions();
  const zh = lang === 'zh',
    t = (en: string, cn: string) => (zh ? cn : en);
  const prefillSeq = useRef(0);
  const nextPrefillAt = useCallback(() => {
    const next = Math.max(Date.now(), prefillSeq.current + 1);
    prefillSeq.current = next;
    return next;
  }, []);
  const incomingPrefillText =
    typeof props.prefill === 'string' ? props.prefill : props.prefill?.text;
  const incomingPrefillAt =
    typeof props.prefill === 'string' ? undefined : props.prefill?.at;
  const [page, setPage] = useState<'overview' | 'console'>(() =>
    incomingPrefillText || props.openResource ? 'console' : 'overview',
  );
  const [prefill, setPrefill] = useState<HQPrefill | undefined>(() =>
    incomingPrefillText
      ? { text: incomingPrefillText, at: incomingPrefillAt ?? nextPrefillAt() }
      : undefined,
  );
  const [resource, setResource] = useState(props.openResource);
  const [record, setRecord] = useState<{
    client: typeof client;
    value: HQWorkspace | null;
  } | null>(null);
  const [failed, setFailed] = useState(false),
    [refreshing, setRefreshing] = useState(false);
  const [contentWidth, setContentWidth] = useState(0);
  const [selected, setSelected] = useState<string | null>(
    props.initialMatterId ?? null,
  );
  const [busyProposalId, setBusyProposalId] = useState<string | null>(null);
  const [proposalError, setProposalError] = useState<string | null>(null);
  const [boardCache, setBoardCache] = useState<{
    client: typeof client;
    value?: HQBoard;
    failed?: boolean;
  } | null>(null);
  const [insightsCache, setInsightsCache] = useState<{
    client: typeof client;
    value?: InsightsReport | null;
  } | null>(null);
  const mountedRef = useRef(true);
  const clientRef = useRef(client);
  clientRef.current = client;
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);
  const retry = useRef<() => void>(() => {});
  const retireWorkspace = useRef<() => void>(() => {});
  const supported = typeof client.hqWorkspace === 'function' && !isGuest;
  const focused = useScreenFocused();
  const hasLoadedForClient = record?.client === client;
  const data = hasLoadedForClient ? record.value : undefined;
  const unavailable = data === null;
  const pollWorkspace = focused && (page === 'overview' || unavailable || !hasLoadedForClient);
  const clearPrivate = useCallback(() => {
    retireWorkspace.current();
    setRefreshing(false);
    setRecord(null);
    setBoardCache(null);
    setInsightsCache(null);
    setSelected(null);
    setBusyProposalId(null);
    setProposalError(null);
    setFailed(true);
  }, []);
  const handleProposalAct = useCallback(
    async (
      proposal: HQProposal,
      action: HQProposalAction,
      reason?: string,
    ): Promise<boolean> => {
      if (busyProposalId || typeof client.hqProposalAct !== 'function') {
        return false;
      }
      const actClient = client;
      const trimmedReason = reason?.trim();
      setBusyProposalId(proposal.id);
      setProposalError(null);
      try {
        await actClient.hqProposalAct({
          id: proposal.id,
          action,
          ...(trimmedReason ? { reason: trimmedReason } : {}),
        });
        if (!mountedRef.current || clientRef.current !== actClient) return false;
        retry.current();
        return true;
      } catch (error) {
        if (!mountedRef.current || clientRef.current !== actClient) return false;
        if (isAuthError(error)) {
          clearPrivate();
          return false;
        }
        setProposalError(
          zh
            ? '暂时无法处理该建议，请重试。'
            : 'Could not update proposal. Please retry.',
        );
        return false;
      } finally {
        if (mountedRef.current && clientRef.current === actClient) {
          setBusyProposalId(null);
        }
      }
    },
    [busyProposalId, clearPrivate, client, zh],
  );
  useEffect(() => {
    const applyDestination = (dest: HQDestination) => {
      setPage('overview');
      setPrefill(undefined);
      setResource(undefined);
      setSelected(dest.kind === 'matter' && dest.id ? dest.id : null);
      retry.current();
    };
    if (pendingHQDest) {
      const next = pendingHQDest;
      pendingHQDest = null;
      applyDestination(next);
    }
    hqDestListeners.add(applyDestination);
    return () => {
      hqDestListeners.delete(applyDestination);
    };
  }, []);
  useEffect(() => {
    if (props.initialMatterId) {
      setPage('overview');
      setSelected(props.initialMatterId);
    }
  }, [props.initialMatterId]);
  const resources = useHQResourceSummaries(
    client,
    supported && focused && page === 'overview' && !!data,
    clearPrivate,
  );
  useEffect(() => {
    const reading = resources.readings.board;
    if (reading.value !== undefined || reading.failed) {
      setBoardCache({
        client,
        value: reading.value,
        failed: reading.failed,
      });
    }
  }, [client, resources.readings.board]);
  useEffect(() => {
    const reading = resources.readings.insights;
    if (reading && reading.value !== undefined) {
      setInsightsCache({
        client,
        value: reading.value,
      });
    }
  }, [client, resources.readings.insights]);
  useEffect(() => {
    if (boardCache && boardCache.client !== client) {
      setBoardCache(null);
    }
    if (insightsCache && insightsCache.client !== client) {
      setInsightsCache(null);
    }
  }, [boardCache, insightsCache, client]);
  // Combine scope reset and incoming prefill/resource navigation into a single ordered
  // effect so rotating navigationIdentity on iPad SplitShell in the same commit as a new
  // prefill or openResource never clobbers the incoming destination back to overview.
  const prevNavRef = useRef({
    client,
    navigationIdentity,
    initialMatterId: props.initialMatterId,
    text: incomingPrefillText,
    at: incomingPrefillAt,
    openResource: props.openResource,
  });
  useEffect(() => {
    const prev = prevNavRef.current;
    const scopeChanged =
      prev.client !== client ||
      prev.navigationIdentity !== navigationIdentity ||
      prev.initialMatterId !== props.initialMatterId;
    const prefillChanged =
      incomingPrefillText !== prev.text || incomingPrefillAt !== prev.at;
    const resourceChanged = props.openResource !== prev.openResource;
    prevNavRef.current = {
      client,
      navigationIdentity,
      initialMatterId: props.initialMatterId,
      text: incomingPrefillText,
      at: incomingPrefillAt,
      openResource: props.openResource,
    };
    const hasIncomingPrefill = prefillChanged && !!incomingPrefillText;
    const hasIncomingResource = resourceChanged && !!props.openResource;
    if (scopeChanged) {
      setSelected(props.initialMatterId ?? null);
      setBusyProposalId(null);
      setProposalError(null);
      setFailed(false);
      if (!navigationCurrent) {
        setNavigationOwner(navigationIdentity);
        if (!hasIncomingPrefill && !hasIncomingResource) {
          setPage('overview');
          setPrefill(undefined);
          setResource(undefined);
        }
      }
    }
    if (hasIncomingPrefill) {
      setPage('console');
      setPrefill({
        text: incomingPrefillText,
        at: incomingPrefillAt ?? nextPrefillAt(),
      });
      setResource(props.openResource);
    } else if (hasIncomingResource) {
      setPage('console');
      setPrefill(undefined);
      setResource(props.openResource);
    }
  }, [
    client,
    navigationCurrent,
    navigationIdentity,
    props.initialMatterId,
    incomingPrefillText,
    incomingPrefillAt,
    props.openResource,
    nextPrefillAt,
  ]);
  useEffect(() => {
    if (!supported || !pollWorkspace) return;
    const task = createReadTask(
      signal => client.hqWorkspace(signal),
      value => {
        setRecord({ client, value });
        if (value === null) setPage('console');
        setFailed(false);
      },
      {
        onError: error => {
          setFailed(true);
          if (isAuthError(error)) {
            setRecord(null);
            setSelected(null);
          }
        },
        onSettled: () => setRefreshing(false),
      },
    );
    retry.current = task.run;
    retireWorkspace.current = task.invalidate;
    if (page !== 'overview' && !unavailable) {
      task.run();
      return task.dispose;
    }
    return startReadPolling(task, unavailable ? 60000 : 10000);
  }, [client, supported, pollWorkspace, page, unavailable]);
  const cachedBoardForClient = boardCache?.client === client ? boardCache : null;
  const cachedInsightsForClient =
    insightsCache?.client === client ? insightsCache : null;
  const preloadedInsights =
    resources.readings.insights?.value !== undefined
      ? resources.readings.insights.value
      : cachedInsightsForClient?.value;
  const preloadedBoard =
    resources.readings.board.value ?? cachedBoardForClient?.value;
  const preloadedBoardError = Boolean(
    resources.readings.board.failed ?? cachedBoardForClient?.failed,
  );
  const preloadedBoardLoading =
    supported && preloadedBoard === undefined && !preloadedBoardError;

  useEffect(() => {
    if (
      Platform.OS !== 'android' ||
      !focused ||
      !supported ||
      data === null ||
      !navigationCurrent ||
      page !== 'console'
    ) {
      return;
    }
    const sub = BackHandler.addEventListener('hardwareBackPress', () => {
      setPage('overview');
      setPrefill(undefined);
      setResource(undefined);
      return true;
    });
    return () => sub.remove();
  }, [focused, supported, data, navigationCurrent, page]);

  if (!supported || data === null || (navigationCurrent && page === 'console'))
    return (
      <React.Fragment key={navigationIdentity}>
        {props.renderConsole({
          ...props,
          workspaceMode: supported && data !== null,
          matterSummary: data ? workspaceCounts(data) : undefined,
          initialBoard: preloadedBoard,
          initialBoardLoading: preloadedBoardLoading,
          initialBoardError: preloadedBoardError,
          initialInsights: preloadedInsights,
          initialInsightsUnsupported: preloadedInsights === null,
          prefill: navigationCurrent ? prefill : undefined,
          openResource: navigationCurrent ? resource : undefined,
          onResourceExit:
            resource && supported && data !== null
              ? destination => {
                  setResource(undefined);
                  if (destination === 'overview') {
                    setPage('overview');
                    setPrefill(undefined);
                  }
                }
              : undefined,
          onBack:
            supported && data !== null
              ? () => {
                  setPage('overview');
                  setPrefill(undefined);
                  setResource(undefined);
                }
              : props.onBack,
        })}
      </React.Fragment>
    );
  const talk = (
    text?: string,
    door?: HQResourceRequest['page'],
    tab?: HQResourceRequest['tab'],
  ) => {
    const reading = resources.readings.board;
    if (reading.value !== undefined || reading.failed) {
      setBoardCache({
        client,
        value: reading.value,
        failed: reading.failed,
      });
    }
    const insReading = resources.readings.insights;
    if (insReading && insReading.value !== undefined) {
      setInsightsCache({
        client,
        value: insReading.value,
      });
    }
    setPrefill(text ? { text, at: nextPrefillAt() } : undefined);
    setResource(door ? { page: door, ...(tab ? { tab } : {}), at: Date.now() } : undefined);
    setPage('console');
  };
  return (
    <SafeAreaView
      onLayout={event => setContentWidth(event.nativeEvent.layout.width)}
      style={[s.root, { backgroundColor: pal.bg }]}
      edges={props.layout === 'regular' ? ['bottom'] : ['top', 'bottom']}
    >
      <View style={[s.header, { borderBottomColor: pal.divider }]}>
        {props.onShowSidebar && (
          <HoverPressable
            testID={TestIds.radar.showSidebar}
            accessibilityRole="button"
            accessibilityLabel={t('Show sidebar', '显示侧栏')}
            hoverColor={pal.rowSelected}
            onPress={props.onShowSidebar}
            style={[s.icon, { borderRadius: 10 }]}
          >
            <SidebarIcon size={19} color={pal.fg2} />
          </HoverPressable>
        )}
        {props.onBack && (
          <TouchableOpacity
            accessibilityRole="button"
            accessibilityLabel={t('Back', '返回')}
            onPress={props.onBack}
            style={s.icon}
          >
            <ChromeText style={[s.back, { color: pal.fg2 }]}>‹</ChromeText>
          </TouchableOpacity>
        )}
        <HQAvatar size={32} ink={pal.fg2} />
        <View style={s.flex}>
          <ChromeText
            accessibilityRole="header"
            style={[s.title, { color: pal.fg }]}
          >
            HQ
          </ChromeText>
          <ChromeText style={[s.caption, { color: pal.fg2 }]}>
            {t('Overview', '总览')}
          </ChromeText>
        </View>
        <TouchableOpacity
          testID="hq-overview-talk"
          accessibilityRole="button"
          onPress={() => talk()}
          style={[
            s.talk,
            { backgroundColor: pal.surface, borderColor: pal.divider },
          ]}
        >
          <ChromeText style={[s.buttonText, { color: pal.fg }]}>
            {t('Talk to HQ', '与 HQ 对话')}
          </ChromeText>
        </TouchableOpacity>
      </View>
      <ScrollView
        testID="hq-overview"
        contentContainerStyle={s.content}
        refreshControl={
          <RefreshControl
            refreshing={refreshing}
            onRefresh={() => {
              setProposalError(null);
              setRefreshing(true);
              retry.current();
              resources.refresh.current();
            }}
            tintColor={pal.fg2}
          />
        }
      >
        {failed && (
          <TouchableOpacity
            accessibilityRole="button"
            onPress={() => retry.current()}
            style={s.notice}
          >
            <Text style={{ color: pal.fg2 }}>
              {t(
                data
                  ? 'Couldn’t refresh. Showing the last update. Tap to retry.'
                  : 'Couldn’t load HQ. Tap to retry.',
                data
                  ? '刷新失败，保留上次内容。轻点重试。'
                  : 'HQ 暂时无法加载，轻点重试。',
              )}
            </Text>
          </TouchableOpacity>
        )}
        {!data && !failed && (
          <LoadingMark
            accessibilityLabel={t('Loading HQ', '正在加载 HQ')}
            style={s.loading}
            color={pal.fg2}
          />
        )}
        {data && (
          <HQResourceCards
            data={data}
            readings={resources.readings}
            pal={pal}
            zh={zh}
            wide={contentWidth / fontScale >= 700}
            width={contentWidth}
            onOpen={door => talk(undefined, door)}
          />
        )}
        {data && (
          <HQOverview
            data={data}
            pal={pal}
            zh={zh}
            wide={contentWidth / fontScale >= 700}
            onMatter={setSelected}
            onProposalAct={handleProposalAct}
            onOpenCalibration={() => talk(undefined, 'knowledge', 'calibration')}
            busyProposalId={busyProposalId}
            proposalError={proposalError}
          />
        )}
        {data && (
          <Text style={[s.footnote, { color: pal.fg2 }]}>
            {t('Updated', '更新于')}{' '}
            {new Date(data.overview.generated_at * 1000).toLocaleTimeString(
              zh ? 'zh-CN' : 'en-US',
              { hour: '2-digit', minute: '2-digit' },
            )}
          </Text>
        )}
      </ScrollView>
      {selected && (
        <HQMatterSheet
          key={`${client.base}|${selected}`}
          id={selected}
          pal={pal}
          zh={zh}
          onClose={() => setSelected(null)}
          onTalk={text => {
            setSelected(null);
            talk(text);
          }}
        />
      )}
    </SafeAreaView>
  );
}
