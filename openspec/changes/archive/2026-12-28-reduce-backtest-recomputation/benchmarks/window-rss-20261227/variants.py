"""Counterfactuals for the single-owner frozen fixture. Never install in a service."""
def replace(s,key,new):
    assert s.count(key)==1,(key,s.count(key))
    return s.replace(key,new)

def change(s,name,paths,src,directory):
    name=name.removeprefix("meter_")
    flags=set(name.split('_'))
    assert flags <= {'index','drop','exact','reuse'}
    if "index" in flags:
        s=replace(s,'var indexed, oldRows int','''var indexed, oldRows int
            var sharedDays map[time.Time]int
            var sharedN int64''')
        key='m := make(map[time.Time]int, len(current))'
        s=replace(s,key,'''if skipHistory && sharedDays!=nil && len(sharedDays)==len(current) {
                same:=true
                for i:=range current{
                    if pos,ok:=sharedDays[normalizeDate(current[i].TradeDate)]; !ok || pos!=offset+i {
                        same=false
                        break
                    }
                }
                if same{
                    indexed+=len(current)
                    out[code]=sharedDays
                    sharedN++
                    continue
                }
            }
            '''+key)
        s=replace(s,'out[code] = m\n\t}\n\treplaymetrics.Add(ctx, "index_rows"', '''out[code]=m
            if sharedDays==nil && skipHistory && len(m)>0 && len(m)==len(current){sharedDays=m}
        }
        replaymetrics.Add(ctx,"rss_index_shares",sharedN)
        replaymetrics.Add(ctx, "index_rows"''')
    if 'exact' in flags:
        s=replace(s,'bars[code] = append(previous, current...)','''if len(previous)+len(current)>cap(previous) {
              exact:=make([]dommarket.Bar,len(previous)+len(current))
              copy(exact,previous)
              copy(exact[len(previous):],current)
              bars[code]=exact
            }else{
              bars[code]=append(previous,current...)
            }''')
    if flags & {'reuse','drop'}:
        assert ('reuse' in flags) != ('drop' in flags)
        k='history = retainReplayHistory(bars, job.Config.LookbackBars)'
        s=replace(s,k,'''if frozenInput && reuse!=nil{
          history=consumeOwned(bars,job.Config.LookbackBars)
        }else{
          '''+k+'''
        }''')
        lo=s.index('func retainReplayHistory(')
        hi=s.index('\n}',lo)+2
        helper=s[lo:hi].replace('func retainReplayHistory(', 'func consumeOwned(')
        if 'drop' in flags:
            helper=replace(helper,'out[code] = append([]dommarket.Bar(nil), stockBars[start:]...)',
                'out[code] = append([]dommarket.Bar(nil), stockBars[start:]...); delete(bars,code)')
        if 'reuse' in flags:
            helper=replace(helper,'out[code] = append([]dommarket.Bar(nil), stockBars[start:]...)',
                '''n:=copy(stockBars,stockBars[start:])
                clear(stockBars[n:])
                out[code]=stockBars[:n]
                delete(bars,code)''')
        s+='\n'+helper+'\n'
    return s
