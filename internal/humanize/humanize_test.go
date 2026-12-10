package humanize

import (
	"testing"

	"github.com/chenchaoyi/gtmux/internal/i18n"
)

func TestCIH003AgeShortBoundaries(t *testing.T) {
	defer i18n.SetLang("en")

	cases := []struct {
		name string
		secs int64
		en   string
		zh   string
	}{
		{name: "negative_large", secs: -3600, en: "just now", zh: "刚刚"},
		{name: "negative_one", secs: -1, en: "just now", zh: "刚刚"},
		{name: "zero", secs: 0, en: "just now", zh: "刚刚"},
		{name: "one_second", secs: 1, en: "just now", zh: "刚刚"},
		{name: "last_subminute", secs: 59, en: "just now", zh: "刚刚"},
		{name: "first_minute", secs: 60, en: "1m", zh: "1m"},
		{name: "just_under_two_minutes", secs: 119, en: "1m", zh: "1m"},
		{name: "last_minute", secs: 3599, en: "59m", zh: "59m"},
		{name: "first_hour", secs: 3600, en: "1h", zh: "1h"},
		{name: "one_day_still_hours", secs: 24 * 3600, en: "24h", zh: "24h"},
		{name: "forty_hours", secs: 40 * 3600, en: "40h", zh: "40h"},
		{name: "last_hour_before_48h", secs: 48*3600 - 1, en: "47h", zh: "47h"},
		{name: "first_day_at_48h", secs: 48 * 3600, en: "2d", zh: "2d"},
		{name: "three_days", secs: 72 * 3600, en: "3d", zh: "3d"},
		{name: "two_weeks", secs: 14 * 24 * 3600, en: "14d", zh: "14d"},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/en", func(t *testing.T) {
			i18n.SetLang("en")
			if got := AgeShort(tc.secs); got != tc.en {
				t.Errorf("AgeShort(%d) in en = %q, want %q", tc.secs, got, tc.en)
			}
		})
		t.Run(tc.name+"/zh", func(t *testing.T) {
			i18n.SetLang("zh")
			if got := AgeShort(tc.secs); got != tc.zh {
				t.Errorf("AgeShort(%d) in zh = %q, want %q", tc.secs, got, tc.zh)
			}
		})
	}
}
