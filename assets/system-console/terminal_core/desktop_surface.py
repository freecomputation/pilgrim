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

from shell_workspace import Activity, INTERVAL, SAMPLES, SLOTS, THEMES, Readings, Sessions, desktop_theme, tick_marks

STYLE = Path(__file__).with_name('surface.css')
APP_ID = 'org.freecomputation.Trinity.DesktopTerminal'
PCRE2_MULTILINE = 0x00000400
PAPER = {'black': '#10161d', 'white': '#edf1f3', 'blue': '#0d1c30'}
INK = {'black': '#d2dce5', 'white': '#21313d', 'blue': '#d7e4ef'}
MUTED = {'black': '#9eb1be', 'white': '#475c6b', 'blue': '#a8bdd1'}
ACCENT = {'black': '#88bcdb', 'white': '#1b6088', 'blue': '#91c9ee'}
MINT = {'black': '#87d2b8', 'white': '#22654c', 'blue': '#83d9c5'}
AMBER = {'black': '#e2bd8e', 'white': '#854d19', 'blue': '#ebc493'}
SELECT = {'black': '#233e52', 'white': '#c4dce9', 'blue': '#204464'}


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


def mark():
    # freecomputation.org/mark.svg, constructed on its original 48-unit grid.
    return ('<g transform="translate(96 96) scale(4)" fill="none" stroke-width=".25">'
            '<circle r="21"/><ellipse rx="9" ry="21" transform="rotate(40)"/>'
            '<ellipse rx="9" ry="21" transform="rotate(-40)"/>'
            '<path d="M-24 0h6M18 0h6M0 -24v6M0 18v6"/>'
            '<circle r="1.5"/></g>')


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

        self.frame = column(12)
        self.window.add(self.frame)
        top = self.top = row(20)
        top.pack_start(label('freecomputation', 'accent'), False, False, 0)
        system = os.uname()
        self.identity = label('trinity    %s    %s' % (system.machine, system.release),
                              'dim', flexible=True)
        top.pack_start(self.identity, True, True, 0)
        self.meters = label()
        top.pack_end(self.meters, False, False, 0)
        self.frame.pack_start(top, False, False, 0)
        self.desk = Gtk.Stack()
        self.desk.set_transition_type(Gtk.StackTransitionType.NONE)
        self.desk.set_homogeneous(False)
        self.center = row(18)
        self.frame.pack_start(self.center, True, True, 0)
        self.center.pack_start(self.desk, True, True, 0)
        self.instrument = field_label(column(8), 'instrument')
        self.center.pack_end(self.instrument, False, False, 0)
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
        self.instrument.pack_start(label('sessions', 'dim'), False, False, 8)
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
        paper = column()
        self.idle.add(paper)
        self.scale = Strip(9, lambda w: (INK[self.theme], rule(w, 0, False)))
        paper.pack_start(self.scale.box, False, False, 0)
        self.seal = Gtk.Image()
        self.seal.set_opacity(0.36)
        paper.pack_start(self.seal, True, True, 0)
        self.chart = Strip(64, lambda w: (INK[self.theme], plot(
            w, self.readings.history, self.activity.history, self.state.current, self.theme)))
        self.frame.pack_start(self.chart.box, False, False, 0)
        self.desk.add_named(self.idle, 'paper')
        self.work = row(24)
        self.work.set_homogeneous(True)
        self.desk.add_named(self.work, 'work')

        foot = self.footer = row(18)
        self.slots = []
        for i in range(SLOTS):
            item = label()
            self.slots.append(item)
            foot.pack_start(item, False, False, 0)
        self.status = label('', 'dim', flexible=True)
        foot.pack_start(self.status, True, True, 0)
        self.hint = label('', 'dim')
        foot.pack_end(self.hint, False, False, 0)
        self.find = Gtk.Entry()
        self.find.set_no_show_all(True)
        self.find.set_has_frame(False)
        self.find.set_max_length(128)
        self.find.set_width_chars(8)
        self.find.set_placeholder_text('find in scrollback')
        self.find.connect('changed', self.query_changed)
        foot.pack_start(self.find, True, True, 0)
        self.frame.pack_end(foot, False, False, 0)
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

    def channel_press(self, widget, event, index):
        if event.button == 1 and self.state.accepts(index):
            self.terminals[index].grab_focus()
            return True
        return self.press(widget, event, index)

    def refresh_dial(self):
        if not self.details or not self.timeline:
            return
        self.local_time.set_text(time.strftime('%H:%M'))
        self.date.set_text(time.strftime('%a  %d %b').lower())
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

    def layout(self):
        self.details = self.available_width >= 1000 and self.available_height >= 680
        show = self.details and self.timeline
        self.instrument.set_visible(show)
        self.meters.set_visible(not show)
        self.top.set_visible(self.timeline)
        self.footer.set_visible(self.timeline or self.state.finding or not self.state.exposed)
        self.work_width = self.available_width - (260 if show else 0)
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
            # An explicit activation may request focus. Login never covers restored apps.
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
        self.narrow = work.width < 850
        margin = 12 if self.narrow else 24
        self.frame.set_margin_start(margin)
        self.frame.set_margin_end(margin)
        self.frame.set_margin_top(margin // 2)
        self.frame.set_margin_bottom(margin // 2)
        self.frame.set_spacing(8 if self.narrow else 12)
        self.available_width = work.width - margin * 2
        self.available_height = work.height
        self.layout()
        self.compact = work.height < 440
        self.window.move(work.x, work.y)
        self.window.resize(work.width, work.height)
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
        self.activity.sample(reset)
        self.refresh_dial()
        if self.timeline and not self.compact:
            self.chart.draw()
        self.status_line()
        return True

    def visibility(self, _window, event):
        was_obscured = self.obscured
        self.obscured = event.state == Gdk.VisibilityState.FULLY_OBSCURED
        if was_obscured and not self.obscured:
            self.sample()
        return False

    def paint(self, theme):
        context = self.window.get_style_context()
        context.remove_class(self.theme)
        self.theme = theme
        context.add_class(theme)
        try:
            self.seal.set_from_pixbuf(vector(192, 192, INK[theme], mark()))
        except GLib.Error:
            self.seal.clear()
        self.scale.draw()
        self.chart.draw()
        self.refresh_dial()
        for i, terminal in enumerate(self.terminals):
            if terminal is not None:
                self.set_colors(terminal)
                self.rules[i].draw()

    def set_colors(self, terminal):
        # Preserve the distinction between ANSI colors on either polarity.
        if self.theme == 'white':
            palette = ('#17242c #913c43 #25654c #805114 #1b6088 #754f7c #166466 #b1bfc6 '
                       '#556b78 #a83842 #24644c #7c521e #235c7e #714778 #1d6567 #edf1f3')
        else:
            palette = ('#10161d #de9698 #94cbb2 #d6bb91 %s #bbaacf #8cc7c6 #c1d0db '
                       '#8598a6 #edb2b0 #acd6c0 #e2cba5 #acd3eb #d2bee2 #b8dcda #d9e3eb'
                       % ACCENT[self.theme])
        ink, paper = color(INK[self.theme]), color(PAPER[self.theme])
        terminal.set_colors(ink, paper, [color(value) for value in palette.split()])
        terminal.set_color_cursor(color(ACCENT[self.theme]))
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
        self.seal.set_visible(not self.compact and not (self.timeline and self.details))
        self.chart.box.set_visible(self.timeline and not self.compact)
        self.identity.set_visible(not self.narrow)
        self.footer.set_visible(self.timeline or state.finding or not state.exposed or bool(self.note))
        for n, item in enumerate(self.slots):
            marker = '>' if n == i else '+' if state.slots[n] != 'closed' else ' '
            if self.activity.unseen & (1 << n):
                marker = '!'
            item.set_text('%s%02d' % (marker, n + 1))
            item.set_opacity(1 if n == i else 0.8)
            item.set_visible(not (self.details and self.timeline))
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
        if state.finding:
            hint = 'enter / shift+enter    esc'
        elif self.narrow:
            hint = 'ctrl+shift+?'
        elif state.exposed:
            hint = 'ctrl+shift    enter branch    i focus    ? keys'
        else:
            hint = 'cpu / 2 s     ctrl+shift    t palette    ? keys'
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
        for n, terminal in enumerate(self.terminals):
            if terminal is None:
                continue
            terminal.set_input_enabled(state.accepts(n))
            self.panes[n].set_visible(n in state.panes)
            if n in state.panes:
                self.work.reorder_child(self.panes[n], state.panes.index(n))
                self.rules[n].box.set_visible(self.timeline)
                self.rules[n].draw()
        self.layout()
        self.desk.set_visible_child_name('work' if state.exposed else 'paper')
        if state.exposed:
            for index in state.panes:
                self.activity.seen(index)
        if self.timeline and not self.compact:
            self.chart.draw()
        self.status_line()
        if state.finding:
            self.find.grab_focus()
        elif state.accepts(i):
            self.terminals[i].grab_focus()
        elif not state.exposed:
            self.idle.grab_focus()

    def branch(self):
        # Ask the kernel for the current Bash directory, never parse a prompt.
        pid = self.children[self.state.current]
        if not pid or 'closed' not in self.state.slots:
            self.note = 'all three shells are in use'
        else:
            try:
                folder = os.readlink('/proc/%d/cwd' % pid)
                if not os.path.isabs(folder) or not os.path.isdir(folder):
                    raise ValueError()
            except (OSError, ValueError):
                self.note = 'current directory unavailable'
            else:
                if self.state.branch():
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
                                      and not self.obscured)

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
            self.paint(THEMES[(THEMES.index(self.theme) + 1) % len(THEMES)])
        elif key in ('question', 'slash'):
            self.note = '' if self.note else (
                '1-3 shell   s split   f find   t theme   m monitor   space cover'
                if self.narrow else
                'ctrl+shift   1-3 shell   enter branch   s split   f find   c/v copy/paste   +/-/0 zoom'
                '   t theme   i focus   tab new   m monitor')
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
        else:
            return False
        return True

    def shutdown(self, *_):
        self.closed = True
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


def run(theme=None, stop=False, select=None, session=False):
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
        if not first and choice == 'session':
            return 0
        index = int(choice) - 1 if choice in ('1', '2', '3') else surface.state.current
        surface.engage(index, session=choice == 'session')
        return 0

    app.connect('command-line', command)
    args = ['desktop-terminal']
    if stop:
        args.append('stop')
    elif select:
        args.append(select)
    elif session:
        args.append('session')
    elif theme:
        args.append(theme)
    return app.run(args)
