package main

import (
	"archive/tar"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// .ankoo container layout (format version 1, all integers little endian):
//
//	magic     8 bytes  "ANKOOPKG"
//	version   2 bytes  format version
//	manifest  4 + N    UTF-8 JSON manifest
//	payload   4 + M    tar archive holding entry code and assets
//	signature 4 + S    Ed25519 signature over the manifest+payload digest
//
// A module is exactly one file. Nothing is read from a sibling directory, so a
// shipped client can mount a module that arrived minutes ago over the network.
const (
	formatMagic      = "ANKOOPKG"
	formatVersion    = 1
	maxManifestBytes = 1 << 20
	maxPayloadBytes  = 256 << 20
	maxSignatureLen  = 1 << 10
)

// Package is one parsed .ankoo file.
type Package struct {
	Manifest    *Manifest
	ManifestRaw []byte
	PayloadRaw  []byte
	Files       map[string][]byte
	Signature   []byte
	Digest      [32]byte
}

// Signed reports whether the package carries a signature at all. A signature
// proves authorship, not trust: the loader still has to decide whether the
// signing key belongs to the official publisher or a third party.
func (p *Package) Signed() bool { return len(p.Signature) > 0 }

var errUnsigned = errors.New("package is not signed")

func digestOf(manifestRaw, payloadRaw []byte) [32]byte {
	hash := sha256.New()
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(len(manifestRaw)))
	hash.Write(size[:])
	hash.Write(manifestRaw)
	binary.LittleEndian.PutUint32(size[:], uint32(len(payloadRaw)))
	hash.Write(size[:])
	hash.Write(payloadRaw)
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	return digest
}

// BuildPackage assembles a .ankoo file. Passing a nil key produces an unsigned
// package, which is only meant for local development.
func BuildPackage(manifest *Manifest, files map[string][]byte, key ed25519.PrivateKey) ([]byte, error) {
	if issues := manifest.Validate(); len(issues) > 0 {
		return nil, fmt.Errorf("manifest is invalid:\n  %s", strings.Join(issues, "\n  "))
	}
	manifestRaw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	payloadRaw, err := writePayload(manifest, files)
	if err != nil {
		return nil, err
	}
	digest := digestOf(manifestRaw, payloadRaw)

	var signature []byte
	if key != nil {
		signature = ed25519.Sign(key, digest[:])
	}

	var buffer bytes.Buffer
	buffer.WriteString(formatMagic)
	writeUint16(&buffer, formatVersion)
	writeUint32(&buffer, uint32(len(manifestRaw)))
	buffer.Write(manifestRaw)
	writeUint32(&buffer, uint32(len(payloadRaw)))
	buffer.Write(payloadRaw)
	writeUint32(&buffer, uint32(len(signature)))
	buffer.Write(signature)
	return buffer.Bytes(), nil
}

// ParsePackage reads a .ankoo file without trusting any of its lengths.
func ParsePackage(data []byte) (*Package, error) {
	reader := bytes.NewReader(data)

	magic := make([]byte, len(formatMagic))
	if _, err := io.ReadFull(reader, magic); err != nil {
		return nil, fmt.Errorf("read magic: %w", err)
	}
	if string(magic) != formatMagic {
		return nil, fmt.Errorf("not an .ankoo package: expected %q", formatMagic)
	}

	version, err := readUint16(reader)
	if err != nil {
		return nil, fmt.Errorf("read format version: %w", err)
	}
	if version != formatVersion {
		return nil, fmt.Errorf("unsupported format version %d, this client reads %d", version, formatVersion)
	}

	manifestRaw, err := readSection(reader, maxManifestBytes, "manifest")
	if err != nil {
		return nil, err
	}
	payloadRaw, err := readSection(reader, maxPayloadBytes, "payload")
	if err != nil {
		return nil, err
	}
	signature, err := readSection(reader, maxSignatureLen, "signature")
	if err != nil {
		return nil, err
	}
	if reader.Len() != 0 {
		return nil, fmt.Errorf("%d unexpected trailing bytes", reader.Len())
	}

	var manifest Manifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		return nil, fmt.Errorf("manifest is not valid JSON: %w", err)
	}
	if issues := manifest.Validate(); len(issues) > 0 {
		return nil, fmt.Errorf("manifest is invalid:\n  %s", strings.Join(issues, "\n  "))
	}

	files, err := readPayload(payloadRaw)
	if err != nil {
		return nil, err
	}
	if manifest.Entry != "" {
		if _, ok := files[manifest.Entry]; !ok {
			return nil, fmt.Errorf("manifest entry %q is missing from the payload", manifest.Entry)
		}
	}

	return &Package{
		Manifest:    &manifest,
		ManifestRaw: manifestRaw,
		PayloadRaw:  payloadRaw,
		Files:       files,
		Signature:   signature,
		Digest:      digestOf(manifestRaw, payloadRaw),
	}, nil
}

// VerifySignature checks the package against a publisher key. It answers
// "who wrote this", never "is this safe to run".
func (p *Package) VerifySignature(publicKey ed25519.PublicKey) error {
	if !p.Signed() {
		return errUnsigned
	}
	if len(publicKey) != ed25519.PublicKeySize {
		return fmt.Errorf("public key must be %d bytes", ed25519.PublicKeySize)
	}
	if !ed25519.Verify(publicKey, p.Digest[:], p.Signature) {
		return errors.New("signature does not match the package contents")
	}
	return nil
}

func writePayload(manifest *Manifest, files map[string][]byte) ([]byte, error) {
	names := make([]string, 0, len(files))
	for name := range files {
		if err := validateRelativePath(name); err != nil {
			return nil, fmt.Errorf("payload file: %w", err)
		}
		names = append(names, name)
	}
	sort.Strings(names)

	var buffer bytes.Buffer
	writer := tar.NewWriter(&buffer)
	for _, name := range names {
		content := files[name]
		header := &tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(content)),
			Typeflag: tar.TypeReg,
		}
		if err := writer.WriteHeader(header); err != nil {
			return nil, err
		}
		if _, err := writer.Write(content); err != nil {
			return nil, err
		}
	}
	if manifest.Entry != "" {
		if _, ok := files[manifest.Entry]; !ok {
			return nil, fmt.Errorf("payload is missing the declared entry %q", manifest.Entry)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func readPayload(data []byte) (map[string][]byte, error) {
	files := map[string][]byte{}
	reader := tar.NewReader(bytes.NewReader(data))
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("payload is not a valid archive: %w", err)
		}
		if header.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("payload entry %q is not a regular file", header.Name)
		}
		if err := validateRelativePath(header.Name); err != nil {
			return nil, fmt.Errorf("payload entry: %w", err)
		}
		if _, ok := files[header.Name]; ok {
			return nil, fmt.Errorf("payload entry %q appears twice", header.Name)
		}
		content, err := io.ReadAll(io.LimitReader(reader, maxPayloadBytes))
		if err != nil {
			return nil, err
		}
		files[header.Name] = content
	}
	return files, nil
}

func readSection(reader *bytes.Reader, limit uint32, label string) ([]byte, error) {
	length, err := readUint32(reader)
	if err != nil {
		return nil, fmt.Errorf("read %s length: %w", label, err)
	}
	if length > limit {
		return nil, fmt.Errorf("%s is %d bytes, the limit is %d", label, length, limit)
	}
	if int(length) > reader.Len() {
		return nil, fmt.Errorf("%s claims %d bytes but only %d remain", label, length, reader.Len())
	}
	section := make([]byte, length)
	if _, err := io.ReadFull(reader, section); err != nil {
		return nil, fmt.Errorf("read %s: %w", label, err)
	}
	return section, nil
}

func writeUint16(writer io.Writer, value uint16) {
	var buffer [2]byte
	binary.LittleEndian.PutUint16(buffer[:], value)
	writer.Write(buffer[:])
}

func writeUint32(writer io.Writer, value uint32) {
	var buffer [4]byte
	binary.LittleEndian.PutUint32(buffer[:], value)
	writer.Write(buffer[:])
}

func readUint16(reader io.Reader) (uint16, error) {
	var buffer [2]byte
	if _, err := io.ReadFull(reader, buffer[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(buffer[:]), nil
}

func readUint32(reader io.Reader) (uint32, error) {
	var buffer [4]byte
	if _, err := io.ReadFull(reader, buffer[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(buffer[:]), nil
}

// LoadPrivateKey reads an Ed25519 private key from a PKCS#8 PEM file.
func LoadPrivateKey(path string) (ed25519.PrivateKey, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("%s is not a PEM file", path)
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	privateKey, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%s does not hold an Ed25519 private key", path)
	}
	return privateKey, nil
}

// LoadPublicKey reads an Ed25519 public key from a PKIX PEM file.
func LoadPublicKey(path string) (ed25519.PublicKey, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("%s is not a PEM file", path)
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	publicKey, ok := key.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("%s does not hold an Ed25519 public key", path)
	}
	return publicKey, nil
}
