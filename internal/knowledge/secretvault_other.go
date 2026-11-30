//go:build !darwin && !linux

package knowledge

import "fmt"

func osKeystoreLoad(account string) (secret, backend string, ok bool, err error) {
	return "", "keyfile", false, nil
}

func osKeystoreStore(account, secret string) (backend string, ok bool, err error) {
	return "keyfile", false, nil
}

func osClipboardRead() (string, error) {
	return "", fmt.Errorf("clipboard is not supported on this platform")
}

func osClipboardWrite(text string) error {
	return fmt.Errorf("clipboard is not supported on this platform")
}

func osHasPasswordsApp() bool  { return false }
func osOpenPasswordsApp() bool { return false }
