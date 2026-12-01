.PHONY: build vet test verify-local run frontend-install frontend-dev frontend-build api api-check

GOPROXY ?= https://goproxy.cn

build:
	GOTOOLCHAIN=local GOPROXY=$(GOPROXY) go build ./...

vet:
	GOTOOLCHAIN=local go vet ./...

test:
	GOTOOLCHAIN=local go test ./...

verify-local: api-check
	GOTOOLCHAIN=local GOPROXY=$(GOPROXY) go build ./...
	GOTOOLCHAIN=local go vet ./...
	GOTOOLCHAIN=local go test ./...

# 契约：以 api/openapi.json 为 SSOT 生成两端类型与路径常量。
api:
	node api/gen/gen.mjs

# 校验生成物是否与契约一致（漂移即失败）。
api-check:
	node api/gen/gen.mjs --check

run:
	GOTOOLCHAIN=local go run ./cmd/server -config configs/config.yaml

frontend-install:
	cd frontend && npm install --registry=https://registry.npmmirror.com

frontend-dev:
	cd frontend && npm run dev

frontend-build:
	cd frontend && npm run build
