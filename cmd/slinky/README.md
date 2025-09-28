
slinky: AT Network Sync Demo
============================

This is a proof-of-concept tool showing how to dump data from the AT network.

It uses the relay's listReposByCollection endpoing to enumerate which accounts
are relevant to a given collection (record type), then resolves account PDS
instances and fetches the relevant data.

Eg:

```
go build ./cmd/slinky

./slinky dump-record com.atproto.lexicon.schema

./slinky dump-record app.bsky.feed.post
```
