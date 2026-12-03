/*
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package client

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/staffops/kube-node-viewer/pkg/model"
)

// maxReasonRunes is the longest reason the picker, the body and the header
// show (fix-unable-to-connect R5, design D4).
const maxReasonRunes = 60

// reasonPhrases map known shapes of an error's first line to a fixed phrase,
// first match wins (fix-unable-to-connect R5).
var reasonPhrases = []struct{ match, phrase string }{
	{"certificate has expired or is not yet valid", "certificate expired or not yet valid"},
	{"certificate signed by unknown authority", "certificate signed by an unknown authority"},
	{"certificate is valid for", "certificate not valid for the API server's name"},
	{"Client.Timeout exceeded", "timed out"},
	{"i/o timeout", "timed out"},
	{"context deadline exceeded", "timed out"},
	{"TLS handshake timeout", "timed out"},
	{"no such host", "no such host"},
	{"connection refused", "connection refused"},
	{"connection reset", "connection reset"},
	{"no route to host", "no route to host"},
	{"network is unreachable", "network unreachable"},
}

// transportMarks tell a transport failure from its text when the error's
// type was lost on the way (client-go wraps some with %v).
var transportMarks = []string{"dial tcp", "no such host", "connection refused", "connection reset",
	"i/o timeout", "Client.Timeout", "x509:", "tls:", "TLS handshake", "EOF", "no route to host", "network is unreachable"}

var pluginNotFound = regexp.MustCompile(`executable (\S+) not found`)

// hostLike is a dotted name whose last label is at least two letters, the
// shape of a DNS name; its last label is group 1.
var hostLike = regexp.MustCompile(`(?i)\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.([a-z]{2,})\b`)

// fileSuffixes end program and script names, not hosts.
var fileSuffixes = map[string]bool{"exe": true, "cmd": true, "bat": true, "sh": true, "ps1": true}

// stripHosts replaces bare DNS names in a reason with "a name". Version
// numbers (no letters in the last label), program names (kubelogin.exe) and
// API groups before a version (client.authentication.k8s.io/v1beta1: the
// group names an API, not a server) are kept.
func stripHosts(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range hostLike.FindAllStringSubmatchIndex(s, -1) {
		start, end := m[0], m[1]
		suffix := strings.ToLower(s[m[2]:m[3]])
		if fileSuffixes[suffix] || (end < len(s) && s[end] == '/') {
			continue
		}
		b.WriteString(s[last:start])
		b.WriteString("a name")
		last = end
	}
	b.WriteString(s[last:])
	return b.String()
}

// Classify tells what kind of failure a watch error is, the short reason to
// show, and for a 403 the resource refused (fix-unable-to-connect R4, R5).
// The reason never holds the API server URL, host or address.
func Classify(err error) (kind model.ConnErrKind, reason, resource string) {
	if err == nil {
		return "", "", ""
	}
	first := firstLine(err.Error())
	var status apierrors.APIStatus
	switch {
	case IsExecFailure(err):
		if m := pluginNotFound.FindStringSubmatch(first); m != nil {
			return model.ConnErrPlugin, cutReason("plugin " + m[1] + " not installed"), ""
		}
		return model.ConnErrPlugin, shortReason(err, first), ""
	case apierrors.IsForbidden(err):
		if errors.As(err, &status) && status.Status().Details != nil {
			resource = status.Status().Details.Kind
		}
		return model.ConnErrForbidden, "forbidden (403)", resource
	case apierrors.IsUnauthorized(err):
		return model.ConnErrUnauthorized, "unauthorized (401)", ""
	case errors.As(err, &status):
		// a 5xx carries the server's or a proxy's body, which can name
		// hosts: a fixed phrase only
		if code := status.Status().Code; code >= 500 {
			return model.ConnErrOther, fmt.Sprintf("server error (%d)", code), ""
		}
		return model.ConnErrOther, shortReason(err, first), ""
	case isTransport(err, first):
		return model.ConnErrTransport, shortReason(err, first), ""
	}
	return model.ConnErrOther, shortReason(err, first), ""
}

func isTransport(err error, first string) bool {
	var ue *url.Error
	var ne net.Error
	if errors.As(err, &ue) || errors.As(err, &ne) {
		return true
	}
	for _, m := range transportMarks {
		if strings.Contains(first, m) {
			return true
		}
	}
	return false
}

// shortReason is a fixed phrase for a known shape, else the last part of
// the sanitized first line, cut to maxReasonRunes.
func shortReason(err error, first string) string {
	for _, p := range reasonPhrases {
		if strings.Contains(first, p.match) {
			return p.phrase
		}
	}
	if strings.HasSuffix(first, "EOF") {
		return "connection closed by the server"
	}
	line := firstLine(Sanitize(err))
	if i := strings.LastIndex(line, ": "); i >= 0 && i+2 < len(line) {
		line = line[i+2:]
	}
	// Sanitize removes URLs, addresses and host:port; a bare DNS name left
	// in an unknown error's text goes too
	return cutReason(stripHosts(line))
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

// cutReason cuts s to maxReasonRunes by runes, at a word boundary when there
// is one, ending in "…".
func cutReason(s string) string {
	r := []rune(s)
	if len(r) <= maxReasonRunes {
		return s
	}
	cut := r[:maxReasonRunes-1]
	if i := strings.LastIndex(string(cut), " "); i > 0 {
		return strings.TrimRight(string(cut)[:i], " ,;:") + "…"
	}
	return string(cut) + "…"
}
