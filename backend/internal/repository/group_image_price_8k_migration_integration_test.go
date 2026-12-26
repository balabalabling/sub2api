//go:build integration

package repository

import (
	"context"
	"database/sql"
	"testing"

	dbmigrations "github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestGroupImagePrice8KMigrationPreservesExistingPrices(t *testing.T) {
	ctx := context.Background()
	tx := testTx(t)
	migration, err := dbmigrations.FS.ReadFile("253_group_image_price_8k.sql")
	require.NoError(t, err)

	// Shadow the shared table with a pre-253 projection, keeping the real 4K column type.
	_, err = tx.ExecContext(ctx, `CREATE TEMP TABLE groups ON COMMIT DROP AS
		SELECT id, image_price_4k FROM public.groups WITH NO DATA;
		INSERT INTO groups (id, image_price_4k) VALUES (1, 0.125);
		SAVEPOINT before_253`)
	require.NoError(t, err)
	apply := func() {
		t.Helper()
		_, err := tx.ExecContext(ctx, string(migration))
		require.NoError(t, err)
	}
	apply()
	var oldPrice float64
	var newPrice sql.NullFloat64
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT image_price_4k, image_price_8k FROM groups WHERE id = 1`).Scan(&oldPrice, &newPrice))
	require.Equal(t, 0.125, oldPrice)
	require.False(t, newPrice.Valid)

	_, err = tx.ExecContext(ctx, `UPDATE groups SET image_price_8k = 0.12345678 WHERE id = 1`)
	require.NoError(t, err)
	apply()
	var pricesOK bool
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT image_price_4k = 0.125 AND image_price_8k = 0.12345678 FROM groups WHERE id = 1`).Scan(&pricesOK))
	require.True(t, pricesOK)
	_, err = tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT before_253`)
	require.NoError(t, err)
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT image_price_4k = 0.125 AND NOT (to_jsonb(g) ? 'image_price_8k') FROM groups g WHERE id = 1`).Scan(&pricesOK))
	require.True(t, pricesOK)
}
