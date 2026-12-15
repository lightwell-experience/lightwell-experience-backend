GO_OUTPUT ?= $(PROJECT_DIR)/release

CONFIG_YAML := $(PROJECT_DIR)/configs/config.yaml

APP_NAME=lightwell-experience
APP_COMPONENT=backend

LOAD_DB_CFG_WITH_YQ := n
ifneq (,$(shell yq --version 2>/dev/null))
ifneq (,$(shell ls -1 "$(CONFIG_YAML)" 2>/dev/null))
LOAD_DB_CFG_WITH_YQ := y
endif
endif

COMPOSE_PROJECT_NAME ?= lightwell
export COMPOSE_PROJECT_NAME

ifeq (y,$(LOAD_DB_CFG_WITH_YQ))
$(info info:Trying to load DATABASE configuration from '$(CONFIG_YAML)')
YAML_DATABASE_HOST := $(shell yq -r -M '.database.host // ""' "$(CONFIG_YAML)")
YAML_DATABASE_PORT := $(shell yq -r -M '.database.port // ""' "$(CONFIG_YAML)")
YAML_DATABASE_NAME := $(shell yq -r -M '.database.name // ""' "$(CONFIG_YAML)")
YAML_DATABASE_USER := $(shell yq -r -M '.database.user // ""' "$(CONFIG_YAML)")
YAML_DATABASE_PASSWORD := $(shell yq -r -M '.database.password // ""' "$(CONFIG_YAML)")
ifneq (,$(YAML_DATABASE_HOST))
ifneq (null,$(YAML_DATABASE_HOST))
DATABASE_HOST ?= $(YAML_DATABASE_HOST)
endif
endif
ifneq (,$(YAML_DATABASE_PORT))
ifneq (null,$(YAML_DATABASE_PORT))
ifneq (0,$(YAML_DATABASE_PORT))
DATABASE_EXTERNAL_PORT ?= $(YAML_DATABASE_PORT)
endif
endif
endif
ifneq (,$(YAML_DATABASE_NAME))
ifneq (null,$(YAML_DATABASE_NAME))
DATABASE_NAME ?= $(YAML_DATABASE_NAME)
endif
endif
ifneq (,$(YAML_DATABASE_USER))
ifneq (null,$(YAML_DATABASE_USER))
DATABASE_USER ?= $(YAML_DATABASE_USER)
endif
endif
ifneq (,$(YAML_DATABASE_PASSWORD))
ifneq (null,$(YAML_DATABASE_PASSWORD))
DATABASE_PASSWORD ?= $(YAML_DATABASE_PASSWORD)
endif
endif
else
$(info info:Using DATABASE_* defaults)
endif
LOAD_DB_CFG_WITH_YQ :=

DATABASE_HOST ?= localhost
DATABASE_INTERNAL_PORT ?= 5432
DATABASE_EXTERNAL_PORT ?= 5433
DATABASE_NAME ?= lightwell
DATABASE_USER ?= lightwell
DATABASE_PASSWORD ?= lightwell

# Passed to dbmigrate. Not exported, so `make run` keeps an empty configured host.
DATABASE_ENV = DATABASE_HOST="$(DATABASE_HOST)" \
	DATABASE_PORT="$(DATABASE_EXTERNAL_PORT)" \
	DATABASE_USER="$(DATABASE_USER)" \
	DATABASE_PASSWORD="$(DATABASE_PASSWORD)" \
	DATABASE_NAME="$(DATABASE_NAME)"

QUAY_USER ?= $(USER)
DOCKER_CONTEXT_DIR ?= .
DOCKER_DOCKERFILE ?= build/Dockerfile
DOCKER_IMAGE_BASE ?= quay.io/$(QUAY_USER)/lightwell-experience
DOCKER_IMAGE_TAG ?= $(shell git rev-parse --short HEAD)
DOCKER_IMAGE ?= $(DOCKER_IMAGE_BASE):$(DOCKER_IMAGE_TAG)

COMPOSE_FILE ?= $(PROJECT_DIR)/deployments/docker-compose.yml

METRICS_PATH ?= /metrics
METRICS_PORT ?= 9000
export METRICS_PATH
export METRICS_PORT
