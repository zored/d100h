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
log=$(new_experiment_log settings-probe)
printf 'Лог: %s\n' "$log"
temp_dir=$(mktemp -d "${TMPDIR:-/tmp}/d100h-settings.XXXXXX")
trap 'rm -f "$temp_dir/dialctl"; rmdir "$temp_dir"' EXIT
go build -o "$temp_dir/dialctl" ./cmd/dialctl 2>&1 | tee -a "$log"

processes=$(ps -ax -o comm=)
if printf '%s\n' "$processes" | grep -i 'ulanzi.*studio' >/dev/null; then
    printf '%s\n' 'Закрой Ulanzi Studio и запусти скрипт снова.' >&2
    exit 1
fi

cat <<'CHECKS'
Настройки не меняются. Нижний Bluetooth-переключатель не нажимай.
[LED-1] Верхняя лампочка без keep-alive: посмотри в покое, затем поверни на щелчок.
Запомни цвет, мигание и изменилась ли громкость Mac. После наблюдения нажми Enter.
CHECKS
read -r

printf '%s\n' '[LED-GET] Цветовые режимы и яркость: чтение без keep-alive и с ним.' \
    '[HOOKS] Текущий режим: чтение без keep-alive и с ним.' \
    '[BT-GET] Чтение назначений нескольких кнопок, без смены слота.'
"$temp_dir/dialctl" -gatt probe-settings 2>&1 | tee -a "$log"

printf '%s\n' '[LED-2] Верхняя лампочка с keep-alive. Нажми Enter, когда диск будет под рукой.'
read -r
printf '%s\n' 'Следующие 25 секунд: смотри на лампочку, поверни на щелчок и нажми крутилку.'
"$temp_dir/dialctl" -gatt -duration 25s listen 2>&1 | tee -a "$log"

printf '%s\n' 'Пришли в чат наблюдения LED-1 и LED-2.'
