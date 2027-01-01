"""Build public, attempt-specific release evidence without copying logs."""
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
import hashlib
import io
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import zipfile

from acceptance_cases import safe
import release_test_map
import release_timing
from macos_release_source import REPO, TAG, SHA, gh, require, recovery
from delivery_source import latest_main_push_run

BASE = f'https://github.com/{REPO}'
SUITES = {
    'mobile-e2e': 'iOS app and extensions compile (unsigned)',
    'tooling': 'policy, docs and CI guards', 'publisher': 'policy, docs and CI guards',
    'download-worker': 'policy, docs and CI guards',
    'tooling-js': 'mobile app (tsc + eslint + jest)',
    'relay-worker': 'push relay worker (typecheck + golden payload)',
    'tunnel-worker': 'tunnel worker (typecheck + lifecycle tests)',
    'go': 'test', 'web': 'Web logic and rendered browser flows',
    'browser': 'Web logic and rendered browser flows',
    'native': 'menu-bar app build (macOS)',
    'jest': 'mobile app (tsc + eslint + jest)', 'swift': 'menu-bar app build (macOS)',
    'widgets': 'menu-bar app build (macOS)', 'android': 'Android QA build and native policies',
}


def number(value):
    require(type(value) is int and value > 0, 'Invalid identifier')
    return value


def pages(api, run, key, query=''):
    # Job records include every step. Large responses can hit the GitHub
    # gateway timeout when a run has several retries. Keep the same row cap.
    size = 20 if key == 'jobs' else 100
    rows, ids = [], set()
    total = None
    for page in range(1, 10000 // size + 1):
        result = api(f'actions/runs/{number(run)}/{key}?{query}per_page={size}&page={page}')
        count = result['total_count']
        require(type(count) is int and 0 <= count <= 10000, 'Invalid evidence count')
        if total is None:
            total = count
        require(count == total, 'Evidence count changed during pagination')
        batch = result[key]
        require(isinstance(batch, list) and len(batch) == min(size, total - len(rows)),
                'Incomplete evidence page')
        ids.update(number(row['id']) for row in batch)
        rows.extend(batch)
        require(len(ids) == len(rows), 'Duplicate evidence')
        if len(rows) == total:
            return rows
    raise ValueError('Oversized evidence list')


def job_record(job, run, source):
    require(job['run_id'] == run and job['head_sha'] == source and job['status'] == 'completed',
            'Unbound or incomplete job')
    job_id = number(job['id'])
    url = f'{BASE}/actions/runs/{run}/job/{job_id}'
    steps = []
    for step in job.get('steps', []):
        label = step['name']
        if label in ('Run iOS journeys (full)', 'Run iOS journeys (smoke)'):
            label = label[4:]
        elif label.startswith('Run ') or '://' in label or not re.fullmatch(r'[\w .,+()/:@=\[\]-]{1,150}', label):
            label = 'Step ' + str(number(step['number']))
        steps.append({'name': label, 'result': step['conclusion'],
                      'url': f"{url}#step:{number(step['number'])}:1"})
    record = dict(name=safe(job['name']), url=url, attempt=number(job['run_attempt']),
                  result=job['conclusion'], steps=steps)
    release_timing.measure(job, record)
    return record


def download(artifact, kind):
    aid = number(artifact['id'])
    require(not artifact['expired'] and 0 < artifact['size_in_bytes'] <= 12_000_000, 'Unavailable case evidence')
    data = subprocess.check_output(['gh', 'api', f'repos/{REPO}/actions/artifacts/{aid}/zip'])
    require(artifact['digest'] == 'sha256:' + hashlib.sha256(data).hexdigest(), 'Case archive digest mismatch')
    with zipfile.ZipFile(io.BytesIO(data)) as z:
        name = kind + '.json'
        require(z.namelist() == [name] and z.getinfo(name).file_size <= 32_000_000, 'Invalid evidence archive')
        return json.loads(z.read(name))


def validate_cases(body, source, run, attempt, kind):
    require((body['source'], body['run'], body['attempt'], body['kind']) == (source, run, attempt, kind),
            'Wrong case evidence source')
    rows = []
    for row in body['cases']:
        require(re.fullmatch('[0-9a-f]{20}', row['id']) and row['result'] in ('pass', 'skip', 'todo'),
                'Unexpected test result')
        rows.append(dict(id=row['id'], suite=safe(row['suite']), test=safe(row['test']), result=row['result']))
        if kind == 'mobile-e2e':
            require(body.get('origin') == 'actions' and row['device'] in ('iphone', 'ipad')
                    and type(row['duration']) is int and 0 <= row['duration'] <= 3600000,
                    'Invalid simulator receipt')
            require(all(re.fullmatch(r'com\.apple\.CoreSimulator\.[A-Za-z0-9.-]{1,100}', row[k])
                        for k in ('model', 'runtime')), 'Invalid simulator environment')
            rows[-1].update(device=row['device'], duration=row['duration'], model=row['model'], runtime=row['runtime'])
            if 'capture' in row:
                require(re.fullmatch(r'[a-zA-Z0-9-]{1,80}\.png', row['capture']) and
                        re.fullmatch(r'[0-9a-f]{64}', row['sha256']), 'Invalid capture')
                require(re.fullmatch('[0-9a-f]{1536}', row['sample']), 'Invalid visual sample')
                rows[-1].update(capture=row['capture'], sha256=row['sha256'], sample=row['sample'])
        if 'depth' in row:
            require(kind == 'go' and type(row['depth']) is int and row['depth'] >= 0, 'Invalid subtest depth')
            rows[-1]['depth'] = row['depth']
        if 'declaration' in row:
            require(kind == 'jest' and re.fullmatch('[0-9a-f]{20}', row['declaration']), 'Invalid declaration')
            rows[-1]['declaration'] = row['declaration']
        if 'location' in row:
            require(kind == 'jest' and re.fullmatch('[0-9a-f]{20}', row['location']), 'Invalid case location')
            rows[-1]['location'] = row['location']
    if kind == 'mobile-e2e':
        from device_journeys import verify
        verify(rows)
    require(rows, 'Empty evidence')
    return rows


def producing_jobs(jobs, history, run, source):
    """A partial rerun can copy a completed job under a new ID and attempt."""
    def carried(job):
        return (job['conclusion'] == 'success' and job.get('created_at') and
                job.get('completed_at') and job['completed_at'] < job['created_at'])

    def signature(job):
        return (job['name'], job.get('runner_id'), job.get('started_at'),
                job.get('completed_at'), job['steps'])

    for job in history + jobs:
        job_record(job, run, source)
    originals = [job for job in history if not carried(job)]
    selected = []
    for job in jobs:
        if carried(job):
            require(job.get('runner_id') and job.get('started_at') and job['steps'],
                    'Incomplete reused job identity')
            matches = [prior for prior in originals if prior['conclusion'] == 'success'
                       and prior['run_attempt'] < job['run_attempt']
                       and signature(prior) == signature(job)
                       and prior.get('created_at') and prior['created_at'] <= prior['started_at']]
            require(len(matches) == 1, 'Missing or ambiguous producing job')
            job = matches[0]
        selected.append(job)
    current = {job['id'] for job in selected}
    require(len(current) == len(selected), 'Repeated producing job')
    return selected, [job for job in originals if job['id'] not in current]


def collect(source, api=gh, fetch=download, legacy=False):
    runs = api(f'actions/workflows/ci.yml/runs?head_sha={source}&event=push&per_page=100')['workflow_runs']
    ci = latest_main_push_run(source, runs)
    run = number(ci['id'])
    jobs = pages(api, run, 'jobs', 'filter=latest&')
    prior = []
    if ci['run_attempt'] > 1:
        jobs, earlier = producing_jobs(jobs, pages(api, run, 'jobs', 'filter=all&'), run, source)
        prior = [job_record(j, run, source) for j in earlier]
    records = [job_record(j, run, source) for j in jobs]
    require(any(j['name'] == 'ci-required' and j['result'] == 'success' for j in records)
            and all(j['result'] in ('success', 'skipped') for j in records), 'Missing or failed CI gate')
    artifacts = pages(api, run, 'artifacts')
    reports = {}
    selected = {}
    for job in jobs:
        for step in job.get('steps', []):
            if step['name'].startswith('Export acceptance '):
                kind = step['name'].split()[-1]
                require(SUITES.get(kind) == job['name'], 'Unknown suite export')
    for kind, title in SUITES.items():
        candidates = [j for j in jobs if j['name'] == title and j['conclusion'] == 'success']
        if not candidates:
            require(legacy or any(j['name'] == title and j['conclusion'] == 'skipped' for j in jobs),
                    'Missing suite job')
            continue
        require(len(candidates) == 1, 'Ambiguous test job')
        job = candidates[0]
        exported = any(s['name'] == 'Export acceptance ' + kind and s['conclusion'] == 'success'
                       for s in job['steps'])
        if legacy and not exported:
            continue
        attempt = number(job['run_attempt'])
        matches = [a for a in artifacts if a['name'] == f'acceptance-{kind}-{attempt}']
        require(exported and len(matches) == 1, 'Missing selected case evidence')
        selected[kind] = matches[0], attempt
    # Overlap only transport. Validate against the selected job in stable suite order.
    with ThreadPoolExecutor(max_workers=4) as pool:
        pending = {k: pool.submit(fetch, a, k) for k, (a, _) in selected.items()}
        for kind, future in pending.items():
            body = future.result()
            reports[kind] = validate_cases(body, source, run, selected[kind][1], kind)
            if kind == 'mobile-e2e' and body.get('events'):
                job = next(j for j in records if j['name'] == SUITES[kind])
                if 'seconds' in job:
                    job['phases'] = release_timing.phases(body['events'], job['start'], job['end'])
    evidence = []
    for a in artifacts:
        digest = a.get('digest') or ''
        evidence.append(dict(name=safe(a['name']), size=a.get('size_in_bytes', 0), expired=a['expired'], expires=a.get('expires_at'),
            digest=digest if re.fullmatch('sha256:[0-9a-f]{64}', digest) else None,
            url=f"{BASE}/actions/runs/{run}/artifacts/{number(a['id'])}"))
    result = dict(run=run, attempt=number(ci['run_attempt']), jobs=records, earlier_jobs=prior,
                  artifacts=evidence, cases=reports)
    result['timing'] = release_timing.summary(result, ci.get('created_at'))
    result['review'] = release_test_map.review(source, result)
    if result['review'].get('baseline') and 'mobile-e2e' in reports:
        from journey_review import trend
        result['review']['trend'] = trend(result)
    return result


def markdown(report):
    ci = report['ci']
    url = f"{BASE}/actions/runs/{ci['run']}/attempts/{ci['attempt']}"
    counts = Counter(j['result'] for j in ci['jobs'])
    lines = [f"# {report['tag']} · Release acceptance / 发版验收", '',
             f"[`{report['source']}`]({BASE}/commit/{report['source']}) · [Main CI]({url}) · "
             f"[Release / 发布]({report['release_url']})", '',
             f"Jobs / 任务 · {counts['success']} passed / 通过 · {counts['skipped']} skipped / 跳过", '',
             'Skipped checks did not run. Case counts cover exported suites only. '
             'See job logs for other checks. Manual and device acceptance are separate.',
             '跳过项未执行。用例统计仅含已导出的套件，其余检查见任务日志。真机安装和人工验收需另行核对。', '',
             f"Go gate · {report['go_gate']}"]
    if ci.get('review'):
        lines.extend(release_test_map.summary(ci['review']))
        review = ci['review']
        if 'blocking' in review:
            lines.append('- New gaps or missing device evidence / 新增缺口或设备证据缺失 · ' + str(len(review['blocking'])))
        if 'screens' in review:
            lines.append('- iPhone + iPad · ' + str(len(review['screens'])) + ' verified images / 张已核验截图')
        if 'coverage' in review.get('trend', {}):
            lines.append(f"- Go coverage / 覆盖率变化 · {review['trend']['coverage']:+.2f} pp")
    lines.extend(release_timing.markdown(ci))
    if report.get('delivery'):
        lines.extend(['', '## Delivery / 交付验收', ''])
        lines.extend(f'- {en} / {zh} · {value}' for en, zh, value in report['delivery'])
    if report.get('notice'):
        lines.extend(['', report['notice']])
    if report.get('mac_sha256'):
        lines.extend(['', f"Mac ZIP SHA-256 · `{report['mac_sha256']}`"])
    if report.get('local'):
        lines.append('Local Mac fallback / Mac 本地补发。发布任务链接保留原失败记录。')
    if report['tested_run']:
        lines.append(f"[Go test evidence / Go 测试来源]({BASE}/actions/runs/{report['tested_run']})")
    if report['cli_run']:
        lines.append(f"[Original CLI build / 原 CLI 构建]({BASE}/actions/runs/{report['cli_run']})")
    lines.extend(['', '## Cases / 逐项结果见 JSON', ''])
    for kind, rows in ci['cases'].items():
        result = Counter(r['result'] for r in rows)
        lines.append(f"- {kind} · {result['pass']} pass · {result['skip']} skip · {result['todo']} todo")
    if not ci['cases']:
        lines.append('No case exports for this commit. / 本提交没有逐项导出。')
    for title, jobs in [('CI', ci['jobs']), ('Earlier attempts / 历次执行', ci['earlier_jobs']),
                        ('Completed release jobs / 已完成的发布任务', report['builds'])]:
        if jobs:
            lines.extend(['', '## ' + title, ''])
        for j in jobs:
            lines.append(f"- [{j['name']}]({j['url']}) · {j['result']} · attempt {j['attempt']}")
            lines.extend(release_timing.job_markdown(j))
            for step in j['steps']:
                lines.append(f"  - [{step['name']}]({step['url']}) · {step['result']}" +
                             release_timing.interval(step))
    for key in ('localBuild', 'localUI'):
        if report.get(key):
            item = report[key]
            lines.extend(['', '## ' + item['name'], *release_timing.job_markdown(item)])
            lines.extend('  - ' + s['name'] + release_timing.interval(s) for s in item['steps'])
    lines.extend(['', '## Evidence / 执行证据', '',
                  'CI logs and artifacts can expire. / CI 日志与附件有保留期限。'])
    for item in ci['artifacts']:
        state = 'expired / 已过期' if item['expired'] else item['expires']
        lines.append(f"- [{item['name']}]({item['url']}) · {state}")
    return '\n'.join(lines) + '\n'


def html_report(report):
    body = json.dumps(report, ensure_ascii=False).replace('<', '\\u003c')
    return Path(__file__).with_suffix('.html').read_text(encoding='utf8').replace('__REPORT__', body)


def delivery(origin, seconds, mirror, installed):
    status = {'matched': 'Matched / 一致', 'different': 'Different / 不一致', 'unobserved': 'Not checked / 未检查'}
    return [['Build', '构建来源', origin],
            ['Runner wait', '执行器等待', str(seconds) + ' s'],
            ['Notarization and ticket', '公证与验票', 'Verified / 通过'],
            ['Both download origins', '双域名回读', mirror],
            ['Installed Mac binary', '本机菜单栏程序', status[installed.get('mac', 'unobserved')]],
            ['Installed CLI binary', '本机命令行程序', status[installed.get('cli', 'unobserved')]],
            ['Mobile devices', '移动端真机', 'Separate private delivery / 单独私有交付']]


def main(env):
    tag, source, definition = env['PRODUCT_TAG'], env['PRODUCT_SOURCE'], env['DEFINITION']
    require(env['GITHUB_REPOSITORY'] == REPO and TAG.fullmatch(tag) and SHA.fullmatch(source)
            and definition == env['GITHUB_SHA'] and SHA.fullmatch(definition), 'Untrusted release')
    run, attempt = number(int(env['GITHUB_RUN_ID'])), number(int(env['GITHUB_RUN_ATTEMPT']))
    cli = number(int(env['CLI_RUN'])) if env['CLI_RUN'] else None
    tested = number(int(env['TESTED_RUN'])) if env['TESTED_RUN'] else None
    require(env['GO_GATE'] in ('fast', 'full') and bool(tested) == (env['GO_GATE'] == 'fast'),
            'Missing Go evidence')
    incomplete = env.get('INCOMPLETE_MAC')
    require(incomplete in ('failure', 'cancelled') or
            (not incomplete and re.fullmatch('[0-9a-f]{64}', env.get('MAC_SHA', ''))), 'Invalid Mac digest')
    jobs = pages(gh, run, 'jobs', 'filter=latest&')
    builds = [job_record(j, run, definition) for j in jobs if j['status'] == 'completed']
    report = dict(schema=1, tag=tag, source=source, definition=definition, mac_sha256=None if incomplete else env['MAC_SHA'],
                  release_url=f'{BASE}/actions/runs/{run}/attempts/{attempt}', builds=builds,
                  go_gate=env['GO_GATE'], tested_run=tested, cli_run=cli, ci=collect(source, legacy=bool(cli)))
    prefix = 'acceptance'
    if env.get('MIRROR_RESULT'):
        from mac_fallback import elapsed, APP
        mac, = [job for job in jobs if job['name'] == APP]
        require(env['MIRROR_RESULT'] in ('success', 'failure', 'cancelled', 'skipped'), 'Invalid mirror state')
        report['delivery'] = delivery('Hosted recovery / 托管恢复' if cli else 'Hosted / 托管',
                                      elapsed(mac, 'started_at'), env['MIRROR_RESULT'], {})
        prefix = 'delivery'
    if incomplete:
        prefix = 'incomplete'
        report['notice'] = f'Release incomplete · Mac build {incomplete} / 发布未完成，Mac 构建失败或取消。'
    publish(report, f'{prefix}-{tag}-{run}-{attempt}', env['GITHUB_STEP_SUMMARY'])


def publish(report, prefix, summary_file):
    tag = report['tag']
    with tempfile.TemporaryDirectory() as folder:
        md, raw, html = [Path(folder) / (prefix + ext) for ext in ('.md', '.json', '.html')]
        html.write_text(html_report(report), encoding='utf8')
        md.write_text(markdown(report), encoding='utf8')
        raw.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
        pending = [md, raw, html]
        if prefix.startswith('delivery-'):
            existing = {a['name']: a['digest'] for a in gh('releases/tags/' + tag)['assets']}
            for path in (md, raw, html):
                if path.name in existing:
                    require(existing[path.name] == 'sha256:' + hashlib.sha256(path.read_bytes()).hexdigest(),
                            'Conflicting delivery evidence')
                    pending.remove(path)
        if pending:
            subprocess.run(['gh', 'release', 'upload', tag, *map(str, pending), '--repo', REPO], check=True)
        assets = gh('releases/tags/' + tag)['assets']
        for path in (md, raw, html):
            digest = 'sha256:' + hashlib.sha256(path.read_bytes()).hexdigest()
            require(any(a['name'] == path.name and a['digest'] == digest for a in assets), 'Asset verification failed')
            with open(summary_file, 'a', encoding='utf8') as summary:
                print(f'[{path.name}]({BASE}/releases/download/{tag}/{path.name})', file=summary)


def local(tag, digest=None):
    """Tie a manual fallback to the original tag and failed release without claiming hosted success."""
    source = subprocess.check_output(['git', 'rev-parse', 'HEAD'], text=True).strip()
    require(not subprocess.check_output(['git', 'status', '--porcelain', '--untracked-files=no']),
            'Manual release requires clean tracked files')
    proof = recovery(tag, source, before_build=False)
    require(proof['source'] == source, 'Check out the exact product commit')
    run = number(int(proof['cli_run']))
    ci = collect(source)
    release_test_map.enforce(ci["review"])
    if digest is None:
        return
    require(re.fullmatch('[0-9a-f]{64}', digest), 'Invalid Mac digest')
    assets = gh('releases/tags/' + tag)['assets']
    name = f'Gtmux-{tag[1:]}-macos.zip'
    matches = [a for a in assets if a['name'] == name and a['digest'] == 'sha256:' + digest]
    require(len(matches) == 1, 'Published Mac package digest mismatch')
    jobs = pages(gh, run, 'jobs', 'filter=latest&')
    data = dict(schema=1, tag=tag, source=source, definition=source, mac_sha256=digest,
                release_url=f'{BASE}/actions/runs/{run}', local=True, cli_run=run, tested_run=None,
                go_gate='Original CLI job / 见原 CLI 任务', ci=ci,
                builds=[job_record(j, run, source) for j in jobs])
    data['localBuild'] = release_timing.mac_handoff(os.environ)
    publish(data, f"acceptance-{tag}-local-{number(matches[0]['id'])}", os.devnull)


def private_preview(original, receipt, output):
    """Render a separate local copy from trusted acceptance files. Never publish it."""
    data = json.loads(Path(original).read_text(encoding="utf8"))
    local = json.loads(Path(receipt).read_text(encoding="utf8"))
    data.update(localUI=release_timing.local_ios(data, local), preview=True)
    destination = Path(output)
    destination.mkdir(mode=0o700)
    for suffix, content in [('html', html_report(data)), ('md', markdown(data)), ('json', json.dumps(data))]:
        (destination / ('timing.' + suffix)).write_text(content, encoding="utf8")


if __name__ == '__main__':
    if len(sys.argv) == 5 and sys.argv[1] == '--with-ios-timing':
        private_preview(*sys.argv[2:])
    elif len(sys.argv) == 3 and sys.argv[1] == '--verify':
        require(SHA.fullmatch(sys.argv[2]), 'Invalid release source')
        release_test_map.enforce(collect(sys.argv[2])['review'])
    elif len(sys.argv) in (3, 4) and sys.argv[1] == '--local':
        local(*sys.argv[2:])
    else:
        require(len(sys.argv) == 1, 'Unsupported arguments')
        main(os.environ)
