package store

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// User is an account.
type User struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	IsAdmin     bool   `json:"isAdmin"`
	CreatedAt   string `json:"createdAt"`
	// Entries counts all entries of the account, for the admin page.
	Entries int `json:"entries"`
}

// UserInput creates or changes an account; an empty Password keeps the
// current one when changing.
type UserInput struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
	IsAdmin     bool   `json:"isAdmin"`
}

// MinPasswordLength applies to every password set through the store.
const MinPasswordLength = 8

// Usernames also name the account's folder in the journal directory.
var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)

const pbkdf2Iterations = 600_000

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, 32)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", pbkdf2Iterations, enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

func checkPassword(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter <= 0 {
		return false
	}
	enc := base64.RawStdEncoding
	salt, err1 := enc.DecodeString(parts[2])
	want, err2 := enc.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// A fixed hash to compare against when the username is unknown, so that
// unknown and known usernames take the same time.
var dummyHash, _ = hashPassword("not a real password")

func (in *UserInput) normalize(creating bool) error {
	in.Username = strings.ToLower(strings.TrimSpace(in.Username))
	in.DisplayName = strings.Join(strings.Fields(in.DisplayName), " ")
	if creating && !usernamePattern.MatchString(in.Username) {
		return invalid("invalid_username", nil, "username: 1–32 lowercase letters, digits, '.', '_' or '-'")
	}
	if in.DisplayName == "" {
		in.DisplayName = in.Username
	}
	if (creating || in.Password != "") && len([]rune(in.Password)) < MinPasswordLength {
		return invalid("password_too_short", map[string]any{"min": MinPasswordLength},
			"password: at least %d characters", MinPasswordLength)
	}
	return nil
}

const userCols = `u.id, u.username, u.display_name, u.is_admin, u.created_at,
	(SELECT count(*) FROM entries e WHERE e.user_id = u.id)`

func scanUser(row scanner) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.IsAdmin, &u.CreatedAt, &u.Entries)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// CountUsers reports how many accounts exist.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

// CreateUser adds an account.
func (s *Store) CreateUser(ctx context.Context, in UserInput) (User, error) {
	if err := in.normalize(true); err != nil {
		return User{}, err
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		return User{}, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO users (username, display_name, password_hash, is_admin, created_at)
		VALUES (?, ?, ?, ?, ?)`, in.Username, in.DisplayName, hash, in.IsAdmin, s.stamp())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return User{}, conflict("username_taken", map[string]any{"username": in.Username}, "username %q is taken",
				in.Username)
		}
		return User{}, err
	}
	id, _ := res.LastInsertId()
	return s.User(ctx, id)
}

// CreateFirstAdmin creates the first account when there is none yet and
// gives it the entries from before accounts existed. It reports whether
// it created one.
func (s *Store) CreateFirstAdmin(ctx context.Context, username, password string) (bool, error) {
	n, err := s.CountUsers(ctx)
	if err != nil || n > 0 {
		return false, err
	}
	u, err := s.CreateUser(ctx, UserInput{Username: username, Password: password, IsAdmin: true})
	if err != nil {
		return false, err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE entries SET user_id = ? WHERE user_id IS NULL`, u.ID)
	return true, err
}

// User returns one account.
func (s *Store) User(ctx context.Context, id int64) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u WHERE u.id = ?`, id))
}

// ListUsers returns all accounts by name.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+userCols+` FROM users u ORDER BY u.display_name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	return list, rows.Err()
}

// Authenticate returns the account for a username and password, or
// ErrNotFound for either being wrong.
func (s *Store) Authenticate(ctx context.Context, username, password string) (User, error) {
	var id int64
	var hash string
	err := s.db.QueryRowContext(ctx, `SELECT id, password_hash FROM users WHERE username = ?`,
		strings.ToLower(strings.TrimSpace(username))).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		checkPassword(dummyHash, password)
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	if !checkPassword(hash, password) {
		return User{}, ErrNotFound
	}
	return s.User(ctx, id)
}

// UpdateUser changes name, admin flag and, if given, the password. A new
// password ends the account's other logins. The last admin cannot lose
// the flag.
func (s *Store) UpdateUser(ctx context.Context, id int64, in UserInput, keepSession string) (User, error) {
	if err := in.normalize(false); err != nil {
		return User{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	var wasAdmin bool
	err = tx.QueryRowContext(ctx, `SELECT is_admin FROM users WHERE id = ?`, id).Scan(&wasAdmin)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	if wasAdmin && !in.IsAdmin {
		if err := lastAdminCheck(ctx, tx, id); err != nil {
			return User{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET display_name = ?, is_admin = ? WHERE id = ?`,
		in.DisplayName, in.IsAdmin, id); err != nil {
		return User{}, err
	}
	if in.Password != "" {
		hash, err := hashPassword(in.Password)
		if err != nil {
			return User{}, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, id); err != nil {
			return User{}, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`,
			id, hashToken(keepSession)); err != nil {
			return User{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return s.User(ctx, id)
}

// ChangePassword lets a user replace their own password.
func (s *Store) ChangePassword(ctx context.Context, id int64, current, next, keepSession string) error {
	var hash string
	if err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, id).Scan(&hash); err != nil {
		return err
	}
	if !checkPassword(hash, current) {
		return invalid("wrong_current_password", nil, "the current password is wrong")
	}
	u, err := s.User(ctx, id)
	if err != nil {
		return err
	}
	_, err = s.UpdateUser(ctx, id, UserInput{DisplayName: u.DisplayName, IsAdmin: u.IsAdmin, Password: next}, keepSession)
	return err
}

func lastAdminCheck(ctx context.Context, tx *sql.Tx, id int64) error {
	var others int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE is_admin = 1 AND id <> ?`, id).
		Scan(&others); err != nil {
		return err
	}
	if others == 0 {
		return conflict("last_admin", nil, "there must be at least one admin")
	}
	return nil
}

// DeleteUser removes an account together with its entries and logins. It
// returns the entries so the caller can delete their files.
func (s *Store) DeleteUser(ctx context.Context, id int64) ([]Entry, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var isAdmin bool
	err = tx.QueryRowContext(ctx, `SELECT is_admin FROM users WHERE id = ?`, id).Scan(&isAdmin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if isAdmin {
		if err := lastAdminCheck(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+entryCols+entryFrom+` WHERE e.user_id = ?`, id)
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		entries = append(entries, e)
	}
	rows.Close()
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return entries, tx.Commit()
}

// UserForSession resolves a cookie token to its account.
func (s *Store) UserForSession(ctx context.Context, token string) (User, error) {
	if token == "" {
		return User{}, ErrNotFound
	}
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT user_id FROM sessions WHERE token_hash = ? AND expires_at > ?`,
		hashToken(token), s.now().UTC().Format(time.RFC3339)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return s.User(ctx, id)
}

// ResetPassword gives the account a new random password, ends all its
// logins and returns the password. It is for an admin who can no longer
// log in, so it works without the old password.
func (s *Store) ResetPassword(ctx context.Context, username string) (string, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM users WHERE username = ?`, strings.TrimSpace(username)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	password := base64.RawURLEncoding.EncodeToString(b)
	hash, err := hashPassword(password)
	if err != nil {
		return "", err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, id); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
		return "", err
	}
	return password, tx.Commit()
}
