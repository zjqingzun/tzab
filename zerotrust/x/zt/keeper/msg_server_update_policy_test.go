
package keeper_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"zerotrust/x/zt/keeper"
	"zerotrust/x/zt/types"
)

func updatePolicyTestContent(policyID, version string) string {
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

func updatePolicyTestHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func TestMsgUpdatePolicy(t *testing.T) {
	f := initFixture(t)
	admin := newKeeperTestAddress(t, f, 7)

	params := types.DefaultParams()
	params.Admin = admin
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	server := keeper.NewMsgServerImpl(f.keeper)

	initialContent := updatePolicyTestContent("policy-1", "v1")
	initialHash := updatePolicyTestHash(initialContent)

	require.NoError(t, f.keeper.Policy.Set(f.ctx, "policy-1", types.Policy{
		PolicyId:    "policy-1",
		Version:     "v1",
		ContentHash: initialHash,
		UpdatedBy:   admin,
	}))

	require.NoError(t, f.keeper.PolicyContent.Set(
		f.ctx,
		"policy-1",
		initialContent,
	))

	t.Run("successful update", func(t *testing.T) {
		content := updatePolicyTestContent("policy-1", "v2")
		contentHash := updatePolicyTestHash(content)

		res, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator:     admin,
			PolicyId:    "policy-1",
			Version:     "v2",
			ContentHash: contentHash,
			Content:     content,
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.True(t, res.Ok)

		// Verify Policy metadata.
		policy, err := f.keeper.Policy.Get(f.ctx, "policy-1")
		require.NoError(t, err)

		require.Equal(t, "policy-1", policy.PolicyId)
		require.Equal(t, "v2", policy.Version)
		require.Equal(t, contentHash, policy.ContentHash)
		require.Equal(t, admin, policy.UpdatedBy)

		// Verify Policy JSON content.
		storedContent, err := f.keeper.PolicyContent.Get(f.ctx, "policy-1")
		require.NoError(t, err)
		require.Equal(t, content, storedContent)

		// Verify audit record.
		record, err := f.keeper.AuditRecord.Get(f.ctx, 0)
		require.NoError(t, err)
		require.Equal(t, "POLICY_UPDATE", record.EventType)
	})

	t.Run("uppercase content hash is normalized", func(t *testing.T) {
		content := updatePolicyTestContent("policy-1", "v3")
		hash := updatePolicyTestHash(content)

		res, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator:     admin,
			PolicyId:    "policy-1",
			Version:     "v3",
			ContentHash: strings.ToUpper(hash),
			Content:     content,
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		require.True(t, res.Ok)

		policy, err := f.keeper.Policy.Get(f.ctx, "policy-1")
		require.NoError(t, err)
		require.Equal(t, hash, policy.ContentHash)

		storedContent, err := f.keeper.PolicyContent.Get(f.ctx, "policy-1")
		require.NoError(t, err)
		require.Equal(t, content, storedContent)
	})

	t.Run("nil message", func(t *testing.T) {
		_, err := server.UpdatePolicy(f.ctx, nil)
		require.Error(t, err)
	})

	t.Run("missing policy ID", func(t *testing.T) {
		content := updatePolicyTestContent("", "v4")

		_, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator:     admin,
			Version:     "v4",
			ContentHash: updatePolicyTestHash(content),
			Content:     content,
		})

		require.Error(t, err)
	})

	t.Run("missing version", func(t *testing.T) {
		content := updatePolicyTestContent("policy-1", "")

		_, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator:     admin,
			PolicyId:    "policy-1",
			ContentHash: updatePolicyTestHash(content),
			Content:     content,
		})

		require.Error(t, err)
	})

	t.Run("missing content hash", func(t *testing.T) {
		content := updatePolicyTestContent("policy-1", "v4")

		_, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator: admin,
			PolicyId: "policy-1",
			Version:  "v4",
			Content:  content,
		})

		require.Error(t, err)
	})

	t.Run("missing content", func(t *testing.T) {
		_, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator:     admin,
			PolicyId:    "policy-1",
			Version:     "v4",
			ContentHash: strings.Repeat("a", 64),
		})

		require.Error(t, err)
	})

	t.Run("invalid content hash length", func(t *testing.T) {
		content := updatePolicyTestContent("policy-1", "v4")

		_, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator:     admin,
			PolicyId:    "policy-1",
			Version:     "v4",
			ContentHash: "abc123",
			Content:     content,
		})

		require.Error(t, err)
	})

	t.Run("invalid content hash format", func(t *testing.T) {
		content := updatePolicyTestContent("policy-1", "v4")

		_, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator:     admin,
			PolicyId:    "policy-1",
			Version:     "v4",
			ContentHash: strings.Repeat("z", 64),
			Content:     content,
		})

		require.Error(t, err)
	})

	t.Run("content hash mismatch", func(t *testing.T) {
		content := updatePolicyTestContent("policy-1", "v4")

		_, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator:     admin,
			PolicyId:    "policy-1",
			Version:     "v4",
			ContentHash: strings.Repeat("a", 64),
			Content:     content,
		})

		require.Error(t, err)
	})

	t.Run("invalid JSON content", func(t *testing.T) {
		content := `{"policy_id": "policy-1",`

		_, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator:     admin,
			PolicyId:    "policy-1",
			Version:     "v4",
			ContentHash: updatePolicyTestHash(content),
			Content:     content,
		})

		require.Error(t, err)
	})

	t.Run("invalid creator", func(t *testing.T) {
		content := updatePolicyTestContent("policy-1", "v4")

		_, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator:     "invalid-address",
			PolicyId:    "policy-1",
			Version:     "v4",
			ContentHash: updatePolicyTestHash(content),
			Content:     content,
		})

		require.Error(t, err)
	})

	t.Run("non-admin cannot update policy", func(t *testing.T) {
		other := newKeeperTestAddress(t, f, 8)
		content := updatePolicyTestContent("policy-1", "v4")

		_, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator:     other,
			PolicyId:    "policy-1",
			Version:     "v4",
			ContentHash: updatePolicyTestHash(content),
			Content:     content,
		})

		require.Error(t, err)
		require.Contains(t, err.Error(), "not admin")
	})

	t.Run("policy does not exist", func(t *testing.T) {
		content := updatePolicyTestContent("unknown-policy", "v1")

		_, err := server.UpdatePolicy(f.ctx, &types.MsgUpdatePolicy{
			Creator:     admin,
			PolicyId:    "unknown-policy",
			Version:     "v1",
			ContentHash: updatePolicyTestHash(content),
			Content:     content,
		})

		require.Error(t, err)
		require.Contains(t, err.Error(), "does not exist")
	})
}
