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

// Package proof creates and verifies integrity proofs.
//
// See https://codeberg.org/fediverse/fep/src/branch/main/fep/8b32/fep-8b32.md for more details.
//
// In addition to eddsa-jcs-2022, this package supports mldsa44-jcs-2024 and slhdsa128-jcs-2024; see https://www.w3.org/TR/vc-di-quantum-resistant-1.0/#cryptosuite-mldsa44-jcs-2024 and https://www.w3.org/TR/vc-di-quantum-resistant-1.0/#cryptosuite-slhdsa128-jcs-2024.
package proof

import (
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/btcsuite/btcutil/base58"
	"github.com/cloudflare/circl/sign/slhdsa"
	"github.com/dimkr/tootik/ap"
	"github.com/dimkr/tootik/httpsig"
	"github.com/gowebpki/jcs"
)

var ErrInvalidSignature = errors.New("invalid signature")

func normalizeJSON(v any) ([]byte, error) {
	j, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}

	return jcs.Transform(j)
}

// Create creates an integrity proof for a JSON object.
func Create(key httpsig.Key, doc any) (ap.Proof, error) {
	switch v := doc.(type) {
	case *ap.Activity:
		clone := *v
		clone.Proof = ap.Proof{}
		return create(key, time.Now(), &clone, clone.Context)

	case *ap.Object:
		clone := *v
		clone.Proof = ap.Proof{}
		return create(key, time.Now(), &clone, clone.Context)

	case *ap.Actor:
		clone := *v
		clone.Proof = ap.Proof{}
		return create(key, time.Now(), &clone, clone.Context)

	case *ap.Collection:
		clone := *v
		clone.Proof = ap.Proof{}
		return create(key, time.Now(), &clone, clone.Context)

	case *ap.CollectionPage:
		clone := *v
		clone.Proof = ap.Proof{}
		return create(key, time.Now(), &clone, clone.Context)

	default:
		return ap.Proof{}, fmt.Errorf("cannot create proof for %T", v)
	}
}

func create(key httpsig.Key, now time.Time, doc, ldContext any) (ap.Proof, error) {
	created := now.UTC().Format(time.RFC3339)

	keyID := key.ID
	if m := ap.GatewayURLRegex.FindStringSubmatch(keyID); m != nil {
		keyID = fmt.Sprintf("did:key:%s#%s", m[1], m[1])
	}

	proof := ap.Proof{
		Context:            ldContext,
		Type:               "DataIntegrityProof",
		Created:            created,
		Purpose:            "assertionMethod",
		VerificationMethod: keyID,
	}

	switch key.PrivateKey.(type) {
	case slhdsa.PrivateKey:
		proof.CryptoSuite = "slhdsa128-jcs-2024"

	case *mldsa.PrivateKey:
		proof.CryptoSuite = "mldsa44-jcs-2024"

	case ed25519.PrivateKey:
		proof.CryptoSuite = "eddsa-jcs-2022"

	default:
		return ap.Proof{}, fmt.Errorf("wrong key type: %T", key.PrivateKey)
	}

	cfg, err := normalizeJSON(proof)
	if err != nil {
		return ap.Proof{}, err
	}

	data, err := normalizeJSON(doc)
	if err != nil {
		return ap.Proof{}, err
	}

	cfgHash := sha256.Sum256(cfg)
	docHash := sha256.Sum256(data)

	switch v := key.PrivateKey.(type) {
	case slhdsa.PrivateKey:
		sig, err := v.Sign(nil, append(cfgHash[:], docHash[:]...), nil)
		if err != nil {
			return ap.Proof{}, err
		}

		proof.Value = "u" + base64.RawURLEncoding.EncodeToString(sig)

	case *mldsa.PrivateKey:
		sig, err := v.Sign(nil, append(cfgHash[:], docHash[:]...), nil)
		if err != nil {
			return ap.Proof{}, err
		}

		proof.Value = "u" + base64.RawURLEncoding.EncodeToString(sig)

	case ed25519.PrivateKey:
		proof.Value = "z" + base58.Encode(ed25519.Sign(v, append(cfgHash[:], docHash[:]...)))
	}

	return proof, nil
}

// Add adds an integrity proof to a JSON object.
func Add(key httpsig.Key, now time.Time, raw []byte) ([]byte, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}

	proof, err := create(key, now, m, m["@context"])
	if err != nil {
		return nil, err
	}

	m["proof"] = proof
	return json.Marshal(m)
}

// Verify verifies an integrity proof.
//
// It fails with [ErrInvalidSignature] when the signature is invalid.
func Verify(key crypto.PublicKey, proof ap.Proof, ldContext any, raw []byte) error {
	if proof.Type != "DataIntegrityProof" {
		return errors.New("invalid type: " + proof.Type)
	}

	if proof.Purpose != "assertionMethod" {
		return errors.New("invalid purpose: " + proof.Purpose)
	}

	if len(proof.Value) <= 1 {
		return errors.New("invalid value: " + proof.Value)
	}

	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	delete(m, "proof")
	delete(m, "signature")

	j, err := json.Marshal(m)
	if err != nil {
		return err
	}

	data, err := jcs.Transform(j)
	if err != nil {
		return err
	}

	docHash := sha256.Sum256(data)

	options := proof
	options.Value = ""

	switch proof.CryptoSuite {
	case "eddsa-jcs-2022":

	case "mldsa44-jcs-2024", "slhdsa128-jcs-2024":
		options.Context = ldContext

	default:
		return fmt.Errorf("invalid cryptosuite: %s/%T", proof.CryptoSuite, key)
	}

	cfg, err := normalizeJSON(options)
	if err != nil {
		return err
	}

	cfgHash := sha256.Sum256(cfg)

	switch proof.CryptoSuite {
	case "eddsa-jcs-2022":
		if proof.Value[0] != 'z' {
			return errors.New("invalid value: " + proof.Value)
		}

		edKey, ok := key.(ed25519.PublicKey)
		if !ok {
			return fmt.Errorf("wrong key type: %T", key)
		}

		if !ed25519.Verify(edKey, append(cfgHash[:], docHash[:]...), base58.Decode(proof.Value[1:])) {
			return ErrInvalidSignature
		}

	case "mldsa44-jcs-2024":
		if proof.Value[0] != 'u' {
			return errors.New("invalid value: " + proof.Value)
		}

		mlKey, ok := key.(*mldsa.PublicKey)
		if !ok {
			return fmt.Errorf("wrong key type: %T", key)
		}

		sig, err := base64.RawURLEncoding.DecodeString(proof.Value[1:])
		if err != nil {
			return fmt.Errorf("failed to decode proof: %w", err)
		}

		if err := mldsa.Verify(mlKey, append(cfgHash[:], docHash[:]...), sig, nil); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidSignature, err)
		}

	case "slhdsa128-jcs-2024":
		if proof.Value[0] != 'u' {
			return errors.New("invalid value: " + proof.Value)
		}

		slhKey, ok := key.(slhdsa.PublicKey)
		if !ok {
			return fmt.Errorf("wrong key type: %T", key)
		}

		sig, err := base64.RawURLEncoding.DecodeString(proof.Value[1:])
		if err != nil {
			return fmt.Errorf("failed to decode proof: %w", err)
		}

		if !slhdsa.Verify(&slhKey, slhdsa.NewMessage(append(cfgHash[:], docHash[:]...)), sig, nil) {
			return fmt.Errorf("%w: %w", ErrInvalidSignature, err)
		}
	}

	return nil
}
