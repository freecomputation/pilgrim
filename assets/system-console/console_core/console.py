"""A foreground terminal for deliberate workstation inspection and rehearsal."""

import curses
import json
import os
import subprocess
import sys
from pathlib import Path

from layout import clip, layout
from decision_engine import decide
from playback import Debugger
from wires import connections, WIRES

KEYS = {
    curses.KEY_LEFT: 'left', curses.KEY_RIGHT: 'right',
    curses.KEY_UP: 'up', curses.KEY_DOWN: 'down',
    curses.KEY_HOME: 'home', curses.KEY_END: 'end', 9: 'tab', 27: 'escape',
}


def inspect():
    from observations import observe
    facts = observe()
    choice = decide(facts)
    health = {key: 'unknown' if facts[key] == 'unknown' else 'observed' for key in WIRES}
    return {'simulation': False, 'decision': choice, 'wires': connections(facts, health, choice)}


def diagnostic_lines():
    report = inspect()
    rows = ['System observations    read only', '']
    rows.extend('%-20s   %-12s   %s' % (source, wire, value)
                for source, target, wire, value, health in report['wires'])
    rows.append('')
    from fault_tester import explain, explanation_lines
    rows.extend(explanation_lines(explain(report['decision']['facts'])))
    rows.append('Release names alone cannot establish boot integrity.')
    return rows


def patch_lines():
    # Reclaim APT's index memory as soon as inspection finishes.
    from security_patcher import report_lines
    result = subprocess.run([sys.executable, '-I', str(Path(sys.argv[0]).resolve()),
                             'security-patcher', '--json'], timeout=150, stdin=subprocess.DEVNULL,
                            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    if result.returncode not in (0, 1):
        return ['Package report unavailable.']
    report = json.loads(result.stdout)
    return ['Security updates    %d candidates' % len(report['packages']),
            'Use system-console security-patcher --open for the distribution updater.', ''] + list(report_lines(report))


def palette():
    styles = {'bar': curses.A_REVERSE, 'head': curses.A_BOLD,
              'accent': curses.A_BOLD, 'select': curses.A_REVERSE | curses.A_BOLD,
              'warn': curses.A_BOLD, 'text': 0, 'muted': 0}
    if os.environ.get('NO_COLOR') is not None or not curses.has_colors():
        return styles
    try:
        curses.start_color()
        if curses.COLORS < 8 or curses.COLOR_PAIRS < 8:
            return styles
        if curses.COLORS >= 256:
            colors = [(231, 24), (223, 17), (80, 17), (17, 222),
                      (216, 17), (253, 17), (110, 17)]
        else:
            colors = [(7, 4), (3, 0), (6, 0), (0, 3), (3, 0), (7, 0), (6, 0)]
        for pair, (name, spec) in enumerate(zip(styles, colors), 1):
            curses.init_pair(pair, *spec)
            styles[name] = curses.color_pair(pair) | (
                curses.A_BOLD if name in ('head', 'select', 'bar') else 0)
    except curses.error:
        pass
    return styles


def draw(screen, rows, styles):
    height, width = screen.getmaxyx()
    screen.erase()
    for y, (style, line) in enumerate(rows[:height]):
        if width < 2:
            continue
        try:
            screen.addnstr(y, 0, clip(line, width - 1).ljust(width - 1), width - 1, styles[style])
        except curses.error:
            # A concurrent window resize invalidates the visible rectangle.
            break
    screen.refresh()


def panel(screen, styles, collect):
    draw(screen, [('bar', '  system-console    LOCAL INSPECTION'),
                  ('text', '  Reading the selected local evidence...')], styles)
    try:
        body = collect()
    except (ValueError, OSError, subprocess.SubprocessError):
        body = ['Evidence unavailable. The rehearsal is unchanged.']
    offset = 0
    while True:
        height, _ = screen.getmaxyx()
        count = max(1, height - 2)
        offset = min(offset, max(0, len(body) - count))
        rows = [('bar', '  system-console    LOCAL INSPECTION / READ ONLY')]
        rows.extend(('text', '  ' + line) for line in body[offset:offset + count])
        rows.append(('accent', '  Up/Down scroll    q return to rehearsal'))
        draw(screen, rows, styles)
        key = screen.getch()
        if key in (27, ord('q')):
            return
        if key in (curses.KEY_UP, ord('k')):
            offset = max(0, offset - 1)
        if key in (curses.KEY_DOWN, ord('j')):
            offset += 1
        if key in (curses.KEY_NPAGE, curses.KEY_PPAGE):
            offset = max(0, offset + (count if key == curses.KEY_NPAGE else -count))


def run(screen):
    try:
        curses.curs_set(0)
    except curses.error:
        pass
    styles = palette()
    view = Debugger()
    while True:
        height, width = screen.getmaxyx()
        draw(screen, layout(view, width, height), styles)
        code = screen.getch()
        key = KEYS.get(code, chr(code) if 0 <= code < 128 else '')
        if key == 'q':
            return
        if key in ('i', 'u'):
            panel(screen, styles, diagnostic_lines if key == 'i' else patch_lines)
        else:
            view.handle(key)
