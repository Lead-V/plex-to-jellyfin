package plex

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// User represents a Plex Home (managed) or shared server user.
type User struct {
	Username  string
	Title     string
	Kind      string
	Protected bool
}

type homeUser struct {
	UUID      string `json:"uuid"`
	Title     string `json:"title"`
	Username  string `json:"username"`
	Admin     bool   `json:"admin"`
	Protected bool   `json:"protected"`
}

type sharedServerUser struct {
	Username    string `xml:"username,attr"`
	Email       string `xml:"email,attr"`
	AccessToken string `xml:"accessToken,attr"`
}

// ListUsers returns Plex Home (managed) users and shared server users visible to the admin token.
func (c *Client) ListUsers(ctx context.Context) (users []User, err error) {
	homeUsers, homeErr := c.fetchHomeUsers(ctx)
	if homeErr == nil {
		for _, member := range homeUsers {
			users = append(users, User{
				Username:  member.Username,
				Title:     member.Title,
				Kind:      "home",
				Protected: member.Protected,
			})
		}
	}

	sharedUsers, sharedErr := c.fetchSharedServerUsers(ctx)
	if sharedErr == nil {
		for _, member := range sharedUsers {
			users = append(users, User{
				Username: member.Username,
				Title:    member.Email,
				Kind:     "shared",
			})
		}
	}

	if homeErr != nil && sharedErr != nil {
		return nil, fmt.Errorf("listing Plex users: home users: %w; shared users: %w", homeErr, sharedErr)
	}

	return users, nil
}

// ResolveUserToken resolves an access token for a Plex Home (managed) or shared user
// using the client's admin token.
func (c *Client) ResolveUserToken(ctx context.Context, targetUser, pin string) (token string, err error) {
	trimmedTarget := strings.TrimSpace(targetUser)
	if trimmedTarget == "" {
		return c.token, nil
	}

	homeUsers, homeErr := c.fetchHomeUsers(ctx)
	if homeErr == nil {
		for _, member := range homeUsers {
			if !matchesHomeUser(member, trimmedTarget) {
				continue
			}
			if member.Admin {
				return c.token, nil
			}
			return c.switchHomeUser(ctx, member.UUID, pin)
		}
	}

	sharedUsers, sharedErr := c.fetchSharedServerUsers(ctx)
	if sharedErr == nil {
		for _, member := range sharedUsers {
			if !matchesSharedUser(member, trimmedTarget) {
				continue
			}
			if member.AccessToken == "" {
				return "", fmt.Errorf("shared Plex user %q has an empty access token", trimmedTarget)
			}
			return member.AccessToken, nil
		}
	}

	if homeErr != nil && sharedErr != nil {
		return "", fmt.Errorf("resolving Plex user %q: home users: %w; shared users: %w",
			trimmedTarget, homeErr, sharedErr)
	}

	return "", fmt.Errorf("plex user %q not found in home or shared users", trimmedTarget)
}

func matchesHomeUser(member homeUser, target string) bool {
	if member.Username != "" && strings.EqualFold(member.Username, target) {
		return true
	}
	return member.Title != "" && strings.EqualFold(member.Title, target)
}

func matchesSharedUser(member sharedServerUser, target string) bool {
	if member.Username != "" && strings.EqualFold(member.Username, target) {
		return true
	}
	return member.Email != "" && strings.EqualFold(member.Email, target)
}

func (c *Client) fetchHomeUsers(ctx context.Context) (users []homeUser, err error) {
	endpoint := strings.TrimRight(c.plexTVBaseURL, "/") + "/api/v2/home/users"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("creating home users request: %w", err)
	}

	setPlexHeaders(request.Header)
	request.Header.Set("X-Plex-Token", c.token)

	response, err := c.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetching home users: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		return nil, fmt.Errorf("unexpected home users status code %d: %s",
			response.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Users []homeUser `json:"users"`
	}
	decoder := json.NewDecoder(response.Body)
	err = decoder.Decode(&parsed)
	if err != nil {
		return nil, fmt.Errorf("decoding home users response: %w", err)
	}

	return parsed.Users, nil
}

func (c *Client) switchHomeUser(ctx context.Context, userUUID, pin string) (token string, err error) {
	if userUUID == "" {
		return "", errors.New("home user UUID is empty")
	}

	parsedURL, err := url.Parse(strings.TrimRight(c.plexTVBaseURL, "/") + "/api/v2/home/users/" +
		url.PathEscape(userUUID) + "/switch")
	if err != nil {
		return "", fmt.Errorf("building home user switch URL: %w", err)
	}

	if pin != "" {
		query := parsedURL.Query()
		query.Set("pin", pin)
		parsedURL.RawQuery = query.Encode()
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, parsedURL.String(), nil)
	if err != nil {
		return "", fmt.Errorf("creating home user switch request: %w", err)
	}

	setPlexHeaders(request.Header)
	request.Header.Set("X-Plex-Token", c.token)

	response, err := c.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("switching home user: %w", err)
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK, http.StatusCreated:
	default:
		body, _ := io.ReadAll(response.Body)
		return "", fmt.Errorf("unexpected home user switch status code %d: %s",
			response.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		AuthToken string `json:"authToken"`
	}
	decoder := json.NewDecoder(response.Body)
	err = decoder.Decode(&parsed)
	if err != nil {
		return "", fmt.Errorf("decoding home user switch response: %w", err)
	}

	if parsed.AuthToken == "" {
		return "", errors.New("home user switch returned empty auth token")
	}

	return parsed.AuthToken, nil
}

func (c *Client) fetchMachineIdentifier(ctx context.Context) (machineIdentifier string, err error) {
	u := *c.baseURL
	u.Path = path.Join(c.baseURL.Path, "/identity")
	query := u.Query()
	query.Set("X-Plex-Token", c.token)
	u.RawQuery = query.Encode()

	var parsed struct {
		MachineIdentifier string `xml:"machineIdentifier,attr"`
	}
	err = c.getXML(ctx, u.String(), &parsed)
	if err != nil {
		return "", fmt.Errorf("fetching server identity: %w", err)
	}

	if parsed.MachineIdentifier == "" {
		return "", errors.New("plex server identity returned empty machineIdentifier")
	}

	return parsed.MachineIdentifier, nil
}

func (c *Client) fetchSharedServerUsers(ctx context.Context) (users []sharedServerUser, err error) {
	machineIdentifier, err := c.fetchMachineIdentifier(ctx)
	if err != nil {
		return nil, err
	}

	parsedURL, err := url.Parse(strings.TrimRight(c.plexTVBaseURL, "/") + "/api/servers/" +
		url.PathEscape(machineIdentifier) + "/shared_servers")
	if err != nil {
		return nil, fmt.Errorf("building shared servers URL: %w", err)
	}

	query := parsedURL.Query()
	query.Set("X-Plex-Token", c.token)
	parsedURL.RawQuery = query.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("creating shared servers request: %w", err)
	}

	response, err := c.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetching shared servers: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		return nil, fmt.Errorf("unexpected shared servers status code %d: %s",
			response.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		SharedServers []sharedServerUser `xml:"SharedServer"`
	}
	decoder := xml.NewDecoder(response.Body)
	err = decoder.Decode(&parsed)
	if err != nil {
		return nil, fmt.Errorf("decoding shared servers XML: %w", err)
	}

	return parsed.SharedServers, nil
}
