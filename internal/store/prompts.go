package store

import "context"

// AnsweredPrompt is a story prompt the user answered, and when last.
type AnsweredPrompt struct {
	Prompt string `json:"prompt"`
	At     string `json:"at"`
}

// AnsweredPrompts lists the prompts the user's entries answer, each once
// with the time of its latest answer.
func (s *Store) AnsweredPrompts(ctx context.Context, userID int64) ([]AnsweredPrompt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT prompt, MAX(created_at) FROM entries
		WHERE user_id = ? AND prompt <> '' GROUP BY prompt ORDER BY prompt`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []AnsweredPrompt{}
	for rows.Next() {
		var p AnsweredPrompt
		if err := rows.Scan(&p.Prompt, &p.At); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}
