package appearance

import (
	"testing"

	"github.com/programme-lv/backend/modules/task/srvc"
	"github.com/stretchr/testify/require"
)

func TestNormalize(t *testing.T) {
	valid := srvc.Appearance{Olympiad: " LIO ", Year: "2024/2025", Stage: "national", Divisions: []string{"senior", "junior"}}
	got, err := normalize([]srvc.Appearance{valid})
	require.NoError(t, err)
	require.Equal(t, []srvc.Appearance{{Olympiad: "LIO", Year: "2025", Stage: "national", Divisions: []string{"junior", "senior"}}}, got)
	require.NotNil(t, got)
	_, err = normalize(nil)
	require.ErrorIs(t, err, ErrInvalid)
	for _, bad := range []srvc.Appearance{
		{Olympiad: "other", Year: "2025", Stage: "national", Divisions: []string{"junior"}},
		{Olympiad: "PPS", Year: "2025", Stage: "national", Divisions: []string{"junior"}},
		{Olympiad: " ", Year: "2025", Stage: "national", Divisions: []string{"junior"}},
		{Olympiad: "LIO", Year: "2023/2025", Stage: "national", Divisions: []string{"junior"}},
		{Olympiad: "LIO", Year: "2025", Stage: "other", Divisions: []string{"junior"}},
		{Olympiad: "LIO", Year: "2025", Stage: "national"},
		{Olympiad: "LIO", Year: "2025", Stage: "national", Divisions: []string{"both"}},
		{Olympiad: "LIO", Year: "2025", Stage: "national", Divisions: []string{"junior", "junior"}},
	} {
		_, err = normalize([]srvc.Appearance{bad})
		require.ErrorIs(t, err, ErrInvalid, "%+v", bad)
	}
	_, err = normalize([]srvc.Appearance{valid, {Olympiad: "LIO", Year: "2025", Stage: "national", Divisions: []string{"junior"}}})
	require.ErrorIs(t, err, ErrInvalid)
}
