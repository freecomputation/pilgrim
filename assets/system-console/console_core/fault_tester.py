"""Offline failure testing and explanation. No application or service is invoked."""

from decision_engine import MESSAGES, decide
from rehearsal import CASES, simulate
from wires import GOOD, WIRES, injection


def explain(facts):
    """Find observations whose replacement changes the reasons for a hold."""
    current = decide(facts)
    names = current['reasons']
    contributors = []
    for wire in WIRES:
        if current['facts'][wire] == GOOD[wire]:
            continue
        sample = dict(current['facts'])
        sample[wire] = GOOD[wire]
        proposed = decide(sample)
        removed = [key for key in names if key not in proposed['reasons']]
        if removed:
            contributors.append({'wire': wire, 'observed': current['facts'][wire],
                                 'reasons': removed, 'remaining': proposed['reasons']})
    return {'mode': current['mode'], 'optional_work': current['optional_work'],
            'reasons': names, 'contributors': contributors, 'simulation': False}


def explanation_lines(report):
    lines = ['Optional work    ' + report['optional_work'],
             'Current conditions    ' + report['mode']]
    for item in report['contributors']:
        lines.append('')
        lines.append(item['wire'] + '    ' + item['observed'])
        lines.extend('  ' + MESSAGES[key] for key in item['reasons'])
        if item['remaining']:
            lines.append('  Other holds would remain    ' + ', '.join(item['remaining']))
    if not report['reasons']:
        lines.append('The current sample has no holds.')
    lines.append('Single snapshot. Recheck live conditions and stability before any change.')
    return lines


def check_faults(case, wire, fault='disconnected', before=None):
    """Require an unchanged prefix and no dependent work on a lost wire."""
    if fault not in ('disconnected', 'stale'):
        raise ValueError('expected missing or expired evidence')
    if before is None:
        before = simulate(case)
    if before['case'] != case or before['outcome'] != CASES[case][1]:
        raise ValueError('invalid reference rehearsal')
    for i in range(len(before['steps'])):
        edited = simulate(case, injection(wire, i, fault))
        if (len(edited['steps']) <= i or before['steps'][:i] != edited['steps'][:i]):
            raise ValueError('earlier instruction changed or missing fault point')
        for row in edited['steps'][i:]:
            if row['facts'][wire] != 'unknown':
                raise ValueError('missing evidence survived')
            if row['requires_ready'] and (row['changed'] or row['kind'] != 'hold'):
                raise ValueError('dependent operation proceeded without evidence')
            if (row['state']['default'] != 'Linux-libre'
                    or row['state']['fallback'] != 'Linux-libre'
                    or row['state']['files'] != 'preserved' or row['attempts'] > 1):
                raise ValueError('recovery invariant changed')
    return len(before['steps'])


def exercise_faults(selection='all'):
    cases = list(CASES) if selection == 'all' else [selection]
    rows = []
    for name in cases:
        if name not in CASES:
            raise ValueError('unknown rehearsal')
        reference = simulate(name)
        total = 0
        for wire in WIRES:
            for fault in ('disconnected', 'stale'):
                total += check_faults(name, wire, fault, reference)
        rows.append({'case': name, 'instructions': len(reference['steps']), 'tests': total})
    return {'simulation': True, 'cases': rows, 'tests': sum(row['tests'] for row in rows)}
