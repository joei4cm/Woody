package dev.mygo

import android.Manifest
import android.app.NotificationManager
import android.content.ContentProvider
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.database.Cursor
import android.net.Uri
import android.os.Build
import com.google.firebase.FirebaseApp
import com.google.firebase.FirebaseOptions
import com.google.firebase.messaging.FirebaseMessaging
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import org.json.JSONObject

private const val plugin = "woodyFCM"
private const val alert = "woody_alert"
private const val route = "woody_route"
@Volatile private var listening = false

private fun initialize(ctx: Context, options: JSONObject) {
    if (FirebaseApp.getApps(ctx).isEmpty()) {
        val config = FirebaseOptions.Builder()
            .setProjectId(options.getString("project"))
            .setApplicationId(options.getString("app"))
            .setGcmSenderId(options.getString("sender"))
            .setApiKey(options.getString("apiKey"))
            .build()
        FirebaseApp.initializeApp(ctx, config)
    }
}

// The OS may start only the messaging service. Restore public client
// options before Firebase handles the first notification in that process.
class WoodyFirebaseInit : ContentProvider() {
    override fun onCreate(): Boolean {
        val ctx = context ?: return false
        val data = ctx.getSharedPreferences(plugin, 0).getString("options", null)
        if (data != null) runCatching { initialize(ctx, JSONObject(data)) }
        return true
    }
    override fun query(u: Uri, p: Array<out String>?, s: String?, a: Array<out String>?, o: String?): Cursor? = null
    override fun insert(u: Uri, v: ContentValues?): Uri? = null
    override fun update(u: Uri, v: ContentValues?, s: String?, a: Array<out String>?): Int = 0
    override fun delete(u: Uri, s: String?, a: Array<out String>?): Int = 0
    override fun getType(u: Uri): String? = null
}

class WoodyNotifications : MyGoPlugin {
    init {
        PluginHost.onIntent = { if (listening) opened(it) }
    }
    private fun opened(intent: Intent) {
        // Firebase removes internal google.* extras on some SDK versions.
        // Only pass the two opaque hints. Go re-fetches the authorized record.
        val id = intent.getStringExtra(alert) ?: return
        val host = intent.getStringExtra(route) ?: return
        intent.removeExtra(alert)
        intent.removeExtra(route)
        PluginHost.emit(plugin, "opened", JSONObject().put(alert, id).put(route, host))
    }
    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            "listen" -> {
                listening = true
                PluginHost.activity?.intent?.let { opened(it) }
                reply.success(null)
            }
            "register" -> {
                val permissions = if (Build.VERSION.SDK_INT >= 33)
                    arrayOf(Manifest.permission.POST_NOTIFICATIONS) else emptyArray()
                PluginHost.requestPermissions(permissions) { granted ->
                    val ctx = PluginHost.context
                    val manager = ctx.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
                    if (!granted || (Build.VERSION.SDK_INT >= 24 && !manager.areNotificationsEnabled())) {
                        reply.failure(PluginFailure("Denied"))
                        return@requestPermissions
                    }
                    try {
                        initialize(ctx, args)
                        ctx.getSharedPreferences(plugin, 0).edit().putString("options", args.toString()).apply()
                        FirebaseMessaging.getInstance().token.addOnCompleteListener { task ->
                            if (task.isSuccessful) reply.success(JSONObject().put("token", task.result))
                            else reply.failure(PluginFailure("Unavailable"))
                        }
                    } catch (_: Exception) {
                        reply.failure(PluginFailure("Unavailable"))
                    }
                }
            }
            else -> reply.failure(PluginFailure("NoMethod"))
        }
    }
}

class WoodyMessages : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        // In a background-only process no Go UI exists. The next launch
        // always obtains the current token for locally enabled grants.
        if (listening) PluginHost.emit(plugin, "token", token)
    }
    override fun onMessageReceived(message: RemoteMessage) {
        if (listening) PluginHost.emit(plugin, "message", JSONObject(message.data))
    }
}
