package insights

import (
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	// PEM private key blocks (multiline).
	pemKeyRe = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	// Authorization: Bearer <token> header value.
	bearerRe = regexp.MustCompile(`(?i)\b(Bearer\s+)[A-Za-z0-9._~+/=-]{12,}`)
	// JSON Web Tokens (three base64url segments starting with eyJ).
	jwtRe = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)
	// Common provider API keys and personal access tokens.
	providerSecretRe = regexp.MustCompile(
		`\b(?:` +
			`sk-(?:proj-|ant-|live-|test-)?[A-Za-z0-9_-]{16,}|` +
			`gh[pousr]_[A-Za-z0-9]{20,}|` +
			`github_pat_[A-Za-z0-9_]{22,}|` +
			`AKIA[0-9A-Z]{16}|` +
			`xox[baprs]-[A-Za-z0-9-]{12,}|` +
			`AIza[0-9A-Za-z_-]{35}` +
			`)\b`,
	)
	// Labeled secrets (password=..., api_key: ..., secret=..., token=...).
	labeledSecretRe = regexp.MustCompile(`(?i)\b(password|passwd|pwd|secret|api[_-]?key|access[_-]?token|auth[_-]?token|private[_-]?key)(\s*[:=]\s*["']?)([^\s"',;}{]{6,})(["']?)`)
	// Standard email addresses.
	emailRe = regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`)
	// Mainland China 11-digit mobile numbers bounded by non-digits.
	cnPhoneRe = regexp.MustCompile(`(^|[^0-9])(1[3-9][0-9]{9})([^0-9]|$)`)
	// Potential payment card sequences (13-19 digits, optionally grouped by spaces or dashes).
	cardCandidateRe = regexp.MustCompile(`(^|[^0-9A-Fa-f-])((?:[0-9][ -]?){13,19})([^0-9A-Fa-f-]|$)`)
)

// RedactText masks sensitive credentials and PII deterministically while
// preserving technical identifiers such as git SHAs, UUIDs, and file paths.
func RedactText(s string) (string, int) {
	if s == "" {
		return "", 0
	}
	hits := 0
	out := s

	replaceAll := func(re *regexp.Regexp, repl string) {
		out = re.ReplaceAllStringFunc(out, func(_ string) string {
			hits++
			return repl
		})
	}

	replaceAll(pemKeyRe, "[REDACTED_KEY]")

	out = bearerRe.ReplaceAllStringFunc(out, func(m string) string {
		sub := bearerRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		hits++
		return sub[1] + "[REDACTED_TOKEN]"
	})

	replaceAll(jwtRe, "[REDACTED_TOKEN]")
	replaceAll(providerSecretRe, "[REDACTED_SECRET]")

	out = labeledSecretRe.ReplaceAllStringFunc(out, func(m string) string {
		sub := labeledSecretRe.FindStringSubmatch(m)
		if len(sub) < 5 {
			return m
		}
		val := sub[3]
		if strings.HasPrefix(val, "[REDACTED_") {
			return m
		}
		hits++
		return sub[1] + sub[2] + "[REDACTED_SECRET]" + sub[4]
	})

	replaceAll(emailRe, "[REDACTED_EMAIL]")

	out = cnPhoneRe.ReplaceAllStringFunc(out, func(m string) string {
		sub := cnPhoneRe.FindStringSubmatch(m)
		if len(sub) < 4 {
			return m
		}
		hits++
		return sub[1] + "[REDACTED_PHONE]" + sub[3]
	})

	out = cardCandidateRe.ReplaceAllStringFunc(out, func(m string) string {
		sub := cardCandidateRe.FindStringSubmatch(m)
		if len(sub) < 4 {
			return m
		}
		raw := strings.TrimSpace(sub[2])
		digits := extractDigits(raw)
		if len(digits) < 13 || len(digits) > 19 || !luhnValid(digits) {
			return m
		}
		hits++
		// Preserve trailing separator if matched inside sub[2].
		suffix := ""
		if strings.HasSuffix(sub[2], " ") {
			suffix = " "
		} else if strings.HasSuffix(sub[2], "-") {
			suffix = "-"
		}
		return sub[1] + "[REDACTED_CARD]" + suffix + sub[3]
	})

	return out, hits
}

func extractDigits(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func luhnValid(digits string) bool {
	if len(digits) < 13 || len(digits) > 19 {
		return false
	}
	sum := 0
	dbl := false
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if d < 0 || d > 9 {
			return false
		}
		if dbl {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		dbl = !dbl
	}
	return sum%10 == 0
}

// BuildRedactedSamplePack builds a compact, secret-masked sample pack contrasting
// high-friction sessions against high-efficiency grounded sessions.
func BuildRedactedSamplePack(idx Index, opts ReviewOptions) RedactedSamplePack {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	days := NormalizeDays(opts.Days)
	maxSamples := opts.MaxSamples
	if maxSamples <= 0 {
		maxSamples = 6
	}
	qopts := QueryOptions{
		Now:             now,
		Days:            days,
		Agent:           opts.Agent,
		Project:         opts.Project,
		InstalledSkills: opts.InstalledSkills,
		HomeDir:         opts.HomeDir,
	}
	rep := BuildReport(idx, 0, qopts)

	totalHits := 0
	// Sanitize tool error samples, friction metadata, and project identifiers inside
	// the embedded report snapshot as well.
	for i := range rep.Tools {
		if rep.Tools[i].TopError != "" {
			clean, h := RedactText(rep.Tools[i].TopError)
			rep.Tools[i].TopError = clean
			totalHits += h
		}
	}
	for i := range rep.Friction {
		if rep.Friction[i].Project != "" {
			clean, h := RedactText(rep.Friction[i].Project)
			rep.Friction[i].Project = clean
			totalHits += h
		}
		for j := range rep.Friction[i].FrictionReasons {
			clean, h := RedactText(rep.Friction[i].FrictionReasons[j])
			rep.Friction[i].FrictionReasons[j] = clean
			totalHits += h
		}
		rep.Friction[i].SourcePath = ""
		rep.Friction[i].FailingTools = nil
	}
	for i := range rep.Projects {
		if rep.Projects[i].Project != "" {
			clean, h := RedactText(rep.Projects[i].Project)
			rep.Projects[i].Project = clean
			totalHits += h
		}
	}
	for i := range rep.AvailableProjs {
		clean, h := RedactText(rep.AvailableProjs[i])
		rep.AvailableProjs[i] = clean
		totalHits += h
	}
	if rep.FilterProject != "" {
		clean, h := RedactText(rep.FilterProject)
		rep.FilterProject = clean
		totalHits += h
	}
	packProject, ph := RedactText(opts.Project)
	totalHits += ph

	cutoff := windowCutoff(now, days)

	var matching []SessionSummary
	for _, entry := range idx.Files {
		s := entry.Summary
		if s.PromptCount == 0 {
			continue
		}
		ts := s.LastAt
		if ts == 0 {
			ts = s.FirstAt
		}
		if cutoff > 0 && ts > 0 && ts < cutoff {
			continue
		}
		if opts.Agent != "" && !strings.EqualFold(s.Agent, opts.Agent) {
			continue
		}
		if opts.Project != "" && !strings.EqualFold(s.Project, opts.Project) {
			continue
		}
		matching = append(matching, s)
	}

	half := maxSamples / 2
	if half < 1 {
		half = 1
	}

	// Pick top high-friction sessions.
	var friction []SessionSummary
	for _, s := range matching {
		if s.FrictionScore > 0 {
			friction = append(friction, s)
		}
	}
	sort.Slice(friction, func(i, j int) bool {
		if friction[i].FrictionScore != friction[j].FrictionScore {
			return friction[i].FrictionScore > friction[j].FrictionScore
		}
		return friction[i].LastAt > friction[j].LastAt
	})

	// Pick top high-efficiency sessions (zero friction, grounded prompts or low turns).
	var efficient []SessionSummary
	for _, s := range matching {
		if s.FrictionScore == 0 && s.PromptCount > 0 {
			efficient = append(efficient, s)
		}
	}
	sort.Slice(efficient, func(i, j int) bool {
		gi := efficient[i].Buckets[BucketGrounded].Prompts + efficient[i].Buckets[BucketStructured].Prompts
		gj := efficient[j].Buckets[BucketGrounded].Prompts + efficient[j].Buckets[BucketStructured].Prompts
		if gi != gj {
			return gi > gj
		}
		if efficient[i].CorrectionCount != efficient[j].CorrectionCount {
			return efficient[i].CorrectionCount < efficient[j].CorrectionCount
		}
		return efficient[i].LastAt > efficient[j].LastAt
	})

	seen := map[string]bool{}
	var samples []RedactedSessionSample
	addSample := func(s SessionSummary, category string) {
		key := s.Agent + ":" + s.SessionID
		if seen[key] {
			return
		}
		seen[key] = true
		projClean, h := RedactText(s.Project)
		totalHits += h
		var reasons []string
		for _, r := range s.FrictionReasons {
			cr, rh := RedactText(r)
			totalHits += rh
			reasons = append(reasons, cr)
		}
		var topErrs []string
		toolNames := make([]string, 0, len(s.Tools))
		for name := range s.Tools {
			toolNames = append(toolNames, name)
		}
		sort.Strings(toolNames)
		for _, name := range toolNames {
			ta := s.Tools[name]
			if ta.TopError != "" {
				ce, eh := RedactText(ta.TopError)
				totalHits += eh
				topErrs = append(topErrs, name+": "+ce)
			}
		}
		samples = append(samples, RedactedSessionSample{
			SessionID:       s.SessionID,
			Agent:           s.Agent,
			Project:         projClean,
			Category:        category,
			Prompts:         s.PromptCount,
			Turns:           s.TurnCount,
			Corrections:     s.CorrectionCount,
			FrictionScore:   s.FrictionScore,
			FrictionReasons: reasons,
			TopToolErrors:   topErrs,
		})
	}

	for i := 0; i < len(friction) && i < half; i++ {
		addSample(friction[i], "high_friction")
	}
	for i := 0; i < len(efficient) && len(samples) < maxSamples; i++ {
		addSample(efficient[i], "high_efficiency")
	}

	return RedactedSamplePack{
		GeneratedAt:  now.Unix(),
		Days:         days,
		Agent:        opts.Agent,
		Project:      packProject,
		RedactedHits: totalHits,
		Report:       rep,
		Samples:      samples,
	}
}
