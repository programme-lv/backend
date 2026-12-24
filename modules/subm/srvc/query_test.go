package srvc

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/programme-lv/backend/common/srvcerror"
	"github.com/programme-lv/backend/modules/subm/domain"
	"github.com/programme-lv/backend/modules/user/auth"
	"github.com/stretchr/testify/require"
)

type viewSubmRepo struct {
	SubmRepo
	subm domain.Subm
}

func (r viewSubmRepo) GetSubm(context.Context, uuid.UUID) (domain.Subm, error) {
	return r.subm, nil
}

func (r viewSubmRepo) ListShallowSubmsJoinEval(context.Context, *uuid.UUID) ([]ShallowSubmJoinEvalDto, error) {
	return nil, nil
}

func TestViewSubmShowsCodeOnlyWithAccess(t *testing.T) {
	author, teacher, stranger := uuid.New(), uuid.New(), uuid.New()
	subm := domain.Subm{UUID: uuid.New(), AuthorUUID: author, TaskShortID: "task", Content: "code"}
	access := func(_ context.Context, viewer, submAuthor uuid.UUID, taskID string) (bool, error) {
		require.Equal(t, author, submAuthor)
		require.Equal(t, "task", taskID)
		return viewer == teacher, nil
	}
	s := NewSubmSrvc(nil, nil, nil, viewSubmRepo{subm: subm}, nil, WithCodeAccess(access))
	view := func(claims *auth.JwtClaims) string {
		t.Helper()
		ctx := context.WithValue(context.Background(), auth.CtxJwtClaimsKey, claims)
		got, err := s.ViewSubm(ctx, subm.UUID)
		require.NoError(t, err)
		return got.Content
	}
	require.Equal(t, "code", view(&auth.JwtClaims{UUID: author.String()}))
	require.Equal(t, "code", view(&auth.JwtClaims{UUID: teacher.String()}))
	require.Empty(t, view(&auth.JwtClaims{UUID: stranger.String()}))
	require.Empty(t, view(nil))
}

func TestViewSubmHidesAccessFailure(t *testing.T) {
	subm := domain.Subm{UUID: uuid.New(), AuthorUUID: uuid.New(), Content: "code"}
	s := NewSubmSrvc(nil, nil, nil, viewSubmRepo{subm: subm}, nil,
		WithCodeAccess(func(context.Context, uuid.UUID, uuid.UUID, string) (bool, error) {
			return false, errors.New("database is down")
		}))
	ctx := context.WithValue(context.Background(), auth.CtxJwtClaimsKey, &auth.JwtClaims{UUID: uuid.NewString()})
	got, err := s.ViewSubm(ctx, subm.UUID)
	require.ErrorIs(t, err, srvcerror.ErrInternal)
	require.Empty(t, got.Content)
}
