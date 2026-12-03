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
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/staffops/kube-node-viewer/pkg/model"
)

const testServer = "https://api.example.com:6443/api/v1/nodes?limit=500&resourceVersion=0"

// get wraps err as client-go's REST client does for a failed request.
func get(err error) error { return &url.Error{Op: "Get", URL: testServer, Err: err} }

// fix-unable-to-connect R4, R5: real error shapes from client-go and the
// standard library, their kind and the reason shown.
func TestConnErrorReason(t *testing.T) {
	pluginHint := "getting credentials: exec: executable aws-iam-authenticator not found\n\n" +
		"It looks like you are trying to use a client-go credential plugin that is not installed.\n\n" +
		"To learn more about this feature, consult the documentation available at:\n" +
		"      https://kubernetes.io/docs/reference/access-authn-authz/authentication/#client-go-credential-plugins\n\n" +
		"Install aws-iam-authenticator, see https://docs.aws.amazon.com/eks/latest/userguide/install-aws-iam-authenticator.html"
	cases := []struct {
		name         string
		err          error
		kind         model.ConnErrKind
		reason, what string
	}{
		{"x509 expired", get(x509.CertificateInvalidError{Reason: x509.Expired, Detail: "current time 2026-12-03T12:00:00Z is after 2026-01-01T00:00:00Z"}),
			model.ConnErrTransport, "certificate expired or not yet valid", ""},
		{"x509 unknown authority", get(fmt.Errorf("tls: failed to verify certificate: %w", x509.UnknownAuthorityError{})),
			model.ConnErrTransport, "certificate signed by an unknown authority", ""},
		{"client timeout", get(errors.New("net/http: request canceled while waiting for connection (Client.Timeout exceeded while awaiting headers)")),
			model.ConnErrTransport, "timed out", ""},
		{"i/o timeout", get(&net.OpError{Op: "dial", Net: "tcp", Err: errors.New("i/o timeout")}),
			model.ConnErrTransport, "timed out", ""},
		{"RBAC 403 on nodes", apierrors.NewForbidden(schema.GroupResource{Resource: "nodes"}, "",
			errors.New(`User "demo" cannot list resource "nodes" in API group "" at the cluster scope`)),
			model.ConnErrForbidden, "forbidden (403)", "nodes"},
		{"RBAC 403 on pods", apierrors.NewForbidden(schema.GroupResource{Resource: "pods"}, "",
			errors.New(`User "demo" cannot list resource "pods" in API group "" at the cluster scope`)),
			model.ConnErrForbidden, "forbidden (403)", "pods"},
		{"403 without details", &apierrors.StatusError{ErrStatus: metav1.Status{Status: metav1.StatusFailure, Code: 403, Reason: metav1.StatusReasonForbidden, Message: "forbidden"}},
			model.ConnErrForbidden, "forbidden (403)", ""},
		{"plugin not found, install hint", get(errors.New(pluginHint)),
			model.ConnErrPlugin, "plugin aws-iam-authenticator not installed", ""},
		{"no such host", get(&net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "api.example.com", IsNotFound: true}}),
			model.ConnErrTransport, "no such host", ""},
		{"connection refused", get(&net.OpError{Op: "dial", Net: "tcp", Addr: &net.TCPAddr{IP: net.ParseIP("192.0.2.10"), Port: 6443}, Err: errors.New("connect: connection refused")}),
			model.ConnErrTransport, "connection refused", ""},
		{"unauthorized", apierrors.NewUnauthorized("Unauthorized"),
			model.ConnErrUnauthorized, "unauthorized (401)", ""},
		{"EOF", get(io.EOF), model.ConnErrTransport, "connection closed by the server", ""},
		{"other API error, 5xx", apierrors.NewInternalError(errors.New("etcdserver: request timed out, possibly due to previous leader failure")),
			model.ConnErrOther, "server error (500)", ""},
		{"neither API nor transport", errors.New("something odd happened"), model.ConnErrOther, "something odd happened", ""},
		{"502 from a proxy naming a host", apierrors.NewGenericServerResponse(502, "list", schema.GroupResource{Resource: "nodes"}, "",
			"<html><head><title>502 Bad Gateway</title></head><body>upstream lb-internal.example.com failed</body></html>", 0, true),
			model.ConnErrOther, "server error (502)", ""},
		{"wrapped 500", fmt.Errorf("listing: %w", apierrors.NewInternalError(errors.New("boom at db.example.com"))),
			model.ConnErrOther, "server error (500)", ""},
		{"404 keeps its reason", apierrors.NewNotFound(schema.GroupResource{Resource: "nodeclaims"}, "default"),
			model.ConnErrOther, `nodeclaims "default" not found`, ""},
		{"x509 name mismatch", get(fmt.Errorf("tls: failed to verify certificate: %w",
			x509.HostnameError{Certificate: &x509.Certificate{DNSNames: []string{"other.example.com"}}, Host: "api.example.com"})),
			model.ConnErrTransport, "certificate not valid for the API server's name", ""},
		{"unknown error naming a host", errors.New("proxy refused: upstream gateway.example.com closed"),
			model.ConnErrOther, "upstream a name closed", ""},
		{"program name kept", errors.New("starting plugin: kubelogin.exe exited with status 1"),
			model.ConnErrOther, "kubelogin.exe exited with status 1", ""},
		{"version number kept", errors.New("handshake: server wants TLS 1.2 only"),
			model.ConnErrOther, "server wants TLS 1.2 only", ""},
		{"API group kept", errors.New("exec plugin: invalid apiVersion client.authentication.k8s.io/v1alpha1"),
			model.ConnErrOther, "invalid apiVersion client.authentication.k8s.io/v1alpha1", ""},
		{"multi-line error keeps its first line", errors.New("first: problem here\nsecond line\nthird"), model.ConnErrOther, "problem here", ""},
	}
	for _, c := range cases {
		kind, reason, what := Classify(c.err)
		if kind != c.kind || reason != c.reason || what != c.what {
			t.Errorf("%s: Classify = %q, %q, %q; want %q, %q, %q", c.name, kind, reason, what, c.kind, c.reason, c.what)
		}
		for _, leak := range []string{"example.com", "192.0.2.10", "https://", "*v1.", "<html"} {
			if strings.Contains(reason, leak) {
				t.Errorf("%s: reason %q shows %q", c.name, reason, leak)
			}
		}
	}
	if k, r, _ := Classify(nil); k != "" || r != "" {
		t.Errorf("nil error classified as %q, %q", k, r)
	}
}

// fix-unable-to-connect R5: a long unknown reason is cut by runes at a word
// boundary with an ellipsis.
func TestConnErrorReasonCut(t *testing.T) {
	long := "the cluster said something long about álpha béta gamma delta epsilon zeta eta theta iota kappa lambda"
	_, reason, _ := Classify(errors.New(long))
	if utf8.RuneCountInString(reason) > maxReasonRunes || !strings.HasSuffix(reason, "…") {
		t.Fatalf("reason %q: %d runes", reason, utf8.RuneCountInString(reason))
	}
	if !strings.HasPrefix(long, strings.TrimSuffix(reason, "…")+" ") {
		t.Errorf("reason %q not cut at a word boundary", reason)
	}
}

// fix-unable-to-connect R4: a failing watch's kind, reason and resource reach
// Controller.Status, and a success clears them.
func TestStatusCarriesTheClassification(t *testing.T) {
	c := &Controller{}
	st := c.newStatus()
	st.fail(apierrors.NewForbidden(schema.GroupResource{Resource: "pods"}, "", errors.New("denied")))
	got := c.Status()
	if got.Err == "" || got.Kind != model.ConnErrForbidden || got.Reason != "forbidden (403)" || got.Resource != "pods" {
		t.Errorf("failing status = %+v", got)
	}
	st.event()
	if kind, reason, resource := st.classified(); kind != "" || reason != "" || resource != "" {
		t.Errorf("classification kept after a success: %q, %q, %q", kind, reason, resource)
	}
	if got := c.Status(); got.Err != "" || got.Kind != "" || got.Reason != "" || got.Resource != "" {
		t.Errorf("after a success = %+v", got)
	}
}
