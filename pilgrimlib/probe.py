"""Read-only, bounded observations for existing Trisquel installations."""
from dataclasses import dataclass
import fcntl
import os
from pathlib import Path
import platform
import re
import stat
import struct
import subprocess

DEVELOPMENT = ('build-essential', 'git', 'gdb', 'pkg-config', 'python3-dev',
               'cpio', 'squashfs-tools', 'xorriso')
MATE = ('mate-session-manager', 'mate-panel', 'mate-terminal', 'python3-gi',
        'gir1.2-gtk-3.0', 'trisquel-icon-theme', 'greybird-gtk-theme')
OPTIONAL = ('qemu-system-x86', 'guix', 'cryptsetup-initramfs')
ENV = {'PATH': '/usr/bin:/bin', 'LC_ALL': 'C'}


@dataclass(frozen=True)
class Finding:
    level: str
    area: str
    message: str
    stages: tuple = ('toolkit', 'desktop')

    def blocks(self, stage):
        return self.level == 'HOLD' and stage in self.stages


def read(path, size=4096):
    try:
        with path.open('rb') as f:
            data = f.read(size + 1)
        return data.decode('utf-8').strip() if len(data) <= size else None
    except (OSError, UnicodeError):
        return None


def number(path):
    value = read(path, 16)
    if value and re.fullmatch(r'-?[0-9]+', value):
        return int(value)
    return None


def query(args):
    try:
        result = subprocess.run(args, check=True, timeout=12, env=ENV,
                                stdin=subprocess.DEVNULL, capture_output=True)
        if not result.stderr and len(result.stdout) <= 65536:
            return result.stdout.decode('utf8').strip()
    except (OSError, UnicodeError, subprocess.SubprocessError):
        pass
    return None


def ecne(release):
    if not release:
        return None
    wanted = {'ID': 'trisquel', 'VERSION_ID': '12.0', 'VERSION_CODENAME': 'ecne'}
    seen = set()
    for line in release.splitlines():
        key, _, value = line.partition('=')
        if key in wanted:
            if key in seen or value not in (wanted[key], '"' + wanted[key] + '"',
                                            "'" + wanted[key] + "'"):
                return False
            seen.add(key)
    return seen == set(wanted)


def installed():
    # Keep only relevant names. Never emit a complete machine inventory.
    wanted = set(DEVELOPMENT + MATE + OPTIONAL)
    return status_packages(Path('/var/lib/dpkg/status'), wanted)


def status_packages(path, wanted):
    packages = set()
    name = arch = status = ''
    try:
        with path.open('rb') as f:
            while True:
                line = f.readline(65537)
                if not line:
                    break
                if len(line) > 65536:
                    return None
                if line == b'\n':
                    if (name in wanted and arch in ('amd64', 'all') and
                            status in ('install ok installed', 'hold ok installed')):
                        packages.add(name)
                    name = arch = status = ''
                elif line.startswith(b'Package: '):
                    name = line[9:].strip().decode('ascii')
                elif line.startswith(b'Architecture: '):
                    arch = line[14:].strip().decode('ascii')
                elif line.startswith(b'Status: '):
                    status = line[8:].strip().decode('ascii')
    except (OSError, UnicodeError):
        return None
    return packages


def power(directory):
    devices = list(directory.glob('*'))
    batteries = []
    mains = []
    for d in devices:
        kind = read(d / 'type')
        if read(d / 'scope') == 'Device':
            continue
        if kind == 'Battery' and number(d / 'present') != 0:
            batteries.append((number(d / 'capacity'), read(d / 'status')))
        if kind in ('Mains', 'USB', 'USB_C', 'USB_PD', 'Wireless'):
            mains.append(number(d / 'online'))
    if 1 in mains:
        return Finding('OK', 'Power', 'External power connected')
    if not batteries:
        return Finding('WARN', 'Power', 'No external power reading. Confirm stable power.')
    if all(b[1] in ('Charging', 'Full') for b in batteries) and 0 not in mains:
        return Finding('NOTE', 'Power', 'Charging or full. External supply unconfirmed.')
    levels = [v for v, _ in batteries if v is not None and 0 <= v <= 100]
    if not levels or len(levels) < len(batteries):
        return Finding('HOLD', 'Power', 'Battery level unknown. Connect external power.')
    level = min(levels)
    return Finding('HOLD' if level <= 20 else 'WARN', 'Power',
                   f'Battery at {level}%. Connect external power before changes.')


def thermal(directory):
    margins = []
    for zone in directory.glob('thermal_zone[0-9]*'):
        value = number(zone / 'temp')
        if value is None or not -40000 <= value <= 200000:
            continue
        for path in zone.glob('trip_point_*_type'):
            trip = read(path)
            if trip not in ('critical', 'hot', 'passive'):
                continue
            threshold = number(path.with_name(path.name[:-4] + 'temp'))
            if threshold is not None and 0 < threshold <= 200000:
                margins.append((threshold - value, value))
    if not margins:
        return Finding('WARN', 'Cooling', 'No usable thermal thresholds. Check ventilation.')
    margin, measured = min(margins)
    message = f'{measured // 1000} C at the sensor nearest its thermal limit'
    if margin <= 0:
        return Finding('HOLD', 'Cooling', 'Thermal limit reached. Stop and let the computer cool.')
    if margin <= 5000:
        return Finding('WARN', 'Cooling', message + '. Allow it to cool.')
    return Finding('OK', 'Cooling', message)


def storage(home):
    try:
        values = os.statvfs(home)
        size = values.f_bavail * values.f_frsize // (1 << 20)
        if values.f_flag & os.ST_RDONLY or not os.access(home, os.W_OK | os.X_OK):
            return Finding('HOLD', 'Home', 'Home directory is read-only or inaccessible')
        if size < 64 or (values.f_files and values.f_favail < 128):
            return Finding('HOLD', 'Home', 'Free at least 64 MiB and 128 file entries')
        return Finding('OK', 'Home', f'{size:,} MiB available for the personal stages')
    except OSError:
        return Finding('HOLD', 'Home', 'Cannot measure space for installation and recovery')


def luks_path(dev, depth=0):
    """Only recognize LUKS on a complete visible chain. Never print DM identifiers."""
    if depth > 12:
        return False
    tag = read(dev / 'dm/uuid')
    if tag and tag.startswith(('CRYPT-LUKS1-', 'CRYPT-LUKS2-')):
        return True
    try:
        devices = list((dev / 'slaves').iterdir())
        return bool(devices) and all(luks_path(child, depth + 1) for child in devices)
    except OSError:
        return False


def encryption(path):
    try:
        dev = path.stat().st_dev
        return luks_path(Path('/sys/dev/block') / f'{os.major(dev)}:{os.minor(dev)}')
    except OSError:
        return False


def manager_busy():
    """Query kernel locks without opening for write or claiming any lock."""
    for path in ('/var/lib/dpkg/lock', '/var/lib/dpkg/lock-frontend'):
        try:
            fd = os.open(path, os.O_NOFOLLOW | os.O_NONBLOCK | os.O_RDONLY)
            with os.fdopen(fd, 'rb') as f:
                if not stat.S_ISREG(os.fstat(f.fileno()).st_mode):
                    return None
                request = struct.pack('hhqqi4x', fcntl.F_WRLCK, 0, 0, 0, 0)
                reply = fcntl.fcntl(f, fcntl.F_GETLK, request)
                if struct.unpack_from('h', reply)[0] != fcntl.F_UNLCK:
                    return True
        except OSError:
            return None
    return False


def package_rows(packages, busy, audit):
    if busy:
        yield Finding('HOLD', 'Packages', 'Another package transaction is active. Wait for it.')
    if audit is None or packages is None:
        yield Finding('HOLD', 'Packages', 'Could not establish package health')
        return
    if audit:
        yield Finding('HOLD', 'Packages', 'dpkg reported incomplete work. Review dpkg --audit.')
    elif busy is None:
        yield Finding('WARN', 'Packages', 'dpkg audit passed. Package locks are not visible.')
    elif not busy:
        yield Finding('OK', 'Packages', 'dpkg audit passed and no active lock was observed')
    missing = sorted(set(MATE) - packages)
    if missing:
        yield Finding('HOLD', 'Desktop', 'Missing ' + ', '.join(missing), ('desktop',))
    else:
        yield Finding('OK', 'Desktop', 'MATE and theme dependencies installed')
    missing = sorted(set(DEVELOPMENT) - packages)
    yield Finding('NOTE' if missing else 'OK', 'Development',
                  'Optional additions  ' + ', '.join(missing) if missing else 'GNU tools installed')
    yield Finding('NOTE', 'Guix', 'Installed' if 'guix' in packages else 'Optional. Not installed.')
    yield Finding('NOTE', 'Workers', 'QEMU installed' if 'qemu-system-x86' in packages
                  else 'QEMU is absent. Castling will require a separate install.')


def platform_rows(release, machine, arch, cmdline):
    if ecne(release) and machine == 'x86_64' and arch == 'amd64':
        yield Finding('OK', 'Platform', 'Trisquel GNU/Linux 12.0 Ecne  ·  amd64')
    else:
        yield Finding('HOLD', 'Platform', 'Only Trisquel 12.0 Ecne amd64 is supported here')
    if not cmdline or any(k in cmdline.split() for k in ('boot=casper', 'boot=live', 'only-ubiquity')):
        yield Finding('HOLD', 'Session', 'Use an installed system with a readable boot record')


def inspect(home):
    yield from platform_rows(read(Path('/etc/os-release')), platform.machine(),
                             query(['/usr/bin/dpkg', '--print-architecture']),
                             read(Path('/proc/cmdline'), 65536))
    model = read(Path('/sys/class/dmi/id/product_version'))
    if model and model.strip() == 'ThinkPad X200':
        yield Finding('NOTE', 'Hardware', 'ThinkPad X200 reference platform. Qualification pending.')
    else:
        yield Finding('WARN', 'Hardware', 'Unqualified model. Keep firmware and drivers unchanged.')
    yield power(Path('/sys/class/power_supply'))
    yield thermal(Path('/sys/class/thermal'))
    yield storage(home)
    available = re.search(r'^MemAvailable:\s+(\d+) kB$', read(Path('/proc/meminfo'), 8192) or '', re.M)
    if available:
        mib = int(available[1]) // 1024
        yield Finding('HOLD' if mib < 128 else 'WARN' if mib < 512 else 'OK',
                      'Memory', f'{mib:,} MiB available. Guest memory is budgeted separately.')
    else:
        yield Finding('WARN', 'Memory', 'Available memory could not be measured')
    yield Finding('NOTE', 'KVM', 'Accessible' if os.access('/dev/kvm', os.R_OK | os.W_OK)
                  else 'Unavailable. Hardware-assisted guest execution needs review.')
    if encryption(Path('/')) and encryption(home):
        yield Finding('NOTE', 'Encryption', 'LUKS visible below root and home. Check swap separately.')
    else:
        yield Finding('WARN', 'Encryption', 'LUKS coverage unconfirmed. Storage will not be changed.')
    yield from package_rows(installed(), manager_busy(), query(['/usr/bin/dpkg', '--audit']))
    if Path('/run/reboot-required').exists():
        yield Finding('WARN', 'Restart', 'Updates request a restart. No reboot will be triggered.')
    yield Finding('NOTE', 'Recovery', 'Verify an offline backup and rescue media before system work.')
