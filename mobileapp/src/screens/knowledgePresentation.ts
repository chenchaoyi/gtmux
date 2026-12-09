import {KnowledgeEntry} from '../api/client';
import type {IconName} from '../ui/SettingsIcons';
import type {Palette} from '../ui/theme';

// Display vocabulary only. Wire values and authorization stay in the existing API.
const topics: Record<string, [string, string]> = {
  accounts: ['Accounts and services', '账号与服务'], workflows: ['Workflows', '操作流程'],
  'best-practices': ['Working principles', '做事原则'], pitfalls: ['Common pitfalls', '避坑提醒'],
  corrections: ['Corrections', '纠正记录'], environment: ['Computer environment', '本机环境'],
};
const kinds: Record<string, [string, string]> = {
  facts: ['Facts', '事实信息'], howto: ['How-to', '操作方法'], pitfalls: ['Pitfalls', '避坑提醒'],
  judgment: ['Judgment criteria', '判断依据'], decisions: ['Decision record', '决策记录'],
  preference: ['User preference', '用户偏好'],
};
const origins: Record<string, [string, string]> = {
  correction: ['User correction', '用户纠正'], recurrence: ['Repeated observation', '重复出现'],
  mined: ['Conversation review', '会话整理'], capture: ['Agent note', 'Agent 记录'], self: ['HQ observation', 'HQ 观察'],
};
const uses: Record<string, [string, string]> = {
  hq: ['HQ standing rules', 'HQ 固定规则'], machine: ['Agents on this computer', '本机 Agent'],
  repo: ['Agents in one project', '指定项目的 Agent'], everyone: ['gtmux product feedback', 'gtmux 产品改进建议'],
};
const word = (table: Record<string, [string, string]>, value: string, zh: boolean) => table[value]?.[zh ? 1 : 0] ?? value;
export const knowledgeTopic = (value: string, zh: boolean) => word(topics, value, zh);
/** Humanize unmapped kebab/snake topic slugs on display while keeping known topic translations. */
export function formatTopicDisplay(value: string, zh: boolean): string {
  if (topics[value]) return topics[value][zh ? 1 : 0];
  const cleaned = value.replace(/[-_]+/g, ' ').trim();
  if (!cleaned) return value;
  return cleaned.charAt(0).toUpperCase() + cleaned.slice(1);
}
export function isStandingKnowledgeUse(e: KnowledgeEntry): boolean {
  return !!(e.audience || e.promoted_at || e.landed_at);
}
export function standingRulesExplanation(zh: boolean): string {
  return zh
    ? '已提升并写入 HQ 或本机 Agent 指令文件，每次新会话自动生效；其余知识保留在库中，由 HQ 按需检索参考。'
    : 'Promoted into HQ or local agent instruction files and loaded automatically in every new session. All other knowledge stays in the library for HQ to look up on demand.';
}
export type KnowledgeTopicIconName = Extract<
  IconName,
  | 'topicCorrections'
  | 'topicPitfalls'
  | 'topicWorkflows'
  | 'topicBestPractices'
  | 'topicEnvironment'
  | 'topicAccounts'
  | 'topicCustom'
>;
export interface KnowledgeTopicVisual {
  icon: KnowledgeTopicIconName;
  lightInk: string;
  lightBg: string;
  lightBorder: string;
  darkInk: string;
  darkBg: string;
  darkBorder: string;
}
// Restrained low-saturation topic tints intentionally distinct from DESIGN §9 status colors.
const TOPIC_VISUALS: Record<string, KnowledgeTopicVisual> = {
  corrections: {
    icon: 'topicCorrections',
    lightInk: '#9A3B52',
    lightBg: 'rgba(154,59,82,0.10)',
    lightBorder: 'rgba(154,59,82,0.22)',
    darkInk: '#E39DAE',
    darkBg: 'rgba(227,157,174,0.14)',
    darkBorder: 'rgba(227,157,174,0.28)',
  },
  pitfalls: {
    icon: 'topicPitfalls',
    lightInk: '#8F571C',
    lightBg: 'rgba(143,87,28,0.10)',
    lightBorder: 'rgba(143,87,28,0.22)',
    darkInk: '#DFB17A',
    darkBg: 'rgba(223,177,122,0.14)',
    darkBorder: 'rgba(223,177,122,0.28)',
  },
  workflows: {
    icon: 'topicWorkflows',
    lightInk: '#2F5E8E',
    lightBg: 'rgba(47,94,142,0.10)',
    lightBorder: 'rgba(47,94,142,0.22)',
    darkInk: '#8BB5DF',
    darkBg: 'rgba(139,181,223,0.14)',
    darkBorder: 'rgba(139,181,223,0.28)',
  },
  'best-practices': {
    icon: 'topicBestPractices',
    lightInk: '#3B6B52',
    lightBg: 'rgba(59,107,82,0.10)',
    lightBorder: 'rgba(59,107,82,0.22)',
    darkInk: '#8BC4A6',
    darkBg: 'rgba(139,196,166,0.14)',
    darkBorder: 'rgba(139,196,166,0.28)',
  },
  environment: {
    icon: 'topicEnvironment',
    lightInk: '#6B4E8E',
    lightBg: 'rgba(107,78,142,0.10)',
    lightBorder: 'rgba(107,78,142,0.22)',
    darkInk: '#BBA4DC',
    darkBg: 'rgba(187,164,220,0.14)',
    darkBorder: 'rgba(187,164,220,0.28)',
  },
  accounts: {
    icon: 'topicAccounts',
    lightInk: '#496570',
    lightBg: 'rgba(73,101,112,0.10)',
    lightBorder: 'rgba(73,101,112,0.22)',
    darkInk: '#97B8C4',
    darkBg: 'rgba(151,184,196,0.14)',
    darkBorder: 'rgba(151,184,196,0.28)',
  },
};
const CUSTOM_TOPIC_VISUAL: KnowledgeTopicVisual = {
  icon: 'topicCustom',
  lightInk: '#565E6B',
  lightBg: 'rgba(86,94,107,0.10)',
  lightBorder: 'rgba(86,94,107,0.22)',
  darkInk: '#B0B6C2',
  darkBg: 'rgba(176,182,194,0.14)',
  darkBorder: 'rgba(176,182,194,0.28)',
};
export function knowledgeTopicVisual(topic: string): KnowledgeTopicVisual {
  return TOPIC_VISUALS[topic] ?? CUSTOM_TOPIC_VISUAL;
}
export function knowledgeTopicColors(topic: string, pal: Palette): {ink: string; bg: string; border: string} {
  const v = knowledgeTopicVisual(topic);
  const isLight = pal.bg.toLowerCase() === '#f2f2f7' || pal.bg.toLowerCase() === '#ffffff';
  return isLight
    ? {ink: v.lightInk, bg: v.lightBg, border: v.lightBorder}
    : {ink: v.darkInk, bg: v.darkBg, border: v.darkBorder};
}
export const knowledgeKind = (value: string, zh: boolean) => word(kinds, value, zh);
export const knowledgeProvenance = (value: string, zh: boolean) => word(origins, value, zh);
export const knowledgeUse = (value: string, zh: boolean) => word(uses, value, zh);

export function knowledgeUsage(e: KnowledgeEntry, zh: boolean): {title: string; state: string; explanation: string; line: string} {
  const pending = !!e.promoted_at && !e.landed_at;
  let title: string, state = '', explanation: string;
  if (!e.audience || !uses[e.audience]) {
    const unknown = pending || !!e.landed_at || !!e.audience;
    title = unknown ? (zh ? '用途待确认' : 'Use not recorded') : (zh ? 'HQ 按需查阅' : 'HQ reference');
    explanation = unknown
      ? (zh ? '这条旧记录没有注明可识别的用途。请先核对应用记录，再选择新的使用方案。' : 'This older record has no recognized use. Review its destination before choosing a new plan.')
      : (zh ? '仅存在知识库里，HQ 查资料或派活时按需读取，未写入固定规则文件。' : 'Stored in the knowledge base for HQ to look up on demand; not written to any standing rule file.');
  } else {
    title = knowledgeUse(e.audience, zh);
    state = pending ? (e.audience === 'everyone' ? (zh ? '待完成反馈' : 'Feedback to complete') : (zh ? '待完成写入' : 'Write pending'))
      : e.landed_at ? (zh ? '已记录应用' : 'Application recorded') : (zh ? '已指定用途' : 'Use selected');
    explanation = pending
      ? e.audience === 'everyone'
        ? (zh ? '生成一条发给 gtmux GitHub 的 Issue 草稿，等你确认后再提交；只带这一条内容，不会上传其他知识。' : 'Prepares a prefilled GitHub Issue draft for gtmux (only this entry); does not publish until you submit it.')
        : e.audience === 'hq'
          ? (zh ? '写入 HQ 的 LOCAL.md，HQ 每次启动都会读。适合规定 HQ 怎么派活、怎么汇报、什么事必须先问你。' : 'Writes to HQ’s LOCAL.md so HQ reads it on every start. Best for how HQ delegates, reports, and when it must ask you first.')
          : e.audience === 'repo'
            ? (zh ? '写入指定代码仓库的 AGENTS.md（不会自动 git commit）。适合这个仓库专属的构建命令、测试步骤和代码规范。' : 'Writes into the chosen repository’s AGENTS.md (without committing). Best for that repo’s build, test, and coding conventions.')
            : (zh ? '同步到这台电脑各 Agent 的全局规则文件（如 ~/.claude/CLAUDE.md、~/.codex/AGENTS.md），新开会话即生效。适合代理、别名、环境坑这类整机通用提醒。' : 'Syncs into this computer’s global agent instruction files (such as ~/.claude/CLAUDE.md and ~/.codex/AGENTS.md) for new sessions. Best for machine-wide quirks like proxies, shell aliases, or local tools.')
      : (zh ? '已记录写入位置（见下方详情）。正在运行的会话需重开才会读到新规则；产品建议以 GitHub 实际合入为准。' : 'Destination recorded below. Running sessions may need to restart to load updated files, and product feedback does not confirm a release.');
  }
  return {title, state, explanation, line: state ? `${title} · ${state}` : title};
}

export type StandingRuleScope = 'hq' | 'machine' | 'repo';

export interface StandingRuleScopeCard {
  key: StandingRuleScope;
  title: string;
  subtitle: string;
}

export function standingRuleScopeCards(sensitive: boolean, zh: boolean): StandingRuleScopeCard[] {
  const hqCard: StandingRuleScopeCard = {
    key: 'hq',
    title: zh ? '仅 HQ' : 'HQ only',
    subtitle: zh
      ? '写入 HQ 的 LOCAL.md，约束 HQ 派活、汇报与请示方式。'
      : "Governs how HQ delegates, reports, and asks you first (writes to HQ LOCAL.md).",
  };
  if (sensitive) return [hqCard];
  return [
    hqCard,
    {
      key: 'machine',
      title: zh ? '本机全部 Agent' : 'All local agents',
      subtitle: zh
        ? '同步到本机各 Agent 全局规则（CLAUDE.md、AGENTS.md 等），新会话自动生效。'
        : 'Syncs to global agent rules (CLAUDE.md, AGENTS.md, etc.) for new sessions.',
    },
    {
      key: 'repo',
      title: zh ? '仅指定项目' : 'Single repository',
      subtitle: zh
        ? '写入指定项目仓库的 AGENTS.md（不会自动提交）。'
        : "Writes to a chosen repo's AGENTS.md (no auto-commit).",
    },
  ];
}

export function defaultKnowledgeReason(
  kind: 'promote' | 'feedback' | 'retire' | 'withdraw' | 'dismiss',
  audience?: string,
): string {
  if (kind === 'feedback' || (kind === 'promote' && audience === 'everyone')) {
    return 'Prepared gtmux product feedback';
  }
  if (kind === 'promote') return 'Applied as standing rule';
  if (kind === 'retire') return 'Retired as no longer applicable';
  if (kind === 'withdraw') return 'Withdrawn pending rule';
  return 'Dismissed captured note';
}

export function knowledgeRefinePrompt(entryID: string, title: string, zh: boolean): string {
  const cleanTitle = title.trim();
  if (zh) {
    return `请精炼整理知识条目 ${entryID}${cleanTitle ? `（${cleanTitle}）` : ''}：改为两段式结构——顶部保留 2–3 条简明核心规则，其余历史排查经过与出处归并到「## 证据与历史」（最多保留 3 条代表性记录）；若该条目已随版本修复或不再适用，请直接建议退休并说明原因。`;
  }
  return `Please refine knowledge entry ${entryID}${cleanTitle ? ` (${cleanTitle})` : ''} into two parts: top 2–3 concise core rules, with remaining incident logs and citations consolidated under '## Evidence & history' (at most 3 representative entries). If it is already obsolete or fixed in a newer version, recommend retiring it with a brief reason.`;
}
