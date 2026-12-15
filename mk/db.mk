DATABASE_COMPOSE_OPTIONS=CONTENT_DATABASE_USER=$(DATABASE_USER) \
	CONTENT_DATABASE_PASSWORD=$(DATABASE_PASSWORD) \
	CONTENT_DATABASE_NAME=$(DATABASE_NAME) \
	CONTENT_DATABASE_PORT=$(DATABASE_EXTERNAL_PORT)

.PHONY: .db-health-wait
.db-health-wait:
	@i=0; until $(COMPOSE_COMMAND) exec -T postgres pg_isready -U "$(DATABASE_USER)" -d "$(DATABASE_NAME)"; do \
		i=$$((i+1)); \
		if [ $$i -gt 60 ]; then echo "postgres did not become ready"; exit 1; fi; \
		printf "."; sleep 1; \
	done

.PHONY: db-migrate-up
db-migrate-up: $(GO_OUTPUT)/dbmigrate ## Run dbmigrate up
	$(DATABASE_ENV) $(GO_OUTPUT)/dbmigrate up

.PHONY: db-cli-connect
db-cli-connect: ## Open a postgres cli in the container
	$(COMPOSE_COMMAND) exec postgres psql "sslmode=disable dbname=$(DATABASE_NAME) user=$(DATABASE_USER) host=$(DATABASE_HOST) port=$(DATABASE_INTERNAL_PORT) password=$(DATABASE_PASSWORD)"

.PHONY: db-shell
db-shell: ## Open a shell in the postgres container
	$(COMPOSE_COMMAND) exec postgres bash
