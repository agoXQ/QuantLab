import json
import unittest
from pathlib import Path
class Dashboard(unittest.TestCase):
    def test_provisioned(self):
        dashboards=[json.loads(p.read_text()) for p in Path('dashboards').glob('*.json')]
        self.assertIn('quantlab-tasks',[d['uid'] for d in dashboards])
        self.assertIn('quantlab-backtests',[d['uid'] for d in dashboards])
        d=next(d for d in dashboards if d['uid']=='quantlab-backtests')
        self.assertEqual(d['refresh'],'30s')
        self.assertEqual(len({p['id'] for p in d['panels']}),len(d['panels']))
        text=json.dumps(d)
        for k in ['workers_active','workers_configured','queued','delayed','oldest_wait_seconds','duration_seconds_bucket','0.95','0.5','finished_total','failures_total','last_success_seconds','rss_bytes','db_waiting','quantlab-loki','quantlab-backtest-window']:
            self.assertIn(k,text)
        for k in ['stock_code','owner_id','formula','job_id']:
            self.assertNotIn(k,text)
    def test_timer(self):
        self.assertTrue(Path('quantlab-backtests.timer').exists())
        self.assertIn('15s',Path('quantlab-backtests.timer').read_text())
    def test_exact_totals(self):
        from backtest_window import window
        events=[[9,'wide','FAILED',1],[10,'wide','COMPLETED',3],[11,'wide','FAILED',1],[15,'wide','CANCELLED',1],[20,'wide','FAILED',2],[12,'fixed','FAILED',3]]
        self.assertEqual(window(events,10,20,'wide'),dict(completed=3,failed=1,cancelled=1,success_ratio=.75))
        self.assertIsNone(window([],10,20,'all')['success_ratio'])
    def test_sampler(self):
        import backtest_snapshot as sampler
        self.assertTrue(hasattr(sampler,'render'))
        text=sampler.render([['backtest',3,3]], [['wide',1,301,1,3]], [[100,'wide','COMPLETED',3]], [], [['wide','execution',5,3]], 120,2,1)
        self.assertIn('workers_active{worker_instance="backtest"} 3',text)
        self.assertIn('le="5"} 3',text)
        self.assertIn('le="1"} 0',text)
        self.assertIn('queued{pool_type="fixed"} 0',text)

    def test_multi_instance(self):
        from backtest_snapshot import render
        d=json.loads(Path("dashboards/quantlab-backtests.json").read_text())
        var=next(v for v in d['templating']['list'] if v['name']=='worker_instance')
        self.assertEqual(var['type'],'query')
        self.assertIn('worker_instance',str(var['query']))
        text=render([['primary',3,3],['overflow',1,0]],[['wide',1,301,1,3]],[],[],[],120,2,1)
        self.assertIn('workers_configured{worker_instance="overflow"} 1',text)
        self.assertIn('workers_active{worker_instance="primary"} 3',text)
        self.assertEqual(text.count('queued{pool_type="wide"} 1'),1)
        self.assertNotIn('sensitive',render([['sensitive@example.net',1,1]],[],[],[],[],120,1,1))

    def test_read_only_instant_api(self):
        from unittest.mock import patch
        from backtest_window import HTTPServer, Instant
        from threading import Thread
        from http.client import HTTPConnection
        from urllib.parse import urlencode
        import time
        server=HTTPServer(('127.0.0.1',0),Instant)
        now=int(time.time())
        t=Thread(target=server.serve_forever,daemon=True)
        t.start()
        try:
            payload=[[now*1000-5000,'wide',s,n] for s,n in [('COMPLETED',3),('CANCELLED',1),('FAILED',1)]]
            def post(expr,age=0):
                with patch.object(Path,'read_text',return_value=json.dumps([now-age,payload])):
                    conn=HTTPConnection(*server.server_address,timeout=3)
                    conn.request('POST','/api/v1/query',urlencode({'query':expr}))
                    response=conn.getresponse()
                    body=response.read()
                    conn.close()
                    return response.status,json.loads(body)['data']['result'] if response.status==200 else None
            selector='outcomes_success_ratio{start="%d",end="%d",pool=".*"}'%((now-10)*1000,now*1000)
            self.assertEqual(post(selector)[1][0]['value'][1],'0.75')
            self.assertEqual(post(selector,61),(200,[]))
            self.assertEqual(post('up')[0],400)
        finally:
            server.shutdown()
            server.server_close()
            t.join()
