set -euo pipefail
umask 077
test "$(hostname)" = VM-0-11-ubuntu
d=$(mktemp -d /tmp/ql-preview-ro.XXXXXXXX)
cleanup() { rm -f -- "$d/preview"; rmdir -- "$d"; echo "DIAG binary_removed"; }
trap cleanup EXIT
gzip -dc > "$d/preview"
echo "f4459d8c8dcc3618e720b582efbc25c06656e40c7f3aad3fedab8714bd5f8faa  $d/preview" | sha256sum -c --status
chgrp quantlab "$d" "$d/preview"
chmod 0510 "$d"
chmod 0550 "$d/preview"
test "$(awk '/^MemAvailable:/{print $2}' /proc/meminfo)" -gt 900000
pid=$(docker inspect -f '{{.State.Pid}}' quantlab-production-postgresql-1)
test -S "/proc/$pid/root/run/postgresql/.s.PGSQL.5432"
ulimit -c 0
systemd-run --quiet --scope -p MemoryMax=450M -p CPUQuota=110% timeout -k 4 50 unshare --net bash -ec '
 cd "/proc/$1/root/run/postgresql"
 exec nice -n 12 setpriv --reuid=nobody --regid=quantlab --clear-groups --no-new-privs env -i TMPDIR=/dev/shm QL_RETIRED_SHA=c7d3e805848a2c946881468a70ff396ca57b49c26a8a9fa781e76f3601067942 GOMAXPROCS=2 GOMEMLIMIT=275MiB GOTRACEBACK=none "$2/preview"
' _ "$pid" "$d" | awk '/^DIAG /{print;fflush()}'
