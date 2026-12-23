// Command vtlx-pack packages, Ed25519-signs, and verifies Vantaloom `.vtlx` archives
// using pure Go stdlib so standalone GPL-3.0 plugin repositories can build release
// artifacts and generate `Vantaloom-plugins` catalog metadata without monorepo dependencies.
package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	signatureDomainPrefix   = "vantaloom-vtlx-v3:"
	certificateDomainPrefix = "vantaloom-vtlx-key-v1:" // plugins/plugin-market/vtlx CertifiedKey
)

type signatureEnvelope struct {
	Algorithm        string `json:"algorithm"`
	ContentSHA256    string `json:"contentSha256"`
	Ed25519Signature string `json:"ed25519Signature"`
	SignerPublicKey  string `json:"signerPublicKey"`
	Certificate      string `json:"certificate,omitempty"`
}

type minManifest struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

type entryHash struct {
	name   string
	sha256 string
}

type packReport struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Version          string `json:"version"`
	Output           string `json:"output"`
	SizeKB           uint64 `json:"sizeKb"`
	SHA256           string `json:"sha256"`
	ContentSHA256    string `json:"contentSha256"`
	Ed25519Signature string `json:"ed25519Signature,omitempty"`
	SignerPublicKey  string `json:"signerPublicKey,omitempty"`
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "keygen":
		err = runKeygen(os.Args[2:])
	case "issue":
		err = runIssue(os.Args[2:])
	case "pack":
		err = runPack(os.Args[2:])
	case "verify":
		err = runVerify(os.Args[2:])
	case "trusted":
		err = runTrusted(os.Args[2:])
	case "extract":
		err = runExtract(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "vtlx-pack error: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage: vtlx-pack <keygen|issue|pack|verify|trusted|extract> [flags]")
}

// runKeygen makes a key: a developer's own, or the root key whose public half is built into Vantaloom. It prints the
// public key; the private one only goes to the file.
func runKeygen(args []string) error {
	fs := flag.NewFlagSet("keygen", flag.ContinueOnError)
	out := fs.String("out-priv", "", "new file for the private key")
	if err := fs.Parse(args); err != nil {
		return err
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // never over an existing key
	if err != nil {
		return err
	}
	_, err = f.WriteString(base64.StdEncoding.EncodeToString(priv) + "\n")
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	fmt.Println(base64.StdEncoding.EncodeToString(pub))
	return nil
}

// runIssue makes a key for one package id and has the root key vouch for it. The output holds the private key: it is
// for plugin-release.py, which hands it to the repository's secrets.
func runIssue(args []string) error {
	fs := flag.NewFlagSet("issue", flag.ContinueOnError)
	rootArg := fs.String("root", "", "root private key (base64 or file path)")
	id := fs.String("id", "", "package id")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root, err := loadKeyBytes(*rootArg, ed25519.PrivateKeySize)
	if err != nil {
		return err
	}
	if root == nil || *id == "" {
		return errors.New("-root and -id are required")
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	return json.NewEncoder(os.Stdout).Encode(map[string]string{
		"privateKey":  base64.StdEncoding.EncodeToString(priv),
		"publicKey":   pubB64,
		"certificate": base64.StdEncoding.EncodeToString(ed25519.Sign(root, []byte(certificateDomainPrefix+*id+":"+pubB64))),
	})
}

func loadKeyBytes(val string, expectedLen int) ([]byte, error) {
	v := strings.TrimSpace(val)
	if v == "" {
		return nil, nil
	}
	if st, err := os.Stat(v); err == nil && !st.IsDir() {
		raw, rErr := os.ReadFile(v)
		if rErr != nil {
			return nil, rErr
		}
		v = strings.TrimSpace(string(raw))
	}
	b, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		return nil, fmt.Errorf("invalid base64 key: %w", err)
	}
	if len(b) != expectedLen {
		return nil, fmt.Errorf("unexpected key byte length %d (want %d)", len(b), expectedLen)
	}
	return b, nil
}

func canonicalHash(hashes []entryHash) string {
	cp := append([]entryHash(nil), hashes...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].name < cp[j].name })
	h := sha256.New()
	for _, item := range cp {
		_, _ = io.WriteString(h, item.name)
		_, _ = h.Write([]byte{0})
		_, _ = io.WriteString(h, item.sha256)
		_, _ = h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func fileSHA256(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), st.Size(), nil
}

func runPack(args []string) error {
	fs := flag.NewFlagSet("pack", flag.ContinueOnError)
	src := fs.String("src", ".", "plugin directory containing plugin.json")
	out := fs.String("out", "", "destination .vtlx path")
	privArg := fs.String("priv", os.Getenv("VTLX_SIGNING_PRIVATE_KEY"), "Ed25519 private key (base64 or file path)")
	certificate := fs.String("certificate", "", "root key's certificate for this key")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*out) == "" {
		return errors.New("-out is required")
	}
	rawManifest, err := os.ReadFile(filepath.Join(*src, "plugin.json"))
	if err != nil {
		return fmt.Errorf("missing root plugin.json: %w", err)
	}
	var m minManifest
	if err := json.Unmarshal(rawManifest, &m); err != nil || strings.TrimSpace(m.ID) == "" {
		return errors.New("invalid plugin.json: id is required")
	}
	privBytes, err := loadKeyBytes(*privArg, ed25519.PrivateKeySize)
	if err != nil {
		return err
	}

	type item struct {
		rel  string
		abs  string
		mode os.FileMode
	}
	var files []item
	var hashes []entryHash
	err = filepath.WalkDir(*src, func(p string, d os.DirEntry, wErr error) error {
		if wErr != nil {
			return wErr
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rErr := filepath.Rel(*src, p)
		if rErr != nil {
			return rErr
		}
		norm := path.Clean(filepath.ToSlash(rel))
		if norm == "SIGNATURE.json" || strings.HasPrefix(norm, "../") || strings.Contains(norm, ".old.") {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil {
			return iErr
		}
		sum, _, hErr := fileSHA256(p)
		if hErr != nil {
			return hErr
		}
		files = append(files, item{rel: norm, abs: p, mode: info.Mode()})
		hashes = append(hashes, entryHash{name: norm, sha256: sum})
		return nil
	})
	if err != nil {
		return err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })

	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	tmp := *out + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	fixedTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, it := range files {
		hdr := &zip.FileHeader{Name: it.rel, Method: zip.Deflate, Modified: fixedTime}
		if strings.HasPrefix(it.rel, "bin/") {
			hdr.SetMode(0o755)
		} else {
			hdr.SetMode(it.mode)
		}
		w, cErr := zw.CreateHeader(hdr)
		if cErr != nil {
			_ = zw.Close()
			_ = f.Close()
			return cErr
		}
		in, oErr := os.Open(it.abs)
		if oErr != nil {
			_ = zw.Close()
			_ = f.Close()
			return oErr
		}
		_, cpErr := io.Copy(w, in)
		_ = in.Close()
		if cpErr != nil {
			_ = zw.Close()
			_ = f.Close()
			return cpErr
		}
	}

	contentHash := canonicalHash(hashes)
	var sigB64, pubB64 string
	if len(privBytes) == ed25519.PrivateKeySize {
		priv := ed25519.PrivateKey(privBytes)
		pub := priv.Public().(ed25519.PublicKey)
		sig := ed25519.Sign(priv, []byte(signatureDomainPrefix+contentHash))
		sigB64 = base64.StdEncoding.EncodeToString(sig)
		pubB64 = base64.StdEncoding.EncodeToString(pub)
		envBytes, _ := json.MarshalIndent(signatureEnvelope{
			Algorithm:        "ed25519",
			ContentSHA256:    contentHash,
			Ed25519Signature: sigB64,
			SignerPublicKey:  pubB64,
			Certificate:      *certificate,
		}, "", "  ")
		hdr := &zip.FileHeader{Name: "SIGNATURE.json", Method: zip.Deflate, Modified: fixedTime}
		hdr.SetMode(0o644)
		w, _ := zw.CreateHeader(hdr)
		_, _ = w.Write(envBytes)
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, *out); err != nil {
		return err
	}
	fileSum, sz, err := fileSHA256(*out)
	if err != nil {
		return err
	}
	rep, _ := json.MarshalIndent(packReport{
		ID:               m.ID,
		Name:             m.Name,
		Version:          m.Version,
		Output:           *out,
		SizeKB:           uint64((sz + 1023) / 1024),
		SHA256:           fileSum,
		ContentSHA256:    contentHash,
		Ed25519Signature: sigB64,
		SignerPublicKey:  pubB64,
	}, "", "  ")
	fmt.Println(string(rep))
	return nil
}

// runExtract takes one file out of a package, e.g. the program a development kernel runs.
func runExtract(args []string) error {
	fs := flag.NewFlagSet("extract", flag.ContinueOnError)
	file := fs.String("file", "", ".vtlx archive path")
	entry := fs.String("entry", "", "file inside the archive")
	out := fs.String("out", "", "where to put it")
	if err := fs.Parse(args); err != nil {
		return err
	}
	zr, err := zip.OpenReader(*file)
	if err != nil {
		return err
	}
	defer zr.Close()
	in, err := zr.Open(*entry)
	if err != nil {
		return err
	}
	defer in.Close()
	data, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(*out+".part", data, 0o755); err != nil {
		return err
	}
	return os.Rename(*out+".part", *out)
}

// trusted says whether Vantaloom takes this key for the packages with this id. The rules are those of the plugin market
// (plugins/plugin-market/vtlx keysFor). No key: whether there is one that needs no certificate.
func trusted(keysFile, id, publicKey, certificate string) error {
	raw, err := os.ReadFile(keysFile)
	if err != nil {
		return err
	}
	var keys struct {
		Roots, Revoked []string
		Pinned         map[string]string
	}
	if err := json.Unmarshal(raw, &keys); err != nil {
		return fmt.Errorf("%s: %w", keysFile, err)
	}
	pinned := keys.Pinned[id]
	if publicKey == "" {
		publicKey = pinned
	}
	switch {
	case publicKey == "":
		return fmt.Errorf("%s has no signing key yet", id)
	case slices.Contains(keys.Revoked, publicKey):
		return fmt.Errorf("the signing key of %s is revoked", id)
	case publicKey == pinned:
		return nil
	}
	signature, err := base64.StdEncoding.DecodeString(certificate)
	if err != nil {
		return fmt.Errorf("the certificate of %s: %w", id, err)
	}
	for _, encoded := range keys.Roots {
		root, err := loadKeyBytes(encoded, ed25519.PublicKeySize)
		if err != nil {
			return err
		}
		if !slices.Contains(keys.Revoked, encoded) && ed25519.Verify(root, []byte(certificateDomainPrefix+id+":"+publicKey), signature) {
			return nil
		}
	}
	return fmt.Errorf("Vantaloom does not know the signing key of %s: no root key vouches for it", id)
}

// runTrusted checks a repository's signing.json before a release is made with it.
func runTrusted(args []string) error {
	fs := flag.NewFlagSet("trusted", flag.ContinueOnError)
	keys := fs.String("keys", "", "official_keys.json")
	id := fs.String("id", "", "package id")
	pub := fs.String("pub", "", "public key; none for a key that needs no certificate")
	certificate := fs.String("certificate", "", "certificate of the key")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return trusted(*keys, *id, *pub, *certificate)
}

func runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	file := fs.String("file", "", ".vtlx archive path")
	pubArg := fs.String("pub", "", "optional trusted Ed25519 public key (base64 or file)")
	keysArg := fs.String("keys", "", "optional official_keys.json: the package must be one Vantaloom takes as its own")
	if err := fs.Parse(args); err != nil {
		return err
	}
	zr, err := zip.OpenReader(*file)
	if err != nil {
		return err
	}
	defer zr.Close()
	var hashes []entryHash
	var env *signatureEnvelope
	var manifest *minManifest
	for _, zf := range zr.File {
		rc, oErr := zf.Open()
		if oErr != nil {
			return oErr
		}
		data, rErr := io.ReadAll(rc)
		_ = rc.Close()
		if rErr != nil {
			return rErr
		}
		if zf.Name == "SIGNATURE.json" {
			var parsed signatureEnvelope
			if err := json.Unmarshal(data, &parsed); err != nil {
				return err
			}
			env = &parsed
			continue
		}
		if zf.Name == "plugin.json" {
			if err := json.Unmarshal(data, &manifest); err != nil {
				return fmt.Errorf("plugin.json: %w", err)
			}
		}
		sum := sha256.Sum256(data)
		hashes = append(hashes, entryHash{name: zf.Name, sha256: hex.EncodeToString(sum[:])})
	}
	if manifest == nil {
		return errors.New("missing plugin.json")
	}
	contentHash := canonicalHash(hashes)
	if *pubArg != "" || *keysArg != "" {
		if env == nil {
			return errors.New("missing SIGNATURE.json")
		}
		if *keysArg != "" {
			if err := trusted(*keysArg, manifest.ID, env.SignerPublicKey, env.Certificate); err != nil {
				return err
			}
		}
		if *pubArg == "" {
			*pubArg = env.SignerPublicKey
		}
		pubBytes, kErr := loadKeyBytes(*pubArg, ed25519.PublicKeySize)
		if kErr != nil {
			return kErr
		}
		sigBytes, sErr := base64.StdEncoding.DecodeString(env.Ed25519Signature)
		if sErr != nil || env.ContentSHA256 != contentHash || !ed25519.Verify(pubBytes, []byte(signatureDomainPrefix+contentHash), sigBytes) {
			return errors.New("Ed25519 signature verification failed")
		}
	}
	fmt.Printf("OK contentSha256=%s\n", contentHash)
	return nil
}
