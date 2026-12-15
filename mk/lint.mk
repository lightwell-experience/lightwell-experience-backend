GOLANGCI_LINT_VERSION ?= v2.15.0

.PHONY: install-golangci-lint
install-golangci-lint: $(GO_OUTPUT)/golangci-lint ## Install golangci-lint into $(GO_OUTPUT)

$(GO_OUTPUT)/golangci-lint:
	mkdir -p $(GO_OUTPUT)
	curl -sSfL https://golangci-lint.run/install.sh | sh -s -- -b $(GO_OUTPUT) $(GOLANGCI_LINT_VERSION)

.PHONY: lint
lint: $(GO_OUTPUT)/golangci-lint ## Run Go linter
	$(GO_OUTPUT)/golangci-lint run --fix --timeout=5m
