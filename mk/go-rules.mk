GO_OUTPUT ?= $(PROJECT_DIR)/release
ifeq (,$(shell ls -1d vendor 2>/dev/null))
MOD_VENDOR :=
else
MOD_VENDOR ?= -mod vendor
endif

.PHONY: build
build: $(patsubst cmd/%,$(GO_OUTPUT)/%,$(wildcard cmd/*)) ## Build binaries

$(GO_OUTPUT)/%: cmd/%/main.go
	@[ -e "$(GO_OUTPUT)" ] || mkdir -p "$(GO_OUTPUT)"
	go build $(MOD_VENDOR) -o "$@" ./cmd/$*

.PHONY: clean
clean: ## Clean binaries
	@[ ! -e "$(GO_OUTPUT)" ] || for item in cmd/*; do rm -vf "$(GO_OUTPUT)/$${item##cmd/}"; done

.PHONY: run
run: $(GO_OUTPUT)/lightwell-experience ## Run the API and the local RBAC mock
	"$(GO_OUTPUT)/lightwell-experience" api mock_rbac

.PHONY: tidy
tidy:
	go mod tidy

.PHONY: get-deps
get-deps: ## Download golang dependencies
	go get -d ./...

.PHONY: test
test: test-unit

.PHONY: test-unit
test-unit: ## Run unit tests
	CONFIG_PATH="$(PROJECT_DIR)/configs/" go test $(MOD_VENDOR) ./pkg/...

DB_CONNECT_INFO := dbname=$(DATABASE_NAME) sslmode=disable user=$(DATABASE_USER) host=$(DATABASE_HOST) password=$(DATABASE_PASSWORD)
.PHONY: test-db-migrations
test-db-migrations: $(GO_OUTPUT)/dbmigrate ## Drop the local schema and run migrations up, down, and up
	$(COMPOSE_COMMAND) exec -T postgres psql -c 'DROP SCHEMA public CASCADE;' "$(DB_CONNECT_INFO) port=$(DATABASE_INTERNAL_PORT)" || \
		psql -c 'DROP SCHEMA public CASCADE;' "$(DB_CONNECT_INFO) port=$(DATABASE_EXTERNAL_PORT)"
	$(COMPOSE_COMMAND) exec -T postgres psql -c 'CREATE SCHEMA public;' "$(DB_CONNECT_INFO) port=$(DATABASE_INTERNAL_PORT)" || \
		psql -c 'CREATE SCHEMA public;' "$(DB_CONNECT_INFO) port=$(DATABASE_EXTERNAL_PORT)"
	$(DATABASE_ENV) $(GO_OUTPUT)/dbmigrate up
	$(DATABASE_ENV) $(GO_OUTPUT)/dbmigrate down
	$(DATABASE_ENV) $(GO_OUTPUT)/dbmigrate up

$(patsubst cmd/%,$(GO_OUTPUT)/%,$(wildcard cmd/*)): $(shell find $(PROJECT_DIR)/cmd $(PROJECT_DIR)/pkg -type f -name '*.go')
