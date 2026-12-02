package devenvbe

import (
	"context"

	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
)

// The workspace metadata and design-content RPCs forward to s.Workspaces, the
// catalog the web landing page also reads. With no catalog set they answer
// codes.Unimplemented, as before.

func (s *WorkspaceService) CreateWorkspace(ctx context.Context, req *protos.CreateWorkspaceRequest) (*protos.CreateWorkspaceResponse, error) {
	if s.Workspaces == nil {
		return s.UnimplementedWorkspaceServiceServer.CreateWorkspace(ctx, req)
	}
	return s.Workspaces.CreateWorkspace(ctx, req)
}

func (s *WorkspaceService) GetWorkspace(ctx context.Context, req *protos.GetWorkspaceRequest) (*protos.GetWorkspaceResponse, error) {
	if s.Workspaces == nil {
		return s.UnimplementedWorkspaceServiceServer.GetWorkspace(ctx, req)
	}
	return s.Workspaces.GetWorkspace(ctx, req)
}

func (s *WorkspaceService) ListWorkspaces(ctx context.Context, req *protos.ListWorkspacesRequest) (*protos.ListWorkspacesResponse, error) {
	if s.Workspaces == nil {
		return s.UnimplementedWorkspaceServiceServer.ListWorkspaces(ctx, req)
	}
	return s.Workspaces.ListWorkspaces(ctx, req)
}

func (s *WorkspaceService) DeleteWorkspace(ctx context.Context, req *protos.DeleteWorkspaceRequest) (*protos.DeleteWorkspaceResponse, error) {
	if s.Workspaces == nil {
		return s.UnimplementedWorkspaceServiceServer.DeleteWorkspace(ctx, req)
	}
	return s.Workspaces.DeleteWorkspace(ctx, req)
}

func (s *WorkspaceService) UpdateWorkspace(ctx context.Context, req *protos.UpdateWorkspaceRequest) (*protos.UpdateWorkspaceResponse, error) {
	if s.Workspaces == nil {
		return s.UnimplementedWorkspaceServiceServer.UpdateWorkspace(ctx, req)
	}
	return s.Workspaces.UpdateWorkspace(ctx, req)
}

func (s *WorkspaceService) GetDesignContent(ctx context.Context, req *protos.GetDesignContentRequest) (*protos.GetDesignContentResponse, error) {
	if s.Workspaces == nil {
		return s.UnimplementedWorkspaceServiceServer.GetDesignContent(ctx, req)
	}
	return s.Workspaces.GetDesignContent(ctx, req)
}

func (s *WorkspaceService) GetAllDesignContents(ctx context.Context, req *protos.GetAllDesignContentsRequest) (*protos.GetAllDesignContentsResponse, error) {
	if s.Workspaces == nil {
		return s.UnimplementedWorkspaceServiceServer.GetAllDesignContents(ctx, req)
	}
	return s.Workspaces.GetAllDesignContents(ctx, req)
}
