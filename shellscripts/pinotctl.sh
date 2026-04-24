#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=env.sh
source "${SCRIPT_DIR}/env.sh"
# shellcheck source=krbclt.sh
source "${SCRIPT_DIR}/krbclt.sh"

usage() {
  cat <<'EOF'
Usage: pinotctl.sh <command>
  render | submit-schema [FILE] | create-table | create-live [FILE]
  list-tables | table-status [NAME] | delete-table [NAME] [--yes] | help
Env: env.sh. HTTP uses pinot keytab kinit when PINOT_CURL_SPNEGO=1.
Pinot 1.4: GET /tables/{name} — 404 usually means no table (fix create-table) or wrong name; use list-tables.
EOF
}

pinot_curl() {
  if [[ "${PINOT_CURL_SPNEGO:-1}" == "1" ]]; then
    ensure_pinot_kinit
    curl --negotiate -u : ${PINOT_CURL_EXTRA:-} "$@"
  else
    curl ${PINOT_CURL_EXTRA:-} "$@"
  fi
}

require_curl() { command -v curl >/dev/null 2>&1 || { echo "error: curl" >&2; exit 1; }; }
require_file() { [[ -f "$1" ]] || { echo "error: missing $1" >&2; exit 1; }; }

sed_escape() { printf '%s' "$1" | sed -e 's/[|&\\/]/\\&/g'; }

render_table_json() {
  require_file "${PINOT_TABLE_TEMPLATE}"
  sed \
    -e "s|__PINOT_TABLE_NAME__|$(sed_escape "${PINOT_TABLE_NAME}")|g" \
    -e "s|__PINOT_SCHEMA_NAME__|$(sed_escape "${PINOT_SCHEMA_NAME}")|g" \
    -e "s|__KAFKA_TOPIC__|$(sed_escape "${KAFKA_TOPIC}")|g" \
    -e "s|__KAFKA_BROKERS__|$(sed_escape "${KAFKA_BROKERS}")|g" \
    -e "s|__KAFKA_SECURITY_PROTOCOL__|$(sed_escape "${PINOT_STREAM_KAFKA_SECURITY_PROTOCOL}")|g" \
    -e "s|__KAFKA_SASL_MECHANISM__|$(sed_escape "${PINOT_STREAM_KAFKA_SASL_MECHANISM}")|g" \
    -e "s|__KAFKA_SASL_KERBEROS_SERVICE_NAME__|$(sed_escape "${PINOT_STREAM_KAFKA_SASL_KERBEROS_SERVICE_NAME}")|g" \
    "${PINOT_TABLE_TEMPLATE}"
}

cmd_render() { render_table_json; }

cmd_submit_schema() {
  require_curl
  local f="${1:-${PINOT_SCHEMA_FILE}}"
  require_file "${f}"
  pinot_curl -fsS -X POST "${PINOT_BASE_URL}/schemas" \
    -H "Content-Type: application/json" \
    --data-binary "@${f}"
  echo && echo "ok: schema"
}

# GET URL; print body; return 0 iff HTTP 2xx.
pinot_get() {
  local url="$1" code body
  body="$(mktemp)"
  code="$(pinot_curl -sS -o "${body}" -w '%{http_code}' "${url}")" || true
  if [[ "${code}" =~ ^2 ]]; then
    cat "${body}"
    rm -f "${body}"
    return 0
  fi
  echo "error: HTTP ${code} GET ${url}" >&2
  [[ -s "${body}" ]] && { echo "response:" >&2; cat "${body}" >&2; }
  rm -f "${body}"
  return 1
}

# POST JSON; on non-2xx print response body (Pinot usually returns JSON with a message).
pinot_post_json() {
  local url="$1" file="$2" code body
  body="$(mktemp)"
  code="$(
    pinot_curl -sS -o "${body}" -w '%{http_code}' -X POST "${url}" \
      -H "Content-Type: application/json" \
      --data-binary "@${file}"
  )" || true
  if [[ "${code}" =~ ^2 ]]; then
    cat "${body}"
    rm -f "${body}"
    return 0
  fi
  echo "error: HTTP ${code} POST ${url}" >&2
  [[ -s "${body}" ]] && { echo "response:" >&2; cat "${body}" >&2; }
  rm -f "${body}"
  return 1
}

cmd_create_table() {
  require_curl
  local tmp
  tmp="$(mktemp)"
  # Do not use EXIT trap with a local tmp: on function return the trap can run after tmp is unset (set -u error).
  if ! render_table_json >"${tmp}"; then
    rm -f "${tmp}"
    exit 1
  fi
  if ! pinot_post_json "${PINOT_BASE_URL}/tables" "${tmp}"; then
    rm -f "${tmp}"
    exit 1
  fi
  rm -f "${tmp}"
  echo && echo "ok: table ${PINOT_TABLE_NAME}"
}

cmd_create_live() {
  cmd_submit_schema "${1:-}"
  cmd_create_table
}

cmd_list_tables() {
  require_curl
  pinot_get "${PINOT_BASE_URL}/tables" || exit 1
  echo
}

cmd_table_status() {
  require_curl
  local name="${1:-${PINOT_TABLE_NAME}}"
  # Pinot 1.x: logical name in table config; Helix may use NAME_REALTIME — try a few URLs.
  if pinot_get "${PINOT_BASE_URL}/tables/${name}"; then
    echo
    return 0
  fi
  if [[ "${name}" != *"_REALTIME" && "${name}" != *"_OFFLINE" ]]; then
    if pinot_get "${PINOT_BASE_URL}/tables/${name}_REALTIME"; then
      echo
      return 0
    fi
  fi
  echo "hint: ./shellscripts/pinotctl.sh list-tables  # see exact names; 404 if create-table never succeeded" >&2
  exit 1
}

cmd_delete_table() {
  require_curl
  local name yes_flag
  if [[ "${1:-}" == "--yes" ]]; then
    name="${PINOT_TABLE_NAME}"; yes_flag="--yes"
  elif [[ "${2:-}" == "--yes" ]]; then
    name="${1}"; yes_flag="--yes"
  else
    name="${1:-${PINOT_TABLE_NAME}}"; yes_flag="${2:-}"
  fi
  if [[ "${yes_flag}" != "--yes" ]]; then
    read -r -p "Delete Pinot table '${name}'? [y/N] " ans
    [[ "${ans}" == "y" || "${ans}" == "Y" ]] || { echo "aborted"; exit 1; }
  fi
  pinot_curl -fsS -X DELETE "${PINOT_BASE_URL}/tables/${name}"
  echo && echo "ok: delete ${name}"
}

main() {
  local cmd="${1:-help}"
  shift || true
  case "${cmd}" in
    render|help|-h|--help)
      case "${cmd}" in render) cmd_render "$@" ;; *) usage ;; esac
      exit 0
      ;;
  esac
  case "${cmd}" in
    submit-schema) cmd_submit_schema "$@" ;;
    create-table) cmd_create_table "$@" ;;
    create-live) cmd_create_live "$@" ;;
    list-tables) cmd_list_tables "$@" ;;
    table-status) cmd_table_status "$@" ;;
    delete-table) cmd_delete_table "$@" ;;
    *) echo "error: unknown ${cmd}" >&2; usage >&2; exit 1 ;;
  esac
}

main "$@"
