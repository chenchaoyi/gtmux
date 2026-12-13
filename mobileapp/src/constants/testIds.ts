// Stable accessibility identifiers for end-to-end UI tests (Appium / XCUITest).
// RN's `testID` prop maps to iOS `accessibilityIdentifier`, which Appium targets
// as `~<id>`. Sourcing the strings here means a rename refactors both the
// component and the e2e selector at once. Keep ids short, kebab-case, stable.

export const TestIds = {
  servers: {
    screen: 'servers-screen',
    add: 'servers-add',
    disconnect: 'servers-disconnect',
  },
  pairing: {
    screen: 'pairing-screen',
    getStarted: 'pairing-get-started',
    manual: 'pairing-manual',
    back: 'pairing-back',
    name: 'pairing-name',
    quickPrefs: 'pairing-quick-prefs',
    guideMacos: 'pairing-guide-macos',
    guideLinux: 'pairing-guide-linux',
    scan: 'pairing-scan',
    host: 'pairing-host',
    token: 'pairing-token',
    connect: 'pairing-connect',
    error: 'pairing-error',
  },
  radar: {
    screen: 'radar-screen',
    split: 'radar-split', // the regular shell's root (sidebar + main pane)
    serverChip: 'radar-server-chip',
    settings: 'radar-settings',
    waitingOnly: 'radar-waiting-only',
    panes: 'radar-panes',
    section: 'radar-section', // collapse bar, suffixed with the status key
    clearAllReview: 'radar-clear-all-review',
    end: 'radar-end', // the line that closes the list
    hideSidebar: 'radar-hide-sidebar', // regular shell: fold the sidebar away
    showSidebar: 'radar-show-sidebar', // regular shell: bring it back (floats over the main pane)
  },
  panes: {
    screen: 'panes-screen',
    back: 'panes-back',
    search: 'panes-search',
    row: 'panes-row', // suffixed with the pane id → `${panes.row}-${paneId}`
    section: 'panes-section', // session header, suffixed with the session name (collapsible)
    loading: 'panes-loading', // the placeholder shown until the first /api/panes read lands
    readFailed: 'panes-read-failed', // the placeholder when no /api/panes read has landed and the last failed
  },
  agent: {
    // one per row; suffixed with the pane id so a test can target a known agent
    row: 'agent-row', // use `${agent.row}-${paneId}`
    sheet: 'agent-sheet', // the long-press sheet
    sheetAction: 'agent-sheet-action', // suffixed with the action key
  },
  detail: {
    screen: 'detail-screen',
    back: 'detail-back',
    reviewToggle: 'detail-review-toggle',
    pane: 'detail-pane',
    modeChat: 'detail-mode-chat',
    modeTerminal: 'detail-mode-terminal',
    chat: 'detail-chat',
    fullscreen: 'detail-fullscreen',
    fsExit: 'detail-fs-exit',
    collapseAll: 'detail-collapse-all',
    collapsedReply: 'detail-collapsed-reply',
    chatEarlier: 'detail-chat-earlier',
    chatEarlierSession: 'detail-chat-earlier-session', // hq-console-history: load the session before the oldest shown
    chatThinking: 'detail-chat-thinking',
    chatBackground: 'detail-chat-background',
    chatLiveToggle: 'detail-chat-live-toggle',
    chatLivePreview: 'detail-chat-live-preview',
    timeSeparator: 'detail-chat-time-separator', // the mark where the conversation broke
    jumpBottom: 'detail-jump-bottom',
    termRows: 'detail-term-rows',
    terminalDisplay: 'detail-terminal-display',
    chatDisplay: 'detail-chat-display',
    terminalOriginal: 'detail-terminal-original',
    terminalReflow: 'terminal-layout-loading',
    terminalWrap: 'detail-terminal-wrap',
    pinnedPrompt: 'detail-pinned-prompt', // Codex's pinned prompt, shown in full above the terminal
  },
  // The share-link delivery panel (share-delivery-parity): one link, three ways to move it.
  manage: {
    shareDelivery: 'manage-share-delivery',
    shareDeliveryLink: 'manage-share-delivery-link',
    shareDeliveryDoor: 'manage-share-delivery-door',
    shareDeliveryDone: 'manage-share-delivery-done',
  },
  settings: {
    appearance: 'settings-appearance',
    language: 'settings-language',
    defaultMode: 'settings-default-mode',
    liveActivity: 'settings-live-activity',
    androidNotifSettings: 'settings-android-notif-settings',
    diag: 'settings-diag',
    removeServer: 'settings-remove-server',
    // one per PickerSheet option; suffixed with the option key →
    // `${settings.pickerOption}-<key>` (e.g. `picker-option-en`)
    pickerOption: 'picker-option',
  },
  composer: {
    input: 'composer-input',
    send: 'composer-send',
    keyboard: 'composer-kbd',
    // one per resting-row control key; suffixed with the tmux key name it sends →
    // `${composer.controlKey}-Tab` / `-Up` / `-Down` / `-Enter` / `-BSpace` / `-C-c` / `-Escape`
    controlKey: 'composer-key',
    snippets: 'composer-snippets',
    snippetSheet: 'composer-snippet-sheet',
    history: 'composer-history',
    attach: 'composer-attach',
    expand: 'composer-expand',
    attachSheet: 'composer-attach-sheet',
  },
} as const;
