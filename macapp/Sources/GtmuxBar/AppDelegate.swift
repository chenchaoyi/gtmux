import AppKit
import Carbon.HIToolbox
import Combine
import SwiftUI
import MacUsageWidgetSupport

final class AppDelegate: NSObject, NSApplicationDelegate {
    private var statusItem: NSStatusItem!
    /// Server mode shows as a thin ring on the EXISTING brand mark — not as a second
    /// status item. Two icons read as two apps; one icon in a different state reads as
    /// "gtmux is doing something". The ring is neutral, so the mark's colour still
    /// means only what it has always meant: the fleet's most urgent agent state.
    private let serverMode = ServerModeStore.shared
    /// Drives the awake dot's breathing. It exists ONLY while server mode is on —
    /// gtmux is otherwise a zero-animation app (DESIGN §10) and must not burn a timer
    /// redrawing a static icon. 2 FPS keeps the 2.4s breathing cycle smooth with 4x fewer redraws.
    static let awakeTimerInterval: TimeInterval = 0.5
    static let awakeCycleDuration: CGFloat = 2.4
    private var awakeTimer: Timer?
    private var awakePhase: CGFloat = 0
    private var systemSleeping = false
    private let popover = NSPopover()
    private lazy var menuPresentation = MenuPopoverPresentation(popover: popover)
    private let store = AgentStore()
    private let l10n = L10n.shared
    private let settings = AppSettings.shared
    private var timer: Timer?
    private var tabOrderTimer: Timer?
    private let tabOrderPoll = TabOrderPoll()
    private var resourceTimer: Timer?
    private var hotkey: GlobalHotkey?
    private var screenshotHotkey: GlobalHotkey?
    private var screenshotAgent: ScreenshotAgentSocket?
    private var cancellables = Set<AnyCancellable>()
    private var upgradeNotesPending = false

    // A notification click BOTH activates this accessory app (→ reopen) and delivers
    // to the notification delegate (→ didReceive, with the specific pane). These two
    // coordinate so the generic `focus --last` never races (or overrides) the jump to
    // the exact pane you clicked: didReceive stamps the jump + cancels a pending
    // reopen focus; reopen skips when a jump just happened, else defers as a fallback.
    private var pendingReopenFocus: DispatchWorkItem?
    private var lastNotificationJumpAt: Date?
    private var lastURLOpenAt: Date?
    private let usageWidgetPublisher = UsageWidgetPublisher()

    private var displayMode: DisplayMode { settings.displayMode }

    func applicationDidFinishLaunching(_ notification: Notification) {
        guard Paths.layout != .unavailable else {
            let alert = NSAlert()
            alert.messageText = l10n.tr("Storage is not ready", "数据目录尚未就绪")
            alert.informativeText = l10n.tr("Run gtmux doctor in a standalone terminal to check the migration before reopening the menu bar.", "请在独立终端运行 gtmux doctor，核对迁移状态后再打开菜单栏。")
            alert.runModal()
            NSApp.terminate(nil)
            return
        }
        dbg("launched")
        let version = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "?"
        DiagLog.info("menubar.start", "the menu bar app started", ["version": version, "cli": GtmuxCLI.path])
        // An LSUIElement app has NO main menu, so AppKit has no standard Edit menu to
        // route ⌘C/⌘V/⌘X/⌘A to the first responder — text fields (e.g. the Direct
        // access-code input) then can't paste. Installing a hidden Edit menu with the
        // standard editing selectors fixes copy/paste in EVERY text field, app-wide.
        // (The menu never shows — an agent app has no visible menu bar.)
        installEditMenu()
        // Single-instance, newest-wins: terminate any OTHER running GtmuxBar (same
        // bundle id) so a reinstall/update/manual reopen — or a stray copy at
        // /Applications alongside ~/Applications — can never leave two status items in
        // the menu bar. This one is the freshly-launched (newest) bundle, so it stays
        // and the older process goes. The updater's pkill is belt; this is suspenders.
        terminateOtherInstances()
        startScreenshotAgent()
        statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        // Stable autosave name so macOS restores the item's menu-bar slot across
        // relaunches. Without it, an ad-hoc `make app` (new code identity every
        // build) is treated as a brand-new extra and can land under the MacBook
        // notch — AX still reports a 52×24 item, but nothing is visible there
        // (2026-10-10, local install of #1542).
        statusItem.autosaveName = "gtmux.statusItem"
        if let button = statusItem.button {
            button.target = self
            button.action = #selector(statusItemClicked)
            // Left-click → popover; right-click (or ctrl-click) → context menu with
            // Quit. Without this an LSUIElement app is unquittable except via pkill.
            button.sendAction(on: [.leftMouseUp, .rightMouseUp])
        }

        // Server mode: poll slowly and mirror it into a dedicated indicator.
        serverMode.start()
        usageWidgetPublisher.start()
        PreferencesController.shared.showSessions = { [weak self] in
            guard let self, !self.popover.isShown else { return }
            self.togglePopover()
        }
        RemoteServersStore.shared.startBackgroundPolling()
        // A server-mode change only needs the mark redrawn — the ring is part of it.
        serverMode.$status
            .receive(on: RunLoop.main)
            .sink { [weak self] _ in self?.renderIcon(self?.store.agents ?? []) }
            .store(in: &cancellables)
        RemoteServersStore.shared.$remotes
            .receive(on: RunLoop.main)
            .sink { [weak self] _ in self?.renderIcon(self?.store.agents ?? []) }
            .store(in: &cancellables)

        _ = menuPresentation
        // NO frame animation: the list resizes while the popover is OPEN (agents come
        // and go every poll), and NSPopover animating a contentSize change under an
        // NSHostingController mis-draws the SwiftUI content mid-transition — the whole
        // popover rendered shifted/clipped (seen live 2026-08-08). Instant resize also
        // matches the design language (DESIGN.md: 动效最小).
        popover.animates = false
        // The panel's hosting controller is created ONCE and retained by NSPopover, so
        // closing the panel does not tear its SwiftUI graph down — a `.repeatForever`
        // animation inside it goes on running against a window nobody can see. Tell the
        // gate when the panel actually closes, whatever closed it.
        NotificationCenter.default.addObserver(
            forName: NSPopover.didCloseNotification, object: popover, queue: .main) { [weak self] _ in
            self?.lastPopoverClose = Date()
            // The panel's view tree STAYS. Tearing it down on close did stop the ring
            // animating against a hidden window, but it made every re-open lay out from
            // scratch: the first frame measured 168pt inside a window still sized 983 for
            // the previous content, so the panel opened with a band of empty space above
            // it and its last rows past the bottom edge. Measured on a re-open:
            //   menu: root=168 chrome=0 listContent=0    <- first pass, window still 983
            //   menu: root=983 chrome=167 listContent=844 <- settled
            // The animation is stopped by removing the RING instead (PanelVisibility).
            MenuVisibility.shared.setVisible(false)
        }
        let host = makeMenuHost()
        // ONE authority for the panel's size: the hosting controller reports what SwiftUI
        // actually drew, and NSPopover follows it.
        //
        // It used to be two. SwiftUI measured the panel and pushed that number into
        // popover.contentSize, while the hosting view kept sizing itself — and they
        // disagreed: measured `asked=420x983` against `drew=420x849`, a 134pt gap that
        // NSPopover filled with its own background. That is the band above the panel, with
        // the list's first rows pushed past the bottom edge. 849 is chrome + the list's
        // FIRST measurement (682); 983 is chrome + its settled one (816) — the window
        // followed the second, the view stayed on the first, and nothing reconciled them.
        host.sizingOptions = [.preferredContentSize]
        popover.contentViewController = host

        // Follow the panel's measured height with the popover's POSITION only. The size
        // is the hosting controller's (sizingOptions above, DESIGN §10's 2026-08-16
        // correction); this sink used to set popover.contentSize from PanelSize, and the
        // two disagreed. A panel that grew can still end up off the top of the screen, so
        // each new height re-anchors the popover.
        PanelSize.shared.$height
            .receive(on: RunLoop.main)
            .sink { [weak self] h in
                guard let self, h > 1 else { return }
                // NO size is set here any more — the hosting controller owns it (see
                // makeMenuHost). This sink stays only to REPAIR the position: a panel that
                // grew can end up off the top of the screen, and that is a different
                // question from how tall it should be.
                _ = h
                self.reanchorPopover()
                // Again on the next turn: the window does not always finish moving inside
                // this one, and the check makes a second call free when it already did.
                DispatchQueue.main.async { self.reanchorPopover() }
            }
            .store(in: &cancellables)

        // Repaint the status item whenever agents change.
        store.$agents.receive(on: RunLoop.main)
            .sink { [weak self] in self?.renderIcon($0) }
            .store(in: &cancellables)
        renderIcon([])

        store.refresh()
        store.refreshResource()
        store.refreshRestorePlan()
        resetTimer()

        // The HQ medallion's resource state (menubar-hq-state-parity) polls the machine
        // tier on a SLOW cadence — it changes on a hardware/human cadence, not per fast
        // tick — so it rides its own 25s timer, paused while macOS sleeps.
        startResourceTimer()

        // Quietly check for a newer release a few seconds after launch (throttled to
        // once/day inside Updater). If one exists, the popover shows a "new version"
        // banner the user can click to install — same effect as `gtmux update`.
        WhatsNewStore.shared.prepareLaunch()
        DispatchQueue.main.asyncAfter(deadline: .now() + 4) {
            Updater.shared.autoCheck()
            EnvironmentHealth.shared.autoCheck()
        }

        // GTMUXBAR_MEASURE opens and closes the panel by itself, so its geometry can be
        // read without a click — the only way to check WHERE the panel landed on a
        // machine where screen capture is permission-blocked. It repeats because a panel
        // that measures itself can creep a few points per opening, and one opening
        // cannot show that. Pair it with GTMUXBAR_DEBUG=1 and read stderr.
        if ProcessInfo.processInfo.environment["GTMUXBAR_MEASURE"] != nil {
            // The all-panes window sizes itself the same way and needs the same proof.
            DispatchQueue.main.asyncAfter(deadline: .now() + 2) { [weak self] in
                self?.perform(.browsePanes)
            }
            for i in 0..<6 {
                DispatchQueue.main.asyncAfter(deadline: .now() + 3 + Double(i) * 2) { [weak self] in
                    self?.togglePopover()
                }
            }
        }

        // Record the live terminal tab→session order on a SLOW timer (reads the
        // terminal via AppleScript, so not on the 1.5s poll) so `gtmux restore`
        // can replay your tab arrangement instead of tmux's alphabetical order.
        saveTabOrder()
        startTabOrderTimer()
        observeWorkspaceSleep()

        // Live-apply preference changes (refresh interval, status-bar display mode).
        settings.objectWillChange.receive(on: RunLoop.main).sink { [weak self] in
            DispatchQueue.main.async {
                self?.resetTimer()
                self?.renderIcon(self?.store.agents ?? [])
            }
        }.store(in: &cancellables)

        // Global hotkey ⌘⌥G opens the command palette (DESIGN §4 B); the menu-bar
        // click opens the popover.
        hotkey = GlobalHotkey(keyCode: UInt32(kVK_ANSI_G), modifiers: UInt32(cmdKey | optionKey)) { [weak self] in
            DispatchQueue.main.async { self?.toggleCommandPalette() }
        }
        // ⌥⌘4 starts a screenshot for an agent (menubar-screenshot-to-agent): the ⌥⌘ family,
        // shaped like the system's ⇧⌘4.
        screenshotHotkey = GlobalHotkey(keyCode: UInt32(kVK_ANSI_4), modifiers: UInt32(cmdKey | optionKey)) { [weak self] in
            DispatchQueue.main.async { self?.startScreenshot() }
        }

        // Deliver desktop notifications natively (replaces terminal-notifier): the
        // hook queues requests, we post them and jump on click.
        NotificationManager.shared.start(
            onJump: { [weak self] pane in self?.jumpFromNotification(pane) },
            onSend: { [weak self] pane, n in self?.sendText(pane, "\(n)") },
            onSendText: { [weak self] pane, text in self?.sendText(pane, text) })

        // Test seam: GTMUXBAR_SHOW_PALETTE auto-opens the palette so it can be
        // exercised without a (flaky) synthetic global keystroke. No-op normally.
        if ProcessInfo.processInfo.environment["GTMUXBAR_SHOW_PALETTE"] != nil {
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { [weak self] in
                self?.toggleCommandPalette()
            }
        }
        // Test seam: GTMUXBAR_SHOW_PREFS auto-opens the Preferences window — the only
        // interactive route is a status-item click, which a menu-bar manager (e.g. Ice)
        // can hide entirely, making Preferences unreachable for headless verification
        // and documentation screenshots. No-op normally.
        if ProcessInfo.processInfo.environment["GTMUXBAR_SHOW_PREFS"] != nil {
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { [weak self] in
                guard let self else { return }
                PreferencesController.shared.show(l10n: self.l10n, store: self.store)
            }
        }
        // Test seam: GTMUXBAR_SHOW_BROWSER auto-opens the pane browser window, so it
        // can be verified headlessly (the only interactive route is the ⚙ menu). No-op
        // normally.
        if ProcessInfo.processInfo.environment["GTMUXBAR_SHOW_BROWSER"] != nil {
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { [weak self] in
                guard let self else { return }
                PaneBrowserController.shared.show(l10n: self.l10n, radar: self.store)
            }
        }
    }

    private func toggleCommandPalette() {
        dbg("hotkey fired → toggle command palette")
        CommandPaletteController.shared.toggle(
            store: store, l10n: l10n,
            onJump: { [weak self] agent in
                guard let self else { return }
                if !agent.paneID.isEmpty && agent.needsReview && agent.reviewSource == "auto" {
                    ReviewFlagClient.send(pane: agent.paneID, action: .autoClear) { [store = self.store] in
                        store.refresh()
                    }
                }
                if agent.readableConversation && !agent.sessionID.isEmpty {
                    DesktopConversationController.shared.show(agent: agent, l10n: self.l10n)
                } else {
                    GtmuxCLI.spawn(agent.jumpArgs())
                }
            },
            onSecondary: { [weak self] agent in
                guard let self else { return }
                if agent.isSupervisor {
                    Task { @MainActor in HQWorkspaceController.shared.show(l10n: self.l10n) }
                } else if agent.readableConversation && !agent.sessionID.isEmpty {
                    DesktopConversationController.shared.show(agent: agent, l10n: self.l10n)
                } else {
                    GtmuxCLI.spawn(agent.jumpArgs())
                }
            },
            onSend: { [weak self] agent, n in self?.sendReply(agent, n) },
            onSendText: { [weak self] agent, text in self?.sendText(agent.paneID, text) },
            onCommand: { [weak self] cmd in self?.performPaletteCommand(cmd) },
            onOpenHQMatter: { [weak self] matter in
                guard let self else { return }
                Task { @MainActor in
                    HQWorkspaceController.shared.show(l10n: self.l10n, selection: .matter(matter.id))
                }
            },
            onOpenHQWorkspace: { [weak self] in
                guard let self else { return }
                Task { @MainActor in HQWorkspaceController.shared.show(l10n: self.l10n, selection: .overview) }
            },
            onJumpPaneID: { pane in
                guard !pane.isEmpty else { return }
                GtmuxCLI.spawn(["focus", pane])
            },
            onToggleReview: { [weak self] agent in
                guard let self, PaletteModel.isReviewableTmuxAgent(agent) else { return }
                let action: ReviewFlagClient.Action = agent.needsReview ? .clear : .mark
                ReviewFlagClient.send(pane: agent.paneID, action: action) { [store = self.store] in
                    store.refresh()
                }
            },
            onClearAllReview: { [weak self] in
                guard let self else { return }
                ReviewFlagClient.send(pane: nil, action: .clearAll) { [store = self.store] in
                    store.refresh()
                }
            },
            onUnwatch: { [weak self] agent in
                self?.unwatch(agent)
            })
    }

    private func performPaletteCommand(_ command: PaletteCommandID) {
        switch command {
        case .newSession:  perform(.newSession)
        case .screenshot:  startScreenshot()
        case .hqWorkspace: Task { @MainActor in HQWorkspaceController.shared.show(l10n: self.l10n) }
        case .hqBoard:     Task { @MainActor in HQWorkspaceController.shared.show(l10n: self.l10n, selection: .resource(.board)) }
        case .hqKnowledge: Task { @MainActor in HQWorkspaceController.shared.show(l10n: self.l10n, selection: .resource(.knowledge)) }
        case .hqUsage:     Task { @MainActor in HQWorkspaceController.shared.show(l10n: self.l10n, selection: .resource(.usage)) }
        case .browsePanes: perform(.browsePanes)
        case .restore:     perform(.restore)
        case .doctor:      perform(.environmentHealth)
        case .pairPhone:   perform(.pairPhone)
        case .preferences: perform(.preferences)
        }
    }

    private func startResourceTimer() {
        guard !systemSleeping, resourceTimer == nil else { return }
        resourceTimer = Timer.scheduledTimer(withTimeInterval: 25, repeats: true) { [weak self] _ in
            guard let self, !self.systemSleeping else { return }
            self.store.refreshResource()
            self.store.refreshRestorePlan()
        }
    }

    private func startTabOrderTimer() {
        guard !systemSleeping, tabOrderTimer == nil else { return }
        tabOrderTimer = Timer.scheduledTimer(withTimeInterval: 12, repeats: true) { [weak self] _ in
            self?.saveTabOrder()
        }
    }

    private func observeWorkspaceSleep() {
        let ws = NSWorkspace.shared.notificationCenter
        let sleepNames: [Notification.Name] = [
            NSWorkspace.screensDidSleepNotification,
            NSWorkspace.willSleepNotification,
        ]
        let wakeNames: [Notification.Name] = [
            NSWorkspace.screensDidWakeNotification,
            NSWorkspace.didWakeNotification,
        ]
        for name in sleepNames {
            ws.addObserver(forName: name, object: nil, queue: .main) { [weak self] _ in
                guard let self else { return }
                self.systemSleeping = true
                self.awakeTimer?.invalidate()
                self.awakeTimer = nil
                self.tabOrderTimer?.invalidate()
                self.tabOrderTimer = nil
                self.resourceTimer?.invalidate()
                self.resourceTimer = nil
                self.serverMode.stop()
                self.usageWidgetPublisher.stop()
                RemoteServersStore.shared.stopBackgroundPolling()
            }
        }
        for name in wakeNames {
            ws.addObserver(forName: name, object: nil, queue: .main) { [weak self] _ in
                guard let self, self.systemSleeping else { return }
                self.systemSleeping = false
                self.startTabOrderTimer()
                self.startResourceTimer()
                self.serverMode.resume()
                self.usageWidgetPublisher.start()
                self.syncAwakeTimer(self.serverMode.status?.isOn == true)
                self.store.refresh()
                self.store.refreshResource()
                RemoteServersStore.shared.startBackgroundPolling()
            }
        }
    }

    private func saveTabOrder() {
        guard !systemSleeping, tabOrderPoll.begin(now: ProcessInfo.processInfo.systemUptime) else { return }
        DispatchQueue.global(qos: .utility).async {
            let result = GtmuxCLI.captureTabOrder()
            guard let event = self.tabOrderPoll.finish(result, now: ProcessInfo.processInfo.systemUptime) else { return }
            let attrs: [String: Any] = ["reason": event.reason, "failures": event.failures, "duration_seconds": event.duration, "next_retry_seconds": event.retry]
            if event.recovered {
                DiagLog.info("tab-order.recovered", "terminal tab order saved again", attrs)
            } else {
                DiagLog.warn("tab-order.unavailable", "terminal tab order could not be saved", attrs)
            }
        }
    }

    private func resetTimer() {
        timer?.invalidate()
        timer = Timer.scheduledTimer(withTimeInterval: settings.refreshInterval, repeats: true) { [weak self] _ in
            guard let self, !self.systemSleeping else { return }
            self.store.refresh()
            // Keep lost-FSEvent notification recovery active even when unchanged polls skip SwiftUI redraws.
            NotificationManager.shared.reconcile(
                waitingPanes: Set(self.store.agents.filter { $0.state == .waiting }.map { $0.paneID }))
            if self.popover.isShown {
                RemoteAccess.shared.refreshClients() // keep the remote-viewer indicator live while open
                ShareStore.shared.refresh()          // keep the shared-input exposure indicator live while open
            }
        }
    }

    /// Shared urgency/empty calculation so both `renderIcon` and the awake-breathing timer
    /// reflect remote waiting agents consistently without flashing away the waiting icon.
    static func statusGlyphState(localMostUrgent: Status, localTotal: Int, remoteWaiting: Int) -> (urgent: Status, empty: Bool) {
        let empty = localTotal == 0 && remoteWaiting == 0
        let urgent: Status = remoteWaiting > 0 ? .waiting : localMostUrgent
        return (urgent, empty)
    }

    private func renderIcon(_ agents: [Agent]) {
        // Delivery recovery and withdrawal must also run when the status item hides.
        NotificationManager.shared.reconcile(
            waitingPanes: Set(agents.filter { $0.state == .waiting }.map { $0.paneID }))
        guard let button = statusItem.button else { return }
        let remoteWaiting = RemoteServersStore.shared.totalRemoteWaiting
        let (urgent, empty) = Self.statusGlyphState(
            localMostUrgent: store.mostUrgent,
            localTotal: store.total,
            remoteWaiting: remoteWaiting
        )

        // hide-when-idle: only show when something is waiting on you.
        if displayMode == .hideWhenIdle {
            statusItem.isVisible = (store.waiting + remoteWaiting) > 0
            if (store.waiting + remoteWaiting) == 0 { return }
        } else {
            statusItem.isVisible = true
        }

        let dark = button.effectiveAppearance.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
        let awake = serverMode.status?.isOn == true
        syncAwakeTimer(awake)
        button.image = StatusItemGlyph.image(mostUrgent: urgent, empty: empty, dark: dark,
                                            awake: awake, phase: awakePhase)
        let badge: String
        if displayMode == .dot {
            badge = ""
        } else if remoteWaiting > 0 {
            badge = "\(store.waiting + remoteWaiting)"
        } else {
            badge = store.badge
        }
        button.title = badge.isEmpty ? "" : " \(badge)"
        button.imagePosition = badge.isEmpty ? .imageOnly : .imageLeft
        var tip = statusItemTooltip(
            waiting: store.waiting,
            working: store.working,
            total: store.total,
            awake: awake,
            zh: L10n.shared.lang == "zh")
        if remoteWaiting > 0 {
            tip += L10n.shared.lang == "zh"
                ? " · 远端：\(remoteWaiting) 待输入"
                : " · Remote: \(remoteWaiting) waiting"
        }
        button.toolTip = tip
    }

    /// Install a minimal main menu with a standard Edit submenu so ⌘X/⌘C/⌘V/⌘A route
    /// to the first responder's cut:/copy:/paste:/selectAll: (an LSUIElement app has no
    /// main menu otherwise, so text fields can't paste). The menu never renders — an
    /// agent app shows no menu bar — it exists purely for keyboard-shortcut routing.
    private func installEditMenu() {
        let mainMenu = NSMenu()
        let appItem = NSMenuItem()
        mainMenu.addItem(appItem)
        let appMenu = NSMenu(title: "gtmux")
        appItem.submenu = appMenu
        let settingsItem = NSMenuItem(
            title: l10n.tr("Settings…", "设置…"),
            action: #selector(openSettingsFromMenu),
            keyEquivalent: ",")
        settingsItem.target = self
        appMenu.addItem(settingsItem)
        appMenu.addItem(.separator())
        appMenu.addItem(NSMenuItem(title: l10n.tr("Close Window", "关闭窗口"), action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w"))

        let editItem = NSMenuItem()
        mainMenu.addItem(editItem)
        let edit = NSMenu(title: "Edit")
        editItem.submenu = edit
        let items: [(String, String, String)] = [
            ("Undo", "undo:", "z"),
            ("Redo", "redo:", "Z"),
            ("", "", ""), // separator
            ("Cut", "cut:", "x"),
            ("Copy", "copy:", "c"),
            ("Paste", "paste:", "v"),
            ("Select All", "selectAll:", "a"),
        ]
        for (title, sel, key) in items {
            if sel.isEmpty {
                edit.addItem(.separator())
            } else {
                edit.addItem(NSMenuItem(title: title, action: NSSelectorFromString(sel), keyEquivalent: key))
            }
        }
        NSApp.mainMenu = mainMenu
    }

    @objc private func openSettingsFromMenu() {
        popover.performClose(nil)
        PreferencesController.shared.show(l10n: l10n, store: store)
    }

    /// Route the status-item click by mouse button: right-click (or ctrl-click, the
    /// macOS convention) opens a small context menu — Quit lives there, since an
    /// LSUIElement app has no Dock icon or app menu to quit from — and a plain
    /// left-click toggles the popover as before.
    @objc private func statusItemClicked() {
        let ev = NSApp.currentEvent
        let ctrlClick = ev?.type == .leftMouseUp && ev?.modifierFlags.contains(.control) == true
        if ev?.type == .rightMouseUp || ctrlClick {
            showContextMenu()
        } else {
            togglePopover()
        }
    }

    /// Show the right-click menu. NSStatusItem shows an attached `menu` on ANY
    /// click, which would eat the left-click popover — so attach it only for this
    /// click, pop it via performClick, then detach.
    private func showContextMenu() {
        if popover.isShown { popover.performClose(nil) }
        let menu = NSMenu()
        let quit = NSMenuItem(title: l10n.tr("Quit gtmux", "退出 gtmux"),
                              action: #selector(quitApp), keyEquivalent: "q")
        quit.target = self
        menu.addItem(quit)
        statusItem.menu = menu
        statusItem.button?.performClick(nil)
        statusItem.menu = nil // left-click must keep opening the popover
    }

    /// Quitting hides the server-mode indicator while the STATE persists — the guard
    /// and the heartbeat own it, not this app. So warn, and offer to switch it off,
    /// rather than letting a user quit into a Mac that silently never sleeps with no
    /// visible sign of why. Quitting anyway is fine: `gtmux serve` keeps the heartbeat
    /// and the CLI/phone can still see and end it.
    /// Start the breathing timer when server mode turns on, and — just as important —
    /// tear it down the moment it turns off, so an idle gtmux is idle.
    private func syncAwakeTimer(_ awake: Bool) {
        if awake, !systemSleeping, awakeTimer == nil {
            awakeTimer = Timer.scheduledTimer(withTimeInterval: Self.awakeTimerInterval, repeats: true) { [weak self] _ in
                guard let self, let button = self.statusItem.button else { return }
                // 2.4s cycle at 2 FPS: slow enough to read as breathing with 4x fewer CoreGraphics redraws.
                self.awakePhase += CGFloat(Self.awakeTimerInterval) / Self.awakeCycleDuration
                if self.awakePhase > 1 { self.awakePhase -= 1 }
                let dark = button.effectiveAppearance.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
                let (urgent, empty) = Self.statusGlyphState(
                    localMostUrgent: self.store.mostUrgent,
                    localTotal: self.store.total,
                    remoteWaiting: RemoteServersStore.shared.totalRemoteWaiting
                )
                button.image = StatusItemGlyph.image(
                    mostUrgent: urgent, empty: empty,
                    dark: dark, awake: true, phase: self.awakePhase)
            }
        } else if !awake || systemSleeping, let t = awakeTimer {
            t.invalidate()
            awakeTimer = nil
            awakePhase = 0
        }
    }

    @objc private func quitApp() {
        if serverMode.status?.isOn == true {
            let a = NSAlert()
            a.messageText = l10n.tr("Server mode is still on",
                                    "服务器模式仍然开着")
            a.informativeText = l10n.tr(
                "Quitting hides the indicator, but this Mac will keep running with the lid closed. You can still turn it off with gtmux awake off or from your phone.",
                "退出应用后，服务器模式仍会开启，Mac 合盖后继续运行。可在手机上关闭，或运行 gtmux awake off。")
            for title in ServerModeQuitChoice.buttonTitles(l10n: l10n) {
                a.addButton(withTitle: title)
            }
            switch ServerModeQuitChoice.choice(for: a.runModal()) {
            case .turnOffAndQuit:
                serverMode.turnOff { NSApp.terminate(nil) }
                return
            case .cancel:
                return
            case .quitKeepingServerMode:
                break
            }
        }
        NSApp.terminate(nil)
    }

    /// A FRESH hosting controller for the panel, built at each open.
    ///
    /// The panel's SwiftUI graph used to be built once and kept by NSPopover for the life
    /// of the app. That is what let the working ring's `.repeatForever` go on animating
    /// against a panel nobody could see: measured on a fresh build, one working agent,
    /// 0.1–0.3 % CPU before the panel was ever opened and 4.6–11 % after opening and
    /// CLOSING it, climbing with every re-open. The commander's 3.5-hour-old menu bar sat
    /// at 20 %, and 87.9 % with surfaces open.
    ///
    /// Telling the ring to stop was tried first and did NOT work: a running repeatForever
    /// keeps going even after its driving state flips and the animation is replaced with
    /// nil (verified — the gate reached `false`, the CPU stayed). What reliably ends an
    /// animation is not having the view. So the graph is built on open and dropped on
    /// close. Nothing visible is lost: what the panel remembers (folded sections, the
    /// language, the watched set) lives in stores that outlive it, not in view state.
    private func makeMenuHost() -> NSHostingController<MenuView> {
        NSHostingController(
            rootView: MenuView(
                store: store, l10n: l10n,
                onJump: { [weak self] in self?.jump($0) },
                onAction: { [weak self] in self?.perform($0) },
                onConversation: { [weak self] agent in
                    guard let self else { return }
                    self.popover.performClose(nil)
                    DesktopConversationController.shared.show(agent: agent, l10n: self.l10n)
                },
                onFollow: { [weak self] agent in
                    guard let self else { return }
                    self.popover.performClose(nil)
                    SessionFollowController.shared.show(agent: agent, l10n: self.l10n, onSaved: { [weak self] in self?.store.refresh() })
                },
                onAdopt: { [weak self] in self?.adopt($0) },
                onSend: { [weak self] in self?.sendReply($0, $1) },
                onUnwatch: { [weak self] in self?.unwatch($0) },
                onScreenshot: { [weak self] agent in self?.startScreenshot(preferredPaneID: agent.paneID) },
                onClose: { [weak self] in self?.popover.performClose(nil) }))
    }

    /// When the panel last closed — the mouse-DOWN half of a click on the status item
    /// lands here before the action does. See PopoverClick.
    private var lastPopoverClose = Date.distantPast

    @objc private func togglePopover() {
        guard let button = statusItem.button else { return }
        if popover.isShown { popover.performClose(nil); return }
        // A click on the status item while the panel is OPEN never reaches here as a
        // close: the panel is `.transient`, so AppKit dismisses it on mouse-DOWN and our
        // action fires on mouse-UP, by which time `isShown` is already false — we would
        // reopen the panel the user just asked to close. To them that is a click that did
        // nothing, and clicking again (the natural response) closes-and-reopens again.
        if PopoverClick.reopenIsAnEcho(ofCloseAt: lastPopoverClose, now: Date()) { return }
        PanelSize.shared.targetVisibleHeight = (button.window?.screen ?? NSScreen.main)?.visibleFrame.height
        WhatsNewStore.shared.autoCheck { [weak self] in
            guard let self else { return }
            self.upgradeNotesPending = true
            // Never activate a reading window from a hidden/background menu.
            if self.popover.isShown { _ = self.presentPendingUpgradeNotes() }
        }
        MenuVisibility.shared.setVisible(true)
        // The popover and the center-screen command palette must never coexist.
        CommandPaletteController.shared.dismiss()
        store.refresh()
        RemoteAccess.shared.refreshClients()
        ShareStore.shared.refresh()
        store.refreshRestorePlan()
        EnvironmentHealth.shared.refreshIfStale()
        // Check for a new release each time the menu is opened (throttled inside
        // Updater) so the "new version" banner is fresh when you actually look —
        // not just once a day.
        Updater.shared.autoCheck()
        // Activate FIRST: a hotkey press from another app must make gtmux active,
        // else the transient popover dismisses immediately.
        NSApp.activate(ignoringOtherApps: true)
        menuPresentation.prepareToShow(restoring: store.restoring)
        popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
        popover.contentViewController?.view.window?.makeKey()
        logPopoverGeometry()
        _ = presentPendingUpgradeNotes()
    }

    private func presentPendingUpgradeNotes() -> Bool {
        guard upgradeNotesPending, popover.isShown else { return false }
        guard WhatsNewStore.shared.upgradeDue else { upgradeNotesPending = false; return false }
        let presented = menuPresentation.presentAutomaticNotes {
            WhatsNewController.shared.show(l10n: l10n, automatically: true)
        }
        if presented { upgradeNotesPending = false }
        return presented
    }

    /// reanchorPopover puts an already-open panel back under the status item — but ONLY
    /// when it has actually left the screen.
    ///
    /// A resize while the popover is OPEN does not re-attach it. With a big fleet the
    /// first opening lands thousands of points off-screen and only snaps back half a
    /// second later, when some later resize happens to fix it — measured at 300 agents,
    /// the window sat at y=-3504 for 0.5s. Re-showing re-runs AppKit's own positioning,
    /// which is the thing that knows where a popover belongs.
    ///
    /// It is a REPAIR, not a routine: the panel resizes whenever the fleet changes, which
    /// is every poll, and re-showing each time would restart the panel's appearance — and
    /// with it the keyboard selection — under a user who is arrowing through rows. The
    /// check is also what stops the loop, since a re-show is itself a layout.
    private func reanchorPopover() {
        guard popover.isShown, let button = statusItem.button,
              let win = popover.contentViewController?.view.window,
              let screen = button.window?.screen ?? NSScreen.main else { return }
        guard PanelMetrics.hasLeftTheScreen(window: win.frame,
                                            screenFrame: screen.frame,
                                            visibleFrame: screen.visibleFrame) else { return }
        popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
    }

    /// logPopoverGeometry reports where the panel ACTUALLY landed, once layout has
    /// settled. The popover-off-the-top-edge bug (v0.50.0) survived two fixes that were
    /// reasoned about on paper; every hypothesis died on contact with a real number, so
    /// the numbers are readable now: run the app with GTMUXBAR_DEBUG=1.
    private func logPopoverGeometry() {
        guard ProcessInfo.processInfo.environment["GTMUXBAR_DEBUG"] != nil else { return }
        for t in [0.05, 0.15, 0.35, 0.75, 1.5] {
        DispatchQueue.main.asyncAfter(deadline: .now() + t) { [weak self] in
            guard let self else { return }
            let scr = self.statusItem.button?.window?.screen ?? NSScreen.main
            let vf = scr?.visibleFrame ?? .zero
            let f = scr?.frame ?? .zero
            let size = self.popover.contentSize
            // The HOSTING VIEW's own frame — what SwiftUI actually drew. contentSize is
            // only what we ASKED for; when the two disagree the popover pads the
            // difference with its own background, which is the band the commander sees.
            let host = self.popover.contentViewController?.view.frame ?? .zero
            let win = self.popover.contentViewController?.view.window?.frame ?? .zero
            // The panel legitimately reaches the top of the display — its arrow tucks
            // under the menu bar — so the ceiling is the screen's own frame, not the
            // menu-bar-excluding visibleFrame. The floor is the Dock.
            let fits = win.minY >= vf.minY && win.maxY <= f.maxY
            dbg(String(format:
                "geom+%.2fs: screen=%.0fx%.0f visible=%.0fx%.0f@y%.0f | asked=%.0fx%.0f | drew=%.0fx%.0f | window=%.0fx%.0f@y%.0f (top=%.0f) | onScreen=%@",
                t, f.width, f.height, vf.width, vf.height, vf.minY,
                size.width, size.height,
                host.width, host.height,
                win.width, win.height, win.minY, win.maxY,
                fits ? "yes" : "NO — clipped"))
            // A disagreement between what we asked for and what was drawn is invisible on
            // screen except as a band of empty panel — which is how it went unnoticed
            // through two releases. Say it loudly instead.
            if abs(size.height - host.height) >= 2 {
                dbg(String(format: "geom: MISMATCH asked=%.0f drew=%.0f — the difference renders as empty panel",
                           size.height, host.height))
            }
        }
        }
    }

    private func jump(_ agent: Agent) {
        popover.performClose(nil)
        GtmuxCLI.spawn(agent.jumpArgs())
    }

    /// Adopt a sensed non-tmux session the core reports adoptable: confirm, then
    /// `gtmux adopt <session_id>`, which resumes the conversation in a fresh tmux session
    /// + terminal tab and, once the resumed agent has taken over, tries to close the
    /// original process. That is best-effort (an unknown pid, a reused one, or a failed
    /// signal leaves it running), and the original terminal tab stays open.
    private func adopt(_ agent: Agent) {
        guard agent.adoptable, !agent.sessionID.isEmpty else { return }
        let a = NSAlert()
        a.messageText = l10n.tr("Move into tmux?", "转入 tmux？")
        a.informativeText = l10n.tr(
            "Resumes the conversation in a new tmux session. Once it is running there, gtmux tries to close the original process. The original terminal tab stays open.",
            "会在新的 tmux session 里恢复这段对话；恢复成功后，gtmux 会尝试关闭原来的进程。原终端标签页会保留。")
        a.addButton(withTitle: l10n.tr("Move to tmux", "转入 tmux"))
        a.addButton(withTitle: l10n.tr("Cancel", "取消"))
        if a.runModal() == .alertFirstButtonReturn {
            GtmuxCLI.spawn(["adopt", agent.sessionID])
            popover.performClose(nil)
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.6) { [weak self] in self?.store.refresh() }
        }
    }

    /// In-place reply (A1/A3): send the chosen option to the pane and re-poll soon
    /// so the row flips to working. Stays in the popover (no close).
    private func sendReply(_ agent: Agent, _ n: Int) { sendText(agent.paneID, "\(n)") }

    /// Stop watching a promoted plain pane (tiered-pane-control): drop its watched
    /// marker and re-poll so it leaves the radar's watched section.
    private func unwatch(_ agent: Agent) {
        guard !agent.paneID.isEmpty else { return }
        GtmuxCLI.spawn(["panes", "unwatch", agent.paneID])
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) { [weak self] in self?.store.refresh() }
    }

    /// Preserves the open menu so it can be captured. Capturing and annotating
    /// never touch a pane; only the editor's Send does, when the user presses it.
    private func startScreenshot(preferredPaneID: String? = nil) {
        ScreenshotController.shared.start(store: store, l10n: l10n, preferredPaneID: preferredPaneID, prepareSurfaces: { [weak self] in
            self?.menuPresentation.screenshotStarted()
            CommandPaletteController.shared.dismiss()
        }, finishSurfaces: { [weak self] outcome in
            self?.menuPresentation.screenshotFinished(outcome)
        })
    }

    /// Send literal text to a pane (notification 1/2/3 + free-text reply, A2).
    private func sendText(_ pane: String, _ text: String) {
        guard !pane.isEmpty else { return }
        GtmuxCLI.spawn(["send", pane, text])
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.4) { [weak self] in self?.store.refresh() }
    }

    private func perform(_ action: MenuAction) {
        // Preferences / Pair open a REAL window. Close the (transient, high-window-level)
        // popover FIRST — otherwise the popover stays in front and the window opens hidden
        // behind it, and dismissing the popover later leaves the window orphaned. One
        // surface at a time: the popover gives way to the window (like newSession does).
        switch action {
        case .localWorkspace:
            popover.performClose(nil)
            LocalWorkspace.shared.open(l10n: l10n)
        case .restore:
            // A second click while one is in flight does nothing here, and would be
            // refused by the CLI anyway — two guards, because the trigger can also come
            // from a terminal or the phone, and only the CLI sees those.
            guard !store.restoring else { break }
            menuPresentation.restoreStarted()
            store.beginRestore()
            // --from-app: macOS pins a process tree's PERMISSION IDENTITY to the app
            // that created it, so a tmux server started as this app's child makes every
            // agent inside it — and every command those agents run — ask macOS in
            // Gtmux.app's name. A restore started from a terminal is already attributed
            // to that terminal, which is honest; only an app has to say so, because
            // gtmux cannot read its own attribution. See startBootServer.
            DispatchQueue.global(qos: .userInitiated).async { [weak self] in
                // A large working set opens many tabs; use a restore budget, not the short diagnostic deadline.
                let result = GtmuxCLI.captureBounded(["restore", "--from-app"], timeout: 1800)
                GtmuxCLI.logFailure(["restore"], status: result.status)
                DispatchQueue.main.async {
                    self?.store.endRestore(failed: result.status != 0)
                    self?.store.refreshRestorePlan()
                    self?.store.refresh()
                }
            }
        case .newSession: newSession() // manages its own popover close + prompt
        case .environmentHealth:
            popover.performClose(nil)
            EnvironmentHealthController.shared.show(l10n: l10n)
        case .whatsNew:
            popover.performClose(nil)
            WhatsNewController.shared.show(l10n: l10n)
        case .preferences:
            popover.performClose(nil)
            PreferencesController.shared.show(l10n: l10n, store: store)
        case .addServer:
            popover.performClose(nil)
            PreferencesController.shared.show(l10n: l10n, store: store, tab: .remote, addServer: true)
        case .pairPhone:
            popover.performClose(nil)
            PairingController.shared.show(l10n: l10n)
        case .browsePanes:
            popover.performClose(nil)
            PaneBrowserController.shared.show(l10n: l10n, radar: store)
        case .screenshot:
            startScreenshot() // preserves the menu until the selection is captured
        case .quit:       quitApp()
        case .startHQ:    GtmuxCLI.spawn(["hq"]) // spawns/focuses the supervisor session + tab
        }
        if action.closesMenuAfterAction {
            popover.performClose(nil)
        }
    }

    /// The transient popover gives way to a small, keyboard-ready window. The CLI
    /// remains responsible for naming and creating the tmux session.
    private func newSession() {
        popover.performClose(nil)
        DispatchQueue.main.async { [weak self] in
            guard let self = self else { return }
            NewSessionController.shared.show(l10n: self.l10n) { name in
                GtmuxCLI.spawn(NewSessionController.arguments(for: name))
            }
        }
    }

    /// The notification's didReceive does the real jump (to the SPECIFIC pane you
    /// clicked). It stamps the time and cancels any pending reopen `focus --last` so
    /// the generic fallback can't fire on top of it and bounce you to the wrong,
    /// last-finished pane — the "sometimes jumps nowhere / feels slow" (double focus).
    private func jumpFromNotification(_ pane: String) {
        lastNotificationJumpAt = Date()
        pendingReopenFocus?.cancel()
        pendingReopenFocus = nil
        GtmuxCLI.spawn(pane.isEmpty ? ["focus", "--last"] : ["focus", pane])
    }

    /// Terminate every OTHER running instance of this app (matched by bundle id),
    /// leaving only this newest one — so the menu bar never shows duplicate status
    /// items after an update/reinstall or a second copy on disk. `.terminate()` asks
    /// politely; a still-alive straggler after a short grace is force-killed so we
    /// never linger with two icons.
    private func terminateOtherInstances() {
        let me = NSRunningApplication.current
        guard let bundleID = me.bundleIdentifier else { return }
        let others = NSRunningApplication.runningApplications(withBundleIdentifier: bundleID)
            .filter { $0.processIdentifier != me.processIdentifier }
        guard !others.isEmpty else { return }
        dbg("single-instance: terminating \(others.count) older instance(s)")
        for other in others { other.terminate() }
        DispatchQueue.global(qos: .utility).asyncAfter(deadline: .now() + 1.5) {
            for other in others where !other.isTerminated { other.forceTerminate() }
        }
    }

    /// Bounded handover only; no idle polling or takeover of a held endpoint.
    @MainActor private func startScreenshotAgent(attempt: Int = 0) {
        guard screenshotAgent == nil else { return }
        do {
            let service = ScreenshotAgentService { [weak self] doc, data in
                guard let self else { throw ScreenshotAgentFailure.refused("app-unavailable", "The screenshot editor is unavailable") }
                let file = ScreenshotCapture.temporaryURL()
                try ScreenshotCapture.writeTemporaryPNG(data, to: file)
                guard ScreenshotEditors.shared.open(doc: doc, captureFile: file, target: nil, store: self.store, l10n: self.l10n) else {
                    try? FileManager.default.removeItem(at: file)
                    throw ScreenshotAgentFailure.refused("editor-busy", "Screenshot window limit reached; existing drafts were preserved")
                }
            }
            let host = try ScreenshotAgentSocket(service: service)
            try host.start()
            screenshotAgent = host
        } catch {
            if (error as? ScreenshotAgentFailure)?.code == "host-busy", attempt < 8 {
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) { [weak self] in self?.startScreenshotAgent(attempt: attempt+1) }
                return
            }
            let reason = (error as? ScreenshotAgentFailure)?.code ?? "host-unavailable"
            DiagLog.warn("screenshot.agent.host", "local screenshot interface unavailable", ["reason": reason])
        }
    }

    func applicationWillTerminate(_ notification: Notification) {
        screenshotAgent?.stop()
        LocalWorkspace.shared.stop()
        usageWidgetPublisher.stop()
    }

    func application(_ application: NSApplication, open urls: [URL]) {
        let fileCommands = urls.compactMap(LocalArtifactPreview.arguments(for:))
        let opensUsage = urls.contains(where: MacUsageWidgetContainer.opensUsage)
        guard opensUsage || !fileCommands.isEmpty else { return }
        lastURLOpenAt = Date()
        pendingReopenFocus?.cancel()
        pendingReopenFocus = nil
        for arguments in fileCommands {
            DispatchQueue.global(qos: .userInitiated).async { [weak self] in
                let result = GtmuxCLI.captureBounded(arguments, timeout: 16, outputLimit: 32_768)
                guard result.status != 0 else { return }
                DispatchQueue.main.async {
                    guard let self else { return }
                    let alert = NSAlert()
                    alert.messageText = self.l10n.tr("Could not open this file", "无法打开此文件")
                    alert.informativeText = self.l10n.tr("Check that the local workspace is running and the attachment is still available, then try again.", "请确认本机工作台正在运行，且附件仍可读取，然后重试。")
                    alert.runModal()
                }
            }
        }
        if opensUsage {
            HQWorkspaceController.shared.show(l10n: l10n, selection: .resource(.usage))
        }
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        if let t = lastURLOpenAt, Date().timeIntervalSince(t) < 1.0 { return true }
        // Accessory app (no Dock icon) → reopen only fires from a notification click,
        // which also calls didReceive with the specific pane. If that jump just ran,
        // do nothing. Otherwise (reopen arrived first) defer `focus --last` briefly as
        // a fallback so an incoming didReceive can cancel it — the two never race.
        if let t = lastNotificationJumpAt, Date().timeIntervalSince(t) < 1.0 {
            dbg("reopen: notification jump just handled it → skip focus --last")
            return true
        }
        dbg("reopen → deferred focus --last (fallback)")
        let work = DispatchWorkItem { GtmuxCLI.spawn(["focus", "--last"]) }
        pendingReopenFocus = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.4, execute: work)
        return true
    }
}

/// Maps the menu-bar quit confirmation buttons when Server Mode is active.
/// Keeping Server Mode on is the default (first/Return) button so an accidental
/// Enter press while restarting the menu-bar app never revokes Server Mode.
enum ServerModeQuitChoice: Equatable {
    case quitKeepingServerMode
    case turnOffAndQuit
    case cancel

    static func buttonTitles(l10n: L10n) -> [String] {
        [
            l10n.tr("Quit anyway", "仍然退出"),
            l10n.tr("Turn off and quit", "关闭并退出"),
            l10n.tr("Cancel", "取消"),
        ]
    }

    static func choice(for response: NSApplication.ModalResponse) -> ServerModeQuitChoice {
        switch response {
        case .alertFirstButtonReturn:
            return .quitKeepingServerMode
        case .alertSecondButtonReturn:
            return .turnOffAndQuit
        default:
            return .cancel
        }
    }
}
