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
    Button toggle,settings;
    CheckBox hotspot;
    EditText pc;
    TextView fingerprint;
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
        line("USB Bridge • Beta 11",27,0xffffffff);
        hotspot=new CheckBox(this);
        hotspot.setText("Точка доступа без ADB");
        hotspot.setChecked(Bridge.relay==null || Bridge.direct);
        box.addView(hotspot);
        pc=new EditText(this);
        pc.setHint("IPv4 ПК для обратного Wi-Fi (необязательно)");
        pc.setSingleLine(true);
        box.addView(pc);
        state=line("",18,0xff65e3cf);
        line("КОД ДЛЯ КОМПЬЮТЕРА",13,0xffafc0da);
        code=line("",38,0xffffffff);
        code.setLetterSpacing(0.08f);
        fingerprint=line("",16,0xff65e3cf);
        stats=line("",17,0xffafc0da);
        toggle=new Button(this);
        GradientDrawable bg=new GradientDrawable();
        bg.setCornerRadius(dp(14)); bg.setColor(0xff65e3cf);
        toggle.setBackground(bg); toggle.setTextColor(0xff101929);
        toggle.setAllCaps(false); toggle.setTextSize(18);
        box.addView(toggle,-1,dp(56));
        hint=line("",16,0xffafc0da);
        if(Build.VERSION.SDK_INT>=30){
            settings=new Button(this);
            settings.setText("Настройки разработчика");
            settings.setAllCaps(false);
            box.addView(settings);
            settings.setOnClickListener(v->{
                try {startActivity(new Intent(android.provider.Settings.ACTION_APPLICATION_DEVELOPMENT_SETTINGS));}
                catch(android.content.ActivityNotFoundException | SecurityException e){
                    Toast.makeText(this,"Откройте настройки разработчика вручную",Toast.LENGTH_LONG).show();
                }
            });
        }
        CheckBox details=new CheckBox(this);
        details.setText("Журнал");
        box.addView(details);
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
        copy.setVisibility(View.GONE);
        clear.setVisibility(View.GONE);
        logs.setVisibility(View.GONE);
        details.setOnCheckedChangeListener((button,checked)->{
            int visibility=checked?View.VISIBLE:View.GONE;
            copy.setVisibility(visibility);
            clear.setVisibility(visibility);
            logs.setVisibility(visibility);
        });
        toggle.setOnClickListener(v->{
            Intent i=new Intent(this,Bridge.class).putExtra("hotspot",hotspot.isChecked()).putExtra("pc",pc.getText().toString().trim());
            if(Bridge.relay==null) startForegroundService(i); else stopService(i);
        });
        if(Build.VERSION.SDK_INT>=33 && checkSelfPermission("android.permission.POST_NOTIFICATIONS")!=0)
            requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"},1);
    }
    final Runnable tick=new Runnable(){
        public void run(){
            Relay r=Bridge.relay;
            pc.setVisibility(hotspot.isChecked()?View.VISIBLE:View.GONE);
            pc.setEnabled(r==null);
            hotspot.setEnabled(r==null);
            if(r!=null) hotspot.setChecked(Bridge.direct);
            if(settings!=null) settings.setVisibility(hotspot.isChecked()?View.GONE:View.VISIBLE);
            fingerprint.setVisibility(r!=null && Bridge.direct?View.VISIBLE:View.GONE);
            fingerprint.setText("Сверьте на ПК • "+Hotspot.fingerprint);
            boolean vpn=Bridge.vpn(Main.this);
            state.setText(!vpn?"VPN недоступен":r==null?"VPN активен":"Служба активна  •  VPN");
            code.setText(r==null?"—  —  —  —":Bridge.pin.substring(0,4)+" "+Bridge.pin.substring(4));
            stats.setText(r==null?"↑ 0 МБ     ↓ 0 МБ":String.format(Locale.getDefault(),"↑ %.2f МБ     ↓ %.2f МБ",r.up.get()/1e6,r.down.get()/1e6));
            toggle.setEnabled(vpn||r!=null);
            toggle.setText(r==null?"Запустить":"Остановить");
            hint.setText((Bridge.error.isEmpty()?"":Bridge.error+"\n")+(r!=null?
                (Bridge.direct?"Подключите ПК к точке доступа. Подтвердите совпадение отпечатка на ПК.":"Выберите ADB на ПК и введите код."):
                (hotspot.isChecked()?"Включите защищённую точку доступа и VPN. Служба будет доступна в локальной сети.":"Включите VPN и отладку ADB.")));
            if(logs.isShown()) logs.setText(Journal.read(20));
            box.postDelayed(this,800);
        }
    };
    public void onResume(){super.onResume();tick.run();}
    public void onPause(){box.removeCallbacks(tick);super.onPause();}
}
