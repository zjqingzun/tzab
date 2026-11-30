
package keeper_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"zerotrust/x/zt/keeper"
	"zerotrust/x/zt/types"
)

func validPolicyContent(policyID, version string) string {
	return fmt.Sprintf(`{
		"policy_id": "%s",
		"version": "%s",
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
	}`, policyID, version)
}

func calculateContentHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func TestMsgCreatePolicy(t *testing.T) {
	f := initFixture(t)
	admin := newKeeperTestAddress(t, f, 5)

	params := types.DefaultParams()
	params.Admin = admin
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	server := keeper.NewMsgServerImpl(f.keeper)

	createPolicyServer, ok := server.(interface {
		CreatePolicy(context.Context, *types.MsgCreatePolicy) (*types.MsgCreatePolicyResponse, error)
	})
	require.True(t, ok)

	content := validPolicyContent("policy-1", "v1")
	validHash := calculateContentHash(content)

	t.Run("successful creation", func(t *testing.T) {
		res, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:     admin,
			PolicyId:    "policy-1",
			Version:     "v1",
			ContentHash: validHash,
			Content:     content,
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.True(t, res.Ok)

		// Verify Policy metadata.
		policy, err := f.keeper.Policy.Get(f.ctx, "policy-1")
		require.NoError(t, err)

		require.Equal(t, "policy-1", policy.PolicyId)
		require.Equal(t, "v1", policy.Version)
		require.Equal(t, validHash, policy.ContentHash)
		require.Equal(t, admin, policy.UpdatedBy)

		// Verify Policy JSON content.
		storedContent, err := f.keeper.PolicyContent.Get(f.ctx, "policy-1")
		require.NoError(t, err)
		require.Equal(t, content, storedContent)

		// Verify audit record.
		record, err := f.keeper.AuditRecord.Get(f.ctx, 0)
		require.NoError(t, err)
		require.Equal(t, "POLICY_CREATE", record.EventType)
	})

	t.Run("uppercase content hash is normalized", func(t *testing.T) {
		policyContent := validPolicyContent("policy-uppercase", "v1")
		hash := calculateContentHash(policyContent)

		res, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:     admin,
			PolicyId:    "policy-uppercase",
			Version:     "v1",
			ContentHash: strings.ToUpper(hash),
			Content:     policyContent,
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.True(t, res.Ok)

		policy, err := f.keeper.Policy.Get(f.ctx, "policy-uppercase")
		require.NoError(t, err)
		require.Equal(t, hash, policy.ContentHash)
	})

	t.Run("nil message", func(t *testing.T) {
		_, err := createPolicyServer.CreatePolicy(f.ctx, nil)
		require.Error(t, err)
	})

	t.Run("missing policy ID", func(t *testing.T) {
		policyContent := validPolicyContent("", "v1")

		_, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:     admin,
			Version:     "v1",
			ContentHash: calculateContentHash(policyContent),
			Content:     policyContent,
		})

		require.Error(t, err)
	})

	t.Run("missing version", func(t *testing.T) {
		policyContent := validPolicyContent("policy-missing-version", "")

		_, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:     admin,
			PolicyId:    "policy-missing-version",
			ContentHash: calculateContentHash(policyContent),
			Content:     policyContent,
		})

		require.Error(t, err)
	})

	t.Run("missing content hash", func(t *testing.T) {
		policyContent := validPolicyContent("policy-missing-hash", "v1")

		_, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:  admin,
			PolicyId: "policy-missing-hash",
			Version:  "v1",
			Content:  policyContent,
		})

		require.Error(t, err)
	})

	t.Run("missing content", func(t *testing.T) {
		_, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:     admin,
			PolicyId:    "policy-missing-content",
			Version:     "v1",
			ContentHash: validHash,
		})

		require.Error(t, err)
	})

	t.Run("invalid content hash length", func(t *testing.T) {
		policyContent := validPolicyContent("policy-invalid-length", "v1")

		_, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:     admin,
			PolicyId:    "policy-invalid-length",
			Version:     "v1",
			ContentHash: "abc123",
			Content:     policyContent,
		})

		require.Error(t, err)
	})

	t.Run("invalid content hash format", func(t *testing.T) {
		policyContent := validPolicyContent("policy-invalid-format", "v1")

		_, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:     admin,
			PolicyId:    "policy-invalid-format",
			Version:     "v1",
			ContentHash: strings.Repeat("z", 64),
			Content:     policyContent,
		})

		require.Error(t, err)
	})

	t.Run("content hash mismatch", func(t *testing.T) {
		policyContent := validPolicyContent("policy-hash-mismatch", "v1")

		_, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:     admin,
			PolicyId:    "policy-hash-mismatch",
			Version:     "v1",
			ContentHash: strings.Repeat("a", 64),
			Content:     policyContent,
		})

		require.Error(t, err)
	})

	t.Run("invalid JSON content", func(t *testing.T) {
		invalidContent := `{"policy_id": "policy-invalid-json",`

		_, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:     admin,
			PolicyId:    "policy-invalid-json",
			Version:     "v1",
			ContentHash: calculateContentHash(invalidContent),
			Content:     invalidContent,
		})

		require.Error(t, err)
	})

	t.Run("invalid creator", func(t *testing.T) {
		policyContent := validPolicyContent("policy-invalid-creator", "v1")

		_, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:     "invalid-address",
			PolicyId:    "policy-invalid-creator",
			Version:     "v1",
			ContentHash: calculateContentHash(policyContent),
			Content:     policyContent,
		})

		require.Error(t, err)
	})

	t.Run("non-admin cannot create policy", func(t *testing.T) {
		other := newKeeperTestAddress(t, f, 6)
		policyContent := validPolicyContent("policy-unauthorized", "v1")

		_, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:     other,
			PolicyId:    "policy-unauthorized",
			Version:     "v1",
			ContentHash: calculateContentHash(policyContent),
			Content:     policyContent,
		})

		require.Error(t, err)
		require.Contains(t, err.Error(), "not admin")
	})

	t.Run("duplicate policy", func(t *testing.T) {
		policyContent := validPolicyContent("policy-1", "v2")

		_, err := createPolicyServer.CreatePolicy(f.ctx, &types.MsgCreatePolicy{
			Creator:     admin,
			PolicyId:    "policy-1",
			Version:     "v2",
			ContentHash: calculateContentHash(policyContent),
			Content:     policyContent,
		})

		require.Error(t, err)
		require.Contains(t, err.Error(), "already exists")
	})
}
