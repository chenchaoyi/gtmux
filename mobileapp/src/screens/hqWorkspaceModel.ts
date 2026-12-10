import { parseBlocks, type Inline } from '../ui/markdown';
import { agentName } from '../trace/model';
import type { BoardStructured } from '../api/client';
import type { Agent } from '../api/types';
import type {
  DecisionStatus,
  HQAssociation,
  HQMatterBriefing,
  HQMatterMessage,
  MatterState,
  HQWorkspace,
  HQMatter,
} from '../api/hqWorkspace';
import type { HeaderModel } from './hqHeaderModel';

export type HQMatterCounts = {
  needsInput: number;
  following: number;
  onHold?: number;
};
type LiveConversationRef = {
  agent?: string;
  home_id?: string;
  session_id?: string;
  status?: string;
};
function hasActiveExecutionConversation(
  matter: Pick<HQMatter, 'participants'>,
  conversations?: LiveConversationRef[],
): boolean {
  if (!conversations || conversations.length === 0 || !matter.participants?.length) {
    return false;
  }
  for (const p of matter.participants) {
    if (p.until || p.removed_at || p.role === 'reference') continue;
    const c = p.conversation;
    if (!c?.session_id) continue;
    const hit = conversations.some(
      live =>
        (live.status === 'working' || live.status === 'waiting') &&
        live.session_id === c.session_id &&
        agentName(live.agent ?? '').toLowerCase() === agentName(c.agent ?? '').toLowerCase() &&
        (!c.home_id || !live.home_id || live.home_id === c.home_id),
    );
    if (hit) return true;
  }
  return false;
}
export function isHeldMatter(
  matter: Pick<HQMatter, 'state' | 'responsibility'> & {participants?: HQMatter['participants']},
  conversations?: LiveConversationRef[],
): boolean {
  if (matter.state !== 'open' || !matter.responsibility?.hold) return false;
  if (
    matter.responsibility.hold.kind === 'external' &&
    hasActiveExecutionConversation({participants: matter.participants ?? []}, conversations)
  ) {
    return false;
  }
  return true;
}
export function workspaceCounts(
  data: Pick<HQWorkspace, 'matters'> & {conversations?: LiveConversationRef[]},
): HQMatterCounts {
  const matters = data.matters.filter(m => !m.merged_into);
  const convs = data.conversations;
  const onHold = matters.filter(m => isHeldMatter(m, convs)).length;
  return {
    needsInput: matters.filter(
      m =>
        m.state === 'needs-input' && !!m.user_input && !m.user_input.answer_id,
    ).length,
    following: matters.filter(m => m.state === 'open' && !isHeldMatter(m, convs)).length,
    ...(onHold > 0 ? { onHold } : {}),
  };
}
export function workspaceSummary(
  counts: HQMatterCounts,
  zh: boolean,
  separator = ' · ',
): string {
  const parts = zh
    ? [`${counts.needsInput} 项待处理`, `${counts.following} 项跟进中`]
    : [
        `${counts.needsInput} need${counts.needsInput === 1 ? 's' : ''} input`,
        `${counts.following} ongoing`,
      ];
  if (counts.onHold && counts.onHold > 0) {
    parts.push(zh ? `${counts.onHold} 项暂缓` : `${counts.onHold} on hold`);
  }
  return parts.join(separator);
}
export function consoleHeaderModel(
  base: HeaderModel,
  workspaceMode: boolean,
  counts: HQMatterCounts | undefined,
  zh: boolean,
): HeaderModel {
  if (!workspaceMode) return base;
  return {
    ...base,
    rows: base.rows
      .filter(row => row.key !== 'context')
      .map(row =>
        row.key === 'owed' ? { ...row, label: zh ? '知识计划' : 'Plans' } : row,
      ),
    verdict: counts
      ? workspaceSummary(counts, zh)
      : zh
      ? '对话详情'
      : 'Conversation details',
    urgent: (counts?.needsInput ?? 0) > 0,
  };
}

export function matterStatus(
  matter: HQMatter,
  zh: boolean,
  conversations?: LiveConversationRef[],
): string {
  if (matter.state === 'open' && matter.responsibility?.hold) {
    const kind = matter.responsibility.hold.kind;
    if (kind === 'paused') return zh ? '已暂缓' : 'Paused';
    if (kind === 'refused') return zh ? '已暂停' : 'On hold';
    if (hasActiveExecutionConversation(matter, conversations)) {
      return zh ? '正在跟进' : 'Following';
    }
    return zh ? '等待外部' : 'Waiting externally';
  }
  if (matter.state !== 'needs-input') return matterState(matter.state, zh);
  if (!matter.user_input) return zh ? '待 HQ 明确问题' : 'HQ needs to clarify';
  return matter.user_input.answer_id
    ? zh
      ? '答复已保存 · HQ 跟进中'
      : 'Reply saved · HQ following up'
    : zh
    ? '请你答复'
    : 'Your reply needed';
}
export function matterState(state: MatterState, zh: boolean): string {
  const names = {
    open: ['Following', '正在跟进'],
    'needs-input': ['Needs input', '待你处理'],
    completed: ['Completed', '已完成'],
    closed: ['Closed', '已关闭'],
  };
  return names[state]?.[zh ? 1 : 0] ?? state;
}

// Summary cards already show the title. Retain a distinct question verbatim;
// only identical whitespace-normalized text is omitted, never the reason/choices.
export function distinctQuestionPrompt(title: string, prompt: string): string | undefined {
  const normalize = (value: string) => value.replace(/\s+/g, ' ').trim();
  const question = normalize(prompt);
  return question && question !== normalize(title) ? prompt : undefined;
}
// A recycled pane is never sufficient to open a participant's current session.
export function liveParticipant(
  association: HQAssociation,
  agents: Agent[],
): Agent | undefined {
  if (association.until || association.removed_at) return undefined;
  const c = association.conversation;
  return agents.find(
    a =>
      agentName(a.agent).toLowerCase() === agentName(c.agent).toLowerCase() &&
      a.session_id === c.session_id &&
      (a.home_id ?? '') === (c.home_id ?? ''),
  );
}

export function recentChange(
  kind: string,
  state: MatterState | undefined,
  zh: boolean,
): string {
  const labels: Record<string, string[]> = {
    'hq-result': ['Result', '交付'],
    'hq-decision': ['Decision', '待决问题'],
    'hq-error': ['Issue reported', '问题反馈'],
    'delivery-uncertain': ['Delivery unconfirmed', '送达未确认'],
    register: ['Added to HQ', '已纳入跟进'],
    merge: ['Matters merged', '事项已合并'],
    split: ['Matter split', '事项已拆分'],
  };
  return kind === 'update' && state
    ? matterState(state, zh)
    : labels[kind]?.[zh ? 1 : 0] ?? (zh ? '有新进展' : 'Updated');
}

export function matterPreview(source: string): string {
  const spans = (items: Inline[]) =>
    items.map(i => (i.t === 'br' ? ' ' : i.s)).join('');
  return parseBlocks(source)
    .map(block => {
      switch (block.t) {
        case 'h':
        case 'p':
        case 'quote':
          return spans(block.spans);
        case 'code':
          return block.text;
        case 'ul':
        case 'ol':
          return block.items.map(spans).join(' ');
        case 'table':
          return [...block.header, ...block.rows.flat()].map(spans).join(' ');
        default:
          return '';
      }
    })
    .join(' ')
    .replace(/\s+/g, ' ')
    .trim();
}

/**
 * boardCardBrief builds a readable summary for the HQ Overview Board card.
 * Unlike matterPreview(), it never flattens Markdown table headers/cells into
 * garbled inline prose; table-only sections summarize row counts instead.
 */
export function boardCardBrief(
  sectionBody: string,
  fallbackTitle: string,
  ageText: string,
  zh: boolean,
): string {
  const spans = (items: Inline[]) =>
    items.map(i => (i.t === 'br' ? ' ' : i.s)).join('');
  const blocks = parseBlocks(sectionBody);
  const prose = blocks
    .map(block => {
      switch (block.t) {
        case 'p':
        case 'quote':
          return spans(block.spans);
        case 'ul':
        case 'ol':
          return block.items.map(spans).join(' ');
        default:
          return '';
      }
    })
    .join(' ')
    .replace(/\s+/g, ' ')
    .trim();
  if (prose) return prose;
  const table = blocks.find(
    (b): b is Extract<(typeof blocks)[number], { t: 'table' }> =>
      b.t === 'table',
  );
  if (table && table.rows.length > 0) {
    const headerText = table.header.map(spans).join(' ').toLowerCase();
    const isPanes = /\bpane\b|窗格/.test(headerText);
    const n = table.rows.length;
    const countLabel = isPanes
      ? zh
        ? `已记录 ${n} 个窗格`
        : `${n} tracked pane${n === 1 ? '' : 's'}`
      : zh
      ? `已记录 ${n} 项态势`
      : `${n} tracked item${n === 1 ? '' : 's'}`;
    return ageText ? `${countLabel} · ${ageText}` : countLabel;
  }
  const cleanTitle = fallbackTitle.replace(/^#+\s*/, '').trim();
  if (cleanTitle && ageText) return `${cleanTitle} · ${ageText}`;
  return cleanTitle || ageText;
}

/**
 * boardCardExecutiveSummary formats a Board-specific executive posture and freshness
 * secondary line from the server's structured board payload, keeping local machine
 * resource warnings completely separate.
 */
export function boardCardExecutiveSummary(
  structured: BoardStructured,
  ageText: string,
  zh: boolean,
  separator = ' · ',
): { value: string; note: string } {
  const decisions = structured.decisions.length || structured.fleet.decisions;
  const waiting = structured.fleet.waiting;
  const errored = structured.fleet.errored;
  const working = structured.fleet.working;
  const tracked = structured.fleet.tracked_panes || structured.panes.length;

  const valueParts: string[] = [];
  if (decisions > 0) {
    valueParts.push(zh ? `${decisions} 项待拍板` : `${decisions} waiting on you`);
    if (working > 0) {
      valueParts.push(zh ? `${working} 个运行中` : `${working} active`);
    } else if (tracked > 0) {
      valueParts.push(zh ? `${tracked} 个窗格` : `${tracked} tracked`);
    }
  } else if (waiting + errored > 0) {
    const attn = waiting + errored;
    valueParts.push(zh ? `${attn} 个窗格待处理` : `${attn} waiting on you`);
    if (working > 0) {
      valueParts.push(zh ? `${working} 个运行中` : `${working} active`);
    }
  } else if (working > 0) {
    valueParts.push(zh ? `${working} 个运行中` : `${working} active`);
    if (tracked > 0) {
      valueParts.push(
        zh ? `${tracked} 个窗格` : `${tracked} tracked pane${tracked === 1 ? '' : 's'}`,
      );
    }
  } else if (tracked > 0) {
    valueParts.push(
      zh ? `${tracked} 个已记录窗格` : `${tracked} tracked pane${tracked === 1 ? '' : 's'}`,
    );
    valueParts.push(zh ? '运行平稳' : 'All clear');
  } else {
    valueParts.push(zh ? '运行平稳' : 'All clear');
  }

  const normalizedAge = ageText
    ? ageText.replace(/^updated\b/, 'Updated')
    : structured.freshness.age_sec < 60
    ? zh
      ? '刚刚更新'
      : 'Updated just now'
    : zh
    ? `${formatBriefingAge(structured.freshness.age_sec, true)}前更新`
    : `Updated ${formatBriefingAge(structured.freshness.age_sec, false)} ago`;

  const handoffCount = structured.handoffs.reduce(
    (sum, g) => sum + (g.entries.length > 0 ? g.entries.length : g.body?.trim() ? 1 : 0),
    0,
  );
  const noteParts: string[] = [];
  if (normalizedAge) noteParts.push(normalizedAge);
  if (structured.freshness.stale) {
    noteParts.push(zh ? '可能已过期' : 'Stale');
  } else if (structured.fleet.drift_untracked > 0) {
    noteParts.push(
      zh
        ? `${structured.fleet.drift_untracked} 个未入板`
        : `${structured.fleet.drift_untracked} untracked`,
    );
  } else if (handoffCount > 0) {
    noteParts.push(
      zh
        ? `${handoffCount} 条近期交接`
        : `${handoffCount} recent handoff${handoffCount === 1 ? '' : 's'}`,
    );
  } else if (structured.standing.length > 0) {
    noteParts.push(
      zh
        ? `${structured.standing.length} 条常备边界`
        : `${structured.standing.length} standing rule${structured.standing.length === 1 ? '' : 's'}`,
    );
  }

  return {
    value: valueParts.join(separator),
    note: noteParts.join(' · '),
  };
}

const STALE_NO_SESSION_SECONDS = 24 * 3600;
const STALE_DEFAULT_SECONDS = 48 * 3600;

export interface MatterBriefingViewModel {
  statusLine: string;
  health: string;
  isStale: boolean;
  isNeedsInput: boolean;
  isActive: boolean;
  humanActionNeeded: boolean;
  summaryText?: string;
  nextStep?: string;
}

export function formatBriefingAge(seconds: number, zh: boolean): string {
  const clamped = Math.max(0, Math.floor(seconds));
  if (clamped < 60) return zh ? '刚刚' : 'just now';
  if (clamped < 3600) {
    const mins = Math.floor(clamped / 60);
    return zh ? `${mins} 分钟` : `${mins}m`;
  }
  if (clamped < 86400) {
    const hours = Math.floor(clamped / 3600);
    return zh ? `${hours} 小时` : `${hours}h`;
  }
  const days = Math.floor(clamped / 86400);
  return zh ? `${days} 天` : `${days}d`;
}

export function summarizeMatterBriefing(
  matter: HQMatter,
  briefing: HQMatterBriefing | undefined,
  agents: Agent[],
  zh: boolean,
  now = Math.floor(Date.now() / 1000),
): MatterBriefingViewModel {
  const ongoingExec = matter.participants.filter(
    a => a.role === 'execution' && !a.until && !a.removed_at,
  );
  const matchedLive = ongoingExec
    .map(a => liveParticipant(a, agents))
    .filter((a): a is Agent => !!a);
  const liveKnown =
    (briefing?.live_sessions_known ?? false) || ongoingExec.length === 0 || agents.length > 0;
  const activeCount = briefing?.live_sessions_known
    ? briefing.active_session_count
    : matchedLive.length;
  const workingCount = briefing?.live_sessions_known
    ? briefing.working_session_count
    : matchedLive.filter(a => a.status === 'working').length;
  const waitingCount = briefing?.live_sessions_known
    ? briefing.waiting_session_count
    : matchedLive.filter(a => a.status === 'waiting').length;

  const lastAt = briefing?.last_activity_at ?? matter.updated_at;
  const idleSec =
    briefing?.idle_seconds !== undefined && briefing?.last_activity_at
      ? Math.max(0, briefing.idle_seconds)
      : lastAt > 0 && now > lastAt
      ? now - lastAt
      : 0;

  let health: string;
  let isStale: boolean;
  let humanActionNeeded: boolean;
  if (briefing) {
    health = briefing.health;
    isStale = !!briefing.stale;
    humanActionNeeded = !!briefing.human_action_needed;
  } else if (matter.state === 'completed' || matter.state === 'closed') {
    health = 'terminal';
    isStale = false;
    humanActionNeeded = false;
  } else if (matter.state === 'needs-input') {
    const unanswered = !!matter.user_input && !matter.user_input.answer_id;
    health = unanswered ? 'needs-input' : 'quiet';
    isStale = unanswered && idleSec >= STALE_NO_SESSION_SECONDS;
    humanActionNeeded = unanswered;
  } else if (workingCount > 0 || waitingCount > 0) {
    health = 'active';
    isStale = false;
    humanActionNeeded = waitingCount > 0;
  } else if (
    (liveKnown && activeCount === 0 && idleSec >= STALE_NO_SESSION_SECONDS) ||
    idleSec >= STALE_DEFAULT_SECONDS
  ) {
    health = 'stale';
    isStale = true;
    humanActionNeeded = true;
  } else {
    health = 'quiet';
    isStale = false;
    humanActionNeeded = false;
  }

  const parts: string[] = [matterStatus(matter, zh)];
  if (health === 'held') {
    parts.push(zh ? '等待外部条件' : 'Held on external condition');
  }
  const followingLike =
    matter.state === 'open' ||
    (matter.state === 'needs-input' && !!matter.user_input?.answer_id);
  if (followingLike) {
    if (isStale && lastAt > 0) {
      const age = formatBriefingAge(idleSec, zh);
      parts.push(zh ? `${age}无更新` : `No updates for ${age}`);
    }
    if (liveKnown) {
      if (workingCount > 0) {
        parts.push(
          zh
            ? `${workingCount} 个会话工作中`
            : `${workingCount} session${workingCount === 1 ? '' : 's'} working`,
        );
      } else if (waitingCount > 0) {
        parts.push(
          zh
            ? `${waitingCount} 个会话等待输入`
            : `${waitingCount} session${waitingCount === 1 ? '' : 's'} waiting`,
        );
      } else if (activeCount > 0) {
        parts.push(
          zh
            ? `${activeCount} 个活跃会话`
            : `${activeCount} active session${activeCount === 1 ? '' : 's'}`,
        );
      } else {
        parts.push(zh ? '无活跃会话' : 'No active sessions');
      }
    }
    if (!isStale && lastAt > 0) {
      const age = formatBriefingAge(idleSec, zh);
      parts.push(
        idleSec < 60
          ? zh
            ? '刚刚更新'
            : 'Updated just now'
          : zh
          ? `${age}前更新`
          : `Updated ${age} ago`,
      );
    }
  } else if (lastAt > 0 && health !== 'terminal') {
    const age = formatBriefingAge(idleSec, zh);
    parts.push(
      idleSec < 60
        ? zh
          ? '刚刚更新'
          : 'Updated just now'
        : zh
        ? `${age}前更新`
        : `Updated ${age} ago`,
    );
  }

  const rawSummary = (briefing?.summary ?? matter.assessment ?? '').trim();
  const summaryText = rawSummary || undefined;
  const rawNext = (briefing?.next_step ?? '').trim();
  const nextStep = rawNext && rawNext !== summaryText ? rawNext : undefined;

  return {
    statusLine: parts.join(' · '),
    health,
    isStale,
    isNeedsInput: health === 'needs-input',
    isActive: health === 'active',
    humanActionNeeded,
    summaryText,
    nextStep,
  };
}

export function resolveDecisionStatus(
  message: HQMatterMessage,
  matter: HQMatter,
  messages: HQMatterMessage[],
): DecisionStatus | undefined {
  if (message.decision_status) return message.decision_status;
  if (message.speaker !== 'hq' || message.kind !== 'decision') return undefined;
  if (matter.state === 'needs-input' && matter.user_input?.id === message.id) {
    return matter.user_input.answer_id ? 'answered' : 'active';
  }
  if (
    messages.some(
      m => m.speaker === 'user' && m.delivery !== 'cancelled' && m.reply_to === message.id,
    )
  ) {
    return 'answered';
  }
  if (messages.some(m => m.speaker === 'hq' && m.reply_to === message.id)) {
    return 'withdrawn';
  }
  return 'superseded';
}

export function decisionBadgeLabel(
  status: DecisionStatus | undefined,
  zh: boolean,
): string | undefined {
  if (status === 'withdrawn') return zh ? '已撤回' : 'Withdrawn';
  if (status === 'answered') return zh ? '已答复' : 'Answered';
  if (status === 'superseded') return zh ? '已处理' : 'Resolved';
  return undefined;
}

export function statusCheckPrompt(title: string, zh: boolean): string {
  return zh
    ? `请核查事项「${title}」的最新进展，并按「目标与结论 → 当前进展与卡点 → 是否需要我介入」给出简洁进展简报。`
    : `Please check the latest status of “${title}” and reply with a concise status briefing: goal & verdict, current progress & blockers, and whether my input is needed.`;
}

export function guidancePrompt(title: string, zh: boolean): string {
  return zh ? `关于「${title}」的补充指示：` : `Guidance for “${title}”: `;
}

export function lifecyclePrompt(
  title: string,
  target: 'completed' | 'closed' | 'open',
  zh: boolean,
): string {
  if (target === 'completed') {
    return zh
      ? `请核验并将事项「${title}」标记为已完成。`
      : `Please verify and mark matter “${title}” as completed.`;
  }
  if (target === 'closed') {
    return zh
      ? `请结束事项「${title}」，不再继续跟进。`
      : `Please close matter “${title}” and stop following up.`;
  }
  return zh
    ? `请重新开启并继续跟进事项「${title}」。`
    : `Please reopen and continue following matter “${title}”.`;
}
