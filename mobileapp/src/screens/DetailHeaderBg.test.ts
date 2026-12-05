import {Agent, secondary} from '../api/types';
import {detailHeaderAlertBody, detailHeaderStatusText, detailHeaderSubtitle} from './detailHeaderBg';

// AGY-BG-001: DetailScreen header subtitle and tap-alert surface background-running state
// for idle sessions (Antigravity and Claude Code) without overriding error precedence.
describe('AGY-BG-001 DetailScreen background-running header status', () => {
  const base = (over: Partial<Agent> = {}): Agent =>
    ({
      pane_id: '%20',
      session: 'gtmux antigravity',
      loc: 'gtmux antigravity:0.0',
      agent: 'Antigravity',
      source: 'tmux',
      status: 'idle',
      task: 'gtmux agy dev',
      ...over,
    }) as Agent;

  test('AGY-BG-001 shows localized background-running modifier on idle sessions with counts and alert command', () => {
    const one = base({bg: true, bg_count: 1, bg_text: 'python3 watch_ci.py --workflow ci.yml'});
    expect(detailHeaderStatusText(one, 'en')).toBe('⧗ in the background');
    expect(detailHeaderStatusText(one, 'zh')).toBe('⧗ 后台运行中');
    expect(detailHeaderAlertBody(one)).toBe('gtmux agy dev\n\n⧗ python3 watch_ci.py --workflow ci.yml');

    const three = base({bg: true, bg_count: 3, bg_text: 'Mobile UI Auditor'});
    expect(detailHeaderStatusText(three, 'en')).toBe('⧗3 in the background');
    expect(detailHeaderStatusText(three, 'zh')).toBe('⧗3 后台运行中');
  });

  test('AGY-BG-001 preserves error precedence and plain idle/working labels', () => {
    const errored = base({bg: true, bg_count: 1, bg_text: 'watch_ci.py', error: true, error_text: 'quota exceeded'});
    expect(detailHeaderStatusText(errored, 'en')).toBe('idle');
    expect(detailHeaderAlertBody(errored)).toBe('gtmux agy dev\n\n⚠ quota exceeded');

    expect(detailHeaderStatusText(base({status: 'working', bg: true}), 'zh')).toBe('运行中');
    expect(detailHeaderStatusText(base({status: 'idle'}), 'en')).toBe('idle');
  });

  test('CHP-002 detailHeaderSubtitle omits redundant agent name and ordinary status while keeping background notes and context', () => {
    const working = base({status: 'working', pane_id: '%12'});
    expect(detailHeaderSubtitle(working, 'en', secondary(working, 'en'))).toBe('gtmux antigravity · %12');
    expect(detailHeaderSubtitle(working, 'zh', secondary(working, 'zh'))).toBe('gtmux antigravity · %12');

    const idleBg = base({status: 'idle', bg: true, bg_count: 2, pane_id: '%12'});
    expect(detailHeaderSubtitle(idleBg, 'en', secondary(idleBg, 'en'))).toBe('⧗2 in the background · gtmux antigravity · %12');
    expect(detailHeaderSubtitle(idleBg, 'zh', secondary(idleBg, 'zh'))).toBe('⧗2 后台运行中 · gtmux antigravity · %12');

    const erroredBg = base({status: 'idle', bg: true, error: true, pane_id: '%12'});
    expect(detailHeaderSubtitle(erroredBg, 'en', secondary(erroredBg, 'en'))).toBe('gtmux antigravity · %12');

    const nativeDesk = base({source: 'native', agent: 'Codex', status: 'idle', client: 'chatgpt_desktop', pane_id: '', session: '', loc: ''});
    expect(detailHeaderSubtitle(nativeDesk, 'en', secondary(nativeDesk, 'en'))).toBe('ChatGPT desktop');
    expect(detailHeaderSubtitle(nativeDesk, 'zh', secondary(nativeDesk, 'zh'))).toBe('ChatGPT 桌面版');

    // Fallback to agent name only when no secondary context or background note exists.
    const bare = base({source: 'native', agent: 'Codex', status: 'idle', pane_id: '', session: '', loc: ''});
    expect(detailHeaderSubtitle(bare, 'en', secondary(bare, 'en'))).toBe('Codex');
  });

  test('BG-SUB-005 subagent-only bg_items use subagent wording and list every running item in alert body', () => {
    const subs = base({
      status: 'idle',
      bg: true,
      bg_count: 3,
      bg_items: [
        {kind: 'subagent', label: 'Web and CLI Settings Auditor', detail: 'Reading file · 1m50s'},
        {kind: 'subagent', label: 'macOS Preferences UX Auditor', detail: 'Reading file · 1m51s'},
        {kind: 'subagent', label: 'Mobile Settings UX Auditor', detail: 'Reading file · 1m51s'},
      ],
      pane_id: '%12',
    });
    expect(detailHeaderStatusText(subs, 'en')).toBe('⧗3 subagents running');
    expect(detailHeaderStatusText(subs, 'zh')).toBe('⧗3 子代理运行中');
    expect(detailHeaderSubtitle(subs, 'zh', secondary(subs, 'zh'))).toBe('⧗3 子代理运行中 · gtmux antigravity · %12');
    expect(detailHeaderAlertBody(subs)).toContain('⧗ Web and CLI Settings Auditor · Reading file · 1m50s');
    expect(detailHeaderAlertBody(subs)).toContain('⧗ Mobile Settings UX Auditor · Reading file · 1m51s');
  });
});
