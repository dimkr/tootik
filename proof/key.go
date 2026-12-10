/*
Copyright 2026 Dima Krasner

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

package proof

import (
	"crypto/ed25519"
	"regexp"

	"crypto/mldsa"

	"github.com/cloudflare/circl/sign/slhdsa"
	"github.com/dimkr/tootik/ap"
	"github.com/dimkr/tootik/httpsig"
)

const (
	didKeyRegexPrefix = `\bdid:key:`
	didKeyRegexSuffix = `(?:[\/#?]|$)`
)

var (
	slhdsasha2128sDIDRegex = regexp.MustCompile(didKeyRegexPrefix + ap.SLHDSASHA2128PubBase64 + didKeyRegexSuffix)
	mldsa44DIDRegex        = regexp.MustCompile(didKeyRegexPrefix + ap.MLDSA44PubBase64 + didKeyRegexSuffix)
)

// SigningKey the key that should be used to create proofs on behalf of actor.
func SigningKey(id string, keys [4]httpsig.Key) httpsig.Key {
	if slhdsasha2128sDIDRegex.MatchString(id) {
		return keys[3]
	} else if mldsa44DIDRegex.MatchString(id) {
		return keys[2]
	}

	return keys[1]
}

// SigningSeed the key that should be used to create proofs on behalf of actor.
func SigningSeed(actor *ap.Actor, ed25519Seed, mldsa44Seed, slhdsa128PrivKey []byte) httpsig.Key {
	if slhdsasha2128sDIDRegex.MatchString(actor.ID) {
		priv := slhdsa.PrivateKey{ID: slhdsa.SHA2_128s}
		if err := priv.UnmarshalBinary(slhdsa128PrivKey); err == nil {
			return httpsig.Key{
				ID:         actor.AssertionMethod[2].ID,
				PrivateKey: priv,
			}
		}
	} else if mldsa44DIDRegex.MatchString(actor.ID) {
		if priv, err := mldsa.NewPrivateKey(mldsa.MLDSA44(), mldsa44Seed); err == nil {
			return httpsig.Key{
				ID:         actor.AssertionMethod[1].ID,
				PrivateKey: priv,
			}
		}
	}

	return httpsig.Key{
		ID:         actor.AssertionMethod[0].ID,
		PrivateKey: ed25519.NewKeyFromSeed(ed25519Seed),
	}
}
