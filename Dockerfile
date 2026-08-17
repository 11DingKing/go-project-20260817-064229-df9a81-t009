# syntax=docker/dockerfile:1
# Multi-stage build for the autoshift CLI.
# Builder uses the Go 1.26 toolchain (pinned, not "latest"); the runtime stage
# keeps only the static executable.

FROM --platform=$BUILDPLATFORM golang:1.26 AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/autoshift .

# Minimal runtime: scratch carries no shell, libc or package manager, only the
# compiled binary and a writable working directory for mounted data.
FROM scratch
WORKDIR /work
COPY --from=builder /out/autoshift /autoshift
ENTRYPOINT ["/autoshift"]
