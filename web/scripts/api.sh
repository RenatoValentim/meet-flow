#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
env_file=${MEET_FLOW_ENV_FILE:-$root/.env}
if [[ -f $env_file ]]; then
  set -a
  # shellcheck disable=SC1090
  source "$env_file"
  set +a
fi

export MEET_FLOW_PUBLIC_BASE_URL=${WEB_ORIGIN:-https://localhost:5173}
export MEET_FLOW_TRUSTED_PROXY=${MEET_FLOW_TRUSTED_PROXY:-127.0.0.1}
export MEET_FLOW_LISTEN_ADDRESS=${MEET_FLOW_LISTEN_ADDRESS:-127.0.0.1:8090}
if [[ -n ${WEB_DATABASE:-} ]]; then
  MEET_FLOW_DATABASE_URL=$(sed -E "s#/meet_flow(\\?|\$)#/$WEB_DATABASE\\1#" <<<"$MEET_FLOW_DATABASE_URL")
  MEET_FLOW_APPLICATION_DATABASE_URL=$(sed -E "s#/meet_flow(\\?|\$)#/$WEB_DATABASE\\1#" <<<"$MEET_FLOW_APPLICATION_DATABASE_URL")
  export MEET_FLOW_DATABASE_URL MEET_FLOW_APPLICATION_DATABASE_URL
fi

binary=${MEET_FLOW_BIN:-$root/.gates/meet-flow-web}
if [[ -z ${MEET_FLOW_BIN:-} ]]; then
  (cd "$root" && go build -o "$binary" ./cmd/meet-flow)
fi

if [[ ${1:-serve} == serve ]]; then
  "$binary" migrate
  exec "$binary" serve
fi
exec "$binary" "$@"
