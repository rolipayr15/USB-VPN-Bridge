import socket
from contextlib import ExitStack

def load_test(port, count=144):
    with ExitStack() as stack:
        listener = stack.enter_context(socket.socket())
        listener.bind(('127.0.0.1', 0))
        listener.listen()
        listener.settimeout(5)
        request = bytes.fromhex('050100017f000001') + listener.getsockname()[1].to_bytes(2,'big')
        def login():
            c = stack.enter_context(socket.create_connection(('127.0.0.1',port),5))
            c.sendall(b'\x05\x01\x02\x01\x03usb\x0812345678')
            stream = stack.enter_context(c.makefile('rb'))
            assert stream.read(4)==bytes.fromhex('05020100')
            return c, stream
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
        heartbeat, control = login()
        heartbeat.sendall(b'U')
        assert control.read(8)==b'USB-DNS1'
        handshake = b'\x13BitTorrent protocol' + bytes(8) + bytes(range(40))
        c.sendall(handshake)
        assert peer.makefile('rb').read(68)==handshake
        peer.sendall(handshake)
        assert stream.read(68)==handshake
        print('BitTorrent handshake and control under load OK')
