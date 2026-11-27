#!/usr/bin/env bash
set -euo pipefail

if [[ ${1:-} == --help || ${1:-} == -h ]]; then
    printf '%s\n' "Использование: $0"
    exit 0
fi
if (( $# != 0 )); then
    printf '%s\n' "Использование: $0" >&2
    exit 2
fi

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
source experiments/log-path.sh
log=$(new_experiment_log buzz-probe)
printf 'Лог: %s\n' "$log"
temp_dir=$(mktemp -d "${TMPDIR:-/tmp}/d100h-buzz.XXXXXX")
trap 'rm -f "$temp_dir/dialctl"; rmdir "$temp_dir"' EXIT
go build -o "$temp_dir/dialctl" ./cmd/dialctl 2>&1 | tee -a "$log"

processes=$(ps -ax -o comm=)
if printf '%s\n' "$processes" | grep -i 'ulanzi.*studio' >/dev/null; then
    printf '%s\n' 'Закрой Ulanzi Studio и запусти скрипт снова.' >&2
    exit 1
fi

cat <<'CHECKS'
[КОНТРОЛЬ] Поверни крутилку на один щелчок и отметь, чувствуются ли обычные детенты.
Затем держи корпус неподвижно: не крути и не нажимай.
В каждом раунде до трёх импульсов. Один раунд контрольный, без команды вибрации.
Перед каждым раундом нажми Enter, после него запомни число ощущений или отметь «пропустил».
CHECKS

round() {
    local label=$1
    shift
    printf '\n[%s] Нажми Enter, когда держишь диск неподвижно.\n' "$label"
    read -r
    printf '[%s] Запущен, держи диск неподвижно.\n' "$label"
    printf '[%s]\n' "$label" >> "$log"
    if ! "$temp_dir/dialctl" -gatt buzz-series "$@" >> "$log" 2>&1; then
        printf '[%s] Ошибка. Подробности: %s\n' "$label" "$log" >&2
        return 1
    fi
    printf '[%s] Завершён. Запомни, сколько импульсов почувствовал.\n' "$label"
}

round A 600 100
round B
round C 100 255
round D 600 255
round E 100 100

printf '\nПришли в чат результаты КОНТРОЛЬ и A–E.\n'
