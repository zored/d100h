new_experiment_log() (
    umask 077
    root=$(CDPATH= builtin cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." >/dev/null && builtin pwd -P) || return
    mkdir -p -- "$root/.experiment-logs" || return
    log="$root/.experiment-logs/$1.log"
    : > "$log" || return
    printf '%s\n' "$log"
)
