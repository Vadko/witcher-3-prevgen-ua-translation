import struct, zlib
def toc(path):
    with open(path,'rb') as fh:
        h=fh.read(0x20); tocsize=struct.unpack_from('<I',h,16)[0]
        t=fh.read(tocsize)
    out=[]
    for i in range(0,len(t)-0x13f,0x140):
        e=t[i:i+0x140]; name=e[:256].split(b'\0')[0].decode('latin1')
        if not name: continue
        size,zsize,off=struct.unpack_from('<III',e,276)
        comp=struct.unpack_from('<I',e,316)[0]
        out.append((name,size,zsize,off,comp))
    return out
def extract(path,entry):
    name,size,zsize,off,comp=entry
    with open(path,'rb') as fh:
        fh.seek(off); d=fh.read(zsize)
    if comp==0: return d
    if comp==1: return zlib.decompress(d)
    if comp in (4,5):
        import lz4.block; return lz4.block.decompress(d,uncompressed_size=size)
    if comp==2:
        import snappy; return snappy.decompress(d)
    raise Exception('comp %d'%comp)
