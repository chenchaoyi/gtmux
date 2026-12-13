import Foundation

/// Posts owner-only session review-flag mutations to local or remote gtmux serve
/// (`POST /api/review-flag` or `POST /api/remote/<id>/api/review-flag`), with
/// standalone CLI fallback for local flags when serve is not running.
enum ReviewFlagClient {
    enum Action: String {
        case mark
        case clear
        case autoClear = "auto_clear"
        case clearAll = "clear_all"
    }

    static func payload(pane: String?, action: Action) -> Data? {
        var body: [String: String] = ["action": action.rawValue]
        if let pane, !pane.isEmpty {
            body["pane"] = pane
        }
        return try? JSONSerialization.data(withJSONObject: body)
    }

    static func request(
        pane: String?,
        action: Action,
        remoteID: String? = nil,
        endpoint: (baseURL: URL, token: String)
    ) -> URLRequest? {
        guard let body = payload(pane: pane, action: action) else { return nil }
        let path: String
        if let remoteID, !remoteID.isEmpty {
            let escaped = remoteID.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? remoteID
            path = "api/remote/\(escaped)/api/review-flag"
        } else {
            path = "api/review-flag"
        }
        var req = URLRequest(
            url: endpoint.baseURL.appendingPathComponent(path),
            cachePolicy: .reloadIgnoringLocalCacheData,
            timeoutInterval: 3.0
        )
        req.httpMethod = "POST"
        req.httpBody = body
        req.setValue("Bearer \(endpoint.token)", forHTTPHeaderField: "Authorization")
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
        return req
    }

    static func send(
        pane: String?,
        action: Action,
        remoteID: String? = nil,
        onDone: (() -> Void)? = nil
    ) {
        if let ep = RadarSnapshotReader.currentServeEndpoint(),
           let req = request(pane: pane, action: action, remoteID: remoteID, endpoint: ep) {
            URLSession.shared.dataTask(with: req) { _, _, _ in
                if let onDone {
                    DispatchQueue.main.async { onDone() }
                }
            }.resume()
            return
        }
        // Standalone fallback when local serve is not running.
        guard remoteID == nil else {
            if let onDone { DispatchQueue.main.async { onDone() } }
            return
        }
        var args: [String]?
        switch action {
        case .mark:
            if let pane, !pane.isEmpty { args = ["agents", "--mark-unread", pane] }
        case .clear:
            if let pane, !pane.isEmpty { args = ["agents", "--mark-read", pane] }
        case .clearAll:
            args = ["agents", "--clear-all-unread"]
        case .autoClear:
            // Focus/send CLI paths already invoke AutoClearReviewFlag in Go.
            args = nil
        }
        if let args {
            DispatchQueue.global(qos: .userInitiated).async {
                _ = GtmuxCLI.capture(args)
                if let onDone {
                    DispatchQueue.main.async { onDone() }
                }
            }
        } else if let onDone {
            DispatchQueue.main.async { onDone() }
        }
    }
}
