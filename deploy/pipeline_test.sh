#!/bin/sh
# Runs the steps of github-actions.yml and gitlab-ci.yml as a project that copied them would.
# Usage: sh deploy/pipeline_test.sh <image> <image with a shell>. Needs Docker, yq and Linux, as GitHub's own machines have.
set -eu
image=$1 shell=$2 here=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'docker rm -f harmattan-app >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
mkdir -p "$work/project/test-records"
cd "$work/project"

step() { yq -r ".jobs.$1.steps[] | select(.name == \"$2\") | .run" "$here/deploy/github-actions.yml"; }
script() { yq -r ".$1.script[]" "$here/deploy/gitlab-ci.yml"; }
step records "Check test records" >"$work/records.sh"
step system "Test it with invented patients" >"$work/system.sh"
script health-records >"$work/lab-records.sh"
script health-system >"$work/lab-system.sh"

# expect <exit code> <words that must show> <command>...
expect() {
	code=$1 words=$2 got=0
	shift 2
	"$@" >"$work/out" 2>&1 || got=$?
	if [ "$got" != "$code" ] || ! grep -qF -- "$words" "$work/out"; then
		cat "$work/out"
		echo "FAIL: wanted exit $code and \"$words\", got exit $got from: $*"
		exit 1
	fi
	echo "ok: exit $code, $words"
}
github() {
	: >"$work/summary"
	HARMATTAN=$image GITHUB_STEP_SUMMARY="$work/summary" bash --noprofile --norc -eo pipefail "$1"
}
# The project is copied in, as GitLab does, and the report is copied out.
gitlab() {
	docker rm -f harmattan-lab >/dev/null 2>&1 || true
	docker create -i --name harmattan-lab --network "$2" --add-host app:127.0.0.1 --entrypoint sh "$shell" >/dev/null
	docker cp -q . harmattan-lab:/build
	result=0
	{ echo 'set -e; cd /build'; cat "$1"; } | docker start -ai harmattan-lab || result=$?
	docker cp -q "harmattan-lab:/build/$3" "$work/$3" || true
	docker rm -f harmattan-lab >/dev/null
	return $result
}
app() { docker run -d --rm --name harmattan-app --network host --entrypoint sh "$shell" -c "sleep $1; exec harmattan practice --listen 0.0.0.0:8080 --page-host app" >/dev/null; }

echo "Records"
expect 2 "no health records found" github "$work/records.sh"
docker run --rm "$image" patients -n 1 --seed 5 >test-records/good.json
expect 0 "Nothing to fix" github "$work/records.sh"
expect 0 "Nothing to fix" gitlab "$work/lab-records.sh" none harmattan.xml
cp "$here/docs/exercises/2-id-number.json" test-records/bad.json
expect 1 "::error file=test-records/bad.json,line=" github "$work/records.sh"
grep -q "NG-ID-001" "$work/summary"
expect 1 "NG-ID-001" gitlab "$work/lab-records.sh" none harmattan.xml
grep -q 'failures="1"' "$work/harmattan.xml"
echo '{ broken' >test-records/broken.json
expect 2 "::error title=Harmattan could not check::test-records/broken.json" github "$work/records.sh"

echo "A system that takes a while to start"
app 5
expect 0 "Handled 25 of 25 situations" github "$work/system.sh"
docker rm -f harmattan-app >/dev/null
app 5
expect 0 "Handled 25 of 25 situations" gitlab "$work/lab-system.sh" host harmattan-system.xml
grep -q 'failures="0" errors="0"' "$work/harmattan-system.xml"
echo "Every step works."
