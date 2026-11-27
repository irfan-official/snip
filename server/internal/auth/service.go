package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookieName = "snip_session"
	sessionDuration   = 30 * 24 * time.Hour
	codePurposeRegister = "register"
	codePurposeLogin  = "login"
	codePurposeReset  = "reset"
	userContextKey    = "snip_user"
)

var (
	ErrEmailExists            = errors.New("email already registered")
	ErrInvalidCredentials     = errors.New("invalid email or password")
	ErrInvalidCode            = errors.New("invalid or expired code")
	ErrCodeCooldown           = errors.New("a code was sent recently")
	ErrUnauthorized           = errors.New("unauthorized")
	ErrInvalidCurrentPassword = errors.New("current password is incorrect")
)

type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

type Service struct {
	db           *sql.DB
	mailer       *Mailer
	cookieSecure bool
}

func NewService(db *sql.DB, mailer *Mailer, cookieSecure bool) *Service {
	return &Service{db: db, mailer: mailer, cookieSecure: cookieSecure}
}

func (s *Service) EnsureSchema(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			email VARCHAR(254) NOT NULL UNIQUE,
			name VARCHAR(80) NOT NULL,
			password_hash TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS auth_sessions (
			token_hash CHAR(64) PRIMARY KEY,
			user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			expires_at TIMESTAMPTZ NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS auth_sessions_user_id_idx ON auth_sessions (user_id)`,
		`CREATE TABLE IF NOT EXISTS email_codes (
			id BIGSERIAL PRIMARY KEY,
			email VARCHAR(254) NOT NULL,
			purpose VARCHAR(16) NOT NULL CHECK (purpose IN ('login', 'reset', 'register')),
			code_hash TEXT NOT NULL,
			attempts SMALLINT NOT NULL DEFAULT 0,
			expires_at TIMESTAMPTZ NOT NULL,
			consumed_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`ALTER TABLE email_codes DROP CONSTRAINT IF EXISTS email_codes_purpose_check`,
		`ALTER TABLE email_codes ADD CONSTRAINT email_codes_purpose_check CHECK (purpose IN ('login', 'reset', 'register'))`,
		`CREATE INDEX IF NOT EXISTS email_codes_lookup_idx ON email_codes (email, purpose, created_at DESC)`,
	}
	for _, statement := range statements {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("initialize auth schema: %w", err)
		}
	}
	return nil
}

func (s *Service) Register(ctx context.Context, email, password, code string) (User, string, error) {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, "", fmt.Errorf("hash password: %w", err)
	}
	token, err := newSessionToken()
	if err != nil {
		return User{}, "", fmt.Errorf("generate session token: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, "", fmt.Errorf("begin registration: %w", err)
	}
	defer tx.Rollback()

	if err := consumeCodeTx(ctx, tx, email, codePurposeRegister, code); err != nil {
		if errors.Is(err, ErrInvalidCode) {
			if commitErr := tx.Commit(); commitErr != nil {
				return User{}, "", fmt.Errorf("commit failed registration-code attempt: %w", commitErr)
			}
		}
		return User{}, "", err
	}

	name := strings.SplitN(email, "@", 2)[0]
	if len(name) > 80 {
		name = name[:80]
	}
	var user User
	err = tx.QueryRowContext(ctx, `
		INSERT INTO users (email, name, password_hash)
		VALUES ($1, $2, $3)
		ON CONFLICT (email) DO NOTHING
		RETURNING id::text, email, name`, email, name, string(passwordHash)).
		Scan(&user.ID, &user.Email, &user.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, "", ErrEmailExists
	}
	if err != nil {
		return User{}, "", fmt.Errorf("create user: %w", err)
	}
	if err := insertSession(ctx, tx, user.ID, token); err != nil {
		return User{}, "", err
	}
	if err := tx.Commit(); err != nil {
		return User{}, "", fmt.Errorf("commit registration: %w", err)
	}
	return user, token, nil
}

func (s *Service) LoginWithPassword(ctx context.Context, email, password string) (User, string, error) {
	var user User
	var passwordHash string
	err := s.db.QueryRowContext(ctx, `
		SELECT id::text, email, name, password_hash
		FROM users WHERE email = $1`, email).
		Scan(&user.ID, &user.Email, &user.Name, &passwordHash)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) != nil) {
		return User{}, "", ErrInvalidCredentials
	}
	if err != nil {
		return User{}, "", fmt.Errorf("find user for login: %w", err)
	}

	token, err := newSessionToken()
	if err != nil {
		return User{}, "", fmt.Errorf("generate session token: %w", err)
	}
	if err := insertSession(ctx, s.db, user.ID, token); err != nil {
		return User{}, "", err
	}
	return user, token, nil
}

func (s *Service) RequestCode(ctx context.Context, email, purpose string) error {
	if !normalizePurpose(purpose) {
		return errors.New("invalid email code purpose")
	}
	var userExists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE email = $1)`, email).Scan(&userExists); err != nil {
		return fmt.Errorf("check email account: %w", err)
	}
	if purpose == codePurposeRegister && userExists {
		return ErrEmailExists
	}
	if purpose != codePurposeRegister && !userExists {
		return nil
	}

	var recentlySent bool
	if err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM email_codes
			WHERE email = $1 AND purpose = $2
			  AND created_at > NOW() - INTERVAL '1 minute'
		)`, email, purpose).Scan(&recentlySent); err != nil {
		return fmt.Errorf("check email code cooldown: %w", err)
	}
	if recentlySent {
		return ErrCodeCooldown
	}

	number, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return fmt.Errorf("generate email code: %w", err)
	}
	code := fmt.Sprintf("%06d", number.Int64())
	hash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash email code: %w", err)
	}

	if _, err := s.db.ExecContext(ctx, `
		UPDATE email_codes SET consumed_at = NOW()
		WHERE email = $1 AND purpose = $2 AND consumed_at IS NULL`, email, purpose); err != nil {
		return fmt.Errorf("invalidate previous email codes: %w", err)
	}
	var codeID int64
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO email_codes (email, purpose, code_hash, expires_at)
		VALUES ($1, $2, $3, NOW() + INTERVAL '10 minutes')
		RETURNING id`, email, purpose, string(hash)).Scan(&codeID)
	if err != nil {
		return fmt.Errorf("store email code: %w", err)
	}
	if err := s.mailer.SendCode(email, code, purpose); err != nil {
		_, deleteErr := s.db.ExecContext(ctx, `DELETE FROM email_codes WHERE id = $1`, codeID)
		if deleteErr != nil {
			return fmt.Errorf("send email code: %v; remove unsent code: %w", err, deleteErr)
		}
		return err
	}
	return nil
}

func (s *Service) VerifyRegistrationCode(ctx context.Context, email, code string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin registration-code verification: %w", err)
	}
	defer tx.Rollback()

	if err := verifyCodeTx(ctx, tx, email, codePurposeRegister, code, false); err != nil {
		if errors.Is(err, ErrInvalidCode) {
			if commitErr := tx.Commit(); commitErr != nil {
				return fmt.Errorf("commit failed registration-code attempt: %w", commitErr)
			}
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit registration-code verification: %w", err)
	}
	return nil
}

func (s *Service) LoginWithCode(ctx context.Context, email, code string) (User, string, error) {
	if err := s.consumeCode(ctx, email, codePurposeLogin, code); err != nil {
		return User{}, "", err
	}
	user, err := s.findUser(ctx, email)
	if err != nil {
		return User{}, "", err
	}
	token, err := newSessionToken()
	if err != nil {
		return User{}, "", fmt.Errorf("generate session token: %w", err)
	}
	if err := insertSession(ctx, s.db, user.ID, token); err != nil {
		return User{}, "", err
	}
	return user, token, nil
}

func (s *Service) ResetPassword(ctx context.Context, email, code, password string) error {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin password reset: %w", err)
	}
	defer tx.Rollback()

	if err := consumeCodeTx(ctx, tx, email, codePurposeReset, code); err != nil {
		if errors.Is(err, ErrInvalidCode) {
			if commitErr := tx.Commit(); commitErr != nil {
				return fmt.Errorf("commit failed-code attempt: %w", commitErr)
			}
		}
		return err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE users SET password_hash = $1, updated_at = NOW()
		WHERE email = $2`, string(passwordHash), email)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		if err != nil {
			return fmt.Errorf("confirm password update: %w", err)
		}
		return ErrInvalidCode
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM auth_sessions WHERE user_id = (SELECT id FROM users WHERE email = $1)`, email); err != nil {
		return fmt.Errorf("revoke sessions after password reset: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit password reset: %w", err)
	}
	return nil
}

func (s *Service) ChangePassword(ctx context.Context, userID, currentPassword, newPassword, currentToken string) error {
	var currentHash string
	if err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&currentHash); err != nil {
		return fmt.Errorf("load current password: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(currentPassword)) != nil {
		return ErrInvalidCurrentPassword
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin password change: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET password_hash = $1, updated_at = NOW()
		WHERE id = $2`, string(newHash), userID); err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM auth_sessions
		WHERE user_id = $1 AND token_hash <> $2`, userID, hashToken(currentToken)); err != nil {
		return fmt.Errorf("revoke other sessions after password change: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit password change: %w", err)
	}
	return nil
}

func (s *Service) Rename(ctx context.Context, userID, name string) (User, error) {
	var user User
	err := s.db.QueryRowContext(ctx, `
		UPDATE users SET name = $1, updated_at = NOW()
		WHERE id = $2
		RETURNING id::text, email, name`, name, userID).
		Scan(&user.ID, &user.Email, &user.Name)
	if err != nil {
		return User{}, fmt.Errorf("rename user: %w", err)
	}
	return user, nil
}

func (s *Service) CurrentUser(ctx context.Context, token string) (User, error) {
	var user User
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id::text, u.email, u.name
		FROM auth_sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW()`,
		hashToken(token)).
		Scan(&user.ID, &user.Email, &user.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUnauthorized
	}
	if err != nil {
		return User{}, fmt.Errorf("load session user: %w", err)
	}
	return user, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE token_hash = $1`, hashToken(token)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *Service) RequireAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		cookie, err := c.Cookie(sessionCookieName)
		if err != nil || cookie.Value == "" {
			return c.JSON(401, map[string]string{"error": "Please sign in to continue."})
		}
		user, err := s.CurrentUser(c.Request().Context(), cookie.Value)
		if errors.Is(err, ErrUnauthorized) {
			return c.JSON(401, map[string]string{"error": "Please sign in to continue."})
		}
		if err != nil {
			c.Logger().Errorf("load authenticated user: %v", err)
			return c.JSON(503, map[string]string{"error": "Authentication is temporarily unavailable."})
		}
		c.Set(userContextKey, user)
		return next(c)
	}
}

func SetSessionCookie(c echo.Context, token string, secure bool) {
	c.SetCookie(&http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionDuration.Seconds()),
	})
}

func ClearSessionCookie(c echo.Context, secure bool) {
	c.SetCookie(&http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func UserFromContext(c echo.Context) (User, bool) {
	user, ok := c.Get(userContextKey).(User)
	return user, ok
}

func SetUserContext(c echo.Context, user User) {
	c.Set(userContextKey, user)
}

func NormalizeEmail(value string) (string, error) {
	value = strings.TrimSpace(value)
	address, err := mail.ParseAddress(value)
	if err != nil || !strings.EqualFold(address.Address, value) || len(value) > 254 {
		return "", errors.New("Enter a valid email address.")
	}
	return strings.ToLower(address.Address), nil
}

func ValidatePassword(value string) error {
	if len(value) < 8 {
		return errors.New("Password must be at least 8 characters.")
	}
	if len(value) > 72 {
		return errors.New("Password must be 72 characters or fewer.")
	}
	return nil
}

func insertSession(ctx context.Context, tx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, userID, token string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO auth_sessions (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)`, hashToken(token), userID, time.Now().Add(sessionDuration))
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (s *Service) findUser(ctx context.Context, email string) (User, error) {
	var user User
	err := s.db.QueryRowContext(ctx, `
		SELECT id::text, email, name FROM users WHERE email = $1`, email).
		Scan(&user.ID, &user.Email, &user.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrInvalidCode
	}
	if err != nil {
		return User{}, fmt.Errorf("find user: %w", err)
	}
	return user, nil
}

func (s *Service) consumeCode(ctx context.Context, email, purpose, code string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin code verification: %w", err)
	}
	defer tx.Rollback()
	if err := consumeCodeTx(ctx, tx, email, purpose, code); err != nil {
		if errors.Is(err, ErrInvalidCode) {
			if commitErr := tx.Commit(); commitErr != nil {
				return fmt.Errorf("commit failed-code attempt: %w", commitErr)
			}
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit code verification: %w", err)
	}
	return nil
}

func consumeCodeTx(ctx context.Context, tx *sql.Tx, email, purpose, code string) error {
	return verifyCodeTx(ctx, tx, email, purpose, code, true)
}

func verifyCodeTx(ctx context.Context, tx *sql.Tx, email, purpose, code string, consume bool) error {
	var id int64
	var hash string
	var expiresAt time.Time
	var attempts int
	err := tx.QueryRowContext(ctx, `
		SELECT id, code_hash, expires_at, attempts
		FROM email_codes
		WHERE email = $1 AND purpose = $2 AND consumed_at IS NULL
		ORDER BY created_at DESC
		LIMIT 1
		FOR UPDATE`, email, purpose).
		Scan(&id, &hash, &expiresAt, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidCode
	}
	if err != nil {
		return fmt.Errorf("load email code: %w", err)
	}
	if attempts >= 5 || time.Now().After(expiresAt) {
		if _, err := tx.ExecContext(ctx, `UPDATE email_codes SET consumed_at = NOW() WHERE id = $1`, id); err != nil {
			return fmt.Errorf("expire email code: %w", err)
		}
		return ErrInvalidCode
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(code)) != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE email_codes SET attempts = attempts + 1 WHERE id = $1`, id); err != nil {
			return fmt.Errorf("record failed code attempt: %w", err)
		}
		return ErrInvalidCode
	}
	if consume {
		if _, err := tx.ExecContext(ctx, `UPDATE email_codes SET consumed_at = NOW() WHERE id = $1`, id); err != nil {
			return fmt.Errorf("consume email code: %w", err)
		}
	}
	return nil
}

func newSessionToken() (string, error) {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(token), nil
}

func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func normalizePurpose(purpose string) bool {
	return purpose == codePurposeRegister || purpose == codePurposeLogin || purpose == codePurposeReset
}
