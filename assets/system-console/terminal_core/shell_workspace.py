"""Pure state and validation for desktop-terminal. No terminal text is stored here."""

SLOTS = 3
CASES = ('conversion', 'interrupted', 'kernel-trial', 'fallback', 'patch', 'update')
MAX_BYTES = 1024 * 1024
MAX_STEPS = 512


class Sessions:
    """At most one shell can receive input. Focus changes never start a shell."""

    def __init__(self):
        self.slots = ['closed'] * SLOTS
        self.current = 0
        self.armed = False
        self.active = False
        self.visible = True

    def focus(self, active):
        self.active = bool(active)
        if not self.active:
            self.park()

    def park(self):
        self.armed = False

    def show(self, visible):
        self.park()
        self.visible = bool(visible)
        if not self.visible:
            self.active = False

    def choose(self, index):
        if type(index) is not int or not 0 <= index < SLOTS:
            raise ValueError('unknown workspace')
        self.park()
        self.current = index

    def enter(self):
        """Only an explicit user action on the active surface arms input."""
        if not self.visible or not self.active:
            return False
        self.armed = True
        if self.slots[self.current] == 'closed':
            self.slots[self.current] = 'starting'
            return True
        return False

    def started(self, index, ok):
        if self.slots[index] != 'starting':
            return
        if ok:
            self.slots[index] = 'running'
        else:
            self.ended(index)

    def ended(self, index):
        self.slots[index] = 'closed'
        if self.current == index:
            self.park()

    def accepts(self, index):
        return (self.visible and self.active and self.armed and self.current == index
                and self.slots[index] == 'running')


def request(case, fault=None):
    """Build a fixed simulation request. No text from a shell is an argument."""
    if case not in CASES:
        raise ValueError('unknown case')
    args = ['/usr/bin/system-console', 'simulate', case, '--json']
    if fault is not None:
        if type(fault) is not int or not 0 <= fault < MAX_STEPS:
            raise ValueError('unknown instruction')
        args += ['--wire', 'security-guardian', '--at', str(fault + 1)]
    return args


def label(value, limit):
    if type(value) is not str or not value or len(value) > limit or not value.isprintable():
        raise ValueError('invalid display field')
    return value


class Trace:
    """Retain just a bounded, printable projection of a simulated run."""

    def __init__(self, report, expected):
        if (not isinstance(report, dict) or report.get('simulation') is not True
                or expected not in CASES or report.get('case') != expected):
            raise ValueError('expected a matching simulation')
        rows = report.get('steps')
        if not isinstance(rows, list) or not 0 < len(rows) <= MAX_STEPS:
            raise ValueError('invalid step count')
        self.outcome = label(report.get('outcome'), 32)
        self.steps = []
        for i, row in enumerate(rows):
            if (not isinstance(row, dict) or type(row.get('index')) is not int
                    or row['index'] != i or not isinstance(row.get('choice'), dict)):
                raise ValueError('invalid step')
            choice = row['choice']
            if choice.get('optional_work') not in ('allow', 'hold'):
                raise ValueError('invalid decision')
            reasons = choice.get('reasons')
            if not isinstance(reasons, list) or len(reasons) > 16:
                raise ValueError('invalid reasons')
            self.steps.append((label(row.get('block'), 40), label(row.get('operation'), 240),
                               choice['optional_work'], [label(r, 60) for r in reasons],
                               label(row.get('reason') or '-', 240)))
        self.index = 0

    def move(self, pos):
        self.index = min(len(self.steps) - 1, max(0, pos))

    def next_block(self):
        selected = self.steps[self.index][0]
        while self.index + 1 < len(self.steps) and self.steps[self.index][0] == selected:
            self.index += 1
