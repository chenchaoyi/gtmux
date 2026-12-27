"""Run unittest discovery once and preserve method outcomes without tracebacks."""
import json
from pathlib import Path
import sys
import unittest

from acceptance_cases import record


class Results(unittest.TextTestResult):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.rows = []
        self.skipped_parents = set()

    def capture(self, test, status):
        case = test.id().split('.')
        self.rows.append(record(case[0] + '.py', case[-1], status))

    def addSuccess(self, test):
        super().addSuccess(test)
        self.capture(test, 'skip' if test in self.skipped_parents else 'pass')

    def addSkip(self, test, reason):
        super().addSkip(test, reason)
        parent = getattr(test, 'test_case', test)
        if parent is test:
            self.capture(test, 'skip')
        elif parent not in self.skipped_parents:
            self.skipped_parents.add(parent)
            self.capture(parent, 'skip')

    def addExpectedFailure(self, test, err):
        super().addExpectedFailure(test, err)
        self.capture(test, 'todo')


if __name__ == '__main__':
    tests = unittest.defaultTestLoader.discover(sys.argv[1], pattern='*_test.py')
    result = unittest.TextTestRunner(resultclass=Results).run(tests)
    if not result.wasSuccessful() or not result.rows:
        sys.exit(1)
    Path(sys.argv[2]).write_text(json.dumps(result.rows))
