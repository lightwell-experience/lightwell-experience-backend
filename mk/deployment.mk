.PHONY: deployment-validate
deployment-validate: ## Validate deployments/deployment.yaml with the OpenShift CLI
	oc process --local -f deployments/deployment.yaml > /dev/null
	@echo "Deployment template validation successful"
