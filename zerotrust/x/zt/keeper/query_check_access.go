
package keeper

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"cosmossdk.io/collections"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"zerotrust/x/zt/types"
)

const grantValidationPolicyID = "GRANT_VALIDATION"

type grantValidationPolicy struct {
	PolicyID string `json:"policy_id"`
	Version  string `json:"version"`

	GrantValidation struct {
		Subject struct {
			Required          bool `json:"required"`
			MustBeRegistered  bool `json:"must_be_registered"`
		} `json:"subject"`

		Resource struct {
			Required bool `json:"required"`
			MustExist bool `json:"must_exist"`
		} `json:"resource"`

		Action struct {
			AllowedValues []string `json:"allowed_values"`
		} `json:"action"`

		Grantor struct {
			AuthorizedRole string `json:"authorized_role"`
		} `json:"grantor"`

		Status struct {
			AllowedValues []string `json:"allowed_values"`
		} `json:"status"`

		ExpiresAt struct {
			MustBeFuture bool `json:"must_be_future"`
		} `json:"expires_at"`

		CreatedAt struct {
			MustNotBeFuture bool `json:"must_not_be_future"`
		} `json:"created_at"`

		RevokedAt struct {
			MustEqual int64 `json:"must_equal"`
		} `json:"revoked_at"`
	} `json:"grant_validation"`

	DefaultDecision string `json:"default_decision"`
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}

	return false
}

func (q queryServer) CheckAccess(
	ctx context.Context,
	req *types.QueryCheckAccessRequest,
) (*types.QueryCheckAccessResponse, error) {
	if req == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"request cannot be nil",
		)
	}

	subject := strings.TrimSpace(req.Subject)
	resource := strings.TrimSpace(req.Resource)
	action := strings.TrimSpace(req.Action)

	if subject == "" || resource == "" || action == "" {
		return nil, status.Error(
			codes.InvalidArgument,
			"subject, resource and action are required",
		)
	}

	deny := func(reason string) *types.QueryCheckAccessResponse {
		return &types.QueryCheckAccessResponse{
			Allowed: false,
			Reason:  reason,
		}
	}

	// Load Policy metadata.
	policy, err := q.k.Policy.Get(ctx, grantValidationPolicyID)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return deny("grant validation policy does not exist"), nil
		}

		return nil, status.Errorf(
			codes.Internal,
			"failed to get policy: %v",
			err,
		)
	}

	// Load Policy JSON content.
	content, err := q.k.PolicyContent.Get(ctx, grantValidationPolicyID)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return deny("grant validation policy content does not exist"), nil
		}

		return nil, status.Errorf(
			codes.Internal,
			"failed to get policy content: %v",
			err,
		)
	}

	// Verify Policy content hash.
	contentSum := sha256.Sum256([]byte(content))
	contentHash := hex.EncodeToString(contentSum[:])

	if !strings.EqualFold(
		strings.TrimSpace(policy.ContentHash),
		contentHash,
	) {
		return nil, status.Error(
			codes.Internal,
			"policy content hash verification failed",
		)
	}

	// Parse Policy JSON.
	var policyConfig grantValidationPolicy

	if err := json.Unmarshal([]byte(content), &policyConfig); err != nil {
		return nil, status.Errorf(
			codes.Internal,
			"invalid policy JSON: %v",
			err,
		)
	}

	// Validate Policy metadata and content consistency.
	if policyConfig.PolicyID != grantValidationPolicyID {
		return nil, status.Error(
			codes.Internal,
			"policy ID does not match policy metadata",
		)
	}

	if policyConfig.Version != policy.Version {
		return nil, status.Error(
			codes.Internal,
			"policy version does not match policy metadata",
		)
	}

	if policyConfig.DefaultDecision != "DENY" {
		return nil, status.Error(
			codes.Internal,
			"unsupported policy default decision",
		)
	}

	if len(policyConfig.GrantValidation.Action.AllowedValues) == 0 {
		return nil, status.Error(
			codes.Internal,
			"policy action allowed values cannot be empty",
		)
	}

	if len(policyConfig.GrantValidation.Status.AllowedValues) == 0 {
		return nil, status.Error(
			codes.Internal,
			"policy status allowed values cannot be empty",
		)
	}

	// Check subject requirement.
	if policyConfig.GrantValidation.Subject.Required && subject == "" {
		return deny("subject is required by policy"), nil
	}

	// Check subject identity.
	if policyConfig.GrantValidation.Subject.MustBeRegistered {
		identity, err := q.k.Identity.Get(ctx, subject)

		if err != nil {
			if errors.Is(err, collections.ErrNotFound) {
				return deny("subject identity does not exist"), nil
			}

			return nil, status.Errorf(
				codes.Internal,
				"failed to get subject identity: %v",
				err,
			)
		}

		if identity.Status != "ACTIVE" {
			return deny("subject identity is not active"), nil
		}
	}

	// Check resource requirement.
	if policyConfig.GrantValidation.Resource.Required && resource == "" {
		return deny("resource is required by policy"), nil
	}

	// Check resource existence.
	if policyConfig.GrantValidation.Resource.MustExist {
		if _, err := q.k.Resource.Get(ctx, resource); err != nil {
			if errors.Is(err, collections.ErrNotFound) {
				return deny("resource does not exist"), nil
			}

			return nil, status.Errorf(
				codes.Internal,
				"failed to get resource: %v",
				err,
			)
		}
	}

	// Check requested action against Policy.
	if !contains(
		policyConfig.GrantValidation.Action.AllowedValues,
		action,
	) {
		return deny("action is not allowed by policy"), nil
	}

	// Grantor stores the Cosmos account address.
	// Its admin permission is validated by GrantAccess through mustBeAdmin().
	if policyConfig.GrantValidation.Grantor.AuthorizedRole != "admin" {
		return nil, status.Error(
			codes.Internal,
			"unsupported grantor authorized role in policy",
		)
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	now := sdkCtx.BlockTime().Unix()

	response := deny("no valid grant found")

	// Find a Grant satisfying all Policy conditions.
	err = q.k.Grant.Walk(
		ctx,
		nil,
		func(_ string, grant types.Grant) (bool, error) {
			matches :=
				strings.TrimSpace(grant.Subject) == subject &&
					strings.TrimSpace(grant.Resource) == resource &&
					strings.TrimSpace(grant.Action) == action

			if !matches {
				return false, nil
			}

			// Check Grant status.
			if !contains(
				policyConfig.GrantValidation.Status.AllowedValues,
				grant.Status,
			) {
				return false, nil
			}

			// Check Grant expiration.
			// Check Grant expiration.
			if policyConfig.GrantValidation.ExpiresAt.MustBeFuture {
				if grant.ExpiresAt != 0 && grant.ExpiresAt <= now {
					return false, nil
				}
			}

			// Check Grant creation time.
			if policyConfig.GrantValidation.CreatedAt.MustNotBeFuture {
				if grant.CreatedAt > now {
					return false, nil
				}
			}

			// Check Grant revocation timestamp.
			if grant.RevokedAt !=
				policyConfig.GrantValidation.RevokedAt.MustEqual {
				return false, nil
			}

			// All Policy conditions are satisfied.
			response = &types.QueryCheckAccessResponse{
				Allowed: true,
				Reason:  "access granted",
				GrantId: grant.GrantId,
			}

			return true, nil
		},
	)

	if err != nil {
		return nil, status.Errorf(
			codes.Internal,
			"failed to check grants: %v",
			err,
		)
	}

	return response, nil
}
