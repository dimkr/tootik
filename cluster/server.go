/*
Copyright 2024 - 2026 Dima Krasner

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
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/dimkr/tootik/cfg"
	"github.com/dimkr/tootik/fed"
	"github.com/dimkr/tootik/front"
	"github.com/dimkr/tootik/front/gemini"
	"github.com/dimkr/tootik/front/user"
	"github.com/dimkr/tootik/httpsig"
	"github.com/dimkr/tootik/inbox"
	"github.com/dimkr/tootik/migrations"
	"github.com/dimkr/tootik/sqlite"
)

type Server struct {
	Test         T
	Domain       string
	Config       *cfg.Config
	DB           *sql.DB
	Resolver     *fed.Resolver
	AppActorKeys [4]httpsig.Key
	Frontend     gemini.Listener
	Cache        *sync.Map
	Backend      http.Handler
	Inbox        *inbox.Inbox
	Incoming     *inbox.Queue
	Outgoing     *fed.Queue

	serverKeyPair tls.Certificate
}

const (
	maxRedirects = 5
)

var (
	migrationsCache = map[string][]byte{}
	migrationsLock  sync.Mutex

	/*
	   openssl ecparam -name prime256v1 -genkey -out /tmp/ec.pem
	   openssl req -new -x509 -key /tmp/ec.pem -sha256 -nodes -subj "/CN=localhost.localdomain:8965" -out cert.pem -keyout key.pem -days 3650
	*/
	serverCert = `-----BEGIN CERTIFICATE-----
MIIBlTCCATugAwIBAgIUOGTIsA9mqhGNYtYpbQOGyQT0nFMwCgYIKoZIzj0EAwIw
IDEeMBwGA1UEAwwVbG9jYWxob3N0LmxvY2FsZG9tYWluMB4XDTIzMTEwMTA2NTMz
MFoXDTMzMTAyOTA2NTMzMFowIDEeMBwGA1UEAwwVbG9jYWxob3N0LmxvY2FsZG9t
YWluMFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEVNlOzZ9KfKeYYiqZNXnoV/fQ
9k+DfRqxWInuK5y7ELr3Pr2eYvfu7Xaf8QGjbGQxL3u2JzdtaNCfPzN41Ek2ZKNT
MFEwHQYDVR0OBBYEFPTIrvyjUvvDj9My+0UJegEpWrWoMB8GA1UdIwQYMBaAFPTI
rvyjUvvDj9My+0UJegEpWrWoMA8GA1UdEwEB/wQFMAMBAf8wCgYIKoZIzj0EAwID
SAAwRQIhAJYpAxqES3+AEJicrYv+vpyvfEd9eMBHrubIE1TUAtKqAiBz1kzKzmiQ
MrE9j+LF/+UCOfJBrRiimWzvo6f3wpFdMQ==
-----END CERTIFICATE-----`

	serverKey = `-----BEGIN PRIVATE KEY-----
MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgLY7FG8+1FoNtWhqM
yxCtWh+7hNUTnM3I8YVOLo8KkyuhRANCAARU2U7Nn0p8p5hiKpk1eehX99D2T4N9
GrFYie4rnLsQuvc+vZ5i9+7tdp/xAaNsZDEve7YnN21o0J8/M3jUSTZk
-----END PRIVATE KEY-----`
)

func createDB(ctx context.Context, t T, domain, path string, cfg *cfg.Config) (*sql.DB, error) {
	migrationsLock.Lock()

	cache, ok := migrationsCache[domain]
	if ok {
		migrationsLock.Unlock()

		if err := os.WriteFile(path, cache, 0o600); err != nil {
			return nil, err
		}
	} else {
		defer migrationsLock.Unlock()
	}

	db, err := sql.Open(sqlite.DriverName, fmt.Sprintf("%s%s?%s", sqlite.Scheme, path, cfg.DatabaseOptions))
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() {
		db.Close()
	})

	if ok {
		return db, nil
	}

	db.SetMaxOpenConns(1)

	if err := migrations.Run(ctx, domain, db); err != nil {
		return nil, err
	}

	if _, err := db.ExecContext(ctx, `PRAGMA wal_checkpoint`); err != nil {
		return nil, err
	}

	buf, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	migrationsCache[domain] = buf
	return db, err
}

var cfgDefaults = sync.OnceValue(func() cfg.Config {
	var cfg cfg.Config

	cfg.FillDefaults()
	cfg.MinActorAge = 0
	cfg.RegistrationInterval = 0
	cfg.CompiledUserNameRegex = regexp.MustCompile(`^[a-zA-Z0-9-_]{3,32}$`)
	cfg.CompiledUserSuppliedKeyRegex = regexp.MustCompile(`(` + cfg.UserSuppliedKeyRegex + `)|(^z3u2[a-km-zA-HJ-NP-Z1-9]{44}$)`)
	cfg.PostThrottleUnit = 0
	cfg.EditThrottleUnit = 0
	cfg.ShareThrottleUnit = 0
	cfg.MinActorEditInterval = 0
	cfg.ResolverCacheTTL = 0
	cfg.ResolverRetryInterval = 0
	cfg.FollowersSyncInterval = 0
	cfg.MLDSA44Threshold = 0.25
	cfg.RFC9421Threshold = 0.5
	cfg.EnableNonPortableActorRegistration = true
	cfg.FEPef61DefaultDIDs = true

	return cfg
})

func NewServer(t T, domain string, client fed.Client) *Server {
	cfg := cfgDefaults()

	dbPath := filepath.Join(t.TempDir(), domain+".sqlite3")

	db, err := createDB(t.Context(), t, domain, dbPath, &cfg)
	if err != nil {
		t.Fatalf("Failed to create database: %v", err)
	}

	resolver := fed.NewResolver(nil, domain, &cfg, client, db)

	appActor, appActorKeys, err := user.CreateApplicationActor(t.Context(), domain, db, &cfg)
	if err != nil {
		t.Fatalf("Failed to create the application actor: %v", err)
	}

	localInbox := &inbox.Inbox{
		Domain: domain,
		Config: &cfg,
		DB:     db,
	}

	cache := &sync.Map{}

	handler, err := front.NewHandlerWithCache(domain, &cfg, resolver, db, localInbox, cache)
	if err != nil {
		t.Fatalf("Failed to run create a Handler: %v", err)
	}

	serverKeyPair, err := tls.X509KeyPair([]byte(serverCert), []byte(serverKey))
	if err != nil {
		t.Fatalf("Failed to run create the Gemini server keypair: %v", err)
	}

	backend, err := (&fed.Listener{
		Domain:       domain,
		Config:       &cfg,
		DB:           db,
		AppActor:     appActor,
		AppActorKeys: appActorKeys,
		Resolver:     resolver,
	}).NewHandler()
	if err != nil {
		t.Fatalf("Failed to run create the federation handler: %v", err)
	}

	return &Server{
		Test:         t,
		Domain:       domain,
		Config:       &cfg,
		DB:           db,
		Resolver:     resolver,
		AppActorKeys: appActorKeys,
		Frontend: gemini.Listener{
			Domain:  domain,
			Config:  &cfg,
			DB:      db,
			Handler: handler,
		},
		Cache:   cache,
		Backend: backend,
		Inbox:   localInbox,
		Incoming: &inbox.Queue{
			Domain:   domain,
			Config:   &cfg,
			DB:       db,
			Inbox:    localInbox,
			Resolver: resolver,
			Keys:     appActorKeys,
		},
		Outgoing: &fed.Queue{
			Domain:   domain,
			Config:   &cfg,
			DB:       db,
			Resolver: resolver,
		},
		serverKeyPair: serverKeyPair,
	}
}

func (s *Server) handle(cert tls.Certificate, path, input string, redirects int) Page {
	if redirects == maxRedirects {
		s.Test.Fatal("Too many redirects")
	}

	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	clientTlsConn := tls.Client(clientConn, &tls.Config{
		Certificates:       []tls.Certificate{cert},
		InsecureSkipVerify: true,
	})
	defer clientTlsConn.Close()

	serverTlsConn := tls.Server(serverConn, &tls.Config{
		Certificates: []tls.Certificate{s.serverKeyPair},
		ClientAuth:   tls.RequestClientCert,
	})
	defer serverTlsConn.Close()

	c := make(chan error)
	go func() {
		c <- clientTlsConn.HandshakeContext(s.Test.Context())
	}()
	go func() {
		c <- serverTlsConn.HandshakeContext(s.Test.Context())
	}()
	for range 2 {
		if err := <-c; err != nil {
			s.Test.Fatalf("Failed to perform TLS handshake: %v", err)
		}
	}

	go func() {
		s.Frontend.Handle(s.Test.Context(), serverTlsConn)
		serverTlsConn.Close()
	}()

	var err error
	if input == "" {
		_, err = fmt.Fprintf(clientTlsConn, "gemini://%s%s\r\n", s.Domain, path)
	} else {
		_, err = fmt.Fprintf(clientTlsConn, "gemini://%s%s?%s\r\n", s.Domain, path, url.QueryEscape(input))
	}
	if err != nil {
		s.Test.Fatalf("Failed to send request: %v", err)
	}

	resp, err := io.ReadAll(clientTlsConn)
	if err != nil {
		s.Test.Fatalf("Failed to read response: %v", err)
	}

	if _, err := s.Outgoing.ProcessBatch(s.Test.Context()); err != nil {
		s.Test.Fatalf("Failed to process outgoing activities queue: %v", err)
	}

	prased := parseResponse(s, cert, path, string(resp))

	if strings.HasPrefix(prased.Status, "30 ") {
		return s.handle(cert, prased.Status[3:len(resp)-2], "", redirects+1)
	}

	return prased
}

// HandleInput is like [Server.Handle] but also accepts user-provided input.
func (s *Server) HandleInput(cert tls.Certificate, path, input string) Page {
	return s.handle(cert, path, input, 0)
}

// Handle simulates a Gemini request, follows redirects and returns a [Page].
func (s *Server) Handle(cert tls.Certificate, path string) Page {
	return s.handle(cert, path, "", 0)
}

func (s *Server) Register(cert tls.Certificate) Page {
	return s.HandleInput(cert, "/users/register", "n").OK()
}

func (s *Server) RegisterPortable(cert tls.Certificate) Page {
	return s.HandleInput(cert, "/users/register", "generate").OK()
}
