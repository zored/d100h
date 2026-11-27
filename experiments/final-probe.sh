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
log=$(new_experiment_log final-probe)
printf 'Лог: %s\n' "$log"
temp_dir=$(mktemp -d "${TMPDIR:-/tmp}/d100h-final.XXXXXX")
trap 'rm -f "$temp_dir/dialctl"; rmdir "$temp_dir"' EXIT
go build -o "$temp_dir/dialctl" ./cmd/dialctl 2>&1 | tee -a "$log"

processes=$(ps -ax -o comm=)
if printf '%s\n' "$processes" | grep -i 'ulanzi.*studio' >/dev/null; then
    printf '%s\n' 'Закрой Ulanzi Studio и запусти скрипт снова.' >&2
    exit 1
fi

cat <<'CHECKS'
[MODE-BASELINE] Громкость без keep-alive.
[MODE-ACTIVE] Повороты с GATT keep-alive: меняется ли громкость?
[KNOB-HOLD] Во время MODE-ACTIVE нажми саму крутилку на 2 секунды, затем отпусти.
[MODE-RESTORED] Громкость после отключения keep-alive.
[RECONNECT] Новая GATT-сессия без перепаривания.
Действуй по подсказкам на экране. Нижнюю кнопку Bluetooth не трогай.
Останови другие слушатели dialctl и нажми Enter.
CHECKS
read -r

"$temp_dir/dialctl" -gatt -duration 25s probe-mode 2>&1 | tee -a "$log"
printf '%s\n' '[RECONNECT] Чтение батареи по новому GATT-соединению.' | tee -a "$log"
"$temp_dir/dialctl" -gatt send 01010201 2>&1 | tee -a "$log"

printf '%s\n' 'Готово. Пришли наблюдения по громкости и удержанию; лог прочитаю из .experiment-logs/final-probe.log.'
