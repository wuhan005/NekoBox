package dbutil

import (
	"fmt"
	"testing"

	"github.com/cockroachdb/errors"
	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgconn"
	"github.com/stretchr/testify/require"
)

func TestIsUniqueViolation(t *testing.T) {
	const index = "idx_users_email_unique"
	pg := &pgconn.PgError{Code: "23505", ConstraintName: index}
	my := &mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'alice' for key 'users.idx_users_email_unique'"}
	for _, tc := range []struct {
		name       string
		err        error
		constraint string
		want       bool
	}{
		{"postgres", pg, index, true},
		{"wrapped postgres", errors.Wrap(pg, "insert"), index, true},
		{"postgres partial name", pg, "idx_users_email", false},
		{"postgres foreign key", &pgconn.PgError{Code: "23503", ConstraintName: index}, index, false},
		{"mysql qualified", my, index, true},
		{"wrapped mysql", fmt.Errorf("insert: %w", my), index, true},
		{"mysql unqualified", &mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'alice' for key 'idx_users_email_unique'"}, index, true},
		{"mysql partial name", my, "email_unique", false},
		{"mysql wrong table", my, "other.idx_users_email_unique", false},
		{"mysql value matches", &mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'idx_users_email_unique' for key 'users.other'"}, index, false},
		{"mysql foreign key", &mysql.MySQLError{Number: 1452, Message: my.Message}, index, false},
		{"mysql missing key", &mysql.MySQLError{Number: 1062}, index, false},
		{"empty name", pg, "", false},
		{"unrelated error", errors.New("unavailable"), index, false},
		{"nil", nil, index, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, IsUniqueViolation(tc.err, tc.constraint))
		})
	}
}
