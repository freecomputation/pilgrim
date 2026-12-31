"""A deterministic rehearsal of operations. No commands, I/O, installation or reboot."""

from decision_engine import DecisionEngine, MESSAGES
from wires import BLOCKS, GOOD, WIRES, connections, injection, read

WARNING = 'Make sure you have backed up your files'
DEFAULT_CASE = 'backend'
BACKEND_CASES = {
    'backend': ('Trinity background session', 'ready'),
    'suspend': ('Refresh after sleep', 'ready'),
    'history-repair': ('Recover private history', 'repaired'),
    'history-hold': ('Preserve an earlier quarantine', 'held'),
}
CASES = {
    **BACKEND_CASES,
    'conversion': ('Ecne to Trinity', 'verified'),
    'cancel': ('Cancel before changes', 'cancelled'),
    'no-backup': ('Recovery unavailable', 'held'),
    'security-guardian': ('Security finding', 'held'),
    'battery': ('Power interrupted', 'verified'),
    'interrupted': ('Resume a partial transfer', 'verified'),
    'bad-package': ('Package verification fails', 'restored'),
    'desktop': ('Repair the desktop once', 'verified'),
    'persistent': ('Repeated desktop fault', 'restored'),
    'kernel-trial': ('Future system-kernel v0.1 trial', 'trial'),
    'fallback': ('Return to Linux-libre', 'recovered'),
    'patch': ('Security patch', 'patched'),
    'patch-failed': ('Security patch fails', 'held'),
    'update': ('Future staged release', 'updated'),
    'bad-release': ('Reject unverified release', 'held'),
    'pause': ('Pause a rollout', 'held'),
}
INITIAL = {
    'system': 'Trisquel', 'desktop': 'MATE', 'package': 'absent',
    'fallback': 'Linux-libre', 'default': 'Linux-libre', 'running': 'Linux-libre',
    'files': 'preserved', 'patch': 'pending', 'release': 'original',
    'recovery': 'unchecked', 'consent': 'pending', 'history': 'intact',
}


class Stop(Exception):
    """Normal terminal condition for an isolated run."""


class Lab:
    def __init__(self, case, edit=None):
        if case not in CASES:
            raise ValueError('unknown case')
        self.case = case
        self.edit = None if edit is None else injection(*edit)
        self.steps = []
        self.state = dict(INITIAL)
        self.facts = dict(GOOD, kernel='untracked', system='starting')
        self.engine = DecisionEngine()
        self.boot = 1
        self.attempts = 0
        self.outcome = 'running'

    def step(self, block, operation, changes=None, gate=False, reason='', kind='read', resumed=False):
        if block not in BLOCKS or len(self.steps) >= 512:
            raise ValueError('unexpected operation')
        index = len(self.steps)
        now = index * 5
        facts, health = read(self.facts, self.boot, now, index, self.edit)
        choice, event = self.engine.step(facts, self.boot, now, now + 10, resumed=resumed)
        blocked = gate and choice['optional_work'] != 'allow'
        diff = {}
        if changes and not blocked:
            for key, value in changes.items():
                if key not in INITIAL:
                    raise ValueError('unknown state field')
                if self.state[key] != value:
                    diff[key] = (self.state[key], value)
            self.state.update(changes)
        if self.state['files'] != 'preserved' or self.state['default'] != 'Linux-libre':
            raise ValueError('reference invariant violated')
        self.steps.append({
            'index': index, 'block': block, 'operation': operation, 'boot': self.boot,
            'kind': 'hold' if blocked else kind, 'changed': diff, 'state': dict(self.state),
            'facts': facts, 'health': health, 'choice': choice, 'event': event,
            'wires': connections(facts, health, choice), 'reason': reason,
            'requires_ready': gate, 'attempts': self.attempts,
        })
        if blocked:
            self.stop('held')
        return choice

    def stop(self, outcome):
        self.outcome = outcome
        raise Stop()

    def backend(self):
        """The normal control path models an existing login on the vendor system."""
        self.facts['system'] = 'running'
        self.step('system-coordinator', 'Start the account service in the current login')
        self.step('event-matrix', 'Collect six current readings on the running kernel')
        self.step('security-guardian', 'Read the independent service assessment')
        if self.case == 'suspend':
            self.step('system-coordinator', 'Pause for sleep', kind='wait')
            self.step('event-matrix', 'Discard observations from before sleep', resumed=True)
            self.step('decision-engine', 'Confirm fresh conditions after wake')
        if self.case in ('history-repair', 'history-hold'):
            self.step('self-repair', 'Detect an unreadable history', {'history': 'damaged'})
            if self.case == 'history-hold':
                self.step('self-repair', 'Preserve both damaged records', kind='hold',
                          reason='A quarantine already exists. Do not replace it.')
                self.stop('held')
            self.step('self-repair', 'Validate the private previous generation and writer lock')
            self.attempts += 1
            self.step('self-repair', 'Keep the damaged file and restore the previous generation',
                      {'history': 'restored'}, kind='repair')
            self.step('self-repair', 'Read back and compare the recovered history', kind='verify')
        self.step('decision-engine', 'Evaluate optional work from current readings alone')
        self.step('security-patcher', 'Rehearse a requested cached package review', gate=True)
        self.step('system-coordinator', 'Continue the same Trisquel session', gate=True, kind='verify')
        self.stop('repaired' if self.attempts else 'ready')

    def start(self):
        self.step('grub-boot', 'Read boot entries and preserve the working default')
        self.step('grub-boot', 'Select the installed Trisquel entry')
        self.step('system-kernel', 'Load Linux-libre and the matching initramfs')
        self.step('system-kernel', 'Reach the root filesystem and start userspace')
        self.step('event-matrix', 'Collect the six observation wires')
        self.facts['system'] = 'running'
        self.step('security-guardian', 'Read the independent security report')
        self.step('decision-engine', 'Confirm a stable system observation')
        self.step('system-coordinator', 'Evaluate readiness for optional work')
        self.step('desktop-session', 'Reach the greeter and enter the MATE session')

    def restore(self, reason):
        self.step('recovery-manager', 'Restore the disposable guest checkpoint',
                  dict(INITIAL, recovery='restored'), reason=reason, kind='restore')
        self.stop('restored')

    def convert(self):
        case = self.case
        self.step('workstation-installer', 'Initialize the prepared kit')
        if case == 'no-backup':
            self.step('recovery-manager', 'Hold before changes', reason='Recovery was not demonstrated.',
                      kind='hold')
            self.stop('held')
        self.step('recovery-manager', 'Check the guest recovery checkpoint', {'recovery': 'available'})
        if case == 'security-guardian':
            self.facts['security-guardian'] = 'high'
        self.step('security-guardian', 'Check the independent runtime assessment', gate=True)
        self.step('workstation-installer', WARNING)
        if case == 'cancel':
            self.step('workstation-installer', 'Cancel without installing', {'consent': 'declined'})
            self.stop('cancelled')
        self.step('workstation-installer', 'Record simulated consent', {'consent': 'granted'})
        if case == 'battery':
            self.facts['power'] = 'battery'
            self.step('system-coordinator', 'Defer package work on battery', kind='wait')
            self.facts['power'] = 'external'
            self.step('event-matrix', 'Observe external power again')
            self.step('decision-engine', 'Recheck power stability')
            self.step('decision-engine', 'Confirm recovery after a power change')
        self.step('workstation-installer', 'Prepare the workstation package', gate=True)
        if case == 'interrupted':
            self.step('workstation-installer', 'Interrupt after preserving the vendor identity',
                      {'package': 'partial'}, gate=True, kind='change')
            self.step('workstation-installer', 'Recognize the existing link and recheck the same input', gate=True)
        self.step('workstation-installer', 'Install the simulated workstation payload',
                  {'package': 'installed', 'system': 'Trinity'}, gate=True, kind='change')
        if case == 'bad-package':
            self.restore('Workstation files differ from the reviewed payload.')
        self.step('workstation-installer', 'Compare installed files with the package manifest', gate=True)
        if case in ('desktop', 'persistent'):
            self.step('desktop-session', 'Detect a missing system-console menu entry',
                      {'package': 'incomplete'})
            self.attempts += 1
            self.step('self-repair', 'Retry only the missing application menu entry',
                      {'package': 'installed'} if case == 'desktop' else None,
                      gate=True, kind='repair')
            if case == 'persistent':
                self.restore('The single retry failed verification.')
        else:
            self.step('desktop-session', 'Check that MATE appearance and wallpaper are unchanged',
                      gate=True, kind='verify')
        self.step('workstation-installer', 'Verify the workstation and user settings',
                  {'package': 'verified'}, gate=True, kind='verify')
        self.step('system-console', 'Check the management console and its recovery route', gate=True)
        self.outcome = 'verified'

    def trial(self):
        self.step('kernel-trial', 'Compare the future v0.1 build with GNU Linux-libre', gate=True)
        self.step('recovery-manager', 'Verify the separate control entry and module set', gate=True)
        self.step('kernel-trial', 'Stage a one-time guest trial without changing the default',
                  gate=True, reason='A complete kernel change requires another boot.', kind='boot')
        self.boot += 1
        self.facts.update(kernel='expected', system='starting')
        self.step('grub-boot', 'Select the candidate for this guest boot only')
        self.step('kernel-trial', 'Start the simulated system-kernel v0.1 candidate',
                  {'running': 'system-kernel v0.1'}, kind='boot')
        if self.case == 'fallback':
            self.step('kernel-trial', 'Detect a failed candidate boot', reason='Desktop did not start.')
            self.boot += 1
            self.facts['kernel'] = 'fallback'
            self.step('grub-boot', 'Boot the existing Linux-libre fallback',
                      {'running': 'Linux-libre'}, kind='boot')
            self.facts['system'] = 'running'
            self.step('recovery-manager', 'Keep the recovered desktop and hold the trial',
                      reason='The candidate remains unpromoted.', kind='hold')
            self.outcome = 'recovered'
            return
        self.facts['system'] = 'running'
        self.step('event-matrix', 'Discard readings from the previous boot')
        self.step('security-guardian', 'Read the new boot assessment')
        self.step('decision-engine', 'Check stability on the candidate')
        self.step('system-coordinator', 'Record a guest trial only', gate=True, kind='verify')
        self.outcome = 'trial'

    def patch(self):
        self.step('security-patcher', 'Find an Ecne security candidate in the simulation')
        self.step('security-guardian', 'Check for unresolved findings before the patch rehearsal', gate=True)
        self.step('security-patcher', 'Hand the simulated transaction to the distribution updater',
                  {'patch': 'checking'}, gate=True, kind='change')
        if self.case == 'patch-failed':
            self.step('security-patcher', 'Record the failed package check', {'patch': 'unresolved'},
                      reason='No automatic second package transaction.', kind='hold')
            self.stop('held')
        self.step('security-patcher', 'Verify the candidate version and package audit',
                  {'patch': 'verified'}, gate=True, kind='verify')
        self.outcome = 'patched'

    def update(self):
        self.step('release-monitor', 'Observe one synthetic release from the official channel')
        if self.case == 'bad-release':
            self.step('release-monitor', 'Reject missing release evidence',
                      reason='A release listing alone cannot authorize installation.', kind='hold')
            self.stop('held')
        self.step('release-monitor', 'Check simulated eligibility and the existing recovery point', gate=True)
        self.step('release-monitor', 'Test one pilot machine in isolation', gate=True)
        if self.case == 'pause':
            self.step('system-coordinator', 'Stop expansion after a pilot failure',
                      reason='The remaining machines stay on their original version.', kind='hold')
            self.stop('held')
        self.step('release-monitor', 'Apply one modeled package to the next eligible machine',
                  {'release': 'candidate'}, gate=True, kind='change')
        self.step('security-guardian', 'Recheck the independent assessment', gate=True)
        self.step('release-monitor', 'Confirm the simulated update',
                  {'release': 'verified'}, gate=True, kind='verify')
        self.outcome = 'updated'

    def run(self):
        try:
            if self.case in BACKEND_CASES:
                self.backend()
            self.start()
            self.convert()
            if self.case in ('kernel-trial', 'fallback'):
                self.trial()
            elif self.case in ('patch', 'patch-failed'):
                self.patch()
            elif self.case in ('update', 'bad-release', 'pause'):
                self.update()
        except Stop:
            pass
        return {'case': self.case, 'outcome': self.outcome, 'steps': self.steps,
                'state': dict(self.state), 'simulation': True, 'repairs': self.attempts}


def simulate(case=DEFAULT_CASE, edit=None):
    return Lab(case, edit).run()


def boundary(steps, index, direction):
    """Find the first instruction of the adjacent contiguous block."""
    if direction not in (-1, 1) or not 0 <= index < len(steps):
        raise ValueError('invalid cursor')
    block = steps[index]['block']
    pos = index
    while 0 <= pos + direction < len(steps) and steps[pos + direction]['block'] == block:
        pos += direction
    if direction == -1 and pos < index:
        return pos
    pos = max(0, min(len(steps) - 1, pos + direction))
    if direction == -1:
        while pos and steps[pos - 1]['block'] == steps[pos]['block']:
            pos -= 1
    return pos


def differences(first, second):
    """Report changes to watch values without relying on wall-clock time."""
    changes = []
    for group in ('state', 'facts'):
        for key in sorted(first[group]):
            left, right = first[group][key], second[group][key]
            if left != right:
                changes.append((key, left, right))
    for key in ('mode', 'optional_work'):
        left, right = first['choice'][key], second['choice'][key]
        if left != right:
            changes.append((key, left, right))
    return changes
