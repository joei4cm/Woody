package dev.mygo

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import org.json.JSONObject

class WoodyNearby : MyGoPlugin {
    private var session = ""
    private var listener: NsdManager.DiscoveryListener? = null

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        if (method == "tunnel") {
            val address = runCatching {
                val cm = PluginHost.context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
                val vpn = cm.activeNetwork ?: return@runCatching null
                if (cm.getNetworkCapabilities(vpn)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) != true) {
                    return@runCatching null
                }
                cm.getLinkProperties(vpn)?.linkAddresses?.map { it.address }?.firstOrNull {
                    val b = it.address
                    b.size == 4 && b[0].toInt() == 100 && b[1].toInt() in 64..127
                }?.hostAddress
            }.getOrNull()
            return reply.success(JSONObject().put("address", address ?: ""))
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
