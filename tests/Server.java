import java.net.*;
import usb.bridge.Relay;
class Server {
    public static void main(String[] args) throws Exception {
        javax.net.ssl.SSLServerSocket secure=null;
        if(args.length>0){
            secure=(javax.net.ssl.SSLServerSocket)javax.net.ssl.SSLServerSocketFactory.getDefault()
                .createServerSocket(28485,16,InetAddress.getByName("127.0.0.1"));
            secure.setEnabledProtocols(new String[]{"TLSv1.3"});
        }
        new Relay("12345678",new Relay.Route(){
            public byte[] dns(byte[] q) {
                byte[] rr={-64,12,0,1,0,1,0,0,0,30,0,4,127,0,0,1};
                byte[] a=java.util.Arrays.copyOf(q,q.length+rr.length);
                a[2]=(byte)129; a[3]=(byte)128; a[7]=1;
                System.arraycopy(rr,0,a,q.length,rr.length);
                return a;
            }
            public void bind(Socket s) {}
            public void bind(DatagramSocket s) {}
            public InetAddress resolve(String name) throws UnknownHostException {return InetAddress.getByName(name);}
        },secure);
    }
}
