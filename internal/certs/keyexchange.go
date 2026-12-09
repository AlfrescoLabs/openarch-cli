package certs

import "crypto/tls"

// Key exchange settings, the same values as tls.keyExchange in openarch.yaml.
const (
	KeyExchangeHybrid    = "hybrid"
	KeyExchangePQOnly    = "pq-only"
	KeyExchangeClassical = "classical"
)

// KeyExchange returns the curve preferences and the minimum TLS version of a Go
// TLS server for a key exchange setting. An empty setting means hybrid: nil
// preferences keep the Go defaults, which offer the hybrid post-quantum groups
// first and classical groups as a fallback. Classical offers only P-384 and
// P-521: no 256-bit curve.
func KeyExchange(setting string) (curves []tls.CurveID, minVersion uint16) {
	switch setting {
	case KeyExchangePQOnly:
		return []tls.CurveID{tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024}, tls.VersionTLS13
	case KeyExchangeClassical:
		return []tls.CurveID{tls.CurveP384, tls.CurveP521}, tls.VersionTLS12
	default:
		return nil, tls.VersionTLS12
	}
}
