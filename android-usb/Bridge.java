package usb.bridge;

import android.app.*;
import android.content.*;
import android.net.*;
import android.os.*;
import java.util.Locale;
import java.security.SecureRandom;

public class Bridge extends Service {
    static Relay relay;
    static String pin="", error="";
    private final Handler timer=new Handler(Looper.getMainLooper());
    static boolean vpn(Context ctx) {
        ConnectivityManager cm=ctx.getSystemService(ConnectivityManager.class);
        NetworkCapabilities caps=cm.getNetworkCapabilities(cm.getActiveNetwork());
        return caps!=null && caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN);
    }
    private Network network;
    private void check() {
        if(relay==null || !relay.keepRunning(vpn(this) && network.equals(getSystemService(ConnectivityManager.class).getActiveNetwork()))) {
            error="Служба остановлена. Проверьте VPN.";
            Journal.add(error); stopSelf();
        } else timer.postDelayed(this::check,1000);
    }
    public int onStartCommand(Intent intent,int flags,int id) {
        if(relay!=null) return START_NOT_STICKY;
        Notification.Builder notification=Build.VERSION.SDK_INT>=26 ?
            Modern.notification(this) : new Notification.Builder(this);
        startForeground(1,notification
            .setSmallIcon(android.R.drawable.stat_sys_upload)
            .setContentTitle("USB Bridge • служба активна")
            .setContentText("Открыть управление подключением")
            .setContentIntent(PendingIntent.getActivity(this,0,new Intent(this,Main.class),PendingIntent.FLAG_IMMUTABLE))
            .setOngoing(true).build());
        try {
            if(!vpn(this)) throw new IllegalStateException("Нет VPN");
            pin=String.format(Locale.US,"%08d",new SecureRandom().nextInt(100000000));
            ConnectivityManager cm=getSystemService(ConnectivityManager.class);
            network=cm.getActiveNetwork();
            NetworkCapabilities caps=cm.getNetworkCapabilities(network);
            if(caps==null || !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN))
                throw new IllegalStateException("Нет VPN");
            LinkProperties props=cm.getLinkProperties(network);
            Journal.add("USB Lite VPN net="+network+(props==null?"":" iface="+props.getInterfaceName()+" DNS="+props.getDnsServers()));
            final Network vpnNet=network;
            relay=new Relay(pin,new Relay.Route(){
                public byte[] dns(byte[] query) throws java.io.IOException {
                    requireVPN();
                    LinkProperties links=cm.getLinkProperties(vpnNet);
                    if(links==null || links.getDnsServers().isEmpty())
                        throw new java.io.IOException("VPN не предоставил DNS. Отключите DNS Android на ПК для DoH.");
                    return UsbDns.query(this,links.getDnsServers(),query,53);
                }
                private void requireVPN() throws java.io.IOException {
                    if(!vpn(Bridge.this) || !vpnNet.equals(cm.getActiveNetwork()))
                        throw new java.io.IOException("VPN недоступен");
                }
                public void bind(java.net.Socket s) throws java.io.IOException {requireVPN();vpnNet.bindSocket(s);}
                public void bind(java.net.DatagramSocket s) throws java.io.IOException {requireVPN();vpnNet.bindSocket(s);}
                public java.net.InetAddress resolve(String name) throws java.io.IOException {
                    // Avoid a binder round trip for every UDP packet with a numeric target.
                    java.net.InetAddress literal=android.system.Os.inet_pton(
                        name.indexOf(':')>=0 ? android.system.OsConstants.AF_INET6 : android.system.OsConstants.AF_INET,name);
                    if(literal!=null) return literal;
                    requireVPN();
                    java.net.InetAddress[] ips=vpnNet.getAllByName(name);
                    for(java.net.InetAddress ip:ips) if(ip instanceof java.net.Inet4Address) return ip;
                    return ips[0];
                }
            });
            Journal.add("ADB 127.0.0.1:28481");
            error="";
            check();
        } catch(Exception e) { error=e.toString(); Journal.add(error); stopSelf(); }
        return START_NOT_STICKY;
    }
    public void onDestroy() {
        timer.removeCallbacksAndMessages(null);
        if(relay!=null) relay.close();
        Journal.add("Service stopped"); relay=null;
        pin="";
        super.onDestroy();
    }
    public IBinder onBind(Intent intent) { return null; }
}
