# Deduplicate only equal files on APFS, preserving independent copy-on-write inodes.
import os,sys,pathlib,ctypes,stat
src,dst=[pathlib.Path(p)/'openspec' for p in sys.argv[1:]]
clone=ctypes.CDLL(None,use_errno=True).clonefile
n=0
for f in dst.rglob('*'):
    g=src/f.relative_to(dst)
    if f.is_symlink() or not f.is_file() or f.stat().st_size<16384 or not g.is_file() or g.is_symlink(): continue
    if f.stat().st_mode!=g.stat().st_mode or f.read_bytes()!=g.read_bytes():continue
    t=f.with_name(f.name+'.cow')
    if clone(os.fsencode(g),os.fsencode(t),0)!=0: raise OSError(ctypes.get_errno())
    assert t.read_bytes()==f.read_bytes() and t.stat().st_mode==f.stat().st_mode
    os.replace(t,f)
    n+=f.stat().st_size
print(dst,n)
