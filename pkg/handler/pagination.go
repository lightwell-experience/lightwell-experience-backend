package handler

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
)

const (
	defaultOffset = 0
	defaultLimit  = 100
	maxLimit      = 200
)

type page struct {
	Limit  int
	Offset int
	SortBy string
}

type repositoryFilters struct {
	Search      string
	Name        string
	ContentType string
	Demo        bool
}

func parsePage(c echo.Context) page {
	pageData := page{Limit: defaultLimit, Offset: defaultOffset}
	if raw := c.QueryParam("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			pageData.Limit = n
		}
	}
	if raw := c.QueryParam("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			pageData.Offset = n
		}
	}
	pageData.SortBy = c.QueryParam("sort_by")
	if pageData.Limit > maxLimit {
		pageData.Limit = maxLimit
	}
	if pageData.Limit <= 0 {
		pageData.Limit = defaultLimit
	}
	if pageData.Offset < 0 {
		pageData.Offset = defaultOffset
	}
	return pageData
}

func parseRepositoryFilters(c echo.Context) repositoryFilters {
	return repositoryFilters{
		Search:      c.QueryParam("search"),
		Name:        c.QueryParam("name"),
		ContentType: c.QueryParam("content_type"),
		Demo:        queryDemo(c),
	}
}

func queryDemo(c echo.Context) bool {
	raw := c.QueryParam("demo")
	if raw == "" {
		return false
	}
	demo, err := strconv.ParseBool(raw)
	if err != nil {
		return false
	}
	return demo
}

func sortColumn(sortBy string) (string, bool) {
	for _, part := range strings.Split(sortBy, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		field, direction, _ := strings.Cut(part, ":")
		field = strings.TrimSpace(field)
		switch field {
		case "name", "ecosystem", "security_level":
			return field, strings.EqualFold(strings.TrimSpace(direction), "desc")
		}
	}
	return "name", false
}

func setCollectionMetadata(collection *api.RepositoryCollectionResponse, c echo.Context, pageData page, total int64) {
	limit := int64(pageData.Limit)
	offset := int64(pageData.Offset)
	links := api.Links{
		First: collectionLink(c, limit, 0),
		Last:  collectionLink(c, limit, lastOffset(total, limit)),
	}
	next := offset + limit
	if next > offset && next < total {
		links.Next = collectionLink(c, limit, next)
	}
	prev := offset - limit
	if prev < offset && prev >= 0 {
		links.Prev = collectionLink(c, limit, prev)
	}
	if collection.Data == nil {
		collection.Data = []api.RepositoryResponse{}
	}
	collection.SetMetadata(api.ResponseMetadata{
		Count:  total,
		Limit:  pageData.Limit,
		Offset: pageData.Offset,
	}, links)
}

func lastOffset(total, limit int64) int64 {
	if total <= 0 || limit <= 0 {
		return 0
	}
	last := total - total%limit
	if total%limit == 0 {
		return total - limit
	}
	return last
}

func collectionLink(c echo.Context, limit, offset int64) string {
	query := c.Request().URL.Query()
	query.Set("limit", strconv.FormatInt(limit, 10))
	query.Set("offset", strconv.FormatInt(offset, 10))
	return fmt.Sprintf("%s?%s", c.Request().URL.EscapedPath(), query.Encode())
}
