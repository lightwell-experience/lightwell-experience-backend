package api

// FeatureSet maps local flag names to the caller's enabled and accessible state.
type FeatureSet map[string]Feature

// Feature is one local flag for the caller.
type Feature struct {
	Enabled    bool `json:"enabled"`
	Accessible bool `json:"accessible"`
}

// FeatureStatus is a Feature Service entitlement snapshot for one org.
type FeatureStatus struct {
	OrgID       string   `json:"org_id"`
	FeatureList []string `json:"feature_list"`
}
