// A fake `gtmux serve`, for exercising the flows that CHANGE something.
//
// Why it exists: the mutating half of the app — send, the reply options, focus, and now
// knowledge land/retire — could only be driven against the commander's real machine,
// where a test that types into a pane interrupts live work. So it was never driven at
// all, and every one of those paths reached the phone tested only by hand.
//
// What keeps it honest (it is a second implementation, and a second implementation drifts):
//   - handlers return the SAME TypeScript types the app's client consumes, so a change to
//     the client's expectations fails to compile here;
//   - the error cases are first-class, not an afterthought: a pane that is gone, a key
//     that is not allow-listed, a guest scope, a knowledge id with no pending promotion.
//     A fake that only serves the happy path teaches a test suite that failure never
//     happens;
//   - contract.test.ts compares these shapes against a REAL serve when one is reachable.
//
// It is deliberately not a simulation of tmux. It records what was asked of it, which is
// what a test needs to assert: not "the screen changed" but "the app sent C-c to %12".

import {createServer, IncomingMessage, Server, ServerResponse} from 'http';
import {AddressInfo} from 'net';
import {World} from './world';
import {iconBytes} from './icons';
import {createHash} from 'crypto';
import {posix} from 'path';
import type {HQMatter} from '../../src/api/hqWorkspace';

// Synthetic worlds contain legacy matters, not dispatch/authority records.
// Derive their projection from the seed; never import contract expectations.
function legacyResponsibility(matter: HQMatter) {
  const followup_id = 'goal-' + createHash('sha256')
    .update(JSON.stringify([matter.id, 'verify', '', ''])).digest('hex');
  if (matter.merged_into || ['completed', 'closed'].includes(matter.state)) {
    return {followup_id, state: 'terminal', reason: 'explicit terminal state'};
  }
  if (matter.state === 'needs-input' && matter.user_input && !matter.user_input.answer_id) {
    return {followup_id, state: 'waiting-user', reason: matter.user_input.prompt};
  }
  return {followup_id, state: 'verify', reason: matter.state === 'needs-input' && !matter.user_input
    ? 'HQ must clarify the legacy unstructured question'
    : 'HQ must verify authority and next responsibility; legacy records do not authorize execution'};
}

function legacyBriefing(matter: HQMatter) {
  const terminal = !!matter.merged_into || ['completed', 'closed'].includes(matter.state);
  const unanswered = matter.state === 'needs-input' && !!matter.user_input && !matter.user_input.answer_id;
  const lastAt = matter.updated_at || 0;
  const summary = (matter.assessment || '').trim();
  const hasOngoingExec = (matter.participants || []).some(p => !p.removed_at && p.role === 'execution' && !p.until);
  const out: Record<string, unknown> = {
    health: terminal ? 'terminal' : unanswered ? 'needs-input' : 'quiet',
    active_session_count: 0,
    working_session_count: 0,
    waiting_session_count: 0,
    live_sessions_known: !hasOngoingExec,
    human_action_needed: unanswered,
    summary_kind: summary ? 'assessment' : 'empty',
  };
  if (lastAt > 0) {
    out.last_activity_at = lastAt;
    out.idle_seconds = 86400;
  }
  if (unanswered) {
    out.stale = true;
    out.next_step = matter.user_input!.prompt.trim();
  }
  if (summary) out.summary = summary;
  return out;
}

/**
 * A guest link's two allowlists, kept separate because the real serve keeps them separate:
 * `view` gates what may be SEEN (/api/agents, /api/panes, /api/pane, /api/attach) and
 * `input` gates what may be TYPED INTO (/api/send, via EnrolledDevice.MayInput). A link
 * can show a pane without granting the keyboard, and the fake collapsing the two would
 * quietly test a permission model the product does not have.
 */
export const GUEST_VIEW = ['%12', '%13'];
export const GUEST_INPUT = ['%12'];

/**
 * The ONE place a guest's reach is decided. Every handler asks this rather than testing
 * the allowlist itself: the fake's first version made that judgment per-handler, and the
 * radar handler simply forgot to — a guest saw the whole fleet. One rule has one place to
 * be wrong, and one place to fix.
 */
export function mayGuest(kind: 'view' | 'input', pane: string): boolean {
  return (kind === 'view' ? GUEST_VIEW : GUEST_INPUT).includes(pane);
}

const KEYS = ['Enter', 'C-c', 'Escape', 'Tab', 'Up', 'Down', 'Left', 'Right', 'Space', 'BSpace', 'C-d', 'C-z', 'C-l'];

export interface Fake {
  url: string;
  /** The port it is listening on, so a test can bring the same address back up. */
  port: number;
  token: string;
  world: World;
  /** Announce a fleet change to connected clients, as the real serve does on every one. */
  bumpAgents: () => void;
  /**
   * dropStreams cuts every open SSE connection, the way a tunnel hiccup or a sleeping
   * phone does. The app must come back to `live` on its own — a client that needs a
   * relaunch to reconnect looks, to its reader, exactly like a Mac that went away.
   */
  dropStreams: () => number;
  activeStreams: () => number;
  close: () => Promise<void>;
}

const json = (res: ServerResponse, code: number, body: unknown): void => {
  const b = JSON.stringify(body);
  res.writeHead(code, {'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(b)});
  res.end(b);
};

async function readBody(req: IncomingMessage): Promise<Record<string, unknown>> {
  const chunks: Buffer[] = [];
  for await (const c of req) chunks.push(c as Buffer);
  if (chunks.length === 0) return {};
  try {
    return JSON.parse(Buffer.concat(chunks).toString('utf8'));
  } catch {
    return {};
  }
}

/**
 * start boots the fake on an ephemeral port, or on `opts.port` when a test needs the
 * SAME address twice — a Mac that restarts its serve keeps its address, and that is the
 * case the app has to survive.
 *
 * `guest` flips the caller's scope: every OWNER surface then answers 403, which is how a
 * test checks that the app hides what a guest may not see rather than merely not asking
 * for it.
 */
export async function startFake(opts: {guest?: boolean; port?: number; token?: string; inputCatalog?: boolean} = {}): Promise<Fake> {
  const world = new World();
  // A test that runs two Macs gives each its own token: one Mac's token is not another's.
  const token = opts.token ?? 'fake-token';
  const streams = new Set<ServerResponse>();
  let rev = 1;
  /**
   * Tell every connected client the fleet changed, exactly as the real serve does: a bare
   * revision number that makes the client re-fetch /api/agents.
   *
   * Without this the fake changed its world in silence and the app only noticed on its own
   * poll timer — which made an answered question look like it had not been answered for
   * however long that timer is. A fake that mutates without announcing it is not a slower
   * serve, it is a different one.
   */
  const bumpAgents = (): void => {
    rev += 1;
    const frame = `event: agents\ndata: {"rev":${rev}}\n\n`;
    streams.forEach(r => r.write(frame));
  };
  world.onDemoChange = bumpAgents;

  const server: Server = createServer((req, res) => {
    void handle(req, res).catch(() => json(res, 500, {error: 'fake failed'}));
  });

  async function handle(req: IncomingMessage, res: ServerResponse): Promise<void> {
    const url = new URL(req.url ?? '/', 'http://127.0.0.1');
    const path = url.pathname;
    const q = url.searchParams;
    const owner = !opts.guest;

    if (path === '/api/health') return json(res, 200, {ok: true, fixture: 'gtmux-e2e-fake-serve'});

    // Every other endpoint is authenticated. An unauthenticated request must not reveal
    // whether the path exists.
    const auth = (req.headers.authorization ?? '').replace(/^Bearer\s+/i, '');
    if (auth !== token || world.revoked) return json(res, 401, {error: 'unauthorized'});
    await world.refreshDemo();

    /** What this caller may see: everything for an owner, the view allowlist for a guest. */
    const visible = <T extends {pane_id: string}>(rows: T[]): T[] =>
      owner ? rows : rows.filter(r => mayGuest('view', r.pane_id));
    const mayReach = (kind: 'view' | 'input', pane: string): boolean => owner || mayGuest(kind, pane);

    const ownerOnly = (): boolean => {
      if (owner) return true;
      json(res, 403, {error: 'forbidden: not shared'});
      return false;
    };

    if (path === '/api/hq/workspace') {
      res.setHeader('Cache-Control','no-store');
      if (!ownerOnly()) return;
      if (req.method !== 'GET') {res.setHeader('Allow','GET');return json(res,405,{error:'GET required'});}
      const matter=q.get('matter') ?? '', before=q.get('before');
      if (matter.length>80 || /[/\\\u0000]/.test(matter) || ['global','activity'].includes(matter)) return json(res,400,{error:'invalid matter'});
      if (before !== null && (!matter || !/^\d+$/.test(before) || BigInt(before)>18446744073709551615n)) return json(res,400,{error:'invalid cursor'});
      if (!world.workspace) return json(res,501,{error:'workspace unavailable'});
      if (!matter) {
        const value=JSON.parse(JSON.stringify(world.workspace)) as typeof world.workspace;
        for(const group of [value.overview.human_input,value.overview.needs_input])for(const item of group||[]) {
          const source=value.matters.find(m=>m.id===item.matter_id);
          if(source)Object.assign(item,{next_responsibility:legacyResponsibility(source),briefing:legacyBriefing(source)});
          const input=source?.user_input;
          if(input && !input.answer_id)item.preview={message_id:input.id,kind:'question',body:input.prompt,at:input.at};
        }
        const blockingCount = Array.isArray(value.overview.human_input) ? value.overview.human_input.length : 0;
        const proposals = (value.overview as { proposals?: unknown[] }).proposals;
        const suggestionsCount = Array.isArray(proposals) ? proposals.length : 0;
        (value.overview as { decisions?: { blocking_count: number; suggestions_count: number; total_count: number } }).decisions = {
          blocking_count: blockingCount,
          suggestions_count: suggestionsCount,
          total_count: blockingCount + suggestionsCount,
        };
        return json(res,200,value);
      }
      const detail=world.matters.get(matter);
      return json(res,detail?200:404,detail ? {...detail,projection:{next_responsibility:legacyResponsibility(detail.matter),briefing:legacyBriefing(detail.matter)}} : {error:'matter not found'});
    }

    if (path.startsWith('/api/artifacts/')) {
      if (!ownerOnly()) return;
      if (req.method === 'POST' && path === '/api/artifacts/resolve') {
        const body = await readBody(req); world.record(path, body);
        if (Object.keys(body).some(key=>!['reference','session_id','home_id','parent_id'].includes(key)) || typeof body.session_id!=='string' || !body.session_id || /[\r\n/\\]/.test(body.session_id) || body.parent_id && !/^[a-f0-9]{32}$/.test(String(body.parent_id))) return json(res,400,{error:'valid document reference required'});
        let reference = String(body.reference ?? '');
        const parent = body.parent_id ? [...world.documents.entries()].find(([, value]) => value.id === body.parent_id) : undefined;
        if (body.parent_id && (!parent || parent[1].session !== body.session_id || parent[1].home !== (body.home_id ?? ''))) return json(res, 403, {error:'wrong parent scope'});
        if (reference.startsWith('gtmux-file:')) reference = [...world.documents.entries()].find(([, value]) => value.id === reference.slice(11))?.[0] ?? '';
        else if (parent && !reference.startsWith('/')) reference = posix.resolve(posix.dirname(parent[0]), reference);
        const document = world.documents.get(reference);
        if (!document || document.session !== body.session_id || document.home !== (body.home_id ?? '')) return json(res, 404, {error:'file is unavailable for this conversation',code:'document_unpublished'});
        res.setHeader('Cache-Control','no-store');
        return json(res, 200, {sequence:0,id:document.id, name:posix.basename(reference), source:reference, kind:document.kind, media_type:document.media,
          bytes:document.body.length, sha256:createHash('sha256').update(document.body).digest('hex'), created_at:1700000000,
          session_id:document.session, ...(document.home ? {home_id:document.home} : {})});
      }
      if (req.method === 'GET' && path === '/api/artifacts/content') {
        const document = [...world.documents.values()].find(value => value.id === q.get('id'));
        if (!document || document.session !== q.get('session_id') || document.home !== (q.get('home_id') ?? '')) return json(res, 404, {error:'document unavailable'});
        world.record(path, {id:document.id});
        const digest=createHash('sha256').update(document.body).digest('hex');
        res.writeHead(200, {'Content-Type':'application/octet-stream','Content-Length':document.body.length,'Content-Disposition':`attachment; filename=${posix.basename([...world.documents.entries()].find(([,v])=>v===document)![0])}`,'Content-Security-Policy':"sandbox; default-src 'none'",'X-Content-Type-Options':'nosniff','Cache-Control':'no-store','X-Gtmux-SHA256':digest,ETag:'"'+digest+'"'});res.end(document.body);return;
      }
      return json(res,404,{error:'unsupported document endpoint'});
    }

    if (path === '/api/events') {
      res.writeHead(200, {'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache', Connection: 'keep-alive'});
      res.write(': hello\n\n');
      const beat = setInterval(() => res.write(': heartbeat\n\n'), 2000);
      streams.add(res);
      req.on('close', () => {
        clearInterval(beat);
        streams.delete(res);
      });
      return;
    }

    if (req.method === 'GET') {
      switch (path) {
        case '/api/share':
          return json(res, 200, owner ? {all: true, panes: []} : {all: false, panes: GUEST_VIEW});
        // The owner's sharing surfaces, so a suite can reach the link list and the
        // delivery panel that hangs off it (share-delivery-parity).
        case '/api/share/config':
          if (!ownerOnly()) return;
          return json(res, 200, {enabled: true, panes: GUEST_INPUT, view_panes: GUEST_VIEW});
        case '/api/share/link': {
          if (!ownerOnly()) return;
          const id = q.get('id') ?? '';
          if (id !== 'g1') return json(res, 404, {error: 'unknown share link'});
          return json(res, 200, {id, label: 'Lin', token: 'f'.repeat(64), code: world.shareCode});
        }
        case '/api/devices':
          if (!ownerOnly()) return;
          // ONE roster, a guest marked by `scope` and named by `name` — the real serve's
          // shape, which the client splits. A separate `guests` array would have been a
          // fake that only this fake understands.
          return json(res, 200, {
            devices: [
              {id: 'd1', name: 'iPhone', platform: 'iOS 26.6.2', enrolledAt: 1_700_000_000, lastSeen: Math.floor(Date.now() / 1000)},
              {
                id: 'g1', name: 'Lin', scope: 'guest', enrolledAt: 1_700_000_000,
                viewPanes: GUEST_VIEW, inputPanes: GUEST_INPUT, expiresAt: 0,
              },
            ],
          });
        // Where else this Mac answers (internal/server/addresses.go). A serve with no
        // tunnel has nowhere else, and says so with an empty list — which is also what
        // keeps the app from storing an address that leads nowhere. Any authenticated
        // caller may ask.
        case '/api/addresses':
          return json(res, 200, {addresses: []});
        // What HQ dispatched (internal/server/tasks.go). Owner-only; nothing is in flight
        // here.
        case '/api/tasks':
          if (!ownerOnly()) return;
          return json(res, 200, {tasks: world.tasks});
        case '/api/agents':
          // A guest sees ONLY the panes on its own link's view allowlist — the real serve
          // filters here (server.go, filterAgentsForGuest). The first version of this fake
          // returned the whole fleet to a guest, which is worse than a missing feature: a
          // suite written against it would have PROVED that a guest sees every session's
          // name, task and error, and gone on passing if the real filter ever broke.
          return json(res, 200, visible(world.agents));
        case '/api/panes':
          return json(res, 200, visible(world.panes()));
        case '/api/input-capabilities': {
          // Opt in per suite so legacy-server fixtures still exercise the fallback.
          const id = q.get('id') ?? '';
          if (!opts.inputCatalog || !owner || world.paneText(id) == null) {
            return json(res, 404, {error: 'unavailable'});
          }
          res.setHeader('Cache-Control', 'no-store');
          return json(res, 200, {
            version: 1, can_input: true, retry_seconds: 120,
            keys: [{key: 'Enter', label: 'Enter', label_zh: 'Enter', group: 'navigation', modifier_sets: [[]]}],
            legacy_events: {Enter: {key: 'Enter', modifiers: []}}, actions: [],
            context: {boot: 'fixture', pane_binding: id, expires_at: Math.floor(Date.now() / 1000) + 120, proof: 'fixture'},
          });
        }
        case '/api/pane': {
          const id = q.get('id') ?? '';
          if (!mayReach('view', id)) return json(res, 403, {error: 'forbidden: pane not shared'});
          const text = world.paneText(id);
          if (text == null) return json(res, 404, {error: 'no such pane'});
          // internal/server/server.go paneResponse: no row count (the first version sent
          // `rows`, which no serve does), and the cursor only when the pane reported one.
          const cursor = world.cursors.get(id);
          return json(res, 200, {id, text, cols: 80, ...(cursor ? {cursor} : {})});
        }
        case '/api/interaction': {
          const id = q.get('id') ?? '';
          if (!mayReach('view', id)) return json(res, 403, {error: 'forbidden: pane not shared'});
          const text = world.paneText(id);
          if (text == null) return json(res, 404, {error: 'pane not found'});
          return json(res, 200, {text, options: world.options(id), awaiting_reply: world.agents.some(a => a.pane_id === id && a.status === 'waiting'), truncated: false});
        }
        case '/api/options': {
          const id = q.get('id') ?? '';
          if (!mayReach('view', id)) return json(res, 403, {error: 'forbidden: pane not shared'});
          // `{options: [...]}`, not a bare array — the first version of this fake
          // answered an array and the client quietly read nothing, which is precisely the
          // drift contract.test.ts exists to catch (so /api/options is on its list now).
          return json(res, 200, {options: world.options(id)});
        }
        case '/api/session/transcript': {
          if (!ownerOnly()) return;
          const row = world.agents.find(a => a.session_id === q.get('session_id') && a.home_id === q.get('home_id') && a.can_read_conversation);
          if (!row) return json(res, 422, {error: 'conversation unavailable'});
          return json(res, 200, world.transcripts.get(row.session_id!) ?? []);
        }
        case '/api/transcript': {
          const id = q.get('id') ?? '';
          if (!id) return json(res,400,{error:'missing id'});
          if (!mayReach('view', id)) return json(res, 403, {error: 'forbidden: pane not shared'});
          const visibleTurns = (rows: import('../../src/api/client').TranscriptTurn[]) => owner && q.get('context')==='1' ? rows : rows.map(turn=>({...turn, ...(turn.segments ? {segments:turn.segments.flatMap(segment=>{const {context:_,...publicPart}=segment;return Object.keys(publicPart).length?[publicPart]:[];})} : {})}));
          // A suite that needs a particular conversation sets it per pane.
          const before = q.get('before');
          if (before) {
            world.record('/api/transcript/history', {id,before});
            const page = world.historyPages.get(`${id}:${before}`);
            if (!page) return json(res, 409, {error: 'history page unavailable; refresh and retry'});
            res.setHeader('X-Gtmux-History-Page', '1');res.setHeader('Cache-Control','no-store');
            return json(res,200,visibleTurns(page));
          }
          const set = world.transcripts.get(id);
          if (set) {
            const meta=world.transcriptMeta.get(id);let etag=meta?.etag;
            if (meta?.dropped)res.setHeader('X-Gtmux-Turns-Dropped',String(meta.dropped));
            if(etag && JSON.stringify(set).includes('"context"')) etag='W/"'+createHash('sha256').update((owner && q.get('context')==='1'?'context-v1-reader:':'context-v1-public:')+etag).digest('hex')+'"';
            if(etag) {res.setHeader('ETag',etag);if(req.headers['if-none-match']===etag){res.writeHead(304);res.end();return;}}
            return json(res,200,visibleTurns(set));
          }
          // A conversation with REAL gaps in it, so a surface can show where it broke
          // (chat-time-separator): two turns minutes apart carry no separator, the ones
          // after a night and after a pause do.
          const ago = (mins: number) => new Date(Date.now() - mins * 60_000).toISOString();
          return json(res, 200, [
            {prompt: '把知识库接到手机上', response: '⟣ 已经接好了,三个端点都在。', time: ago(60 * 26)},
            {prompt: '再确认一下端点', response: '⟣ 三个都通。', time: ago(60 * 26 - 3)},
            {prompt: '今天先看分享链接', response: '⟣ 短码那条已经合了。', time: ago(75)},
            {prompt: '发版后本地也更新一下', response: '⟣ 装好了,命令行和菜单栏都是新版。', time: ago(4)},
          ]);
        }
        case '/api/diff': {
          const id = q.get('id') ?? '';
          if (!ownerOnly() || !mayReach('view',id)) return;
          return json(res,200,{diff:world.diffs.get(id) ?? ''});
        }
        case '/api/theme':
          return json(res, 200, world.theme);
        case '/api/icon': {
          // internal/server handleIcon: the PNG, or 404 {error:"no icon"}, after which the
          // app shows the agent's monogram. Any authenticated caller may ask, as there.
          const name = q.get('agent') ?? '';
          const png = iconBytes(name);
          if (!png) return json(res, 404, {error: 'no icon'});
          world.iconsServed.set(name, (world.iconsServed.get(name) ?? 0) + 1);
          res.writeHead(200, {'Content-Type': 'image/png', 'Cache-Control': 'public, max-age=86400', 'Content-Length': png.length});
          res.end(png);
          return;
        }
        case '/api/awake':
          if (!ownerOnly()) return;
          return json(res, 200, {awake: false});
        case '/api/host': {
          // What this fake "Mac" is, for the Servers page clause and its Details sheet.
          if (!ownerOnly()) return;
          const now = Math.floor(Date.now() / 1000);
          return json(res, 200, {
            hostname: 'fake-studio.local', computer_name: 'Fake Studio', os: 'macOS', os_version: '26.1', os_build: '25B78',
            arch: 'arm64', cpu: 'Apple M4 Max', cores: 16, memory_bytes: 64 * 2 ** 30, boot_time: now - 3 * 86400,
            tmux: 'tmux 3.5a', gtmux_version: 'fake', serve_started: now - 7200,
          });
        }
        case '/api/usage':
          if (!ownerOnly()) return;
          return json(res, 200, world.usage);
        case '/api/digest':
          if (!ownerOnly()) return;
          return json(res, 200, world.digest());
        case '/api/hq/board':
          if (!ownerOnly()) return;
          return json(res, 200, world.board);
        case '/api/hq/events':
          if (!ownerOnly()) return;
          return json(res, 200, world.hqEvents(q.get('severity') ?? '', q.get('limit') ?? '', q.get('acts') === '1'));
        case '/api/hq/knowledge': {
          if (!ownerOnly()) return;
          if (world.knowledgePin) return json(res, 200, world.knowledgePin);
          const live = world.knowledge.entries;
          const counts = new Map<string, number>();
          live.forEach(e => counts.set(e.topic, (counts.get(e.topic) ?? 0) + 1));
          const pending = live.filter(e => e.promoted_at && !e.landed_at);
          const oldest = pending.length ? Math.min(...pending.map(e => e.promoted_at!)) : 0;
          return json(res, 200, {
            // The index carries no bodies (a body is fetched per entry), as the real one.
            entries: [...live].reverse().map(({body: _body, ...row}) => row),
            topics: ['accounts', 'workflows', 'best-practices', 'pitfalls', 'corrections', 'environment'].map(name => ({
              name, count: counts.get(name) ?? 0, builtin: true,
            })),
            promotions: {pending: pending.length, oldest_sec: oldest ? Math.floor(Date.now() / 1000) - oldest : 0},
            candidates: {pending: 2, oldest_sec: 400},
          });
        }
        case '/api/hq/knowledge/entry': {
          if (!ownerOnly()) return;
          const id = q.get('id') ?? '';
          if (!id) return json(res, 400, {error: 'id required'});
          const e = world.knowledge.entries.find(x => x.id === id);
          if (!e) return json(res, 404, {error: 'no such entry'});
          return json(res, 200, e);
        }
        default:
          return json(res, 404, {error: 'not found'});
      }
    }

    if (req.method === 'POST' && path === '/api/upload') {
      // A multipart image or file from the composer. Recorded with its size, its type and
      // the raw multipart body (`body`), so a suite can look at what was sent; answered
      // with a path on the Mac as the real serve does, so the app can put it in the message
      // it sends next.
      const chunks: Buffer[] = [];
      for await (const c of req) chunks.push(c as Buffer);
      const body = Buffer.concat(chunks);
      const saved = `/Users/fake/.local/share/gtmux/uploads/upload-${world.writesTo('/api/upload').length + 1}.png`;
      world.record('/api/upload', {bytes: body.length, type: String(req.headers['content-type'] ?? '').split(';')[0], path: saved, body});
      return json(res, 200, {path: saved});
    }

    if (req.method === 'POST') {
      const body = await readBody(req);
      world.record(path, body);
      const rigged = world.failNext.get(path);
      if (rigged) {
        world.failNext.delete(path);
        return json(res, rigged.status, {error: rigged.error});
      }
      switch (path) {
        case '/api/sessions': {
          if (!ownerOnly()) return;
          const name = String(body.name ?? '').trim().replace(/[.:]/g, '-');
          const request = String(body.request_id ?? '');
          const existing = world.createdSessions.get(request);
          if (existing) return json(res, 200, existing);
          if (name && world.agents.some(a => a.session === name)) return json(res, 409, {code: 'name_exists'});
          const pane_id = `%${100 + world.createdSessions.size}`;
          const session = name || `work-${world.createdSessions.size + 1}`;
          const receipt = {session, pane_id, window: '0', pane: '0', loc: `${session}:0.0`};
          world.createdSessions.set(request, receipt);
          world.agents.push({pane_id, session, window: '0', pane: '0', agent: '', status: 'running'});
          world.screens.set(pane_id, 'New session ready\nmac ~ % ');
          bumpAgents();
          return json(res, 200, receipt);
        }
        case '/api/send': {
          const id = String(body.id ?? '');
          const a = world.agent(id);
          if (!id) return json(res, 400, {error: 'missing id'});
          // A guest types only where its link granted the keyboard — a SEPARATE list from
          // what it may look at (real serve: EnrolledDevice.MayInput).
          if (!mayReach('input', id)) return json(res, 403, {error: 'forbidden: pane not shared'});
          // The wording is the real serve's, not a paraphrase: the app classifies a
          // refusal by what the server SAYS (ui/sendFailure), so a fake that invents its
          // own sentences tests a classifier against strings no server sends.
          // Any pane tmux has takes input, a plain shell the radar does not list included.
          if (!world.hasPane(id)) return json(res, 400, {error: 'send failed: pane not found'});
          const key = body.key == null ? '' : String(body.key);
          const text = body.text == null ? '' : String(body.text);
          if (!key && !text) return json(res, 400, {error: 'nothing to send'});
          if (key && !KEYS.includes(key)) return json(res, 400, {error: 'send failed: key not allowed'});
          // The draft guard, as the core states it: a paste APPENDS, so delivering into
          // someone's half-written line would submit THEIR text with yours.
          if (text && world.drafts.get(id)) {
            return json(res, 400, {
              error: 'send failed: not sent: that pane has unsent text in its input box — clear it or send from the Mac',
            });
          }
          if (world.demoClient) {
            const result = await world.demoClient.sendResult(id, {text, key, enter: body.enter === true, send_id: typeof body.send_id === 'string' ? body.send_id : undefined});
            if (!result.ok) return json(res, result.status, {error: result.reason});
            await world.refreshDemo();
            bumpAgents();
            return json(res, 200, result.pane);
          }
          // Answering a numbered menu is what a real agent does with a lone digit: the
          // choice commits and the session stops waiting. Modelled here so a test can ask
          // the question that matters after the tap — did the needs-you mark clear —
          // rather than only whether the request was made.
          if (a && a.status === 'waiting' && /^[1-9]$/.test(text.trim())) {
            a.status = 'working';
            a.since = Math.floor(Date.now() / 1000);
            world.answered.set(id, text.trim());
            bumpAgents();
          }
          // A seeded shell's input line takes the keystroke, so what the pane shows next
          // is what the app's send did to it.
          world.shellInput(id, {text, key, enter: body.enter === true});
          return json(res, 200, {id, text: world.paneText(id) ?? ''});
        }
        case '/api/focus': {
          const id = q.get('id') ?? String(body.id ?? '');
          world.record('/api/focus', {id});
          if (!mayReach('view', id)) return json(res, 403, {error: 'forbidden: pane not shared'});
          if (!world.hasPane(id)) return json(res, 400, {error: 'no such pane'});
          return json(res, 200, {ok: true});
        }
        case '/api/hq/knowledge/act': {
          if (!ownerOnly()) return;
          const op = String(body.op ?? '');
          const id = String(body.id ?? '');
          const e = world.knowledge.entries.find(x => x.id === id);
          if (op !== 'land' && op !== 'retire') return json(res, 400, {error: 'unknown op (land|retire)'});
          if (!e) return json(res, 400, {error: `no live entry "${id}"`});
          if (op === 'land') {
            const ref = String(body.ref ?? '');
            if (!ref) return json(res, 400, {error: 'land needs a ref'});
            if (!e.promoted_at || e.landed_at) {
              return json(res, 400, {error: `${id} has no pending promotion to land (gtmux knowledge promotions)`});
            }
            e.landed_at = Math.floor(Date.now() / 1000);
            e.landed_ref = ref;
            return json(res, 200, {ok: true});
          }
          if (!String(body.why ?? '')) return json(res, 400, {error: 'retire needs a reason'});
          world.knowledge.entries = world.knowledge.entries.filter(x => x.id !== id);
          return json(res, 200, {ok: true});
        }
        case '/api/push/register':
        case '/api/push/activity':
          return json(res, 200, {ok: true});
        default:
          return json(res, 404, {error: 'not found'});
      }
    }
    return json(res, 405, {error: 'method not allowed'});
  }

  await new Promise<void>(resolve => server.listen(opts.port ?? 0, '127.0.0.1', resolve));
  const port = (server.address() as AddressInfo).port;
  return {
    url: `http://127.0.0.1:${port}`,
    port,
    token,
    world,
    bumpAgents,
    activeStreams: () => streams.size,
    dropStreams: () => {
      const n = streams.size;
      streams.forEach(r => r.destroy());
      streams.clear();
      return n;
    },
    close: () =>
      new Promise<void>(resolve => {
        world.demoClient?.dispose();
        server.closeAllConnections?.();
        server.close(() => resolve());
      }),
  };
}
