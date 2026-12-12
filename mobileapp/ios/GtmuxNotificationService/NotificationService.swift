// Notification Service Extension — runs for every `mutable-content` remote push and
// attaches a status + agent-brand badge strip:
// waiting = red rounded square + two vertical bars (#EF4444),
// error = amber rounded square + exclamation mark (#F59E0B),
// hq-highlight = cyan rounded square + four-point spark (#06B6D4),
// done = green circle + check (#22C55E).
// When `agentKey` is present and matches a bundled UsageAgent-<key> icon, composites
// the agent icon in the leading square with the status badge pip in the bottom-right.

import UIKit
import UserNotifications

class NotificationService: UNNotificationServiceExtension {
    private var contentHandler: ((UNNotificationContent) -> Void)?
    private var bestAttemptContent: UNMutableNotificationContent?

    override func didReceive(_ request: UNNotificationRequest,
                             withContentHandler contentHandler: @escaping (UNNotificationContent) -> Void) {
        self.contentHandler = contentHandler
        guard let content = request.content.mutableCopy() as? UNMutableNotificationContent else {
            contentHandler(request.content)
            return
        }
        self.bestAttemptContent = content
        let kind = content.userInfo["kind"] as? String ?? ""
        let agentKey = (content.userInfo["agentKey"] as? String ?? "").lowercased()
        if let url = Self.badgeImage(kind: kind, agentKey: agentKey),
           let att = try? UNNotificationAttachment(identifier: "gtmux-badge", url: url, options: [
               UNNotificationAttachmentOptionsThumbnailClippingRectKey:
                   CGRect(x: 0, y: 0, width: Self.stripSquareFraction, height: 1).dictionaryRepresentation,
           ]) {
            content.attachments = [att]
        }
        contentHandler(content)
    }

    override func serviceExtensionTimeWillExpire() {
        if let contentHandler, let bestAttemptContent {
            contentHandler(bestAttemptContent)
        }
    }

    static let stripSquareFraction: CGFloat = 1.0 / 8.0

    private static func drawStatusGlyph(kind: String, in rect: CGRect) {
        let g = rect.width
        switch kind {
        case "waiting":
            UIColor(red: 0xEF / 255, green: 0x44 / 255, blue: 0x44 / 255, alpha: 1).setFill()
            UIBezierPath(roundedRect: rect, cornerRadius: g * 0.26).fill()
            UIColor.white.setFill()
            let bw = rect.width * 0.15, bh = rect.height * 0.44, gap = rect.width * 0.16
            let cy = rect.midY - bh / 2
            UIBezierPath(roundedRect: CGRect(x: rect.midX - gap / 2 - bw, y: cy, width: bw, height: bh), cornerRadius: bw / 2).fill()
            UIBezierPath(roundedRect: CGRect(x: rect.midX + gap / 2, y: cy, width: bw, height: bh), cornerRadius: bw / 2).fill()
        case "error":
            UIColor(red: 0xF5 / 255, green: 0x9E / 255, blue: 0x0B / 255, alpha: 1).setFill()
            UIBezierPath(roundedRect: rect, cornerRadius: g * 0.26).fill()
            UIColor.white.setFill()
            let bw = rect.width * 0.14, bh = rect.height * 0.34
            UIBezierPath(roundedRect: CGRect(x: rect.midX - bw / 2, y: rect.minY + rect.height * 0.20, width: bw, height: bh), cornerRadius: bw / 2).fill()
            let dot = rect.width * 0.15
            UIBezierPath(ovalIn: CGRect(x: rect.midX - dot / 2, y: rect.minY + rect.height * 0.64, width: dot, height: dot)).fill()
        case "hq-highlight":
            // Cyan rounded square + crisp four-point star matching Android PushNotificationsPolicy (#06B6D4).
            UIColor(red: 0x06 / 255, green: 0xB6 / 255, blue: 0xD4 / 255, alpha: 1).setFill()
            UIBezierPath(roundedRect: rect, cornerRadius: g * 0.26).fill()
            let spark = UIBezierPath()
            let cx = rect.midX, cy = rect.midY
            let outer = g * 0.30, inner = g * 0.11
            spark.move(to: CGPoint(x: cx, y: cy - outer))
            spark.addLine(to: CGPoint(x: cx + inner, y: cy - inner))
            spark.addLine(to: CGPoint(x: cx + outer, y: cy))
            spark.addLine(to: CGPoint(x: cx + inner, y: cy + inner))
            spark.addLine(to: CGPoint(x: cx, y: cy + outer))
            spark.addLine(to: CGPoint(x: cx - inner, y: cy + inner))
            spark.addLine(to: CGPoint(x: cx - outer, y: cy))
            spark.addLine(to: CGPoint(x: cx - inner, y: cy - inner))
            spark.close()
            UIColor.white.setFill()
            spark.fill()
        default:
            UIColor(red: 0x22 / 255, green: 0xC5 / 255, blue: 0x5E / 255, alpha: 1).setFill()
            UIBezierPath(ovalIn: rect).fill()
            let p = UIBezierPath()
            p.lineWidth = g * 0.1
            p.lineCapStyle = .round
            p.lineJoinStyle = .round
            p.move(to: CGPoint(x: rect.minX + rect.width * 0.28, y: rect.minY + rect.height * 0.52))
            p.addLine(to: CGPoint(x: rect.minX + rect.width * 0.44, y: rect.minY + rect.height * 0.66))
            p.addLine(to: CGPoint(x: rect.minX + rect.width * 0.74, y: rect.minY + rect.height * 0.36))
            UIColor.white.setStroke()
            p.stroke()
        }
    }

    static func badgeImage(kind: String, agentKey: String = "") -> URL? {
        let normalizedKind = (kind == "waiting" || kind == "error" || kind == "hq-highlight") ? kind : "done"
        let h: CGFloat = 160
        let s: CGFloat = h * 8
        let bundle = Bundle(for: NotificationService.self)
        let brandIcon = agentKey.isEmpty ? nil : UIImage(named: "UsageAgent-\(agentKey)", in: bundle, compatibleWith: nil)

        let img = UIGraphicsImageRenderer(size: CGSize(width: s, height: h)).image { ctx in
            let bg = UIColor(red: 0x1C / 255, green: 0x1C / 255, blue: 0x1F / 255, alpha: 1)
            bg.setFill()
            UIBezierPath(rect: CGRect(x: 0, y: 0, width: s, height: h)).fill()

            if let icon = brandIcon {
                let iconSize = h * 0.62
                let iconRect = CGRect(x: (h - iconSize) / 2, y: (h - iconSize) / 2, width: iconSize, height: iconSize)
                ctx.cgContext.saveGState()
                UIBezierPath(roundedRect: iconRect, cornerRadius: iconSize * 0.24).addClip()
                icon.draw(in: iconRect)
                ctx.cgContext.restoreGState()

                // Crisp status badge pip anchored at bottom-right of the leading square.
                let pipSize = h * 0.34
                let pipRect = CGRect(x: iconRect.maxX - pipSize * 0.72, y: iconRect.maxY - pipSize * 0.72, width: pipSize, height: pipSize)
                let ringRect = pipRect.insetBy(dx: -4, dy: -4)
                bg.setFill()
                UIBezierPath(roundedRect: ringRect, cornerRadius: ringRect.width * 0.32).fill()
                drawStatusGlyph(kind: normalizedKind, in: pipRect)
            } else {
                let g = h * 0.5
                let rect = CGRect(x: (h - g) / 2, y: (h - g) / 2, width: g, height: g)
                drawStatusGlyph(kind: normalizedKind, in: rect)
            }
        }
        guard let png = img.pngData() else { return nil }
        let url = FileManager.default.temporaryDirectory
            .appendingPathComponent("gtmux-badge-\(normalizedKind)-\(UUID().uuidString).png")
        do {
            try png.write(to: url, options: .atomic)
            return url
        } catch {
            return nil
        }
    }
}
