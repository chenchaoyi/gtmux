import {Agent, primary} from '../api/types';
import {Lang, statusLabel} from '../i18n';

// Format the status segment in DetailScreen's compact header subtitle so idle sessions
// with in-flight background work (Claude Code or Antigravity) surface the same `⧗`
// background-running state shown on radar list rows.
export function detailHeaderStatusText(agent: Agent, lang: Lang): string {
  if (agent.status === 'idle' && agent.bg && !agent.error) {
    const count = agent.bg_count && agent.bg_count > 1 ? String(agent.bg_count) : '';
    return lang === 'zh' ? `⧗${count} 后台运行中` : `⧗${count} in the background`;
  }
  return statusLabel(agent.status, lang);
}

// Format the compact visual subtitle in DetailScreen's header. Because the
// adjacent AgentAvatar and StatusBadge already communicate agent brand and
// ordinary status (working/idle/waiting/error), omit those redundant words so
// project/session context and background-running counts get the full line width.
export function detailHeaderSubtitle(agent: Agent, lang: Lang, secondaryText: string): string {
  const parts: string[] = [];
  if (agent.status === 'idle' && agent.bg && !agent.error) {
    const count = agent.bg_count && agent.bg_count > 1 ? String(agent.bg_count) : '';
    parts.push(lang === 'zh' ? `⧗${count} 后台运行中` : `⧗${count} in the background`);
  }
  let ctx = secondaryText.trim();
  const agentName = (agent.agent || '').trim();
  if (ctx && agentName) {
    const dupPrefix = `${agentName} · `;
    if (ctx.startsWith(dupPrefix)) {
      ctx = ctx.slice(dupPrefix.length).trim();
    } else if (ctx === agentName) {
      ctx = '';
    }
  }
  if (ctx) {
    parts.push(ctx);
  }
  if (parts.length > 0) {
    return parts.join(' · ');
  }
  return agentName;
}

// Build the full detail alert body when tapping the compact 1-line DetailScreen header.
export function detailHeaderAlertBody(agent: Agent): string {
  const title = primary(agent);
  if (agent.error && agent.error_text) {
    return `${title}\n\n⚠ ${agent.error_text}`;
  }
  if (agent.bg && agent.bg_text) {
    return `${title}\n\n⧗ ${agent.bg_text}`;
  }
  return title;
}
