package certs

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"testing"
	"time"
)

// handshake runs one TLS handshake between a server with the key exchange
// setting and a client that offers only clientCurves (nil: Go defaults).
func handshake(t *testing.T, setting string, clientCurves []tls.CurveID) (tls.ConnectionState, error) {
	t.Helper()
	certPEM, keyPEM, err := SelfSigned("localhost", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	curves, minVersion := KeyExchange(setting)
	srv := &tls.Config{Certificates: []tls.Certificate{pair}, CurvePreferences: curves, MinVersion: minVersion}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(certPEM)
	cli := &tls.Config{RootCAs: pool, ServerName: "localhost", CurvePreferences: clientCurves, MinVersion: tls.VersionTLS12}

	// A loopback TCP connection, not net.Pipe: with a HelloRetryRequest both sides write at
	// the same time, and net.Pipe has no buffer, so the handshake would block.
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	done := make(chan error, 1)
	go func() {
		a, err := ln.Accept()
		if err != nil {
			done <- err
			return
		}
		s := tls.Server(a, srv)
		done <- s.HandshakeContext(t.Context())
		_ = s.Close()
	}()
	b, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	c := tls.Client(b, cli)
	err = c.HandshakeContext(t.Context())
	if err != nil {
		_ = b.Close()
	}
	// The server side fails too when the client fails; the client error is enough.
	if serr := <-done; serr != nil && err == nil {
		t.Fatalf("server handshake: %v", serr)
	}
	return c.ConnectionState(), err
}

func TestKeyExchange(t *testing.T) {
	tests := []struct {
		setting      string
		clientCurves []tls.CurveID
		want         tls.CurveID // 0: the handshake must fail
	}{
		{"", nil, tls.X25519MLKEM768},
		{KeyExchangeHybrid, nil, tls.X25519MLKEM768},
		{KeyExchangeHybrid, []tls.CurveID{tls.X25519}, tls.X25519},
		{KeyExchangeHybrid, []tls.CurveID{tls.SecP384r1MLKEM1024}, tls.SecP384r1MLKEM1024},
		{KeyExchangePQOnly, nil, tls.X25519MLKEM768},
		{KeyExchangePQOnly, []tls.CurveID{tls.SecP384r1MLKEM1024}, tls.SecP384r1MLKEM1024},
		{KeyExchangePQOnly, []tls.CurveID{tls.X25519, tls.CurveP256}, 0},
		{KeyExchangeClassical, nil, tls.CurveP384},
		{KeyExchangeClassical, []tls.CurveID{tls.CurveP521}, tls.CurveP521},
		{KeyExchangeClassical, []tls.CurveID{tls.X25519, tls.CurveP256}, 0},
		{KeyExchangeClassical, []tls.CurveID{tls.X25519MLKEM768}, 0},
	}
	for _, tt := range tests {
		st, err := handshake(t, tt.setting, tt.clientCurves)
		switch {
		case tt.want == 0 && err == nil:
			t.Errorf("%q with client %v: handshake worked with %v, want a failure", tt.setting, tt.clientCurves, st.CurveID)
		case tt.want != 0 && err != nil:
			t.Errorf("%q with client %v: %v", tt.setting, tt.clientCurves, err)
		case tt.want != 0 && st.CurveID != tt.want:
			t.Errorf("%q with client %v: group %v, want %v", tt.setting, tt.clientCurves, st.CurveID, tt.want)
		}
	}
}

func TestKeyExchangePQOnlyNeedsTLS13(t *testing.T) {
	if _, v := KeyExchange(KeyExchangePQOnly); v != tls.VersionTLS13 {
		t.Fatalf("pq-only min version = %x, want TLS 1.3", v)
	}
}
