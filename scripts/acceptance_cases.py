"""Extract only test identities and outcomes on trusted main runners."""
import hashlib
import json
import os
from pathlib import Path
import re
import sys
import xml.etree.ElementTree as ET


def cases(kind, stream):
    if kind == 'go':
        for line in stream:
            event = json.loads(line)
            if event.get('Test') and event['Action'] in ('pass', 'fail', 'skip'):
                yield event['Package'].split('/')[-1], event['Test'], event['Action']
    elif kind == 'jest':
        for name, item, status in jest_cases(stream):
            yield name, item['fullName'], status
    elif kind in ('swift', 'widgets'):
        for line in stream:
            match = re.search(r"Test Case '-\[([\w.]+) (\w+)\]' (passed|skipped|failed) \(", line)
            if match:
                yield match[1], match[2], {'passed': 'pass', 'skipped': 'skip', 'failed': 'fail'}[match[3]]
    elif kind == 'android':
        for case in ET.parse(stream).iter('testcase'):
            result = 'pass'
            if case.find('skipped') is not None:
                result = 'skip'
            if case.find('failure') is not None or case.find('error') is not None:
                result = 'fail'
            yield case.get('classname', kind), case.attrib['name'], result
    elif kind in ('web', 'browser', 'relay-worker', 'download-worker', 'tunnel-worker', 'tooling-js'):
        for line in stream:
            match = re.match(r'^\s*(not ok|ok) \d+ - (.*)', line)
            if match:
                name, _, directive = match[2].partition(' # ')
                # Vitest TAP emits passing containers for files and nested describe blocks.
                if kind == 'tunnel-worker' and directive.rstrip().endswith('{'):
                    continue
                status = ('skip' if directive.upper().startswith('SKIP') else 'todo' if directive.upper().startswith('TODO')
                          else 'pass' if match[1] == 'ok' else 'fail')
                yield kind, name, status
    else:
        raise ValueError('Unsupported test format')


def record(suite, name, status):
    # Dynamic parameters, paths, and diagnostic output never become labels.
    digest = hashlib.sha256(f'{suite}\0{name}'.encode()).hexdigest()[:20]
    label = name.split('/')[0] if re.fullmatch(r'Test\w+(?:/.*)?', name) else name
    return {'suite': safe(suite), 'test': safe(label), 'id': digest, 'result': status}


def safe(value):
    if re.fullmatch(r'(?:Test|test)[A-Z_]\w{1,160}', value):
        return value
    if (not re.fullmatch(r'[\w .()\[\],+:’\-]{1,170}', value)
            or re.search(r'(?i)token|secret|password|bearer|credential|[a-z0-9]{28}', value)):
        return 'case'
    return value


def jest_cases(stream):
    for suite in json.load(stream)['testResults']:
        for item in suite['assertionResults']:
            status = {'passed': 'pass', 'failed': 'fail', 'pending': 'skip',
                      'skipped': 'skip', 'disabled': 'skip', 'todo': 'todo'}[item['status']]
            item['_source'] = suite['name']
            yield Path(suite['name']).name, item, status


def jest_rows(stream):
    for name, item, status in jest_cases(stream):
        row = record(name, item['fullName'], status)
        line = (item.get('location') or {}).get('line')
        if type(line) is int and line > 0:
            row['location'] = record(name, str(line), status)['id']
            try:
                path = Path(item['_source']).resolve().relative_to(Path(__file__).resolve().parents[1])
                row['declaration'] = record(str(path), str(line), status)['id']
            except ValueError:
                pass
        yield row


# Track the behavior by package and test, independent of file moves and line numbers.
REGRESSIONS = {
    ('terminal', 'TestCmuxFocusByClientTTY'): 1542,
    ('events', 'TestAFlagshipTheCommanderDrivesIsNotReapable'): 1160,
    ('events', 'TestOnlyADeliveredPromptGetsAnAuthor'): 1156,
    ('hq', 'TestOrphanTailOnlySuggestsWhatTheShortageCanUse'): 1109,
}


def require_regressions(stream):
    results = {key: [] for key in REGRESSIONS}
    for line in stream:
        event = json.loads(line)
        package = event.get('Package', '')
        if not package.startswith('github.com/chenchaoyi/gtmux/internal/'):
            continue
        key = package.split('/internal/', 1)[1], event.get('Test')
        if key in results and event['Action'] in ('pass', 'fail', 'skip'):
            results[key].append(event['Action'])
    failures = [f'#{REGRESSIONS[key]} {key[0]}/{key[1]}: {", ".join(states) or "missing"}'
                for key, states in results.items() if states != ['pass']]
    if failures:
        raise SystemExit('Expected one pass per regression test:\n' + '\n'.join(failures))
    print(f'{len(results)} issue regression tests passed.')


if __name__ == '__main__':
    if sys.argv[1:2] == ['regressions']:
        with Path(sys.argv[2]).open(encoding='utf8') as stream:
            require_regressions(stream)
        sys.exit(0)
    if sys.argv[1:] == ['console']:
        for line in sys.stdin:
            event = json.loads(line)
            if event.get('Action') in ('output', 'build-output'):
                sys.stdout.write(event.get('Output', ''))
        sys.exit(0)
    kind, src, dest = sys.argv[1:]
    rows = []
    paths = sorted(Path(src).glob('TEST-*.xml')) if kind == 'android' else [Path(src)]
    for path in paths:
        with path.open(encoding='utf8', errors='replace') as stream:
            if kind == 'jest':
                rows.extend(jest_rows(stream))
            elif kind == 'go':
                for suite, title, outcome in cases(kind, stream):
                    row = record(suite, title, outcome)
                    row['depth'] = title.count('/')
                    rows.append(row)
            elif kind in ('tooling', 'publisher', 'native'):
                rows.extend(json.load(stream))
            else:
                rows.extend(record(*case) for case in cases(kind, stream))
    if not rows:
        raise SystemExit('Empty test result set')
    Path(dest).write_text(json.dumps(dict(source=os.environ['GITHUB_SHA'], run=int(os.environ['GITHUB_RUN_ID']),
        attempt=int(os.environ['GITHUB_RUN_ATTEMPT']), kind=kind, cases=rows)), encoding='utf8')
