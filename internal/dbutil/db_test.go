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
	const index = "uidx_users_active_email"
	pg := &pgconn.PgError{Code: "23505", ConstraintName: index}
	my := &mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'alice' for key 'users.uidx_users_active_email'"}
	for _, tc := range []struct {
		name       string
		err        error
		constraint string
		want       bool
	}{
		{"postgres", pg, index, true},
		{"wrapped postgres", errors.Wrap(pg, "insert"), index, true},
		{"postgres partial name", pg, "uidx_users", false},
		{"postgres foreign key", &pgconn.PgError{Code: "23503", ConstraintName: index}, index, false},
		{"mysql qualified", my, index, true},
		{"wrapped mysql", fmt.Errorf("insert: %w", my), index, true},
		{"mysql unqualified", &mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'alice' for key 'uidx_users_active_email'"}, index, true},
		{"mysql partial name", my, "active_email", false},
		{"mysql wrong table", my, "other.uidx_users_active_email", false},
		{"mysql value matches", &mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'uidx_users_active_email' for key 'users.other'"}, index, false},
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
