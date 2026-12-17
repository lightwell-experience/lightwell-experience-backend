.PHONY: external-repos
external-repos: $(GO_OUTPUT)/external-repos ## Build the external-repos command

.PHONY: repos-import
repos-import: ## Import the Lightwell repository allowlists
	go run ./cmd/external-repos/main.go import

.PHONY: lightwell-repos
lightwell-repos: ## Create Lightwell Pulp domains and distributions, then import them
	./scripts/create_lightwell_repo.sh
	$(MAKE) repos-import
