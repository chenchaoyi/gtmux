import {UsageReport} from '../api/client';
import {buildUsageView,
  compactTok, formatResourceMem, machineConditions, machineOrphans, machineProcesses, quotaResetCaption, quotaWindowLabel,
  machineLines,
  planByAgent,
  rankSessions,
  sessionCount,
  unreadableReason, tightestWindow, untilReset, splitSessions, machineWarn, SessionRow, tokensView, windowName, resetLabel, activityLevel, ACTIVITY_LABELS, ACTIVITY_RAMP, activityView, dayReadout, quotaTone, QUOTA_BLUE} from './usageModel';

// A payload in the shape `gtmux usage --json` returns, with invented figures.
const report = {
  sessions: [
    {pane_id: '%7', loc: 'Dev Workspace:0.0', agent: 'Claude Code', agent_key: 'claude', tok: 2_851_826, ctx: 0.945, rate: 0, usage_warn: 'ctx 94%'},
    {pane_id: '%19', loc: 'gtmux dev:0.0', agent: 'Claude Code', agent_key: 'claude', tok: 8_300_000, ctx: 0.6, rate: 4_000},
    {pane_id: '%22', loc: 'skill review:0.0', agent: 'Codex', agent_key: 'codex', tok: 43_623, ctx: 0.35, rate: 0},
  ],
  types: [
    {agent_key: 'claude', sessions: 17, tok: 54_023_978, rate: 8_411},
    {agent_key: 'codex', sessions: 1, tok: 43_623, rate: 0},
  ],
  limits: {windows: [{label: 'claude week (all models)', pct_used: 27, reset_at: 'Sep 11 at 11pm', agent: 'claude'}]},
  resource: {machine: {disk_free_gb: 15, disk_use_pct: 97, mem_free_pct: 31, mem_tier: 'warn', load_ratio: 1.07, ncpu: 14, warn: 'disk getting low', tier: 'amber' as const}},
} as unknown as UsageReport;

describe('buildUsageView', () => {
  it('carries the plan, the per-agent totals, the sessions and the machine', () => {
    const v = buildUsageView(report);
    expect(v.windows).toHaveLength(1);
    expect(v.totals.map(t => t.agent)).toEqual(['claude', 'codex']);
    expect(v.sessions).toHaveLength(3);
    expect(v.machine?.disk_free_gb).toBe(15);
  });

  it('survives an empty report rather than throwing', () => {
    const v = buildUsageView(null);
    expect(v).toEqual({windows: [], totals: [], sessions: [], machine: null});
  });
});

describe('rankSessions', () => {
  it('puts what the core warned about first, however small it is', () => {
    // The warned session is what you opened the sheet for; a big idle one is history.
    const v = buildUsageView(report);
    expect(v.sessions[0].paneId).toBe('%7');
    expect(v.sessions[0].warn).toBe('ctx 94%');
    // Then by burn rate: %19 is running, %22 is not.
    expect(v.sessions.map(s => s.paneId)).toEqual(['%7', '%19', '%22']);
  });

  it('is stable, so two reads of an unchanged fleet look identical', () => {
    const rows = [
      {paneId: '%2', loc: 'b', agent: 'x', tok: 0, ctx: 0, rate: 0},
      {paneId: '%1', loc: 'a', agent: 'x', tok: 0, ctx: 0, rate: 0},
    ];
    expect(rankSessions(rows).map(r => r.paneId)).toEqual(['%1', '%2']);
    expect(rankSessions(rankSessions(rows)).map(r => r.paneId)).toEqual(['%1', '%2']);
  });
});

describe('compactTok', () => {
  it('reads at a glance, which is the only way this sheet is read', () => {
    expect(compactTok(2_851_826)).toBe('2.9M');
    expect(compactTok(43_623)).toBe('44k');
    expect(compactTok(412)).toBe('412');
  });
});

describe('machineLines', () => {
  it('is amber only on the core own tier, never on a figure that looks low', () => {
    const [disk, mem, load] = machineLines(buildUsageView(report).machine, false);
    expect(disk.value).toBe('15GB free · 97%');
    expect(disk.warn).toBe(true);
    expect(mem.warn).toBeUndefined(); // "warn" is the mem TIER, not the machine's
    expect(load.value).toBe('1.07× 14 cores');
  });

  it('omits what the core did not report, rather than printing a dash', () => {
    expect(machineLines({disk_free_gb: 40} as never, false)).toHaveLength(1);
    expect(machineLines(null, false)).toEqual([]);
  });
});

describe('sessionCount', () => {
  it('counts one session as one', () => {
    expect(sessionCount(1, false)).toBe('1 session');
    expect(sessionCount(17, false)).toBe('17 sessions');
    expect(sessionCount(1, true)).toBe('1 个会话');
  });
});

// The bar's colour is the core's tier and nothing else (usage-bar-tiers, 2026-09-17).
describe('quotaTone', () => {
  it('is blue for an ordinary window, with the track a wash of the same blue', () => {
    const light = quotaTone(undefined, 66, false);
    expect(light.fill).toBe(QUOTA_BLUE.light);
    expect(light.track).toBe('rgba(65,119,208,0.22)');
    expect(light.edge).toBe('rgba(65,119,208,0.3)');
    expect(light.text).toBeNull();
    expect(quotaTone(undefined, 66, true).fill).toBe(QUOTA_BLUE.dark);
  });

  it('is amber only when the core warns, never for a high number alone', () => {
    // 95% of a session is an ordinary working day; the core does not warn about it.
    expect(quotaTone(undefined, 95, false).fill).toBe(QUOTA_BLUE.light);
    const warn = quotaTone('warn', 88, false);
    expect(warn.fill).toBe('#F59E0B');
    expect(warn.text).toBe('#B45309');
    expect(quotaTone('warn', 88, true).text).toBe('#F59E0B');
  });

  it('is the status red at 100%, the fill covering the track, even from an older serve', () => {
    for (const t of [quotaTone('full', 100, false), quotaTone(undefined, 100, true)]) {
      expect(t.fill).toBe('#EF4444');
      expect(t.track).toBe('#EF4444');
      expect(t.edge).toBeNull();
      expect(t.text).toBe('#EF4444');
    }
  });
});

describe('planByAgent', () => {
  it('carries the core\'s tier onto each window', () => {
    const g = planByAgent({
      sessions: [],
      limits: {
        windows: [
          {label: 'claude week (all models)', pct_used: 66, reset_at: 'Sep 18', agent: 'claude'},
          {label: 'claude week (fable)', pct_used: 100, reset_at: 'Sep 18', agent: 'claude', tier: 'full'},
        ],
      },
    } as never);
    expect(g[0].windows.map(w => w.tier)).toEqual([undefined, 'full']);
  });

  it('says the agent once, in the name the rest of the app uses', () => {
    // The flat list repeated a lowercase registry key on every row — "claude
    // session", "claude week (all models)" — beside session rows spelling the same
    // agent "Claude Code".
    const g = planByAgent({
      sessions: [{agent_key: 'claude', agent: 'Claude Code', tok: 0, rate: 0}],
      limits: {
        windows: [
          {label: 'claude session', pct_used: 31, reset_at: 'Sep 7', agent: 'claude'},
          {label: 'claude week (all models)', pct_used: 27, reset_at: 'Sep 11', agent: 'claude'},
          {label: 'codex week', pct_used: 1, reset_at: 'Sep 7', agent: 'codex'},
        ],
      },
    } as never);
    expect(g.map(x => x.name)).toEqual(['Claude Code', 'codex']);
    expect(g[0].windows.map(w => w.name)).toEqual(['session', 'week (all models)']);
    expect(g[1].windows[0].name).toBe('week');
  });

  it('keeps an unknown agent’s own spelling rather than inventing one', () => {
    const g = planByAgent({limits: {windows: [{label: 'zed week', pct_used: 3, reset_at: 'x', agent: 'zed'}]}} as never);
    expect(g[0].name).toBe('zed');
  });

  it('survives a serve that sends no agent field', () => {
    const g = planByAgent({limits: {windows: [{label: 'session', pct_used: 3, reset_at: 'x'}]}} as never);
    expect(g[0].windows[0].name).toBe('session');
  });
});

// An agent whose plan the Mac cannot read must still appear, saying why.
//
// Codex reports its plan passively — it writes the server's rate-limit response into a
// session log when it takes a turn — so a day without Codex is enough for the last
// reading's windows to roll over. Before this, every Codex row simply stopped appearing,
// which the operator read as the app having broken (2026-09-07).
describe('an unreadable plan', () => {
  const report = {
    sessions: [],
    limits: {
      windows: [{label: 'claude week (all models)', pct_used: 50, reset_at: 'Sep 11', agent: 'claude'}],
      unknown: [{agent: 'codex', reason: 'rolled-over'}],
    },
  } as never;

  it('gets its own group instead of vanishing', () => {
    const groups = planByAgent(report);
    expect(groups.map(g => g.agent)).toEqual(['claude', 'codex']);
    const codex = groups[1];
    expect(codex.windows).toHaveLength(0);
    expect(codex.unreadable).toBe('rolled-over');
  });

  it('says what happened and what brings the figure back', () => {
    const en = unreadableReason('rolled-over', 'Codex', false);
    expect(en).toContain('has ended');
    expect(en).toContain('one turn');
    expect(unreadableReason('rolled-over', 'Codex', true)).toContain('跑一轮');
  });

  it('still says something for a reason it does not recognise, because silence is the bug', () => {
    expect(unreadableReason('something-new', 'Codex', false)).toBeTruthy();
    expect(unreadableReason('something-new', 'Codex', true)).toBeTruthy();
  });

  it('never turns an agent that HAS windows into an unreadable one', () => {
    const both = {
      sessions: [],
      limits: {
        windows: [{label: 'codex week', pct_used: 3, reset_at: 'Sep 11', agent: 'codex'}],
        unknown: [{agent: 'codex', reason: 'rolled-over'}],
      },
    } as never;
    const groups = planByAgent(both);
    expect(groups).toHaveLength(1);
    expect(groups[0].unreadable).toBeUndefined();
  });
});

// The two facts a reader opens this sheet for, and where they come from.
describe('what the page leads with', () => {
  const win = (agent: string, label: string, pct: number, resetUnix?: number) =>
    ({agent, label, pct_used: pct, reset_at: 'Sep 11 at 10:59pm', reset_unix: resetUnix});
  const rep = (windows: unknown[]) => ({limits: {windows}} as never);

  it('names the weekly window closest to its limit', () => {
    const t = tightestWindow(rep([win('claude', 'claude week (all models)', 76), win('claude', 'claude week (fable)', 40)]));
    expect(t?.window).toBe('week (all models)');
    expect(t?.pct).toBe(76);
  });

  it('ignores session windows — a high one is a normal working day, not news', () => {
    const t = tightestWindow(rep([win('claude', 'claude session', 92), win('claude', 'claude week (all models)', 40)]));
    expect(t?.window).toBe('week (all models)');
  });

  it('falls back to a session window when that is all there is', () => {
    expect(tightestWindow(rep([win('claude', 'claude session', 92)]))?.pct).toBe(92);
  });

  it('has nothing to say when no plan was read', () => {
    expect(tightestWindow(rep([]))).toBeNull();
    expect(tightestWindow(null)).toBeNull();
  });

  it('carries the agent name the server supplied', () => {
    const t = tightestWindow({limits: {windows: [{agent: 'codex', agent_name: 'Codex', label: 'codex week', pct_used: 3, reset_at: 'x'}]}} as never);
    expect(t?.agentName).toBe('Codex');
  });
});

describe('untilReset', () => {
  const NOW = 1_789_000_000;
  it('answers "is that soon" instead of making the reader do date arithmetic', () => {
    expect(untilReset(NOW + 40 * 60, NOW, true)).toBe('40 分钟后重置');
    expect(untilReset(NOW + 2 * 3600 + 20 * 60, NOW, true)).toBe('2 小时 20 分钟后重置');
    expect(untilReset(NOW + 31 * 3600, NOW, true)).toBe('1 天 7 小时后重置');
    expect(untilReset(NOW + 31 * 3600, NOW, false)).toBe('resets in 1d 7h');
  });
  it('drops the zero remainder', () => {
    expect(untilReset(NOW + 3 * 3600, NOW, false)).toBe('resets in 3h');
    expect(untilReset(NOW + 48 * 3600, NOW, true)).toBe('2 天后重置');
  });
  it('says nothing rather than guessing when the report carries no epoch', () => {
    // The wall-clock string has no timezone; parsing it would be inventing one.
    expect(untilReset(undefined, NOW, true)).toBe('');
    expect(untilReset(NOW - 60, NOW, true)).toBe('');
  });
});

describe('splitSessions', () => {
  const s = (paneId: string, o: Partial<SessionRow> = {}): SessionRow =>
    ({paneId, loc: paneId, agent: 'claude', tok: 1000, ctx: 0, rate: 0, ...o});

  it('shows what is warned or actually producing, counts the rest', () => {
    const r = splitSessions([s('%1', {warn: 'ctx 99%'}), s('%2', {rate: 3000}), s('%3'), s('%4', {tok: 500})]);
    expect(r.shown.map(x => x.paneId)).toEqual(['%1', '%2']);
    expect(r.rest.map(x => x.paneId)).toEqual(['%3', '%4']);
    expect(r.restTok).toBe(1500);
  });

  it('never folds a warned session away, however quiet it is', () => {
    // The whole reason the list is ranked by trouble. A warned session with no rate is
    // the exact shape of the four that were sitting at ctx 87–99% on 2026-09-10.
    const r = splitSessions([s('%1', {warn: 'ctx 87%', rate: 0})]);
    expect(r.shown).toHaveLength(1);
    expect(r.rest).toHaveLength(0);
  });
});

describe('machineWarn', () => {
  it('speaks only when the core says amber or red', () => {
    expect(machineWarn({warn: 'disk getting low · 28GB free', tier: 'amber'})).toBe('disk getting low · 28GB free');
    expect(machineWarn({warn: 'disk getting low', tier: undefined})).toBe('');
    expect(machineWarn(null)).toBe('');
  });
});

describe('tokensView', () => {
  const history = {
    days: [
      {date: '2026-09-08', out: 4_000_000, in: 10},
      {date: '2026-09-09', out: 12_000_000, in: 10},
      {date: '2026-09-10', out: 9_000_000, in: 10},
      {date: '2026-09-11', out: 0, in: 0},
      {date: '2026-09-12', out: 20_000_000, in: 10},
      {date: '2026-09-13', out: 11_600_000, in: 10},
      {date: '2026-09-14', out: 12_400_000, in: 10},
    ],
    today_out: 12_400_000,
    week_out: 69_000_000,
    by_agent: [
      {agent_key: 'claude', agent_name: 'Claude Code', today_out: 12_000_000, week_out: 60_000_000},
      {agent_key: 'codex', agent_name: 'Codex', today_out: 400_000, week_out: 9_000_000},
    ],
  };

  it('is two figures, seven bars, and the split', () => {
    const v = tokensView(history, false)!;
    expect(v.today).toBe(12_400_000);
    expect(v.week).toBe(69_000_000);
    expect(v.bars).toHaveLength(7);
    expect(v.bars[6].today).toBe(true);
    expect(v.bars[4].frac).toBe(1);
    expect(v.bars[3].frac).toBe(0);
    expect(v.bars.map(b => b.labelled)).toEqual([false, false, false, false, true, false, true]);
    expect(v.bars.map(b => b.weekday).join('')).toBe('TWTFSSM');
    expect(tokensView(history, true)!.bars.map(b => b.weekday).join('')).toBe('二三四五六日一');
    expect(v.byAgent.map(a => `${a.name} ${a.week}`)).toEqual(['Claude Code 60000000', 'Codex 9000000']);
  });

  it('is absent without history, and never a row of zeros', () => {
    expect(tokensView(undefined, false)).toBeNull();
    expect(tokensView({days: []}, false)).toBeNull();
    // A flat week draws flat bars, and labels only today.
    const flat = tokensView({days: history.days.map(d => ({...d, out: 0}))}, false)!;
    expect(flat.bars.every(b => b.frac === 0)).toBe(true);
    expect(flat.bars.filter(b => b.labelled)).toHaveLength(1);
  });
});

// The serve names a window's identity as data (kind/model) and the reset as an epoch, so
// the phone words both in its own language instead of showing the agent's English
// (「week (all models) · Sep 18 at 11pm」 under a Chinese UI, 2026-09-15).
describe('words a window and its reset in the reader’s language', () => {
  const win = (kind: string, model?: string) => ({kind, model, label: 'week (all models)'});
  it('names the kind in Chinese and keeps the agent’s label in English', () => {
    expect(windowName(win('week-all'), true)).toBe('本周（全部模型）');
    expect(windowName(win('week-model', 'Fable'), true)).toBe('本周（Fable）');
    expect(windowName(win('session'), true)).toBe('5 小时');
    // Both languages: "session" on a gtmux screen already means a tmux session.
    expect(windowName(win('session'), false)).toBe('5h');
    expect(windowName(win('week-all'), false)).toBe('week (all models)');
    // No kind (older serve, or a label of no known shape): the label is all there is.
    expect(windowName({label: 'something odd'}, true)).toBe('something odd');
  });
  it('writes the reset as a local date in Chinese only when the epoch is known', () => {
    const at = Math.floor(new Date(2026, 8, 18, 22, 59).getTime() / 1000);
    expect(resetLabel('Sep 18 at 10:59pm', at, true)).toBe('9月18日 22:59');
    expect(resetLabel('Sep 18 at 10:59pm', at, false)).toBe('Sep 18 at 10:59pm');
    expect(resetLabel('Sep 18 at 10:59pm', undefined, true)).toBe('Sep 18 at 10:59pm');
  });
  it('groups with the worded names, and picks the tightest by kind', () => {
    const u = {
      limits: {
        windows: [
          {label: 'claude session', pct_used: 90, reset_at: 'x', agent: 'claude', agent_name: 'Claude Code', kind: 'session'},
          {label: 'claude week (fable)', pct_used: 58, reset_at: 'Sep 18 at 10:59pm', agent: 'claude', agent_name: 'Claude Code', kind: 'week-model', model: 'Fable'},
        ],
      },
    } as never;
    expect(planByAgent(u, true)[0].windows.map(w => w.name)).toEqual(['5 小时', '本周（Fable）']);
    expect(tightestWindow(u, true)?.window).toBe('本周（Fable）');
    expect(tightestWindow(u, false)?.window).toBe('week (fable)');
  });
});

describe('the machine warning is worded from its key', () => {
  it('says the condition in Chinese from warn_key and the readings', () => {
    expect(machineWarn({tier: 'amber', warn: 'disk getting low · 45GB free', warn_key: 'disk-low', disk_free_gb: 45}, true)).toBe('磁盘快满了 · 剩 45GB');
    expect(machineWarn({tier: 'red', warn: 'battery critical · 8%', warn_key: 'battery-critical', battery: {percent: 8}}, true)).toBe('电量告急 · 8%');
    expect(machineWarn({tier: 'amber', warn: 'load high · 1.6×cores', warn_key: 'load-high', load_ratio: 1.62}, false)).toBe('load high · 1.6×cores');
  });
  it('shows an older serve’s own sentence, and nothing when the machine is fine', () => {
    expect(machineWarn({tier: 'amber', warn: 'disk getting low · 45GB free'}, true)).toBe('disk getting low · 45GB free');
    expect(machineWarn({warn: 'stale', warn_key: 'disk-low'}, true)).toBe('');
  });
});

// The year at a glance (usage-activity): the ledger's series laid out as a calendar the
// way GitHub draws contributions, plus the figures a reader asks of a year.
describe('activityView', () => {
  const now = Math.floor(new Date(2026, 8, 15, 10, 0).getTime() / 1000); // Tue Sep 15
  const history = {
    today_out: 450_000,
    week_out: 3_950_000,
    days: [{date: '2026-09-08', out: 3_500_000, in: 0, by_agent: {claude: {out: 3_300_000, in: 0}, codex: {out: 200_000, in: 0}}}],
    activity: {
      since: '2026-08-01',
      series: [
        {date: '2026-08-12', out: 4_100_000},
        {date: '2026-09-08', out: 3_500_000},
        {date: '2026-09-14', out: 3_500_000},
        {date: '2026-09-15', out: 450_000},
      ],
      all_out: 11_550_000,
      peak_out: 4_100_000,
      peak_date: '2026-08-12',
      streak: 2,
      best_streak: 2,
      active_days: 4,
      days_known: 46,
    },
  };
  it('SUC-001 keeps daily colors stable across peaks and widths', () => {
    expect(ACTIVITY_LABELS).toEqual(['0', '1', '250k', '500k', '1M', '2M', '4M', '8M+']);
    for (const ramp of Object.values(ACTIVITY_RAMP)) expect(new Set(ramp).size).toBe(8);
    [1, 250000, 500000, 1000000, 2000000, 4000000, 8000000].forEach((n, i) => {
      expect(activityLevel(n - 1)).toBe(i);
      expect(activityLevel(n)).toBe(i + 1);
    });
    const spike = {...history, activity: {...history.activity!, peak_out: 26800000}};
    const wide = activityView(spike, false, 44, now)!;
    expect(wide.rows[1].cells[43].level).toBe(2);
    expect(wide.rows[1].cells[42].level).toBe(5);
  });
  it('lays the weeks out Monday down and ends on today', () => {
    const v = activityView(history, false, 20, now)!;
    expect(v.rows).toHaveLength(7);
    expect(v.rows[0].cells).toHaveLength(20);
    const tue = v.rows[1].cells[19];
    expect(tue.date).toBe('2026-09-15');
    expect(tue.today).toBe(true);
    expect(tue.level).toBe(2);
    expect(v.rows[2].cells[19].level).toBe(-1);
    expect(v.rows[1].cells[18].date).toBe('2026-09-08');
    expect(v.rows[1].cells[18].level).toBe(5);
    expect(v.months.map(m => m.label)).toEqual(['May', 'Jun', 'Jul', 'Aug', 'Sep']);
  });
  it('carries the three figures and the stats line in both languages', () => {
    const en = activityView(history, false, 20, now)!;
    expect(en.figs.map(f => `${f.key} ${f.value}`)).toEqual(['today 450000', 'last 7 days 3950000', 'since Aug 1 11550000']);
    expect(en.stats).toEqual(['peak 4.1M · Aug 12', 'streak 2d · best 2d', '251k a day', '4 of 46 days active']);
    const zh = activityView(history, true, 20, now)!;
    expect(zh.stats[0]).toBe('峰值 4.1M · 8月12日');
    expect(zh.figs[2].key).toBe('自 8月1日');
    expect(zh.rows.map(r => r.label).join('')).toBe('一三五日');
  });
  it('says one day and one week in the singular', () => {
    const first = {...history, activity: {...history.activity!, active_days: 1, days_known: 1}};
    const v = activityView(first, false, 1, now)!;
    expect(v.stats[3]).toBe('1 of 1 day active');
    expect(v.range).toBe('last 1 week');
  });
  it('sums the weeks for the bars and marks the running week', () => {
    const v = activityView(history, false, 20, now)!;
    const last = v.weekBars[19];
    expect(last.current).toBe(true);
    expect(last.out).toBe(3_950_000);
    expect(v.weekBars[18].out).toBe(3_500_000);
    expect(v.weekBars[18].level).toBe(5);
    expect(v.cumulative[v.cumulative.length - 1]).toBe(1);
    expect(v.cumulativeLabel).toBe('11.6M');
  });
  it('reads a tapped day with its split, and says nothing for an older serve', () => {
    expect(dayReadout(history, '2026-09-08', true)).toBe('9月8日 · 3.5M · claude 3.3M · codex 200k');
    expect(dayReadout(history, '2026-08-12', false)).toBe('Aug 12 · 4.1M');
    expect(activityView({days: []}, false, 20, now)).toBeNull();
  });
});


test('DSH native rows have scoped stable identities and meaningful external titles', () => {
 const u: UsageReport={sessions:[
  {agent_key:'dsh',agent:'DeepSeek Harness',source:'native',session_id:'one',home_id:'home-a',title:'Inspect adapter',tok:20,in:100,ctx:0,rate:0},
  {agent_key:'dsh',agent:'DeepSeek Harness',source:'native',session_id:'two',home_id:'home-a',tok:40,in:200,ctx:0,rate:0},
 ]};
 const v=buildUsageView(u);
 expect(new Set(v.sessions.map(s=>s.key)).size).toBe(2);
 expect(v.sessions.map(s=>s.loc)).toEqual(['Inspect adapter','DeepSeek Harness']);
});
test('stale windows retain recorded facts without driving the lead', () => {
 const u: UsageReport={limits:{windows:[{agent:'codex',label:'codex week',pct_used:100,reset_at:'later',stale:true,observed_at:100,plan_type:'pro'}]}};
 expect(tightestWindow(u)).toBeNull();
 expect(planByAgent(u)[0].windows[0]).toMatchObject({stale:true,observedAt:100,planType:'pro',pct:100});
});

test('quota captions identify legacy dates without guessing a timezone or duration', () => {
  expect(quotaResetCaption('Oct 24 at 1:00pm', undefined, 1000, false)).toBe('Resets at Oct 24 at 1:00pm');
  expect(quotaResetCaption('10月24日 13:00', undefined, 1000, true)).toBe('重置于 10月24日 13:00');
  expect(quotaResetCaption('', undefined, 1000, true)).toBe('');
  expect(quotaResetCaption('later', 4600, 1000, false)).toBe('resets in 1h · later');
  expect(quotaWindowLabel('week (all models)', false)).toBe('Weekly limit (all models)');
  expect(quotaWindowLabel('本周（全部模型）', true)).toBe('周额度（全部模型）');
});


it.each([
  ['disk-critical', 'disk critical'],
  ['disk-low', 'disk getting low'],
  ['load-critical', 'load critical'],
  ['load-high', 'load high'],
  ['battery-critical', 'battery critical'],
  ['battery-low', 'battery low'],
])('machine warning %s preserves severity without inventing a zero reading', (warn_key, expected) => {
  expect(machineWarn({tier:'red', warn_key}, false)).toBe(expected);
});

describe('MDX-004 mobile machine diagnostics helpers', () => {
  it('formats memory as GB at >= 1024 MB and reports all concurrent host conditions', () => {
    expect(formatResourceMem(512)).toBe('512 MB');
    expect(formatResourceMem(2048)).toBe('2.0 GB');

    const bannerZh = machineConditions(
      {mem_free_pct: 18, mem_tier: 'warn', disk_free_gb: 9, disk_use_pct: 96, warn_key: 'disk-critical', load_ratio: 2.4},
      true,
    );
    expect(bannerZh?.tone).toBe('red');
    expect(bannerZh?.text).toContain('内存偏紧');
    expect(bannerZh?.text).toContain('磁盘告急');
    expect(bannerZh?.text).toContain('负载偏高');

    const okEn = machineConditions({mem_free_pct: 60, mem_tier: 'normal', disk_free_gb: 200, disk_use_pct: 40, load_ratio: 0.4}, false);
    expect(okEn).toEqual({tone: 'plain', text: 'All host metrics normal'});
  });

  it('sorts session processes by RSS/CPU, builds subprocess drilldown, and separates idle shells', () => {
    const resource = {
      agents: {
        '%1': {rss_mb: 1536, cpu: 12, procs: 4, top_cmd: 'node', top_rss_mb: 812},
        '%2': {rss_mb: 320, cpu: 95, procs: 2, top_cmd: 'go', top_rss_mb: 280},
        '%9': {rss_mb: 0, cpu: 0, procs: 1, top_cmd: 'zsh', top_rss_mb: 0},
      },
    };
    const meta = [
      {pane_id: '%1', title: 'Frontend', agent: 'Claude Code', icon: 'claude'},
      {pane_id: '%2', title: 'Backend', agent: 'Codex', icon: 'codex'},
    ];

    const byRss = machineProcesses(resource, meta, 'rss', true);
    expect(byRss.formattedTotalRSS).toBe('1.8 GB');
    expect(byRss.activeRows.map(r => r.pane)).toEqual(['%1', '%2']);
    expect(byRss.activeRows[0].procSummary).toBe('4 个进程 · node 812 MB');
    expect(byRss.idleShellRows.map(r => r.pane)).toEqual(['%9']);

    const byCpu = machineProcesses(resource, meta, 'cpu', false);
    expect(byCpu.activeRows.map(r => r.pane)).toEqual(['%2', '%1']);
    expect(byCpu.activeRows[0].procSummary).toBe('2 procs · go 280 MB');
  });

  it('localizes orphan copy without raw markdown backticks and extracts copyable commands', () => {
    const orphans = [
      {pid: 4321, rss_mb: 1400, comm: 'claude', kind: 'agent', hint: 'detached agent · `kill 4321`'},
      {pid: 8888, rss_mb: 420, comm: 'jest', kind: 'build'},
    ];
    const zhRows = machineOrphans(orphans, true);
    expect(zhRows[0].kindLabel).toBe('孤儿 Agent');
    expect(zhRows[0].description).not.toContain('`');
    expect(zhRows[0].command).toBe('kill 4321');
    expect(zhRows[0].formattedRSS).toBe('1.4 GB');
    expect(zhRows[1].kindLabel).toBe('孤儿构建');
    expect(zhRows[1].command).toBe('kill 8888');

    const enRows = machineOrphans(orphans, false);
    expect(enRows[0].kindLabel).toBe('Orphan agent');
    expect(enRows[0].description).not.toContain('`');
  });
});
