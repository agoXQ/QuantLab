test "$(hostname)" = VM-0-11-ubuntu
exec 8<>/run/quantlab-install.lock;flock -n 8
exec 9<>/run/quantlab-release.lock;flock -n 9
dir=/opt/quantlab/backups/bt-3172430-20261228-02
cd "$dir"
test "$(pwd -P)" = "$dir"
running backtest "$bt" "$new_bt"; running mcp "$mcp" "$new_mcp"
sha256sum -c original.sha
test "$(stat -c %d:%i release.tar)" = 64514:1317155
test "$(stat -c %d:%i unpack)" = 64514:1317156
hash_check release.tar 2b095cda60e74e73153b6c7e80d9264b37d255d99bd16456365ca35af84fcbbb
hash_check unpack/dist/backtest "$new_bt"
hash_check unpack/dist/mcp "$new_mcp"
hash_check unpack/deploy/production/mcp/internal.conf "$new_route"
hash_check unpack/app/backtest/migrations/0006_preflight_delivery.sql "$migration"
test "$(find unpack -type f |wc -l)" -eq 4
test -z "$(find unpack release.tar ! -type d ! -type f -print)"
test -z "$(find unpack release.tar -type f -links +1 -print)"
! grep -Fq "$dir/" /proc/self/mountinfo || exit 1
test -z "$(docker inspect -f '{{range .Mounts}}{{println .Source}}{{end}}' $(docker ps -aq) |grep -F "$dir" || true)"
if lsof -t -- release.tar unpack/dist/backtest unpack/dist/mcp unpack/deploy/production/mcp/internal.conf unpack/app/backtest/migrations/0006_preflight_delivery.sql |grep -q .; then exit 1;fi
python3 - <<'PY'
from pathlib import Path
import os
root=Path.cwd()
def hit(p):return p==root/'release.tar' or p==root/'unpack' or root/'unpack' in p.parents
for p in [Path('/opt/quantlab/current'),Path('/etc/nginx/conf.d/quantlab-mcp.conf'),Path('/opt/quantlab/bin/backtest'),Path('/opt/quantlab/bin/mcp')]:
 assert not hit(p.resolve())
for p in Path('/proc').glob('[0-9]*'):
 for link in (p/'exe',p/'cwd',*list((p/'fd').glob('*'))):
  try:assert not hit(Path(os.readlink(link)))
  except (OSError,FileNotFoundError):pass
PY
df -B1 .
unlink unpack/dist/backtest
unlink unpack/dist/mcp
unlink unpack/app/backtest/migrations/0006_preflight_delivery.sql
unlink unpack/deploy/production/mcp/internal.conf
rmdir unpack/app/backtest/migrations unpack/app/backtest unpack/app unpack/deploy/production/mcp unpack/deploy/production unpack/deploy unpack/dist unpack
unlink release.tar
test ! -e release.tar && test ! -e unpack
df -B1 .
sha256sum -c original.sha
running backtest "$bt" "$new_bt";running mcp "$mcp" "$new_mcp"
public_check;date -Is
