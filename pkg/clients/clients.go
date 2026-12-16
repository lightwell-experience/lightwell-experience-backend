package clients

import (
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/feature_service_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/terms_service_client"
)

// FeatureService is nil when the Feature Service server or cert is empty.
var FeatureService feature_service_client.FeatureServiceClient

// Terms is nil when the Terms server or cert is empty.
var Terms terms_service_client.TermsServiceClient

// Configure builds the clients that can be disabled. A missing client logs and stays nil.
func Configure() {
	FeatureService = feature_service_client.NewFeatureServiceClient()
	Terms = terms_service_client.NewTermsServiceClient()
}
