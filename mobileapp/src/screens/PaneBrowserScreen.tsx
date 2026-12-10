// PaneBrowserScreen — the full-screen "reach ANY pane" surface (tiered-pane-control).
// The radar stays agent-first and clean; THIS is the opt-in secondary surface that
// lists EVERY tmux pane (agent + plain), grouped session → window, so a pane in a
// session with no coding agent is still one tap away. Tapping any row opens it in
// Detail (view + type), exactly like an agent. No agent status is invented for a
// plain pane — it's a first-class pane, not an "unknown agent".
//
// Structure (redesign): each SESSION is a COLLAPSIBLE card whose header carries a
// status ROLLUP (waiting/working/idle pips, joined from the live radar), so you sense
// the whole fleet's shape at a glance — fold everything and 10 sessions fit one screen.
// Window is a BAND (`@id name`) interleaved into the list, shown for every window, a
// single one included; each row leads with its stable `%N` pane id rather than the
// mutable `w.p` coordinate (tmux-id-surface). Tapping the id copies `gtmux focus %N`.
//
// Data: GET /api/panes (client.panes()), the superset of the radar. A guest sees
// only the panes shared with them (the server scopes /api/panes to the guest's
// allowlist), so this never leaks the host's full session list. Per-pane STATUS is
// not in /api/panes, so agent-tier rows are joined to the live radar agents (by
// pane_id) for their real waiting/working/idle state.

import React, {useCallback, useEffect, useMemo, useState, useRef, useContext} from 'react';
import {Pressable, RefreshControl, ScrollView, SectionList, StyleSheet, Text, TextInput, TouchableOpacity, View} from 'react-native';
import {SafeAreaView} from 'react-native-safe-area-context';
import {useWorkspace} from '../state/WorkspaceContext';
import {SizeClass} from '../ui/layout';
import {KeyBus} from '../keys/bus';
import {NavigationContext} from '@react-navigation/native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import {Agent, PaneRow, StatusName, isHQPane, paneSessionTitle, paneRowToAgent} from '../api/types';
import {useAgents} from '../state/AgentsContext';
import {useApp} from '../state/AppContext';
import {AgentAvatar} from '../ui/AgentAvatar';
import {StatusBadge} from '../ui/StatusBadge';
import {MONO_FONT, StatusColor} from '../ui/theme';
import {Chevron, FoldAllIcon, SearchIcon, SidebarIcon} from '../ui/Icons';
import {HoverPressable} from '../ui/HoverPressable';
import {LoadingMark} from '../ui/LoadingMark';
import {TestIds} from '../constants/testIds';
import {CHROME_MAX_SCALE} from '../ui/textScale';
import {NewSessionAction} from '../ui/NewSessionAction';
import Clipboard from '@react-native-clipboard/clipboard';

const COLLAPSED_KEY = 'panes.collapsed';

// The command a pane id turns into. Mirrors the menu-bar's `PaneCommands.focus` and the
// web's `paneFocusCommand` — one shape on all three surfaces, since the whole point of
// surfacing `%N` is that the same token means the same thing everywhere.
export function paneFocusCommand(paneID: string): string {
  return `gtmux focus ${paneID}`;
}

// Basename of a cwd path — the folder you'd recognize, without the long prefix.
function base(p?: string): string {
  if (!p) return '';
  const t = p.replace(/\/+$/, '');
  const i = t.lastIndexOf('/');
  return i >= 0 ? t.slice(i + 1) : t;
}


// Label for a PLAIN pane. Many shells set the pane title to the cwd (some prefixed
// with a colon, e.g. ":/Users/…"), which is both ugly and redundant with the dir shown
// in the sub-line. So: strip a leading colon; if what remains is a filesystem path
// (or empty), fall back to the command (bash/vim/…), which reads far cleaner.
// Exported for tests.
export function plainLabel(title: string | undefined, command: string): string {
  const t = (title || '').replace(/^:+\s*/, '').trim();
  if (!t || t.startsWith('/') || t.startsWith('~')) return command;
  return t;
}

// Label for an AGENT pane. `row.agent` normally names it, but the raw command is
// NEVER a good fallback for an agent row: a Claude 2.x pane's pane_current_command
// is its VERSION string ("2.1.220", the #659 fact), so an agent row whose `agent`
// field arrives empty showed a bare version number. Prefer the LIVE radar join's
// agent name; the command remains only as the last resort. Exported for tests.
export function agentLabel(row: PaneRow, joined?: Agent): string {
  return row.agent || joined?.agent || row.command;
}

interface Roll {
  waiting: number;
  working: number;
  idle: number;
}
export interface PaneWin {
  id: string;   // tmux window_id, "@N" — the ANCHOR
  name: string; // window_name — a gloss: it drifts and two windows may share one
  rows: PaneRow[];
}
interface Group {
  title: string; // raw session name: collapse/targeting key
  hq: boolean;
  displayTitle: string;
  agentCount: number;
  roll: Roll;
  all: PaneRow[];
  windows: PaneWin[];
  /// Every window id, for the header — a COLLAPSED session must still say what it holds.
  /// Capped so a session with a dozen windows cannot push its own name off the row.
  winIDs: string;
  /// Whether the window bands are drawn: for every session with a window, a single one
  /// included, so the tree is the same three levels everywhere.
  showsWindows: boolean;
}
/// One line of a section: a window band or a pane. The band is a row of the list rather
/// than a nested list, so the SectionList stays flat and keeps recycling.
export type BrowserItem = {kind: 'win'; win: PaneWin} | {kind: 'pane'; row: PaneRow};

interface Section extends Group {
  data: BrowserItem[]; // [] when the session is collapsed → only the header renders
}

// statusOf returns an agent-tier pane's REAL status from the live radar join, or
// undefined for a plain pane / an agent not currently on the radar.
function statusOf(row: PaneRow, byPane: Map<string, Agent>): StatusName | undefined {
  if (row.tier !== 'agent') return undefined;
  return byPane.get(row.pane_id)?.status;
}

/** Number of card columns for the All-panes grid at the given measured container width. */
export function paneGridColumns(width: number): number {
  if (width >= 1100) return 3;
  if (width >= 680) return 2;
  return 1;
}

/** The phone's route: the view with a back button. The iPad's main pane renders the view. */
export function PaneBrowserScreen({navigation}: any) {
  return <PaneBrowserView onBack={() => navigation.goBack()} />;
}

export function PaneBrowserView({onBack, onShowSidebar, layout = 'compact'}: {onBack?: () => void; onShowSidebar?: () => void; layout?: SizeClass}) {
  const {select} = useWorkspace();
  // The regular shell lays the sessions out as a responsive multi-column card stack
  // (MOBILE §5): 1 column when narrow (<680pt), 2 at 680–1099pt, 3 at >=1100pt.
  const regular = layout === 'regular';
  const [containerWidth, setContainerWidth] = useState(0);
  const {client, isGuest, agents} = useAgents();
  const {pal, lang, mac} = useApp();
  const [panes, setPanes] = useState<PaneRow[]>([]);
  const [loaded, setLoaded] = useState(false);
  // The last read failed. Before any read has landed that is all there is to say; after
  // one, the rows it brought stay up, marked as not refreshed. Never "No tmux panes": a
  // failed read is not an empty machine (%12, 2026-10-06).
  const [readFailed, setReadFailed] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [q, setQ] = useState('');
  const searchRef = useRef<TextInput>(null);
  useEffect(() => KeyBus.on('panes.search', () => searchRef.current?.focus()), []);
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());

  // Collapsed sessions persist across launches (mirrors the radar, MOBILE §3).
  useEffect(() => {
    let alive = true;
    AsyncStorage.getItem(COLLAPSED_KEY)
      .then(raw => {
        if (!alive || !raw) return;
        try {
          setCollapsed(new Set(JSON.parse(raw) as string[]));
        } catch {
          // ignore a corrupt value — start expanded
        }
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, []);
  const persist = (next: Set<string>) => {
    setCollapsed(next);
    AsyncStorage.setItem(COLLAPSED_KEY, JSON.stringify([...next])).catch(() => {});
  };
  const toggle = (name: string) => {
    const next = new Set(collapsed);
    if (next.has(name)) {
      next.delete(name);
    } else {
      next.add(name);
    }
    persist(next);
  };

  const load = useCallback(() => {
    client
      .panes()
      .then(rows => {
        setPanes(rows);
        setLoaded(true);
        setReadFailed(false);
      })
      .catch(() => setReadFailed(true)); // the poll below tries again
  }, [client]);

  // Poll while focused (a slow cadence — this is a browse surface, not the live
  // radar), stop when it blurs. Refetch immediately on focus.
  // Poll while this view is the one on screen. As a pushed route (the phone) that is the
  // navigator's focus; in the iPad's main pane and in the demo there is no navigator, and
  // the view is on screen for as long as it is mounted. `useFocusEffect` would throw
  // outside a navigator, which is how the demo's All panes crashed on the iPad (2026-09-12).
  const nav = useContext(NavigationContext) as
    | {isFocused: () => boolean; addListener: (e: 'focus' | 'blur', fn: () => void) => () => void}
    | undefined;
  const [focused, setFocused] = useState(true);
  useEffect(() => {
    if (!nav) return;
    setFocused(nav.isFocused());
    const offFocus = nav.addListener('focus', () => setFocused(true));
    const offBlur = nav.addListener('blur', () => setFocused(false));
    return () => {
      offFocus();
      offBlur();
    };
  }, [nav]);
  useEffect(() => {
    if (!focused) return;
    load();
    const id = setInterval(load, 3000);
    return () => clearInterval(id);
  }, [focused, load]);

  const onRefresh = () => {
    setRefreshing(true);
    load();
    setTimeout(() => setRefreshing(false), 500);
  };

  // pane_id → live radar agent, so an agent-tier row shows its REAL status.
  const byPane = useMemo(() => {
    const m = new Map<string, Agent>();
    for (const a of agents) m.set(a.pane_id, a);
    return m;
  }, [agents]);

  // Group session → panes (first-seen order, stable so the layout is learnable),
  // filtered by the query, with a per-session status rollup. Independent of collapse.
  const groups: Group[] = useMemo(() => {
    const needle = q.trim().toLowerCase();
    const match = (r: PaneRow) =>
      !needle ||
      // `%23` is the token the tab title, `gtmux focus %23` and HQ all use, so it is
      // what someone types here — and it was not in the haystack at all.
      [r.session, r.window, r.command, r.title, r.cwd, r.agent, r.loc, r.pane_id, r.win_id, r.win_name, isHQPane(r, byPane.get(r.pane_id)) ? 'Gtmux HQ' : '']
        .some(v => (v || '').toLowerCase().includes(needle));
    const order: string[] = [];
    const byS = new Map<string, PaneRow[]>();
    for (const r of panes) {
      if (!match(r)) continue;
      if (!byS.has(r.session)) {
        byS.set(r.session, []);
        order.push(r.session);
      }
      byS.get(r.session)!.push(r);
    }
    return order.map(s => {
      const all = byS.get(s)!;
      const roll: Roll = {waiting: 0, working: 0, idle: 0};
      let agentCount = 0;
      for (const r of all) {
        if (r.tier !== 'agent') continue;
        agentCount++;
        const st = statusOf(r, byPane);
        if (st === 'waiting') roll.waiting++;
        else if (st === 'working') roll.working++;
        else if (st === 'idle') roll.idle++;
      }
      // Windows in first-seen order, keyed by the STABLE id — not the index, which is 0
      // for most windows on a real fleet and would merge unrelated ones.
      const windows = paneWindows(all);
      const hq = panes.some(r => r.session === s && isHQPane(r, byPane.get(r.pane_id)));
      return {
        title: s, hq, displayTitle: paneSessionTitle(s, hq), all, agentCount, roll, windows,
        winIDs: windowIDsLabel(windows),
        showsWindows: windows.length > 0,
      };
    });
  }, [panes, q, byPane]);

  // A section's data interleaves WINDOW BANDS with panes, so the list keeps one flat
  // SectionList (its recycling and sticky headers) while showing three levels.
  // When searching, temporarily reveal matches inside collapsed sessions without
  // mutating the user's saved fold state.
  const searching = q.trim() !== '';
  const sections: Section[] = useMemo(
    () =>
      groups.map(g => {
        if (!searching && collapsed.has(g.title)) return {...g, data: []};
        return {...g, data: browserItems(g.windows, g.showsWindows)};
      }),
    [groups, collapsed, searching],
  );

  const total = panes.length;
  const shown = groups.reduce((n, g) => n + g.all.length, 0);
  const needsYou = groups.reduce((n, g) => n + g.roll.waiting, 0);
  const allCollapsed = groups.length > 0 && groups.every(g => collapsed.has(g.title));
  const toggleAll = () => persist(allCollapsed ? new Set() : new Set(groups.map(g => g.title)));

  // One session header and one item renderer, for the phone's list and the grid alike.
  const sessionHeader = (s: Section) => {
          const isCollapsed = !searching && collapsed.has(s.title);
          return (
            <TouchableOpacity
              activeOpacity={0.65}
              onPress={() => toggle(s.title)}
              testID={`${TestIds.panes.section}-${s.title}`}
              accessibilityLabel={`${s.displayTitle}${s.hq ? (lang === 'zh' ? '，HQ' : ', HQ') : ''}`}
              style={[styles.sectionHeader, {backgroundColor: pal.bg, borderBottomColor: pal.divider}]}>
              <View style={styles.chevBox}>
                <Chevron size={15} color={pal.fg2} open={!isCollapsed} />
              </View>
              <Text style={[styles.sessionName, {color: pal.fg}]} numberOfLines={1}>
                {s.displayTitle}
              </Text>
              {s.hq && <HQTag pal={pal} />}
              {/* Every window id — a COLLAPSED session must still say what it holds, and
                  that is exactly when someone is scanning for the @N on their tab. */}
              {s.winIDs !== '' && (
                <Text style={[styles.sessionWins, {color: pal.fg2}]} numberOfLines={1}>
                  {s.winIDs}
                </Text>
              )}
              <SessionRollup group={s} pal={pal} lang={lang} />
            </TouchableOpacity>
          );
  };
  const itemEl = (item: BrowserItem) =>
    item.kind === 'win' ? (
      <WindowBand key={'w:' + item.win.id} win={item.win} pal={pal} />
    ) : (
      <PaneRowView
        key={item.row.pane_id}
        row={item.row}
        joined={byPane.get(item.row.pane_id)}
        status={statusOf(item.row, byPane)}
        pal={pal}
        lang={lang}
        onPress={() => select({kind: 'pane', agent: paneRowToAgent(item.row)})}
      />
    );
  const gridColumns = useMemo(() => {
    const colCount = regular ? paneGridColumns(containerWidth || 840) : 1;
    const cols: Section[][] = Array.from({length: colCount}, () => []);
    const weights = new Array<number>(colCount).fill(0);
    for (const sec of sections) {
      let best = 0;
      for (let c = 1; c < colCount; c++) {
        if (weights[c] < weights[best]) best = c;
      }
      cols[best].push(sec);
      weights[best] += 2 + sec.data.length;
    }
    return cols;
  }, [regular, containerWidth, sections]);

  const emptyEl = (
    <BrowserPlaceholder loaded={loaded} failed={readFailed} q={q} isGuest={isGuest} macName={mac?.name} zh={lang === 'zh'} pal={pal} />
  );
  return (
    <SafeAreaView
      style={[styles.safe, {backgroundColor: pal.bg}]}
      edges={regular ? [] : ['top']}
      onLayout={e => {
        const w = Math.floor(e.nativeEvent.layout.width);
        if (w > 0 && Math.abs(w - containerWidth) > 2) setContainerWidth(w);
      }}
      testID={TestIds.panes.screen}>
      {/* header: sidebar / back · title · count · collapse-all */}
      <View style={[styles.header, {borderBottomColor: pal.divider}]}>
        {onShowSidebar && (
          <HoverPressable
            testID={TestIds.radar.showSidebar}
            accessibilityRole="button"
            accessibilityLabel={lang === 'zh' ? '显示侧栏' : 'Show sidebar'}
            hoverColor={pal.rowSelected}
            onPress={onShowSidebar}
            style={styles.sidebarBtn}>
            <SidebarIcon size={19} color={pal.fg2} />
          </HoverPressable>
        )}
        {onBack && (
          <TouchableOpacity
            testID={TestIds.panes.back}
            accessibilityLabel={lang === 'zh' ? '返回' : 'Back'}
            onPress={onBack}
            hitSlop={hit}
            style={styles.backBtn}>
            <Text style={[styles.back, {color: pal.fg2}]}>‹</Text>
          </TouchableOpacity>
        )}
        <View style={styles.titleWrap}>
          <Text style={[styles.title, {color: pal.fg}]} numberOfLines={1}>
            {lang === 'zh' ? '所有 pane' : 'All panes'}
          </Text>
          <Text style={[styles.sub, {color: pal.fg3}]} numberOfLines={1}>
            {/* Before the first read lands there is no count: "0 panes · 0 sessions" on a
                machine with twenty of each is a false statement, not a placeholder. */}
            {!loaded
              ? readFailed
                ? lang === 'zh' ? '读不到' : 'could not read'
                : lang === 'zh' ? '正在读取…' : 'reading…'
              : (q ? `${shown}/${total}` : `${total}`) +
                ' ' +
                (lang === 'zh'
                  ? `个 pane · ${groups.length} 个会话`
                  : `pane${total === 1 ? '' : 's'} · ${groups.length} session${groups.length === 1 ? '' : 's'}`) +
                (readFailed ? (lang === 'zh' ? ' · 刷新失败' : ' · not refreshed') : '')}
            {loaded && needsYou > 0 && (
              <Text style={{color: StatusColor.waiting}}>
                {lang === 'zh' ? ` · ${needsYou} 个待处理` : ` · ${needsYou} need attention`}
              </Text>
            )}
          </Text>
        </View>
        <NewSessionAction onRefresh={load} />
        {groups.length > 1 && (
          <TouchableOpacity
            onPress={toggleAll}
            accessibilityRole="button"
            style={styles.foldAll}
            accessibilityLabel={
              allCollapsed ? (lang === 'zh' ? '展开全部' : 'Expand all') : (lang === 'zh' ? '折叠全部' : 'Collapse all')
            }>
            <FoldAllIcon size={22} color={pal.fg2} collapsed={allCollapsed} />
          </TouchableOpacity>
        )}
      </View>

      {/* search */}
      <View style={[styles.searchWrap, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
        <Pressable onPress={() => searchRef.current?.focus()} style={styles.searchIcon}
          accessibilityRole="button" accessibilityLabel={lang === 'zh' ? '搜索会话' : 'Search sessions'}>
          <SearchIcon size={20} color={pal.fg2} />
        </Pressable>
        {/* The compact search field: its text stops growing at the largest standard size, as the
            other chrome does; at the accessibility sizes it was cut off top and bottom
            (F21, %6, 2026-10-06). */}
        <TextInput
          ref={searchRef}
          testID={TestIds.panes.search}
          maxFontSizeMultiplier={CHROME_MAX_SCALE}
          value={q}
          onChangeText={setQ}
          placeholder={lang === 'zh' ? '搜索会话 / 命令 / 目录' : 'Search session / command / dir'}
          placeholderTextColor={pal.fg3}
          style={[styles.search, {color: pal.fg}]}
          autoCapitalize="none"
          autoCorrect={false}
          returnKeyType="search"
          clearButtonMode="while-editing"
        />
      </View>

      {regular ? (
        <ScrollView
          style={styles.safe}
          keyboardShouldPersistTaps="handled"
          contentContainerStyle={sections.length === 0 ? styles.emptyPad : styles.grid}
          refreshControl={<RefreshControl refreshing={refreshing} onRefresh={onRefresh} />}>
          {sections.length === 0
            ? emptyEl
            : (
                <View testID="panes-grid" style={styles.gridRow}>
                  {gridColumns.map((col, colIdx) => (
                    <View key={colIdx} testID={`panes-grid-col-${colIdx}`} style={styles.gridColumn}>
                      {col.map(sec => (
                        <View key={sec.title} style={[styles.gridCard, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
                          {sessionHeader(sec)}
                          {sec.data.map(itemEl)}
                        </View>
                      ))}
                    </View>
                  ))}
                </View>
              )}
        </ScrollView>
      ) : (
      <SectionList
        sections={sections}
        keyExtractor={(it, i) => (it.kind === 'win' ? 'w:' + it.win.id + i : it.row.pane_id)}
        stickySectionHeadersEnabled
        refreshing={refreshing}
        onRefresh={onRefresh}
        keyboardShouldPersistTaps="handled"
        contentContainerStyle={sections.length === 0 ? styles.emptyPad : styles.listPad}
        renderSectionHeader={({section}) => sessionHeader(section as Section)}
        renderItem={({item}) => itemEl(item)}
        ListEmptyComponent={emptyEl}
      />
      )}
    </SafeAreaView>
  );
}

// paneWindows groups a session's panes into windows, keyed by the STABLE `@id`.
//
// NOT by the index: measured on a real fleet, most sessions' windows all sit at index 0,
// so an index-keyed grouping merges windows that have nothing to do with each other. The
// fallback key exists only for an older core that sends no id at all.
// Exported for tests.
export function paneWindows(all: PaneRow[]): PaneWin[] {
  const order: string[] = [];
  const by = new Map<string, PaneRow[]>();
  for (const r of all) {
    const key = r.win_id || 'idx:' + r.window;
    if (!by.has(key)) {
      by.set(key, []);
      order.push(key);
    }
    by.get(key)!.push(r);
  }
  return order.map(k => {
    const rs = by.get(k)!;
    return {id: rs[0].win_id || '', name: rs[0].win_name || '', rows: rs};
  });
}

// windowIDsLabel is what a session header says it holds: `@4 @5 @6`. Capped, so a session
// with a dozen windows cannot push its own name off the row. Exported for tests.
export function windowIDsLabel(windows: PaneWin[]): string {
  const ids = windows.map(w => w.id).filter(Boolean);
  if (ids.length === 0) return '';
  if (ids.length <= 6) return ids.join(' ');
  return ids.slice(0, 5).join(' ') + ` +${ids.length - 5}`;
}

// browserItems flattens windows into the one list the SectionList renders, interleaving a
// band before each window's panes. Flat on purpose: a nested list inside a section loses
// the recycling and the sticky headers. Exported for tests.
export function browserItems(windows: PaneWin[], showsWindows: boolean): BrowserItem[] {
  const items: BrowserItem[] = [];
  for (const w of windows) {
    if (showsWindows) items.push({kind: 'win', win: w});
    for (const r of w.rows) items.push({kind: 'pane', row: r});
  }
  return items;
}

// WindowBand — one tmux window inside a session: `@id name` and its pane count.
//
// A tinted BAND, not another line of text: a header is recognised by being a different
// KIND of element, which is cheaper than out-weighting the content it heads — and here
// the content (what each agent is doing) should stay the heaviest thing on screen.
//
// Two typefaces on purpose: the id is mono because it is an identifier and a column of
// them should line up; the name is the UI font because it is what a person reads. They
// are two kinds of thing — the anchor and its gloss.
function HQTag({pal}: {pal: any}) {
  return <Text style={[styles.hqTag, {color: pal.fg2, backgroundColor: pal.surface}]}>HQ</Text>;
}

function WindowBand({win, pal}: {win: PaneWin; pal: any}) {
  return (
    // The tint is a shade of the TEXT colour, not `surface`. surface is #FFFFFF on a
    // #F2F2F7 page, so the band came out BRIGHTER than the content it groups — the
    // opposite of a tint, and inverted against the menu-bar, which tints with fg at low
    // opacity (darkens on light, lightens on dark). A neutral grey does both.
    <View style={[styles.winBand, styles.winTint, {borderBottomColor: pal.divider}]}>
      {win.id !== '' && <Text style={[styles.winID, {color: pal.fg2}]}>{win.id}</Text>}
      {win.name !== '' && (
        <Text style={[styles.winName, {color: pal.fg}]} numberOfLines={1}>
          {win.name}
        </Text>
      )}
      <View style={styles.flex1} />
      <Text style={[styles.winCount, {color: pal.fg3}]}>{win.rows.length}</Text>
    </View>
  );
}

// SessionRollup — the panoramic signal on a session header: pane · agent count, then a
// per-status pip (badge + count) for each non-zero agent state. Waiting is red, so a
// session that needs you stands out even collapsed.
function SessionRollup({group, pal, lang}: {group: Group; pal: any; lang: string}) {
  const {all, agentCount, roll} = group;
  const pips: Array<{status: StatusName; n: number}> = [];
  if (roll.waiting) pips.push({status: 'waiting', n: roll.waiting});
  if (roll.working) pips.push({status: 'working', n: roll.working});
  if (roll.idle) pips.push({status: 'idle', n: roll.idle});
  return (
    <View style={styles.rollWrap}>
      <Text style={[styles.rollCount, {color: pal.fg3}]}>
        {agentCount > 0
          ? `${all.length} · ${agentCount} ${lang === 'zh' ? '个 agent' : agentCount === 1 ? 'agent' : 'agents'}`
          : `${all.length}`}
      </Text>
      {pips.map(p => (
        <View key={p.status} style={styles.pip}>
          <StatusBadge status={p.status} size={11} />
          <Text style={[styles.pipCount, {color: StatusColor[p.status]}]}>{p.n}</Text>
        </View>
      ))}
    </View>
  );
}

function PaneRowView({
  row,
  joined,
  status,
  pal,
  lang,
  onPress,
}: {
  row: PaneRow;
  joined?: Agent; // the live radar agent at this pane_id (agent-tier rows)
  status?: StatusName;
  pal: any;
  lang: string;
  onPress: () => void;
}) {
  const isAgent = row.tier === 'agent';
  const [copied, setCopied] = useState(false);
  const [hover, setHover] = useState(false);
  // An agent row leads with what it is DOING, from the radar's already-derived task —
  // not the agent NAME, which repeats down the whole list while the thing that tells the
  // rows apart sits below in grey. The avatar already carries identity. Reusing the
  // radar's task also keeps the raw status glyph (`✳`, `◐`…) out: its alphabet changes
  // without notice and the radar is the one place that has to know it.
  const task = (joined?.task ?? '').trim();
  const hq = isHQPane(row, joined);
  const label = hq ? 'Gtmux HQ' : isAgent ? task || agentLabel(row, joined) : plainLabel(row.title, row.command);
  const dir = base(row.cwd);
  // sub line: dir · (for a PLAIN pane, the command when it isn't already the label).
  // An agent row never repeats its command here — the label already names the agent
  // and the command can be a meaningless version string (#659). The window·pane is a
  // separate mono chip at the front so the tree position reads at a glance.
  // The sub-line no longer names the agent. "Claude Code" under every one of six rows is
  // what the official icon at the head of the row already says, in less space.
  const bits: string[] = [];
  if (dir) bits.push(dir);
  if (!isAgent && row.command && row.command !== label) bits.push(row.command);
  return (
    <Pressable
      testID={`${TestIds.panes.row}-${row.pane_id}`}
      accessibilityLabel={label}
      onPress={onPress}
      onHoverIn={() => setHover(true)}
      onHoverOut={() => setHover(false)}
      style={({pressed}) => [styles.row, {borderBottomColor: pal.divider}, hover && {backgroundColor: pal.rowSelected}, pressed && {opacity: 0.6}]}>
      <AgentAvatar
        agent={paneRowToAgent(row)}
        size={30}
        radius={7}
        bg={pal.surface}
        fg={isAgent ? pal.fg : pal.fg3}
        border={pal.divider}
      />
      <View style={styles.rowMain}>
        <View style={styles.rowTop}>
          <Text style={[styles.rowLabel, {color: pal.fg}]} numberOfLines={1}>
            {label}
          </Text>
          {/* an agent's REAL status (from the radar join); a plain pane shows nothing
              here — its avatar monogram already says "plain pane". */}
          {hq && <HQTag pal={pal} />}
          {isAgent && status && <StatusBadge status={status} size={13} />}
          {!isAgent && row.active && <View style={[styles.activeDot, {backgroundColor: StatusColor.idle}]} />}
        </View>
        <View style={styles.rowSubRow}>
          {/* The PANE ID, not the `w.p` coordinate. It is the one stable, unique token on
              the row — what the tab title, `gtmux focus %N` and HQ all use — while the
              coordinate changes whenever panes are reordered. The window is already named
              by the band above. */}
          {/* Tapping the id copies `gtmux focus %N`. The touch is scoped to the chip —
              a nested touchable wins over the row's, so the row still opens Detail — and
              the chip confirms IN PLACE, because a copy with no feedback on a phone is
              indistinguishable from a tap that missed. */}
          <TouchableOpacity
            onPress={() => {
              Clipboard.setString(paneFocusCommand(row.pane_id));
              setCopied(true);
              setTimeout(() => setCopied(false), 1200);
            }}
            hitSlop={hit}
            accessibilityRole="button"
            accessibilityLabel={lang === 'zh' ? `复制 ${paneFocusCommand(row.pane_id)}` : `Copy ${paneFocusCommand(row.pane_id)}`}
            activeOpacity={0.6}>
            <Text style={[styles.wpChip, {color: copied ? StatusColor.idle : pal.fg2, backgroundColor: pal.surface}]}>
              {copied ? (lang === 'zh' ? '✓ 已复制' : '✓ copied') : row.pane_id}
            </Text>
          </TouchableOpacity>
          {bits.length > 0 && (
            <Text style={[styles.rowSub, {color: pal.fg3}]} numberOfLines={1}>
              {bits.join('  ·  ')}
            </Text>
          )}
        </View>
      </View>
      <Text style={[styles.chevron, {color: pal.fg3}]}>›</Text>
    </Pressable>
  );
}

const hit = {top: 10, bottom: 10, left: 10, right: 10};

/**
 * What the list area shows when it has no rows: the loading mark while the first read
 * is still out, and the empty statement only once it has landed.
 *
 * Opening the browser used to show a blank page under the header until `/api/panes`
 * came back (the commander, 2026-09-15: 「点击 all panes 后需要增加 loading screen」). On
 * a slow link that is a second or more of nothing, and nothing looks like "no panes".
 * The mark is the app's one loading placeholder (MOBILE §3, the doors); it goes the
 * moment the rows arrive, and never shows for an empty result — that is what the
 * statement below it is for.
 */
export function BrowserPlaceholder({
  loaded,
  failed = false,
  q,
  isGuest,
  macName,
  zh,
  pal,
}: {
  loaded: boolean;
  failed?: boolean;
  q: string;
  isGuest: boolean;
  macName?: string;
  zh: boolean;
  pal: {fg2: string; fg3: string};
}) {
  if (!loaded && failed) {
    return (
      <View style={styles.empty} testID={TestIds.panes.readFailed}>
        <Text style={[styles.emptyText, {color: pal.fg2}]}>
          {zh ? `读不到 ${macName || '服务器'} 上的 pane` : `Could not read the panes on ${macName || 'your server'}`}
        </Text>
        <Text style={[styles.emptyHint, {color: pal.fg3}]}>
          {zh ? '每隔几秒会再试一次' : 'Trying again every few seconds'}
        </Text>
      </View>
    );
  }
  if (!loaded) {
    return (
      <View style={styles.empty} testID={TestIds.panes.loading}>
        <LoadingMark size={26} color={pal.fg3} />
        <Text style={[styles.loadingText, {color: pal.fg3}]}>
          {zh ? `正在读取 ${macName || '服务器'} 的 pane` : `Reading panes on ${macName || 'your server'}`}
        </Text>
      </View>
    );
  }
  return (
    <View style={styles.empty}>
      <Text style={[styles.emptyText, {color: pal.fg2}]}>
        {q
          ? zh ? '没有匹配的 pane' : 'No panes match'
          : isGuest
            ? zh ? '对方没有共享任何 pane' : 'No panes shared with you'
            : zh ? '没有 tmux pane' : 'No tmux panes'}
      </Text>
      {!q && !isGuest && (
        <Text style={[styles.emptyHint, {color: pal.fg3}]}>
          {zh
            ? `在 ${macName || '服务器'} 的 tmux 里开个窗口就会出现在这里`
            : `Open a tmux window on ${macName || 'your server'} and it shows up here`}
        </Text>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  hqTag: {fontSize: 10, fontWeight: '600', paddingHorizontal: 5, paddingVertical: 2, borderRadius: 4},
  safe: {flex: 1},
  header: {flexDirection: 'row', alignItems: 'center', paddingHorizontal: 8, paddingVertical: 6, borderBottomWidth: StyleSheet.hairlineWidth},
  sidebarBtn: {width: 44, height: 44, borderRadius: 10, alignItems: 'center', justifyContent: 'center', marginRight: 2},
  backBtn: {width: 34, height: 34, alignItems: 'center', justifyContent: 'center'},
  back: {fontSize: 30, fontWeight: '300', lineHeight: 32},
  titleWrap: {flex: 1, marginLeft: 2},
  title: {fontSize: 18, fontWeight: '800'},
  sub: {fontSize: 11.5, marginTop: 1},
  foldAll: {width: 44, height: 44, alignItems: 'center', justifyContent: 'center'},
  searchWrap: {flexDirection: 'row', alignItems: 'center', marginHorizontal: 12, marginTop: 8, marginBottom: 4, paddingLeft: 0, paddingRight: 10, height: 44, borderRadius: 9, borderWidth: StyleSheet.hairlineWidth},
  searchIcon: {width: 44, height: 44, alignItems: 'center', justifyContent: 'center'},
  search: {flex: 1, fontSize: 14, padding: 0},
  listPad: {paddingBottom: 40},
  // The regular shell's grid: responsive 1/2/3 vertical column stacks so tall and short
  // session cards pack cleanly with zero blank vertical holes.
  grid: {padding: 12, paddingBottom: 40},
  gridRow: {flexDirection: 'row', alignItems: 'flex-start', gap: 12},
  gridColumn: {flex: 1, minWidth: 0, gap: 12},
  gridCard: {borderRadius: 12, borderWidth: StyleSheet.hairlineWidth, overflow: 'hidden'},
  emptyPad: {flexGrow: 1},
  // session card header — a strong container: the name in full fg weight, a fold
  // chevron, and the status rollup right-aligned.
  sectionHeader: {flexDirection: 'row', alignItems: 'center', paddingHorizontal: 12, paddingTop: 13, paddingBottom: 8, borderBottomWidth: StyleSheet.hairlineWidth},
  chevBox: {width: 22, alignItems: 'center', justifyContent: 'center'},
  sessionWins: {fontSize: 11, fontFamily: MONO_FONT, marginLeft: 8, flexShrink: 1, maxWidth: '45%'},
  // The gap sits ABOVE the band, outside its tint, so the band separates one window from
  // the previous one instead of just padding itself (same as the menu-bar's).
  winBand: {flexDirection: 'row', alignItems: 'center', gap: 7, paddingLeft: 22, paddingRight: 14, paddingVertical: 6, marginTop: 7, borderBottomWidth: StyleSheet.hairlineWidth},
  winTint: {backgroundColor: 'rgba(127,127,127,0.10)'},
  winID: {fontSize: 11, fontFamily: MONO_FONT},
  winName: {fontSize: 12, fontWeight: '600', flexShrink: 1},
  winCount: {fontSize: 10},
  flex1: {flex: 1},
  sessionName: {fontSize: 15, fontWeight: '800', flexShrink: 1, minWidth: 64, marginRight: 8},
  rollWrap: {flexDirection: 'row', alignItems: 'center', marginLeft: 'auto'},
  rollCount: {fontSize: 11, fontWeight: '600'},
  pip: {flexDirection: 'row', alignItems: 'center', marginLeft: 7},
  pipCount: {fontSize: 11, fontWeight: '700', marginLeft: 3},
  // A pane row sits INSIDE its window band, so it must start to the RIGHT of it. It used
  // to start at 14 while the band started at 22 — the child was less indented than its
  // parent, which is why the phone read as a flat list where the menu-bar reads as a tree.
  // 26 against the band's 22 is the menu-bar's own relationship.
  row: {flexDirection: 'row', alignItems: 'center', paddingLeft: 26, paddingRight: 14, paddingVertical: 9, borderBottomWidth: StyleSheet.hairlineWidth},
  rowMain: {flex: 1, marginLeft: 11},
  rowTop: {flexDirection: 'row', alignItems: 'center'},
  rowLabel: {fontSize: 14, fontWeight: '600', flexShrink: 1, marginRight: 7},
  activeDot: {width: 6, height: 6, borderRadius: 3},
  rowSubRow: {flexDirection: 'row', alignItems: 'center', marginTop: 3},
  wpChip: {fontSize: 10.5, fontWeight: '600', fontFamily: MONO_FONT, paddingHorizontal: 5, paddingVertical: 1, borderRadius: 4, marginRight: 8, overflow: 'hidden'},
  rowSub: {fontSize: 11.5, flexShrink: 1},
  chevron: {fontSize: 20, fontWeight: '300', marginLeft: 8},
  empty: {flex: 1, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 40, paddingTop: 80},
  // Centered as a block AND line by line: a title long enough to wrap (a long Mac name)
  // otherwise sat left under a centered hint (F20, %6, 2026-10-06).
  emptyText: {fontSize: 15, fontWeight: '600', textAlign: 'center'},
  emptyHint: {fontSize: 13, marginTop: 8, textAlign: 'center', lineHeight: 18},
  // The caption sits under the mark in the faint ink: it says what is on its way, not
  // that something is (the mark already does), so it reads as one quiet line.
  loadingText: {fontSize: 13, marginTop: 14, textAlign: 'center'},
});
