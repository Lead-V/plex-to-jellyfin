package plex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Client_ResolveUserToken(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		targetUser   string
		pin          string
		homeUsers    string
		switchStatus int
		switchBody   string
		sharedXML    string
		expected     string
		expectedPIN  string
		errContains  string
	}{
		"empty_target_returns_admin_token": {
			targetUser: "",
			expected:   "admin-token",
		},
		"admin_home_user_returns_admin_token": {
			targetUser: "Lead_",
			homeUsers:  `{"users":[{"uuid":"u-admin","title":"Lead_","username":"Lead_","admin":true}]}`,
			expected:   "admin-token",
		},
		"managed_home_user_without_pin": {
			targetUser:   "Mother",
			homeUsers:    `{"users":[{"uuid":"u-mom","title":"Mother","username":"","admin":false,"protected":false}]}`,
			switchStatus: http.StatusCreated,
			switchBody:   `{"authToken":"mom-token"}`,
			expected:     "mom-token",
		},
		"managed_home_user_with_pin": {
			targetUser:   "Father",
			pin:          "1234",
			homeUsers:    `{"users":[{"uuid":"u-dad","title":"Father","username":"","admin":false,"protected":true}]}`,
			switchStatus: http.StatusOK,
			switchBody:   `{"authToken":"dad-token"}`,
			expected:     "dad-token",
			expectedPIN:  "1234",
		},
		"shared_server_user_fallback": {
			targetUser: "kokusing",
			homeUsers:  `{"users":[{"uuid":"u-admin","title":"Lead_","username":"Lead_","admin":true}]}`,
			sharedXML: `<MediaContainer>` +
				`<SharedServer username="kokusing" email="k@example.com" accessToken="shared-token-1"/>` +
				`</MediaContainer>`,
			expected: "shared-token-1",
		},
		"user_not_found": {
			targetUser:  "UnknownUser",
			homeUsers:   `{"users":[]}`,
			sharedXML:   `<MediaContainer></MediaContainer>`,
			errContains: `not found in home or shared users`,
		},
		"wrong_pin_error": {
			targetUser:   "Father",
			pin:          "0000",
			homeUsers:    `{"users":[{"uuid":"u-dad","title":"Father","username":"","admin":false,"protected":true}]}`,
			switchStatus: http.StatusForbidden,
			switchBody:   `{"errors":[{"message":"Invalid PIN"}]}`,
			errContains:  "unexpected home user switch status code 403",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var receivedPIN string

			plexLocalServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.URL.Path == "/identity" {
					writer.Header().Set("Content-Type", "application/xml")
					_, _ = writer.Write([]byte(`<MediaContainer machineIdentifier="machine-xyz"/>`))
					return
				}
				http.NotFound(writer, request)
			}))
			defer plexLocalServer.Close()

			plexTVServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				switch {
				case request.URL.Path == "/api/v2/home/users":
					writer.Header().Set("Content-Type", "application/json")
					_, _ = writer.Write([]byte(testCase.homeUsers))
				case request.Method == http.MethodPost &&
					(request.URL.Path == "/api/v2/home/users/u-mom/switch" ||
						request.URL.Path == "/api/v2/home/users/u-dad/switch"):
					receivedPIN = request.URL.Query().Get("pin")
					writer.Header().Set("Content-Type", "application/json")
					writer.WriteHeader(testCase.switchStatus)
					_, _ = writer.Write([]byte(testCase.switchBody))
				case request.URL.Path == "/api/servers/machine-xyz/shared_servers":
					writer.Header().Set("Content-Type", "application/xml")
					_, _ = writer.Write([]byte(testCase.sharedXML))
				default:
					http.NotFound(writer, request)
				}
			}))
			defer plexTVServer.Close()

			const timeout = 5 * time.Second
			client := New(Settings{
				Client:  &http.Client{Timeout: timeout},
				BaseURL: plexLocalServer.URL,
				Token:   "admin-token",
			})
			client.plexTVBaseURL = plexTVServer.URL

			token, err := client.ResolveUserToken(context.Background(), testCase.targetUser, testCase.pin)
			if testCase.errContains != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, testCase.errContains)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, testCase.expected, token)
			assert.Equal(t, testCase.expectedPIN, receivedPIN)
		})
	}
}

func Test_Client_ListUsers(t *testing.T) {
	t.Parallel()

	plexLocalServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/identity" {
			writer.Header().Set("Content-Type", "application/xml")
			_, _ = writer.Write([]byte(`<MediaContainer machineIdentifier="machine-123"/>`))
			return
		}
		http.NotFound(writer, request)
	}))
	defer plexLocalServer.Close()

	plexTVServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/v2/home/users":
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"users":[
				{"uuid":"u-1","title":"Mother","username":"","admin":false,"protected":true}
			]}`))
		case "/api/servers/machine-123/shared_servers":
			writer.Header().Set("Content-Type", "application/xml")
			_, _ = writer.Write([]byte(`<MediaContainer>` +
				`<SharedServer username="Jade" email="jade@example.com" accessToken="tok-j"/>` +
				`</MediaContainer>`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer plexTVServer.Close()

	const timeout = 5 * time.Second
	client := New(Settings{
		Client:  &http.Client{Timeout: timeout},
		BaseURL: plexLocalServer.URL,
		Token:   "admin-token",
	})
	client.plexTVBaseURL = plexTVServer.URL

	users, err := client.ListUsers(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []User{
		{
			Username:  "",
			Title:     "Mother",
			Kind:      "home",
			Protected: true,
		},
		{
			Username: "Jade",
			Title:    "jade@example.com",
			Kind:     "shared",
		},
	}, users)
}
