// Package apiclient es el cliente HTTP que usa el CLI de sincronización.
//
// Mantiene los tokens en memoria, renueva el access token con el refresh token
// cuando la API responde 401 y expone solo las operaciones de ingesta.
package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

// ErrNoSession indica que no hay refresh token para renovar la sesión.
var ErrNoSession = errors.New("no hay sesión activa")

// User es la vista mínima del usuario autenticado.
type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

// Options configura el cliente.
type Options struct {
	HTTPClient *http.Client
	DeviceName string
	Platform   string
}

// Client habla con la API v1 de MusicApp.
type Client struct {
	base       string
	http       *http.Client
	deviceName string
	platform   string

	mu           sync.Mutex
	accessToken  string
	refreshToken string
	accessExpiry time.Time
	user         User

	refreshMu sync.Mutex
}

// New construye un cliente para baseURL (por ejemplo https://api.example.com).
func New(baseURL string, opts Options) (*Client, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("URL de API inválida: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("URL de API inválida: %q", baseURL)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("URL de API sin host: %q", baseURL)
	}

	hc := opts.HTTPClient
	if hc == nil {
		// Transport explícito: el default de Go solo mantiene 2 conexiones
		// idle por host, lo que encola peticiones cuando el CLI sincroniza.
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.MaxIdleConns = 100
		transport.MaxIdleConnsPerHost = 32
		transport.MaxConnsPerHost = 0
		transport.IdleConnTimeout = 90 * time.Second
		transport.TLSHandshakeTimeout = 10 * time.Second
		transport.ResponseHeaderTimeout = 60 * time.Second
		transport.ExpectContinueTimeout = time.Second
		hc = &http.Client{Timeout: 30 * time.Minute, Transport: transport}
	}
	device := strings.TrimSpace(opts.DeviceName)
	if device == "" {
		device = "musicapp-sync"
	}
	platform := strings.TrimSpace(opts.Platform)
	if platform == "" {
		platform = "cli"
	}
	return &Client{
		base:       baseURL,
		http:       hc,
		deviceName: device,
		platform:   platform,
	}, nil
}

type tokenResponse struct {
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"refresh_token"`
	TokenType        string    `json:"token_type"`
	ExpiresAt        time.Time `json:"expires_at"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
	User             User      `json:"user"`
}

// Login autentica al usuario. El código TOTP puede ir vacío para cuentas sin
// TOTP; si la API lo exige, devuelve un *APIError con Code "totp_required".
func (c *Client) Login(ctx context.Context, username, password, totpCode string) error {
	body := map[string]string{
		"username":    username,
		"password":    password,
		"totp_code":   totpCode,
		"device_name": c.deviceName,
		"platform":    c.platform,
	}
	var tr tokenResponse
	if _, _, err := c.send(ctx, http.MethodPost, "/v1/auth/login", body, &tr, ""); err != nil {
		return err
	}
	c.setTokens(tr)
	return nil
}

// Refresh renueva el access token usando el refresh token actual. Es seguro
// llamarlo desde varios workers: solo uno renueva y los demás reutilizan el
// token nuevo.
func (c *Client) Refresh(ctx context.Context) error {
	c.mu.Lock()
	seenAccess := c.accessToken
	c.mu.Unlock()

	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()

	c.mu.Lock()
	if c.accessToken != seenAccess && c.accessToken != "" {
		c.mu.Unlock()
		return nil
	}
	rt := c.refreshToken
	c.mu.Unlock()
	if rt == "" {
		return ErrNoSession
	}

	body := map[string]string{
		"refresh_token": rt,
		"device_name":   c.deviceName,
		"platform":      c.platform,
	}
	var tr tokenResponse
	if _, _, err := c.send(ctx, http.MethodPost, "/v1/auth/refresh", body, &tr, ""); err != nil {
		return err
	}
	c.setTokens(tr)
	return nil
}

// Logout revoca la sesión actual. Es best-effort.
func (c *Client) Logout(ctx context.Context) error {
	_, _, err := c.send(ctx, http.MethodPost, "/v1/auth/logout", nil, nil, c.currentAccess())
	return err
}

// User devuelve el usuario autenticado.
func (c *Client) User() User {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.user
}

// AccessExpiry devuelve cuándo expira el access token actual.
func (c *Client) AccessExpiry() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.accessExpiry
}

func (c *Client) setTokens(tr tokenResponse) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.accessToken = tr.AccessToken
	c.refreshToken = tr.RefreshToken
	c.accessExpiry = tr.ExpiresAt
	c.user = tr.User
}

func (c *Client) currentAccess() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.accessToken
}

func (c *Client) hasRefresh() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.refreshToken != ""
}

// Check consulta qué hashes ya existen en la biblioteca.
func (c *Client) Check(ctx context.Context, hashes []string) (existing, missing []string, err error) {
	body := map[string]any{"hashes": hashes}
	var out struct {
		Existing []string `json:"existing"`
		Missing  []string `json:"missing"`
	}
	if _, err := c.doJSON(ctx, http.MethodPost, "/v1/ingest/check", body, &out); err != nil {
		return nil, nil, err
	}
	return out.Existing, out.Missing, nil
}

// PresignPart es una parte de una subida multipart.
type PresignPart struct {
	PartNumber int32  `json:"part_number"`
	URL        string `json:"url"`
}

// Presign es la respuesta de /v1/ingest/presign.
type Presign struct {
	Mode      string        `json:"mode"`
	Key       string        `json:"key"`
	URL       string        `json:"url"`
	UploadID  string        `json:"upload_id"`
	Parts     []PresignPart `json:"parts"`
	ExpiresIn int64         `json:"expires_in"`
}

// PresignAudio firma la subida del audio.
func (c *Client) PresignAudio(ctx context.Context, sha string, size int64) (*Presign, error) {
	body := map[string]any{
		"sha256": sha,
		"size":   size,
		"parts":  1,
		"kind":   "audio",
	}
	var out Presign
	if _, err := c.doJSON(ctx, http.MethodPost, "/v1/ingest/presign", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PresignArt firma la subida de una carátula original.
func (c *Client) PresignArt(ctx context.Context, sha, ext, contentType string, size int64) (*Presign, error) {
	body := map[string]any{
		"sha256":       sha,
		"size":         size,
		"parts":        1,
		"kind":         "art",
		"ext":          ext,
		"content_type": contentType,
	}
	var out Presign
	if _, err := c.doJSON(ctx, http.MethodPost, "/v1/ingest/presign", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// IngestResult es lo que devuelve /v1/ingest/complete.
type IngestResult struct {
	ReleaseID      string `json:"release_id"`
	ReleaseTrackID string `json:"release_track_id"`
	RecordingID    string `json:"recording_id"`
	TrackFileID    string `json:"track_file_id"`
	Existing       bool   `json:"existing"`
}

// Complete registra el archivo y su posición en el catálogo.
func (c *Client) Complete(ctx context.Context, track manifest.Track) (IngestResult, int, error) {
	var out struct {
		Track IngestResult `json:"track"`
	}
	status, err := c.doJSON(ctx, http.MethodPost, "/v1/ingest/complete", track, &out)
	return out.Track, status, err
}

// Upload envía bytes a una URL prefirmada.
func (c *Client) Upload(ctx context.Context, rawURL string, data []byte, contentType string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, rawURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(data))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 == 2 {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return fmt.Errorf("subida a B2: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
}

// APIError es un error RFC 9457 devuelto por la API.
type APIError struct {
	StatusCode int
	Code       string `json:"code"`
	Detail     string `json:"detail"`
	Title      string `json:"title"`
}

func (e *APIError) Error() string {
	if e.Code != "" || e.Detail != "" {
		return fmt.Sprintf("API %d %s: %s", e.StatusCode, e.Code, e.Detail)
	}
	return fmt.Sprintf("API %d", e.StatusCode)
}

// IsTOTPRequired indica que el login necesita un código TOTP.
func IsTOTPRequired(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == "totp_required"
}

func (c *Client) doJSON(ctx context.Context, method, path string, body, out any) (int, error) {
	status, raw, err := c.sendWithRefresh(ctx, method, path, body, c.currentAccess())
	if err != nil {
		return status, err
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return status, fmt.Errorf("respuesta inválida de %s: %w", path, err)
		}
	}
	return status, nil
}

// sendWithRefresh envía la petición; si la API responde 401 y hay refresh
// token, renueva una sola vez y reintenta.
func (c *Client) sendWithRefresh(ctx context.Context, method, path string, body any, token string) (int, []byte, error) {
	status, raw, err := c.send(ctx, method, path, body, nil, token)
	if err != nil {
		// Los errores HTTP llegan como *APIError; un 401 es recuperable, un
		// fallo de red o de otro tipo no lo es.
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			return status, raw, err
		}
	}
	if status != http.StatusUnauthorized || token == "" || !c.hasRefresh() {
		return status, raw, err
	}
	if err := c.Refresh(ctx); err != nil {
		return status, raw, err
	}
	return c.send(ctx, method, path, body, nil, c.currentAccess())
}

func (c *Client) send(ctx context.Context, method, path string, body, out any, token string) (int, []byte, error) {
	var reader io.Reader = http.NoBody
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if resp.StatusCode/100 != 2 {
		apiErr := &APIError{StatusCode: resp.StatusCode}
		_ = json.Unmarshal(raw, apiErr)
		return resp.StatusCode, raw, apiErr
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, raw, fmt.Errorf("JSON inválido: %w", err)
		}
	}
	return resp.StatusCode, raw, nil
}
