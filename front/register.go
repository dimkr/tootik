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

package front

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/tls"
	"database/sql"
	"reflect"
	"time"

	"github.com/cloudflare/circl/sign/slhdsa"
	"github.com/dimkr/tootik/ap"
	"github.com/dimkr/tootik/data"
	"github.com/dimkr/tootik/front/text"
	"github.com/dimkr/tootik/front/user"
)

func (h *Handler) register(w text.Writer, r *Request, args ...string) {
	if r.User != nil {
		r.Log.Warn("Registered user cannot register again")
		w.Statusf(40, "Already registered as %s", r.User.PreferredUsername)
		return
	}

	tlsConn, ok := w.Unwrap().(*tls.Conn)
	if !ok {
		r.Log.Error("Invalid connection")
		w.Error()
		return
	}

	state := tlsConn.ConnectionState()

	if len(state.PeerCertificates) == 0 {
		r.Log.Warn("No client certificate")
		w.Redirect("/users")
		return
	}

	clientCert := state.PeerCertificates[0]
	userName := clientCert.Subject.CommonName

	if time.Now().After(clientCert.NotAfter) {
		r.Log.Warn("Client certificate has expired", "name", userName, "expired", clientCert.NotAfter)
		w.Status(40, "Client certificate has expired")
		return
	}

	if userName == "" {
		w.Status(40, "Invalid user name")
		return
	}

	if !h.Config.CompiledUserNameRegex.MatchString(userName) {
		w.Status(40, "Invalid user name")
		return
	}

	if h.Config.CompiledForbiddenUserNameRegex.MatchString(userName) {
		w.Status(40, "Forbidden user name")
		return
	}

	var lastRegister sql.NullInt64
	if err := h.DB.QueryRowContext(r.Context, `select max(inserted) from certificates`).Scan(&lastRegister); err != nil {
		r.Log.Warn("Failed to check last registration time", "name", userName, "error", err)
		w.Error()
		return
	}

	if lastRegister.Valid {
		elapsed := time.Since(time.Unix(lastRegister.Int64, 0))
		if elapsed < h.Config.RegistrationInterval {
			w.Statusf(40, "Registration is closed for %s", (h.Config.RegistrationInterval - elapsed).Truncate(time.Second).String())
			return
		}
	}

	r.Log.Info("Creating new user", "name", userName)

	switch r.URL.RawQuery {
	case "":
		w.Status(11, "base58-encoded Ed25519 private key or 'generate' to generate")
		return

	case "n":
		if !h.Config.EnableNonPortableActorRegistration {
			w.Status(40, "Registration of non-portable actors is disabled")
			return
		}

		if _, _, err := user.Create(r.Context, h.Domain, h.DB, h.Config, userName, clientCert); err != nil {
			r.Log.Warn("Failed to create new user", "name", userName, "error", err)
			w.Status(40, "Failed to create new user")
			return
		}

	case "generate":
		if _, _, err := user.CreatePortable(r.Context, h.Domain, h.DB, h.Config, userName, ap.Person, clientCert); err != nil {
			r.Log.Warn("Failed to create new portable user", "name", userName, "error", err)
			w.Status(40, "Failed to create new user")
			return
		}

	default:
		if !h.Config.CompiledUserSuppliedKeyRegex.MatchString(r.URL.RawQuery) {
			r.Log.Warn("Forbidden private key", "name", userName)
			w.Status(40, "Forbidden key")
			return
		}

		key, err := data.DecodePrivateKey(r.URL.RawQuery)
		if err != nil {
			r.Log.Warn("Failed to decode private key", "name", userName, "error", err)
			w.Statusf(40, "Invalid key: %s", err.Error())
			return
		}

		switch key.(type) {
		case slhdsa.PrivateKey, *mldsa.PrivateKey, ed25519.PrivateKey:
			if _, _, err := user.CreatePortableWithKey(r.Context, h.Domain, h.DB, h.Config, userName, ap.Person, clientCert, key); err != nil {
				r.Log.Warn("Failed to create new portable user", "name", userName, "error", err)
				w.Status(40, "Failed to create new user")
				return
			}

		default:
			r.Log.Warn("Key type is unsupported", "name", userName, "type", reflect.TypeOf(key).String())
			w.Status(40, "Invalid key type")
			return
		}
	}

	w.Redirect("/users")
}
