#!/usr/bin/env bash

set -e

BASE_NAME="ssoc-broker"

# 构建变体（由环境变量 VARIANT 指定，默认 musl 以保持脚本原有行为）：
#   static —— 纯 Go 静态二进制，CGO 关闭，不依赖任何 libc（glibc / musl / scratch 均可运行）
#   musl   —— CGO 开启，由 musl-gcc 静态链接，不依赖目标机 glibc
VARIANT="${VARIANT:-musl}"
case "${VARIANT}" in
    static)
        ;;
    musl)
        export CC="${CC:-musl-gcc}"
        GO_LDFLAGS="${GO_LDFLAGS} -linkmode=external -extld=musl-gcc -extldflags=-static"
        ;;
    *)
        echo "未知的构建变体：${VARIANT}（可选：static、musl）" >&2
        exit 1
        ;;
esac

TIME_VERSION=$(TZ=UTC git log -1 --format="%cd" --date=format-local:"%y.%m.%d" | awk -F. '{printf "%d.%d.%d\n", $1, $2, $3}')
VERSION="v${TIME_VERSION}"
SHORT_SHA=$(git rev-parse --short HEAD)

BINARY_NAME="${BASE_NAME}_$(go env GOOS)-$(go env GOARCH)-${VARIANT}_${VERSION}+${SHORT_SHA}$(go env GOEXE)"
CURRENT_TIME=$(date -u --rfc-email)

GO_LDFLAGS="-s -w"

go build -o "${BINARY_NAME}" \
    -tags=osusergo,netgo \
    -trimpath \
    -ldflags "${GO_LDFLAGS}" \
    ./main

BINARY_MD5=$(md5sum "${BINARY_NAME}" | awk '{print $1}')
BINARY_SHA1=$(sha1sum "${BINARY_NAME}" | awk '{print $1}')
BINARY_SHA256=$(sha256sum "${BINARY_NAME}" | awk '{print $1}')

cat > VERSION <<EOF
VERSION: ${VERSION}+${SHORT_SHA}
BUILD_VARIANT: ${VARIANT}
BINARY_FILE_NAME: ${BINARY_NAME}
BINARY_FILE_MD5: ${BINARY_MD5}
BINARY_FILE_SHA1: ${BINARY_SHA1}
BINARY_FILE_SHA256: ${BINARY_SHA256}
GO_VERSION: $(go version)
BUILD_TIME: ${CURRENT_TIME}
EOF

echo "编译成功：${BINARY_NAME}"
