package devenvbe

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetParametersReadsWhatSetParameterWrote(t *testing.T) {
	svc := newTestService()
	loadAndUse(t, svc, "system_with_shared_pool.sdl", "SharedPoolTest")
	ctx := context.Background()

	_, err := svc.SetParameter(ctx, &protos.SetParameterRequest{Path: "arch.database.pool.Size", NewValue: "20"})
	require.NoError(t, err)

	one, err := svc.GetParameters(ctx, &protos.GetParametersRequest{Path: "arch.database.pool.Size"})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"arch.database.pool.Size": "20"}, one.Parameters)

	comp, err := svc.GetParameters(ctx, &protos.GetParametersRequest{Path: "arch.database.pool"})
	require.NoError(t, err)
	assert.Equal(t, "20", comp.Parameters["arch.database.pool.Size"])
	assert.Contains(t, comp.Parameters, "arch.database.pool.AvgHoldTime")

	all, err := svc.GetParameters(ctx, &protos.GetParametersRequest{})
	require.NoError(t, err)
	assert.Equal(t, "20", all.Parameters["arch.database.pool.Size"])
	assert.NotContains(t, all.Parameters, "arch.server.db.pool.Size", "a shared component is listed once, under its shortest path")

	_, err = svc.GetParameters(ctx, &protos.GetParametersRequest{Path: "arch.nope"})
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err), "got %v", err)
}
