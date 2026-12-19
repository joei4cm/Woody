package dev.mygo

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.Network
import android.net.LinkProperties
import android.os.Build
import android.os.Handler
import android.os.Looper
import org.json.JSONArray
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import org.json.JSONObject

class WoodyNearby : MyGoPlugin {
    private var session = ""
    private var listener: NsdManager.DiscoveryListener? = null

    private var watcher: ConnectivityManager.NetworkCallback? = null

    // Only use explicit host routes already exposed by Android's VPN.
    // Never turn an aggregate route into a list of guessed addresses.
    private fun peers(cm: ConnectivityManager): List<String> {
        val vpn = cm.activeNetwork ?: return emptyList()
        if (cm.getNetworkCapabilities(vpn)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) != true) return emptyList()
        val links = cm.getLinkProperties(vpn) ?: return emptyList()
        val local = links.linkAddresses.map { it.address }
        if (local.none { val b = it.address
                b.size == 4 && b[0].toInt() == 100 && b[1].toInt() in 64..127
            }) return emptyList()
        return links.routes.asSequence().map { it.destination }
            .filter { it.prefixLength == 32 && it.address !in local && it.address.address.size == 4 }
            .mapNotNull { it.address.hostAddress }.filter { it.startsWith("100.") }
            .distinct().take(128).toList()
    }

    private fun watch(cm: ConnectivityManager) {
        if (watcher != null || Build.VERSION.SDK_INT < 24) return
        val observer = object : ConnectivityManager.NetworkCallback() {
            private val main = Handler(Looper.getMainLooper())
            private var key = ""
            private fun changed() {
                main.post { PluginHost.emit("woodyNearby", "network", JSONObject()) }
            }
            override fun onLost(network: Network) { changed() }
            override fun onLinkPropertiesChanged(network: Network, props: LinkProperties) {
                val value = "$network/${props.interfaceName}/${props.linkAddresses.hashCode()}/${props.routes.hashCode()}"
                if (value != key) { key = value; changed() }
            }
            override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) {
                val value = listOf(NetworkCapabilities.TRANSPORT_WIFI, NetworkCapabilities.TRANSPORT_CELLULAR,
                    NetworkCapabilities.TRANSPORT_VPN).map { caps.hasTransport(it) }
                if (value != transports) { transports = value; changed() }
            }
            private var transports = emptyList<Boolean>()
        }
        cm.registerDefaultNetworkCallback(observer)
        watcher = observer
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        if (method == "watch" || method == "routes") {
            val cm = PluginHost.context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
            if (method == "watch") {
                runCatching { watch(cm) }
                return reply.success(null)
            }
            return reply.success(JSONObject().put("peers", JSONArray(runCatching { peers(cm) }.getOrDefault(emptyList()))))
        }
        val manager = PluginHost.context.getSystemService(Context.NSD_SERVICE) as NsdManager
        val id = args.getString("session")
        if (method == "start" || method == "stop" && id == session) {
            listener?.let { runCatching { manager.stopServiceDiscovery(it) } }
            listener = null
        }
        if (method == "start") {
            session = id
            val search = object : NsdManager.DiscoveryListener {
                override fun onDiscoveryStarted(type: String) {}
                override fun onDiscoveryStopped(type: String) {}
                override fun onStartDiscoveryFailed(type: String, code: Int) {}
                override fun onStopDiscoveryFailed(type: String, code: Int) {}
                override fun onServiceLost(info: NsdServiceInfo) {}
                override fun onServiceFound(info: NsdServiceInfo) {
                    PluginHost.emit("woodyNearby", "found", JSONObject().put("session", id).put("name", info.serviceName))
                }
            }
            try {
                manager.discoverServices("_woody._tcp.", NsdManager.PROTOCOL_DNS_SD, search)
                listener = search
            } catch (_: Exception) {
                return reply.failure(PluginFailure("Unavailable"))
            }
        }
        reply.success(null)
    }
}
