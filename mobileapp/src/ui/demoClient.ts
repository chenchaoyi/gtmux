import {demoHQWorkspace, demoHQMatter} from './demoHQWorkspace';
import {DocumentError} from '../documents/references';
import {WebPreviewError} from '../preview/localhostUrl';
import {serverNowSec} from '../api/clock';
// demoClient — a FAKE GtmuxClient for the Demo tour. It answers the handful of
// methods DetailView / ChatView / NativeTerm / ApprovalCard / DiffModal / HQScreen
// call, over the canned data in demoData, with just enough state to feel live:
// typing echoes a turn + a scripted reply, and answering the %7 permission (1/2/3)
// "runs the tests" AND walks the hero through the real status arc on the radar —
// waiting → working (~5s) → idle + latest — so the core loop is visible without a
// server (F7②). State resets whenever a fresh client is made (each time Demo mode
// is opened).

import {GtmuxClient, DigestRow, HQBoard, HQEvent, InsightsReviewReport, KnowledgeEntry, KnowledgeIndex, TranscriptTurn, SendPayload, UsageReport} from '../api/client';
import type {HQCalibrationSnapshot} from '../api/hqWorkspace';
import {Agent, PaneResponse, ReplyOption, TermTheme} from '../api/types';
import {sampleAgents, demoPanes, demoDigest, demoBoard, demoEvents, demoKnowledge, demoKnowledgeBody, demoPaneText, demoTranscript, demoOptions, demoDiff, demoReply, demoHQReply, demoTheme, DEMO_DESKTOP_ID, DEMO_HOME_ID} from './demoData';
import {demoUsage} from './demoUsage';
import type {SendResult, UploadResult} from '../api/client';
import demoKeyCatalog from '../api/terminalKeysCatalog.json';
import type {InputCapabilities} from './terminalKeys';

// What the hero pane (%7) shows AFTER you approve running the tests.
const TESTS_RAN =
  '\n● Running the test suite…\n' +
  '  ✓ auth_test.go   6 passed  (0.42s)\n' +
  '  ✓ ok  internal/auth\n\n' +
  '  All green — the refactor is verified. Want me to open a PR?\n';

const HERO = '%7';
const HERO_HQ = '%1'; // the supervisor pane — answers in the chief-of-staff voice
const ARC_MS = 5000; // waiting → working dwell before idle+latest (per MOBILE §18)

// makeDemoClient builds the fake client. `onAgents` (the Demo screen's setState)
// receives a fresh agent list whenever the scripted world changes, so the REAL
// radar re-renders the status arc; without a listener the client still answers
// consistently.
/**
 * What the tour deliberately does not answer.
 *
 * Each one either writes to a Mac that is not there (pairing, push registration, share
 * administration), needs real access identities/history, or acts on the host (focus).
 * A stub that appears to succeed would be worse than the call not existing.
 */
type NotInDemo = 'accessHistory' | 'sessionFollow' | 'saveSessionFollow'
  | 'restorePreview' | 'restoreStart' | 'restoreStatus' // Remote restore is unavailable in the read-only demo.
  | 'createSession' // The demo does not create a real server session.
  | 'devices'
  | 'enrollMint'
  | 'focus'
  | 'hqKnowledgeSearch'
  | 'registerActivityToken'
  | 'registerActivityStartToken'
  | 'registerPush'
  | 'unregisterPush'
  | 'snoozePush'
  | 'serverMode'
  | 'serverModeOff'
  | 'revokeShare'
  | 'setShareEnabled'
  | 'share'
  | 'shareConfig'
  | 'shareLink'
  | 'shareNew'
  | 'shareSet';

export type DemoClient = GtmuxClient & {dispose: () => void};

export function makeDemoClient(lang: 'en' | 'zh', onAgents?: (agents: Agent[]) => void): DemoClient {
  const initial = sampleAgents();
  const started = Math.floor(Date.now() / 1000);
  const initialBoard = demoBoard(lang === 'zh', initial);
  const initialEvents = demoEvents(initial);
  const transcripts = new Map([...initial.map(a => a.pane_id), DEMO_DESKTOP_ID].map(id => [id, demoTranscript(id)]));
  const typed: Record<string, TranscriptTurn[]> = {};
  const answered = new Set<string>();
  let phase: 'waiting' | 'working' | 'done' | 'declined' = 'waiting';
  let timer: ReturnType<typeof setTimeout> | undefined;
  let demoReview: InsightsReviewReport | undefined;
  let demoOmissionSeq = 0;
  let demoCalibration: HQCalibrationSnapshot = {
    window_days: 30,
    tally: {given: 9, taken: 6, declined: 2, moot: 1, open: 0, omissions: 0},
    categories: [
      {
        about: 'neglect',
        given: 4,
        taken: 3,
        declined: 1,
        moot: 0,
        open: 0,
        takenRate: 0.75,
        hasRate: true,
        effectiveMode: 'normal',
      },
      {
        about: 'momentum',
        given: 3,
        taken: 2,
        declined: 1,
        moot: 0,
        open: 0,
        takenRate: 0.67,
        hasRate: true,
        effectiveMode: 'normal',
      },
      {
        about: 'hygiene',
        given: 2,
        taken: 1,
        declined: 0,
        moot: 1,
        open: 0,
        takenRate: 1.0,
        hasRate: true,
        effectiveMode: 'normal',
      },
      {
        about: 'autonomy_upgrade',
        given: 0,
        taken: 0,
        declined: 0,
        moot: 0,
        open: 0,
        effectiveMode: 'normal',
      },
    ],
    recent_feedback: [
      {
        id: 'demo-fb-1',
        at: started - 5400,
        what: lang === 'zh' ? '清理旧构建缓存 worktree' : 'Clean stale build cache worktree',
        about: 'hygiene',
        outcome: 'declined',
        words: lang === 'zh' ? '当前还在复用构建产物，暂不清理' : 'Still reusing artifacts during release verification',
        markedAt: started - 3600,
      },
    ],
  };
  const receipts = new Map<string, SendResult>();
  // Scripted overrides on top of sampleAgents — the hero's status arc + the
  // supervisor's subtitle following it.
  const over: Record<string, Partial<Agent>> = {};

  const currentAgents = (): Agent[] =>
    initial.map(a => (over[a.pane_id] ? {...a, ...over[a.pane_id]} : a));
  const push = () => onAgents?.(currentAgents());

  const paneText = (id: string) =>
    id === HERO && phase !== 'waiting'
      // Strip the ANSI-coloured permission menu as well as its plain-text form.
      ? demoPaneText(id).split('  Run tests?')[0] + (phase === 'done' ? TESTS_RAN
        : phase === 'working' ? '\n● Running the test suite…\n' : '\n● Tests were not run. Waiting for your next instruction.\n')
      : demoPaneText(id);
  const snap = (id: string): PaneResponse => ({id, text: paneText(id), cursor: {x: 2, up: 0, visible: true}});

  const startArc = () => {
    phase = 'working';
    over[HERO] = {status: 'working', since: Math.floor(Date.now() / 1000)};
    const decision = {prompt: lang === 'zh' ? '批准运行测试。' : 'Run the tests.', response: lang === 'zh' ? '正在运行测试…' : 'Running the tests…', time: new Date().toISOString()};
    (typed[HERO] ??= []).push(decision);
    push();
    timer = setTimeout(() => {
      phase = 'done';
      // Only one session is the most recent completion.
      for (const a of initial) if (a.latest) over[a.pane_id] = {...over[a.pane_id], latest: false};
      over[HERO] = {status: 'idle', latest: true, task: 'auth refactor verified', since: Math.floor(Date.now() / 1000)};
      over['%1'] = {task: 'api verified the refactor · all normal'};
      decision.response = lang === 'zh' ? '6 项测试全部通过。需要我创建 PR 吗？' : 'All six tests passed. Should I open a PR?';
      push();
    }, ARC_MS);
  };

  // NOT `Partial<GtmuxClient>`. Partial let the demo silently fall behind the real
  // client: a method the tour never implemented simply threw, the screen's `.catch`
  // swallowed it, and the panel rendered empty — which is how the whole knowledge base
  // came to be invisible in the demo without anyone noticing.
  //
  // Everything not named below MUST be implemented, so adding a client method is a
  // compile error here until someone decides what the tour should show.
  const fake: Omit<GtmuxClient, NotInDemo> & {dispose: () => void} = {
    async traceHistory() { throw new Error('Earlier records are unavailable in demo'); },
    async insights(query) {
      const days = query?.days ?? 30;
      const now = Math.floor(Date.now() / 1000);
      const grid = Array.from({length: 7}, (_, d) =>
        Array.from({length: 24}, (__, h) =>
          d < 5 && h >= 10 && h <= 18 ? ((d + h) % 4) + 1 : 0,
        ),
      );
      return {
        generated_at: now,
        days,
        available_agents: ['claude', 'codex'],
        available_projects: ['gtmux', 'api'],
        index: {last_sync_at: now - 120, tracked_files: 16, index_bytes: 12_480},
        summary: {
          sessions: 12,
          prompts: 96,
          turns: 168,
          avg_turns: 14.0,
          input_tokens: 820_000,
          cached_tokens: 1_960_000,
          output_tokens: 310_000,
          total_tokens: 3_090_000,
          cache_hit_rate: 0.705,
          correction_count: 11,
          correction_rate: 0.115,
          high_friction_count: 1,
          high_friction_rate: 0.083,
        },
        heatmap: {
          grid,
          max_cell: 4,
          peak_hour_start: 14,
          peak_hour_end: 17,
          late_night_pct: 0.04,
          weekend_pct: 0.1,
        },
        agents: [
          {agent: 'claude', sessions: 7, prompts: 56, share: 0.583, correction_rate: 0.107, total_tokens: 1_850_000},
          {agent: 'codex', sessions: 5, prompts: 40, share: 0.417, correction_rate: 0.125, total_tokens: 1_240_000},
        ],
        projects: [
          {project: 'gtmux', sessions: 8, prompts: 64, share: 0.667, correction_rate: 0.094},
          {project: 'api', sessions: 4, prompts: 32, share: 0.333, correction_rate: 0.156},
        ],
        prompt_buckets: [
          {id: 'grounded', prompts: 38, corrections: 2, correction_rate: 0.053, avg_turns: 1.4},
          {id: 'structured', prompts: 28, corrections: 3, correction_rate: 0.107, avg_turns: 1.7},
          {id: 'medium', prompts: 18, corrections: 2, correction_rate: 0.111, avg_turns: 1.9},
          {id: 'short_vague', prompts: 12, corrections: 4, correction_rate: 0.333, avg_turns: 2.5},
        ],
        prompt_finding: 'Grounded prompts (with screenshots/files/logs) rework at 5.3% vs 33.3% for short vague prompts.',
        skills: [
          {name: 'code-review', invocations: 9, sessions: 5, share: 0.6},
          {name: 'openspec-apply-change', invocations: 6, sessions: 4, share: 0.4},
        ],
        dormant_skills: [{name: 'release-check'}],
        installed_skills_count: 3,
        tools: [
          {tool: 'exec_command', calls: 180, errors: 18, failure_rate: 0.1, loops: 1, top_error: 'exit status 1: test failed'},
          {tool: 'edit_file', calls: 92, errors: 3, failure_rate: 0.033, loops: 0},
        ],
        friction_sessions: [
          {
            session_id: 'demo-friction-1',
            agent: 'codex',
            project: 'api',
            last_at: now - 3600,
            prompts: 12,
            turns: 29,
            corrections: 4,
            correction_rate: 0.333,
            tool_errors: 7,
            tool_loops: 1,
            friction_score: 48,
            friction_reasons: ['high_rework', 'tool_loop'],
          },
        ],
        ...(demoReview ? {latest_review: demoReview} : {}),
      };
    },
    async generateInsightsReview(opts) {
      const now = Math.floor(Date.now() / 1000);
      const days = opts?.days ?? 30;
      const zh = lang === 'zh';
      demoReview = {
        version: 1,
        id: `demo-rev-${now}`,
        generated_at: now,
        days,
        ...(opts?.agent ? {agent: opts.agent} : {}),
        ...(opts?.project ? {project: opts.project} : {}),
        engine: 'deterministic',
        sampled_sessions: 4,
        redacted_hits: 3,
        headline: zh
          ? '带文件与日志上下文的 Prompt 返工率仅 5.3%，但 exec_command 重试循环拉高了 api 项目的摩擦。'
          : 'Grounded prompts rework at 5.3%, while exec_command retry loops drive friction in api.',
        strengths: [
          {
            title: zh ? '缓存命中率稳定' : 'Strong prompt cache reuse',
            detail: zh
              ? '长上下文保持温热，显著降低重复输入 Token 开销。'
              : 'Long-lived context stays warm across turns, reducing redundant input token cost.',
            evidence: zh ? '12 个会话 · 71% 缓存命中' : '12 sessions · 71% cache hit rate',
            metric: '71% cache',
            severity: 'positive',
          },
          {
            title: zh ? '有上下文依据的指令收敛更快' : 'File-grounded prompts drive fast convergence',
            detail: zh
              ? '附上文件路径和报错摘录的指令几乎无需二次纠偏。'
              : 'Prompts anchored with file paths and error excerpts converge cleanly.',
            evidence: zh ? '有依据 5.3% 纠偏 vs 简短模糊 33.3%' : 'Grounded 5.3% rework vs short/vague 33.3%',
            metric: '1.4 turns',
            severity: 'positive',
          },
        ],
        improvements: [
          {
            title: zh ? '减少 exec_command 连续报错循环' : 'Break exec_command retry loops early',
            detail: zh
              ? '同一测试命令连续失败时应先核对环境与前置条件，再重新执行。'
              : 'Inspect failing test preconditions before re-running the same shell command.',
            evidence: 'exec_command: 10.0% fail · 1 loop',
            metric: '10.0% fail',
            severity: 'high',
          },
        ],
        recommendations: [
          {
            id: 'rec-1',
            title: zh ? '提需求时附带目标文件与报错摘录' : 'Include target file paths and error excerpts upfront',
            topic: 'workflows',
            lesson: zh
              ? '发起复杂改动前，在首条 Prompt 中附上精确文件路径、复现命令或报错摘录，避免简短模糊指令引发返工。'
              : 'Anchor complex requests with exact file paths, reproduction commands, or error excerpts in the first prompt to avoid short/vague rework.',
            kind: 'kb_rule',
            evidence: 'Grounded 5.3% vs short_vague 33.3% rework',
            saved_to_kb: false,
          },
          {
            id: 'rec-2',
            title: zh ? '梳理沉睡 Skill 清单' : 'Prune or revisit dormant skills',
            topic: 'workflows',
            lesson: zh
              ? '定期检查近 30 天零调用的已装 Skill（如 release-check），归档不再使用的规则以降低干扰。'
              : 'Audit installed skills with zero invocations over 30 days (such as release-check) and archive unused entries.',
            kind: 'skill_prune',
            evidence: '1 dormant installed skill',
            saved_to_kb: false,
          },
        ],
      };
      return {
        ...demoReview,
        strengths: [...demoReview.strengths],
        improvements: [...demoReview.improvements],
        recommendations: demoReview.recommendations.map(r => ({...r})),
      };
    },
    async saveInsightsRecommendationToKB(payload) {
      let marked = false;
      if (demoReview && payload.recommendation_id) {
        demoReview = {
          ...demoReview,
          recommendations: demoReview.recommendations.map(rec => {
            if (rec.id !== payload.recommendation_id) return rec;
            marked = true;
            return {...rec, saved_to_kb: true};
          }),
        };
      }
      return {ok: true, saved_to_kb: true, marked, topic: payload.topic};
    },
    async insightsSessions(query) {
      const rep = await fake.insights(query);
      return {
        generated_at: rep.generated_at,
        days: rep.days,
        total: rep.friction_sessions.length,
        sessions: rep.friction_sessions,
      };
    },
    async remotes() { return null; },
    async mintRemoteEnrollCode() { return null; },
    async toolInput() { throw new Error('Full tool input is unavailable in demo'); },
    documentRequest() { throw new DocumentError('unsupported'); },
    webPreviewRequest() { throw new WebPreviewError('unsupported'); },
    async participantProfile(target) {
      const agent = currentAgents().find(a => a.pane_id === target.id);
      return {agent: agent?.agent ?? 'Agent', name: agent?.agent ?? 'Agent', session_id: target.session_id ?? '', historical: !!target.at, facts: []};
    },
    async inputCapabilities(id, version, boot) {
      const can = demoPanes(initial).some(p => p.pane_id === id);
      return {version: 1, can_input: can, context: {boot: 'demo', pane_binding: `demo-${id}`, expires_at: serverNowSec() + 120, proof: 'demo'}, actions: [], retry_seconds: 120,
        ...(version === 1 && boot === 'demo' ? {} : demoKeyCatalog)} as InputCapabilities;
    },
    async paneCommands(id) {
      const a = currentAgents().find(x => x.pane_id === id);
      const isCodex = (a?.agent ?? '').toLowerCase().includes('codex');
      return {
        agent: isCodex ? 'codex' : 'claude',
        skill_prefix: isCodex ? '$' : '/',
        commands: [
          {id: 'control.clear', kind: 'control', action: 'clear', slash: isCodex ? '/new' : '/clear', title: 'New / Clear conversation', title_zh: '清空 / 新建对话', description: 'Start a fresh conversation', description_zh: '开启一轮全新对话', source: 'builtin'},
          {id: 'control.compact', kind: 'control', action: 'compact', slash: '/compact', title: 'Compact context', title_zh: '压缩上下文', description: 'Summarize history to free context', description_zh: '总结对话历史以释放上下文', input_hint: 'Optional focus instructions…', input_hint_zh: '可选：指定压缩保留重点…', source: 'builtin'},
          {id: 'control.exit', kind: 'control', action: 'exit', slash: '/exit', title: 'Exit agent', title_zh: '退出 Agent', description: 'Close the running agent CLI', description_zh: '退出当前运行的 Agent CLI', requires_confirm: true, source: 'builtin'},
        ],
        skills: [
          {slug: 'code-review', name: 'code-review', description: 'Review current git changes', source: 'project'},
        ],
      };
    },
    async runCommandResult(id) {
      return {ok: true, pane: snap(id), delivery: 'submitted'};
    },
    async sendStatus(id, sendId) {
      const hit = receipts.get(`${id}\0${sendId}`);
      if (hit && hit.ok) return {status: 'confirmed', delivery: hit.delivery};
      return {status: 'unknown'};
    },
    dispose() { clearTimeout(timer); },
    // No Mac behind this one. Anything building a URL from it would be reaching for a
    // server that does not exist, so it is empty rather than plausible.
    base: '',
    // The tour has no Mac, so it has no routes and nothing to move.
    // The demo shell shows the row with real shapes: one waiting, one working, one done.
    async tasks() {
      const fleet = new Map(currentAgents().map(a => [a.pane_id, a.status]));
      const taskStatus = (pane: string) => {
        const state = fleet.get(pane);
        return state === 'waiting' || state === 'working' ? state : 'idle';
      };
      return [
        {id: 'd1', goal: 'Review the API permission prompt', agent: 'Claude Code', pane: '%7', status: taskStatus('%7'), since: started - 720},
        {id: 'd2', goal: 'Refactor auth middleware', agent: 'Claude Code', pane: '%11', status: taskStatus('%11'), since: started - 240},
        {id: 'd3', goal: 'Add retry backoff', agent: 'Codex', pane: '%8', status: taskStatus('%8'), since: started - 7200},
      ];
    },
    // The demo Mac answers like a real one, so the server details read as they would.
    async host() {
      const now = Math.floor(Date.now() / 1000);
      return {ok: true as const, info: {
        hostname: 'demo-studio.local', computer_name: 'Demo Studio', os: 'macOS', os_version: '26.1',
        os_build: '25B78', arch: 'arm64', cpu: 'Apple M4 Max', cores: 16, memory_bytes: 64 * 2 ** 30,
        boot_time: now - 3 * 86400, tmux: 'tmux 3.5a', gtmux_version: 'demo', serve_started: now - 7200,
      }};
    },
    async routes(): Promise<never[]> {
      return [];
    },
    async moveRoute(): Promise<void> { throw new Error('Routes require a paired server'); },
    // The tour is not on any server, so there is nowhere else it could be found either.
    async addresses(): Promise<{addresses: string[]}> {
      return {addresses: []};
    },
    async agents(): Promise<Agent[]> {
      return currentAgents();
    },
    async pane(id: string): Promise<PaneResponse> {
      return snap(id);
    },
    async transcript(id: string): Promise<{turns: TranscriptTurn[]; dropped: number}> {
      // The canned tour is short, so nothing is ever truncated here.
      return {turns: [...(transcripts.get(id) ?? []), ...(typed[id] ?? [])].map(t => ({...t})), dropped: 0};
    },
    async desktopTranscript(id, _etag, _signal, homeID) {
      if (id !== DEMO_DESKTOP_ID || homeID !== DEMO_HOME_ID) throw new Error('Unknown demo conversation');
      return {turns: transcripts.get(id) ?? [], dropped: 0};
    },
    async interaction(id) {
      return {text: snap(id).text, options: answered.has(id) ? [] : demoOptions(id), awaiting_reply: currentAgents().some(a => a.pane_id === id && a.status === 'waiting'), truncated: false};
    },
    async options(id: string): Promise<ReplyOption[]> {
      return answered.has(id) ? [] : demoOptions(id);
    },
    async sendResult(id, payload) {
      const key = payload.send_id ? `${id}\0${payload.send_id}` : undefined;
      if (key && receipts.has(key)) return receipts.get(key)!;
      let result: SendResult;
      try { result = {ok: true, pane: await fake.send(id, payload)}; }
      catch { result = {ok: false, status: 403, reason: 'This demo conversation is read only'}; }
      if (key) receipts.set(key, result);
      return result;
    },
    async send(id: string, payload: SendPayload): Promise<PaneResponse | null> {
      if (!initial.some(a => a.source !== 'native' && a.pane_id === id) && !demoPanes(initial).some(p => p.pane_id === id)) {
        throw new Error('This demo conversation is read only');
      }
      const digit = payload.key_event && !payload.key_event.modifiers.length && /^[1-9]$/.test(payload.key_event.key) ? payload.key_event.key : '';
      const t = (payload.text ?? digit).trim();
      if (id === HERO && (t === '1' || t === '2' || t === '3')) {
        if (!answered.has(id)) {
          answered.add(id); // Commit the permission choice once.
          if (t !== '3') startArc();
          else {
            phase = 'declined';
            over[HERO] = {status: 'idle', latest: false, task: 'tests not run', since: Math.floor(Date.now() / 1000)};
            over[HERO_HQ] = {task: 'api permission resolved · no reply needed'};
            (typed[HERO] ??= []).push({prompt: lang === 'zh' ? '暂不运行测试。' : 'Do not run the tests.', response: lang === 'zh' ? '测试未运行。等待新的指示。' : 'Tests were not run. Waiting for your next instruction.', time: new Date().toISOString()});
            push();
          }
        }
      } else if (t) {
        // The HQ console (%1) answers in the chief-of-staff voice; workers get the
        // generic canned reply. Both end on a pair-your-Mac beat.
        const reply = id === HERO_HQ ? demoHQReply(lang, t, currentAgents()) : demoReply(lang);
        (typed[id] ??= []).push({prompt: t, response: reply, time: new Date().toISOString()});
      }
      return snap(id);
    },
    // The HQ command center over the same canned world (F7③).
    async digest(): Promise<DigestRow[]> {
      return demoDigest(currentAgents());
    },
    // The supervisor's own assessment + the fleet ledger — the two things the HQ
    // page shows that the radar can't, so Demo must answer them or it demos a
    // blank page.
    async hqWorkspace() {return demoHQWorkspace(lang === 'zh', started, phase);},
    async hqMatter(id: string) {return demoHQMatter(id, lang === 'zh', started, phase);},
    async hqProposals() {return {proposals: []};},
    async hqProposalAct() {throw new Error('Proposal actions are unavailable in demo mode.');},
    async hqCalibration() {
      return {
        ...demoCalibration,
        tally: {...demoCalibration.tally},
        categories: demoCalibration.categories.map(c => ({...c})),
        recent_feedback: demoCalibration.recent_feedback.map(f => ({...f})),
      };
    },
    async hqCalibrationOverride(req) {
      const about = req.about.trim().toLowerCase() || 'general';
      const userOverride: '' | 'normal' | 'quiet' = req.mode === 'auto' ? '' : req.mode;
      const effectiveMode: 'normal' | 'throttled' | 'quiet' | 'l3_ready' =
        userOverride === 'quiet' ? 'quiet' : 'normal';
      let matched = false;
      const categories = demoCalibration.categories.map(c => {
        if (c.about !== about) return {...c};
        matched = true;
        return {
          ...c,
          userOverride,
          ...(req.reason ? {userOverrideReason: req.reason} : {}),
          effectiveMode,
          shouldThrottle: userOverride === 'quiet',
        };
      });
      if (!matched) {
        categories.push({
          about,
          given: 0,
          taken: 0,
          declined: 0,
          moot: 0,
          open: 0,
          userOverride,
          effectiveMode,
          shouldThrottle: userOverride === 'quiet',
        });
      }
      demoCalibration = {...demoCalibration, categories};
      return fake.hqCalibration();
    },
    async hqCalibrationOmission(req) {
      const now = Math.floor(Date.now() / 1000);
      demoOmissionSeq += 1;
      const id = `demo-om-${now}-${demoOmissionSeq}`;
      const about = (req.about ?? '').trim().toLowerCase() || 'general';
      const harm = req.harm ?? 'medium';
      let matched = false;
      const categories = demoCalibration.categories.map(c => {
        if (c.about !== about) return {...c};
        matched = true;
        const wasThrottled = c.shouldThrottle || c.effectiveMode === 'throttled';
        return {
          ...c,
          given: c.given + 1,
          omissions: (c.omissions ?? 0) + 1,
          ...(harm === 'high' ? {highHarmOmissions: (c.highHarmOmissions ?? 0) + 1} : {}),
          ...(wasThrottled ? {shouldThrottle: false, throttleRecovered: true, effectiveMode: 'normal' as const} : {}),
        };
      });
      if (!matched) {
        categories.push({
          about,
          given: 1,
          taken: 0,
          declined: 0,
          moot: 0,
          open: 0,
          omissions: 1,
          ...(harm === 'high' ? {highHarmOmissions: 1} : {}),
          effectiveMode: 'normal',
        });
      }
      demoCalibration = {
        ...demoCalibration,
        tally: {
          ...demoCalibration.tally,
          given: demoCalibration.tally.given + 1,
          omissions: (demoCalibration.tally.omissions ?? 0) + 1,
        },
        categories,
        recent_feedback: [
          {
            id,
            at: now,
            markedAt: now,
            what: req.what.trim(),
            ...(req.why?.trim() ? {why: req.why.trim()} : {}),
            about,
            harmTier: harm,
            outcome: 'omission',
          },
          ...demoCalibration.recent_feedback,
        ].slice(0, 20),
      };
      return {id, snapshot: await fake.hqCalibration()};
    },
    async hqBoard(): Promise<HQBoard> {
      return phase === 'waiting' ? initialBoard : demoBoard(lang === 'zh', currentAgents());
    },
    async hqKnowledge(): Promise<KnowledgeIndex> {
      return demoKnowledge(lang === 'zh');
    },
    async hqKnowledgeEntry(id: string, _signal?: AbortSignal, opts?: {reveal?: boolean}): Promise<KnowledgeEntry | null> {
      const e = demoKnowledge(lang === 'zh').entries.find(x => x.id === id);
      if (!e) return null;
      if ((e.sensitive || e.encrypted) && opts?.reveal === false) {
        return {...e, body: ''};
      }
      return {...e, body: demoKnowledgeBody(lang === 'zh', e), ...(e.alt_lang ? {alt_body: demoKnowledgeBody(lang !== 'zh', e)} : {})};
    },
    async hqKnowledgeHealth() {
      return null;
    },
    async hqKnowledgeAct(): Promise<{ok: true} | {ok: false; error: string}> {
      // The tour must not pretend to write to a Mac that is not there. Refusing in
      // words beats a button that appears to work.
      return {ok: false as const, error: lang === 'zh' ? '演示模式不修改知识库。' : 'Knowledge changes are unavailable in demo mode.'};
    },
    async hqKnowledgeCapture(): Promise<{ok: true; key?: string; topic?: string} | {ok: false; error: string}> {
      return {ok: false as const, error: lang === 'zh' ? '演示模式不修改知识库。' : 'Knowledge changes are unavailable in demo mode.'};
    },
    async hqKnowledgeRevise() {
      return {ok: false as const, error: lang === 'zh' ? '演示模式不修改知识库。' : 'Knowledge changes are unavailable in demo mode.'};
    },
    async hqKnowledgeHistory() {
      return [];
    },
    async hqEvents(severity = 'notable', limit = 40, acts = false): Promise<HQEvent[]> {
      const rank: Record<string, number> = {routine: 0, notable: 1, important: 2};
      const floor = rank[severity] ?? 0;
      return initialEvents
        .filter(e => phase === 'waiting' || e.seq !== 107)
        .filter(e => !acts || e.event.startsWith('gtmux:'))
        .filter(e => (rank[e.severity ?? 'routine'] ?? 0) >= floor)
        .slice(0, limit);
    },
    // Believable telemetry so the HQ command screen's status strip + board meta
    // (subscription window %, disk/mem, per-row `62% · 5.1k`) aren't blank — that
    // telemetry is the chief-of-staff's whole edge.
    async usage(): Promise<UsageReport> {
      return demoUsage(currentAgents());
    },
    async theme(): Promise<TermTheme | null> {
      return demoTheme();
    },
    async diff(id: string): Promise<string> {
      return demoDiff(id);
    },
    async health(): Promise<boolean> {
      return true;
    },
    // Every pane on the fake Mac — what the All-panes browser reads. Without this the
    // browser was unreachable in the tour, so App Review never saw it.
    async panes() {
      return demoPanes(currentAgents());
    },
    // Stubs — reached rarely or never in the demo subtree.
    iconUri() {
      return {uri: '', headers: {}};
    },
    // Demo upload resolves to a believable staged path (the real client returns the
    // uploaded path string), so the composer's attach flow behaves, not a no-op stub.
    async upload(): Promise<UploadResult> {
      return {path: '~/Uploads/demo.png'};
    },
    async setReviewFlag(): Promise<boolean> {
      return true;
    },
  };
  return fake as DemoClient;
}
