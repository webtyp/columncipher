// Package columncipher seals, in a storage.Conn, the fields marked model.FieldDB.EncryptedOnDevice: a write stores
// them sealed by a Sealer, a read opens them. Everything above (orm, crud, dbsync, outbox) is unchanged.
package columncipher

import (
	"webtyp.com/fmt"
	"webtyp.com/model"
	"webtyp.com/storage"
)

// Sealer encrypts and decrypts one value. On a device it is the person's keyring/frontend.Sealer.
type Sealer interface {
	Seal(plain []byte) ([]byte, error)
	Open(sealed []byte) ([]byte, error)
}

const (
	errNoConn     = "columncipher: Wrap needs the storage.Conn to seal"
	errNoSealer   = "columncipher: Wrap needs a Sealer (on a device, keyring/frontend.OpenSealer)"
	errCondition  = "columncipher: a query cannot filter or sort by a field encrypted on the device: "
	errPlainValue = "columncipher: a field encrypted on the device holds a value that was never sealed: "
	errKind       = "columncipher: only text or blob fields can be encrypted on the device: "
	sealedPrefix  = "cc1." // version mark of every sealed value; a value without it was never sealed
)

// Wrap returns inner with the fields marked EncryptedOnDevice sealed by s. When inner has transactions
// (storage.TxExecutor), so does the result.
//
//	local, err := columncipher.Wrap(idb, sealer) // idb from indexdb.New, sealer from keyring/frontend.OpenSealer
func Wrap(inner storage.Conn, s Sealer) (storage.Conn, error) {
	if inner == nil {
		return nil, fmt.Err(errNoConn)
	}
	if s == nil {
		return nil, fmt.Err(errNoSealer)
	}
	c := &conn{inner: inner, sealer: s}
	if tx, ok := inner.(storage.TxExecutor); ok {
		return &txConn{conn: c, begin: tx}, nil
	}
	return c, nil
}

type conn struct {
	inner  storage.Conn
	sealer Sealer
}

type txConn struct {
	*conn
	begin storage.TxExecutor
}

// sealedRead is what Compile puts in Plan.Args of a read that returns sealed fields: the engine's own plan and the
// positions of those fields among the columns read. Exec, Query and QueryRow unwrap it.
type sealedRead struct {
	inner storage.Plan
	at    []int
}

func (c *conn) Compile(q storage.Query, m model.Model) (storage.Plan, error) {
	if m == nil {
		return c.inner.Compile(q, m)
	}
	schema := m.Schema()
	if col := sealedFilter(q, schema); col != "" {
		return storage.Plan{}, fmt.Err(errCondition + col)
	}
	switch q.Action {
	case storage.ActionCreate, storage.ActionUpdate:
		sealed, err := c.sealValues(q, schema)
		if err != nil {
			return storage.Plan{}, err
		}
		return c.inner.Compile(sealed, m)
	case storage.ActionReadOne, storage.ActionReadAll:
		plan, err := c.inner.Compile(q, m)
		at := sealedPositions(readColumns(q, schema), schema)
		if err != nil || len(at) == 0 {
			return plan, err
		}
		return storage.Plan{Mode: plan.Mode, Query: plan.Query, Args: []any{&sealedRead{inner: plan, at: at}}}, nil
	}
	return c.inner.Compile(q, m)
}

func (c *conn) Exec(query string, args ...any) (storage.Result, error) { return c.inner.Exec(query, args...) }
func (c *conn) Close() error                                           { return c.inner.Close() }

func (c *conn) QueryRow(query string, args ...any) storage.Scanner {
	if r, ok := asSealedRead(args); ok {
		return &openScanner{inner: c.inner.QueryRow(r.inner.Query, r.inner.Args...), sealer: c.sealer, at: r.at}
	}
	return c.inner.QueryRow(query, args...)
}

func (c *conn) Query(query string, args ...any) (storage.Rows, error) {
	if r, ok := asSealedRead(args); ok {
		rows, err := c.inner.Query(r.inner.Query, r.inner.Args...)
		if err != nil {
			return nil, err
		}
		return &openRows{Rows: rows, sealer: c.sealer, at: r.at}, nil
	}
	return c.inner.Query(query, args...)
}

func (t *txConn) BeginTx() (storage.TxBoundExecutor, error) {
	tx, err := t.begin.BeginTx()
	if err != nil {
		return nil, err
	}
	return &boundTx{inner: tx, sealer: t.sealer}, nil
}

// boundTx runs the plans this conn compiled inside one transaction of the engine.
type boundTx struct {
	inner  storage.TxBoundExecutor
	sealer Sealer
}

func (b *boundTx) Exec(query string, args ...any) (storage.Result, error) { return b.inner.Exec(query, args...) }
func (b *boundTx) Close() error                                           { return b.inner.Close() }
func (b *boundTx) Commit() error                                          { return b.inner.Commit() }
func (b *boundTx) Rollback() error                                        { return b.inner.Rollback() }

func (b *boundTx) QueryRow(query string, args ...any) storage.Scanner {
	if r, ok := asSealedRead(args); ok {
		return &openScanner{inner: b.inner.QueryRow(r.inner.Query, r.inner.Args...), sealer: b.sealer, at: r.at}
	}
	return b.inner.QueryRow(query, args...)
}

func (b *boundTx) Query(query string, args ...any) (storage.Rows, error) {
	if r, ok := asSealedRead(args); ok {
		rows, err := b.inner.Query(r.inner.Query, r.inner.Args...)
		if err != nil {
			return nil, err
		}
		return &openRows{Rows: rows, sealer: b.sealer, at: r.at}, nil
	}
	return b.inner.Query(query, args...)
}

func asSealedRead(args []any) (*sealedRead, bool) {
	if len(args) != 1 {
		return nil, false
	}
	r, ok := args[0].(*sealedRead)
	return r, ok
}
