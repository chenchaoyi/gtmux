// AgentsContext — the live agent store for the app. Holds agents[], the
// connection status, and the latest in-app alert banner. /api/agents is the only
// data source; SSE just triggers a refetch (per the contract).

import React, {createContext, useContext, useEffect, useMemo, useRef, useState} from 'react';
import {AppState} from 'react-native';
import {ApiError, GtmuxClient, MacRoute, isAuthError} from '../api/client';
import {Unsubscribe, subscribe} from '../api/events';
import {Agent, Alert} from '../api/types';
import {LiveActivity, apnsEnv} from '../native/liveActivity';
import {setBadge} from '../push';
import {summarizeActivityTally} from './activityItems';
import {findLiveAddress} from '../pairing/follow';
import {createReadTask, ReadDeadlineError} from './readTask';

export type ConnState = 'connecting' | 'live' | 'offline' | 'unauthorized';

// How often to check that the Mac still holds this activity's push token. Cheap: a
// native read plus, at most, one idempotent POST.
const ACTIVITY_ASSERT_TICK_MS = 60_000;
// How long a CONFIRMED registration is trusted before asserting it again — the window
// in which a serve restart that dropped its in-memory copy would go unnoticed.
const ACTIVITY_REASSERT_MS = 10 * 60_000;
// A live stream that brings nothing for a while cannot tell an accepted phone from a
// revoked one: the Mac does not close an open stream on a revoke, and a fleet with no
// changes sends nothing down it. So, while the stream is live and the app is in front,
// one read is made once no read has succeeded for IDLE_CHECK_MS; the tick only looks at
// the clock. A revoke is seen within IDLE_CHECK_MS + IDLE_TICK_MS (75s), at a cost of one
// GET /api/agents a minute on a quiet fleet and none on a busy one.
export const IDLE_CHECK_MS = 60_000;
export const IDLE_TICK_MS = 15_000;
// A refusal is confirmed by a second read this long after the first, before anything
// that cannot be taken back is done about it (a guest's revoked link is forgotten).
export const REFUSAL_CONFIRM_MS = 3_000;

export interface AgentListReadState {
  hasValue: boolean;
  refreshing: boolean;
  error: 'failed' | 'timeout' | 'access' | null;
}

type FleetSnapshot = AgentListReadState & {client: GtmuxClient; agents: Agent[]; lastUpdated: number | null};
const emptySnapshot = (client: GtmuxClient): FleetSnapshot => ({client, agents: [], lastUpdated: null, hasValue: false, refreshing: false, error: null});

interface AgentsContextValue {
  client: GtmuxClient;
  agents: Agent[];
  conn: ConnState;
  lastUpdated: number | null; // epoch ms of the last successful fetch (offline banner)
  banner: Alert | null;
  dismissBanner: () => void;
  refresh: () => Promise<void>;
  read: AgentListReadState;
  // Scope (web-shared-view-scope): a GUEST connection is restricted to the host's
  // view/input allowlists. `isGuest` gates owner-only surfaces; `inputPanes` is the
  // set of pane ids this guest may TYPE into (empty for a pane it can only view).
  // An owner (device/master token) has isGuest=false and types anywhere.
  isGuest: boolean;
  shareStale: boolean;
  inputPanes: string[];
  // Demo tour: true when this store is the fake, no-server Demo client. Screens
  // show a persistent DEMO chip and the composer routes to a scripted responder.
  demo?: boolean;
  // Bumped when the Mac says its server mode changed (the stream's `awake` event) and
  // when the stream comes back, since a change may have happened while it was down. A
  // screen showing server mode re-reads GET /api/awake when it moves: the number is
  // a signal, never the state, and an accepted off request is not "off" until the
  // re-read says so. Absent (the demo) reads as 0.
  serverModeRev?: number;
}

const Ctx = createContext<AgentsContextValue | null>(null);

export function AgentsProvider({
  base,
  token,
  name = '',
  serverId = '',
  scope = 'owner',
  liveActivity = true,
  alts,
  onAddresses,
  onServerId,
  onMoved,
  onRevoked,
  children,
}: {
  base: string;
  token: string;
  name?: string; // the paired Mac's display name → the Live Activity's server label
  serverId?: string; // stable host ID for multi-host Live Activity & push routing
  scope?: 'owner' | 'guest'; // how this server was paired; confirmed via GET /api/share
  // Whether this Mac may keep a Live Activity on the lock screen. It follows the same
  // switches as its notifications (push/sync mayNotify): off means no card, from here
  // or from the Mac.
  liveActivity?: boolean;
  // Where else this Mac said it answers, and what to do about it. A Mac that moves to
  // another Direct server keeps its account and its port, so only the host name changes,
  // and a phone that kept the list finds it again with nobody scanning anything
  // (openspec/changes/direct-server-choice).
  alts?: string[];
  onAddresses?: (addresses: string[], route?: MacRoute) => void;
  onServerId?: (serverId: string) => void;
  onMoved?: (toUrl: string) => void;
  /**
   * A GUEST connection the Mac has confirmed it refuses (401/403 on two reads in a row,
   * with nothing answered differently in between): the share link was revoked. Never
   * called for an owner pairing, nor for a request nothing answered.
   */
  onRevoked?: () => void;
  children: React.ReactNode;
}) {
  const client = useMemo(() => new GtmuxClient(base, token), [base, token]);
  const clientRef = useRef(client);
  clientRef.current = client;
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  const [snapshot, setSnapshot] = useState(() => emptySnapshot(client));
  const ownSnapshot = snapshot.client === client ? snapshot : emptySnapshot(client);
  const {agents, lastUpdated} = ownSnapshot;
  const [connection, setConnection] = useState({client, value: 'connecting' as ConnState});
  const conn = connection.client === client ? connection.value : 'connecting';
  const setConn = React.useCallback((value: ConnState) => {
    if (mounted.current && clientRef.current === client) setConnection(previous =>
      mounted.current && clientRef.current === client ? {client, value} : previous);
  }, [client]);
  // Seed from the pairing hint so the UI never flashes owner-only surfaces before
  // GET /api/share resolves; then confirm authoritatively (all:true ⇒ owner).
  const [access, setAccess] = useState({client, isGuest: scope === 'guest', shareStale: false, inputPanes: [] as string[]});
  // A new credential must use its own hint immediately, never the previous
  // credential's owner controls or pane grants while its scope read is pending.
  const {isGuest, shareStale, inputPanes} = access.client === client ? access
    : {isGuest: scope === 'guest', shareStale: false, inputPanes: [] as string[]};
  const [banner, setBanner] = useState<Alert | null>(null);
  const [serverModeRev, setServerModeRev] = useState(0);
  const bannerTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  // Read through refs inside the retry loop: a new address list must not tear down a live
  // stream, and the callbacks come from a context that re-renders often.
  const altsRef = useRef(alts);
  altsRef.current = alts;
  const onMovedRef = useRef(onMoved);
  onMovedRef.current = onMoved;
  const liveActivityRef = useRef(liveActivity);
  liveActivityRef.current = liveActivity;
  const serverIdRef = useRef(serverId);
  serverIdRef.current = serverId;
  const onRevokedRef = useRef(onRevoked);
  onRevokedRef.current = onRevoked;
  const onServerIdRef = useRef(onServerId);
  onServerIdRef.current = onServerId;
  // When a read last succeeded (the idle check), how many refusals in a row there have
  // been, the one pending confirming read, and whether the revoke was already reported.
  const lastOk = useRef(Date.now());
  const refusals = useRef(0);
  const confirmTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const revokeReported = useRef(false);
  const refreshRef = useRef<() => void>(() => {});
  const reopenStreamRef = useRef<() => void>(() => {});

  // One bounded read lane per client. Keep one trailing request when a stream
  // event arrives during a fetch; dropping it could leave a newer fleet unseen.
  const readLane = useMemo(() => {
    let retired = false;
    let running = false;
    let trailing = false;
    let cycle = 0;
    let completions: {until: number; resolve: () => void}[] = [];
    const current = () => !retired && mounted.current && clientRef.current === client;
    const updateRead = (patch: Partial<FleetSnapshot>) => setSnapshot(previous => {
      if (!current()) return previous;
      if (previous.client === client && Object.entries(patch).every(([key, value]) => Object.is(previous[key as keyof FleetSnapshot], value))) return previous;
      return {...(previous.client === client ? previous : emptySnapshot(client)), ...patch};
    });
    const settleWaiters = (until = Infinity) => {
      const done = completions.filter(w => w.until <= until);
      completions = completions.filter(w => w.until > until);
      done.forEach(w => w.resolve());
    };
    let task: ReturnType<typeof createReadTask<Agent[]>>;
    const makeTask = () => createReadTask<Agent[]>(signal => client.agents(signal), a => {
      if (!current()) return;
      lastOk.current = Date.now();
      refusals.current = 0;
      updateRead({agents: a, lastUpdated: Date.now(), hasValue: true, error: null});
      setConn('live');
      reopenStreamRef.current();
      const summary = summarizeActivityTally(a);
      setBadge(summary.waiting);
      if (liveActivityRef.current) {
        LiveActivity.sync(
          summary.waiting,
          summary.working,
          summary.idle,
          summary.waitingTitle,
          summary.waitingSession,
          summary.items,
          summary.more,
          name,
          {
            errored: summary.errored,
            bg: summary.bg,
            running: summary.running,
            waitingPane: summary.waitingPane,
            waitingAgent: summary.waitingAgent,
            serverId: serverIdRef.current,
          },
        );
      }
    }, {
      timeoutMs: 15_000,
      onError: e => {
        if (!current()) return;
        updateRead({error: isAuthError(e) ? 'access' : e instanceof ReadDeadlineError ? 'timeout' : 'failed'});
        if (!isAuthError(e)) {
          // Nothing answered: never evidence of a revoke, and it breaks a run of refusals.
          refusals.current = 0;
          setConn('offline');
          return;
        }
        setConn('unauthorized');
        // Only a 401 is the Mac refusing this phone's token (internal/server auth: a
        // revoked or unknown token is 401 on every route). A 403 is a valid token turned
        // away from one thing (a pane not shared); GET /api/agents filters for a guest
        // rather than answering 403, so a 403 here is never a revoke and starts no count.
        if (!(e instanceof ApiError && e.status === 401)) {
          refusals.current = 0;
          return;
        }
        refusals.current++;
        if (refusals.current === 1) {
          // One refusal is a verdict to SHOW; acting on it waits for a second read.
          if (!confirmTimer.current) {
            confirmTimer.current = setTimeout(() => {
              confirmTimer.current = null;
              refreshRef.current();
            }, REFUSAL_CONFIRM_MS);
          }
          return;
        }
        if (scope === 'guest' && !revokeReported.current) {
          revokeReported.current = true;
          onRevokedRef.current?.();
        }
      },
      onSettled: () => {
        if (retired) return;
        settleWaiters(cycle);
        if (trailing && current()) {trailing = false; cycle++; task.run(); return;}
        running = false;
        trailing = false;
        if (current()) updateRead({refreshing: false});
        settleWaiters();
      },
    });
    task = makeTask();
    return {
      activate: () => {if (retired) {retired = false; task = makeTask();}},
      refresh: () => {
        if (!current()) return Promise.resolve();
        updateRead({refreshing: true});
        const until = running ? cycle + 1 : ++cycle;
        const settled = new Promise<void>(resolve => {completions.push({until, resolve});});
        if (running) trailing = true;
        else {running = true; task.run();}
        return settled;
      },
      dispose: () => {retired = true; trailing = false; running = false; task.dispose(); settleWaiters();},
    };
  }, [client, name, scope, setConn]);
  const refresh = readLane.refresh;
  useEffect(() => {readLane.activate(); return () => readLane.dispose();}, [readLane]);
  refreshRef.current = refresh;
  useEffect(() => {
    setSnapshot(emptySnapshot(client));
    setConn('connecting');
    setBanner(null);
    refusals.current = 0;
    revokeReported.current = false;
    if (confirmTimer.current) clearTimeout(confirmTimer.current);
    confirmTimer.current = null;
  }, [client, setConn]);
  useEffect(
    () => () => {
      if (confirmTimer.current) clearTimeout(confirmTimer.current);
      confirmTimer.current = null;
    },
    [],
  );

  // The idle check (IDLE_CHECK_MS): one interval, only while the stream is live, and it
  // reads only when the app is in front and nothing has succeeded for a minute. A switch
  // to another Mac unmounts this provider, which clears it.
  useEffect(() => {
    if (conn !== 'live') return;
    const id = setInterval(() => {
      if (AppState.currentState !== 'active') return;
      if (Date.now() - lastOk.current >= IDLE_CHECK_MS) refreshRef.current();
    }, IDLE_TICK_MS);
    return () => clearInterval(id);
  }, [conn]);

  // What this Mac says about where else it answers, asked once per connection. It is
  // cheap, it changes only when the operator moves this Mac, and it is the whole reason a
  // move needs nothing from the user.
  const onAddressesRef = useRef(onAddresses);
  onAddressesRef.current = onAddresses;
  useEffect(() => {
    let live = true;
    if (conn !== 'live') return;
    client.addresses().then(({addresses, server}) => {
      if (live && addresses.length) onAddressesRef.current?.(addresses, server);
    });
    return () => {
      live = false;
    };
  }, [client, conn]);

  // The live stream, and the part that brings it back.
  //
  // react-native-sse retries only when a connection ENDS — a response that closes cleanly
  // re-polls, but a connection that never opens (the Mac asleep, serve restarting after
  // `gtmux update`, the tunnel between them blinking) reaches `xhr.onerror`, which
  // dispatches an error and stops. Measured on 2026-09-20: with the Mac gone for 25
  // seconds and then back, the app still said "Can't reach" half a minute later and a
  // fleet change never arrived, while the two screens with timers of their own
  // (/api/awake, /api/usage) had recovered on their own long before.
  //
  // So the retry lives here: on an error, tear the stream down and build a new one, with
  // a backoff that starts at 3s and stops growing at 30s, and read the fleet over HTTP on
  // every attempt so the board is current even while the stream is still refused.
  useEffect(() => {
    let live = true;
    let unsub: Unsubscribe | null = null;
    let timer: ReturnType<typeof setTimeout> | null = null;
    let attempt = 0;
    let authErrors = 0;
    // Keep SSE open across transient iOS 'inactive' system-sheet / Notification Center states;
    // tear down only when the app actually enters 'background'.
    let foreground = AppState.currentState !== 'background';

    const open = () => {
      if (!live || !foreground || unsub) return;
      unsub = subscribe(base, token, {
        onAgents: () => { if (live && clientRef.current === client) refresh(); },
        onAlert: a => {
          if (!live || clientRef.current !== client) return;
          setBanner(a);
          if (bannerTimer.current) clearTimeout(bannerTimer.current);
          bannerTimer.current = setTimeout(() => setBanner(null), 5000);
        },
        onServerMode: () => { if (live && clientRef.current === client) setServerModeRev(n => n + 1); },
        onOpen: () => {
          if (!live || clientRef.current !== client) return;
          attempt = 0;
          authErrors = 0;
          setConn('live');
          // A stream that just came back may have missed changes while it was gone —
          // the fleet's and server mode's alike.
          refresh();
          setServerModeRev(n => n + 1);
        },
        // A stream the Mac REFUSED (401/403: this phone was revoked, or the token is
        // wrong) is the same verdict the HTTP read gives, and it has to read the same.
        // Both run on every attempt, and the stream's answer usually lands second: calling
        // every stream error "offline" overwrote "access rejected", so a phone revoked
        // while it was closed opened on "Can't reach" and sent its owner after the network
        // (simulator, 2026-10-05).
        onError: status => {
          if (!live || clientRef.current !== client) return;
          // Close immediately so react-native-sse does not keep polling every 5s during backoff.
          unsub?.();
          unsub = null;
          const isAuth = status === 401 || status === 403;
          setConn(isAuth ? 'unauthorized' : 'offline');
          if (isAuth) {
            authErrors++;
            if (authErrors >= 2) return;
          } else {
            authErrors = 0;
          }
          retry();
        },
      });
    };

    reopenStreamRef.current = () => {
      if (!live || !foreground || unsub || timer) return;
      if (authErrors >= 2) {
        authErrors = 0;
        attempt = 0;
        open();
      }
    };

    const retry = () => {
      if (!live || !foreground || timer || authErrors >= 2) return;
      const wait = Math.min(3000 * 2 ** attempt, 30_000);
      attempt++;
      timer = setTimeout(() => {
        timer = null;
        if (!live || !foreground || authErrors >= 2) return;
        unsub?.();
        unsub = null;
        refresh(); // the fleet over HTTP, whether or not the stream comes back this time
        open();
        // Two failed attempts is no longer a blink: this Mac may have moved to another
        // Direct server, which retrying THIS address can never discover. Ask the other
        // addresses it gave us; the first one that takes our token is where it went.
        if (attempt >= 2) void followIfMoved();
      }, wait);
    };

    const followIfMoved = async () => {
      const others = (altsRef.current ?? []).filter(u => u !== base);
      if (!others.length || !onMovedRef.current) return;
      const found = await findLiveAddress(others, async url => {
        const probe = new GtmuxClient(url, token);
        if (!(await probe.health())) return false;
        await probe.agents(); // the token has to be taken there too, or it is not our Mac
        return true;
      });
      if (live && found) onMovedRef.current(found);
    };

    const appState = AppState.addEventListener('change', state => {
      if (state === 'background') {
        if (!foreground) return;
        foreground = false;
        if (timer) clearTimeout(timer);
        timer = null;
        unsub?.();
        unsub = null;
        return;
      }
      if (state === 'active' && !foreground) {
        foreground = true;
        attempt = 0;
        authErrors = 0;
        refresh();
        open();
      }
    });
    if (foreground) {refresh(); open();}
    return () => {
      live = false;
      reopenStreamRef.current = () => {};
      appState.remove();
      if (timer) clearTimeout(timer);
      unsub?.();
      if (bannerTimer.current) clearTimeout(bannerTimer.current);
    };
  }, [base, token, client, refresh, setConn]);

  // Dismiss the Live Activity when the server has been offline a while: its tally is
  // frozen/stale (no refresh reaches it), so a lingering lock-screen card is
  // misleading. A grace period avoids flapping on brief blips. On reconnect the next
  // successful refresh's sync() starts a fresh activity — so it reappears on its own.
  const offlineTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => {
    if (conn === 'offline') {
      if (!offlineTimer.current) {
        offlineTimer.current = setTimeout(() => {
          if (typeof LiveActivity.stopServer === 'function') LiveActivity.stopServer(name, serverId);
          else LiveActivity.stop();
          offlineTimer.current = null;
        }, 60_000);
      }
    } else if (offlineTimer.current) {
      clearTimeout(offlineTimer.current);
      offlineTimer.current = null;
    }
    return () => {
      if (offlineTimer.current) {
        clearTimeout(offlineTimer.current);
        offlineTimer.current = null;
      }
    };
  }, [conn, name, serverId]);

  // Backfill stable serverId for already-paired Macs once connected.
  const serverIdProbed = useRef(false);
  const serverIdProbing = useRef(false);
  const hasOnServerId = Boolean(onServerId);
  useEffect(() => {
    serverIdProbed.current = false;
    serverIdProbing.current = false;
  }, [client]);
  useEffect(() => {
    if (serverId || isGuest || conn !== 'live' || !hasOnServerId || serverIdProbed.current || serverIdProbing.current) return;
    const probe = client.host?.();
    if (!probe) return;
    let alive = true;
    serverIdProbing.current = true;
    probe
      .then(ans => {
        if (!alive || !mounted.current || clientRef.current !== client) return;
        if (ans?.ok) {
          serverIdProbed.current = true;
          if (ans.info?.server_id) onServerIdRef.current?.(ans.info.server_id);
        }
      })
      .catch(() => {})
      .finally(() => {
        if (clientRef.current === client) serverIdProbing.current = false;
      });
    return () => {
      alive = false;
      if (clientRef.current === client) serverIdProbing.current = false;
    };
  }, [client, conn, hasOnServerId, isGuest, serverId]);

  // Keep this Mac holding a CURRENT Live Activity push token, reacting IMMEDIATELY
  // to native token issuance/rotation AND activity dismissal, plus a periodic
  // re-assert heartbeat to recover across serve restarts.
  const registered = useRef<{token: string; at: number}>({token: '', at: 0});
  const registeringToken = useRef<string | null>(null);
  useEffect(() => {
    if (!liveActivity) return;
    let alive = true;
    const registerToken = async (tok: string) => {
      if (!alive || !tok || conn !== 'live') return;
      const done = registered.current;
      if (tok === done.token && Date.now() - done.at < ACTIVITY_REASSERT_MS) return;
      if (registeringToken.current === tok) return;
      registeringToken.current = tok;
      try {
        const ok = await client.registerActivityToken(tok, apnsEnv()).catch(() => false);
        if (ok && alive) registered.current = {token: tok, at: Date.now()};
      } finally {
        if (registeringToken.current === tok) registeringToken.current = null;
      }
    };
    const assert = async () => {
      if (!alive || conn !== 'live') return;
      const tok = await LiveActivity.currentPushToken(name, serverId);
      if (tok) await registerToken(tok);
    };
    const unsubToken = LiveActivity.onPushToken?.(ev => {
      if (ev.serverId && serverId && ev.serverId !== serverId) return;
      if (!ev.serverId && ev.server && name && ev.server !== name) return;
      void registerToken(ev.token);
    }, name, serverId);
    const unsubState = LiveActivity.onActivityStateChange?.(ev => {
      if (ev.state !== 'dismissed' && ev.state !== 'ended') return;
      if (ev.serverId && serverId && ev.serverId !== serverId) return;
      if (!ev.serverId && ev.server && name && ev.server !== name) return;
      const staleTok = registered.current.token;
      registered.current = {token: '', at: 0};
      if (staleTok) client.unregisterPush('', staleTok).catch(() => false);
    });
    void assert();
    const id = setInterval(() => void assert(), ACTIVITY_ASSERT_TICK_MS);
    return () => {
      alive = false;
      unsubToken?.();
      unsubState?.();
      clearInterval(id);
    };
  }, [client, conn, liveActivity, name, serverId]);

  useEffect(() => {
    if (liveActivity) return;
    registered.current = {token: '', at: 0};
    let alive = true;
    (async () => {
      const tok = await LiveActivity.currentPushToken(name, serverId).catch(() => null);
      if (tok) await client.unregisterPush('', tok).catch(() => false);
      if (alive) {
        if (typeof LiveActivity.stopServer === 'function') LiveActivity.stopServer(name, serverId);
        else LiveActivity.stop();
      }
    })();
    return () => {
      alive = false;
    };
  }, [client, liveActivity, name, serverId]);

  // Resolve the caller's scope authoritatively from GET /api/share (all:true ⇒
  // owner). Re-reads on every successful agents refresh for guests so a mid-session
  // widen/narrow of the host's allowlist tracks, while confirmed owners throttle
  // repeat checks. A failed read keeps the current value — never widens on error.
  const shareCheckRef = useRef<{client: GtmuxClient | null; confirmedOwnerAt: number}>({client: null, confirmedOwnerAt: 0});
  useEffect(() => {
    if (shareCheckRef.current.client !== client) {
      shareCheckRef.current = {client, confirmedOwnerAt: 0};
    } else if (!isGuest && shareCheckRef.current.confirmedOwnerAt > 0 && Date.now() - shareCheckRef.current.confirmedOwnerAt < 60_000) {
      return;
    }
    let alive = true;
    client
      .share()
      .then(cap => {
        if (!alive) return;
        const nextIsGuest = !cap.all;
        const nextStale = !cap.all && !!cap.stale;
        const nextPanes = !cap.all && cap.stale ? [] : cap.panes;
        shareCheckRef.current = {client, confirmedOwnerAt: cap.all ? Date.now() : 0};
        setAccess(prev => {
          if (
            prev.client === client &&
            prev.isGuest === nextIsGuest &&
            prev.shareStale === nextStale &&
            prev.inputPanes.length === nextPanes.length &&
            prev.inputPanes.every((pane, index) => pane === nextPanes[index])
          ) {
            return prev;
          }
          return {client, isGuest: nextIsGuest, shareStale: nextStale, inputPanes: nextPanes};
        });
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [client, isGuest, lastUpdated]);

  const dismissBanner = React.useCallback(() => setBanner(null), []);
  const read = useMemo<AgentListReadState>(
    () => ({hasValue: ownSnapshot.hasValue, refreshing: ownSnapshot.refreshing, error: ownSnapshot.error}),
    [ownSnapshot.hasValue, ownSnapshot.refreshing, ownSnapshot.error],
  );
  const value: AgentsContextValue = useMemo(
    () => ({
      client,
      agents,
      conn,
      lastUpdated,
      read,
      banner,
      dismissBanner,
      refresh,
      isGuest,
      shareStale,
      inputPanes,
      serverModeRev,
    }),
    [client, agents, conn, lastUpdated, read, banner, dismissBanner, refresh, isGuest, shareStale, inputPanes, serverModeRev],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useAgents(): AgentsContextValue {
  const v = useContext(Ctx);
  if (!v) throw new Error('useAgents must be used within AgentsProvider');
  return v;
}

// Optional variant: returns null instead of throwing when there is NO
// AgentsProvider — e.g. the pre-pairing Demo screen, which reuses the radar row, or
// the Servers connection page, which renders before anything is connected.
// Callers that only OPTIONALLY need the client (AgentAvatar's icon fetch) use
// this so they render fine outside a paired session (falling back gracefully).
export function useAgentsOptional(): AgentsContextValue | null {
  return useContext(Ctx);
}

// DemoAgentsProvider feeds the Demo tour a FAKE client + sample agents through the
// SAME context, so DetailView / ChatView / NativeTerm / Composer render the real
// UI with canned data and no server (the App Review path + a new-user tour). No
// SSE/polling — the fake client answers instantly. `demo:true` lets screens show a
// DEMO chip; input goes to the fake client's scripted responder (never /api/send).
export function DemoAgentsProvider({
  client,
  agents,
  children,
}: {
  client: GtmuxClient;
  agents: Agent[];
  children: React.ReactNode;
}) {
  const value: AgentsContextValue = useMemo(
    () => ({
      client,
      agents,
      conn: 'live',
      lastUpdated: Date.now(),
      banner: null,
      dismissBanner: () => {},
      refresh: async () => {},
      read: {hasValue: true, refreshing: false, error: null},
      isGuest: false,
      shareStale: false,
      inputPanes: agents.map(a => a.pane_id).filter(Boolean) as string[],
      demo: true,
    }),
    [client, agents],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}
