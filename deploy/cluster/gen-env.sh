#!/bin/sh
# Writes deploy/cluster/.env with new secrets. The file is ignored by git. It
# does not overwrite one that exists: losing AIIOT_MASTER_KEY makes everything
# sealed with it unreadable.
set -eu
out="${1:-$(dirname "$0")/.env}"
[ ! -e "$out" ] || { echo "$out exists; nothing changed" >&2; exit 0; }
umask 077
hex() { openssl rand -hex 24; }
{
	echo "POSTGRES_PASSWORD=$(hex)"
	echo "NATS_PASSWORD=$(hex)"
	echo "REDIS_PASSWORD=$(hex)"
	echo "S3_ACCESS_KEY=aiiot$(openssl rand -hex 6)"
	echo "S3_SECRET_KEY=$(hex)"
	echo "AIIOT_MASTER_KEY=$(openssl rand -base64 32)"
	echo "AIIOT_JWT_SECRET=$(openssl rand -base64 32)"
	echo "LOAD_ADMIN_PASSWORD=$(hex)"
} >"$out"
echo "wrote $out"
