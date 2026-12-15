COMPOSE_COMMAND=$(DATABASE_COMPOSE_OPTIONS) $(DOCKER_COMPOSE) --project-name=$(COMPOSE_PROJECT_NAME) -f $(COMPOSE_FILE)

.PHONY: compose-up
compose-up: $(GO_OUTPUT)/dbmigrate ## Start Postgres and Redis, then migrate
	$(COMPOSE_COMMAND) up --detach
	$(MAKE) .db-health-wait
	$(MAKE) db-migrate-up

.PHONY: compose-down
compose-down: ## Stop Postgres and Redis
	$(COMPOSE_COMMAND) down

.PHONY: compose-clean
compose-clean: compose-down ## Stop compose and remove volumes
	if [ "$(DOCKER)" = "docker" ]; then \
		$(DOCKER) volume prune --force --all; \
	elif [ "$(DOCKER)" = "podman" ]; then \
		$(DOCKER) volume prune --force; \
	fi
