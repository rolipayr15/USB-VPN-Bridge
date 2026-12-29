import java.net.*;
import usb.bridge.Relay;
class Server {
    public static void main(String[] args) throws Exception {
        javax.net.ssl.SSLServerSocket secure=null;
        javax.net.ssl.SSLContext ctx=null;
        if(args.length>0){
            java.security.KeyStore keys=java.security.KeyStore.getInstance("PKCS12");
            char[] password=System.getProperty("javax.net.ssl.keyStorePassword").toCharArray();
            try(java.io.InputStream in=new java.io.FileInputStream(System.getProperty("javax.net.ssl.keyStore"))){
                keys.load(in,password);
            }
            ctx=usb.bridge.TlsServer.context((java.security.PrivateKey)keys.getKey("test",password),
                (java.security.cert.X509Certificate)keys.getCertificate("test"));
            secure=usb.bridge.TlsServer.create(ctx);
            secure.bind(new InetSocketAddress("127.0.0.1",28485));
        }
        Relay relay=new Relay("12345678",new Relay.Route(){
            public byte[] dns(byte[] q) {
                byte[] rr={-64,12,0,1,0,1,0,0,0,30,0,4,127,0,0,1};
                byte[] a=java.util.Arrays.copyOf(q,q.length+rr.length);
                a[2]=(byte)129; a[3]=(byte)128; a[7]=1;
                System.arraycopy(rr,0,a,q.length,rr.length);
                return a;
            }
            public void bind(Socket s) {}
            public void bind(DatagramSocket s) {}
            public InetAddress resolve(String name) throws UnknownHostException {if(name.equals("slow.test")){
                    try {Thread.sleep(450);} catch(InterruptedException e){throw new UnknownHostException();}
                    return InetAddress.getByName("127.0.0.1");
                }
                return InetAddress.getByName(name);}
        },secure);
        if("1".equals(System.getenv("REVERSE"))) relay.reverse(InetAddress.getByName("127.0.0.1"),28486,ctx);
    }
}
