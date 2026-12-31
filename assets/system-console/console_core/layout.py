"""Terminal layout shared by plain output and the interactive console."""

from playback import TABS
from decision_engine import MESSAGES
from rehearsal import BACKEND_CASES, CASES
from wires import WIRES


def clip(value, width):
    return value if len(value) <= width else value[:max(0, width - 3)] + '...'


def window(length, position, count):
    first = max(0, min(max(0, length - count), position - count // 2))
    return range(first, min(length, first + count))


def watches(step, case):
    state = step['state']
    choice = step['choice']
    subject = ('History', state['history']) if case in BACKEND_CASES else ('Payload', state['package'])
    return [('Desktop', state['desktop']), ('System', state['system']),
            subject, ('Kernel', state['running']),
            ('Fallback', state['fallback']), ('Files', state['files']),
            ('Security', step['facts']['security-guardian']), ('Scheduler', choice['mode']),
            ('Work', choice['optional_work']), ('Repairs', str(step['attempts']))]


def reason(step):
    if step['reason']:
        return step['reason']
    reasons = step['choice']['reasons']
    if reasons:
        return MESSAGES[reasons[0]]
    return 'All modeled observations permit optional work.'


def detail(view, width):
    step = view.here
    if view.tab == 1:
        narrow = width < 94
        fmt = '%-21s %-17s %-12s %s' if narrow else '%-21s %-19s %-17s %-12s %s'
        names = ('FROM', 'WIRE', 'VALUE', 'STATUS') if narrow else ('FROM', 'TO', 'WIRE', 'VALUE', 'STATUS')
        rows = [('head', fmt % names)]
        for i, (source, target, key, value, health) in enumerate(step['wires']):
            selected = i == view.wire
            style = 'select' if selected else 'warn' if health in ('missing', 'expired') else 'text'
            fields = (source, key, value, health) if narrow else (source, target, key, value, health)
            rows.append((style, fmt % fields))
        return rows
    if view.tab == 2:
        rows = [('head', 'WATCH                   ORIGINAL          REHEARSAL')]
        for (key, original), (_, changed) in zip(watches(view.reference, view.case), watches(step, view.case)):
            rows.append(('warn' if changed != original else 'text',
                         '%-21s %-19s %s' % (key, original, changed)))
        for key, left, right in view.diff():
            if key in WIRES:
                rows.append(('warn', '%-23s %-17s %s' % (key, left, right)))
        return rows[:1] + sorted(rows[1:], key=lambda row: row[0] != 'warn')
    if view.tab == 3:
        state = step['state']
        target = ('Private history     ' + state['history'] if view.case in BACKEND_CASES
                  else 'Guest checkpoint    ' + state['recovery'])
        rows = [('head', 'RETURN PATH'),
                ('text', target),
                ('text', 'Boot default        ' + state['default']),
                ('text', 'Fallback            ' + state['fallback']),
                ('text', 'User files          ' + state['files']),
                ('text', 'self-repair         %d of 1' % step['attempts']),
                ('text', 'Patch               ' + state['patch']),
                ('text', 'Release             ' + state['release']),
                ('head', 'CURRENT OBSERVATION')]
        rows.extend(('warn', MESSAGES[key]) for key in step['choice']['reasons'])
        if step['reason'] or not step['choice']['reasons']:
            rows.append(('text', reason(step)))
        return rows
    return []


def layout(view, width, height):
    """Return semantic rows, keeping the last terminal column unused."""
    w = max(1, width - 1)
    if width < 70 or height < 21:
        small = ['system-console   REHEARSAL ONLY', 'Use at least 70 columns and 21 rows.',
                 'Press q to leave. Plain reports are available with system-console simulate.']
        return [('warn', line[:w]) for line in small[:height]]
    step = view.here
    case = view.case
    title = '  system-console     /     TRINITY CORE'
    tag = 'REHEARSAL ONLY  '
    rows = [('bar', title.ljust(w - len(tag)) + tag), ('muted', '')]
    heading = '  %02d / %02d   %s' % (list(CASES).index(case) + 1, len(CASES), CASES[case][0])
    boot = 'BOOT %d   %03d / %03d  ' % (step['boot'], view.index + 1, len(view.steps))
    rows.append(('head', heading.ljust(w - len(boot)) + boot))
    tabs = ['[%d %s]' % (i + 1, tab) if i == view.tab else ' %d %s ' % (i + 1, tab)
            for i, tab in enumerate(TABS)]
    rows.extend([('accent', '  ' + '   '.join(tabs)), ('muted', '-' * w)])
    count = height - 12
    if view.tab == 0:
        split = w - 30
        rows.append(('muted', '  INSTRUCTION'.ljust(split) + '  WATCH'))
        visible = window(len(view.steps), view.index, count - 1)
        watch = watches(step, case)
        for line in range(count - 1):
            style = 'text'
            prefix = ''
            if line < len(visible):
                i = visible[line]
                record = view.steps[i]
                style = 'select' if i == view.index else 'text'
                marker = '*' if i in view.breaks else ' '
                prefix = '%s%02d %-21s %s' % (marker, i + 1, record['block'], record['operation'])
            side = '  %-9s %s' % watch[line] if line < len(watch) else ''
            rows.append((style, clip(prefix, split - 1).ljust(split) + side))
    else:
        body = detail(view, w)
        start = max(0, min(len(body) - count, view.wire + 2 - count)) if view.tab == 1 else 0
        for line in range(count):
            style, value = body[start + line] if start + line < len(body) else ('text', '')
            rows.append((style, '  ' + value))
    edit = view.edit
    selected = WIRES[view.wire]
    comparison = 'original %s    rehearsal %s' % (view.base['outcome'], view.run['outcome'])
    if edit:
        comparison += '    %s %s at %02d' % (edit[0], edit[2], edit[1] + 1)
    else:
        comparison += '    wire ' + selected
    if view.tab == 1:
        source, target, wire, value, health = step['wires'][view.wire]
        comparison = '%s -> %s    %s    %s' % (source, target, value, health)
    rows.extend([
        ('muted', '-' * w),
        ('head', '  %s   %s' % (step['block'], step['operation'])),
        ('warn' if step['choice']['reasons'] or step['kind'] == 'hold' else 'text',
         '  ' + reason(step)),
        ('accent', '  ' + comparison),
        ('muted', '  Left/Right step   b/B block   p breakpoint   c continue   Home/End'),
        ('muted', '  Up/Down choose   1-4 view   [ ] wire   x cut   e expire   r reset'),
        ('bar', '  i inspect   u security-patcher   q exit   Rehearsal only.'.ljust(w)),
    ])
    return [(style, clip(value, w)) for style, value in rows]
