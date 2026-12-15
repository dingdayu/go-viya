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
#   candidate           - build against a candidate SDK directory with a Go
#                         workspace. This proves the CLI has no checkout-local
#                         replace while the SDK version is still unpublished.
#                         Requires SDK_DIR.
#
# Usage:
#   VERSION=v1.0.0 ./scripts/package-cli.sh
#   MODE=module SDK_VERSION=v1.1.0 VERSION=v1.0.0 ./scripts/package-cli.sh
#   MODE=candidate SDK_DIR=../.. VERSION=v1.0.0-candidate ./scripts/package-cli.sh
#
# The script never publishes anywhere. Outputs go to examples/viya-cli/dist.
set -euo pipefail

cli_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
repo_root="$(cd "${cli_dir}/../.." && pwd)"
mode="${MODE:-workspace}"
version="${VERSION:-$(git -C "${repo_root}" describe --tags --always --dirty 2>/dev/null || echo dev)}"
version="${version#viya-cli-}"
commit="${COMMIT:-$(git -C "${repo_root}" rev-parse --short HEAD 2>/dev/null || echo unknown)}"
build_date="${BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
goos="${GOOS:-$(go env GOOS)}"
goarch="${GOARCH:-$(go env GOARCH)}"
dist="${DIST_DIR:-${cli_dir}/dist}"
declared_sdk="$(awk '$1 == "github.com/dingdayu/go-viya" { print $2 }' "${cli_dir}/go.mod")"
mkdir -p "${dist}/viya-cli_${version}_${goos}_${goarch}"

case "${mode}" in
  module)
    sdk_version="${SDK_VERSION:?SDK_VERSION is required in module mode}"
    if [[ -n "${declared_sdk}" && "${declared_sdk}" != "${sdk_version}" ]]; then
      echo "SDK_VERSION=${sdk_version} does not match examples/viya-cli/go.mod require ${declared_sdk}" >&2
      exit 2
    fi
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
    ;;
  candidate)
    sdk_dir="${SDK_DIR:?SDK_DIR is required in candidate mode}"
    sdk_dir="$(cd "${sdk_dir}" && pwd)"
    work="$(mktemp -d)"
    trap 'rm -rf "${work}"' EXIT
    cp -R "${cli_dir}/." "${work}/cli"
    rm -rf "${work}/cli/dist"
    (
      cd "${work}/cli"
      go mod edit -dropreplace=github.com/dingdayu/go-viya
      if [[ -z "${declared_sdk}" ]]; then
        echo "examples/viya-cli/go.mod does not require github.com/dingdayu/go-viya" >&2
        exit 2
      fi
      go work init "${sdk_dir}" .
      go work edit -replace="github.com/dingdayu/go-viya@${declared_sdk}=${sdk_dir}"
      GOWORK="$(pwd)/go.work" go build -trimpath -buildvcs=false \
        -ldflags "-s -w -X main.version=${version} -X main.commit=${commit} -X main.buildDate=${build_date}" \
        -o "${dist}/viya-cli_${version}_${goos}_${goarch}/viya-cli" .
    )
    ;;
  workspace)
    (
      cd "${cli_dir}"
      go build -trimpath -buildvcs=false \
        -ldflags "-s -w -X main.version=${version} -X main.commit=${commit} -X main.buildDate=${build_date}" \
        -o "${dist}/viya-cli_${version}_${goos}_${goarch}/viya-cli" .
    )
    ;;
  *)
    echo "unsupported MODE=${mode}; use workspace, candidate, or module" >&2
    exit 2
    ;;
esac

asset_dir="${dist}/viya-cli_${version}_${goos}_${goarch}"
cp "${repo_root}/LICENSE" "${asset_dir}/LICENSE"
cp "${cli_dir}/README.md" "${asset_dir}/README.md"
cp "${cli_dir}/README.zh.md" "${asset_dir}/README.zh.md"
archive="${dist}/viya-cli_${version}_${goos}_${goarch}.tar.gz"
tar -C "${asset_dir}" -czf "${archive}" viya-cli LICENSE README.md README.zh.md
(
  cd "${dist}"
  sha256sum "$(basename "${archive}")" > "$(basename "${archive}").sha256"
)

# Smoke-test the actual artifact, not go run.
"${asset_dir}/viya-cli" --version
"${asset_dir}/viya-cli" version -o json >/dev/null
echo "archive: ${archive}"
echo "checksum: ${archive}.sha256"
echo "platform: ${goos}/${goarch}"
