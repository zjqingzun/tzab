package keeper_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"zerotrust/x/zt/keeper"
	"zerotrust/x/zt/types"
)

func TestMsgRecordAccess(t *testing.T) {
	f := initFixture(t)
	server := keeper.NewMsgServerImpl(f.keeper)

	// Register an active Gateway identity.
	gateway := newKeeperTestAddress(t, f, 4)
	gatewayPubKey := "gateway-public-key"

	err := f.keeper.Identity.Set(f.ctx, gateway, types.Identity{
		Did:    gateway,
		Pubkey: gatewayPubKey,
		Role:   "gateway",
		Status: "ACTIVE",
	})
	require.NoError(t, err)

	// Register a normal user identity.
	user := newKeeperTestAddress(t, f, 5)

	err = f.keeper.Identity.Set(f.ctx, user, types.Identity{
		Did:    user,
		Pubkey: "user-public-key",
		Role:   "user",
		Status: "ACTIVE",
	})
	require.NoError(t, err)

	t.Run("nil message", func(t *testing.T) {
		_, err := server.RecordAccess(f.ctx, nil)
		require.Error(t, err)
	})

	t.Run("missing required fields", func(t *testing.T) {
		_, err := server.RecordAccess(f.ctx, &types.MsgRecordAccess{
			Creator: gateway,
			Subject: user,
		})
		require.Error(t, err)
	})

	t.Run("invalid decision", func(t *testing.T) {
		_, err := server.RecordAccess(f.ctx, &types.MsgRecordAccess{
			Creator:  gateway,
			Subject:  user,
			Resource: "resource-1",
			Action:   "READ",
			Decision: "UNKNOWN",
		})
		require.Error(t, err)
	})

	t.Run("DENY requires reason", func(t *testing.T) {
		_, err := server.RecordAccess(f.ctx, &types.MsgRecordAccess{
			Creator:  gateway,
			Subject:  user,
			Resource: "resource-1",
			Action:   "READ",
			Decision: "DENY",
		})
		require.Error(t, err)
	})

	t.Run("invalid creator", func(t *testing.T) {
		_, err := server.RecordAccess(f.ctx, &types.MsgRecordAccess{
			Creator:  "invalid-address",
			Subject:  user,
			Resource: "resource-1",
			Action:   "READ",
			Decision: "ALLOW",
		})
		require.Error(t, err)
	})

	t.Run("unregistered gateway", func(t *testing.T) {
		unregisteredGateway := newKeeperTestAddress(t, f, 6)

		_, err := server.RecordAccess(f.ctx, &types.MsgRecordAccess{
			Creator:  unregisteredGateway,
			Subject:  user,
			Resource: "resource-1",
			Action:   "READ",
			Decision: "ALLOW",
		})

		require.Error(t, err)
	})

	t.Run("non-gateway signer", func(t *testing.T) {
		_, err := server.RecordAccess(f.ctx, &types.MsgRecordAccess{
			Creator:  user,
			Subject:  user,
			Resource: "resource-1",
			Action:   "READ",
			Decision: "ALLOW",
		})

		require.Error(t, err)
	})

	t.Run("inactive gateway", func(t *testing.T) {
		inactiveGateway := newKeeperTestAddress(t, f, 7)

		err := f.keeper.Identity.Set(f.ctx, inactiveGateway, types.Identity{
			Did:    inactiveGateway,
			Pubkey: "inactive-gateway-public-key",
			Role:   "gateway",
			Status: "REVOKED",
		})
		require.NoError(t, err)

		_, err = server.RecordAccess(f.ctx, &types.MsgRecordAccess{
			Creator:  inactiveGateway,
			Subject:  user,
			Resource: "resource-1",
			Action:   "READ",
			Decision: "ALLOW",
		})

		require.Error(t, err)
	})

	t.Run("invalid payload hash", func(t *testing.T) {
		_, err := server.RecordAccess(f.ctx, &types.MsgRecordAccess{
			Creator:     gateway,
			Subject:     user,
			Resource:    "resource-1",
			Action:      "READ",
			Decision:    "ALLOW",
			PayloadHash: "invalid-hash",
		})

		require.Error(t, err)
	})
}
