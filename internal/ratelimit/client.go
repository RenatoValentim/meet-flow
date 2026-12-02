package ratelimit

import "context"

type clientKey struct{}

// WithClient returns ctx carrying the network address of the client making the request.
func WithClient(ctx context.Context, client string) context.Context {
	return context.WithValue(ctx, clientKey{}, client)
}

// ClientOf returns the client address carried by ctx, or an empty string.
func ClientOf(ctx context.Context) string {
	client, _ := ctx.Value(clientKey{}).(string)
	return client
}
