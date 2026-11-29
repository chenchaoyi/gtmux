import {Agent} from '../api/types';
import {detailHeaderAlertBody, detailHeaderStatusText} from './detailHeaderBg';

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
});
