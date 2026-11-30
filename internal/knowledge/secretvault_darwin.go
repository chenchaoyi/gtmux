//go:build darwin

package knowledge

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const darwinKeychainBackend = "macos-keychain"

func osKeystoreLoad(account string) (secret, backend string, ok bool, err error) {
	cmd := exec.Command("/usr/bin/security", "find-generic-password",
		"-a", account, "-s", vaultServiceName, "-w")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if runErr := cmd.Run(); runErr != nil {
		// Exit code 44 is errSecItemNotFound; treat as absent rather than fatal.
		if strings.Contains(stderr.String(), "could not be found") {
			return "", darwinKeychainBackend, false, nil
		}
		return "", darwinKeychainBackend, false, fmt.Errorf("macOS Keychain read failed: %w", runErr)
	}
	val := strings.TrimSpace(stdout.String())
	if val == "" {
		return "", darwinKeychainBackend, false, nil
	}
	return val, darwinKeychainBackend, true, nil
}

func osKeystoreStore(account, secret string) (backend string, ok bool, err error) {
	// Pass the secret over `security -i` stdin so it never appears in process argv.
	cmd := exec.Command("/usr/bin/security", "-i")
	line := fmt.Sprintf("add-generic-password -U -a %q -s %q -l %q -w %q\n",
		account, vaultServiceName, "gtmux KB vault", secret)
	cmd.Stdin = strings.NewReader(line)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if runErr := cmd.Run(); runErr != nil {
		return darwinKeychainBackend, false, fmt.Errorf("macOS Keychain store failed: %w (%s)", runErr, strings.TrimSpace(stderr.String()))
	}
	return darwinKeychainBackend, true, nil
}

func osClipboardRead() (string, error) {
	out, err := exec.Command("/usr/bin/pbpaste").Output()
	if err != nil {
		return "", fmt.Errorf("pbpaste failed: %w", err)
	}
	return string(out), nil
}

func osClipboardWrite(text string) error {
	cmd := exec.Command("/usr/bin/pbcopy")
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("pbcopy failed: %w", err)
	}
	return nil
}

func osHasPasswordsApp() bool {
	_, err := os.Stat("/System/Applications/Passwords.app")
	return err == nil
}

func osOpenPasswordsApp() bool {
	if !osHasPasswordsApp() {
		return false
	}
	return exec.Command("/usr/bin/open", "-a", "Passwords").Start() == nil
}
