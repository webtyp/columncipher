package columncipher

import (
	"bytes"
	"strings"

	"webtyp.com/base64"
	"webtyp.com/fmt"
	"webtyp.com/model"
	"webtyp.com/storage"
)

// sealValues returns q with the values of its sealed columns sealed; q.Values itself is never modified. An empty value
// stays empty (nothing to hide, and a row's empty fields stay readable as empty).
func (c *conn) sealValues(q storage.Query, schema []model.Field) (storage.Query, error) {
	out := q
	out.Values = append([]any(nil), q.Values...)
	for i, col := range q.Columns {
		if i >= len(out.Values) || !isSealed(schema, col) {
			continue
		}
		switch v := out.Values[i].(type) {
		case string:
			if v == "" {
				continue
			}
			sealed, err := c.sealer.Seal([]byte(v))
			if err != nil {
				return q, err
			}
			out.Values[i] = sealedPrefix + base64.Encode(sealed)
		case []byte:
			if len(v) == 0 {
				continue
			}
			sealed, err := c.sealer.Seal(v)
			if err != nil {
				return q, err
			}
			out.Values[i] = append([]byte(sealedPrefix), sealed...)
		default:
			return q, fmt.Err(errKind + col)
		}
	}
	return out, nil
}

// openAt opens, in place, the destinations at the sealed positions of one scanned row.
func openAt(s Sealer, dest []any, at []int) error {
	for _, i := range at {
		if i >= len(dest) {
			continue
		}
		switch p := dest[i].(type) {
		case *string:
			if *p == "" {
				continue
			}
			if !strings.HasPrefix(*p, sealedPrefix) {
				return fmt.Err(errPlainValue + fmt.Convert(i).String())
			}
			sealed, err := base64.Decode((*p)[len(sealedPrefix):])
			if err != nil {
				return err
			}
			plain, err := s.Open(sealed)
			if err != nil {
				return err
			}
			*p = string(plain)
		case *[]byte:
			if len(*p) == 0 {
				continue
			}
			if !bytes.HasPrefix(*p, []byte(sealedPrefix)) {
				return fmt.Err(errPlainValue + fmt.Convert(i).String())
			}
			plain, err := s.Open((*p)[len(sealedPrefix):])
			if err != nil {
				return err
			}
			*p = plain
		default:
			return fmt.Err(errKind + fmt.Convert(i).String())
		}
	}
	return nil
}

type openScanner struct {
	inner  storage.Scanner
	sealer Sealer
	at     []int
}

func (o *openScanner) Scan(dest ...any) error {
	if err := o.inner.Scan(dest...); err != nil {
		return err
	}
	return openAt(o.sealer, dest, o.at)
}

type openRows struct {
	storage.Rows
	sealer Sealer
	at     []int
}

func (o *openRows) Scan(dest ...any) error {
	if err := o.Rows.Scan(dest...); err != nil {
		return err
	}
	return openAt(o.sealer, dest, o.at)
}

// isSealed tells whether col is a field of schema marked EncryptedOnDevice.
func isSealed(schema []model.Field, col string) bool {
	for _, f := range schema {
		if f.Name == col {
			return f.IsEncryptedOnDevice()
		}
	}
	return false
}

// readColumns is what a read returns, in order: the columns it names, or the whole schema when it names none.
func readColumns(q storage.Query, schema []model.Field) []string {
	if len(q.Columns) > 0 {
		return q.Columns
	}
	cols := make([]string, len(schema))
	for i, f := range schema {
		cols[i] = f.Name
	}
	return cols
}

// sealedPositions are the indexes of cols that are sealed fields.
func sealedPositions(cols []string, schema []model.Field) []int {
	var at []int
	for i, col := range cols {
		if isSealed(schema, col) {
			at = append(at, i)
		}
	}
	return at
}

// sealedFilter is the first sealed field q filters or sorts by; "" when none.
func sealedFilter(q storage.Query, schema []model.Field) string {
	for _, c := range q.Conditions {
		if isSealed(schema, c.Field()) {
			return c.Field()
		}
	}
	for _, o := range q.OrderBy {
		if isSealed(schema, o.Column()) {
			return o.Column()
		}
	}
	return ""
}
