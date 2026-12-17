# Pulp runs from its own compose file, the same split content-sources uses.
# The app file also has services named postgres and redis, so Pulp uses a
# separate project name and does not replace those containers.
PULP_COMPOSE_FILE ?= $(PROJECT_DIR)/compose_files/pulp/docker-compose.yml
PULP_COMPOSE_PROJECT_NAME ?= lightwell-pulp

PULP_COMPOSE_OPTIONS = DEV_VOLUME_SUFFIX=-lightwell

PULP_COMPOSE_COMMAND = $(PULP_COMPOSE_OPTIONS) $(DOCKER_COMPOSE) --project-name=$(PULP_COMPOSE_PROJECT_NAME) -f $(PULP_COMPOSE_FILE)
PULP_COMPOSE_UP = $(PULP_COMPOSE_COMMAND) up --detach
PULP_COMPOSE_DOWN = $(PULP_COMPOSE_COMMAND) down
