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
    # Use terminal palette indexes so existing prompts change with the live theme.
    PS1='\[\e[90m\]\D{%H:%M:%S}\[\e[0m\]  \[\e[36m\]\u@\h\[\e[0m\]  \[\e[34m\]\w\[\e[0m\]  \[\e[32m\]›\[\e[0m\] '
    PS2='          > '
    # The first PTY gets one short signature. No external processes on startup.
    if [[ ${TRINITY_SLOT:-} == 01 && -t 1 && ${TRINITY_BANNER:-} != off &&
          ${COLUMNS:-80} -ge 76 && ${LC_ALL:-${LC_CTYPE:-${LANG:-}}} == *[Uu][Tt][Ff]* ]]; then
        printf '\n\e[94m  ▀▀█▀▀ █▀▀▄ ▀█▀ █▄  █ ▀█▀ ▀▀█▀▀ █   █\e[0m    \e[90mshell  \e[0mbash %d.%d\n' \
            "${BASH_VERSINFO[0]}" "${BASH_VERSINFO[1]}"
        printf '\e[34m    █   █▄▄▀  █  █ ▀▄█  █    █    ▀▄▀ \e[0m    \e[90mbranch \e[0mctrl+shift+enter\n'
        printf '\e[36m    ▀   ▀  ▀ ▀▀▀ ▀   ▀ ▀▀▀   ▀     ▀  \e[0m    \e[90mkeys   \e[0mctrl+shift+?\n\n'
    fi
fi
