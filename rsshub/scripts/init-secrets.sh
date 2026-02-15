#!/bin/sh
set -eu

mkdir -p /secrets

: "${BASIC_AUTH_USER:?BASIC_AUTH_USER is required}"
: "${BASIC_AUTH_PASS:?BASIC_AUTH_PASS is required}"

TLS_CN="${TLS_CN:-localhost}"
TLS_DAYS="${TLS_DAYS:-3650}"
FORCE_REGENERATE="${FORCE_REGENERATE:-0}"
TLS_SAN="${TLS_SAN:-$TLS_CN}"

if [ "$FORCE_REGENERATE" = "1" ]; then
  rm -f /secrets/.htpasswd /secrets/tls.crt /secrets/tls.key
fi

apk add --no-cache openssl apache2-utils >/dev/null

if [ ! -f /secrets/.htpasswd ]; then
  htpasswd -bc /secrets/.htpasswd "$BASIC_AUTH_USER" "$BASIC_AUTH_PASS"
fi

if [ ! -f /secrets/tls.crt ] || [ ! -f /secrets/tls.key ]; then
  openssl req -x509 -nodes -newkey rsa:2048 \
    -keyout /secrets/tls.key \
    -out /secrets/tls.crt \
    -days "$TLS_DAYS" \
    -subj "/CN=$TLS_CN" \
    -addext "subjectAltName=DNS:$TLS_SAN"
fi

chmod 600 /secrets/.htpasswd /secrets/tls.key
chmod 644 /secrets/tls.crt
