def accept(rows):
    return (len(rows)==6 and {tuple(r[:2]) for r in rows}=={(str(i),str(i+4)) for i in range(10,16)}
            and len({r[5] for r in rows})==1
            and all(r[2]==100000 and r[3]==1455 and r[4] is True and r[5] and
                    abs(r[6]-r[7])<=1e-6 for r in rows))
