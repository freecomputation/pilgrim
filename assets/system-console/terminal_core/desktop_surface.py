"""GTK 3 desktop surface. Only VTE talks to the interactive shell."""

import json
from pathlib import Path
import subprocess
import threading

import gi

gi.require_version('Gtk', '3.0')
gi.require_version('Gdk', '3.0')
gi.require_version('Vte', '2.91')
from gi.repository import Gdk, Gio, GLib, Gtk, Pango, Vte

from shell_workspace import CASES, MAX_BYTES, SLOTS, Sessions, Trace, request

STYLE = Path(__file__).with_name('surface.css')
APP_ID = 'org.freecomputation.Trinity.DesktopTerminal'


def check_style():
    style = Gtk.CssProvider()
    style.load_from_data(STYLE.read_bytes())
    return style


def styled(widget, name):
    widget.get_style_context().add_class(name)
    return widget


def button(title, action, name=None):
    item = Gtk.Button.new_with_label(title)
    item.connect('clicked', lambda _button: action())
    if name:
        styled(item, name)
    return item


def label(value, name=None, centered=False):
    item = Gtk.Label(label=value)
    item.set_xalign(0.5 if centered else 0)
    if name:
        styled(item, name)
    return item


def column(gap=12):
    return Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=gap)


def row(gap=8):
    return Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=gap)


def color(value):
    result = Gdk.RGBA()
    if not result.parse(value):
        raise ValueError('unknown color')
    return result


def read_trace(case, fault):
    # A separate fixed executable produces synthetic state. No shell string,
    # clipboard data, terminal scrollback or user-supplied executable is used.
    result = subprocess.run(request(case, fault), stdin=subprocess.DEVNULL,
                            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                            env={'PATH': '/usr/bin:/bin', 'LC_ALL': 'C.UTF-8'},
                            timeout=8, cwd='/', check=True)
    if len(result.stdout) > MAX_BYTES:
        raise ValueError('oversized report')
    return Trace(json.loads(result.stdout), case)


class Rehearsal:
    def __init__(self):
        self.box = styled(column(12), 'paper')
        self.box.set_size_request(296, -1)
        self.box.add(label('SYSTEM-CONSOLE    /    SIMULATION', 'kicker'))
        self.case = Gtk.ComboBoxText()
        for name in CASES:
            self.case.append_text(name)
        self.case.set_active(0)
        self.box.add(self.case)
        self.position = label('', 'kicker')
        self.box.add(self.position)
        self.progress = Gtk.ProgressBar()
        self.box.add(self.progress)
        self.detail = label('')
        self.detail.set_max_width_chars(31)
        self.detail.set_line_wrap(True)
        self.detail.set_line_wrap_mode(Pango.WrapMode.WORD_CHAR)
        self.detail.set_yalign(0)
        scroller = Gtk.ScrolledWindow()
        scroller.set_policy(Gtk.PolicyType.NEVER, Gtk.PolicyType.AUTOMATIC)
        scroller.add(self.detail)
        self.box.pack_start(scroller, True, True, 0)
        nav = row()
        self.prev = button('Back', lambda: self.step(-1))
        self.next = button('Step', lambda: self.step(1))
        self.block = button('Block', lambda: self.step(0))
        for widget in (self.prev, self.next, self.block):
            nav.pack_start(widget, True, True, 0)
        self.box.add(nav)
        self.cut = button('Disconnect security-guardian', self.toggle)
        self.box.add(self.cut)
        self.refresh = button('Restart rehearsal', self.load)
        self.box.add(self.refresh)
        self.case.connect('changed', lambda _widget: self.load())
        self.trace = self.base = None
        self.cut_at = None
        self.busy = False
        self.closed = False
        self.controls(False)

    def controls(self, ready):
        self.prev.set_sensitive(ready and self.trace.index > 0)
        forward = ready and self.trace.index + 1 < len(self.trace.steps)
        self.next.set_sensitive(forward)
        self.block.set_sensitive(forward)
        self.cut.set_sensitive(ready)
        self.case.set_sensitive(not self.busy)
        self.refresh.set_sensitive(not self.busy)

    def step(self, direction):
        if direction:
            self.trace.move(self.trace.index + direction)
        else:
            self.trace.next_block()
        self.render()

    def toggle(self):
        if self.cut_at is not None:
            self.base.move(self.trace.index)
            self.trace = self.base
            self.cut_at = None
            self.render()
        else:
            self.load(self.trace.index)

    def load(self, fault=None):
        if self.busy or self.closed:
            return
        case = self.case.get_active_text()
        self.busy = True
        self.controls(False)
        self.position.set_text('READING SIMULATION')
        self.progress.set_fraction(0)
        self.detail.set_text('')

        def worker():
            try:
                report = read_trace(case, fault)
            except (OSError, subprocess.SubprocessError, ValueError, RecursionError):
                report = None
            GLib.idle_add(self.complete, report, fault)

        threading.Thread(target=worker, daemon=True).start()

    def complete(self, report, fault):
        if self.closed:
            return False
        self.busy = False
        self.trace = report
        if not report:
            self.position.set_text('TRACE UNAVAILABLE')
            self.detail.set_text('Install the matching Trinity system-console to use this view. '
                                 'Bash works independently.')
            self.controls(False)
            return False
        if fault is None:
            self.base = report
        self.cut_at = fault
        report.move(fault or 0)
        self.render()
        return False

    def render(self):
        trace = self.trace
        i = trace.index
        block, text, choice, reasons, explanation = trace.steps[i]
        self.progress.set_fraction((i + 1) / len(trace.steps))
        self.position.set_text('STEP %02d / %02d' % (i + 1, len(trace.steps)))
        parts = [block, text, 'Optional work    ' + choice]
        if reasons:
            parts.append(', '.join(reasons))
        if explanation != '-':
            parts.append(explanation)
        parts.append('Original outcome    ' + self.base.outcome)
        if self.cut_at is not None:
            parts.extend(['Wire cut at step %d' % (self.cut_at + 1),
                          'Edited outcome    ' + trace.outcome])
        self.detail.set_text('\n\n'.join(parts))
        self.cut.set_label('Restore wire' if self.cut_at is not None
                           else 'Disconnect security-guardian')
        self.controls(True)

class Surface:
    def __init__(self, app):
        self.state = Sessions()
        self.terminals = [None] * SLOTS
        self.errors = [''] * SLOTS
        self.window = Gtk.ApplicationWindow(application=app)
        self.window.set_name('terminal-surface')
        self.window.set_title('desktop-terminal')
        self.window.set_decorated(False)
        self.window.set_focus_on_map(False)
        self.window.set_keep_below(True)
        self.window.set_skip_taskbar_hint(True)
        self.window.set_skip_pager_hint(True)
        self.window.connect('notify::is-active', self.focus)
        self.window.connect('key-press-event', self.shortcut)
        self.window.connect('delete-event', lambda *_: self.close())
        self.window.connect('destroy', self.shutdown)
        self.screen = self.window.get_screen()
        Gtk.StyleContext.add_provider_for_screen(
            self.screen, check_style(), Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)
        self.monitors = self.screen.connect('monitors-changed', self.fit)
        self.monitor = None
        self.changed = None
        self.fit()
        frame = column(0)
        self.window.add(frame)
        bar = styled(row(), 'rail')
        bar.pack_start(label('TRINITY   /   desktop-terminal', 'kicker'), True, True, 0)
        self.buttons = []
        for i in range(SLOTS):
            item = button('%02d' % (i + 1), lambda i=i: self.choose(i))
            item.set_tooltip_text('Shell %d   Ctrl+Shift+%d' % (i + 1, i + 1))
            bar.add(item)
            self.buttons.append(item)
        self.live = label('', 'state')
        bar.pack_start(self.live, True, True, 4)
        self.lab = button('Rehearse', self.rehearse)
        bar.add(self.lab)
        self.lock = button('Cover', self.park)
        bar.add(self.lock)
        bar.add(button('Hide', self.hide))
        bar.add(button('Close', self.close))
        frame.pack_start(bar, False, False, 0)
        desk = row(0)
        frame.pack_start(desk, True, True, 0)
        self.stack = Gtk.Stack()
        self.stack.set_transition_type(Gtk.StackTransitionType.NONE)
        desk.pack_start(self.stack, True, True, 0)
        self.case = Rehearsal()
        self.case.box.set_no_show_all(True)
        desk.pack_end(self.case.box, False, False, 0)
        cover = styled(column(14), 'cover')
        contents = column(13)
        contents.set_valign(Gtk.Align.CENTER)
        contents.set_halign(Gtk.Align.CENTER)
        contents.add(label('TRINITY GNU/LINUX    /    BASH', 'kicker', True))
        self.title = label('', 'title', True)
        contents.add(self.title)
        self.info = label('', centered=True)
        self.info.set_line_wrap(True)
        self.info.set_max_width_chars(45)
        contents.add(self.info)
        self.start = button('Start Bash', self.enter, 'primary')
        self.start.set_halign(Gtk.Align.CENTER)
        contents.add(self.start)
        cover.pack_start(contents, True, True, 0)
        self.stack.add_named(cover, 'cover')
        foot = styled(row(), 'foot')
        foot.pack_start(label('Ctrl+Shift+Space   Cover / resume      Ctrl+Shift+1–3   Shells',
                              'kicker'), True, True, 0)
        self.monitoring = Gtk.CheckButton.new_with_label('Show output when inactive')
        self.monitoring.connect('toggled', lambda _button: self.sync())
        foot.pack_end(self.monitoring, False, False, 0)
        frame.pack_end(foot, False, False, 0)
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
        self.window.move(work.x, work.y)
        self.window.resize(work.width, work.height)

    def focus(self, *_):
        self.state.focus(self.window.is_active())
        if hasattr(self, 'stack') and hasattr(self, 'monitoring'):
            self.sync()

    def sync(self):
        i = self.state.current
        phase = self.state.slots[i]
        typing = self.state.accepts(i)
        for n, item in enumerate(self.buttons):
            context = item.get_style_context()
            if n == i:
                context.add_class('selected')
            else:
                context.remove_class('selected')
            if self.terminals[n]:
                self.terminals[n].set_input_enabled(self.state.accepts(n))
        self.live.set_text('INPUT ON' if typing else 'INPUT OFF')
        if typing:
            self.live.get_style_context().add_class('active')
        else:
            self.live.get_style_context().remove_class('active')
        self.title.set_text('Shell %02d' % (i + 1))
        self.info.set_text(self.errors[i] or {
            'running': 'Bash is running. The prompt and its output are covered.',
            'starting': 'Starting Bash…',
            'closed': 'This workspace opens a local shell in your home folder.',
        }[phase])
        self.start.set_label('Start Bash' if phase == 'closed' else 'Resume Bash')
        self.start.set_sensitive(phase != 'starting')
        visible = typing or (self.monitoring.get_active() and phase == 'running'
                             and not self.state.active and self.state.visible)
        self.stack.set_visible_child_name(str(i) if visible else 'cover')
        self.lock.set_label('Cover' if typing else 'Enter')
        self.lock.set_sensitive(phase != 'starting')
        if typing:
            self.terminals[i].grab_focus()

    def park(self):
        if self.state.accepts(self.state.current):
            self.state.park()
            self.sync()
        else:
            self.enter()

    def choose(self, index):
        self.state.choose(index)
        self.sync()

    def enter(self):
        self.state.focus(self.window.is_active())
        if self.state.enter():
            self.open_shell(self.state.current)
        self.sync()

    def open_shell(self, index):
        terminal = Vte.Terminal()
        self.terminals[index] = terminal
        self.errors[index] = ''
        terminal.set_input_enabled(False)
        terminal.set_scrollback_lines(3000)
        terminal.set_scroll_on_output(False)
        terminal.set_scroll_on_keystroke(True)
        terminal.set_font(Pango.FontDescription.from_string('Monospace 11'))
        terminal.set_color_background(color('#081928'))
        terminal.set_color_foreground(color('#e6f1f2'))
        terminal.set_color_cursor(color('#f7cc84'))
        terminal.set_color_highlight(color('#31627a'))
        terminal.set_margin_start(16)
        terminal.set_margin_end(12)
        terminal.set_margin_top(14)
        terminal.set_margin_bottom(12)
        terminal.connect('child-exited', lambda widget, status: self.ended(index, widget))
        self.stack.add_named(terminal, str(index))
        terminal.show()

        def started(widget, pid, error, *_):
            if self.case.closed or self.terminals[index] is not terminal:
                return
            if error is not None or pid < 0:
                self.ended(index, terminal, 'Could not start Bash. Check the local session.')
                return
            self.state.started(index, True)
            self.sync()

        try:
            # Older introspection bindings expose an extra child_setup_data
            # position when child_setup is None. Argument errors precede spawn.
            args = (Vte.PtyFlags.DEFAULT, GLib.get_home_dir(), ['/bin/bash', '-i'],
                    None, GLib.SpawnFlags.DEFAULT, None)
            try:
                terminal.spawn_async(*args, timeout=10000, cancellable=None, callback=started)
            except TypeError:
                terminal.spawn_async(*args, None, 10000, None, started, None)
        except (GLib.Error, TypeError, ValueError):
            self.ended(index, terminal, 'Could not open the terminal. Check the VTE installation.')

    def ended(self, index, widget, error=''):
        if self.case.closed or self.terminals[index] is not widget:
            return
        self.terminals[index] = None
        self.errors[index] = error
        self.state.ended(index)
        widget.destroy()
        self.sync()

    def rehearse(self):
        if self.case.box.get_visible():
            self.case.box.hide()
            self.lab.set_label('Rehearse')
        else:
            self.case.box.set_no_show_all(False)
            self.case.box.show_all()
            self.case.box.set_no_show_all(True)
            self.lab.set_label('Hide steps')
            if self.case.trace is None:
                self.case.load()

    def shortcut(self, _window, event):
        wanted = Gdk.ModifierType.CONTROL_MASK | Gdk.ModifierType.SHIFT_MASK
        if event.state & Gtk.accelerator_get_default_mod_mask() != wanted:
            return False
        key = Gdk.keyval_name(event.keyval)
        slots = {'1': 0, '2': 1, '3': 2, 'exclam': 0, 'at': 1, 'numbersign': 2}
        if key == 'space':
            self.park()
        elif key in slots:
            self.choose(slots[key])
        elif key in ('C', 'c') and self.state.accepts(self.state.current):
            terminal = self.terminals[self.state.current]
            if terminal.get_has_selection():
                terminal.copy_clipboard_format(Vte.Format.TEXT)
        elif key in ('H', 'h'):
            self.hide()
        else:
            return False
        return True

    def hide(self):
        self.state.show(False)
        self.sync()
        self.window.hide()

    def reveal(self):
        self.state.show(True)
        self.sync()
        self.fit()
        self.window.show()
        self.window.deiconify()

    def close(self):
        if any(self.terminals):
            self.state.park()
            self.monitoring.set_active(False)
            self.sync()
            dialog = Gtk.MessageDialog(transient_for=self.window, modal=True,
                                       message_type=Gtk.MessageType.QUESTION,
                                       buttons=Gtk.ButtonsType.NONE,
                                       text='Close all desktop shells?')
            dialog.format_secondary_text('Closing the terminals can interrupt running work. '
                                         'Use Hide to keep the shells running.')
            dialog.add_button('Cancel', Gtk.ResponseType.CANCEL)
            dialog.add_button('Close shells', Gtk.ResponseType.OK)
            dialog.set_default_response(Gtk.ResponseType.CANCEL)
            confirmed = dialog.run() == Gtk.ResponseType.OK
            dialog.destroy()
            if not confirmed:
                return True
        self.window.destroy()
        return True

    def shutdown(self, *_):
        self.case.closed = True
        self.screen.disconnect(self.monitors)
        if self.monitor:
            self.monitor.disconnect(self.changed)


def run():
    app = Gtk.Application(application_id=APP_ID, flags=Gio.ApplicationFlags.FLAGS_NONE)
    windows = []

    def activate(application):
        if not windows:
            windows.append(Surface(application))
        else:
            windows[0].reveal()

    app.connect('activate', activate)
    return app.run(['desktop-terminal'])
