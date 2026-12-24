package srvc

import (
	"time"

	"github.com/thoas/go-funk"
)

// Appearance is a contest in which an existing task was used again.
type Appearance struct {
	Olympiad  string   `json:"olympiad"`
	Year      string   `json:"year"`
	Stage     string   `json:"stage"`
	Divisions []string `json:"divisions"`
}

type TaskPreview struct {
	ShortId string

	FullName map[string]string
	OrigLang string

	IllustrImg *IllustrationImage

	DifficultyRating int

	OriginOlympiad  string
	OriginNote      string
	OriginNoteShort string
	OriginOrg       string
	OriginYear      string
	OlympStage      string
	OriginDivisions []string
	Appearances     []Appearance
}

type Task struct {
	// url slug friendly identifier
	ShortId string

	// first insert time; set by the database
	CreatedAt time.Time

	// full name of the task in multiple languages (key: ISO 639 code)
	FullName map[string]string

	// original language of the task (ISO 639 code), may be empty
	OrigLang string

	// markdown with todos, notes, etc.
	Readme string

	// illustration image
	IllustrImg *IllustrationImage

	// constraints
	MemLimMegabytes int
	CpuTimeLimSecs  float64

	// metadata (origin, difficulty)
	OriginOlympiad   string
	OriginNotes      []OriginNote
	DifficultyRating int
	OriginOrg        string
	OriginYear       string
	OlympStage       string
	OriginDivisions  []string
	Appearances      []Appearance

	// statement
	MdStatements   []MarkdownStatement
	MdImages       []StatementImage
	VisInpSubtasks []VisibleInputSubtask
	Examples       []Example
	Subtasks       []Subtask

	// testing
	Tests        []Test
	Checker      string
	Interactor   string
	TestsVersion int
	Revision     int

	// scoring
	TestGroups []TestGroup

	// metadata: authors (free-form names)
	Authors []string

	// metadata: problem tags (free-form short labels)
	ProblemTags []string

	// leftover files under TaskZip archive/
	Archive []ArchiveFile

	Solutions []Solution
}

type ArchiveFile struct {
	Path      string
	ObjectKey string
	SzInBytes int
}

func (t *Task) CpuMillis() int {
	return int(t.CpuTimeLimSecs * 1000)
}

func (t *Task) MemoryKiB() int {
	// The column says megabytes, but TaskZip and the admin API set it in MiB.
	return t.MemLimMegabytes * 1024
}

func (t *Task) CheckerPtr() *string {
	if t.Checker != "" {
		return &t.Checker
	}
	return nil
}

func (t *Task) InteractorPtr() *string {
	if t.Interactor != "" {
		return &t.Interactor
	}
	return nil
}

// DefaultFullName prefers OrigLang, then lv, then any remaining name.
func (t *Task) DefaultFullName() string {
	if t.FullName == nil {
		return ""
	}
	if t.OrigLang != "" {
		if v, ok := t.FullName[t.OrigLang]; ok {
			return v
		}
	}
	if v, ok := t.FullName["lv"]; ok {
		return v
	}
	for _, v := range t.FullName {
		return v
	}
	return ""
}

type Example struct {
	Input  string
	Output string
	Trace  string
	MdNote map[string]string
}

type VisibleInputSubtask struct {
	SubtaskId int
	Tests     []VisInpSubtaskTest
}

type VisInpSubtaskTest struct {
	TestId int
	Input  string
}

type MarkdownStatement struct {
	LangIso639 string // primary key of the statement of task

	Story   string
	Input   string
	Output  string
	Notes   string
	Scoring string
	Talk    string // communication in interactive tasks
	Example string // example in interactive tasks
}

type IllustrationImage struct {
	ObjectKey string // Derived at runtime; never persisted.
	SHA256    string
	Ext       string
	WidthPx   int
	HeightPx  int
	SzInBytes int
}

type StatementImage struct {
	ObjectKey string // Derived at runtime; never persisted.
	SHA256    string
	Filename  string // filename of the image, e.g., nekoks.png
	WidthPx   int    // original width in pixels
	HeightPx  int    // original height in pixels
	SzInBytes int
}

type Subtask struct {
	Score   int
	TestIDs []int

	Descriptions map[string]string
}

type TaskEvalTestGroupInformation struct {
	TestGroupID int
	Score       int
	Subtask     int
}

type Test struct {
	InpSha2 string
	AnsSha2 string
}

type TestGroup struct {
	Points int
	Public bool
	// Subtask int
	TestIDs []int
}

// FindTestgroupSubtasks returns 1-based subtask IDs that include tests from the given 1-based test group.
func (t *Task) FindTestgroupSubtasks(testGroupId int) []int {
	tests := make([]int, 0)
	tests = append(tests, t.TestGroups[testGroupId-1].TestIDs...)

	subtasks := make([]int, 0)
	for i, subtask := range t.Subtasks {
		for _, test := range subtask.TestIDs {
			if funk.ContainsInt(tests, test) {
				subtasks = append(subtasks, i+1)
				break
			}
		}
	}
	return subtasks
}

type OriginNote struct {
	Lang      string
	Info      string
	InfoShort string
}

// DefaultFullName prefers OrigLang, then lv, then any remaining name.
func (t *TaskPreview) DefaultFullName() string {
	if t.FullName == nil {
		return ""
	}
	if t.OrigLang != "" {
		if v, ok := t.FullName[t.OrigLang]; ok {
			return v
		}
	}
	if v, ok := t.FullName["lv"]; ok {
		return v
	}
	for _, v := range t.FullName {
		return v
	}
	return ""
}

type Solution struct {
	Fname    string
	Content  string
	Subtasks []int // which subtasks should it solve
}
