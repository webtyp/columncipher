package tests

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"webtyp.com/columncipher"
	"webtyp.com/model"
	"webtyp.com/orm"
	"webtyp.com/storage"
	"webtyp.com/storage/mem"
)

// reverseSealer is the test's Sealer: it marks and reverses the bytes, so a sealed value is recognisable and
// reversible, and a value it did not seal fails to open. The real one is keyring/frontend.Sealer (tested there).
type reverseSealer struct{}

const sealMark = "SEALED:"

func (reverseSealer) Seal(p []byte) ([]byte, error) {
	out := []byte(sealMark)
	for i := len(p) - 1; i >= 0; i-- {
		out = append(out, p[i])
	}
	return out, nil
}

func (reverseSealer) Open(s []byte) ([]byte, error) {
	if !bytes.HasPrefix(s, []byte(sealMark)) {
		return nil, errors.New("not sealed by reverseSealer")
	}
	s = s[len(sealMark):]
	out := make([]byte, 0, len(s))
	for i := len(s) - 1; i >= 0; i-- {
		out = append(out, s[i])
	}
	return out, nil
}

// note is a table with one sealed text, one sealed blob and one plain field.
type note struct {
	ID, Doctor, Reason string
	Photo              []byte
}

var noteSchema = []model.Field{
	{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}},
	{Name: "doctor", Type: model.Text()},
	{Name: "reason", Type: model.Text(), DB: &model.FieldDB{EncryptedOnDevice: true}},
	{Name: "photo", Type: model.Blob(), DB: &model.FieldDB{EncryptedOnDevice: true}},
}

func (n *note) ModelName() string             { return "note" }
func (n *note) Schema() []model.Field         { return noteSchema }
func (n *note) Pointers() []any               { return []any{&n.ID, &n.Doctor, &n.Reason, &n.Photo} }
func (n *note) IsNil() bool                   { return n == nil }
func (n *note) EncodeFields(model.FieldWriter) {}
func (n *note) DecodeFields(model.FieldReader) {}

func open(t *testing.T) (raw, sealed *orm.DB) {
	t.Helper()
	engine := mem.New()
	conn, err := columncipher.Wrap(engine, reverseSealer{})
	if err != nil {
		t.Fatal(err)
	}
	return orm.New(engine), orm.New(conn)
}

// A sealed field is stored sealed and read back plain; a plain field is untouched.
func TestWrap_SealsMarkedFieldsOnly(t *testing.T) {
	raw, db := open(t)
	if err := db.Create(&note{ID: "n1", Doctor: "d1", Reason: "dolor lumbar", Photo: []byte{1, 2, 3}}); err != nil {
		t.Fatal(err)
	}
	stored := &note{}
	if err := raw.Query(stored).Where("id").Eq("n1").ReadOne(); err != nil {
		t.Fatal(err)
	}
	if stored.Doctor != "d1" || strings.Contains(stored.Reason, "dolor") || !strings.HasPrefix(stored.Reason, "cc1.") ||
		bytes.Equal(stored.Photo, []byte{1, 2, 3}) {
		t.Fatalf("stored = %+v: doctor plain, reason and photo sealed", stored)
	}
	got := &note{}
	if err := db.Query(got).Where("id").Eq("n1").ReadOne(); err != nil {
		t.Fatal(err)
	}
	if got.Reason != "dolor lumbar" || !bytes.Equal(got.Photo, []byte{1, 2, 3}) {
		t.Fatalf("read = %+v, want the plain values back", got)
	}
}

// Filtering by a sealed field is refused: each seal differs, so it would silently match nothing.
func TestWrap_RefusesAFilterOnASealedField(t *testing.T) {
	_, db := open(t)
	err := db.Query(&note{}).Where("reason").Eq("dolor lumbar").ReadOne()
	if err == nil || !strings.Contains(err.Error(), "reason") {
		t.Fatalf("filter on a sealed field = %v, want an error naming reason", err)
	}
}

// ReadAll opens sealed fields on every returned row.
func TestWrap_ReadAllOpensEveryRow(t *testing.T) {
	_, db := open(t)
	if err := db.Create(&note{ID: "n1", Reason: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&note{ID: "n2", Reason: "b"}); err != nil {
		t.Fatal(err)
	}
	var rows []*note
	if err := db.Query(&note{}).ReadAll(
		func() model.Model { return &note{} },
		func(m model.Model) { rows = append(rows, m.(*note)) },
	); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Reason != "a" || rows[1].Reason != "b" {
		t.Fatalf("rows = %+v, want reasons a and b", rows)
	}
}

// UpdateFields seals the updated fields before writing.
func TestWrap_UpdateFieldsSeals(t *testing.T) {
	raw, db := open(t)
	if err := db.Create(&note{ID: "n1", Reason: "viejo"}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateFields(&note{ID: "n1", Reason: "nuevo"}, []string{"reason"}, storage.Eq("id", "n1")); err != nil {
		t.Fatal(err)
	}
	stored := &note{}
	if err := raw.Query(stored).Where("id").Eq("n1").ReadOne(); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored.Reason, "cc1.") {
		t.Fatalf("raw reason = %q, want cc1. prefix", stored.Reason)
	}
	got := &note{}
	if err := db.Query(got).Where("id").Eq("n1").ReadOne(); err != nil {
		t.Fatal(err)
	}
	if got.Reason != "nuevo" {
		t.Fatalf("sealed read = %q, want nuevo", got.Reason)
	}
}

// Empty values stay empty without sealing.
func TestWrap_EmptyStaysEmpty(t *testing.T) {
	raw, db := open(t)
	if err := db.Create(&note{ID: "n1", Reason: ""}); err != nil {
		t.Fatal(err)
	}
	stored := &note{}
	if err := raw.Query(stored).Where("id").Eq("n1").ReadOne(); err != nil {
		t.Fatal(err)
	}
	if stored.Reason != "" {
		t.Fatalf("raw reason = %q, want empty", stored.Reason)
	}
}

// Reading a value that was never sealed returns an error without leaking the plain text.
func TestWrap_PlainValueIsAnError(t *testing.T) {
	raw, db := open(t)
	if err := raw.Create(&note{ID: "n1", Reason: "texto plano"}); err != nil {
		t.Fatal(err)
	}
	err := db.Query(&note{}).Where("id").Eq("n1").ReadOne()
	if err == nil || !strings.Contains(err.Error(), "never sealed") || strings.Contains(err.Error(), "texto plano") {
		t.Fatalf("plain value read = %v, want error containing 'never sealed' and not 'texto plano'", err)
	}
}

// Writes inside a transaction seal marked fields too.
func TestWrap_TransactionsSealToo(t *testing.T) {
	raw, db := open(t)
	if err := db.Tx(func(tx *orm.DB) error {
		return tx.Create(&note{ID: "n1", Reason: "x"})
	}); err != nil {
		t.Fatal(err)
	}
	stored := &note{}
	if err := raw.Query(stored).Where("id").Eq("n1").ReadOne(); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored.Reason, "cc1.") {
		t.Fatalf("raw reason = %q, want cc1. prefix", stored.Reason)
	}
}

// Wrap requires both a non-nil storage.Conn and a non-nil Sealer.
func TestWrap_NeedsConnAndSealer(t *testing.T) {
	if _, err := columncipher.Wrap(nil, reverseSealer{}); err == nil {
		t.Fatal("Wrap(nil, sealer) must fail")
	}
	if _, err := columncipher.Wrap(mem.New(), nil); err == nil {
		t.Fatal("Wrap(conn, nil) must fail")
	}
}
