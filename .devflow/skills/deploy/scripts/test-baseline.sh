#!/bin/sh
set -eu
guard="$(cd "$(dirname "$0")" && pwd)/check-baseline.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid
git init -q --bare "$tmp/origin"
git init -q -b dev "$tmp/work"
cd "$tmp/work"
git remote add origin "$tmp/origin"
git commit -qm base --allow-empty
base=$(git rev-parse HEAD)
git push -q origin dev
git switch -qc topic
echo feature >feature
git add feature
git commit -qm feature
topic=$(git rev-parse HEAD)
echo keep >local
if ! sh "$guard" "$topic" "$base"; then echo "expected fresh candidate to pass" >&2; exit 1; fi
git clone -q -b dev "$tmp/origin" "$tmp/parallel"
git -C "$tmp/parallel" commit -qm parallel --allow-empty
git -C "$tmp/parallel" push -q origin dev
expect() {
    status=0
    sh "$guard" "$2" "$3" || status=$?
    test "$status" = "$1"
}
expect 3 "$topic" "$base"
git switch -qc integrated origin/dev
latest=$(git rev-parse HEAD)
git cherry-pick -x "$topic"
new=$(git rev-parse HEAD)
expect 3 "$new" "$base"
expect 0 "$new" "$latest"
git --git-dir="$tmp/origin" update-ref refs/heads/dev "$base"
expect 4 "$new" "$latest"
expect 4 "$new" "$latest"
test "$(cat local)" = keep
test "$(git rev-parse HEAD)" = "$new"
