#!/usr/bin/env bash
# Ensure deploy/certs has a self-signed TLS keypair for edge nginx.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEPLOY="${ROOT}/deploy"
CERT_DIR="${DEPLOY}/certs"
CRT="${CERT_DIR}/tls.crt"
KEY="${CERT_DIR}/tls.key"

HOST="${AG_PUBLIC_HOST:-}"
if [[ -z "$HOST" && -f "${DEPLOY}/.env" ]]; then
  HOST="$(awk -F= '/^AG_PUBLIC_HOST=/{print $2; exit}' "${DEPLOY}/.env" | tr -d '\r' | tr -d '"' | tr -d "'")"
fi
HOST="${HOST:-accessguard.local}"

mkdir -p "$CERT_DIR"
chmod 0750 "$CERT_DIR" 2>/dev/null || true

if [[ -s "$CRT" && -s "$KEY" ]]; then
  echo "tls_cert=present (${CRT})"
  exit 0
fi

command -v openssl >/dev/null 2>&1 || {
  echo "openssl is required to generate a self-signed certificate" >&2
  exit 1
}

CNF="${CERT_DIR}/openssl.cnf"
cat >"$CNF" <<EOF
[req]
default_bits = 2048
prompt = no
default_md = sha256
distinguished_name = dn
x509_extensions = v3_req

[dn]
CN = ${HOST}
O = AccessGuard
OU = Self-Signed

[v3_req]
basicConstraints = CA:FALSE
keyUsage = digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth
subjectAltName = @alt_names

[alt_names]
DNS.1 = ${HOST}
DNS.2 = localhost
DNS.3 = *.${HOST}
IP.1 = 127.0.0.1
EOF

umask 077
openssl req -x509 -nodes -newkey rsa:2048 -days 825 \
  -keyout "$KEY" \
  -out "$CRT" \
  -config "$CNF"
chmod 600 "$KEY"
chmod 644 "$CRT"
echo "tls_cert=generated for ${HOST}"
