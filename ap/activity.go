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

package ap

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/dimkr/tootik/danger"
)

type ActivityType string

const (
	MaxActivityDepth = 3

	Create       ActivityType = "Create"
	Follow       ActivityType = "Follow"
	Accept       ActivityType = "Accept"
	Reject       ActivityType = "Reject"
	Undo         ActivityType = "Undo"
	Delete       ActivityType = "Delete"
	Announce     ActivityType = "Announce"
	Update       ActivityType = "Update"
	Move         ActivityType = "Move"
	QuoteRequest ActivityType = "QuoteRequest"

	Like       ActivityType = "Like"
	Dislike    ActivityType = "Dislike"
	EmojiReact ActivityType = "EmojiReact"
	Add        ActivityType = "Add"
	Remove     ActivityType = "Remove"
)

type anyActivity struct {
	Context    any             `json:"@context"`
	ID         string          `json:"id"`
	Type       ActivityType    `json:"type"`
	Actor      json.RawMessage `json:"actor"`
	Object     json.RawMessage `json:"object"`
	To         Audience        `json:"to"`
	CC         Audience        `json:"cc"`
	Proof      Proof           `json:"proof"`
	Instrument json.RawMessage `json:"instrument"`
}

// Activity represents an ActivityPub activity.
//
// If unmarshaled from JSON and it's nested inside another, [Activity.Raw] returns the raw activity.
//
// Object can point to another Activity, an [Object] or a string.
type Activity struct {
	inner bool
	raw   []byte

	Context    any          `json:"@context,omitempty"`
	ID         string       `json:"id"`
	Type       ActivityType `json:"type"`
	Actor      string       `json:"actor"`
	Object     any          `json:"object"`
	Target     string       `json:"target,omitempty"`
	To         Audience     `json:"to"`
	CC         Audience     `json:"cc"`
	Published  Time         `json:"published,omitzero"`
	Proof      Proof        `json:"proof,omitzero"`
	Instrument any          `json:"instrument,omitempty"`
	Result     string       `json:"result,omitempty"`
}

var (
	ErrInvalidActivity     = errors.New("invalid activity")
	ErrUnsupportedActivity = errors.New("unsupported activity")

	knownActivityTypes = map[ActivityType]struct{}{
		Create:       {},
		Follow:       {},
		Accept:       {},
		Reject:       {},
		Undo:         {},
		Delete:       {},
		Announce:     {},
		Update:       {},
		Move:         {},
		Like:         {},
		Dislike:      {},
		EmojiReact:   {},
		Add:          {},
		Remove:       {},
		QuoteRequest: {},
	}
)

func (a *Activity) IsPublic() bool {
	return a.To.Contains(Public) || a.CC.Contains(Public)
}

func (a *Activity) UnmarshalJSON(b []byte) error {
	var common anyActivity
	if err := json.Unmarshal(b, &common); err != nil {
		return err
	}

	if _, ok := knownActivityTypes[common.Type]; !ok {
		return fmt.Errorf("%w: %s", ErrUnsupportedActivity, common.Type)
	}

	a.Context = common.Context
	a.ID = common.ID
	a.Type = common.Type
	a.To = common.To
	a.CC = common.CC
	a.Proof = common.Proof

	var actor struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(common.Actor, &actor.ID); err == nil {
		a.Actor = actor.ID
	} else if err := json.Unmarshal(common.Actor, &actor); err == nil {
		// PieFed sends an actor object instead of its ID
		a.Actor = actor.ID
	} else {
		return ErrInvalidActivity
	}

	var object Object
	activity := Activity{inner: true}
	var link string
	if err := json.Unmarshal(common.Object, &activity); err == nil {
		a.Object = &activity
	} else if err := json.Unmarshal(common.Object, &object); err == nil {
		a.Object = &object
	} else if err := json.Unmarshal(common.Object, &link); err == nil {
		a.Object = link
	} else {
		return ErrInvalidActivity
	}

	if common.Instrument != nil {
		var instrument Object
		if err := json.Unmarshal(common.Instrument, &instrument); err == nil {
			a.Instrument = &instrument
		} else if err := json.Unmarshal(common.Instrument, &instrument.ID); err == nil {
			a.Instrument = instrument.ID
		} else {
			return ErrInvalidActivity
		}
	}

	if a.inner {
		a.raw = bytes.Clone(b)
	}

	return nil
}

func (a *Activity) Raw() []byte {
	return a.raw
}

func (a *Activity) Scan(src any) error {
	switch v := src.(type) {
	case []byte:
		return json.Unmarshal(v, a)
	case string:
		return json.Unmarshal(danger.Bytes(v), a)
	default:
		return fmt.Errorf("unsupported conversion from %T to %T", src, a)
	}
}

func (a *Activity) Value() (driver.Value, error) {
	if a == nil {
		return nil, nil
	}

	return danger.MarshalJSON(a)
}

func (a *Activity) LogValue() slog.Value {
	if o, ok := a.Object.(*Object); ok {
		return slog.GroupValue(slog.String("id", a.ID), slog.String("type", string(a.Type)), slog.String("actor", a.Actor), slog.Group("object", "kind", "object", "id", o.ID, "type", o.Type, "attributed_to", o.AttributedTo))
	} else if inner, ok := a.Object.(*Activity); ok {
		return slog.GroupValue(slog.String("id", a.ID), slog.String("type", string(a.Type)), slog.String("actor", a.Actor), slog.Group("object", "kind", "activity", "id", inner.ID, "type", inner.Type, "actor", inner.Actor))
	} else if s, ok := a.Object.(string); ok {
		return slog.GroupValue(slog.String("id", a.ID), slog.String("type", string(a.Type)), slog.String("actor", a.Actor), slog.Group("object", "kind", "string", "id", s))
	} else {
		return slog.GroupValue(slog.String("id", a.ID), slog.String("type", string(a.Type)), slog.String("actor", a.Actor))
	}
}
