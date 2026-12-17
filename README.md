# webtyp/columncipher
<img src="docs/img/badges.svg">

Seals the fields marked `model.FieldDB{EncryptedOnDevice: true}` in a `storage.Conn`.

## Why This Exists

A stolen device must not expose clinical or personal text stored in its local database, while the server keeps those fields readable so the clinic can always read and hand over records (S1). `columncipher.Wrap` wraps any `storage.Conn` so `orm`, `crud`, `dbsync`, and `outbox` write and read normally without knowing about encryption.

## Before You Start

- Fields to seal are marked on the schema with `DB: &model.FieldDB{EncryptedOnDevice: true}` (text or blob only).
- A `columncipher.Sealer` implementation (in the browser, `keyring/frontend.OpenSealer`).

## Step-by-Step Guide

Wrap the device's `storage.Conn` with a `Sealer`:

```go
local, err := columncipher.Wrap(idb, sealer)
```

- **Refused queries:** filtering or sorting by a sealed field is refused, because each seal uses a random nonce and would silently match nothing.
- **Unsealed values:** reading a non-empty value on a sealed field that lacks the `cc1.` prefix returns an error without exposing the stored value.

## Documentation Map

| Document | Contents |
|---|---|
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Plan tagging, the `cc1.` prefix, and why random encryption forbids filters |
| [docs/TESTS.md](docs/TESTS.md) | What each test proves |
