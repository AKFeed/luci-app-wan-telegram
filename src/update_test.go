package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		a, b  string
		newer bool
	}{
		{"2.0.0-r10", "2.0.0-r2", true}, {"2.0.0-r1", "1.9.9-r9", true}, {"1.2.1-r1", "1.2.1-r1", false}, {"2.0.0-r1", "2.1.0-r1", false}, {"2.0.0-r2/..", "1.0.0-r1", false},
	} {
		if newer(c.a, c.b) != c.newer {
			t.Fatal(c)
		}
	}
}
func TestRelease(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a := asset{1024, 4096, strings.Repeat("0", 64)}
	m := release{Repo: repository, Arch: arch, Version: version, Packages: map[string]asset{corePackage: a, vpnPackage: a}}
	raw, _ := json.Marshal(m)
	sig := ed25519.Sign(key, raw)
	if _, ok := authenticate(raw, sig, pub); !ok {
		t.Fatal("valid release")
	}
	if _, ok := authenticate(append(raw, 32), sig, pub); ok {
		t.Fatal("modified manifest")
	}
	sig[0] ^= 1
	if _, ok := authenticate(raw, sig, pub); ok {
		t.Fatal("modified signature")
	}
	m.Arch = "different"
	raw, _ = json.Marshal(m)
	if _, ok := authenticate(raw, ed25519.Sign(key, raw), pub); ok {
		t.Fatal("wrong arch")
	}
	f := t.TempDir() + "/test.ipk"
	a.Size = 3
	a.Hash = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	os.WriteFile(f, []byte("abc"), 0600)
	if !sameFile(f, a) {
		t.Fatal("package")
	}
	os.WriteFile(f, []byte("abd"), 0600)
	if sameFile(f, a) {
		t.Fatal("modified package")
	}
}
func TestLanguageChoices(t *testing.T) {
	for _, lang := range []string{"ru", "en"} {
		if !knownLanguage(lang) {
			t.Fatal(lang)
		}
	}
	for _, lang := range []string{"", "RU", "en-US", "en\nru", "de"} {
		if knownLanguage(lang) {
			t.Fatal(lang)
		}
	}
}
