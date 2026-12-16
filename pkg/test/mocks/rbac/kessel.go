package rbac

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/project-kessel/kessel-sdk-go/kessel/inventory/v1beta2"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc"
)

// MockKesselInventoryServiceServer allows the configured mock users.
type MockKesselInventoryServiceServer struct {
	v1beta2.UnimplementedKesselInventoryServiceServer
}

func userID(resourceID string) string {
	parts := strings.Split(resourceID, "/")
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}

// Check allows users in mocks.kessel.user_read and user_read_write.
func (s *MockKesselInventoryServiceServer) Check(_ context.Context, req *v1beta2.CheckRequest) (*v1beta2.CheckResponse, error) {
	mocks := config.Get().Mocks.Kessel
	allowed := append(append([]string{}, mocks.UserRead...), mocks.UserReadWrite...)
	user := ""
	if req.GetSubject().GetResource() != nil {
		user = userID(req.GetSubject().GetResource().GetResourceId())
	}
	if slices.Contains(allowed, user) {
		return &v1beta2.CheckResponse{Allowed: v1beta2.Allowed_ALLOWED_TRUE}, nil
	}
	return &v1beta2.CheckResponse{Allowed: v1beta2.Allowed_ALLOWED_FALSE}, nil
}

// CheckForUpdate allows users in mocks.kessel.user_read_write.
func (s *MockKesselInventoryServiceServer) CheckForUpdate(_ context.Context, req *v1beta2.CheckForUpdateRequest) (*v1beta2.CheckForUpdateResponse, error) {
	user := ""
	if req.GetSubject().GetResource() != nil {
		user = userID(req.GetSubject().GetResource().GetResourceId())
	}
	if slices.Contains(config.Get().Mocks.Kessel.UserReadWrite, user) {
		return &v1beta2.CheckForUpdateResponse{Allowed: v1beta2.Allowed_ALLOWED_TRUE}, nil
	}
	return &v1beta2.CheckForUpdateResponse{Allowed: v1beta2.Allowed_ALLOWED_FALSE}, nil
}

// MockGrpcServer is the local Inventory server.
type MockGrpcServer struct {
	server   *grpc.Server
	listener net.Listener
	address  string
}

// NewMockInventoryServer returns a server that is not listening yet.
func NewMockInventoryServer() *MockGrpcServer {
	server := grpc.NewServer()
	v1beta2.RegisterKesselInventoryServiceServer(server, &MockKesselInventoryServiceServer{})
	return &MockGrpcServer{server: server}
}

// Start listens on address. An http:// prefix is removed so the value can match clients.kessel.server.
func (d *MockGrpcServer) Start(address string) error {
	listener, err := net.Listen("tcp", strings.TrimPrefix(address, "http://"))
	if err != nil {
		return err
	}
	d.listener = listener
	d.address = listener.Addr().String()
	go func() {
		if err := d.server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			log.Error().Err(err).Msg("grpc server stopped")
		}
	}()
	return nil
}

// Stop stops the server.
func (d *MockGrpcServer) Stop() {
	if d.server != nil {
		d.server.Stop()
	}
	if d.listener != nil {
		_ = d.listener.Close()
	}
}

// Address returns the bound address.
func (d *MockGrpcServer) Address() string {
	return d.address
}
