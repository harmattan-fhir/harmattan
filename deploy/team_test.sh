#!/bin/sh
# Signs in to a team page and uses it, as people would. The page must have one manager, made from HARMATTAN_FIRST_PASSWORD.
# Usage: sh deploy/team_test.sh http://localhost:4880 [kept]
# With "kept" it looks for the history an earlier run left.
set -eu
at=$1
fail() { echo "Failed: $1" >&2; exit 1; }
# The password goes in on standard input, so it is not in the list of running programs.
as_manager() { printf 'user = "manager:%s"\n' "$HARMATTAN_FIRST_PASSWORD" | curl -s -K - "$@"; }
status() { "$@" -o /dev/null -w '%{http_code}'; }

test "$(status curl -s "$at/")" = 401 || fail "it opened without a sign-in"
test "$(status curl -s -u manager:wrong "$at/")" = 401 || fail "it took a wrong password"
test "$(status as_manager "$at/")" = 200 || fail "the manager could not sign in"
if [ "${2-}" != kept ]; then
	record='{"resourceType":"Patient","name":[{"family":"Inventedname"}],"birthDate":"2026-01-01"}'
	as_manager -H 'Content-Type: application/json' -d "$record" "$at/api/check" | grep -q '"answer"' || fail "a record was not checked"
fi
history=$(as_manager "$at/api/history")
echo "$history" | grep -q '"who":"manager","did":"checked records"' || fail "the check is not in the history"
if echo "$history" | grep -q Inventedname; then fail "the history holds part of a record"; fi
echo "The team page works."
