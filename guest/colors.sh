# Color directory entries by target type, including links in the guest home.
if [ -z "${NO_COLOR:-}" ] && [ "$(tput colors 2>/dev/null || printf 0)" -gt 0 ]; then
    export LS_COLORS="${LS_COLORS:-di=01;36:ln=target:or=01;31:ex=01;32:*.pdf=35:*.jpg=35}"
    alias ls='ls --color=auto'
fi

# Color the public text files only when they are displayed directly in a terminal.
cat() {
    if [ "$#" -eq 1 ] && [ -t 1 ] && [ -z "${NO_COLOR:-}" ] &&
       [ "$(tput colors 2>/dev/null || printf 0)" -gt 0 ]; then
        case "$(readlink -f -- "$1" 2>/dev/null)" in
            /portfolio/about.txt|/portfolio/technology.txt|/portfolio/contact.txt|/portfolio/projects/README.txt)
                command awk -f /usr/local/share/portfolio/highlight.awk -- "$1"
                return $?
                ;;
        esac
    fi
    command cat "$@"
}
