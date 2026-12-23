package mcp

import "context"

type idContextKey struct{}

type protocolVersionContextKey struct{}

func protocolVersionFromContext(ctx context.Context) string {
	v, _ := ctx.Value(protocolVersionContextKey{}).(string)
	return v
}
