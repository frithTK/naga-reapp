package errors

import (
	"regexp"
	"strings"
)

var (
	jsonSecret = regexp.MustCompile(`(?i)("(?:password|password_token|passwordToken|auth[-_]?code)"\s*:\s*")([^"]*)(")`)
	plistSecret = regexp.MustCompile(`(?i)(<key>(?:password|passwordToken|password_token)</key>\s*<string>)([^<]*)(</string>)`)
	eqSecret    = regexp.MustCompile(`(?i)\b(passwordToken|password_token|password)\s*[=:]\s*([^\s<"']+)`)
	authCodeArg = regexp.MustCompile(`--auth-code\s+\S+`)
	passwordArg = regexp.MustCompile(`--password\s+\S+`)
	cookieHdr   = regexp.MustCompile(`(?i)(Cookie\s*[:=]\s*)([^\n]+)`)
	xtokenHdr   = regexp.MustCompile(`(?i)(X-Token\s*[:=]\s*)([^\n]+)`)
	xtokenJSON  = regexp.MustCompile(`(?i)("X-Token"\s*:\s*")([^"]*)(")`)
)

// Redact strips secrets from tool output before it is logged or sent to the UI.
// ipatool auth info prints password and password_token in the clear; verbose
// store requests put passwordToken in every plist dump.
func Redact(s string) string {
	if s == "" {
		return s
	}
	s = jsonSecret.ReplaceAllString(s, `${1}***${3}`)
	s = xtokenJSON.ReplaceAllString(s, `${1}***${3}`)
	s = plistSecret.ReplaceAllString(s, `${1}***${3}`)
	s = eqSecret.ReplaceAllString(s, `${1}=***`)
	s = authCodeArg.ReplaceAllString(s, "--auth-code ***")
	s = passwordArg.ReplaceAllString(s, "--password ***")
	s = cookieHdr.ReplaceAllString(s, `${1}***`)
	s = xtokenHdr.ReplaceAllString(s, `${1}***`)
	return s
}

// StripProgress drops indicatif carriage-return frames so the journal stays readable.
func StripProgress(s string) string {
	if !strings.Contains(s, "\r") {
		return s
	}
	parts := strings.Split(s, "\n")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if i := strings.LastIndex(p, "\r"); i >= 0 {
			p = p[i+1:]
		}
		if strings.Contains(p, "█") || strings.Contains(p, "=>") && strings.Contains(p, "%") {
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, "\n")
}
