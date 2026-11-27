new_experiment_log() (
    umask 077
    root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd) || return
    mkdir -p -- "$root/.experiment-logs" || return
    log="$root/.experiment-logs/$1.log"
    : > "$log" || return
    printf '%s\n' "$log"
)
