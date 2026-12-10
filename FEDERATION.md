# Federation

## Posts

tootik posts are `Note`s and polls are [Mastodon-compatible](https://docs.joinmastodon.org/spec/activitypub/#Question) `Question`s.

In addition, it supports `Page` and `Article` posts.

Different servers, frontends and clients use different HTML tags and attributes or even add extra whitespace when they construct `content` from the user's raw input, so tootik's HTML to plain text converter is only a 80/20 solution. Most posts look fine and pretty much follow the way a web frontend renders them.

tootik supports quote posts using the `quote` property proposed by [FEP-044f](https://codeberg.org/fediverse/fep/src/branch/main/fep/044f/fep-044f.md).

## Interaction Policies

tootik doesn't support interaction policies. It marks all public posts with `"automaticApproval": ["https://www.w3.org/ns/activitystreams#Public"]` and allows quoting of all public posts with this policy. If another server sends a `QuoteRequest`, tootik automatically responds with `Accept`.

## Users

tootik users are `Person`s.

## Communities

tootik communities are `Group`s and it supports mentions using the `!` prefix (for example, `!memes@example.org`) to refer to `Group`s.

tootik automatically sends an `Announce` activity to followers of the community when `to` or `cc` of a post by a follower mention the community. In addition, tootik forwards the original activity but without wrapping it with an `Announce` activity like [FEP-1b12](https://codeberg.org/fediverse/fep/src/branch/main/fep/1b12/fep-1b12.md) says.

tootik's UI treats `Group` actors differently: `/outbox/$group` hides replies and sorts threads by last activity.

## HTTP Signatures

tootik implements [draft-cavage-http-signatures](https://datatracker.ietf.org/doc/html/draft-cavage-http-signatures) but only partially:
* It ignores query
* It always uses `rsa-sha256` and puts `algorithm="rsa-sha256"` in outgoing requests
* If `algorithm` is specified in an incoming request, it must be `rsa-sha256` or `hs2019`
* It validates `Host`, `Date` (see `MaxRequestAge`) and `Digest`
* It signs outgoing requests with 3072-bit keys and rejects requests with keys under 2048 or over 8192 bits
* Incoming `POST` requests must have at least `headers="(request-target) host date digest"`
* All other incoming requests must have at least `headers="(request-target) host date"`
* Outgoing `POST` requests have `headers="(request-target) host date content-type digest"`
* All other outgoing requests have `headers="(request-target) host date"`

In addition, tootik partially implements [RFC9421](https://datatracker.ietf.org/doc/rfc9421/):
* It supports `rsa-v1_5-sha256`, `ed25519` and [`ml-dsa-44`](https://c2sp.org/httpsig-pq@v1.0.0) signatures
* If `alg` is specified, tootik validates the signature only if the key type matches `alg`
* It also accepts SLH-DSA-SHA2-128s signatures, and expects `alg` to be omitted or `slh-dsa-sha2-128s`, because no `alg` value has been registered for this algorithm at the time of writing
* It obeys `expires` if specified, but also validates `created` using `MaxRequestAge`
* Incoming `POST` requests must have at least `("@method" "@target-uri" "content-type" "content-digest")`
* All other incoming requests must have at least `("@method" "@target-uri")`
* If query is not empty, `@query` must be signed

tootik's actors have a traditional RSA key under `publicKey` and three keys under `assertionMethod` (see [FEP-521a](https://codeberg.org/fediverse/fep/src/branch/main/fep/521a/fep-521a.md)): ML-DSA-44, Ed25519 and SLH-DSA-SHA2-128s (the last two are not used to sign outgoing requests).

By default, tootik uses `draft-cavage-http-signatures` when it signs outgoing requests. It starts using RFC9421 (with ML-DSA-44, if possible) when talking to a particular server once these capabilities are 'discovered' in one of several ways:
* When at least one actor on the server advertises support for these capabilities using [FEP-844e](https://codeberg.org/fediverse/fep/src/branch/main/fep/844e/fep-844e.md); tootik assumes this information is true although it's perfectly possible for a server to be behind a reverse proxy that drops the `Signature-Input` header
* It remembers which servers responded with `200 OK` or `202 Accepted` to a `POST` request signed with RFC9421 or ML-DSA-44
* When it accepts a RFC9421-signed (with or without ML-DSA-44) request from another server, it assumes this server also supports incoming requests signed like this
* It does **not** implement ['double-knocking'](https://swicg.github.io/activitypub-http-signature/#how-to-upgrade-supported-versions) to detect RFC9421 support, because it's uncommon and this mechanism is very likely to double the number of outgoing requests; instead, tootik randomly (see `RFC9421Threshold` and `MLDSA44Threshold`) tries RFC9421 with RSA or ML-DSA-44 in `POST` requests to servers that still haven't advertised or demonstrated support, to prevent deadlock if these servers are waiting too

## Collections

tootik sets the `inbox`, `outbox` and `followers` attributes on users.

`POST` requests to `inbox` submit an activity for processing. Outgoing `GET` requests triggered by such a request (for example, to fetch the sending actor or activity from its origin) are signed using one of the the user's keys.

`POST` requests to `outbox` submit an activity for processing, but must carry a valid [FEP-8b32](https://codeberg.org/fediverse/fep/src/branch/main/fep/8b32/fep-8b32.md) integrity proof generated using the key used to generate the DID.

`GET` requests to `inbox`, `outbox` and `followers` must be signed by the user, otherwise they fail with `404 Not Found`.

`inbox` returns activities delivered to the user's `inbox` and public activities delivered to any other `inbox`.

`outbox` returns activities by the user and other actors that share the same DID (see [Data Portability](#data-portability)).

`followers` returns the user's list of followers.

## Application Actor

tootik creates a special user named `actor`, which acts as an [Application Actor](https://codeberg.org/fediverse/fep/src/branch/main/fep/2677/fep-2677.md). Its key is used to sign outgoing requests not initiated by a particular user.

There are multiple ways to "discover" this actor:

1. Using [WebFinger](https://www.rfc-editor.org/rfc/rfc7033), just like any other user:

```sh
curl https://example.org/.well-known/webfinger?resource=acct:actor@example.org
```

2. For compatibility with servers that allow discovery of the Application Actor, the domain is an alias of `actor`:

```sh
curl https://example.org/.well-known/webfinger?resource=acct:example.org@example.org
```

3. [For compatibility with PieFed](https://codeberg.org/rimu/pyfedi/src/commit/452375fa17b7e5c89a5808eef168f528a47e52fe/app/activitypub/util.py#L1643), it can be fetched from / if `Accept` is `application/activity+json` or `application/ld+json; profile="https://www.w3.org/ns/activitystreams"`:

```sh
curl -H "accept: application/activity+json" https://example.org
```

4. `/actor` returns the Application Actor, for compatibility with servers that do this and assume that other servers do the same

```sh
curl https://example.org/actor
```

5. The `links` array returned by `/.well-known/nodeinfo` links to `actor`, as [FEP-2677](https://codeberg.org/fediverse/fep/src/branch/main/fep/2677/fep-2677.md) requires

```sh
curl https://example.org/.well-known/nodeinfo
```

`actor` advertises support for RFC9421, Ed25519 and ML-DSA-44 using [FEP-844e](https://codeberg.org/fediverse/fep/src/branch/main/fep/844e/fep-844e.md), to encourage other servers to use these capabilities when talking to tootik.

Before v0.21.0, tootik used to call this actor `nobody` and set the `sharedInbox` of non-portable actors to `nobody`'s inbox, to reduce the number of requests from servers that deduplicate outgoing requests by `sharedInbox` during wide delivery of posts.

## Forwarding

tootik [forwards](https://www.w3.org/TR/activitypub/#inbox-forwarding) replies (and replies to replies [...], until `MaxForwardingDepth`) to followers of the user who started the thread.

When tootik receives a forwarded activity (the sending actor belongs to different host), tootik fetches the activity from its origin. If the activity needs to be forwarded by tootik (for example: it's a forwarded `Create` activity for a reply in a thread), it forwards the received activity and not the fetched one, to let other servers decide how they want to handle this situation.

To reduce the number of outgoing requests, tootik doesn't fetch a forwarded activity from its origin if it carries a valid [FEP-8b32](https://codeberg.org/fediverse/fep/src/branch/main/fep/8b32/fep-8b32.md) integrity proof generated by the origin. Similarly, to reduce the number of incoming requests, tootik attaches integrity proofs to outgoing activities.

## Ghost Replies

The problem of "ghost replies" happens when tootik receives a reply for a missing post. For example, this can happen if `alice@a.localdomain` follows `bob@b.localdomain`, `bob@b.localdomain` replies to a post by `carol@c.localdomain`, but nobody on `a.localdomain` follows `carol@c.localdomain`. In this case, `b.localdomain` sends the reply to `a.localdomain` but doesn't forward its parent as well.

Every time tootik receives a **public** reply, it tries to fetch parent posts until the thread depth reaches `BackfillDepth`.

If the origin of a previously fetched post doesn't send `Update` or `Delete` activities, tootik detects edits or deletion by re-fetching that post. This re-fetch is triggered exclusively when processing a `Create` or `Update` activity for a reply (or a nested reply, up to `BackfillDepth` depth) to that post, provided it hasn't been updated within the `BackfillInterval` and no `Update` activity for it exists in the `history` table.

If `BackfillDepth` is greater than 0 and tootik receives a reply in a thread with missing or deleted intermediate replies, it may be unable to fetch all parent posts. However, if the reply includes a `context` property as defined in [FEP-f228](https://codeberg.org/fediverse/fep/src/branch/main/fep/f228/fep-f228.md) (in "collection of posts" mode), tootik uses it to fetch the root post of the thread directly.

## Account Migration

tootik supports [Mastodon's account migration mechanism](https://docs.joinmastodon.org/spec/activitypub/#Move), but ignores `Move` activities. Account migration is handled by a periodic job. If a user follows a federated user with the `movedTo` attribute set and the new account's `alsoKnownAs` attribute points back to the old account, this job sends follow requests to the new user and cancels old ones.

tootik users can set their `alsoKnownAs` field (to allow migration to tootik), or set the `movedTo` attribute and send a `Move` activity (to allow migration from tootik), through the settings page.

## Followers Synchronization

tootik supports [Mastodon's follower synchronization mechanism](https://docs.joinmastodon.org/spec/activitypub/#follower-synchronization-mechanism), also known as [FEP-8fcf](https://codeberg.org/fediverse/fep/src/branch/main/fep/8fcf/fep-8fcf.md).

tootik attaches the `Collection-Synchronization` header to outgoing activities if `to` or `cc` includes the user's followers collection.

Received `Collection-Synchronization` headers are saved in the tootik database and a periodic job (see `FollowersSyncInterval`) synchronizes the collections by sending `Undo` activities for unknown remote `Follow`s and clearing the `accepted` flag for unknown local `Follow`s.

# NodeInfo

tootik exposes instance metadata like its version number, through NodeInfo 2.0. This metadata is collected by fediverse statistics sites like [FediDB](https://fedidb.org/).

By default, tootik omits user and post counters unless `FillNodeInfoUsage` is changed to `true`.

# Data Portability

tootik partially supports [FEP-ef61](https://codeberg.org/fediverse/fep/src/branch/main/fep/ef61/fep-ef61.md) portable actors, activities and objects.

If
* `alice@a.localdomain` is `https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor`
* `bob@b.localdomain` is `https://b.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor`
* and `carol@c.localdomain` is `https://c.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor`

then tootik canonicalizes all three to `ap://did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor` and in some cases, allows one of them to operate on objects and activities "owned" by another. However, tootik is still primarily based on the 'classical mechanics' of `https://` URLs as IDs, and most "actor x is allowed to operate on object/activity y" checks are done using a strict `==` check.

Support for data portability comes into play in 5 main areas:
* Registration
* Discovery of actors
* Delivery of activities to `inbox`
* Tracking of follower<>followed relationships
* Replication of outgoing activities

## Registration

Since v0.21.0, tootik no longer offers choice between 'traditional' and portable actors: all newly registered users are portable actors.

All portable actors have Ed25519, ML-DSA-44 and SLH-DSA-SHA2-128s (SLH-DSA-128) keys. By default, tootik generates all of them, but it allows the user to supply a base58-encoded Ed25519, base64url-encoded ML-DSA-44 or base64url-encoded SLH-DSA-128 private key during registration. This key determines the DID, while the other keys are generated. Like the user's `preferredUsername`, this key must be unique per tootik instance.

Note that use of ML-DSA-44 DIDs may hinder interoperability, as it produces `did:key:ukC...` DIDs (forbidden by [FEP-ef61](https://codeberg.org/fediverse/fep/src/branch/main/fep/ef61/fep-ef61.md) at the time of writing), [`mldsa44-jcs-2024`](https://www.w3.org/TR/vc-di-quantum-resistant-1.0/#cryptosuite-mldsa44-jcs-2024) integrity proofs and large objects other servers may reject.

SLH-DSA-128 DIDs (`did:key:uoC...`) are also forbidden by [FEP-ef61](https://codeberg.org/fediverse/fep/src/branch/main/fep/ef61/fep-ef61.md) at the time of writing and use [`slhdsa128-jcs-2024`](https://www.w3.org/TR/vc-di-quantum-resistant-1.0/#cryptosuite-slhdsa128-jcs-2024) integrity proofs. Unlike ML-DSA-44 DIDs, they are about as short as Ed25519 DIDs (47 characters after `did:key:`, compared to 48), so object and activity IDs stay short, but the proofs are even larger: an SLH-DSA-SHA2-128s signature takes 7856 bytes, compared to 2420 bytes for ML-DSA-44.

No matter what key was used to derive the DID, the user can recover it through the settings page.

tootik does not support the [FEP-ae97](https://codeberg.org/fediverse/fep/src/branch/main/fep/ae97/fep-ae97.md) registration flow.

## Discovery

Portable actors can be looked up normally, over [WebFinger](https://www.rfc-editor.org/rfc/rfc7033):

	https://a.localdomain/.well-known/webfinger?resource=acct:alice@a.localdomain

The response points to a `https://` gateway that returns the actor object:

	{
		...
		"links": [
			{
				...
				"href": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor",
			}
		]
	}

... and the actor object uses "compatible" `https://` URLs:

```
{
    "@context": [
        "https://www.w3.org/ns/activitystreams",
        "https://w3id.org/security/data-integrity/v1",
        "https://w3id.org/security/v1"
    ],
    "id": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor",
    "type": "Person",
    "preferredUsername": "alice",
    "inbox": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor/inbox",
    "outbox": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor/outbox",
    "followers": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor/followers",
    "gateways": [
        "https://a.localdomain"
    ],
    "assertionMethod": [
        {
            "id": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor#ed25519-key",
            "type": "Multikey",
            "controller": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor",
            "publicKeyMultibase": "z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z"
        },
        {
            "id": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor#ml-dsa-44-key",
            "type": "Multikey",
            "controller": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor",
            "publicKeyMultibase": "ukCS5j-Oj84I0eB7rHmwvOOOK9yw5JeRYZzpzmd2Ze-EFJAE5vaTqQOusjvFda2RZtnIrqFMJkbz6pByGUxJCt8JVBAkQTe_NH1KF0nRW0JWWeReWNpcEi47_F8vIWIg4nU3LXq-9sL7MtRB7xfjYNhrFgFPERzBs5B6tfIaKbZia6YwioCW2L-0UO85UtsjYvlHuWgOfEOMQzTphgp9arLvTLD4Ry3dvLbISqxKVHvBzIdm1ZnBiRX6m_t4ieWWw4SFT8lNQFxgP57_Ly8WjJKqezf7t3jF5qboLLW3tJVffWkC89q7nd1UJ3AoONXhN-ERGe6dcZL0Uh1K2mjcpZlN5LAY0KPAfr8e-kxgOXQkHI6f02QgPfBBWRhmocXD0TJjDuS-7LTBTEwyvyDNkFqiG35V_yXYSueJeXvjdayZRtBlWVNX0z0F8BAWvAlbTgYz35EFwJWJnNbQ-z6wEcVfOk3aqQa_v7ABzpDD3cRUwm6U7VYP8hMN955ttnzoWDeZG_59d9FzvkbX-t2stp6Wq8jqzYrl6XINX5PmVt7-Y4LrVWpSmAf7yJYbNBMwOmNMPWB_DVMqjUoZj_gODUmvib2Ss_BuXXn5z-9BMb0i0Rsx7LqAPdHjP3NWtv4itLYdk-MGs7NaGEqt8OdkCPHUytovJi6z4nDUo1N7IxtchIBe_EwHqOHHxDxbpRShpNPANWXPH2tQhfee_WM3cmmLwvGuNo2-QAIAuPO9CcDTUtsnkkcRQQZgGpkF4qHgMzf5M9nneRWXSQgGpLFgUsu2H_F7Qq9LKMo0L6DbOLiREM8WHUIXGakx6kT5W-lYFjOycnj_rXtajE_mb_9PL2RTRbVUTBvHWILP-ZLQzyrCZXuCEXXJFJj3Fa7UPM737RgkFakzLdahB5i-2Sg-y3XAEl2XenfEDU8BlIlRG6xKZkxkbBAKwIWbcS13KhItqb1BiFq2bRxj9ZCggC7A5CXau2YDpPSRMtr_zrcZA__XpK97CAhnF-QXJWzCLIO3ffZTz905wkDSx83YFav4uyuukxzAbZw2Xe4JN6UYeLGlUftYNTpBue2iTOE6Bf1tuUO1qKvyVCqs1e4_loA1a4NK8-nhM4y7bE0ky4YDf59Eu0FLkyr9CcwDMPQJgU5piS28DKIgJ9nARMQY_lNT1onvT0Qg-MjItcqrOl0NcSdpY-CHU90eo9tJDa2ETGWtk5NLVLuZ5a__wZYn_qpqXMRGDASwjqzGaR3GZ1sq9X9t0jMwWWABH_xMIZe4ZTcWUU8lTnQOcECxeiM5BMG9I00pE6uTPoA8HkeeyquRlvb-m4pNbIHX66aVLO7aItaAKEjNu66rHh7sdNko3KzZWfVDF9eY2dN1u9eLV6xG_F9T7gCqdUTu7265q4W1vzEwvJotyPukM3AWjXmTC3TEONknfc2XH1P1sF2ogDPcKOe948wtKi85_MdEqel7KMY0UtPmZLCtGCuixwbCATi_00d3bfjgRk1c_h9m5YOrSAEaa5-AOz_PD74EvSHoa2RRXJO8ctBwUl588zfX_FxFc4WRwzUg3Djcqk3UccT0T4DwpSfaudkKZuAqcDmx5f83EtI_p97zcF5jguBQi0uZ-rZdIvpNGW8ta1_F_DCCk2Mhn24gX_pOsXoXNd7xmRWcjz8QF3PVq5o4JJ9LbZAXQ2-HPU4DKbOSqdGf6Iq9rtFAdrY4g5WzVRGUjaTYto0YlFXnSVSx2Df_ORDnaVzO6f1oE"
        },
        {
            "id": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor#slh-dsa-128-key",
            "type": "Multikey",
            "controller": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor",
            "publicKeyMultibase": "uoCQaMhZlHvCNEWZQyi7xhIEyryGrq_8zg9D0crrM-q6fMg"
        }
    ],
    "proof": {
        "@context": [
            "https://www.w3.org/ns/activitystreams",
            "https://w3id.org/security/data-integrity/v1",
            "https://w3id.org/security/v1"
        ],
        "created": "2026-12-10T17:20:01Z",
        "type": "DataIntegrityProof",
        "cryptosuite": "eddsa-jcs-2022",
        "verificationMethod": "did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z#z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z",
        "proofPurpose": "assertionMethod",
        "proofValue": "z2MZbHgksT8vyGf3v4o9hm3ca8MoJy3KCCNeuQKbnk8mvAuk1uMMWUJDGsDJoP8ebQTwK3qjzdTEjRcGPznqkhpfT"
    },
    "publicKey": {
        "id": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor#main-key",
        "owner": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor",
        "publicKeyPem": "-----BEGIN PUBLIC KEY-----\nMIIBojANBgkqhkiG9w0BAQEFAAOCAY8AMIIBigKCAYEAsCbeIlUsbjskqvAJIwbX\nb08wJz1Iz56NKMASrgEa438OmoL8oXmH5TCc201hl7s6fwwshvijk/I+TGAEEO9+\nBKyfctDqElQvbWAlbpGxMHBw7mGuD7Cq9Y2AALkAMSReAeHauqZwb4ytotNfwCrx\nqE8JFq4YmjAf7dxC7AnwckWT7PQZ1+hxySfjHCaumanjORbSKV/q7Drf6lIlsukD\n7m6RyXgDsN3YUFuk8W9fBQ5FkFXSlknnFCpqKf/fq3PSslITdNWU7oeKBvuxcEN/\n3p+IKtdi8Ec8F3VXG065b9Qy2rGALj9Aew+T1QsKiW5h8ApYRHsa4d7k2Ns6xrJS\n5bf70kByLQpwwASiVFHf+w8etdA3VHCEvfjNurIZaQ7R79h8ws3Vw5eIP2QsBwwx\nK0y8ZUGid0AMK/+OVvzORP/VokawsK6i75UVHupZ+1JCHvarOs5kHA75TCyoRCKY\nkEa8o75El3uoxUqEi43QYHPb8y+JIc8Hg2QpIaUUtggBAgMBAAE=\n-----END PUBLIC KEY-----\n"
    },
    "icon": [
        {
            "type": "Image",
            "mediaType": "image/gif",
            "url": "https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor/icon.gif"
        }
    ],
    "manuallyApprovesFollowers": false
}
```

Portable actors with DIDs derived from their ML-DSA-44 are similar but use bigger, base64url-encoded public keys:

```
{
    "@context": [
        "https://www.w3.org/ns/activitystreams",
        "https://w3id.org/security/data-integrity/v1",
        "https://w3id.org/security/v1"
    ],
    "id": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor",
    "type": "Person",
    "preferredUsername": "alice",
    "inbox": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor/inbox",
    "outbox": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor/outbox",
    "followers": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor/followers",
    "gateways": [
        "https://a.localdomain"
    ],
    "assertionMethod": [
        {
            "id": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor#ed25519-key",
            "type": "Multikey",
            "controller": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor",
            "publicKeyMultibase": "z6Mkgq5Y1QE6QSqUdVsNtic6WDKq8G7WRf2mJeMz6wDAjDGt"
        },
        {
            "id": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor#ml-dsa-44-key",
            "type": "Multikey",
            "controller": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor",
            "publicKeyMultibase": "ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt"
        },
        {
            "id": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor#slh-dsa-128-key",
            "type": "Multikey",
            "controller": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor",
            "publicKeyMultibase": "uoCQppbguy7AhPpwLvbl8twO_8R0xzK4Lkiovg0YHSAl9rQ"
        }
    ],
    "proof": {
        "@context": [
            "https://www.w3.org/ns/activitystreams",
            "https://w3id.org/security/data-integrity/v1",
            "https://w3id.org/security/v1"
        ],
        "type": "DataIntegrityProof",
        "cryptosuite": "mldsa44-jcs-2024",
        "verificationMethod": "did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt#ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt",
        "proofPurpose": "assertionMethod",
        "proofValue": "uAdIS0NEJjl70_LIs6-nfNQNeT3_jHgy-ympAFdp-AXwla9g74vKIeKBOHlsHLi5WeZBdgg6nzCrbSuLzLCGOgK6AwhJy9xdGMrNeZMG9CerCCgTMp0pTlprBgFfje6gZJ_yjm_kNFOs_cQl3ruR4Y9g6uthYsxXIQzhJfb-ycVU5r7wS1ZYgdkl1f6cezhLuW2RLB4Fi5V1aE26RYGZeOtPVb10EjFBh-TyFmN9_KzOqF1NYTqjUbliQtTbR31Id8ekGOGppsKdbWR-MDKrXGHmdzKmG7wni27WxMPY2Qq2Ci_-AWCX0bVTkpzKrhLPq8_LKxkjpK6fH_Zniknxv2COHnfnDgDJr1T_dM3eev_2BhJD3TCZuilRE7pusyn9heq9lLGjPWUSJBBiXzlk4i-s43tWLlYeasdk8YtpP6xcrTVUGtkhzLcccT48rjGDjP34kcuL_Qpnu3gUU5go5-PBAdTY39N6m-kdIo0hIzVFp0ba3vBQo63ub0efomDM7yqLEWDPpl8i0TawJPtnL4FibHW6E-qxWdsQLC0G2JXUGKtpSReEELsVAZPxY0je9Lr9mqBGMgjmEGRTdhZExdun3IwCc_0lw-4cJcb2EaeQ1QfB99nZ9QVT7Z-D5mRs_erKfWRhdXCRRPwSC8GJWUcOETQ-Q_q3s6BZvUIXlM_D-KyOruYJxtVNQti3Sy9Gt_xSM_BWAWFEaS2htktOxpcdfneJ-RlOtpb_PBNFUzv5lUy0q3gESxP3V3_ZVVdCSUU1xrPebpfz-6jZAalcw3u6lAxUx1upeoqmzCdtWT1UoJYDofy8Uniwvleig-Vi7vZe-IDTu70GF2LApKCRD2nvwSjWr2jQTvRGn0JS3ItJAIBtgYddRasSPtdA9RS08rcyNhKP-QxW-Qg-3XVSQ4ZUQ_SEZvpIUk4AplihFF802nSNMBp91lFFUW8EwV2-2gwgqvWlXqToQVcWIXyOftpCH-kW7gdP5kgaLz5wqMxy-U27F7NDjqUIJdPgD3YlmJwgYIIFdYR2a1uYu6-ZcPKQtFeQLzecFp2-IHvKD4yidqlAprW0tHSUvTW0TXBXzRtHaTCocc_NiZ6sLLWnGx-3Jc4JRlmBTmcieIFh94jEyKe_LJXtwJ2IiEIRJt8i1vZbWCF75itVpi73R7yC99S6lqQy4JK6_2k8VHdY8aR9o94IlyF6F1Qgdpk_0uqi-oedvCa2zezeMKY1G3DPq3cQc2TgoeBTUOUcw3UqeAzqbTHFEMZO7nkpYZsJaWFIQudmvTIEMDuBofUGw7OC2tFt8jLSZDrZTW8Fnxi4Cdon81QLTZ0FnkEbqnCLlnhW6C7TUdigLZZAvqKxfgffrD1DRUyHOBIuCCKE3S24pcG766ftY69n_V0cB6j8vGXx-IuG0-V4K6YqfR2Svz68ntVhTWS8Fva3zbenoiytexP4UdqWCZ1CDgOhzhtii37lSGQ3qeajbPfuto4jQsAmrnKp8zybaAX1sLVF9NthbGXvOi4oj9dVuwAw2vFJvQ9mJ0Kv78j6_tOQH9GIHVBSF7OkEJU9-ERug4wwtDxr2zRjcJkACOv-URlBPo8zRppszd5WwnVuzezpgKJoler6iTKDl3QWPhZILrOyZnKD242V6gkzOCLLrOILl25iVa5fQuVh0C03nKKdGbtIDa64mytrh5UQEIaVl3wngtCUoNkTrPU4nHnWLDjhCS33wnNMJMl7ceCGyl538bP5UMZoY8asObMYNLLfNyfs-qGDJHY7LqjSupvQ5ekgvHa7PLhSO18xIY_mrrNhurn_RFMY8JDDhB0fsic3BVw9zwgT3C5V-QUcsNMoMIV_G1DOzBMr7mB6S4DR8ifPyr58Z6Gic5VXHStCgQuc17jZTII40anrRXVWy3vWae0GFIH00JPOz6iGOBIPS0raR2zim1H_aEYQfzHyebwWt-ibbMH-H555N_mamoRoOzO26eA_cHGTD_-rlMWwCN4-9WzpWh0CvptbIMs03uNGFQIg1w9OFEeFgv0WlSrPmKMiBZqgZq8C1c6OKF4N-p0C90uwY3zhH5CeNF9nxsdKudnB7uibaUlmVfcILnMhGvStUmUCHGZAz2jrTtRSDPmnEEwzML3nEiWgPtuymmXE_xg9nyccfcConYmZXICUlIBxh88Zr_F9gaqxmvE3ID9HtER_IXbjfF1HFFuNOhYSsPsL8mofKhS4ixHEi-gy_1VDOv8cGGofHMzgftqR0PI64BngNBL4lqeGH9K5lJIgqc3x6i4XVa00wfZ8dpYVcBprXpNp8TOGZE7G3-zlAG5NDH86hTgVVikOpePxdbaysenJEhePBwviiIa8jYiIeaym3d_-8MMD83SX4ARnIj_x-qhTlpNKO9qsr47am1UVWER_KpiRGIfwbPmJoVjjyX53CfYipGnBFyOJz88HtVRVuPHiHrlrBnC7gYILjQJ6ix4tyQuzt772Qf7xKIpSN9Si7J68-4yPc4biEl1F4NMonDlTGPaCziTcoL0ova3ADPDYyj_sw06MhsQobhKYyLk3jMwrINXOB9OTdA5EjX37ztbWIJ9KGGCGSdGBFc7tjUDKLO8Tvj8-EULPo2j1r3aVIqgfYylebinZFEbUjI_3eP2kHPvEd2ZN24RG1zqJE7EL_1SQnN4M2q4KTGqMlrCb77mU6akNeYAC4IePTmcsxoVnniKjcwgAwNIcSrBADr-VS--TGJneviwnq2FlH-945ek-wntOuPk-sEx-eZfsmVmX7Kbh5-DeV9b9JOFxkVtOzmAO3R3k8TJHnW8CLM_WSl8aLos1UuwR9IMr4Pln-TqJCMtPGyPJ8CVBVRV9NP7-pUAd5QMrNAdHTq21iakQVzAIqyKGDQDtjAMMJHKma2w7HON6aj_zzozKjy7v5r30k17B2ua9Qgc0itKIwpHXWliX0FiDXVZqQTSSlngshVbJYdFcWOVR8HZnzte-oBEq62XB6o6qwHb9WE6QuAWiMlLgFxxxAOocsj1a1-sw4YbtAGxQz93S6CsD5fdxhuS_ZFxTkXpweaaiPYZGyP3yTxuzil1sec3yYJfRbERdu2-eqAS2-BPfsCuo-yd19xtGvKCLsxo0FBw0OHiplhYa46gsOJCdWWWRpeIKJqcXGzNTZABMrNkFMTVRhfbK95foPLC48SGBibHumy9nr8AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAscKjg",
        "created": "2026-12-10T17:16:41Z"
    },
    "publicKey": {
        "id": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor#main-key",
        "owner": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor",
        "publicKeyPem": "-----BEGIN PUBLIC KEY-----\nMIIBojANBgkqhkiG9w0BAQEFAAOCAY8AMIIBigKCAYEAy2LOOqMd7Pe8S6M3WEPL\n9IY/fhiJwebcZ4Y9lNs3jsm6JNMRmaXjWKggDxgCFSjXUeKnNIRSHC1nf3mbbSwy\nwEo1NhfgxX0GSwYN+F47jMUePUwoZbjvCI9nl4THwXyfcJQwd/KcbowzcmR3DN6b\nMK3mxB4a7Aq1J03A5wsowIO9xy1SKOrBW+0fv2La2LsKWwGGE4f3XHgLogJitq66\n2+74RAchVleZLrArBgy54uepOqynrK0n/MZH9b46aRfIdBAlg+4UIOQJmNe5OwsQ\n3aQHO/A/gnxO1kLxgsxyFrAj12gpTbzgIqEEt6F75DowCXrntumrWwkTLTs+xb9W\nSoHE2K+JFCupQ/meXzeN17p0mW4T1VAit5SvcL4rdIEY5s80l5iEXnNeSzpMEy63\nzeosCTPOnH42hw39Rh4fuTJJ7g0JrkEnkNHkf3UYMB9caMGjok5wuqH7y+kk5KX6\nfeYGWrbT5GzoW4ZAmE3OtsrT8+72AqLuuJ3c1Oy+bbaZAgMBAAE=\n-----END PUBLIC KEY-----\n"
    },
    "icon": [
        {
            "type": "Image",
            "mediaType": "image/gif",
            "url": "https://a.localdomain/.well-known/apgateway/did:key:ukCQ7ID9GI4rQ_8rogK54ReDGYdNQr4e6mzvP03aY2rypQcGq24sggNnHFpHfRwBCgvCqLCnhVGvtzNKly7M1T3xa2md2_XzcE8K1081rvYCpw1pakCdfx2Vf7DwOcx9my6TrvPL_8cYHkDBG28C2RcFb9TzEhTunLNXH7mC2ojntiCk_SSkZXiyHKbybIWNi1rqCpyF6PozTE1vKtbnqaoy-K8FqYUiSUrcekw_7TZjvCNMQDoKtbxx6wLV4nMy9AqGuOTrJTiurEtSHG6sJx3M_Ae4E51NpIVMoLImk2s3feEglHOj-Ap2Ts8b914dM-MtZYD9BBqcn6zJtJeTbosq18G21DPj1s_R5QoikgC9P6UGFI9WEO_v76vh3ZP3XJSXb4v6mqlDey4u-BXTCOCO8LU11aTKbU1UAmZYOKJr6aBwg8MvMcmrRP-17je8ae7Ixro2iSINgiUUVTH55ixXxmHY9qkve8211dq92GNbAucXBj3GrGHlDLi4ygl5RbZnl2Fzz7fTGY9vGOAuswqK2NLzKAy3w7WwzOq99lukL6_mruqpv8rC4ISG4faC9ZXiyGmbjFNe9owvj4XkEU2isN6x6spFub0hlYn4kkGpOC3ySM5K9Oad5cmspiLzollxO6XDbnClL8ty6lUeX-RI1pC25Icl4Kc3tKpjpUL-GWGEtjgmJzvxfN8Kk57TmSQ43BLO6_RrxXgB8JD9QANnJGWCuh0GDl-GT5_ymTg-MefIbGM2EPxDoRrB5x2HY6RGJQr-eE2P7GRV9gbkl5hVOzXjl_ObMQ99f_kcNb1JiM6Xfy6rm8UZ3cX26DqVsnbWnYGN5P78QJRuus4srz4ou7CdR9rE53KFrmtdb67ZjeqxyoUh7xbzAw-Hyg5Gs2X9Wm9NkaH3Vq0YasKzbCTbf9nWQ2aVdSghTTTrQlSF1VExHjsst4zhxrwvQU3SmyhkflabJoUN-mnr7RTNLnIpO0mQjkAYIcO4pIbWL9rvSgEERqT86sBLYHcuQFQ2DyGM7xsarLmLF7vcvBajOJSikjIyDWsEdDR0WbpUgCjjijGlbPhRTwENd_SB9ME6PMNPEOQshAKgiFeE2C6e60QWywvBc6SF1zzVPf7YU6I0JMftaWhKubNmid7d-yeMthSh_KzBuU2irh9N6z8VGlJDI275OGdgFpIZ-Em0zzbh6dXBX-5CdVuWVoWEVszaQmu-crTI9PCQzuMtNdiPJubxWiI5oRGHeEaAyD1Dol2AItLD5ZyYNIwyRo7oDGJcYRlsikf7mOIXucrDRrRyeWkMalS8eVLYStctQ2jzc0xZOJy0osc9EXBHo0aR1uoxemULvqds_RU2JjnIqulFUU4-gjFjx5OHzWfrTNWX0zH6jhiwZb2om6KGLhiDGGxWCzPSJWR0cij2zODjD0Pmv1DE8IAOqnrvLSEaUMhgRV2-CWyuS98bdRdqXoIK0DOTnQLnGqUXBfnPdv1LDULVCC74cYhTAwmBOEBnT4jmbwYC0FgtLJAJHMiSawyKf2MzcMC_bYFysjl_b14mt5bRRaIVGIlxVlp-1tYG-2Z7_dzk3Y4zZPP7IRJLuU2bTvfo446ihggjePD2rdOm0pQr4-D5ywVUVHTcBsFCwGLpekJkNKOuLovV8mAnW-Nmp7wEYOkl5Z4d7rUMlhVCsgl9P7gJ0MbGBx0WG9AUGsTegZuwdhwR_AmWXOyihkHnIlrfDESwhYExuFeHcJ93rdqbjP5yt/actor/icon.gif"
        }
    ],
    "manuallyApprovesFollowers": false
}
```

Portable actors with DIDs derived from their SLH-DSA-128 key are similar, but use shorter `did:key:uoC...` DIDs and `slhdsa128-jcs-2024` proofs, which are much bigger:

```
{
    "@context": [
        "https://www.w3.org/ns/activitystreams",
        "https://w3id.org/security/data-integrity/v1",
        "https://w3id.org/security/v1"
    ],
    "id": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor",
    "type": "Person",
    "preferredUsername": "alice",
    "inbox": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor/inbox",
    "outbox": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor/outbox",
    "followers": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor/followers",
    "gateways": [
        "https://a.localdomain"
    ],
    "assertionMethod": [
        {
            "id": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor#ed25519-key",
            "type": "Multikey",
            "controller": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor",
            "publicKeyMultibase": "z6MkiLdd5SHj8urm7rv7qYFHYUQb8yCB7hNsLmY8GnGcZpc2"
        },
        {
            "id": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor#ml-dsa-44-key",
            "type": "Multikey",
            "controller": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor",
            "publicKeyMultibase": "ukCTrra39PixGcWGwjV97fAbTBrSTUd0aoCmS7mxfKfXQgEXPhgmlnbSlFtm1OZ2gxpEYHqWLbubAqPUHXG-S0sxlkxBMOn9JIoxE2ahR9vQoiKpjonx9mdogcr1VXN6BV_oLPBFeQJE78vBvmA-OzP0QTF9px68vNDaVOsboOadT3KcuZMEPeXJhNdVM3Fj4tlIeTyY1BKtKZ3LRFk-eDZQZqitz8kcgwzjX8VI2ZUwj-FH9T-9mDo2zegtuSzrKx4fhEe_mtu0XYew2SoLZuITB-A_lxgJsxZ-E2RyrP4BYGwRRIZCHSY5qFhaeG_2EuvnaI54AL3LGOP4nQpmhVKvrQzPuokweqv56rVFxH1MRTaywPMPG6gO7s02O7Ad3LAjWzbLMXjMmXdpDk7pMQcVpF1w2AfPZQfaOMRL5eElNnzfrg5DKgyDOL2Q_5q2yCM_i5IRlWi3TzIdESuaemVr4mJYTNg-rNt3jIHv5_OryRVqr86T0wTclEqm4vT0EzptmFChZH8QsSmaW904sIIoAWWLUd1oIqxWv5gnUf4cm1KROHN8sM5OlukX1jSH5A08wZYgWa2Q0T62rpds8spqh3n2Mbvz9gfwMRTQ3ijKIqTcgSPCT4PmV-BpgVHve62lLT4aP5Wu4tPdjPGUGsYpYL59coXXODkOb4kaLCwkzN2xeCA_t88q8yACPglFvIwErqgMlgW4GJQi9Ox6k3zO_jvh5xK2Le-sXEpF7D2DYtlN0ufyr2DRhqVmLXaKYy7gJQ5I-O787UTuSfNxAzgXQhc06TKcXYHxAVfHn_O0liqeB7j5CoXMT7mvzq2mJ_VFuCeD22UOcNBvPS64ltARHW1dJkxGv4sD9c-wDO5Th--0fdvFGkAqnFvlM97Mz3RDDGZ1c4qt_yxzpMISQI3j2lNkcDL9SvxKtkHvYF1cdduhn8C0_ZBN1Y0Oh1JvWkJ_cICcp7Ar_EhGhqrZSQffd5EGkh1qgn1Ji7B1OCddfSgf-NPFcMHprnafmtkkbOCva9SDBnKRzMSsYxseau9uYF-dlABEYbVsClB0Uzi-YdIr_9_u6j9PtPuAFVTHFnSfA0lp6lzld7cUToKnOBs2RZq1pl5OPQp2LLH-jluREJe1MtjH5J-Qksk3N87j5qy8IkqAx_41_kewR5qX7qnBjmuluo5F1DXdz1EPH4Pffu2ddQhQNUTPmMeevfcVxIyfRbifr7unRnr1uYaCyxLEunjFvs2sLbL7EOeGRtMxR551m0NeIuy5ikhTwbRodpudmA2AB7y3ScUXWcO3jrfIRxpdxpMfygJ7nIH158Dzs451hREka1PZgAJ0vwTMIC1Eeat4lZCQeK8I3scxgYaKdI1X5Jaxr0k_ByKTE8EBfyaaSu6NwKAv1c68rnp6wocXYpaCaWuv_zv02dC3T88xRzzg5V03iJ1Ewd6d3Uhh17NUdTaafYe4XHFNgY6iP4tfobYOTeFs__cwkhijgLEuI7GCiR0Lty9U8A-4VTBHnhW3ycrMEyLtu09ewOelkjsv9vsIo_QjGuPbeqAF5rd9aJcx3AJg-53YV4136xJq560bfn497mH41hRgCspJhLPW9JwPytfSY1rQ9WnSTQP20qowngGUj1N8xNYI-vDNkNcYZppiNcR_ePrnyuub0kFm1lY2Cs5jsXJqnMulqPhOCYgt6IJj_B8txm3xhQcNmSG-qJKgi1zdcAL3AD7r_Q48rKbABELRabNCHCGDFjMeK"
        },
        {
            "id": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor#slh-dsa-128-key",
            "type": "Multikey",
            "controller": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor",
            "publicKeyMultibase": "uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA"
        }
    ],
    "proof": {
        "@context": [
            "https://www.w3.org/ns/activitystreams",
            "https://w3id.org/security/data-integrity/v1",
            "https://w3id.org/security/v1"
        ],
        "type": "DataIntegrityProof",
        "cryptosuite": "slhdsa128-jcs-2024",
        "verificationMethod": "did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA#uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA",
        "proofPurpose": "assertionMethod",
        "proofValue": "u0H6L7FBfK9DUASTyT3Ut75mndxvMr5Rr7Hts0Ir2YK-read64JzNqhLFWH0nkBCt9N9EDEkkJHhpJAM2TiGRKs1llvwYlL0zb75A7o9goV02pdXpbnMXRVpwoaf9UZ7xsPfk4dIybPP2Bl8hCC572ppX8LRPT_6p6s0y_zPB_UQalzgIKBMCB2mhOtOKIwRnfrcU6Q7LmOI2DpxbRj3a2m8E1eMeT_4DTLiD4inUlzufYZBAtA-R2-Ps7WnaZCceQqZMWENeLAx-2vK23UYA-eZyYv4crL2lt_yBEPhLS0_0C2YpQ2Yt9Lpcjkgl4kGzzHrcOIkipSqA2GEyqSgC9MTAWv3KdrPP7dkuYneMjujhmWBcXohZTuQF0YTOPTjQ1Idfka4hrnMagY5PkBcwseta2nW5slyeF5xTiVgpab6YkDODOavmqRVfavs_fPo_ZjfVkTjdk5GTUm4mQwhC9QXYhrsSPw4gzYbQfkF2aAqhxMKCFx45nmbFSUBRjnHzagSnqWKzO5VR75oFXc5hUE4e3lNT80Z1GdtXluSVUnIJJnccLPEG2wy3ULGRXTTGRu_NcSmZsiTtOccmKd0pPza5QvQtSG96h7k9ugj0o18MBymnpWy24nWZNmF1TimVOIFxPXBgfEhvnpCcChvk0n3y4hWPudhHr5azgpiXs2LyfTLK9lUzsZ_P_7Ae8kdOV7YqHLNMSajvH9cwYLgkT3RzKllFjKXtAEE0LQhk1qrdpBvtjCdXV3BJ2P4e-G4AKt5C5BQ9Fg5V4YZeVZ5kjt_nQ-nAzSccTSDqUK3VYTU7xo6yw_HTy4C6IL4seG_t2bxtIkUgVxmn7wKsxNEYxtPjePAatmCr6RohimzcuHgl2BN9DVyHyaGM9pknWdevJ5RMH0pj2puYqTXL6Tvf9Ok8xrBFpwB3-OPDER6L4FKhsX6mVQSh6589H1mx5KUXYCrs0fyp0-qux58C9CMaNjZRu7TC01joCGg5dqlqB4BjcUs9cXZ-vCgu_TFlSayICJikMdcWFxiTxesc6rGgVWl0RDWS4kAoLqz6JBLNEUrfh6Ad3vugPZuNAwCY5Iw1avuqiLO079U5vR16-V1oyS1b_V9P-AKn285wc7h2wMxsXDdE995mzZ6qM731xnnGTWAkjNyg7NWisG26odMmEjFOO_GCAQd930ZZsRQQaEGhm8uapwllwpq-gsvZG1EqDur0geggLd2tnHPQDCufvmDfa6SiHsIWh3OOWzUCPuHSo26hKr0xTN1p6wa4hTL2VtA9nKEuDdf_SqzrrLZOBoW6XOltqCDkygZsgaZqrrqh_cv6ff2sXgQh2BF2-G7sSOYYHSsgRHMEAQu5ffAcbSQzjQwGaHO7NPe50cXtEVY9KFrYB7VcdeAbuyfqYE-uhgDDLXMgde4204NRzCgauNOLOXvAGE5LNjLsdwxvfzVL1HcF-Vf5KE80z4DegyDc1W8hQlaUJlsUiu0ROfckofFRLS5q33d_A3QqTIGD19N_TKOAPSKGBuA0110RFkQdNls1k86YqKU9cpOktxEO3Zn90R6NgSKlb6Nz5cUzoUQsNs4lCSrD1n_z_AQRl5OCTzx_Lb31oORsw1yT7FCNT4uQI6jNgoM0sZC4MmfgqBG537Bk8DZooz6WxOovHB4Zy7djV4EgZWhEOryEPo2nvpI6ObVWXtTPIM70x7giNHjoRSxv3HFAsebs0vFlbVA3tdaQ4tOyPVjzwMfpbgfCN77tccJHGKy6aHwO2klqBRaJayk-XMy0LjGvPUw6_irLGYrfFyNzK-oLP3xMnskE0MMHa3B_EPXvKiZ18RawyTXlr-LlFrHZ9XJSLKJG9yrn5lYiUIJu5p2p2x2ryjxXafdvmBEfRsILyh3_SecFn1i8HV7QM1_aJlMc09ce7rTeuoGs3zgZZsiJoU53c1DyFwkj25alxwA4r5ttW5mLCAS3_GI9bDVua7iVmOEIUWD6ywyH2hBZbNGC1Pgs-1HNlo1djh8H_YVXZA2G2KzKdMAlw5uquwv4kzbIrHrW0-T1phiEu2inJvUVGAC8Riu1lqPA2ZvEWb6TLI72jEnSS9AxMwZ3dxTk2rlQOLkLQpRGyeKR2KuUsbbD5lAI6_QsBoZT92X8KP3FQ5Ws5Nt0FAIdQpiAoEYzu13jwvoBMax5JWlX0zd1dH9szWZiFUMyUhsRwq5MGKpnck4QtmU3JTfytueRsX3xPe70wG3QeoIDg4DmpHODd02zVwHLEOe11ejtCi3Yrrk-7UWjiKphd8BdvZ6iVTL7LsWNOFrKZDnYMmKFX_erNv5D_rZ66Hwh5FxVzlspY4FRf7DwzC2vVCBNWRSw1WorsULhjD77nlTuUtt0MuajLgrw_UwcSYZObVOt641Skgs811DSE07Au-1KDMrJZ4MYTezY5-Z-4YyMnHZrW6Klpkn8GH_SRtPaNrQBzkX8McG_x9lH4HP-c0PHJcE7V_XqAi1g6H6f4tf95BJQlxOqwvTmi7U-9_QzzkNmWY4Cm_wTZj1Da0W37PgWEtpENkMC1Br5jBoTsqfm2R16_WPIguXiAaxcImJhh2VpNdVVU14ts8clnI0Na7lGG-mr8Xu8QnL8tixlwHtfx6MOHF32YQk0DFMtLlBqxCDM8wil1ABfcs-OyaR__OuzkCJEhxpFYE8BlYvOZpPHMwux9SmUA8kWJkWOsc4lgSxbkTAfDKB0RiJyRYdQOyVLfRHOyjV6BRA7H2KulB43GrBweKIWwWRiCxBUmH5JoJ40kBhyTB04Fopf-uyYQ6ZlafZH6Ay0rzDNk4i1l-JKB1QCdtftwJId5cE_SeAg00FpJHkThlC_Lr8rst5njaWpYGS0Gr2iEboZrcdEjAmCgps97M5peYkhuFq5cQovm-Yj1diK_WRnC_6fJhGnXT35LKLmw3lpac_Hjc1aFYs27q5QPq31HVyVoQGn8h72fB16RBPyZf-a254MYujAFijHnErE6h0fOf211D2i9uSZ_yMJ5Wf_RSEvzWyazM0va1dZa9tgNFfBKy838DQHVSJ72KU_Ig4cDVxutTYXnJdS8ZPhOJGixWSTAl1uEmlzMTdtrMp6QEW-WPe7C6IvSuRUfCJcnE8M2To314MimSiMXPPeAJL-Bl5B7JluUjzuvZ2NRJJBsqOgVppAentKSau7eNiobjwop4uZIIf8-bmZHwlM9wC2w3Hb0me-kitQF4kH9Tq-Niy_r_Mo9ctrsPb5KMHx6RIIGb_TKl4XjokwEQhGAhNs3dtGq3hiaLyoyd0fAYk_oXUPjL8bSdsOleFed1YA2uo9VvCpBqmAXgSV-m9Cv39uyJg70dv4jb1xkebfV5HCsh0ImTBytrw0Wqbno3aWqwCQJrZbv73B-DZkgaWVbsMB8p_85sXeDvVdxy-eXNnGDosO8I8hI7SSa63OvtPKk-l4DSAbBUWV6QZXKf7eu1Odi3onK63kWUmsLnhmW5N40nHi_NEW_sxKYnw-mAoJditXrkUnShgHa76wKnHKVE9DdeUr75E_cp8BtRQvlozDnCLwlJ3-dysNEY3xDS-RSmeAWDUxu9kWjSDLXj7ESWA4pV2d6Mz_YVE_sAK8rfoSQtgmeeu8-FufullrGB5vVyNHZ5V3V7LQ5XNM_YLCBefvyvBXRamZ2wfmz4qtqstS_FPGat7Hu7FTlQDw2SjDS9x01jK15OYodD5WCW8TzUv3xuqAPKUtfM3jPAOOYRx89H4ehOa1TZi8P7PNb5BPWc4FLw7MLRA28tiGZMqZTevXaexJS30buLQYxijIk8ju0hi9wYLXP0G_aCEq_0WMM1X1Diyg7RLxrq9WTLeuUUg47zCrMk5eG75Ob57jQM3aOT7Nx0bmBmYu-Wlg7BPnfSOeYr02pOjX3702Vb04dKtKIM-m_PoRw2cqox6RkKhPDu0UEg0wiKq4f8Ef1gxIAShYnlqAh2EHPsPLF_waAEdGVLXrk4SU9lBFBb2tVYblxbZ5oNcyjPXDqQEjn_ucporT2m5BPYtdMoDzbR7q-XwHTyAihDYW1XMjmfFXJ6zzQvi_De3Jbn3fJKaqBLnuVJHtKl59h6_8Q8X9RupgnWjmpeQIzr_Ol4jchl56u46zgmpDc5zrlWBKaCFp6q21N2lq-499htx1MIJHuw8DTSQ_HLB-WpNIBkiLVWK7ZAscn8co81T2qBYvoNHLgnn6b35lON6_Ai-D5vRTrJe2UsAF8pBfJPAuD_B6hm0c9m4hhCboSCquKF5x0kDSNdQl2hH4aQbOPPKduYSSiJHfdtxNfaFUenBcG0EA1iSPro8XsrTSiiD5vUd3AQHwia4AQPLhAc3o_T0mTPCvnjF-kIH8_dplPlOni704UJEbt5AfXLuc56bsHLu64f6zYIUpBQ-fssqbsRfhuVHW6vHQHy6fj_xt47Tdn-qhDCG69moDvRPhjwz_YYT-RWS9RSFYVep_CjHYD4B-gevwakNvw4Cn5iagy92DItssYBlm_zPGXbr1CH16TYLuGUPZc58BxItCcYz__dojWLdWqYdJGe5u8i6n-hWhCVXVA0vwF9EAGF6wvUl7JLvFxWdgv0Wto-mL2e4EtyurZyA_KN2oky4UT8msS8nd2hCDXDjX86YXrOcYN6FWxQ_SzHLzKMallulkMB7SwMOVsONwoUIOF_I0XfCVPSQQ0lmDm4VJLaQhHcAPalVCVyCM9PyVzJMTDfsdlm3IZ9ogWK8ph0yEenrfCYH9Y08phQ_eo2fKlx0qIt2VzJ75Ejmghd0YUkZ7PglxTyQC093-ebiX6y99iXiwaLrEltwIAbaX8s8B1fvpZ28Wxaw02uyHeb4fd_v4uSSMWfY1N4r18fgOTwWU1s3F9JodxGiu9FLJZb18P7FU3p-oWt8_k5_zP0Qg5Rs_zscHw3Cvtri52uyFHScxGUTDElCjNrjwDMJKjsvdS7hwssv2usUSBLYoJq6TUzDa9AlZozplZv9bfCzT9SFDpNAShzvKl2YYKAvp4RS8nzlAnJ2cOWp1MvoxDt2wo0DuPsAjeUGULOxqvbbU-z0TUwWENTnIpG4luVlWD_-9Ig8UXeRZopI7ggvGuzlXcKTN4pi-GeYFWEtKQaYKyV73YgLG09SyoiD9kBy3DkE-lgcUO9v-JVNOX1AoPJSGsV3JshmR_LFE7z4QlvB2ozbqkyHAetxG34PgZdU2SFlav9sGaB80BCTiES2EKbaPuDys_Y9b6TkeiND-GXssEBXEp0p3FugJ0t4rnI0pI-QBhyCCi4WzVbdb_yhV2zdzfm9uW85m1CL64ODOaYkOAj77P38_C0q4naNwe39ScxJXMHBER2ymN-4w3olhcqtKei9uBrxNKIdR5a6WySDqKuwQ1Z2KEyHnP5L31U39-VcVRZmDNCjI5Yoyo-sG9KVxks8DHeFXy-7ZzCJ8xRRuARhjhQdf1jKWWbdZSrk7pGloOHEhGRF3gT1HQB9PXbo-652zj414yuwUxOp7630FQ2ZK8cGuLqa2dj-i8CQz6lhIlo02gQ7IZA4yGG7QK31fSGmx3Ia2P3bFqwbRFth4WQCjPnyP8AwHf7Z9MRKH8YGqvEbG5kiF19zYpCMZ_lN4YQXArD8RQQr9U278KnO1r_WeLB4Qp6uBCruRndOY4D2yrTGT8vEPG9GeuTVg_ya-6OiMNFhDFHdR0PB-jJ3kmMqv6vXi_bM7Z8w_FpIuOn6obXL4fEirqlwtTHBNXQRoDdCt5pK5bfHnAEaQDQrRGTPYZJmfIcNKBez-Co7uoZjw1L_AZvfWHTiCZiVQ9Qs-6MzB7JgLsPYt3jgDZsgzsUo60ll1XcYP5e6zAYJBFGKPj3m00wgEXI-CkQZdOwQXWlqyxjSjkKeVyDUSVWVJhXxrb1iI4kgKdbetSamFysSUZUQoeiEdtBbR9k96tYpdkpqO9aLLZ1k2q9sP6ih9q3MOnPbvu2Axy54RgZvaPmBX64pOVa6mUyOCmtuESctndVdgsWA_JgrMZXn389VdFFpgbZ0d4p1DloY7IhYE3gWhNvs0hI4Q2_oD6k1Lpw3dOVu6EuASEi89sjeXsVsSBW3BCuQ9f_fs94RY9qZ4uM-ym0trcy87ZafufnYLmYbKsw6kU5GwYhgINnhr-xphUMODlMNgO9cdHBrHwuf2_TYdX8plgLRh0nZbFGX18wvB5w7w-Q_3fw_uelHzXFd9Ta4l43k1TzwFVlrFVjYLu84qRMv7l7uowEz2Pvh4oD0TeFQ8L0eN0xH7xYR25tsAB9ULK_kGbC6MqJNVt1fjBMZm7EijkUyCDaOqr9TaxFwrDCTH_65JQ0M0DZjPixSghclEu9EhEZe-oGXTxBELW4ph0ga5bXnDFIIxWvDZOJ1TzWfH8M-uiqh58nYdfUSxzHWGBsz1q2y-SdEZ-UBN6Vt0Dg0UU1N75YBrWuyPeG8rlIZbIXHHecR91R7M6_6iirVKvqLpQ6VNZLVsy74OynzWM_9PtEo8s1rgV7dKEoUFXqSfmc4Qx4SdBGjqpYgocH9eKRTzt9aKoyx41ade_embUfRmteM2ah0NzNoKOo6D64-XR5oc_dIgwnf7C3kUWMYPGqrS1iy0uu7Vfb192cNGAO5I7dU0nYNFsVAp02W3Wyk5JNhZU0iZ51CVR66KD1nURGxMdWQa7QFSArNKDJLV5kgZxkJx9L-dFjLxMOEL1B4RzeEXaUvhARLzrbgfFoalbEjQskamEIRbfJlsSn35b1IBZUeVmLp6VgMv0NclRMqHuLJ_rPVgnZqGfEYEQWgcy1J3RFCm9vBKEsoay7rd3Mx41SYK6wxiHtni1eFtUeTLk3Q-SVl4Gqy079BCCYLlyKb8ZfOEg1ubnsWtmjaAbx8Lq72qfPXE8xuO2dYHCqm4RO77gZ_xjGecyjYhMt--zF7jXLts5ow02lswoEKeuzjzbVKjIM2VFSsTJpVmBJbMUwr-ceXdQJ01-1vCvYzo9UpRgAbL2QzaDzzRSjJDHHFS2aDo6dqnOkRuLRMcDjneGgAc1Ov9VwannvHGvDkfonLuIm47joIXn6auIBA5LfQJ4L1toBHOrlo-J_M_ZiA5BFRpTyhT66o_D8z4u0gBUWxAWnyfgNPMKXljYN98lsv48CN1_-5Bs7AH0-Zat_Y_38zxEWRYk0MZOS-OsFBnkU1JhlGYK_J13pIf7m239JVXEcwEysNwEzFfCOIQdUtRbica-E2i2JzeC-C6Zgxo4YR8QwwlbF15Nq81AmxJxjh8vF8YOSKH_GQPArWMXfV0s0UJanovkO3-xSqYAXVM7z-tjexj0LE03YUA1Vy7K4P5jwtXVFLdbyPSZZGSL1_t_Uuo0-h3qPg0yWtq7jW5DB3Tx09WoVkgJGcBTBgETNbpmvlpkxHj8D-Ksgh8d5q6c-nQYY_BGRc-TLQkIk3o_NRiic-CDW2Zx8IcmdsL5sCtXDGVtuVi1pnxJJ3hczrwhi7Piz5jaFlVQxAvPn9wVrkco4Tqf1yz2jO4VtXK4HUdBd2Mtww-014LiYEvaxtuMOTMdiQnRmcyv5OAdScw_-LP1vV1BY8f19LlxB0bZjddtitPOlHcoa5QM-_maEklIUK7sfQfRdHdnVCKFoTNDJLFWgZqPnZlmWxvLi9YM-5-8ZrtPSuoL0_r15b4tPS9kTdz-aMPCTCQH5RbybaYOPzh7QEpFZJWEQZNErnyjY1H8eq-8G0CRD8bGuiDpjd4XaQUBr_osdFhnaIbDTfCvD59g3lnaoduy-bFU8rD3Cj3Y6u9eFha88CmhVesQVC5csfRGvrn2kj8LyQfMaBl7q4ezAVax6TLOzwHOeS2Y_HoqDDkh_GDW6DgDybqfeAnMvKuEKPxPK4PB2IS0kxZhMWCJBBcTwJMyt1xNVY2S8krtGZButD82LN27Lam3RdHOxs8SAfq1fJkmDeGwXaNTTkvu4wDsCsJWVcnUy9m-fAwCAO_-6bsqPatusa-e8j4Xm8sVTXn9Tg8y1mqXLtxOqm3UsSWgvxkm1U8WjnTlEBrztSiydyxkn4O_M1tdIFlhccCmF1uglzHHt5pwfy1zQhrFPfZeQumopYLJESX5XNO8-SRlU56jbi5408Dow_tpjsy6Py72HNx8slbyd0qZI4mYwebbMDeKdIOHviullsa-MinsnkW3WnBNeABG8__rBOZ2swY--Fe-uQKrfkCgd9IRQzJG1NI44_eY9iauybgh-oId4hHdIbmxFNIWJpc_sIe01u-7Z-qAjUDIDwbbhPLC8fBu1Df5BbrJuseYRT8oQfIvzmAUUBwzOwnv-vQ-uzTvI5AeXFUK5JlVGVRzDNzYkdZPjvFKFoDeSL7i7oxgZDtjzgb2oZKv_BUGXF7PsUJwg6ze1v2cq9tWRsNcvEiq0DYZfMY9kdDzuqcEBEhmeePbhalQXuX0eDNGKQneujivHKKL3sFx-TJY0uZtqqYQOuzFVM_O6Kzp-jNS5YNtzdi8LHzY3S7NV8r4icIuixXVHBU91yUQNcBcuFHM0yJ-xQaRESQ6_CPXc9bHQrquHSGebxKrauFtPHKGTrCQtmTfgfVJifm7o0lTR4zTIH2P26gtK8D5cjz_XsLFFNZLstj7YgPGZjS-mWT0PzkNGbR8GYJRn3YSAo66ffbQ9ARrIsZwSQjrkZRoJS79VKfGo252QbQwmRfvTYDw9So6DQaKGoF8lLcX9HvAiiq66c3f-D-kNrVlTJPylR6Mru_vr5xGSS9HrnRM6ItfJm6YgVaqUXslkO2eWql8S_htGEY78dzdjieZSgAQPLnZ_d75xcC1iXssCgfQPhKFuLjcK62DIx_vKnTThDxp0b-xQIay6GI9GU50IoldSiiDxA6PRrhVntnqSgahlgI8RAPLvqtDU86wd1it2ESsOJfnoLdIOliRempsxbiqCTUXOm10C1IjKGuruQk3mv5kfdUZGYCx4iBXiOz600GlCKF8fRLlyP_orjZhELSLqRn1nVUpBElFXXXqGOuhE3mXpct-g6NAjywqX1w8AbWz8tWKtF_D_vg-B3bHECrVX7LHy-WMlex3cWH5NMvYPUe9tc4i9VHRy9l_NTaIgmodYf1UwOPfeLIWazO7mVqeZnLOHlfyfKhhaNk8DYfq_qbhEEer4jz2tD6M5fch7mxRgLPlYicvcrluyqfZUyV-BR5sZjKjqfWg44vhdu6vDkiLuDPfgTQkUGa5PYm0vihzn0JckEzXKcFj8qbKKs9MtGu39Sg20ttUx-zSnEKcNkvVYzStlH0oa6HRqFQW3Par52RVRDaKfZpFC648oQvrGh1j60XrPNJm7L73SAm13CUC-X3x2s-pSwGhplw7aKuCY_0hUq_XqNvbE36jt6YoiWmr9OdomoCDWeTIFLdxmwATtnbeKTME89ZNMIwI0CDyGSiUJF7PdrEMBxhcxuTBvJAZlLvYEgNbR0j3y-qr4HwfnW0x0rJ6WdzNNMqom55cSElheYn9LJzXKfJhxGwwB7XD1cEv38U1YvEkQky526pJRJFiQ8lhQbyOdWwbaIXwYrdkldHhwFrMzKV12tah1Dl287LejEGbewJzORYbHksMIGctzY7HBqBGTQqrS_1zTUCOb6YMY5-AzTGb0vEUht1vdb40r8oeG_4QADtcqGDA-tqCGbIdiVkSSnsY2_zzml9Ac8dOtwlVb8ZSbsjStC6vKykmM3uVpUg2dfgr0Yw8DoDTqn7d0mBlBoXUCTVLzRBTl8nfUwfrzgHXafnjb10ecEiC_g82Sx_eh8sWPmUy0WFSIti7uWoiykP_MVbPhSpl7Lzu4OpO9C1xFkWwJ6J5_CQhfQkIeJh-HVFa3wtVYS6iUNkU1P8KraEdUY76AQprZkYHQyzeKltv8l9FI1Iq-ncEDH_A6Bw9OgqsAbKdCqXaEaXwGIwH_nX_2zvg89NUKCsi7OLlB8tfjzeFlusrTQ9N39LcFGA_HFnjytNI2aia4x9FkS648DdjKTtbqVjDLZO6bzs-AN8RwOAlZQ9ILc2NCG334bQYf-yDn60UqZGsRKHc6GHyFY602ygqrrJGY3-ou8e3ktuqfWwdHSts4fLac3Nl8LZpJFwCk_v4bdnE2Kf41wkyzKOvxxSvvH_xj_AX0an8gO-A20RDTyvtD0tWy5SgStGYzpqGYf4zJV_xXD8iY1c7A2-y9C5bOsEOptPRVbNCLDBEOpn5ZtRqQ_1QGm8AF_oyinNAIMPQ17OVc-Eeg9SgdecxIVp_d6IBdrF2dYO6QsAUzl-VQUfiUqfw7JKaJiXfFLbfdKClK_1k5jaSSI2gr-CnC_q0wsa9X11xwONJhROCckQtnn3ALFS5SWZUf7M4rNjxdagvYCSWksqIO0hsga0gmzWJE-k1d5013vWLoK7DAmkm0xV1LFOEXGpoBwmzHcl0-RPHiJ_Xaq4-MEVQxmB5gPdUL6_n1alfEt20ywhsI_iA1lAwWFZubS3aFkPcMAet2s",
        "created": "2026-12-10T17:18:46Z"
    },
    "publicKey": {
        "id": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor#main-key",
        "owner": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor",
        "publicKeyPem": "-----BEGIN PUBLIC KEY-----\nMIIBojANBgkqhkiG9w0BAQEFAAOCAY8AMIIBigKCAYEA2x5EHStiMCezniTsgZMx\nz6lr/I0t8jZCuUn8d1LWoS7svkM/vUFhlmMA5o1P0lZS99WFMHVHqGO+3mgxchTy\nstcLDVvEFepO0f2yqUoK8BKYSY6Z2UCdTzsQR5SQA3zyR78vf4oly3WnD36CIc78\nceuI3G3rdYi96T/ZRLwAqxzQSST5uI2x6jwwoRep5+/gXhbzKBszRqXasDC0+AtG\n7gT0Y/JBIargPwZsLuhrE9dEYgdDATE7dpbvi6RsGzTOExVBkHOAXMlD2AZnJsfR\nP2Tf7h624gS/tFoQ0WV7/Xi8JfLIVp4LYezlDbWfUAxIam4jZBjAboc29LySaDZg\nGOo2oDjtlojSM9Ljm48fbEineJvbbVH1wPxOQ2qboQrEGBo7wRKBQOi3UcTlGkcs\nX7H8rqauopxUePkqApEhhsAW3eMKcBNvN/Aj5klW0MPoyoBC3KB4sfbOXS7xCq4l\nbZBDoUTDK5gAYfeuhEuv7K5vSEbEQTrqDNUhWDIryGAJAgMBAAE=\n-----END PUBLIC KEY-----\n"
    },
    "icon": [
        {
            "type": "Image",
            "mediaType": "image/gif",
            "url": "https://a.localdomain/.well-known/apgateway/did:key:uoCTC-Y_OAUEM1l9SQb-Mkxd4ux8Xu0P-T1ajDNPiTEs9yA/actor/icon.gif"
        }
    ],
    "manuallyApprovesFollowers": false
}
```

All portable actors have RSA, Ed25519, ML-DSA-44 and SLH-DSA-128 keys, allowing them to interact with actors on a wide range of ActivityPub servers.

In addition, portable actors carry an [FEP-8b32](https://codeberg.org/fediverse/fep/src/branch/main/fep/8b32/fep-8b32.md) integrity proof, allowing other servers to securely determine which servers were "approved" by the DID owner.

Moreover, all objects and activities owned by a portable actor contain an integrity proof, allowing other servers to validate their authenticity and processes them without having to fetch them from their origin first.

## Delivery

When tootik receives a `POST` request to `inbox` from a portable actor, it requires a valid [FEP-8b32](https://codeberg.org/fediverse/fep/src/branch/main/fep/8b32/fep-8b32.md) integrity proof generated using the private key that matches the DID, and ability to fetch the actor, if not cached.

tootik validates the integrity proof using the public key extracted from the key ID, and doesn't need to fetch the actor first.

tootik's `inbox` doesn't validate HTTP signatures and simply ignores them when the sender is a portable actor. Other servers might do the same, therefore automatic detection of RFC9421 and ML-DSA-44 support on other servers ignores `200 OK` or `202 Accepted` responses from `/.well-known/apgateway`.

tootik forwards posts by actors that share the same DID with a local actor, and replies in threads started by such actors.

## Following

Processing of `Follow`, `Undo`, `Accept` and `Reject` activities follows the 'traditional' semantics based on actor IDs: if tootik on `b.localdomain` receives a `Follow` activity for `alice@a.localdomain`, it ignores this activity because `alice@a.localdomain` is not a local actor.

tootik performs [FEP-8fcf](https://codeberg.org/fediverse/fep/src/branch/main/fep/8fcf/fep-8fcf.md) followers synchronization for portable actors, assuming that other servers track follower<>followed relationships using actor IDs and not using their canonical IDs.

## Replication

tootik forwards activites by a portable actor to all actors that share the same canonical ID, according to `gateways`.

When tootik forwards activities, it assumes that other servers use the same URL format: for example, if the `inbox` property of `alice@a.localdomain` is `https://a.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor/inbox` and it forwards an activity to `bob@b.localdomain`, it sends a `POST` request to `https://b.localdomain/.well-known/apgateway/did:key:z6MkeYiK4g8SxkweE4SZvshR6LpJiKx3c2drXz5rBYMV4P7z/actor/inbox`.

## Limitations

* tootik does not support `ap://` identifiers and location hints.
* tootik assumes that activity and object IDs don't change: for example, it assumes that `Update` activities for portable posts preserve the `id` field of the original object. This matches the expectation of servers that don't support data portability and simplifies the implementation.
* tootik provides limited support for fetching of objects (like posts) and activities from `/.well-known/apgateway`: replication of data across all actors with the same canonical ID is primarily achieved using forwarding.
* The RSA key under `publicKey` is generated during registration, so different actors owned by the same DID will use different RSA keys when they talk to servers that don't support ML-DSA-44 signatures. Therefore, servers that cache only one RSA key for two actors with the same canonical ID (which shouldn't exist) might fail to validate some signatures.
