// Package class lets teachers group pupils, assign tasks and follow results.
//
// A pupil joins with a code and uses their own account. Joining lets the
// teacher see the pupil's name, results and code for the assigned tasks only.
package class

import (
	"time"

	"github.com/google/uuid"
)

// Class is a teacher's group of pupils.
type Class struct {
	ID          int64
	Name        string
	JoinCode    string
	MemberCount int
	TaskIDs     []string
}

// Details is everything a teacher sees on the class page.
type Details struct {
	Class
	Tasks   []Task
	Members []Member
}

// Task is a task assigned to a class.
type Task struct {
	ShortID  string
	FullName string
	DueOn    *time.Time // calendar date in Latvia, inclusive
}

// Member is a pupil and their best result per assigned task short ID.
type Member struct {
	UserUUID  uuid.UUID
	Username  string
	Firstname string
	Lastname  string
	Scores    map[string]Score
}

// Score is the pupil's best finished submission for a task, the earliest one
// on ties.
type Score struct {
	SubmShortID    string
	ReceivedTenths int
	PossibleTenths int
	Late           bool // submitted after the due date
}

// Solved reports whether the score is full.
func (s Score) Solved() bool {
	return s.PossibleTenths > 0 && s.ReceivedTenths >= s.PossibleTenths
}

// Assignment is a class as its pupil sees it.
type Assignment struct {
	ClassID     int64
	ClassName   string
	TeacherName string
	Tasks       []Task
	Scores      map[string]Score
}

// Invite is what a join link shows before joining.
type Invite struct {
	ClassID     int64
	ClassName   string
	TeacherName string
	TeacherUUID uuid.UUID
	Joined      bool
}

// Teacher is an account allowed to create classes.
type Teacher struct {
	UserUUID   uuid.UUID
	Username   string
	Firstname  string
	Lastname   string
	ClassCount int
}
