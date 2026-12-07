import {KnowledgeEntry} from '../api/client';

// Display vocabulary only. Wire values and authorization stay in the existing API.
const topics: Record<string, [string, string]> = {
  accounts: ['Accounts and services', '账号与服务'], workflows: ['Workflows', '操作流程'],
  'best-practices': ['Working principles', '做事原则'], pitfalls: ['Common pitfalls', '避坑提醒'],
  corrections: ['Corrections', '纠正记录'], environment: ['Computer environment', '本机环境'],
};
const kinds: Record<string, [string, string]> = {
  facts: ['Facts', '事实信息'], howto: ['How-to', '操作方法'], pitfalls: ['Pitfalls', '避坑提醒'],
  judgment: ['Judgment criteria', '判断依据'], decisions: ['Decision record', '决策记录'],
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
