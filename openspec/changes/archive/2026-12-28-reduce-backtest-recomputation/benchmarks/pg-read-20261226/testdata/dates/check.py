import tempfile
from query import *
from extra import variants as queries
refs={}
for variant in sys.argv[1:]:
    with tempfile.TemporaryFile("w+") as f:
        f.write('BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;\n')
        for q in queries(variant):
            f.write("COPY ("+q+") TO STDOUT;SELECT 'break';\n")
        f.write("COMMIT;\n")
        f.seek(0)
        pg=sp.Popen(cmd,stdin=f,stdout=sp.PIPE)
        chk=sp.Popen(["./compare",variant],stdin=pg.stdout,stdout=sp.PIPE,text=True)
        pg.stdout.close()
        line=chk.communicate()[0].strip()
        assert pg.wait()==0 and chk.returncode==0,variant
        print(line,flush=True)
        kind=variant.startswith('pre')
        result=line.split()[-2:]
        assert refs.setdefault(kind,result)==result,variant
print('OK',len(sys.argv)-1)
