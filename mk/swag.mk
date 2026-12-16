SWAG=$(GO_OUTPUT)/swag
SWAG_VERSION ?= v1.16.6

.PHONY: install-swag
install-swag: $(SWAG) ## Install swag into $(GO_OUTPUT)

$(SWAG):
	@{\
		export GOPATH="$$(mktemp -d "$(PROJECT_DIR)/tmp.XXXXXXXX")" ; \
		echo "Using GOPATH='$${GOPATH}'" ; \
		[ "$${GOPATH}" != "" ] || { echo "error:GOPATH is empty"; exit 1; } ; \
		export GOBIN="$(dir $(SWAG))" ; \
		echo "Installing 'swag' at '$(SWAG)'" ; \
		go install github.com/swaggo/swag/cmd/swag@$(SWAG_VERSION) ; \
		find "$${GOPATH}" -type d -exec chmod u+w {} \; ; \
		rm -rf "$${GOPATH}" ; \
	}

.PHONY: openapi
openapi: install-swag ## Regenerate api/openapi.json from pkg/handler
	$(SWAG) init --generalInfo api.go --output ./api --dir pkg/handler --outputTypes json,yaml --pd pkg/api
	go run ./cmd/swagger2openapi/main.go api/swagger.json api/openapi.json
	rm -f ./api/swagger.json ./api/swagger.yaml ./api/docs.go

.PHONY: openapi-check
openapi-check: openapi ## Fail when the generated OpenAPI document drifts
	git diff --exit-code -- api/openapi.json
