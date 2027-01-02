package app

import (
	"strings"
	"testing"
)

func TestAgyQuotaForms(t *testing.T) {
	check := "%7 --agy-quota-check sid 17"
	act := "%7 --resume-agy-quota sid 17 --authorized-unfinished plan"
	for _, v := range []string{check, act} {
		if seq, tok, ok := quotaArgs(strings.Fields(v)); !ok || seq != 17 || (tok != "") != (v == act) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{check + " --key Escape", check + " --force", act + " more", act + " --no-enter", "%7 --resume-agy-quota sid 17", "%7 --agy-quota-check sid 0", "any --agy-quota-check sid 17", check + " --authorized-unfinished plan", "%7 --resume-agy-quota sid 17 --key Escape"} {
		if _, _, ok := quotaArgs(strings.Fields(v)); ok {
			t.Fatal(v)
		}
	}
	if args, code := parseSendArgs([]string{"%7", "--", "--agy-quota-check"}); code != 0 || args.rest[1] != "--agy-quota-check" {
		t.Fatal(args)
	}
}
