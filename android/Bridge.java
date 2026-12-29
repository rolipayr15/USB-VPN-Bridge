package usb.bridge;

import android.app.*;
import android.content.*;
import android.net.*;
import android.os.*;
import java.util.Locale;
import java.security.SecureRandom;

public class Bridge extends Service {
    static boolean direct;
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
        if(relay==null || !relay.running() || !vpn(this) || !network.equals(getSystemService(ConnectivityManager.class).getActiveNetwork())) {
            error="Служба остановлена. Проверьте VPN.";
            Journal.add(error); stopSelf();
        } else timer.postDelayed(this::check,1000);
    }
    public int onStartCommand(Intent intent,int flags,int id) {
        if(relay!=null) return START_NOT_STICKY;
        getSystemService(NotificationManager.class).createNotificationChannel(
            new NotificationChannel("link","USB Bridge",NotificationManager.IMPORTANCE_LOW));
        startForeground(1,new Notification.Builder(this,"link")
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
            Journal.add("Beta 11 VPN net="+network+(props==null?"":" iface="+props.getInterfaceName()+" DNS="+props.getDnsServers()+" MTU="+props.getMtu()));
            final Network vpnNet=network;
            direct=intent!=null && intent.getBooleanExtra("hotspot",false);
            String ip=direct?intent.getStringExtra("pc"):null;
            java.net.InetAddress pc=ip==null || ip.isEmpty()?null:InetAddresses.parseNumericAddress(ip);
            if(pc!=null && (!(pc instanceof java.net.Inet4Address)||!pc.isSiteLocalAddress()))
                throw new IllegalArgumentException("Введите локальный IPv4 ПК");
            relay=new Relay(pin,new Relay.Route(){
                public byte[] dns(byte[] query) throws java.io.IOException {
                    java.util.concurrent.CompletableFuture<byte[]> result=new java.util.concurrent.CompletableFuture<>();
                    CancellationSignal cancel=new CancellationSignal();
                    DnsResolver.getInstance().rawQuery(vpnNet,query,DnsResolver.FLAG_EMPTY,
                        Runnable::run,cancel,new DnsResolver.Callback<byte[]>() {
                            public void onAnswer(byte[] reply,int rcode){result.complete(reply);}
                            public void onError(DnsResolver.DnsException e){result.completeExceptionally(e);}
                        });
                    try {return result.get(8,java.util.concurrent.TimeUnit.SECONDS);}
                    catch(Exception e) {
                        cancel.cancel();
                        if(e instanceof InterruptedException) Thread.currentThread().interrupt();
                        throw new java.io.IOException("DNS Android "+e,e);
                    }
                }
                public void bind(java.net.Socket s) throws java.io.IOException {vpnNet.bindSocket(s);}
                public void bind(java.net.DatagramSocket s) throws java.io.IOException {vpnNet.bindSocket(s);}
                public java.net.InetAddress resolve(String name) throws java.io.IOException {
                    if(android.net.InetAddresses.isNumericAddress(name)) return android.net.InetAddresses.parseNumericAddress(name);
                    java.net.InetAddress[] ips=vpnNet.getAllByName(name);
                    for(java.net.InetAddress ip:ips) if(ip instanceof java.net.Inet4Address) return ip;
                    return ips[0];
                }
            },direct?Hotspot.open(pc!=null):null);
            if(pc!=null){
                relay.reverse(pc,28486,Hotspot.context);
                Journal.add("LAN reverse "+pc+":28486");
            } else Journal.add(direct?"Hotspot TLS 28482":"ADB 127.0.0.1:28481");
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
