// Copyright 2025 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package dbutil

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgconn"
	"gorm.io/gorm"
)

// Transactor is an interface that defines a method for executing a transaction.
type Transactor interface {
	Transaction(fc func(tx *gorm.DB) error, opts ...*sql.TxOptions) (err error)
}

// IsUniqueViolation reports whether a PostgreSQL or MySQL error identifies the named unique constraint.
func IsUniqueViolation(err error, constraint string) bool {
	if err == nil || constraint == "" {
		return false
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505" && pgErr.ConstraintName == constraint
	}

	var mysqlErr *mysql.MySQLError
	if !errors.As(err, &mysqlErr) || mysqlErr.Number != 1062 {
		return false
	}
	// MySQL only includes the key in the message. Read the final quoted name
	// so the duplicate value itself cannot be mistaken for a constraint.
	message, ok := strings.CutSuffix(mysqlErr.Message, "'")
	start := strings.LastIndexByte(message, '\'')
	if !ok || start < 0 {
		return false
	}
	key := message[start+1:]
	return key == constraint || strings.HasSuffix(key, "."+constraint)
}
