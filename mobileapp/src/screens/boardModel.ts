// Pure helpers for BoardSheet: multi-term case-insensitive search across decisions,
// sections, and ### entries; live-pane extraction and priority ordering; and single-pane
// ID recognition for stacked table row jump actions.

import {Agent, StatusName} from '../api/types';
import {statusRank} from '../ui/theme';
import {AskItem, BoardSection} from './boardSections';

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
