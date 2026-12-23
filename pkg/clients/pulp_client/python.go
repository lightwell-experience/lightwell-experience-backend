package pulp_client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const pythonPackageContentPageSize = 500

// PythonPackageContentFilters selects Python package content. One unit is one distribution file.
// Set exactly one of RepositoryVersion, AddedBetween, or RemovedBetween.
type PythonPackageContentFilters struct {
	RepositoryVersion string
	AddedBetween      []string
	RemovedBetween    []string
	NameIn            []string
	Fields            []string
}

func (f PythonPackageContentFilters) validate() error {
	set := 0
	if f.RepositoryVersion != "" {
		set++
	}
	if len(f.AddedBetween) > 0 {
		if len(f.AddedBetween) != 2 {
			return fmt.Errorf("added_between needs a base and a target version")
		}
		set++
	}
	if len(f.RemovedBetween) > 0 {
		if len(f.RemovedBetween) != 2 {
			return fmt.Errorf("removed_between needs a base and a target version")
		}
		set++
	}
	if set != 1 {
		return fmt.Errorf("python package content needs exactly one of repository_version, added_between, or removed_between")
	}
	return nil
}

// PythonPackageContent is one Python distribution file from the Pulp content API.
// Relative path is not a Pulp field. Callers leave that column empty.
type PythonPackageContent struct {
	Name              string
	Version           string
	PackageType       string
	PulpCreated       time.Time
	Summary           string
	Description       string
	Author            string
	AuthorEmail       string
	License           string
	LicenseExpression string
	ProjectURL        string
	Filename          string
	PythonVersion     string
	SHA256            string
	Size              *int64
}

// ListPythonPackageContent pages through Python package content and calls each once per page.
func (p *pulpClient) ListPythonPackageContent(ctx context.Context, filters PythonPackageContentFilters, each func([]PythonPackageContent) error) error {
	if err := filters.validate(); err != nil {
		return err
	}
	offset := 0
	for {
		page, err := p.listPythonPackageContentPage(ctx, filters, offset)
		if err != nil {
			return err
		}
		if len(page.Results) == 0 {
			return nil
		}
		if err := each(page.Results); err != nil {
			return err
		}
		offset += len(page.Results)
		if page.Next == "" || offset >= page.Count {
			return nil
		}
	}
}

type pythonPackagePage struct {
	Count   int
	Next    string
	Results []PythonPackageContent
}

func (p *pulpClient) listPythonPackageContentPage(ctx context.Context, filters PythonPackageContentFilters, offset int) (pythonPackagePage, error) {
	query := url.Values{}
	query.Set("limit", strconv.Itoa(pythonPackageContentPageSize))
	query.Set("offset", strconv.Itoa(offset))
	query.Set("ordering", "pk")
	if filters.RepositoryVersion != "" {
		query.Set("repository_version", filters.RepositoryVersion)
	}
	if len(filters.AddedBetween) > 0 {
		query.Set("added_between", strings.Join(filters.AddedBetween, ","))
	}
	if len(filters.RemovedBetween) > 0 {
		query.Set("removed_between", strings.Join(filters.RemovedBetween, ","))
	}
	if len(filters.NameIn) > 0 {
		query.Set("name__in", strings.Join(filters.NameIn, ","))
	}
	for _, field := range filters.Fields {
		query.Add("fields", field)
	}
	body, err := p.get(ctx, p.collectionPath("content/python/packages"), query)
	if err != nil {
		return pythonPackagePage{}, err
	}
	return decodePythonPackagePage(body)
}

type pythonPackageContentJSON struct {
	Name              string     `json:"name"`
	Version           string     `json:"version"`
	PackageType       string     `json:"packagetype"`
	PulpCreated       *time.Time `json:"pulp_created"`
	Summary           string     `json:"summary"`
	Description       string     `json:"description"`
	Author            string     `json:"author"`
	AuthorEmail       string     `json:"author_email"`
	License           string     `json:"license"`
	LicenseExpression string     `json:"license_expression"`
	ProjectURL        string     `json:"project_url"`
	Filename          string     `json:"filename"`
	PythonVersion     string     `json:"python_version"`
	SHA256            string     `json:"sha256"`
	Size              *int64     `json:"size"`
}

func decodePythonPackagePage(body []byte) (pythonPackagePage, error) {
	var raw struct {
		Count   int                        `json:"count"`
		Next    *string                    `json:"next"`
		Results []pythonPackageContentJSON `json:"results"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return pythonPackagePage{}, fmt.Errorf("error decoding python package content: %w", err)
	}
	page := pythonPackagePage{Count: raw.Count, Results: make([]PythonPackageContent, 0, len(raw.Results))}
	if raw.Next != nil {
		page.Next = *raw.Next
	}
	for _, row := range raw.Results {
		item := PythonPackageContent{
			Name:              row.Name,
			Version:           row.Version,
			PackageType:       row.PackageType,
			Summary:           row.Summary,
			Description:       row.Description,
			Author:            row.Author,
			AuthorEmail:       row.AuthorEmail,
			License:           row.License,
			LicenseExpression: row.LicenseExpression,
			ProjectURL:        row.ProjectURL,
			Filename:          row.Filename,
			PythonVersion:     row.PythonVersion,
			SHA256:            row.SHA256,
			Size:              row.Size,
		}
		if row.PulpCreated != nil {
			item.PulpCreated = *row.PulpCreated
		}
		page.Results = append(page.Results, item)
	}
	return page, nil
}
