// Package auth is the authentication component: it issues signed JWTs whose
// claims carry a permission snapshot, and validates them against a live-token
// registry in the database. Authorization decisions themselves stay in
// store.Allowed / AllowedWithProject (server.requireProject): the claims are a
// snapshot for inspection and fast pre-screening, never the authority.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"

	"sentia/internal/model"
	"sentia/internal/store"
)

const (
	// SettingJWTSecret is the shared HS256 key. It lives in the settings table
	// so every instance sharing the database signs identically.
	SettingJWTSecret = "auth.jwt_secret"
	TokenIssuer      = "sentia"
	DefaultTTL       = 7 * 24 * time.Hour
)

var (
	ErrInvalid = errors.New("token invalid")
	ErrExpired = errors.New("token expired")
	ErrRevoked = errors.New("token revoked or not issued")
)

// Record is one live token in the registry. TokenHash is SHA-256 of the raw
// signed string, so the token itself is never written to the database.
type Record struct {
	JTI       string
	TokenHash string
	UserID    int64
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// TokenStore is the live-token / revocation backend. DBTokenStore is the
// current implementation; a Redis implementation can replace it without
// changing the middleware or the Manager.
type TokenStore interface {
	Put(Record) error
	Get(jti string) (Record, bool, error)
	Delete(jti string) error
}

// DBTokenStore persists live tokens in sys_auth_tokens.
type DBTokenStore struct{ db *gorm.DB }

func NewDBTokenStore(db *gorm.DB) *DBTokenStore { return &DBTokenStore{db: db} }

func (d *DBTokenStore) Put(r Record) error {
	return d.db.Create(&model.AuthToken{
		JTI: r.JTI, TokenHash: r.TokenHash, UserID: r.UserID,
		IssuedAt: r.IssuedAt, ExpiresAt: r.ExpiresAt,
	}).Error
}

func (d *DBTokenStore) Get(jti string) (Record, bool, error) {
	var row model.AuthToken
	if err := d.db.Where("jti = ?", jti).Limit(1).Find(&row).Error; err != nil {
		return Record{}, false, err
	}
	if row.JTI == "" {
		return Record{}, false, nil
	}
	return Record{
		JTI: row.JTI, TokenHash: row.TokenHash, UserID: row.UserID,
		IssuedAt: row.IssuedAt, ExpiresAt: row.ExpiresAt,
	}, true, nil
}

func (d *DBTokenStore) Delete(jti string) error {
	return d.db.Where("jti = ?", jti).Delete(&model.AuthToken{}).Error
}

// Claims is the JWT payload. The permission fields are a snapshot taken at
// issue time: groups, effective global actions and member project ids.
type Claims struct {
	jwt.RegisteredClaims
	UserID   int64    `json:"uid"`
	Name     string   `json:"name,omitempty"`
	IsAdmin  bool     `json:"adm,omitempty"`
	Groups   []string `json:"grp,omitempty"`
	Actions  []string `json:"act,omitempty"`
	Projects []int64  `json:"prj,omitempty"`
}

// Manager issues, verifies and revokes tokens.
type Manager struct {
	secret []byte
	ttl    time.Duration
	store  TokenStore
	st     *store.Store
	now    func() time.Time
}

type Option func(*Manager)

// WithTTL overrides the token lifetime. Every issued token always has an exp.
func WithTTL(d time.Duration) Option { return func(m *Manager) { m.ttl = d } }

// WithTokenStore swaps the live-token backend (Redis seam).
func WithTokenStore(ts TokenStore) Option { return func(m *Manager) { m.store = ts } }

// WithClock is the test seam for expiry assertions.
func WithClock(f func() time.Time) Option { return func(m *Manager) { m.now = f } }

// NewManager loads or creates the shared signing key. FirstOrCreate (not an
// upsert) keeps a concurrently started instance from overwriting the key and
// invalidating tokens already issued by its peers.
func NewManager(st *store.Store, opts ...Option) (*Manager, error) {
	m := &Manager{st: st, ttl: DefaultTTL, now: time.Now}
	for _, o := range opts {
		o(m)
	}
	if m.store == nil {
		m.store = NewDBTokenStore(st.DB())
	}
	secret, err := loadSecret(st)
	if err != nil {
		return nil, err
	}
	m.secret = secret
	return m, nil
}

func loadSecret(st *store.Store) ([]byte, error) {
	if s := st.GetSetting(SettingJWTSecret); s != "" {
		return []byte(s), nil
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, fmt.Errorf("generate jwt secret: %w", err)
	}
	candidate := hex.EncodeToString(buf)
	row := store.Setting{Key: SettingJWTSecret, Value: candidate, IsSecret: 1, UpdatedAt: store.Now()}
	if err := st.DB().Where("key = ?", SettingJWTSecret).FirstOrCreate(&row).Error; err != nil {
		return nil, fmt.Errorf("store jwt secret: %w", err)
	}
	s := st.GetSetting(SettingJWTSecret)
	if s == "" {
		return nil, errors.New("jwt secret missing after insert")
	}
	return []byte(s), nil
}

func randomID(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// Issue signs a token for u and registers it as live. The permission snapshot
// comes from the store, so it matches requireProject's inputs at issue time.
func (m *Manager) Issue(u *model.User) (string, error) {
	if u == nil {
		return "", errors.New("cannot issue token for nil user")
	}
	now := m.now().UTC()
	jti, err := randomID(16)
	if err != nil {
		return "", err
	}
	expires := now.Add(m.ttl)
	groups, _ := m.st.GroupsOf(u.ID)
	claims := &Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    TokenIssuer,
			Subject:   strconv.FormatInt(u.ID, 10),
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now.Add(-30 * time.Second)),
			ExpiresAt: jwt.NewNumericDate(expires),
		},
		UserID:   u.ID,
		Name:     u.Name,
		IsAdmin:  u.IsAdmin,
		Groups:   groups,
		Actions:  m.st.EffectiveActions(u),
		Projects: m.st.MemberProjectIDs(u.ID),
	}
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	if err != nil {
		return "", err
	}
	if err := m.store.Put(Record{
		JTI: jti, TokenHash: hashToken(raw), UserID: u.ID,
		IssuedAt: now, ExpiresAt: expires,
	}); err != nil {
		return "", fmt.Errorf("register token: %w", err)
	}
	return raw, nil
}

func (m *Manager) keyfunc(_ *jwt.Token) (any, error) { return m.secret, nil }

// Verify checks signature, exp/iat/nbf, then the live-token registry, then
// loads the current user from the database. Authorization is deliberately not
// derived from the claims: requireProject re-reads the RBAC tables per request.
func (m *Manager) Verify(raw string) (*model.User, *Claims, error) {
	if raw == "" {
		return nil, nil, ErrInvalid
	}
	claims := &Claims{}
	tok, err := jwt.ParseWithClaims(raw, claims, m.keyfunc,
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(TokenIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithTimeFunc(m.now),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			if claims.ID != "" {
				_ = m.store.Delete(claims.ID)
			}
			return nil, nil, ErrExpired
		}
		return nil, nil, ErrInvalid
	}
	if !tok.Valid || claims.ID == "" {
		return nil, nil, ErrInvalid
	}
	rec, ok, err := m.store.Get(claims.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("token store: %w", err)
	}
	if !ok {
		return nil, nil, ErrRevoked
	}
	if m.now().UTC().After(rec.ExpiresAt) {
		_ = m.store.Delete(claims.ID)
		return nil, nil, ErrExpired
	}
	if subtle.ConstantTimeCompare([]byte(hashToken(raw)), []byte(rec.TokenHash)) != 1 ||
		rec.UserID != claims.UserID {
		return nil, nil, ErrInvalid
	}
	u, err := m.st.GetUser(claims.UserID)
	if err != nil {
		return nil, nil, ErrInvalid
	}
	return u, claims, nil
}

// Revoke removes the token from the live registry. Claims validation is
// skipped so an already expired token can still be logged out.
func (m *Manager) Revoke(raw string) error {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(raw, claims, m.keyfunc,
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithoutClaimsValidation(),
	)
	if err != nil || claims.ID == "" {
		return ErrInvalid
	}
	return m.store.Delete(claims.ID)
}
