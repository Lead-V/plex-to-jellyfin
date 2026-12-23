package migrate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/qdm12/plex-to-jellyfin/internal/jellyfin"
	"github.com/qdm12/plex-to-jellyfin/internal/plex"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type noopLogger struct{}

func (noopLogger) Debugf(string, ...any) {}
func (noopLogger) Info(string)           {}
func (noopLogger) Infof(string, ...any)  {}
func (noopLogger) Warnf(string, ...any)  {}
func (noopLogger) Errorf(string, ...any) {}

func Test_New(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		libraries []string
		expected  []string
	}{
		"empty_input": {
			libraries: nil,
			expected:  []string{},
		},
		"case_normalized": {
			libraries: []string{"Movies ", "TV Shows"},
			expected:  []string{"movies", "tv shows"},
		},
		"deduplicates_and_sorts": {
			libraries: []string{"Z", "a", "A", "z", " a "},
			expected:  []string{"a", "z"},
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			migrator := New(nil, nil, nil, "jellyfin-user", testCase.libraries, false)

			assert.Equal(t, testCase.expected, migrator.libraries)
		})
	}
}

func Test_Migrator_Run_SkipsUnmatchedAndUpdatesMatched(t *testing.T) {
	t.Parallel()

	plexServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/xml")
		switch request.URL.Path {
		case "/library/sections":
			_, _ = writer.Write([]byte(`<MediaContainer><Directory key="1" type="movie" title="Movies"/></MediaContainer>`))
		case "/library/sections/1/all":
			_, _ = writer.Write([]byte(`<MediaContainer>` +
				`<Video type="movie" title="Interstellar" viewCount="1">` +
				`<Guid id="imdb://tt0816692"/><Media><Part file="/movies/Interstellar.mkv"/></Media></Video>` +
				`<Video type="movie" title="Missing Movie" viewCount="1">` +
				`<Guid id="imdb://tt9999999"/><Media><Part file="/movies/Missing.mkv"/></Media></Video>` +
				`</MediaContainer>`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer plexServer.Close()

	var updatedItemIDs []string
	jellyfinServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case request.Method == http.MethodGet && request.URL.Path == "/Users":
			_, _ = writer.Write([]byte(`[{"Id":"jf-user-1","Name":"Lead"}]`))
		case request.Method == http.MethodGet && request.URL.Path == "/Items":
			_, _ = writer.Write([]byte(`{"Items":[{"Id":"jf-item-1","Type":"Movie","Name":"Interstellar","ProviderIds":{"Imdb":"tt0816692"}}],"TotalRecordCount":1}`))
		case request.Method == http.MethodPost && request.URL.Path == "/UserItems/jf-item-1/UserData":
			var body map[string]any
			_ = json.NewDecoder(request.Body).Decode(&body)
			assert.Equal(t, true, body["Played"])
			updatedItemIDs = append(updatedItemIDs, "jf-item-1")
			writer.WriteHeader(http.StatusOK)
		default:
			http.Error(writer, "unexpected request: "+request.Method+" "+request.URL.Path, http.StatusNotFound)
		}
	}))
	defer jellyfinServer.Close()

	const timeout = 5 * time.Second
	httpClient := &http.Client{Timeout: timeout}
	plexClient := plex.New(plex.Settings{
		Client:  httpClient,
		BaseURL: plexServer.URL,
		Token:   "plex-token",
	})
	jellyfinClient := jellyfin.New(jellyfin.Settings{
		Client:  httpClient,
		BaseURL: jellyfinServer.URL,
		APIKey:  "jf-key",
	})

	migrator := New(plexClient, jellyfinClient, noopLogger{}, "Lead", []string{"Movies"}, false)
	err := migrator.Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"jf-item-1"}, updatedItemIDs)
}
