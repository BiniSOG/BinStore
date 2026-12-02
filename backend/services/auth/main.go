// Auth service: phone/email OTP login, driver PIN login, admin login, JWT
// issuance, refresh tokens, user profiles, saved addresses and user blocking.
package main

import (
	"context"
	"embed"
	"net/http"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/app"
	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/cache"
	"github.com/binisog/binstore/backend/pkg/config"
	"github.com/binisog/binstore/backend/pkg/database"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	accessTTL  = time.Hour
	refreshTTL = 30 * 24 * time.Hour
)

type svc struct {
	*app.App
	otp   *OTPStore
	sms   Sender
	email Sender
}

func main() {
	a := app.New("auth-service", app.Options{Migrations: migrations, Redis: true, Bus: true})
	s := &svc{App: a, otp: &OTPStore{rdb: a.Redis}, sms: LogSender{Channel: "sms"}, email: LogSender{Channel: "email"}}
	if tok := config.Get("AFROMESSAGE_TOKEN", ""); tok != "" {
		s.sms = AfroMessageSender{Token: tok, Sender: config.Get("AFROMESSAGE_SENDER", "BinStore"),
			Identifier: config.Get("AFROMESSAGE_IDENTIFIER", ""), HTTP: &http.Client{Timeout: 10 * time.Second}}
	}
	if host := config.Get("SMTP_HOST", ""); host != "" {
		s.email = SMTPSender{Host: host, Port: config.Get("SMTP_PORT", "1025"), User: config.Get("SMTP_USER", ""),
			Pass: config.Get("SMTP_PASSWORD", ""), From: config.Get("SMTP_FROM", "BinStore <no-reply@binstore.et>")}
	}
	s.seedAdmin(a.Ctx)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/otp/request", httpx.H(s.requestOTP))
	mux.HandleFunc("POST /auth/otp/verify", httpx.H(s.verifyOTP))
	mux.HandleFunc("POST /auth/pin/set", httpx.H(s.setPIN))
	mux.HandleFunc("POST /auth/pin/login", httpx.H(s.pinLogin))
	mux.HandleFunc("POST /auth/admin/login", httpx.H(s.adminLogin))
	mux.HandleFunc("POST /auth/refresh", httpx.H(s.refresh))
	mux.HandleFunc("POST /auth/logout", httpx.H(s.logout))

	mux.HandleFunc("GET /users/me", auth.Require(s.me))
	mux.HandleFunc("PATCH /users/me", auth.Require(s.updateMe))
	mux.HandleFunc("GET /users/me/addresses", auth.Require(s.listAddresses))
	mux.HandleFunc("POST /users/me/addresses", auth.Require(s.createAddress))
	mux.HandleFunc("PUT /users/me/addresses/{id}", auth.Require(s.updateAddress))
	mux.HandleFunc("DELETE /users/me/addresses/{id}", auth.Require(s.deleteAddress))

	mux.HandleFunc("GET /admin/users", auth.Require(s.adminListUsers, auth.RoleAdmin))
	mux.HandleFunc("GET /admin/users/{id}", auth.Require(s.adminGetUser, auth.RoleAdmin))
	mux.HandleFunc("POST /admin/users/{id}/block", auth.Require(s.adminBlock(true), auth.RoleAdmin))
	mux.HandleFunc("POST /admin/users/{id}/unblock", auth.Require(s.adminBlock(false), auth.RoleAdmin))

	mux.HandleFunc("GET /internal/users/{id}", auth.Internal(a.Cfg.InternalToken, s.internalUser))
	a.Serve(mux)
}

// --- models ---

type User struct {
	ID          string     `json:"id"`
	Role        string     `json:"role"`
	Phone       string     `json:"phone"`
	Email       string     `json:"email"`
	Name        string     `json:"name"`
	AvatarURL   string     `json:"avatar_url"`
	Status      string     `json:"status"`
	HasPIN      bool       `json:"has_pin"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at"`
}

const userCols = `id, role, COALESCE(phone,''), COALESCE(email,''), name, avatar_url, status, pin_hash IS NOT NULL, created_at, last_login_at`

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Role, &u.Phone, &u.Email, &u.Name, &u.AvatarURL, &u.Status, &u.HasPIN, &u.CreatedAt, &u.LastLoginAt)
	return u, err
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	User         User   `json:"user"`
}

// --- OTP ---

type otpRequest struct {
	Channel     string `json:"channel"` // sms | email
	Destination string `json:"destination"`
	Role        string `json:"role"`
	Code        string `json:"code"`
	Name        string `json:"name"`
}

func (s *svc) normalizeDest(req *otpRequest) error {
	if req.Role == "" {
		req.Role = auth.RoleCustomer
	}
	if !auth.ValidRole(req.Role) {
		return httpx.Validation(map[string]string{"role": "must be customer, merchant or driver"})
	}
	var ok bool
	switch req.Channel {
	case "sms", "":
		req.Channel = "sms"
		req.Destination, ok = NormalizePhone(req.Destination)
		if !ok {
			return httpx.Validation(map[string]string{"destination": "Enter a valid phone number"})
		}
	case "email":
		if req.Role == auth.RoleDriver {
			return httpx.Validation(map[string]string{"channel": "Delivery partners sign up with their phone number"})
		}
		req.Destination, ok = NormalizeEmail(req.Destination)
		if !ok {
			return httpx.Validation(map[string]string{"destination": "Enter a valid email address"})
		}
	default:
		return httpx.Validation(map[string]string{"channel": "must be sms or email"})
	}
	return nil
}

func (s *svc) requestOTP(w http.ResponseWriter, r *http.Request) error {
	var req otpRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if err := s.normalizeDest(&req); err != nil {
		return err
	}
	if err := s.ensureNotBlocked(r.Context(), req.Channel, req.Destination, req.Role); err != nil {
		return err
	}
	code, err := s.otp.Issue(r.Context(), req.Channel, req.Destination, req.Role)
	if err != nil {
		return err
	}
	msg := "Your BinStore verification code is " + code + ". It expires in 5 minutes."
	sender := s.sms
	if req.Channel == "email" {
		sender = s.email
	}
	if err := sender.Send(r.Context(), req.Destination, "Your BinStore code", msg); err != nil {
		return httpx.Err(http.StatusBadGateway, "otp_delivery_failed", "Could not send the code, please try again")
	}
	resp := map[string]any{"sent": true, "destination": req.Destination, "expires_in": int(otpTTL.Seconds()), "resend_after": int(otpResendAfter.Seconds())}
	if s.Cfg.IsDev() {
		resp["dev_code"] = code // never returned in production
	}
	return httpx.OK(w, resp)
}

func (s *svc) ensureNotBlocked(ctx context.Context, channel, dest, role string) error {
	col := "phone"
	if channel == "email" {
		col = "lower(email)"
	}
	var status string
	err := s.DB.QueryRow(ctx, `SELECT status FROM users WHERE `+col+`=$1 AND role=$2`, dest, role).Scan(&status)
	if err == nil && status == "blocked" {
		return httpx.Forbidden("Your account has been blocked. Please contact support.")
	}
	return nil
}

func (s *svc) verifyOTP(w http.ResponseWriter, r *http.Request) error {
	var req otpRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if err := s.normalizeDest(&req); err != nil {
		return err
	}
	if err := s.otp.Verify(r.Context(), req.Channel, req.Destination, req.Role, strings.TrimSpace(req.Code)); err != nil {
		return err
	}
	col, ins := "phone", "phone"
	if req.Channel == "email" {
		col, ins = "lower(email)", "email"
	}
	u, err := scanUser(s.DB.QueryRow(r.Context(), `SELECT `+userCols+` FROM users WHERE `+col+`=$1 AND role=$2`, req.Destination, req.Role))
	isNew := false
	if database.IsNotFound(err) {
		isNew = true
		u, err = scanUser(s.DB.QueryRow(r.Context(),
			`INSERT INTO users(role, `+ins+`, name) VALUES ($1,$2,$3) RETURNING `+userCols, req.Role, req.Destination, strings.TrimSpace(req.Name)))
	}
	if err != nil {
		return err
	}
	if u.Status == "blocked" {
		return httpx.Forbidden("Your account has been blocked. Please contact support.")
	}
	// Delivery partners: OTP proves phone ownership, then a PIN must be set.
	if u.Role == auth.RoleDriver {
		tok, err := auth.Issue(s.Cfg.JWTSecret, u.ID, u.Role, u.Phone, u.Name, "pin_setup", 10*time.Minute)
		if err != nil {
			return err
		}
		return httpx.OK(w, map[string]any{"pin_setup_required": true, "setup_token": tok, "is_new": isNew})
	}
	resp, err := s.issueTokens(r.Context(), u)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"is_new": isNew, "access_token": resp.AccessToken, "refresh_token": resp.RefreshToken, "expires_in": resp.ExpiresIn, "user": resp.User})
}

// --- PIN (delivery partners) ---

func validPIN(p string) bool {
	if len(p) != 4 && len(p) != 6 {
		return false
	}
	for _, c := range p {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func (s *svc) setPIN(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		SetupToken string `json:"setup_token"`
		PIN        string `json:"pin"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	c, err := auth.Parse(s.Cfg.JWTSecret, req.SetupToken)
	if err != nil || c.Scope != "pin_setup" {
		return httpx.Unauthorized("Setup session expired, please verify your phone again")
	}
	if !validPIN(req.PIN) {
		return httpx.Validation(map[string]string{"pin": "PIN must be 4 or 6 digits"})
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(req.PIN), bcrypt.DefaultCost)
	u, err := scanUser(s.DB.QueryRow(r.Context(), `UPDATE users SET pin_hash=$2, pin_attempts=0, pin_locked_until=NULL, updated_at=now()
		WHERE id=$1 RETURNING `+userCols, c.Subject, string(hash)))
	if err != nil {
		return err
	}
	resp, err := s.issueTokens(r.Context(), u)
	if err != nil {
		return err
	}
	return httpx.OK(w, resp)
}

func (s *svc) pinLogin(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Phone string `json:"phone"`
		PIN   string `json:"pin"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	phone, ok := NormalizePhone(req.Phone)
	if !ok {
		return httpx.Validation(map[string]string{"phone": "Enter a valid phone number"})
	}
	var id string
	var pinHash *string
	var attempts int
	var lockedUntil *time.Time
	err := s.DB.QueryRow(r.Context(), `SELECT id, pin_hash, pin_attempts, pin_locked_until FROM users WHERE phone=$1 AND role='driver'`, phone).
		Scan(&id, &pinHash, &attempts, &lockedUntil)
	if database.IsNotFound(err) || (err == nil && pinHash == nil) {
		return httpx.Unprocessable("onboarding_required", "Please complete onboarding with OTP first")
	}
	if err != nil {
		return err
	}
	if lockedUntil != nil && lockedUntil.After(time.Now()) {
		return httpx.Err(http.StatusTooManyRequests, "pin_locked", "Too many wrong attempts. Try again later or reset your PIN with OTP.")
	}
	if bcrypt.CompareHashAndPassword([]byte(*pinHash), []byte(req.PIN)) != nil {
		attempts++
		var lock *time.Time
		if attempts >= 5 {
			t := time.Now().Add(15 * time.Minute)
			lock, attempts = &t, 0
		}
		_, _ = s.DB.Exec(r.Context(), `UPDATE users SET pin_attempts=$2, pin_locked_until=$3 WHERE id=$1`, id, attempts, lock)
		return httpx.Unprocessable("invalid_pin", "Incorrect PIN")
	}
	u, err := scanUser(s.DB.QueryRow(r.Context(), `UPDATE users SET pin_attempts=0, pin_locked_until=NULL WHERE id=$1 RETURNING `+userCols, id))
	if err != nil {
		return err
	}
	if u.Status == "blocked" {
		return httpx.Forbidden("Your account has been blocked. Please contact support.")
	}
	resp, err := s.issueTokens(r.Context(), u)
	if err != nil {
		return err
	}
	return httpx.OK(w, resp)
}

// --- admin login ---

func (s *svc) seedAdmin(ctx context.Context) {
	email, _ := NormalizeEmail(config.Get("ADMIN_EMAIL", "admin@binstore.et"))
	pass := config.Get("ADMIN_PASSWORD", "Admin@12345")
	hash, _ := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	_, err := s.DB.Exec(ctx, `INSERT INTO users(role, email, name, password_hash) VALUES ('admin',$1,'Administrator',$2)
		ON CONFLICT (lower(email), role) WHERE email IS NOT NULL DO NOTHING`, email, string(hash))
	app.Must(err, "seed admin")
}

func (s *svc) adminLogin(w http.ResponseWriter, r *http.Request) error {
	var req struct{ Email, Password string }
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	email, _ := NormalizeEmail(req.Email)
	var hash string
	var id string
	err := s.DB.QueryRow(r.Context(), `SELECT id, COALESCE(password_hash,'') FROM users WHERE lower(email)=$1 AND role='admin'`, email).Scan(&id, &hash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		return httpx.Unauthorized("Invalid email or password")
	}
	u, err := scanUser(s.DB.QueryRow(r.Context(), `SELECT `+userCols+` FROM users WHERE id=$1`, id))
	if err != nil {
		return err
	}
	if u.Status == "blocked" {
		return httpx.Forbidden("Account blocked")
	}
	resp, err := s.issueTokens(r.Context(), u)
	if err != nil {
		return err
	}
	return httpx.OK(w, resp)
}

// --- tokens ---

func (s *svc) issueTokens(ctx context.Context, u User) (tokenResponse, error) {
	access, err := auth.Issue(s.Cfg.JWTSecret, u.ID, u.Role, u.Phone, u.Name, "", accessTTL)
	if err != nil {
		return tokenResponse{}, err
	}
	refresh := randomDigits(12) + "." + sha(time.Now().String()+u.ID+randomDigits(16))
	if _, err := s.DB.Exec(ctx, `INSERT INTO refresh_tokens(user_id, token_hash, expires_at) VALUES ($1,$2,$3)`,
		u.ID, sha(refresh), time.Now().Add(refreshTTL)); err != nil {
		return tokenResponse{}, err
	}
	_, _ = s.DB.Exec(ctx, `UPDATE users SET last_login_at=now() WHERE id=$1`, u.ID)
	return tokenResponse{AccessToken: access, RefreshToken: refresh, ExpiresIn: int(accessTTL.Seconds()), User: u}, nil
}

func (s *svc) refresh(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	var userID string
	err := s.DB.QueryRow(r.Context(), `UPDATE refresh_tokens SET revoked_at=now()
		WHERE token_hash=$1 AND revoked_at IS NULL AND expires_at > now() RETURNING user_id`, sha(req.RefreshToken)).Scan(&userID)
	if err != nil {
		return httpx.Unauthorized("Session expired, please log in again")
	}
	u, err := scanUser(s.DB.QueryRow(r.Context(), `SELECT `+userCols+` FROM users WHERE id=$1`, userID))
	if err != nil {
		return err
	}
	if u.Status == "blocked" {
		return httpx.Forbidden("Your account has been blocked. Please contact support.")
	}
	resp, err := s.issueTokens(r.Context(), u)
	if err != nil {
		return err
	}
	return httpx.OK(w, resp)
}

func (s *svc) logout(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = httpx.Decode(r, &req)
	_, _ = s.DB.Exec(r.Context(), `UPDATE refresh_tokens SET revoked_at=now() WHERE token_hash=$1`, sha(req.RefreshToken))
	return httpx.NoContent(w)
}

// --- profile ---

func (s *svc) me(w http.ResponseWriter, r *http.Request) error {
	u, err := scanUser(s.DB.QueryRow(r.Context(), `SELECT `+userCols+` FROM users WHERE id=$1`, auth.MustUser(r).UserID))
	if database.IsNotFound(err) {
		return httpx.NotFound("User not found")
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, u)
}

func (s *svc) updateMe(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Name      *string `json:"name"`
		Email     *string `json:"email"`
		AvatarURL *string `json:"avatar_url"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if req.Email != nil && *req.Email != "" {
		e, ok := NormalizeEmail(*req.Email)
		if !ok {
			return httpx.Validation(map[string]string{"email": "Enter a valid email address"})
		}
		req.Email = &e
	}
	u, err := scanUser(s.DB.QueryRow(r.Context(), `UPDATE users SET
		name=COALESCE($2,name), email=COALESCE(NULLIF($3,''),email), avatar_url=COALESCE($4,avatar_url), updated_at=now()
		WHERE id=$1 RETURNING `+userCols, auth.MustUser(r).UserID, req.Name, req.Email, req.AvatarURL))
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("That email is already used by another account")
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, u)
}

// --- addresses ---

type Address struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Line1     string    `json:"line1"`
	Line2     string    `json:"line2"`
	Subcity   string    `json:"subcity"`
	City      string    `json:"city"`
	Lat       float64   `json:"lat"`
	Lng       float64   `json:"lng"`
	Source    string    `json:"source"`
	IsDefault bool      `json:"is_default"`
	CreatedAt time.Time `json:"created_at"`
}

const addrCols = `id, label, line1, line2, subcity, city, lat, lng, source, is_default, created_at`

func scanAddr(row pgx.Row) (Address, error) {
	var a Address
	err := row.Scan(&a.ID, &a.Label, &a.Line1, &a.Line2, &a.Subcity, &a.City, &a.Lat, &a.Lng, &a.Source, &a.IsDefault, &a.CreatedAt)
	return a, err
}

func (a *Address) validate() error {
	f := map[string]string{}
	if strings.TrimSpace(a.Line1) == "" {
		f["line1"] = "Address is required"
	}
	if a.Lat < -90 || a.Lat > 90 || a.Lng < -180 || a.Lng > 180 || (a.Lat == 0 && a.Lng == 0) {
		f["location"] = "A valid map location is required"
	}
	if a.Source == "" {
		a.Source = "manual"
	}
	if a.Source != "gps" && a.Source != "manual" {
		f["source"] = "must be gps or manual"
	}
	if a.City == "" {
		a.City = "Addis Ababa"
	}
	if a.Label == "" {
		a.Label = "Home"
	}
	if len(f) > 0 {
		return httpx.Validation(f)
	}
	return nil
}

func (s *svc) listAddresses(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.DB.Query(r.Context(), `SELECT `+addrCols+` FROM addresses WHERE user_id=$1 ORDER BY is_default DESC, created_at DESC`, auth.MustUser(r).UserID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Address{}
	for rows.Next() {
		a, err := scanAddr(rows)
		if err != nil {
			return err
		}
		out = append(out, a)
	}
	return httpx.OK(w, out)
}

func (s *svc) createAddress(w http.ResponseWriter, r *http.Request) error {
	var a Address
	if err := httpx.Decode(r, &a); err != nil {
		return err
	}
	if err := a.validate(); err != nil {
		return err
	}
	uid := auth.MustUser(r).UserID
	var out Address
	err := database.InTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		var count int
		_ = tx.QueryRow(r.Context(), `SELECT count(*) FROM addresses WHERE user_id=$1`, uid).Scan(&count)
		if count == 0 {
			a.IsDefault = true
		}
		if a.IsDefault {
			if _, err := tx.Exec(r.Context(), `UPDATE addresses SET is_default=false WHERE user_id=$1`, uid); err != nil {
				return err
			}
		}
		var err error
		out, err = scanAddr(tx.QueryRow(r.Context(), `INSERT INTO addresses(user_id,label,line1,line2,subcity,city,lat,lng,source,is_default)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING `+addrCols,
			uid, a.Label, a.Line1, a.Line2, a.Subcity, a.City, a.Lat, a.Lng, a.Source, a.IsDefault))
		return err
	})
	if err != nil {
		return err
	}
	return httpx.Created(w, out)
}

func (s *svc) updateAddress(w http.ResponseWriter, r *http.Request) error {
	var a Address
	if err := httpx.Decode(r, &a); err != nil {
		return err
	}
	if err := a.validate(); err != nil {
		return err
	}
	uid := auth.MustUser(r).UserID
	var out Address
	err := database.InTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		if a.IsDefault {
			if _, err := tx.Exec(r.Context(), `UPDATE addresses SET is_default=false WHERE user_id=$1`, uid); err != nil {
				return err
			}
		}
		var err error
		out, err = scanAddr(tx.QueryRow(r.Context(), `UPDATE addresses SET label=$3,line1=$4,line2=$5,subcity=$6,city=$7,lat=$8,lng=$9,source=$10,
			is_default=(is_default OR $11) WHERE id=$1 AND user_id=$2 RETURNING `+addrCols,
			r.PathValue("id"), uid, a.Label, a.Line1, a.Line2, a.Subcity, a.City, a.Lat, a.Lng, a.Source, a.IsDefault))
		return err
	})
	if database.IsNotFound(err) {
		return httpx.NotFound("Address not found")
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (s *svc) deleteAddress(w http.ResponseWriter, r *http.Request) error {
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM addresses WHERE id=$1 AND user_id=$2`, r.PathValue("id"), auth.MustUser(r).UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("Address not found")
	}
	return httpx.NoContent(w)
}

// --- admin user management ---

func (s *svc) adminListUsers(w http.ResponseWriter, r *http.Request) error {
	p := httpx.Paginate(r, 20)
	role := r.URL.Query().Get("role")
	status := r.URL.Query().Get("status")
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	where := `WHERE ($1='' OR role=$1) AND ($2='' OR status=$2) AND ($3='' OR name ILIKE '%'||$3||'%' OR phone ILIKE '%'||$3||'%' OR email ILIKE '%'||$3||'%')`
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM users `+where, role, status, q).Scan(&total); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+userCols+` FROM users `+where+` ORDER BY created_at DESC LIMIT $4 OFFSET $5`, role, status, q, p.Limit, p.Offset)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return err
		}
		items = append(items, u)
	}
	return httpx.OK(w, httpx.Paged[User]{Items: items, Page: p.Page, Limit: p.Limit, Total: total})
}

func (s *svc) adminGetUser(w http.ResponseWriter, r *http.Request) error {
	u, err := scanUser(s.DB.QueryRow(r.Context(), `SELECT `+userCols+` FROM users WHERE id=$1`, r.PathValue("id")))
	if database.IsNotFound(err) {
		return httpx.NotFound("User not found")
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, u)
}

func (s *svc) adminBlock(block bool) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		var req struct {
			Reason string `json:"reason"`
		}
		_ = httpx.Decode(r, &req)
		status := "active"
		if block {
			status = "blocked"
		}
		u, err := scanUser(s.DB.QueryRow(r.Context(), `UPDATE users SET status=$2, blocked_reason=$3, updated_at=now()
			WHERE id=$1 AND role <> 'admin' RETURNING `+userCols, r.PathValue("id"), status, req.Reason))
		if database.IsNotFound(err) {
			return httpx.NotFound("User not found")
		}
		if err != nil {
			return err
		}
		if block {
			// Revoke sessions and let the gateway reject outstanding access tokens.
			_, _ = s.DB.Exec(r.Context(), `UPDATE refresh_tokens SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, u.ID)
			s.Redis.Set(r.Context(), cache.BlockedKey(u.ID), 1, 0)
		} else {
			s.Redis.Del(r.Context(), cache.BlockedKey(u.ID))
		}
		_ = s.Bus.Publish(r.Context(), events.SubjectUserBlocked, events.UserBlocked{UserID: u.ID, Role: u.Role, Blocked: block})
		return httpx.OK(w, u)
	}
}

func (s *svc) internalUser(w http.ResponseWriter, r *http.Request) error {
	u, err := scanUser(s.DB.QueryRow(r.Context(), `SELECT `+userCols+` FROM users WHERE id=$1`, r.PathValue("id")))
	if database.IsNotFound(err) {
		return httpx.NotFound("User not found")
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, u)
}
