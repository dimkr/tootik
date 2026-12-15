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

// Package gemini exposes a Gemini interface.
package gemini

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/cloudflare/circl/sign/slhdsa"
	"github.com/dimkr/tootik/ap"
	"github.com/dimkr/tootik/cfg"
	"github.com/dimkr/tootik/danger"
	"github.com/dimkr/tootik/data"
	"github.com/dimkr/tootik/front"
	"github.com/dimkr/tootik/front/text/gmi"
	"github.com/dimkr/tootik/httpsig"
	"golang.org/x/crypto/acme/autocert"
)

type Listener struct {
	Domain   string
	Config   *cfg.Config
	DB       *sql.DB
	Handler  front.Handler
	Addr     string
	CertPath string
	KeyPath  string
}

func (gl *Listener) getUser(ctx context.Context, tlsConn *tls.Conn, cfg *cfg.Config) (*ap.Actor, [4]httpsig.Key, error) {
	state := tlsConn.ConnectionState()

	if len(state.PeerCertificates) == 0 {
		return nil, [4]httpsig.Key{}, nil
	}

	clientCert := state.PeerCertificates[0]

	if time.Now().After(clientCert.NotAfter) {
		return nil, [4]httpsig.Key{}, nil
	}

	certHash := fmt.Sprintf("%X", sha256.Sum256(clientCert.Raw))

	var rsaPrivKeyDer, ed25519Seed, mldsa44Seed, slhdsa128PrivKey []byte
	var actor ap.Actor
	var approved int
	if err := gl.DB.QueryRowContext(ctx, `select json(persons.actor), persons.rsaprivkey, persons.ed25519seed, persons.mldsa44seed, persons.slhdsa128privkey, certificates.approved from certificates join persons on persons.actor->>'$.preferredUsername' = certificates.user where persons.host = ? and certificates.hash = ? and certificates.expires > unixepoch()`, gl.Domain, certHash).Scan(&actor, &rsaPrivKeyDer, &ed25519Seed, &mldsa44Seed, &slhdsa128PrivKey, &approved); err != nil && errors.Is(err, sql.ErrNoRows) {
		if cfg.RequireInvitation {
			var accepted int
			if err := gl.DB.QueryRowContext(ctx, `select exists (select 1 from invites where certhash = ?)`, certHash).Scan(&accepted); err != nil {
				return nil, [4]httpsig.Key{}, err
			} else if accepted == 0 {
				return nil, [4]httpsig.Key{}, front.ErrNotInvited
			}
		}

		return nil, [4]httpsig.Key{}, front.ErrNotRegistered
	} else if err != nil {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to fetch user for %s: %w", certHash, err)
	}

	if approved == 0 {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to fetch user for %s: %w", certHash, front.ErrNotApproved)
	}

	rsaPrivKey, err := x509.ParsePKCS1PrivateKey(rsaPrivKeyDer)
	if err != nil {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to parse RSA private key for %s: %w", certHash, err)
	}

	mldsa44Priv, err := mldsa.NewPrivateKey(mldsa.MLDSA44(), mldsa44Seed)
	if err != nil {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to parse ML-DSA-44 private key for %s: %w", certHash, err)
	}

	slhdsa128Priv := slhdsa.PrivateKey{ID: slhdsa.SHA2_128s}
	if err := slhdsa128Priv.UnmarshalBinary(slhdsa128PrivKey); err != nil {
		return nil, [4]httpsig.Key{}, fmt.Errorf("failed to parse SLH-DSA-128 private key for %s: %w", certHash, err)
	}

	slog.Debug("Found existing user", "hash", certHash, "user", actor.ID)
	return &actor, [4]httpsig.Key{
		{ID: actor.PublicKey.ID, PrivateKey: rsaPrivKey},
		{ID: actor.AssertionMethod[0].ID, PrivateKey: ed25519.NewKeyFromSeed(ed25519Seed)},
		{ID: actor.AssertionMethod[1].ID, PrivateKey: mldsa44Priv},
		{ID: actor.AssertionMethod[2].ID, PrivateKey: slhdsa128Priv},
	}, nil
}

// Handle handles a Gemini request.
func (gl *Listener) Handle(ctx context.Context, conn net.Conn) {
	if err := conn.SetDeadline(time.Now().Add(gl.Config.GeminiRequestTimeout)); err != nil {
		slog.Warn("Failed to set deadline", "error", err)
		return
	}

	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		slog.Warn("Invalid connection")
		return
	}

	if err := tlsConn.HandshakeContext(ctx); err != nil {
		slog.Warn("Handshake failed", "error", err)
		return
	}

	req := make([]byte, 1024+2)
	total := 0
	for {
		n, err := conn.Read(req[total : total+1])
		if err != nil && total == 0 && errors.Is(err, io.EOF) {
			slog.Debug("Failed to receive request", "error", err)
			return
		} else if err != nil {
			slog.Warn("Failed to receive request", "error", err)
			return
		}
		if n <= 0 {
			slog.Warn("Failed to receive request")
			return
		}
		total += n

		if total == cap(req) {
			slog.Warn("Request is too big")
			return
		}

		if total > 2 && req[total-2] == '\r' && req[total-1] == '\n' {
			break
		}
	}

	r := front.Request{
		Context: ctx,
		Body:    conn,
	}

	var err error
	reqString := danger.String(req[:total-2])
	r.URL, err = url.Parse(reqString)
	if err != nil {
		slog.Warn("Failed to parse request", "request", reqString, "error", err)
		return
	}

	w := gmi.Wrap(conn)
	defer w.Flush()

	r.User, r.Keys, err = gl.getUser(ctx, tlsConn, gl.Config)
	if err != nil && errors.Is(err, front.ErrNotRegistered) && r.URL.Path == "/users" {
		slog.Info("Redirecting new user")
		w.Redirect("/users/register")
		return
	} else if errors.Is(err, front.ErrNotInvited) && r.URL.Path != "/users/invitations/accept" {
		slog.Info("Redirecting uninvited user")
		w.Redirect("/users/invitations/accept")
		return
	} else if errors.Is(err, front.ErrNotApproved) {
		w.Status(40, "Client certificate is awaiting approval")
		return
	} else if err != nil && !errors.Is(err, front.ErrNotRegistered) && !errors.Is(err, front.ErrNotInvited) {
		slog.Warn("Failed to get user", "error", err)
		w.Error()
		return
	} else if err == nil && r.User == nil && r.URL.Path == "/users" {
		w.Status(60, "Client certificate required")
		return
	} else if r.User == nil && gl.Config.RequireRegistration && r.URL.Path != "/" && r.URL.Path != "/help" && r.URL.Path != "/users/register" && r.URL.Path != "/users/invitations/accept" {
		w.Status(40, "Must register first")
		return
	}

	if r.User == nil {
		r.Log = slog.With(slog.Group("request", "path", r.URL.Path))
	} else {
		r.Log = slog.With(slog.Group("request", "path", r.URL.Path, "user", r.User.PreferredUsername))
	}

	gl.Handler.Handle(&r, w)
}

func generateSelfSignedCertificate(priv *ecdsa.PrivateKey, domain string, now time.Time) ([]byte, error) {
	host, _, _ := strings.Cut(domain, ":")

	template := x509.Certificate{
		Subject: pkix.Name{
			CommonName: host,
		},
		NotBefore:             now,
		NotAfter:              now.Add(time.Hour * 24 * 365 * 10),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		return nil, err
	}

	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes}), nil
}

func (gl *Listener) getCertificate(ctx context.Context) (tls.Certificate, error) {
	if gl.CertPath != "" && gl.KeyPath != "" {
		certPEM, err := os.ReadFile(gl.CertPath)
		if err != nil {
			return tls.Certificate{}, err
		}

		keyPEM, err := os.ReadFile(gl.KeyPath)
		if err != nil {
			return tls.Certificate{}, err
		}

		slog.Debug("Using certificate from disk")
		return tls.X509KeyPair(certPEM, keyPEM)
	}

	tx, err := gl.DB.BeginTx(ctx, nil)
	if err != nil {
		return tls.Certificate{}, err
	}
	defer tx.Rollback()

	cache := data.Cache[Listener]{DB: tx}

	var priv *ecdsa.PrivateKey

	keyPEM, err := cache.Get(ctx, "key")
	if err != nil && !errors.Is(err, autocert.ErrCacheMiss) {
		return tls.Certificate{}, err
	} else if err == nil {
		if der, _ := pem.Decode(keyPEM); der != nil {
			priv, err = x509.ParseECPrivateKey(der.Bytes)
			if err != nil {
				return tls.Certificate{}, err
			}
		}
	}

	if priv == nil {
		priv, err = ecdsa.GenerateKey(elliptic.P384(), nil)
		if err != nil {
			return tls.Certificate{}, err
		}

		privBytes, err := x509.MarshalECPrivateKey(priv)
		if err != nil {
			return tls.Certificate{}, err
		}

		keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: privBytes})

		if err := cache.Put(ctx, "key", keyPEM); err != nil {
			return tls.Certificate{}, err
		}

		slog.Info("Generated private key")
	}

	certPEM, err := cache.Get(ctx, "cert")
	if errors.Is(err, autocert.ErrCacheMiss) {
		certPEM, err = generateSelfSignedCertificate(priv, gl.Domain, time.Now())
		if err != nil {
			return tls.Certificate{}, err
		}

		if err := cache.Put(ctx, "cert", certPEM); err != nil {
			return tls.Certificate{}, err
		}

		slog.Info("Generated self-signed certificate", "domain", gl.Domain)
	} else if err != nil {
		return tls.Certificate{}, err
	} else {
		now := time.Now()

		if cert, err := tls.X509KeyPair(certPEM, keyPEM); err != nil {
			slog.Warn("Failed to load certificate", "error", err)
		} else if now.Before(cert.Leaf.NotAfter) {
			slog.Debug("Using existing self-signed certificate", "domain", gl.Domain, "until", cert.Leaf.NotAfter)
			return cert, nil
		}

		certPEM, err = generateSelfSignedCertificate(priv, gl.Domain, now)
		if err != nil {
			return tls.Certificate{}, err
		}

		if err := cache.Put(ctx, "cert", certPEM); err != nil {
			return tls.Certificate{}, err
		}

		slog.Info("Renewed self-signed certificate", "domain", gl.Domain)
	}

	if err := tx.Commit(); err != nil {
		return tls.Certificate{}, err
	}

	return tls.X509KeyPair(certPEM, keyPEM)
}

// ListenAndServe handles Gemini requests.
func (gl *Listener) ListenAndServe(ctx context.Context) error {
	cert, err := gl.getCertificate(ctx)
	if err != nil {
		return err
	}

	config := tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		ClientAuth:   tls.RequestClientCert,
	}
	l, err := tls.Listen("tcp", gl.Addr, &config)
	if err != nil {
		return err
	}

	var wg sync.WaitGroup

	wg.Go(func() {
		<-ctx.Done()
		l.Close()
	})

	conns := make(chan net.Conn)

	wg.Go(func() {
		for ctx.Err() == nil {
			conn, err := l.Accept()
			if err != nil {
				slog.Warn("Failed to accept a connection", "error", err)
				continue
			}

			conns <- conn
		}
	})

	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case conn := <-conns:
			requestCtx, cancelRequest := context.WithTimeout(ctx, gl.Config.GeminiRequestTimeout)

			timer := time.AfterFunc(gl.Config.GeminiRequestTimeout, cancelRequest)

			wg.Go(func() {
				<-requestCtx.Done()
				conn.Close()
			})

			wg.Go(func() {
				gl.Handle(requestCtx, conn)
				timer.Stop()
				cancelRequest()
			})
		}
	}

	wg.Wait()
	return nil
}
