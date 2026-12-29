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
    private static final String ALIAS="bridge-hotspot-v2";
    static String fingerprint="";
    static SSLContext context;
    static SSLServerSocket open(boolean reverse) throws Exception {
        KeyStore keys=KeyStore.getInstance("AndroidKeyStore");
        keys.load(null);
        if(!keys.containsAlias(ALIAS)){
            KeyPairGenerator gen=KeyPairGenerator.getInstance("EC","AndroidKeyStore");
            gen.initialize(new KeyGenParameterSpec.Builder(ALIAS,KeyProperties.PURPOSE_SIGN|KeyProperties.PURPOSE_VERIFY)
                .setAlgorithmParameterSpec(new java.security.spec.ECGenParameterSpec("secp256r1"))
                // Conscrypt can sign a precomputed TLS digest via NONEwithECDSA.
                .setDigests(KeyProperties.DIGEST_NONE,KeyProperties.DIGEST_SHA256)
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
        context=TlsServer.context(key,cert);
        SSLServerSocket socket=TlsServer.create(context);
        socket.setReuseAddress(true);
        if(!reverse) socket.bind(new InetSocketAddress("0.0.0.0",28482),128);
        return socket;
    }
}
