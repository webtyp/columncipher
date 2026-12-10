# Architecture

## Plan Tagging

`columncipher.Wrap` decorates a `storage.Conn` (just like `changelog`). During `Compile(q, m)`:

- For writes (`ActionCreate`, `ActionUpdate`), `sealValues` copies `q.Values` and seals any non-empty `string` or `[]byte` column whose schema field has `EncryptedOnDevice: true`.
- For reads (`ActionReadOne`, `ActionReadAll`), if the read projects any sealed column, `Compile` wraps the inner `storage.Plan` in a `*sealedRead` struct placed in `Plan.Args`. `Query` and `QueryRow` unwrap it and return `openRows` / `openScanner` to decrypt those positions during `Scan`.
- For transactions (`storage.TxExecutor`), `BeginTx` returns a `boundTx` that performs the same unwrapping on `Query` and `QueryRow`.

## The `cc1.` Prefix

Every sealed non-empty value is prefixed with `cc1.` (strings are base64-encoded after the prefix; `[]byte` values store raw sealed bytes after the prefix). Empty values stay empty. If a non-empty value without `cc1.` is scanned on a sealed column, `openAt` returns an error naming the column index, never the value.

## Why Random Encryption Forbids Filters

Each `Seal` call uses a fresh random nonce, so sealing the same plaintext twice produces different ciphertexts. Filtering or sorting by a sealed column would silently return no matches, so `Compile` refuses any `Query` whose `Conditions` or `OrderBy` reference a field marked `EncryptedOnDevice`.
