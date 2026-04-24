#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=env.sh
source "${SCRIPT_DIR}/env.sh"
# shellcheck source=krbclt.sh
source "${SCRIPT_DIR}/krbclt.sh"

KAFKA_TOPICS_BIN="${KAFKA_HOME}/bin/kafka-topics.sh"
KAFKA_CONFIGS_BIN="${KAFKA_HOME}/bin/kafka-configs.sh"

usage() {
  cat <<'EOF'
Usage: kafkactl.sh <command> [args]
  list | describe [TOPIC] | create [TOPIC] | delete TOPIC [--yes]
  alter-partitions TOPIC N | retention TOPIC [MS] | configs [TOPIC] | help
Uses merged client props: KAFKA_CLIENT_PROPERTIES [+ KAFKA_CLIENT_PROPERTIES_APPEND]
  + default timeouts (override via KAFKA_CLIENT_*_TIMEOUT_MS; disable with KAFKA_CLIENT_SKIP_BUILTINS=1).
If KAFKA_CLIENT_PROPERTIES is missing, it is created from KAFKA_KINIT_KEYTAB (principal via klist -kt).
If listTopics still times out: check security.protocol vs broker listener, DNS to bootstrap, firewall.
EOF
}

require_file() { [[ -f "$1" ]] || { echo "error: missing $1" >&2; exit 1; }; }

# Writes ${KAFKA_CLIENT_PROPERTIES} if absent (SASL_PLAINTEXT + GSSAPI + JAAS from keytab principal).
ensure_kafka_client_properties() {
  [[ -f "${KAFKA_CLIENT_PROPERTIES}" ]] && return 0
  local kt="${KAFKA_KINIT_KEYTAB}"
  [[ -f "${kt}" ]] || {
    echo "error: ${KAFKA_CLIENT_PROPERTIES} missing and cannot create: keytab not found: ${kt}" >&2
    exit 1
  }
  local principal
  principal="$(principal_from_keytab "${kt}")" || exit 1
  local out="${KAFKA_CLIENT_PROPERTIES}"
  mkdir -p "$(dirname "${out}")"
  umask 077
  {
    echo "security.protocol=SASL_PLAINTEXT"
    echo "sasl.mechanism=GSSAPI"
    echo "sasl.kerberos.service.name=kafka"
    # Single-line JAAS value (same semantics as multiline client.properties examples).
    printf '%s\n' "sasl.jaas.config=com.sun.security.auth.module.Krb5LoginModule required useKeyTab=true keyTab=\"${kt}\" storeKey=true useTicketCache=false principal=\"${principal}\";"
  } >"${out}"
  echo "kafkactl: wrote ${out} (principal from ${kt})" >&2
}
require_kafka_bin() {
  [[ -x "${KAFKA_TOPICS_BIN}" ]] || { echo "error: not executable: ${KAFKA_TOPICS_BIN}" >&2; exit 1; }
}

# Single --command-config path: base + optional append + optional timeout lines (last wins for dup keys).
kafka_make_command_config() {
  local tmp
  tmp="$(mktemp)"
  cat "${KAFKA_CLIENT_PROPERTIES}" >"${tmp}"
  if [[ -n "${KAFKA_CLIENT_PROPERTIES_APPEND:-}" && -f "${KAFKA_CLIENT_PROPERTIES_APPEND}" ]]; then
    cat "${KAFKA_CLIENT_PROPERTIES_APPEND}" >>"${tmp}"
  fi
  if [[ "${KAFKA_CLIENT_SKIP_BUILTINS:-0}" != "1" ]]; then
    local setup_ms max_ms
    setup_ms="${KAFKA_CLIENT_SOCKET_CONNECTION_SETUP_TIMEOUT_MS:-30000}"
    max_ms="${KAFKA_CLIENT_SOCKET_CONNECTION_SETUP_TIMEOUT_MAX_MS:-30000}"
    if (( setup_ms > max_ms )); then max_ms="${setup_ms}"; fi
    {
      echo "request.timeout.ms=${KAFKA_CLIENT_REQUEST_TIMEOUT_MS}"
      echo "default.api.timeout.ms=${KAFKA_CLIENT_DEFAULT_API_TIMEOUT_MS}"
      echo "socket.connection.setup.timeout.max.ms=${max_ms}"
      echo "socket.connection.setup.timeout.ms=${setup_ms}"
    } >>"${tmp}"
  fi
  echo "${tmp}"
}

cmd_list() {
  require_kafka_bin
  ensure_kafka_client_properties
  require_file "${KAFKA_CLIENT_PROPERTIES}"
  local cfg ec=0
  cfg="$(kafka_make_command_config)"
  "${KAFKA_TOPICS_BIN}" --list \
    --bootstrap-server "${KAFKA_BROKERS}" \
    --command-config "${cfg}" || ec=$?
  rm -f "${cfg}"
  return "${ec}"
}

cmd_describe() {
  require_kafka_bin
  ensure_kafka_client_properties
  require_file "${KAFKA_CLIENT_PROPERTIES}"
  local topic="${1:-${KAFKA_TOPIC}}" cfg ec=0
  cfg="$(kafka_make_command_config)"
  "${KAFKA_TOPICS_BIN}" --describe \
    --topic "${topic}" \
    --bootstrap-server "${KAFKA_BROKERS}" \
    --command-config "${cfg}" || ec=$?
  rm -f "${cfg}"
  return "${ec}"
}

cmd_create() {
  require_kafka_bin
  ensure_kafka_client_properties
  require_file "${KAFKA_CLIENT_PROPERTIES}"
  local topic="${1:-${KAFKA_TOPIC}}" cfg ec=0
  cfg="$(kafka_make_command_config)"
  "${KAFKA_TOPICS_BIN}" --create \
    --topic "${topic}" \
    --bootstrap-server "${KAFKA_BROKERS}" \
    --partitions "${KAFKA_PARTITIONS}" \
    --replication-factor "${KAFKA_REPLICATION_FACTOR}" \
    --config "retention.ms=${KAFKA_RETENTION_MS}" \
    --command-config "${cfg}" || ec=$?
  rm -f "${cfg}"
  [[ "${ec}" -eq 0 ]] || return "${ec}"
  echo "ok: ${topic}"
}

cmd_delete() {
  require_kafka_bin
  ensure_kafka_client_properties
  require_file "${KAFKA_CLIENT_PROPERTIES}"
  local topic="${1:-}" yes_flag="${2:-}" cfg ec=0
  [[ -n "${topic}" ]] || { echo "error: delete TOPIC" >&2; exit 1; }
  if [[ "${yes_flag}" != "--yes" ]]; then
    read -r -p "Delete topic '${topic}'? [y/N] " ans
    [[ "${ans}" == "y" || "${ans}" == "Y" ]] || { echo "aborted"; exit 1; }
  fi
  cfg="$(kafka_make_command_config)"
  "${KAFKA_TOPICS_BIN}" --delete \
    --topic "${topic}" \
    --bootstrap-server "${KAFKA_BROKERS}" \
    --command-config "${cfg}" || ec=$?
  rm -f "${cfg}"
  [[ "${ec}" -eq 0 ]] || return "${ec}"
  echo "ok: delete ${topic}"
}

cmd_alter_partitions() {
  require_kafka_bin
  ensure_kafka_client_properties
  require_file "${KAFKA_CLIENT_PROPERTIES}"
  local topic="${1:-}" num="${2:-}" cfg
  [[ -n "${topic}" && -n "${num}" ]] || { echo "usage: alter-partitions TOPIC N" >&2; exit 1; }
  cfg="$(kafka_make_command_config)"
  local ec=0
  "${KAFKA_TOPICS_BIN}" --alter \
    --topic "${topic}" \
    --partitions "${num}" \
    --bootstrap-server "${KAFKA_BROKERS}" \
    --command-config "${cfg}" || ec=$?
  rm -f "${cfg}"
  [[ "${ec}" -eq 0 ]] || return "${ec}"
  echo "ok: ${topic} -> ${num} partitions"
}

cmd_retention() {
  require_kafka_bin
  ensure_kafka_client_properties
  require_file "${KAFKA_CLIENT_PROPERTIES}"
  local topic="${1:-}" ms="${2:-${KAFKA_RETENTION_MS}}" cfg
  [[ -n "${topic}" ]] || { echo "usage: retention TOPIC [MS]" >&2; exit 1; }
  [[ -x "${KAFKA_CONFIGS_BIN}" ]] || { echo "error: ${KAFKA_CONFIGS_BIN}" >&2; exit 1; }
  cfg="$(kafka_make_command_config)"
  local ec=0
  "${KAFKA_CONFIGS_BIN}" --bootstrap-server "${KAFKA_BROKERS}" \
    --command-config "${cfg}" \
    --entity-type topics \
    --entity-name "${topic}" \
    --alter --add-config "retention.ms=${ms}" || ec=$?
  rm -f "${cfg}"
  [[ "${ec}" -eq 0 ]] || return "${ec}"
  echo "ok: retention.ms=${ms} ${topic}"
}

cmd_configs() {
  require_kafka_bin
  ensure_kafka_client_properties
  require_file "${KAFKA_CLIENT_PROPERTIES}"
  local topic="${1:-${KAFKA_TOPIC}}" cfg
  [[ -x "${KAFKA_CONFIGS_BIN}" ]] || { echo "error: ${KAFKA_CONFIGS_BIN}" >&2; exit 1; }
  cfg="$(kafka_make_command_config)"
  local ec=0
  "${KAFKA_CONFIGS_BIN}" --bootstrap-server "${KAFKA_BROKERS}" \
    --command-config "${cfg}" \
    --entity-type topics \
    --entity-name "${topic}" \
    --describe || ec=$?
  rm -f "${cfg}"
  return "${ec}"
}

main() {
  local cmd="${1:-help}"
  shift || true
  case "${cmd}" in help|-h|--help) usage; exit 0 ;; esac
  ensure_kafka_kinit
  case "${cmd}" in
    list) cmd_list "$@" ;;
    describe) cmd_describe "$@" ;;
    create) cmd_create "$@" ;;
    delete) cmd_delete "$@" ;;
    alter-partitions) cmd_alter_partitions "$@" ;;
    retention) cmd_retention "$@" ;;
    configs) cmd_configs "$@" ;;
    *) echo "error: unknown ${cmd}" >&2; usage >&2; exit 1 ;;
  esac
}

main "$@"
