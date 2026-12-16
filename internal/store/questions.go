package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Member is another account of the family, as anyone may see it.
type Member struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"displayName"`
	// BirthYear comes from the GoTree person the account picked as itself;
	// 0 when unknown.
	BirthYear int `json:"birthYear,omitempty"`
}

// Question is one account asking another to tell about something.
type Question struct {
	ID        int64  `json:"id"`
	From      Member `json:"from"`
	To        Member `json:"to"`
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt"`
	Declined  bool   `json:"declined"`
	// Answered tells the recipient that one of their entries answers it.
	// The asker only learns of answers they may read, in Answers.
	Answered bool `json:"answered"`
	// Answers are the ids of the answering entries the viewer may read:
	// for the recipient all of them, for the asker the shared, confirmed
	// ones.
	Answers []int64 `json:"answers"`
}

// Questions are those asked of an account and those it asked.
type Questions struct {
	Received []Question `json:"received"`
	Asked    []Question `json:"asked"`
}

// Members lists every account but the given one.
func (s *Store) Members(ctx context.Context, userID int64) ([]Member, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, display_name, gotree_birth_year FROM users WHERE id <> ?
		ORDER BY display_name COLLATE NOCASE`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ID, &m.DisplayName, &m.BirthYear); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// Ask stores a question from one account to another.
func (s *Store) Ask(ctx context.Context, from, to int64, text string) (Question, error) {
	text = clip(strings.Join(strings.Fields(strings.ToValidUTF8(text, "")), " "), MaxPrompt)
	if text == "" {
		return Question{}, invalid("question_empty", nil, "the question is empty")
	}
	if from == to {
		return Question{}, invalid("question_self", nil, "ask someone else")
	}
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = ?)`, to).
		Scan(&exists); err != nil {
		return Question{}, err
	}
	if !exists {
		return Question{}, invalid("question_to", nil, "no such account")
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO questions (from_user_id, to_user_id, text, created_at)
		VALUES (?, ?, ?, ?)`, from, to, text, s.stamp())
	if err != nil {
		return Question{}, err
	}
	id, _ := res.LastInsertId()
	list, err := s.questions(ctx, from, `q.id = ?`, id)
	if err != nil {
		return Question{}, err
	}
	return list[0], nil
}

// QuestionsOf returns the questions asked of the user and by the user,
// oldest first.
func (s *Store) QuestionsOf(ctx context.Context, userID int64) (Questions, error) {
	received, err := s.questions(ctx, userID, `q.to_user_id = ?`, userID)
	if err != nil {
		return Questions{}, err
	}
	asked, err := s.questions(ctx, userID, `q.from_user_id = ?`, userID)
	return Questions{Received: received, Asked: asked}, err
}

func (s *Store) questions(ctx context.Context, viewer int64, where string, arg any) ([]Question, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT q.id, q.text, q.created_at, q.declined_at IS NOT NULL,
			f.id, f.display_name, t.id, t.display_name
		FROM questions q JOIN users f ON f.id = q.from_user_id JOIN users t ON t.id = q.to_user_id
		WHERE `+where+` ORDER BY q.created_at, q.id`, arg)
	if err != nil {
		return nil, err
	}
	list := []Question{}
	for rows.Next() {
		q := Question{Answers: []int64{}}
		if err := rows.Scan(&q.ID, &q.Text, &q.CreatedAt, &q.Declined, &q.From.ID, &q.From.DisplayName,
			&q.To.ID, &q.To.DisplayName); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, q)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range list {
		q := &list[i]
		answers, err := s.db.QueryContext(ctx, `SELECT id, user_id = ? OR (shared = 1 AND status = ?)
			FROM entries WHERE question_id = ? ORDER BY recorded_at, id`, viewer, StatusConfirmed, q.ID)
		if err != nil {
			return nil, err
		}
		for answers.Next() {
			var id int64
			var visible bool
			if err := answers.Scan(&id, &visible); err != nil {
				answers.Close()
				return nil, err
			}
			if q.To.ID == viewer {
				q.Answered = true
			}
			if visible {
				q.Answers = append(q.Answers, id)
			}
		}
		answers.Close()
		if err := answers.Err(); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// Withdraw deletes a question its asker no longer wants answered; entries
// that answer it keep their prompt.
func (s *Store) Withdraw(ctx context.Context, userID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM questions WHERE id = ? AND from_user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Decline marks a question its recipient does not want to answer, or with
// declined false takes that back.
func (s *Store) Decline(ctx context.Context, userID, id int64, declined bool) error {
	var at any
	if declined {
		at = s.stamp()
	}
	res, err := s.db.ExecContext(ctx, `UPDATE questions SET declined_at = ? WHERE id = ? AND to_user_id = ?`,
		at, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// questionFor returns the id of a question asked of the user, or nil when
// there is none with that id: it may have been withdrawn while the answer
// waited on the phone, and the recording must not be lost for that.
func (s *Store) questionFor(ctx context.Context, userID, id int64) (any, error) {
	if id == 0 {
		return nil, nil
	}
	var found int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM questions WHERE id = ? AND to_user_id = ?`, id, userID).
		Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return found, nil
}
