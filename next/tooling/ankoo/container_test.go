package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
)

func sampleFiles() map[string][]byte {
	return map[string][]byte{
		"code.wasm":      []byte("\x00asm\x01\x00\x00\x00"),
		"assets/app.txt": []byte("hello world"),
	}
}

func TestBuildAndParseRoundTrip(t *testing.T) {
	data, err := BuildPackage(validManifest(), sampleFiles(), nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	pkg, err := ParsePackage(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if pkg.Manifest.ID != "official.shell.base" {
		t.Fatalf("unexpected id %q", pkg.Manifest.ID)
	}
	if pkg.Signed() {
		t.Fatal("an unsigned build must not report a signature")
	}
	if !bytes.Equal(pkg.Files["assets/app.txt"], []byte("hello world")) {
		t.Fatalf("payload file did not survive the round trip: %q", pkg.Files["assets/app.txt"])
	}
	if _, ok := pkg.Files[manifestFileName]; ok {
		t.Fatal("manifest.json must not be duplicated into the payload")
	}
}

func TestSignatureCoversTheContents(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	data, err := BuildPackage(validManifest(), sampleFiles(), privateKey)
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	pkg, err := ParsePackage(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := pkg.VerifySignature(publicKey); err != nil {
		t.Fatalf("expected a valid signature, got %v", err)
	}

	// Same length, different content: the archive still parses, so only the
	// signature can catch this.
	tampered := bytes.Replace(data, []byte("hello world"), []byte("hello WORLD"), 1)
	pkg, err = ParsePackage(tampered)
	if err != nil {
		t.Fatalf("tampered package should still parse: %v", err)
	}
	if err := pkg.VerifySignature(publicKey); err == nil {
		t.Fatal("expected the tampered package to fail verification")
	}
}

func TestUnsignedPackageCannotVerify(t *testing.T) {
	publicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	data, err := BuildPackage(validManifest(), sampleFiles(), nil)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := ParsePackage(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := pkg.VerifySignature(publicKey); err == nil {
		t.Fatal("expected verification of an unsigned package to fail")
	}
}

func TestParseRejectsForeignFiles(t *testing.T) {
	if _, err := ParsePackage([]byte("PK\x03\x04 definitely a zip")); err == nil {
		t.Fatal("expected a non-.ankoo file to be rejected")
	} else if !strings.Contains(err.Error(), "not an .ankoo package") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBuildRequiresTheDeclaredEntry(t *testing.T) {
	files := map[string][]byte{"assets/app.txt": []byte("hello")}
	if _, err := BuildPackage(validManifest(), files, nil); err == nil {
		t.Fatal("expected a missing entry to be rejected")
	} else if !strings.Contains(err.Error(), "entry") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBuildRejectsUnsafePaths(t *testing.T) {
	files := map[string][]byte{"code.wasm": []byte("\x00asm\x01\x00\x00\x00"), "../escape": []byte("x")}
	if _, err := BuildPackage(validManifest(), files, nil); err == nil {
		t.Fatal("expected a path traversal entry to be rejected")
	}
}
