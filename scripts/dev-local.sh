#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PGDATA="${PGDATA:-$ROOT_DIR/.pgdata}"
PGPORT="${PGPORT:-5440}"
PGRUN="${PGRUN:-/tmp/getnote-pg-$PGPORT}"
PGLOG="$PGDATA/postgres.log"
PGUSER_APP="${PGUSER_APP:-getnote}"
PGPASS_APP="${PGPASS_APP:-getnote}"
PGDB_APP="${PGDB_APP:-getnote}"
PGDB_TEST="${PGDB_TEST:-getnote_test}"
PORT="${PORT:-8081}"

# Locate PostgreSQL binaries (Debian/Ubuntu often keep initdb/pg_ctl outside PATH).
find_pg_bin() {
  if command -v pg_ctl >/dev/null 2>&1 && command -v initdb >/dev/null 2>&1; then
    dirname "$(command -v pg_ctl)"
    return 0
  fi
  local candidate
  for candidate in /usr/lib/postgresql/*/bin /usr/local/pgsql/bin; do
    if [ -x "$candidate/pg_ctl" ] && [ -x "$candidate/initdb" ]; then
      echo "$candidate"
      return 0
    fi
  done
  return 1
}

PG_BIN=""
if PG_BIN="$(find_pg_bin)"; then
  export PATH="$PG_BIN:$PATH"
fi

go_mod_flags() {
  if [ -f "$ROOT_DIR/backend/vendor/modules.txt" ]; then
    echo "-mod=vendor"
  fi
}

ensure_db() {
  if ! command -v psql >/dev/null 2>&1; then
    echo "Error: PostgreSQL client (psql) not found. Please install PostgreSQL." >&2
    exit 1
  fi

  if pg_isready -h 127.0.0.1 -p "$PGPORT" >/dev/null 2>&1; then
    echo "PostgreSQL is already running on 127.0.0.1:$PGPORT."
  else
    if ! command -v pg_ctl >/dev/null 2>&1 || ! command -v initdb >/dev/null 2>&1; then
      echo "Error: pg_ctl/initdb not found and PostgreSQL is not listening on 127.0.0.1:$PGPORT." >&2
      exit 1
    fi

    mkdir -p "$PGRUN"
    if [ ! -f "$PGDATA/PG_VERSION" ]; then
      echo "Initializing local PostgreSQL cluster in $PGDATA..."
      initdb -D "$PGDATA" --auth=trust --encoding=UTF8 --no-locale >/dev/null
    fi

    echo "Starting local PostgreSQL on 127.0.0.1:$PGPORT..."
    pg_ctl -D "$PGDATA" -l "$PGLOG" \
      -o "-h 127.0.0.1 -p $PGPORT -k $PGRUN" \
      start >/dev/null

    for _ in $(seq 1 30); do
      if pg_isready -h 127.0.0.1 -p "$PGPORT" >/dev/null 2>&1; then
        break
      fi
      sleep 0.2
    done
  fi

  local superuser="${PGUSER:-$(whoami)}"
  psql -h 127.0.0.1 -p "$PGPORT" -U "$superuser" -d postgres -v ON_ERROR_STOP=1 <<SQL >/dev/null
DO \$\$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '$PGUSER_APP') THEN
    CREATE ROLE $PGUSER_APP WITH LOGIN SUPERUSER PASSWORD '$PGPASS_APP';
  END IF;
END
\$\$;
SQL

  for db_name in "$PGDB_APP" "$PGDB_TEST"; do
    if ! psql -h 127.0.0.1 -p "$PGPORT" -U "$superuser" -d postgres -tAc \
      "SELECT 1 FROM pg_database WHERE datname = '$db_name'" | grep -q 1; then
      psql -h 127.0.0.1 -p "$PGPORT" -U "$superuser" -d postgres -v ON_ERROR_STOP=1 \
        -c "CREATE DATABASE $db_name OWNER $PGUSER_APP;" >/dev/null
    fi
  done

  echo "PostgreSQL ready: postgres://$PGUSER_APP:$PGPASS_APP@127.0.0.1:$PGPORT/$PGDB_APP?sslmode=disable"
}

stop_db() {
  if [ -f "$PGDATA/postmaster.pid" ] && command -v pg_ctl >/dev/null 2>&1; then
    echo "Stopping local PostgreSQL in $PGDATA..."
    pg_ctl -D "$PGDATA" stop -m fast >/dev/null || true
  else
    echo "No local PostgreSQL cluster running in $PGDATA."
  fi
}

ensure_web_deps() {
  if [ ! -d "$ROOT_DIR/web/node_modules" ]; then
    echo "Installing frontend dependencies..."
    if [ -f "$ROOT_DIR/web/package-lock.json" ]; then
      (cd "$ROOT_DIR/web" && npm ci --no-audit --no-fund)
    else
      (cd "$ROOT_DIR/web" && npm install --no-audit --no-fund)
    fi
  fi
}

run_tests() {
  ensure_db
  local mod_flag
  mod_flag="$(go_mod_flags)"
  local test_dsn="postgres://$PGUSER_APP:$PGPASS_APP@127.0.0.1:$PGPORT/$PGDB_TEST?sslmode=disable"

  echo "Running backend tests..."
  (
    cd "$ROOT_DIR/backend"
    TEST_DATABASE_URL="$test_dsn" go test $mod_flag ./...
  )

  ensure_web_deps
  echo "Running frontend tests..."
  (cd "$ROOT_DIR/web" && npm test)
}

run_up() {
  local static_mode=false
  if [ "${1:-}" = "--static" ]; then
    static_mode=true
  fi

  ensure_db
  ensure_web_deps

  local mod_flag
  mod_flag="$(go_mod_flags)"
  local app_dsn="postgres://$PGUSER_APP:$PGPASS_APP@127.0.0.1:$PGPORT/$PGDB_APP?sslmode=disable"

  if [ "$static_mode" = true ]; then
    echo "Building frontend static bundle..."
    (cd "$ROOT_DIR/web" && npm run build)
    echo "Starting GetNote single-server on http://localhost:$PORT ..."
    cd "$ROOT_DIR/backend"
    exec env \
      DATABASE_URL="$app_dsn" \
      PORT="$PORT" \
      APP_URL="http://localhost:$PORT" \
      COOKIE_SECURE="false" \
      STATIC_DIR="$ROOT_DIR/web/dist" \
      go run $mod_flag ./cmd/server
  fi

  local backend_pid=""
  cleanup() {
    if [ -n "$backend_pid" ] && kill -0 "$backend_pid" >/dev/null 2>&1; then
      kill "$backend_pid" >/dev/null 2>&1 || true
      wait "$backend_pid" >/dev/null 2>&1 || true
    fi
  }
  trap cleanup EXIT INT TERM

  echo "Starting Go backend on http://localhost:$PORT ..."
  (
    cd "$ROOT_DIR/backend"
    DATABASE_URL="$app_dsn" \
    PORT="$PORT" \
    APP_URL="http://localhost:$PORT" \
    COOKIE_SECURE="false" \
    go run $mod_flag ./cmd/server
  ) &
  backend_pid=$!

  echo "Starting Vite dev server on http://localhost:5174 ..."
  (cd "$ROOT_DIR/web" && npm run dev)
}

cmd="${1:-up}"
shift || true

case "$cmd" in
  db)   ensure_db ;;
  up)   run_up "$@" ;;
  test) run_tests ;;
  down) stop_db ;;
  *)
    echo "Usage: $0 {up [--static]|db|test|down}" >&2
    exit 1
    ;;
esac
