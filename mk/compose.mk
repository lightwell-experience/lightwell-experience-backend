COMPOSE_COMMAND=$(DATABASE_COMPOSE_OPTIONS) $(DOCKER_COMPOSE) --project-name=$(COMPOSE_PROJECT_NAME) -f $(COMPOSE_FILE)

.PHONY: .pulp-health-wait
.pulp-health-wait:
	@i=0; until curl -skf -u admin:password --connect-timeout 2 -o /dev/null https://localhost:8443/api/pulp/api/v3/status/; do \
		i=$$((i+1)); \
		if [ $$i -gt 180 ]; then echo "pulp did not become ready"; exit 1; fi; \
		printf "."; sleep 2; \
	done; echo

.PHONY: compose-up
compose-up: $(GO_OUTPUT)/dbmigrate ## Start Postgres, Redis, and Pulp, then migrate
	./scripts/generate_pulp_certs.sh
	$(COMPOSE_COMMAND) up --detach
	$(PULP_COMPOSE_UP)
	$(MAKE) .db-health-wait
	$(MAKE) .pulp-health-wait
	$(MAKE) db-migrate-up

.PHONY: compose-down
compose-down: ## Stop Postgres, Redis, and Pulp
	$(COMPOSE_COMMAND) down
	$(PULP_COMPOSE_DOWN)

.PHONY: compose-clean
compose-clean: compose-down ## Stop compose and remove volumes
	if [ "$(DOCKER)" = "docker" ]; then \
		$(DOCKER) volume prune --force --all; \
	elif [ "$(DOCKER)" = "podman" ]; then \
		$(DOCKER) volume prune --force; \
	fi
