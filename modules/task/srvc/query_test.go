package srvc

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type previewRepo struct {
	TaskPgRepo
	limit, offset int
}

func (r *previewRepo) ListTaskPreviews(_ context.Context, limit, offset int) ([]TaskPreview, error) {
	r.limit, r.offset = limit, offset
	return make([]TaskPreview, 101), nil
}

func TestListTaskPreviewsIsUnbounded(t *testing.T) {
	repo := &previewRepo{}
	service := NewTaskSrvc(repo, nil, nil)
	previews, err := service.ListTaskPreviews(context.Background())
	require.Nil(t, err)
	require.Len(t, previews, 101)
	require.Zero(t, repo.limit)
	require.Zero(t, repo.offset)
}
