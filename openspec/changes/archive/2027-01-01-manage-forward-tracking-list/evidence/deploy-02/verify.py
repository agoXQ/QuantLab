bk=home/'backups/tracking-715083be-0101-02'
receipt=bk/'receipt.json'
require(checksum(receipt)=='8eaeebe6140b3e2ce30ba2c725154bba565726c8d24b6cbf3851325a695f6b7f','receipt hash')
r=json.loads(receipt.read_text())
require(r['commit']=='715083bed3a89bfcd1b4749dfe269f10043966bf' and r['web']['commit']=='5861ea01db05fdfa9d4bd283f2c9fda5e1c8b608' and r['smoke']=='pass','versions')
require(r['artifact']=='5805a18af32b040ed4aecbb65be5b34178cc470b8c9de3296e49e3be6831c8e6' and r['web']['artifact']=='71cf21f31e86a6a60ec90738f0e5f06294a2c8e383a9ce4de5c15e9d8646d8d9','artifacts')
print(now(),checksum(receipt))
running(r['services'])
for s,h in r['services'].items():print(s,h,run('systemctl','show','-p','NRestarts,ActiveState','quantlab@'+s).decode())
require(cur.resolve()==new and files(old)==json.loads((bk/'web.json').read_text()),'web')
require(b'FORWARD_MONTHLY_ENABLED=true' in P('/proc/'+str(mainpid('backtest'))+'/environ').read_bytes().split(b'\0'),'scheduler process')
for f in ['/opt/quantlab/bin/.ql-tracking-715083be-u5_cmhxg','/opt/quantlab/bin/.ql-tracking-715083be-dvggtf6h','/var/www/quantlab/.current-web-tracking-5861ea01-0101-02','/etc/quantlab-forward/.ql-tracking-715083be-9x4uqode']:
    require(not os.path.lexists(f),'temporary file remaining')
require(not run('docker','ps','-aq','--filter','name=ql-restore-tracking-715083be-02').strip(),'temporary restore remaining')
print('current',cur.resolve(),checksum(cur/'index.html'),'temporary paths absent','bytes free',shutil.disk_usage(home).free)
print(metrics())
print(sql("""select 'admin',owner_id,enabled from forward_contest_admins where enabled;
select 'schedule',revision,checked_at,succeeded_at,problem,missing_day from forward_schedule_state;
select kind,starts,ends,capital,round(extract(epoch from (((starts+time '09:30') at time zone 'Asia/Shanghai')-opened_at))/3600,2) from forward_seasons order by starts;"""))
require(sql("select checked_at>now()-interval '2 minutes' and problem is null and missing_day is null and succeeded_at is not null from forward_schedule_state")=='t','heartbeat')
require(sql("select count(*)=1 and bool_and(owner_id=1) from forward_contest_admins where enabled")=='t','grant')
print('verified')
