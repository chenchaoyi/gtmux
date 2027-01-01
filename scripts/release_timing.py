"""Timings for already validated main CI jobs. No timing is a release gate."""
from datetime import datetime
import re


def stamp(raw):
    # Actions job timestamps use second precision UTC. Never export malformed input.
    if type(raw) is str and re.fullmatch(r'[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z', raw):
        try:
            return datetime.fromisoformat(raw[:-1])
        except ValueError:
            pass
    return None


def seconds(start, end):
    if start and end and start <= end:
        return int((end - start).total_seconds())
    return None


def measure(job, record):
    """GitHub can give an unallocated cancellation a nonzero start-to-end span."""
    created, start, end = (stamp(job.get(key)) for key in ('created_at', 'started_at', 'completed_at'))
    record['created'] = job['created_at'] if created else None
    record['start'] = job['started_at'] if start else None
    record['end'] = job['completed_at'] if end else None
    if record['result'] == 'skipped':
        return
    runner = job.get('runner_id')
    if type(runner) is not int or runner < 0:
        return
    if runner == 0:
        if not record['steps'] and record['result'] in ('cancelled', 'failure', 'timed_out'):
            record.update(unassigned=True, waitSeconds=seconds(created, end))
        return
    duration = seconds(start, end)
    if duration is None or (created and start < created):
        return
    record.update(seconds=duration, waitSeconds=seconds(created, start))
    for raw, step in zip(job.get('steps', []), record['steps']):
        a, b = stamp(raw.get('started_at')), stamp(raw.get('completed_at'))
        if step['result'] != 'skipped' and a and b and start <= a <= b <= end:
            step.update(start=raw['started_at'], end=raw['completed_at'], seconds=seconds(a, b))


def summary(ci, created_at):
    # producing_jobs resolved carried successes to their original attempts already.
    jobs = [j for j in ci['jobs'] + ci['earlier_jobs'] if j['result'] != 'skipped']
    timed = [j for j in jobs if 'seconds' in j]
    waits = [j for j in jobs if j.get('waitSeconds') is not None]
    pending = sum(bool(j.get('unassigned')) for j in jobs)
    ends = [stamp(j['end']) for j in jobs]
    starts = [stamp(j['start']) for j in jobs]
    first = stamp(created_at)
    last = max(ends) if ends and all(ends) else None
    span = None
    if last and all(starts) and all(a <= b for a, b in zip(starts, ends)):
        span = seconds(min(starts), last)
    if (first and any(t and t < first for t in starts + ends)) or any(
            a and b and a > b for a, b in zip(starts, ends)):
        first = None
    slow = sorted(timed, key=lambda j: -j['seconds'])[:3]
    cases = [c for c in ci['cases'].get('mobile-e2e', []) if c['result'] == 'pass' and 'duration' in c]
    return dict(
        start=created_at if first else None, end=last.isoformat() + 'Z' if last else None,
        elapsedSeconds=seconds(first, last), jobSpanSeconds=span,
        jobSeconds=sum(j['seconds'] for j in timed) if timed else None,
        retryJobSeconds=sum(j['seconds'] for j in timed if j['attempt'] > 1) if timed else None,
        retries=ci['attempt'] - 1, measured=len(timed), unassigned=pending,
        unknown=len(jobs) - len(timed) - pending, measuredWaits=len(waits),
        longestWait=max(waits, key=lambda j: j['waitSeconds'])['url'] if waits else None,
        slowJobs=[j['url'] for j in slow],
        slowCases=[c['id'] for c in sorted(cases, key=lambda c: -c['duration'])[:3]])


def markdown(ci):
    info = ci.get('timing')
    if not info:
        return []

    def duration(n):
        return '—' if n is None else f'{n // 60}m {n % 60:02d}s'

    jobs = {j['url']: j for j in ci['jobs'] + ci['earlier_jobs']}
    lines = ['', '## Main CI timing / 主线 CI 执行效率', '',
             f"- Elapsed / 总耗时 · {duration(info['elapsedSeconds'])}",
             f"- Cumulative job time / 任务累计 · {duration(info['jobSeconds'])} "
             f"({info['measured']} measured / 已计时 · {info['unknown']} unknown / 缺数据)",
             f"- Retries / 重跑 · {info['retries']} · {duration(info['retryJobSeconds'])}",
             f"- No runner assigned / 未分配执行机 · {info['unassigned']}"]
    wait = jobs.get(info['longestWait'])
    if wait:
        lines.append(f"- Longest wait / 最长等待 · [{wait['name']} · #{wait['attempt']}]({wait['url']}) "
                     f"· {duration(wait['waitSeconds'])}")
    lines.extend(['', 'Job times overlap. Wait includes scheduling. / 并行任务分别计时，等待含调度。', ''])
    for url in info['slowJobs']:
        j = jobs[url]
        step = max((s for s in j['steps'] if 'seconds' in s), key=lambda s: s['seconds'], default=None)
        line = f"- [{j['name']} · #{j['attempt']}]({url}) · {duration(j['seconds'])}"
        if step:
            line += f" · [{step['name']}]({step['url']}) · {duration(step['seconds'])}"
        lines.append(line)
    for key in info['slowCases']:
        c = next(row for row in ci['cases']['mobile-e2e'] if row['id'] == key)
        lines.append(f"- iOS · {c['device']} · {c['test']} · {c['duration']} ms")
    return lines


# Keep only timestamps and fixed identifiers. Simulator logs also contain machine data.
PHASES = {'create', 'boot', 'install', 'verify-install', 'retry-verify-install',
          'seed-photo', 'wda-build', 'appium', 'verified'}


def phases(events, start=None, end=None):
    if not isinstance(events, list) or len(events) > 64:
        return []
    points = []
    for row in events:
        if not isinstance(row, dict):
            return []
        label, slot, raw = row.get('phase'), row.get('slot'), row.get('time')
        if not (isinstance(label, str) and label in PHASES and slot in ('iphone', 'ipad')
                and isinstance(raw, str) and re.fullmatch(r'[0-9T:-]{19}(?:\.[0-9]{1,6})?(?:Z|\+00:00)', raw)):
            return []
        t = raw[:19] + 'Z'
        if not stamp(t) or (start and t < start) or (end and t > end) or (points and t < points[-1][2]):
            return []
        points.append((slot, label, t))
    rows = []
    for (device, name, a), (other, _, b) in zip(points, points[1:]):
        if device == other and name != 'verified':
            rows.append(dict(name=device + '/' + name, start=a, end=b, seconds=seconds(stamp(a), stamp(b))))
    return rows


def mac_handoff(env):
    decision, start, end = [env.get('GTMUX_MAC_' + k) for k in ('DECISION', 'BUILD_START', 'BUILD_END')]
    if all(map(stamp, (decision, start, end))) and decision <= start <= end:
        return dict(name='Local Mac build', decision=decision, start=start, end=end,
                    seconds=seconds(stamp(start), stamp(end)), steps=[], result='success', local=True)
    return None


def local_ios(report, receipt):
    """Supplement a private copy only. No local result may affect the main gate."""
    if (receipt.get('origin') != 'local' or receipt.get('source') != report['source']
            or receipt.get('kind') not in ('ios-smoke', 'mobile-e2e', 'ios-duo')):
        raise ValueError('Local iOS source or profile mismatch')
    steps = phases(receipt.get('events'))
    devices = ['iphone', 'ipad'] if receipt['kind'] == 'mobile-e2e' else ['iphone']
    events = receipt.get('events')
    if (not steps or not events or
            [e['slot'] for e in events if e['phase'] == 'create'] != devices or
            [e['slot'] for e in events if e['phase'] == 'verified'] != devices or
            steps[0]['name'] != 'iphone/create' or steps[-1]['name'] != devices[-1] + '/appium' or
            events[-1]['phase'] != 'verified'):
        raise ValueError('Incomplete iOS timing')
    start = receipt.get('localStart', steps[0]['start'])
    end = steps[-1]['end']
    if not stamp(start) or start > steps[0]['start']:
        raise ValueError('Invalid local start')
    row = dict(name='Local iOS · ' + receipt['kind'], start=start, end=end, steps=steps,
               seconds=seconds(stamp(start), stamp(end)), result='observed', local=True)
    job_id = receipt.get('fallbackJob')
    if job_id is not None:
        if receipt.get('checkoutDirty') is not False or receipt['kind'] != 'mobile-e2e':
            raise ValueError('Handoff requires a clean full run')
        ci = report['ci']
        candidates = [j for j in ci['jobs'] + ci['earlier_jobs'] if j.get('unassigned')
                      and j['name'] == 'iOS app and extensions compile (unsigned)'
                      and j['url'].endswith('/job/' + str(job_id)) and stamp(j.get('end')) and j['end'] <= start]
        if type(job_id) is not int or len(candidates) != 1 or not receipt.get('localStart'):
            raise ValueError('Unbound local handoff')
        row.update(decision=start, after=candidates[0]['url'])
    return row


def interval(row):
    if 'seconds' not in row:
        return ''
    return f" · {row['start']} → {row['end']} · {row['seconds']}s"


def job_markdown(job):
    lines = []
    if job.get('decision'):
        lines.append('  - Local handoff / 本地接手 · ' + job['decision'] +
                     (' · ' + job['after'] if job.get('after') else ''))
    if job.get('created'):
        lines.append('  - Created / 创建 · ' + job['created'])
    if job.get('waitSeconds') is not None:
        lines.append(f"  - Wait / 等待 · {job['waitSeconds']}s")
    if job.get('unassigned'):
        lines.append('  - No runner assigned / 未分配执行机 · ' + (job.get('end') or '—'))
    elif 'seconds' in job:
        lines.append('  - Execution / 执行' + interval(job))
    for phase in job.get('phases', []):
        lines.append('  - ' + phase['name'] + interval(phase))
    return lines
