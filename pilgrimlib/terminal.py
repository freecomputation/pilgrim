"""Pilgrim's terminal. Animation is decorative, never a substitute for evidence."""
import math
import os
import shutil
import sys
import textwrap
import time

GOLD, IVORY, CYAN, STEEL, BLUE, DIM = 222, 231, 117, 110, 68, 60
COLORS = {'OK': 121, 'WARN': 222, 'HOLD': 210, 'NOTE': 110}
END = '\033[0m'
DOTS = ((1, 8), (2, 16), (4, 32), (64, 128))


def ink(text, color):
    return f'\033[38;5;{color}m{text}{END}'


def seal():
    """A 64 by 56 dot instrument dial, three window arches and a cross."""
    points = {}

    def draw(x, y, shade):
        x, y = math.floor(32 + x), math.floor(28 + y)
        if 0 <= x < 64 and 0 <= y < 56:
            points[x, y] = shade

    def stroke(x, y, shade, width):
        for a in range(-width, width + 1):
            for b in range(-width, width + 1):
                if a*a + b*b <= width*width:
                    draw(x+a, y+b, shade)

    for i in range(600):
        angle = i * math.tau / 600
        x, y = math.cos(angle), math.sin(angle)
        if i % 50 < 44:
            draw(24*x, 24*y, STEEL)
        if i % 10 == 0:
            draw(26*x, 26*y, BLUE)
            if i % 50 == 0:
                draw(27*x, 27*y, CYAN)
    for direction in (-1, 1):
        for i in range(101):
            t = i / 100
            u = 1 - t
            for start, mid, end in (
                    ((0, -19), (10, -12), (10, -6)),
                    ((10, -6), (18, -3), (18, 11)),
                    ((18, 11), (7, 15), (0, 10))):
                x, y = (u*u*p + 2*u*t*q + t*t*r for p, q, r in zip(start, mid, end))
                stroke(direction*x, y, GOLD, 1)
    for y in range(-11, 9):
        stroke(0, y, IVORY, 1)
    for x in range(-6, 7):
        stroke(x, -4, IVORY, 1)
    for i in range(-3, 4):
        draw(i, 17, GOLD)
        draw(0, 17+i, GOLD)
    cells = {}
    for (x, y), shade in points.items():
        key = x // 2, y // 4
        mask, old = cells.get(key, (0, 0))
        cells[key] = mask | DOTS[y % 4][x % 2], max(shade, old)
    return cells


def frame(width, step, cells, title):
    """Sweep from the sides to the center, leaving a stable final frame."""
    mid = width // 2
    rows = []
    for y in range(14):
        parts = []
        shade = None
        for x in range(width):
            pos = x - mid
            distance = math.hypot(pos + .5, 2*(y-6.5))
            dot = cells.get((pos + 16, y))
            char, tone = ' ', DIM
            if dot and step >= (15 - min(distance, 15)):
                char = chr(0x2800 + dot[0])
                tone = CYAN if step < 17-distance else dot[1]
            elif abs(pos) > 16:
                if y in (6, 7) and abs(pos) <= mid - 3:
                    char = '─' if y == 6 else '╌'
                    tone = BLUE if y == 6 else DIM
                    if abs(abs(pos) - (mid - 3 - step)) < 2:
                        char, tone = '◆', GOLD
                elif y in (3, 10) and abs(pos) in (20, mid-4):
                    char, tone = '✦', STEEL if y == 3 else BLUE
                elif (abs(pos) * 13 + y*7) % 31 == 4:
                    char, tone = '·', STEEL
            if char != ' ' and tone != shade:
                parts.append(f'\033[38;5;{tone}m')
                shade = tone
            parts.append(char)
        rows.append(''.join(parts) + END)
    rows.append(ink('T R I N I T Y'.center(width), GOLD))
    rows.append(ink(title.center(width), STEEL))
    return rows


class Console:
    def __init__(self, plain=False, still=False, stream=None):
        self.out = stream or sys.stdout
        size = shutil.get_terminal_size((80, 24))
        self.width = min(86, max(24, size.columns - 2))
        self.rich = (not plain and self.out.isatty() and 'NO_COLOR' not in os.environ
                     and os.environ.get('TERM', 'dumb') not in ('', 'dumb')
                     and (self.out.encoding or '').lower().replace('-', '') == 'utf8')
        self.motion = (self.rich and not still and size.lines >= 21 and self.width >= 54
                       and os.environ.get('TRINITY_REDUCE_MOTION') != '1')

    def paint(self, text, color):
        if self.rich:
            return ink(text, color)
        return text.replace('·', '/').replace('—', '-').encode('ascii', 'replace').decode()

    def say(self, text='', color=IVORY):
        for line in textwrap.wrap(text, self.width, break_on_hyphens=False) or ['']:
            print(self.paint(line, color), file=self.out, flush=True)

    def banner(self, caption):
        if self.rich and self.width >= 50:
            label = ' PILGRIM  /  ' + caption + ' '
            self.say('╭' + '─' * 3 + label + '─' * (self.width - len(label) - 5) + '╮', STEEL)
        else:
            self.say('TRINITY GNU/Linux  ·  PILGRIM  /  ' + caption, CYAN)

    def row(self, finding):
        color = COLORS[finding.level]
        if not self.rich or self.width < 50:
            self.say(f'{finding.level:<5} {finding.area}  {finding.message}')
            return
        label = self.paint(f' {finding.level:<5}', color) + self.paint(f' {finding.area:<13}', CYAN)
        lines = textwrap.wrap(finding.message, self.width - 21)
        print(label, lines[0], file=self.out)
        for line in lines[1:]:
            print(' ' * 21 + line, file=self.out)
        self.out.flush()

    def reveal(self, title):
        if not self.rich or self.width < 54 or shutil.get_terminal_size().lines < 19:
            self.say('Trinity GNU/Linux / ' + title, GOLD)
            return
        width = min(self.width // 2 * 2, 74)
        cells = seal()
        steps = range(19) if self.motion else (18,)
        previous = 0
        for step in steps:
            size = shutil.get_terminal_size()
            if size.columns <= width or size.lines < 19:
                self.say(title, GOLD)
                return
            rows = frame(width, step, cells, title)
            # Redraw just our own lines. Leave scrollback and the cursor intact.
            up = f'\033[{previous}F' if previous else ''
            self.out.write(up + '\n'.join(rows) + '\n')
            self.out.flush()
            previous = len(rows)
            if step < 18:
                time.sleep(.043)

    def progress(self, label, done, total):
        if total < 1 or not 0 <= done <= total:
            raise ValueError('invalid progress value')
        if self.motion:
            count = 20 * done // total
            bar = self.paint('━' * count, GOLD) + self.paint('─' * (20-count), BLUE)
            text = f'{label:<18}  {bar}  {done:2d}/{total:2d}'
            self.out.write('\r' + text + ('\n' if done == total else ''))
            self.out.flush()
        elif done == total:
            self.say(f'OK    {label}  {done}/{total}', CYAN)
