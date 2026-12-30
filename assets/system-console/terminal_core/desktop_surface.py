"""A MATE desktop window. Only VTE connects the keyboard to Bash."""

import math
import os
from pathlib import Path
import re
import time

import gi

gi.require_version('Gtk', '3.0')
gi.require_version('Gdk', '3.0')
gi.require_version('GdkPixbuf', '2.0')
gi.require_version('Vte', '2.91')
from gi.repository import Gdk, GdkPixbuf, Gio, GLib, Gtk, Pango, Vte

from landscape import landscape
from shell_workspace import launcher_items, panel_states
from shell_workspace import Activity, INTERVAL, SAMPLES, SLOTS, THEMES, Readings, Sessions, desktop_theme, tick_marks

STYLE = Path(__file__).with_name('surface.css')
APP_ID = 'org.freecomputation.Trinity.DesktopTerminal'
PCRE2_MULTILINE = 0x00000400
PAPER = {'black': '#10171e', 'white': '#f0f4f4', 'blue': '#111526'}
INK = {'black': '#d9e6e9', 'white': '#203147', 'blue': '#e0e4fa'}
MUTED = {'black': '#a4bac3', 'white': '#3e5566', 'blue': '#aeb8da'}
ACCENT = {'black': '#86dfcb', 'white': '#1a5b80', 'blue': '#a0c9ff'}
MINT = {'black': '#8ed8cd', 'white': '#22654c', 'blue': '#8aebcf'}
AMBER = {'black': '#e5bd83', 'white': '#854d19', 'blue': '#ffb496'}
SELECT = {'black': '#234956', 'white': '#bedae7', 'blue': '#32446d'}


def check_style():
    style = Gtk.CssProvider()
    style.load_from_data(STYLE.read_bytes())
    return style


def color(value):
    result = Gdk.RGBA()
    if not result.parse(value):
        raise ValueError('unknown color')
    return result


def label(text='', style=None, flexible=False):
    item = Gtk.Label(label=text)
    item.set_xalign(0)
    if style:
        item.get_style_context().add_class(style)
    if flexible:
        item.set_ellipsize(Pango.EllipsizeMode.END)
        item.set_width_chars(1)
    return item


def hot_label(text, style, callback, *args):
    target = Gtk.EventBox()
    target.set_visible_window(False)
    target.set_above_child(True)
    target.add(label(text, style))
    target.connect('button-press-event', callback, *args)
    return target


def column(gap=0):
    return Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=gap)


def row(gap=16):
    return Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=gap)


def read(path, length):
    try:
        with open(path, 'r', encoding='ascii', errors='replace') as stream:
            return stream.read(length)
    except OSError:
        return ''


def instrument(theme, readings):
    """The freecomputation geometry is a meter. Each point follows an observed value."""
    accent, dim = ACCENT[theme], MUTED[theme]
    cpu = readings.history[-1] if readings.history else None
    used = readings.memory
    memory = 100.0 * used[0] / used[1] if used and used[1] else None
    parts = ['<g transform="translate(110 110)" fill="none">']
    parts.append('<path stroke="%s" opacity=".26" stroke-dasharray="1 4" '
                 'd="M-108 0H108M0 -108V108"/>' % dim)
    for i in range(60):
        parts.append('<path transform="rotate(%d)" stroke="%s" opacity="%s" '
                     'd="M0 -98v%d"/>' % (i * 6, dim, '.8' if i % 5 == 0 else '.35',
                                            8 if i % 5 == 0 else 3))
    for rx, angle, value, tone in ((83, 0, cpu, accent), (36, 40, memory, MINT[theme]),
                                    (36, -40, readings.battery, AMBER[theme])):
        parts.append('<g transform="rotate(%d)" stroke="%s">' % (angle, tone))
        parts.append('<ellipse rx="%d" ry="83" opacity=".36"/>' % rx)
        if value is not None:
            phase = math.radians(3.6 * min(99.999, max(0, value)))
            x, y = rx * math.sin(phase), -83 * math.cos(phase)
            if value > 0:
                parts.append('<path stroke-width="%s" d="M0 -83A%d 83 0 %d 1 %.2f %.2f"/>'
                             % ('2' if not angle else '1.4', rx, int(value > 50), x, y))
            parts.append('<circle cx="%.2f" cy="%.2f" r="3.5" fill="%s" stroke-width="1.5"/>'
                         % (x, y, PAPER[theme]))
        parts.append('</g>')
    parts.append('<path stroke="%s" d="M-7 0H7M0 -7V7"/>' % accent)
    parts.append('</g>')
    return ''.join(parts)


def field_label(widget, name):
    widget.get_style_context().add_class(name)
    return widget


def metrics(readings):
    cpu = readings.history[-1] if readings.history else None
    memory = readings.memory
    battery = readings.battery
    return ('%5.1f %%' % cpu if cpu is not None else '--',
            '%.2f / %.2f GiB' % (memory[0] / 1024, memory[1] / 1024) if memory else '--',
            '%3d %%' % battery if battery is not None else '--')


def rule(width, cell, active):
    ticks = ''.join('M%d 0v%d' % (x, size) for x, size in tick_marks(width, cell))
    blade = '<path d="M0 0h24"/>' if active else ''
    return ('<g transform="translate(.5 .5)"><path opacity=".30" d="M0 0H%d%s"/>%s</g>'
            % (width, ticks, blade))


def plot(width, values, activity=(), current=0, theme='black'):
    """Align CPU and terminal changes on one shared two-minute scale."""
    if width < 68:
        return ''
    step = (width - 38) / SAMPLES
    shapes = ['<g transform="translate(.5 .5)">']
    for n in range(0, SAMPLES + 1, 5):
        x = width - 1 - round(n * step)
        shapes.append('<path opacity="%s" d="M%d 1v58"/>'
                      % ('.24' if n % 15 == 0 else '.09', x))
    colors = (ACCENT[theme], MINT[theme], AMBER[theme], INK[theme])
    for n, name in enumerate(('cpu', '01', '02', '03')):
        y = 17 + 13 * n
        opacity = '1' if n in (0, current + 1) else '.62'
        shapes.append('<text x="1" y="%d" font-family="monospace" font-size="11" '
                      'fill="%s" stroke="none" opacity="%s">%s</text>' %
                      (y, colors[n], opacity, name))
        shapes.append('<path opacity=".18" d="M37 %dH%d"/>' % (y, width))
    action = 'M'
    segments = []
    for age, value in enumerate(reversed(values)):
        if value is None:
            action = 'M'
            continue
        x = width - 1 - round(age * step)
        segments.append('%s%d %dh0.01' % (action, x, 17 - round(value * 0.16)))
        action = 'L'
    if segments:
        shapes.append('<path stroke="%s" stroke-width="1.5" stroke-linecap="round" d="%s"/>'
                      % (colors[0], ''.join(segments)))
    for age, bits in enumerate(reversed(activity)):
        x = width - 2 - round(age * step)
        for n in range(SLOTS):
            if bits & (1 << n):
                shapes.append('<path stroke="%s" stroke-width="2" d="M%d %dv-7"/>'
                              % (colors[n + 1], x, 30 + 13 * n))
    return ''.join(shapes) + '</g>'


def vector(width, height, ink, shapes):
    # Only bounded geometry and internal colors enter the SVG. No shell text.
    svg = ('<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" '
           'color="%s" stroke="%s" fill="none">%s</svg>' % (width, height, ink, ink, shapes))
    loader = GdkPixbuf.PixbufLoader.new_with_type('svg')
    loader.write(svg.encode('ascii'))
    loader.close()
    return loader.get_pixbuf()


class Strip:
    """An overlay lets the monitor shrink without an old pixbuf imposing its width."""

    def __init__(self, height, render):
        self.box = Gtk.Overlay()
        base = Gtk.Box()
        self.height = height
        base.set_size_request(1, height)
        self.box.add(base)
        self.image = Gtk.Image()
        self.image.set_halign(Gtk.Align.START)
        self.box.add_overlay(self.image)
        self.box.set_overlay_pass_through(self.image, True)
        self.render = render
        self.width = 0
        self.box.connect('size-allocate', self.allocate)

    def allocate(self, _box, area):
        width = min(area.width, 8192)
        if width != self.width:
            self.width = width
            self.draw()

    def draw(self):
        if self.width < 2 or self.render is None:
            return
        try:
            ink, shapes = self.render(self.width)
            self.image.set_from_pixbuf(vector(self.width, self.height, ink, shapes))
        except GLib.Error:
            # A missing optional SVG loader must not prevent use of Bash.
            self.image.clear()
            self.render = None


class Surface:
    def __init__(self, app, theme='black', preview=False):
        self.preview = preview
        self.state = Sessions()
        self.theme = theme
        self.zoom = 11
        self.closed = False
        self.terminals = [None] * SLOTS
        self.children = [None] * SLOTS
        self.panes = [None] * SLOTS
        self.rules = [None] * SLOTS
        self.readings = Readings()
        self.activity = Activity()
        self.timeline = True
        self.telemetry = False
        self.art_key = None
        self.panel_icons = []
        self.panel_cache = None
        self.sky_time = None
        self.system = os.uname()
        self.last_sample = None
        self.obscured = False
        self.battery = None
        self.narrow = False
        self.pending = None
        self.note = ''
        self.monitor = self.changed = None
        self.window = Gtk.ApplicationWindow(application=app)
        self.window.set_name('terminal-surface')
        self.window.set_title('desktop-terminal')
        if not preview:
            self.window.set_type_hint(Gdk.WindowTypeHint.DESKTOP)
        self.window.set_decorated(False)
        self.window.set_deletable(False)
        self.window.set_focus_on_map(preview)
        self.window.set_accept_focus(True)
        if not preview:
            self.window.set_keep_below(True)
            self.window.set_skip_taskbar_hint(True)
            self.window.set_skip_pager_hint(True)
            self.window.stick()
        self.window.add_events(Gdk.EventMask.VISIBILITY_NOTIFY_MASK)
        self.window.connect('visibility-notify-event', self.visibility)
        self.window.connect('delete-event', lambda *_: True)
        self.window.connect('key-press-event', self.shortcut)
        self.window.connect('destroy', self.shutdown)
        self.screen = self.window.get_screen()
        Gtk.StyleContext.add_provider_for_screen(
            self.screen, check_style(), Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)
        self.monitors = self.screen.connect('monitors-changed', self.fit)

        self.overlay = Gtk.Overlay()
        self.window.add(self.overlay)
        self.ground = Gtk.EventBox()
        self.ground.set_visible_window(False)
        self.ground.add(Gtk.Box())
        self.ground.set_can_focus(True)
        self.ground.connect('button-press-event', self.press)
        self.overlay.add(self.ground)
        self.backdrop = Gtk.Image()
        self.backdrop.set_halign(Gtk.Align.START)
        self.backdrop.set_valign(Gtk.Align.START)
        self.overlay.add_overlay(self.backdrop)
        self.overlay.set_overlay_pass_through(self.backdrop, True)
        self.frame = column(8)
        self.overlay.add_overlay(self.frame)
        self.center = row(18)
        self.frame.pack_start(self.center, True, True, 0)
        self.shell = field_label(column(0), 'console')
        self.center.pack_start(self.shell, True, True, 0)
        top = self.top = field_label(row(16), 'head')
        self.shell.pack_start(top, False, False, 0)
        self.launch_key = hot_label('trinity    /', 'brand', self.launch_press)
        top.pack_start(self.launch_key, False, False, 0)
        self.slots = []
        for i in range(SLOTS):
            key = hot_label('%02d' % (i + 1), 'tab', self.channel_press, i)
            top.pack_start(key, False, False, 0)
            self.slots.append(key.get_child())
        self.identity = label('', 'dim', flexible=True)
        top.pack_start(self.identity, True, True, 0)
        self.launch_hint = hot_label('ctrl+shift+p   launch', 'dim', self.launch_press)
        top.pack_end(self.launch_hint, False, False, 0)

        self.desk = Gtk.Stack()
        self.desk.set_transition_type(Gtk.StackTransitionType.NONE)
        self.desk.set_homogeneous(False)
        self.shell.pack_start(self.desk, True, True, 0)
        self.aside = column()
        self.center.pack_end(self.aside, False, False, 0)
        self.sky = column(3)
        self.aside.pack_start(self.sky, True, True, 0)
        self.large_time = label('', 'sky-clock')
        self.day = label('', 'day')
        for item in (self.large_time, self.day):
            item.set_xalign(0.5)
            self.sky.pack_start(item, False, False, 0)
        self.instrument = field_label(column(5), 'instrument')
        self.aside.pack_start(self.instrument, True, True, 0)
        self.instrument.set_size_request(236, -1)
        self.local_time = label('', 'clock')
        self.date = label('', 'dim')
        clock = row(10)
        clock.pack_start(self.local_time, False, False, 0)
        clock.pack_end(self.date, False, False, 0)
        self.instrument.pack_start(clock, False, False, 0)
        self.dial = Gtk.Image()
        self.instrument.pack_start(self.dial, True, True, 0)
        self.values = []
        for index, title in enumerate(('cpu', 'memory', 'battery')):
            line = row(6)
            line.pack_start(label(title, 'dim'), False, False, 0)
            value = label('--', ('accent', 'memory', 'battery')[index])
            line.pack_end(value, False, False, 0)
            self.instrument.pack_start(line, False, False, 0)
            self.values.append(value)
        self.channels = []
        self.foreground = [None] * SLOTS
        self.instrument.pack_start(label('sessions', 'dim'), False, False, 6)
        for index in range(SLOTS):
            target = Gtk.EventBox()
            target.set_visible_window(False)
            target.set_above_child(True)
            target.connect('button-press-event', self.channel_press, index)
            line = field_label(row(8), 'channel')
            channel = label('')
            status = label('', 'dim')
            line.pack_start(channel, True, True, 0)
            line.pack_end(status, False, False, 0)
            target.add(line)
            self.instrument.pack_start(target, False, False, 0)
            self.channels.append((channel, status))
        self.idle = Gtk.EventBox()
        self.idle.set_visible_window(False)
        self.idle.set_above_child(True)
        self.idle.connect('button-press-event', self.press)
        self.idle.set_can_focus(True)
        self.idle.add(label('click to reconnect', 'dim'))
        self.desk.add_named(self.idle, 'paper')
        self.work = row(24)
        self.work.set_homogeneous(True)
        self.desk.add_named(self.work, 'work')
        self.chart = Strip(64, lambda w: (INK[self.theme], plot(
            w, self.readings.history, self.activity.history, self.state.current, self.theme)))
        self.instrument.pack_end(self.chart.box, False, False, 0)
        self.drawer = field_label(column(9), 'drawer')
        self.aside.pack_start(self.drawer, True, True, 0)
        self.query = Gtk.Entry()
        self.query.set_has_frame(False)
        self.query.set_max_length(96)
        self.query.set_width_chars(8)
        self.query.set_placeholder_text('app or action')
        self.query.connect('changed', self.populate)
        self.query.connect('activate', self.launch_selected)
        self.drawer.pack_start(label('launch', 'brand'), False, False, 0)
        self.drawer.pack_start(self.query, False, False, 0)
        self.picks = Gtk.ListBox()
        self.picks.set_selection_mode(Gtk.SelectionMode.SINGLE)
        self.picks.set_activate_on_single_click(True)
        self.picks.connect('row-activated', self.launch_selected)
        self.drawer.pack_start(self.picks, True, True, 0)
        self.result = label('↑ ↓   enter   esc', 'dim', flexible=True)
        self.drawer.pack_end(self.result, False, False, 0)
        self.applications = {}

        foot = self.footer = field_label(row(12), 'foot')
        self.status = label('', 'dim', flexible=True)
        foot.pack_start(self.status, True, True, 0)
        self.hint = label('', 'dim')
        foot.pack_end(self.hint, False, False, 0)
        self.meters = label('', 'dim')
        foot.pack_end(self.meters, False, False, 0)
        self.find = Gtk.Entry()
        self.find.set_no_show_all(True)
        self.find.set_has_frame(False)
        self.find.set_max_length(128)
        self.find.set_width_chars(8)
        self.find.set_placeholder_text('find in scrollback')
        self.find.connect('changed', self.query_changed)
        foot.pack_start(self.find, True, True, 0)
        self.shell.pack_end(foot, False, False, 0)
        self.rest = hot_label('trinity    /    click to resume', 'return', self.press)
        self.rest.set_halign(Gtk.Align.START)
        self.frame.pack_end(self.rest, False, False, 0)
        self.window.connect('notify::is-active', self.focus)
        self.settings = Gtk.Settings.get_default()
        self.appearance = None if preview else self.settings.connect(
            'notify::gtk-theme-name', self.changed_theme)
        self.fit()
        self.paint(theme)
        self.sample()
        self.clock = GLib.timeout_add_seconds(INTERVAL, self.sample)
        self.window.show_all()
        self.sync()

    def enable_panel(self, enabled):
        """Use MATE's XEmbed notification area. Never replace, move or fake the system tray."""
        if not enabled:
            for icon in self.panel_icons:
                icon.set_visible(False)
            self.panel_icons.clear()
            self.panel_cache = None
            return
        if self.panel_icons or not hasattr(Gtk, 'StatusIcon'):
            return
        for n in range(SLOTS):
            icon = Gtk.StatusIcon()
            icon.set_visible(False)
            icon.set_name('trinity-shell-%02d' % (n + 1))
            icon.set_title('Trinity shell %02d' % (n + 1))
            icon.connect('activate', self.panel_select, n)
            self.panel_icons.append(icon)
        self.update_panel()

    def update_panel(self):
        if not self.panel_icons:
            return
        phases = panel_states(self.state, self.activity.unseen)
        stamp = (self.theme, phases)
        if stamp == self.panel_cache:
            return
        for n, (icon, phase) in enumerate(zip(self.panel_icons, phases)):
            if self.panel_cache and self.panel_cache[0] == self.theme and self.panel_cache[1][n] == phase:
                continue
            ink = {'free': MUTED, 'open': MINT, 'selected': ACCENT, 'unseen': AMBER}[phase][self.theme]
            slot = '%02d' % (n + 1)
            filled = phase in ('selected', 'unseen')
            fg, bg = (PAPER[self.theme], ink) if filled else (ink, PAPER[self.theme])
            shape = ('<rect x="0" y="1" width="24" height="22" fill="%s" stroke="none"/>'
                     '<text x="12" y="17" fill="%s" font-size="15" font-family="monospace" '
                     'font-weight="bold" text-anchor="middle" stroke="none">%s</text>'
                     % (bg, fg, slot))
            if phase == 'open':
                shape += '<path d="M3 21h18" stroke-width="2"/>'
            if phase == 'unseen':
                shape += '<circle cx="21" cy="4" r="1" stroke="%s"/>' % fg
            try:
                icon.set_from_pixbuf(vector(24, 24, ink, shape))
            except GLib.Error:
                self.enable_panel(False)
                return
            action = {'free': 'start bash', 'open': 'resume bash',
                      'unseen': 'unseen output', 'selected': 'current shell'}[phase]
            icon.set_tooltip_text('Trinity  /  %s    %s' % (slot, action))
            icon.set_visible(True)
        self.panel_cache = stamp

    def panel_select(self, _icon, number):
        if not self.preview:
            try:
                gi.require_version('Wnck', '3.0')
                from gi.repository import Wnck
                screen = Wnck.Screen.get_default()
                if screen is not None and not screen.get_showing_desktop():
                    screen.toggle_showing_desktop(True)
            except (ImportError, ValueError):
                pass
        self.engage(number)

    def launch_press(self, _widget, event):
        if event.button == 1:
            self.toggle_launcher()
            return True
        return False

    def toggle_launcher(self):
        state = self.state
        if state.finding or not state.active:
            return
        state.launching = not state.launching
        self.note = ''
        if state.launching:
            self.applications = {app.get_id(): app for app in Gio.AppInfo.get_all()
                                 if app.get_id() and app.should_show()}
            self.populate()
        self.sync()

    def populate(self, *_):
        if not self.state.launching:
            return
        actions = [('branch', 'Branch here'), ('files', 'Files here'),
                   ('split', 'Split / join'), ('theme', 'Change palette'),
                   ('gauge', 'Live instruments'), ('focus', 'Plain terminal')]
        actions += [('slot%d' % n, 'Shell %02d' % (n + 1)) for n in range(SLOTS)]
        apps = sorted([(key, ' '.join(app.get_display_name().split())[:96])
                       for key, app in self.applications.items()], key=lambda item: item[1].lower())
        for old in tuple(self.picks.get_children()):
            self.picks.remove(old)
        limit = max(1, min(12, (self.height - 290) // 38))
        for kind, key, name in launcher_items(self.query.get_text(), actions, apps, limit):
            item = Gtk.ListBoxRow()
            item.choice = (kind, key)
            line = row(6)
            line.pack_start(label(name, None, flexible=True), True, True, 0)
            line.pack_end(label('app' if kind else '›', 'dim'), False, False, 0)
            item.add(line)
            self.picks.add(item)
        self.picks.show_all()
        first = self.picks.get_row_at_index(0)
        if first:
            self.picks.select_row(first)
        self.result.set_text('↑ ↓   enter    esc' if first else 'no match')

    def current_folder(self):
        pid = self.children[self.state.current]
        if pid:
            try:
                folder = os.readlink('/proc/%d/cwd' % pid)
                if os.path.isabs(folder) and os.path.isdir(folder):
                    return folder
            except OSError:
                pass
        return None

    def launch_selected(self, _entry, item=None):
        if not self.state.launching:
            return
        selected = item or self.picks.get_selected_row()
        if selected is None:
            return
        kind, key = selected.choice
        if kind or key == 'files':
            context = self.screen.get_display().get_app_launch_context()
            context.set_timestamp(Gtk.get_current_event_time())
            try:
                if kind:
                    ok = self.applications[key].launch([], context)
                else:
                    here = self.current_folder() or GLib.get_home_dir()
                    url = Gio.File.new_for_path(here).get_uri()
                    ok = Gio.AppInfo.launch_default_for_uri(url, context)
            except (GLib.Error, KeyError):
                ok = False
            if not ok:
                self.result.set_text('unable to open')
                return
        self.state.launching = False
        if not kind:
            if key.startswith('slot'):
                self.enter(int(key[-1]))
                return
            if key == 'branch':
                if self.state.accepts(self.state.current):
                    self.branch()
                    return
                self.note = 'connect a shell before branching'
            elif key == 'split':
                if self.state.split():
                    self.open_shell(self.state.current)
            elif key == 'theme':
                self.next_theme()
            elif key == 'gauge':
                self.toggle_instrument()
                return
            elif key == 'focus':
                self.timeline = not self.timeline
        self.sync()

    def next_theme(self):
        self.paint(THEMES[(THEMES.index(self.theme) + 1) % len(THEMES)])

    def toggle_instrument(self):
        self.timeline = True
        self.telemetry = not self.telemetry
        self.note = '' if self.details else 'instruments need a larger work area'
        self.refresh_dial()
        self.sync()

    def launcher_key(self, key, mods):
        if key == 'escape' or (key == 'p' and mods == (
                Gdk.ModifierType.CONTROL_MASK | Gdk.ModifierType.SHIFT_MASK)):
            self.toggle_launcher()
        elif key in ('up', 'down'):
            item = self.picks.get_selected_row()
            if item:
                target = self.picks.get_row_at_index(item.get_index() + (1 if key == 'down' else -1))
                if target:
                    self.picks.select_row(target)
        elif key in ('return', 'kp_enter'):
            self.launch_selected(None)
        else:
            return False
        return True

    def channel_press(self, widget, event, index):
        if event.button == 1 and self.state.accepts(index):
            self.terminals[index].grab_focus()
            return True
        return self.press(widget, event, index)

    def refresh_dial(self):
        if not (self.details and self.timeline and self.telemetry and len(self.state.panes) == 1):
            return
        for label_view, text in zip(self.values, metrics(self.readings)):
            label_view.set_text(text)
        try:
            self.dial.set_from_pixbuf(vector(220, 220, INK[self.theme],
                                            instrument(self.theme, self.readings)))
        except GLib.Error:
            self.dial.clear()
        # Distinguish a foreground job from Bash without reading its command line.
        for index, terminal in enumerate(self.terminals):
            pid = self.children[index]
            if not terminal or not pid:
                self.foreground[index] = None
                continue
            try:
                pty = terminal.get_pty()
                group = os.tcgetpgrp(pty.get_fd()) if pty is not None else 0
            except (OSError, ValueError):
                group = 0
            self.foreground[index] = group if group > 0 and group != pid else None

    def draw_landscape(self):
        key = (self.theme, self.width, self.height)
        if key == self.art_key:
            return
        self.art_key = key
        w, h = self.width, self.height
        try:
            if w > 0 and h > 0 and w * h <= 10000000:
                picture = vector(w, h, INK[self.theme], landscape(self.theme, w, h))
                self.backdrop.set_from_pixbuf(picture)
            else:
                self.backdrop.clear()
        except GLib.Error:
            self.backdrop.clear()

    def update_clock(self):
        now = time.strftime('%H:%M')
        if now != self.sky_time:
            self.sky_time = now
            self.large_time.set_text(now)
            self.day.set_text(time.strftime('%a  %d  %b').upper())
            self.local_time.set_text(now)
            self.date.set_text(time.strftime('%a  %d %b').lower())

    def layout(self):
        state = self.state
        context = self.shell.get_style_context()
        if self.timeline:
            context.remove_class('plain')
        else:
            context.add_class('plain')
        exposed = state.exposed
        drawing = state.launching
        self.details = self.width >= 1024 and self.height >= 650
        wide = self.details and len(state.panes) == 1 and self.zoom <= 12
        wide = wide and self.width - self.margin * 2 >= 80 * max(9, self.zoom - 2) + 314
        show = self.timeline and self.telemetry and self.details and not drawing and len(state.panes) == 1
        side = drawing or show or (self.timeline and (wide or not exposed))
        self.solo = drawing and (self.width < 1100 or len(state.panes) > 1)
        margin = self.margin if self.timeline or drawing or not exposed else 0
        vertical = min(70, max(20, self.height // 13)) if margin and self.details else margin
        if show:
            vertical = min(18, vertical)
        for edge in (self.frame.set_margin_start, self.frame.set_margin_end):
            edge(margin)
        self.frame.set_margin_top(vertical)
        self.frame.set_margin_bottom(vertical)
        self.available_width = self.width - margin * 2
        aside = min(480, max(292, round(self.width * .30))) if side else 0
        if self.solo:
            aside = max(1, self.available_width)
        self.aside.set_size_request(aside, -1)
        self.aside.set_visible(side)
        self.sky.set_visible(side and not (drawing or show))
        self.instrument.set_visible(show)
        self.drawer.set_visible(drawing)
        self.backdrop.set_visible(self.timeline or not exposed or drawing)
        self.top.set_visible(self.timeline)
        self.launch_hint.set_visible(not self.narrow)
        self.shell.set_visible(exposed and not self.solo)
        self.rest.set_visible(not exposed and not drawing)
        self.overlay.set_overlay_pass_through(self.frame, not exposed and not drawing)
        self.work_width = self.available_width - (aside + 18 if side else 0)
        self.work_width -= 36 if self.timeline else 0
        self.orient()

    def changed_theme(self, settings, *_):
        self.paint(desktop_theme(settings.get_property('gtk-theme-name')))

    def engage(self, index, session=False):
        self.note = ''
        self.pending = None
        if self.state.engage(index):
            self.open_shell(index)
        self.sync()
        if not session:
            # Only explicit activation may ask for focus.
            self.window.present_with_time(Gtk.get_current_event_time())

    def fit(self, *_):
        display = self.screen.get_display()
        target = display.get_primary_monitor() or display.get_monitor(0)
        if not target:
            return
        if self.monitor != target:
            if self.monitor:
                self.monitor.disconnect(self.changed)
            self.monitor = target
            self.changed = target.connect('notify::workarea', self.fit)
        work = target.get_workarea()
        self.width, self.height = work.width, work.height
        self.narrow = work.width < 850
        self.margin = 12 if self.narrow else min(56, work.width // 36)
        self.compact = work.height < 440
        self.layout()
        self.window.move(work.x, work.y)
        self.window.resize(work.width, work.height)
        self.draw_landscape()
        self.meters.set_text(self.readings.summary(self.narrow))
        self.status_line()

    def orient(self, *_):
        # Keep 80-column programs intact on the X200 and at larger font sizes.
        terminal = self.terminals[self.state.current]
        cell = terminal.get_char_width() if terminal is not None else 0
        vertical = self.work_width < 160 * max(1, cell) + 24
        self.work.set_orientation(Gtk.Orientation.VERTICAL if vertical else Gtk.Orientation.HORIZONTAL)
        self.work.set_spacing(12 if vertical else 24)

    def sample(self):
        if self.closed:
            return False
        if self.obscured:
            return True
        now = time.monotonic()
        reset = False
        if self.last_sample is not None:
            elapsed = now - self.last_sample
            if elapsed < INTERVAL * 0.75:
                return True
            if elapsed > INTERVAL * 1.5:
                self.readings = Readings()
                reset = True
        if self.last_sample is None or now >= self.next_battery:
            self.battery = (read('/sys/class/power_supply/BAT0/capacity', 8)
                            or read('/sys/class/power_supply/BAT1/capacity', 8))
            self.next_battery = now + 30
        self.last_sample = now
        stat = read('/proc/stat', 512).split('\n', 1)[0]
        self.readings.sample(stat, read('/proc/meminfo', 4096), self.battery)
        self.meters.set_text(self.readings.summary(self.narrow))
        self.update_clock()
        self.activity.sample(reset)
        self.refresh_dial()
        if self.timeline and self.telemetry and not self.compact:
            self.chart.draw()
        self.status_line()
        return True

    def visibility(self, _window, event):
        was_obscured = self.obscured
        self.obscured = event.state == Gdk.VisibilityState.FULLY_OBSCURED
        if was_obscured and not self.obscured:
            if self.state.exposed and not self.solo:
                for i in self.state.panes:
                    self.activity.seen(i)
                self.update_panel()
            self.sample()
        return False

    def paint(self, theme):
        context = self.window.get_style_context()
        context.remove_class(self.theme)
        self.theme = theme
        context.add_class(theme)
        self.draw_landscape()
        self.update_panel()
        if self.telemetry:
            self.chart.draw()
        self.refresh_dial()
        for i, terminal in enumerate(self.terminals):
            if terminal is not None:
                self.set_colors(terminal)
                self.rules[i].draw()

    def set_colors(self, terminal):
        # Preserve the distinction between ANSI colors on either polarity.
        if self.theme == 'white':
            palette = ('#17242c #913c43 #25654c #805114 #1a5b80 #754f7c #166466 #b1bfc6 '
                       '#556b78 #a83842 #24644c #7c521e #235c7e #714778 #1d6567 #f0f4f4')
        else:
            palette = ('#10171e #f297a7 #92dbbd #f0bf8b %s #c7a2ed #73d7dc #c9d9de '
                       '#91a4ad #ffaeb6 #a4ecd7 #f9d390 #91cfff #d7aeff #96e5e4 #edf0ff'
                       % ACCENT[self.theme])
        ink, paper = color(INK[self.theme]), color(PAPER[self.theme])
        terminal.set_colors(ink, paper, [color(value) for value in palette.split()])
        terminal.set_color_cursor(color(MINT[self.theme]))
        terminal.set_color_cursor_foreground(paper)
        terminal.set_color_highlight(color(SELECT[self.theme]))
        terminal.set_color_highlight_foreground(ink)

    def focus(self, *_):
        active = self.window.is_active()
        self.state.focus(active)
        pending, self.pending = self.pending, None
        if active and pending and time.monotonic() <= pending[1]:
            self.enter(pending[0])
        else:
            self.sync()

    def press(self, widget, event, index=None):
        i = self.state.current if index is None else index
        if event.button != 1:
            return not self.state.accepts(i)
        if self.state.accepts(i):
            return False  # Leave normal VTE selection and mouse reporting alone.
        if self.window.is_active():
            self.enter(i)
        else:
            # Marco can deliver the click before the focus notification.
            self.pending = (i, time.monotonic() + 0.5)
            self.window.get_window().focus(event.time)
        return True

    def enter(self, index=None):
        self.note = ''
        if self.state.enter(index):
            self.open_shell(self.state.current)
        self.sync()

    def status_line(self, *_):
        state = self.state
        i = state.current
        self.chart.box.set_visible(self.timeline and self.telemetry and not self.compact and self.height >= 720)
        self.identity.set_visible(not self.narrow)
        self.identity.set_text('  /  ' + self.system.machine + '   ' + self.system.release)
        self.rest.get_child().set_text(self.note or ('trinity    /    click to %s' %
            ('start bash' if state.idle() else 'resume')))
        self.update_panel()
        self.footer.set_visible(self.timeline or state.finding or not state.exposed or bool(self.note))
        for n, item in enumerate(self.slots):
            marker = '>' if n == i else '+' if state.slots[n] != 'closed' else ' '
            if self.activity.unseen & (1 << n):
                marker = '!'
            item.set_text('%02d%s' % (n + 1, '!' if marker == '!' else ''))
            context = item.get_style_context()
            for flag, enabled in (('selected', n == i), ('unseen', marker == '!'),
                                  ('live', state.slots[n] != 'closed')):
                if enabled:
                    context.add_class(flag)
                else:
                    context.remove_class(flag)
            channel, status_view = self.channels[n]
            phase = state.slots[n]
            selected = n == i
            kind = 'bash' if phase == 'running' else 'free' if phase == 'closed' else 'start'
            if phase == 'running' and self.foreground[n]:
                kind = 'job'
            channel.set_text('%s %02d  %s' % (marker, n + 1, kind))
            if selected:
                channel.get_style_context().add_class('accent')
            else:
                channel.get_style_context().remove_class('accent')
            status_view.set_text('input' if state.accepts(n) else 'new' if marker == '!'
                                 else 'open' if phase == 'running' else '')
        if self.note:
            status = self.note
        elif state.finding:
            status = 'find'
        elif not state.exposed:
            action = 'resume' if state.slots[i] != 'closed' else 'start'
            status = 'click to %s bash' % action
        elif state.slots[i] == 'starting':
            status = 'starting bash'
        elif state.accepts(i):
            terminal = self.terminals[i]
            status = 'bash    %d × %d' % (terminal.get_column_count(), terminal.get_row_count())
        else:
            status = 'bash    click to type'
        if state.monitor and not state.finding:
            status += '    monitor on'
        self.status.set_text(status)
        self.meters.set_visible(not (self.narrow or self.note or state.finding))
        hint = 'enter / shift+enter    esc' if state.finding else 'ctrl+shift+?'
        self.hint.set_text(hint)
        self.hint.set_visible(not self.note and not (self.narrow and state.finding))

    def sync(self):
        state = self.state
        i = state.current
        if not state.finding:
            if self.find.get_text():
                self.find.set_text('')
                for terminal in self.terminals:
                    if terminal is not None:
                        terminal.search_set_regex(None, 0)
        self.find.set_visible(state.finding)
        if not state.launching:
            if self.query.get_text():
                self.query.set_text('')
            self.applications.clear()
        for n, terminal in enumerate(self.terminals):
            if terminal is None:
                continue
            terminal.set_input_enabled(state.accepts(n))
            self.panes[n].set_visible(n in state.panes)
            if n in state.panes:
                self.work.reorder_child(self.panes[n], state.panes.index(n))
                self.rules[n].box.set_visible(self.timeline and (self.telemetry or len(state.panes) > 1))
                self.rules[n].draw()
        self.layout()
        self.desk.set_visible_child_name('work' if state.exposed else 'paper')
        if state.exposed and not self.solo and not self.obscured:
            for index in state.panes:
                self.activity.seen(index)
        if self.timeline and self.telemetry and not self.compact:
            self.chart.draw()
        self.status_line()
        if state.launching:
            self.query.grab_focus()
        elif state.finding:
            self.find.grab_focus()
        elif state.accepts(i):
            self.terminals[i].grab_focus()
        elif not state.exposed:
            self.ground.grab_focus()

    def branch(self):
        folder = self.current_folder()
        if 'closed' not in self.state.slots:
            self.note = 'all three shells are in use'
        elif not folder:
            self.note = 'current directory unavailable'
        elif self.state.branch():
            self.note = ''
            self.open_shell(self.state.current, folder)
        self.sync()

    def open_shell(self, index, folder=None):
        terminal = Vte.Terminal()
        self.terminals[index] = terminal
        terminal.set_input_enabled(False)
        terminal.set_scrollback_lines(3000)
        terminal.set_scroll_on_output(False)
        terminal.set_scroll_on_keystroke(True)
        terminal.set_font(Pango.FontDescription.from_string('DejaVu Sans Mono %d' % self.zoom))
        terminal.set_cursor_shape(Vte.CursorShape.IBEAM)
        terminal.set_cursor_blink_mode(Vte.CursorBlinkMode.OFF)
        self.set_colors(terminal)
        pane = self.panes[index] = column(5)

        def ruler(width):
            return (INK[self.theme], rule(width, terminal.get_char_width(),
                                          self.state.accepts(index)))

        scale = self.rules[index] = Strip(9, ruler)
        pane.pack_start(scale.box, False, False, 0)
        pane.pack_start(terminal, True, True, 0)
        self.work.pack_start(pane, True, True, 0)

        def changed(*_):
            if not self.closed and self.terminals[index] is terminal:
                self.activity.changed(index, self.state.exposed and index in self.state.panes
                                      and not self.obscured and not self.solo)
                self.update_panel()

        terminal.connect('contents-changed', changed)
        terminal.connect('button-press-event', self.press, index)
        terminal.connect('child-exited', lambda widget, status: self.ended(index, widget))
        terminal.connect('char-size-changed', lambda *_: scale.draw())
        terminal.connect('char-size-changed', self.orient)
        terminal.connect('size-allocate', self.status_line)
        pane.show_all()

        def started(widget, pid, error, *_):
            if self.closed or self.terminals[index] is not terminal:
                return
            if error is not None or pid < 0:
                self.ended(index, terminal, 'bash failed to start    click to retry')
                return
            self.children[index] = pid
            self.state.started(index)
            self.sync()

        try:
            startup = str(STYLE.with_name('desktop.bash'))
            environment = ['TRINITY_SLOT=%02d' % (index + 1)]
            args = (Vte.PtyFlags.DEFAULT, folder or GLib.get_home_dir(),
                    ['/bin/bash', '--rcfile', startup, '-i'], environment, GLib.SpawnFlags.DEFAULT, None)
            try:
                terminal.spawn_async(*args, timeout=10000, cancellable=None, callback=started)
            except TypeError:
                # Older introspection bindings expose a child_setup_data position.
                terminal.spawn_async(*args, None, 10000, None, started, None)
        except (GLib.Error, TypeError, ValueError):
            self.ended(index, terminal, 'VTE could not open bash    click to retry')

    def ended(self, index, widget, error=''):
        if self.closed or self.terminals[index] is not widget:
            return
        if self.state.current == index:
            self.note = error
        self.state.ended(index)
        self.children[index] = None
        self.foreground[index] = None
        self.activity.seen(index)
        pane = self.panes[index]
        self.terminals[index] = self.panes[index] = self.rules[index] = None
        pane.destroy()
        if self.preview and self.state.idle() and not error:
            self.window.destroy()
            return
        self.sync()

    def query_changed(self, *_):
        if not self.state.finding:
            return
        self.note = ''
        self.terminals[self.state.current].search_set_regex(None, 0)
        self.status_line()

    def search(self, forward):
        terminal = self.terminals[self.state.current]
        query = self.find.get_text()
        if not query:
            return
        try:
            if terminal.search_get_regex() is None:
                pattern = Vte.Regex.new_for_search(re.escape(query), -1, PCRE2_MULTILINE)
                terminal.search_set_regex(pattern, 0)
                terminal.search_set_wrap_around(True)
            found = terminal.search_find_next() if forward else terminal.search_find_previous()
            self.note = '' if found else 'no match'
        except (GLib.Error, TypeError, ValueError):
            self.note = 'search unavailable'
        self.status_line()

    def shortcut(self, _window, event):
        state = self.state
        if not state.active:
            return False
        mods = event.state & Gtk.accelerator_get_default_mod_mask()
        shift = Gdk.ModifierType.SHIFT_MASK
        key = (Gdk.keyval_name(event.keyval) or '').lower()
        i = state.current
        if state.launching:
            return self.launcher_key(key, mods)
        if state.finding:
            if key == 'escape':
                self.note = ''
                state.finding = False
                self.sync()
                return True
            if key in ('return', 'kp_enter') and mods in (0, shift):
                self.search(bool(mods))
                return True
            return False
        if mods != (Gdk.ModifierType.CONTROL_MASK | shift):
            return False
        slots = {'1': 0, '2': 1, '3': 2, 'exclam': 0, 'at': 1, 'numbersign': 2}
        if key in slots:
            self.enter(slots[key])
        elif key == 'space':
            if state.exposed:
                self.note = ''
                state.park()
                self.sync()
            else:
                self.enter()
        elif key == 'p':
            self.toggle_launcher()
        elif key == 'g':
            self.toggle_instrument()
        elif key == 'i':
            self.timeline = not self.timeline
            self.note = ''
            self.refresh_dial()
            self.sync()
        elif key in ('tab', 'iso_left_tab'):
            target = self.activity.next(i)
            if target is not None:
                self.enter(target)
        elif key == 't':
            self.next_theme()
        elif key in ('question', 'slash'):
            self.note = '' if self.note else (
                'p launch  1-3 shell  s split  f find  t theme  i focus  g gauge'
                if self.narrow else
                'ctrl+shift   p launch   enter branch   s split   f find   t theme   i plain   g graph   m monitor')
            self.status_line()
        elif key == 'q':
            if state.idle():
                self.window.destroy()
            else:
                self.note = 'exit all shells first'
                self.status_line()
        elif not state.accepts(i):
            return False
        elif key in ('return', 'kp_enter'):
            self.branch()
        elif key == 's':
            self.note = ''
            if state.split():
                self.open_shell(state.current)
            self.sync()
        elif key == 'm':
            self.note = ''
            state.monitor = not state.monitor
            self.status_line()
        elif key == 'f':
            self.note = ''
            state.finding = True
            self.terminals[i].search_set_regex(None, 0)
            self.sync()
        elif key == 'c':
            if self.terminals[i].get_has_selection():
                self.terminals[i].copy_clipboard_format(Vte.Format.TEXT)
        elif key == 'v':
            self.terminals[i].paste_clipboard()
        elif key in ('plus', 'equal', 'minus', 'underscore', '0', 'parenright'):
            if key in ('0', 'parenright'):
                self.zoom = 11
            else:
                self.zoom = min(20, max(8, self.zoom + (1 if key in ('plus', 'equal') else -1)))
            for terminal in self.terminals:
                if terminal is not None:
                    terminal.set_font(Pango.FontDescription.from_string(
                        'DejaVu Sans Mono %d' % self.zoom))
            self.layout()
        else:
            return False
        return True

    def shutdown(self, *_):
        self.closed = True
        self.enable_panel(False)
        GLib.source_remove(self.clock)
        if self.appearance is not None:
            self.settings.disconnect(self.appearance)
        self.screen.disconnect(self.monitors)
        if self.monitor:
            self.monitor.disconnect(self.changed)


def run_preview(theme):
    """Use a foreground work area. Leave the user's actual wallpaper process alone."""
    app = Gtk.Application(application_id=APP_ID + '.Preview', flags=Gio.ApplicationFlags.NON_UNIQUE)

    def activate(application):
        surface = Surface(application, theme, preview=True)
        surface.engage(0)
    app.connect('activate', activate)
    return app.run(['desktop-terminal'])


def run(theme=None, stop=False, select=None, session=False, panel_off=False):
    app = Gtk.Application(application_id=APP_ID, flags=Gio.ApplicationFlags.HANDLES_COMMAND_LINE)
    surfaces = []

    def command(application, invocation):
        args = invocation.get_arguments()[1:]
        choice = args[0] if args else None
        if choice == 'stop':
            if surfaces:
                if not surfaces[0].state.idle():
                    return 1
                surfaces[0].window.destroy()
            return 0
        if choice == 'panel-off' and len(args) == 1:
            if surfaces:
                surfaces[0].enable_panel(False)
            return 0
        if len(args) > 1 or choice not in (None, 'session', '1', '2', '3') + THEMES:
            return 2
        first = not surfaces
        if first:
            name = Gtk.Settings.get_default().get_property('gtk-theme-name')
            palette = choice if choice in THEMES else desktop_theme(name)
            surfaces.append(Surface(application, palette))
        surface = surfaces[0]
        if not first and choice in THEMES:
            surface.paint(choice)
            return 0
        if choice == 'session':
            surface.enable_panel(True)
            if not first:
                return 0
        index = int(choice) - 1 if choice in ('1', '2', '3') else surface.state.current
        surface.engage(index, session=choice == 'session')
        return 0

    app.connect('command-line', command)
    args = ['desktop-terminal']
    if stop:
        args.append('stop')
    elif panel_off:
        args.append('panel-off')
    elif select:
        args.append(select)
    elif session:
        args.append('session')
    elif theme:
        args.append(theme)
    return app.run(args)
