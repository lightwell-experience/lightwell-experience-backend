ifneq (,$(shell command -v podman 2>/dev/null))
DOCKER ?= podman
else
ifneq (,$(shell command -v docker 2>/dev/null))
DOCKER ?= docker
else
DOCKER ?= false
endif
endif

ifneq (,$(shell $(DOCKER) compose version >/dev/null 2>&1 && echo yes))
DOCKER_COMPOSE ?= $(DOCKER) compose
else
DOCKER_COMPOSE ?= $(DOCKER)-compose
endif

DOCKER_CONTEXT_DIR ?= .
DOCKER_DOCKERFILE ?= Dockerfile
DOCKER_IMAGE_BASE ?= quay.io/$(USER)/lightwell-experience
DOCKER_IMAGE_TAG ?= $(shell git rev-parse --short HEAD)
DOCKER_IMAGE ?= $(DOCKER_IMAGE_BASE):$(DOCKER_IMAGE_TAG)
DOCKER_LOGIN_USER ?= $(USER)
DOCKER_REGISTRY ?= quay.io

.PHONY: docker-build
docker-build: ## Build image DOCKER_IMAGE from DOCKER_DOCKERFILE
	$(DOCKER) build $(DOCKER_BUILD_OPTS) -t "$(DOCKER_IMAGE)" $(DOCKER_CONTEXT_DIR) -f "$(DOCKER_DOCKERFILE)"

.PHONY: docker-push
docker-push: ## Push image to remote registry
	$(DOCKER) push "$(DOCKER_IMAGE)"
