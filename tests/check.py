import ssl
import json, socket, subprocess, threading, time, tempfile, pathlib, os
with tempfile.TemporaryDirectory() as t:
    lite=os.getenv("USB6")=="1"
    sources=['android-usb/Relay.java','android-usb/UsbDns.java','tests/LiteServer.java'] if lite else ['android/Relay.java','android/Mux.java','android/TlsServer.java','tests/Server.java']
    subprocess.run(['javac','-d',t,'android/Journal.java',*sources],check=True)
    hotspot=os.getenv("HOTSPOT")=="1"
    proxy=None
    port=28480 if hotspot else 28481
    p=json.load(open('windows/pc.json'))
    p['inbounds']=[dict(type='direct',listen='127.0.0.1',listen_port=28482,override_address='127.0.0.1',override_port=28483)]
    p['inbounds'].append(dict(type='direct',listen='127.0.0.1',listen_port=28484,override_address='127.0.0.1',override_port=53))
    p['outbounds'][0].update(server_port=port,password='12345678')
    config=pathlib.Path(t)/'test.json'
    config.write_text(json.dumps(p))
    if hotspot:
        subprocess.run(['keytool','-genkeypair','-alias','test','-keyalg','EC','-keystore',t+'/test.p12','-storepass','testing','-dname','CN=Bridge'],check=True)
        subprocess.run(['go','test','-c','-o',t+'/proxy','hotspot.go','mux.go','hotspot_test.go'],cwd='windows',check=True)
        server=subprocess.Popen(['java','-Djavax.net.ssl.keyStore='+t+'/test.p12','-Djavax.net.ssl.keyStorePassword=testing','-cp',t,'Server','tls'])
    else:
        server=subprocess.Popen(['java','-cp',t,'usb.bridge.LiteServer' if lite else 'Server'],stdin=subprocess.PIPE)
    client=subprocess.Popen([os.environ['SB'],'run','-c',config])
    def echo(s):
        if s.type==1:
            with s.accept()[0] as c: c.sendall(c.recv(100))
        else:
            b,a=s.recvfrom(100)
            s.sendto(b,a)
    try:
        time.sleep(1)
        if hotspot:
            proxy=subprocess.Popen([t+'/proxy','-test.run=TestJavaProxy'],stdout=subprocess.PIPE,text=True)
            line=proxy.stdout.readline().strip()
            assert line=='ready',line+proxy.stdout.read()
        assert server.poll() is None and client.poll() is None
        from speed import speed
        speed(port)
        from peers import load_test
        load_test(port,int(os.getenv("PEERS","224")))
        with socket.create_connection(('127.0.0.1',port),3) as c:
            c.sendall(b'\x05\x01\x02')
            assert c.recv(2)==b'\x05\x02'
            c.sendall(b'\x01\x03usb\x03bad')
            assert c.recv(2)==b'\x01\x01'
        with socket.create_connection(('127.0.0.1',port),3) as c:
            c.sendall(b'\x05\x01\x02\x01\x03usb\x0812345678\x55')
            assert c.makefile('rb').read(12)==b'\x05\x02\x01\x00USB-DNS1'
            print('Authenticated DNS capability OK')
        query=bytes.fromhex('1234010000010000000000000662726964676504746573740000010001')
        with socket.socket(type=socket.SOCK_DGRAM) as dns:
            dns.settimeout(4)
            dns.sendto(query,('127.0.0.1',28484))
            answer=dns.recv(4096)
            assert answer[:2]==query[:2] and answer[-4:]==socket.inet_aton('127.0.0.1'),answer
            print('DNS over USB with mock resolver OK')
        for kind in (socket.SOCK_STREAM,socket.SOCK_DGRAM):
            with socket.socket(type=kind) as s, socket.socket(type=kind) as c:
                s.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
                s.bind(('127.0.0.1',28483))
                if kind==1: s.listen()
                threading.Thread(target=echo,args=(s,),daemon=True).start()
                c.settimeout(4)
                c.connect(('127.0.0.1',28482))
                payload = b'd1:ad2:id20:abcdefghij0123456789e1:q4:ping1:t2:aa1:y1:qe' if kind==2 else b'test'
                c.sendall(payload)
                assert c.recv(100)==payload
                print(kind.name,'OK')
        cert,key=t+'/cert.pem',t+'/key.pem'
        subprocess.run(['openssl','req','-x509','-newkey','rsa:2048','-nodes',
            '-keyout',key,'-out',cert,'-days','1','-subj','/CN=localhost',
            '-addext','subjectAltName=DNS:localhost'],check=True,stderr=subprocess.DEVNULL)
        tls=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.load_cert_chain(cert,key)
        payload=os.urandom(256*1024)
        def https(listener):
            with tls.wrap_socket(listener.accept()[0],server_side=True) as conn:
                conn.recv(1024)
                conn.sendall(b'HTTP/1.1 200 OK\r\nContent-Length: 262144\r\n\r\n'+payload)
        with socket.socket() as listener:
            listener.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
            listener.bind(('127.0.0.1',28483))
            listener.listen()
            threading.Thread(target=https,args=(listener,),daemon=True).start()
            with socket.create_connection(('127.0.0.1',28482),5) as raw:
                with ssl.create_default_context(cafile=cert).wrap_socket(raw,server_hostname='localhost') as c:
                    version=c.version()
                    c.sendall(b'GET / HTTP/1.0\r\nHost: localhost\r\n\r\n')
                    assert c.makefile('rb').read().split(b'\r\n\r\n',1)[1]==payload
                    print(version,'HTTPS 256 KiB OK')
        if lite:
            with socket.socket() as listener, socket.create_connection(('127.0.0.1',port),3) as c:
                listener.bind(('127.0.0.1',0))
                listener.listen()
                listener.settimeout(3)
                c.sendall(bytes.fromhex('050102010375736208')+b'12345678'+bytes.fromhex('050100017f000001')+listener.getsockname()[1].to_bytes(2,'big'))
                assert c.makefile('rb').read(14)==bytes.fromhex('0502010005000001000000000000')
                with listener.accept()[0] as peer:
                    peer.settimeout(3)
                    server.stdin.write(b'X')
                    server.stdin.flush()
                    assert c.recv(1)==peer.recv(1)==b''
                with socket.socket() as probe:
                    assert probe.connect_ex(('127.0.0.1',port))!=0
                print('Simulated VPN loss closed both sockets and listener OK')
    finally:
        if proxy: proxy.terminate();proxy.wait()
        for proc in (client,server): proc.terminate(); proc.wait()
