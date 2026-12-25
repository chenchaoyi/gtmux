// The native parent refreshes its widget using its existing private Keychain.
// JS supplies only the current address, never a bearer or usage history.
import React, {useEffect, useRef, useState} from 'react';
import {AppState, Linking, NativeEventEmitter, NativeModules, Platform} from 'react-native';
import {useApp} from '../state/AppContext';
import {useAgents} from '../state/AgentsContext';
import {UsageSheet} from '../screens/UsageSheet';
import {usageFailure, type UsageFailure} from '../screens/usageFailure';
import {GtmuxClient, UsageReport} from '../api/client';
import {quotaWindowLabel} from '../screens/usageModel';
import {useSizeClass} from '../ui/layout';
import {Debug} from '../debug';

let consumedInitialLink = false;

export const isUsageWidgetLink = (url: string) => /^gtmux:\/\/usage\/?$/i.test(url);

export function useUsageWidgetContext() {
  const {ready, mac, lang} = useApp();
  const url = mac?.url, token = mac?.token, scope = mac?.scope;
  const name = mac?.name;
  useEffect(() => {
    if (!ready || !['ios', 'android'].includes(Platform.OS)) return;
    // This also runs on the connection page and when a pairing is removed.
    const selected = url && token && scope !== 'guest' ? url : null;
    const module = NativeModules.UsageWidgetsModule;
    if (Platform.OS === 'ios') {
      void module?.configure(selected)?.catch(() => {});
      return;
    }
    let live = true, busy = false;
    let abort: AbortController | undefined;
    const configure = module?.configure(selected);
    const refresh = async () => {
      if (!selected || !token || !module || !live || busy || AppState.currentState !== 'active') return;
      busy = true;
      abort = new AbortController();
      const deadline = setTimeout(() => abort?.abort(), 15000);
      try {
        await configure;
        const usage = await new GtmuxClient(selected, token).usage(abort.signal);
        if (live && usage && !abort.signal.aborted) await module.updateSnapshot({
          owner: selected, name: (name ?? 'gtmux').slice(0, 120),
          windows: (usage.limits?.windows ?? []).filter(w => Number.isFinite(w.pct_used) && !w.stale).slice(0, 6)
            .map(w => ({label: [w.agent_name ?? w.agent, quotaWindowLabel(w.label, lang === 'zh')].filter(Boolean).join(' · ').slice(0, 120), used: Math.min(100, Math.max(0, w.pct_used))})),
        });
      } catch { /* Keep the dated last-seen snapshot; an offline request is never fresh data. */ }
      finally { clearTimeout(deadline); busy = false; }
    };
    void configure?.catch(() => {});
    void refresh();
    const timer = setInterval(() => {void refresh();}, 60000);
    const sub = AppState.addEventListener('change', state => {if (state === 'active') void refresh(); else abort?.abort();});
    return () => {live = false; abort?.abort(); clearInterval(timer); sub.remove();};
  }, [ready, url, token, scope, name, lang]);
}

// This modal belongs to the server, so it is available even without a running HQ.
export function UsageWidgetBridge() {
  const {pal, lang} = useApp();
  const {client, agents, isGuest, demo} = useAgents();
  const layout = useSizeClass();
  const [openedFor, setOpenedFor] = useState<typeof client | null>(null);
  const visible = openedFor === client && !isGuest && !demo;
  const [presentation, setPresentation] = useState(0);
  const shown = useRef(false);
  // Fabric considers a presentation attempted even when UIKit rejects it
  // because another sheet is still up. Keep the request until onShow, and
  // remount only the sheet, never the connection or its usage request.
  useEffect(() => {
    if (!visible) {
      shown.current = false;
      setOpenedFor(null);
      return;
    }
    if (Platform.OS !== 'ios') return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let attempts = 0;
    const schedule = () => {
      if (timer) clearTimeout(timer);
      if (shown.current || AppState.currentState !== 'active') return;
      timer = setTimeout(() => {
        if (shown.current || AppState.currentState !== 'active') return;
        if (++attempts > 6) {
          setOpenedFor(null);
          return;
        }
        setPresentation(n => n + 1);
        schedule();
      }, Math.min(1000 * 2 ** attempts, 4000));
    };
    const sub = AppState.addEventListener('change', schedule);
    schedule();
    return () => { if (timer) clearTimeout(timer); sub.remove(); };
  }, [visible]);
  const [result, setResult] = useState<{client: typeof client; usage: UsageReport | null} | null>(null);
  const usage = result?.client === client ? result.usage : null;
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);
  const [failure, setFailure] = useState<UsageFailure | undefined>(undefined);
  const [retryTick, setRetryTick] = useState(0);
  const current = useRef({client, isGuest, demo});
  current.current = {client, isGuest, demo};
  useEffect(() => {
    if (Debug.logNet) Debug.record({event: 'usage-sheet-visibility', at: Date.now(), visible, isGuest, demo: !!demo});
  }, [visible, isGuest, demo]);
  useEffect(() => {
    let live = true;
    const open = (url: string | null) => {
      const state = current.current;
      if (Debug.logNet) Debug.record({event: 'usage-link', at: Date.now(), matches: !!url && isUsageWidgetLink(url), live, isGuest: state.isGuest, demo: !!state.demo});
      if (live && url && isUsageWidgetLink(url) && !state.isGuest && !state.demo) setOpenedFor(state.client);
    };
    // A scene attached to an already-started headless bridge cannot update RN's
    // initial URL. Native retains those scene links until this consumer is ready.
    const native = NativeModules.GtmuxNotificationResponses;
    const handled = new Set<string>();
    const drain = async () => {
      if (!native?.pendingSceneLinks || !native?.acknowledgeSceneLink) return;
      try {
        const pending: Array<{id: string; url: string}> = await native.pendingSceneLinks();
        if (!live) return;
        for (const item of pending) {
          if (!item?.id || typeof item.url !== 'string') continue;
          if (!handled.has(item.id)) {
            handled.add(item.id);
            if (handled.size > 128) handled.delete(handled.values().next().value!);
            open(item.url);
          }
          native.acknowledgeSceneLink(item.id);
        }
      } catch { /* native retains unacknowledged links for the next active transition */ }
    };
    const subscription = Linking.addEventListener('url', event => {
      open(event.url);
    });
    const sceneEvents = native && typeof native.addListener === 'function' && typeof native.removeListeners === 'function'
      ? new NativeEventEmitter(native).addListener('gtmuxSceneLinksAvailable', () => { void drain(); })
      : undefined;
    const state = AppState.addEventListener('change', next => { if (next === 'active') void drain(); });
    void drain();
    return () => { live = false; subscription.remove(); sceneEvents?.remove(); state.remove(); };
  }, []);
  useEffect(() => {
    let live = true;
    void Linking.getInitialURL().then(url => {
      if (Debug.logNet) Debug.record({event: 'usage-link-initial', at: Date.now(), present: !!url, matches: !!url && isUsageWidgetLink(url), consumed: consumedInitialLink});
      if (!live || consumedInitialLink || !url || !isUsageWidgetLink(url)) return;
      // Consume the intent even when this connection must reject it. Otherwise a
      // later owner connection can reopen a link delivered to a guest/demo view.
      consumedInitialLink = true;
      if (!isGuest && !demo) setOpenedFor(client);
    }).catch(() => {});
    return () => { live = false; };
  }, [client, isGuest, demo]);
  useEffect(() => {
    if (!visible || isGuest || demo) return;
    let live = true;
    const abort = new AbortController();
    const deadline = setTimeout(() => abort.abort(), 15000);
    setLoading(true); setFailed(false); setFailure(undefined);
    void client.usage(abort.signal).then(value => {
      if (live) { setResult({client, usage: value}); setFailed(false); setFailure(undefined); }
    }).catch(error => {
      if (live) { setFailed(true); setFailure(usageFailure(error)); }
    }).finally(() => {
      clearTimeout(deadline); if (live) setLoading(false);
    });
    return () => { live = false; clearTimeout(deadline); abort.abort(); };
  }, [visible, client, isGuest, demo, retryTick]);
  const unsupported = result?.client === client && result.usage === null && !failed && !loading;
  return <UsageSheet key={presentation} visible={visible} onShow={() => {shown.current = true;}} usage={usage} agents={agents}
    pal={pal} lang={lang} layout={layout} loading={loading && !usage} loadError={failed && !usage}
    failure={failed ? failure : undefined} unsupported={unsupported}
    onRetry={() => setRetryTick(n => n + 1)}
    onClose={() => setOpenedFor(null)} />;
}
