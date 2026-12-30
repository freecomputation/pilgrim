"""A MATE desktop window. Only VTE connects the keyboard to Bash."""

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

from shell_workspace import INTERVAL, SAMPLES, SLOTS, THEMES, Readings, Sessions, tick_marks

STYLE = Path(__file__).with_name('surface.css')
APP_ID = 'org.freecomputation.Trinity.DesktopTerminal'
PCRE2_MULTILINE = 0x00000400
PAPER = {'black': '#000000', 'white': '#ffffff', 'blue': '#002060'}
INK = {'black': '#ffffff', 'white': '#000000', 'blue': '#ffffff'}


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


def plot(width, values):
    # One sample every two seconds. Do not draw across missing evidence.
    segments = []
    action = 'M'
    step = (width - 1) / (SAMPLES - 1)
    for age, value in enumerate(reversed(values)):
        if value is None:
            action = 'M'
            continue
        x = width - 1 - round(age * step)
        y = 1 + round((100 - value) * 0.54)
        segments.append('%s%d %dh0.01' % (action, x, y))
        action = 'L'
    scale = ''.join('M%d 55v%d' % (round((width - 1) * n / 12), 6 if n % 3 == 0 else 3)
                    for n in range(13))
    line = '<path stroke-linecap="round" d="%s"/>' % ''.join(segments) if segments else ''
    return ('<g transform="translate(.5 .5)"><path opacity=".30" d="M0 55H%d%s"/>%s</g>'
            % (width, scale, line))


def vector(width, height, ink, shapes):
    # Only bounded geometry and internal colors enter the SVG. No shell text.
    svg = ('<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" '
           'stroke="%s" fill="none">%s</svg>' % (width, height, ink, shapes))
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
    def __init__(self, app, theme='black'):
        self.state = Sessions()
        self.theme = theme
        self.zoom = 11
        self.closed = False
        self.terminals = [None] * SLOTS
        self.panes = [None] * SLOTS
        self.rules = [None] * SLOTS
        self.readings = Readings()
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
        self.window.set_type_hint(Gdk.WindowTypeHint.DESKTOP)
        self.window.set_decorated(False)
        self.window.set_deletable(False)
        self.window.set_focus_on_map(False)
        self.window.set_accept_focus(True)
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
        top = row(20)
        top.pack_start(label('freecomputation', 'strong'), False, False, 0)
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
        self.frame.pack_start(self.desk, True, True, 0)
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
        self.chart = Strip(64, lambda w: (INK[self.theme], plot(w, self.readings.history)))
        paper.pack_end(self.chart.box, False, False, 0)
        self.desk.add_named(self.idle, 'paper')
        self.work = row(24)
        self.work.set_homogeneous(True)
        self.desk.add_named(self.work, 'work')

        foot = row(18)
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
        self.fit()
        self.paint(theme)
        self.sample()
        self.clock = GLib.timeout_add_seconds(INTERVAL, self.sample)
        self.window.show_all()
        self.sync()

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
        self.work_width = work.width - margin * 2
        self.orient()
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
        if self.last_sample is not None:
            elapsed = now - self.last_sample
            if elapsed < INTERVAL * 0.75:
                return True
            if elapsed > INTERVAL * 1.5:
                self.readings = Readings()
        if self.last_sample is None or now >= self.next_battery:
            self.battery = (read('/sys/class/power_supply/BAT0/capacity', 8)
                            or read('/sys/class/power_supply/BAT1/capacity', 8))
            self.next_battery = now + 30
        self.last_sample = now
        stat = read('/proc/stat', 512).split('\n', 1)[0]
        self.readings.sample(stat, read('/proc/meminfo', 4096), self.battery)
        self.meters.set_text(self.readings.summary(self.narrow))
        if not self.state.exposed:
            self.chart.draw()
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
        for i, terminal in enumerate(self.terminals):
            if terminal is not None:
                self.set_colors(terminal)
                self.rules[i].draw()

    def set_colors(self, terminal):
        # Preserve the distinction between ANSI colors on either polarity.
        if self.theme == 'white':
            palette = ('#151515 #a31b27 #086330 #774d00 #003aaa #732481 #00616b #bbbbbb '
                       '#555555 #c02026 #00733c #855a00 #134dbc #862992 #006b79 #ffffff')
        else:
            palette = ('#101010 #ff7777 #82d997 #f2cc75 #85b6ff #d9a1ef #70d8e3 #d4d4d4 '
                       '#909090 #ff9e9e #a3f5ad #fce399 #a0cbff #edb4ff #9cf4ff #ffffff')
        ink, paper = color(INK[self.theme]), color(PAPER[self.theme])
        terminal.set_colors(ink, paper, [color(value) for value in palette.split()])
        terminal.set_color_cursor(ink)
        terminal.set_color_cursor_foreground(paper)
        terminal.set_color_highlight(ink)
        terminal.set_color_highlight_foreground(paper)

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
        self.seal.set_visible(not self.compact)
        self.identity.set_visible(not self.narrow)
        for n, item in enumerate(self.slots):
            marker = '>' if n == i else '+' if state.slots[n] != 'closed' else ' '
            item.set_text('%s%02d' % (marker, n + 1))
            item.set_opacity(1 if n == i else 0.68)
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
            status = 'read only    click to type'
        if state.monitor and not state.finding:
            status += '    monitor on'
        self.status.set_text(status)
        if state.finding:
            hint = 'enter / shift+enter    esc'
        elif self.narrow:
            hint = 'ctrl+shift+?'
        elif state.exposed:
            hint = 'ctrl+shift    s split    f find    ? keys'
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
                self.rules[n].draw()
        self.orient()
        self.desk.set_visible_child_name('work' if state.exposed else 'paper')
        if not state.exposed:
            self.chart.draw()
        self.status_line()
        if state.finding:
            self.find.grab_focus()
        elif state.accepts(i):
            self.terminals[i].grab_focus()
        elif not state.exposed:
            self.idle.grab_focus()

    def open_shell(self, index):
        terminal = Vte.Terminal()
        self.terminals[index] = terminal
        terminal.set_input_enabled(False)
        terminal.set_scrollback_lines(3000)
        terminal.set_scroll_on_output(False)
        terminal.set_scroll_on_keystroke(True)
        terminal.set_font(Pango.FontDescription.from_string('DejaVu Sans Mono %d' % self.zoom))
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
            self.state.started(index)
            self.sync()

        try:
            args = (Vte.PtyFlags.DEFAULT, GLib.get_home_dir(), ['/bin/bash', '-i'],
                    None, GLib.SpawnFlags.DEFAULT, None)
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
        pane = self.panes[index]
        self.terminals[index] = self.panes[index] = self.rules[index] = None
        pane.destroy()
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
        elif key == 't':
            self.paint(THEMES[(THEMES.index(self.theme) + 1) % len(THEMES)])
        elif key in ('question', 'slash'):
            self.note = '' if self.note else (
                '1-3 shell   s split   f find   t theme   m monitor   space cover'
                if self.narrow else
                'ctrl+shift    1-3 shell    s split    f find    c/v copy/paste    +/-/0 zoom'
                '    t theme    m monitor    space cover    ? keys')
            self.status_line()
        elif key == 'q':
            if state.idle():
                self.window.destroy()
            else:
                self.note = 'exit all shells first'
                self.status_line()
        elif not state.accepts(i):
            return False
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
        self.screen.disconnect(self.monitors)
        if self.monitor:
            self.monitor.disconnect(self.changed)


def run(theme=None, stop=False):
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
        if choice is not None and choice not in THEMES:
            return 2
        if not surfaces:
            surfaces.append(Surface(application, choice or 'black'))
        else:
            surface = surfaces[0]
            if choice:
                surface.paint(choice)
            surface.fit()
        return 0

    app.connect('command-line', command)
    args = ['desktop-terminal']
    if stop:
        args.append('stop')
    elif theme:
        args.append(theme)
    return app.run(args)
