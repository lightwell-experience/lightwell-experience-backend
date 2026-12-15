SQLC ?= go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1

.PHONY: sqlc-generate
sqlc-generate: ## Generate the sqlc store
	cd "$(PROJECT_DIR)/pkg/db" && GOTOOLCHAIN=auto $(SQLC) generate
