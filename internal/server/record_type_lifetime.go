package server

import (
	"context"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/auth"

	"connectrpc.com/connect/v2"
)

// SaveRecordTypeWithLifetime saves a Record Type through the journaled
// publisher exactly like SaveRecordType, carrying a retention block
// (ADR-0033, Req 8.16) the ConnectRPC contract cannot express yet. Only the
// sample applier uses it, for the sample's Guest and RSVP types; L3 adds
// proto lifetime fields and retires this helper. It has no RPC surface:
// the revision check, operation journal and audit trail are the save's own.
func (k *Kernel) SaveRecordTypeWithLifetime(ctx context.Context, req *athenav1.SaveRecordTypeRequest, block Lifetime) (*athenav1.SaveRecordTypeResponse, error) {
	if k.db == nil {
		return nil, connect.NewError(connect.CodeUnavailable, "the database is not configured")
	}
	if _, err := requireSystem(ctx, auth.PermissionBuild); err != nil {
		return nil, err
	}
	if req.GetRecordType() == nil {
		return nil, invalid("record type is required")
	}
	if req.GetParent() != nil {
		return nil, invalid("a lifetime save carries one Record Type; save the parent separately")
	}
	if err := validateLifetime(block); err != nil {
		return nil, err
	}
	if block.isEmpty() {
		return nil, invalid("a lifetime block is required")
	}
	recordType := recordTypeFromProto(req.GetRecordType())
	recordType.Lifetime = block
	conn, err := k.db.Conn(ctx)
	if err != nil {
		return nil, internalError("open connection", err)
	}
	defer conn.Close()
	unlock, err := lockSchema(ctx, conn)
	if err != nil {
		return nil, err
	}
	defer unlock()
	saved, err := saveOne(ctx, conn, recordType, req.GetExpectedRevision(), req.GetConfirmDataLoss(), req.GetBackfills())
	if err != nil {
		return nil, err
	}
	return &athenav1.SaveRecordTypeResponse{RecordType: recordTypeToProto(recordType, saved)}, nil
}

// isEmpty reports whether the block sets nothing. Disposal never touches
// the rows of a Record Type whose stored block is empty.
func (l Lifetime) isEmpty() bool {
	return l.Profile == "" && l.RetentionTrigger == "" && l.RetentionClass == "" &&
		l.DisposalAction == "" && len(l.ArchiveReaders) == 0 && !l.Hold
}
