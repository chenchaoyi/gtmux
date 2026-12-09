// Push registration + tap deep-link (iOS APNs via the native token — no Firebase).
// On setup: request permission, register; the native 'register' event yields the
// hex APNs device token -> POST /api/push/register. A tapped notification carries
// `pane` (or `sessionId` for native sessions) -> deep-link to that agent.
//
// Quick-reply: a `waiting` push arrives with a category whose actions send a digit,
// an inline free-text reply (REPLY), or a 30m snooze (SNOOZE_30M) in the BACKGROUND.

import {AppState, NativeModules, Platform} from 'react-native';
import PushNotificationIOS from '@react-native-community/push-notification-ios';
import * as Keychain from 'react-native-keychain';
import {Debug} from '../debug';

export type Teardown = () => void;

export interface PushTapMeta {
  serverId?: string;
  sessionId?: string;
  homeId?: string;
  kind?: string;
}

export interface PushReplyMeta {
  serverId?: string;
  promptId?: string;
  enter?: boolean;
  action?: string;
}

let launchNotificationHandled = false;
let initialNotificationRequest: Promise<any> | null = null;
const responseReceipts = new Map<string, number>();
const pendingReplies = new Set<string>();
const RESPONSE_RECEIPT_TTL_MS = 30_000;
const RESPONSE_RECEIPT_LIMIT = 128;

function firstResponse(id: unknown, action: string | undefined): boolean {
  if (typeof id !== 'string' || !id) return true; // older native bridge
  const now = Date.now();
  for (const [key, at] of responseReceipts) {
    if (now - at >= RESPONSE_RECEIPT_TTL_MS) responseReceipts.delete(key);
  }
  const key = JSON.stringify([id, action ?? '']);
  if (pendingReplies.has(key) || responseReceipts.has(key)) return false;
  if (responseReceipts.size >= RESPONSE_RECEIPT_LIMIT) {
    const oldest = responseReceipts.keys().next().value;
    if (oldest !== undefined) responseReceipts.delete(oldest);
  }
  responseReceipts.set(key, now);
  return true;
}

/** For tests: forget that the launch notification was handled. */
export function resetLaunchNotificationForTesting() {
  launchNotificationHandled = false;
  initialNotificationRequest = null;
  responseReceipts.clear();
  pendingReplies.clear();
}

const QUICK_REPLY: Record<string, string> = {
  '1': '1', '2': '2', '3': '3', '4': '4',
  // Legacy ids, kept so a notification delivered by an older Mac still answers.
  yes: '1', always: '2', no: '3',
};

const numAction = (n: number) => ({id: String(n), title: String(n), options: {foreground: false}});

const WAITING_CATEGORIES = [
  {id: 'AGENT_WAITING_2', actions: [numAction(1), numAction(2)]},
  {id: 'AGENT_WAITING_3', actions: [numAction(1), numAction(2), numAction(3)]},
  {id: 'AGENT_WAITING_4', actions: [numAction(1), numAction(2), numAction(3), numAction(4)]},
  {id: 'AGENT_WAITING', actions: [numAction(1), numAction(2), numAction(3)]},
];

let lastToken: string | null = null;
const TOKEN_SERVICE = 'com.gtmux.app.apns-token';

export async function loadPushToken(): Promise<string | null> {
  try {
    const saved = await Keychain.getGenericPassword({service: TOKEN_SERVICE});
    lastToken = saved ? saved.password : null;
  } catch {
    lastToken = null;
  }
  return lastToken;
}

export function getPushToken(): string | null {
  return lastToken;
}

export function setBadge(n: number): void {
  if (Platform.OS !== 'ios' || !PushNotificationIOS?.setApplicationIconBadgeNumber) return;
  try {
    PushNotificationIOS.setApplicationIconBadgeNumber(Math.max(0, n));
  } catch {
    // best-effort
  }
}

export function setActiveNotificationTarget(serverId: string, serverName: string, pane: string): void {
  if (Platform.OS !== 'ios') return;
  try {
    NativeModules?.GtmuxNotificationResponses?.setActiveTarget?.(serverId, serverName, pane);
  } catch {
    // best-effort
  }
}

export async function setupPush(
  onTapPane: (pane: string, server?: string, meta?: PushTapMeta) => void,
  onToken: (token: string) => void,
  onQuickReply: (pane: string, server: string | undefined, text: string, meta?: PushReplyMeta) => void | Promise<void>,
  askPermission = true,
  lifecycle?: AbortSignal,
): Promise<Teardown> {
  if (Platform.OS !== 'ios') return () => {};
  if (!PushNotificationIOS || typeof PushNotificationIOS.addEventListener !== 'function') {
    throw new Error('PushNotificationIOS native module unavailable');
  }

  let closed = false;
  let permissionProbe: ReturnType<typeof setTimeout> | undefined;
  const onRegister = (token: string) => {
    if (closed) return;
    lastToken = token;
    Keychain.setGenericPassword('apns', token, {service: TOKEN_SERVICE}).catch(() => {});
    onToken(token);
  };

  const onNotification = (notification: any, initial = false) => {
    if (closed) return;
    const data = notification.getData?.() ?? {};
    const pane: string = typeof data.pane === 'string' ? data.pane : '';
    const sessionId: string = typeof data.sessionId === 'string' ? data.sessionId : '';
    const homeId: string = typeof data.homeId === 'string' ? data.homeId : '';
    const serverId: string = typeof data.serverId === 'string' ? data.serverId : '';
    const promptId: string = typeof data.promptId === 'string' ? data.promptId : '';
    const kind: string = typeof data.kind === 'string' ? data.kind : '';
    const rawAction: string | undefined = notification.getActionIdentifier?.();
    const action = rawAction === 'com.apple.UNNotificationDefaultActionIdentifier' ? undefined : rawAction;
    const isInteraction = initial || !!data.userInteraction;
    const isHQHighlight = kind === 'hq-highlight';
    const hasTarget = !!pane || !!sessionId || isHQHighlight;
    if (Debug.logNet) {
      Debug.record({
        event: 'push-response',
        at: Date.now(),
        initial,
        isInteraction,
        hasPane: !!pane,
        action: action ?? '',
        hasText: typeof data.userText === 'string',
      });
    }
    const acknowledge = () => {
      if (typeof data.gtmuxResponseId === 'string' && data.gtmuxResponseId) {
        NativeModules?.GtmuxNotificationResponses?.acknowledge?.(data.gtmuxResponseId, action ?? '');
      }
    };
    if (hasTarget && isInteraction && !firstResponse(data.gtmuxResponseId, action)) {
      if (Debug.logNet) Debug.record({event: 'push-duplicate', at: Date.now()});
      const key = JSON.stringify([data.gtmuxResponseId, action ?? '']);
      if (!pendingReplies.has(key)) acknowledge();
      notification.finish?.(PushNotificationIOS.FetchResult.NoData);
      return;
    }

    const dispatchAsyncAction = (run: () => void | Promise<void>) => {
      const replyKey = typeof data.gtmuxResponseId === 'string' && data.gtmuxResponseId
        ? JSON.stringify([data.gtmuxResponseId, action ?? '']) : null;
      if (replyKey) pendingReplies.add(replyKey);
      const complete = () => {
        if (replyKey) {
          pendingReplies.delete(replyKey);
          responseReceipts.set(replyKey, Date.now());
        }
        acknowledge();
        notification.finish?.(PushNotificationIOS.FetchResult.NoData);
      };
      try {
        const res = run();
        if (res && typeof res.then === 'function') void res.then(complete, complete);
        else complete();
      } catch {
        complete();
      }
    };

    // Numeric quick-reply action button.
    if (pane && pane !== 'gtmux-test' && isInteraction && action && Object.prototype.hasOwnProperty.call(QUICK_REPLY, action)) {
      const meta: PushReplyMeta = {};
      if (serverId) meta.serverId = serverId;
      if (promptId) meta.promptId = promptId;
      const hasMeta = Object.keys(meta).length > 0;
      dispatchAsyncAction(() =>
        hasMeta
          ? onQuickReply(pane, data.server, QUICK_REPLY[action], meta)
          : onQuickReply(pane, data.server, QUICK_REPLY[action]),
      );
      return;
    }

    // Inline UNTextInputNotificationAction ("Reply…").
    if (pane && pane !== 'gtmux-test' && isInteraction && action === 'REPLY') {
      const text = typeof data.userText === 'string' ? data.userText.trim() : '';
      if (text) {
        const meta: PushReplyMeta = {enter: true, action: 'REPLY'};
        if (serverId) meta.serverId = serverId;
        if (promptId) meta.promptId = promptId;
        dispatchAsyncAction(() => onQuickReply(pane, data.server, text, meta));
        return;
      }
    }

    // Snooze 30m action.
    if (isInteraction && action === 'SNOOZE_30M') {
      const meta: PushReplyMeta = {action: 'SNOOZE_30M'};
      if (serverId) meta.serverId = serverId;
      dispatchAsyncAction(() => onQuickReply(pane, data.server, '', meta));
      return;
    }

    // Plain tap on the notification body -> deep-link to the agent or HQ highlight target (skip test notifications).
    if (hasTarget && pane !== 'gtmux-test' && isInteraction && !action) {
      const targetPane = pane || (isHQHighlight && !sessionId ? 'hq:overview' : '');
      const meta: PushTapMeta = {};
      if (serverId) meta.serverId = serverId;
      if (sessionId) meta.sessionId = sessionId;
      if (homeId) meta.homeId = homeId;
      if (kind) meta.kind = kind;
      if (Object.keys(meta).length > 0) onTapPane(targetPane, data.server, meta);
      else onTapPane(targetPane, data.server);
    }
    acknowledge();
    notification.finish?.(PushNotificationIOS.FetchResult.NoData);
  };

  PushNotificationIOS.addEventListener('register', onRegister);
  PushNotificationIOS.addEventListener('notification', notification => onNotification(notification));
  PushNotificationIOS.addEventListener('localNotification', notification => onNotification(notification));

  // Prefer native rich categories (with UNTextInputNotificationAction "Reply…" + Snooze)
  // so calling JS setNotificationCategories does not clobber text-input actions.
  const nativeResponses = NativeModules?.GtmuxNotificationResponses;
  if (typeof nativeResponses?.registerRichCategories === 'function') {
    nativeResponses.registerRichCategories();
  } else {
    PushNotificationIOS.setNotificationCategories?.(WAITING_CATEGORIES);
  }

  const drainNative = async () => {
    if (!nativeResponses?.drain || closed) return;
    try {
      if (Debug.logNet) Debug.record({event: 'push-drain-start', at: Date.now()});
      const pending: Record<string, unknown>[] = await nativeResponses.drain();
      if (Debug.logNet) Debug.record({event: 'push-drain-resolved', at: Date.now(), count: pending.length});
      if (!closed) for (const data of pending) {
        onNotification({getData: () => data, getActionIdentifier: () => data.actionIdentifier}, true);
      }
    } catch (error) {
      if (Debug.logNet) Debug.record({event: 'push-drain-error', at: Date.now(), name: error instanceof Error ? error.name : typeof error});
    }
  };
  const stateSubscription = AppState.addEventListener('change', state => {
    if (state === 'active') void drainNative();
  });
  const teardown = () => {
    if (closed) return;
    closed = true;
    if (Debug.logNet) Debug.record({event: 'push-subscription-closed', at: Date.now()});
    if (permissionProbe) clearTimeout(permissionProbe);
    lifecycle?.removeEventListener('abort', teardown);
    stateSubscription.remove();
    PushNotificationIOS.removeEventListener('register');
    PushNotificationIOS.removeEventListener('notification');
    PushNotificationIOS.removeEventListener('localNotification');
  };

  if (lifecycle?.aborted) {
    teardown();
    return teardown;
  }
  lifecycle?.addEventListener('abort', teardown, {once: true});

  try {
    void drainNative();
    if (!launchNotificationHandled) {
      if (Debug.logNet) Debug.record({event: 'push-initial-start', at: Date.now()});
      const request = initialNotificationRequest ?? PushNotificationIOS.getInitialNotification();
      initialNotificationRequest = request;
      void request.then(initial => {
        if (Debug.logNet) Debug.record({event: 'push-initial-resolved', at: Date.now(), present: !!initial});
        if (closed || launchNotificationHandled) return;
        launchNotificationHandled = true;
        if (initial) onNotification(initial, true);
      }).catch(() => {
        if (initialNotificationRequest === request) initialNotificationRequest = null;
        if (Debug.logNet) Debug.record({event: 'push-initial-error', at: Date.now()});
      });
    }
    if (askPermission) {
      if (Debug.logNet) {
        Debug.record({event: 'push-permission-start', at: Date.now()});
        if (typeof PushNotificationIOS.checkPermissions === 'function') permissionProbe = setTimeout(() => {
          Debug.record({event: 'push-permission-probe-start', at: Date.now()});
          try {
            PushNotificationIOS.checkPermissions((settings: any) => {
              if (!closed) Debug.record({event: 'push-permission-settings', at: Date.now(), status: settings?.authorizationStatus, alert: !!settings?.alert});
            });
          } catch (error) {
            if (!closed) Debug.record({event: 'push-permission-settings-error', at: Date.now(), name: error instanceof Error ? error.name : typeof error});
          }
        }, 5000);
      }
      let permissions;
      try { permissions = await PushNotificationIOS.requestPermissions(); }
      finally { if (permissionProbe) clearTimeout(permissionProbe); }
      if (Debug.logNet) Debug.record({event: 'push-permissions', at: Date.now(), alert: !!permissions?.alert});
    } else {
      const permissions: any = await new Promise(resolve => PushNotificationIOS.checkPermissions(resolve));
      if (permissions?.authorizationStatus >= 2) await PushNotificationIOS.requestPermissions();
    }

    return teardown;
  } catch (error) {
    if (Debug.logNet) Debug.record({event: 'push-setup-error', at: Date.now(), name: error instanceof Error ? error.name : typeof error});
    teardown();
    throw error;
  }
}
