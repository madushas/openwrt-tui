#!/bin/bash
# Fail when the coverage of a safety-critical package drops below its floor.
# The floors are a ratchet: raise one after adding tests, never lower it to
# make a change pass.
set -euo pipefail
cd "$(dirname "$0")/.."

floors=(
	"internal/changes 75"
	"internal/session 45"
	"internal/transport 65"
	"internal/shq 95"
)

status=0
for entry in "${floors[@]}"; do
	set -- $entry
	pkg=$1 floor=$2
	cov=$(go test -cover "./$pkg" 2>&1 | sed -n 's/.*coverage: \([0-9.]*\)% of statements.*/\1/p' | tail -n 1)
	if [ -z "$cov" ]; then
		echo "$pkg: no coverage reported"
		status=1
		continue
	fi
	if awk -v c="$cov" -v f="$floor" 'BEGIN { exit !(c + 0 >= f) }'; then
		echo "$pkg: ${cov}% (floor ${floor}%)"
	else
		echo "$pkg: ${cov}% is below the floor of ${floor}%"
		status=1
	fi
done
exit $status
