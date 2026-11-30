//go:build linux

package knowledge

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const linuxSecretToolBackend = "linux-secret-service"

func linuxSecretToolAvailable() (string, bool) {
	if strings.TrimSpace(os.Getenv("DBUS_SESSION_BUS_ADDRESS")) == "" {
		return "", false
	}
	bin, err := exec.LookPath("secret-tool")
	if err != nil {
		return "", false
	}
	return bin, true
}

func osKeystoreLoad(account string) (secret, backend string, ok bool, err error) {
	bin, avail := linuxSecretToolAvailable()
	if !avail {
		return "", linuxSecretToolBackend, false, nil
	}
	cmd := exec.Command(bin, "lookup", "service", vaultServiceName, "account", account)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if runErr := cmd.Run(); runErr != nil {
		return "", linuxSecretToolBackend, false, nil
	}
	val := strings.TrimSpace(stdout.String())
	if val == "" {
		return "", linuxSecretToolBackend, false, nil
	}
	return val, linuxSecretToolBackend, true, nil
}

func osKeystoreStore(account, secret string) (backend string, ok bool, err error) {
	bin, avail := linuxSecretToolAvailable()
	if !avail {
		return linuxSecretToolBackend, false, nil
	}
	cmd := exec.Command(bin, "store", "--label=gtmux KB vault",
		"service", vaultServiceName, "account", account)
	cmd.Stdin = strings.NewReader(secret)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if runErr := cmd.Run(); runErr != nil {
		return linuxSecretToolBackend, false, fmt.Errorf("secret-tool store failed: %w (%s)", runErr, strings.TrimSpace(stderr.String()))
	}
	return linuxSecretToolBackend, true, nil
}

func osClipboardRead() (string, error) {
	candidates := [][]string{
		{"wl-paste", "--no-newline"},
		{"xclip", "-o", "-selection", "clipboard"},
		{"xsel", "--clipboard", "--output"},
	}
	for _, argv := range candidates {
		bin, err := exec.LookPath(argv[0])
		if err != nil {
			continue
		}
		out, err := exec.Command(bin, argv[1:]...).Output()
		if err == nil {
			return string(out), nil
		}
	}
	return "", fmt.Errorf("no clipboard reader found (install wl-clipboard, xclip, or xsel)")
}

func osClipboardWrite(text string) error {
	candidates := [][]string{
		{"wl-copy"},
		{"xclip", "-selection", "clipboard"},
		{"xsel", "--clipboard", "--input"},
	}
	for _, argv := range candidates {
		bin, err := exec.LookPath(argv[0])
		if err != nil {
			continue
		}
		cmd := exec.Command(bin, argv[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	return fmt.Errorf("no clipboard writer found (install wl-clipboard, xclip, or xsel)")
}

func osHasPasswordsApp() bool  { return false }
func osOpenPasswordsApp() bool { return false }
