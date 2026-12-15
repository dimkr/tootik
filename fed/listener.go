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

package fed

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dimkr/tootik/ap"
	"github.com/dimkr/tootik/cfg"
	"github.com/dimkr/tootik/data"
	"github.com/dimkr/tootik/httpsig"
	"github.com/fsnotify/fsnotify"
	"golang.org/x/crypto/acme/autocert"
)

type Listener struct {
	Domain       string
	Config       *cfg.Config
	DB           *sql.DB
	Resolver     *Resolver
	AppActor     *ap.Actor
	AppActorKeys [4]httpsig.Key
	Addr         string
	Cert         string
	Key          string
	Plain        bool
	BlockList    *BlockList
}

const certReloadDelay = time.Second * 5

func (l *Listener) newHandler() (*http.ServeMux, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /robots.txt", robots)
	mux.HandleFunc("GET /.well-known/webfinger", l.handleWebFinger)
	mux.HandleFunc("GET /.well-known/apgateway/", l.handleAPGatewayGet)
	mux.HandleFunc("POST /.well-known/apgateway/", l.handleAPGatewayPost)
	mux.HandleFunc("GET /user/{username}", l.handleUser)
	mux.HandleFunc("GET /actor", l.handleActor)
	mux.HandleFunc("GET /icon/{username}", l.handleIcon)
	mux.HandleFunc("POST /inbox/{username}", l.handleInbox) // for compatibility with actors created by tootik<0.21.0
	mux.HandleFunc("POST /inbox/actor", l.handleSharedInbox)
	mux.HandleFunc("POST /inbox", l.handleSharedInbox)
	mux.HandleFunc("GET /outbox/{username}", l.handleOutbox)
	mux.HandleFunc("GET /post/{hash}", l.handlePost)
	mux.HandleFunc("GET /create/{hash}", l.handleCreate)
	mux.HandleFunc("GET /update/{hash}", l.handleUpdate)
	mux.HandleFunc("GET /followers_synchronization/{username}", l.handleFollowers)
	mux.HandleFunc("GET /{$}", l.handleIndex)

	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		slog.Debug("Received request to non-existing path", "path", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	})

	if err := l.addNodeInfo(mux); err != nil {
		return nil, err
	}

	addHostMeta(mux, l.Domain)

	return mux, nil
}

// NewHandler returns a [http.Handler] that handles ActivityPub requests.
func (l *Listener) NewHandler() (http.Handler, error) {
	if mux, err := l.newHandler(); err != nil {
		return nil, err
	} else {
		return l.withPprof(http.TimeoutHandler(mux, time.Second*30, ""))
	}
}

func (l *Listener) tlsConfig() (*tls.Config, error) {
	if l.Plain {
		return nil, nil
	}

	config := &tls.Config{}

	if l.Cert != "" && l.Key != "" {
		certPEM, err := os.ReadFile(l.Cert)
		if err != nil {
			return nil, err
		}

		keyPEM, err := os.ReadFile(l.Key)
		if err != nil {
			return nil, err
		}

		cert, err := tls.X509KeyPair(certPEM, keyPEM)
		if err != nil {
			return nil, err
		}

		config.Certificates = []tls.Certificate{cert}
	}

	if config.Certificates == nil {
		host, _, _ := strings.Cut(l.Domain, ":")

		config = (&autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			Cache:      data.Cache[Listener]{DB: l.DB},
			HostPolicy: autocert.HostWhitelist(host),
		}).TLSConfig()

		getCertificate := config.GetCertificate
		config.GetCertificate = func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			// force [autocert.certKey.isRSA]
			clone := *hello
			clone.SignatureSchemes = nil
			clone.SupportedCurves = nil
			clone.CipherSuites = nil

			return getCertificate(&clone)
		}
	}

	config.MinVersion = tls.VersionTLS12

	return config, nil
}

// ListenAndServe handles HTTP requests from other servers.
func (l *Listener) ListenAndServe(ctx context.Context) error {
	handler, err := l.NewHandler()
	if err != nil {
		return err
	}

	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()

	certDir := filepath.Dir(l.Cert)
	certAbsPath := filepath.Join(certDir, filepath.Base(l.Cert))

	keyDir := filepath.Dir(l.Key)
	keyAbsPath := filepath.Join(keyDir, filepath.Base(l.Key))

	if !l.Plain {
		if err := w.Add(certDir); err != nil {
			return err
		}

		if keyDir != certDir {
			if err := w.Add(keyDir); err != nil {
				return err
			}
		}
	}

	for ctx.Err() == nil {
		tlsConfig, err := l.tlsConfig()
		if err != nil {
			return err
		}

		var wg sync.WaitGroup
		serverCtx, stopServer := context.WithCancel(ctx)

		server := http.Server{
			Addr:    l.Addr,
			Handler: handler,
			BaseContext: func(net.Listener) context.Context {
				return serverCtx
			},
			ReadTimeout: time.Second * 30,
			TLSConfig:   tlsConfig,
		}

		wg.Go(func() {
			<-serverCtx.Done()

			// shut down gracefully only on reload
			if ctx.Err() == nil {
				slog.Info("Shutting down server")
				server.Shutdown(ctx)
			}

			server.Close()
		})

		timer := time.NewTimer(math.MaxInt64)
		timer.Stop()

		wg.Go(func() {
			for {
				select {
				case <-serverCtx.Done():
					return

				case event, ok := <-w.Events:
					if !ok {
						continue
					}

					if (event.Has(fsnotify.Write) || event.Has(fsnotify.Create)) && (event.Name == certAbsPath || event.Name == keyAbsPath) {
						slog.Info("Stopping server: file has changed", "name", event.Name)
						timer.Reset(certReloadDelay)
					}

				case <-timer.C:
					server.Shutdown(context.Background())
					return

				case <-w.Errors:
				}
			}
		})

		slog.Info("Starting server")
		if l.Plain {
			err = server.ListenAndServe()
		} else {
			err = server.ListenAndServeTLS("", "")
		}

		stopServer()
		wg.Wait()

		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}

	return nil
}
