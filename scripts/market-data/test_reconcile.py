import unittest
from decimal import Decimal as D
import datetime as dt
import reconcile as r

day = dt.date(2025,7,8)
halt = ['2025-07-08','sz.000070','8.03','8.03','8.03','8.03','','','0','1']
trade = halt[:6]+['10','80.3','1','0']
idx = [*trade[:1],'sh.000300',*trade[2:8]]

class Rules(unittest.TestCase):
    def test_bars(self):
        self.assertEqual(r.parse(trade,'sz.000070')[1][4],10)
        for bad in (trade[:3]+['6']+trade[4:],halt[:6]+['8','','0','1'],trade[:6]+['NaN']+trade[7:],trade[:-1]+['2'],idx):
            with self.assertRaises(ValueError):
                r.parse(bad,'sz.000070')
    def test_gap(self):
        b=r.parse(trade,'sz.000070')[1]
        self.assertEqual(r.check(b,None,{},None),'GAP_OBSERVED')
        self.assertEqual(r.check(b,b[:6],{},None),'MATCH')
        self.assertEqual(r.check(b,b[:4]+(15,80),{},None),'CONFLICT')
    def test_status(self):
        b=r.parse(halt,'sz.000070')[1]
        self.assertEqual(r.check(b,None,{},D('8.03')),'HALT_OBSERVED')
        self.assertEqual(r.check(b,None,{'suspend_d':{'suspend_type':'S'}},D('8.03')),'HALT_MATCH')
        self.assertEqual(r.check(b,None,{'suspend_d':{'suspend_type':'S','suspend_timing':'10:00'}},D('8.03')),'CONFLICT')
        self.assertEqual(r.check(b,None,{},D('8.02')),'CONFLICT')
    def test_index(self):
        b=r.parse(idx,'sh.000300')[1]
        self.assertEqual(r.check(b,None,{},None),'INDEX_OBSERVED')
        self.assertEqual(r.check(b,None,{'index_daily':{'close':'8.03'}},None),'INDEX_MATCH')
        self.assertEqual(r.check(b,None,{'index_daily':{'close':'8.08'}},None),'CONFLICT')
    def test_history(self):
        self.assertEqual(r.classify(None,None,{},None),'MISSING')
        self.assertEqual(r.classify(None,trade,{},None),'SOURCE_MISSING')
        self.assertNotIn("UPDATE public.",r.DDL)
        self.assertIn("CREATE VIEW bao_history_v1",r.DDL)

    def test_trade_conflicts_and_timing(self):
        b=r.parse(trade,'sz.000070')[1]
        self.assertEqual(r.check(b,None,{'suspend_d':{'suspend_timing':'13:00'}},None),'INTRADAY_EVENT')
        self.assertEqual(r.check(b,None,{'stock_st':{}},None),'CONFLICT')
        ref={'daily':dict(open='8.03',high='8.03',low='8.03',close='8.03',vol='0.10',amount='0.0803')}
        self.assertEqual(r.check(b,None,ref,None),'GAP_MATCH')
        ref['daily']['vol']='10'
        self.assertEqual(r.check(b,None,ref,None),'CONFLICT')

    def test_source_guard(self):
        class Source:
            error_code='0'
            fields='date,code,open,high,low,close,volume,amount,tradestatus,isST'.split(',')
            def query_history_k_data_plus(self,*args,**kwargs):
                assert kwargs['adjustflag']=='3'
                return self
            def next(self):
                return True
            def get_row_data(self):
                return trade
        with self.assertRaisesRegex(ValueError,'duplicate'):
            r.fetch(Source(),'sz.000070',day,day)

class GapBreakdown(unittest.TestCase):
    def test_reasons_partition(self):
        full = {'suspend_d': {'suspend_type': 'S'}}
        cases = [('MISSING', full, 'HALT_UNCONFIRMED'),
                 ('MISSING', {}, 'NO_OBSERVATION'),
                 ('CONFLICT', full, 'CONFLICT'),
                 ('HALT_MATCH', full, 'VERIFIED_HALT'),
                 ('CONFLICT', {'suspend_d': {'suspend_type':'S','suspend_timing':'10:00'}}, 'INTRADAY'),
                 ('HALT_OBSERVED', full, 'HALT_UNCONFIRMED')]
        for verdict, ref, expected in cases:
            self.assertEqual(r.gap_reason(verdict,ref),expected)

    def test_synthetic_gap_ledger(self):
        # Deliberately leave 67 sessions without an event. A suspension
        # revision by itself must never generate a verified halt.
        from collections import Counter
        events = {i: {'suspend_d': {'suspend_type':'S'}} for i in range(2994)}
        counts = Counter(r.gap_reason(r.classify(None,None,events.get(i,{}),None),
                                      events.get(i,{})) for i in range(3061))
        self.assertEqual(counts, {'HALT_UNCONFIRMED':2994, 'NO_OBSERVATION':67})

class HaltChain(unittest.TestCase):
    def test_daily_conflict(self):
        b = r.parse(halt,'sz.000070')[1]
        ref = {'suspend_d':{'suspend_type':'S'}, 'daily':{'vol':1}}
        self.assertEqual(r.check(b,None,ref,D('8.03')), 'CONFLICT')
