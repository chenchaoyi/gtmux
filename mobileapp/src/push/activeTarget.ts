import type {Agent} from '../api/types';
import type {Selection} from '../state/WorkspaceContext';

function paneIdOf(agent: Agent | undefined): string {
  return agent?.pane_id || agent?.session_id || '';
}

/**
 * Returns the pane/session identifier currently visible to the user for native
 * foreground push suppression, or '' when no pane/HQ view is visible on screen
 * (e.g. Radar list, SplitShell compact list, Panes browser, Settings, Servers,
 * ManageMac, or an unready navigator).
 */
export function visibleNotificationPane(input: {
  routeName?: string;
  routeParams?: Record<string, unknown>;
  inlineSplit: boolean;
  inlineReaderVisible: boolean;
  selection: Selection | null;
}): string {
  const {routeName, routeParams, inlineSplit, inlineReaderVisible, selection} = input;
  if (routeName === 'Detail') {
    const routeAgent = routeParams?.agent as Agent | undefined;
    if (routeAgent) return paneIdOf(routeAgent);
    return selection?.kind === 'pane' ? paneIdOf(selection.agent) : '';
  }
  if (routeName === 'HQ') {
    const routeAgent = routeParams?.agent as Agent | undefined;
    if (routeAgent) return routeAgent.pane_id || '';
    return selection?.kind === 'hq' ? selection.agent.pane_id || '' : '';
  }
  if (routeName === 'Radar' && inlineSplit && inlineReaderVisible) {
    if (selection?.kind === 'pane') return paneIdOf(selection.agent);
    if (selection?.kind === 'hq') return selection.agent.pane_id || '';
    return '';
  }
  return '';
}
