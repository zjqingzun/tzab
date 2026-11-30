# Zero Trust System – Testing Guide

## 1. Overview

Client được sử dụng để kiểm thử quy trình xác thực và phân quyền truy cập thông qua Zero Trust Gateway.

Các chức năng chính:

- Tạo cặp khóa Ed25519 (Public Key và Private Key).
- Ký request bằng Private Key.
- Xác thực Identity thông qua DID.
- Kiểm tra quyền truy cập thông qua Blockchain.
- Ghi nhận Access Event vào Blockchain thông qua Audit Record.
- Kiểm thử cấp quyền và thu hồi quyền truy cập.

## 2. Project Structure

```text
client/
├── go.mod
├── main.go
├── models.go
├── private.key
└── public.key
```

Lưu ý:

- `private.key`: Khóa bí mật được Client sử dụng để ký request.
- `public.key`: Khóa công khai được đăng ký lên Blockchain.
- Hai file key được tạo khi chạy Client lần đầu và không được commit lên GitHub.

## 3. Prerequisites

- Go đã được cài đặt.
- Ignite CLI đã được cài đặt.
- Zero Trust Blockchain đã được khởi chạy.
- Zero Trust Gateway đã được khởi chạy.
- Có tài khoản Admin và Gateway trên Blockchain.
- Có Resource đã được đăng ký trên Blockchain.

## 4. Start Blockchain

### 4.1. Configure Local Blockchain

Tại thư mục root của project, tạo file cấu hình riêng:

```bash
cp config.yml config.local.yml
```

Trong `config.local.yml`, khai báo các tài khoản kiểm thử:

```yaml
accounts:
  - name: admin
    mnemonic: "<ADMIN_MNEMONIC>"
    coins:
      - 20000token
      - 200000000stake

  - name: gateway
    mnemonic: "<GATEWAY_MNEMONIC>"
    coins:
      - 100000000stake

genesis:
  app_state:
    zt:
      params:
        admin: "<ADMIN_BLOCKCHAIN_ADDRESS>"
        gateway: "<GATEWAY_BLOCKCHAIN_ADDRESS>"
        maxLogBatch: "100"
```

Lưu ý bảo mật:

- Không commit `config.local.yml` lên Git.
- Không chia sẻ mnemonic hoặc Private Key.
- Địa chỉ trong `genesis.app_state.zt.params` phải khớp với tài khoản tương ứng.

### 4.2. Start Chain

Tại thư mục root của project:

```bash
ignite cosmos chain serve -c config.local.yml
```

Nếu Blockchain đã được khởi tạo trước đó, thay đổi mnemonic trong file config không tự động thay đổi tài khoản của genesis hiện tại. Cần bảo đảm mnemonic và địa chỉ đang sử dụng khớp với chain hiện tại.

## 5. Start Zero Trust Gateway

Mở terminal mới:

```bash
cd zerotrust/gateway
go run .
```

Gateway mặc định chạy tại:

```text
http://localhost:8080
```

## 6. Generate Client Keys

Mở terminal mới:

```bash
cd zerotrust/client
```

Chạy Client lần đầu:

```bash
go run . \
  --gateway http://localhost:8080 \
  --did did:zt:user001 \
  --resource doc-001 \
  --action read \
  --method GET \
  --path /documents/doc-001
```

Client tạo cặp khóa:

```text
private.key
public.key
```

Lưu ý:

- Giữ nguyên hai file key để sử dụng cho các lần kiểm thử tiếp theo.
- Không chia sẻ `private.key`.
- Nếu chương trình vừa tạo key vừa gửi request, request đầu tiên có thể chưa được cấp quyền và bị từ chối. Đây là điều bình thường trước khi hoàn tất đăng ký Identity và Grant.

## 7. Register Identity

### 7.1. Register User Identity

Lấy Public Key:

```bash
PUBKEY=$(cat public.key)
```

Đăng ký Identity bằng tài khoản Admin:

```bash
zerotrustd tx zt register-identity \
  "did:zt:user001" \
  "$PUBKEY" \
  "employee" \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  -y
```

Kiểm tra Identity:

```bash
zerotrustd query zt get-identity did:zt:user001
```

Kết quả mong đợi:

- DID: `did:zt:user001`
- Role: `employee`
- Status: `ACTIVE`

## 8. Register Resource

Admin đăng ký Resource:

```bash
zerotrustd tx zt register-resource doc-001 confidential \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  --gas auto \
  --gas-adjustment 1.5 \
  --yes
```

Kiểm tra Resource:

```bash
zerotrustd query zt get-resource doc-001
```

Kết quả mong đợi:

- Resource ID: `doc-001`
- Classification: `confidential`

## 9. Create Policy

Policy định nghĩa các điều kiện mà PDP sử dụng để đánh giá quyền truy cập.

Sử dụng file `policy-example.json`.

### 9.1. Calculate Content Hash

```bash
CONTENT="$(cat ../policy-example.json)"

CONTENT_HASH=$(printf '%s' "$CONTENT" | sha256sum | awk '{print $1}')

echo "$CONTENT_HASH"
```

Lưu ý: Tính hash trên chính chuỗi `CONTENT` được truyền vào transaction để bảo đảm hash khớp với nội dung được lưu trên Blockchain.

### 9.2. Create Policy

```bash
zerotrustd tx zt create-policy \
  GRANT_VALIDATION \
  1.0 \
  "$CONTENT_HASH" \
  "$CONTENT" \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  --gas auto \
  --yes
```

### 9.3. Verify Policy

```bash
zerotrustd query zt get-policy GRANT_VALIDATION
```

Kiểm tra danh sách Policy:

```bash
zerotrustd query zt list-policy
```

Policy ID phải là `GRANT_VALIDATION`, tương ứng với Policy ID được sử dụng trong `CheckAccess`.

## 10. Grant Access

Admin cấp quyền đọc Resource `doc-001` cho User:

```bash
zerotrustd tx zt grant-access \
  grant-001 \
  did:zt:user001 \
  doc-001 \
  read \
  0 \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  --gas auto \
  --gas-adjustment 1.5 \
  --yes
```

Kiểm tra Grant:

```bash
zerotrustd query zt get-grant grant-001
```

Kiểm tra quyền truy cập thông qua PDP:

```bash
zerotrustd query zt check-access \
  did:zt:user001 \
  doc-001 \
  read
```

Kết quả mong đợi:

```text
allowed: true
```

## 11. Send Access Request

Sau khi Identity, Resource, Policy và Grant đã được đăng ký, chạy lại Client:

```bash
go run . \
  --gateway http://localhost:8080 \
  --did did:zt:user001 \
  --resource doc-001 \
  --action read \
  --method GET \
  --path /documents/doc-001
```

Gateway thực hiện:

1. Nhận Access Request từ Client.
2. Xác thực chữ ký Ed25519.
3. Xác thực Identity thông qua DID.
4. Gọi PDP để kiểm tra quyền truy cập trên Blockchain.
5. Ghi nhận Audit Record.
6. Cho phép hoặc từ chối request.
7. Forward request đến Protected Resource nếu được phép.

Kết quả mong đợi:

```text
HTTP 200 OK
```

Client được phép truy cập Resource `doc-001`.

## 12. Revoke Access

Admin thu hồi quyền truy cập:

```bash
zerotrustd tx zt revoke-access \
  grant-001 \
  "manual revocation" \
  --from admin \
  --chain-id zerotrust \
  --keyring-backend test \
  --gas auto \
  --gas-adjustment 1.5 \
  --yes
```

Kiểm tra lại Grant:

```bash
zerotrustd query zt get-grant grant-001
```

Kiểm tra quyền truy cập:

```bash
zerotrustd query zt check-access \
  did:zt:user001 \
  doc-001 \
  read
```

Kết quả mong đợi:

```text
allowed: false
```

Gửi lại request từ Client:

```bash
go run . \
  --gateway http://localhost:8080 \
  --did did:zt:user001 \
  --resource doc-001 \
  --action read \
  --method GET \
  --path /documents/doc-001
```

Kết quả mong đợi:

```text
HTTP 403 Forbidden
```

## 13. Test Record Access Authorization

Phần này kiểm tra quyền của Gateway khi ghi Audit Record trực tiếp lên Blockchain.

### 13.1. Prepare Test Data

Lấy địa chỉ tài khoản Bob:

```bash
U1=$(zerotrustd keys show bob -a --keyring-backend test)
```

Tạo Payload Hash:

```bash
PAYLOAD_HASH=$(printf "test-payload" | sha256sum | awk '{print $1}')
```

### 13.2. Gateway Records Access

Gửi transaction bằng tài khoản Gateway:

```bash
zerotrustd tx zt record-access \
  "$U1" \
  db-finance \
  write \
  ALLOW \
  "Access granted" \
  "$PAYLOAD_HASH" \
  --from gateway \
  --keyring-backend test \
  --chain-id zerotrust \
  -y
```

Kết quả mong đợi: Transaction thành công và tạo Audit Record.

### 13.3. Unauthorized Record Access

Thử gửi transaction bằng tài khoản Bob:

```bash
zerotrustd tx zt record-access \
  "$U1" \
  db-finance \
  write \
  ALLOW \
  "Access granted" \
  "$PAYLOAD_HASH" \
  --from bob \
  --keyring-backend test \
  --chain-id zerotrust \
  -y
```

Kết quả mong đợi: Transaction bị từ chối vì Bob không có quyền Gateway để ghi Audit Record.

## 14. Verify Audit Records

Xem danh sách Audit Record:

```bash
zerotrustd query zt list-audit-record
```

Xem một Audit Record cụ thể:

```bash
zerotrustd query zt get-audit-record <ID>
```

Kiểm tra tính toàn vẹn của Audit Chain:

```bash
zerotrustd query zt verify-chain 1 10
```

Thay `1` và `10` bằng phạm vi Audit ID cần kiểm tra.

Các sự kiện cần kiểm tra:

- Identity registration.
- Resource registration.
- Policy creation.
- Access grant.
- Access allowed.
- Access denied.
- Access revoke.
- Gateway record access.
