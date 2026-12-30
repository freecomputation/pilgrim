"""Command-line entry point for the Trinity in-place distribution."""
import argparse
from pathlib import Path
import sys

from . import probe
from .terminal import Console, CYAN, GOLD, STEEL


def report(console, home):
    console.banner('01  /  READINESS')
    rows = []
    for row in probe.inspect(home):
        console.row(row)
        rows.append(row)
    console.say()
    console.banner('02  /  PERSONAL STAGES')
    for stage, title in (('toolkit', 'Trinity workbench, diagnostics and terminal'),
                         ('desktop', 'MATE theme and icons. Retain wallpaper and panel layout.')):
        blocked = any(r.blocks(stage) for r in rows)
        console.row(probe.Finding('HOLD' if blocked else 'NOTE', stage, title))
    console.say('System packages, boot, firmware, encryption and Noqed stay separate.', STEEL)
    return rows


def preview(console):
    console.banner('REHEARSAL  /  NO CHANGES')
    console.reveal('P I L G R I M    /    P R E V I E W')
    console.say('“Thy word is a lamp unto my feet, and a light unto my path.”'
                if console.rich else 'Thy word is a lamp unto my feet, and a light unto my path.', GOLD)
    console.say('Psalm 119:105  ·  KJV', CYAN)
    console.say('Display rehearsal complete. No files or settings changed.', STEEL)


def main(argv, prog='trinityctl'):
    parser = argparse.ArgumentParser(prog=prog, description=__doc__)
    parser.add_argument('action', nargs='?', default='plan', choices=('plan', 'preview'))
    parser.add_argument('--plain', action='store_true', help='plain text without terminal effects')
    parser.add_argument('--still', action='store_true', help='keep color without motion')
    args = parser.parse_args(argv)
    console = Console(args.plain, args.still)
    try:
        if args.action == 'preview':
            preview(console)
            return 0
        rows = report(console, Path.home())
        console.say('Read-only assessment. No changes made.', CYAN)
        return int(any(r.level == 'HOLD' for r in rows))
    except KeyboardInterrupt:
        return 130
    except OSError:
        print('Pilgrim could not complete the assessment.', file=sys.stderr)
        return 1
