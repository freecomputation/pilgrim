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
