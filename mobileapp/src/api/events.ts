// SSE subscription for GET /api/events. The contract: `agents` ⇒ refetch
// /api/agents (the ONLY data source), `alert` ⇒ in-app banner, `awake` ⇒ re-read
// /api/awake (owner streams only; it carries no state), `ping` ⇒ ignore.
// /api/agents stays the single authoritative payload; SSE only signals *that*
// something changed.

import EventSource from 'react-native-sse';
import {Alert} from './types';
import {clientTag} from './client';
import {Diag} from '../diag';

export type Unsubscribe = () => void;

/** Per-Mac stream state, so a retry loop does not re-record the same outage. */
const streamState = new Map<string, {up: boolean | null; downAt: number}>();

// react-native-sse accumulates the entire response body inside XMLHttpRequest.responseText
// for the lifetime of an open stream. Recycle periodically so native NSMutableData and
// JS string copies stay bounded while sitting on a live session page.
export const SSE_RECYCLE_EVENTS = 250;
const SSE_RECYCLE_MS = 10 * 60_000;

export function subscribe(
  base: string,
  token: string,
  handlers: {
    onAgents: () => void;
    onAlert: (a: Alert) => void;
    onOpen?: () => void;
    /** Server mode changed, or an off request was accepted: re-read GET /api/awake. */
    onServerMode?: () => void;
    /** `status` is the HTTP status the Mac answered with, when it answered at all. */
    onError?: (status?: number) => void;
  },
): Unsubscribe {
  const st = streamState.get(base) ?? {up: null, downAt: 0};
  streamState.set(base, st);
  let closed = false;
  let es: EventSource | null = null;
  let recycleTimer: ReturnType<typeof setTimeout> | null = null;
  let eventCount = 0;

  const clearRecycleTimer = () => {
    if (recycleTimer !== null) {
      clearTimeout(recycleTimer);
      recycleTimer = null;
    }
  };

  const openStream = (recycling: boolean) => {
    if (closed) return;
    clearRecycleTimer();
    eventCount = 0;
    const current = new EventSource(`${base}/api/events`, {
      headers: {Authorization: `Bearer ${token}`, 'X-Gtmux-Client': clientTag()},
      // react-native-sse reconnects on drop by default.
    });
    es = current;

    const noteEvent = () => {
      eventCount++;
      if (eventCount >= SSE_RECYCLE_EVENTS) {
        recycle();
      }
    };

    const recycle = () => {
      if (closed || es !== current) return;
      clearRecycleTimer();
      current.close();
      openStream(true);
    };

    recycleTimer = setTimeout(recycle, SSE_RECYCLE_MS);

    current.addEventListener('open', () => {
      if (closed || es !== current) return;
      if (st.up === false) {
        Diag.info('sse.connected', 'the live stream from the server is back',
          st.downAt ? {downSec: Math.round((Date.now() - st.downAt) / 1000)} : undefined);
      }
      st.up = true;
      st.downAt = 0;
      if (!recycling) handlers.onOpen?.();
    });
    current.addEventListener('error', (e: any) => {
      if (closed || es !== current) return;
      const status = typeof e?.xhrStatus === 'number' && e.xhrStatus > 0 ? e.xhrStatus : undefined;
      if (st.up !== false) {
        st.downAt = Date.now();
        Diag.warn('sse.disconnected', 'the live stream from the server dropped',
          {error: String(e?.message ?? e?.type ?? ''), status});
      }
      st.up = false;
      handlers.onError?.(status);
    });
    // Custom SSE event names from the server.
    (current as any).addEventListener('agents', () => {
      if (closed || es !== current) return;
      handlers.onAgents();
      noteEvent();
    });
    (current as any).addEventListener('awake', () => {
      if (closed || es !== current) return;
      handlers.onServerMode?.();
      noteEvent();
    });
    (current as any).addEventListener('alert', (e: any) => {
      if (closed || es !== current) return;
      try {
        handlers.onAlert(JSON.parse(e.data) as Alert);
      } catch {
        // ignore malformed alert payloads
      }
      noteEvent();
    });
    (current as any).addEventListener('ping', () => {
      if (closed || es !== current) return;
      noteEvent();
    });
  };

  openStream(false);

  return () => {
    closed = true;
    clearRecycleTimer();
    es?.close();
    es = null;
  };
}
