"""Navigation and branching over the operation log. All effects are simulated."""

from rehearsal import CASES, DEFAULT_CASE, boundary, differences, simulate
from wires import WIRES, injection

TABS = ('Steps', 'Wires', 'Changes', 'Recovery')
EDIT_VALUES = ('disconnected', 'stale')


class Debugger:
    def __init__(self, case=DEFAULT_CASE):
        self.tab = 0
        self.wire = WIRES.index('security-guardian')
        self.case = case
        self.load(case)

    def load(self, case):
        self.case = case
        self.edit = None
        self.base = simulate(case)
        self.run = self.base
        self.index = 0
        self.breaks = set()

    @property
    def steps(self):
        return self.run['steps']

    @property
    def here(self):
        return self.steps[self.index]

    @property
    def reference(self):
        return self.base['steps'][min(self.index, len(self.base['steps']) - 1)]

    def move(self, index):
        self.index = max(0, min(index, len(self.steps) - 1))

    def alter(self, value, duration=None):
        change = injection(WIRES[self.wire], self.index, value, duration)
        trial = simulate(self.case, change)
        self.edit = change
        self.run = trial
        self.move(self.index)

    def diff(self):
        return differences(self.reference, self.here)

    def handle(self, key):
        if key in ('left', 'h'):
            self.move(self.index - 1)
        elif key in ('right', 'l', ' '):
            self.move(self.index + 1)
        elif key in ('b', 'B'):
            self.move(boundary(self.steps, self.index, 1 if key == 'b' else -1))
        elif key in ('up', 'k', 'down', 'j'):
            delta = -1 if key in ('up', 'k') else 1
            if TABS[self.tab] == 'Wires':
                self.wire = (self.wire + delta) % len(WIRES)
            else:
                cases = list(CASES)
                self.load(cases[(cases.index(self.case) + delta) % len(cases)])
        elif key == 'home':
            self.move(0)
        elif key == 'end':
            self.move(len(self.steps) - 1)
        elif key in ('tab', 't'):
            self.tab = (self.tab + 1) % len(TABS)
        elif key in ('1', '2', '3', '4'):
            self.tab = int(key) - 1
        elif key == 'p':
            self.breaks.symmetric_difference_update({self.index})
        elif key == 'c':
            ahead = sorted(position for position in self.breaks
                           if self.index < position < len(self.steps))
            self.move(ahead[0] if ahead else len(self.steps) - 1)
        elif key in ('[', ']'):
            self.wire = (self.wire + (1 if key == ']' else -1)) % len(WIRES)
        elif key in ('x', 'e'):
            self.alter('disconnected' if key == 'x' else 'stale')
        elif key in ('r', 'escape'):
            self.edit = None
            self.run = self.base
            self.move(self.index)
