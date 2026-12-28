/*
Copyright 2023 - 2026 Dima Krasner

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
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/btcsuite/btcutil/base58"
	"github.com/cloudflare/circl/sign/slhdsa"
)

type PrivateKey interface {
	crypto.PrivateKey

	Public() crypto.PublicKey
}

const (
	minRSAKeyBits = 2048
	maxRSAKeyBits = 8192
)

// EncodeRSAPublicKey encodes an RSA public key.
func EncodeRSAPublicKey(key *rsa.PublicKey) string {
	buf, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		panic(err)
	}

	return "z" + base58.Encode(append([]byte{0x85, 0x24}, buf...))
}

// EncodeEd25519PrivateKey encodes an Ed25519 private key.
func EncodeEd25519PrivateKey(key ed25519.PrivateKey) string {
	return "z" + base58.Encode(append([]byte{0x80, 0x26}, key.Seed()...))
}

// EncodeEd25519PublicKey encodes an Ed25519 public key.
func EncodeEd25519PublicKey(key ed25519.PublicKey) string {
	return "z" + base58.Encode(append([]byte{0xed, 0x01}, key...))
}

// EncodeMLDSA44PrivateKey encodes a ML-DSA-44 private key.
func EncodeMLDSA44PrivateKey(key *mldsa.PrivateKey) string {
	return "u" + base64.RawURLEncoding.EncodeToString(append([]byte{0x9a, 0x26}, key.Bytes()...))
}

// EncodeMLDSA44PublicKey encodes a ML-DSA-44 public key.
func EncodeMLDSA44PublicKey(key *mldsa.PublicKey) string {
	return "u" + base64.RawURLEncoding.EncodeToString(append([]byte{0x90, 0x24}, key.Bytes()...))
}

// EncodeSLHDSAPrivateKey encodes a SLH-DSA-SHA2-128s private key.
func EncodeSLHDSAPrivateKey(key slhdsa.PrivateKey) string {
	b, err := key.MarshalBinary()
	if err != nil {
		panic(err)
	}

	return "u" + base64.RawURLEncoding.EncodeToString(append([]byte{0x9d, 0x26}, b...))
}

// EncodeSLHDSAPublicKey encodes a SLH-DSA-SHA2-128s public key.
func EncodeSLHDSAPublicKey(key slhdsa.PublicKey) string {
	b, err := key.MarshalBinary()
	if err != nil {
		panic(err)
	}

	return "u" + base64.RawURLEncoding.EncodeToString(append([]byte{0xa0, 0x24}, b...))
}

// DecodePrivateKey decodes a private key encoded by [EncodeEd25519PrivateKey], [EncodeMLDSA44PrivateKey] or [EncodeSLHDSAPrivateKey].
func DecodePrivateKey(key string) (PrivateKey, error) {
	if len(key) == 0 {
		return nil, errors.New("empty key")
	}

	var rawKey []byte
	switch key[0] {
	case 'u':
		var err error
		rawKey, err = base64.RawURLEncoding.DecodeString(key[1:])
		if err != nil {
			return nil, fmt.Errorf("failed to decode key: %w", err)
		}

	case 'z':
		rawKey = base58.Decode(key[1:])

	default:
		return nil, fmt.Errorf("invalid prefix: %c", key[0])
	}

	if len(rawKey) == 2+slhdsa.SHA2_128s.Scheme().PrivateKeySize() && rawKey[0] == 0x9d && rawKey[1] == 0x26 {
		priv := slhdsa.PrivateKey{ID: slhdsa.SHA2_128s}
		if err := priv.UnmarshalBinary(rawKey[2:]); err != nil {
			return nil, err
		}

		return priv, nil
	} else if len(rawKey) == 2+mldsa.PrivateKeySize && rawKey[0] == 0x9a && rawKey[1] == 0x26 {
		return mldsa.NewPrivateKey(mldsa.MLDSA44(), rawKey[2:])
	} else if len(rawKey) == 2+ed25519.SeedSize && rawKey[0] == 0x80 && rawKey[1] == 0x26 {
		return ed25519.NewKeyFromSeed(rawKey[2:]), nil
	} else if len(rawKey) >= 2 {
		return nil, fmt.Errorf("invalid key prefix: %02x%02x", rawKey[0], rawKey[1])
	} else {
		return nil, fmt.Errorf("invalid key length: %d", len(rawKey))
	}
}

// DecodePublicKey decodes a public key encoded by [EncodeRSAPublicKey], [EncodeEd25519PublicKey], [EncodeMLDSA44PublicKey] or [EncodeSLHDSAPublicKey].
func DecodePublicKey(key string) (crypto.PublicKey, error) {
	if len(key) == 0 {
		return nil, errors.New("key is empty")
	}

	var rawKey []byte
	switch key[0] {
	case 'z':
		rawKey = base58.Decode(key[1:])

	case 'u':
		var err error
		rawKey, err = base64.RawURLEncoding.DecodeString(key[1:])
		if err != nil {
			return nil, fmt.Errorf("failed to decode key: %w", err)
		}

	default:
		return nil, fmt.Errorf("invalid prefix: %c", key[0])
	}

	if len(rawKey) == 2+ed25519.PublicKeySize && rawKey[0] == 0xed && rawKey[1] == 0x01 {
		return ed25519.PublicKey(rawKey[2:]), nil
	} else if len(rawKey) == 2+mldsa.MLDSA44PublicKeySize && rawKey[0] == 0x90 && rawKey[1] == 0x24 {
		return mldsa.NewPublicKey(mldsa.MLDSA44(), rawKey[2:])
	} else if len(rawKey) >= 2 && rawKey[0] == 0x85 && rawKey[1] == 0x24 {
		key, err := x509.ParsePKIXPublicKey(rawKey[2:])
		if err != nil {
			key, err = x509.ParsePKCS1PublicKey(rawKey[2:])
		}
		if err != nil {
			return nil, err
		}

		rsaKey, ok := key.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("unexpected key type: %T", key)
		}

		if bits := rsaKey.N.BitLen(); bits < minRSAKeyBits || bits > maxRSAKeyBits {
			return nil, fmt.Errorf("unexpected key size: %d", bits)
		}

		return key, nil
	} else if len(rawKey) == 2+slhdsa.SHA2_128s.Scheme().PublicKeySize() && rawKey[0] == 0xa0 && rawKey[1] == 0x24 {
		pub := slhdsa.PublicKey{ID: slhdsa.SHA2_128s}
		if err := pub.UnmarshalBinary(rawKey[2:]); err != nil {
			return nil, err
		}

		return pub, nil
	} else if len(rawKey) >= 2 {
		return nil, fmt.Errorf("invalid prefix: %02x%02x", rawKey[0], rawKey[1])
	} else {
		return nil, fmt.Errorf("invalid key length: %d", len(rawKey))
	}
}
