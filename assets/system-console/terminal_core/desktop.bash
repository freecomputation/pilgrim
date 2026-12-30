# SPDX-License-Identifier: AGPL-3.0-only
# Only the desktop PTY uses this file. Preserve aliases and shell functions.
if [[ -r "$HOME/.bashrc" ]]; then
    source "$HOME/.bashrc"
fi

# Use the matching desktop-hub when this is part of Trinity. Keep any user command.
if [[ ${BASH_SOURCE[0]} == /usr/lib/trinity/desktop-terminal/desktop.bash ]]; then
    _trinity_hub=/usr/bin/desktop-hub
else
    _trinity_hub=${BASH_SOURCE[0]%/*}/../desktop-hub
fi
if [[ -f $_trinity_hub && -x $_trinity_hub ]] && ! type desk &>/dev/null; then
    function desk {
        "$_trinity_hub" --task "$@"
    }
fi

if [[ ${TRINITY_PROMPT:-} != native ]]; then
    # Keep Readline's column accounting correct when an ANSI color changes.
    PS1='\[\e[90m\]╭─ \[\e[36m\]\u@\h\[\e[0m\]  \[\e[94m\]\w\[\e[0m\]  \[\e[90m\]\A\n╰─\[\e[32m\]❯\[\e[0m\] '
    PS2='\[\e[90m\]  ┊\[\e[0m\] '
    # One signature per first PTY. Read only local data, with no helper processes.
    if [[ ${TRINITY_SLOT:-} == 01 && -t 1 && ${TRINITY_BANNER:-} != off &&
          ${COLUMNS:-80} -ge 72 && ${LC_ALL:-${LC_CTYPE:-${LANG:-}}} == *[Uu][Tt][Ff]* ]]; then
        _trinity_kernel=linux
        if [[ -r /proc/sys/kernel/osrelease ]]; then
            IFS= read -r _trinity_kernel < /proc/sys/kernel/osrelease || _trinity_kernel=linux
        fi
        printf '\n\e[94m        ╱╲       \e[0m   \e[1;36mtrinity\e[0m   \e[90m/  freecomputation\e[0m\n'
        printf '\e[94m       ╱  ╲      \e[0m   \e[90mkernel   \e[0m%.36s\n' "$_trinity_kernel"
        printf '\e[94m      ╱____╲     \e[0m   \e[90mshell    \e[0mbash %d.%d\n' \
            "${BASH_VERSINFO[0]}" "${BASH_VERSINFO[1]}"
        printf '\e[36m     ╱╲\e[94m    \e[35m╱╲    \e[0m   \e[90mbranch   \e[0mctrl+shift+enter\n'
        printf '\e[36m    ╱  ╲\e[35m  ╱  ╲   \e[0m   \e[90msplit    \e[0mctrl+shift+s\n'
        printf '\e[36m   ╱____╲\e[35m╱____╲  \e[0m   \e[34m━━━\e[36m━━━\e[32m━━━\e[33m━━━\e[31m━━━\e[35m━━━\e[0m\n\n'
        unset _trinity_kernel
    fi
fi
