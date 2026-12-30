"""Independent daily calculations. Run with the go test -json TestDailyAudit log."""
import json
import math
import statistics
import sys
from collections import defaultdict
from decimal import Decimal, ROUND_HALF_UP
from pathlib import Path


def money(x):
    return float(x.quantize(Decimal("0.01"), rounding=ROUND_HALF_UP))


def smooth(seq, factor):
    acc = seq[0]
    for x in seq[1:]:
        acc += factor * (x - acc)
    return acc


def parabolic(high, low):
    up = high[2] + low[2] >= high[0] + low[0]
    stop, extreme = (min(low[:3]), max(high[:3])) if up else (max(high[:3]), min(low[:3]))
    speed = .02
    for i in range(3, len(low)):
        turn = 0
        stop += speed * (extreme - stop)
        stop = min(stop, *low[i-2:i]) if up else max(stop, *high[i-2:i])
        if (low[i] < stop if up else high[i] > stop):
            stop, extreme = (max(extreme, high[i]), low[i]) if up else (min(extreme, low[i]), high[i])
            up = not up
            turn = 1 if up else -1
            speed = .02
        elif (high[i] > extreme if up else low[i] < extreme):
            extreme = high[i] if up else low[i]
            speed = min(.2, speed + .02)
    return stop, turn


def calculate(history):
    dates, opens, highs, lows, closes, _, amounts = zip(*history)
    day, o, h, l, c, _, amt = history[-1]
    prev = closes[-2]
    wins = closes[-3:]
    reverse = closes[::-1]
    avg = sum(wins) / 3
    std = statistics.stdev(wins)
    dc = Decimal(str(c))
    ref = closes[dates.index("2024-01-03")] if "2024-01-03" in dates else None
    tip = [(a+b+d)/3 for a,b,d in zip(highs[-3:],lows[-3:],wins)]
    mean = sum(tip)/3
    dev = sum(abs(x-mean) for x in tip)/3
    gains = [x>y for x,y in zip(closes, opens)]
    ranks = sorted(range(1,4), key=lambda offset: -reverse[offset])
    lo = min(range(1,4), key=reverse.__getitem__)
    top = max(highs[-3:])
    low = min(lows[-3:])
    tr = [max(a,d)-min(b,d) for a,b,d in zip(highs[1:],lows[1:],closes)]
    diff = [x-y for x,y in zip(closes[1:],closes)]
    fast = slow = closes[0]
    dif = [0]
    for x in closes[1:]:
        fast = (fast + 2*x)/3
        slow = (slow+x)/2
        dif.append(fast-slow)
    dea = smooth(dif,2/3)
    sar,turn = parabolic(highs,lows)
    held = False
    for price,opening in zip(closes,opens):
        trade = 1 if price>opening and not held else 2 if price<opening and held else 0
        if trade:
            held = trade==1
    distance = gains[::-1].index(True)
    n = next(k for k in range(1,len(closes)+1) if sum(reverse[:k])>=100)
    values = dict(ABS=abs(-c), ACOS=math.acos(c/h), AMO=amt, ASIN=math.asin(c/h), ATAN=math.atan(c),
        BETWEEN=l<=c<=h, CEILING=math.ceil(c+.1), CODE=1, CODELIKE=False, CON2STR=round(c)==5,
        COS=1, DATE=int(day.replace("-",""))-19000000, DTPRICE=money(dc*Decimal(".9")), EXP=1,
        FINDSTR=1, FLOOR=math.floor(c+.3), FRACPART=(c+.5)%1, IFC=max(o,c), IFN=max(o,c),
        INTPART=int(c+.1), ISVALID=1, LN=math.log(c), LOG=math.log10(c), MAX=max(c,o),
        MAX6=h, MIN=min(c,o), MIN6=l, POW=c*c, RANGE=int(l<c<h), REVERSE=-c,
        ROUND=math.floor(c+.2+.5), ROUND2=money(dc+Decimal(".211")), SIN=1, SQRT=c,
        STR2CON=c==5, STRCAT=1, STRCAT6=1, STRCMP=1, STRLEN=1, STRSPACE=1, SUBSTR=1, TAN=1,
        TESTSKIP=c>o, VAR2STR=round(c)==5, VARCAT=1, VARCAT6=1, ZTPRICE=money(dc*Decimal("1.1")),
        AVG=avg, BARSSINCEN=2, BOLL=avg, BOLL_MID=avg, BOLL_DOWN=avg-2*std, BOLL_UP=avg+2*std,
        CCI=(tip[-1]-mean)/(.015*dev), COUNT=sum(gains[-3:]), CROSS=c>o and prev<=opens[-2],
        CROSSDOWN=c<o and prev>=opens[-2], DOWNNDAY=wins[0]<prev<c, EVERY=all(gains[-3:]),
        EXIST=any(gains[-2:]), FINDHIGH=reverse[ranks[1]], FINDHIGHBARS=ranks[1],
        FINDLOW=reverse[lo], FINDLOWBARS=lo, HHV=max(wins), HHVBARS=reverse.index(max(wins)),
        HHVLLV=max(closes[-3:-1]), HOD=1+sum(x>c for x in wins), LLV=min(wins),
        LLVBARS=reverse.index(min(wins)), LOD=1+sum(x<c for x in wins),
        LONGCROSS=c>o and prev<opens[-2] and wins[0]<opens[-3], MA=avg, MULAR=math.prod(wins),
        NDAY=all(gains[-2:]), REF=wins[0], REFDATE=ref, REFV=wins[0], ROC=100*(c/wins[0]-1),
        STD=std, SUM=sum(wins), TFILT=False, TR=tr[-1], UPDOWN=(c>prev)-(c<prev),
        UPNDAY=wins[0]<prev<c, WMA=(wins[0]+2*prev+3*c)/6, WR=100*(top-c)/(top-low),
        EXISTR=any(x>3 for x in wins[:-1]), LAST=all(x>2 for x in wins[:-1]),
        PERCENT_RANK=1, RANK=1, UNIVERSE_AVG=c, AMA=smooth(closes,.25), ATR=smooth(tr,1/3),
        EMA=slow, MACD=dif[-1], MACD_DEA=dea, MACD_HIST=2*(dif[-1]-dea),
        MEMA=smooth(closes,1/3), RSI=100*smooth([max(x,0) for x in diff],1/3)/smooth(list(map(abs,diff)),1/3),
        SAR=sar, SARTURN=turn, TMA=slow/2, BARSLAST=distance, BARSLASTCOUNT=gains[::-1].index(False),
        BARSLASTS=1, BARSSINCE=len(closes)-1, FILTER=(len(closes)-1)%3==0,
        LOWRANGE=next((i for i,x in enumerate(reverse[1:],1) if x<=c),len(reverse)),
        TOPRANGE=next((i for i,x in enumerate(reverse[1:],1) if x>=c),len(reverse)),
        SUMBARS=n, SUMBARSX=n, TFILTER=trade, TTFILTER=trade, VALUEWHEN=reverse[distance],
        DYNAINFO=sum(amounts[-3:]))
    values.update(DMA=values["AMA"],EXPMA=slow,EXPMEMA=slow,MACD_DIF=dif[-1],SMA=values["MEMA"])
    return values


def main():
    rows, expressions, actual = [], {}, {}
    passed = False
    fills, predicted = {}, {}
    for line in Path(sys.argv[1]).open():
        event=json.loads(line)
        if event["Action"]=="fail":
            raise ValueError(event)
        if event["Action"]=="pass" and event.get("Test")=="TestDailyAudit":
            passed=True
        text=event.get("Output","").strip().split(": ")[-1]
        if text.startswith("input "):
            _,day,*fields=text.split()
            rows.append([day,*map(float,fields)])
        elif text.startswith("orders "):
            n=event["Test"].split("/")[-1]
            assert n not in fills
            fills[n]=None if text=="orders none" else (text.split()[1],float(text.split()[2]))
        elif text.startswith("expression "):
            _,name,expr=text.split(" ",2)
            expressions[name]=expr
        elif text.startswith("audit "):
            _,name,day,value=text.split()
            assert (name,day) not in actual
            actual[name,day]=json.loads(value)
    root=Path(__file__).parent
    expected={r.split()[0] for f in ("phase_one","phase_two") for r in (root/(f+".txt")).read_text().splitlines()[:92 if f=="phase_one" else 29]}
    assert passed and len(expected)==121 and expected==set(expressions)
    assert len(rows)==626 and len(actual)==242*121
    errors=defaultdict(list)
    counts=defaultdict(int)
    for i,(day,*_) in enumerate(rows):
        if not day.startswith("2024-"):
            continue
        reference=calculate(rows[:i+1])
        assert reference.keys()==expected
        for name,want in reference.items():
            got=actual[name,day]
            if isinstance(want,bool):
                want=1 if want else None
            if (got!=want and (got is None or want is None or
                (got>0)!=(want>0) or not math.isclose(got,want,abs_tol=1e-6,rel_tol=1e-6))):
                errors[name].append((day,want,got))
            counts[name]+=int(got is not None and got>0)
            if want is not None and want>0 and i+1<len(rows):
                predicted.setdefault(name,(rows[i+1][0],rows[i+1][1]))
    for name,expr in expressions.items():
        assert fills[name]==predicted.get(name),(name,fills[name],predicted.get(name))
        fill="无成交" if fills[name] is None else "%s / %g"%fills[name]
        print(f"|{name}|`{expr}`|{242-len(errors[name])}/242|{counts[name]}|{fill}|")
    failed={name:bad for name,bad in errors.items() if bad}
    for name,bad in failed.items():
        print(name,len(bad),bad[:2],file=sys.stderr)
    if failed:
        sys.exit(1)


if __name__=="__main__":
    main()
