package usb.bridge;

import java.net.Socket;
import java.security.*;
import java.security.cert.X509Certificate;
import javax.net.ssl.*;

public final class TlsServer {
    private static final String ALIAS="bridge";
    public static SSLContext context(PrivateKey key, X509Certificate cert) throws GeneralSecurityException, java.io.IOException {
        X509ExtendedKeyManager manager=new X509ExtendedKeyManager(){
            public String[] getClientAliases(String t,Principal[] p){return null;}
            public String chooseClientAlias(String[] t,Principal[] p,Socket s){return null;}
            public String[] getServerAliases(String t,Principal[] p){return "EC".equals(t)?new String[]{ALIAS}:null;}
            public String chooseServerAlias(String t,Principal[] p,Socket s){return "EC".equals(t)?ALIAS:null;}
            public String chooseEngineServerAlias(String t,Principal[] p,SSLEngine e){return chooseServerAlias(t,p,null);}
            public X509Certificate[] getCertificateChain(String a){return new X509Certificate[]{cert};}
            public PrivateKey getPrivateKey(String a){return key;}
        };
        SSLContext ctx=SSLContext.getInstance("TLS");
        ctx.init(new KeyManager[]{manager},null,null);
        return ctx;
    }
    public static SSLServerSocket create(SSLContext ctx) throws java.io.IOException {
        SSLServerSocket socket=(SSLServerSocket)ctx.getServerSocketFactory().createServerSocket();
        socket.setEnabledProtocols(new String[]{"TLSv1.3"});
        return socket;
    }
}
