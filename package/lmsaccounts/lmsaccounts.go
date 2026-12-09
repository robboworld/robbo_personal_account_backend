// Package lmsaccounts creates the LMS users of kid accounts (class sign-in) through the LMS service
// API (openedx-platform lms/djangoapps/robbo_lk_accounts/service_api.py) as the LK service account,
// instead of inserting auth_user rows over lk_write: with INSERT on auth_user the LK MySQL account
// could insert a superuser, the LMS API makes only kid accounts (no password, never staff). The LK
// registers no one else: people sign up in the LMS.
//
// On with lmsAccounts.enabled (env LMS_ACCOUNTS_API_ENABLED). Credentials: the client-credentials
// app lk-service, the same as for notifications (lmsNotifications.baseUrl / clientId / clientSecret).
// Off: the caller keeps lmsdb.Writer.CreateUserWithProfile.
package lmsaccounts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/skinnykaen/robbo_student_personal_account.git/package/auth"
	"github.com/spf13/viper"
)

const kidsPath = "/api/robbo/v1/lk/accounts/service/kids/"

// A kid batch makes up to 40 users one by one.
var httpClient = &http.Client{Timeout: 10 * time.Second}

var errUnauthorized = errors.New("lms accounts: unauthorized")

// NewKid is the LMS user of a kid account: the LMS gives it no usable password, the email is in the
// kid domain (kids.robbo.invalid), the name is what the teacher typed.
type NewKid struct {
	Username string
	Email    string
	Name     string
}

// Enabled: create kid LMS users through the LMS API.
func Enabled() bool { return viper.GetBool("lmsAccounts.enabled") }

type Client struct {
	baseURL      string
	clientID     string
	clientSecret string
	client       *http.Client

	mu      sync.Mutex
	token   string
	expires time.Time
}

var (
	sharedMu     sync.Mutex
	sharedClient *Client
)

// FromConfig returns the process-wide client (one token for all calls).
func FromConfig() (*Client, error) {
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if sharedClient != nil {
		return sharedClient, nil
	}
	base := strings.TrimRight(strings.TrimSpace(viper.GetString("lmsNotifications.baseUrl")), "/")
	id := strings.TrimSpace(viper.GetString("lmsNotifications.clientId"))
	secret := viper.GetString("lmsNotifications.clientSecret")
	if base == "" || id == "" || secret == "" {
		return nil, errors.New("lms accounts: lmsNotifications.baseUrl / clientId / clientSecret not set")
	}
	sharedClient = NewClient(base, id, secret, httpClient)
	return sharedClient, nil
}

func NewClient(baseURL, clientID, clientSecret string, client *http.Client) *Client {
	return &Client{
		baseURL:      strings.TrimRight(baseURL, "/"),
		clientID:     clientID,
		clientSecret: clientSecret,
		client:       client,
	}
}

// CreateKid makes the user and its profile in the LMS and returns the LMS user id. A taken login
// or email is auth.ErrUsernameAlreadyExist / auth.ErrEmailAlreadyExist.
func (c *Client) CreateKid(k NewKid) (int64, error) {
	body := map[string]interface{}{
		"username": k.Username,
		"email":    k.Email,
		"name":     k.Name,
	}
	id, err := c.createOnce(body, false)
	if errors.Is(err, errUnauthorized) {
		// The LMS may have restarted with new signing keys: one more try with a new token.
		id, err = c.createOnce(body, true)
	}
	return id, err
}

func (c *Client) createOnce(body map[string]interface{}, renew bool) (int64, error) {
	token, err := c.accessToken(renew)
	if err != nil {
		return 0, err
	}
	data, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	request, err := http.NewRequest(http.MethodPost, c.baseURL+kidsPath, bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	request.Header.Set("Authorization", "JWT "+token)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	response, err := c.client.Do(request)
	if err != nil {
		return 0, fmt.Errorf("lms accounts: create kid: %w", err)
	}
	defer response.Body.Close()
	var out struct {
		ID      int64  `json:"id"`
		Error   string `json:"error"`
		Field   string `json:"field"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(response.Body).Decode(&out)
	switch {
	case response.StatusCode == http.StatusCreated && out.ID > 0:
		return out.ID, nil
	case response.StatusCode == http.StatusUnauthorized:
		return 0, errUnauthorized
	case response.StatusCode == http.StatusConflict && out.Error == "username_exists":
		return 0, auth.ErrUsernameAlreadyExist
	case response.StatusCode == http.StatusConflict && out.Error == "email_exists":
		return 0, auth.ErrEmailAlreadyExist
	case response.StatusCode == http.StatusBadRequest:
		// The field and the LMS validator text; no user data in them.
		return 0, fmt.Errorf("lms accounts: LMS rejected %s: %s", out.Field, out.Message)
	default:
		return 0, fmt.Errorf("lms accounts: create kid: HTTP %d", response.StatusCode)
	}
}

func (c *Client) accessToken(renew bool) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !renew && c.token != "" && time.Now().Before(c.expires) {
		return c.token, nil
	}
	response, err := c.client.PostForm(c.baseURL+"/oauth2/access_token", url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {c.clientID},
		"client_secret": {c.clientSecret},
		"token_type":    {"jwt"},
	})
	if err != nil {
		return "", fmt.Errorf("lms accounts: token: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("lms accounts: token: HTTP %d", response.StatusCode)
	}
	var token struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(response.Body).Decode(&token); err != nil || token.AccessToken == "" {
		return "", errors.New("lms accounts: token: bad response")
	}
	c.token = token.AccessToken
	// A minute early, so a token never expires between the check and the call.
	c.expires = time.Now().Add(time.Duration(token.ExpiresIn)*time.Second - time.Minute)
	return c.token, nil
}
