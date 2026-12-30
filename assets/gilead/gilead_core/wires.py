"""Typed, local observations for the Gilead simulator. No host I/O."""

from trinity_matrix import FIELDS, ORIGINS, current, frame, snapshot

WIRES = tuple(FIELDS)
BLOCKS = {
    'GRUB': 'grub-boot',
    'Kernel': 'system-kernel',
    'Matrix': 'event-matrix',
    'Mind': 'decision-engine',
    'Queen': 'system-coordinator',
    'Noqed': 'security-guardian',
    'Pilgrim': 'workstation-installer',
    'Workbench': 'desktop-session',
    'Patcher': 'security-patcher',
    'King': 'kernel-trial',
    'Rook': 'recovery-manager',
    'Raphael': 'self-repair',
    'Trinity': 'release-monitor',
    'Gilead': 'system-console',
}
GOOD = dict(system='running', kernel='expected', power='external',
            memory='available', storage='available', noqed='monitoring')


def injection(wire, at, value, duration=None):
    """Build a fault or substitution after checking the wire's type."""
    if wire not in WIRES or value not in FIELDS[wire] + ('disconnected', 'stale'):
        raise ValueError('incompatible wire or value')
    if type(at) is not int or at < 0 or at >= 512:
        raise ValueError('invalid instruction')
    if duration is not None and (type(duration) is not int or not 1 <= duration <= 512):
        raise ValueError('invalid duration')
    return wire, at, value, duration


def read(facts, boot, second, index, edit=None):
    """Age each wire independently. One broken connection leaves the rest visible."""
    observed = snapshot(facts)
    health = {key: 'current' if observed[key] != 'unknown' else 'unknown' for key in WIRES}
    if edit:
        key, first, value, duration = edit
        if index >= first and (duration is None or index < first + duration):
            if value == 'disconnected':
                observed.pop(key)
                health[key] = 'missing'
            elif value == 'stale':
                old = frame(observed, boot, second, 1)
                observed[key] = current(old, boot, second + 1)[key]
                health[key] = 'expired'
            else:
                observed[key] = value
                health[key] = 'substituted'
    record = frame(observed, boot, second, 10)
    return current(record, boot, second), health


def connections(observations, health, choice):
    rows = [('security-guardian' if key == 'noqed' else ORIGINS[key],
             'event-matrix', key, observations[key], health[key]) for key in WIRES]
    complete = 'unknown' not in observations.values()
    rows.extend([('event-matrix', 'decision-engine', 'snapshot', 'complete' if complete else 'partial', 'derived'),
                 ('decision-engine', 'system-coordinator', 'work', choice['optional_work'], 'derived'),
                 ('system-coordinator', 'system-console', 'state', choice['mode'], 'derived')])
    return rows
