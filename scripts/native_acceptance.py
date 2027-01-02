"""Run the native host checks omitted by Linux and SwiftPM discovery."""
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

from acceptance_cases import record
from macos_release_source import REPO, require


DARWIN_GO = {
    'internal/launchhost/app_darwin_test.go': ('TestMacBundleNamePreferenceAndFallback',),
    'internal/ghostty/focus_darwin_test.go': ('TestFocusLiteralScriptParity',),
}


def go_receipt(package, title, events):
    results = [event['Action'] for event in map(json.loads, events.splitlines())
               if event.get('Package') == package and event.get('Test') == title
               and event.get('Action') in ('pass', 'skip', 'fail')]
    require(results == ['pass'], 'Missing or invalid Darwin result for ' + package + '.' + title)
    return record(package.rsplit('/', 1)[-1], title, 'pass')


def ruby_receipts(path, output):
    expected = re.findall(r'^  def (test_\w+)', path.read_text(), re.M)
    passed = re.findall(r'^passed (test_\w+)$', output, re.M)
    require(expected and len(set(expected)) == len(expected) and sorted(passed) == sorted(expected),
            'Incomplete Ruby checks for ' + path.name)
    return [record(path.name, name, 'pass') for name in passed]


def run():
    rows = []
    for path in sorted(Path('mobileapp/scripts').glob('asc_*_test.rb')):
        rows.extend(ruby_receipts(path, subprocess.check_output(['ruby', path], text=True)))
    with tempfile.TemporaryDirectory() as root:
        for module in ('DocumentHTML', 'DocumentMarkdown'):
            source = Path('mobileapp/ios')
            checks = source / 'tests' / (module + 'Checks.swift')
            binary = Path(root) / module
            subprocess.run(['swiftc', source / 'Documents' / (module + '.swift'),
                            checks, '-o', binary], check=True)
            subprocess.run([binary], check=True)
            rows.append(record(checks.name, checks.stem, 'pass'))
    for path, titles in DARWIN_GO.items():
        package = str(Path(path).parent)
        pattern = '^(' + '|'.join(map(re.escape, titles)) + ')$'
        events = subprocess.check_output(['go', 'test', '-count=1', '-json', '-run', pattern,
                                          './' + package], text=True)
        rows.extend(go_receipt('github.com/' + REPO + '/' + package, title, events) for title in titles)
    return rows


if __name__ == '__main__':
    receipts = run()
    Path(sys.argv[1]).write_text(json.dumps(receipts))
    print('Native host checks passed:', len(receipts))
