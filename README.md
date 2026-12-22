# MyCasa-Gateway

This is the MyCasa fork of IceWhale's [CasaOS-Gateway](https://github.com/IceWhaleTech/CasaOS-Gateway). [MyCasa](https://github.com/craigmoyle/MyCasa) is a maintained fork of CasaOS, which is end-of-life upstream. It is not affiliated with or endorsed by IceWhale.

The gateway is a dynamic HTTP API gateway. Other CasaOS services register route paths with it through a small management API, and a request that arrives at the gateway port is forwarded to the service registered for that path. The UI and every other client reach the services through it.

> A service behind the gateway should bind to localhost only (`127.0.0.1` or `::1`), so it has no external network access.

## Version

v0.4.18, based on upstream tag `v0.4.9-alpha4` (reports version 0.4.8 upstream; this build reports 0.4.18). Release: [v0.4.18](https://github.com/craigmoyle/MyCasa-Gateway/releases/tag/v0.4.18); asset `linux-amd64-casaos-gateway-v0.4.18.tar.gz` (with a `.sha256` file next to it).

## What MyCasa changed

- Dependencies raised and built with Go 1.26.12 (Echo 4.12 to 4.16.6, new `echo-jwt/v4`, x/net, x/crypto and others; `go` directive 1.26.0). No advisory counts are recorded for this component.
- Echo 4.16 no longer reads `X-Forwarded-For` in `RealIP()` unless an extractor is set. The management router now sets `e.IPExtractor` (only loopback peers are trusted), with tests for the loopback exemption and the gateway to management chain.
- Reproducible linux amd64 tarball (`release/build.sh`), tag-triggered release workflow, Dependabot, actions on Node 24.
- Nothing else in the code differs from the upstream tag (`git log v0.4.9-alpha4..main`).

## Configuration and use (unchanged from upstream)

On start the gateway looks for `gateway.ini` in this order: `./gateway.ini`, `./conf/gateway.ini`, `$HOME/.casaos/gateway.ini`,
`/etc/casaos/gateway.ini`. See [gateway.ini.sample](build/sysroot/etc/casaos/gateway.ini.sample) for the defaults.

Once running, the gateway and management addresses are in files under `RuntimePath`:

```bash
$ cat /var/run/casaos/gateway.url
[::]:8080 # port is specified in configuration

$ cat /var/run/casaos/management.url
[::]:34703 # port is randomly assigned
```

To expose an API running at `http://localhost:12345/ping` through the gateway, register it with the management API:

```bash
curl 'localhost:34703/v1/gateway/routes' --data-raw '{"path": "/ping", "target": "http://localhost:12345"}'
curl localhost:8080/ping
```

## Build

`release/build.sh` builds `dist/linux-amd64-casaos-gateway-<version>.tar.gz` and its `.sha256`. It needs Go 1.26.12 and network access (`go generate`, modules). Reproducible run in Docker:

```bash
docker run --rm --platform linux/amd64 -e GOTOOLCHAIN=go1.26.12 -e GOFLAGS=-buildvcs=false \
  -e COMMIT="$(git rev-parse HEAD)" -e SOURCE_DATE_EPOCH="$(git log -1 --format=%ct)" \
  -v "$PWD":/src -w /src golang:1 release/build.sh
```

The header of the script lists the options.

## Release

Push a tag `v*` that matches `release/VERSION`. The workflow `.github/workflows/release-craig.yml` builds the tarball and uploads it, with its `.sha256`, to the GitHub release for that tag. Upstream's workflows are disabled (`*.disabled`).

## Install and update

This component is installed as part of the MyCasa release set, not on its own. On an existing CasaOS install:

```bash
curl -fsSLo update.sh https://raw.githubusercontent.com/craigmoyle/MyCasa/main/update.sh
sudo bash update.sh --check
sudo bash update.sh
```

See the [MyCasa README](https://github.com/craigmoyle/MyCasa#readme) for scope, what is tested, rollback, and the other components.
Binaries, services, config paths (`/etc/casaos`, `/var/lib/casaos`), Go module paths and release asset names keep the CasaOS names on purpose, so existing installs and updates keep working.

## Credits and licence

CasaOS was created by IceWhale Technology and its contributors. MyCasa keeps upstream's history and licence: Apache License 2.0, in [LICENSE](LICENSE). Not endorsed by IceWhale. Upstream: <https://github.com/IceWhaleTech/CasaOS-Gateway>.
<!-- ci smoke test, do not merge -->
