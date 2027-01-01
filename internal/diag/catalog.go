package diag

// Catalog is every action gtmux records, with the commands whose run records it. It is
// the contract for `gtmux logs --event` and for a bug report that names an event: the
// event name is stable, the message beside it is not.
//
// Three tests hold it to the code. Each command the command table marks as writing must
// appear here (a writing command with no act is a change nothing records), each event
// here must be written somewhere in the source, and each act the source writes must be
// listed here. docs/cli.md renders it.
//
// "serve" stands for what serve does for a phone, a browser, a share link or the local
// CLI; "hook" for what the agent hook does on its own; "app" for the menu bar app, which
// writes to the same store from Swift (macapp's DiagLog).
var Catalog = []CatalogEntry{
	{"act.adopt", []string{"adopt"}},
	{"act.app.launch", []string{"app"}},
	{"act.artifact", []string{"artifact"}},
	{"act.attach", []string{"attach", "serve"}},
	{"act.awake.off", []string{"awake"}},
	{"act.awake.on", []string{"awake"}},
	{"act.capture", []string{"capture"}},
	{"act.cleanup", []string{"doctor", "serve", "storage"}},
	{"act.codex.launch", []string{"codex"}},
	{"act.opencode.launch", []string{"opencode"}},
	{"act.config.set", []string{"config", "quiet"}},
	{"act.doctor.bundle", []string{"doctor"}},
	{"act.doctor.fix", []string{"doctor"}},
	{"act.focus", []string{"focus", "serve"}},
	{"act.session.follow", []string{"follow", "serve"}},
	{"act.session.review", []string{"transcript"}},
	{"act.hq.brief", []string{"hq"}},
	{"act.hq.export", []string{"hq"}},
	{"act.hq.import", []string{"hq"}},
	{"act.hq.migrate", []string{"hq"}},
	{"act.hq.maintenance", []string{"hq"}},
	{"act.hq.rotate", []string{"hq"}},
	{"act.hq.start", []string{"hq"}},
	{"act.install.app", []string{"install"}},
	{"act.install.hooks", []string{"install"}},
	{"act.advice", []string{"advice"}},
	{"act.knowledge", []string{"knowledge", "serve"}},
	{"act.knowledge.sync", []string{"knowledge", "doctor"}},
	{"act.mint", []string{"pair", "serve"}},
	{"act.narrow", []string{"serve"}},
	{"act.new", []string{"new"}},
	{"act.notify", []string{"hook"}},
	{"act.notify.post", []string{"app"}},
	{"act.notify.test", []string{"app"}},
	{"act.notify.suppressed", []string{"hook"}},
	{"act.device.rename", []string{"serve"}},
	{"act.pair", []string{"serve"}},
	{"act.remotes", []string{"remotes", "serve"}},
	{"act.push.forget", []string{"devices", "serve"}},
	{"act.push.register", []string{"serve"}},
	{"act.push.snooze", []string{"serve"}},
	{"act.reap", []string{"reap"}},
	{"act.reap.snooze", []string{"reap"}},
	{"act.mcp", []string{"mcp"}},
	{"act.relay", []string{"relay", "mcp"}},
	{"act.restore", []string{"restore"}},
	{"act.resume.command", []string{"restore"}},
	{"act.resume.confirmed", []string{"restore"}},
	{"act.revoke", []string{"pair", "devices", "share", "serve"}},
	{"act.screenshot.agent.send", []string{"screenshot"}},
	{"act.screenshot.capture", []string{"app"}},
	{"act.screenshot.freeze", []string{"app"}},
	{"act.screenshot.send", []string{"app"}},
	{"act.send", []string{"send", "serve"}},
	{"act.share.config", []string{"share", "serve"}},
	{"act.share.create", []string{"share", "serve"}},
	{"act.share.set", []string{"share", "serve"}},
	{"act.skill", []string{"install", "uninstall"}},
	{"act.spawn", []string{"spawn"}},
	{"act.tunnel.off", []string{"tunnel"}},
	{"act.tunnel.on", []string{"tunnel"}},
	{"act.tunnel.move", []string{"tunnel"}},
	{"act.tunnel.redeem", []string{"tunnel"}},
	{"act.uninstall.app", []string{"uninstall"}},
	{"act.uninstall.hooks", []string{"uninstall"}},
	{"act.unwatch", []string{"panes"}},
	{"act.update", []string{"update"}},
	{"act.upload", []string{"serve"}},
	{"act.wake.accepted", []string{"hq", "relay", "serve", "hook"}},
	{"act.wake.claimed", []string{"serve", "hook"}},
	{"act.wake.delivered", []string{"serve", "hook"}},
	{"act.wake.dropped", []string{"serve", "hook"}},
	{"act.wake.enqueued", []string{"hq", "relay", "serve", "hook"}},
	{"act.wake.entered", []string{"serve", "hook"}},
	{"act.wake.evicted", []string{"hq", "relay", "serve", "hook"}},
	{"act.wake.merged", []string{"hq", "relay", "serve", "hook"}},
	{"act.wake.notice", []string{"serve"}},
	{"act.wake.notice.recovery", []string{"serve"}},
	{"act.wake.observation.archived", []string{"serve", "hook"}},
	{"act.wake.outcome.unknown", []string{"serve", "hook"}},
	{"act.wake.pasted", []string{"serve", "hook"}},
	{"act.wake.receiver", []string{"serve", "hook"}},
	{"act.wake.refused", []string{"serve", "hook"}},
	{"act.wake.rejected", []string{"hq", "relay", "serve", "hook"}},
	{"act.wake.rescued", []string{"serve", "hook"}},
	{"act.wake.retry.scheduled", []string{"serve", "hook"}},
	{"act.wake.scheduled", []string{"hq", "relay", "serve", "hook"}},
	{"act.wake.started", []string{"serve"}},
	{"act.wake.waiting", []string{"serve", "hook"}},
	{"act.wait.suppressed", []string{"hook"}},
	{"act.watch", []string{"panes"}},
}

// A CatalogEntry is one action and the commands that record it.
type CatalogEntry struct {
	Event    string
	Commands []string
}
