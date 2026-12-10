// Android is a typed FCM adapter. An unconfigured build never submits an APNs token.
import {NativeEventEmitter, NativeModules} from 'react-native';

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

interface NativePushEvent {
  pane?: string;
  server?: string;
  serverId?: string;
  sessionId?: string;
  homeId?: string;
  kind?: string;
  promptId?: string;
  replyText?: string;
}

interface NativePush {
  token(askPermission: boolean): Promise<string | null>;
  cachedToken?(): Promise<string | null>;
  initial(): Promise<NativePushEvent | null>;
  badge(n: number): void;
  setActiveTarget?(serverId: string, serverName: string, pane: string): void;
}

const native = () => NativeModules.PushNotifications as NativePush | undefined;
let lastToken: string | null = null;
let launchHandled = false;

export function resetLaunchNotificationForTesting() {
  launchHandled = false;
}

export async function loadPushToken(): Promise<string | null> {
  try {
    const mod = native();
    lastToken = (await mod?.token(false)) ?? (await mod?.cachedToken?.()) ?? null;
  } catch {
    lastToken = null;
  }
  return lastToken;
}

export function getPushToken() {
  return lastToken;
}

export function setBadge(n: number) {
  native()?.badge(Math.max(0, n));
}

export function setActiveNotificationTarget(serverId: string, serverName: string, pane: string): void {
  native()?.setActiveTarget?.(serverId, serverName, pane);
}

export async function setupPush(
  onTap: (pane: string, server?: string, meta?: PushTapMeta) => void,
  onToken: (token: string) => void,
  onQuickReply: (pane: string, server: string | undefined, text: string, meta?: PushReplyMeta) => void | Promise<void>,
  askPermission = true,
  lifecycle?: AbortSignal,
): Promise<Teardown> {
  const module = native();
  if (!module) return () => {};
  let live = !lifecycle?.aborted;
  if (!live) return () => {};

  const handleEvent = (event: NativePushEvent) => {
    if (!live || !event) return;
    const pane = event.pane ?? '';
    const sessionId = event.sessionId ?? '';
    const kind = typeof event.kind === 'string' ? event.kind : '';
    const server = event.server;
    if (!server && !event.serverId) return;
    if (pane === 'gtmux-test') return;

    if (event.replyText && /^%\d+$/.test(pane)) {
      const meta: PushReplyMeta = {enter: true};
      if (event.serverId) meta.serverId = event.serverId;
      if (event.promptId) meta.promptId = event.promptId;
      void onQuickReply(pane, server, event.replyText, meta);
      return;
    }

    const isHQPane = pane.startsWith('hq:');
    const isHQHighlight = kind === 'hq-highlight';
    if (!/^%\d+$/.test(pane) && !sessionId && !isHQPane && !(isHQHighlight && !pane)) return;
    const targetPane = pane || (isHQHighlight && !sessionId ? 'hq:overview' : '');
    const meta: PushTapMeta = {};
    if (event.serverId) meta.serverId = event.serverId;
    if (sessionId) meta.sessionId = sessionId;
    if (event.homeId) meta.homeId = event.homeId;
    if (kind) meta.kind = kind;
    if (Object.keys(meta).length > 0) onTap(targetPane, server, meta);
    else onTap(targetPane, server);
  };

  const emitter = new NativeEventEmitter(NativeModules.PushNotifications);
  const tokenSub = emitter.addListener('onPushToken', (event: {token?: string}) => {
    if (live && event.token) {
      lastToken = event.token;
      onToken(event.token);
    }
  });
  const tapSub = emitter.addListener('onPushTap', handleEvent);
  const replySub = emitter.addListener('onPushReply', handleEvent);

  const teardown = () => {
    if (!live) return;
    live = false;
    lifecycle?.removeEventListener('abort', teardown);
    tokenSub.remove();
    tapSub.remove();
    replySub.remove();
  };
  lifecycle?.addEventListener('abort', teardown, {once: true});

  // Cold-start tap recovery runs INDEPENDENTLY of token()/permission so a denied
  // permission or FCM failure never swallows a user's notification tap.
  const initialPromise = !launchHandled
    ? module.initial()
        .then(event => {
          if (!live || launchHandled) return;
          launchHandled = true;
          if (event) handleEvent(event);
        })
        .catch(() => {})
    : Promise.resolve();

  const tokenPromise = module.token(askPermission)
    .then(token => {
      if (live && token) {
        lastToken = token;
        onToken(token);
      }
    })
    .catch(() => {
      /* Missing services, denied permission or no Firebase config remains unavailable. */
    });

  await Promise.all([initialPromise, tokenPromise]);
  return teardown;
}
