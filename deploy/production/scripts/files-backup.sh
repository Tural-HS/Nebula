#!/usr/bin/env bash
# Nightly encrypted off-site backup of the uploaded files (README 4.1), plus metrics for alerting.
#
#   sudo ./scripts/files-backup.sh           # backup, then drop old snapshots
#   sudo ./scripts/files-backup.sh check     # also re-reads a part of the stored data (weekly)
#   sudo ./scripts/files-backup.sh snapshots
#
# Settings: /etc/nebula/restic.env. Secrets: restic_password and restic_aws (an AWS credentials file)
# in the secrets directory. Scheduled by systemd/nebula-files-backup.timer.
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
load_env

cmd=${1:-run}
env_file=${NEBULA_RESTIC_ENV_FILE:-/etc/nebula/restic.env}
image=restic/restic:0.20.0@sha256:93999df80d4ac6cb148e82d2ef1fe6a81996f17ff535e772723538211b31555a
[[ -r $env_file ]] || die "missing $env_file (README 4.1)"

restic() { # restic [-v volume] arguments
	local -a opts=()
	if [[ $1 == -v ]]; then opts=("$1" "$2"); shift 2; fi
	docker run --rm --env-file "$env_file" --cap-drop ALL --cap-add DAC_READ_SEARCH --security-opt no-new-privileges \
		-v "$SECRETS_DIR/restic_password:/run/secrets/restic_password:ro" \
		-v "$SECRETS_DIR/restic_aws:/run/secrets/restic_aws:ro" \
		"${opts[@]}" "$image" --no-cache "$@"
}

emit_metrics() { # emit_metrics ok
	local last
	last="$(sed -n 's/^nebula_files_backup_last_success_timestamp_seconds //p' "$TEXTFILE_DIR/files_backup.prom" 2>/dev/null || true)"
	if [[ $1 == 1 ]]; then last=$(date +%s); fi
	{
		echo '# HELP nebula_files_backup_last_run_success 1 if the last backup of the uploaded files succeeded.'
		echo '# TYPE nebula_files_backup_last_run_success gauge'
		echo "nebula_files_backup_last_run_success $1"
		echo '# TYPE nebula_files_backup_last_success_timestamp_seconds gauge'
		echo "nebula_files_backup_last_success_timestamp_seconds ${last:-0}"
	} | write_metrics files_backup
}

run() {
	local volume
	volume="$(docker volume ls -q --filter "label=com.docker.compose.project=$PROJECT" --filter label=com.docker.compose.volume=attachments)"
	[[ -n $volume && $volume != *$'\n'* ]] || { log "attachments volume of $PROJECT not found"; return 1; }
	restic -v "$volume:/data:ro" backup /data --host nebula --tag attachments || return 1
	# At least as long as the database's recovery window (4 weekly full backups).
	restic forget --host nebula --tag attachments --keep-daily 14 --keep-weekly 8 --prune || return 1
	if [[ $cmd == check ]]; then restic check --read-data-subset=20% || return 1; fi
}

case $cmd in
run | check)
	take_lock 3600
	if run; then
		emit_metrics 1
		log "files backup ok"
	else
		emit_metrics 0
		die "files backup failed"
	fi
	;;
snapshots) restic snapshots --tag attachments ;;
*) die "usage: files-backup.sh [run|check|snapshots]" ;;
esac
