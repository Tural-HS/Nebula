#!/usr/bin/env bash
# Realm settings for Face ID / fingerprint sign-in (ADR-0152). Source it; do not execute it.
# The caller provides kc() (kcadm.sh with an admin session), log() and die(), and sets REALM.
# Used by keycloak-passkeys.sh (production) and passkeys-ci.sh (CI, dev Keycloak).

# A passkey must replace the one-time code, not add to it: Keycloak's own browser flow has a
# condition that skips the second factor after a passkey. A realm made by an older Keycloak may
# lack it; then nothing is changed.
passkeys_check_flow() {
	local flow execs cfg
	flow=$(kc get "realms/$REALM" --fields browserFlow | jq -r '.browserFlow | @uri')
	execs=$(kc get "authentication/flows/$flow/executions" -r "$REALM")
	jq -e 'any(.[]; .providerId == "auth-username-password-form" and .requirement == "REQUIRED")' <<<"$execs" >/dev/null ||
		die "browser flow $flow has no username/password form: check it in the admin console"
	cfg=$(jq -r '[.[] | select(.providerId == "conditional-credential" and .requirement == "REQUIRED")][0].authenticationConfig // empty' <<<"$execs")
	[[ -n $cfg ]] || die "browser flow $flow has no 'Condition - credential': add it to the conditional 2FA step (README, Face ID)"
	kc get "authentication/config/$cfg" -r "$REALM" |
		jq -e '(.config.credentials // "" | split("##") | index("webauthn-passwordless")) and (.config.included // "false") != "true"' >/dev/null ||
		die "'Condition - credential' in flow $flow does not skip the code after a passkey"
	log "browser flow $flow: a passkey replaces the one-time code"
}

passkeys_on() {
	local events
	passkeys_check_flow
	kc get authentication/required-actions/webauthn-register-passwordless -r "$REALM" | jq -e .enabled >/dev/null ||
		die "required action webauthn-register-passwordless is missing or disabled in realm $REALM"
	log "passkey policy: Face ID, fingerprint or device PIN is always checked"
	kc update "realms/$REALM" \
		-s webAuthnPolicyPasswordlessPasskeysEnabled=true \
		-s webAuthnPolicyPasswordlessRpEntityName=Nebula \
		-s webAuthnPolicyPasswordlessUserVerificationRequirement=required \
		-s webAuthnPolicyPasswordlessResidentKey=required \
		-s 'webAuthnPolicyPasswordlessSignatureAlgorithms=["ES256","RS256"]' >/dev/null
	log "events: adding and removing credentials is recorded"
	# An empty list means every type is recorded already.
	events=$(kc get events/config -r "$REALM" | jq -c '.enabledEventTypes | if length == 0 then . else
		(. + ["UPDATE_CREDENTIAL","UPDATE_CREDENTIAL_ERROR","REMOVE_CREDENTIAL","REMOVE_CREDENTIAL_ERROR"] | unique) end')
	kc update events/config -r "$REALM" -s "enabledEventTypes=$events" >/dev/null
	passkeys_status
}

# Existing passkeys stay in Keycloak but cannot be used; password and code work as before.
passkeys_off() {
	kc update "realms/$REALM" -s webAuthnPolicyPasswordlessPasskeysEnabled=false >/dev/null
	passkeys_status
}

passkeys_status() {
	kc get "realms/$REALM" | jq -c '{passkeys: .webAuthnPolicyPasswordlessPasskeysEnabled,
		user_verification: .webAuthnPolicyPasswordlessUserVerificationRequirement, resident_key: .webAuthnPolicyPasswordlessResidentKey}'
}
