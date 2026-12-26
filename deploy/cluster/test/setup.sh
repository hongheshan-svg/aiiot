#!/bin/sh
# Prepares a test cluster: the tenant with a character and the fake vendors of
# the demo build, and the administrator of the drills and the load tool.
set -eu
cd "$(dirname "$0")/.."
compose() {
	docker compose -p "${PROJECT:-aiiot-cluster-test}" --env-file "${ENV_FILE:-.env}" -f compose.yaml -f test/compose.test.yaml "$@"
}
# What is done already is left as it is; any other failure ends the script.
once() {
	if ! out="$(compose exec -T -e LOAD_ADMIN_PASSWORD="$password" aiiotd-1 aiiotd "$@" --config /etc/aiiot/aiiot.yaml 2>&1)"; then
		case "$out" in
		*"already"*) ;;
		*) echo "$out" >&2; exit 1 ;;
		esac
	fi
}
password="$(sed -n 's/^LOAD_ADMIN_PASSWORD=//p' "${ENV_FILE:-.env}")"
once setup --locale en-US
once account create --username load.admin --role tenant_admin --password-env LOAD_ADMIN_PASSWORD
