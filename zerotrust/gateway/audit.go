
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"time"
)

type AuditRecord struct {
	Subject     string    `json:"subject"`
	Resource    string    `json:"resource"`
	Action      string    `json:"action"`
	Decision    string    `json:"decision"`
	Reason      string    `json:"reason"`
	PayloadHash string    `json:"payload_hash"`
	Timestamp   time.Time `json:"timestamp"`
}

type txBroadcastResponse struct {
	TxHash string `json:"txhash"`
	Code   uint32 `json:"code"`
	RawLog string `json:"raw_log"`
}

func recordAudit(
	subject string,
	resource string,
	action string,
	decision string,
	reason string,
	payload any,
) error {
	// 1. Generate SHA-256 hash from payload.
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal audit payload: %w", err)
	}

	hash := sha256.Sum256(rawPayload)
	payloadHash := hex.EncodeToString(hash[:])

	// 2. Load CLI configuration.
	binary := os.Getenv("ZEROTRUSTD_BIN")
	if binary == "" {
		binary = "zerotrustd"
	}

	keyName := os.Getenv("GATEWAY_KEY_NAME")
	if keyName == "" {
		keyName = "gateway"
	}

	keyringBackend := os.Getenv("KEYRING_BACKEND")
	if keyringBackend == "" {
		keyringBackend = "test"
	}

	chainID := os.Getenv("CHAIN_ID")
	if chainID == "" {
		chainID = "zerotrust"
	}

	node := os.Getenv("CHAIN_RPC_ADDR")
	if node == "" {
		node = "tcp://localhost:26657"
	}

	// 3. Build record-access transaction.
	args := []string{
		"tx", "zt", "record-access",
		subject,
		resource,
		action,
		decision,
		reason,
		payloadHash,
		"--from", keyName,
		"--keyring-backend", keyringBackend,
		"--chain-id", chainID,
		"--node", node,
		"--broadcast-mode", "sync",
		"--yes",
		"--output", "json",
	}

	if gas := os.Getenv("CHAIN_TX_GAS"); gas != "" {
		args = append(args, "--gas", gas)
	}

	if fees := os.Getenv("CHAIN_TX_FEES"); fees != "" {
		args = append(args, "--fees", fees)
	}

	// 4. Execute transaction with timeout.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	cmd := exec.CommandContext(ctx, binary, args...)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf(
			"broadcast audit transaction: %w: %s",
			err,
			stderr.String(),
		)
	}

	// 5. Parse transaction response.
	var response txBroadcastResponse
	if err := json.Unmarshal(output, &response); err != nil {
		return fmt.Errorf(
			"parse transaction response: %w: %s",
			err,
			string(output),
		)
	}

	// 6. Check transaction result.
	if response.Code != 0 {
		return fmt.Errorf(
			"audit transaction rejected: code=%d, log=%s",
			response.Code,
			response.RawLog,
		)
	}

	if response.TxHash == "" {
		return fmt.Errorf("audit transaction returned empty tx hash")
	}

	log.Printf(
		"Audit transaction submitted: tx_hash=%s",
		response.TxHash,
	)

	return nil
}
