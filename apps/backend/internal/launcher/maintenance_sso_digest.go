package launcher

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

func sqliteSSOPrepareDigest(ctx context.Context, conn interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (schemaDigest, rowsDigest string, err error) {
	objects, err := conn.QueryContext(ctx, `SELECT type, name, tbl_name, COALESCE(sql, '') FROM sqlite_master
		WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name`)
	if err != nil {
		return "", "", err
	}
	type schemaObject struct{ kind, name, tableName, ddl string }
	objectList := make([]schemaObject, 0)
	for objects.Next() {
		var object schemaObject
		if err := objects.Scan(&object.kind, &object.name, &object.tableName, &object.ddl); err != nil {
			_ = objects.Close()
			return "", "", err
		}
		objectList = append(objectList, object)
	}
	if err := errors.Join(objects.Err(), objects.Close()); err != nil {
		return "", "", err
	}
	hashSchema, hashRows := sha256.New(), sha256.New()
	for _, object := range objectList {
		writeDigestFields(hashSchema, object.kind, object.name, object.tableName, object.ddl)
		if object.kind != "table" || strings.HasPrefix(object.name, "sqlite_") {
			continue
		}
		if err := digestSQLiteTable(ctx, conn, object.name, hashRows); err != nil {
			return "", "", err
		}
	}
	var sequenceTable bool
	if err := conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'sqlite_sequence')`).Scan(&sequenceTable); err != nil {
		return "", "", err
	}
	if sequenceTable {
		sequenceRows, err := conn.QueryContext(ctx, `SELECT name, seq FROM sqlite_sequence ORDER BY name`)
		if err != nil {
			return "", "", err
		}
		for sequenceRows.Next() {
			var name string
			var sequence int64
			if err := sequenceRows.Scan(&name, &sequence); err != nil {
				_ = sequenceRows.Close()
				return "", "", err
			}
			writeDigestFields(hashRows, "sqlite_sequence", name, fmt.Sprint(sequence))
		}
		if err := errors.Join(sequenceRows.Err(), sequenceRows.Close()); err != nil {
			return "", "", err
		}
	}
	return hex.EncodeToString(hashSchema.Sum(nil)), hex.EncodeToString(hashRows.Sum(nil)), nil
}

func writeDigestFields(writer io.Writer, fields ...string) {
	for _, field := range fields {
		_, _ = io.WriteString(writer, fmt.Sprintf("%d:", len(field)))
		_, _ = io.WriteString(writer, field)
	}
	_, _ = io.WriteString(writer, "\n")
}

func digestSQLiteTable(ctx context.Context, conn interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, table string, hashRows io.Writer) error {
	query := `SELECT * FROM ` + quoteSQLiteIdentifier(table)
	rowSet, err := conn.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	columns, err := rowSet.Columns()
	if err != nil {
		_ = rowSet.Close()
		return err
	}
	encodedRows := make([]string, 0)
	for rowSet.Next() {
		values := make([]any, len(columns))
		destinations := make([]any, len(columns))
		for i := range values {
			destinations[i] = &values[i]
		}
		if err := rowSet.Scan(destinations...); err != nil {
			_ = rowSet.Close()
			return err
		}
		encoded, err := json.Marshal(values)
		if err != nil {
			_ = rowSet.Close()
			return err
		}
		encodedRows = append(encodedRows, string(encoded))
	}
	if err := errors.Join(rowSet.Err(), rowSet.Close()); err != nil {
		return err
	}
	sort.Strings(encodedRows)
	writeDigestFields(hashRows, table, strings.Join(columns, ","))
	for _, row := range encodedRows {
		writeDigestFields(hashRows, row)
	}
	return nil
}
