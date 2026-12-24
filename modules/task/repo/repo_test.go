//go:build integration

package repo_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/programme-lv/backend/common/testutil"
	"github.com/programme-lv/backend/modules/task/repo"
	"github.com/programme-lv/backend/modules/task/srvc"
	"github.com/programme-lv/backend/modules/task/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTaskPgRepo(t *testing.T) {
	pool := testutil.MustGetMigratedTestPostgresDb(t)
	repo := repo.NewTaskPgRepo(pool)

	taskJson, err := os.ReadFile("testdata/aplusbirc.json")
	if err != nil {
		t.Fatalf("Failed to read testdata/aplusbirc.json: %v", err)
	}

	var task srvc.Task
	err = json.Unmarshal(taskJson, &task)
	if err != nil {
		t.Fatalf("Failed to unmarshal task: %v", err)
	}

	ctx := context.Background()

	// Test task creation
	err = repo.CreateTask(ctx, task)
	require.NoError(t, err, "Failed to create task")
	_, err = pool.Exec(ctx, `
		UPDATE task_origin_notes
		SET info_short = $2
		WHERE task_short_id = $1 AND lang = 'lv'
	`, task.ShortId, "LIO 38. atlases kārta")
	require.NoError(t, err, "Failed to update task origin note short text")
	// Test task existence
	exists, err := repo.Exists(ctx, task.ShortId)
	require.NoError(t, err, "Failed to check if task exists")
	assert.True(t, exists, "Task should exist after creation")

	// Test retrieving the task
	retrievedTask, err := repo.GetTask(ctx, task.ShortId)
	require.NoError(t, err, "Failed to get task")

	// Verify task fields
	assert.Equal(t, "aplusbirc", retrievedTask.ShortId, "ShortId mismatch")
	assert.Equal(t, "A+B=C", retrievedTask.DefaultFullName(), "FullName mismatch")
	require.NotNil(t, retrievedTask.IllustrImg)
	assert.Equal(t, storage.Illustration(task.ShortId, task.IllustrImg.SHA256, task.IllustrImg.Ext), retrievedTask.IllustrImg.ObjectKey)
	assert.Equal(t, 256, retrievedTask.MemLimMegabytes, "MemLimMegabytes mismatch")
	assert.Equal(t, 0.6, retrievedTask.CpuTimeLimSecs, "CpuTimeLimSecs mismatch")
	assert.Equal(t, "LIO", retrievedTask.OriginOlympiad, "OriginOlympiad mismatch")
	assert.Equal(t, "PPS", retrievedTask.OriginOrg, "OriginOrg mismatch")
	assert.Equal(t, "2024/2025", retrievedTask.OriginYear, "OriginYear mismatch")
	assert.Equal(t, []string{"junior"}, retrievedTask.OriginDivisions, "OriginDivisions mismatch")
	assert.Contains(t, retrievedTask.ProblemTags, "two-sum", "ProblemTags missing two-sum")
	assert.Equal(t, []string{"Kaspars", "Pēteris"}, retrievedTask.Authors, "Authors mismatch")
	assert.Equal(t, 3, retrievedTask.DifficultyRating, "DifficultyRating mismatch")
	assert.Contains(t, retrievedTask.Checker, "#include", "Checker mismatch")
	assert.Equal(t, "", retrievedTask.Interactor, "Interactor mismatch")
	assert.Equal(t, "some markdown content", retrievedTask.Readme, "Readme mismatch")
	assert.False(t, retrievedTask.CreatedAt.IsZero(), "CreatedAt should be set on insert")

	// Verify nested structures
	assert.Len(t, retrievedTask.OriginNotes, 1, "OriginNotes length mismatch")
	assert.Contains(t, retrievedTask.OriginNotes[0].Info, "Uzdevums no Latvijas 38.", "OriginNotes content mismatch")
	assert.Equal(t, "lv", retrievedTask.OriginNotes[0].Lang, "OriginNotes language mismatch")

	assert.Len(t, retrievedTask.MdStatements, 1, "MdStatements length mismatch")
	assert.Equal(t, "lv", retrievedTask.MdStatements[0].LangIso639, "MdStatements language mismatch")
	assert.Contains(t, retrievedTask.MdStatements[0].Story, "Dotas $N$ kartītes", "MdStatements story mismatch")

	assert.Len(t, retrievedTask.VisInpSubtasks, 1, "VisInpSubtasks length mismatch")
	assert.Len(t, retrievedTask.VisInpSubtasks[0].Tests, 3, "VisInpSubtasks tests length mismatch")

	assert.Len(t, retrievedTask.Examples, 2, "Examples length mismatch")
	assert.Contains(t, retrievedTask.Examples[0].Input, "1 3 6 3 -1 4", "Example input mismatch")
	assert.Contains(t, retrievedTask.Examples[1].Output, "0", "Example output mismatch")
	assert.Contains(t, retrievedTask.Examples[1].MdNote["en"], "Uzdevuma tekstā dotie trīs testi")

	assert.Len(t, retrievedTask.Tests, 1, "Tests length mismatch")
	assert.Contains(t, retrievedTask.Tests[0].InpSha2, "c21d04a1cb0bc201602720f10cbdda6319140e031de2b9753509f589a63d4339", "Test hash mismatch")

	assert.Len(t, retrievedTask.Subtasks, 5, "Subtasks length mismatch")
	assert.Equal(t, 2, retrievedTask.Subtasks[0].Score, "First subtask score mismatch")
	assert.Contains(t, retrievedTask.Subtasks[0].Descriptions["lv"], "Uzdevuma tekstā dotie trīs testi", "Subtask description mismatch")

	assert.Len(t, retrievedTask.TestGroups, 21, "TestGroups length mismatch")
	assert.Equal(t, 2, retrievedTask.TestGroups[0].Points, "First test group points mismatch")
	assert.True(t, retrievedTask.TestGroups[0].Public, "First test group should be public")

	// Verify Solutions
	assert.Len(t, retrievedTask.Solutions, 2, "Solutions length mismatch")

	solutionMap := make(map[string]srvc.Solution)
	for _, sol := range retrievedTask.Solutions {
		solutionMap[sol.Fname] = sol
	}

	cppSol := solutionMap["solution.cpp"]
	assert.Equal(t, "solution.cpp", cppSol.Fname, "C++ solution filename")
	assert.Contains(t, cppSol.Content, "#include <iostream>", "C++ solution content")
	assert.Equal(t, []int{1, 2, 3, 4, 5}, cppSol.Subtasks, "C++ solution subtasks")

	pySol := solutionMap["partial.py"]
	assert.Equal(t, "partial.py", pySol.Fname, "Python solution filename")
	assert.Equal(t, []int{1, 2}, pySol.Subtasks, "Python solution subtasks")

	// Test ResolveNames
	names, err := repo.ResolveNames(ctx, []string{task.ShortId})
	require.NoError(t, err, "Failed to resolve names")
	assert.Equal(t, []string{"A+B=C"}, names, "ResolveNames returned incorrect result")

	// Test ListTasks
	tasks, err := repo.ListTasks(ctx, 10, 0)
	require.NoError(t, err, "Failed to list tasks")
	assert.Len(t, tasks, 1, "Should have exactly one task")
	assert.Equal(t, "aplusbirc", tasks[0].ShortId, "Listed task has incorrect ShortId")

	// Test creating a duplicate task (should fail)
	err = repo.CreateTask(ctx, task)
	assert.Error(t, err, "Creating duplicate task should fail")
	assert.Contains(t, err.Error(), "already exists", "Error message should indicate task already exists")

	// Test GetTaskPreview
	t.Run("GetTaskPreview", func(t *testing.T) {
		// Test getting task preview
		taskPreview, err := repo.GetTaskPreview(ctx, task.ShortId)
		require.NoError(t, err, "Failed to get task preview")

		// Verify basic task preview fields
		assert.Equal(t, "aplusbirc", taskPreview.ShortId, "Preview ShortId mismatch")
		assert.Equal(t, "A+B=C", taskPreview.DefaultFullName(), "Preview FullName mismatch")
		require.NotNil(t, taskPreview.IllustrImg)
		assert.Equal(t, retrievedTask.IllustrImg.ObjectKey, taskPreview.IllustrImg.ObjectKey)
		assert.Equal(t, "LIO", taskPreview.OriginOlympiad, "Preview OriginOlympiad mismatch")
		assert.Equal(t, "PPS", taskPreview.OriginOrg, "Preview OriginOrg mismatch")
		assert.Equal(t, "2024/2025", taskPreview.OriginYear, "Preview OriginYear mismatch")
		assert.Equal(t, []string{"junior"}, taskPreview.OriginDivisions, "Preview OriginDivisions mismatch")
		assert.Equal(t, 3, taskPreview.DifficultyRating, "Preview DifficultyRating mismatch")

		// Verify illustration image fields
		assert.NotNil(t, taskPreview.IllustrImg.WidthPx, "Preview WidthPx should not be nil")
		assert.NotNil(t, taskPreview.IllustrImg.HeightPx, "Preview HeightPx should not be nil")
		assert.NotNil(t, taskPreview.IllustrImg.SzInBytes, "Preview SzInBytes should not be nil")

		// Verify origin notes
		assert.Contains(t, taskPreview.OriginNote, "Uzdevums no Latvijas 38.", "Preview OriginNote mismatch")
		assert.Equal(t, "LIO 38. atlases kārta", taskPreview.OriginNoteShort, "Preview OriginNoteShort mismatch")

		// Test getting preview for non-existent task
		_, err = repo.GetTaskPreview(ctx, "non-existent-task")
		assert.Error(t, err, "Getting preview for non-existent task should fail")
		assert.Contains(t, err.Error(), "load task preview", "Error message should indicate task preview loading failed")
	})

	t.Run("ListTaskPreviews", func(t *testing.T) {
		taskPreviews, err := repo.ListTaskPreviews(ctx, 10, 0)
		require.NoError(t, err, "Failed to list task previews")
		require.Len(t, taskPreviews, 1, "Should have exactly one task preview")
		assert.Equal(t, "LIO 38. atlases kārta", taskPreviews[0].OriginNoteShort, "Listed preview OriginNoteShort mismatch")
		assert.Equal(t, []string{"junior"}, taskPreviews[0].OriginDivisions, "Listed preview divisions mismatch")
	})

	// Test DeleteTask
	t.Run("DeleteTask", func(t *testing.T) {
		// First verify the task exists
		exists, err := repo.Exists(ctx, task.ShortId)
		require.NoError(t, err, "Failed to check if task exists before deletion")
		assert.True(t, exists, "Task should exist before deletion")

		// Verify solutions exist before deletion
		taskBeforeDeletion, err := repo.GetTask(ctx, task.ShortId)
		require.NoError(t, err, "Failed to get task before deletion")
		assert.Len(t, taskBeforeDeletion.Solutions, 2, "Should have solutions before deletion")

		// Delete the task
		err = repo.DeleteTask(ctx, task.ShortId)
		require.NoError(t, err, "Failed to delete task")

		// Verify the task no longer exists
		exists, err = repo.Exists(ctx, task.ShortId)
		require.NoError(t, err, "Failed to check if task exists after deletion")
		assert.False(t, exists, "Task should not exist after deletion")

		// Verify solutions are also deleted (check directly in database)
		var solutionCount int
		err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM task_solutions WHERE task_id = $1", task.ShortId).Scan(&solutionCount)
		require.NoError(t, err, "Failed to count solutions after deletion")
		assert.Equal(t, 0, solutionCount, "All solutions should be deleted")

		// Try to get the deleted task (should fail)
		_, err = repo.GetTask(ctx, task.ShortId)
		assert.Error(t, err, "Getting deleted task should fail")

		// Try to delete a non-existent task (should fail)
		err = repo.DeleteTask(ctx, "non-existent-task")
		assert.Error(t, err, "Deleting non-existent task should fail")
		assert.Contains(t, err.Error(), "does not exist", "Error message should indicate task does not exist")

		// Verify we can't list the deleted task
		tasks, err := repo.ListTasks(ctx, 10, 0)
		require.NoError(t, err, "Failed to list tasks after deletion")
		assert.Len(t, tasks, 0, "Should have no tasks after deletion")
	})

}

// Postgres returns rows in any order it likes unless told otherwise. Updating a
// row moves it on disk, which used to shuffle the tests of renamed tasks.
func TestGetTaskKeepsOrderWhenRowsMove(t *testing.T) {
	ctx := context.Background()
	pool := testutil.MustGetMigratedTestPostgresDb(t)
	repo := repo.NewTaskPgRepo(pool)

	task := srvc.Task{ShortId: "moved", FullName: map[string]string{"lv": "Moved"}, CpuTimeLimSecs: 1, MemLimMegabytes: 256}
	for i := 1; i <= 4; i++ {
		task.Tests = append(task.Tests, srvc.Test{InpSha2: fmt.Sprintf("in%d", i), AnsSha2: fmt.Sprintf("out%d", i)})
		task.Examples = append(task.Examples, srvc.Example{Input: fmt.Sprint(i), Output: fmt.Sprint(i)})
		task.Subtasks = append(task.Subtasks, srvc.Subtask{Score: i, TestIDs: []int{i}, Descriptions: map[string]string{"lv": fmt.Sprint(i)}})
		task.TestGroups = append(task.TestGroups, srvc.TestGroup{Points: i, TestIDs: []int{i}})
		task.VisInpSubtasks = append(task.VisInpSubtasks, srvc.VisibleInputSubtask{SubtaskId: i, Tests: []srvc.VisInpSubtaskTest{{TestId: i, Input: fmt.Sprint(i)}}})
	}
	require.NoError(t, repo.CreateTask(ctx, task))

	for _, table := range []string{"task_tests", "task_examples", "task_subtasks", "task_test_groups", "task_vis_inp_subtasks"} {
		_, err := pool.Exec(ctx, fmt.Sprintf(`UPDATE %[1]s SET task_short_id = task_short_id
			WHERE id = (SELECT min(id) FROM %[1]s WHERE task_short_id = 'moved')`, table))
		require.NoError(t, err)
	}

	got, err := repo.GetTask(ctx, "moved")
	require.NoError(t, err)
	assert.Equal(t, task.Tests, got.Tests)
	assert.Equal(t, task.TestGroups, got.TestGroups)
	assert.Equal(t, task.Subtasks, got.Subtasks)
	assert.Equal(t, task.VisInpSubtasks, got.VisInpSubtasks)
	for i, example := range got.Examples {
		assert.Equal(t, fmt.Sprint(i+1), example.Input)
	}
}

func TestListOriginCountsGroupsByOrganization(t *testing.T) {
	pool := testutil.MustGetMigratedTestPostgresDb(t)
	repo := repo.NewTaskPgRepo(pool)
	data, err := os.ReadFile("testdata/aplusbirc.json")
	require.NoError(t, err)
	var task srvc.Task
	require.NoError(t, json.Unmarshal(data, &task))
	ctx := context.Background()
	for _, tc := range []struct{ id, olympiad, org string }{
		{"source-lio", "LIO", "PPS"}, {"source-pps", "", "PPS"}, {"source-other", "", ""},
	} {
		task.ShortId, task.OriginOlympiad, task.OriginOrg = tc.id, tc.olympiad, tc.org
		require.NoError(t, repo.CreateTask(ctx, task))
	}
	rows, err := repo.ListOriginCounts(ctx)
	require.NoError(t, err)
	tree := srvc.BuildFilterTree(rows)
	require.Len(t, tree.Sources, 3)
	require.Equal(t, []string{"LIO", "PPS", "other"}, []string{tree.Sources[0].ID, tree.Sources[1].ID, tree.Sources[2].ID})
	require.Equal(t, []int{1, 1, 1}, []int{tree.Sources[0].Count, tree.Sources[1].Count, tree.Sources[2].Count})
	require.Equal(t, 2, tree.Olympiads[1].Count)
}

func TestListTaskPreviewsPagination(t *testing.T) {
	pool := testutil.MustGetMigratedTestPostgresDb(t)
	repository := repo.NewTaskPgRepo(pool)
	data, err := os.ReadFile("testdata/aplusbirc.json")
	require.NoError(t, err)
	var task srvc.Task
	require.NoError(t, json.Unmarshal(data, &task))
	ctx := context.Background()
	for i := 0; i < 101; i++ {
		task.ShortId = fmt.Sprintf("preview-%03d", i)
		require.NoError(t, repository.CreateTask(ctx, task))
	}
	all, err := repository.ListTaskPreviews(ctx, 0, 0)
	require.NoError(t, err)
	require.Len(t, all, 101)
	page, err := repository.ListTaskPreviews(ctx, 10, 5)
	require.NoError(t, err)
	require.Len(t, page, 10)
	require.Equal(t, "preview-005", page[0].ShortId)
}

func TestReusedTaskAppearancesInQueriesAndUpdate(t *testing.T) {
	pool := testutil.MustGetMigratedTestPostgresDb(t)
	repository := repo.NewTaskPgRepo(pool)
	ctx := context.Background()
	data, err := os.ReadFile("testdata/aplusbirc.json")
	require.NoError(t, err)
	var task srvc.Task
	require.NoError(t, json.Unmarshal(data, &task))
	task.OriginOlympiad, task.OriginYear, task.OlympStage = "LIO", "2020", "national"
	require.NoError(t, repository.CreateTask(ctx, task))
	want := []srvc.Appearance{{Olympiad: "LIO", Year: "2027", Stage: "school", Divisions: []string{"junior", "senior"}}}
	_, err = pool.Exec(ctx, `UPDATE tasks SET appearances=$2 WHERE short_id=$1`, task.ShortId, want)
	require.NoError(t, err)
	detail, err := repository.GetTask(ctx, task.ShortId)
	require.NoError(t, err)
	require.Equal(t, want, detail.Appearances)
	require.Equal(t, "2020", detail.OriginYear)
	preview, err := repository.GetTaskPreview(ctx, task.ShortId)
	require.NoError(t, err)
	require.Equal(t, want, preview.Appearances)
	previews, err := repository.ListTaskPreviews(ctx, 0, 0)
	require.NoError(t, err)
	require.Len(t, previews, 1)
	require.Equal(t, want, previews[0].Appearances)
	rows, err := repository.ListOriginCounts(ctx)
	require.NoError(t, err)
	lio := srvc.BuildFilterTree(rows).Sources[0]
	require.Equal(t, 1, lio.Count)
	require.Equal(t, "2027", lio.Years[0].ID)
	require.Equal(t, "school", lio.Years[0].Stages[0].ID)
	require.Equal(t, "2020", lio.Years[1].ID)

	// Sparse TaskZip updates use this repository operation. They leave the
	// independently managed appearances column alone.
	detail.Readme = "Revised readme"
	detail.Appearances = nil
	require.NoError(t, repository.UpdateTask(ctx, detail, false, detail.Revision))
	updated, err := repository.GetTask(ctx, task.ShortId)
	require.NoError(t, err)
	require.Equal(t, want, updated.Appearances)
	require.Equal(t, detail.TestsVersion, updated.TestsVersion)
}
