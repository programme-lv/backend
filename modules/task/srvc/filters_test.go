package srvc

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildFilterTreeNormalizesAndNests(t *testing.T) {
	tree := BuildFilterTree([]OriginCount{
		{Olympiad: "LIO", Year: "2024/2025", Stage: "national", Divisions: []string{"junior"}, Count: 2},
		{Olympiad: "LIO", Year: "2025", Stage: "national", Divisions: []string{"senior"}, Count: 1},
		{Olympiad: "LIO", Year: "2025", Stage: "national", Divisions: []string{"junior", "senior"}, Count: 1},
		{Olympiad: "LIO", Year: "2025", Stage: "school", Divisions: []string{"junior"}, Count: 3},
		{Olympiad: "", Year: "", Stage: "", Divisions: nil, Count: 4},
		{Olympiad: "BOI", Year: "2024", Stage: "", Divisions: nil, Count: 2},
	})

	require.Len(t, tree.Olympiads, 3)
	require.Equal(t, "LIO", tree.Olympiads[0].ID)
	require.Equal(t, "BOI", tree.Olympiads[1].ID)
	require.Equal(t, "other", tree.Olympiads[2].ID)

	lio := tree.Olympiads[0]
	require.Equal(t, 7, lio.Count)
	require.Len(t, lio.Years, 1)
	require.Equal(t, "2025", lio.Years[0].ID)
	require.Equal(t, 7, lio.Years[0].Count)
	require.Equal(t, []string{"school", "national"}, stageIDs(lio.Years[0].Stages))

	national := lio.Years[0].Stages[1]
	require.Equal(t, "national", national.ID)
	require.Equal(t, 4, national.Count)
	require.Equal(t, []FilterDivision{
		{ID: "junior", Count: 2},
		{ID: "senior", Count: 1},
		{ID: "both", Count: 1},
	}, national.Divisions)

	boi := tree.Olympiads[1]
	require.Equal(t, 2, boi.Count)
	require.Equal(t, "2024", boi.Years[0].ID)
	require.Empty(t, boi.Years[0].Stages)

	other := tree.Olympiads[2]
	require.Equal(t, 4, other.Count)
	require.Empty(t, other.Years)
}

func TestNormalizeYear(t *testing.T) {
	require.Equal(t, "2025", NormalizeYear("2024/2025"))
	require.Equal(t, "2025", NormalizeYear("2025"))
	require.Equal(t, "", NormalizeYear("  "))
	require.Equal(t, "soon", NormalizeYear("soon"))
}

func stageIDs(stages []FilterStage) []string {
	ids := make([]string, len(stages))
	for i, stage := range stages {
		ids[i] = stage.ID
	}
	return ids
}

func TestSourceFiltersAndLegacyCompatibility(t *testing.T) {
	rows := []OriginCount{
		{Olympiad: "LIO", Org: "PPS", Year: "2024/2025", Stage: "national", Divisions: []string{"junior"}, Count: 2},
		{Org: " pPs ", Year: "2025", Stage: "national", Count: 3},
		{Org: "other", Year: "2024", Count: 4},
		{Olympiad: "BOI", Org: "PPS", Year: "2023", Count: 1},
	}
	tree := BuildFilterTree(rows)
	require.Equal(t, []FilterSource{
		{ID: "LIO", Kind: "olympiad", Count: 2, Years: tree.Olympiads[0].Years},
		{ID: "BOI", Kind: "olympiad", Count: 1, Years: tree.Olympiads[1].Years},
		{ID: "PPS", Kind: "institution", Count: 3, Years: []FilterYear{}},
		{ID: "other", Kind: "other", Count: 4, Years: []FilterYear{}},
	}, tree.Sources)
	require.Equal(t, 7, tree.Olympiads[2].Count)
	require.Len(t, tree.Olympiads[2].Years, 2) // legacy includes years on blank olympiads
	require.Equal(t, 10, tree.Sources[0].Count+tree.Sources[1].Count+tree.Sources[2].Count+tree.Sources[3].Count)
	require.Empty(t, BuildFilterTree(nil).Sources)
}

func TestSourceID(t *testing.T) {
	for _, tc := range []struct{ olympiad, org, want string }{
		{"LIO", "PPS", "LIO"}, {"BOI", "pps", "BOI"}, {"", " pPs ", "PPS"},
		{"  ", "PPS", "PPS"}, {"", "unknown", "other"}, {"", "", "other"},
	} {
		require.Equal(t, tc.want, SourceID(tc.olympiad, tc.org))
	}
}

func TestFilterTreeCountsReusedTasksOncePerNode(t *testing.T) {
	tree := BuildFilterTree([]OriginCount{
		{Olympiad: "LIO", Year: "2020", Stage: "national", Divisions: []string{"junior"}, Count: 1, TaskIDs: []string{"old"}},
		{Olympiad: "LIO", Year: "2027", Stage: "school", Divisions: []string{"junior", "senior"}, Count: 2, TaskIDs: []string{"old", "new"}},
		{Olympiad: "LIO", Year: "2026/2027", Stage: "school", Divisions: []string{"senior", "junior"}, Count: 1, TaskIDs: []string{"old"}},
		{Olympiad: "LIO", Year: "2027", Stage: "national", Divisions: []string{"junior"}, Count: 1, TaskIDs: []string{"old"}},
		{Olympiad: "BOI", Year: "2027", Stage: "national", Count: 1, TaskIDs: []string{"old"}},
	})
	lio := tree.Sources[0]
	require.Equal(t, 2, lio.Count)
	require.Equal(t, "2027", lio.Years[0].ID)
	require.Equal(t, 2, lio.Years[0].Count)
	require.Equal(t, "school", lio.Years[0].Stages[0].ID)
	require.Equal(t, 2, lio.Years[0].Stages[0].Count)
	require.Equal(t, []FilterDivision{{ID: "both", Count: 2}}, lio.Years[0].Stages[0].Divisions)
	require.Equal(t, "2020", lio.Years[1].ID)
	require.Equal(t, 1, lio.Years[1].Count)
	require.Equal(t, 1, tree.Sources[1].Count)
	require.Equal(t, lio.Count, tree.Olympiads[0].Count)
}
