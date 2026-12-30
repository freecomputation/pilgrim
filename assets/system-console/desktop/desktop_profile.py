"""MATE user integration for the desktop hub. Nothing runs on import."""

import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

# Ordered tones let the GTK, Marco and SVG files share one geometry.
TONES = {
    'black': '10171e d9e6e9 15202a 1a2b35 203944 2b4652 4d6c77 91a4ad a4bac3 c9d9de 86dfcb 234956 8ed8cd e5bd83',
    'white': 'f0f4f4 203147 e3ecf0 d5e2ea cbdce5 b8ccd7 78919e 506574 3e5566 253c4c 1a5b80 bedae7 22654c 854d19',
    'blue': '111526 e0e4fa 171d33 202743 293455 353e65 566493 9ca4c4 aeb8da cdd3ef a0c9ff 32446d 8aebcf ffb496',
}
THEME_FILES = {
    'gtk.css': 'gtk-3.0/gtk.css',
    'gtkrc': 'gtk-2.0/gtkrc',
    'metacity-theme-1.xml': 'metacity-1/metacity-theme-1.xml',
    'interface.theme': 'index.theme',
}
ICONS = ('apps/desktop-hub.svg', 'apps/system-console.svg', 'apps/utilities-terminal.svg',
         'places/folder.svg', 'places/user-home.svg')
PROGRAMS = ('desktop-hub', 'desktop-terminal')
RUNTIME = PROGRAMS + (
    'desktop/desktop_profile.py', 'desktop/workspace_planner.py', 'desktop/hub.css',
    'desktop/desktop-hub.desktop', 'desktop/desktop-terminal.desktop',
    'desktop/desktop-session.desktop', 'desktop/seal.svg',
    'terminal_core/shell_workspace.py', 'terminal_core/desktop_surface.py',
    'terminal_core/surface.css', 'terminal_core/desktop.bash', 'terminal_core/landscape.py',
) + tuple('desktop/theme/' + name for name in THEME_FILES) + (
    'desktop/theme/icons.theme',
) + tuple('desktop/theme/icons/' + name for name in ICONS)
TERMINAL_KEYS = ('foreground-color', 'background-color', 'palette',
                 'bold-color-same-as-fg', 'use-theme-colors')
PANEL_ID = 'trinity-desktop-hub'
LINKS = ('desktop-hub.desktop', 'desktop-terminal.desktop', 'desktop-session.desktop')


def variant(name):
    for key in TONES:
        if name in (key, 'Trinity-' + key) or name.startswith('Trinity-' + key + '-'):
            return key
    return 'black'


def palette(text, name):
    table = dict(zip(TONES['black'].split(), TONES[variant(name)].split()))
    return re.sub(r'#([a-f0-9]{6})\b', lambda m: '#' + table.get(m.group(1), m.group(1)), text)


def compact(size):
    # Leave very small panels and deliberate large accessibility sizes alone.
    return 32 if 32 < size <= 48 else size


def launch_entry(text, root):
    """Desktop Entry argument quoting, with no shell expansion."""
    path = str(root)
    if not root.is_absolute() or not re.fullmatch(r'[\w /@.+-]+', path):
        raise ValueError('use an absolute data directory without special characters')
    for program in PROGRAMS:
        old = '/usr/bin/' + program
        text = text.replace('Exec=' + old, 'Exec="' + path + '/' + program + '"')
        text = text.replace('TryExec="' + path + '/' + program + '"',
                            'TryExec=' + path + '/' + program)
    return text


def checksum(data):
    return hashlib.sha256(data).hexdigest()


def revision(files):
    pairs = [(name, checksum(data)) for name, data in sorted(files.items())]
    return checksum(json.dumps(pairs, separators=(',', ':')).encode())[:16]


def write_file(path, data):
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as stream:
        temp = Path(stream.name)
        try:
            stream.write(data)
            stream.flush()
            os.fsync(stream.fileno())
            os.replace(temp, path)
        finally:
            temp.unlink(missing_ok=True)


def materialize(folder, files):
    """Publish a complete, versioned user tree. Refuse to replace local edits."""
    if folder.is_symlink():
        raise ValueError('unexpected link at desktop destination')
    if folder.exists():
        for name, data in files.items():
            item = folder / name
            if (item.is_symlink() or not item.is_file() or item.read_bytes() != data
                    or (name in PROGRAMS and not os.access(item, os.X_OK))):
                raise ValueError('existing desktop files differ, preserving them')
        return
    folder.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=folder.parent) as work:
        for name, data in files.items():
            target = Path(work) / name
            target.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
            target.write_bytes(data)
            target.chmod(0o700 if name in PROGRAMS else 0o600)
        os.rename(work, folder)


def theme_sources(core, selected):
    """Read either the uninstalled checkout or the installed Trinity theme."""
    if (core / 'theme').is_dir():
        base = core / 'theme'
        gtk = {dest: base / src for src, dest in THEME_FILES.items()}
        icons = {'scalable/' + name: base / 'icons' / name for name in ICONS}
        icons['index.theme'] = base / 'icons.theme'
        seal = core / 'seal.svg'
    else:
        base = Path('/usr/share/themes/Trinity')
        gtk = {dest: base / dest for dest in THEME_FILES.values()}
        iconroot = Path('/usr/share/icons/Trinity')
        icons = {'scalable/' + name: iconroot / 'scalable' / name for name in ICONS}
        icons['index.theme'] = iconroot / 'index.theme'
        seal = iconroot / 'scalable/apps/trinity.svg'
    for name in ('apps/trinity', 'places/start-here', 'places/distributor-logo'):
        icons['scalable/' + name + '.svg'] = seal
    return [{name: palette(path.read_text(encoding='utf-8'), selected).encode()
             for name, path in source.items()} for source in (gtk, icons)]


def prepare_theme(data, core, selected, check_only=False):
    from gi.repository import Gtk
    from xml.etree import ElementTree

    gtk, icons = theme_sources(core, selected)
    for content in (gtk['gtk-3.0/gtk.css'], palette((core / 'hub.css').read_text('utf-8'),
                                                   selected).encode()):
        Gtk.CssProvider().load_from_data(content)
    for path, body in list(gtk.items()) + list(icons.items()):
        if path.endswith(('.xml', '.svg')):
            ElementTree.fromstring(body)
    name = 'Trinity-' + selected + '-' + revision(dict(
        list(gtk.items()) + [('icons/' + k, v) for k, v in icons.items()]))
    for files, path in ((gtk, 'index.theme'), (icons, 'index.theme'),
                        (gtk, 'metacity-1/metacity-theme-1.xml')):
        files[path] = files[path].replace(b'Trinity', name.encode())
    if not check_only:
        materialize(data / 'themes' / name, gtk)
        materialize(data / 'icons' / name, icons)
    return name


def change(setting, key, value):
    if value is None:
        setting.reset(key)
    elif type(value) is bool:
        if not setting.set_boolean(key, value):
            raise ValueError('MATE declined ' + key)
    elif type(value) is int:
        if not setting.set_int(key, value):
            raise ValueError('MATE declined the panel size')
    elif isinstance(value, str):
        if not setting.set_string(key, value):
            raise ValueError('MATE declined ' + key)
    else:
        raise ValueError('invalid desktop preference')


def original(setting, key):
    value = setting.get_user_value(key)
    return value.unpack() if value is not None else None


def rollback(settings, edits):
    for name, (before, applied) in reversed(list(edits.items())):
        if name in settings:
            setting, key = settings[name]
            if original(setting, key) == applied:
                if not setting.is_writable(key):
                    raise ValueError('unlock ' + key + ' before restoring')
                change(setting, key, before)


def modifications(settings, wanted):
    result = {}
    for name, target in wanted.items():
        setting, key = settings[name]
        current = setting.get_value(key).unpack()
        if current != target:
            if not setting.is_writable(key):
                raise ValueError('MATE has locked ' + key)
            result[name] = [original(setting, key), target]
    return result


def keep_changes(prior, edits):
    merged = dict(prior)
    for name, (before, target) in edits.items():
        if name in prior and prior[name][1] == before:
            before = prior[name][0]
        merged[name] = [before, target]
    return merged


class Profile:
    def __init__(self, here, core):
        from gi.repository import Gio, GLib

        self.gio = Gio
        self.here = here
        self.core = core
        self.data = Path(GLib.get_user_data_dir())
        config = Path(GLib.get_user_config_dir())
        self.managed = config / 'trinity' / 'desktop.json'
        self.links = {k: self.data / 'applications' / k for k in LINKS[:2]}
        self.links[LINKS[2]] = config / 'autostart' / LINKS[2]
        self.general = self.settings('org.mate.panel')
        self.interface = self.settings('org.mate.interface')
        self.keys = {'gtk': (self.interface, 'gtk-theme'), 'icons': (self.interface, 'icon-theme'),
                     'windows': (self.settings('org.mate.Marco.general'), 'theme')}
        self.default_terminal = None
        source = self.gio.SettingsSchemaSource.get_default()
        schema = source.lookup('org.mate.terminal.profile', True)
        if (schema and source.lookup('org.mate.terminal.global', True)
                and all(schema.has_key(key) for key in TERMINAL_KEYS)):
            terminal = self.settings('org.mate.terminal.global')
            primary = terminal.get_string('default-profile')
            # Register all extant profiles for rollback, touch only the default.
            for token in terminal.get_strv('profile-list'):
                if not re.fullmatch(r'[a-zA-Z0-9_.-]+', token) or token in ('.', '..'):
                    continue
                path = '/org/mate/terminal/profiles/' + token + '/'
                profile = self.settings('org.mate.terminal.profile', path)
                for key in TERMINAL_KEYS:
                    self.keys['terminal/' + token + '/' + key] = (profile, key)
                if token == primary:
                    self.default_terminal = token
        self.panels = {}
        for panel_id in self.general.get_strv('toplevel-id-list'):
            if not re.fullmatch(r'[a-zA-Z0-9_-]+', panel_id):
                continue
            path = '/org/mate/panel/toplevels/' + panel_id + '/'
            panel = self.settings('org.mate.panel.toplevel', path)
            self.keys['size/' + panel_id] = (panel, 'size')
            self.keys['background/' + panel_id] = (panel.get_child('background'), 'type')
            if panel.get_string('orientation') == 'bottom':
                self.panels[panel_id] = panel
        self.bottom = next((k for k, v in self.panels.items() if v.get_int('monitor') == 0),
                           next(iter(self.panels), None))
        self.state = {}

    def settings(self, name, path=None):
        source = self.gio.SettingsSchemaSource.get_default()
        schema = source.lookup(name, True)
        if schema is None:
            raise ValueError('MATE schema unavailable: ' + name)
        return self.gio.Settings.new_full(schema, None, path)

    def __enter__(self):
        self.managed.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
        self.lock = self.managed.with_suffix('.lock').open('a')
        try:
            fcntl.flock(self.lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            if self.managed.exists():
                self.state = json.loads(self.managed.read_text('utf-8'))
                if not isinstance(self.state, dict) or self.state.get('format') != 1:
                    raise ValueError('unrecognized desktop state')
                self.revert_trial()
        except BaseException:
            self.lock.close()
            raise
        return self

    def __exit__(self, *_):
        self.lock.close()

    def save(self):
        self.state['format'] = 1
        write_file(self.managed, (json.dumps(self.state, indent=2) + '\n').encode())

    def panel_changes(self):
        if self.bottom is None or self.general.get_boolean('locked-down'):
            return {}
        name = 'size/' + self.bottom
        panel, key = self.keys[name]
        wanted = {name: compact(panel.get_int(key))} if panel.is_writable(key) else {}
        # A panel-specific color or image otherwise masks the GTK panel theme.
        # Change only the selector so the user's color, image and opacity survive.
        name = 'background/' + self.bottom
        if name in self.keys:
            background, key = self.keys[name]
            if background.is_writable(key) and background.get_string(key) in ('color', 'image'):
                wanted[name] = 'none'
        return wanted

    def terminal_changes(self, selected):
        if self.default_terminal is None:
            return {}
        from shell_workspace import INK, PAPER, ansi_colors
        prefix = 'terminal/' + self.default_terminal + '/'
        values = (INK[selected], PAPER[selected], ':'.join(ansi_colors(selected)), True, False)
        wanted = {}
        for key, value in zip(TERMINAL_KEYS, values):
            setting, key = self.keys[prefix + key]
            if not setting.is_writable(key):
                return {}
            wanted[prefix + key] = value
        return wanted

    def workspace_changes(self, selected):
        return {**self.panel_changes(), **self.terminal_changes(selected)}

    def stage(self, wanted):
        edits = modifications(self.keys, wanted)
        self.state['trial'] = edits
        self.save()
        try:
            for name, (before, target) in edits.items():
                setting, key = self.keys[name]
                if original(setting, key) != before:
                    raise ValueError('preferences changed before preview')
                change(setting, key, target)
            self.gio.Settings.sync()
            for name, (_, target) in edits.items():
                if original(*self.keys[name]) != target:
                    raise ValueError('MATE did not retain ' + name)
        except BaseException:
            self.revert_trial()
            raise

    def end_launcher_trial(self):
        if self.state.get('trial_launcher'):
            self.detach()
            self.state.pop('launcher', None)
            self.state.pop('trial_launcher')
            self.save()

    def revert_trial(self):
        self.end_launcher_trial()
        if 'trial' in self.state:
            rollback(self.keys, self.state['trial'])
            self.gio.Settings.sync()
            del self.state['trial']
            self.save()

    def keep(self):
        self.end_launcher_trial()
        self.state['changes'] = keep_changes(self.state.get('changes', {}),
                                            self.state.pop('trial', {}))
        self.save()

    def appearance(self, selected):
        name = prepare_theme(self.data, self.core, selected)
        self.stage(dict(self.workspace_changes(selected), gtk=name, icons=name, windows=name))

    def try_launcher(self):
        if self.bottom is None or 'launcher' in self.state:
            return
        if self.here.name == 'bin':
            launcher = Path('/usr/share/applications/desktop-hub.desktop')
        else:
            name = LINKS[0]
            entry = launch_entry((self.core / name).read_text('utf-8'), self.here)
            files = {name: entry.encode()}
            cache = self.data / 'trinity' / 'preview' / revision(files)
            materialize(cache, files)
            launcher = cache / name
        self.state['trial_launcher'] = True
        self.attach(launcher)

    def panel_object(self, name):
        return self.settings('org.mate.panel.object', '/org/mate/panel/objects/' + name + '/')

    def attach(self, launcher):
        if self.bottom is None or self.general.get_boolean('locked-down'):
            return False
        key = 'object-id-list'
        ids = list(self.general.get_strv(key))
        location = str(launcher)
        owned = self.panel_object(PANEL_ID)
        if PANEL_ID in ids:
            return owned.get_string('launcher-location') == location
        if not self.general.is_writable(key):
            return False
        # Keep all existing launchers, task lists, separators and tray objects.
        position = 0
        for name in ids:
            if not re.fullmatch(r'[a-zA-Z0-9_-]+', name):
                continue
            entry = self.panel_object(name)
            if entry.get_string('toplevel-id') != self.bottom:
                continue
            if entry.get_string('launcher-location') == location:
                return True
            if 'WindowListApplet' in entry.get_string('applet-iid'):
                position = max(0, entry.get_int('position') - 32)
        values = {'object-type': 'launcher', 'toplevel-id': self.bottom,
                  'launcher-location': location, 'position': position}
        if any(not owned.is_writable(k) or original(owned, k) is not None for k in values):
            return False
        self.state['launcher'] = location
        self.save()
        # Write the ownership marker first so partial registration can unwind.
        change(owned, 'launcher-location', location)
        for k, value in values.items():
            if k != 'launcher-location':
                change(owned, k, value)
        self.gio.Settings.sync()
        if list(self.general.get_strv(key)) != ids:
            raise ValueError('panel layout changed, preserving it')
        if not self.general.set_strv(key, ids + [PANEL_ID]):
            raise ValueError('could not add desktop-hub to the panel')
        self.gio.Settings.sync()
        return PANEL_ID in self.general.get_strv(key)

    def detach(self):
        location = self.state.get('launcher')
        if not location:
            return
        obj = self.panel_object(PANEL_ID)
        if obj.get_string('launcher-location') != location:
            return
        key = 'object-id-list'
        ids = list(self.general.get_strv(key))
        if PANEL_ID in ids:
            if not self.general.set_strv(key, [i for i in ids if i != PANEL_ID]):
                raise ValueError('the panel layout is locked')
            self.gio.Settings.sync()
        for k in ('launcher-location', 'position', 'toplevel-id', 'object-type'):
            obj.reset(k)
        self.gio.Settings.sync()

    def join(self, launcher):
        added = self.attach(launcher)
        self.state['joined'] = True
        self.state['disabled'] = False
        self.keep()
        if not added:
            print('NOTE  No available bottom panel. Use desktop-hub from Applications.')

    def install(self, selected):
        files = {name: (self.here / name).read_bytes() for name in RUNTIME}
        destination = self.data / 'trinity' / 'desktop' / revision(files)
        materialize(destination, files)
        entries = {name: launch_entry(files['desktop/' + name].decode(), destination).encode()
                   for name in LINKS}
        previous = self.state.get('entries', {})
        for name, path in self.links.items():
            if path.is_symlink() or (path.exists() and checksum(path.read_bytes()) != previous.get(name)):
                raise ValueError('preserving an existing user entry: ' + name)
        self.appearance(selected)
        backup = {name: path.read_bytes() if path.exists() else None
                  for name, path in self.links.items()}
        old = dict(self.state)
        try:
            self.state['entries'] = {k: checksum(v) for k, v in entries.items()}
            self.save()
            for name, data in entries.items():
                write_file(self.links[name], data)
            self.join(self.links[LINKS[0]])
        except BaseException:
            if 'launcher' not in old:
                self.detach()
            for name, data in backup.items():
                path = self.links[name]
                if path.is_file() and path.read_bytes() == entries[name]:
                    if data is None:
                        path.unlink()
                    else:
                        write_file(path, data)
            self.state = old
            self.revert_trial()
            raise
        return destination

    def restore(self):
        self.detach()
        rollback(self.keys, self.state.get('changes', {}))
        self.gio.Settings.sync()
        for name, path in self.links.items():
            expected = self.state.get('entries', {}).get(name)
            if expected and not path.is_symlink() and path.is_file():
                if checksum(path.read_bytes()) == expected:
                    path.unlink()
                else:
                    print('NOTE  Preserved an edited user entry: ' + name)
        self.state = {'disabled': True}
        self.save()


def choose(parent, initial):
    from gi.repository import Gtk
    dialog = Gtk.Dialog(title='Trinity desktop', transient_for=parent, modal=True)
    dialog.add_button('Cancel', Gtk.ResponseType.CANCEL)
    body = dialog.get_content_area()
    body.set_spacing(8)
    body.set_border_width(14)
    body.add(Gtk.Label(label='Panel, windows, icons and terminal', xalign=0))
    for number, (name, title) in enumerate((('black', 'Graphite  /  forest'),
                                             ('white', 'Paper  /  morning'),
                                             ('blue', 'Navy  /  dusk'))):
        button = Gtk.Button.new_with_label(('*  ' if name == initial else '   ') + title)
        button.connect('clicked', lambda _button, n=number: dialog.response(n))
        body.add(button)
    dialog.show_all()
    selected = dialog.run()
    dialog.destroy()
    return ('black', 'white', 'blue')[selected] if 0 <= selected <= 2 else None


def preview(parent, profile, selected):
    """Only explicit confirmation keeps a desktop preview."""
    from gi.repository import GLib, Gtk
    profile.appearance(selected)
    dialog = None
    timer = None
    try:
        dialog = Gtk.MessageDialog(transient_for=parent, modal=True,
                                   message_type=Gtk.MessageType.QUESTION,
                                   buttons=Gtk.ButtonsType.NONE, text='Keep this desktop?')
        dialog.add_button('Restore', Gtk.ResponseType.CANCEL)
        dialog.add_button('Keep', Gtk.ResponseType.OK)
        dialog.set_default_response(Gtk.ResponseType.CANCEL)
        deadline = GLib.get_monotonic_time() + 30 * 1000000

        def count():
            remaining = max(0, (deadline - GLib.get_monotonic_time() + 999999) // 1000000)
            dialog.format_secondary_text('Restoring the previous settings in %d s.' % remaining)
            if remaining == 0:
                dialog.response(Gtk.ResponseType.CANCEL)
            return True

        count()
        timer = GLib.timeout_add_seconds(1, count)
        if dialog.run() == Gtk.ResponseType.OK:
            profile.keep()
    finally:
        if timer is not None:
            GLib.source_remove(timer)
        if dialog is not None:
            dialog.destroy()
        profile.revert_trial()


def confirm_theme(window, here, core):
    from gi.repository import GLib, Gtk
    try:
        with Profile(here, core) as profile:
            name = profile.interface.get_string('gtk-theme')
            selected = choose(window, variant(name))
            if selected:
                preview(window, profile, selected)
    except (OSError, ValueError, GLib.Error) as error:
        box = Gtk.MessageDialog(transient_for=window, modal=True, text='Desktop settings',
                                message_type=Gtk.MessageType.ERROR, buttons=Gtk.ButtonsType.OK)
        box.format_secondary_text(str(error))
        box.run()
        box.destroy()


def preview_session(profile, selected):
    """Try the real shell and panel together. Expiry never kills a PTY."""
    from gi.repository import Gdk, Gio, GLib, Gtk
    try:
        from desktop_surface import Surface, label
    except (ImportError, ValueError) as error:
        raise ValueError('install gir1.2-vte-2.91 for the terminal preview') from error

    app = Gtk.Application(application_id='org.freecomputation.Trinity.DesktopPreview',
                          flags=Gio.ApplicationFlags.NON_UNIQUE)
    app.register(None)
    with profile:
        profile.appearance(selected)
        timer = None
        try:
            profile.try_launcher()
            surface = Surface(app, selected, preview=True)
            if profile.bottom is not None:
                surface.enable_panel(True)
            surface.engage(0)
            line = label('', 'return', flexible=True)
            surface.frame.pack_end(line, False, False, 0)
            line.show()
            deadline = GLib.get_monotonic_time() + 30 * 1000000
            decision = []

            def finish(keep=False):
                if not decision:
                    decision.append(keep)
                    Gtk.main_quit()

            def key(_window, event):
                mods = event.state & Gtk.accelerator_get_default_mod_mask()
                code = (Gdk.keyval_name(event.keyval) or '').lower()
                if mods == (Gdk.ModifierType.CONTROL_MASK | Gdk.ModifierType.SHIFT_MASK):
                    if code in ('k', 'r'):
                        finish(code == 'k' and GLib.get_monotonic_time() < deadline)
                        return True
                return False

            def tick():
                left = max(0, (deadline - GLib.get_monotonic_time() + 999999) // 1000000)
                line.set_text('mate preview    %02d s    ctrl+shift+k keep colors and height'
                              '    ctrl+shift+r restore' % left)
                if not left:
                    finish()
                return True

            handler = surface.window.connect('key-press-event', key)
            surface.window.connect('destroy', lambda *_: Gtk.main_quit())
            tick()
            timer = GLib.timeout_add_seconds(1, tick)
            Gtk.main()
            if decision == [True]:
                profile.keep()
        finally:
            if timer is not None:
                GLib.source_remove(timer)
            profile.revert_trial()

    if not surface.closed:
        surface.enable_panel(False)
        surface.window.disconnect(handler)
        line.set_text(('mate colors and height kept' if decision == [True] else 'mate restored')
                      + '    exit each shell to leave the preview')
        Gtk.main()
    return 0


def command(args, here, core):
    from gi.repository import GLib
    if (not os.environ.get('DISPLAY') or not os.environ.get('DBUS_SESSION_BUS_ADDRESS')
            or 'mate' not in os.environ.get('XDG_CURRENT_DESKTOP', '').lower().split(':')):
        raise SystemExit('Use the local MATE X11 session.')
    try:
        profile = Profile(here, core)
        if args.check:
            for name in TONES:
                prepare_theme(profile.data, core, name, check_only=True)
            print('OK    GTK, Marco and icon sources    black / white / blue')
            if profile.terminal_changes('blue'):
                print('OK    default MATE Terminal palette')
            else:
                print('NOTE  No writable default MATE Terminal palette. Desktop shells still work.')
            if profile.bottom is not None:
                size = profile.panels[profile.bottom].get_int('size')
                wanted = profile.panel_changes()
                target = wanted.get('size/' + profile.bottom, size)
                bg, key = profile.keys['background/' + profile.bottom]
                state = bg.get_string(key)
                target_bg = wanted.get('background/' + profile.bottom, state)
                print('OK    bottom panel    %d px to %d px    background %s to %s' %
                      (size, target, state, target_bg))
            else:
                print('NOTE  No bottom panel. Use the Applications menu.')
            import gi
            try:
                gi.require_version('Wnck', '3.0')
                from gi.repository import Wnck
                print('OK    desktop window support' if Wnck.Screen.get_default()
                      else 'NOTE  Window tracking unavailable')
            except (ValueError, ImportError):
                print('NOTE  gir1.2-wnck-3.0 enables window reuse and focus history')
            print('Read only. No changes made.')
            return 0
        if args.preview:
            return preview_session(profile, args.preview)
        with profile:
            if args.restore:
                profile.restore()
                subprocess.run([str(here / 'desktop-terminal'), '--panel-off'], check=False)
                print('Restored managed desktop preferences. Existing shells remain running.')
                return 0
            if args.install:
                if here.name == 'bin':
                    raise ValueError('the packaged desktop already starts with MATE')
                print('Preparing the Trinity desktop for this account…', flush=True)
                root = profile.install(args.install)
                subprocess.Popen([str(root / 'desktop-terminal'), '--session'], cwd='/',
                                 start_new_session=True, stdin=subprocess.DEVNULL,
                                 stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                print('MATE login enabled. A running wallpaper retains its open sessions.')
                print('To restore the previous desktop, run ./desktop-hub --restore.')
                return 0
            if not args.session:
                return 2
            if profile.state.get('disabled'):
                return 0
            if not profile.state.get('joined'):
                selected = variant(profile.interface.get_string('gtk-theme'))
                profile.stage(profile.workspace_changes(selected))
                profile.join(Path('/usr/share/applications/desktop-hub.desktop'))
    except (OSError, ValueError, GLib.Error) as error:
        if not args.session:
            raise SystemExit('desktop-hub: ' + str(error))
        print('desktop-hub: panel unchanged:', error)
    # MATE owns this process. No launcher window, helper loop or shell wrapper.
    terminal = str(here / 'desktop-terminal')
    os.execv(terminal, [terminal, '--session'])
