"""Desktop sessions and bounded numeric readings. Never read a shell transcript."""

SLOTS = 3
THEMES = ('black', 'white', 'blue')
INTERVAL = 2
SAMPLES = 60

PAPER = {'black': '#10171e', 'white': '#f0f4f4', 'blue': '#111526'}
INK = {'black': '#d9e6e9', 'white': '#203147', 'blue': '#e0e4fa'}
MUTED = {'black': '#a4bac3', 'white': '#3e5566', 'blue': '#aeb8da'}
ACCENT = {'black': '#86dfcb', 'white': '#1a5b80', 'blue': '#a0c9ff'}
MINT = {'black': '#8ed8cd', 'white': '#22654c', 'blue': '#8aebcf'}
AMBER = {'black': '#e5bd83', 'white': '#854d19', 'blue': '#ffb496'}
SELECT = {'black': '#234956', 'white': '#bedae7', 'blue': '#32446d'}


def ansi_colors(theme):
    """Keep desktop VTE and MATE Terminal on exactly the same ANSI indexes."""
    # Preserve the distinction between ANSI colors on either polarity.
    if theme == 'white':
        palette = ('#17242c #913c43 #25654c #805114 #1a5b80 #754f7c #166466 #46596c '
                   '#556b78 #a83842 #24644c #7c521e #235c7e #714778 #1d6567 #f0f4f4')
    else:
        palette = ('#10171e #f297a7 #92dbbd #f0bf8b %s #c7a2ed #73d7dc #c9d9de '
                   '#91a4ad #ffaeb6 #a4ecd7 #f9d390 #91cfff #d7aeff #96e5e4 #edf0ff'
                   % ACCENT[theme])
    return palette.split()


class Sessions:
    """An explicit click or shortcut can connect one keyboard to one shell."""

    def __init__(self):
        self.slots = ['closed'] * SLOTS
        self.panes = [0]
        self.current = 0
        self.active = False
        self.armed = False
        self.finding = False
        self.monitor = False
        self.launching = False
        self.exposed = False

    def focus(self, active):
        self.active = bool(active)
        if not self.active:
            self.armed = self.finding = self.launching = False
            if not self.monitor:
                self.exposed = False

    def park(self):
        self.exposed = self.armed = self.finding = False

    def engage(self, index):
        """An explicit launch or session start can prepare a PTY before GTK gets focus."""
        if type(index) is not int or not 0 <= index < SLOTS:
            raise ValueError('unknown workspace')
        if index not in self.panes:
            self.panes[self.panes.index(self.current)] = index
        self.current = index
        self.armed = self.exposed = True
        self.finding = self.launching = False
        if self.slots[index] == 'closed':
            self.slots[index] = 'starting'
            return True
        return False

    def enter(self, index=None):
        """Return True only for the transition that needs a new PTY."""
        if not self.active:
            return False
        return self.engage(self.current if index is None else index)

    def split(self):
        """Keep existing panes in place. Prefer an already running second shell."""
        if not self.accepts(self.current):
            return False
        if len(self.panes) == 2:
            self.panes = [self.current]
            return False
        others = [(self.current + n) % SLOTS for n in range(1, SLOTS)]
        other = next((i for i in others if self.slots[i] == 'running'), others[0])
        self.panes.append(other)
        return self.enter(other)

    def branch(self):
        """Use a free PTY only. Never replace a running or starting session."""
        if not self.accepts(self.current) or 'closed' not in self.slots:
            return False
        target = self.slots.index('closed')
        self.panes = [self.current, target]
        return self.enter(target)

    def started(self, index):
        if self.slots[index] == 'starting':
            self.slots[index] = 'running'

    def ended(self, index):
        self.slots[index] = 'closed'
        if len(self.panes) == 2 and index in self.panes:
            self.panes.remove(index)
        if self.current == index:
            # Never redirect the rest of a command into the surviving shell.
            self.current = self.panes[0]
            self.park()
        if self.idle():
            self.monitor = False

    def accepts(self, index):
        return (self.active and self.armed and self.exposed and not self.finding and not self.launching
                and self.current == index and self.slots[index] == 'running')

    def idle(self):
        return all(phase == 'closed' for phase in self.slots)


def cpu_ticks(line):
    """Keep Linux's eight aggregate counters. Guest time is already included."""
    fields = line.split()
    if not fields or fields[0] != 'cpu' or len(fields) < 9:
        return None
    cells = fields[1:9]
    if not all(s.isdecimal() and len(s) <= 20 for s in cells):
        return None
    return tuple(int(s) for s in cells)


def busy_percent(before, after):
    if before is None or after is None:
        return None
    deltas = [new - old for old, new in zip(before, after)]
    total = sum(deltas)
    if min(deltas) < 0 or total == 0:
        return None
    return 100.0 * (total - deltas[3] - deltas[4]) / total


def memory_mib(lines):
    """Return estimated used and total MiB. Missing evidence stays missing."""
    keys = ('MemTotal:', 'MemAvailable:')
    found = {}
    for line in lines.splitlines():
        words = line.split()
        if not words or words[0] not in keys:
            continue
        if (len(words) != 3 or words[2] != 'kB' or not words[1].isdecimal()
                or len(words[1]) > 20 or words[0] in found):
            return None
        found[words[0]] = int(words[1])
    if len(found) != 2:
        return None
    total, available = (found[key] for key in keys)
    if not total or available > total:
        return None
    return ((total - available) // 1024, total // 1024)


def battery_percent(text):
    value = text.strip()
    if value.isdecimal() and len(value) <= 3 and int(value) <= 100:
        return int(value)
    return None


def tick_marks(width, cell):
    """One mark every eight physical character cells, starting at column zero."""
    if cell > 0:
        for x in range(0, width, 8 * cell):
            col = x // cell
            yield x, (8 if col == 80 else 5 if col % 40 == 0 else 2)


class Readings:
    """Two minutes of aggregate CPU samples in memory, including gaps."""

    def __init__(self):
        self.last = None
        self.history = []
        self.memory = None
        self.battery = None

    def sample(self, stat, meminfo, battery):
        ticks = cpu_ticks(stat)
        self.history.append(busy_percent(self.last, ticks))
        self.last = ticks
        del self.history[:-SAMPLES]
        self.memory = memory_mib(meminfo)
        self.battery = battery_percent(battery)

    def summary(self, narrow=False):
        cpu = self.history[-1] if self.history else None
        fields = ['cpu %5.1f%%' % cpu if cpu is not None else 'cpu    --%']
        if self.memory is None:
            fields.append('mem    --')
        elif narrow:
            fields.append('mem %4d MiB' % self.memory[0])
        else:
            fields.append('mem %4d / %4d MiB' % self.memory)
        if self.battery is not None:
            fields.append('bat %3d%%' % self.battery)
        return ('  ' if narrow else '     ').join(fields)


def desktop_theme(name):
    """User variants have a content suffix so MATE reloads changed resources."""
    for variant in THEMES:
        if name == 'Trinity-' + variant or name.startswith('Trinity-' + variant + '-'):
            return variant
    return 'black'


class Activity:
    """One bit per PTY per sample. No text, length, title or command history."""

    def __init__(self):
        self.pending = 0
        self.unseen = 0
        self.history = []

    def changed(self, index, visible):
        self.pending |= 1 << index
        if not visible:
            self.unseen |= 1 << index

    def seen(self, index):
        self.unseen &= ~(1 << index)

    def sample(self, reset=False):
        if reset:
            self.history = []
            self.pending = 0
        self.history.append(self.pending)
        self.pending = 0
        del self.history[:-SAMPLES]

    def next(self, current):
        for step in range(1, SLOTS + 1):
            index = (current + step) % SLOTS
            if self.unseen & (1 << index):
                return index
        return None


def panel_states(state, unseen):
    """Expose only four visual states to the desktop notification area."""
    return tuple('free' if phase == 'closed' else
                 'unseen' if unseen & (1 << n) else
                 'selected' if n == state.current else 'open'
                 for n, phase in enumerate(state.slots))


def launcher_items(needle, actions, apps, limit):
    """Fixed operations and desktop IDs. Never evaluate the search terms."""
    words = needle.lower().strip().split()
    choices = []
    for rank, pairs in enumerate((actions, apps)):
        for order, (key, title) in enumerate(pairs):
            name = title.lower()
            if all(word in name for word in words):
                prefix = 0 if not words or name.startswith(words[0]) else 1
                choices.append((prefix, rank, order, key, title))
    return [(rank, key, title) for _, rank, _, key, title in sorted(choices)[:limit]]
