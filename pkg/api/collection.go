package api

// ResponseMetadata is the paging metadata on a collection response.
type ResponseMetadata struct {
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
	Count  int64 `json:"count"`
}

// Links are the paging links on a collection response.
type Links struct {
	First string `json:"first"`
	Next  string `json:"next,omitempty"`
	Prev  string `json:"prev,omitempty"`
	Last  string `json:"last"`
}
