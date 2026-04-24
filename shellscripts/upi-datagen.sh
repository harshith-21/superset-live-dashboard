#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=env.sh
source "${SCRIPT_DIR}/env.sh"
# shellcheck source=krbclt.sh
source "${SCRIPT_DIR}/krbclt.sh"

[[ -f "${UPI_DATAGEN_BIN}" ]] || { echo "error: UPI_DATAGEN_BIN=${UPI_DATAGEN_BIN}" >&2; exit 1; }

use_sasl=0
if [[ "${UPI_KINIT_SKIP:-0}" != "1" ]]; then
  ensure_upi_kinit
  use_sasl=1
fi

principal_user="" realm=""
if [[ "${use_sasl}" == "1" ]]; then
  if [[ -n "${UPI_KERBEROS_PRINCIPAL}" && -n "${UPI_KERBEROS_REALM}" ]]; then
    principal_user="${UPI_KERBEROS_PRINCIPAL}"
    realm="${UPI_KERBEROS_REALM}"
  elif [[ -n "${UPI_KERBEROS_PRINCIPAL}" ]]; then
    full="${UPI_KERBEROS_PRINCIPAL}"
    principal_user="${full%%@*}"
    realm="${full##*@}"
  else
    full="$(principal_from_keytab "${UPI_KERBEROS_KEYTAB}")"
    principal_user="${full%%@*}"
    realm="${full##*@}"
  fi
fi

args=(
  -brokers "${KAFKA_BROKERS}"
  -topic "${KAFKA_TOPIC}"
  -mode "${UPI_DATAGEN_MODE}"
  -peak-tps "${UPI_DATAGEN_PEAK_TPS}"
  -avg-tps "${UPI_DATAGEN_AVG_TPS}"
  -jitter-pct "${UPI_DATAGEN_JITTER_PCT}"
  -workers "${UPI_DATAGEN_WORKERS}"
  -kerberos-service "${UPI_KERBEROS_SERVICE}"
  -kerberos-config "${UPI_KERBEROS_CONFIG}"
  -kerberos-keytab "${UPI_KERBEROS_KEYTAB}"
)
[[ "${use_sasl}" == "1" ]] && args+=(-sasl -kerberos-principal "${principal_user}" -kerberos-realm "${realm}")

exec "${UPI_DATAGEN_BIN}" "${args[@]}" "$@"
