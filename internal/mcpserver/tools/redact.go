package tools

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// redacted replaces every secret value removed from a tool result.
const redacted = "[REDACTED]"

// Tool results are passed verbatim to the model, so nothing secret may leave
// through them. GitLab embeds credentials in otherwise harmless payloads —
// runners_token on every project and group (also nested, e.g. a job's project
// or a fork's forked_from_project), token on runners, userinfo in import_url —
// so results are scrubbed generically rather than per type: new upstream
// fields and new tools are covered without having to remember to opt in.

// isSecretKey reports whether a JSON object key names a credential.
func isSecretKey(k string) bool {
	k = strings.ToLower(k)
	switch k {
	case "token", "password", "secret":
		return true
	}
	return strings.HasSuffix(k, "_token") ||
		strings.HasSuffix(k, "_password") ||
		strings.HasSuffix(k, "_secret")
}

var (
	// gitlabTokenRe matches GitLab's prefixed token formats
	// (https://docs.gitlab.com/security/tokens/#token-prefixes) and the
	// legacy GR1348941 runner registration token, wherever they appear in
	// free text: job logs, file contents, notes, descriptions.
	gitlabTokenRe = regexp.MustCompile(
		`\b(glpat|gloas|gldt|glrt|glrtr|glcbt|glptt|glft|glimt|glagent|glsoat|glffct|glwt|gloat)-[0-9A-Za-z_.\-]{8,}` +
			`|\b(GR1348941)[0-9A-Za-z_\-]{8,}`)
	// urlCredentialRe matches the password part of URL userinfo
	// (scheme://user:password@host).
	urlCredentialRe = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.\-]*://[^/\s:@]*:)[^@\s/]+@`)
)

// redactString masks GitLab tokens and URL-embedded passwords in s.
func redactString(s string) string {
	s = gitlabTokenRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := gitlabTokenRe.FindStringSubmatch(m)
		if sub[1] != "" {
			return sub[1] + "-" + redacted
		}
		return sub[2] + redacted
	})
	return urlCredentialRe.ReplaceAllString(s, "${1}"+redacted+"@")
}

// redactValue walks a decoded JSON value, masking secret-named keys at any
// depth and scrubbing every string.
func redactValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if isSecretKey(k) {
				// Leave absent values alone so "no token set" stays visible.
				if val != nil && val != "" {
					t[k] = redacted
				}
				continue
			}
			t[k] = redactValue(val)
		}
		return t
	case []any:
		for i, val := range t {
			t[i] = redactValue(val)
		}
		return t
	case string:
		return redactString(t)
	default:
		return v
	}
}

// redactJSON round-trips v through JSON and returns it with secrets masked.
func redactJSON(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber() // keep large IDs exact
	var generic any
	if err := dec.Decode(&generic); err != nil {
		return nil, err
	}
	return redactValue(generic), nil
}
