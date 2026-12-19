import Foundation
import Network

final class WoodyNearby: NSObject, MyGoPlugin, NetServiceBrowserDelegate {
    private var browser: NetServiceBrowser?
    private var session = ""

    private var monitor: NWPathMonitor?

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        if method == "watch" {
            if monitor == nil {
                let observer = NWPathMonitor()
                observer.pathUpdateHandler = { _ in
                    DispatchQueue.main.async { PluginHost.emit("woodyNearby", "network", [:] as [String: String]) }
                }
                observer.start(queue: .main)
                monitor = observer
            }
            return reply(.success(nil))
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
