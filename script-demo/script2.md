# Hướng dẫn kiểm thử cập nhật chính sách (Policy Update) ZeroTrust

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
```

## 5. Register Resource

```bash
zerotrustd tx zt register-resource doc-001 confidential \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  --gas auto --yes
```

## 6. Create Initial Policy (ALLOW READ)

```bash
CONTENT="$(cat ../policy-example.json)"
CONTENT_HASH=$(printf '%s' "$CONTENT" | sha256sum | awk '{print $1}')

zerotrustd tx zt create-policy \
  GRANT_VALIDATION 1.0 "$CONTENT_HASH" "$CONTENT" \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  --gas auto --yes
```

## 7. Grant Access

```bash
zerotrustd tx zt grant-access \
  grant-001 did:zt:user001 doc-001 read 0 \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  --gas auto --yes
```

## 8. Verify Initial Access

```bash
zerotrustd query zt check-access did:zt:user001 doc-001 read
```

## 9. Client Access - Expected HTTP 200

```bash
go run . \
  --gateway http://localhost:8080 \
  --did did:zt:user001 \
  --resource doc-001 \
  --action read \
  --method GET \
  --path /documents/doc-001
```

## 10. Update Policy (DENY READ)

```bash
CONTENT="$(cat ../policy-deny.json)"
CONTENT_HASH=$(printf '%s' "$CONTENT" | sha256sum | awk '{print $1}')

zerotrustd tx zt update-policy \
  GRANT_VALIDATION 2.0 "$CONTENT_HASH" "$CONTENT" \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  --gas auto --yes
```

## 11. Verify Updated Policy

```bash
zerotrustd query zt get-policy GRANT_VALIDATION
```

## 12. Check Access Again - Expected allowed: false

```bash
zerotrustd query zt check-access did:zt:user001 doc-001 read
```

## 13. Client Access - Expected HTTP 403

```bash
go run . \
  --gateway http://localhost:8080 \
  --did did:zt:user001 \
  --resource doc-001 \
  --action read \
  --method GET \
  --path /documents/doc-001
```

## 14. Verify Audit Records

```bash
zerotrustd query zt list-audit-record
zerotrustd query zt verify-chain 1 10
```
