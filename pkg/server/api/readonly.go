package api

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/types"
)

type readOnlyRule struct {
	pattern string
	query   string
	value   string
}

var readOnlyDeniedReads = []readOnlyRule{
	{pattern: "/api/ws/exec"},
	{pattern: "/api/backup/export"},
	{pattern: "/api/config/diff"},
	{pattern: "/api/config/render-diff"},
	{pattern: "/api/macros/*/diff"},
	{pattern: "/api/failures/*/artifact"},
	{pattern: "/api/failures/*/export"},
	{pattern: "/api/snapshots/*/artifact"},
	{pattern: "/api/friends/hello"},
	{pattern: "/api/friends/poll"},
	{pattern: "/api/friends/*/proxy/**"},
	{pattern: "/api/switches/*/plan"},
	{pattern: "/api/system/updates", query: "refresh", value: "1"},
}

var readOnlyRedactedReads = []readOnlyRule{
	{pattern: "/api/config"},
	{pattern: "/api/config/*"},
	{pattern: "/api/friends/*/config"},
	{pattern: "/api/friends/*/cache"},
	{pattern: "/api/setup/onboarding"},
}

func safeMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

func pathSegments(p string) []string {
	segments := make([]string, 0, 8)
	for segment := range strings.SplitSeq(p, "/") {
		if segment != "" && segment != "." {
			segments = append(segments, segment)
		}
	}

	return segments
}

func segmentsMatch(pattern, segments []string) bool {
	for i, part := range pattern {
		if part == "**" {
			return len(segments) > i
		}

		if i >= len(segments) || (part != "*" && part != segments[i]) {
			return false
		}
	}

	return len(pattern) == len(segments)
}

func (rule readOnlyRule) matches(r *http.Request) bool {
	if rule.query != "" && r.URL.Query().Get(rule.query) != rule.value {
		return false
	}

	pattern := pathSegments(rule.pattern)
	if segmentsMatch(pattern, pathSegments(r.URL.Path)) {
		return true
	}

	return r.URL.RawPath != "" && segmentsMatch(pattern, pathSegments(r.URL.RawPath))
}

func matchesAny(rules []readOnlyRule, r *http.Request) bool {
	for _, rule := range rules {
		if rule.matches(r) {
			return true
		}
	}

	return false
}

func readOnlyRefusal(r *http.Request) string {
	if !safeMethod(r.Method) {
		return "read-only API key cannot use " + r.Method + ", only GET, HEAD and OPTIONS"
	}

	if matchesAny(readOnlyDeniedReads, r) {
		return "read-only API key cannot use this endpoint: it exposes secrets or has side effects"
	}

	return ""
}

type redactingWriter struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (rw *redactingWriter) WriteHeader(code int) {
	if rw.status == 0 {
		rw.status = code
	}
}

func (rw *redactingWriter) Write(b []byte) (int, error) {
	if rw.status == 0 {
		rw.status = http.StatusOK
	}

	return rw.body.Write(b)
}

func (rw *redactingWriter) finish() {
	if rw.status == 0 {
		rw.status = http.StatusOK
	}

	body := rw.body.Bytes()
	if len(body) == 0 {
		rw.ResponseWriter.WriteHeader(rw.status)
		return
	}

	redacted, err := redactBody(rw.Header().Get("Content-Type"), body)
	if err != nil {
		rw.Header().Del("Content-Length")
		types.Err(http.StatusInternalServerError, "response could not be redacted for a read-only API key").Write(rw.ResponseWriter)
		return
	}

	rw.Header().Del("Content-Length")
	rw.ResponseWriter.WriteHeader(rw.status)
	_, _ = rw.ResponseWriter.Write(redacted)
}

type errNotJSON struct{}

func (errNotJSON) Error() string {
	return "response is not json"
}

func redactBody(contentType string, body []byte) ([]byte, error) {
	if !strings.HasPrefix(contentType, "application/json") {
		return nil, errNotJSON{}
	}

	return config.RedactJSON(body)
}

func serveReadOnly(next http.Handler, w http.ResponseWriter, r *http.Request) {
	if refusal := readOnlyRefusal(r); refusal != "" {
		types.Err(http.StatusForbidden, refusal).Write(w)
		return
	}

	if !matchesAny(readOnlyRedactedReads, r) {
		next.ServeHTTP(w, r)
		return
	}

	rw := &redactingWriter{ResponseWriter: w}
	next.ServeHTTP(rw, r)
	rw.finish()
}
