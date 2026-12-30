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

package user

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"fmt"
	"time"

	"github.com/cloudflare/circl/sign/slhdsa"
	"github.com/dimkr/tootik/ap"
	"github.com/dimkr/tootik/cfg"
	"github.com/dimkr/tootik/data"
	"github.com/dimkr/tootik/httpsig"
	"github.com/dimkr/tootik/icon"
	"github.com/dimkr/tootik/proof"
)

func generateRSAKey() (*rsa.PrivateKey, string, error) {
	priv, err := rsa.GenerateKey(nil, 3072)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate key: %w", err)
	}

	pubDer, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, "", fmt.Errorf("failed to encode public key: %w", err)
	}

	var pubPem bytes.Buffer
	if err := pem.Encode(
		&pubPem,
		&pem.Block{
			Type:  "PUBLIC KEY",
			Bytes: pubDer,
		},
	); err != nil {
		return nil, "", fmt.Errorf("failed to generate public key PEM: %w", err)
	}

	return priv, pubPem.String(), nil
}

func insertActor(
	ctx context.Context,
	actor *ap.Actor,
	rsaPriv *rsa.PrivateKey,
	ed25519Priv ed25519.PrivateKey,
	mldsa44Priv *mldsa.PrivateKey,
	slhdsa128Priv slhdsa.PrivateKey,
	keys [4]httpsig.Key,
	cert *x509.Certificate,
	db *sql.DB,
	cfg *cfg.Config,
) error {
	if !cfg.DisableIntegrityProofs {
		var err error
		if actor.Proof, err = proof.Create(proof.SigningKey(actor.ID, keys), actor); err != nil {
			return err
		}
	}

	slhdsa128PrivBytes, err := slhdsa128Priv.MarshalBinary()
	if err != nil {
		return err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO persons (slug, id, actor, rsaprivkey, ed25519seed, mldsa44seed, slhdsa128privkey) VALUES (?, ?, JSONB(?), ?, ?, ?, ?)`,
		ap.Slug(actor.ID),
		actor.ID,
		actor,
		x509.MarshalPKCS1PrivateKey(rsaPriv),
		ed25519Priv.Seed(),
		mldsa44Priv.Bytes(),
		slhdsa128PrivBytes,
	); err != nil {
		return err
	}

	if cert != nil {
		certHash := fmt.Sprintf("%X", sha256.Sum256(cert.Raw))

		if _, err := tx.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO certificates (user, hash, approved, expires) VALUES($1, $2, (SELECT NOT EXISTS (SELECT 1 FROM certificates WHERE user = $1)), $3)`,
			actor.PreferredUsername,
			certHash,
			cert.NotAfter.Unix(),
		); err != nil {
			return err
		}

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE invites SET invited = ? WHERE certhash = ? AND invited IS NULL`,
			actor.ID,
			certHash,
		); err != nil {
			return err
		}
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO keys (actor, id) VALUES ($1, $2), ($1, $3), ($1, $4), ($1, $5)`,
		actor.ID,
		actor.PublicKey.ID,
		actor.AssertionMethod[0].ID,
		actor.AssertionMethod[1].ID,
		actor.AssertionMethod[2].ID,
	); err != nil {
		return err
	}

	return tx.Commit()
}

// CreatePortable creates a new portable user.
//
// [cfg.Config.FEPef61DefaultDIDs] restores the pre-v0.26.0 default of Ed25519 DIDs, for tests.
func CreatePortable(
	ctx context.Context,
	domain string,
	db *sql.DB,
	cfg *cfg.Config,
	name string,
	actorType ap.ActorType,
	cert *x509.Certificate,
) (*ap.Actor, [4]httpsig.Key, error) {
	var priv data.PrivateKey
	var err error

	if cfg.FEPef61DefaultDIDs {
		_, priv, err = ed25519.GenerateKey(nil)
	} else {
		_, priv, err = slhdsa.GenerateKey(nil, slhdsa.SHA2_128s)
	}

	if err != nil {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to generate key for %s: %w", name, err)
	}

	return CreatePortableWithKey(
		ctx,
		domain,
		db,
		cfg,
		name,
		actorType,
		cert,
		priv,
	)
}

// CreatePortableWithKey creates a new portable user using a given key.
func CreatePortableWithKey(
	ctx context.Context,
	domain string,
	db *sql.DB,
	cfg *cfg.Config,
	name string,
	actorType ap.ActorType,
	cert *x509.Certificate,
	priv data.PrivateKey,
) (*ap.Actor, [4]httpsig.Key, error) {
	var (
		err error

		ed25519Priv   ed25519.PrivateKey
		ed25519Pub    ed25519.PublicKey
		mldsa44Priv   *mldsa.PrivateKey
		slhdsa128Priv slhdsa.PrivateKey
		slhdsa128Pub  slhdsa.PublicKey

		ed25519PubMultibase, mldsa44PubMultibase, slhdsa128PubMultibase, didKeyMultibase string
	)

	switch v := priv.(type) {
	case slhdsa.PrivateKey:
		ed25519Pub, ed25519Priv, err = ed25519.GenerateKey(nil)
		if err != nil {
			return nil, [4]httpsig.Key{}, fmt.Errorf("failed to generate Ed25519 key pair: %w", err)
		}

		mldsa44Priv, err = mldsa.GenerateKey(mldsa.MLDSA44())
		if err != nil {
			return nil, [4]httpsig.Key{}, fmt.Errorf("failed to generate ML-DSA-44 key pair: %w", err)
		}

		slhdsa128Priv = v
		slhdsa128Pub = v.Public().(slhdsa.PublicKey)

		ed25519PubMultibase = data.EncodeEd25519PublicKey(ed25519Pub)
		mldsa44PubMultibase = data.EncodeMLDSA44PublicKey(mldsa44Priv.PublicKey())
		slhdsa128PubMultibase = data.EncodeSLHDSAPublicKey(slhdsa128Pub)

		didKeyMultibase = slhdsa128PubMultibase

	case *mldsa.PrivateKey:
		ed25519Pub, ed25519Priv, err = ed25519.GenerateKey(nil)
		if err != nil {
			return nil, [4]httpsig.Key{}, fmt.Errorf("failed to generate Ed25519 key pair: %w", err)
		}

		slhdsa128Pub, slhdsa128Priv, err = slhdsa.GenerateKey(nil, slhdsa.SHA2_128s)
		if err != nil {
			return nil, [4]httpsig.Key{}, fmt.Errorf("failed to generate SLH-DSA key pair: %w", err)
		}

		mldsa44Priv = v

		ed25519PubMultibase = data.EncodeEd25519PublicKey(ed25519Pub)
		mldsa44PubMultibase = data.EncodeMLDSA44PublicKey(mldsa44Priv.PublicKey())
		slhdsa128PubMultibase = data.EncodeSLHDSAPublicKey(slhdsa128Pub)

		didKeyMultibase = mldsa44PubMultibase

	case ed25519.PrivateKey:
		mldsa44Priv, err = mldsa.GenerateKey(mldsa.MLDSA44())
		if err != nil {
			return nil, [4]httpsig.Key{}, fmt.Errorf("failed to generate ML-DSA-44 key pair: %w", err)
		}

		slhdsa128Pub, slhdsa128Priv, err = slhdsa.GenerateKey(nil, slhdsa.SHA2_128s)
		if err != nil {
			return nil, [4]httpsig.Key{}, fmt.Errorf("failed to generate SLH-DSA key pair: %w", err)
		}

		ed25519Priv = v
		ed25519Pub = v.Public().(ed25519.PublicKey)

		ed25519PubMultibase = data.EncodeEd25519PublicKey(ed25519Pub)
		mldsa44PubMultibase = data.EncodeMLDSA44PublicKey(mldsa44Priv.PublicKey())
		slhdsa128PubMultibase = data.EncodeSLHDSAPublicKey(slhdsa128Pub)

		didKeyMultibase = ed25519PubMultibase

	default:
		return nil, [4]httpsig.Key{}, fmt.Errorf("unsupported key type: %T", priv)
	}

	rsaPriv, rsaPubPem, err := generateRSAKey()
	if err != nil {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to generate RSA key pair: %w", err)
	}

	id := fmt.Sprintf("https://%s/.well-known/apgateway/did:key:%s/actor", domain, didKeyMultibase)
	actor := ap.Actor{
		Context: []string{
			"https://www.w3.org/ns/activitystreams",
			"https://w3id.org/security/data-integrity/v1",
			"https://w3id.org/security/v1",
		},
		ID:                id,
		Type:              actorType,
		PreferredUsername: name,
		Icon: []ap.Attachment{
			{
				Type:      ap.Image,
				MediaType: icon.MediaType,
				URL:       fmt.Sprintf("%s/icon%s", id, icon.FileNameExtension),
			},
		},
		Inbox:     id + "/inbox",
		Outbox:    id + "/outbox",
		Followers: id + "/followers",
		Gateways:  []string{"https://" + domain},
		PublicKey: ap.PublicKey{
			ID:           id + "#main-key",
			Owner:        id,
			PublicKeyPem: rsaPubPem,
		},
		AssertionMethod: []ap.AssertionMethod{
			{
				ID:                 id + "#ed25519-key",
				Type:               "Multikey",
				Controller:         id,
				PublicKeyMultibase: ed25519PubMultibase,
			},
			{
				ID:                 id + "#ml-dsa-44-key",
				Type:               "Multikey",
				Controller:         id,
				PublicKeyMultibase: mldsa44PubMultibase,
			},
			{
				ID:                 id + "#slh-dsa-128-key",
				Type:               "Multikey",
				Controller:         id,
				PublicKeyMultibase: slhdsa128PubMultibase,
			},
		},
	}

	if actorType == ap.Application {
		actor.Implements = []ap.Implement{
			{
				Name: "RFC-9421: HTTP Message Signatures",
				Href: "https://datatracker.ietf.org/doc/html/rfc9421",
			},
			{
				Name: "RFC-9421 signatures using the Ed25519 algorithm",
				Href: "https://datatracker.ietf.org/doc/html/rfc9421#name-eddsa-using-curve-edwards25",
			},
			{
				Name: "RFC-9421 signatures using the ml-dsa-44 algorithm",
				Href: "https://c2sp.org/httpsig-pq@v1.0.0#ml-dsa-44",
			},
		}
	}

	keys := [4]httpsig.Key{
		{ID: actor.PublicKey.ID, PrivateKey: rsaPriv},
		{ID: actor.AssertionMethod[0].ID, PrivateKey: ed25519Priv},
		{ID: actor.AssertionMethod[1].ID, PrivateKey: mldsa44Priv},
		{ID: actor.AssertionMethod[2].ID, PrivateKey: slhdsa128Priv},
	}

	if err := insertActor(ctx, &actor, rsaPriv, ed25519Priv, mldsa44Priv, slhdsa128Priv, keys, cert, db, cfg); err != nil {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to insert %s: %w", id, err)
	}

	return &actor, keys, nil
}

// Create creates a new user.
//
// Before v0.21.0, tootik offered users choice between 'traditional' and 'portable' accounts, and this function exists
// only because it's used by tests, to test backward compatibility with older tootik versions and interoperability with
// ActivityPub servers that don't support https://codeberg.org/fediverse/fep/src/branch/main/fep/ef61/fep-ef61.md.
func Create(ctx context.Context, domain string, db *sql.DB, cfg *cfg.Config, name string, cert *x509.Certificate) (*ap.Actor, [4]httpsig.Key, error) {
	rsaPriv, rsaPubPem, err := generateRSAKey()
	if err != nil {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to generate RSA key pair: %w", err)
	}

	ed25519Pub, ed25519Priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to generate Ed25519 key pair: %w", err)
	}

	mldsa44Priv, err := mldsa.GenerateKey(mldsa.MLDSA44())
	if err != nil {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to generate ML-DSA-44 key pair: %w", err)
	}

	slhdsa128Pub, slhdsa128Priv, err := slhdsa.GenerateKey(nil, slhdsa.SHA2_128s)
	if err != nil {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to generate SLH-DSA key pair: %w", err)
	}

	id := fmt.Sprintf("https://%s/user/%s", domain, name)
	actor := ap.Actor{
		Context: []string{
			"https://www.w3.org/ns/activitystreams",
			"https://w3id.org/security/data-integrity/v1",
			"https://w3id.org/security/v1",
		},
		ID:                id,
		Type:              ap.Person,
		PreferredUsername: name,
		Icon: []ap.Attachment{
			{
				Type:      ap.Image,
				MediaType: icon.MediaType,
				URL:       fmt.Sprintf("https://%s/icon/%s%s", domain, name, icon.FileNameExtension),
			},
		},
		Inbox:  fmt.Sprintf("https://%s/inbox/%s", domain, name),
		Outbox: fmt.Sprintf("https://%s/outbox/%s", domain, name),
		Endpoints: map[string]string{
			"sharedInbox": fmt.Sprintf("https://%s/inbox", domain),
		},
		Followers: fmt.Sprintf("https://%s/followers/%s", domain, name),
		PublicKey: ap.PublicKey{
			ID:           fmt.Sprintf("https://%s/user/%s#main-key", domain, name),
			Owner:        id,
			PublicKeyPem: rsaPubPem,
		},
		AssertionMethod: []ap.AssertionMethod{
			{
				ID:                 fmt.Sprintf("https://%s/user/%s#ed25519-key", domain, name),
				Type:               "Multikey",
				Controller:         id,
				PublicKeyMultibase: data.EncodeEd25519PublicKey(ed25519Pub),
			},
			{
				ID:                 fmt.Sprintf("https://%s/user/%s#ml-dsa-44-key", domain, name),
				Type:               "Multikey",
				Controller:         id,
				PublicKeyMultibase: data.EncodeMLDSA44PublicKey(mldsa44Priv.PublicKey()),
			},
			{
				ID:                 fmt.Sprintf("https://%s/user/%s#slh-dsa-128-key", domain, name),
				Type:               "Multikey",
				Controller:         id,
				PublicKeyMultibase: data.EncodeSLHDSAPublicKey(slhdsa128Pub),
			},
		},
		ManuallyApprovesFollowers: false,
		Published:                 ap.Time{Time: time.Now()},
	}

	keys := [4]httpsig.Key{
		{ID: actor.PublicKey.ID, PrivateKey: rsaPriv},
		{ID: actor.AssertionMethod[0].ID, PrivateKey: ed25519Priv},
		{ID: actor.AssertionMethod[1].ID, PrivateKey: mldsa44Priv},
		{ID: actor.AssertionMethod[2].ID, PrivateKey: slhdsa128Priv},
	}

	if err := insertActor(ctx, &actor, rsaPriv, ed25519Priv, mldsa44Priv, slhdsa128Priv, keys, cert, db, cfg); err != nil {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to insert %s: %w", id, err)
	}

	return &actor, keys, nil
}
