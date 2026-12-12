package authn

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func TestUnaryInterceptor_AllowsRequestWithValidToken(t *testing.T) {
	interceptor := UnaryInterceptor("secret-123")
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(tokenMetadataKey, "secret-123"))

	handlerCalled := false
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		handlerCalled = true
		return "ok", nil
	}

	resp, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{}, handler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !handlerCalled {
		t.Fatal("expected handler to be called")
	}
	if resp != "ok" {
		t.Fatalf("got %v, want ok", resp)
	}
}

func TestUnaryInterceptor_RejectsRequestWithInvalidToken(t *testing.T) {
	interceptor := UnaryInterceptor("secret-123")
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(tokenMetadataKey, "wrong"))

	handlerCalled := false
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		handlerCalled = true
		return "ok", nil
	}

	_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{}, handler)
	if err == nil {
		t.Fatal("expected error for invalid token")
	}
	if handlerCalled {
		t.Fatal("handler should not be called when token is invalid")
	}
}

func TestUnaryInterceptor_RejectsRequestWithoutMetadata(t *testing.T) {
	interceptor := UnaryInterceptor("secret-123")
	ctx := context.Background()

	_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{}, func(ctx context.Context, req interface{}) (interface{}, error) {
		return "ok", nil
	})
	if err == nil {
		t.Fatal("expected error when no metadata present")
	}
}

// fakeServerStream implementiert grpc.ServerStream minimal genug, um den
// Stream-Interceptor ohne echten Netzwerk-Server zu testen.
type fakeServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (f *fakeServerStream) Context() context.Context { return f.ctx }

func TestStreamInterceptor_AllowsStreamWithValidToken(t *testing.T) {
	interceptor := StreamInterceptor("secret-123")
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(tokenMetadataKey, "secret-123"))
	stream := &fakeServerStream{ctx: ctx}

	handlerCalled := false
	handler := func(srv interface{}, stream grpc.ServerStream) error {
		handlerCalled = true
		return nil
	}

	if err := interceptor(nil, stream, &grpc.StreamServerInfo{}, handler); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !handlerCalled {
		t.Fatal("expected handler to be called")
	}
}

func TestStreamInterceptor_RejectsStreamWithInvalidToken(t *testing.T) {
	interceptor := StreamInterceptor("secret-123")
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(tokenMetadataKey, "wrong"))
	stream := &fakeServerStream{ctx: ctx}

	handlerCalled := false
	handler := func(srv interface{}, stream grpc.ServerStream) error {
		handlerCalled = true
		return nil
	}

	err := interceptor(nil, stream, &grpc.StreamServerInfo{}, handler)
	if err == nil {
		t.Fatal("expected error for invalid token")
	}
	if handlerCalled {
		t.Fatal("handler should not be called when token is invalid")
	}
}
