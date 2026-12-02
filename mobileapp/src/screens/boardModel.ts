// Pure helpers for BoardSheet: case-insensitive search across decisions, sections,
// and ### entries; live-pane extraction and priority ordering; and single-pane ID
// recognition for stacked table row jump actions.

import {Agent, StatusName} from '../api/types';
import {statusRank} from '../ui/theme';
import {AskItem, BoardSection} from './boardSections';

export interface BoardLivePane {
  paneId: string;
  label: string;
  status: StatusName;
}

export interface FilteredBoard {
  askItems: AskItem[];
  askBodyMatched: boolean;
  outline: BoardSection[];
  autoOpenKeys: Set<string>;
}

const PANE_REF_RE = /(?<![A-Za-z0-9_])%(\d+)(?![A-Za-z0-9_])/g;
const SINGLE_PANE_HEAD_RE = /^`?(%\d+)`?$/;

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
 */
export function extractBoardLivePanes(
  sections: BoardSection[],
  agents: Agent[] | undefined,
): BoardLivePane[] {
  if (!agents || agents.length === 0 || sections.length === 0) return [];
  const byPane = new Map<string, Agent>();
  for (const agent of agents) {
    if (agent.pane_id && agent.role !== 'supervisor') {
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
    out.push({paneId: id, label, status: a.status});
  }
  out.sort((a, b) => {
    const r = statusRank[a.status] - statusRank[b.status];
    if (r !== 0) return r;
    return Number(a.paneId.slice(1)) - Number(b.paneId.slice(1));
  });
  return out;
}

/**
 * Filters the board's lifted decision items and outline sections/entries against
 * a whitespace-trimmed case-insensitive query. Returns keys that should auto-expand
 * while the search is active.
 */
export function filterBoardOutline(
  outline: BoardSection[],
  askSection: BoardSection | null,
  items: AskItem[],
  rawQuery: string,
): FilteredBoard {
  const q = rawQuery.trim().toLowerCase();
  if (!q) {
    return {
      askItems: items,
      askBodyMatched: !!askSection && askSection.body.trim() !== '',
      outline,
      autoOpenKeys: new Set(),
    };
  }
  const has = (s: string) => s.toLowerCase().includes(q);
  const matchedAskItems = items.filter(
    item => has(item.text) || has(item.group) || has(`#${item.n}`) || has(item.n),
  );
  const askBodyMatched =
    items.length === 0 &&
    !!askSection &&
    (has(askSection.title) || has(askSection.body));

  const autoOpenKeys = new Set<string>();
  const filteredOutline: BoardSection[] = [];
  for (const sec of outline) {
    const secHit = has(sec.title) || has(sec.body);
    const matchedChildren = sec.children.filter(
      kid => has(kid.title) || has(kid.body),
    );
    if (secHit || matchedChildren.length > 0) {
      autoOpenKeys.add(sec.key);
      for (const kid of matchedChildren) autoOpenKeys.add(kid.key);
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
