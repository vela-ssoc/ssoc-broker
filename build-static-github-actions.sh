
#!/usr/bin/env bash

set -Eeuo pipefail

BASE_NAME="ssoc-broker"

# ============================================================
# 1. Verify build environment
# ============================================================

GOOS=$(go env GOOS)
GOARCH=$(go env GOARCH)
GOAMD64=$(go env GOAMD64)
CGO_ENABLED=$(go env CGO_ENABLED)

if [[ "$GOOS" != "linux" ]]; then
    echo "ERROR: Expected GOOS=linux, got $GOOS" >&2
    exit 1
fi

if [[ "$GOARCH" != "amd64" ]]; then
    echo "ERROR: Expected GOARCH=amd64, got $GOARCH" >&2
    exit 1
fi

if [[ "$GOAMD64" != "v1" ]]; then
    echo "ERROR: Expected GOAMD64=v1, got $GOAMD64" >&2
    exit 1
fi

if [[ "$CGO_ENABLED" != "1" ]]; then
    echo "ERROR: Expected CGO_ENABLED=1, got $CGO_ENABLED" >&2
    exit 1
fi

if [[ "${CC:-}" != "musl-gcc" ]]; then
    echo "ERROR: Expected CC=musl-gcc, got ${CC:-unset}" >&2
    exit 1
fi

command -v musl-gcc >/dev/null

# ============================================================
# 2. Version information
# ============================================================

TIME_VERSION=$(
    TZ=UTC git log -1 --format="%cd" --date=format-local:"%y.%m.%d" |
    awk -F. '{printf "%d.%d.%d\n", $1, $2, $3}'
)

VERSION="v${TIME_VERSION}"
SHORT_SHA=$(git rev-parse --short HEAD)

BINARY_NAME="${BASE_NAME}_${GOOS}-${GOARCH}-musl_${VERSION}+${SHORT_SHA}$(go env GOEXE)"

CURRENT_TIME=$(date -u --rfc-email)

# ============================================================
# 3. Build
# ============================================================

echo "========== Build Information =========="
echo "Version:       ${VERSION}"
echo "Commit:        ${SHORT_SHA}"
echo "GOOS:          ${GOOS}"
echo "GOARCH:        ${GOARCH}"
echo "GOAMD64:       ${GOAMD64}"
echo "CGO_ENABLED:   ${CGO_ENABLED}"
echo "CC:            ${CC}"
echo "Binary:        ${BINARY_NAME}"
echo "Build Time:    ${CURRENT_TIME}"
echo "======================================="

LD_FLAGS="-s -w -linkmode=external -extld=musl-gcc -extldflags=-static"

go build \
    -o "${BINARY_NAME}" \
    -tags=osusergo,netgo \
    -trimpath \
    -ldflags "${LD_FLAGS}" \
    ./main

# ============================================================
# 4. Verify binary
# ============================================================

if [[ ! -s "${BINARY_NAME}" ]]; then
    echo "ERROR: Build output is missing or empty" >&2
    exit 1
fi

# ============================================================
# 5. Calculate checksums
# ============================================================

BINARY_MD5=$(md5sum "${BINARY_NAME}" | awk '{print $1}')
BINARY_SHA1=$(sha1sum "${BINARY_NAME}" | awk '{print $1}')
BINARY_SHA256=$(sha256sum "${BINARY_NAME}" | awk '{print $1}')

# ============================================================
# 6. Generate VERSION
# ============================================================

cat > VERSION <<EOF
VERSION: ${VERSION}+${SHORT_SHA}
BINARY_FILE_NAME: ${BINARY_NAME}
BINARY_FILE_MD5: ${BINARY_MD5}
BINARY_FILE_SHA1: ${BINARY_SHA1}
BINARY_FILE_SHA256: ${BINARY_SHA256}
GO_VERSION: $(go version)
BUILD_TIME: ${CURRENT_TIME}
EOF

# ============================================================
# 7. Finish
# ============================================================

echo
echo "========== Build Successful =========="
echo "Binary: ${BINARY_NAME}"
echo "SHA256: ${BINARY_SHA256}"
echo "======================================"
