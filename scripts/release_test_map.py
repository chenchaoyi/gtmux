"""Link public test inventory to the product revision, never to the publishing checkout."""
from collections import Counter, defaultdict
import hashlib
import io
import json
from pathlib import PurePosixPath
import re
import subprocess
import tarfile
import zipfile

from acceptance_cases import record, safe
from native_acceptance import DARWIN_GO
from runner_evidence import ANDROID_RUNNER, android_devices, go_parent, literal_titles
from macos_release_source import REPO, SHA, TAG, require


def snapshot(ref):
    raw = subprocess.check_output(['git', 'archive', ref, 'docs/test'], stderr=subprocess.DEVNULL)
    plans, retired = {}, {}
    files = None
    with tarfile.open(fileobj=io.BytesIO(raw)) as archive:
        for member in archive:
            if not member.isfile():
                continue
            if member.name == 'docs/test/catalogue.json':
                files = json.load(archive.extractfile(member))['files']
            elif member.name == 'docs/test/retired.json':
                retired = json.load(archive.extractfile(member))['cases']
            elif re.fullmatch(r'docs/test/designs/[^/]+\.json', member.name):
                for case in json.load(archive.extractfile(member))['cases']:
                    require(case['id'] not in plans, 'Duplicate test design')
                    plans[case['id']] = case
    require(files and plans, 'Missing test inventory')
    return files, {k: v for k, v in plans.items() if k not in retired}


TRACKED = {'native', 'go', 'jest', 'web', 'browser', 'swift', 'widgets', 'android',
           'tooling', 'publisher', 'tooling-js', 'relay-worker', 'tunnel-worker', 'download-worker'}


def suite(path):
    if path == 'shared/worker-json.test.mts':
        return 'relay-worker'
    if path.endswith('_darwin_test.go'):
        return 'native'
    if path in ('mobileapp/ios/tests/DocumentHTMLChecks.swift',
                'mobileapp/ios/tests/DocumentMarkdownChecks.swift') or re.fullmatch('mobileapp/scripts/asc_\\w+_test[.]rb', path):
        return 'native'
    if path == 'mobileapp/scripts/test-boundary.test.ts':
        return 'jest'
    if path == ANDROID_RUNNER:
        return 'android-emulator'
    if path.startswith(('scripts/', 'mobileapp/scripts/')):
        if path.endswith('_test.py'):
            return 'publisher' if path.startswith('mobileapp/') else 'tooling'
        if path.endswith('.test.mjs') and path.startswith('mobileapp/'):
            return 'tooling-js'
        return 'other'
    if path.startswith('mobileapp/e2e/') and not path.startswith(('mobileapp/e2e/__tests__/', 'mobileapp/e2e/capture/', 'mobileapp/e2e/diagnostics/')):
        return 'jest'
    if path.endswith('_test.go'):
        return 'go'
    for prefix, kind in [('tests/web/', 'browser'), ('internal/server/web/', 'web'),
                         ('shared/UsageWidgets/', 'widgets'), ('macapp/', 'swift'),
                         ('mobileapp/android/', 'android'), ('mobileapp/src/', 'jest'),
                         ('mobileapp/__tests__/', 'jest'), ('mobileapp/e2e/', 'mobile-e2e'),
                         ('mobileapp/ios/', 'ios'), ('internal/', 'fixtures')]:
        if path.startswith(prefix):
            return kind
    root = path.split('/')[0]
    return root if root.endswith('-worker') else 'other'


def identity(path, kind, name):
    file = PurePosixPath(path)
    if kind == 'native':
        group = file.parent.name if path.endswith('.go') else file.name
        if path.endswith('.swift'):
            name = file.stem
    elif kind == 'go':
        group = file.parent.name
    elif kind in ('jest', 'mobile-e2e', 'tooling', 'publisher'):
        group = file.name
    elif kind in ('web', 'browser', 'tooling-js') or kind.endswith('-worker'):
        group = kind
    elif kind in ('swift', 'widgets') and 'Tests' in file.parts:
        group = file.parts[file.parts.index('Tests')+1] + '.' + file.stem
    elif kind == 'android' and 'java' in file.parts:
        group = '.'.join(file.with_suffix('').parts[file.parts.index('java')+1:])
    else:
        return None
    return hashlib.sha256((group + '\0' + name).encode()).hexdigest()[:20]


def source_lines(ref, files):
    # Read only tracked source blobs from the selected product, never the working tree.
    paths = [p for p in files if (p == 'scripts/ci.py' or suite(p) in ('web', 'relay-worker', 'tunnel-worker', 'tooling', 'jest', 'mobile-e2e', 'swift', 'widgets', 'go', 'browser', 'android-emulator'))
             and re.fullmatch(r'[\w./@+ -]+', p)]
    result = {}
    raw = subprocess.check_output(['git', 'cat-file', '--batch'],
                                  input=''.join(ref + ':' + p + '\n' for p in paths).encode())
    stream = io.BytesIO(raw)
    for path in paths:
        header = stream.readline().split()
        if len(header) == 3 and header[1] == b'blob':
            result[path] = stream.read(int(header[2])).decode('utf8', 'replace').splitlines()
            stream.read(1)
    return result


def browser_title(lines, name):
    if any("previewScenario(name.startsWith('LAP-006') ? name : 'LAP-004 ' + name," in text
           for text in lines) and not name.startswith('LAP-006'):
        return 'LAP-004 ' + name
    return name


def browser_matrix(case, lines):
    """Expand only literal width loops with an unambiguous title expression."""
    if not 0 < case['line'] <= len(lines):
        return []
    text = lines[case['line'] - 1]
    match = re.match(r'\s*for\s*\(const width of \[([0-9, ]+)\]\)\s*scenario\(\s*'
                     r"""(?:`([^`$]+)\$\{width\}`|(['"])([^'"]+)\3\s*\+\s*width)\s*,""", text)
    if not match or case['name'] not in text:
        return []
    widths = [w.strip() for w in match[1].split(',')]
    if not all(w.isdecimal() for w in widths):
        return []
    return [identity('', 'browser', browser_title(lines, (match[2] or match[4]) + w)) for w in widths]


def candidate(path, kind, case, lines, expanded=None):
    name, line = case['name'], case['line']
    if not expanded and case.get('dynamic') and kind not in ('tooling', 'publisher', 'native'):
        return None
    if not lines:
        return identity(path, kind, name)
    # A stale catalogue line is not sufficient to identify an enclosing declaration.
    if line > len(lines) or name not in lines[line-1]:
        hits = [i for i, text in enumerate(lines, 1) if name in text]
        if len(hits) != 1:
            return identity(path, kind, name)
        line = hits[0]
    if kind == 'go' and case.get('kind') == 'subtest':
        for text in reversed(lines[:line]):
            match = re.match(r'func (\w+)\(', text)
            if match:
                name = match[1] + '/' + re.sub(r'\s', '_', name)
                break
    if kind in ('swift', 'widgets') and 'Tests' in PurePosixPath(path).parts:
        for text in reversed(lines[:line]):
            match = re.search(r'\b(?:class|extension) (\w+)', text)
            if match:
                path = str(PurePosixPath(path).with_name(match[1] + '.swift'))
                break
    if kind == 'browser':
        name = browser_title(lines, name)
    if kind == 'mobile-e2e':
        from device_journeys import MATRIX
        if path.endswith('/smoke.test.ts') and case.get('kind') == 'live':
            return identity(path, kind, 'smoke ' + name)
        titles = [title for suites in MATRIX.values()
                  for title in suites.get(PurePosixPath(path).name[:-8], {})
                  if title == name or title.endswith(' ' + name)]
        if len(titles) == 1:
            return identity(path, kind, titles[0])
    if kind == 'jest':
        # Historical reports contain full titles only. Never match a suffix or prefix.
        groups = []
        for text in lines[:line]:
            if re.match(r'^\s*}\s*\)', text):
                while groups and groups[-1][0] >= len(text)-len(text.lstrip()):
                    groups.pop()
            match = re.match(r"""^(\s*)describe\(\s*(['"])(.+?)\2\s*,""", text)
            if match:
                groups.append((len(match[1]), match[3]))
        name = expanded or name
        if groups:
            name = ' '.join([g[1] for g in groups] + [name])
    return identity(path, kind, name)


CORE = {
    ('internal/dispatch/deliver_test.go', 'TestDeliver_NoBlindReEnter_OnceDraftEmpty'),
    ('internal/dispatch/deliver_test.go', 'TestDeliver_UnclearableDraft_FailsRatherThanDuplicate'),
    ('internal/state/frame_test.go', 'TestFrameWorking'),
    ('internal/hqnudge/hqnudge_test.go', 'TestDeliveredBatchJournalsPayloadOncePerBatch'),
}


def enforce(data):
    require(data.get('baseline') and data.get('files'), 'Missing release test baseline or catalogue')
    missing = list(data['missingCore']) + data.get('blocking', [])
    for file in data['files']:
        for entry in file['entries']:
            if entry.get('required') and entry['status'] != 'pass':
                missing.append(file['path'] + '#' + entry['id'] + ' ' + entry['status'])
    require(not missing, 'Required test evidence missing: ' + ', '.join(missing[:30]))


def binding(case, text):
    """Only relocate a table when its reviewed parent has exactly one Run site."""
    if 'goParent' in case:
        parent = case['goParent']
        hits = [n for n, ln in enumerate(text, 1) if 't.Run(' in ln and go_parent(text, n) == parent]
        require(case.get('kind') == 'subtest' and len(hits) == 1,
                'Review changed Go table ' + case['id'] + ' in ' + parent)
        return dict(case, line=hits[0])
    if 'supportLine' in case:
        line = case['supportLine']
        hits = [n for n, ln in enumerate(text, 1) if ln.strip() == line]
        require(case.get('kind') == 'reviewed-selector' and len(hits) == 1 and case['name'] in line
                and (re.fullmatch(r'[A-Z][A-Z0-9_]* = [{]', line) or
                     (line.startswith('await driver.$(') and '.waitForDisplayed(' in line)),
                'Review changed support selector ' + case['id'])
        return dict(case, line=hits[0])
    return case


def check_bindings(files, lines, rules, legacy=None):
    for path, file in files.items():
        if path.endswith('_darwin_test.go'):
            tests = {case['name'] for case in file['cases'] if case.get('kind') not in ('TestMain harness', 'Benchmark')}
            require(path in DARWIN_GO and tests == set(DARWIN_GO[path]), 'Unregistered Darwin checks in ' + path)
        for original in file['cases']:
            text = lines.get(path, [])
            case = binding(original, text)
            # A helper in a non-runner file cannot produce a test result.
            # Match the same frozen support identities as the release inventory.
            if (suite(path) == 'other' and case.get('kind') == 'reviewed-selector'
                    and 'supportLine' not in case):
                reason, digest = (legacy or {}).get(case['id'], (None, None))
                require(reason == 'support' and digest == record(path, case['name'], 'pass')['id'],
                        'Unbound helper ' + path + '#' + case['id'] + ': map the executable test instead')
            if (suite(path) == 'go' and case.get('kind') == 'subtest' and case.get('dynamic')
                    and case['id'] not in rules):
                require(go_parent(text, case['line']), 'Unbound table ' + path + '#' + case['id'])


def inventory(files, plans, previous, cases, lines=None, baseline=None, devices=None, legacy=None, rules=None):
    children = defaultdict(list)
    by_id, locations = defaultdict(list), defaultdict(list)
    for kind, rows in cases.items():
        for pos, row in enumerate(rows, 1):
            by_id[kind, row['id']].append((pos, row['result']))
            if kind == 'go' and row['id'] != record(row['suite'], row['test'], row['result'])['id']:
                children[row['suite'], row['test']].append(pos)
            if kind == 'jest' and row.get('location') and not row.get('declaration'):
                locations[row['location']].append((pos, row['result']))
    sources, counts, owners = [], Counter(), Counter()
    missing_core = set(CORE)
    legacy = legacy or {}
    blocking = []
    source_ids = defaultdict(list)
    for kind, rows in cases.items():
        for pos, row in enumerate(rows, 1):
            if row.get('declaration'):
                source_ids[kind, row['declaration']].append((pos, row['result']))
    for path, file in sorted(files.items()):
        kind = suite(path)
        entries = []
        old = {c['id'] for c in (baseline or {}).get(path, {}).get('cases', [])}
        text = (lines or {}).get(path, [])
        symbols = {m[1] for ln in text if (m := re.match(r'func (Test\w+)\(', ln))} if kind == 'go' else set()
        titles = defaultdict(set)
        if kind == 'jest':
            for item in file['cases']:
                titles[item['line']].add(item['name'])
        for original in file['cases']:
            case = binding(original, text)
            name = case['name']
            role = case.get('kind')
            support = role in ('TestMain harness', 'Benchmark') or kind == 'fixtures' or 'supportLine' in case
            matrix = browser_matrix(case, text) if kind == 'browser' else []
            if kind == 'jest':
                matrix = [candidate(path, kind, case, text, title) for title in literal_titles(text, case)]
            key = candidate(path, kind, case, text)
            keys = matrix or ([key] if key else [])
            groups = [by_id[kind, k] for k in keys]
            if kind == 'mobile-e2e' and path.endswith('/usage-clarity.test.ts') and name.startswith('`keeps historical capacity'):
                from device_journeys import IPHONE
                groups = [by_id[kind, identity(path, kind, title)] for title in IPHONE['usage-clarity']]
            if kind == 'jest' and not matrix and 0 < case['line'] <= len(text):
                # Path/line evidence belongs to the current declaration only.
                # A retired title may still occupy this line in the catalogue.
                declaration = text[case['line']-1]
                literal = re.search(r"""\b(?:it|test)(?:\.\w+)*\s*\(\s*(['"`])(.+?)\1\s*,""", declaration)
                if literal:
                    # Prefer exact titles over historical fragments. Some reviewed
                    # selectors contain only a stable prefix of a longer test title.
                    current = (name == literal[2] or
                               (literal[2] not in titles[case['line']] and name in literal[0]))
                else:
                    current = name in declaration or (case.get('dynamic') and len(titles[case['line']]) == 1)
                if current:
                    token = identity(path, kind, str(case['line']))
                    qualified = hashlib.sha256((path + '\0' + str(case['line'])).encode()).hexdigest()[:20]
                    rows_at_line = source_ids[kind, qualified] or locations[token]
                    if rows_at_line:
                        # Parameterized declarations can emit several distinct full names.
                        instances = defaultdict(list)
                        for pos, outcome in rows_at_line:
                            # .each tables without placeholders repeat the same title.
                            key = pos if '.each(' in declaration else cases[kind][pos-1]['id']
                            instances[key].append((pos, outcome))
                        groups = list(instances.values())
            signature = record(path, name, 'pass')['id']
            reason, digest = legacy.get(case['id'], (None, None))
            rule = (rules or {}).get(case['id'], {}) if digest == signature else {}
            extra = {}
            if rule:
                from registration import reconcile
                groups, extra = reconcile(rule, text, path, kind, by_id, source_ids, cases)
            elif signature == digest and kind == 'swift' and name in '\n'.join(text):
                direct_id = identity(path, kind, name)
                if (not any(groups) and by_id[kind, direct_id] and sum(bool(re.search(
                        r'\bfunc\s+' + re.escape(name) + r'\s*\(', ln)) for ln in text) == 1):
                    groups = [by_id[kind, direct_id]]
            elif signature == digest and kind == 'mobile-e2e' and not any(groups):
                from device_journeys import required
                from registration import device_scope
                if key not in required() and name in '\n'.join(text):
                    extra.update(status='outside', scope=device_scope(path, case))
            if 'supportLine' in case or (signature == digest and reason == 'support' and role == 'reviewed-selector'):
                groups = []
            matches = [row for group in groups for row in group]
            for pos, _ in matches:
                owners[kind, pos] += 1
            refs = [ref for ref in case.get('design', '').split(',') if ref in plans]
            direct = [ref for ref in refs if re.search(
                r'(?<![A-Z])' + re.escape(ref).replace(r'\-', '[-_]?') + r'(?![0-9])', name)]
            if not direct and len(refs) == 1 and len(file['cases']) == 1:
                direct = refs
            entry = dict(line=case['line'], groups=groups, id=case['id'], refs=direct)
            entry.update(extra)
            if signature == digest:
                entry['legacy'] = reason
                if reason == 'support' and role == 'reviewed-selector':
                    support = True
            if not rule and kind == 'go' and role == 'subtest' and not keys:
                parent = go_parent(text, case['line'])
                if parent and len(by_id[kind, identity(path, kind, parent)]) == 1:
                    related = children[PurePosixPath(path).parent.name, parent]
                    if related:
                        entry.update(parent=parent, related=related)
                        # A sole Run site owns only its immediate children. Nested,
                        # helper, or colliding subtests remain unresolved.
                        start = next(i for i, ln in enumerate(text) if re.match(
                            r'func ' + re.escape(parent) + r'\(', ln))
                        end = next((i for i in range(start+1, len(text))
                                    if text[i].startswith('}')), len(text))
                        child_rows = [cases['go'][i-1] for i in related]
                        if (sum(ln.count('.Run(') for ln in text[start:end]) == 1
                                and all(row.get('depth') == 1 for row in child_rows)
                                and len({row['id'] for row in child_rows}) == len(related)
                                and not any(re.search(r'(?<!\.)\bt\b(?!\s*\.)', ln)
                                            for ln in text[start+1:case['line']-1])):
                            entry['groups'] = [[(i, row['result'])] for i, row in zip(related, child_rows)]
                            entry.pop('related')
                            for i in related:
                                owners[kind, i] += 1
            if kind == 'go' and role == 'Test' and text and name not in symbols:
                if entry.get('legacy') == 'retired' and rules:
                    entry.update(status='retired', scope='removed')
                else:
                    entry['reason'] = 'retired' if entry.get('legacy') == 'retired' else 'stale'
            if kind == 'android-emulator' and role == 'check':
                entry['scenario'] = safe(name)
                if devices and all(name in devices.get(k, {}).get('names', [])
                                   for k in ('phone', 'tablet')):
                    entry['status'] = 'pass'
            if kind == 'mobile-e2e':
                from device_journeys import required
                if key in required() or (path.endswith('/usage-clarity.test.ts') and groups and len(groups) == 4):
                    entry['required'] = 'core'
            if kind == 'native' and not support:
                entry['required'] = 'core'
            elif (path, name) in CORE:
                entry['required'] = 'core'
                missing_core.discard((path, name))
            elif support:
                entry['status'] = 'support'
            elif baseline is not None and case['id'] not in old and (kind in TRACKED or 'scenario' in entry):
                entry['required'] = 'new'
            entries.append(entry)
        sources.append(dict(path=path, suite=kind, layer=file['layer'], entries=entries))
    for source in sources:
        for entry in source['entries']:
            groups = entry.pop('groups')
            matches = [row for group in groups for row in group]
            status = entry.get('status', 'unknown')
            if status != 'unknown' or entry.get('reason') in ('retired', 'stale'):
                pass
            elif source['suite'] not in cases:
                entry['reason'] = 'unexported'
            elif not groups:
                entry['reason'] = 'dynamic'
            elif any(len(group) > 1 for group in groups) or any(
                    owners[source['suite'], pos] > 1 for pos, _ in matches):
                entry['reason'] = 'ambiguous'
            elif not all(groups):
                entry['reason'] = 'absent'
            else:
                entry['pos'] = matches[0][0]
                if len(matches) > 1:
                    entry['instances'] = [p for p, _ in matches]
                status = next((s for _, s in matches if s != 'pass'), 'pass')
            if status == 'unknown' and legacy and (rules or not entry.get('legacy')):
                blocking.append(source['path'] + '#' + entry['id'])
            entry['status'] = status
            counts[status] += 1
    for source in sources:
        index = {e['id']: e for e in source['entries']}
        for entry in source['entries']:
            if entry.get('alias'):
                target = index.get(entry['alias'], {})
                if not target.get('pos'):
                    blocking.append(source['path'] + '#' + entry['id'])
                else:
                    entry.update(line=target['line'], ownerPos=target['pos'])
    gaps = Counter(e['reason'] for f in sources for e in f['entries'] if 'reason' in e)
    designs = []
    for key, plan in sorted(plans.items()):
        change = ('unknown' if previous is None else 'new' if key not in previous else
                  'retained' if plan == previous[key] else 'changed')
        designs.append(dict(id=key, layer=plan['layer'], change=change,
                            files=plan['planned_files'], title=safe(plan['description']),
                            property=key.startswith('PBT-') or bool(re.search(
                                r'\bPBT\b|property[- ]based|rapid state machine',
                                plan['description'], re.I))))
    disposition = Counter(e.get('legacy', 'new') for f in sources for e in f['entries']
                          if e['status'] == 'unknown')
    return dict(blocking=blocking, disposition=dict(disposition), missingCore=sorted(p + "#" + n for p, n in missing_core), files=sources, matches=dict(counts), gaps=dict(gaps), designs=designs,
                layers=dict(Counter(x['layer'] for x in designs)),
                changes=dict(Counter(x['change'] for x in designs)),
                removed=sorted(previous.keys()-plans.keys()) if previous is not None else [])


def profile(data):
    lines = data.decode('utf8').splitlines()
    require(lines and lines[0] == 'mode: atomic', 'Invalid coverage mode')
    blocks = {}
    for line in lines[1:]:
        match = re.fullmatch(r'github.com/' + re.escape(REPO) +
                             r'/([\w/-]+)/[\w.-]+\.go:\d+\.\d+,\d+\.\d+ (\d+) (\d+)', line)
        require(match, 'Invalid coverage block')
        pkg, size, hits = match.groups()
        require(all(part and part not in ('.', '..') for part in pkg.split('/')), 'Invalid package')
        key = line.split()[0]
        old = blocks.get(key)
        require(not old or old[1] == int(size), 'Inconsistent statement count')
        blocks[key] = (pkg, int(size), int(hits) > 0 or bool(old and old[2]))
    packages = defaultdict(lambda: dict(covered=0, total=0))
    for pkg, size, hit in blocks.values():
        packages[pkg]['total'] += size
        packages[pkg]['covered'] += size if hit else 0
    total = sum(p['total'] for p in packages.values())
    require(total, 'Empty coverage profile')
    return dict(total=total, covered=sum(p['covered'] for p in packages.values()),
                packages=dict(sorted(packages.items())))


def coverage(ci, fetch):
    jobs = [j for j in ci['jobs'] if j['name'] == 'test' and j['result'] == 'success']
    if len(jobs) != 1:
        return {'status': 'no-job'}
    attempt = jobs[0]['attempt']
    names = {f'go-coverage-{attempt}'}
    if ci['attempt'] == attempt == 1:
        names.add('go-coverage')
    archives = [a for a in ci['artifacts'] if a['name'] in names]
    if (len(archives) != 1 or archives[0]['expired'] or not archives[0]['digest']
            or archives[0].get('size', 0) > 12_000_000):
        return {'status': 'unavailable'}
    artifact = archives[0]
    try:
        data = fetch(artifact)
        require('sha256:' + hashlib.sha256(data).hexdigest() == artifact['digest'], 'Digest mismatch')
        with zipfile.ZipFile(io.BytesIO(data)) as z:
            require(z.namelist() == ['coverage.out'] and z.infolist()[0].file_size <= 32_000_000,
                    'Invalid profile archive')
            return dict(status='measured', artifact=artifact['name'], attempt=attempt,
                        **profile(z.read('coverage.out')))
    except (ValueError, OSError, subprocess.SubprocessError, zipfile.BadZipFile, RuntimeError):
        return {'status': 'unverified'}


def fetch_profile(artifact):
    aid = artifact['url'].rsplit('/', 1)[1]
    require(aid.isdecimal(), 'Invalid profile ID')
    return subprocess.check_output(['gh', 'api', f'repos/{REPO}/actions/artifacts/{aid}/zip'], timeout=60)


def prior_tag(source):
    # Run 53187669316 stopped before publication. Preserve the immutable
    # tag without treating its unshipped scenarios as existing regressions.
    tag = subprocess.check_output(['git', 'describe', '--tags', '--first-parent',
                                   '--abbrev=0', '--match', 'v[0-9]*', '--exclude', '*-*',
                                   '--exclude', 'v1.0.275',
                                   source+'^'], text=True, stderr=subprocess.DEVNULL).strip()
    require(TAG.fullmatch(tag), 'No stable release baseline')
    return tag


def release_suites(source):
    files, _ = snapshot(source)
    old, _ = snapshot(prior_tag(source))
    required = {'go'}
    for path, file in files.items():
        previous = {c['id'] for c in old.get(path, {}).get('cases', [])}
        if any(c['id'] not in previous for c in file['cases']):
            required.add('android' if path == ANDROID_RUNNER else suite(path))
    return required & TRACKED


def rules_for(source):
    path = 'scripts/registration.json'
    if not subprocess.check_output(['git', 'ls-tree', '--name-only', source, '--', path]):
        require(not subprocess.check_output(['git', 'ls-tree', '--name-only', source, '--',
                                             'scripts/native_acceptance.py']), 'Missing registration rules')
        return None
    data = json.loads(subprocess.check_output(['git', 'show', source + ':' + path]))
    require(isinstance(data, dict) and data, 'Missing registration rules')
    return data


def legacy_gaps(source):
    legacy = None
    if subprocess.check_output(['git', 'ls-tree', '--name-only', source, '--',
                                'scripts/legacy_gaps.json', 'scripts/device_journeys.py']):
        raw = subprocess.check_output(['git', 'show', source + ':scripts/legacy_gaps.json'])
        legacy = json.loads(raw)
        require(isinstance(legacy, dict) and len(legacy) == 636 and
                hashlib.sha256(raw).hexdigest() == "8238b130cf93c488141e578a0b83175920427fb1eb61c3965b732e18b339e1df",
                'Unexpected historical gap baseline')
    return legacy


def review(source, ci, fetch=fetch_profile):
    require(SHA.fullmatch(source), 'Invalid product commit')
    result = dict(go=coverage(ci, fetch), baseline=None)
    try:
        files, plans = snapshot(source)
    except (subprocess.CalledProcessError, KeyError, ValueError):
        return result
    baseline = previous = None
    try:
        tag = prior_tag(source)
        baseline, previous = snapshot(tag)
        result['baseline'] = tag
    except (subprocess.CalledProcessError, KeyError, ValueError):
        pass
    lines = source_lines(source, files)
    devices = android_devices(source, ci, fetch, lines.get(ANDROID_RUNNER, []))
    result['devices'] = devices
    legacy = legacy_gaps(source)
    result.update(inventory(files, plans, previous, ci['cases'], lines, baseline, devices, legacy, rules_for(source)))
    if legacy:
        from device_journeys import verify
        try:
            rows = ci['cases'].get('mobile-e2e', [])
            verify(rows)
            from journey_review import screenshots
            result['screens'] = screenshots(ci, rows, fetch)
        except (ValueError, KeyError, RuntimeError, OSError, subprocess.SubprocessError, zipfile.BadZipFile):
            result['blocking'].append('iOS simulator evidence')
        for name in ('phone', 'tablet'):
            if devices.get(name, {}).get('status') != 'verified':
                result['blocking'].append('Android ' + name)

    return result


def summary(review):
    lines = ['', '## Test scope / 测试范围', '']
    if 'files' in review:
        changes = review['changes']
        lines.append(f"Active designs / 有效设计 {len(review['designs'])} · Files / 文件 {len(review['files'])}")
        if review['baseline']:
            lines.append(f"- {review['baseline']} → New / 新增 {changes.get('new', 0)} · "
                         f"Changed / 变更 {changes.get('changed', 0)} · Retained / 回归候选 {changes.get('retained', 0)}")
        else:
            lines.append('- No baseline / 无可比基线')
        lines.append('- PBT ' + str(sum(x['property'] for x in review['designs'])))
        lines.append('- Entries / 登记项 · ' + ' · '.join(f'{k} {v}' for k, v in sorted(review['matches'].items())))
        for group in ('core', 'new'):
            selected = [e for f in review['files'] for e in f['entries'] if e.get('required') == group]
            passed = sum(e['status'] == 'pass' for e in selected)
            total = len(selected) + (len(review['missingCore']) if group == 'core' else 0)
            lines.append(f'- Required / 必验 {group} · {passed}/{total}')
        for device, evidence in review.get('devices', {}).items():
            count = sum(len(s['cases']) for s in evidence.get('shards', []))
            lines.append(f"- Android {device} emulator / 模拟器 · {evidence['status']} · {count}")
        lines.append('Retained does not imply executed. / 沿用不代表本次已执行。')
    else:
        lines.append('Inventory unavailable / 无法取得测试目录')
    g = review['go']
    lines.extend(['', '### Go statement coverage / Go 语句覆盖率', ''])
    if not g.get('total'):
        return lines + ['No verified profile / 无可验证的覆盖率文件']
    lines.extend([f"{g['covered']} / {g['total']} · {100*g['covered']/g['total']:.1f}% · "
                  "All profile blocks / 按全部覆盖块计算", '',
                  '| Package / 包 | Hit / 命中 | Total / 总计 | % |', '|---|---:|---:|---:|'])
    for name, pkg in g['packages'].items():
        pct = f"{100*pkg['covered']/pkg['total']:.1f}" if pkg['total'] else '—'
        lines.append(f"| `{name}` | {pkg['covered']} | {pkg['total']} | {pct} |")
    return lines + ['']


if __name__ == '__main__':
    import argparse
    parser = argparse.ArgumentParser()
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument('--check-bindings', action='store_true')
    mode.add_argument('--check-jest', type=argparse.FileType('r'))
    args = parser.parse_args()
    source = subprocess.check_output(['git', 'rev-parse', 'HEAD'], text=True).strip()
    if args.check_bindings:
        files, _ = snapshot(source)
        check_bindings(files, source_lines(source, files), rules_for(source) or {}, legacy_gaps(source))
        print('Release source anchors verified')
        raise SystemExit(0)
    doc = json.load(args.check_jest)
    require(doc['source'] == source and doc['kind'] == 'jest' and doc['cases'], 'Wrong Jest evidence')
    files, plans = snapshot(source)
    files = {p: f for p, f in files.items() if suite(p) == 'jest'}
    legacy = legacy_gaps(source)
    require(files and legacy, 'Missing test inventory or historical gap baseline')
    check = inventory(files, plans, {}, {'jest': doc['cases']}, source_lines(source, files), legacy=legacy, rules=rules_for(source))
    require(not check['blocking'], 'Unresolved Jest results ' + ', '.join(check['blocking'][:30]))
    print('Jest inventory', check['matches'])
