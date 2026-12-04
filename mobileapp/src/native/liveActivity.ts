// JS wrapper for the iOS Live Activity native module (LiveActivityModule) and
// Android ongoing status notification parity (PushNotifications.syncStatusNotification).
// Never gates `end()` on brittle JS-memory flags so cold-started apps can always
// clean up orphaned lock-screen cards.

import {NativeEventEmitter, NativeModules, Platform} from 'react-native';
import {ActivityItem} from '../state/activityItems';

type IOSMod = {
  areEnabled(): Promise<boolean>;
  getPushToken(): Promise<string>;
  getPushTokenForServer?(server: string, serverId: string): Promise<string>;
  getPushToStartToken?(): Promise<string>;
  start(waiting: number, working: number, idle: number, title: string, session: string, items: string, server: string): Promise<string>;
  update(waiting: number, working: number, idle: number, title: string, session: string, items: string): void;
  end(): void;
  endForServer?(server: string, serverId: string): void;
};

type AndroidMod = {
  syncStatusNotification?(
    waiting: number,
    working: number,
    idle: number,
    errored: number,
    bg: number,
    running: number,
    waitingTitle: string,
    waitingSession: string,
    server: string,
    serverId: string,
  ): void;
  clearStatusNotification?(server: string, serverId: string): void;
};

const getIOSMod = (): IOSMod | undefined =>
  Platform.OS === 'ios' ? (NativeModules.LiveActivityModule as IOSMod | undefined) : undefined;
const getAndroidMod = (): AndroidMod | undefined =>
  Platform.OS === 'android' ? (NativeModules.PushNotifications as AndroidMod | undefined) : undefined;

export function apnsEnv(): 'sandbox' | 'production' {
  const e = (NativeModules.LiveActivityModule as {apnsEnv?: string} | undefined)?.apnsEnv;
  if (e === 'production') return 'production';
  if (e === 'sandbox' || e === 'development') return 'sandbox';
  return __DEV__ ? 'sandbox' : 'production';
}

export interface ActivitySyncExtra {
  errored?: number;
  bg?: number;
  running?: number;
  waitingPane?: string;
  waitingAgent?: string;
  serverId?: string;
}

export interface ActivityTokenEvent {
  token: string;
  server?: string;
  serverId?: string;
}

export interface ActivityStateEvent {
  state: string;
  server?: string;
  serverId?: string;
}

// Track which per-server cards JS has started in this process so steady-state
// updates take the lighter update() path, while stop()/empty ALWAYS hit native.
const startedByServer = new Set<string>();
const serverKey = (server: string, serverId: string) => serverId || server;

export function resetLiveActivityTrackingForTesting() {
  startedByServer.clear();
}

export const LiveActivity = {
  areEnabled(): Promise<boolean> {
    const M = getIOSMod();
    return M ? M.areEnabled().catch(() => false) : Promise.resolve(false);
  },

  sync(
    waiting: number,
    working: number,
    idle: number,
    waitingTitle: string,
    waitingSession: string,
    items: ActivityItem[] = [],
    more = 0,
    server = '',
    extra: ActivitySyncExtra = {},
  ) {
    const errored = extra.errored ?? 0;
    const bg = extra.bg ?? 0;
    const running = extra.running ?? 0;
    const serverId = extra.serverId ?? '';
    const total = waiting + working + idle + errored + bg + running;

    const android = getAndroidMod();
    if (android?.syncStatusNotification) {
      if (total <= 0) {
        android.clearStatusNotification?.(server, serverId);
      } else {
        android.syncStatusNotification(waiting, working, idle, errored, bg, running, waitingTitle, waitingSession, server, serverId);
      }
      return;
    }

    const M = getIOSMod();
    if (!M) return;
    const key = serverKey(server, serverId);
    if (total <= 0) {
      // Always notify native even if `startedByServer` is cold-empty so orphaned
      // Lock Screen cards from before an app kill are removed cleanly.
      startedByServer.delete(key);
      if (M.endForServer && (server || serverId)) M.endForServer(server, serverId);
      else M.end();
      return;
    }

    const itemsJson = JSON.stringify({
      items,
      more,
      errored,
      bg,
      running,
      waitingPane: extra.waitingPane ?? '',
      waitingAgent: extra.waitingAgent ?? '',
      serverId,
      server,
    });
    if (startedByServer.has(key)) {
      M.update(waiting, working, idle, waitingTitle, waitingSession, itemsJson);
    } else {
      startedByServer.add(key);
      M.start(waiting, working, idle, waitingTitle, waitingSession, itemsJson, server).catch(() => {
        startedByServer.delete(key);
      });
    }
  },

  // Ends ALL live cards unconditionally (no brittle `if (started)` guard).
  stop() {
    startedByServer.clear();
    const android = getAndroidMod();
    if (android?.clearStatusNotification) {
      android.clearStatusNotification('', '');
      return;
    }
    getIOSMod()?.end();
  },

  // Ends ONLY the card belonging to one host (multi-host safe).
  stopServer(server: string, serverId = '') {
    startedByServer.delete(serverKey(server, serverId));
    const android = getAndroidMod();
    if (android?.clearStatusNotification) {
      android.clearStatusNotification(server, serverId);
      return;
    }
    const M = getIOSMod();
    if (!M) return;
    if (M.endForServer && (server || serverId)) M.endForServer(server, serverId);
    else M.end();
  },

  currentPushToken(server = '', serverId = ''): Promise<string | null> {
    const M = getIOSMod();
    if (!M) return Promise.resolve(null);
    const req = (server || serverId) && M.getPushTokenForServer
      ? M.getPushTokenForServer(server, serverId)
      : M.getPushToken();
    return req.then(t => t || null).catch(() => null);
  },

  currentPushToStartToken(): Promise<string | null> {
    const M = getIOSMod();
    if (!M?.getPushToStartToken) return Promise.resolve(null);
    return M.getPushToStartToken().then(t => t || null).catch(() => null);
  },

  onPushToken(cb: (event: ActivityTokenEvent) => void, server = '', serverId = ''): () => void {
    const M = getIOSMod();
    if (!M) return () => {};
    const emitter = new NativeEventEmitter(NativeModules.LiveActivityModule);
    const sub = emitter.addListener('onActivityPushToken', (e: {token?: string; server?: string; serverId?: string}) => {
      if (e?.token) cb({token: e.token, server: e.server, serverId: e.serverId});
    });
    LiveActivity.currentPushToken(server, serverId)
      .then(t => {
        if (t) cb({token: t, server: server || undefined, serverId: serverId || undefined});
      })
      .catch(() => {});
    return () => sub.remove();
  },

  onPushToStartToken(cb: (token: string) => void): () => void {
    const M = getIOSMod();
    if (!M) return () => {};
    const emitter = new NativeEventEmitter(NativeModules.LiveActivityModule);
    const sub = emitter.addListener('onActivityPushToStartToken', (e: {token?: string}) => {
      if (e?.token) cb(e.token);
    });
    LiveActivity.currentPushToStartToken()
      .then(t => {
        if (t) cb(t);
      })
      .catch(() => {});
    return () => sub.remove();
  },

  onActivityStateChange(cb: (event: ActivityStateEvent) => void): () => void {
    const M = getIOSMod();
    if (!M) return () => {};
    const emitter = new NativeEventEmitter(NativeModules.LiveActivityModule);
    const sub = emitter.addListener('onActivityStateChange', (e: {state?: string; server?: string; serverId?: string}) => {
      if (e?.state) {
        if (e.state === 'dismissed' || e.state === 'ended') {
          startedByServer.delete(serverKey(e.server ?? '', e.serverId ?? ''));
        }
        cb({state: e.state, server: e.server, serverId: e.serverId});
      }
    });
    return () => sub.remove();
  },
};
