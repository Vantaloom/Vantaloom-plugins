// Package loomwire provides shared pure-Go cryptographic node identity, Ed25519-signed topology cards,
// 4-tier QoS stream pacing, multi-hop mTLS tunnel framing, and learned route scoring for LoomNet and its
// modular transport provider plugins (`builtin.loomnet-lan`, `builtin.loomnet-p2p`, etc.).
package loomwire

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
)

const (
	AlpnLoomNet       = "vtl-loomnet-v3"
	AlpnLoomNetTunnel = "vtl-loomnet-tunnel-v3"

	TransportCapabilityPrefix = "loomnet.transport."
)

// Identity holds a machine's persistent Ed25519 keypair, TLS 1.3 certificate, and 64-hex SPKI SHA-256 fingerprint.
type Identity struct {
	Seed            []byte
	PrivateKey      ed25519.PrivateKey
	PublicKey       ed25519.PublicKey
	CertDER         []byte
	Certificate     tls.Certificate
	SPKIFingerprint string
}

// IdentityFromSeed constructs an Identity from a 32-byte Ed25519 seed and optional pre-existing certDER.
func IdentityFromSeed(seed []byte, nodeID string, existingCertDER []byte) (*Identity, error) {
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("loomwire: invalid ed25519 seed length %d (want %d)", len(seed), ed25519.SeedSize)
	}
	seedCopy := append([]byte(nil), seed...)
	priv := ed25519.NewKeyFromSeed(seedCopy)
	pub := priv.Public().(ed25519.PublicKey)

	var derBytes []byte
	var parsedCert *x509.Certificate
	if len(existingCertDER) > 0 {
		cert, err := x509.ParseCertificate(existingCertDER)
		if err == nil {
			if certPub, ok := cert.PublicKey.(ed25519.PublicKey); ok && certPub.Equal(pub) && time.Now().Before(cert.NotAfter) {
				derBytes = append([]byte(nil), existingCertDER...)
				parsedCert = cert
			}
		}
	}
	if parsedCert == nil {
		serialMax := new(big.Int).Lsh(big.NewInt(1), 128)
		serial, err := rand.Int(rand.Reader, serialMax)
		if err != nil {
			return nil, err
		}
		tpl := &x509.Certificate{
			SerialNumber: serial,
			Subject: pkix.Name{
				CommonName:   nodeID,
				Organization: []string{"Vantaloom LoomNet v3"},
			},
			NotBefore:             time.Now().Add(-1 * time.Hour),
			NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
			KeyUsage:              x509.KeyUsageDigitalSignature,
			ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
			BasicConstraintsValid: true,
		}
		created, err := x509.CreateCertificate(rand.Reader, tpl, tpl, pub, priv)
		if err != nil {
			return nil, err
		}
		cert, err := x509.ParseCertificate(created)
		if err != nil {
			return nil, err
		}
		derBytes = created
		parsedCert = cert
	}

	spkiSum := sha256.Sum256(parsedCert.RawSubjectPublicKeyInfo)
	spkiHex := hex.EncodeToString(spkiSum[:])

	return &Identity{
		Seed:       seedCopy,
		PrivateKey: priv,
		PublicKey:  pub,
		CertDER:    derBytes,
		Certificate: tls.Certificate{
			Certificate: [][]byte{derBytes},
			PrivateKey:  priv,
			Leaf:        parsedCert,
		},
		SPKIFingerprint: spkiHex,
	}, nil
}

// SPKIFromEd25519PublicKey computes the exact SHA-256 hex fingerprint of the ASN.1 SubjectPublicKeyInfo for `pub`.
func SPKIFromEd25519PublicKey(pub ed25519.PublicKey) (string, error) {
	if len(pub) != ed25519.PublicKeySize {
		return "", fmt.Errorf("loomwire: invalid ed25519 public key length %d", len(pub))
	}
	rawSPKI, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(rawSPKI)
	return hex.EncodeToString(sum[:]), nil
}

// PeerSPKIFromTLS extracts the lowercase 64-hex SPKI SHA-256 fingerprint from a TLS 1.3 connection state.
func PeerSPKIFromTLS(cs tls.ConnectionState) (string, error) {
	if len(cs.PeerCertificates) == 0 {
		return "", errors.New("loomwire: peer presented no TLS certificate")
	}
	sum := sha256.Sum256(cs.PeerCertificates[0].RawSubjectPublicKeyInfo)
	return hex.EncodeToString(sum[:]), nil
}

// ServerTLSConfig builds a mTLS server config requiring a client certificate.
func (id *Identity) ServerTLSConfig(alpn string) *tls.Config {
	if alpn == "" {
		alpn = AlpnLoomNet
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{id.Certificate},
		ClientAuth:   tls.RequireAnyClientCert,
		NextProtos:   []string{alpn},
	}
}

// ClientTLSConfig builds a mTLS client config pinned constant-time to `expectedSPKI` (when non-empty).
func (id *Identity) ClientTLSConfig(expectedSPKI, alpn string) *tls.Config {
	if alpn == "" {
		alpn = AlpnLoomNet
	}
	expectedLower := strings.ToLower(strings.TrimSpace(expectedSPKI))
	return &tls.Config{
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true, // Verified strictly by constant-time SPKI SHA-256 pinning below.
		Certificates:       []tls.Certificate{id.Certificate},
		NextProtos:         []string{alpn},
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return errors.New("loomwire: server presented no TLS certificate")
			}
			cert, err := x509.ParseCertificate(rawCerts[0])
			if err != nil {
				return err
			}
			sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
			got := hex.EncodeToString(sum[:])
			if expectedLower != "" && subtle.ConstantTimeCompare([]byte(got), []byte(expectedLower)) != 1 {
				return fmt.Errorf("loomwire: SPKI fingerprint mismatch: got %s, expected %s", got, expectedLower)
			}
			return nil
		},
	}
}

// SignedNodeCard is a self-authenticating machine identity statement signed by the machine's own Ed25519 private key.
// Any transitive node C can verify A's card without trusting intermediate relay B because sha256(SPKI(PubKeyHex)) == SPKI.
type SignedNodeCard struct {
	NodeID          string `json:"nodeId"`
	Name            string `json:"name"`
	Role            string `json:"role"`
	OS              string `json:"os"`
	SPKI            string `json:"spki"`
	PubKeyHex       string `json:"pubKeyHex"`
	TimestampUnixMs int64  `json:"tsMs"`
	SignatureHex    string `json:"sig"`
}

func (c SignedNodeCard) signingPayload() ([]byte, error) {
	type canonical struct {
		Domain string `json:"d"`
		NodeID string `json:"id"`
		Name   string `json:"n"`
		Role   string `json:"r"`
		OS     string `json:"os"`
		SPKI   string `json:"spki"`
		Pub    string `json:"pub"`
		TS     int64  `json:"ts"`
	}
	return json.Marshal(canonical{
		Domain: "vtl-loomnet-nodecard-v1",
		NodeID: strings.TrimSpace(c.NodeID),
		Name:   strings.TrimSpace(c.Name),
		Role:   strings.TrimSpace(c.Role),
		OS:     strings.TrimSpace(c.OS),
		SPKI:   strings.ToLower(strings.TrimSpace(c.SPKI)),
		Pub:    strings.ToLower(strings.TrimSpace(c.PubKeyHex)),
		TS:     c.TimestampUnixMs,
	})
}

// SignNodeCard creates a fresh Ed25519-signed identity card for this machine.
func (id *Identity) SignNodeCard(nodeID, name, role, osArch string, nowMs int64) (SignedNodeCard, error) {
	card := SignedNodeCard{
		NodeID:          strings.TrimSpace(nodeID),
		Name:            strings.TrimSpace(name),
		Role:            strings.TrimSpace(role),
		OS:              strings.TrimSpace(osArch),
		SPKI:            strings.ToLower(id.SPKIFingerprint),
		PubKeyHex:       hex.EncodeToString(id.PublicKey),
		TimestampUnixMs: nowMs,
	}
	payload, err := card.signingPayload()
	if err != nil {
		return SignedNodeCard{}, err
	}
	sig := ed25519.Sign(id.PrivateKey, payload)
	card.SignatureHex = hex.EncodeToString(sig)
	return card, nil
}

// Verify checks both the Ed25519 signature AND that `PubKeyHex` hashes to `SPKI`.
func (c SignedNodeCard) Verify() error {
	if strings.TrimSpace(c.NodeID) == "" {
		return errors.New("loomwire: empty node_id in SignedNodeCard")
	}
	pubBytes, err := hex.DecodeString(strings.TrimSpace(c.PubKeyHex))
	if err != nil || len(pubBytes) != ed25519.PublicKeySize {
		return errors.New("loomwire: invalid ed25519 public key in SignedNodeCard")
	}
	derivedSPKI, err := SPKIFromEd25519PublicKey(ed25519.PublicKey(pubBytes))
	if err != nil {
		return err
	}
	wantSPKI := strings.ToLower(strings.TrimSpace(c.SPKI))
	if subtle.ConstantTimeCompare([]byte(derivedSPKI), []byte(wantSPKI)) != 1 {
		return fmt.Errorf("loomwire: SignedNodeCard SPKI %s does not match public key SPKI %s", wantSPKI, derivedSPKI)
	}
	sigBytes, err := hex.DecodeString(strings.TrimSpace(c.SignatureHex))
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return errors.New("loomwire: invalid signature encoding in SignedNodeCard")
	}
	payload, err := c.signingPayload()
	if err != nil {
		return err
	}
	if !ed25519.Verify(ed25519.PublicKey(pubBytes), payload, sigBytes) {
		return errors.New("loomwire: SignedNodeCard signature verification failed")
	}
	return nil
}

// IsFresh checks that `TimestampUnixMs` is neither expired beyond `maxAgeMs` nor skewed more than 30s into the future.
func (c SignedNodeCard) IsFresh(nowMs, maxAgeMs int64) bool {
	if c.TimestampUnixMs > nowMs+30_000 {
		return false
	}
	if maxAgeMs > 0 && nowMs-c.TimestampUnixMs > maxAgeMs {
		return false
	}
	return true
}

// TopologyNeighbor describes one direct verified physical link adjacent to an advertising node.
type TopologyNeighbor struct {
	NodeID          string `json:"nodeId"`
	SPKI            string `json:"spki"`
	Transport       string `json:"transport"` // "lan" | "p2p" | "direct"
	RTTMs           uint32 `json:"rttMs"`
	DirectionalOnly bool   `json:"directionalOnly,omitempty"`
}

// SignedTopologyAd is a link-state gossip packet signed by `OriginCard`'s Ed25519 key,
// carrying its direct online neighbors and self-signed `KnownCards` of reachable nodes.
type SignedTopologyAd struct {
	OriginCard      SignedNodeCard     `json:"origin"`
	Neighbors       []TopologyNeighbor `json:"neighbors"`
	KnownCards      []SignedNodeCard   `json:"knownCards,omitempty"`
	Seq             uint64             `json:"seq"`
	TimestampUnixMs int64              `json:"tsMs"`
	SignatureHex    string             `json:"sig"`
}

func (ad SignedTopologyAd) signingPayload() ([]byte, error) {
	type canonical struct {
		Domain     string             `json:"d"`
		Origin     SignedNodeCard     `json:"o"`
		Neighbors  []TopologyNeighbor `json:"n"`
		KnownCards []SignedNodeCard   `json:"kc,omitempty"`
		Seq        uint64             `json:"seq"`
		TS         int64              `json:"ts"`
	}
	return json.Marshal(canonical{
		Domain:     "vtl-loomnet-topoad-v2",
		Origin:     ad.OriginCard,
		Neighbors:  ad.Neighbors,
		KnownCards: ad.KnownCards,
		Seq:        ad.Seq,
		TS:         ad.TimestampUnixMs,
	})
}

// SignTopologyAd signs a link-state advertisement using `id.PrivateKey`.
func (id *Identity) SignTopologyAd(origin SignedNodeCard, neighbors []TopologyNeighbor, known []SignedNodeCard, seq uint64, nowMs int64) (SignedTopologyAd, error) {
	ad := SignedTopologyAd{
		OriginCard:      origin,
		Neighbors:       neighbors,
		KnownCards:      known,
		Seq:             seq,
		TimestampUnixMs: nowMs,
	}
	payload, err := ad.signingPayload()
	if err != nil {
		return SignedTopologyAd{}, err
	}
	ad.SignatureHex = hex.EncodeToString(ed25519.Sign(id.PrivateKey, payload))
	return ad, nil
}

// Verify checks `OriginCard`, every included `KnownCard`, and the outer topology signature.
func (ad SignedTopologyAd) Verify() error {
	if err := ad.OriginCard.Verify(); err != nil {
		return fmt.Errorf("origin card invalid: %w", err)
	}
	pubBytes, _ := hex.DecodeString(strings.TrimSpace(ad.OriginCard.PubKeyHex))
	sigBytes, err := hex.DecodeString(strings.TrimSpace(ad.SignatureHex))
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return errors.New("loomwire: invalid topology ad signature")
	}
	payload, err := ad.signingPayload()
	if err != nil {
		return err
	}
	if !ed25519.Verify(ed25519.PublicKey(pubBytes), payload, sigBytes) {
		return errors.New("loomwire: SignedTopologyAd signature verification failed")
	}
	for _, kc := range ad.KnownCards {
		if err := kc.Verify(); err != nil {
			return fmt.Errorf("known card %s invalid: %w", kc.NodeID, err)
		}
	}
	return nil
}
