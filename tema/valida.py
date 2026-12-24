import struct,sys
def u(b,o,f='<I'): return struct.unpack_from(f,b,o)[0]
def x(b):
    r=0
    for (w,) in struct.iter_unpack('<I',b): r^=w
    return r
def valida(p):
    b=open(p,'rb').read();s=u(b,0);e=[]
    def c(ok,m):
        if not ok: e.append(m)
    c(len(b)%4==0,'tamanho');c(s%16384==0 and s<len(b),'inicio da config')
    c(u(b,4)==x(b[:4]+b[8:-4]),'checksum do arquivo');c(u(b,s+32)==0x494d4841,'magic');c(u(b,s+260)==0x5A010a13,'versao')
    c((u(b,s+264,'<H'),u(b,s+266,'<H'))==(240,240),'tela');c(u(b,s+36)==len(b)-8,'TotalSize');c(u(b,len(b)-4)==0xA55A5AA5,'rodape')
    n=u(b,s+74,'<H');t=s+284+u(b,s+72,'<H')
    for i in range(n):
        o,z,k=struct.unpack_from('<III',b,t+56*i)
        c(s+o+z<=len(b) and (0xA55A5AA5^x(b[s+o:s+o+z]))==k,f'pagina {i}')
    print(p.split('/')[-2],len(b),'paginas',n,'OK' if not e else e);return not e
sys.exit(0 if all([valida(p) for p in sys.argv[1:]]) else 1)
