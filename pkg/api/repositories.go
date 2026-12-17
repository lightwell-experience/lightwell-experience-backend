package api

// RepositoryResponse is one Lightwell repository in the catalog list.
type RepositoryResponse struct {
	Ecosystem      string `json:"ecosystem"`
	SecurityLevel  string `json:"security_level"`
	Name           string `json:"name"`
	RepositoryHref string `json:"repository_href"`
	UUID           string `json:"uuid"`
}

// RepositoryCollectionResponse is the GET /repositories collection.
type RepositoryCollectionResponse struct {
	Data  []RepositoryResponse `json:"data"`
	Meta  ResponseMetadata     `json:"meta"`
	Links Links                `json:"links"`
}

// SetMetadata stores paging metadata on the collection.
func (r *RepositoryCollectionResponse) SetMetadata(meta ResponseMetadata, links Links) {
	r.Meta = meta
	r.Links = links
}
