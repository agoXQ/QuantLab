# Instrumentation inserted in a temporary copy of the reference compiler.
replace('runtime.ReadMemStats(&endMem)', '''runtime.ReadMemStats(&endMem)
    row["gc_cycles"] = endMem.NumGC-startMem.NumGC''')
s=s.replace('if strings.HasSuffix(k, "_peak_bytes")','if strings.HasSuffix(k, "_peak_bytes") || strings.HasSuffix(k, "_peak")')
if root.name.endswith('-3172430-test-11'):
    replace('c := b.counters()', '''b.mu.Lock()
    var reads []replaymetrics.ReadEvidence
    for _,counter:=range b.observed {reads=append(reads,counter.Reads()...)}
    row["reads"]=reads
    b.mu.Unlock()
    c := b.counters()''')
