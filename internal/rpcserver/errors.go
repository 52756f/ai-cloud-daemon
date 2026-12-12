package rpcserver

import (
	"errors"

	"github.com/52756f/ai-cloud-daemon/internal/guard"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// toStatus uebersetzt einen Go-error aus den Core-Services in einen
// gRPC-status - das ist das Fehlerformat laut ARCHITECTURE.md, keine
// eigene JSON-Huelle. Guard-Verstoesse (fehlerhafte Client-Eingabe) werden
// als InvalidArgument gemeldet, alles andere als Internal.
func toStatus(err error) error {
	if errors.Is(err, guard.ErrPathEscapesRoot) || errors.Is(err, guard.ErrEmptyCommand) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return status.Error(codes.Internal, err.Error())
}
