package keeper

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"

	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"

	"zerotrust/x/zt/types"
)

func (k msgServer) UpdatePolicy(
	ctx context.Context,
	msg *types.MsgUpdatePolicy,
) (*types.MsgUpdatePolicyResponse, error) {
	if msg == nil {
		return nil, errorsmod.Wrap(
			sdkerrors.ErrInvalidRequest,
			"message cannot be nil",
		)
	}

	creator := strings.TrimSpace(msg.Creator)
	policyID := strings.TrimSpace(msg.PolicyId)
	version := strings.TrimSpace(msg.Version)
	contentHash := strings.ToLower(strings.TrimSpace(msg.ContentHash))
	content := msg.Content

	if _, err := k.addressCodec.StringToBytes(creator); err != nil {
		return nil, errorsmod.Wrap(err, "invalid creator address")
	}

	if err := k.mustBeAdmin(ctx, creator); err != nil {
		return nil, err
	}

	if policyID == "" || version == "" || contentHash == "" || strings.TrimSpace(content) == "" {
		return nil, errorsmod.Wrap(
			sdkerrors.ErrInvalidRequest,
			"policy ID, version, content hash and content are required",
		)
	}

	// Validate SHA-256 content hash.
	if len(contentHash) != 64 {
		return nil, errorsmod.Wrap(
			sdkerrors.ErrInvalidRequest,
			"content hash must be a SHA-256 hash",
		)
	}

	if _, err := hex.DecodeString(contentHash); err != nil {
		return nil, errorsmod.Wrap(
			sdkerrors.ErrInvalidRequest,
			"invalid content hash",
		)
	}

	// Validate JSON content.
	if !json.Valid([]byte(content)) {
		return nil, errorsmod.Wrap(
			sdkerrors.ErrInvalidRequest,
			"policy content must be valid JSON",
		)
	}

	// Verify that content matches the provided hash.
	contentSum := sha256.Sum256([]byte(content))
	calculatedHash := hex.EncodeToString(contentSum[:])

	if calculatedHash != contentHash {
		return nil, errorsmod.Wrap(
			sdkerrors.ErrInvalidRequest,
			"content hash does not match policy content",
		)
	}

	// Load existing policy.
	policy, err := k.Policy.Get(ctx, policyID)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return nil, errorsmod.Wrapf(
				sdkerrors.ErrInvalidRequest,
				"policy %s does not exist",
				policyID,
			)
		}

		return nil, errorsmod.Wrap(err, "failed to get policy")
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	now := sdkCtx.BlockTime().Unix()

	// Update policy metadata.
	policy.Version = version
	policy.ContentHash = contentHash
	policy.UpdatedBy = creator
	policy.UpdatedAt = now

	if err := k.Policy.Set(ctx, policyID, policy); err != nil {
		return nil, errorsmod.Wrap(err, "failed to update policy")
	}

	// Update policy JSON content.
	if err := k.PolicyContent.Set(ctx, policyID, content); err != nil {
		return nil, errorsmod.Wrap(err, "failed to update policy content")
	}

	// Create audit payload hash.
	payload := fmt.Sprintf(
		"%s|%s|%s|%s",
		policyID,
		version,
		contentHash,
		creator,
	)

	payloadSum := sha256.Sum256([]byte(payload))
	payloadHash := hex.EncodeToString(payloadSum[:])

	_, err = k.AppendAudit(sdkCtx, types.AuditRecord{
		EventType:   "POLICY_UPDATE",
		Subject:     creator,
		Resource:    policyID,
		Action:      "UPDATE",
		Decision:    "ALLOW",
		Actor:       creator,
		PayloadHash: payloadHash,
	})
	if err != nil {
		return nil, errorsmod.Wrap(err, "failed to append audit record")
	}

	sdkCtx.EventManager().EmitEvent(
		sdk.NewEvent(
			"policy_updated",
			sdk.NewAttribute("policy_id", policyID),
			sdk.NewAttribute("version", version),
			sdk.NewAttribute("creator", creator),
		),
	)

	return &types.MsgUpdatePolicyResponse{Ok: true}, nil
}
