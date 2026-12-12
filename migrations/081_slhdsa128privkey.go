package migrations

import (
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"database/sql"
	"fmt"

	"github.com/cloudflare/circl/sign/slhdsa"
	"github.com/dimkr/tootik/ap"
	"github.com/dimkr/tootik/data"
	"github.com/dimkr/tootik/httpsig"
	"github.com/dimkr/tootik/proof"
)

func slhdsa128privkey(ctx context.Context, domain string, tx *sql.Tx) error {
	for _, stmt := range []string{
		`DROP INDEX notescid`,
		`ALTER TABLE notes DROP COLUMN cid`,
		`ALTER TABLE notes ADD COLUMN cid TEXT NOT NULL AS (CASE WHEN id LIKE 'https://%' AND (id LIKE '%/.well-known/apgateway/did:key:z6Mk%' OR id LIKE '%/.well-known/apgateway/did:key:ukC%' OR id LIKE '%/.well-known/apgateway/did:key:uoC%') THEN 'ap://' || SUBSTR(id, 9 + INSTR(SUBSTR(id, 9), '/') + 22, CASE WHEN INSTR(SUBSTR(id, 9 + INSTR(SUBSTR(id, 9), '/') + 22), '?') > 0 THEN INSTR(SUBSTR(id, 9 + INSTR(SUBSTR(id, 9), '/') + 22), '?') - 1 ELSE LENGTH(id) END) WHEN id LIKE 'https://%' THEN id ELSE NULL END)`,
		`CREATE UNIQUE INDEX notescid ON notes(cid)`,
		`DROP INDEX personscid`,
		`DROP INDEX personscidlocal`,
		`ALTER TABLE persons DROP COLUMN cid`,
		`ALTER TABLE persons ADD COLUMN cid TEXT NOT NULL AS (CASE WHEN id LIKE 'https://%' AND (id LIKE '%/.well-known/apgateway/did:key:z6Mk%' OR id LIKE '%/.well-known/apgateway/did:key:ukC%' OR id LIKE '%/.well-known/apgateway/did:key:uoC%') THEN 'ap://' || SUBSTR(id, 9 + INSTR(SUBSTR(id, 9), '/') + 22, CASE WHEN INSTR(SUBSTR(id, 9 + INSTR(SUBSTR(id, 9), '/') + 22), '?') > 0 THEN INSTR(SUBSTR(id, 9 + INSTR(SUBSTR(id, 9), '/') + 22), '?') - 1 ELSE LENGTH(id) END) WHEN id LIKE 'https://%' THEN id ELSE NULL END)`,
		`CREATE INDEX personscid ON persons(cid)`,
		`CREATE UNIQUE INDEX personscidlocal ON persons(cid) WHERE ed25519seed IS NOT NULL`,
		`DROP INDEX outboxcidsender`,
		`ALTER TABLE outbox DROP COLUMN cid`,
		`ALTER TABLE outbox ADD COLUMN cid TEXT NOT NULL AS (CASE WHEN activity->>'$.id' LIKE 'https://%' AND (activity->>'$.id' LIKE '%/.well-known/apgateway/did:key:z6Mk%' OR activity->>'$.id' LIKE '%/.well-known/apgateway/did:key:ukC%' OR activity->>'$.id' LIKE '%/.well-known/apgateway/did:key:uoC%') THEN 'ap://' || SUBSTR(activity->>'$.id', 9 + INSTR(SUBSTR(activity->>'$.id', 9), '/') + 22, CASE WHEN INSTR(SUBSTR(activity->>'$.id', 9 + INSTR(SUBSTR(activity->>'$.id', 9), '/') + 22), '?') > 0 THEN INSTR(SUBSTR(activity->>'$.id', 9 + INSTR(SUBSTR(activity->>'$.id', 9), '/') + 22), '?') - 1 ELSE LENGTH(activity->>'$.id') END) WHEN activity->>'$.id' LIKE 'https://%' THEN activity->>'$.id' ELSE NULL END)`,
		`CREATE INDEX outboxcidsender ON outbox(cid, sender)`,
		`ALTER TABLE persons ADD COLUMN slhdsa128privkey BLOB`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}

	type local struct {
		pk          int64
		actor       ap.Actor
		ed25519Seed []byte
		mldsa44Seed []byte
	}
	batch := make([]local, 0, 1000)
	query := fmt.Sprintf(`SELECT pk, JSON(actor), ed25519seed, mldsa44seed FROM persons WHERE ed25519seed IS NOT NULL AND slhdsa128privkey IS NULL LIMIT %d`, cap(batch))

	for {
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return err
		}

		batch = batch[:0]
		for rows.Next() {
			var l local
			if err := rows.Scan(&l.pk, &l.actor, &l.ed25519Seed, &l.mldsa44Seed); err != nil {
				rows.Close()
				return err
			}

			batch = append(batch, l)
		}

		rows.Close()

		if err := rows.Err(); err != nil {
			return err
		}

		if len(batch) == 0 {
			return nil
		}

		for _, l := range batch {
			if len(l.actor.AssertionMethod) < 2 {
				return fmt.Errorf("local actor %s has too few assertion methods", l.actor.ID)
			}

			slhdsa128Pub, slhdsa128Priv, err := slhdsa.GenerateKey(nil, slhdsa.SHA2_128s)
			if err != nil {
				return err
			}

			keyID := l.actor.ID + "#slh-dsa-128-key"

			l.actor.AssertionMethod = append(l.actor.AssertionMethod, ap.AssertionMethod{
				ID:                 keyID,
				Type:               "Multikey",
				Controller:         l.actor.ID,
				PublicKeyMultibase: data.EncodeSLHDSAPublicKey(slhdsa128Pub),
			})

			mldsa44Priv, err := mldsa.NewPrivateKey(mldsa.MLDSA44(), l.mldsa44Seed)
			if err != nil {
				return err
			}

			l.actor.Proof, err = proof.Create(
				proof.SigningKey(
					l.actor.ID,
					[4]httpsig.Key{
						{},
						{ID: l.actor.AssertionMethod[0].ID, PrivateKey: ed25519.NewKeyFromSeed(l.ed25519Seed)},
						{ID: l.actor.AssertionMethod[1].ID, PrivateKey: mldsa44Priv},
						{ID: keyID, PrivateKey: slhdsa128Priv},
					},
				),
				&l.actor,
			)
			if err != nil {
				return err
			}

			slhdsa128PrivBytes, err := slhdsa128Priv.MarshalBinary()
			if err != nil {
				return err
			}

			if _, err := tx.ExecContext(ctx, `UPDATE persons SET actor = JSONB(?), slhdsa128privkey = ? WHERE pk = ?`, &l.actor, slhdsa128PrivBytes, l.pk); err != nil {
				return err
			}

			if _, err := tx.ExecContext(ctx, `INSERT INTO keys(id, actor) VALUES(?,?)`, keyID, l.actor.ID); err != nil {
				return err
			}
		}
	}
}
