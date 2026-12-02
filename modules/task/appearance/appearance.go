// Package appearance stores secondary contest appearances on tasks.
package appearance

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/programme-lv/backend/modules/task/srvc"
)

var (
	ErrInvalid  = errors.New("invalid appearance")
	ErrConflict = errors.New("task revision conflict")
	ErrNotFound = errors.New("task not found")
	yearPattern = regexp.MustCompile(`^[0-9]{4}(/[0-9]{4})?$`)
)

type Assignment struct {
	Appearances []srvc.Appearance `json:"appearances"`
	Revision    int64             `json:"revision"`
}
type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// normalize rejects duplicate tuples, including tuples with differing divisions.
func normalize(input []srvc.Appearance) ([]srvc.Appearance, error) {
	if input == nil {
		return nil, ErrInvalid
	}
	out := make([]srvc.Appearance, 0, len(input))
	seen := map[string]bool{}
	for _, a := range input {
		a.Olympiad = strings.TrimSpace(a.Olympiad)
		if a.Olympiad == "" || strings.EqualFold(a.Olympiad, "other") || strings.EqualFold(a.Olympiad, "PPS") || !utf8.ValidString(a.Olympiad) || utf8.RuneCountInString(a.Olympiad) > 100 {
			return nil, ErrInvalid
		}
		for _, r := range a.Olympiad {
			if unicode.IsControl(r) {
				return nil, ErrInvalid
			}
		}
		rawYear := strings.TrimSpace(a.Year)
		if !yearPattern.MatchString(rawYear) {
			return nil, ErrInvalid
		}
		a.Year = srvc.NormalizeYear(rawYear)
		if len(a.Year) != 4 || a.Year == "0000" {
			return nil, ErrInvalid
		}
		switch a.Stage {
		case "school", "municipal", "national", "selection":
		default:
			return nil, ErrInvalid
		}
		if len(a.Divisions) == 0 || len(a.Divisions) > 2 {
			return nil, ErrInvalid
		}
		divisions := map[string]bool{}
		for _, d := range a.Divisions {
			if (d != "junior" && d != "senior") || divisions[d] {
				return nil, ErrInvalid
			}
			divisions[d] = true
		}
		a.Divisions = make([]string, 0, len(divisions))
		for _, d := range []string{"junior", "senior"} {
			if divisions[d] {
				a.Divisions = append(a.Divisions, d)
			}
		}
		key := a.Olympiad + "\x00" + a.Year + "\x00" + a.Stage
		if seen[key] {
			return nil, ErrInvalid
		}
		seen[key] = true
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Olympiad != b.Olympiad {
			return a.Olympiad < b.Olympiad
		}
		if a.Year != b.Year {
			return a.Year < b.Year
		}
		return a.Stage < b.Stage
	})
	return out, nil
}

const canonical = `COALESCE((SELECT task_id FROM task_aliases WHERE alias=$1), $1)`

func (s *Store) Get(ctx context.Context, id string) (Assignment, error) {
	var a Assignment
	err := s.pool.QueryRow(ctx, `SELECT appearances,revision FROM tasks WHERE short_id=`+canonical, id).Scan(&a.Appearances, &a.Revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return Assignment{}, ErrNotFound
	}
	return a, err
}

// Replace uses the task row lock and task revision shared with ordinary edits.
func (s *Store) Replace(ctx context.Context, id string, input []srvc.Appearance, expected int64) (Assignment, error) {
	appearances, err := normalize(input)
	if err != nil || expected < 0 {
		return Assignment{}, ErrInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Assignment{}, err
	}
	defer tx.Rollback(ctx)
	var a Assignment
	var taskID string
	err = tx.QueryRow(ctx, `SELECT short_id,appearances,revision FROM tasks WHERE short_id=`+canonical+` FOR UPDATE`, id).Scan(&taskID, &a.Appearances, &a.Revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return Assignment{}, ErrNotFound
	}
	if err != nil {
		return Assignment{}, err
	}
	if a.Revision != expected {
		return Assignment{}, ErrConflict
	}
	encoded, err := json.Marshal(appearances)
	if err != nil {
		return Assignment{}, err
	}
	var changed bool
	err = tx.QueryRow(ctx, `SELECT appearances IS DISTINCT FROM $2::jsonb FROM tasks WHERE short_id=$1`, taskID, encoded).Scan(&changed)
	if err != nil {
		return Assignment{}, err
	}
	if changed {
		err = tx.QueryRow(ctx, `UPDATE tasks SET appearances=$2::jsonb,revision=revision+1 WHERE short_id=$1 RETURNING revision`, taskID, encoded).Scan(&a.Revision)
		if err != nil {
			return Assignment{}, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return Assignment{}, err
	}
	a.Appearances = appearances
	return a, nil
}
