// Sample radar data for the DEMO mode — lets a reviewer (and a curious first-run
// user) see what gtmux does WITHOUT a Mac running `gtmux serve`. It's only ever shown
// behind an explicit "See a demo" tap on the pairing screen, clearly labelled as
// sample data, and never reaches a paired user. Covers every section so the status
// language + ordering (needs-you → working → idle → running → Elsewhere) is on display.

import {Agent, PaneRow, ReplyOption, TermTheme, toAgent} from '../api/types';
import {BoardStructured, DigestRow, HQBoard, HQEvent, KnowledgeEntry, KnowledgeIndex, TranscriptTurn} from '../api/client';

export const DEMO_DESKTOP_ID = 'demo-desktop-codex';
export const DEMO_HOME_ID = 'demo-codex-home';

// SGR helpers so the demo terminal shows the flagship COLOR mirror (not flat grey):
// the panes below carry real ANSI so NativeTerm/term.ts renders green ✓/+, red −,
// cyan filenames, dim notes — the same language a live capture-pane -e produces.
const G = '\x1b[32m'; // green  — pass / added / ✓
const R = '\x1b[31m'; // red    — removed / fail
const C = '\x1b[36m'; // cyan   — filenames / commands
const Y = '\x1b[33m'; // yellow — hashes / numbers
const D = '\x1b[90m'; // dim    — notes / box chrome
const B = '\x1b[1m'; // bold
const X = '\x1b[0m'; // reset

// Built relative to "now" so the "5m / 1h ago" labels stay realistic over time.
export function sampleAgents(): Agent[] {
  const now = Math.floor(Date.now() / 1000);
  const base = {window: '0', pane: '0', loc: '', activity: false, latest: false};
  const rows: Agent[] = [
    // The chief-of-staff joins the demo (F7③): a supervisor row renders the floating
    // HQDisc over the list (never a section row — theme.sections excludes it).
    {...base, pane_id: '%1', session: 'hq', loc: 'hq:0.0', agent: 'Claude Code',
      role: 'supervisor', status: 'working', task: 'api is waiting on you · rest normal',
      source: 'tmux', since: now - 3600},
    {...base, pane_id: '%7', session: 'api', loc: 'api:0.0', agent: 'Claude Code',
      status: 'waiting', task: 'permission to run tests', source: 'tmux', since: now - 240},
    {...base, pane_id: '%11', session: 'web', loc: 'web:0.0', agent: 'Claude Code',
      status: 'working', task: 'refactor auth middleware', source: 'tmux', since: now - 95},
    {...base, pane_id: '%8', session: 'worker', loc: 'worker:0.0', agent: 'Codex',
      status: 'idle', task: 'add retry backoff', source: 'tmux', latest: true, since: now - 720},
    {...base, pane_id: '%3', session: 'docs', loc: 'docs:0.0', agent: 'Gemini',
      status: 'idle', task: 'draft the API reference', source: 'tmux', since: now - 5400},
    {...base, pane_id: '%9', session: 'app', loc: 'app:0.0', agent: 'Antigravity',
      status: 'idle', task: 'wire up the dashboard', source: 'tmux', since: now - 130,
      bg: true, bg_count: 1, bg_text: 'npm run dev'},
    {...base, pane_id: '%5', session: 'infra', loc: 'infra:0.0', agent: 'Claude Code',
      status: 'running', task: '', source: 'tmux', since: now - 40},
    {...base, pane_id: '', session: '', agent: 'Codex', status: 'idle', task: 'Review the dashboard layout',
      source: 'native', project: 'dashboard', session_id: DEMO_DESKTOP_ID, home_id: DEMO_HOME_ID,
      creation_client: 'chatgpt_desktop', current_client: 'unconfirmed', client: 'chatgpt_desktop',
      can_read_conversation: true, adoptable: false,
      follow: {hq: false, notify: false, knowledge: false, revision: 1}},
  ];
  return rows.map(toAgent);
}

// ── Demo tour canned data (keyed by pane_id from sampleAgents) ───────────────
// Believable, generic dev content — no real names/paths/projects. Feeds the fake
// demo client so DetailView renders the real terminal + chat with no server.

const secAgo = (n: number) => new Date(Date.now() - n * 1000).toISOString();

// Per-pane terminal screen (what NativeTerm shows), WITH real ANSI color. The hero
// (%7) shows a permission prompt with the 1/2/3 choices the ApprovalCard picks up.
const PANE_TEXT: Record<string, string> = {
  // The PLAIN panes the All-panes browser lists. A plain pane opened from the browser
  // used to fall through to "(no live screen)", which reads as a dead end in the one
  // tour App Review sees. These are ordinary terminal screens — no agent, no status.
  '%12': `${D}~/src/api${X}\n$ git status --short\n M internal/auth/verify.go\n M internal/auth/verify_test.go\n$ ${X}`,
  '%13':
    `${D}~/src/api — npm run dev${X}\n\n` +
    `  ${G}ready${X} - started server on 0.0.0.0:3000\n` +
    `  ${D}event${X} - compiled successfully in 412 ms\n` +
    `  ${D}event${X} - hot reload: internal/auth/verify.go\n`,
  '%14':
    `${D}~/src/web — vim src/routes/session.ts${X}\n\n` +
    `  1 import {verifyToken} from '../auth';\n` +
    `  2\n` +
    `  3 export async function handler(req, res) {\n` +
    `  4   const claims = await verifyToken(req);\n` +
    `  5   if (!claims) return res.status(401).end();\n` +
    `${D}~${X}\n${D}~${X}\n`,
  '%15':
    `${D}~/src/infra — tail -f deploy.log${X}\n\n` +
    `  12:04:11  build   ok    (38s)\n` +
    `  12:04:52  push    ok    registry.internal/api:sha-4f2c1a\n` +
    `  12:05:03  deploy  ok    3/3 healthy\n`,
  '%1':
    `${B}gtmux HQ${X} ${D}— chief of staff${X}\n\n` +
    `${C}⟣${X} fleet: 6 sessions · ${R}1 waiting${X} (api: run tests?) · rest normal\n` +
    `${C}⟣${X} api is blocked on a permission — worth a look; web is mid-refactor.\n` +
    `${C}⟣${X} nothing else needs you.\n`,
  '%7':
    `${D}refactor auth middleware${X}\n\n` +
    `● Split ${C}verifyToken()${X} out of the request handler and added a\n` +
    `  table-driven test (${C}auth_test.go${X}, 6 cases).\n\n` +
    "● I'd like to run the test suite to verify the refactor.\n\n" +
    '  Run tests?\n\n' +
    `${G}❯ 1. Yes${X}\n` +
    "  2. Yes, and don't ask again this session\n" +
    '  3. No, tell me what to change\n',
  '%11':
    `${D}refactor auth middleware${X}\n\n` +
    `● Reading ${C}internal/auth/middleware.go${X} …\n` +
    `● Extracting the token check into ${C}verifyToken()${X}\n` +
    `  ${G}✓${X} ${C}handler.go${X}          ${R}(-18)${X}\n` +
    `  ${G}✓${X} ${C}verify.go${X}           ${G}(+31)${X}\n` +
    '● Wiring the new verifier into the router …\n',
  '%8':
    `${D}add retry backoff${X}\n\n` +
    '● Added exponential backoff to the HTTP client (base 200ms, ×2,\n' +
    '  cap 5s, full jitter). Tests pass.\n\n' +
    `  ${G}✓${X} ${C}client.go${X}           ${G}(+24)${X}\n` +
    `  ${G}✓${X} ${C}client_test.go${X}      ${G}(+40)${X}\n\n` +
    '  Done. Anything else on the worker?\n',
  '%3':
    `${D}draft the API reference${X}\n\n` +
    '● Drafted the reference for the /v1 endpoints (auth, sessions,\n' +
    '  events). Left TODOs where the request examples go.\n',
  '%9':
    `${D}wire up the dashboard${X}\n\n` +
    `${G}$${X} npm run dev  ${D}(background)${X}\n` +
    `  ${G}▲ ready${X} on ${C}http://localhost:3000${X}\n` +
    `● Wired the metrics cards to the ${C}/api/stats${X} hook.\n`,
  '%5':
    `${D}infra${X}\n\n` +
    `${G}$${X} terraform apply\n` +
    `Plan: ${G}3 to add${X}, ${Y}1 to change${X}, 0 to destroy.\n` +
    `${C}ecs_service.api${X}: Modifying… ${D}[10s elapsed]${X}\n`,
};
export function demoPaneText(paneId: string): string {
  return PANE_TEXT[paneId] ?? '(no live screen for this demo session)\n';
}

// A believable dark terminal theme (macOS Terminal "Pro"-like) so the demo mirror —
// and the App Store screenshots taken from it — show the flagship colored terminal,
// not a default palette. Mirrors the shape of GET /api/theme.
export function demoTheme(): TermTheme {
  return {
    source: 'demo',
    background: '#1C1C1F',
    foreground: '#D6D6DA',
    cursor: '#89B4FA',
    palette: [
      '#1C1C1F', '#EF4444', '#22C55E', '#EAB308',
      '#06B6D4', '#C084FC', '#2DD4BF', '#D6D6DA',
      '#6B7079', '#F87171', '#4ADE80', '#FACC15',
      '#38BDF8', '#D8B4FE', '#5EEAD4', '#FFFFFF',
    ],
    fontFamily: 'Menlo',
    fontSize: 12,
  };
}

// Per-pane chat transcript (what ChatView shows).
const TRANSCRIPT: Record<string, TranscriptTurn[]> = {
  // The HQ command console's preset exchange (F7③) — one believable turn showing
  // what the chief of staff is FOR: a status question answered with judgment.
  '%1': [
    {
      prompt: 'status?',
      response:
        '6 sessions. **api** is waiting on a permission (run tests), and that one is worth your tap. web is mid-refactor (auth middleware), worker just finished retry backoff, the rest are quiet. Nothing else needs you.',
      time: secAgo(600),
    },
  ],
  '%7': [
    {
      prompt: 'Refactor the auth middleware to use the new token verifier.',
      response:
        'Done — I split `verifyToken()` out of the request handler and added a table-driven test (6 cases). Mind if I run the suite to confirm nothing broke?',
      time: secAgo(240),
    },
  ],
  '%11': [{prompt: 'Refactor the auth middleware to use the new token verifier.', response: 'On it — reading `internal/auth/middleware.go` and extracting the token check now.', time: secAgo(95)}],
  '%8': [{prompt: 'Add retry with backoff to the HTTP client.', agent: 'Codex',
    response: 'I’ll check retry handling first.\n\nAdded exponential backoff (base 200ms, ×2, cap 5s, full jitter) plus tests. All green.',
    segments: [
      {text: 'I’ll check retry handling first.', steps: [{kind: 'tool', title: 'exec_command', detail: 'go test ./internal/client'}]},
      {text: 'Added exponential backoff (base 200ms, ×2, cap 5s, full jitter) plus tests. All green.'},
    ], time: secAgo(720)}],
  '%3': [{prompt: 'Draft the API reference for the /v1 endpoints.', response: 'Drafted auth, sessions, and events. Left TODOs where the request examples go.', time: secAgo(5400)}],
  // %9 / %5 filled so exploring any row lands on real content, not an empty chat.
  '%9': [{prompt: 'Wire the dashboard cards up to the stats API.', response: 'Wired the metrics cards to the `/api/stats` hook; `npm run dev` is up on :3000 so you can see them live. Want the charts on the same hook?', time: secAgo(130)}],
  '%5': [{prompt: 'Apply the infra plan for the API service.', response: 'Running `terraform apply` — plan is 3 to add, 1 to change, 0 to destroy. The ECS service is modifying now; I’ll report when it settles.', time: secAgo(40)}],
  [DEMO_DESKTOP_ID]: [{prompt: 'Review the dashboard layout on phone and iPad.', agent: 'Codex',
    response: 'The compact layout keeps the radar above the session. On iPad, the sidebar stays visible beside the conversation. Both use the same controls.',
    time: secAgo(300)}],
};
export function demoTranscript(paneId: string): TranscriptTurn[] {
  const age: Record<string, number> = {'%1': 600, '%7': 240, '%11': 95, '%8': 720, '%3': 5400, '%9': 130, '%5': 40, [DEMO_DESKTOP_ID]: 300};
  return (TRANSCRIPT[paneId] ?? []).map(t => ({...t, time: secAgo(age[paneId] ?? 0)}));
}

// The hero pane (%7) is waiting on a 1/2/3 permission choice.
export function demoOptions(paneId: string): ReplyOption[] {
  if (paneId !== '%7') return [];
  return [
    {n: 1, label: 'Yes'},
    {n: 2, label: "Yes, and don't ask again this session"},
    {n: 3, label: 'No, tell me what to change'},
  ];
}

// The HQ fleet board's canned digest (F7③) — derived from the CURRENT agent rows
// so the status arc (waiting→working→idle) shows up on the board too. tok/ctx give
// each row believable telemetry meta (`62% · 5.1k`), the chief-of-staff's edge.
const DIGEST_EXTRAS: Record<string, Partial<DigestRow>> = {
  '%7': {goal: 'refactor auth middleware', last: 'split verifyToken() + tests', ask: 'run the test suite?', tok: 5100, ctx: 0.62},
  '%11': {goal: 'refactor auth middleware', last: 'extracting the token check', tok: 3800, ctx: 0.44},
  '%8': {goal: 'add retry backoff', last: 'backoff + jitter landed, tests green', tok: 6200, ctx: 0.51},
  '%3': {goal: 'draft the API reference', last: 'v1 endpoints drafted, TODO examples', tok: 2400, ctx: 0.19},
  '%9': {goal: 'wire up the dashboard', last: 'metrics cards on /api/stats', bg: 'npm run dev', tok: 3100, ctx: 0.28},
  '%5': {last: 'terraform apply in flight', tok: 1400, ctx: 0.12},
};
export function demoDigest(agents: Agent[]): DigestRow[] {
  return agents
    .filter(a => a.source !== 'native')
    .map(a => ({
      pane_id: a.pane_id,
      loc: a.loc,
      agent: a.agent,
      source: a.source,
      status: a.status,
      role: a.role,
      goal: a.task || undefined,
      since: a.since,
      ...(a.status === 'waiting' ? DIGEST_EXTRAS[a.pane_id] : {...DIGEST_EXTRAS[a.pane_id], ask: undefined}),
    }));
}

// A believable git diff for the "Diff" control. Covers the two auth panes AND an
// idle worker row (%8) so "tap any row → Diff" isn't a placeholder dead-end.
export function demoDiff(paneId: string): string {
  if (paneId === '%7' || paneId === '%11')
    return (
      'diff --git a/internal/auth/handler.go b/internal/auth/handler.go\n' +
      '@@ -12,7 +12,7 @@ func Handler(next http.Handler) http.Handler {\n' +
      '-      if r.Header.Get("Authorization") == "" {\n' +
      '-              http.Error(w, "unauthorized", 401)\n' +
      '+      if !verifyToken(r) {\n' +
      '+              http.Error(w, "unauthorized", http.StatusUnauthorized)\n' +
      '       }\n' +
      'diff --git a/internal/auth/verify.go b/internal/auth/verify.go\n' +
      '@@ -0,0 +1,18 @@\n' +
      '+func verifyToken(r *http.Request) bool {\n' +
      '+      // …token check, table-driven + tested\n' +
      '+}\n'
    );
  if (paneId === '%8')
    return (
      'diff --git a/client.go b/client.go\n' +
      '@@ -20,6 +20,14 @@ func (c *Client) do(req *http.Request) (*http.Response, error) {\n' +
      '+      for attempt := 0; ; attempt++ {\n' +
      '+              resp, err := c.h.Do(req)\n' +
      '+              if err == nil || attempt >= c.maxRetries {\n' +
      '+                      return resp, err\n' +
      '+              }\n' +
      '+              time.Sleep(backoff(attempt)) // 200ms ×2, cap 5s, full jitter\n' +
      '+      }\n'
    );
  return '(no changes in this demo session)';
}

// A canned reply to whatever the user types in a WORKER pane — generic + believable,
// ending on a needs-you beat that motivates pairing.
export function demoReply(lang: 'en' | 'zh'): string {
  return lang === 'zh'
    ? '收到。这是演示，回复是预设的。连上你自己的 Mac（点下方的「配对你的 Mac」），这句话就会真的发进终端，agent 会当场回你。'
    : 'Got it. This is the demo, so the reply is canned. Pair your own Mac with the button below and this goes into the real terminal, where the agent answers you.';
}

// The HQ command console (%1) keeps the chief-of-staff VOICE for typed questions and
// the quick chips (brief / who's waiting / your call), instead of the flat worker
// reply — so exploring the supervisor doesn't break character. Still ends on pair.
export function demoHQReply(lang: 'en' | 'zh', text: string, agents = sampleAgents()): string {
  const t = text.toLowerCase();
  const zh = lang === 'zh';
  const tail = zh
    ? '（演示里的回答是预设的。配对你的 Mac，判断就是实时的。）'
    : '(Canned answer in the demo. Pair your Mac for a live one.)';
  if (!agents.some(a => a.status === 'waiting' && a.role !== 'supervisor')) {
    const testing = agents.find(a => a.pane_id === '%7')?.status === 'working';
    return (zh
      ? `没有会话需要你处理。${testing ? 'api 正在运行测试。' : 'api 的权限请求已处理。'}web 仍在重构。`
      : `No session needs your reply. ${testing ? 'api is running its tests.' : 'api’s permission request is resolved.'} web is still refactoring.`) + '\n\n' + tail;
  }
  if (/who|wait|等|谁/.test(t)) {
    return (zh
      ? '此刻只有 **api** 在等你。它想跑测试来验证 auth 重构，风险很低，你点一下 1 就行。其余 5 个都正常。'
      : 'Only **api** is waiting on you. It wants to run tests to verify the auth refactor. Low risk, and a tap on 1 clears it. The other 5 are fine.') + '\n\n' + tail;
  }
  if (/call|decide|拍板|你看|建议/.test(t)) {
    return (zh
      ? '我的判断：放 api 跑测试（可逆、低风险、在讨论过的范围里）。worker 的 backoff 已完成，可以合。web 还在重构，先别打断它。'
      : 'My call: let api run its tests (reversible, low risk, in scope). worker’s backoff is done and mergeable. web is mid-refactor, so leave it alone for now.') + '\n\n' + tail;
  }
  // brief / 简报 / status / default
  return (zh
    ? '**简报**：6 个会话。api 在等你拍板（跑测试）；web 正在重构 auth；worker 刚完成 retry backoff；docs、app、infra 都平稳。只有 api 需要你。'
    : '**Brief**: 6 sessions. api is waiting on your call (run tests); web is refactoring auth; worker just finished retry backoff; docs/app/infra are steady. Only api needs you.') + '\n\n' + tail;
}

// The supervisor's canned situation board + event ledger (hq-command-page). The HQ
// page's three zones are exactly the parts the radar can't show, so Demo must fill
// them — an empty assessment and an empty feed would demo the page as blank, which
// is the failure this design replaced.
export function demoBoard(zh: boolean, agents = sampleAgents()): HQBoard {
  const now = Math.floor(Date.now() / 1000);
  const hero = agents.find(a => a.pane_id === '%7');
  const waiting = !hero || hero.status === 'waiting';
  const updatedAt = waiting ? now - 420 : (hero?.since ?? now - 60);
  const ageSec = Math.max(0, now - updatedAt);

  const heroHeadline = waiting
    ? (zh ? '已拆分 verifyToken() 并补全单测，等你批准运行测试套件' : 'Split verifyToken() and added tests; awaiting approval to run test suite')
    : hero.status === 'working'
      ? (zh ? '正在运行 auth 测试套件，暂时无需介入' : 'Running the auth test suite; no action needed')
      : hero.task.includes('verified')
        ? (zh ? '6 项测试全部通过，可准备提交 PR' : 'All 6 tests passed; ready to open a PR')
        : (zh ? '测试未运行，等待新的指示' : 'Tests were not run; awaiting next instruction');

  const text = waiting
    ? (zh
      ? `# gtmux HQ 态势板

## ① 现状 — 在跑的 pane
| pane | loc | 在做什么 | 状态 | 等你定 |
|---|---|---|---|---|
| %7 | api:0.0 | auth 中间件重构 | 正卡在运行测试授权 | 批准运行测试套件 |
| %11 | web:0.0 | 前端 token 校验抽取 | 工作中，无阻塞 | |
| %1 | hq:0.0 | 舰队中控 | 运行平稳 | |
| %8 | worker:0.0 | HTTP client 重试退避 | 已落地，测试全绿 | |
| %3 | docs:0.0 | API v1 参考文档 | 已起草，待补示例 | |
| %9 | app:0.0 | Dashboard 指标卡 | 已接 /api/stats（后台 dev server 运行中） | |

### 还等你定的
**一句话就能定的**
1. **批准 api（%7）运行 auth 测试套件** —— 我建议批准：改动只碰这一个包，测试失败也只是回到当前状态。

## ② 交接记录
### 2026-12-09 今日进展
- **14:20** \`%8\` worker 的 retry backoff 已落地，单测全部通过。
- **13:45** \`%7\` api 与 \`%11\` web 启动 auth 中间件并行重构。

### 2026-12-08 昨日归档
- **18:10** \`%3\` docs 起草完成 /v1 端点文档骨架。

## ③ 常备边界
- **并发编辑保护**：api 与 web 同碰 auth 包时，若需改同一文件先暂停 web，避免互相覆盖。
`
      : `# gtmux HQ situation board

## ① Current focus — live panes
| pane | loc | Doing | State | Your call |
|---|---|---|---|---|
| %7 | api:0.0 | Auth middleware refactor | blocked on permission to run test suite | Approve test run |
| %11 | web:0.0 | Frontend token check extraction | Working, not blocked | |
| %1 | hq:0.0 | Fleet supervisor | Monitoring normally | |
| %8 | worker:0.0 | HTTP client retry backoff | Landed, all tests green | |
| %3 | docs:0.0 | API v1 reference draft | Drafted endpoints, examples TODO | |
| %9 | app:0.0 | Dashboard metrics cards | Wired to /api/stats (dev server running) | |

### Still waiting on you
**One-line call**
1. **Approve api (%7) to run the auth test suite** — I recommend approving: the change is isolated to one package, and a failure simply returns to the current state.

## ② Handoff log
### 2026-12-09 Today
- **14:20** \`%8\` worker landed retry backoff with jitter; unit tests green.
- **13:45** \`%7\` api and \`%11\` web started parallel auth middleware refactor.

### 2026-12-08 Earlier
- **18:10** \`%3\` docs drafted /v1 endpoint reference skeleton.

## ③ Standing context
- **Concurrent edits**: api and web both touch the auth package. Pause web first if both need the same file.
`)
    : (zh
      ? `# gtmux HQ 态势板\n\n## 当前进展\n- ${heroHeadline}\n- web 仍在重构。worker 的重试机制已完成。`
      : `# gtmux HQ situation board\n\n## Progress\n- ${heroHeadline}\n- web is still refactoring. worker’s retry backoff is complete.`);

  const structured: BoardStructured = {
    version: 1,
    freshness: {
      updated_at: updatedAt,
      age_sec: ageSec,
      stale: false,
      bytes: text.length,
      lines: text.split('\n').length,
      oversize: false,
    },
    fleet: {
      total_live: 6,
      waiting: waiting ? 1 : 0,
      working: waiting ? 1 : hero?.status === 'working' ? 2 : 1,
      errored: 0,
      idle: waiting ? 3 : hero?.status === 'idle' ? 4 : 3,
      shell: 1,
      tracked_panes: 6,
      decisions: waiting ? 1 : 0,
      open_proposals: 0,
      active_matters: 3,
      resource_tier: 'normal',
      resource_summary: zh ? '机器资源正常' : 'Healthy',
      hq_verdict: waiting ? 'needs_you' : 'working',
      drift_untracked: 0,
      drift_gone: 0,
    },
    decisions: waiting
      ? [
          {
            id: 'demo-dec-1',
            number: 1,
            group: zh ? '一句话就能定的' : 'One-line call',
            headline: zh
              ? '批准 api（%7）运行 auth 测试套件'
              : 'Approve api (%7) to run the auth test suite',
            detail: zh
              ? '改动只碰 internal/auth 一个包，6 项表驱动测试已写好；我建议批准运行。'
              : 'Isolated to internal/auth with 6 table-driven tests ready. I recommend approving.',
            has_suggestion: true,
            matter_id: 'verify-tests',
          },
        ]
      : [],
    panes: [
      {
        id: 'demo-pane-7',
        pane_id: '%7',
        loc: 'api:0.0',
        doing: zh ? 'auth 中间件重构' : 'Auth middleware refactor',
        dispatched_by: zh ? '用户直派' : 'Direct',
        state: heroHeadline,
        headline: heroHeadline,
        your_call: waiting ? (zh ? '是否批准运行测试套件？' : 'Approve running the test suite?') : undefined,
        live_present: true,
        live_status: waiting ? 'waiting' : hero?.status ?? 'idle',
        live_agent: 'Claude Code',
        live_since_sec: 240,
        category: waiting ? 'attention' : hero?.status === 'working' ? 'active' : 'idle',
      },
      {
        id: 'demo-pane-11',
        pane_id: '%11',
        loc: 'web:0.0',
        doing: zh ? '前端 token 校验抽取' : 'Frontend token check extraction',
        dispatched_by: 'HQ',
        state: zh ? '正在把 verifyToken 接到路由中间件，无阻塞' : 'Wiring verifyToken into router middleware, not blocked',
        headline: zh ? '正在把 verifyToken 接到路由中间件' : 'Wiring verifyToken into router middleware',
        live_present: true,
        live_status: 'working',
        live_agent: 'Claude Code',
        live_since_sec: 95,
        category: 'active',
      },
      {
        id: 'demo-pane-1',
        pane_id: '%1',
        loc: 'hq:0.0',
        doing: zh ? 'HQ 总览协调' : 'HQ coordination',
        state: zh ? '实时巡检 6 个在线会话' : 'Monitoring 6 live sessions',
        headline: zh ? '实时巡检 6 个在线会话' : 'Monitoring 6 live sessions',
        live_present: true,
        live_status: 'working',
        live_agent: 'Claude Code',
        live_role: 'supervisor',
        live_since_sec: 3600,
        category: 'supervisor',
      },
      {
        id: 'demo-pane-8',
        pane_id: '%8',
        loc: 'worker:0.0',
        doing: zh ? 'HTTP client 重试退避' : 'HTTP client retry backoff',
        dispatched_by: 'HQ',
        state: zh ? '指数退避 + jitter 已落地，单测全部通过' : 'Exponential backoff + jitter landed, all tests green',
        headline: zh ? '重试退避已落地，测试全绿' : 'Retry backoff landed, tests green',
        live_present: true,
        live_status: 'idle',
        live_agent: 'Codex',
        live_since_sec: 720,
        category: 'idle',
      },
      {
        id: 'demo-pane-3',
        pane_id: '%3',
        loc: 'docs:0.0',
        doing: zh ? 'API v1 参考文档' : 'API v1 reference draft',
        state: zh ? '已起草 /v1 端点文档，待补请求示例' : 'Drafted /v1 endpoints, request examples TODO',
        headline: zh ? '已起草 /v1 端点文档' : 'Drafted /v1 endpoints',
        live_present: true,
        live_status: 'idle',
        live_agent: 'Gemini',
        live_since_sec: 5400,
        category: 'idle',
      },
      {
        id: 'demo-pane-9',
        pane_id: '%9',
        loc: 'app:0.0',
        doing: zh ? 'Dashboard 指标卡' : 'Dashboard metrics cards',
        state: zh ? '已接 /api/stats，后台 npm run dev 运行中' : 'Wired to /api/stats; npm run dev running in background',
        headline: zh ? '指标卡已接 /api/stats' : 'Metrics cards wired to /api/stats',
        live_present: true,
        live_status: 'idle',
        live_agent: 'Antigravity',
        live_since_sec: 130,
        category: 'idle',
      },
      {
        id: 'demo-pane-5',
        pane_id: '%5',
        loc: 'infra:0.0',
        doing: zh ? '基础设施终端' : 'Infra shell',
        state: zh ? 'terraform apply 执行中' : 'terraform apply in flight',
        headline: zh ? 'terraform apply 执行中' : 'terraform apply in flight',
        live_present: true,
        live_status: 'running',
        live_agent: 'Claude Code',
        live_since_sec: 40,
        category: 'shell',
      },
    ],
    reaped: [
      {
        id: 'demo-reaped-4',
        pane_id: '%4',
        loc: 'helper:0.0',
        doing: zh ? '清理旧日志索引' : 'Log index cleanup helper',
        state: zh ? '已完成并回收' : 'Completed and reclaimed',
        headline: zh ? '已完成并回收' : 'Completed and reclaimed',
        live_present: false,
        category: 'reaped',
        is_reaped: true,
      },
    ],
    handoffs: [
      {
        id: 'demo-handoff-today',
        date: '2026-12-09',
        title: zh ? '2026-12-09 今日进展' : '2026-12-09 Today',
        entries: [
          {
            id: 'demo-h-1',
            time: '14:20',
            headline: zh ? 'worker 的 retry backoff 落地并测试全绿' : 'worker landed retry backoff with full jitter',
            body: zh
              ? '为 HTTP client 补齐 200ms 起步、5s 封顶的指数退避与随机抖动，`client_test.go` 全部通过。'
              : 'Added exponential backoff (200ms base, 5s cap, full jitter) to the HTTP client; client_test.go is all green.',
            panes: ['%8'],
          },
          {
            id: 'demo-h-2',
            time: '13:45',
            headline: zh ? '启动 api 与 web 的 auth 中间件并行重构' : 'Started parallel auth middleware refactor across api and web',
            body: zh
              ? '拆分 verifyToken() 到独立文件，前端同步抽取 token 校验，避免改动耦合。'
              : 'Split verifyToken() into a dedicated module while web extracts its matching token verifier.',
            panes: ['%7', '%11'],
          },
        ],
      },
      {
        id: 'demo-handoff-earlier',
        date: '2026-12-08',
        title: zh ? '2026-12-08 昨日归档' : '2026-12-08 Earlier',
        entries: [
          {
            id: 'demo-h-3',
            time: '18:10',
            headline: zh ? '完成 /v1 端点文档骨架起草' : 'Drafted /v1 endpoint reference skeleton',
            body: zh ? '覆盖 auth、sessions、events 三个主路由，剩余示例等待联调后补齐。' : 'Covered auth, sessions, and events routes; request examples pending integration.',
            panes: ['%3'],
          },
        ],
      },
    ],
    standing: [
      {
        id: 'demo-standing-1',
        label: zh ? '并发编辑保护' : 'Concurrent edit guard',
        body: zh
          ? 'api 与 web 同时涉及 auth 包：若两边都要修改同一文件，先暂停 web 避免互相覆盖。'
          : 'api and web both touch the auth package. Pause web first whenever both need the same file.',
      },
    ],
  };

  return {exists: true, updated_at: updatedAt, text, structured};
}

// The canned ledger, newest first — the same tiers the real one carries.
export function demoEvents(agents: Agent[]): HQEvent[] {
  const now = Math.floor(Date.now() / 1000);
  const waiting = agents.find(a => a.pane_id === '%7');
  const rows: HQEvent[] = [
    {ts: now - 60, seq: 108, event: 'Stop', state: 'idle', loc: 'worker:0.0', session: 'worker',
      agent: 'Codex', class: 'report', summary: 'backoff + jitter landed, tests green', severity: 'notable'},
    {ts: now - 240, seq: 107, event: 'Waiting', state: 'waiting', loc: 'api:0.0', session: 'api',
      agent: 'Claude Code', kind: 'permission', summary: 'run the test suite?', severity: 'important'},
    {ts: now - 300, seq: 106, event: 'UserPromptSubmit', state: 'working', loc: 'web:0.0', session: 'web',
      agent: 'Claude Code', origin: 'instruction', summary: 'extract the token check too', severity: 'notable'},
    {ts: now - 900, seq: 104, event: 'SessionStart', state: 'running', loc: 'infra:0.0', session: 'infra',
      agent: 'Claude Code', severity: 'notable'},
  ];
  // Once the hero pane is answered it is no longer waiting; drop the stale escalation
  // so the feed never contradicts the radar.
  const fleet = waiting?.status === 'waiting' ? rows : rows.filter(r => r.seq !== 107);
  return [...fleet, ...demoActs(now)].sort((a, b) => b.ts - a.ts);
}

/**
 * What the SUPERVISOR did — the `gtmux:audit:*` trail the HQ page's own tab reads.
 *
 * The demo had none, so the one screen that answers "what has my supervisor been doing"
 * showed its empty state to anyone taking the tour, including App Review (2026-09-10).
 * That is the page's whole argument: a chief of staff that does not show its work is a
 * dashboard.
 *
 * The timestamps are spread across the day ON PURPOSE. The feed groups acts that happened
 * together and names the quiet between the groups, so a demo where everything happened in
 * the last ten minutes would render as one undifferentiated run and show none of it.
 *
 * Every act here is one the feed actually RENDERS: wake deliveries are plumbing and are
 * filtered out by design (1532 a week against 39 real acts), so seeding one would be a row
 * nobody ever sees.
 */
function demoActs(now: number): HQEvent[] {
  const m = (mins: number) => now - mins * 60;
  const act = (mins: number, seq: number, event: string, summary: string, loc = ''): HQEvent =>
    ({ts: m(mins), seq, event, summary, loc, severity: 'routine'} as HQEvent);
  return [
    // A burst around a dispatch, twenty minutes ago.
    act(18, 203, 'gtmux:audit:send', 'asked worker to add backoff + jitter', 'worker:0.0'),
    act(19, 202, 'gtmux:audit:rotate', 'requested an HQ rotation after saving its handoff', 'hq:0.0'),
    act(24, 201, 'gtmux:audit:knowledge', 'wrote down: a retry without jitter is a thundering herd'),
    // Then a quiet stretch, and an earlier burst before it.
    act(96, 198, 'gtmux:audit:reap', 'reclaimed a finished helper session'),
    act(101, 197, 'gtmux:audit:send', 'asked web to extract the token check too', 'web:0.0'),
    // And the start of the day.
    act(392, 190, 'gtmux:self-check', 'audited its own board against the fleet'),
    act(405, 189, 'gtmux:audit:hq-session', 'rotated its own session before it went stale'),
  ];
}

// The composer's "history" (输入历史) in Demo mode. The global input-history store holds
// the REAL messages you typed against your real Mac — showing them inside Demo both leaks
// them and breaks the demo's own rule (永不混入真实). So Demo seeds a canned list instead,
// and never persists what you type in Demo back to the real store.
export function demoInputHistory(zh: boolean): string[] {
  return zh
    ? ['继续', '把测试跑一遍', '这里为什么要加锁？', '提交并推送', '回滚上一次改动']
    : ['continue', 'run the tests', 'why the lock here?', 'commit & push', 'revert the last change'];
}

// demoPanes — every tmux pane the fake Mac has, the superset the All-panes browser
// reads (GET /api/panes). The demo used to have none, so the browser was simply absent
// from the tour App Review sees — and reaching any pane, not just the agent ones, is a
// whole pillar of the product.
//
// It is DERIVED from sampleAgents so the two can never disagree: every agent row appears
// as its own pane, plus the plain neighbours a real session actually has (a shell, a dev
// server, a log tail). Sessions match the agents' sessions, so the browser groups the way
// the radar does.
export function demoPanes(fleet = sampleAgents()): PaneRow[] {
  const agents = fleet.filter(a => a.source !== 'native');
  const rows: PaneRow[] = agents.map(a => ({
    pane_id: a.pane_id,
    loc: a.loc || `${a.session}:0.0`,
    session: a.session,
    window: '0',
    pane: '0',
    cwd: `~/src/${a.session}`,
    command: 'node',
    title: a.task,
    active: a.pane_id === '%7',
    tier: 'agent',
    agent: a.agent,
    role: a.role,
    project: a.session,
    branch: a.session === 'api' ? 'feat/auth-refactor' : 'main',
  }));
  // Plain panes: the neighbours an agent session really has. They carry no agent and no
  // status — waiting/working/idle are agent concepts (DESIGN §3).
  const plain: Array<[string, string, string, string]> = [
    ['%12', 'api', 'zsh', '~/src/api'],
    ['%13', 'api', 'npm run dev', '~/src/api'],
    ['%14', 'web', 'vim', '~/src/web'],
    ['%15', 'infra', 'tail -f deploy.log', '~/src/infra'],
  ];
  plain.forEach(([id, session, command, cwd], i) => {
    rows.push({
      pane_id: id,
      loc: `${session}:0.${i + 1}`,
      session,
      window: '0',
      pane: String(i + 1),
      cwd,
      command,
      tier: 'plain',
      project: session,
      branch: session === 'api' ? 'feat/auth-refactor' : 'main',
    });
  });
  // Grouped by session in first-seen order, the way the browser lists them.
  const order: string[] = [];
  const by = new Map<string, PaneRow[]>();
  for (const r of rows) {
    if (!by.has(r.session)) { by.set(r.session, []); order.push(r.session); }
    by.get(r.session)!.push(r);
  }
  return order.flatMap(s => by.get(s)!);
}

// The supervisor's knowledge base, for the tour.
//
// Without this the KB section of the HQ page was EMPTY in the demo — the demo client
// simply had no `hqKnowledge`, the call threw, and the screen's `.catch(() => {})` turned
// that into a blank panel. Everything gtmux says about a supervisor that learns was
// therefore invisible to anyone evaluating the app, App Review included.
export function demoKnowledge(zh: boolean): KnowledgeIndex {
  const now = Math.floor(Date.now() / 1000);
  const e = (
    id: string,
    topic: string,
    title: string,
    ageH: number,
    over: Partial<KnowledgeEntry> = {},
  ): KnowledgeEntry => ({id, topic, title, at: now - ageH * 3600, ...over});
  return {
    topics: [
      {name: 'corrections', count: 2, builtin: true,
        desc: zh ? '司令纠正过的判断' : 'judgements the commander corrected'},
      {name: 'fleet', count: 2, desc: zh ? '这支队伍怎么运转' : 'how this fleet behaves'},
      {name: 'ops', count: 1, desc: zh ? '发版与装机' : 'releasing and installing'},
    ],
    entries: [
      e('k1', 'corrections', zh ? '说「跑通了」的时候要贴上命令输出' : 'say "it works" with the command output pasted in', 3, {
        pane: '%7', task: zh ? '接入付款回调' : 'wire the payment callback',
        kind: 'judgment', provenance: 'correction', hits: 2,
      }),
      e('k2', 'corrections', zh ? '按用户授权范围安装，避免重复确认' : 'Install within the user’s authorization without repeated confirmation', 26, {
        promoted_at: now - 20 * 3600,
        promote_why: zh ? '这条已经纠正过两次' : 'corrected twice now',
        kind: 'judgment', provenance: 'correction', hits: 3, audience: 'machine',
      }),
      e('k3', 'fleet', zh ? '测试偶发失败时保留首次失败日志' : 'Keep the first failure log when a test is flaky', 50, {
        kind: 'pitfalls', provenance: 'mined', hits: 4,
      }),
      e('k4', 'ops', zh ? '优先无线安装，无法连接时提供 Safari 安装链接' : 'Try wireless installation first, then offer a Safari install link', 96, {
        landed_at: now - 90 * 3600, landed_ref: 'AGENTS.md#install', kind: 'howto', provenance: 'self',
      }),
      e('k5', 'fleet', zh ? '往正在跑的会话派活，应该默认拒绝' : 'a send into a busy pane should be refused by default', 30, {
        // Written in the demo's language with the other half present (kb-bilingual):
        // flip the app's language and this one switches, k4 shows its tag.
        lang: zh ? 'zh' : 'en', alt_lang: zh ? 'en' : 'zh',
        alt_title: zh ? 'a send into a busy pane should be refused by default' : '往正在跑的会话派活，应该默认拒绝',
        promoted_at: now - 8 * 3600,
        promote_why: zh ? '这是产品的事，不是这台机器的' : 'this is the product’s, not this machine’s',
        kind: 'pitfalls', provenance: 'correction', hits: 2, audience: 'everyone',
        issue_url: 'https://github.com/chenchaoyi/gtmux/issues/new?title=%5Bknowledge%5D+refuse+a+send+into+a+busy+pane',
      }),
    ].sort((a, b) => b.at - a.at),
    promotions: {pending: 2, oldest_sec: 20 * 3600},
    candidates: {pending: 0},
  };
}

// humanReset formats a reset the way serve does — it forwards the string the agent
// printed ("Sep 11 at 10:59pm"), never an epoch or an ISO timestamp.
export function humanReset(ms: number): string {
  const d = new Date(ms);
  const mon = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][d.getMonth()];
  let h = d.getHours();
  const ampm = h >= 12 ? 'pm' : 'am';
  h = h % 12 || 12;
  return `${mon} ${d.getDate()} at ${h}:${String(d.getMinutes()).padStart(2, '0')}${ampm}`;
}

/** The body of a knowledge entry, for the detail sheet. */
export function demoKnowledgeBody(zh: boolean, e: KnowledgeEntry): string {
  const bodies: Record<string, [string, string]> = {
    k1: ['验证完成时记录执行的命令、结果和未覆盖范围，便于复查。', 'Record the command, result and untested scope so the verification can be reviewed.'],
    k2: ['安装需要用户授权；已有明确的发版安装授权时，无需重复确认。', 'Installation needs user authorization. An existing explicit release-and-install request does not need repeated confirmation.'],
    k3: ['曾观察到该测试偶发失败。保留首次失败日志，调查原因；重跑通过不能代替修复。', 'An intermittent test failure was observed. Keep the first failure log and investigate; a passing retry is not a fix.'],
    k4: ['先在已配对的网络设备上尝试无线安装。设备不可达时提供已签名测试包的 Safari 安装链接。安装服务可在锁屏时使用；设备布局验收仍需解锁。', 'Try wireless installation on a paired network device first. If unreachable, offer a Safari link to the signed test package. Installation can use the service while locked; layout acceptance still needs an unlocked device.'],
    k5: ['投递前检查会话状态和输入草稿；无法确认安全时拒绝投递并说明原因，避免覆盖用户输入。', 'Check session state and input drafts before delivery. Refuse with a reason when safety cannot be confirmed, so user input is not overwritten.'],
  };
  const pair = bodies[e.id] ?? ['', ''];
  return pair[zh ? 0 : 1];
}
