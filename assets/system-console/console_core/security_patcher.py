"""Read Ecne package metadata. The distribution owns all transactions."""

from contextlib import closing
import os
from pathlib import Path
import re
import subprocess

MANAGER = '/usr/bin/update-manager'


def ecne(text):
    wanted = {'ID': 'trisquel', 'VERSION_ID': '12.0', 'VERSION_CODENAME': 'ecne'}
    seen = set()
    for line in text.splitlines():
        key, separator, value = line.partition('=')
        if key in wanted:
            expected = wanted[key]
            if (not separator or key in seen
                    or value not in (expected, '"' + expected + '"', "'" + expected + "'")):
                return False
            seen.add(key)
    return seen == set(wanted)


def supported():
    try:
        return ecne(Path('/usr/lib/os-release').read_text(encoding='utf-8'))
    except (OSError, UnicodeError):
        return False


def security_status(version):
    origins = [origin for origin in version.origins
               if origin.archive == 'ecne-security' and origin.component == 'main']
    if any(origin.trusted for origin in origins):
        return 'listed'
    return 'unconfirmed' if origins else 'other'


def package_row(package, compare, holds):
    """Report a security version even if another version is APT's candidate."""
    installed = package.installed
    if installed is None:
        return None
    best = None
    trust = None
    for version in package.versions:
        if compare(version.version, installed.version) <= 0:
            continue
        source = security_status(version)
        if source == 'other':
            continue
        if best is None or compare(version.version, best) > 0:
            best = version.version
            trust = source
    if best is None:
        return None
    name = package.name
    if (not re.fullmatch(r'[a-z0-9][a-z0-9+.-]*(?::[a-z0-9-]+)?', name)
            or not all(re.fullmatch(r'[0-9A-Za-z.+:~_-]{1,200}', text)
                       for text in (installed.version, best))):
        raise ValueError('unexpected package record')
    if trust == 'unconfirmed':
        state = 'unconfirmed'
    elif name in holds or name.split(':')[0] in holds:
        state = 'held'
    elif package.candidate is None:
        state = 'no candidate'
    elif compare(package.candidate.version, best) == 0:
        state = 'available'
    elif compare(package.candidate.version, best) > 0:
        state = 'newer candidate'
    else:
        state = 'deferred'
    return {'name': name, 'installed': installed.version, 'security': best, 'state': state}


def tool(path, argument):
    outcome = subprocess.run([path, argument], stdin=subprocess.DEVNULL,
                             stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                             timeout=60, check=True, env={'PATH': '/usr/bin:/bin', 'LC_ALL': 'C'})
    return outcome.stdout.decode('ascii').strip()


def scan():
    if not supported():
        return {'status': 'requires Trisquel 12 Ecne', 'packages': []}
    try:
        import apt
        import apt_pkg
        holds = set(tool('/usr/bin/apt-mark', 'showhold').splitlines())
        audit = tool('/usr/bin/dpkg', '--audit')
        results = []
        seen_index = False
        with closing(apt.Cache(memonly=True)) as cache:
            for package in cache:
                if not package.is_installed:
                    continue
                if not seen_index:
                    seen_index = any(security_status(v) == 'listed' for v in package.versions)
                row = package_row(package, apt_pkg.version_compare, holds)
                if row is not None:
                    results.append(row)
        return {'status': 'cached index' if seen_index else 'security index unconfirmed',
                'audit': 'review' if audit else 'no issues reported',
                'reboot_marker': Path('/run/reboot-required').exists(),
                'packages': sorted(results, key=lambda item: item['name'])}
    except (ImportError, AttributeError, OSError, ValueError, TypeError, SystemError,
            RuntimeError, subprocess.SubprocessError):
        return {'status': 'package evidence unavailable', 'packages': []}


def assessment(result):
    """A compact review. A missing index cannot produce an all-clear."""
    counts = {}
    for row in result['packages']:
        state = row['state']
        counts[state] = counts.get(state, 0) + 1
    evidence = result['status'] == 'cached index'
    audit = result.get('audit', 'unknown')
    reboot = result.get('reboot_marker')
    return {'source': result['status'], 'audit': audit, 'reboot_marker': reboot,
            'counts': counts, 'candidates': len(result['packages']),
            'review': not evidence or audit != 'no issues reported'
                      or reboot is not False or bool(counts)}


def open_manager():
    """Explicit handoff to Ecne's existing graphical updater, without privilege changes."""
    if not supported() or os.geteuid() == 0 or os.geteuid() != os.getuid():
        raise ValueError('use the ordinary Ecne desktop session')
    return subprocess.run([MANAGER], stdin=subprocess.DEVNULL, check=False).returncode


def report_lines(result):
    yield 'Ecne security updates    ' + result['status']
    if 'audit' in result:
        yield 'Package audit    ' + result['audit']
        yield 'Restart marker    ' + ('present' if result['reboot_marker'] else 'absent')
    yield 'Cached metadata can be old. Refresh in the distribution updater.'
    for item in result['packages']:
        yield '%s   %s -> %s   %s' % (
            item['name'], item['installed'], item['security'], item['state'])
