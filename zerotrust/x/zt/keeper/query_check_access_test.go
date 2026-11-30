
package keeper_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"zerotrust/x/zt/keeper"
	"zerotrust/x/zt/types"
)

const testGrantValidationPolicyID = "GRANT_VALIDATION"

func checkAccessTestPolicyContent() string {
	return `{
		"policy_id": "GRANT_VALIDATION",
		"version": "v1",
		"grant_validation": {
			"subject": {
				"required": true,
				"must_be_registered": true
			},
			"resource": {
				"required": true,
				"must_exist": true
			},
			"action": {
				"allowed_values": ["read", "write"]
			},
			"grantor": {
				"authorized_role": "admin"
			},
			"status": {
				"allowed_values": ["ACTIVE"]
			},
			"expires_at": {
				"must_be_future": true
			},
			"created_at": {
				"must_not_be_future": true
			},
			"revoked_at": {
				"must_equal": 0
			}
		},
		"default_decision": "DENY"
	}`
}

func checkAccessTestHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func setupCheckAccessPolicy(t *testing.T, f *fixture) {
	t.Helper()

	content := checkAccessTestPolicyContent()

	require.NoError(t, f.keeper.Policy.Set(
		f.ctx,
		testGrantValidationPolicyID,
		types.Policy{
			PolicyId:    testGrantValidationPolicyID,
			Version:     "v1",
			ContentHash: checkAccessTestHash(content),
		},
	))

	require.NoError(t, f.keeper.PolicyContent.Set(
		f.ctx,
		testGrantValidationPolicyID,
		content,
	))
}

func TestQueryCheckAccess(t *testing.T) {
	f := initFixture(t)
	server := keeper.NewQueryServerImpl(f.keeper)

	setupCheckAccessPolicy(t, f)

	sdkCtx := sdk.UnwrapSDKContext(f.ctx)
	now := sdkCtx.BlockTime().Unix()

	// Prepare identity and resource.
	require.NoError(t, f.keeper.Identity.Set(f.ctx, "did:alice", types.Identity{
		Did:    "did:alice",
		Pubkey: "alice-public-key",
		Role:   "USER",
		Status: "ACTIVE",
	}))

	require.NoError(t, f.keeper.Resource.Set(f.ctx, "resource-1", types.Resource{
		ResourceId:     "resource-1",
		Owner:          "owner",
		Classification: "CONFIDENTIAL",
	}))

	t.Run("nil request", func(t *testing.T) {
		_, err := server.CheckAccess(f.ctx, nil)
		require.Error(t, err)
	})

	t.Run("missing required fields", func(t *testing.T) {
		_, err := server.CheckAccess(f.ctx, &types.QueryCheckAccessRequest{
			Subject: "did:alice",
		})

		require.Error(t, err)
	})

	t.Run("identity does not exist", func(t *testing.T) {
		res, err := server.CheckAccess(f.ctx, &types.QueryCheckAccessRequest{
			Subject:  "did:unknown",
			Resource: "resource-1",
			Action:   "read",
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.False(t, res.Allowed)
		require.Equal(t, "subject identity does not exist", res.Reason)
	})

	t.Run("resource does not exist", func(t *testing.T) {
		res, err := server.CheckAccess(f.ctx, &types.QueryCheckAccessRequest{
			Subject:  "did:alice",
			Resource: "unknown-resource",
			Action:   "read",
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.False(t, res.Allowed)
		require.Equal(t, "resource does not exist", res.Reason)
	})

	t.Run("identity is inactive", func(t *testing.T) {
		require.NoError(t, f.keeper.Identity.Set(f.ctx, "did:inactive", types.Identity{
			Did:    "did:inactive",
			Pubkey: "inactive-key",
			Role:   "USER",
			Status: "INACTIVE",
		}))

		res, err := server.CheckAccess(f.ctx, &types.QueryCheckAccessRequest{
			Subject:  "did:inactive",
			Resource: "resource-1",
			Action:   "read",
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.False(t, res.Allowed)
		require.Equal(t, "subject identity is not active", res.Reason)
	})

	t.Run("action is not allowed by policy", func(t *testing.T) {
		res, err := server.CheckAccess(f.ctx, &types.QueryCheckAccessRequest{
			Subject:  "did:alice",
			Resource: "resource-1",
			Action:   "delete",
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.False(t, res.Allowed)
		require.Equal(t, "action is not allowed by policy", res.Reason)
	})

	t.Run("no valid grant", func(t *testing.T) {
		res, err := server.CheckAccess(f.ctx, &types.QueryCheckAccessRequest{
			Subject:  "did:alice",
			Resource: "resource-1",
			Action:   "read",
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.False(t, res.Allowed)
		require.Equal(t, "no valid grant found", res.Reason)
	})

	t.Run("valid grant allows access", func(t *testing.T) {
		require.NoError(t, f.keeper.Grant.Set(f.ctx, "grant-1", types.Grant{
			GrantId:   "grant-1",
			Subject:   "did:alice",
			Resource:  "resource-1",
			Action:    "read",
			Status:    "ACTIVE",
			ExpiresAt: now + 3600,
			CreatedAt: now,
			RevokedAt: 0,
		}))

		res, err := server.CheckAccess(f.ctx, &types.QueryCheckAccessRequest{
			Subject:  "did:alice",
			Resource: "resource-1",
			Action:   "read",
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.True(t, res.Allowed)
		require.Equal(t, "access granted", res.Reason)
		require.Equal(t, "grant-1", res.GrantId)
	})

	t.Run("expired grant denies access", func(t *testing.T) {
		require.NoError(t, f.keeper.Grant.Set(f.ctx, "grant-expired", types.Grant{
			GrantId:   "grant-expired",
			Subject:   "did:alice",
			Resource:  "resource-1",
			Action:    "write",
			Status:    "ACTIVE",
			ExpiresAt: now - 1,
			CreatedAt: now,
			RevokedAt: 0,
		}))

		res, err := server.CheckAccess(f.ctx, &types.QueryCheckAccessRequest{
			Subject:  "did:alice",
			Resource: "resource-1",
			Action:   "write",
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.False(t, res.Allowed)
		require.Equal(t, "no valid grant found", res.Reason)
	})

	t.Run("grant without expiration denies access", func(t *testing.T) {
		require.NoError(t, f.keeper.Grant.Set(f.ctx, "grant-no-expiry", types.Grant{
			GrantId:   "grant-no-expiry",
			Subject:   "did:alice",
			Resource:  "resource-1",
			Action:    "write",
			Status:    "ACTIVE",
			ExpiresAt: 0,
			CreatedAt: now,
			RevokedAt: 0,
		}))

		res, err := server.CheckAccess(f.ctx, &types.QueryCheckAccessRequest{
			Subject:  "did:alice",
			Resource: "resource-1",
			Action:   "write",
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.False(t, res.Allowed)
		require.Equal(t, "no valid grant found", res.Reason)
	})

	t.Run("revoked grant denies access", func(t *testing.T) {
		require.NoError(t, f.keeper.Grant.Set(f.ctx, "grant-revoked", types.Grant{
			GrantId:   "grant-revoked",
			Subject:   "did:alice",
			Resource:  "resource-1",
			Action:    "write",
			Status:    "REVOKED",
			ExpiresAt: now + 3600,
			CreatedAt: now,
			RevokedAt: now,
		}))

		res, err := server.CheckAccess(f.ctx, &types.QueryCheckAccessRequest{
			Subject:  "did:alice",
			Resource: "resource-1",
			Action:   "write",
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.False(t, res.Allowed)
		require.Equal(t, "no valid grant found", res.Reason)
	})

	t.Run("grant created in the future denies access", func(t *testing.T) {
		require.NoError(t, f.keeper.Grant.Set(f.ctx, "grant-future", types.Grant{
			GrantId:   "grant-future",
			Subject:   "did:alice",
			Resource:  "resource-1",
			Action:    "write",
			Status:    "ACTIVE",
			ExpiresAt: now + 3600,
			CreatedAt: now + 3600,
			RevokedAt: 0,
		}))

		res, err := server.CheckAccess(f.ctx, &types.QueryCheckAccessRequest{
			Subject:  "did:alice",
			Resource: "resource-1",
			Action:   "write",
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.False(t, res.Allowed)
		require.Equal(t, "no valid grant found", res.Reason)
	})

	t.Run("policy content hash mismatch", func(t *testing.T) {
		content := checkAccessTestPolicyContent()

		policy, err := f.keeper.Policy.Get(f.ctx, testGrantValidationPolicyID)
		require.NoError(t, err)

		policy.ContentHash = strings.Repeat("a", 64)

		require.NoError(t, f.keeper.Policy.Set(
			f.ctx,
			testGrantValidationPolicyID,
			policy,
		))

		_, err = server.CheckAccess(f.ctx, &types.QueryCheckAccessRequest{
			Subject:  "did:alice",
			Resource: "resource-1",
			Action:   "read",
		})

		require.Error(t, err)

		// Restore valid hash for other tests.
		policy.ContentHash = checkAccessTestHash(content)

		require.NoError(t, f.keeper.Policy.Set(
			f.ctx,
			testGrantValidationPolicyID,
			policy,
		))
	})
}
