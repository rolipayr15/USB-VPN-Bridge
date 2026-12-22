package usb.bridge;

import android.app.Activity;
import android.content.Intent;
import android.graphics.drawable.GradientDrawable;
import android.os.*;
import android.view.*;
import android.widget.*;
import java.util.Locale;

public class Main extends Activity {
    LinearLayout box;
    TextView state,code,stats,hint,logs;
    Button toggle;
    int dp(int n){return Math.round(n*getResources().getDisplayMetrics().density);}
    TextView line(String text,int size,int color){
        TextView t=new TextView(this);
        t.setText(text); t.setTextSize(size); t.setTextColor(color);
        t.setPadding(0,dp(9),0,dp(9));
        box.addView(t);
        return t;
    }
    public void onCreate(Bundle b){
        super.onCreate(b);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        ScrollView scroll=new ScrollView(this);
        scroll.setBackgroundColor(0xff101929);
        box=new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setPadding(dp(26),dp(68),dp(26),dp(60));
        scroll.addView(box); setContentView(scroll);
        line("USB   /   ANDROID    →    WINDOWS",13,0xff65e3cf);
        line("USB Bridge • Beta 5",27,0xffffffff);
        state=line("",18,0xff65e3cf);
        line("КОД ДЛЯ КОМПЬЮТЕРА",13,0xffafc0da);
        code=line("",38,0xffffffff);
        code.setLetterSpacing(0.08f);
        stats=line("",17,0xffafc0da);
        toggle=new Button(this);
        GradientDrawable bg=new GradientDrawable();
        bg.setCornerRadius(dp(14)); bg.setColor(0xff65e3cf);
        toggle.setBackground(bg); toggle.setTextColor(0xff101929);
        toggle.setAllCaps(false); toggle.setTextSize(18);
        box.addView(toggle,-1,dp(56));
        hint=line("",16,0xffafc0da);
        Button test=new Button(this);
        test.setText("Проверить HTTPS • 2ip.ru");
        box.addView(test);
        test.setOnClickListener(v->{
            test.setEnabled(false);
            new Thread(()->{
                javax.net.ssl.HttpsURLConnection c=null;
                try {
                    android.net.ConnectivityManager cm=getSystemService(android.net.ConnectivityManager.class);
                    android.net.Network n=cm.getActiveNetwork();
                    android.net.NetworkCapabilities caps=cm.getNetworkCapabilities(n);
                    if(caps==null || !caps.hasTransport(android.net.NetworkCapabilities.TRANSPORT_VPN))
                        throw new IllegalStateException("Нет VPN");
                    Journal.add("TEST 2ip.ru VPN="+n+" DNS="+java.util.Arrays.toString(n.getAllByName("2ip.ru")));
                    c=(javax.net.ssl.HttpsURLConnection)n.openConnection(new java.net.URL("https://2ip.ru/"));
                    c.setConnectTimeout(10000); c.setReadTimeout(10000);
                    c.setInstanceFollowRedirects(false);
                    Journal.add("TEST 2ip.ru HTTP "+c.getResponseCode()+" "+c.getCipherSuite());
                } catch(Exception e){Journal.add("TEST 2ip.ru "+e);}
                finally {if(c!=null)c.disconnect(); runOnUiThread(()->test.setEnabled(true));}
            }).start();
        });
        Button copy=new Button(this);
        copy.setText("Копировать журнал (IP и домены)");
        box.addView(copy);
        copy.setOnClickListener(v->{
            getSystemService(android.content.ClipboardManager.class).setPrimaryClip(
                android.content.ClipData.newPlainText("USB Bridge",Journal.read(1500)));
            Toast.makeText(this,"Журнал скопирован",Toast.LENGTH_SHORT).show();
        });
        Button clear=new Button(this);
        clear.setText("Очистить журнал");
        box.addView(clear);
        clear.setOnClickListener(v->Journal.clear());
        logs=line("",12,0xffafc0da);
        toggle.setOnClickListener(v->{
            Intent i=new Intent(this,Bridge.class);
            if(Bridge.relay==null) startForegroundService(i); else stopService(i);
        });
        if(Build.VERSION.SDK_INT>=33 && checkSelfPermission("android.permission.POST_NOTIFICATIONS")!=0)
            requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"},1);
    }
    final Runnable tick=new Runnable(){
        public void run(){
            Relay r=Bridge.relay;
            boolean vpn=Bridge.vpn(Main.this);
            state.setText(!vpn?"VPN недоступен":r==null?"VPN активен":"Служба активна  •  VPN");
            code.setText(r==null?"—  —  —  —":Bridge.pin.substring(0,4)+" "+Bridge.pin.substring(4));
            stats.setText(r==null?"↑ 0 МБ     ↓ 0 МБ":String.format(Locale.getDefault(),"↑ %.2f МБ     ↓ %.2f МБ",r.up.get()/1e6,r.down.get()/1e6));
            toggle.setEnabled(vpn||r!=null);
            toggle.setText(r==null?"Запустить":"Остановить");
            hint.setText((Bridge.error.isEmpty()?"":Bridge.error+"\n")+(r!=null?
                "Подключите USB, подтвердите отладку и введите код в USB Bridge на ПК. Приложение можно свернуть.":
                "Включите VPN и блокировку соединений без VPN. Разрешите приложению доступ к сети."));
            logs.setText(Journal.read(20));
            box.postDelayed(this,800);
        }
    };
    public void onResume(){super.onResume();tick.run();}
    public void onPause(){box.removeCallbacks(tick);super.onPause();}
}
