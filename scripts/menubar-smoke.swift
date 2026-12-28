import AppKit
import ApplicationServices

// Probe only the selected, already running bundle. AX data and screenshots remain local.
func stop(_ reason: String, _ status: Int32 = 1) -> Never {
    FileHandle.standardError.write(Data((reason + "\n").utf8))
    exit(status)
}

func attribute(_ element: AXUIElement, _ key: String) -> CFTypeRef? {
    var result: CFTypeRef?
    return AXUIElementCopyAttributeValue(element, key as CFString, &result) == .success ? result : nil
}

func children(_ element: AXUIElement, _ key: String = "AXChildren") -> [AXUIElement] {
    attribute(element, key) as? [AXUIElement] ?? []
}

func until(_ check: () -> Bool) -> Bool {
    for _ in 0..<50 {
        if check() { return true }
        Thread.sleep(forTimeInterval: 0.1)
    }
    return false
}

guard CommandLine.arguments.count == 2 else { stop("Supply the full path to the installed Gtmux.app") }
let path = URL(fileURLWithPath: CommandLine.arguments[1]).resolvingSymlinksInPath()
guard let bundle = Bundle(url: path), bundle.bundleIdentifier == "com.gtmux.menubar",
      let version = bundle.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String,
      let binary = bundle.executableURL?.resolvingSymlinksInPath() else { stop("Unexpected app bundle", 2) }
let apps = NSRunningApplication.runningApplications(withBundleIdentifier: "com.gtmux.menubar").filter {
    $0.executableURL?.resolvingSymlinksInPath() == binary
}
guard apps.count == 1 else { stop("Start the selected installed app first", 2) }
guard AXIsProcessTrusted() else { stop("Accessibility unavailable. No action taken.", 2) }
let app = AXUIElementCreateApplication(apps[0].processIdentifier)
AXUIElementSetMessagingTimeout(app, 2)
guard let extras = attribute(app, "AXExtrasMenuBar"), CFGetTypeID(extras) == AXUIElementGetTypeID() else {
    stop("Menu extras unavailable", 2)
}
let items = children(extras as! AXUIElement).filter { attribute($0, "AXRole") as? String == "AXMenuBarItem" }
guard items.count == 1 else { stop("No unique gtmux status item", 2) }
func windows() -> [AXUIElement] { children(app, "AXWindows") }
let before = windows()
guard !before.contains(where: { attribute($0,"AXSubrole") as? String == "AXSystemDialog" }) else {
    stop("Dismiss existing dialogs first", 2)
}
// AppKit can expose a transient popover under the status item instead of AXWindows.
func panels() -> [AXUIElement] {
    let added = windows().filter { current in !before.contains(where: { CFEqual($0, current) }) }
    let nested = children(items[0])
    return nested.isEmpty ? added : nested
}
func press() -> Bool { AXUIElementPerformAction(items[0], kAXPressAction as CFString) == .success }
guard children(items[0]).isEmpty else { stop("Close the status panel before testing", 2) }
guard press() else { stop("Could not press the status item") }
guard until({
    let current = panels()
    return current.count == 1 && !children(current[0]).isEmpty
}) else {
    if panels().count == 1 || windows().count < before.count { _ = press() }
    stop("Expected one populated popover")
}
// Wait until the opening animation has settled before delivering the close action.
Thread.sleep(forTimeInterval: 0.6)
guard !panels().isEmpty, press(), until({ panels().isEmpty && windows().count == before.count }) else {
    stop("Popover did not close")
}
let receipt = ["version": version, "scenario": "menubar-open-close", "status": "pass"]
print(String(decoding: try JSONEncoder().encode(receipt), as: UTF8.self))
