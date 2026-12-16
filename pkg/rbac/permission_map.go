package rbac

import (
	"fmt"
	"strings"
)

// Verb is an RBAC action.
type Verb string

const (
	// RbacVerbRead is the read action.
	RbacVerbRead Verb = "read"
	// RbacVerbWrite is the write action.
	RbacVerbWrite Verb = "write"
)

// Resource is an RBAC resource. Repository is the only resource this service maps.
type Resource string

const (
	// ResourceRepositories is the content-sources repository resource.
	ResourceRepositories Resource = "repositories"
)

type rbacEntry struct {
	resource Resource
	verb     Verb
}

// ServicePermissions maps method and path to a repository permission.
var ServicePermissions = NewPermissionsMap()

// PermissionsMap maps an HTTP method and path to an RBAC entry.
type PermissionsMap map[string]map[string]rbacEntry

// NewPermissionsMap returns an empty map.
func NewPermissionsMap() *PermissionsMap {
	return &PermissionsMap{}
}

// Permission returns the resource and verb registered for method and path.
func (pm *PermissionsMap) Permission(method string, path string) (Resource, Verb, error) {
	path = strings.Trim(path, "/")
	if paths, ok := (*pm)[method]; ok {
		if permission, ok := paths[path]; ok {
			return permission.resource, permission.verb, nil
		}
	}
	return "", "", fmt.Errorf("no permission found for method=%s and path=%s", method, path)
}

// Add registers a permission. Empty values and wildcards are ignored.
func (pm *PermissionsMap) Add(method string, path string, res Resource, verb Verb) *PermissionsMap {
	if method == "" || path == "" || res == "" || verb == "" {
		return nil
	}
	if res == "*" || verb == "*" {
		return nil
	}
	path = strings.Trim(path, "/")
	if paths, ok := (*pm)[method]; ok {
		paths[path] = rbacEntry{resource: res, verb: verb}
		return pm
	}
	(*pm)[method] = map[string]rbacEntry{
		path: {resource: res, verb: verb},
	}
	return pm
}
