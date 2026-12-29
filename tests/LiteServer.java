package usb.bridge;

import java.io.*;
import java.net.*;
import java.util.*;

class LiteServer implements Relay.Route {
    final InetAddress local=InetAddress.getByName("127.0.0.1");
    final ServerSocket tcp=new ServerSocket(0,8,local);
    final DatagramSocket udp=new DatagramSocket(tcp.getLocalPort(),local);
    LiteServer() throws IOException {}
    public void bind(Socket s) {}
    public void bind(DatagramSocket s) {}
    public InetAddress resolve(String name) throws UnknownHostException {
        if(name.equals("slow.test")){
            try {Thread.sleep(450);} catch(InterruptedException e){throw new UnknownHostException();}
            return local;
        }
        return InetAddress.getByName(name);
    }
    public byte[] dns(byte[] q) throws IOException {
        return UsbDns.query(this,Collections.singletonList(local),q,tcp.getLocalPort());
    }
    void serve() throws IOException {
        while(true){
            DatagramPacket packet=new DatagramPacket(new byte[8192],8192);
            udp.receive(packet);
            byte[] q=Arrays.copyOf(packet.getData(),packet.getLength());
            q[2]=(byte)131;
            udp.send(new DatagramPacket(q,q.length,packet.getSocketAddress()));
            try(Socket c=tcp.accept()){
                DataInputStream in=new DataInputStream(c.getInputStream());
                q=new byte[in.readUnsignedShort()];
                in.readFully(q);
                byte[] rr={-64,12,0,1,0,1,0,0,0,30,0,4,127,0,0,1};
                q[2]=(byte)129; q[3]=(byte)128; q[7]=1;
                DataOutputStream out=new DataOutputStream(c.getOutputStream());
                out.writeShort(q.length+rr.length);out.write(q);out.write(rr);
            }
        }
    }
    public static void main(String[] args) throws Exception {
        LiteServer route=new LiteServer();
        Relay relay=new Relay("12345678",route);
        new Thread(() -> {
            try {
                if(System.in.read()=='X') relay.keepRunning(false);
            } catch(IOException failure){throw new RuntimeException(failure);}
        }).start();
        route.serve();
    }
}
