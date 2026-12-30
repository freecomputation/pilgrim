"""Build a local application plan from desktop IDs. Typed text is never executed."""

TOOLS = {
    'notes': ('pluma.desktop', 'org.mate.pluma.desktop', 'org.gnome.gedit.desktop'),
    'writer': ('libreoffice-writer.desktop', 'pluma.desktop', 'org.mate.pluma.desktop'),
    'web': ('abrowser.desktop', 'firefox.desktop', 'org.mozilla.firefox.desktop'),
    'files': ('caja-browser.desktop', 'caja-folder-handler.desktop', 'org.mate.Caja.desktop'),
    'shell': ('desktop-terminal.desktop', 'mate-terminal.desktop'),
    'inspect': ('system-console.desktop',),
    'resources': ('mate-system-monitor.desktop', 'org.mate.SystemMonitor.desktop'),
}

TASKS = {
    'write': ('Write', 'accessories-text-editor', ('writer', 'files')),
    'research': ('Research', 'web-browser', ('web', 'notes')),
    'develop': ('Develop', 'utilities-terminal', ('shell', 'notes')),
    'inspect': ('Inspect', 'utilities-system-monitor', ('inspect', 'resources')),
    'shell': ('Shell', 'utilities-terminal', ('shell',)),
    'files': ('Files', 'system-file-manager', ('files',)),
    'simulate': ('Simulate', 'system-console', ('inspect',)),
}


def workspace(text, available):
    """Resolve the whole request before launch. A missing tool blocks the plan."""
    names = [name.strip().lower() for name in text.split('+')]
    if not names or len(names) > len(TASKS) or any(name not in TASKS for name in names):
        raise ValueError('choose named tasks joined with +')
    tasks, apps, missing = [], [], []
    for name in names:
        if name in tasks:
            continue
        tasks.append(name)
        for role in TASKS[name][2]:
            item = next((key for key in TOOLS[role] if key in available), None)
            if item is None:
                if role not in missing:
                    missing.append(role)
            elif item not in apps:
                apps.append(item)
    return {'title': ' + '.join(TASKS[key][0] for key in tasks),
            'icon': TASKS[tasks[0]][1], 'ids': apps, 'missing': missing}


def match(query, apps, limit=36):
    """Use prefix priority and stable names. No recency file or network."""
    words = query.strip().lower().split()
    ranked = []
    for key, title in apps.items():
        name = title.lower()
        if all(word in name for word in words):
            rank = 0 if name == ' '.join(words) else 1 if words and name.startswith(words[0]) else 2
            ranked.append((rank, name, key))
    return [key for _, _, key in sorted(ranked)[:limit]]


def dispatch(plan, launch):
    """Observe every launch result and stop at the first failure, without retry."""
    if plan['missing']:
        return []
    opened = []
    for key in plan['ids']:
        if not launch(key):
            break
        opened.append(key)
    return opened


# Only match identifiers supplied by the application or its desktop entry.
# Never use a window title, document path or substring as an identity.
ALIASES = {
    'caja-browser.desktop': ('caja',),
    'caja-folder-handler.desktop': ('caja',),
    'org.mate.caja.desktop': ('caja',),
    'org.mate.pluma.desktop': ('pluma',),
    'org.mozilla.firefox.desktop': ('firefox',),
    'org.mate.systemmonitor.desktop': ('mate-system-monitor',),
}


def window_index(applications, windows):
    """Map desktop IDs to their frontmost unambiguous window on this workspace."""
    by_class = {}
    for key, startup in applications.items():
        name = key.lower()
        if name in ('desktop-hub.desktop', 'desktop-terminal.desktop', 'system-console.desktop'):
            continue
        classes = [name[:-8]] if name.endswith('.desktop') else []
        if startup:
            classes.append(startup.strip().lower())
        classes.extend(ALIASES.get(name, ()))
        for token in classes:
            if token and token not in ('python', 'python3', 'java', 'sh', 'bash', 'electron'):
                by_class.setdefault(token, set()).add(key)
    found = {}
    for group, instance, window in windows:
        for token in (group, instance):
            owners = by_class.get((token or '').lower(), set())
            if len(owners) == 1:
                found[next(iter(owners))] = window
                break
    return found


def describe(plan, running):
    if plan['missing']:
        return 'missing', ', '.join(plan['missing'])
    existing = sum(key in running for key in plan['ids'])
    if existing == len(plan['ids']):
        return 'resume', ''
    if existing:
        return 'resume + open', ''
    return 'open', ''


def task_request(words):
    """Parse a fixed task vocabulary. Paths come from the caller, never the expression."""
    if not words:
        return 'hub', ''
    if words == ['-']:
        return 'back', ''
    mode = 'focus'
    if words[0] == '--plan':
        mode = 'plan'
        words = words[1:]
    body = ' '.join(words).strip().lower()
    if not body or len(body) > 128:
        raise ValueError('expected task names')
    workspace(body, ())
    return mode, body


def window_plan(plan, current, candidates, directory=False):
    """Build the same preview for keyboard and terminal commands."""
    if plan['missing']:
        return [], [], []
    resume, start = [], []
    for key in plan['ids']:
        needs_folder = directory and key in TOOLS['files']
        if key in current and not needs_folder:
            resume.append(key)
        else:
            start.append(key)
    keep = {current[key] for key in plan['ids'] if key in current}
    fold = [win for win in candidates if win not in keep]
    return resume, start, fold


class ReturnStack:
    """Hold only live window references. A changed or closed window invalidates its entry."""

    def __init__(self):
        self.frames = []

    def push(self, workspace, windows):
        if not windows:
            return False
        if len(self.frames) >= 8:
            raise ValueError('return to a previous task before folding more windows')
        self.frames.append((workspace, list(windows)))
        return True

    def forget(self, window):
        self.frames = [(workspace, [w for w in group if w != window])
                       for workspace, group in self.frames]
        self.frames = [(key, group) for key, group in self.frames if group]

    def pop(self, workspace, available):
        for position in reversed(range(len(self.frames))):
            if self.frames[position][0] == workspace:
                _, group = self.frames.pop(position)
                return [w for w in group if w in available]
        return []
