package http

import (
	"context"
	"time"

	"github.com/programme-lv/backend/modules/task/highlight"
	"github.com/programme-lv/backend/modules/task/srvc"
)

// TaskPreview is the JSON element of GET /tasks.
type TaskPreview struct {
	HighlightedTags  []highlight.Label  `json:"highlighted_tags,omitempty"`
	ShortId          string             `json:"short_id"`
	FullName         string             `json:"full_name"`
	IllustrImg       *IllustrationImage `json:"illustr_img"`
	DifficultyRating int                `json:"difficulty_rating"`
	OriginOlympiad   string             `json:"origin_olympiad"`
	SourceID         string             `json:"source_id"`
	OriginYear       string             `json:"origin_year"`
	OlympStage       string             `json:"olymp_stage"`
	OriginDivisions  []string           `json:"origin_divisions"`
	OriginNote       string             `json:"origin_note"`
	OriginNoteShort  string             `json:"origin_note_short"`
	Appearances      []srvc.Appearance  `json:"appearances,omitempty"`
	// CommunityStats is omitted when the task has no completed attempts or
	// when optional stats are unavailable.
	CommunityStats *CommunityStats `json:"community_stats,omitempty"`
}

// CommunityStats is aggregate, non-attributable community activity for a task.
// Only positive verdict counts are present and their sum equals UniqueAttempted.
type CommunityStats struct {
	UniqueSolvers   int            `json:"unique_solvers"`
	UniqueAttempted int            `json:"unique_attempted"`
	Verdicts        map[string]int `json:"verdicts"`
}

// TaskFilterTree is the JSON body of GET /task-filters.
type TaskFilterTree struct {
	Olympiads []TaskFilterOlympiad `json:"olympiads"`
	Sources   []TaskFilterSource   `json:"sources"`
}

// TaskFilterSource is one source in the filter catalog.
type TaskFilterSource struct {
	ID    string           `json:"id"`
	Kind  string           `json:"kind"`
	Count int              `json:"count"`
	Years []TaskFilterYear `json:"years"`
}

// TaskFilterOlympiad is one origin olympiad in the filter catalog.
type TaskFilterOlympiad struct {
	ID    string           `json:"id"`
	Count int              `json:"count"`
	Years []TaskFilterYear `json:"years"`
}

// TaskFilterYear is one edition year under an olympiad.
type TaskFilterYear struct {
	ID     string            `json:"id"`
	Count  int               `json:"count"`
	Stages []TaskFilterStage `json:"stages"`
}

// TaskFilterStage is one olympiad stage under a year.
type TaskFilterStage struct {
	ID        string               `json:"id"`
	Count     int                  `json:"count"`
	Divisions []TaskFilterDivision `json:"divisions"`
}

// TaskFilterDivision is one age-group bucket under a stage.
type TaskFilterDivision struct {
	ID    string `json:"id"`
	Count int    `json:"count"`
}

// Example is a sample input/output pair or an interactive trace shown in the task statement.
type Example struct {
	Input  string `json:"input"`
	Output string `json:"output"`
	Trace  string `json:"trace,omitempty"`
	MdNote string `json:"md_note,omitempty"`
}

// MdStatement is the markdown statement shown to solvers.
type MdStatement struct {
	Story   string `json:"story"`
	Input   string `json:"input"`
	Output  string `json:"output"`
	Notes   string `json:"notes"`
	Scoring string `json:"scoring"`
	Talk    string `json:"talk"`
	Example string `json:"example"`
}

// VisInputSubtask is a subtask whose test inputs are visible to solvers.
type VisInputSubtask struct {
	SubtaskID  int                 `json:"subtask"`
	TestInputs []TestWithOnlyInput `json:"inputs"`
}

// TestWithOnlyInput is a visible test input without the corresponding output.
type TestWithOnlyInput struct {
	TestID int    `json:"test_id"`
	Input  string `json:"input"`
}

// StatementImage is an image embedded in the markdown statement.
type StatementImage struct {
	ObjectKey string `json:"object_key"`
	Filename  string `json:"filename"`
	HttpUrl   string `json:"http_url"`
	WidthPx   int    `json:"width_px"`
	HeightPx  int    `json:"height_px"`
	SzInBytes int    `json:"sz_in_bytes"`
}

// IllustrationImage is the image shown next to the task in lists and the task view.
type IllustrationImage struct {
	HttpUrl     string `json:"http_url"`
	ListHttpUrl string `json:"list_http_url"`
	ViewHttpUrl string `json:"view_http_url"`
	WidthPx     int    `json:"width_px"`
	HeightPx    int    `json:"height_px"`
	SzInBytes   int    `json:"sz_in_bytes"`
}

// Task is the JSON body for GET /tasks/{taskId}.
// DefaultMDStatement is Latvian if present, otherwise English, otherwise the first statement.
// OriginNotes maps language code to origin text.
// TestingType is "checker" or "interactor".
type Task struct {
	HighlightedTags      []highlight.Label  `json:"highlighted_tags,omitempty"`
	ShortTaskID          string             `json:"short_task_id"`
	TaskFullName         string             `json:"task_full_name"`
	MemoryLimitMegabytes int                `json:"memory_limit_megabytes"`
	CPUTimeLimitSeconds  float64            `json:"cpu_time_limit_seconds"`
	OriginOlympiad       string             `json:"origin_olympiad"`
	SourceID             string             `json:"source_id"`
	IllustrationImg      *IllustrationImage `json:"illustration_img"`
	DifficultyRating     *int               `json:"difficulty_rating"`
	DefaultMDStatement   MdStatement        `json:"default_md_statement"`
	StatementImages      []StatementImage   `json:"statement_images"`
	Examples             []Example          `json:"examples"`
	OriginNotes          map[string]string  `json:"origin_notes"`
	OriginNotesShort     map[string]string  `json:"origin_notes_short"`
	Appearances          []srvc.Appearance  `json:"appearances,omitempty"`
	VisibleInputSubtasks []VisInputSubtask  `json:"visible_input_subtasks"`
	StatementSubtasks    []SubtaskOverview  `json:"statement_subtasks"`
	TestingType          string             `json:"testing_type"`
	TestsVersion         int                `json:"tests_version"`
	CreatedAt            string             `json:"created_at"`
}

// SubtaskOverview is a scoring group shown in the statement.
type SubtaskOverview struct {
	SubtaskID    int               `json:"subtask"`
	Score        int               `json:"score"`
	Descriptions map[string]string `json:"descriptions"`
}

func mapTaskMdStatement(md *srvc.MarkdownStatement) MdStatement {
	if md == nil {
		return MdStatement{}
	}
	return MdStatement{
		Story:   md.Story,
		Input:   md.Input,
		Output:  md.Output,
		Notes:   md.Notes,
		Scoring: md.Scoring,
		Talk:    md.Talk,
		Example: md.Example,
	}
}

// mapTaskExamples copies examples and picks one markdown note: Latvian, else English, else any.
func mapTaskExamples(examples []srvc.Example) []Example {
	response := make([]Example, len(examples))
	for i, e := range examples {
		mdNote := ""
		if e.MdNote != nil {
			if v, ok := e.MdNote["lv"]; ok {
				mdNote = v
			} else if v, ok := e.MdNote["en"]; ok {
				mdNote = v
			} else {
				for _, v := range e.MdNote {
					mdNote = v
					break
				}
			}
		}
		response[i] = Example{
			Input:  e.Input,
			Output: e.Output,
			Trace:  e.Trace,
			MdNote: mdNote,
		}
	}
	return response
}

func (h *taskHttpHandler) mapTaskResponse(task srvc.Task) Task {
	difficultyRating := new(int)
	if task.DifficultyRating != 0 {
		difficultyRating = new(int)
		*difficultyRating = task.DifficultyRating
	}

	originNotes := task.OriginNotes
	originNotesAsAMap := make(map[string]string)
	originNotesShort := make(map[string]string)
	for _, originNote := range originNotes {
		originNotesAsAMap[originNote.Lang] = originNote.Info
		originNotesShort[originNote.Lang] = originNote.InfoShort
	}

	mdStatements := task.MdStatements
	defaultMdStatement := MdStatement{}
	foundMd := false
	for _, mdStatement := range mdStatements {
		if mdStatement.LangIso639 == "lv" {
			defaultMdStatement = mapTaskMdStatement(&mdStatement)
			foundMd = true
			break
		}
	}
	if !foundMd {
		for _, mdStatement := range mdStatements {
			if mdStatement.LangIso639 == "en" {
				defaultMdStatement = mapTaskMdStatement(&mdStatement)
				foundMd = true
				break
			}
		}
	}
	if !foundMd {
		defaultMdStatement = mapTaskMdStatement(&mdStatements[0])
	}

	visInputSubtasks := make([]VisInputSubtask, 0)
	for _, visInputSt := range task.VisInpSubtasks {
		testInputs := make([]TestWithOnlyInput, 0)
		for _, test := range visInputSt.Tests {
			testInputs = append(testInputs, TestWithOnlyInput{
				TestID: test.TestId,
				Input:  test.Input,
			})
		}
		visInputSubtasks = append(visInputSubtasks, VisInputSubtask{
			SubtaskID:  visInputSt.SubtaskId,
			TestInputs: testInputs,
		})
	}

	subtasks := make([]SubtaskOverview, 0)
	for i, subtask := range task.Subtasks {
		subtasks = append(subtasks, SubtaskOverview{
			SubtaskID:    i + 1,
			Score:        subtask.Score,
			Descriptions: subtask.Descriptions,
		})
	}

	testingType := "checker"
	if task.Interactor != "" {
		testingType = "interactor"
	}

	response := Task{
		ShortTaskID:          task.ShortId,
		TaskFullName:         task.DefaultFullName(),
		MemoryLimitMegabytes: task.MemLimMegabytes,
		CPUTimeLimitSeconds:  task.CpuTimeLimSecs,
		OriginOlympiad:       task.OriginOlympiad,
		SourceID:             srvc.SourceID(task.OriginOlympiad, task.OriginOrg),
		IllustrationImg:      h.mapTaskIllustrImg(task.IllustrImg),
		DifficultyRating:     difficultyRating,
		DefaultMDStatement:   defaultMdStatement,
		StatementImages:      h.mapTaskStatementImages(task.MdImages),
		Examples:             mapTaskExamples(task.Examples),
		OriginNotes:          originNotesAsAMap,
		OriginNotesShort:     originNotesShort,
		Appearances:          task.Appearances,
		VisibleInputSubtasks: visInputSubtasks,
		StatementSubtasks:    subtasks,
		TestingType:          testingType,
		TestsVersion:         task.TestsVersion,
		CreatedAt:            task.CreatedAt.Format(time.RFC3339),
	}
	return response
}

func (h *taskHttpHandler) mapTaskIllustrImg(illustrImg *srvc.IllustrationImage) *IllustrationImage {
	if illustrImg == nil || illustrImg.ObjectKey == "" {
		return nil
	}

	listURL, viewURL, fullURL, err := h.taskSrvc.GetIllustrationAssetURLs(context.TODO(), illustrImg.ObjectKey)
	if err != nil {
		return nil
	}

	return &IllustrationImage{
		HttpUrl:     fullURL,
		ListHttpUrl: listURL,
		ViewHttpUrl: viewURL,
		WidthPx:     illustrImg.WidthPx,
		HeightPx:    illustrImg.HeightPx,
		SzInBytes:   illustrImg.SzInBytes,
	}
}

func (h *taskHttpHandler) mapTaskPreview(preview srvc.TaskPreview) TaskPreview {
	divisions := preview.OriginDivisions
	if divisions == nil {
		divisions = []string{}
	}
	return TaskPreview{
		ShortId:          preview.ShortId,
		FullName:         preview.DefaultFullName(),
		IllustrImg:       h.mapTaskIllustrImg(preview.IllustrImg),
		DifficultyRating: preview.DifficultyRating,
		OriginOlympiad:   srvc.NormalizeOlympiad(preview.OriginOlympiad),
		SourceID:         srvc.SourceID(preview.OriginOlympiad, preview.OriginOrg),
		OriginYear:       srvc.NormalizeYear(preview.OriginYear),
		OlympStage:       preview.OlympStage,
		OriginDivisions:  divisions,
		OriginNote:       preview.OriginNote,
		OriginNoteShort:  preview.OriginNoteShort,
		Appearances:      preview.Appearances,
	}
}

func mapFilterTree(tree srvc.FilterTree) TaskFilterTree {
	olympiads := mapFilterOlympiads(tree.Olympiads)
	sources := make([]TaskFilterSource, 0, len(tree.Sources))
	for _, source := range tree.Sources {
		sources = append(sources, TaskFilterSource{
			ID:    source.ID,
			Kind:  source.Kind,
			Count: source.Count,
			Years: mapFilterYears(source.Years),
		})
	}
	return TaskFilterTree{Olympiads: olympiads, Sources: sources}
}

func mapFilterOlympiads(input []srvc.FilterOlympiad) []TaskFilterOlympiad {
	olympiads := make([]TaskFilterOlympiad, 0, len(input))
	for _, olympiad := range input {
		olympiads = append(olympiads, TaskFilterOlympiad{
			ID:    olympiad.ID,
			Count: olympiad.Count,
			Years: mapFilterYears(olympiad.Years),
		})
	}
	return olympiads
}

func mapFilterYears(input []srvc.FilterYear) []TaskFilterYear {
	years := make([]TaskFilterYear, 0, len(input))
	for _, year := range input {
		stages := make([]TaskFilterStage, 0, len(year.Stages))
		for _, stage := range year.Stages {
			divisions := make([]TaskFilterDivision, 0, len(stage.Divisions))
			for _, division := range stage.Divisions {
				divisions = append(divisions, TaskFilterDivision{ID: division.ID, Count: division.Count})
			}
			stages = append(stages, TaskFilterStage{ID: stage.ID, Count: stage.Count, Divisions: divisions})
		}
		years = append(years, TaskFilterYear{ID: year.ID, Count: year.Count, Stages: stages})
	}
	return years
}

func (h *taskHttpHandler) mapTaskStatementImages(images []srvc.StatementImage) []StatementImage {
	response := make([]StatementImage, len(images))
	for i, image := range images {
		httpUrl, err := h.taskSrvc.GetHttpUrlForStatementImage(context.TODO(), image.ObjectKey)
		if err != nil {
			httpUrl = ""
		}
		response[i] = StatementImage{
			ObjectKey: image.ObjectKey,
			Filename:  image.Filename,
			HttpUrl:   httpUrl,
			WidthPx:   image.WidthPx,
			HeightPx:  image.HeightPx,
			SzInBytes: image.SzInBytes,
		}
	}
	return response
}
