# Sourced after env.sh — principal from: klist -kt KEYTAB | sed ...
principal_from_keytab() {
  local kt="$1"
  [[ -f "$kt" ]] || { echo "krb: missing keytab: ${kt}" >&2; return 1; }
  command -v klist >/dev/null 2>&1 || { echo "krb: klist not in PATH" >&2; return 1; }
  local p
  p="$(
    klist -kt "$kt" 2>/dev/null \
      | sed -n 's/^[[:space:]]*[0-9][0-9]*[[:space:]][0-9/]*[[:space:]][0-9:]*[[:space:]]//p' \
      | sed -n '1{s/^[[:space:]]*//;s/[[:space:]]*$//;p;q;}'
  )"
  [[ -n "${p}" ]] || { echo "krb: no principal in ${kt}" >&2; return 1; }
  printf '%s' "${p}"
}

_default_principal_ccache() {
  klist 2>/dev/null | sed -n 's/^Default principal:[[:space:]]*//p' | sed -n '1{p;q;}'
}

ensure_kinit_for_keytab() {
  local kt="$1" cc="$2" want have
  want="$(principal_from_keytab "$kt")" || return 1
  export KRB5CCNAME="${cc}"
  export KRB5_CONFIG="${KRB5_CONFIG:-/etc/krb5.conf}"
  if klist -s 2>/dev/null; then
    have="$(_default_principal_ccache)"
    [[ -n "${have}" && "${have}" == "${want}" ]] && return 0
  fi
  command -v kinit >/dev/null 2>&1 || { echo "krb: kinit not in PATH" >&2; return 1; }
  kinit -kt "${kt}" "${want}"
}

ensure_kafka_kinit() {
  [[ "${KAFKA_KINIT_SKIP:-0}" == "1" ]] && return 0
  local kt="${KAFKA_KINIT_KEYTAB}"
  [[ -f "${kt}" ]] || { echo "krb: KAFKA_KINIT_KEYTAB missing: ${kt} (set KAFKA_KINIT_SKIP=1)" >&2; return 1; }
  ensure_kinit_for_keytab "${kt}" "${KAFKA_KRB5CCNAME}"
}

ensure_pinot_kinit() {
  [[ "${PINOT_KINIT_SKIP:-0}" == "1" ]] && return 0
  local kt="${PINOT_KINIT_KEYTAB}"
  [[ -f "${kt}" ]] || { echo "krb: PINOT_KINIT_KEYTAB missing: ${kt} (set PINOT_KINIT_SKIP=1)" >&2; return 1; }
  ensure_kinit_for_keytab "${kt}" "${PINOT_KRB5CCNAME}"
}

ensure_upi_kinit() {
  [[ "${UPI_KINIT_SKIP:-0}" == "1" ]] && return 0
  local kt="${UPI_KERBEROS_KEYTAB}"
  [[ -f "${kt}" ]] || { echo "krb: UPI_KERBEROS_KEYTAB missing: ${kt} (set UPI_KINIT_SKIP=1)" >&2; return 1; }
  ensure_kinit_for_keytab "${kt}" "${UPI_KRB5CCNAME}"
}
