package authn

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// tokenMetadataKey ist der gRPC-Metadata-Key, unter dem der Client sein
// Token mitschickt.
const tokenMetadataKey = "x-remote-hands-token"

// UnaryInterceptor lehnt jeden Unary-Call ab, der kein zu expectedToken
// passendes Token unter tokenMetadataKey mitschickt.
func UnaryInterceptor(expectedToken string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		if err := checkToken(ctx, expectedToken); err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

// StreamInterceptor lehnt jeden Stream-Call ab, der kein zu expectedToken
// passendes Token unter tokenMetadataKey mitschickt. Noetig fuer die
// gestreamten RPCs ReadFile/WriteFile/ExecCommand.
func StreamInterceptor(expectedToken string) grpc.StreamServerInterceptor {
	return func(srv interface{}, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if err := checkToken(ss.Context(), expectedToken); err != nil {
			return err
		}
		return handler(srv, ss)
	}
}

func checkToken(ctx context.Context, expectedToken string) error {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "missing metadata")
	}

	values := md.Get(tokenMetadataKey)
	if len(values) == 0 || !VerifyToken(expectedToken, values[0]) {
		return status.Error(codes.Unauthenticated, "invalid token")
	}

	return nil
}
