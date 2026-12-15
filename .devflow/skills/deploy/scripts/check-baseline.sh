#!/bin/sh
# Run from a release checkout. Arguments must be full, immutable commit IDs.
set -eu
test "$#" = 2 || { echo "usage: $0 candidate_sha reviewed_dev_sha" >&2; exit 2; }
for sha in "$@"; do
    test "$(git rev-parse --verify --end-of-options "$sha^{commit}")" = "$sha" || exit 2
done
old=$(git rev-parse --verify -q refs/remotes/origin/dev || :)
git fetch --no-tags origin refs/heads/dev:refs/remotes/origin/dev || exit 4
latest=$(git rev-parse --verify refs/remotes/origin/dev)
printf 'old=%s dev=%s candidate=%s reviewed=%s\n' "$old" "$latest" "$1" "$2"
for previous in "$old" "$2"; do
    test -z "$previous" || git merge-base --is-ancestor "$previous" "$latest" || {
        echo "dev history changed or incomplete; investigate" >&2
        exit 4
    }
done
if test "$latest" != "$2" || ! git merge-base --is-ancestor "$latest" "$1"; then
    echo "integrate latest dev and repeat verification" >&2
    exit 3
fi
