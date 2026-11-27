import struct,sys
K=struct.unpack('<4I',bytes.fromhex('CABAA5CA6D8A2ABCBA9E5ACACA8BB89B'))
def enc(b):
    v0,v1=struct.unpack('<2I',b); s=0
    for _ in range(32):
        s=(s+0x9E3779B9)&0xffffffff
        v0=(v0+(((v1<<4)+K[0])^(v1+s)^((v1>>5)+K[1])))&0xffffffff
        v1=(v1+(((v0<<4)+K[2])^(v0+s)^((v0>>5)+K[3])))&0xffffffff
    return struct.pack('<2I',v0,v1)
def frame(plain):
    p=plain.ljust(64,b'\0'); return b''.join(enc(p[i:i+8]) for i in range(0,64,8))
if __name__=='__main__':
    print(frame(bytes.fromhex('0601230001'))[:16].hex())
    for a in sys.argv[1:]: print(frame(bytes.fromhex(a)).hex())
