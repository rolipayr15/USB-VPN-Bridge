package usb.bridge;

import java.io.*;
import java.net.*;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicLong;
import static java.nio.charset.StandardCharsets.UTF_8;

public final class Relay implements Closeable {
    private final ServerSocket server;
    private final boolean direct;
    private int failures;
    private long blockedUntil=System.nanoTime()/1000000L;
    private synchronized boolean blocked(){return System.nanoTime()/1000000L<blockedUntil;}
    private synchronized void failed(){
        if(direct && ++failures>=5){
            failures=0;
            blockedUntil=System.nanoTime()/1000000L+30000;
            Journal.add("Слишком много попыток. Пауза 30 с.");
        }
    }
    private final Set<Closeable> open = ConcurrentHashMap.newKeySet();
    private final Semaphore slots = new Semaphore(256);
    // Keep capacity for authentication, heartbeat and DNS during peer bursts.
    private final Semaphore reserve=new Semaphore(12);
    private final Semaphore data = new Semaphore(224);
    private final Semaphore pendingOther = new Semaphore(144,true);
    private final Semaphore pendingWeb = new Semaphore(8);
    private final String pin;
    public final AtomicLong up = new AtomicLong(), down = new AtomicLong();
    public interface Route {
        byte[] dns(byte[] query) throws IOException;
        void bind(Socket s) throws IOException;
        void bind(DatagramSocket s) throws IOException;
        InetAddress resolve(String name) throws IOException;
    }
    private final Route route;
    public Relay(String pin, Route route) throws IOException {
        this(pin,route,null);
    }
    public Relay(String pin, Route route, javax.net.ssl.SSLServerSocket secure) throws IOException {
        direct=secure!=null;
        server=direct?secure:new ServerSocket();
        this.route=route;
        this.pin = pin;
        if(!direct){
        server.setReuseAddress(true);
        server.bind(new InetSocketAddress("127.0.0.1",28481));
        }
        if(server.isBound()) new Thread(this::listen).start();
    }
    private synchronized void track(Closeable c) throws IOException {
        if (server.isClosed()) { c.close(); throw new IOException(); }
        open.add(c);
    }
    // Reverse mode keeps the same TLS server identity on an outbound LAN socket.
    public void reverse(InetAddress pc,int port,javax.net.ssl.SSLContext ctx) {
        if(!direct || !(pc.isSiteLocalAddress() || pc.isLoopbackAddress())) throw new IllegalArgumentException();
        for(int i=0;i<4;i++) new Thread(() -> {
            while(running()){
                Socket raw=new Socket();
                boolean handed=false;
                try {
                    track(raw);
                    raw.connect(new InetSocketAddress(pc,port),3500);
                    raw.setSoTimeout(0);
                    if(raw.getInputStream().read()!=0x42) throw new EOFException();
                    javax.net.ssl.SSLSocket tls=(javax.net.ssl.SSLSocket)ctx.getSocketFactory()
                        .createSocket(raw,pc.getHostAddress(),port,true);
                    tls.setUseClientMode(false);
                    tls.setEnabledProtocols(new String[]{"TLSv1.3"});
                    dispatch(tls);
                    handed=true;
                } catch(Exception e){
                    if(running()) Journal.add("LAN reverse "+e);
                } finally {
                    open.remove(raw);
                    if(!handed) try {raw.close();} catch(IOException ignored){}
                }
                if(!handed || blocked()) try {Thread.sleep(1500);} catch(InterruptedException e){return;}
            }
        }).start();
    }
    private void listen() {
        while(running()){
            try {dispatch(server.accept());}
            catch(IOException e){
                if(!running()) return;
                Journal.add("accept "+e);
                try {Thread.sleep(200);} catch(InterruptedException stop){return;}
            }
        }
    }
    private void dispatch(Socket s) throws IOException {
        if(direct) Journal.add("#"+s.getPort()+" LAN "+s.getInetAddress()+" -> "+s.getLocalAddress());
        if(direct && (blocked() || !(s.getInetAddress().isSiteLocalAddress() && s.getLocalAddress().isSiteLocalAddress() ||
            s.getInetAddress().isLoopbackAddress() && s.getLocalAddress().isLoopbackAddress()))) {
            Journal.add("#"+s.getPort()+" LAN rejected "+(blocked()?"PIN cooldown":"address"));
            s.close(); return;
        }
        worker(s);
    }
    void worker(Socket s) throws IOException {
        if (!slots.tryAcquire()) { Journal.add("LIMIT 256"); s.close(); return; }
        track(s);
        new Thread(() -> {
            try (Socket client = s) { handle(client); }
            catch (IOException | RuntimeException e) { Journal.add("#"+s.getPort()+" SOCKS "+e); }
            finally { open.remove(s); slots.release(); }
        }).start();
    }
    public boolean running() { return !server.isClosed(); }
    public synchronized void close() {
        try { server.close(); } catch(IOException ignored) {}
        for (Closeable c: open) try { c.close(); } catch(IOException ignored) {}
    }
    private static String field(DataInputStream in) throws IOException {
        byte[] b = new byte[in.readUnsignedByte()];
        in.readFully(b);
        return new String(b,UTF_8);
    }
    private static String host(DataInputStream in, boolean packet) throws IOException {
        int type = in.readUnsignedByte();
        if (type == (packet ? 2 : 3)) return field(in);
        byte[] ip;
        if (type == (packet ? 0 : 1)) ip = new byte[4];
        else if (type == (packet ? 1 : 4)) ip = new byte[16];
        else throw new IOException("address");
        in.readFully(ip);
        return InetAddress.getByAddress(ip).getHostAddress();
    }
    private void handle(Socket s) throws IOException {
        s.setSoTimeout(8000);
        s.setTcpNoDelay(true);
        if(direct && !(s instanceof Mux.Stream)){
            javax.net.ssl.SSLSocket tls=(javax.net.ssl.SSLSocket)s;
            try {
                tls.startHandshake();
                Journal.add("#"+s.getPort()+" TLS OK "+tls.getSession().getProtocol());
            } catch(IOException | RuntimeException e){
                Throwable cause=e;
                for(int i=0;i<8 && cause.getCause()!=null;i++) cause=cause.getCause();
                Journal.add("#"+s.getPort()+" TLS failed "+cause+(cause==e?"":" ("+e+")"));
                return;
            }
        }
        DataInputStream in = new DataInputStream(new BufferedInputStream(s.getInputStream()));
        DataOutputStream out = new DataOutputStream(s.getOutputStream());
        if (in.read()!=5) return;
        boolean auth = false;
        for(int n=in.readUnsignedByte();n>0;n--) auth |= in.read()==2;
        if(!auth) { out.writeShort(0x05ff); return; }
        out.writeShort(0x0502);
        if(in.read()!=1 || !"usb".equals(field(in)) || !pin.equals(field(in))) {
            failed(); Journal.add("SOCKS auth failed"); out.writeShort(0x0101); return;
        }
        if(direct && blocked()) return;
        out.writeShort(0x0100);
        int version=in.read();
        if(version==-1) return; // Windows heartbeat
        // Authenticated capability query. Older relays close on this byte.
        if(version==0x57 && direct && s instanceof javax.net.ssl.SSLSocket){
            out.writeByte(0x57);
            new Mux(s,out).run(in,this);
            return;
        }
        if(version==0x56 && direct){
            s.setSoTimeout(30000);
            do {out.writeByte(0x56);} while(in.read()==0x56);
            return;
        }
        if(version==0x55) {
            out.writeBytes("USB-DNS1");
            Journal.add("USB-DNS1: поддержка DNS подтверждена");
            return;
        }
        if(version!=5 || in.read()!=1 || in.read()!=0) return;
        String address = host(in,false);
        int port = in.readUnsignedShort();
        byte[] reply = {5,0,0,1,0,0,0,0,0,0};
        // Reserved TEST-NET marker, handled here without an external connection.
        if(address.equals("192.0.2.53") && port==53) {
            out.write(reply);
            s.setSoTimeout(30000);
            while(true) {
                int n;
                try { n=in.readUnsignedShort(); } catch(EOFException end) {return;}
                if(n<12 || n>8192) throw new IOException("DNS invalid query size "+n);
                byte[] query=new byte[n];
                in.readFully(query);
                if((query[2]&0xf8)!=0 || query[4]!=0 || query[5]!=1)
                    throw new IOException("DNS expected one standard query");
                long start=System.nanoTime();
                byte[] answer=route.dns(query);
                if(answer.length<12 || answer.length>65535 || (answer[2]&128)==0)
                    throw new IOException("DNS invalid reply");
                answer[0]=query[0]; answer[1]=query[1];
                out.writeShort(answer.length);
                out.write(answer);
                Journal.add("DNS Android rcode="+(answer[3]&15)+" bytes="+answer.length+" time="+(System.nanoTime()-start)/1000000+"ms");
            }
        }
        Semaphore capacity=data;
        if((port==80 || port==443 || address.equals("sp.v2.udp-over-tcp.arpa")) && reserve.tryAcquire())
            capacity=reserve;
        else if(!data.tryAcquire()){
            Journal.add("BUSY data 224");
            reply[1]=1; out.write(reply); return;
        }
        try {
            transfer(s,in,out,address,port,reply);
        } finally { capacity.release(); }
    }
    private boolean waitForDial() throws IOException {
        try {return pendingOther.tryAcquire(1500,TimeUnit.MILLISECONDS);}
        catch(InterruptedException e){Thread.currentThread().interrupt();throw new InterruptedIOException();}
    }
    private void transfer(Socket s, DataInputStream in, DataOutputStream out,
                          String address,int port,byte[] reply) throws IOException {
        if(address.equals("sp.v2.udp-over-tcp.arpa")) {
            out.write(reply);
            udp(s,in,new DataOutputStream(new BufferedOutputStream(out,4096)));
            return;
        }
        Socket remote = new Socket();
        track(remote);
        try(Socket r = remote) {
            if(s instanceof Mux.Stream){
                ((Mux.Stream)s).target=r;
                if(s.isClosed()) return;
            }
            String id="#"+s.getPort()+" TCP ";
            long start=System.nanoTime();
            Journal.add(id+address+":"+port);
            boolean web=port==80 || port==443;
            Semaphore pending=pendingOther;
            if(web && pendingWeb.tryAcquire()) pending=pendingWeb;
            else if(!waitForDial()){
                Journal.add("BUSY TCP queue timeout");
                reply[1]=1; out.write(reply); return;
            }
            try {
                route.bind(r);
                InetAddress ip=route.resolve(address);
                Journal.add(id+"resolved "+ip.getHostAddress());
                r.connect(new InetSocketAddress(ip,port),web ? 12000 : pendingOther.availablePermits()<96 ? 2600 : 6000);
                Journal.add(id+"connected "+(System.nanoTime()-start)/1000000+"ms local="+r.getLocalAddress());
            }
            catch(IOException e) {
                Journal.add(id+e);
                reply[1]=(byte)(e instanceof SocketTimeoutException ? 6 :
                    e instanceof NoRouteToHostException ? 3 :
                    e instanceof UnknownHostException ? 4 :
                    e instanceof ConnectException ? 5 : 1);
                out.write(reply); return;
            } finally { pending.release(); }
            out.write(reply);
            s.setSoTimeout(0);
            r.setTcpNoDelay(true);
            InputStream response = r.getInputStream();
            Thread reader = new Thread(() -> copy(response,s,down,r,id+"down"));
            reader.start();
            copy(in,r,up,s,id+"up");
            try { reader.join(60000); } catch(InterruptedException e) { Thread.currentThread().interrupt(); }
        } finally { open.remove(remote); }
    }
    // Leave room for the six-byte MUX header in one TLS record.
    private static int socketBuffer(Socket to){return to instanceof Mux.Stream ? Mux.MAX : 32768;}
    private static void copy(InputStream from, Socket to, AtomicLong count, Socket source,String label) {
        long bytes=0;
        try {
            byte[] buf = new byte[socketBuffer(to)];
            OutputStream out = to.getOutputStream();
            for(int n;(n=from.read(buf))!=-1;) {
                if(bytes==0 && n>=5 && label.endsWith("down") && source.getPort()==443) {
                    String type=buf[0]==22 && buf[1]==3?"TLS handshake":
                        buf[0]==21 && buf[1]==3?"TLS alert":
                        buf[0]==72 && buf[1]==84 && buf[2]==84 && buf[3]==80 && buf[4]==47?
                        "plaintext HTTP on 443":"unknown";
                    Journal.add(label+" first response: "+type);
                }
                out.write(buf,0,n);
                bytes+=n; count.addAndGet(n);
            }
            to.shutdownOutput();
        } catch(IOException e) {
            Journal.add(label+" "+e);
            try { to.close(); source.close(); } catch(IOException ignored) {}
        } finally { Journal.add(label+" bytes="+bytes); }
    }
    // UoT v2 uses SOCKS addresses in the header and its own address codes per packet.
    private void udp(Socket s, DataInputStream in, DataOutputStream out) throws IOException {
        boolean fixed = in.readBoolean();
        String dest = host(in,false);
        int port = in.readUnsignedShort();
        s.setSoTimeout(180000);
        DatagramSocket socket = new DatagramSocket();
        track(socket);
        try(DatagramSocket d = socket) {
            String id="#"+s.getPort()+" UDP ";
            Journal.add(id+dest+":"+port+" fixed="+fixed);
            route.bind(d);
            if(fixed) d.connect(new InetSocketAddress(route.resolve(dest),port));
            new Thread(() -> {
                byte[] b = new byte[65535];
                try {
                    while(true) {
                        DatagramPacket p = new DatagramPacket(b,b.length);
                        d.receive(p);
                        if(!fixed) {
                            byte[] ip = p.getAddress().getAddress();
                            out.writeByte(ip.length==4?0:1);
                            out.write(ip);
                            out.writeShort(p.getPort());
                        }
                        out.writeShort(p.getLength());
                        out.write(b,0,p.getLength());
                        out.flush();
                        down.addAndGet(p.getLength());
                    }
                } catch(IOException e) { if(!d.isClosed()) Journal.add(id+e); try { s.close(); } catch(IOException ignored) {} }
            }).start();
            byte[] b = new byte[65535];
            while(true) {
                InetSocketAddress target = fixed ? null : new InetSocketAddress(route.resolve(host(in,true)),in.readUnsignedShort());
                int n = in.readUnsignedShort();
                in.readFully(b,0,n);
                DatagramPacket p = new DatagramPacket(b,n);
                if(!fixed) p.setSocketAddress(target);
                try { d.send(p); }
                catch(IOException e){
                    if(fixed || d.isClosed()) throw e;
                    Journal.add(id+"drop "+target+" "+e);
                    continue;
                }
                up.addAndGet(n);
            }
        } finally { open.remove(socket); }
    }
}
