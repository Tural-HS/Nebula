#!/usr/bin/env bash
# Turns on Face ID / fingerprint sign-in (passkeys, ADR-0152) in the existing nebula realm.
# New realms get the same settings from keycloak/realm/nebula-realm.json. Password + one-time
# code keep working; nobody is forced to add a device. Idempotent, no restart.
#
#   sudo ./scripts/keycloak-passkeys.sh            # check the login flow, then turn on
#   sudo ./scripts/keycloak-passkeys.sh --status   # read only
#   sudo ./scripts/keycloak-passkeys.sh --off      # back to password + code only
#
# Runs kcadm as a TEMPORARY master service account with a random secret, deleted at the end.
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
# shellcheck source=passkeys-lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/passkeys-lib.sh"

case ${1:-} in
"") action=passkeys_on ;;
--status) action=passkeys_status ;;
--off) action=passkeys_off ;;
*) die "usage: $0 [--status | --off]" ;;
esac
load_env
command -v jq >/dev/null || die "jq is required"

REALM=${KEYCLOAK_REALM:-nebula}
KC=$(compose ps -q keycloak)
[[ -n $KC ]] || die "keycloak is not running"

TMP_CID="tmp-passkeys-setup-$(date +%s)"
CFG="/tmp/kcadm-$(openssl rand -hex 6).cfg"
KC_TMP_SECRET="$(openssl rand -hex 32)"
export KC_TMP_SECRET
TMP_ID=""

kc() { docker exec -i "$KC" /opt/keycloak/bin/kcadm.sh "$@" --config "$CFG"; }

cleanup() {
	set +e
	if [[ -n $TMP_ID ]]; then
		kc delete "clients/$TMP_ID" -r master >/dev/null && log "temporary admin client deleted"
	else
		log "WARNING: if client $TMP_CID exists in the master realm, delete it"
	fi
	docker exec "$KC" rm -f "$CFG"
	unset KC_TMP_SECRET
}
trap cleanup EXIT

log "temporary admin service account $TMP_CID"
compose run --rm --no-deps -e KC_TMP_SECRET keycloak bootstrap-admin service \
	--client-id "$TMP_CID" --client-secret:env=KC_TMP_SECRET --optimized >/dev/null 2>&1 ||
	die "bootstrap-admin service failed (run: compose run --rm --no-deps keycloak bootstrap-admin service --help)"
# The secret reaches kcadm through the environment, not this script's command line.
docker exec -e KC_TMP_SECRET "$KC" sh -c \
	'/opt/keycloak/bin/kcadm.sh config credentials --server http://localhost:8080 --realm master --client "$0" --secret "$KC_TMP_SECRET" --config "$1"' \
	"$TMP_CID" "$CFG" >/dev/null
TMP_ID=$(kc get clients -r master -q clientId="$TMP_CID" --fields id | jq -r '.[0].id // empty')

"$action"
log "done"
