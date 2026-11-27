#!/usr/bin/env bash
set -euo pipefail

if [[ ${1:-} == --help || ${1:-} == -h ]]; then
    printf '%s\n' "Использование: $0 [длительность, по умолчанию 2m]"
    exit 0
fi
if (( $# > 1 )); then
    printf '%s\n' "Использование: $0 [длительность, по умолчанию 2m]" >&2
    exit 2
fi

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
source experiments/log-path.sh
log=$(new_experiment_log haptic-sweep)
printf 'Лог: %s\n' "$log"
temp_dir=$(mktemp -d "${TMPDIR:-/tmp}/d100h-haptic.XXXXXX")
trap 'rm -f "$temp_dir/dialctl"; rmdir "$temp_dir"' EXIT
go build -o "$temp_dir/dialctl" ./cmd/dialctl 2>&1 | tee -a "$log"

processes=$(ps -ax -o comm=)
if printf '%s\n' "$processes" | grep -i 'ulanzi.*studio' >/dev/null; then
    printf '%s\n' 'Закрой Ulanzi Studio и запусти скрипт снова.' >&2
    exit 1
fi

cat <<'CHECKS'
Проверка «Направление»: вправо — сильнее, влево — слабее.
Проверки «Сила 64» и «Сила 255»: сравни ощущения.
Крути по одному шагу и жди подтверждения на экране. Пиши в чат название проверки и результат.
Проверка «Восстановление»: нажми саму крутилку или Ctrl+C, чтобы закончить раньше.
Нижнюю кнопку Bluetooth не нажимай.
CHECKS

"$temp_dir/dialctl" -gatt -duration "${1:-2m}" haptic-sweep 2>&1 | tee -a "$log"
printf '%s\n' 'Проверка «Восстановление» завершена. Пришли в чат ощущения на 64 и 255.'
