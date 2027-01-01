fds=locks()
receipt=bk/'receipt.json'
require(checksum(receipt)=='187d7e77b4841d95260c79901d42ec901ee5be4fe9154ea666e54a1f316f21a4','receipt')
proof=json.loads(receipt.read_text())
require(proof['commit']=='d31ecca24af1397c0425de6a2261efa48165fc79' and proof['web']['commit']=='7259c8c1469c9649bce7efe3b765df0f7748489b' and proof['smoke']=='pass','commits')
print(proof)
updated=proof['services']
fm={'index.html':'2867c341be47d56445c9a6e478da281d2a36bdcb024ae023c9bc113043b52ab4'}
running(updated)
grpc()
webcheck()
require(sql("select exists(select from pg_stat_activity where usename='ql_user_reset_runtime' and datname=current_database())")=='t','runtime')
require(files(old)==json.loads((bk/'web.json').read_text()),'backup')
require(checksum(ng)=='bdf2c07d3f6e0d4402acbde30e0a3e2e5604664f210c33d2b10bc6d338ef31d6','proxy')
require(yaml.safe_load(cfg.read_text())['Postgres']['AutoMigrate']==False,'config')
run('nginx','-t')
for p in ["/etc/nginx/conf.d/.ql-reset-d31ecca2-bpmq_b9b","/opt/quantlab/config/.ql-reset-d31ecca2-us_gnkt5","/opt/quantlab/bin/.ql-reset-d31ecca2-juhye6jx","/opt/quantlab/bin/.ql-reset-d31ecca2-kiatsqos","/var/www/quantlab/.current-web-reset-7259c8c1-0101-01"]:require(not os.path.lexists(p),'temp')
print('original receipt, processes, grpc, role, policy off, nginx, dashboard, health, current, old web, 5 temporary names absent PASS')
print(now(),cur.resolve(),shutil.disk_usage(home).free)
for s in expected:
    print(s,mainpid(s),checksum(binary(s)),run('systemctl','show','-p','NRestarts','--value','quantlab@'+s).decode().strip())
    logs=run('journalctl','--since','2027-01-01 19:55:13','-u','quantlab@'+s,'--no-pager','-p','err','-o','cat')
    print('error-priority lines',len(logs.splitlines()))
print('failed units',run('systemctl','list-units','quantlab@*','--state=failed','--no-legend','--no-pager').decode().strip() or 'none')

