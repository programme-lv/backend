//go:build integration

package appearance_test

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/programme-lv/backend/common/testutil"
	"github.com/programme-lv/backend/modules/task/appearance"
	"github.com/programme-lv/backend/modules/task/repo"
	"github.com/programme-lv/backend/modules/task/srvc"
	"github.com/stretchr/testify/require"
)

func TestPersistence(t *testing.T) {
	ctx := context.Background()
	pool := testutil.MustGetMigratedTestPostgresDb(t)
	data, err := os.ReadFile("../repo/testdata/aplusbirc.json")
	require.NoError(t, err)
	var task srvc.Task
	require.NoError(t, json.Unmarshal(data, &task))
	require.NoError(t, repo.NewTaskPgRepo(pool).CreateTask(ctx, task))
	store := appearance.NewStore(pool)
	initial, err := store.Get(ctx, task.ShortId)
	require.NoError(t, err)
	require.NotNil(t, initial.Appearances)
	require.Empty(t, initial.Appearances)
	var testsVersion int
	require.NoError(t, pool.QueryRow(ctx, `SELECT tests_version FROM tasks WHERE short_id=$1`, task.ShortId).Scan(&testsVersion))
	input := []srvc.Appearance{{Olympiad: "LIO", Year: "2024/2025", Stage: "national", Divisions: []string{"senior", "junior"}}}
	a, err := store.Replace(ctx, task.ShortId, input, initial.Revision)
	require.NoError(t, err)
	require.Equal(t, initial.Revision+1, a.Revision)
	require.Equal(t, "2025", a.Appearances[0].Year)
	same, err := store.Replace(ctx, task.ShortId, input, a.Revision)
	require.NoError(t, err)
	require.Equal(t, a, same)
	_, err = store.Replace(ctx, task.ShortId, input, initial.Revision)
	require.ErrorIs(t, err, appearance.ErrConflict)
	_, err = pool.Exec(ctx, `INSERT INTO task_aliases(alias,task_id) VALUES('appearance-test-alias',$1)`, task.ShortId)
	require.NoError(t, err)
	got, err := store.Get(ctx, "appearance-test-alias")
	require.NoError(t, err)
	require.Equal(t, a, got)
	_, err = store.Replace(ctx, "missing", input, 0)
	require.ErrorIs(t, err, appearance.ErrNotFound)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, stage := range []string{"school", "municipal"} {
		wg.Add(1)
		go func(stage string) {
			defer wg.Done()
			_, e := store.Replace(ctx, "appearance-test-alias", []srvc.Appearance{{Olympiad: "LIO", Year: "2025", Stage: stage, Divisions: []string{"junior"}}}, a.Revision)
			results <- e
		}(stage)
	}
	wg.Wait()
	close(results)
	success, conflict := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if err == appearance.ErrConflict {
			conflict++
		} else {
			t.Error(err)
		}
	}
	require.Equal(t, 1, success)
	require.Equal(t, 1, conflict)
	var after int
	require.NoError(t, pool.QueryRow(ctx, `SELECT tests_version FROM tasks WHERE short_id=$1`, task.ShortId).Scan(&after))
	require.Equal(t, testsVersion, after)
	_, err = pool.Exec(ctx, `UPDATE tasks SET appearances='{}'::jsonb WHERE short_id=$1`, task.ShortId)
	require.Error(t, err)
}
