// Pure helpers for BoardSheet: multi-term case-insensitive search across decisions,
// sections, and ### entries; live-pane extraction and priority ordering; and single-pane
// ID recognition for stacked table row jump actions.

import {
  BoardDecision,
  BoardExtraSection,
  BoardHandoffGroup,
  BoardPaneItem,
  BoardStandingItem,
  BoardStructured,
  BoardUntrackedPane,
} from '../api/client';
import {Agent, StatusName} from '../api/types';
import {statusRank} from '../ui/theme';
import {AskItem, askHead, BoardSection} from './boardSections';

export interface BoardLivePane {
  paneId: string;
  label: string;
  status: StatusName;
  errored?: boolean;
}

export interface FilteredBoard {
  askItems: AskItem[];
  askBodyMatched: boolean;
  outline: BoardSection[];
  autoOpenKeys: Set<string>;
}

const PANE_REF_RE = /%(\d+)(?![A-Za-z0-9_])/g;
const PREV_DISALLOWED_RE = /[A-Za-z0-9_/?=&%]/;
const SINGLE_PANE_HEAD_RE = /^`?(%\d+)`?$/;

/**
 * Cap synchronous ### child auto-expansion during broad searches so a 1-character
 * query does not mount dozens of heavy Markdown trees in one frame.
 */
export const MAX_AUTO_EXPAND_CHILDREN = 5;

/**
 * Extracts a single pane ID (e.g. "%12") from a stacked table row's head cell.
 * Ignores retired rows ("已回收 %25") and multi-pane groups ("%4,%6,%9").
 */
export function extractPaneId(headText: string): string | null {
  const match = SINGLE_PANE_HEAD_RE.exec(headText.trim());
  return match ? match[1] : null;
}

/**
 * Collects live panes mentioned anywhere on the board, matched against current agents,
 * deduplicated, and ordered with waiting panes first, then working, idle, running.
 * Excludes supervisor and native non-tmux sessions and ignores URL percent-encodings.
 */
export function extractBoardLivePanes(
  sections: BoardSection[],
  agents: Agent[] | undefined,
): BoardLivePane[] {
  if (!agents || agents.length === 0 || sections.length === 0) return [];
  const byPane = new Map<string, Agent>();
  for (const agent of agents) {
    if (agent.pane_id && agent.role !== 'supervisor' && agent.source !== 'native') {
      byPane.set(agent.pane_id, agent);
    }
  }
  if (byPane.size === 0) return [];

  const seen = new Set<string>();
  const scan = (text: string) => {
    if (!text || !text.includes('%')) return;
    PANE_REF_RE.lastIndex = 0;
    let m: RegExpExecArray | null;
    while ((m = PANE_REF_RE.exec(text)) !== null) {
      if (m.index > 0 && PREV_DISALLOWED_RE.test(text[m.index - 1])) continue;
      const id = `%${m[1]}`;
      if (byPane.has(id)) seen.add(id);
    }
  };
  const walk = (list: BoardSection[]) => {
    for (const s of list) {
      scan(s.title);
      scan(s.body);
      walk(s.children);
    }
  };
  walk(sections);

  const out: BoardLivePane[] = [];
  for (const id of seen) {
    const a = byPane.get(id)!;
    const label = a.session || a.project || a.agent || id;
    out.push({paneId: id, label, status: a.status, errored: Boolean(a.error)});
  }
  out.sort((a, b) => {
    const r = statusRank[a.status] - statusRank[b.status];
    if (r !== 0) return r;
    return Number(a.paneId.slice(1)) - Number(b.paneId.slice(1));
  });
  return out;
}

function queryTerms(rawQuery: string): string[] {
  return rawQuery
    .trim()
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean);
}

function matchesAllTerms(terms: string[], ...fields: string[]): boolean {
  if (terms.length === 0) return true;
  const hay = fields.join('\n').toLowerCase();
  return terms.every(term => hay.includes(term));
}

/**
 * Filters the quick-jump live pane strip against a multi-term query so matching
 * panes remain one tap away during search.
 */
export function filterBoardLivePanes(
  panes: BoardLivePane[],
  rawQuery: string,
): BoardLivePane[] {
  const terms = queryTerms(rawQuery);
  if (terms.length === 0) return panes;
  return panes.filter(p => matchesAllTerms(terms, p.paneId, p.label, p.status));
}

/**
 * Filters the board's lifted decision items and outline sections/entries against
 * a whitespace-split, case-insensitive multi-term query. Returns keys that should
 * auto-expand while the search is active.
 */
export function filterBoardOutline(
  outline: BoardSection[],
  askSection: BoardSection | null,
  items: AskItem[],
  rawQuery: string,
): FilteredBoard {
  const terms = queryTerms(rawQuery);
  if (terms.length === 0) {
    return {
      askItems: items,
      askBodyMatched: !!askSection && askSection.body.trim() !== '',
      outline,
      autoOpenKeys: new Set(),
    };
  }
  const matchedAskItems = items.filter(item =>
    matchesAllTerms(terms, item.text, item.group, `#${item.n}`, item.n),
  );
  const askBodyMatched =
    items.length === 0 &&
    !!askSection &&
    matchesAllTerms(terms, askSection.title, askSection.body);

  const autoOpenKeys = new Set<string>();
  const filteredOutline: BoardSection[] = [];
  for (const sec of outline) {
    const secHit = matchesAllTerms(terms, sec.title, sec.body);
    const matchedChildren = sec.children.filter(kid =>
      matchesAllTerms(terms, sec.title, kid.title, kid.body),
    );
    if (secHit || matchedChildren.length > 0) {
      autoOpenKeys.add(sec.key);
      if (matchedChildren.length <= MAX_AUTO_EXPAND_CHILDREN) {
        for (const kid of matchedChildren) autoOpenKeys.add(kid.key);
      }
      filteredOutline.push({
        ...sec,
        children: matchedChildren.length > 0 ? matchedChildren : secHit ? sec.children : [],
      });
    }
  }
  return {
    askItems: matchedAskItems,
    askBodyMatched,
    outline: filteredOutline,
    autoOpenKeys,
  };
}

export type BoardFilter = 'all' | 'attention' | 'active' | 'idle' | 'handoffs';

export const PANE_CATEGORY_RANK: Record<string, number> = {
  attention: 0,
  active: 1,
  supervisor: 2,
  idle: 3,
  gone: 4,
  shell: 5,
  reaped: 6,
};

const MAX_AUTO_EXPAND_STRUCTURED = 12;

function paneNumericId(item: BoardPaneItem): number {
  const id = item.pane_id ?? item.pane_ids?.[0] ?? '';
  const m = /^%(\d+)$/.exec(id.trim());
  return m ? Number(m[1]) : Number.MAX_SAFE_INTEGER;
}

/**
 * Sorts structured board panes by executive urgency:
 * attention -> active -> supervisor -> idle -> gone -> shell -> reaped.
 */
export function sortBoardPanes(panes: BoardPaneItem[]): BoardPaneItem[] {
  return panes.slice().sort((a, b) => {
    const rankDiff = (PANE_CATEGORY_RANK[a.category] ?? 9) - (PANE_CATEGORY_RANK[b.category] ?? 9);
    if (rankDiff !== 0) return rankDiff;
    if (a.live_present !== b.live_present) return a.live_present ? -1 : 1;
    const numDiff = paneNumericId(a) - paneNumericId(b);
    if (numDiff !== 0) return numDiff;
    return a.id.localeCompare(b.id);
  });
}

/**
 * Splits structured panes into primary fleet posture cards and tucked-away drawers
 * (shell/utility and reaped), deduplicating reaped entries by ID.
 */
export function partitionBoardPanes(structured: BoardStructured): {
  primaryPanes: BoardPaneItem[];
  shellPanes: BoardPaneItem[];
  reapedPanes: BoardPaneItem[];
} {
  const primary: BoardPaneItem[] = [];
  const shell: BoardPaneItem[] = [];
  const reapedMap = new Map<string, BoardPaneItem>();

  for (const pane of structured.panes ?? []) {
    if (pane.category === 'reaped' || pane.is_reaped) {
      reapedMap.set(pane.id, pane);
    } else if (pane.category === 'shell') {
      shell.push(pane);
    } else {
      primary.push(pane);
    }
  }
  for (const pane of structured.reaped ?? []) {
    if (!reapedMap.has(pane.id)) reapedMap.set(pane.id, pane);
  }

  return {
    primaryPanes: sortBoardPanes(primary),
    shellPanes: sortBoardPanes(shell),
    reapedPanes: sortBoardPanes([...reapedMap.values()]),
  };
}

export interface FilteredStructuredBoard {
  decisions: BoardDecision[];
  primaryPanes: BoardPaneItem[];
  shellPanes: BoardPaneItem[];
  reapedPanes: BoardPaneItem[];
  untrackedPanes: BoardUntrackedPane[];
  handoffs: BoardHandoffGroup[];
  standing: BoardStandingItem[];
  extraSections: BoardExtraSection[];
  autoExpandPaneIds: Set<string>;
  autoExpandHandoffGroupIds: Set<string>;
  autoExpandHandoffEntryIds: Set<string>;
  autoExpandShell: boolean;
  autoExpandReaped: boolean;
  hasMatches: boolean;
}

function paneMatchesFilter(pane: BoardPaneItem, filter: BoardFilter): boolean {
  if (filter === 'all') return true;
  if (filter === 'attention') {
    return pane.category === 'attention' || pane.live_status === 'waiting' || Boolean(pane.live_error);
  }
  if (filter === 'active') {
    return pane.category === 'active' || pane.category === 'supervisor' || pane.live_status === 'working';
  }
  if (filter === 'idle') {
    return pane.category === 'idle' || pane.category === 'gone' || pane.category === 'shell' || pane.category === 'reaped' || Boolean(pane.is_reaped);
  }
  return false;
}

function untrackedMatchesFilter(pane: BoardUntrackedPane, filter: BoardFilter): boolean {
  if (filter === 'all') return true;
  if (filter === 'attention') return pane.status === 'waiting';
  if (filter === 'active') return pane.status === 'working';
  if (filter === 'idle') return pane.status !== 'waiting' && pane.status !== 'working';
  return false;
}

function paneMatchesTerms(pane: BoardPaneItem, terms: string[]): boolean {
  return matchesAllTerms(
    terms,
    pane.pane_id ?? '',
    (Array.isArray(pane.pane_ids) ? pane.pane_ids : []).join(' '),
    pane.loc ?? '',
    pane.doing ?? '',
    pane.headline ?? '',
    pane.state ?? '',
    pane.dispatched_by ?? '',
    pane.your_call ?? '',
    pane.lesson ?? '',
    pane.live_agent ?? '',
    pane.live_status ?? '',
    pane.live_error ?? '',
    pane.category ?? '',
  );
}

/**
 * Filters a structured executive board by quick filter pill and multi-term search query.
 * When search is active, returns matching pane IDs and handoff group/entry IDs to
 * auto-expand so matched details are immediately visible without extra taps.
 */
export function filterStructuredBoard(
  structured: BoardStructured,
  filter: BoardFilter,
  rawQuery: string,
): FilteredStructuredBoard {
  const terms = queryTerms(rawQuery);
  const searching = terms.length > 0;
  const {primaryPanes: allPrimary, shellPanes: allShell, reapedPanes: allReaped} =
    partitionBoardPanes(structured);

  const includeDecisions = filter === 'all' || filter === 'attention';
  const decisions = includeDecisions
    ? (structured.decisions ?? []).filter(d =>
        matchesAllTerms(
          terms,
          d.headline ?? '',
          d.detail ?? '',
          d.group ?? '',
          `#${d.number}`,
          String(d.number),
          d.matter_id ?? '',
        ),
      )
    : [];

  const primaryPanes = allPrimary.filter(
    p => paneMatchesFilter(p, filter) && paneMatchesTerms(p, terms),
  );
  const shellPanes = allShell.filter(
    p => paneMatchesFilter(p, filter) && paneMatchesTerms(p, terms),
  );
  const reapedPanes = allReaped.filter(
    p => paneMatchesFilter(p, filter) && paneMatchesTerms(p, terms),
  );
  const untrackedPanes = (structured.untracked_panes ?? []).filter(
    u =>
      untrackedMatchesFilter(u, filter) &&
      matchesAllTerms(terms, u.pane_id, u.loc ?? '', u.agent ?? '', u.status ?? '', u.task ?? ''),
  );

  const includeHandoffs = filter === 'all' || filter === 'handoffs';
  const handoffs: BoardHandoffGroup[] = [];
  const autoExpandHandoffGroupIds = new Set<string>();
  const autoExpandHandoffEntryIds = new Set<string>();

  if (includeHandoffs) {
    for (const group of structured.handoffs ?? []) {
      const safeEntries = Array.isArray(group.entries) ? group.entries : [];
      if (!searching) {
        handoffs.push(group.entries === safeEntries ? group : {...group, entries: safeEntries});
        continue;
      }
      const groupHit = matchesAllTerms(terms, group.title ?? '', group.date ?? '', group.body ?? '');
      const matchedEntries = safeEntries.filter(entry =>
        matchesAllTerms(
          terms,
          group.title ?? '',
          group.date ?? '',
          entry.time ?? '',
          entry.headline ?? '',
          entry.body ?? '',
          (Array.isArray(entry.panes) ? entry.panes : []).join(' '),
        ),
      );
      if (groupHit || matchedEntries.length > 0) {
        const keptEntries = matchedEntries.length > 0 ? matchedEntries : safeEntries;
        handoffs.push({...group, entries: keptEntries});
        autoExpandHandoffGroupIds.add(group.id);
        for (const entry of matchedEntries) {
          if (autoExpandHandoffEntryIds.size < MAX_AUTO_EXPAND_STRUCTURED) {
            autoExpandHandoffEntryIds.add(entry.id);
          }
        }
      }
    }
  }

  const includeStanding = filter === 'all';
  const standing = includeStanding
    ? (structured.standing ?? []).filter(s => matchesAllTerms(terms, s.label ?? '', s.body ?? ''))
    : [];
  const extraSections = includeStanding
    ? (structured.extra_sections ?? []).filter(s => matchesAllTerms(terms, s.title ?? '', s.body ?? ''))
    : [];

  const autoExpandPaneIds = new Set<string>();
  if (searching) {
    for (const pane of [...primaryPanes, ...shellPanes, ...reapedPanes]) {
      if (autoExpandPaneIds.size < MAX_AUTO_EXPAND_STRUCTURED) {
        autoExpandPaneIds.add(pane.id);
      }
    }
  }

  const hasMatches =
    decisions.length > 0 ||
    primaryPanes.length > 0 ||
    shellPanes.length > 0 ||
    reapedPanes.length > 0 ||
    untrackedPanes.length > 0 ||
    handoffs.length > 0 ||
    standing.length > 0 ||
    extraSections.length > 0;

  return {
    decisions,
    primaryPanes,
    shellPanes,
    reapedPanes,
    untrackedPanes,
    handoffs,
    standing,
    extraSections,
    autoExpandPaneIds,
    autoExpandHandoffGroupIds,
    autoExpandHandoffEntryIds,
    autoExpandShell: searching && shellPanes.length > 0,
    autoExpandReaped: searching && reapedPanes.length > 0,
    hasMatches,
  };
}

/**
 * Converts a structured BoardDecision into an AskItem for unified HQ quote handoff.
 */
export function decisionToAskItem(decision: BoardDecision): AskItem {
  const text = decision.detail
    ? `${decision.headline}\n${decision.detail}`
    : decision.headline;
  return {
    n: String(decision.number),
    text,
    head: askHead(decision.headline),
    group: decision.group ?? '',
    suggests: Boolean(decision.has_suggestion),
  };
}

/**
 * Formats a freshness age in seconds for display when no pre-formatted age string is supplied.
 */
export function formatBoardAgeSec(ageSec: number, zh: boolean): string {
  const s = Math.max(0, Math.floor(ageSec));
  if (s < 60) return zh ? '刚刚更新' : 'updated just now';
  if (s < 3600) {
    const m = Math.floor(s / 60);
    return zh ? `${m} 分钟前更新` : `updated ${m}m ago`;
  }
  if (s < 86400) {
    const h = Math.floor(s / 3600);
    return zh ? `${h} 小时前更新` : `updated ${h}h ago`;
  }
  const d = Math.floor(s / 86400);
  return zh ? `${d} 天前更新` : `updated ${d}d ago`;
}
