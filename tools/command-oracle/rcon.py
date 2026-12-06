import socket, struct, sys
def pk(i, t, b):
    d = struct.pack('<ii', i, t) + b.encode() + b'\0\0'
    return struct.pack('<i', len(d)) + d
class R:
    def __init__(s, port, pw='test'):
        s.s = socket.create_connection(('127.0.0.1', port)); s.s.sendall(pk(1, 3, pw)); s.read()
    def read(s):
        n = struct.unpack('<i', s.recvall(4))[0]; d = s.recvall(n); return d[8:-2].decode()
    def recvall(s, n):
        b = b''
        while len(b) < n:
            c = s.s.recv(n - len(b))
            if not c: raise EOFError
            b += c
        return b
    def cmd(s, c):
        s.s.sendall(pk(2, 2, c)); return s.read()
if __name__ == '__main__':
    r = R(int(sys.argv[1]))
    for c in sys.argv[2:]: print(repr(c), '→', repr(r.cmd(c)))
