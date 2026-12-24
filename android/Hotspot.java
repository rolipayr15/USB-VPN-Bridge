package usb.bridge;

import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import java.net.*;
import java.security.*;
import java.security.cert.X509Certificate;
import java.util.Locale;
import javax.net.ssl.*;
import javax.security.auth.x500.X500Principal;

final class Hotspot {
    private static final String ALIAS="bridge-hotspot-v1";
    static String fingerprint="";
    static SSLServerSocket open() throws Exception {
        KeyStore keys=KeyStore.getInstance("AndroidKeyStore");
        keys.load(null);
        if(!keys.containsAlias(ALIAS)){
            KeyPairGenerator gen=KeyPairGenerator.getInstance("EC","AndroidKeyStore");
            gen.initialize(new KeyGenParameterSpec.Builder(ALIAS,KeyProperties.PURPOSE_SIGN|KeyProperties.PURPOSE_VERIFY)
                .setAlgorithmParameterSpec(new java.security.spec.ECGenParameterSpec("secp256r1"))
                .setDigests(KeyProperties.DIGEST_SHA256)
                .setCertificateSubject(new X500Principal("CN=USB Bridge")).build());
            gen.generateKeyPair();
        }
        final PrivateKey key=(PrivateKey)keys.getKey(ALIAS,null);
        final X509Certificate cert=(X509Certificate)keys.getCertificate(ALIAS);
        StringBuilder text=new StringBuilder();
        byte[] digest=MessageDigest.getInstance("SHA-256").digest(cert.getEncoded());
        for(int i=0;i<8;i++){
            if(i>0 && i%2==0) text.append(' ');
            text.append(String.format(Locale.ROOT,"%02X",digest[i]&255));
        }
        fingerprint=text.toString();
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
        SSLServerSocket socket=(SSLServerSocket)ctx.getServerSocketFactory().createServerSocket();
        socket.setEnabledProtocols(new String[]{"TLSv1.3"});
        socket.setReuseAddress(true);
        socket.bind(new InetSocketAddress("0.0.0.0",28482));
        return socket;
    }
}
