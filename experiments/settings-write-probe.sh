#!/usr/bin/env bash
set -euo pipefail

if [[ ${1:-} == --help || ${1:-} == -h ]]; then
    printf '%s\n' "Использование: $0 [--led-only]"
    exit 0
fi
if (( $# > 1 )) || [[ -n ${1:-} && ${1:-} != --led-only ]]; then
    printf '%s\n' "Использование: $0 [--led-only]" >&2
    exit 2
fi

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
source experiments/log-path.sh
log=$(new_experiment_log settings-write-probe)
printf 'Лог: %s\n' "$log"
temp_dir=$(mktemp -d "${TMPDIR:-/tmp}/d100h-settings-write.XXXXXX")
trap 'rm -f "$temp_dir/dialctl"; rmdir "$temp_dir"' EXIT
go build -o "$temp_dir/dialctl" ./cmd/dialctl 2>&1 | tee -a "$log"

processes=$(ps -ax -o comm=)
if printf '%s\n' "$processes" | grep -i 'ulanzi.*studio' >/dev/null; then
    printf '%s\n' 'Закрой Ulanzi Studio и запусти скрипт снова.' >&2
    exit 1
fi

printf '%s\n' 'Не нажимай кнопки диска до конца прогона. Исходные значения считываются до записи и проверяются после восстановления.'
if [[ ${1:-} != --led-only ]]; then
    printf '%s\n' '[BTN-TABLE] Чтение назначений 00–0C.' | tee -a "$log"
    "$temp_dir/dialctl" -gatt probe-settings button-table 2>&1 | tee -a "$log"
    printf '%s\n' '[BTN-WRITE] Временно меняем и восстанавливаем назначение индекса 01. Кнопки не нажимай.' | tee -a "$log"
    "$temp_dir/dialctl" -gatt probe-settings button-write 2>&1 | tee -a "$log"
fi
printf '%s\n' '[LED-BRIGHT] Посмотри на верхний LED и нажми Enter. Затем 25 секунд наблюдай, изменились ли цвет или яркость.'
read -r
printf '%s\n' '[LED-BRIGHT] Временная яркость и проверка восстановления.' | tee -a "$log"
"$temp_dir/dialctl" -gatt -duration 25s probe-settings brightness 2>&1 | tee -a "$log"
printf '%s\n' 'Пришли в чат наблюдение LED-BRIGHT.'
