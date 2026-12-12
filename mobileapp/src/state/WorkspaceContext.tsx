// WorkspaceContext — WHAT IS OPEN, as state (change ipad-universal-app, D4).
//
// A pane's detail, the HQ page or the All-panes browser is a selection. When hosted inside
// the adaptive SplitShell (`inlineSelection`), the selected reader stays mounted across
// compact ↔ regular transitions; non-inline compact callers fall back to `navigate`.
// Everything that opens something — a radar row, a push deep-link, the HQ page's
// "open session", a pane-browser row, a key command — calls `select()` and never
// addresses a shell directly.

import React, {createContext, useCallback, useContext, useMemo, useState} from 'react';
import {Agent, agentId} from '../api/types';
import {SizeClass} from '../ui/layout';

export type HQResourceRequest = {
  page: 'usage' | 'knowledge' | 'board' | 'insights';
  tab?: 'knowledge' | 'calibration';
  at: number;
};

export type Selection =
  | {kind: 'pane'; agent: Agent; mode?: 'chat' | 'terminal'; openDiff?: boolean}
  | {kind: 'hq'; agent: Agent; prefill?: string; openResource?: HQResourceRequest}
  | {kind: 'panes'};

export type Navigate = (route: 'Detail' | 'HQ' | 'Panes', params?: Record<string, unknown>) => void;

const WORKSPACE_ROUTES = new Set<string>(['Detail', 'HQ', 'Panes']);

export type SizeClassTransition =
  | {kind: 'noop'}
  | {kind: 'popToRadar'}
  | {kind: 'openSelection'; route: Parameters<Navigate>[0]; params: Record<string, unknown>};

/**
 * Computes the navigation action needed when the window crosses the compact ↔ regular
 * boundary (Stage Manager / Split View / Slide Over resize) so the open session never
 * gets stranded on a phone-only route or silently dropped back to the list.
 */
export function sizeClassTransitionAction(
  prevMode: SizeClass,
  nextMode: SizeClass,
  selection: Selection | null,
  currentRoute?: string,
): SizeClassTransition {
  if (prevMode === nextMode) return {kind: 'noop'};
  if (prevMode === 'compact' && nextMode === 'regular') {
    if (currentRoute && WORKSPACE_ROUTES.has(currentRoute)) {
      return {kind: 'popToRadar'};
    }
    return {kind: 'noop'};
  }
  if (prevMode === 'regular' && nextMode === 'compact') {
    if ((!currentRoute || currentRoute === 'Radar') && selection) {
      const [route, params] = routeFor(selection);
      return {kind: 'openSelection', route, params};
    }
    return {kind: 'noop'};
  }
  return {kind: 'noop'};
}

/** A split canvas starts with a worker when possible; HQ always uses its own page. */
export function initialSelection(agents: Agent[]): Selection | null {
  const first = agents.find(a => a.role !== 'supervisor') ?? agents[0];
  if (!first) return null;
  return first.role === 'supervisor' ? {kind: 'hq', agent: first} : {kind: 'pane', agent: first};
}

interface Workspace {
  mode: SizeClass;
  /** The selected workspace item, independent of the current window size. */
  selection: Selection | null;
  /** Monotonic counter incremented on explicit select() calls (not initial default). */
  selectionRevision: number;
  /** Sets the initial default selection when none exists yet without advancing selectionRevision. */
  initialize: (sel: Selection) => void;
  select: (sel: Selection) => void;
  /** The keyboard's cursor over the radar (a row id), on the compact shell where moving
   * it must not open anything. Null when the keyboard has not moved it. */
  cursor: string | null;
  setCursor: (id: string | null) => void;
  /** Whether SplitShell currently displays the selected reader on screen (false when compact showList is active). */
  inlineReaderVisible: boolean;
  setInlineReaderVisible: (visible: boolean) => void;
}

const Ctx = createContext<Workspace | null>(null);

let routePrefillSeq = 0;

function nextRoutePrefillAt(): number {
  const next = Math.max(Date.now(), routePrefillSeq + 1);
  routePrefillSeq = next;
  return next;
}

/**
 * routeFor maps a selection to the compact shell's navigation, the ONE place the phone's
 * route names are spelled for an "open" action.
 */
export function routeFor(sel: Selection): [Parameters<Navigate>[0], Record<string, unknown>] {
  switch (sel.kind) {
    case 'pane':
      return ['Detail', {agent: sel.agent, mode: sel.mode, openDiff: sel.openDiff}];
    case 'hq':
      return [
        'HQ',
        {
          agent: sel.agent,
          prefill: sel.prefill ? {text: sel.prefill, at: nextRoutePrefillAt()} : undefined,
          openResource: sel.openResource,
        },
      ];
    case 'panes':
      return ['Panes', {}];
  }
}

export function WorkspaceProvider({
  mode,
  navigate,
  inlineSelection = false,
  onInlineSelect,
  children,
}: {
  mode: SizeClass;
  /** How non-inline compact shells open a selection (the navigator's `navigate`). */
  navigate: Navigate;
  /** Keep selection inline inside the adaptive SplitShell across compact ↔ regular resizes. */
  inlineSelection?: boolean;
  /** Called when an explicit selection happens while inlineSelection is enabled (e.g. pop stack to Radar). */
  onInlineSelect?: () => void;
  children: React.ReactNode;
}) {
  const [selection, setSelection] = useState<Selection | null>(null);
  const [selectionRevision, setSelectionRevision] = useState(0);
  const [cursor, setCursor] = useState<string | null>(null);
  const [inlineReaderVisible, setInlineReaderVisible] = useState(false);
  const initialize = useCallback((sel: Selection) => {
    setSelection(current => current ?? sel);
  }, []);
  const select = useCallback(
    (sel: Selection) => {
      setSelection(sel);
      setSelectionRevision(n => n + 1);
      setCursor(sel.kind === 'pane' ? agentId(sel.agent) : null);
      if (inlineSelection) {
        onInlineSelect?.();
        return;
      }
      if (mode === 'compact') {
        const [route, params] = routeFor(sel);
        navigate(route, params);
      }
    },
    [mode, navigate, inlineSelection, onInlineSelect],
  );
  const value = useMemo(
    () => ({mode, selection, selectionRevision, initialize, select, cursor, setCursor, inlineReaderVisible, setInlineReaderVisible}),
    [mode, selection, selectionRevision, initialize, select, cursor, inlineReaderVisible],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useWorkspace(): Workspace {
  const v = useContext(Ctx);
  if (!v) throw new Error('useWorkspace outside WorkspaceProvider');
  return v;
}
