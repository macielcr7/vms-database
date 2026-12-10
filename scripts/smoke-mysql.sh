#!/usr/bin/env bash
set -euo pipefail

root_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root_dir"

random_hex() {
  od -An -N16 -tx1 /dev/urandom | tr -d '[:space:]'
}

# Every run owns its Compose project and volume. Existing stacks are untouched.
project="vmsdb-smoke-$(random_hex)"
env_file="$(mktemp)"
export MYSQL_ROOT_PASSWORD="$(random_hex)"
export MYSQL_DATABASE=vms_smoke
export MYSQL_USER=smoke_user
export MYSQL_PASSWORD="$(random_hex)"
export MYSQL_DSN="${MYSQL_USER}:${MYSQL_PASSWORD}@tcp(mysql:3306)/${MYSQL_DATABASE}?parseTime=true"
export MIGRATION_DATABASE_URL="mysql://${MYSQL_USER}:${MYSQL_PASSWORD}@tcp(mysql:3306)/${MYSQL_DATABASE}?multiStatements=true"
export VMS_DATABASE_MYSQL_HOST_PORT=0
export VMS_DATABASE_GRPC_HOST_PORT=0
export VMS_DATABASE_METRICS_HOST_PORT=0
export VMS_DATABASE_RUNTIME_ENV_FILE="$env_file"

compose() {
  docker compose --project-name "$project" --env-file "$env_file" -f "$root_dir/compose.yaml" "$@"
}

cleanup() {
  compose down --volumes --remove-orphans --rmi local >/dev/null 2>&1 || true
  rm -f "$env_file"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

echo "Starting disposable MySQL, migrations, and service ($project)"
compose up --detach --build

export VMS_DATABASE_SMOKE_GRPC_ADDR="$(compose port vms-database 50051)"
mysql_address="$(compose port mysql 3306)"
export VMS_DATABASE_SMOKE_MYSQL_DSN="${MYSQL_USER}:${MYSQL_PASSWORD}@tcp(${mysql_address})/${MYSQL_DATABASE}?parseTime=true"

echo "Checking a fresh schema and user provisioning"
GOWORK=off go test -tags=integration -count=1 -run '^TestSmoke_ProvisionUser$' ./cmd/vms-database

echo "Running MySQL and gRPC integration smoke tests"
GOWORK=off go test -count=1 -tags=integration ./internal/infra/api/grpc/smoke

echo "Checking opt-in development seeds and repeated execution"
export COMPOSE_PROJECT_NAME="$project"
seed_password="$(random_hex)"
printf '%s\n' "$seed_password" | bash ./scripts/seed-dev.sh
printf '%s\n' "$seed_password" | bash ./scripts/seed-dev.sh

seed_check="$(compose exec -T -e "MYSQL_PWD=$MYSQL_PASSWORD" mysql \
  mysql --host=127.0.0.1 --user="$MYSQL_USER" --database="$MYSQL_DATABASE" \
    --batch --skip-column-names --execute \
    "SELECT COUNT(*) = 2 AND SUM(u.email = 'operator@example.test' AND r.name = 'operator') = 1 AND SUM(u.email = 'viewer@example.test' AND r.name = 'viewer') = 1 FROM users AS u JOIN roles AS r ON r.id = u.role_id WHERE u.email IN ('operator@example.test', 'viewer@example.test')")"
if [[ "$seed_check" != 1 ]]; then
  echo "Development seed users or roles do not match the expected fixture" >&2
  exit 1
fi

echo "MySQL smoke tests passed"
