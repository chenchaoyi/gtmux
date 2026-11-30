//go:build !darwin && !linux

package knowledge

func osKeystoreLoad(account string) (secret, backend string, ok bool, err error) {
	return "", "keyfile", false, nil
}

func osKeystoreStore(account, secret string) (backend string, ok bool, err error) {
	return "keyfile", false, nil
}
