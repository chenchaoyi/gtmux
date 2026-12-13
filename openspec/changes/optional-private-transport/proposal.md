# Optional Zero-Public-Internet Private Transport (Tailscale `tsnet` / SSH Tunnel)

## Why
gtmux currently provides LAN access, zero-config Cloudflare Tunnel ("Standard"), and self-hosted chisel Direct tunnels ("Direct"). These cover most users smoothly, especially mobile users without a VPN. However, privacy-focused or corporate-network users sometimes prefer private overlay connectivity that never traverses a public tunnel endpoint.

Rex supports both `ssh://user@host` socket forwarding (reusing existing SSH keys/config) and built-in Tailscale joining (`rex server tailscale pair`) without requiring a separate system-wide Tailscale daemon on the target machine. Evaluating an optional private transport layer keeps gtmux competitive for enterprise/homelab users without adding complexity to the default onboarding path.

## What Changes
- Evaluate two optional private-network transports as opt-in peers to LAN / Standard / Direct:
  1. **Embedded Tailscale (`tsnet`)** on `gtmux serve` (pure Go, `CGO_ENABLED=0` compatible, behind an optional build/runtime config so default users pay zero setup friction; assess binary size impact first).
  2. **SSH-forwarded remote server attachment (`ssh://user@host`)** for desktop/CLI clients (`gtmux remotes add ssh://...` / `gtmux attach`) reusing existing SSH keys and `~/.ssh/config`.
- Preserve all existing LAN, Cloudflare Standard, and self-hosted Direct workflows unchanged as the primary zero-VPN path.

## Open Design Questions
1. **Binary size vs value**: Embedding `tailscale.com/tsnet` in Go typically adds ~15–25 MB to the `gtmux` binary. Is that acceptable in the default binary, or should Tailscale integration first leverage an existing local `tailscale` CLI / MagicDNS URL detection (zero binary bloat) before considering embedded `tsnet`?
2. **Mobile reachability**: Even with embedded `tsnet` on the host, iPhone/Android still need the Tailscale app active on the phone; does native Tailscale MagicDNS detection + HTTPS cert (`tailscale serve`) already deliver 90% of the benefit cleanly?
3. **Priority**: Confirm whether `ssh://` desktop forwarding or Tailscale MagicDNS auto-detection is higher value before committing to either.

## Surfaces
- **CLI / terminal**: Evaluate `gtmux serve` / `gtmux tunnel` / `gtmux pair` private-network options and `gtmux remotes add ssh://...`.
- **macOS menubar**: Optional third route indicator or detected Tailscale address in `Remote & Sharing` if implemented; existing Off / LAN / Anywhere controls remain primary.
- **phone (iOS / Android)**: Connects transparently over HTTPS/MagicDNS URLs via existing QR/manual pairing; no embedded VPN SDK inside mobile apps.
- **iPad**: Same as Phone.
- **Web**: Accessible over private HTTPS/MagicDNS URLs identically to LAN/tunnel access.
