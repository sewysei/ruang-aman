package database

import (
	"database/sql"
	"errors"
	"time"
)

var (
	ErrEmailVerificationInvalid = errors.New("tautan verifikasi tidak valid")
	ErrEmailVerificationExpired = errors.New("tautan verifikasi kedaluwarsa")
	ErrEmailAlreadyVerified     = errors.New("email sudah terverifikasi")
)

type emailVerificationToken struct {
	Hash      string
	ExpiresAt time.Time
}

// IssueEmailVerification mengganti tautan sebelumnya; hanya hash token yang disimpan.
func (s *Store) IssueEmailVerification(userID, tokenHash string, expiresAt time.Time) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, user := range s.memory.Users {
			if user.ID == userID {
				if user.EmailVerified {
					return ErrEmailAlreadyVerified
				}
				s.memory.EmailVerificationTokens[userID] = emailVerificationToken{Hash: tokenHash, ExpiresAt: expiresAt}
				return nil
			}
		}
		return sql.ErrNoRows
	}
	result, err := s.db.Exec(`INSERT INTO email_verification_tokens (user_id, token_hash, expires_at)
		SELECT id, $2, $3 FROM users WHERE id = $1 AND email_verified = FALSE
		ON CONFLICT (user_id) DO UPDATE SET token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at`,
		userID, tokenHash, expiresAt.UTC())
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrEmailAlreadyVerified
	}
	return nil
}

// VerifyEmail mengonsumsi token satu kali dan mengaktifkan status verifikasi secara atomik.
func (s *Store) VerifyEmail(tokenHash string, now time.Time) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for userID, token := range s.memory.EmailVerificationTokens {
			if token.Hash != tokenHash {
				continue
			}
			if !now.Before(token.ExpiresAt) {
				delete(s.memory.EmailVerificationTokens, userID)
				return ErrEmailVerificationExpired
			}
			for username, user := range s.memory.Users {
				if user.ID == userID && !user.EmailVerified {
					user.EmailVerified = true
					s.memory.Users[username] = user
					delete(s.memory.EmailVerificationTokens, userID)
					return nil
				}
			}
			return ErrEmailVerificationInvalid
		}
		return ErrEmailVerificationInvalid
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var userID string
	var expiresAt time.Time
	err = tx.QueryRow(`SELECT user_id, expires_at FROM email_verification_tokens WHERE token_hash = $1 FOR UPDATE`, tokenHash).Scan(&userID, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrEmailVerificationInvalid
	}
	if err != nil {
		return err
	}
	if !now.Before(expiresAt) {
		if _, err := tx.Exec(`DELETE FROM email_verification_tokens WHERE user_id = $1`, userID); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return ErrEmailVerificationExpired
	}
	result, err := tx.Exec(`UPDATE users SET email_verified = TRUE WHERE id = $1 AND email_verified = FALSE`, userID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrEmailVerificationInvalid
	}
	if _, err := tx.Exec(`DELETE FROM email_verification_tokens WHERE user_id = $1`, userID); err != nil {
		return err
	}
	return tx.Commit()
}
