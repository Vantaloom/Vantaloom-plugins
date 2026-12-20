// Package hubroute authenticates a Hub machine endpoint advertised over the
// account's normal HTTPS connection. The IP is never the account identity.
package hubroute

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"time"
)

func TLS(pin string) *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		// IP endpoints use self-signed certificates. Verify the advertised key
		// and validity interval instead of public CA and DNS name matching.
		InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("Hub 直连证书缺失")
			}
			cert := cs.PeerCertificates[0]
			hash := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
			now := time.Now()
			if hex.EncodeToString(hash[:]) != pin || now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
				return errors.New("Hub 直连证书无效或公钥指纹不匹配")
			}
			return nil
		},
	}
}
