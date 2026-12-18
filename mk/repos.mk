.PHONY: external-repos
external-repos: $(GO_OUTPUT)/external-repos ## Build the external-repos command

.PHONY: repos-import
repos-import: ## Import the Lightwell repository allowlists
	go run ./cmd/external-repos/main.go import

.PHONY: import-lightwell-packages
import-lightwell-packages: ## Import Maven and Python packages from Pulp
	go run ./cmd/external-repos/main.go import-lightwell-packages

.PHONY: lightwell-repos
lightwell-repos: ## Create Lightwell Pulp repos, seed their packages, and import them
	./scripts/create_lightwell_repo.sh
