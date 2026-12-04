package devenvbe

import (
	"connectrpc.com/connect"
	"github.com/panyam/sdl/services"
)

// rpcError gives err the Connect code services.ErrorCode names for it. An
// error with no named code, and nil, comes back unchanged.
func rpcError(err error) error {
	var code connect.Code
	if err == nil || code.UnmarshalText([]byte(services.ErrorCode(err))) != nil || code == connect.CodeUnknown {
		return err
	}
	return connect.NewError(code, err)
}
