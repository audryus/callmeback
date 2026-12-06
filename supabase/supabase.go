// Package supabase signs people in with Supabase Auth. Only the backend knows
// about Supabase; the web client never calls it.
package supabase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/audryus/callmeback"
)

// Client calls a Supabase project's Auth API.
type Client struct {
	url  string
	key  string
	http *http.Client
	log  *slog.Logger
}

var (
	_ callmeback.SignInService  = (*Client)(nil)
	_ callmeback.SignOutService = (*Client)(nil)
)

// NewClient returns a client for the project at projectURL (e.g.
// https://<project-ref>.supabase.co), authenticated with its publishable key.
func NewClient(projectURL, publishableKey string, logger *slog.Logger) *Client {
	return &Client{
		url:  strings.TrimRight(projectURL, "/") + "/auth/v1",
		key:  publishableKey,
		http: &http.Client{Timeout: 5 * time.Second},
		log:  logger.With("component", "supabase"),
	}
}

// SendEmailCode emails a one-time code to email. The project's email
// template must show {{ .Token }}, the code, rather than a link.
func (c *Client) SendEmailCode(ctx context.Context, email string) error {
	body := map[string]any{"email": email, "create_user": true}
	if err := c.call(ctx, http.MethodPost, "/otp", "", body, nil); err != nil {
		return fmt.Errorf("send email code: %w", err)
	}
	c.log.InfoContext(ctx, "email code sent")
	return nil
}

// VerifyEmailCode exchanges the code sent to email for a session.
func (c *Client) VerifyEmailCode(ctx context.Context, email, code string) (*callmeback.Session, error) {
	body := map[string]string{"type": "email", "email": email, "token": code}
	session, err := c.session(ctx, "/verify", body)
	if err != nil {
		return nil, fmt.Errorf("verify email code: %w", err)
	}
	c.log.InfoContext(ctx, "signed in", slog.String("method", "email"), slog.String("user_id", session.User.ID))
	return session, nil
}

// OAuthURL is Supabase's authorize URL for provider. Microsoft ("azure")
// gives no email unless asked for it.
func (c *Client) OAuthURL(provider callmeback.Provider, redirectTo, codeChallenge string) string {
	q := url.Values{
		"provider":              {string(provider)},
		"redirect_to":           {redirectTo},
		"code_challenge":        {codeChallenge},
		"code_challenge_method": {"s256"},
	}
	if provider == callmeback.ProviderMicrosoft {
		q.Set("scopes", "email")
	}
	return c.url + "/authorize?" + q.Encode()
}

// ExchangeOAuthCode exchanges the code given to the redirect URL for a
// session, proving with codeVerifier that this backend started the sign-in.
func (c *Client) ExchangeOAuthCode(ctx context.Context, code, codeVerifier string) (*callmeback.Session, error) {
	body := map[string]string{"auth_code": code, "code_verifier": codeVerifier}
	session, err := c.session(ctx, "/token?grant_type=pkce", body)
	if err != nil {
		return nil, fmt.Errorf("exchange oauth code: %w", err)
	}
	c.log.InfoContext(ctx, "signed in", slog.String("method", "oauth"), slog.String("user_id", session.User.ID))
	return session, nil
}

// SignOut ends the session of accessToken only, not the user's sessions on
// other devices. A token already invalid has no session left to end.
func (c *Client) SignOut(ctx context.Context, accessToken string) error {
	err := c.call(ctx, http.MethodPost, "/logout?scope=local", accessToken, nil, nil)
	if errors.Is(err, callmeback.ErrUnauthorized) {
		c.log.InfoContext(ctx, "sign out of an ended session")
		return nil
	}
	if err != nil {
		return fmt.Errorf("sign out: %w", err)
	}
	c.log.InfoContext(ctx, "signed out")
	return nil
}

// Refresh replaces s's tokens and email with new ones. Supabase rotates the
// refresh token: the old one stops working once used.
func (c *Client) Refresh(ctx context.Context, s *callmeback.Session) error {
	fresh, err := c.session(ctx, "/token?grant_type=refresh_token", map[string]string{"refresh_token": s.RefreshToken})
	if errors.Is(err, callmeback.ErrInvalidRequest) {
		// The refresh token is stored, not typed: one Supabase calls
		// malformed can't ever work, so the session is over.
		// Only ErrUnauthorized is wrapped: the session ending isn't a bad request.
		err = fmt.Errorf("%w (%v)", callmeback.ErrUnauthorized, err)
	}
	if err != nil {
		return fmt.Errorf("refresh: %w", err)
	}
	if fresh.User.ID != s.User.ID {
		return fmt.Errorf("refresh: answered for user %s, not %s", fresh.User.ID, s.User.ID)
	}
	s.User.Email = fresh.User.Email
	s.AccessToken, s.RefreshToken, s.AccessExpiresAt = fresh.AccessToken, fresh.RefreshToken, fresh.AccessExpiresAt
	return nil
}

type userBody struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type sessionBody struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    int64     `json:"expires_at"`
	User         *userBody `json:"user"`
}

// session posts body to path and reads the session it answers.
func (c *Client) session(ctx context.Context, path string, body any) (*callmeback.Session, error) {
	var s sessionBody
	if err := c.call(ctx, http.MethodPost, path, "", body, &s); err != nil {
		return nil, err
	}
	if s.AccessToken == "" || s.RefreshToken == "" || s.User == nil || s.User.ID == "" {
		return nil, errors.New("supabase answered without a session")
	}
	return &callmeback.Session{
		User:            callmeback.User{ID: s.User.ID, Email: s.User.Email},
		AccessToken:     s.AccessToken,
		RefreshToken:    s.RefreshToken,
		AccessExpiresAt: time.Unix(s.ExpiresAt, 0),
	}, nil
}

// call sends a request to the Auth API, with accessToken as the bearer when
// given, and decodes a 2xx answer into out when given. Errors Supabase
// explains become application errors (see appError).
func (c *Client) call(ctx context.Context, method, path, accessToken string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		body = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.url+path, body)
	if err != nil {
		return fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("apikey", c.key)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	return c.send(ctx, req, path, out)
}

// send sends req and decodes a 2xx answer into out when given; see call.
func (c *Client) send(ctx context.Context, req *http.Request, path string, out any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("supabase %s: %w", path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return c.appError(ctx, resp)
	}
	if out == nil {
		// Read to the end, so the connection is reused.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode supabase answer: %w", err)
	}
	return nil
}

// errorBody is Supabase Auth's error answer.
type errorBody struct {
	ErrorCode string `json:"error_code"`
	Message   string `json:"msg"`
}

// errorsByCode maps Supabase's error codes to application errors. A code
// missing here becomes an internal error, whose details are only logged.
var errorsByCode = map[string]*callmeback.Error{
	"otp_expired":                callmeback.ErrInvalidCode,
	"flow_state_not_found":       callmeback.ErrInvalidCode,
	"flow_state_expired":         callmeback.ErrInvalidCode,
	"bad_code_verifier":          callmeback.ErrInvalidCode,
	"validation_failed":          callmeback.ErrInvalidRequest,
	"email_address_invalid":      callmeback.ErrInvalidRequest,
	"over_email_send_rate_limit": callmeback.ErrTooManyRequests,
	"over_request_rate_limit":    callmeback.ErrTooManyRequests,
	"bad_jwt":                    callmeback.ErrUnauthorized,
	"no_authorization":           callmeback.ErrUnauthorized,
	"session_not_found":          callmeback.ErrUnauthorized,
	"session_expired":            callmeback.ErrUnauthorized,
	"user_not_found":             callmeback.ErrUnauthorized,
	"user_banned":                callmeback.ErrUnauthorized,
	"refresh_token_not_found":    callmeback.ErrUnauthorized,
	"refresh_token_already_used": callmeback.ErrUnauthorized,
}

// appError turns Supabase's error answer into an error, logging what
// Supabase said (never the request, which holds emails, codes or tokens).
func (c *Client) appError(ctx context.Context, resp *http.Response) error {
	var body errorBody
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body)

	err, ok := errorsByCode[body.ErrorCode]
	if !ok && resp.StatusCode == http.StatusTooManyRequests {
		err, ok = callmeback.ErrTooManyRequests, true
	}
	if !ok {
		// Not Supabase's message: it may quote the email.
		return fmt.Errorf("supabase: status %d %s", resp.StatusCode, body.ErrorCode)
	}
	c.log.InfoContext(ctx, "supabase refused",
		slog.Int("status", resp.StatusCode), slog.String("error_code", body.ErrorCode))
	return &refusal{code: body.ErrorCode, err: err}
}

// refusal is a Supabase answer mapped to one of our errors, keeping its
// error_code: several codes map to the same error.
type refusal struct {
	code string
	err  error
}

func (r *refusal) Error() string { return r.err.Error() }
func (r *refusal) Unwrap() error { return r.err }
