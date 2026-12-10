| Test | Rule |
|---|---|
| [TestWrap_SealsMarkedFieldsOnly](../tests/columncipher_test.go) | a sealed field is stored sealed and read back plain; a plain field is untouched |
| [TestWrap_RefusesAFilterOnASealedField](../tests/columncipher_test.go) | filtering by a sealed field is refused |
| [TestWrap_ReadAllOpensEveryRow](../tests/columncipher_test.go) | ReadAll opens sealed fields on every returned row |
| [TestWrap_UpdateFieldsSeals](../tests/columncipher_test.go) | UpdateFields seals updated fields before writing |
| [TestWrap_EmptyStaysEmpty](../tests/columncipher_test.go) | empty values stay empty without sealing |
| [TestWrap_PlainValueIsAnError](../tests/columncipher_test.go) | reading a value that was never sealed returns an error without leaking the plain text |
| [TestWrap_TransactionsSealToo](../tests/columncipher_test.go) | writes inside a transaction seal marked fields too |
| [TestWrap_NeedsConnAndSealer](../tests/columncipher_test.go) | Wrap requires both a non-nil storage.Conn and a non-nil Sealer |
