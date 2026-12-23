package jellyfin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Client_FetchItems(t *testing.T) {
	t.Parallel()

	const expectedToken = "test-api-key"
	const expectedUserID = "user-123"

	var receivedAuth string
	var receivedPath string
	var receivedUserID string

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		receivedAuth = request.Header.Get("Authorization")
		receivedPath = request.URL.Path
		receivedUserID = request.URL.Query().Get("userId")

		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{
			"Items": [
				{
					"Id": "item-1",
					"Type": "Movie",
					"Name": "Interstellar",
					"ProviderIds": {"Imdb": "tt0816692"},
					"Path": "/media/movies/Interstellar.mkv"
				}
			],
			"TotalRecordCount": 1
		}`))
	}))
	defer server.Close()

	const timeout = 5 * time.Second
	client := New(Settings{
		Client:  &http.Client{Timeout: timeout},
		BaseURL: server.URL,
		APIKey:  expectedToken,
	})

	items, err := client.FetchItems(context.Background(), expectedUserID)
	require.NoError(t, err)

	assert.Equal(t, `MediaBrowser Token="test-api-key"`, receivedAuth)
	assert.Equal(t, "/Items", receivedPath)
	assert.Equal(t, expectedUserID, receivedUserID)
	assert.Equal(t, []Item{
		{
			ID:          "item-1",
			Type:        "movie",
			Name:        "Interstellar",
			ProviderIDs: map[string]string{"Imdb": "tt0816692"},
			Filepath:    "/media/movies/Interstellar.mkv",
		},
	}, items)
}

func Test_Client_UpdateUserData(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		statusCode  int
		played      bool
		position    uint64
		errContains string
	}{
		"status_ok": {
			statusCode: http.StatusOK,
			played:     true,
			position:   0,
		},
		"status_no_content": {
			statusCode: http.StatusNoContent,
			played:     false,
			position:   123456,
		},
		"status_unauthorized": {
			statusCode:  http.StatusUnauthorized,
			played:      true,
			errContains: "unexpected status code 401 for POST",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var receivedAuth string
			var receivedPath string
			var receivedUserID string
			var receivedPayload struct {
				Played                bool   `json:"Played"`
				PlaybackPositionTicks uint64 `json:"PlaybackPositionTicks"`
			}

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				receivedAuth = request.Header.Get("Authorization")
				receivedPath = request.URL.Path
				receivedUserID = request.URL.Query().Get("userId")
				_ = json.NewDecoder(request.Body).Decode(&receivedPayload)

				writer.WriteHeader(testCase.statusCode)
				if testCase.statusCode >= http.StatusBadRequest {
					_, _ = writer.Write([]byte("unauthorized"))
				}
			}))
			defer server.Close()

			const timeout = 5 * time.Second
			client := New(Settings{
				Client:  &http.Client{Timeout: timeout},
				BaseURL: server.URL,
				APIKey:  "api-secret",
			})

			err := client.UpdateUserData(context.Background(), "user-1", "item-9", testCase.played, testCase.position)
			if testCase.errContains != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, testCase.errContains)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, `MediaBrowser Token="api-secret"`, receivedAuth)
			assert.Equal(t, "/UserItems/item-9/UserData", receivedPath)
			assert.Equal(t, "user-1", receivedUserID)
			assert.Equal(t, testCase.played, receivedPayload.Played)
			assert.Equal(t, testCase.position, receivedPayload.PlaybackPositionTicks)
		})
	}
}
