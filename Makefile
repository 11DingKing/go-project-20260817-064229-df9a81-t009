.PHONY: build fmt vet test tidy clean docker docker-amd64 docker-arm64

BINARY := autoshift
GO     := go

build:
	$(GO) build -trimpath -ldflags="-s -w" -o $(BINARY) .

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

tidy:
	$(GO) mod tidy

test:
	$(GO) test -timeout=120s -count=1 ./...

clean:
	rm -f $(BINARY)

# Local image for the host architecture.
docker:
	docker build -t autoshift:dev .

# Cross-arch images via buildx (requires docker buildx).
docker-amd64:
	docker buildx build --platform linux/amd64 --load -t autoshift:amd64 .

docker-arm64:
	docker buildx build --platform linux/arm64 --load -t autoshift:arm64 .
