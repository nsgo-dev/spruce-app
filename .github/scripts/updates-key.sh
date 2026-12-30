#!/usr/bin/env bash
# updates-key.sh <nsgo.yaml>
#
# Checks that NSGO_UPDATES_KEY holds the secret half of updates.key in nsgo.yaml. Installed copies take only updates signed by that half, so a release signed with another key would be one they refuse. The secret holds one Ed25519 key or several, separated by spaces, each the base64 of its 32-byte seed, which openssl reads behind the header PKCS#8 gives such a key. It prints no key.
set -euo pipefail

public=$(awk '
  /^[^[:space:]#]/ { section = $1 }
  section == "updates:" && $1 == "key:" { key = $2; gsub(/["\047]/, "", key); if (key !~ /^#/) print key; exit }
' "$1")
if [ -z "$public" ]; then
  echo "::error::$1 has no updates.key."
  exit 1
fi
for key in ${NSGO_UPDATES_KEY:-}; do
  got=$({ printf '\x30\x2e\x02\x01\x00\x30\x05\x06\x03\x2b\x65\x70\x04\x22\x04\x20'; printf '%s' "$key" | base64 --decode; } 2>/dev/null | openssl pkey -inform DER -pubout -outform DER 2>/dev/null | tail -c 32 | base64) || continue
  if [ "$got" = "$public" ]; then
    exit 0
  fi
done
echo "::error::NSGO_UPDATES_KEY holds no secret key of updates.key in $1."
exit 1
