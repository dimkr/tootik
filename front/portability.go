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

package front

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/cloudflare/circl/sign/slhdsa"
	"github.com/dimkr/tootik/ap"
	"github.com/dimkr/tootik/data"
	"github.com/dimkr/tootik/front/text"
	"github.com/dimkr/tootik/proof"
)

var gatewayRegex = regexp.MustCompile(`[a-z0-9-]+(?:\.[a-z0-9-]+)+`)

func (h *Handler) portability(w text.Writer, r *Request, args ...string) {
	if r.User == nil {
		w.Redirect("/users")
		return
	}

	if !ap.IsPortable(r.User.ID) {
		w.Status(40, "Not a portable account")
		return
	}

	var algo, priv string
	switch v := proof.SigningKey(r.User.ID, r.Keys).PrivateKey.(type) {
	case ed25519.PrivateKey:
		algo, priv = "Ed25519", data.EncodeEd25519PrivateKey(v)
	case *mldsa.PrivateKey:
		algo, priv = "ML-DSA-44", data.EncodeMLDSA44PrivateKey(v)
	case slhdsa.PrivateKey:
		algo, priv = "SLH-DSA-SHA2-128s", data.EncodeSLHDSASHA2128sPrivateKey(v)
	default:
		r.Log.Warn("Account has no exportable private key", "user", r.User.ID)
		w.Error()
		return
	}

	w.OK()
	w.Title("🚲 Data Portability")

	w.Subtitle("Private Key")
	w.Textf("To register this account on another server, use this %s private key:", algo)
	w.Empty()
	if r.URL.RawQuery == "show" {
		w.Text(priv)
	} else {
		w.Text("********")
		w.Link("/users/portability?show", "Show")
	}
	w.Empty()
	w.Text("Then,")
	w.Itemf("Add %s to the list of gateways on the other server", h.Domain)
	w.Item("Add the other server below")
	w.Empty()

	w.Subtitle("Gateways")

	for i, gw := range r.User.Gateways {
		if i > 0 {
			w.Empty()
		}

		gw = strings.TrimPrefix(gw, "https://")
		w.Text(gw)
		if gw != h.Domain {
			w.Link("/users/gateway/remove?"+gw, "➖ Remove")
		}
	}

	w.Empty()
	if len(r.User.Gateways) == h.Config.MaxGateways {
		w.Text("Reached the maximum number of gateways.")
	} else {
		w.Link("/users/gateway/add", "➕ Add")
	}
}

func (h *Handler) gatewayAdd(w text.Writer, r *Request, args ...string) {
	if r.User == nil {
		w.Redirect("/users")
		return
	}

	if !ap.IsPortable(r.User.ID) {
		w.Status(40, "Not a portable account")
		return
	}

	now := time.Now()

	can := r.User.Published.Time.Add(h.Config.MinActorEditInterval)
	if r.User.Updated != (ap.Time{}) {
		can = r.User.Updated.Time.Add(h.Config.MinActorEditInterval)
	}
	if now.Before(can) {
		r.Log.Warn("Throttled request to add gateway", "can", can)
		w.Statusf(40, "Please wait for %s", time.Until(can).Truncate(time.Second).String())
		return
	}

	if len(r.User.Gateways) >= h.Config.MaxGateways {
		w.Status(40, "Reached the maximum number of gateways")
		return
	}

	if r.URL.RawQuery == "" {
		w.Statusf(10, "Gateway (%s)", h.Domain)
		return
	}

	gw, err := url.QueryUnescape(r.URL.RawQuery)
	if err != nil {
		r.Log.Warn("Failed to parse gateway", "raw", r.URL.RawQuery, "error", err)
		w.Status(40, "Bad input")
		return
	}

	if !gatewayRegex.MatchString(gw) {
		r.Log.Warn("Invalid gateway", "gateway", gw)
		w.Status(40, "Bad input")
		return
	}

	if gw == h.Domain {
		w.Status(40, "Cannot add "+h.Domain)
		return
	}

	r.Log.Info("Adding gateway", "gateway", gw)

	r.User.Gateways = append(r.User.Gateways, "https://"+gw)
	r.User.Updated.Time = now

	if err := h.Inbox.UpdateActor(r.Context, r.User, proof.SigningKey(r.User.ID, r.Keys)); err != nil {
		r.Log.Error("Failed to add gateway", "gateway", gw, "error", err)
		w.Error()
		return
	}

	w.Redirect("/users/portability")
}

func (h *Handler) gatewayRemove(w text.Writer, r *Request, args ...string) {
	if r.User == nil {
		w.Redirect("/users")
		return
	}

	if !ap.IsPortable(r.User.ID) {
		w.Status(40, "Not a portable account")
		return
	}

	if r.URL.RawQuery == "" {
		w.Status(10, "Gateway (example.org)")
		return
	}

	gw, err := url.QueryUnescape(r.URL.RawQuery)
	if err != nil {
		r.Log.Warn("Failed to parse gateway", "raw", r.URL.RawQuery, "error", err)
		w.Status(40, "Bad input")
		return
	}

	if gw == h.Domain {
		w.Status(40, "Cannot remove "+h.Domain)
		return
	}

	gw = "https://" + gw

	id := 0
	for i, current := range r.User.Gateways {
		if current == gw {
			id = i
			goto found
		}
	}

	r.Log.Warn("Gateway does not exist", "gw", gw)
	w.Status(40, "Gateway does not exist")
	return

found:
	r.Log.Info("Removing gateway", "gateway", gw)

	r.User.Gateways = slices.Delete(r.User.Gateways, id, id+1)
	r.User.Updated.Time = time.Now()

	if err := h.Inbox.UpdateActor(r.Context, r.User, proof.SigningKey(r.User.ID, r.Keys)); err != nil {
		r.Log.Error("Failed to remove gateway", "gateway", gw, "id", id, "error", err)
		w.Error()
		return
	}

	w.Redirect("/users/portability")
}
