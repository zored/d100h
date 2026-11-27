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
log=$(new_experiment_log button-action-probe)
printf 'Лог: %s\n' "$log"
temp_dir=$(mktemp -d "${TMPDIR:-/tmp}/d100h-button.XXXXXX")
trap 'rm -f "$temp_dir/dialctl"; rmdir "$temp_dir"' EXIT
go build -o "$temp_dir/dialctl" ./cmd/dialctl 2>&1 | tee -a "$log"

processes=$(ps -ax -o comm=)
if printf '%s\n' "$processes" | grep -i 'ulanzi.*studio' >/dev/null; then
    printf '%s\n' 'Закрой Ulanzi Studio и запусти скрипт снова.' >&2
    exit 1
fi

cat <<'CHECKS'
[BTN-BASELINE] Верхняя левая кнопка до изменения.
[BTN-REMAPPED] Та же кнопка после временной смены назначения на Mute.
[BTN-RESTORED] Та же кнопка после восстановления исходного назначения.
На каждом этапе нажми верхнюю левую кнопку ровно один раз, только после строки «нажми».
Если на втором этапе звук выключится, верни его средствами macOS после теста.
Нижнюю кнопку Bluetooth не трогай. Перед стартом останови другие слушатели dialctl.
Нажми Enter, когда готов.
CHECKS
read -r

"$temp_dir/dialctl" -gatt -duration 25s probe-settings button-action 2>&1 | tee -a "$log"
printf '%s\n' 'Готово. Сообщи в чат, что прогон завершён.'
