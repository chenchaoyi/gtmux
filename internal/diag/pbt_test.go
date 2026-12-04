package diag

import (
	"fmt"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// TestPBT004_RedactZeroLeakageAndIdempotence verifies that random >=8-char
// credentials embedded in URL fragments, Authorization/Bearer headers, or registered
// secrets never survive diag.Redact, and that redaction is idempotent (Wave 1 PBT-004).
func TestPBT004_RedactZeroLeakageAndIdempotence(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		secretGen := rapid.StringOfN(
			rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_.-~")),
			10, 40, 40,
		)
		fragSecret := secretGen.Draw(rt, "fragSecret")
		bearerSecret := secretGen.Draw(rt, "bearerSecret")
		authSecret := secretGen.Draw(rt, "authSecret")
		regSecret := "pbtreg_" + secretGen.Draw(rt, "regSecret")

		fragKey := rapid.SampledFrom([]string{"#c=", "#code=", "#g=", "#t=", "&code=", "&c=", "&g=", "&t="}).Draw(rt, "fragKey")
		scheme := rapid.SampledFrom([]string{"Basic", "Token", "Bearer", ""}).Draw(rt, "scheme")
		authHeader := fmt.Sprintf("Authorization: %s", authSecret)
		if scheme != "" {
			authHeader = fmt.Sprintf("Authorization: %s %s", scheme, authSecret)
		}

		// Register and clean up synthetic secret so tests leave global state clean.
		RegisterSecret(regSecret)
		defer func() {
			secretsMu.Lock()
			delete(secrets, regSecret)
			secretsMu.Unlock()
		}()

		raw := fmt.Sprintf(
			"pair=https://mac.example/p%s%s&safe=1 hdr=Bearer %s %s raw=%s",
			fragKey, fragSecret, bearerSecret, authHeader, regSecret,
		)

		once := Redact(raw)
		for name, secret := range map[string]string{
			"fragment":   fragSecret,
			"bearer":     bearerSecret,
			"auth":       authSecret,
			"registered": regSecret,
		} {
			if strings.Contains(once, secret) {
				rt.Fatalf("Redact leaked %s secret %q in output %q", name, secret, once)
			}
		}
		if !strings.Contains(once, fragKey+Redacted) {
			rt.Fatalf("expected fragment key %q to remain visible before redacted placeholder in %q", fragKey, once)
		}
		if !strings.Contains(once, "&safe=1") {
			rt.Fatalf("non-sensitive parameter &safe=1 was altered in %q", once)
		}

		// Idempotence: Redact(Redact(s)) == Redact(s).
		twice := Redact(once)
		if twice != once {
			rt.Fatalf("Redact is not idempotent:\n once=%q\ntwice=%q", once, twice)
		}
	})
}
