#!/usr/bin/env bash
# Fails fast on configuration that would break or weaken production. Run by deploy.sh; safe to
# run any time:  sudo ./scripts/preflight.sh
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
load_env

fail=0
bad() { log "FAIL: $*"; fail=1; }

for v in NEBULA_IMAGE NEBULA_WEB_IMAGE POSTGRES_IMAGE KEYCLOAK_IMAGE; do
	is_pinned "${!v:-}" || bad "$v must be name@sha256:<digest>, got '${!v:-}'"
	[[ ${!v:-} != *@sha256:0000000000000000000000000000000000000000000000000000000000000000 ]] || bad "$v still has the placeholder digest"
done
for v in NEBULA_HOST NEBULA_AUTH_HOST; do
	[[ ${!v:-} =~ ^[a-z0-9.-]+$ ]] || bad "$v is not a hostname"
	[[ ${!v:-} != *example.com ]] || log "WARN: $v is still an example.com placeholder"
done
[[ $NEBULA_HOST != "$NEBULA_AUTH_HOST" ]] || bad "NEBULA_HOST and NEBULA_AUTH_HOST must differ"

# Required secrets must be non-empty; the optional ones exist (Compose mounts them) but may be empty.
required=(postgres_superuser_password nebula_db_password nebula_app_db_password keycloak_db_password
	monitoring_db_password pgbackrest_cipher_pass pgbackrest_s3_key pgbackrest_s3_key_secret
	remote_write_password nebula_encryption_key nebula_evidence_signing_key)
optional=(nebula_encryption_keys_old nebula_smtp_password nebula_keycloak_provisioner_secret)
for s in "${required[@]}" "${optional[@]}"; do
	f="$SECRETS_DIR/$s"
	if [[ ! -f $f ]]; then bad "missing secret $f (run scripts/gen-secrets.sh)"; continue; fi
	if [[ ! -s $f && " ${optional[*]} " != *" $s "* ]]; then bad "secret $f is empty"; continue; fi
	grep -q REPLACE_ME "$f" && bad "$f still contains REPLACE_ME"
	mode="$(stat -c %a "$f" 2>/dev/null || stat -f %Lp "$f")"
	[[ $mode == 440 || $mode == 400 ]] || bad "$f must be mode 0440 (is $mode)"
done
# 32 random bytes, base64 (Nebula refuses anything else; checked here without printing it).
for k in nebula_encryption_key nebula_evidence_signing_key; do
	[[ -r $SECRETS_DIR/$k ]] || continue
	n="$(tr -d '\r\n' <"$SECRETS_DIR/$k" | base64 -d 2>/dev/null | wc -c | tr -d ' ')" || n=0
	[[ $n == 32 ]] || bad "$k must be 32 bytes, base64 encoded (openssl rand -base64 32)"
done
if [[ -e $SECRETS_DIR/nebula.env ]]; then
	log "WARN: $SECRETS_DIR/nebula.env is obsolete (ADR-0018): move SMTP settings to .env and delete it"
fi
[[ ${NEBULA_SMTP_TLS:-starttls} =~ ^(starttls|tls)$ ]] || bad "NEBULA_SMTP_TLS must be starttls or tls in production"
# Keycloak accounts for invitations (ADR-0046): the URL and the client secret come together.
if [[ -n ${NEBULA_KEYCLOAK_ADMIN_URL:-} && ! -s $SECRETS_DIR/nebula_keycloak_provisioner_secret ]]; then
	bad "NEBULA_KEYCLOAK_ADMIN_URL is set but $SECRETS_DIR/nebula_keycloak_provisioner_secret is empty (README section 3)"
fi

[[ "$(compose_files | head -n 1)" == "$DEPLOY_DIR/compose.yaml" ]] || bad "COMPOSE_FILE must start with compose.yaml"

# Shared-host pilot (compose.shared-host.yaml, README "Paylaşılan hostda pilot").
if compose_files | grep -q '/compose\.shared-host\.yaml$'; then
	# Scripts and manual `docker compose` must see the same files: without the override a manual
	# `up` recreates Caddy on the outer proxy's ports and Nebula without its IdP route.
	[[ ${COMPOSE_FILE:-} == *compose.shared-host.yaml* ]] ||
		bad "shared host: set COMPOSE_FILE=compose.yaml:compose.shared-host.yaml in .env (not only NEBULA_COMPOSE_OVERRIDE)"
	net=${NEBULA_SHARED_PROXY_NETWORK:-} alias=${NEBULA_SHARED_PROXY_ALIAS:-nebula-edge}
	if [[ -z $net ]]; then
		bad "shared host: NEBULA_SHARED_PROXY_NETWORK is not set"
	elif ! subnets="$(docker network inspect -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' "$net" 2>/dev/null)"; then
		bad "shared host: docker network '$net' does not exist (is the outer proxy stack running?)"
	else
		# Nebula's Caddy believes X-Forwarded-For from exactly this subnet.
		[[ " $subnets " == *" ${NEBULA_SHARED_PROXY_SUBNET:-unset} "* ]] ||
			bad "shared host: NEBULA_SHARED_PROXY_SUBNET=${NEBULA_SHARED_PROXY_SUBNET:-} is not the subnet of '$net' ($subnets)"
		# A second container answering to the alias would get a share of Nebula's traffic (DNS round robin).
		for id in $(docker network inspect -f '{{range $id, $c := .Containers}}{{$id}} {{end}}' "$net"); do
			[[ "$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' "$id")" != "$PROJECT" ]] || continue
			if docker inspect "$id" | jq -e --arg n "$net" --arg a "$alias" \
				'.[0] | (.Name | ltrimstr("/")) as $name | .NetworkSettings.Networks[$n] | ([$name] + (.Aliases // []) + (.DNSNames // [])) | index($a) != null' >/dev/null; then
				bad "shared host: another container on '$net' already answers to '$alias'"
			fi
		done
	fi
fi

# Same-host pilot backup target (compose.local-s3.yaml, README "Pulsuz yerel backup (pilot)").
if local_s3_enabled; then
	local_s3_paths
	[[ ${COMPOSE_FILE:-} == *compose.local-s3.yaml* ]] ||
		bad "local S3: add compose.local-s3.yaml to COMPOSE_FILE in .env (NEBULA_LOCAL_S3=1 alone starts no backup-s3)"
	[[ ${PGBACKREST_S3_ENDPOINT:-} =~ ^backup-s3(:[0-9]+)?$ ]] ||
		bad "local S3: PGBACKREST_S3_ENDPOINT must be backup-s3:7070 (is '${PGBACKREST_S3_ENDPOINT:-}')"
	[[ ${PGBACKREST_S3_URI_STYLE:-path} == path ]] || bad "local S3: PGBACKREST_S3_URI_STYLE must be path"
	[[ ${PGBACKREST_S3_VERIFY_TLS:-y} == y ]] ||
		bad "local S3: keep PGBACKREST_S3_VERIFY_TLS=y (the CA is local-s3-init.sh's ca.crt)"
	[[ ${RESTORE_TEST_NETWORK:-} == "$PROJECT-backup" ]] ||
		bad "local S3: RESTORE_TEST_NETWORK must be $PROJECT-backup (the restore test reaches backup-s3 only there)"
	ca=${PGBACKREST_S3_CA_FILE:-$LOCAL_S3_TLS/ca.crt}
	for f in "$ca" "$LOCAL_S3_TLS/tls.crt" "$LOCAL_S3_TLS/tls.key"; do
		[[ -s $f ]] || bad "local S3: missing $f (run scripts/local-s3-init.sh)"
	done
	if [[ -s $LOCAL_S3_TLS/tls.crt && -s $ca ]]; then
		openssl verify -CAfile "$ca" "$LOCAL_S3_TLS/tls.crt" >/dev/null 2>&1 ||
			bad "local S3: $LOCAL_S3_TLS/tls.crt is not signed by $ca"
		openssl x509 -noout -checkhost backup-s3 -in "$LOCAL_S3_TLS/tls.crt" | grep -q 'does match' ||
			bad "local S3: tls.crt is not valid for the name backup-s3"
		openssl x509 -noout -checkend $((30 * 86400)) -in "$LOCAL_S3_TLS/tls.crt" >/dev/null ||
			bad "local S3: tls.crt expires within 30 days (local-s3-init.sh --renew)"
	fi
	if [[ -e $LOCAL_S3_TLS/tls.key ]]; then
		[[ "$(stat -c %u:%a "$LOCAL_S3_TLS/tls.key")" == "$LOCAL_S3_UID:400" ]] ||
			bad "local S3: $LOCAL_S3_TLS/tls.key must be owned by uid $LOCAL_S3_UID, mode 0400 (local-s3-init.sh)"
	fi
	bucket_dir="$LOCAL_S3_DATA/${PGBACKREST_S3_BUCKET:-}"
	if [[ ! -d $bucket_dir ]]; then
		bad "local S3: missing bucket directory $bucket_dir (run scripts/local-s3-init.sh)"
	else
		[[ "$(stat -c %u "$LOCAL_S3_DATA")" == "$LOCAL_S3_UID" && "$(stat -c %u "$bucket_dir")" == "$LOCAL_S3_UID" ]] ||
			bad "local S3: $LOCAL_S3_DATA and $bucket_dir must be owned by uid $LOCAL_S3_UID"
		# Same filesystem as the database: a full disk stops Postgres AND its backups.
		avail_pct="$(df --output=pcent "$LOCAL_S3_DATA" | tail -n 1 | tr -dc '0-9')"
		((avail_pct < 80)) || log "WARN: local S3: the filesystem of $LOCAL_S3_DATA is ${avail_pct}% full"
	fi
fi

# Migration to off-site S3 with a second repository (compose.repo2-offsite.yaml).
if compose_files | grep -q '/compose\.repo2-offsite\.yaml$'; then
	for s in pgbackrest_repo2_s3_key pgbackrest_repo2_s3_key_secret; do
		f="$SECRETS_DIR/$s"
		[[ -s $f ]] || { bad "repo2: missing or empty secret $f"; continue; }
		grep -q REPLACE_ME "$f" && bad "$f still contains REPLACE_ME"
		mode="$(stat -c %a "$f")"
		[[ $mode == 440 || $mode == 400 ]] || bad "$f must be mode 0440 (is $mode)"
	done
	[[ ${PGBACKREST_BACKUP_REPO:-} =~ ^[12]$ ]] ||
		bad "repo2: set PGBACKREST_BACKUP_REPO=2 in .env (with two repositories pgBackRest needs --repo for backups)"
fi

compose config --quiet || bad "docker compose config failed"

((fail == 0)) || die "preflight failed"
log "preflight ok"
