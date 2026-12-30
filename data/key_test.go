/*
Copyright 2025, 2026 Dima Krasner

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

package data

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rsa"
	"testing"

	"github.com/cloudflare/circl/sign/slhdsa"
)

// https://codeberg.org/fediverse/fep/src/commit/480415584237eb19cb7373b6a25faa6fa6e3a200/fep/521b/fep-521b.md
func Test_FEP521b(t *testing.T) {
	a, err := DecodePublicKey("u7QGwDY2Tjn93PVFWWq02piP1NE9_XRlg-c8-jhJiDqKBDw")
	if err != nil {
		t.Fatalf("Failed to decode base64-encoded key: %v", err)
	}

	b, err := DecodePublicKey("z6MkrJVnaZkeFzdQyMZu1cgjg7k1pZZ6pvBQ7XJPt4swbTQ2")
	if err != nil {
		t.Fatalf("Failed to decode base58-encoded key: %v", err)
	}

	if !bytes.Equal(a.(ed25519.PublicKey), b.(ed25519.PublicKey)) {
		t.Fatal("Keys are different")
	}
}

func Test_MLDSA44(t *testing.T) {
	priv, err := mldsa.GenerateKey(mldsa.MLDSA44())
	if err != nil {
		t.Fatalf("Failed to generate: %v", err)
	}

	decodedPriv, err := DecodePrivateKey(EncodeMLDSA44PrivateKey(priv))
	if err != nil {
		t.Fatalf("Failed to decode private key: %v", err)
	}
	if !decodedPriv.(*mldsa.PrivateKey).Equal(priv) {
		t.Fatal("Private keys are different")
	}

	pub := priv.PublicKey()

	decodedPub, err := DecodePublicKey(EncodeMLDSA44PublicKey(pub))
	if err != nil {
		t.Fatalf("Failed to decode public key: %v", err)
	}
	if !decodedPub.(*mldsa.PublicKey).Equal(pub) {
		t.Fatal("Keys are different")
	}
}

func Test_RSA(t *testing.T) {
	priv, err := rsa.GenerateKey(nil, 3072)
	if err != nil {
		t.Fatalf("Failed to generate: %v", err)
	}

	decodedPub, err := DecodePublicKey(EncodeRSAPublicKey(&priv.PublicKey))
	if err != nil {
		t.Fatalf("Failed to decode public key: %v", err)
	}
	if !decodedPub.(*rsa.PublicKey).Equal(&priv.PublicKey) {
		t.Fatal("Keys are different")
	}
}

func Test_SLHDSA128s(t *testing.T) {
	pub, priv, err := slhdsa.GenerateKey(nil, slhdsa.SHA2_128s)
	if err != nil {
		t.Fatalf("Failed to generate: %v", err)
	}

	decodedPriv, err := DecodePrivateKey(EncodeSLHDSAPrivateKey(priv))
	if err != nil {
		t.Fatalf("Failed to decode private key: %v", err)
	}
	if !decodedPriv.(slhdsa.PrivateKey).Equal(priv) {
		t.Fatal("Private keys are different")
	}

	decodedPub, err := DecodePublicKey(EncodeSLHDSAPublicKey(pub))
	if err != nil {
		t.Fatalf("Failed to decode public key: %v", err)
	}
	if !decodedPub.(slhdsa.PublicKey).Equal(pub) {
		t.Fatal("Keys are different")
	}
}
