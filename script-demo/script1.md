# Hướng dẫn chạy và kiểm thử hệ thống ZeroTrust

## 1. Start Blockchain (Terminal 1)
```bash
ignite cosmos chain serve -c config.local.yml
```

## 2. Start Gateway (Terminal 2)
```bash
cd zerotrust/gateway
go run .
```

## 3. Generate Client Key Pair (Terminal 3)
```bash
cd zerotrust/client

go run . \
  --gateway http://localhost:8080 \
  --did did:zt:user001 \
  --resource doc-001 \
  --action read \
  --method GET \
  --path /documents/doc-001
```

## 4. Register Identity
```bash
PUBKEY=$(cat public.key)

zerotrustd tx zt register-identity \
  did:zt:user001 "$PUBKEY" employee \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test -y

zerotrustd query zt get-identity did:zt:user001
```

## 5. Register Resource
```bash
zerotrustd tx zt register-resource doc-001 confidential \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  --gas auto --yes

zerotrustd query zt get-resource doc-001
```

## 6. Create Policy
```bash
CONTENT="$(cat ../policy-example.json)"
CONTENT_HASH=$(printf '%s' "$CONTENT" | sha256sum | awk '{print $1}')

zerotrustd tx zt create-policy \
  GRANT_VALIDATION 1.0 "$CONTENT_HASH" "$CONTENT" \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  --gas auto --yes

zerotrustd query zt get-policy GRANT_VALIDATION
```

## 7. Grant Access
```bash
zerotrustd tx zt grant-access \
  grant-001 did:zt:user001 doc-001 read 0 \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  --gas auto --yes

zerotrustd query zt check-access did:zt:user001 doc-001 read
```

## 8. Client Access - Expected HTTP 200
```bash
go run . \
  --gateway http://localhost:8080 \
  --did did:zt:user001 \
  --resource doc-001 \
  --action read \
  --method GET \
  --path /documents/doc-001
```

## 9. Revoke Access
```bash
zerotrustd tx zt revoke-access \
  grant-001 "manual revocation" \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  --gas auto --yes

zerotrustd query zt check-access did:zt:user001 doc-001 read
```

## 10. Client Access - Expected HTTP 403
```bash
go run . \
  --gateway http://localhost:8080 \
  --did did:zt:user001 \
  --resource doc-001 \
  --action read \
  --method GET \
  --path /documents/doc-001
```

## 11. Gateway Records Access - Expected SUCCESS
```bash
U1=$(zerotrustd keys show bob -a --keyring-backend test)
PAYLOAD_HASH=$(printf "test-payload" | sha256sum | awk '{print $1}')

zerotrustd tx zt record-access \
  "$U1" db-finance write ALLOW \
  "Access granted" "$PAYLOAD_HASH" \
  --from gateway \
  --keyring-backend test \
  --chain-id zerotrust -y
```

## 12. Unauthorized Record Access - Expected REJECTED
```bash
zerotrustd tx zt record-access \
  "$U1" db-finance write ALLOW \
  "Access granted" "$PAYLOAD_HASH" \
  --from bob \
  --keyring-backend test \
  --chain-id zerotrust -y
```

## 13. Verify Audit Records
```bash
zerotrustd query zt list-audit-record
zerotrustd query zt verify-chain 1 10
```
