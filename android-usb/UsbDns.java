package usb.bridge;

import java.io.*;
import java.net.*;
import java.util.*;

// Android 6 has no DnsResolver.rawQuery. Preserve the original wire message
// and use only DNS servers advertised by the pinned VPN network.
final class UsbDns {
    static byte[] query(Relay.Route route,List<InetAddress> servers,byte[] query,int port) throws IOException {
        IOException last=new IOException("No VPN DNS");
        for(int i=0;i<Math.min(2,servers.size());i++){
            InetSocketAddress dest=new InetSocketAddress(servers.get(i),port);
            try {
                try(DatagramSocket socket=new DatagramSocket()){
                    route.bind(socket);
                    socket.connect(dest);
                    socket.setSoTimeout(1800);
                    socket.send(new DatagramPacket(query,query.length,dest));
                    DatagramPacket packet=new DatagramPacket(new byte[65535],65535);
                    socket.receive(packet);
                    byte[] answer=Arrays.copyOf(packet.getData(),packet.getLength());
                    validate(query,answer);
                    if((answer[2]&2)==0) return answer;
                } catch(SocketTimeoutException timeout) {
                    // Some VPN resolvers only answer TCP.
                }
                try(Socket tcp=new Socket()){
                    route.bind(tcp);
                    tcp.connect(dest,1200);
                    tcp.setSoTimeout(1500);
                    DataOutputStream out=new DataOutputStream(tcp.getOutputStream());
                    out.writeShort(query.length);
                    out.write(query);
                    DataInputStream in=new DataInputStream(tcp.getInputStream());
                    byte[] answer=new byte[in.readUnsignedShort()];
                    in.readFully(answer);
                    validate(query,answer);
                    return answer;
                }
            } catch(IOException failure){last=failure;}
        }
        throw last;
    }
    private static void validate(byte[] q,byte[] a) throws IOException {
        if(a.length<12 || a[0]!=q[0] || a[1]!=q[1] || (a[2]&128)==0)
            throw new IOException("Invalid VPN DNS response");
    }
}
