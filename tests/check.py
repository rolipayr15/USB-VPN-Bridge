import json, socket, subprocess, threading, time, tempfile, pathlib, os
with tempfile.TemporaryDirectory() as t:
    subprocess.run(['javac','-d',t,'android/Relay.java','tests/Server.java'],check=True)
    p=json.load(open('windows/pc.json'))
    p['inbounds']=[dict(type='direct',listen='127.0.0.1',listen_port=28482,override_address='127.0.0.1',override_port=28483)]
    p['outbounds'][0].update(server_port=28481,password='12345678')
    config=pathlib.Path(t)/'test.json'
    config.write_text(json.dumps(p))
    server=subprocess.Popen(['java','-cp',t,'Server'])
    client=subprocess.Popen([os.environ['SB'],'run','-c',config])
    def echo(s):
        if s.type==1:
            with s.accept()[0] as c: c.sendall(c.recv(100))
        else:
            b,a=s.recvfrom(100)
            s.sendto(b,a)
    try:
        time.sleep(1)
        assert server.poll() is None and client.poll() is None
        with socket.create_connection(('127.0.0.1',28481),3) as c:
            c.sendall(b'\x05\x01\x02')
            assert c.recv(2)==b'\x05\x02'
            c.sendall(b'\x01\x03usb\x03bad')
            assert c.recv(2)==b'\x01\x01'
        for kind in (socket.SOCK_STREAM,socket.SOCK_DGRAM):
            with socket.socket(type=kind) as s, socket.socket(type=kind) as c:
                s.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
                s.bind(('127.0.0.1',28483))
                if kind==1: s.listen()
                threading.Thread(target=echo,args=(s,),daemon=True).start()
                c.settimeout(4)
                c.connect(('127.0.0.1',28482))
                c.send(b'test')
                assert c.recv(100)==b'test'
                print(kind.name,'OK')
    finally:
        for proc in (client,server): proc.terminate(); proc.wait()
