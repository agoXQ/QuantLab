"""Final paired trials. The additional resident set sampler only runs beside the diagnostic probes."""
import ctypes
import struct
import threading
import paired as bench
from paired import Monitor, container, here, js, sys, time


class Coupled:
    def __init__(self, meter, folder):
        self.meter = meter
        self.folder = folder

    def rss(self, pid):
        buf = ctypes.create_string_buffer(256)
        lib = ctypes.CDLL('/usr/lib/libproc.dylib', use_errno=True)
        with (self.folder/'rss.csv').open('x') as dst:
            print('ns,rss',file=dst)
            while not self.done.is_set():
                t = time.time_ns()
                if lib.proc_pidinfo(pid, 4, 0, buf, len(buf)) >= 16:
                    print(t, struct.unpack_from('=Q', buf, 8)[0], sep=',', file=dst)
                self.done.wait(.004)

    def start(self, pids):
        pid, = pids
        self.done = threading.Event()
        self.thread = threading.Thread(target=self.rss, args=(pid,), daemon=True)
        self.thread.start()
        return self.meter.start(pids)

    def finish(self, *args):
        self.done.set()
        self.thread.join()
        return self.meter.finish(*args)

    def dbio(self, names):
        return self.meter.dbio(names)


def measured(meter,folder,plan,pair,order,kind,variant):
    if kind != 'plain':
        meter = Coupled(meter,folder/(folder.name+'_'+kind+str(pair)+variant[0]))
    original(meter,folder,plan,pair,order,kind,variant)


if __name__=='__main__':
    build, disabled = sys.argv[1:3]
    original = bench.run
    bench.run = measured
    with Monitor(container) as meter:
        bench.paired(meter,'forced',build,'attribution',disabled,['forced'],1)
        bench.paired(meter,'final',build,'final',disabled)
        result = js(here/'final/report.json')
        assert result['status'] != 'blocked', result['failures']
        if result['needs_followup']:
            bench.paired(meter,'follow',build,'final',disabled)
