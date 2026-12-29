#!/usr/bin/env bash
# CI only: runs passkeys-lib.sh against the dev Keycloak of the repo's docker-compose.yml.
# The password is the dev stack's public one.
set -Eeuo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../../.."

REALM=nebula
CFG=/tmp/kcadm-ci.cfg
log() { printf '%s\n' "$*" >&2; }
die() { log "ERROR: $*"; exit 1; }
kc() { docker compose exec -T keycloak /opt/keycloak/bin/kcadm.sh "$@" --config "$CFG"; }
# shellcheck source=passkeys-lib.sh
source deploy/production/scripts/passkeys-lib.sh

kc config credentials --server http://localhost:8080 --realm master --user admin --password admin-dev-only
smtp_before=$(kc get "realms/$REALM" | jq -cS .smtpServer)
[[ $(passkeys_off | jq .passkeys) == false ]] || die "off did not turn passkeys off"
passkeys_on
[[ $(passkeys_on | jq -r '[.passkeys, .user_verification, .resident_key] | join(" ")') == "true required required" ]] || die "on did not apply the policy"
[[ $(kc get "realms/$REALM" | jq -cS .smtpServer) == "$smtp_before" ]] || die "other realm settings changed"
