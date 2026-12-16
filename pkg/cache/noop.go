package cache

import (
	"context"
	"time"

	"github.com/RedHatInsights/rbac-client-go"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
)

// NoOp is a cache that stores nothing.
type NoOp struct{}

// NewNoOpCache returns a cache that always misses.
func NewNoOpCache() *NoOp {
	return &NoOp{}
}

func (c *NoOp) GetAccessList(context.Context) (rbac.AccessList, error) {
	return nil, ErrNotFound
}

func (c *NoOp) SetAccessList(context.Context, rbac.AccessList) error {
	return nil
}

func (c *NoOp) GetFeatureStatus(context.Context, string) (*api.FeatureStatus, error) {
	return nil, ErrNotFound
}

func (c *NoOp) SetFeatureStatus(context.Context, string, api.FeatureStatus) error {
	return nil
}

func (c *NoOp) GetTermsNotRequired(context.Context, TermsScope) (bool, error) {
	return false, ErrNotFound
}

func (c *NoOp) SetTermsNotRequired(context.Context, TermsScope, time.Duration) error {
	return nil
}
