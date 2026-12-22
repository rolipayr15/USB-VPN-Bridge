package usb.bridge;

import java.io.*;
import java.net.*;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicLong;
import static java.nio.charset.StandardCharsets.UTF_8;

public final class Relay implements Closeable {
    private final ServerSocket server = new ServerSocket();
    private final Set<Closeable> open = ConcurrentHashMap.newKeySet();
    private final Semaphore slots = new Semaphore(160);
    private final String pin;
    public final AtomicLong up = new AtomicLong(), down = new AtomicLong();
    public interface Route {
        void bind(Socket s) throws IOException;
        void bind(DatagramSocket s) throws IOException;
        InetAddress resolve(String name) throws IOException;
    }
    private final Route route;
    public Relay(String pin, Route route) throws IOException {
        this.route=route;
        this.pin = pin;
        server.setReuseAddress(true);
        server.bind(new InetSocketAddress("127.0.0.1",28481));
        new Thread(this::listen).start();
    }
    private synchronized void track(Closeable c) throws IOException {
        if (server.isClosed()) { c.close(); throw new IOException(); }
        open.add(c);
    }
    private void listen() {
        try {
            while (true) {
                Socket s = server.accept();
                if (!slots.tryAcquire()) { Journal.add("LIMIT 160"); s.close(); continue; }
                track(s);
                new Thread(() -> {
                    try (Socket client = s) { handle(client); }
                    catch (IOException | RuntimeException e) { Journal.add("#"+s.getPort()+" SOCKS "+e); }
                    finally { open.remove(s); slots.release(); }
                }).start();
            }
        } catch (IOException e) { close(); }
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
        DataInputStream in = new DataInputStream(new BufferedInputStream(s.getInputStream()));
        DataOutputStream out = new DataOutputStream(s.getOutputStream());
        if (in.read()!=5) return;
        boolean auth = false;
        for(int n=in.readUnsignedByte();n>0;n--) auth |= in.read()==2;
        if(!auth) { out.writeShort(0x05ff); return; }
        out.writeShort(0x0502);
        if(in.read()!=1 || !"usb".equals(field(in)) || !pin.equals(field(in))) {
            Journal.add("SOCKS auth failed"); out.writeShort(0x0101); return;
        }
        out.writeShort(0x0100);
        int version=in.read();
        if(version==-1) return; // Windows heartbeat
        if(version!=5 || in.read()!=1 || in.read()!=0) return;
        String address = host(in,false);
        int port = in.readUnsignedShort();
        byte[] reply = {5,0,0,1,0,0,0,0,0,0};
        if(address.equals("sp.v2.udp-over-tcp.arpa")) {
            out.write(reply);
            udp(s,in,out);
            return;
        }
        Socket remote = new Socket();
        track(remote);
        try(Socket r = remote) {
            String id="#"+s.getPort()+" TCP ";
            long start=System.nanoTime();
            Journal.add(id+address+":"+port);
            try {
                route.bind(r);
                InetAddress ip=route.resolve(address);
                Journal.add(id+"resolved "+ip.getHostAddress());
                r.connect(new InetSocketAddress(ip,port),12000);
                Journal.add(id+"connected "+(System.nanoTime()-start)/1000000+"ms local="+r.getLocalAddress());
            }
            catch(IOException e) { Journal.add(id+e); reply[1]=5; out.write(reply); return; }
            out.write(reply);
            s.setSoTimeout(0);
            r.setTcpNoDelay(true);
            InputStream response = r.getInputStream();
            Thread reader = new Thread(() -> copy(response,s,down,r,id+"down"));
            reader.start();
            copy(in,r,up,s,id+"up");
            try { reader.join(); } catch(InterruptedException e) { Thread.currentThread().interrupt(); }
        } finally { open.remove(remote); }
    }
    private static void copy(InputStream from, Socket to, AtomicLong count, Socket source,String label) {
        long bytes=0;
        try {
            byte[] buf = new byte[32768];
            OutputStream out = to.getOutputStream();
            for(int n;(n=from.read(buf))!=-1;) {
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
                        Journal.add(id+"down "+p.getSocketAddress()+" bytes="+p.getLength());
                        if(!fixed) {
                            byte[] ip = p.getAddress().getAddress();
                            out.writeByte(ip.length==4?0:1);
                            out.write(ip);
                            out.writeShort(p.getPort());
                        }
                        out.writeShort(p.getLength());
                        out.write(b,0,p.getLength());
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
                d.send(p);
                Journal.add(id+"up "+p.getSocketAddress()+" bytes="+n);
                up.addAndGet(n);
            }
        } finally { open.remove(socket); }
    }
}
