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

package cluster

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/btcsuite/btcutil/base58"
	"github.com/cloudflare/circl/sign/slhdsa"
	"github.com/dimkr/tootik/ap"
	"github.com/dimkr/tootik/data"
	"github.com/dimkr/tootik/front/text/gmi"
	"github.com/dimkr/tootik/httpsig"
	"github.com/dimkr/tootik/proof"
)

func TestCluster_UnsupportedProof(t *testing.T) {
	cluster := NewCluster(t, "a.localdomain", "b.localdomain")

	cluster["a.localdomain"].Config.EnableNonPortableActorRegistration = true

	cluster["a.localdomain"].Register(aliceKeypair).OK()
	bob := cluster["b.localdomain"].Register(bobKeypair).OK()

	to := ap.Audience{}
	to.Add(ap.Public)

	create := &ap.Activity{
		Type:      ap.Create,
		ID:        "https://a.localdomain/create/1",
		Actor:     "https://a.localdomain/user/alice",
		To:        to,
		CC:        to,
		Published: ap.Time{Time: time.Now()},
		Object: &ap.Object{
			Type:         ap.Note,
			ID:           "https://a.localdomain/note/1",
			Content:      "hi",
			AttributedTo: "https://a.localdomain/user/alice",
			To:           to,
			CC:           to,
		},
	}

	var alice ap.Actor
	var priv []byte
	if err := cluster["a.localdomain"].DB.QueryRowContext(
		t.Context(),
		`select json(actor), ed25519seed from persons where actor->>'$.preferredUsername' = 'alice'`,
	).Scan(&alice, &priv); err != nil {
		t.Fatalf("Failed to query key: %v", err)
	}

	key := httpsig.Key{
		ID:         alice.AssertionMethod[0].ID,
		PrivateKey: ed25519.NewKeyFromSeed(priv),
	}

	var err error
	create.Proof, err = proof.Create(key, create)
	if err != nil {
		t.Fatalf("Failed to generate proof: %v", err)
	}

	create.Proof.CryptoSuite = "abcd"

	j, err := json.Marshal(create)
	if err != nil {
		t.Fatalf("Failed to marshal activity: %v", err)
	}

	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://b.localdomain/inbox", bytes.NewReader(j))
	if err != nil {
		t.Fatalf("Failed to create HTTP request: %v", err)
	}

	r.Header.Set("Content-Type", `application/ld+json; profile="https://www.w3.org/ns/activitystreams"`)

	now := time.Now()
	if err := httpsig.SignRFC9421(r, j, key, now, now.Add(time.Minute), httpsig.RFC9421DigestSHA256, "ed25519", nil); err != nil {
		t.Fatalf("Failed to sign HTTP request: %v", err)
	}

	w := responseWriter{
		Headers: http.Header{},
	}
	cluster["b.localdomain"].Backend.ServeHTTP(&w, r)
	if w.StatusCode != http.StatusAccepted {
		t.Fatalf("Failed to process activity: %d", w.StatusCode)
	}

	bob.
		FollowInput("🔭 View profile", "alice@a.localdomain").
		NotContains(gmi.Line{Type: gmi.Quote, Text: "hi"})

	cluster.Settle(t)

	bob.
		FollowInput("🔭 View profile", "alice@a.localdomain").
		Contains(gmi.Line{Type: gmi.Quote, Text: "hi"})
}

func TestCluster_InvalidSignature(t *testing.T) {
	cluster := NewCluster(t, "a.localdomain", "b.localdomain")

	cluster["a.localdomain"].Config.EnableNonPortableActorRegistration = true

	cluster["a.localdomain"].Register(aliceKeypair).OK()
	bob := cluster["b.localdomain"].Register(bobKeypair).OK()

	to := ap.Audience{}
	to.Add(ap.Public)

	create := &ap.Activity{
		Type:      ap.Create,
		ID:        "https://a.localdomain/create/1",
		Actor:     "https://a.localdomain/user/alice",
		To:        to,
		CC:        to,
		Published: ap.Time{Time: time.Now()},
		Object: &ap.Object{
			Type:         ap.Note,
			ID:           "https://a.localdomain/note/1",
			Content:      "hi",
			AttributedTo: "https://a.localdomain/user/alice",
			To:           to,
			CC:           to,
		},
	}

	var alice ap.Actor
	var priv []byte
	if err := cluster["a.localdomain"].DB.QueryRowContext(
		t.Context(),
		`select json(actor), ed25519seed from persons where actor->>'$.preferredUsername' = 'alice'`,
	).Scan(&alice, &priv); err != nil {
		t.Fatalf("Failed to query key: %v", err)
	}

	key := httpsig.Key{
		ID:         alice.AssertionMethod[0].ID,
		PrivateKey: ed25519.NewKeyFromSeed(priv),
	}

	var err error
	create.Proof, err = proof.Create(key, create)
	if err != nil {
		t.Fatalf("Failed to generate proof: %v", err)
	}

	create.Proof.Value = "z" + base58.Encode([]byte("abcd"))

	j, err := json.Marshal(create)
	if err != nil {
		t.Fatalf("Failed to marshal activity: %v", err)
	}

	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://b.localdomain/inbox", bytes.NewReader(j))
	if err != nil {
		t.Fatalf("Failed to create HTTP request: %v", err)
	}

	r.Header.Set("Content-Type", `application/ld+json; profile="https://www.w3.org/ns/activitystreams"`)

	now := time.Now()
	if err := httpsig.SignRFC9421(r, j, key, now, now.Add(time.Minute), httpsig.RFC9421DigestSHA256, "ed25519", nil); err != nil {
		t.Fatalf("Failed to sign HTTP request: %v", err)
	}

	w := responseWriter{
		Headers: http.Header{},
	}
	cluster["b.localdomain"].Backend.ServeHTTP(&w, r)
	if w.StatusCode != http.StatusUnauthorized {
		t.Fatalf("Unexpected status code: %d", w.StatusCode)
	}

	if s := w.Body.String(); s != fmt.Sprintf("{\"error\":\"failed to verify proof using %s: invalid signature\"}\n", alice.AssertionMethod[0].ID) {
		t.Fatalf("Unexpected HTTP response body: %s", s)
	}

	cluster.Settle(t)

	bob.
		FollowInput("🔭 View profile", "alice@a.localdomain").
		NotContains(gmi.Line{Type: gmi.Quote, Text: "hi"})
}

func TestCluster_UnsupportedProofPortableActor(t *testing.T) {
	cluster := NewCluster(t, "a.localdomain", "b.localdomain", "c.localdomain")

	pub, priv, err := slhdsa.GenerateKey(nil, slhdsa.SHA2_128s)
	if err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}
	registerPortable := "/users/register?" + data.EncodeSLHDSAPrivateKey(priv)

	pubBase64 := data.EncodeSLHDSAPublicKey(pub)

	did := "did:key:" + pubBase64

	alice := cluster["a.localdomain"].Handle(aliceKeypair, registerPortable).OK()
	bob := cluster["b.localdomain"].Register(bobKeypair).OK()
	carol := cluster["c.localdomain"].Handle(carolKeypair, registerPortable).OK()

	alice.
		Follow("⚙️ Settings").
		Follow("🚲 Data portability").
		FollowInput("➕ Add", "c.localdomain").
		OK()

	carol.
		Follow("⚙️ Settings").
		Follow("🚲 Data portability").
		FollowInput("➕ Add", "a.localdomain").
		OK()

	bob.
		FollowInput("🔭 View profile", "alice@a.localdomain").
		Follow("⚡ Follow alice").
		OK()
	cluster.Settle(t)

	actorID := "https://a.localdomain/.well-known/apgateway/" + did + "/actor"

	to := ap.Audience{}
	to.Add(ap.Public)

	create := &ap.Activity{
		Type:      ap.Create,
		ID:        actorID + "/create/1",
		Actor:     actorID,
		To:        to,
		CC:        to,
		Published: ap.Time{Time: time.Now()},
		Object: &ap.Object{
			Type:         ap.Note,
			ID:           actorID + "/note/1",
			Content:      "hi",
			AttributedTo: actorID,
			To:           to,
			CC:           to,
		},
	}

	create.Proof, err = proof.Create(httpsig.Key{ID: actorID + "#slh-dsa-128-key", PrivateKey: priv}, create)
	if err != nil {
		t.Fatalf("Failed to generate proof: %v", err)
	}

	create.Proof.Type = "abcd"

	j, err := json.Marshal(create)
	if err != nil {
		t.Fatalf("Failed to marshal activity: %v", err)
	}

	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://c.localdomain/inbox", bytes.NewReader(j))
	if err != nil {
		t.Fatalf("Failed to create HTTP request: %v", err)
	}

	w := responseWriter{
		Headers: http.Header{},
	}
	cluster["c.localdomain"].Backend.ServeHTTP(&w, r)
	if w.StatusCode != http.StatusUnauthorized {
		t.Fatalf("Unexpected status code: %d", w.StatusCode)
	}

	if s := w.Body.String(); s != fmt.Sprintf("{\"error\":\"failed to verify proof using %s#%s: invalid type: abcd\"}\n", did, pubBase64) {
		t.Fatalf("Unexpected HTTP response body: %s", s)
	}

	cluster.Settle(t)

	bob.
		FollowInput("🔭 View profile", "alice@a.localdomain").
		NotContains(gmi.Line{Type: gmi.Quote, Text: "hi"})
}
