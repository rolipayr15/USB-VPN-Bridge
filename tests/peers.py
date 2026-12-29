import socket
from contextlib import ExitStack

def load_test(port, count=224):
    with ExitStack() as stack:
        listener = stack.enter_context(socket.socket())
        listener.bind(('127.0.0.1', 0))
        listener.listen(256)
        listener.settimeout(5)
        request = bytes.fromhex('050100017f000001') + listener.getsockname()[1].to_bytes(2,'big')
        def login(wait=True, target_port=port):
            c = stack.enter_context(socket.create_connection(('127.0.0.1',target_port),10))
            c.sendall(b'\x05\x01\x02\x01\x03usb\x0812345678')
            stream = stack.enter_context(c.makefile('rb'))
            if wait: assert stream.read(4)==bytes.fromhex('05020100')
            return c, stream
        import time
        with ExitStack() as burst:
            slow = bytes.fromhex('0501000309') + b'slow.test' + request[-2:]
            if port==28480:
                check, reply=login(True,28479)
                check.sendall(b'V')
                assert reply.read(1)==b'V'
            pending = [login(False) for _ in range(140)]
            if port==28480:
                check.settimeout(3)
                check.sendall(b'V')
                assert reply.read(1)==b'V'
                priority, cap=login(True,28479)
                priority.sendall(b'U')
                assert cap.read(8)==b'USB-DNS1'
                print("Persistent heartbeat and priority during TLS burst OK")
            for _,stream in pending:
                assert stream.read(4)==bytes.fromhex("05020100")
            for sock, _ in pending:
                sock.sendall(slow)
            for sock, file in pending:
                assert file.read(10)[1]==0
                burst.enter_context(listener.accept()[0])
                file.close()
                sock.close()
            print("140 simultaneous delayed SOCKS requests OK")
        time.sleep(.4)
        udp, response = login()
        name = b'sp.v2.udp-over-tcp.arpa'
        udp.sendall(bytes([5,1,0,3,len(name)]) + name + bytes(2))
        assert response.read(10)[1]==0
        with socket.socket(type=socket.SOCK_DGRAM) as target:
            target.bind(('127.0.0.1',0))
            target.settimeout(3)
            ipv4=bytes.fromhex("007f000001")+target.getsockname()[1].to_bytes(2,'big')
            udp.sendall(bytes([0,1])+ipv4[1:]+bytes([1])+socket.inet_pton(socket.AF_INET6,'2001:db8::1')+bytes.fromhex('1ae1000100')+ipv4+bytes.fromhex('000161'))
            payload,src=target.recvfrom(32)
            assert payload==b'a'
            target.sendto(b'b',src)
            assert response.read(10)==ipv4+bytes.fromhex('000162')
        response.close()
        udp.close()
        print("Mixed IPv6/IPv4 UDP channel OK")
        time.sleep(.2)
        for i in range(count):
            c, stream = login()
            c.sendall(request)
            assert stream.read(10)[1]==0, i
            peer = stack.enter_context(listener.accept()[0])
            peer.settimeout(5)
        print('open peers',count,flush=True)
        extra, response = login()
        extra.sendall(request)
        assert response.read(10)[1]==1
        reserved, response = login(True,28479 if port==28480 else port)
        reserved.sendall(bytes([5,1,0,3,len(name)]) + name + bytes(2))
        assert response.read(10)[1]==0
        reserved.sendall(bytes([0,1])+ipv4[1:])
        print("Reserved UDP accepted at full capacity")
        import os
        if os.getenv("OVERLOAD")=="1":
            from concurrent.futures import ThreadPoolExecutor
            def excess(_):
                with socket.create_connection(('127.0.0.1',port),5) as client:
                    client.sendall(b'\x05\x01\x02\x01\x03usb\x0812345678'+request)
                    with client.makefile('rb') as inp:
                        assert inp.read(14)==bytes.fromhex("0502010005010001000000000000")
            with ThreadPoolExecutor(12) as pool:
                list(pool.map(excess,range(1000)))
            print("1000 excess requests rejected cleanly")
        heartbeat, control = login()
        heartbeat.sendall(b'U')
        assert control.read(8)==b'USB-DNS1'
        handshake = b'\x13BitTorrent protocol' + bytes(8) + bytes(range(40))
        c.sendall(handshake)
        assert peer.makefile('rb').read(68)==handshake
        peer.sendall(handshake)
        assert stream.read(68)==handshake
        print('BitTorrent handshake and control under load OK')
