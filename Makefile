.DEFAULT_GOAL := test

.PHONY: test vet build
test: ## Chạy unit test
	go test -race ./...

vet: ## go vet
	go vet ./...

build: ## Build toàn bộ package
	go build ./...

include .agents/skills/arch-from-graph/assets/ai-tooling.mk
