#!/usr/bin/env bash
# Build a versioned viya-cli archive and SHA-256 checksum.
#
# Modes:
#   workspace (default) - build from this checkout, using the CLI module's local
#                         replace. This is the developer and CI smoke-test path.
#   module              - build without the local replace, resolving
#                         github.com/dingdayu/go-viya@SDK_VERSION from the Go
#                         module proxy. Use this only after that SDK version is
#                         published; it proves the artifact has no checkout or
#                         replace dependency.
#
# Usage:
#   VERSION=v0.10.0 ./scripts/package-cli.sh
#   MODE=module SDK_VERSION=v0.10.0 VERSION=v0.10.0 ./scripts/package-cli.sh
#
# The script never publishes anywhere. Outputs go to examples/viya-cli/dist.
set -euo pipefail

cli_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
repo_root="$(cd "${cli_dir}/../.." && pwd)"
mode="${MODE:-workspace}"
version="${VERSION:-$(git -C "${repo_root}" describe --tags --always --dirty 2>/dev/null || echo dev)}"
commit="${COMMIT:-$(git -C "${repo_root}" rev-parse --short HEAD 2>/dev/null || echo unknown)}"
build_date="${BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
goos="${GOOS:-$(go env GOOS)}"
goarch="${GOARCH:-$(go env GOARCH)}"
dist="${DIST_DIR:-${cli_dir}/dist}"

if [[ "${mode}" == "module" ]]; then
  sdk_version="${SDK_VERSION:?SDK_VERSION is required in module mode}"
  work="$(mktemp -d)"
  trap 'rm -rf "${work}"' EXIT
  cp -R "${cli_dir}/." "${work}/cli"
  rm -rf "${work}/cli/dist"
  (
    cd "${work}/cli"
    go mod edit -dropreplace=github.com/dingdayu/go-viya
    go mod edit -require="github.com/dingdayu/go-viya@${sdk_version}"
    go mod tidy
    go build -trimpath -buildvcs=false \
      -ldflags "-s -w -X main.version=${version} -X main.commit=${commit} -X main.buildDate=${build_date}" \
      -o "${dist}/viya-cli_${version}_${goos}_${goarch}/viya-cli" .
  )
else
  mkdir -p "${dist}/viya-cli_${version}_${goos}_${goarch}"
  (
    cd "${cli_dir}"
    go build -trimpath -buildvcs=false \
      -ldflags "-s -w -X main.version=${version} -X main.commit=${commit} -X main.buildDate=${build_date}" \
      -o "${dist}/viya-cli_${version}_${goos}_${goarch}/viya-cli" .
  )
fi

asset_dir="${dist}/viya-cli_${version}_${goos}_${goarch}"
cp "${repo_root}/LICENSE" "${asset_dir}/LICENSE"
cp "${repo_root}/README.md" "${asset_dir}/README.md"
archive="${dist}/viya-cli_${version}_${goos}_${goarch}.tar.gz"
tar -C "${asset_dir}" -czf "${archive}" viya-cli LICENSE README.md
(
  cd "${dist}"
  sha256sum "$(basename "${archive}")" > "$(basename "${archive}").sha256"
)

# Smoke-test the actual artifact, not go run.
"${asset_dir}/viya-cli" --version
"${asset_dir}/viya-cli" version -o json >/dev/null
echo "archive: ${archive}"
echo "checksum: ${archive}.sha256"
