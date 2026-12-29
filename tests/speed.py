import socket,time,threading,os

def speed(port):
    with socket.socket() as listener:
        listener.bind(('127.0.0.1',0))
        listener.listen()
        listener.settimeout(15)
        def connect():
            c=socket.create_connection(('127.0.0.1',port),10)
            c.sendall(bytes.fromhex('050102010375736208')+b'12345678'+bytes.fromhex('050100017f000001')+listener.getsockname()[1].to_bytes(2,'big'))
            f=c.makefile('rb')
            assert f.read(14)==bytes.fromhex('0502010005000001000000000000')
            f.close()
            return c
        # Fill one downstream window and keep it stalled across lane reuse.
        blocked,peer=connect(),listener.accept()[0]
        blocked.setsockopt(socket.SOL_SOCKET,socket.SO_RCVBUF,4096)
        def stall():
            peer.settimeout(8)
            try: peer.sendall(bytes(8*1024*1024))
            except OSError: pass
        stalled=threading.Thread(target=stall)
        stalled.start()
        start=time.monotonic()
        for i in range(60):
            with connect() as c,listener.accept()[0] as p:
                p.sendall(b'x')
                assert c.recv(1)==b'x'
        elapsed=time.monotonic()-start
        blocked.close()
        peer.close()
        stalled.join()
        print('60 sequential connections %.3f s'%elapsed)
        with connect() as c,listener.accept()[0] as p:
            data=os.urandom(256*1024)
            def send():
                for i in range(64): p.sendall(data)
            start=time.monotonic()
            t=threading.Thread(target=send)
            t.start()
            with c.makefile('rb') as f:
                for i in range(64): assert f.read(len(data))==data
            t.join()
            print('16 MiB verified %.1f MiB/s'%(16/(time.monotonic()-start)))
