VERSION := 1.0.2
BUILD_DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
BUILD_USER := $(shell whoami)

build:
	go build -o get-api-errors \
		-ldflags "-X main.version=$(VERSION) \
		          -X main.buildDate=$(BUILD_DATE) \
		          -X main.buildUser=$(BUILD_USER)" \
		get-api-errors.go

test:
  ./get-api-errors -output ./err.txt