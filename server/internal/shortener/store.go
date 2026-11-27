package shortener

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

var ErrNotFound = errors.New("short link not found")
var ErrCodeTaken = errors.New("short link name is already in use")

type Link struct {
	OriginalURL string    `json:"original_url"`
	ShortCode   string    `json:"short_code"`
	ShortURL    string    `json:"short_url"`
	Clicks      int64     `json:"clicks"`
	Starred     bool      `json:"starred"`
	CreatedAt   time.Time `json:"created_at"`
}

type AdminLink struct {
	ShortCode   string    `json:"short_code"`
	ShortURL    string    `json:"short_url"`
	OriginalURL string    `json:"original_url"`
	OwnerEmail  string    `json:"owner_email"`
	Clicks      int64     `json:"clicks"`
	CreatedAt   time.Time `json:"created_at"`
}

type DailyClick struct {
	Date   string `json:"date"`
	Clicks int64  `json:"clicks"`
}

type AdminDashboard struct {
	Users       int64        `json:"users"`
	Links       int64        `json:"links"`
	Clicks      int64        `json:"clicks"`
	ClicksToday int64        `json:"clicks_today"`
	DailyClicks []DailyClick `json:"daily_clicks"`
	TopLinks    []AdminLink  `json:"top_links"`
}

type Repository interface {
	Create(context.Context, string, string) (Link, error)
	List(context.Context, string) ([]Link, error)
	FindAndIncrement(context.Context, string) (Link, error)
	SetStarred(context.Context, string, string, bool) (Link, error)
}

type Store struct {
	db           *sql.DB
	shortBaseURL string
}

func NewStore(db *sql.DB, shortBaseURL string) *Store {
	return &Store{
		db:           db,
		shortBaseURL: shortBaseURL,
	}
}

func (s *Store) EnsureSchema(ctx context.Context) error {
	const createTable = `
		CREATE TABLE IF NOT EXISTS short_urls (
			short_code VARCHAR(50) PRIMARY KEY,
			original_url TEXT NOT NULL,
			user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			is_starred BOOLEAN NOT NULL DEFAULT FALSE,
			clicks BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`
	if _, err := s.db.ExecContext(ctx, createTable); err != nil {
		return fmt.Errorf("create short_urls table: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE short_urls ADD COLUMN IF NOT EXISTS user_id UUID REFERENCES users(id) ON DELETE CASCADE`); err != nil {
		return fmt.Errorf("add short_urls user ownership: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE short_urls ADD COLUMN IF NOT EXISTS is_starred BOOLEAN NOT NULL DEFAULT FALSE`); err != nil {
		return fmt.Errorf("add short_urls starred state: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS short_urls_created_at_idx ON short_urls (created_at DESC)`); err != nil {
		return fmt.Errorf("create short_urls index: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS short_urls_user_id_created_at_idx ON short_urls (user_id, created_at DESC)`); err != nil {
		return fmt.Errorf("create short_urls user index: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS short_url_clicks (
			id BIGSERIAL PRIMARY KEY,
			short_code VARCHAR(50) NOT NULL REFERENCES short_urls(short_code) ON DELETE CASCADE ON UPDATE CASCADE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`); err != nil {
		return fmt.Errorf("create short URL click history: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE short_url_clicks DROP CONSTRAINT IF EXISTS short_url_clicks_short_code_fkey`); err != nil {
		return fmt.Errorf("prepare short URL code migration: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE short_urls ALTER COLUMN short_code TYPE VARCHAR(50)`); err != nil {
		return fmt.Errorf("allow longer short URL names: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE short_url_clicks ALTER COLUMN short_code TYPE VARCHAR(50)`); err != nil {
		return fmt.Errorf("update short URL click history names: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		ALTER TABLE short_url_clicks
		ADD CONSTRAINT short_url_clicks_short_code_fkey
		FOREIGN KEY (short_code) REFERENCES short_urls(short_code)
		ON DELETE CASCADE ON UPDATE CASCADE`); err != nil {
		return fmt.Errorf("restore short URL click history relationship: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS short_url_clicks_created_at_idx ON short_url_clicks (created_at DESC)`); err != nil {
		return fmt.Errorf("create short URL click history index: %w", err)
	}
	return nil
}

func (s *Store) Create(ctx context.Context, userID, originalURL string) (Link, error) {
	const query = `
		INSERT INTO short_urls (short_code, original_url, user_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (short_code) DO NOTHING
		RETURNING created_at, clicks`

	for attempts := 0; attempts < 10; attempts++ {
		code, err := newCode()
		if err != nil {
			return Link{}, fmt.Errorf("generate short code: %w", err)
		}

		link := Link{
			OriginalURL: originalURL,
			ShortCode:   code,
			ShortURL:    s.shortBaseURL + "/s/" + code,
		}
		err = s.db.QueryRowContext(ctx, query, code, originalURL, userID).Scan(&link.CreatedAt, &link.Clicks)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return Link{}, fmt.Errorf("insert short URL: %w", err)
		}
		return link, nil
	}
	return Link{}, errors.New("could not generate a unique short code")
}

func (s *Store) CreateWithCode(ctx context.Context, userID, originalURL, code string) (Link, error) {
	link := Link{
		OriginalURL: originalURL,
		ShortCode:   code,
		ShortURL:    s.shortBaseURL + "/s/" + code,
	}
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO short_urls (short_code, original_url, user_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (short_code) DO NOTHING
		RETURNING created_at, clicks`, code, originalURL, userID).Scan(&link.CreatedAt, &link.Clicks)
	if errors.Is(err, sql.ErrNoRows) {
		return Link{}, ErrCodeTaken
	}
	if err != nil {
		return Link{}, fmt.Errorf("create short URL with custom name: %w", err)
	}
	return link, nil
}

func (s *Store) List(ctx context.Context, userID string) ([]Link, error) {
	const query = `
		SELECT short_code, original_url, clicks, is_starred, created_at
		FROM short_urls
		WHERE user_id = $1
		ORDER BY created_at DESC, short_code`

	rows, err := s.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list short URLs: %w", err)
	}
	defer rows.Close()

	links := make([]Link, 0)
	for rows.Next() {
		var link Link
		if err := rows.Scan(&link.ShortCode, &link.OriginalURL, &link.Clicks, &link.Starred, &link.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan short URL: %w", err)
		}
		link.ShortURL = s.shortBaseURL + "/s/" + link.ShortCode
		links = append(links, link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate short URLs: %w", err)
	}
	return links, nil
}

func (s *Store) SetStarred(ctx context.Context, userID, code string, starred bool) (Link, error) {
	const query = `
		UPDATE short_urls
		SET is_starred = $1
		WHERE short_code = $2 AND user_id = $3
		RETURNING original_url, clicks, is_starred, created_at`

	link := Link{ShortCode: code, ShortURL: s.shortBaseURL + "/s/" + code}
	err := s.db.QueryRowContext(ctx, query, starred, code, userID).
		Scan(&link.OriginalURL, &link.Clicks, &link.Starred, &link.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Link{}, ErrNotFound
	}
	if err != nil {
		return Link{}, fmt.Errorf("set short URL starred state: %w", err)
	}
	return link, nil
}

func (s *Store) Update(ctx context.Context, userID, oldCode, newCode, originalURL string) (Link, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Link{}, fmt.Errorf("begin short URL update: %w", err)
	}
	defer tx.Rollback()

	var codeTaken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM short_urls WHERE short_code = $1 AND short_code <> $2)`, newCode, oldCode).Scan(&codeTaken); err != nil {
		return Link{}, fmt.Errorf("check short URL name availability: %w", err)
	}
	if codeTaken {
		return Link{}, ErrCodeTaken
	}

	link := Link{ShortCode: newCode, ShortURL: s.shortBaseURL + "/s/" + newCode}
	err = tx.QueryRowContext(ctx, `
		UPDATE short_urls
		SET short_code = $1, original_url = $2
		WHERE short_code = $3 AND user_id = $4
		RETURNING clicks, is_starred, created_at`, newCode, originalURL, oldCode, userID).
		Scan(&link.Clicks, &link.Starred, &link.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Link{}, ErrNotFound
	}
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			return Link{}, ErrCodeTaken
		}
		return Link{}, fmt.Errorf("update short URL: %w", err)
	}
	link.OriginalURL = originalURL
	if err := tx.Commit(); err != nil {
		return Link{}, fmt.Errorf("commit short URL update: %w", err)
	}
	return link, nil
}

func (s *Store) FindAndIncrement(ctx context.Context, code string) (Link, error) {
	const query = `
		UPDATE short_urls
		SET clicks = clicks + 1
		WHERE short_code = $1
		RETURNING original_url, clicks, created_at`

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Link{}, fmt.Errorf("begin short URL click: %w", err)
	}
	defer tx.Rollback()

	link := Link{ShortCode: code, ShortURL: s.shortBaseURL + "/s/" + code}
	err = tx.QueryRowContext(ctx, query, code).Scan(&link.OriginalURL, &link.Clicks, &link.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Link{}, ErrNotFound
	}
	if err != nil {
		return Link{}, fmt.Errorf("increment short URL clicks: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO short_url_clicks (short_code) VALUES ($1)`, code); err != nil {
		return Link{}, fmt.Errorf("record short URL click: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Link{}, fmt.Errorf("commit short URL click: %w", err)
	}
	return link, nil
}

func (s *Store) LoadAdminDashboard(ctx context.Context) (AdminDashboard, error) {
	var dashboard AdminDashboard
	err := s.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM users),
			(SELECT COUNT(*) FROM short_urls),
			(SELECT COALESCE(SUM(clicks), 0) FROM short_urls),
			(SELECT COUNT(*) FROM short_url_clicks WHERE created_at >= CURRENT_DATE)`).
		Scan(&dashboard.Users, &dashboard.Links, &dashboard.Clicks, &dashboard.ClicksToday)
	if err != nil {
		return AdminDashboard{}, fmt.Errorf("load admin dashboard totals: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT to_char(days.day, 'YYYY-MM-DD'), COUNT(clicks.id)
		FROM generate_series(CURRENT_DATE - INTERVAL '13 days', CURRENT_DATE, INTERVAL '1 day') AS days(day)
		LEFT JOIN short_url_clicks clicks
			ON clicks.created_at >= days.day
			AND clicks.created_at < days.day + INTERVAL '1 day'
		GROUP BY days.day
		ORDER BY days.day`)
	if err != nil {
		return AdminDashboard{}, fmt.Errorf("load admin daily click history: %w", err)
	}
	dashboard.DailyClicks = make([]DailyClick, 0, 14)
	for rows.Next() {
		var day DailyClick
		if err := rows.Scan(&day.Date, &day.Clicks); err != nil {
			rows.Close()
			return AdminDashboard{}, fmt.Errorf("scan admin daily click history: %w", err)
		}
		dashboard.DailyClicks = append(dashboard.DailyClicks, day)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return AdminDashboard{}, fmt.Errorf("iterate admin daily click history: %w", err)
	}
	if err := rows.Close(); err != nil {
		return AdminDashboard{}, fmt.Errorf("close admin daily click history: %w", err)
	}

	rows, err = s.db.QueryContext(ctx, `
		SELECT links.short_code, links.original_url, users.email, links.clicks, links.created_at
		FROM short_urls links
		JOIN users ON users.id = links.user_id
		ORDER BY links.clicks DESC, links.created_at DESC
		LIMIT 100`)
	if err != nil {
		return AdminDashboard{}, fmt.Errorf("load admin top links: %w", err)
	}
	dashboard.TopLinks = make([]AdminLink, 0)
	for rows.Next() {
		var link AdminLink
		if err := rows.Scan(&link.ShortCode, &link.OriginalURL, &link.OwnerEmail, &link.Clicks, &link.CreatedAt); err != nil {
			rows.Close()
			return AdminDashboard{}, fmt.Errorf("scan admin top link: %w", err)
		}
		link.ShortURL = s.shortBaseURL + "/s/" + link.ShortCode
		dashboard.TopLinks = append(dashboard.TopLinks, link)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return AdminDashboard{}, fmt.Errorf("iterate admin top links: %w", err)
	}
	if err := rows.Close(); err != nil {
		return AdminDashboard{}, fmt.Errorf("close admin top links: %w", err)
	}
	return dashboard, nil
}

func newCode() (string, error) {
	const codeLength = 6
	random := make([]byte, codeLength)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}

	code := make([]byte, codeLength)
	for i, value := range random {
		code[i] = alphabet[int(value)%len(alphabet)]
	}
	return string(code), nil
}
