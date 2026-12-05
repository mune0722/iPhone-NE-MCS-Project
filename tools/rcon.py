# バニラのサーバーに RCON でコマンドを送る(答え合わせ用)。 RCON_PORT=25704 python3 tools/rcon.py "コマンド" ...(既定 25575)
import os,socket,struct,sys
def pkt(i,t,body): b=struct.pack('<ii',i,t)+body.encode()+b'\0\0'; return struct.pack('<i',len(b))+b
s=socket.create_connection(('127.0.0.1',int(os.environ.get('RCON_PORT','25575')))); s.sendall(pkt(1,3,'test'))
def recv():
    n=struct.unpack('<i',s.recv(4))[0]; d=b''
    while len(d)<n: d+=s.recv(n-len(d))
    return d[8:-2].decode()
recv()
for cmd in sys.argv[1:]:
    s.sendall(pkt(2,2,cmd)); print('>',cmd,'\n ',recv())
