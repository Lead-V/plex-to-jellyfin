# Plex to Jellyfin

CLI and web UI tool to migrate Plex watch states (watched, unwatched, partially watched) to Jellyfin (12+) for a target Plex and Jellyfin user. Vibe Updated.

This fork updates the Jellyfin client for Jellyfin 12+ API/auth changes, fixes an unmatched-item bug in the migrator, and adds built-in support for migrating Plex Home (managed) and shared server users directly from an admin token.

![Last release](https://img.shields.io/github/release/Lead-V/plex-to-jellyfin?label=Last%20release)
![GitHub last release date](https://img.shields.io/github/release-date/Lead-V/plex-to-jellyfin?label=Last%20release%20date)
[![GitHub last commit](https://img.shields.io/github/last-commit/Lead-V/plex-to-jellyfin.svg)](https://github.com/Lead-V/plex-to-jellyfin/commits/main)
[![Build status](https://github.com/Lead-V/plex-to-jellyfin/actions/workflows/ci.yml/badge.svg)](https://github.com/Lead-V/plex-to-jellyfin/actions/workflows/ci.yml)

## Features

- CLI operation allows to migrate from Plex to Jellyfin
- Web UI operation allows to migrate from Plex to Jellyfin AND for users to fetch their Plex token using their username and password, optionally OTP, and send it to the admin (aka *you*) running the migration
- Built-in support for listing and migrating Plex Home (managed) and shared server users directly from an admin token (`plex-users`, `--plex-user`, `--plex-user-pin`)
- Migration migrates:
  - watch states from Plex to Jellyfin: watched, unwatched and partially watched (playback position)
- Media are matched using this order:
    1. External provider ID (IMDb/TMDb/TVDb) match
    1. File path match - *useful when running Plex and Jellyfin using the same media directories*
    1. Title approximate match ([code](./internal/migrate/migrator.go#L288)) - *less reliable but it is a nice backup solution*
- Supports dry-run mode for safe verification before writing
- Pre-built standalone binaries built for Linux, macOS and Windows

## Usage

You can run the program as a standalone binary or build the included `Dockerfile`:

- Standalone binary
    1. Download the binary matching your platform from [the releases page](https://github.com/Lead-V/plex-to-jellyfin/releases).
    1. On Linux and macOS, make the binary executable with `chmod +x plex-to-jellyfin`
    1. Run the binary:

        ```sh
        # Web UI - migration or Plex token retrieval
        ./plex-to-jellyfin
        # List Plex Home (managed) and shared users visible to an admin token
        ./plex-to-jellyfin plex-users --plex-url=x --plex-token=x
        # CLI migration (optional --plex-user / --plex-user-pin for managed or shared users)
        ./plex-to-jellyfin migrate --plex-url=x --plex-token=x --jellyfin-url=x --jellyfin-user=x --jellyfin-api-key=x
        ```

- Docker container (build from source)

    ```sh
    docker build -t plex-to-jellyfin .
    # Web UI - migration or Plex token retrieval
    docker run --rm -p 8080:8080/tcp plex-to-jellyfin
    # CLI migration
    docker run --rm -e PLEX_URL=x -e PLEX_TOKEN=x -e JELLYFIN_URL=x -e JELLYFIN_USER=x -e JELLYFIN_API_KEY=x plex-to-jellyfin migrate
    ```

### Options

| Flag | Environment variable | Default | Description |
| --- | --- | --- | --- |
| `--plex-url` | `PLEX_URL` | | Plex server base URL (example: `http://plex:32400`) |
| `--plex-token` | `PLEX_TOKEN` | | Plex user API token (or admin token when using `--plex-user`) |
| `--plex-user` | `PLEX_USER` | | Optional Plex Home (managed) or shared username/title to migrate using an admin `PLEX_TOKEN` |
| `--plex-user-pin` | `PLEX_USER_PIN` | | Optional PIN for a PIN-protected Plex Home user |
| `--plex-libraries` | `PLEX_LIBRARIES` | | Comma-separated Plex library names to include; empty means all movie/show libraries |
| `--plex-send-token-to` | `PLEX_SEND_TOKEN_TO` | | Optional text to display on the web ui to send the user Plex token to |
| `--jellyfin-url` | `JELLYFIN_URL` | | Jellyfin server base URL (example: `http://jellyfin:8096`) |
| `--jellyfin-user` | `JELLYFIN_USER` | | Jellyfin username to update watch data for |
| `--jellyfin-api-key` | `JELLYFIN_API_KEY` | | Jellyfin API key |
| `--dry-run` | `DRY_RUN` | `false` | Print migration actions without writing to Jellyfin |
| `--webui-listening-address` | `WEBUI_LISTENING_ADDRESS` | `:8080` | Web UI listening address |
| `--log-level` | `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. `debug` logs all matches. |

## Getting tokens

### Plex token

Run the program without a subcommand to start the web UI, then click on "Obtain Plex token" and follow the instructions.

### Jellyfin API key

1. Sign in to Jellyfin with an admin account.
1. Open Dashboard.
1. Go to API Keys.
1. Create a new API key.
1. Copy the generated key and use it as `JELLYFIN_API_KEY`.
