# Building Zorveus

This guide is for developing the CLI and building executables from source. For installation from a prebuilt binary and everyday usage, see the [CLI README](README.md).

## Requirements

- Go 1.26 or newer.
- A checkout of this repository.
- An available OS credential store for login and live provisioning: Keychain on macOS, Secret Service on Linux, or Credential Manager on Windows.

Run the following commands from the repository root.

## Build and run

```sh
go build -o bin/zorveus ./cmd/zorveus
./bin/zorveus --help
./bin/zorveus --version
```

Local builds report `zorveus dev`. Release packaging embeds its version tag in each executable.

To use the README's `zorveus` commands with your local build, add its directory to your current shell's `PATH`:

```sh
export PATH="$PWD/bin:$PATH"
zorveus --help
```

On Windows, build `bin/zorveus.exe` and add the `bin` directory to your PowerShell session's `Path`.

## Connect to a local backend

Start the management API on port 8000 and dashboard on port 3000, then run:

```sh
./bin/zorveus login --local
./bin/zorveus whoami
./bin/zorveus apps list
```

`--local` selects `http://localhost:8000` and `http://localhost:3000`. Commands then use the saved login's API origin. Login requests all CLI management permissions by default. Use `--scope` to request a smaller set, as shown in the [README](README.md#sign-in).

To override either origin, use `--api-url` or `login --dashboard-url`. Custom HTTP origins must be loopback addresses and require `--allow-insecure-loopback`. Use consistent browser hostnames for the dashboard and API.

The CLI reads provider secrets from environment variables and does not load `.env` files automatically.

## Run checks

```sh
go test -race ./...
go vet ./...
python3 scripts/test_installer.py
```

Unit tests use injected credential stores and local HTTP servers. They do not need a running Zorveus backend or modify your real OS credential store. Live verification uses real backend resources and credentials and requires separate setup.

Durable-state tests sign S3 requests against an in-memory HTTP transport and exercise conditional writes, stale lock owners, retained locks after lost responses, fresh-runner ID restoration, provider fingerprints, and interrupted apply recovery. They do not read real AWS credentials or write to a live bucket.

MCP tests exercise SDK client/server sessions and the CLI's stdio transport. They verify discovery, account inspection, manifest creation and copying, import, service-key revocation, saved-plan apply, retry behavior, and exclusion of credentials from responses and logs. The adapter is in `internal/mcpserver`; terminal registration is in `internal/cli/mcp.go`.

Installer tests require Python 3. They simulate platform detection and downloads in temporary directories without accessing the network or your installed CLI. Coverage includes supported platforms, pinned versions, checksum rejection, failed updates, cleanup, and shell completion setup. Completion tests use an executable fixture and temporary home directories. They check startup-file preservation, repeat installs, custom configuration paths, opt-out, and shell registration without changing your real shell configuration.

Windows installer tests require Windows PowerShell 5.1 or PowerShell 7. Run `powershell -NoProfile -File scripts/test_windows_installer.ps1` or `pwsh -NoProfile -File scripts/test_windows_installer.ps1`. They use temporary directories and simulated downloads, preserve the real PATH, and never execute the binary fixture. Tests cover HTTPS redirects, processor detection, pinned versions, invalid versions and checksums, failed downloads, repeat installation, and cleanup. On Windows they also verify safe failure when the existing executable is locked. The release workflow runs these tests under both PowerShell versions on Windows.

The `internal/selfupdate` tests simulate HTTPS release responses and replace temporary executables. One test launches a temporary copy of the test binary and updates that running copy. These tests never update your installed CLI or download a release. The release workflow runs them on macOS, Linux, and Windows before publishing.

On Windows, the updater moves the running executable to a `.zorveus-update-old` backup before installing its replacement. If Windows keeps that image locked, the backup remains until a later update removes it. Failed replacement attempts restore the original executable; a failed restore reports the backup path.

## Build platform binaries

```sh
sh scripts/check-release-builds.sh
```

The script builds with `CGO_ENABLED=0` and writes these executables to `dist/`:

| System | amd64 | arm64 |
| --- | --- | --- |
| macOS | `zorveus-darwin-amd64` | `zorveus-darwin-arm64` |
| Linux | `zorveus-linux-amd64` | `zorveus-linux-arm64` |
| Windows | `zorveus-windows-amd64.exe` | `zorveus-windows-arm64.exe` |

Recipients do not need Go installed. Cross-compilation checks that each binary builds; browser login, TLS trust, and credential-store behavior still require runtime verification on each platform.

This script creates local binaries. It does not publish releases or configure a download service.

## Publish release files

Prepare a website bundle for a release version:

```sh
sh scripts/package-release.sh v0.1.0
```

Replace `v0.1.0` with the version being released. The command cross-compiles all six binaries, generates `SHA256SUMS`, and copies both installers into `dist/release-v0.1.0/`. It refuses to overwrite an existing bundle.

For automated releases, the [GitHub Actions workflow](.github/workflows/release.yaml) runs on version-tag pushes, uploads the bundle as a workflow artifact, and publishes its files as GitHub Release assets.

The [release guide](docs/releasing.md) describes tag publication and the frontend's download redirects that connect `zorveus.com` to those assets. The redirects are configured in the website's `next.config.ts`; deploy that website to activate them. Namecheap DNS does not need a change for these paths.

You can also host the local bundle directly by preserving its `install.sh`, `install.ps1`, `cli/latest`, and `cli/<version>/...` paths. Publish versioned binaries and checksums first, then both installers, then `cli/latest`. Keep old versions available for pinned installs.

The shell installer supports macOS and Linux on x86-64 and ARM64. Linux binaries use `CGO_ENABLED=0` and do not require a glibc-specific build. Linux login still needs Secret Service through D-Bus, and downloads need a trusted CA certificate store. Cross-builds and simulated installer tests do not establish runtime compatibility with every Linux distribution.

After publishing, verify downloads and install on each supported platform. macOS signing and notarization, Windows signing, and platform credential-store verification remain separate release work.

## Configuration reference

- [Manifest fields and update rules](docs/manifest-v1.md)
- [Manifest JSON Schema](internal/manifest/schema/v1.json)
- [Backend API contract](docs/backend-follow-up.md)
