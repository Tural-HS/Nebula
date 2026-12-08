#!/usr/bin/env bash
# Sets up Keycloak account provisioning (ADR-0046) in the nebula realm, least privilege:
#   - user profile attribute nebula_provisioned (admin view/edit only)
#   - group nebula-provisioned; every account Nebula creates joins it
#   - client nebula-provisioner: service account only, default scopes basic + kc-admin-api
#   - service account role: realm-management view-users ONLY (find accounts by email)
#   - fine-grained admin permissions v2: the client may view and manage members of
#     nebula-provisioned and create accounts into it; it cannot touch anyone else
#   - accounts Nebula created before the group existed are moved into it
#   - the client secret is written to the secret file (never printed)
#
# Runs kcadm as a TEMPORARY master service account with a random secret, deleted at the end.
# Idempotent: run it again after a realm restore or to re-assert the settings.
#
#   sudo ./scripts/keycloak-provisioner.sh            # set up / re-assert
#   sudo ./scripts/keycloak-provisioner.sh --rotate   # also regenerate the client secret
# Afterwards: NEBULA_KEYCLOAK_ADMIN_URL + NEBULA_KEYCLOAK_PROVISION_WORKSPACES in .env (README).
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
load_env
command -v jq >/dev/null || die "jq is required"

rotate=0  # regenerate the client secret
write=0   # write the secret file
[[ ${1:-} == --rotate ]] && rotate=1 write=1

REALM=${KEYCLOAK_REALM:-nebula}
GROUP=nebula-provisioned
CLIENT=nebula-provisioner
SECRET_FILE=${NEBULA_SECRETS_DIR:-/etc/nebula/secrets}/nebula_keycloak_provisioner_secret
KC=$(compose ps -q keycloak)
[[ -n $KC ]] || die "keycloak is not running"

TMP_CID="tmp-provisioner-setup-$(date +%s)"
CFG="/tmp/kcadm-$(openssl rand -hex 6).cfg"
KC_TMP_SECRET="$(openssl rand -hex 32)"
export KC_TMP_SECRET
TMP_ID=""

kc() { docker exec -i "$KC" /opt/keycloak/bin/kcadm.sh "$@" --config "$CFG"; }
id_of() { jq -r '.[0].id // empty'; }

cleanup() {
	set +e
	[[ -n $TMP_ID ]] && kc delete "clients/$TMP_ID" -r master >/dev/null && log "temporary admin client deleted"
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
TMP_ID=$(kc get clients -r master -q clientId="$TMP_CID" --fields id | id_of)
R=(-r "$REALM")

log "user profile attribute nebula_provisioned"
profile=$(kc get users/profile "${R[@]}")
if ! jq -e '.attributes[] | select(.name=="nebula_provisioned")' <<<"$profile" >/dev/null; then
	jq '.attributes += [{"name":"nebula_provisioned","displayName":"Nebula provisioned","validations":{"pattern":{"pattern":"^true$","error-message":"must be true"}},"permissions":{"view":["admin"],"edit":["admin"]},"multivalued":false}]' \
		<<<"$profile" | kc update users/profile "${R[@]}" -f - >/dev/null
	log "  declared"
fi

log "group $GROUP"
GID=$(kc get groups "${R[@]}" -q search="$GROUP" -q exact=true --fields id,name | jq -r --arg g "$GROUP" '[.[] | select(.name==$g)][0].id // empty')
if [[ -z $GID ]]; then
	kc create groups "${R[@]}" -s name="$GROUP" >/dev/null
	GID=$(kc get groups "${R[@]}" -q search="$GROUP" -q exact=true --fields id,name | jq -r --arg g "$GROUP" '[.[] | select(.name==$g)][0].id')
	log "  created"
fi

log "client $CLIENT"
CID=$(kc get clients "${R[@]}" -q clientId="$CLIENT" --fields id | id_of)
if [[ -z $CID ]]; then
	kc create clients "${R[@]}" -f - >/dev/null <<-'JSON'
		{"clientId":"nebula-provisioner","name":"Nebula account provisioning",
		 "description":"ADR-0046: service account only. Creates Keycloak accounts for people invited in Nebula (into group nebula-provisioned) and sends the set-password email. view-users + fine-grained permissions on its group, nothing else.",
		 "enabled":true,"protocol":"openid-connect","publicClient":false,"clientAuthenticatorType":"client-secret",
		 "standardFlowEnabled":false,"implicitFlowEnabled":false,"directAccessGrantsEnabled":false,"serviceAccountsEnabled":true,
		 "frontchannelLogout":false,"fullScopeAllowed":false,"redirectUris":[],"webOrigins":[],
		 "attributes":{"oauth2.device.authorization.grant.enabled":"false","oidc.ciba.grant.enabled":"false",
		  "use.refresh.tokens":"false","client_credentials.use_refresh_token":"false","access.token.lifespan":"300"}}
	JSON
	CID=$(kc get clients "${R[@]}" -q clientId="$CLIENT" --fields id | id_of)
	log "  created"
	write=1 # a new client's secret must reach the file
fi
scope_id() { kc get client-scopes "${R[@]}" | jq -r --arg n "$1" '.[] | select(.name==$n) | .id'; }
for s in $(kc get "clients/$CID/default-client-scopes" "${R[@]}" | jq -r '.[].name'); do
	case $s in basic | kc-admin-api) ;; *) kc delete "clients/$CID/default-client-scopes/$(scope_id "$s")" "${R[@]}" ;; esac
done
for s in $(kc get "clients/$CID/optional-client-scopes" "${R[@]}" | jq -r '.[].name'); do
	kc delete "clients/$CID/optional-client-scopes/$(scope_id "$s")" "${R[@]}"
done
for s in basic kc-admin-api; do
	sid=$(scope_id "$s")
	[[ -n $sid ]] || die "client scope $s missing in realm $REALM (Keycloak 26.8+ creates kc-admin-api)"
	echo '{}' | kc update "clients/$CID/default-client-scopes/$sid" "${R[@]}" -n -f - >/dev/null
done

log "service account: realm-management view-users only"
SA=$(kc get "clients/$CID/service-account-user" "${R[@]}" | jq -r .id)
RM=$(kc get clients "${R[@]}" -q clientId=realm-management --fields id | id_of)
kc add-roles "${R[@]}" --uid "$SA" --cclientid realm-management --rolename view-users
for r in $(kc get "users/$SA/role-mappings/clients/$RM" "${R[@]}" | jq -r '.[].name'); do
	[[ $r == view-users ]] || { kc remove-roles "${R[@]}" --uid "$SA" --cclientid realm-management --rolename "$r" && log "  removed $r"; }
done
for r in $(kc get "users/$SA/role-mappings/realm" "${R[@]}" | jq -r '.[].name'); do
	kc remove-roles "${R[@]}" --uid "$SA" --rolename "$r" && log "  removed realm role $r"
done
# fullScopeAllowed is off: the token carries only roles in the client's scope mappings.
kc get "clients/$RM/roles" "${R[@]}" | jq '[.[] | select(.name=="view-users")]' |
	kc create "clients/$CID/scope-mappings/clients/$RM" "${R[@]}" -f - >/dev/null
# An older manage-users scope mapping (role-based setup) grants nothing once the service account
# no longer holds the role: a token carries a role only if the user has it AND the scope allows it.

log "fine-grained admin permissions v2: $CLIENT manages members of $GROUP only"
kc update "realms/$REALM" -s adminPermissionsEnabled=true >/dev/null
AP=$(kc get clients "${R[@]}" -q clientId=admin-permissions --fields id | id_of)
[[ -n $AP ]] || die "admin-permissions client missing (fine-grained admin permissions v2 needs Keycloak 26.2+)"
B="clients/$AP/authz/resource-server"
PID=$(kc get "$B/policy" "${R[@]}" -q name=nebula-provisioner-client --fields id | id_of)
policy=$(jq -n --arg c "$CID" '{name:"nebula-provisioner-client",type:"client",logic:"POSITIVE",clients:[$c]}')
if [[ -z $PID ]]; then
	kc create "$B/policy/client" "${R[@]}" -f - >/dev/null <<<"$policy"
	PID=$(kc get "$B/policy" "${R[@]}" -q name=nebula-provisioner-client --fields id | id_of)
fi
perm=$(jq -n --arg g "$GID" --arg p "$PID" '{name:"nebula-provisioner-manages-its-group",type:"scope",resourceType:"Groups",resources:[$g],
	scopes:["view-members","manage-members","manage-membership"],policies:[$p],decisionStrategy:"UNANIMOUS"}')
PERM=$(kc get "$B/permission" "${R[@]}" -q name=nebula-provisioner-manages-its-group --fields id | id_of)
if [[ -z $PERM ]]; then
	kc create "$B/permission/scope" "${R[@]}" -f - >/dev/null <<<"$perm"
else
	jq --arg id "$PERM" '. + {id:$id}' <<<"$perm" | kc update "$B/permission/scope/$PERM" "${R[@]}" -n -f - >/dev/null
fi

log "accounts Nebula created before the group existed"
moved=0
while read -r uid; do
	[[ -n $uid ]] || continue
	echo '{}' | kc update "users/$uid/groups/$GID" "${R[@]}" -n -f - >/dev/null && moved=$((moved + 1))
done < <(kc get users "${R[@]}" -q q=nebula_provisioned:true -q briefRepresentation=true --fields id -l 1000 | jq -r '.[].id')
log "  $moved account(s) in $GROUP"

[[ -s $SECRET_FILE ]] || write=1
if ((write)); then
	log "client secret -> $SECRET_FILE"
	((rotate)) && kc create "clients/$CID/client-secret" "${R[@]}" >/dev/null
	umask 077
	kc get "clients/$CID/client-secret" "${R[@]}" | jq -j '.value' >"$SECRET_FILE.new"
	[[ -s $SECRET_FILE.new ]] || { rm -f "$SECRET_FILE.new"; die "empty client secret"; }
	chown root:nebula-secrets "$SECRET_FILE.new" && chmod 0440 "$SECRET_FILE.new" && mv -f "$SECRET_FILE.new" "$SECRET_FILE"
	log "  written; restart Nebula: docker compose up -d nebula"
fi

log "check"
kc get "users/$SA/role-mappings" "${R[@]}" |
	jq -c '{realm_roles: [.realmMappings[]?.name], client_roles: (.clientMappings // {} | map_values([.mappings[].name]))}'
log "done"
