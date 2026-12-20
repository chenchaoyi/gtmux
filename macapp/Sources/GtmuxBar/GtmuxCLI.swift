import Foundation
import Darwin

/// GtmuxCLI locates and runs the cgo-free `gtmux` binary the app consumes.
/// The app is a pure consumer of the CLI's contract (`agents --json`, `focus`),
/// so gtmux-core stays the single data source.
enum GtmuxCLI {
    /// Resolved path to `gtmux`. Lookup order: $GTMUX_BIN → a sibling inside the
    /// app bundle (version-matched) → ~/.local/bin → PATH → Homebrew dirs.
    static let path: String = resolve()

    private static func resolve() -> String {
        let fm = FileManager.default
        if let env = ProcessInfo.processInfo.environment["GTMUX_BIN"], !env.isEmpty {
            return env
        }
        if let exe = Bundle.main.executablePath {
            let sibling = (exe as NSString).deletingLastPathComponent + "/gtmux"
            if fm.isExecutableFile(atPath: sibling) { return sibling }
        }
        let home = fm.homeDirectoryForCurrentUser.path
        for candidate in [
            "\(home)/.local/bin/gtmux",
            "/opt/homebrew/bin/gtmux",
            "/usr/local/bin/gtmux",
        ] where fm.isExecutableFile(atPath: candidate) {
            return candidate
        }
        return "/usr/bin/env" // last resort handled by callers (env gtmux …)
    }

    private static func makeProcess(_ args: [String], cwd: String? = nil) -> Process {
        let proc = Process()
        proc.environment = childEnvironment()
        // A cwd only matters for the few commands that are JUDGED by it. `gtmux knowledge`
        // accepts a mutation only from the HQ home (the cwd-keyed role rule that keeps
        // workers out of the quality gate), so a caller acting on the knowledge base runs
        // the verb FROM there rather than asking for an exemption.
        if let cwd { proc.currentDirectoryURL = URL(fileURLWithPath: cwd) }
        if path == "/usr/bin/env" {
            proc.executableURL = URL(fileURLWithPath: "/usr/bin/env")
            proc.arguments = ["gtmux"] + args
        } else {
            proc.executableURL = URL(fileURLWithPath: path)
            proc.arguments = args
        }
        return proc
    }

    /// The environment gtmux runs in. Identical to ours except PATH, which gets the
    /// usual install locations PREPENDED, and GTMUX_ACTOR, which names the app as the
    /// actor in gtmux's log.
    ///
    /// A GUI app inherits launchd's PATH — `/usr/bin:/bin:/usr/sbin:/sbin` — which has
    /// neither Homebrew prefix on it. gtmux shells out to real tools (cloudflared, brew,
    /// tmux, git), so with that PATH it reported cloudflared as "not installed" and
    /// Homebrew as "not installed to fetch it" on a Mac holding both in /usr/local/bin:
    /// switching to Anywhere from the menu bar silently could not work, while the exact
    /// same command from a terminal did. We already resolve gtmux ITSELF across these
    /// same directories; anything gtmux then calls deserves the same PATH.
    private static func childEnvironment() -> [String: String] {
        var env = ProcessInfo.processInfo.environment
        let extras = ["/opt/homebrew/bin", "/usr/local/bin", NSHomeDirectory() + "/.local/bin"]
        let current = env["PATH"] ?? "/usr/bin:/bin:/usr/sbin:/sbin"
        let have = Set(current.split(separator: ":").map(String.init))
        let prefix = extras.filter { !have.contains($0) }
        env["PATH"] = prefix.isEmpty ? current : prefix.joined(separator: ":") + ":" + current
        // What gtmux does for the app is recorded as the menu bar's act, not yours.
        env["GTMUX_ACTOR"] = "menubar"
        return env
    }

    /// A foreground loopback-only serve owned by LocalWorkspace. No launch agent
    /// or tunnel configuration is changed. Keep its output private and nonblocking.
    static func startLocalWorkspace() -> Process? {
        let proc = makeProcess(LocalWorkspace.serveArguments)
        proc.standardOutput = FileHandle.nullDevice
        proc.standardError = FileHandle.nullDevice
        proc.standardInput = FileHandle.nullDevice
        do { try proc.run(); return proc } catch { return nil }
    }

    /// Run gtmux and return its stdout (nil on failure). Blocking — call off-main.
    static func capture(_ args: [String]) -> Data? {
        let proc = makeProcess(args)
        let out = Pipe()
        proc.standardOutput = out
        proc.standardError = FileHandle.nullDevice
        do { try proc.run() } catch { return nil }
        let data = out.fileHandleForReading.readDataToEndOfFile()
        proc.waitUntilExit()
        return data
    }

    /// Outcome of a bounded read-only CLI poll.
    enum PollCLIResult: Equatable, Sendable {
        case ok(Data)
        case failed(status: Int32, stderr: String)
    }

    /// Read-only periodic work with structured failure diagnostics.
    static func capturePollResult(_ args: [String], timeout: TimeInterval = 15) -> PollCLIResult {
        let result = runBounded(makeProcess(args), timeout: timeout, outputLimit: 4_194_304, terminateDescendants: true)
        guard result.status == 0 else {
            logFailure(args, status: result.status)
            return .failed(status: result.status, stderr: result.stderr)
        }
        return .ok(Data(result.stdout.utf8))
    }

    /// Read-only periodic work: bounded lifetime/output, no empty-data fallback.
    static func capturePoll(_ args: [String], timeout: TimeInterval = 15) -> Data? {
        if case let .ok(data) = capturePollResult(args, timeout: timeout) {
            return data
        }
        return nil
    }

    /// This optional background write has its own failure/backoff owner. Do not
    /// also emit generic cli.failed records or retain terminal titles in logs.
    static func captureTabOrder() -> TabOrderRead {
        let result = runBounded(makeProcess(["save-tab-order", "--json"]), timeout: 6, outputLimit: 65_536, terminateDescendants: true)
        return TabOrderRead.decode(status: result.status, stdout: result.stdout)
    }

    /// Run gtmux and return its exit status + trimmed stderr. Blocking — call
    /// off-main. status is -1 if the process couldn't be launched. Used by
    /// state-changing commands (e.g. `tunnel --service`) that need to surface a
    /// failure reason instead of failing silently.
    static func captureResult(_ args: [String]) -> (status: Int32, stderr: String) {
        let proc = makeProcess(args)
        let err = Pipe()
        proc.standardOutput = FileHandle.nullDevice
        proc.standardError = err
        do { try proc.run() } catch { return (-1, "") }
        let data = err.fileHandleForReading.readDataToEndOfFile()
        proc.waitUntilExit()
        let msg = String(data: data, encoding: .utf8)?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        logFailure(args, status: proc.terminationStatus)
        return (proc.terminationStatus, msg)
    }

    /// logFailure records a state-changing call that did not succeed: the command's name
    /// and its exit status, never the rest of its arguments or its output, which can carry
    /// a reason someone typed or a pane's text. gtmux itself records what the command did.
    static func logFailure(_ args: [String], status: Int32) {
        guard status != 0 else { return }
        DiagLog.warn("cli.failed", "a gtmux command run by the app did not succeed",
                     ["command": args.first ?? "", "exit": Int(status)])
    }

    /// Run gtmux and return its exit status + BOTH streams, trimmed. Blocking — call
    /// off-main. status is -1 (with an empty stderr) if the process could not be launched
    /// at all, which is the case a caller has to word itself: there is no CLI output to
    /// quote when there was no CLI.
    ///
    /// Both pipes are drained concurrently. Reading one to the end and then the other
    /// deadlocks the moment the writer fills the pipe buffer of the stream nobody is
    /// reading yet — which the other two helpers dodge by pointing one stream at
    /// /dev/null, an option a caller that needs both does not have.
    /// Writes data to a child process stdin pipe without raising SIGPIPE or throwing an
    /// Objective-C `NSFileHandleOperationException` if the child exits early (broken pipe).
    static func writeStdinSafely(_ data: Data, to handle: FileHandle) {
        let fd = handle.fileDescriptor
        if fd >= 0 {
            _ = fcntl(fd, F_SETNOSIGPIPE, 1)
        }
        try? handle.write(contentsOf: data)
        try? handle.close()
    }

    static func captureFull(_ args: [String], cwd: String? = nil, stdin: String? = nil)
        -> (status: Int32, stdout: String, stderr: String) {
        let proc = makeProcess(args, cwd: cwd)
        let out = Pipe(), err = Pipe()
        proc.standardOutput = out
        proc.standardError = err
        // A secret rides stdin, never argv: `ps` prints arguments to anyone on the
        // machine, and a passphrase on the command line would sit there for the whole run.
        var input: Pipe?
        if stdin != nil {
            input = Pipe()
            proc.standardInput = input
        }
        do { try proc.run() } catch { return (-1, "", "") }
        if let input, let stdin {
            writeStdinSafely(Data((stdin + "\n").utf8), to: input.fileHandleForWriting)
        }
        var outData = Data(), errData = Data()
        let group = DispatchGroup()
        let q = DispatchQueue.global(qos: .userInitiated)
        group.enter()
        q.async {
            outData = out.fileHandleForReading.readDataToEndOfFile()
            group.leave()
        }
        group.enter()
        q.async {
            errData = err.fileHandleForReading.readDataToEndOfFile()
            group.leave()
        }
        group.wait()
        proc.waitUntilExit()
        let text = { (d: Data) in
            String(data: d, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        }
        logFailure(args, status: proc.terminationStatus)
        return (proc.terminationStatus, text(outData), text(errData))
    }

    /// Bounded diagnostic process. File-backed streams avoid hanging on inherited
    /// pipes when a child survives the diagnostic process. Arguments are passed directly, without a shell.
    static func captureBounded(_ args: [String], timeout: TimeInterval = 90, stdin: Data? = nil, outputLimit: Int = 1_048_576)
        -> (status: Int32, stdout: String, stderr: String) {
        runBounded(makeProcess(args), timeout: timeout, stdin: stdin, outputLimit: outputLimit)
    }
    static func runBounded(_ proc: Process, timeout: TimeInterval, stdin: Data? = nil, outputLimit: Int = 1_048_576, terminateDescendants: Bool = false) -> (status: Int32, stdout: String, stderr: String) {
        let fm = FileManager.default
        let dir = fm.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        do { try fm.createDirectory(at: dir, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700]) }
        catch { return (-1, "", "") }
        defer { try? fm.removeItem(at: dir) }
        let out = dir.appendingPathComponent("stdout"), err = dir.appendingPathComponent("stderr")
        fm.createFile(atPath: out.path, contents: nil, attributes: [.posixPermissions: 0o600])
        fm.createFile(atPath: err.path, contents: nil, attributes: [.posixPermissions: 0o600])
        guard let outHandle = try? FileHandle(forWritingTo: out), let errHandle = try? FileHandle(forWritingTo: err) else { return (-1, "", "") }
        defer { try? outHandle.close(); try? errHandle.close() }
        proc.standardOutput = outHandle; proc.standardError = errHandle; proc.standardInput = FileHandle.nullDevice
        var inputHandle: FileHandle?
        if let stdin {
            let input = dir.appendingPathComponent("stdin")
            guard fm.createFile(atPath: input.path, contents: stdin, attributes: [.posixPermissions: 0o600]),
                  let handle = try? FileHandle(forReadingFrom: input) else { return (-1, "", "cannot prepare stdin") }
            inputHandle = handle; proc.standardInput = handle
        }
        defer { try? inputHandle?.close() }
        let done = DispatchSemaphore(value: 0)
        proc.terminationHandler = { _ in done.signal() }
        do { try proc.run() } catch { return (-1, "", "") }
        // Foundation launches a separate process group on macOS. Check that fact
        // before signalling a group so a timeout can never signal the app's group.
        let group = terminateDescendants && getpgid(proc.processIdentifier) == proc.processIdentifier
            ? proc.processIdentifier : nil
        func stopProcess() {
            if let group { kill(-group, SIGTERM) }
            else if proc.isRunning { proc.terminate() }
            let exited = done.wait(timeout: .now() + 0.2) == .success
            if let group { kill(-group, SIGKILL) }
            else if proc.isRunning { kill(proc.processIdentifier, SIGKILL) }
            if !exited { _ = done.wait(timeout: .now() + 1) }
        }
        let limit = min(max(outputLimit, 1), 16_777_216)
        func oversized() -> Bool {
            [out, err].contains { file in
                ((try? fm.attributesOfItem(atPath: file.path)[.size] as? NSNumber)?.intValue ?? 0) > limit
            }
        }
        let deadline = ProcessInfo.processInfo.systemUptime + max(timeout, 0)
        while done.wait(timeout: .now() + 0.05) == .timedOut {
            if oversized() { stopProcess(); return (-3, "", "process output exceeds byte limit") }
            if ProcessInfo.processInfo.systemUptime >= deadline {
                stopProcess()
                return (-2, "", "timeout")
            }
        }
        func read(_ url: URL) -> String {
            guard let handle = try? FileHandle(forReadingFrom: url) else { return "" }
            defer { try? handle.close() }
            return String(data: (try? handle.read(upToCount: min(max(outputLimit, 1), 16_777_216))) ?? Data(), encoding: .utf8) ?? ""
        }
        for file in [out, err] {
            if let size = try? fm.attributesOfItem(atPath: file.path)[.size] as? NSNumber, size.intValue > limit { return (-3, "", "process output exceeds byte limit") }
        }
        return (proc.terminationStatus, read(out), read(err))
    }

    /// Fire-and-forget (focus / restore / new) — don't block the UI on it.
    static func spawn(_ args: [String]) { spawn(args, onExit: nil) }

    /// spawn, with a completion callback on the main queue.
    ///
    /// The fire-and-forget form is right for a jump — it is over before you look. It is
    /// wrong for anything SLOW: the restore row spawned and returned, so the menu bar had
    /// no idea the work was running, showed no change, and invited the second click that
    /// used to restore everything twice.
    static func spawn(_ args: [String], onExit: (() -> Void)?) {
        let proc = makeProcess(args)
        proc.standardOutput = FileHandle.nullDevice
        proc.standardError = FileHandle.nullDevice
        if let onExit {
            proc.terminationHandler = { _ in DispatchQueue.main.async(execute: onExit) }
        }
        do {
            try proc.run()
        } catch {
            // Never leave a caller waiting on a process that never started.
            if let onExit { DispatchQueue.main.async(execute: onExit) }
        }
    }
}
