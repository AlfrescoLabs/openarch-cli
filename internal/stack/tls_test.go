package stack

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AlfrescoLabs/openarch-cli/internal/certs"
	"github.com/AlfrescoLabs/openarch-cli/internal/templates"
	"github.com/AlfrescoLabs/openarch-cli/internal/workspace"
)

// TestCheckAPIReportsKeyExchange checks that the health request reports the
// TLS version and the key exchange group that the server chose.
func TestCheckAPIReportsKeyExchange(t *testing.T) {
	for _, tt := range []struct{ setting, want string }{
		{certs.KeyExchangeHybrid, "TLS 1.3, X25519MLKEM768"},
		{certs.KeyExchangePQOnly, "TLS 1.3, X25519MLKEM768"},
		{certs.KeyExchangeClassical, "TLS 1.3, CurveP384"},
	} {
		t.Run(tt.setting, func(t *testing.T) {
			dir := t.TempDir()
			certPEM, keyPEM, err := certs.SelfSigned("localhost", time.Now())
			if err != nil {
				t.Fatal(err)
			}
			certPath := filepath.Join(dir, filepath.FromSlash(templates.SelfSignedCert))
			if err := os.MkdirAll(filepath.Dir(certPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
				t.Fatal(err)
			}
			pair, err := tls.X509KeyPair(certPEM, keyPEM)
			if err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"status":"UP"}`))
			}))
			curves, minVersion := certs.KeyExchange(tt.setting)
			srv.TLS = &tls.Config{Certificates: []tls.Certificate{pair}, CurvePreferences: curves, MinVersion: minVersion}
			srv.StartTLS()
			defer srv.Close()
			_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())

			cfg := workspace.Default("x")
			cfg.TLS = workspace.TLS{Mode: workspace.TLSSelfSigned, KeyExchange: tt.setting}
			if cfg.Port, err = strconv.Atoi(port); err != nil {
				t.Fatal(err)
			}
			res := checkAPI(context.Background(), dir, cfg)
			if !res.OK || res.TLS != tt.want {
				t.Fatalf("checkAPI = %+v, want OK with TLS %q", res, tt.want)
			}
			var b strings.Builder
			if err := (Status{API: &res}).WriteText(&b); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(b.String(), "TLS: "+tt.want) {
				t.Fatalf("status text has no TLS line:\n%s", b.String())
			}
		})
	}
}
