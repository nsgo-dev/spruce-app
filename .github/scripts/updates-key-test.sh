#!/usr/bin/env bash
# updates-key-test.sh
#
# Checks updates-key.sh with keys made for the test: that it finds updates.key however the YAML writes it, takes the key among several, and refuses another key, no key and a configuration without one.
set -euo pipefail

script=$(cd "$(dirname "$0")" && pwd)/updates-key.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# pair <name> sets <name>_secret and <name>_public to the base64 of a new key's seed and public key.
pair() {
  openssl genpkey -algorithm ed25519 -outform DER -out "$work/key.der"
  printf -v "$1_secret" '%s' "$(tail -c 32 "$work/key.der" | base64)"
  printf -v "$1_public" '%s' "$(openssl pkey -inform DER -in "$work/key.der" -pubout -outform DER | tail -c 32 | base64)"
}

# expect <pass|fail> <what> <secret> <yaml>
expect() {
  printf '%b' "$4" > "$work/nsgo.yaml"
  got=pass
  NSGO_UPDATES_KEY=$3 "$script" "$work/nsgo.yaml" > "$work/out" || got=fail
  if [ "$got" != "$1" ]; then
    echo "updates-key-test: $2: $got, want $1" >&2
    cat "$work/out" >&2
    exit 1
  fi
  if [ -n "$3" ] && grep -qF -- "$3" "$work/out"; then
    echo "updates-key-test: $2: the secret was printed" >&2
    exit 1
  fi
}

pair ours
pair other
# shellcheck disable=SC2154 # pair sets them
{
  yaml="name: Spruce\nsign:\n  key: $other_public\nupdates:\n  automatic: false\n  key: $ours_public\n"
  expect pass "the matching key" "$ours_secret" "$yaml"
  expect pass "the matching key among several" "$other_secret $ours_secret" "$yaml"
  expect pass "a quoted key with a comment" "$ours_secret" "updates:\n    key: \"$ours_public\" # public\n"
  expect pass "a key in single quotes" "$ours_secret" "updates:\n  key: '$ours_public'\n"
  expect fail "another key" "$other_secret" "$yaml"
  expect fail "no secret" "" "$yaml"
  expect fail "a secret that is no key" "bm90IGEga2V5" "$yaml"
  expect fail "no updates section" "$ours_secret" "name: Spruce\nsign:\n  key: $ours_public\n"
  expect fail "an empty key" "$ours_secret" "updates:\n  key:\n"
}
echo "updates-key-test: ok"
