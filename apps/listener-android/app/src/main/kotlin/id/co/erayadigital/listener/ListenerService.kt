package id.co.erayadigital.listener

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.service.notification.NotificationListenerService
import android.service.notification.StatusBarNotification

/** Meneruskan notifikasi dari aplikasi yang namanya ada di daftar paket. Isi notifikasi tidak dicatat ke log. */
class ListenerService : NotificationListenerService() {
    private val handler = Handler(Looper.getMainLooper())
    private val beat = object : Runnable {
        override fun run() {
            val cfg = Config(this@ListenerService)
            if (cfg.ready()) Events.sendHeartbeat(this@ListenerService, cfg)
            handler.postDelayed(this, 60_000)
        }
    }

    override fun onListenerDisconnected() { handler.removeCallbacks(beat) }

    override fun onDestroy() { handler.removeCallbacks(beat); super.onDestroy() }

    // Layanan foreground (ikon tetap di bilah status) agar HP yang hemat baterai tidak mematikan Listener dan memutus jaringannya.
    override fun onListenerConnected() {
        handler.removeCallbacks(beat)
        handler.post(beat)
        try {
            getSystemService(NotificationManager::class.java)
                .createNotificationChannel(NotificationChannel(CHANNEL, "Listener aktif", NotificationManager.IMPORTANCE_MIN))
            val n = Notification.Builder(this, CHANNEL)
                .setSmallIcon(android.R.drawable.stat_notify_sync_noanim)
                .setContentTitle("EraPay Listener aktif")
                .setContentText("Menunggu notifikasi pembayaran")
                .setOngoing(true)
                .build()
            if (Build.VERSION.SDK_INT >= 34) startForeground(1, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE) else startForeground(1, n)
        } catch (_: Exception) {
            // shortcut: bila sistem menolak foreground, Listener jalan seperti sebelumnya; upgrade bila terbukti sering mati.
        }
    }

    override fun onNotificationPosted(sbn: StatusBarNotification) {
        val cfg = Config(this)
        if (!cfg.ready() || sbn.packageName !in cfg.packages) return
        val n = sbn.notification
        if (n.flags and Notification.FLAG_GROUP_SUMMARY != 0) return // ringkasan grup hanya duplikat isi
        val ex = n.extras
        val title = ex.getCharSequence(Notification.EXTRA_TITLE)?.toString().orEmpty()
        val text = (ex.getCharSequence(Notification.EXTRA_BIG_TEXT) ?: ex.getCharSequence(Notification.EXTRA_TEXT))?.toString().orEmpty()
        if (title.isEmpty() && text.isEmpty()) return
        val (id, body) = Events.build(cfg, "notification.posted", sbn.packageName, title, text, sbn.postTime)
        SendWorker.enqueue(this, id, body)
    }

    private companion object {
        const val CHANNEL = "listener_active"
    }
}
