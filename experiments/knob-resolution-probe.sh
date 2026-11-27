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
log=$(new_experiment_log knob-resolution-probe)
printf 'Лог: %s\n' "$log"
temp_dir=$(mktemp -d "${TMPDIR:-/tmp}/d100h-resolution.XXXXXX")
trap 'rm -f "$temp_dir/dialctl"; rmdir "$temp_dir"' EXIT
go build -o "$temp_dir/dialctl" ./cmd/dialctl 2>&1 | tee -a "$log"

processes=$(ps -ax -o comm=)
if printf '%s\n' "$processes" | grep -i 'ulanzi.*studio' >/dev/null; then
    printf '%s\n' 'Закрой Ulanzi Studio и запусти скрипт снова.' >&2
    exit 1
fi

printf '%s\n' '[WHEEL-READ] Чтение WheelEnable и WheelLevel; настройки не меняются.' | tee -a "$log"
"$temp_dir/dialctl" -gatt send 01013401 2>&1 | tee -a "$log"
"$temp_dir/dialctl" -gatt send 01064201 2>&1 | tee -a "$log"

phase() {
    local label=$1
    local instructions=$2
    printf '\n[%s] %s\n' "$label" "$instructions"
    printf '%s\n' 'Enter открывает окно на 15 секунд. Начинай после строки "listening".'
    read -r
    printf '[%s]\n' "$label" | tee -a "$log"
    "$temp_dir/dialctl" -gatt -duration 15s listen 2>&1 | tee -a "$log"
}

printf '%s\n' 'Не нажимай крутилку или переключатель Bluetooth.'
phase SUBSTEP 'Медленно качни крутилку туда-сюда в пределах одного щелчка, не переходя к соседнему.'
phase STEP 'Медленно поверни ровно на три щелчка вправо и три влево.'

printf '%s\n' 'Готово. Напиши, удалось ли двигать крутилку в SUBSTEP без щелчка.'
