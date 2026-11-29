// Minimal en/zh i18n following the device locale (override in Settings). Copy
// mirrors the CLI's internal/i18n where it overlaps (waiting/working/idle).

import {NativeModules, Platform} from 'react-native';

export type Lang = 'en' | 'zh';
export type LangPref = Lang | 'system';

const isZh = (s?: string | null): boolean => !!s && s.toLowerCase().startsWith('zh');

export function deviceLang(): Lang {
  // Legacy bridge (and the unit tests) expose the locale via NativeModules.
  try {
    if (Platform.OS === 'ios') {
      const s = NativeModules.SettingsManager?.settings;
      const l = s?.AppleLocale || s?.AppleLanguages?.[0];
      if (l) return isZh(l) ? 'zh' : 'en';
    } else {
      const l = NativeModules.I18nManager?.localeIdentifier;
      if (l) return isZh(l) ? 'zh' : 'en';
    }
  } catch {
    // fall through to the Intl probe
  }
  // Bridgeless (new architecture, RN 0.86) does NOT populate
  // NativeModules.SettingsManager, so the read above is undefined and we would
  // wrongly default to English on a Chinese device. Hermes' Intl reflects the real
  // device locale in that runtime, so use it as the reliable fallback.
  try {
    const loc = (globalThis as {Intl?: typeof Intl}).Intl?.DateTimeFormat?.().resolvedOptions?.().locale;
    if (loc) return isZh(loc) ? 'zh' : 'en';
  } catch {
    // no Intl → default below
  }
  return 'en';
}

export function resolveLang(pref: LangPref): Lang {
  return pref === 'system' ? deviceLang() : pref;
}

type Dict = Record<string, {en: string; zh: string}>;

const S: Dict = {
  waiting: {en: 'waiting', zh: '等输入'},
  working: {en: 'working', zh: '运行中'},
  idle: {en: 'idle', zh: '空闲'},
  running: {en: 'idle', zh: '空闲'},
  errored: {en: 'errored', zh: '出错'},
  desktop: {en: 'External conversations', zh: '外部会话'},
  native: {en: 'Elsewhere', zh: '不在 tmux'},
  watched: {en: 'Watched', zh: '关注'},
  anAgent: {en: 'An agent', zh: '有个 agent'}, // a banner whose alert names no agent
  needsYou: {en: 'Needs you', zh: '需要你'},
  // pairing
  addMac: {en: 'Add a server', zh: '添加服务器'},
  scanQR: {en: 'Scan pairing QR', zh: '扫描配对二维码'},
  manualEntry: {en: 'Enter manually', zh: '手动输入'},
  host: {en: 'Host (http://ip:port)', zh: '地址 (http://ip:port)'},
  token: {en: 'Token', zh: 'Token'},
  connect: {en: 'Connect', zh: '连接'},
  // A request nothing answered is often a VPN or proxy on the phone swallowing it; the
  // spec's diagnosis names that, and #1209's rewording dropped it.
  cantReach: {
    en: "Can't reach this server. Check the address and network, then try again. If a VPN or proxy is on, turn it off and retry.",
    zh: '连不上这台服务器。检查地址和网络，再试一次；如果开着 VPN 或代理，关掉再试。',
  },
  // Connect with a field left empty: nothing was tried, so nothing about the network (F13).
  pairInvalidQR: {en: 'Not a valid gtmux pairing code. Scan a new code from your server.', zh: '这不是有效的 gtmux 配对码。请扫描服务器上的新码。'},
  pairSaveFailed: {en: 'Access was received, but could not be saved. Tap Retry saving. Your saved connections are unchanged. If you leave, get a new pairing code.', zh: '已取得访问凭据，但保存失败。请点「重试保存」。原有连接没有改变；若离开此页，请获取新的配对码。'},
  pairSaveRetry: {en: 'Retry saving', zh: '重试保存'},
  pairNeedAddress: {en: "Enter the server's address.", zh: '先填这台服务器的地址。'},
  pairNeedToken: {en: 'Enter the token too (gtmux pair on the server shows it).', zh: '还要填 token（在服务器上运行 gtmux pair 可以看到）。'},
  badToken: {en: 'Access was refused. Pair again or get a new share link.', zh: '访问被拒绝。请重新配对或获取新的分享链接。'},
  // A guest link the server confirmed it refuses: forgotten on this phone, and said once.
  guestRevokedTitle: {en: 'This share link was revoked', zh: '这个分享链接已被收回'},
  guestRevokedBody: {
    en: '{name} no longer accepts it, so it has been removed from this device along with what it showed. Ask for a new link to see it again.',
    zh: '{name} 不再接受这个链接，已从当前设备上移除，连同它显示过的内容。想再看，请对方发一个新链接。',
  },
  // enrollment failures — distinct causes, each with a fix direction (not a blanket "expired")
  enrollUnreachable: {
    en: "Nothing answered at that address. Check the address and the server's remote access. For a local address, keep both devices on the same network. If a VPN or proxy is on, turn it off and retry. If this code was already accepted, get a new code.",
    zh: '这个地址没有回应。检查地址和服务器的远程访问；如果用局域网地址，让手机和服务器连同一个网络；如果开着 VPN 或代理，关掉再试。若配对码已被接受，请获取新码。',
  },
  enrollTunnelDown: {
    en: "The server did not answer. Check that gtmux is running and remote access is on, then retry. If the code was already accepted, get a new code before scanning again.",
    zh: '服务器没有回应。确认 gtmux 还在运行、远程访问已开启，再试一次。若配对码已被接受，请获取新码后重新扫描。',
  },
  enrollCodeInvalid: {
    en: 'This pairing code expired or was already used. Run gtmux pair on the server for a new code.',
    zh: '配对码已过期或已使用。请在服务器运行 gtmux pair，获取新码后重新扫描。',
  },
  enrollNoToken: {
    en: 'Pairing could not be completed. Refresh the code on your server and scan again.',
    zh: '配对未完成。请在服务器上刷新配对码并重新扫描。',
  },
  // A share link's code that did not open. Not the pairing code's words: a share code
  // lasts, a guest cannot refresh it, and a refusal does not mean it was used up (%12,
  // 2026-10-06).
  shareRefused: {
    en: 'Share link unavailable. Check the code or request a valid link from its owner.',
    zh: '分享链接无法使用。请核对分享码，或联系分享者获取有效链接。',
  },
  shareTooMany: {
    en: 'Too many attempts. Try again later.',
    zh: '尝试次数过多，请稍后重试。',
  },
  shareMacDown: {
    en: 'The server behind this link did not answer. Try again later, or ask the person who shared it whether gtmux and remote access are on.',
    zh: '这个链接对应的服务器没有回应。稍后再试，或者问问分享者 gtmux 和远程访问是否开着。',
  },
  shareNoToken: {
    en: 'The server answered but gave no access. Try again, or ask the person who shared it for a new link.',
    zh: '服务器有回应，但没有给出访问权限。再试一次，或者请分享者给你一个新链接。',
  },
  cancel: {en: 'Cancel', zh: '取消'},
  // servers (the connection page: every paired server, switch / add / remove)
  servers: {en: 'Servers', zh: '服务器'},
  myMacs: {en: 'My servers', zh: '我的服务器'},
  guestConnections: {en: 'Shared with me', zh: '分享给我的'},
  serversHint: {
    en: 'Tap a server to connect. The connected one shows a green dot.',
    zh: '点一个服务器连接，已连接的会显示绿点。',
  },
  serverPushHint: {
    en: 'Tap a server to connect. Use the bell to choose which servers can notify you.',
    zh: '点按服务器连接；通过铃铛选择接收哪些服务器的通知。',
  },
  serverPush: {en: 'Notifications', zh: '接收通知'},
  serverPushOn: {en: 'On', zh: '已开启'},
  serverPushOff: {en: 'Off', zh: '已关闭'},
  serverPushPaused: {en: 'Notifications are paused in Settings.', zh: '通知已在设置中暂停。'},
  // A clause on the server's status line, after "Available" / "Can't reach" (servers-reachability).
  serverPushPendingOn: {en: 'notification setting not synced, alerts may not arrive', zh: '通知设置还没同步，可能收不到通知'},
  serverPushPendingOff: {en: 'notification setting not synced, it may still notify', zh: '通知设置还没同步，仍可能推送'},
  serverPushWaitOn: {en: 'notifications start when it answers', zh: '连上后才开始推送通知'},
  serverPushWaitOff: {en: 'it may still notify until it answers', zh: '连上前仍可能推送通知'},
  serverMore: {en: 'More options', zh: '更多操作'},
  // Server details (GET /api/host): what each paired Mac actually is.
  serverDetails: {en: 'Details', zh: '详细信息'},
  // The More menu's last item; the dots say a confirmation follows (the alert keeps removeMac).
  removeServerMenu: {en: 'Remove this server…', zh: '移除这台服务器…'},
  sheetDone: {en: 'Done', zh: '完成'},
  copyAddress: {en: 'Copy address', zh: '复制地址'},
  copied: {en: 'Copied', zh: '已复制'},
  hostOnPhone: {en: 'On this device', zh: '当前设备上'},
  hostName: {en: 'Name', zh: '名称'},
  hostAddress: {en: 'Address', zh: '地址'},
  hostAccess: {en: 'Access', zh: '权限'},
  hostAccessOwner: {en: 'Full (paired)', zh: '完全访问（已配对）'},
  hostAccessGuest: {en: 'Share link', zh: '分享链接'},
  hostThisMac: {en: 'This server', zh: '这台服务器'},
  hostComputerName: {en: 'Computer name', zh: '电脑名称'},
  hostHostname: {en: 'Host name', zh: '主机名'},
  hostSystem: {en: 'System', zh: '系统'},
  hostChip: {en: 'Chip', zh: '芯片'},
  hostCores: {en: 'Logical CPUs', zh: '逻辑 CPU'},
  hostMemory: {en: 'Memory', zh: '内存'},
  hostUptime: {en: 'Up for', zh: '已开机'},
  hostGtmux: {en: 'gtmux', zh: 'gtmux'},
  hostGtmuxVersion: {en: 'Version', zh: '版本'},
  hostServeUp: {en: 'Serve running for', zh: 'serve 已运行'},
  hostTmux: {en: 'tmux', zh: 'tmux'},
  hostLoading: {en: 'Asking the server…', zh: '正在向这台服务器查询…'},
  hostUnreachable: {en: "Couldn't reach this server, so only what this device knows is shown.", zh: '连不上这台服务器，只显示当前设备上已有的信息。'},
  hostGuestNote: {en: "A share link doesn't include this server's system details.", zh: '分享链接看不到这台服务器的系统信息。'},
  hostAuthNote: {en: "This server no longer accepts this phone's credentials. Pair it again to see its details.", zh: '这台服务器已不接受当前设备的凭证。重新配对后才能看到这些信息。'},
  hostOldNote: {en: "This server's gtmux is too old to report these details. Update it with gtmux update.", zh: '这台服务器上的 gtmux 太旧，不提供这些信息。用 gtmux update 升级。'},
  renameServer: {en: 'Rename', zh: '重命名'},
  renameServerHint: {
    en: 'Only this device sees the new name. Notifications still say “{name}”; leave it empty to go back to that.',
    zh: '新名字只在当前设备上显示，通知里仍是「{name}」。留空即恢复原名。',
  },
  renameServerSave: {en: 'Save', zh: '保存'},
  renameServerFailed: {en: 'Could not save the new name.', zh: '新名字保存失败，请重试。'},
  removeServerFailed: {en: "Couldn't remove this server, so it is still in the list.", zh: '没能移除这台服务器，它还在列表里。'},
  // The list's order is the reader's: hold a row and drag it, or use VoiceOver's actions.
  serverReorderHint: {en: 'Hold a server and drag it to change the order.', zh: '按住服务器拖动，可以调整顺序。'},
  serverMoveUp: {en: 'Move up', zh: '上移'},
  serverMoveDown: {en: 'Move down', zh: '下移'},
  serverMovedTo: {en: '{name}, now {n} of {total}', zh: '{name}，现在是第 {n} 个，共 {total} 个'},
  serverOrderSaveFailed: {en: "Couldn't save the new order, so the list is as it was.", zh: '新的顺序没保存上，列表还是原来的样子。'},
  serverConnect: {en: 'Connect', zh: '连接'},
  serverConnecting: {en: 'Connecting…', zh: '连接中'},
  serverAvailable: {en: 'Available', zh: '可以连接'},
  serverCurrent: {en: 'current', zh: '当前'},
  serverUnreachable: {en: "Can't reach", zh: '连不上'},
  serverChecking: {en: 'Checking…', zh: '检查中…'},
  serverOffline: {en: 'Offline', zh: '离线'},
  // The server answered and refused this phone's token: re-pairing is the way back, so it
  // must not read as a network problem.
  serverRejected: {en: 'Access rejected', zh: '访问被拒'},
  serverPushSaveFailed: {en: 'Could not save this notification setting.', zh: '通知设置保存失败，请重试。'},
  noServers: {en: 'No servers yet. Add one to start.', zh: '还没有服务器，先添加一台。'},
  connectedLabel: {en: 'Connected', zh: '已连接'},
  serverModeShort: {en: 'server mode', zh: '服务器模式'},
  switchServer: {en: 'Switch server', zh: '切换服务器'},
  terminalFont: {en: 'Terminal font', zh: '终端字体'},
  fontAuto: {en: 'Match terminal', zh: '跟随终端'},
  fontSystem: {en: 'System', zh: '系统默认'},
  disconnect: {en: 'Disconnect', zh: '断开连接'},
  removeServerQ: {en: 'Remove this server?', zh: '移除这台服务器？'},
  // radar
  noAgents: {en: 'No coding agents running.', zh: '暂无运行中的 Agent。'},
  reconnecting: {en: 'reconnecting…', zh: '重连中…'},
  offline: {en: 'offline', zh: '离线'},
  live: {en: 'live', zh: '实时'},
  // detail
  // settings
  settings: {en: 'Settings', zh: '设置'},
  language: {en: 'Language', zh: '语言'},
  system: {en: 'System', zh: '跟随系统'},
  pairedMac: {en: 'Server', zh: '服务器'},
  removeMac: {en: 'Remove this server', zh: '移除这台服务器'},
  push: {en: 'Push notifications', zh: '推送通知'},
  pushDevice: {en: 'Available on physical devices.', zh: '仅支持真机。'},
  pushHint: {
    en: 'Notifications for input requests and turn completion (physical device only).',
    zh: '会话需要处理或本轮结束时发送通知（仅真机）。',
  },
  version: {en: 'Version', zh: '版本'},
  // alerts
  alertWaiting: {en: 'needs you', zh: '等你输入'},
  alertDone: {en: 'finished', zh: '完成了'},
};

export function makeT(lang: Lang) {
  return (key: keyof typeof S): string => (S[key] ? S[key][lang] : String(key));
}

// Status label for a StatusName, bilingual.
export function statusLabel(status: string, lang: Lang): string {
  const k = status as keyof typeof S;
  return S[k] ? S[k][lang] : status;
}
