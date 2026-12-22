package usb.bridge;

import java.util.ArrayDeque;
import java.util.Locale;
import java.text.SimpleDateFormat;
import java.util.Date;

final class Journal {
    private static final ArrayDeque<String> lines = new ArrayDeque<>();
    private static final SimpleDateFormat clock = new SimpleDateFormat("HH:mm:ss.SSS", Locale.ROOT);
    static synchronized void add(String line) {
        if(lines.size()>=1500) lines.removeFirst();
        lines.addLast(clock.format(new Date())+" "+line.substring(0,Math.min(400,line.length())).replace('\n',' ').replace('\r',' '));
    }
    static synchronized String read(int limit) {
        StringBuilder text=new StringBuilder();
        int skip=lines.size()-limit;
        for(String line:lines) if(skip--<=0) text.append(line).append('\n');
        return text.toString();
    }
    static synchronized void clear(){lines.clear();}
}
