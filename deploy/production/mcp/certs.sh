#!/bin/sh
# One-time bootstrap. Never overwrite deployed material or archive CA keys.
set -eu
umask 077
mkdir "$1"
cd "$1"
for ca in client server; do
    openssl req -new -x509 -newkey rsa:2048 -nodes -days 400 -sha256 \
        -subj "/CN=quantlab-$ca" -keyout "$ca-ca.key" -out "$ca-ca.crt"
done
for svc in mcp gateway user strategy formula backtest; do
    ca=server
    eku=serverAuth
    case $svc in
      mcp) ca=client; eku=clientAuth,serverAuth ;;
      gateway) eku=clientAuth ;;
    esac
    openssl req -new -newkey rsa:2048 -nodes -keyout "$svc.key" -out "$svc.csr" -subj "/CN=quantlab-$svc.internal"
    printf 'basicConstraints=critical,CA:FALSE\nsubjectAltName=DNS:quantlab-%s.internal\nextendedKeyUsage=%s\n' "$svc" "$eku" > "$svc.ext"
    openssl x509 -req -days 180 -sha256 -in "$svc.csr" -CA "$ca-ca.crt" -CAkey "$ca-ca.key" -CAcreateserial -out "$svc.crt" -extfile "$svc.ext"
    openssl verify -CAfile "$ca-ca.crt" "$svc.crt"
done
# The control server checks the gateway SAN in addition to the chain.
cat client-ca.crt server-ca.crt > control-ca.crt
# No further leafs can be issued under these single-purpose roots.
rm client-ca.key server-ca.key
