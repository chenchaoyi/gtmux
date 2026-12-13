// rowSheetModel — what a long-press on a radar row should say, as data.
//
// Kept apart from the rendering because the interesting part is not the layout: it is
// that the radar carries FOUR different kinds of thing (an agent in tmux, a session
// sensed outside tmux, a plain pane someone promoted onto the list, a session that ended
// on an error) and the alert this replaces gave all four the same two lines — the agent
// name and the task, both already on the row that was pressed. For two of those kinds
// that is not merely terse, it is wrong: a sensed session cannot be jumped to, and a
// plain pane has no agent status to report.

import {Agent, primary, secondary, nativeEvidenceLabel} from '../api/types';
import {Lang, statusLabel} from '../i18n';
import {buildPaneAskPrompt} from './hqPrompt';

// The actions are what you can DO to a session from the list, ordered by how often you
// would want to. The first set this sheet shipped with was ranked the other way round:
// `open` (which is just tapping the row), `copy the jump command` (paste it where? you
// are holding a phone, away from the server), `jump on the server` (same), and `see the
// changes` — three of four worth nothing to someone standing in a kitchen.
//
// What a phone is actually for here is unblocking: a session that is waiting wants an
// answer, and every session sometimes wants "carry on" or "stop". Those are one tap away
// now instead of two screens.
export type SheetActionKey = 'reply' | 'continue' | 'stop' | 'ask-hq' | 'diff' | 'jump' | 'follow' | 'review';

export type SheetGroup = 'answer' | 'go' | 'drive' | 'look';

export interface SheetAction {
  key: SheetActionKey;
  group: SheetGroup;
  title: string;
  sub: string;
  // A disabled action still appears, WITH its reason. Hiding it would leave the reader
  // wondering whether they missed it; offering it broken is worse than both.
  disabled?: boolean;
}

export interface RowSheetModel {
  kind: 'agent' | 'native' | 'watched';
  // The anchor: WHERE this session is, in the form every surface uses (`session · %pane`).
  // It is deliberately not the agent's name. The avatar beside it already identifies the
  // tool, and spending the largest type on the page repeating that leaves the reader
  // with a heading they learned nothing from.
  anchor: string;
  // Project and branch, when there are any. A quiet second line, not a block of its own:
  // it is context for the task, not a record to study.
  where?: string;
  // Absent for a watched plain pane: it carries no agent status, and rendering "idle"
  // for it would invent one.
  status?: string;
  task?: string;
  error?: string;
  background?: string;
  // True when this session is blocked on the user. The sheet then fetches the pane's
  // numbered choices and leads with them: the options ARE the question in the form the
  // reader can act on, and the radar row carries no ask text of its own (that field
  // belongs to the digest, not to /api/agents).
  blocked?: boolean;
  actions: SheetAction[];
}

export function humanSince(since: number | undefined, nowSecs: number, lang: Lang): string {
  if (!since) return '';
  const s = Math.max(0, nowSecs - since);
  const zh = lang === 'zh';
  if (s < 60) return zh ? `${s} 秒` : `${s}s`;
  if (s < 3600) return zh ? `${Math.floor(s / 60)} 分钟` : `${Math.floor(s / 60)}m`;
  if (s < 86400) return zh ? `${Math.floor(s / 3600)} 小时` : `${Math.floor(s / 3600)}h`;
  return zh ? `${Math.floor(s / 86400)} 天` : `${Math.floor(s / 86400)}d`;
}

/** Structured HQ prefill prompt when asking HQ about a radar pane. */
export function askHQPromptForPane(paneId: string, lang: Lang): string {
  return buildPaneAskPrompt({paneID: paneId, zh: lang === 'zh'});
}

export function buildRowSheet(a: Agent, lang: Lang, nowSecs: number, opts?: {allowReview?: boolean}): RowSheetModel {
  const zh = lang === 'zh';
  const native = a.source === 'native';
  const watched = !!a.watched;
  const kind: RowSheetModel['kind'] = watched ? 'watched' : native ? 'native' : 'agent';

  // Identity leads with the pane id wherever there is one. Names are a gloss and the id
  // is the anchor: two panes running one project are indistinguishable once a row
  // truncates their titles, which is the reason the share picker leads with `%N` too.
  const anchor = native
    ? (primary(a) || a.agent)
    : (a.session ? `${a.session} · ${a.pane_id}` : a.pane_id);
  const whereParts = [a.project, a.branch].filter(Boolean);
  if (native && nativeEvidenceLabel(a, lang)) whereParts.push(nativeEvidenceLabel(a, lang));
  if (native) whereParts.unshift(zh ? '不在 tmux 里' : 'not in tmux');
  if (native && (a.current_client || a.client === 'chatgpt_desktop' || a.client === 'terminal')) {
    whereParts.splice(1, 0, secondary(a, lang));
  }

  const dur = a.since_uncertain ? '' : humanSince(a.since || a.activity_at, nowSecs, lang);
  let status: string | undefined;
  if (!watched) {
    // One sentence, not two facts joined by a middle dot. "等输入 · 4 分钟" made the
    // reader put them together; "等你 4 分钟了" is the answer to the question that made
    // them long-press a red row (2026-09-10).
    status = statusLabel(a.status, lang);
    if (a.error) status = zh ? '出错' : 'errored';
    if (dur) {
      if (a.error) status = zh ? `出错，${dur}前` : `errored ${dur} ago`;
      else if (a.status === 'waiting') status = zh ? `等你 ${dur}了` : `waiting on you for ${dur}`;
      else if (a.status === 'working') status = zh ? `跑了 ${dur}` : `running for ${dur}`;
      else if (a.status === 'idle') status = zh ? `${dur}前结束` : `finished ${dur} ago`;
      else status += ` · ${dur}`;
    }
  }

  const actions: SheetAction[] = [];
  if (native && (a.current_client === 'unconfirmed' || a.client === 'chatgpt_desktop') && a.session_id && a.follow) {
    actions.push({key: 'follow', group: 'look', title: zh ? '跟进设置' : 'Follow settings', sub: a.follow.hq ? (zh ? 'HQ 跟进中' : 'HQ following') : (zh ? '未开启 HQ 跟进' : 'HQ off')});
  }
  const waiting = a.status === 'waiting';

  // ANSWER — only when there is something to answer. A session blocked on you is the one
  // case where the phone can finish the job rather than route you to the server.
  if (waiting && !native) {
    actions.push({
      key: 'reply',
      group: 'answer',
      // The numbered choices are their own block above this; naming this one "Answer it"
      // said the same thing twice and hid what it actually does.
      title: zh ? '自己写一句' : 'Write your own',
      sub: zh ? '打开会话并编写回复' : 'Open the session to write a custom reply',
    });
  }

  // GO — take it over on the server. Ranked SECOND, not last (2026-09-03): the first cut
  // put it at the bottom on the argument that jumping is useless to someone away from
  // their desk, and the commander's answer was that the phone IS the remote control for
  // the server's terminal, which is one of the things gtmux was built to be. It is also the
  // only action that means the same thing in every state. Buried under five rows on a
  // sheet that scrolls, it read as removed.
  actions.push({
    key: 'jump',
    group: 'go',
    title: zh ? '在电脑上显示' : 'Show on computer',
    sub: native
      ? (zh ? '不在 tmux 里，切不过去' : 'Not in tmux, so there is nowhere to switch to')
      : (zh ? `切换电脑终端至 ${a.pane_id}` : `Switches the computer’s terminal to ${a.pane_id}`),
    disabled: native,
  });

  // DRIVE — the two things anyone says to an agent most often.
  if (!native && !watched) {
    actions.push({
      key: 'continue',
      group: 'drive',
      title: zh ? '让它继续' : 'Tell it to carry on',
      sub: zh ? '发送「继续」并回车' : 'Sends "continue" and Enter',
    });
    actions.push({
      key: 'stop',
      group: 'drive',
      title: zh ? '打断它' : 'Interrupt it',
      sub: zh ? '发送 Esc，停掉当前这一轮' : 'Sends Esc, stopping the current turn',
    });
    actions.push({
      key: 'ask-hq',
      group: 'drive',
      title: zh ? '问 HQ' : 'Ask HQ',
      sub: zh ? `打开 HQ，开头填好 ${a.pane_id}` : `Opens HQ with ${a.pane_id} filled in`,
    });
  }

  // LOOK — read-only & human review state, last.
  if (opts?.allowReview && !native && a.pane_id) {
    actions.push({
      key: 'review',
      group: 'look',
      title: a.needs_review
        ? (zh ? '标为已看' : 'Mark as read')
        : (zh ? '标为待回看' : 'Mark as unread'),
      sub: a.needs_review
        ? (zh ? '清除此会话的待回看标记' : 'Clear the review marker on this session')
        : (zh ? '手动钉住待回看，打开会话不会自动清除' : 'Pin for later review (persists across open)'),
    });
  }
  if (a.branch && !native) {
    actions.push({
      key: 'diff',
      group: 'look',
      title: zh ? '看改动' : 'See the changes',
      sub: zh ? `${a.branch} 上未提交的改动` : `Uncommitted changes on ${a.branch}`,
    });
  }

  return {
    kind,
    anchor,
    where: whereParts.length > 0 ? whereParts.join(' · ') : undefined,
    status,
    task: watched ? undefined : primary(a),
    error: a.error && a.error_text ? a.error_text : undefined,
    background: a.bg && a.bg_text ? a.bg_text : undefined,
    blocked: a.status === 'waiting' && a.source !== 'native',
    actions,
  };
}

/**
 * groupsOf splits the action list into its declared groups, in the list's own order.
 *
 * Every action already carries a `group` — the model has always known that interrupting a
 * turn and reading a diff are different kinds of thing. The sheet drew them as one wall,
 * so the difference was invisible (2026-09-10). This only makes the existing grouping
 * visible; it never reorders, because the order encodes a decision of its own (jump is
 * second on purpose — 2026-09-03).
 */
export function groupsOf(actions: SheetAction[]): SheetAction[][] {
  const out: SheetAction[][] = [];
  for (const a of actions) {
    const last = out[out.length - 1];
    if (last && last[0].group === a.group) last.push(a);
    else out.push([a]);
  }
  return out;
}
