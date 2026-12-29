"""Run the native host checks omitted by Linux and SwiftPM discovery."""
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

from acceptance_cases import record
from macos_release_source import require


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
    title = 'TestMacBundleNamePreferenceAndFallback'
    events = subprocess.check_output(['go', 'test', '-count=1', '-json', '-run', '^' + title + '$',
                                      './internal/launchhost'], text=True)
    results = [event['Action'] for event in map(json.loads, events.splitlines())
               if event.get('Test') == title and event['Action'] in ('pass', 'skip', 'fail')]
    require(results == ['pass'], 'Missing Darwin launch test')
    rows.append(record('launchhost', title, 'pass'))
    return rows


if __name__ == '__main__':
    receipts = run()
    Path(sys.argv[1]).write_text(json.dumps(receipts))
    print('Native host checks passed:', len(receipts))
