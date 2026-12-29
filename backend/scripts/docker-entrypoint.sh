#!/bin/sh
set -eu

web_seed_directory="${KRATOS_WEB_SEED_DIRECTORY:-/opt/kratos/web}"
web_directory="${KRATOS_WEB_DIRECTORY:-/app/web}"
config_seed_directory="${KRATOS_CONFIG_SEED_DIRECTORY:-/opt/kratos/configs}"
config_directory="${KRATOS_CONFIG_DIRECTORY:-/app/configs}"

mkdir -p "${KRATOS_DATA_DIRECTORY:-/app/data}" "$web_directory"
if [ -d "$web_seed_directory" ]; then
  cp -R "$web_seed_directory"/. "$web_directory"/
fi

mkdir -p "$config_directory"
if [ -d "$config_seed_directory" ] && [ -w "$config_directory" ]; then
  # 已挂载的配置优先，避免 cp -n 在跳过已有文件时返回非零状态。
  for config_file in "$config_seed_directory"/*.yaml; do
    [ -f "$config_file" ] || continue
    target="$config_directory/${config_file##*/}"
    if [ ! -e "$target" ] && [ ! -L "$target" ]; then
      cp "$config_file" "$target"
    fi
  done
fi

exec "$@"
