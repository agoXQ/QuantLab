# Proposed for batch 02 only. Local self-test uses a synthetic clock.
def await_idle(check, monotonic, sleep, report):
    deadline = monotonic() + 60
    while True:
        w = check()
        remaining = deadline - monotonic()
        if w['free'] and remaining >= 0:
            return w
        j = w['db']
        activity_only = (len(j) == 6 and j[3] > 0 and j[:3]+j[4:] == [0]*5 and
                         not w['busy'] and not w['alerts'] and w['seconds'] >= 1800)
        if remaining <= 0 or not activity_only:
            raise RuntimeError(w)
        report(w)
        sleep(min(3, remaining))

if __name__ == '__main__':
    def test(name, busy_for, allowed, elapsed, **override):
        clock = [0]
        def check():
            active = int(clock[0] < busy_for)
            result = dict(free=not active, busy=[], alerts=[], seconds=3300, db=[0,0,0,active,0,0])
            result.update(override)
            return result
        def wait(n):
            clock[0] += n
        try:
            out = await_idle(check,lambda:clock[0],wait,lambda x:None)
            assert allowed and out['free']
        except RuntimeError:
            assert not allowed
        assert clock[0] == elapsed
        print('PASS',name,'simulated seconds',elapsed)
    test('idle',0,True,0)
    test('brief activity',8,True,9)
    test('timeout',65,False,60)
    test('alert',6,False,0,alerts=['test'])
    test('scheduled maintenance',6,False,0,seconds=1799)
    test('busy service',6,False,0,busy=['active'])
    test('waiting lock',6,False,0,db=[0,0,0,1,0,1])
    test('long transaction',6,False,0,db=[0,0,0,1,1,0])
    test('backtest',6,False,0,db=[1,0,0,1,0,0])
