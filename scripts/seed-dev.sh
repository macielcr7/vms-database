#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."

password=
if ! IFS= read -r password && [[ -z $password ]]; then
  echo 'Provide the temporary development password on standard input.' >&2
  exit 2
fi

printf '%s\n' "$password" |
  docker compose -f compose.yaml run --rm --no-deps -T vms-database create-user \
    --email operator@example.test --name 'Development Operator' --role operator
printf '%s\n' "$password" |
  docker compose -f compose.yaml run --rm --no-deps -T vms-database create-user \
    --email viewer@example.test --name 'Development Viewer' --role viewer
