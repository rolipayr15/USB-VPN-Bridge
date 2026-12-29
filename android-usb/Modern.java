package usb.bridge;

import android.app.*;
import android.content.*;

// Only loaded on API 26 and above.
final class Modern {
    static void start(Context context, Intent intent) {
        context.startForegroundService(intent);
    }
    static Notification.Builder notification(Context context) {
        context.getSystemService(NotificationManager.class).createNotificationChannel(
            new NotificationChannel("link","USB Bridge Lite",NotificationManager.IMPORTANCE_LOW));
        return new Notification.Builder(context,"link");
    }
}
