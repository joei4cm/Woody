import Foundation
import Darwin

final class WoodyNearby: NSObject, MyGoPlugin, NetServiceBrowserDelegate {
    private var browser: NetServiceBrowser?
    private var session = ""

    // Only hand the local tunnel address to Go, never the interface list.
    private func tunnelAddress() -> String {
        var first: UnsafeMutablePointer<ifaddrs>?
        guard getifaddrs(&first) == 0, let head = first else { return "" }
        defer { freeifaddrs(head) }
        var current: UnsafeMutablePointer<ifaddrs>? = head
        while let item = current {
            let entry = item.pointee
            current = entry.ifa_next
            guard let addr = entry.ifa_addr, addr.pointee.sa_family == AF_INET,
                  String(cString: entry.ifa_name).hasPrefix("utun") else { continue }
            let ip = addr.withMemoryRebound(to: sockaddr_in.self, capacity: 1) {
                UInt32(bigEndian: $0.pointee.sin_addr.s_addr)
            }
            if (ip & 0xffc00000) == 0x64400000 {
                return "100.\((ip >> 16) & 255).\((ip >> 8) & 255).\(ip & 255)"
            }
        }
        return ""
    }

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        if method == "tunnel" {
            return reply(.success(["address": tunnelAddress()]))
        }
        guard let id = args["session"] as? String else { return reply(.failure(PluginFailure("MissingSession"))) }
        switch method {
        case "start":
            browser?.stop()
            let search = NetServiceBrowser()
            session = id
            browser = search
            search.delegate = self
            search.searchForServices(ofType: "_woody._tcp.", inDomain: "local.")
        case "stop":
            if id == session {
                browser?.stop()
                browser = nil
            }
        default: return reply(.failure(PluginFailure("NoMethod")))
        }
        reply(.success(nil))
    }

    func netServiceBrowser(_ sender: NetServiceBrowser, didFind service: NetService, moreComing: Bool) {
        if sender === browser {
            PluginHost.emit("woodyNearby", "found", ["session": session, "name": service.name])
        }
    }
}
