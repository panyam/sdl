package devenvbe

import (
	"context"
	"path/filepath"
	goruntime "runtime"
	"testing"

	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
	"github.com/panyam/sdl/services"
	"github.com/panyam/sdl/services/inmem"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func newCatalogService(t *testing.T) *WorkspaceService {
	t.Helper()
	_, thisFile, _, _ := goruntime.Caller(0)
	storage := inmem.NewWorkspaceStorage()
	storage.SeedFromExamples(filepath.Join(filepath.Dir(thisFile), "..", "..", "examples"))
	svc := newTestService()
	svc.Workspaces = services.NewBackendWorkspaceService(storage)
	return svc
}

func TestWorkspaceServiceListsCatalog(t *testing.T) {
	svc := newCatalogService(t)
	resp, err := svc.ListWorkspaces(context.Background(), &protos.ListWorkspacesRequest{})
	require.NoError(t, err)

	names := map[string]bool{}
	for _, ws := range resp.Workspaces {
		names[ws.Name] = true
	}
	assert.True(t, names["Uber Architecture Evolution"], "seeded examples should be listed, got %v", names)
	assert.True(t, names["Bitly URL Shortener"], "seeded examples should be listed, got %v", names)
}

func TestWorkspaceServiceCreateThenGet(t *testing.T) {
	svc := newCatalogService(t)
	ctx := context.Background()
	_, err := svc.CreateWorkspace(ctx, &protos.CreateWorkspaceRequest{Workspace: &protos.Workspace{Id: "scratch", Name: "Scratch"}})
	require.NoError(t, err)

	got, err := svc.GetWorkspace(ctx, &protos.GetWorkspaceRequest{Id: "scratch"})
	require.NoError(t, err)
	assert.Equal(t, "Scratch", got.Workspace.Name)
}

func TestWorkspaceServiceWithoutCatalogIsUnimplemented(t *testing.T) {
	svc := newTestService()
	_, err := svc.ListWorkspaces(context.Background(), &protos.ListWorkspacesRequest{})
	assert.Equal(t, codes.Unimplemented, status.Code(err))
}

func TestWorkspaceServiceMissingIsNotFound(t *testing.T) {
	svc := newCatalogService(t)
	ctx := context.Background()

	_, err := svc.GetWorkspace(ctx, &protos.GetWorkspaceRequest{Id: "nope"})
	assert.Equal(t, codes.NotFound, status.Code(err), "GetWorkspace: %v", err)

	_, err = svc.GetAllDesignContents(ctx, &protos.GetAllDesignContentsRequest{WorkspaceId: "nope"})
	assert.Equal(t, codes.NotFound, status.Code(err), "GetAllDesignContents: %v", err)

	_, err = svc.GetDesignContent(ctx, &protos.GetDesignContentRequest{WorkspaceId: "uber", DesignName: "nope"})
	assert.Equal(t, codes.NotFound, status.Code(err), "GetDesignContent: %v", err)
}
