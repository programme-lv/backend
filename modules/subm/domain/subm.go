package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrDuplicateSubmission = errors.New("duplicate submission")

type Subm struct {
	UUID         uuid.UUID
	ShortID      string
	Content      string
	AuthorUUID   uuid.UUID
	TaskShortID  string
	LangShortID  string
	CurrEvalUUID uuid.UUID
	CreatedAt    time.Time
}
