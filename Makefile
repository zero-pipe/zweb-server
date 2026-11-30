.PHONY: build vet test verify-local run frontend-install frontend-dev frontend-build

GOPROXY ?= https://goproxy.cn

build:
	GOTOOLCHAIN=local GOPROXY=$(GOPROXY) go build ./...

vet:
	GOTOOLCHAIN=local go vet ./...

test:
	GOTOOLCHAIN=local go test ./...

verify-local:
	GOTOOLCHAIN=local GOPROXY=$(GOPROXY) go build ./...
	GOTOOLCHAIN=local go vet ./...
	GOTOOLCHAIN=local go test ./...

run:
	GOTOOLCHAIN=local go run ./cmd/server -config configs/config.yaml

frontend-install:
	cd frontend && npm install --registry=https://registry.npmmirror.com

frontend-dev:
	cd frontend && npm run dev

frontend-build:
	cd frontend && npm run build
