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
    private void check() {
        if(relay==null || !relay.running() || !vpn(this)) {
            error="Служба остановлена. Проверьте VPN.";
            stopSelf();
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
            relay=new Relay(pin);
            error="";
            check();
        } catch(Exception e) { error=e.toString(); stopSelf(); }
        return START_NOT_STICKY;
    }
    public void onDestroy() {
        timer.removeCallbacksAndMessages(null);
        if(relay!=null) relay.close();
        relay=null;
        pin="";
        super.onDestroy();
    }
    public IBinder onBind(Intent intent) { return null; }
}
