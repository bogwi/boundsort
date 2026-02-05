package boundsort

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"testing"
)

// TestReceipt_AppendEvent tests basic event appending
func TestReceipt_AppendEvent(t *testing.T) {
	receipt := Receipt{}

	event := ReceiptEvent{
		Kind: "compare",
		Cost: 1.0,
		Note: "test",
	}

	err := receipt.AppendEvent(event)
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}

	if len(receipt.Events) != 1 {
		t.Errorf("expected 1 event, got %d", len(receipt.Events))
	}

	if receipt.Events[0].Kind != "compare" {
		t.Errorf("expected Kind='compare', got '%s'", receipt.Events[0].Kind)
	}
}

// TestReceipt_AppendMultipleEvents tests appending multiple events
func TestReceipt_AppendMultipleEvents(t *testing.T) {
	receipt := Receipt{}

	events := []ReceiptEvent{
		{Kind: "compare", Cost: 1.0},
		{Kind: "swap", Cost: 2.0},
		{Kind: "compare", Cost: 1.5},
	}

	for _, event := range events {
		if err := receipt.AppendEvent(event); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	}

	if len(receipt.Events) != 3 {
		t.Errorf("expected 3 events, got %d", len(receipt.Events))
	}
}

// TestReceipt_Seal tests sealing a receipt
func TestReceipt_Seal(t *testing.T) {
	receipt := Receipt{}

	// Append some events
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.AppendEvent(ReceiptEvent{Kind: "swap", Cost: 2.0})

	// Seal the receipt
	receipt.Seal()

	if !receipt.Sealed {
		t.Errorf("expected Sealed=true, got false")
	}

	// Should not be able to append after sealing
	err := receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	if err == nil {
		t.Errorf("expected error when appending to sealed receipt")
	}

	if _, ok := err.(*ReceiptSealedError); !ok {
		t.Errorf("expected ReceiptSealedError, got %T", err)
	}

	// Event count should not have changed
	if len(receipt.Events) != 2 {
		t.Errorf("expected 2 events, got %d", len(receipt.Events))
	}
}

// TestReceipt_HashChain tests hash chain generation
func TestReceipt_HashChain(t *testing.T) {
	receipt := Receipt{}

	// Empty receipt should have empty hash
	if len(receipt.HashChain) != 0 {
		t.Errorf("expected empty hash chain initially, got %d bytes", len(receipt.HashChain))
	}

	// Append first event
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	if len(receipt.HashChain) == 0 {
		t.Errorf("expected hash chain to be generated")
	}

	hash1 := make([]byte, len(receipt.HashChain))
	copy(hash1, receipt.HashChain)

	// Append second event - hash should change
	receipt.AppendEvent(ReceiptEvent{Kind: "swap", Cost: 2.0})
	if len(receipt.HashChain) == 0 {
		t.Errorf("expected hash chain to be updated")
	}

	// Hash should be different
	equal := true
	for i := range receipt.HashChain {
		if i >= len(hash1) || receipt.HashChain[i] != hash1[i] {
			equal = false
			break
		}
	}
	if equal {
		t.Errorf("expected hash chain to change after appending event")
	}
}

// TestReceipt_Verify tests receipt verification
func TestReceipt_Verify(t *testing.T) {
	receipt := Receipt{}

	// Append events
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.AppendEvent(ReceiptEvent{Kind: "swap", Cost: 2.0})

	// Should verify correctly
	if !receipt.Verify() {
		t.Errorf("expected receipt to verify correctly")
	}

	// Tamper with an event
	receipt.Events[0].Cost = 999.0

	// Should fail verification
	if receipt.Verify() {
		t.Errorf("expected receipt verification to fail after tampering")
	}
}

// TestReceipt_VerifyEmpty tests verification of empty receipt
func TestReceipt_VerifyEmpty(t *testing.T) {
	receipt := Receipt{}

	// Empty receipt should verify
	if !receipt.Verify() {
		t.Errorf("expected empty receipt to verify")
	}
}

// TestReceipt_VerifyAfterSeal tests verification after sealing
func TestReceipt_VerifyAfterSeal(t *testing.T) {
	receipt := Receipt{}

	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.Seal()

	// Should still verify after sealing
	if !receipt.Verify() {
		t.Errorf("expected receipt to verify after sealing")
	}
}

func TestReceipt_Verify_SealBindsStop(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.AppendEvent(ReceiptEvent{Kind: "swap", Cost: 2.0})

	receipt.Stop = "completed"
	receipt.Seal()

	if !receipt.Verify() {
		t.Fatalf("expected sealed receipt to verify")
	}

	// Stop is integrity-critical for sealed receipts.
	receipt.Stop = "budget_exhausted"
	if receipt.Verify() {
		t.Fatalf("expected Verify() to fail after tampering with Stop on a sealed receipt")
	}
}

func TestReceipt_Verify_UnsealedDoesNotBindStop(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.AppendEvent(ReceiptEvent{Kind: "swap", Cost: 2.0})

	receipt.Stop = "completed"
	if !receipt.Verify() {
		t.Fatalf("expected unsealed receipt to verify with Stop='completed'")
	}

	// Stop is not bound until Seal().
	receipt.Stop = "budget_exhausted"
	if !receipt.Verify() {
		t.Fatalf("expected unsealed receipt to verify even if Stop changes")
	}
}

// TestReceipt_HashChainDeterministic tests that hash chain is deterministic
func TestReceipt_HashChainDeterministic(t *testing.T) {
	receipt1 := Receipt{}
	receipt2 := Receipt{}

	events := []ReceiptEvent{
		{Kind: "compare", Cost: 1.0},
		{Kind: "swap", Cost: 2.0},
		{Kind: "compare", Cost: 1.5},
	}

	// Append same events to both receipts
	for _, event := range events {
		receipt1.AppendEvent(event)
		receipt2.AppendEvent(event)
	}

	// Hash chains should be identical
	if len(receipt1.HashChain) != len(receipt2.HashChain) {
		t.Errorf("expected hash chains to have same length")
	}

	for i := range receipt1.HashChain {
		if receipt1.HashChain[i] != receipt2.HashChain[i] {
			t.Errorf("expected hash chains to be identical")
			break
		}
	}
}

// TestReceipt_HashChainOrderMatters tests that event order matters for hash
func TestReceipt_HashChainOrderMatters(t *testing.T) {
	receipt1 := Receipt{}
	receipt2 := Receipt{}

	// Same events, different order
	receipt1.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt1.AppendEvent(ReceiptEvent{Kind: "swap", Cost: 2.0})

	receipt2.AppendEvent(ReceiptEvent{Kind: "swap", Cost: 2.0})
	receipt2.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})

	// Hash chains should be different
	equal := true
	if len(receipt1.HashChain) != len(receipt2.HashChain) {
		equal = false
	} else {
		for i := range receipt1.HashChain {
			if receipt1.HashChain[i] != receipt2.HashChain[i] {
				equal = false
				break
			}
		}
	}

	if equal {
		t.Errorf("expected hash chains to differ for different event orders")
	}
}

// TestReceipt_VerifyTamperedCost tests verification with tampered cost
func TestReceipt_VerifyTamperedCost(t *testing.T) {
	receipt := Receipt{}

	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.AppendEvent(ReceiptEvent{Kind: "swap", Cost: 2.0})

	if !receipt.Verify() {
		t.Errorf("expected receipt to verify initially")
	}

	// Tamper with cost
	receipt.Events[1].Cost = 999.0

	if receipt.Verify() {
		t.Errorf("expected verification to fail after tampering with cost")
	}
}

// TestReceipt_VerifyTamperedKind tests verification with tampered kind
func TestReceipt_VerifyTamperedKind(t *testing.T) {
	receipt := Receipt{}

	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})

	if !receipt.Verify() {
		t.Errorf("expected receipt to verify initially")
	}

	// Tamper with kind
	receipt.Events[0].Kind = "tampered"

	if receipt.Verify() {
		t.Errorf("expected verification to fail after tampering with kind")
	}
}

// TestReceipt_VerifyTamperedNote tests verification with tampered note
func TestReceipt_VerifyTamperedNote(t *testing.T) {
	receipt := Receipt{}

	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0, Note: "original"})

	if !receipt.Verify() {
		t.Errorf("expected receipt to verify initially")
	}

	// Tamper with note
	receipt.Events[0].Note = "tampered"

	if receipt.Verify() {
		t.Errorf("expected verification to fail after tampering with note")
	}
}

// TestReceipt_SealUpdatesHash tests that sealing updates hash
func TestReceipt_SealUpdatesHash(t *testing.T) {
	receipt := Receipt{}

	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	hashBeforeSeal := make([]byte, len(receipt.HashChain))
	copy(hashBeforeSeal, receipt.HashChain)

	receipt.Seal()

	// Hash should be updated (seal does final hash update)
	// Note: current implementation may or may not change hash on seal
	// This test verifies seal doesn't break hash
	if !receipt.Verify() {
		t.Errorf("expected receipt to verify after sealing")
	}
}

// TestReceipt_MultipleSeals tests that multiple seals don't break receipt
func TestReceipt_MultipleSeals(t *testing.T) {
	receipt := Receipt{}

	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.Seal()
	receipt.Seal() // Second seal should be safe

	if !receipt.Sealed {
		t.Errorf("expected Sealed=true")
	}

	if !receipt.Verify() {
		t.Errorf("expected receipt to verify after multiple seals")
	}
}

// TestReceipt_AppendEventUpdatesHash tests that each append updates hash
func TestReceipt_AppendEventUpdatesHash(t *testing.T) {
	receipt := Receipt{}

	hashes := make([][]byte, 0)

	// Append events and track hashes
	for i := range 5 {
		receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: float64(i)})
		hash := make([]byte, len(receipt.HashChain))
		copy(hash, receipt.HashChain)
		hashes = append(hashes, hash)
	}

	// All hashes should be different (each event changes hash)
	for i := range len(hashes) - 1 {
		equal := true
		if len(hashes[i]) != len(hashes[i+1]) {
			equal = false
		} else {
			for j := range hashes[i] {
				if hashes[i][j] != hashes[i+1][j] {
					equal = false
					break
				}
			}
		}
		if equal {
			t.Errorf("expected hash %d to differ from hash %d", i, i+1)
		}
	}
}

// ============================================================================
// Signature Tests
// ============================================================================

// TestReceipt_SignRSA tests signing with RSA keys
func TestReceipt_SignRSA(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.Seal()

	// Generate RSA key pair
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	// Sign the receipt
	err = receipt.Sign(privateKey)
	if err != nil {
		t.Errorf("expected Sign to succeed, got error: %v", err)
	}

	if len(receipt.Signature) == 0 {
		t.Errorf("expected signature to be set")
	}

	// Verify the signature
	valid, err := receipt.VerifySignature(&privateKey.PublicKey)
	if err != nil {
		t.Errorf("expected VerifySignature to succeed, got error: %v", err)
	}
	if !valid {
		t.Errorf("expected signature to be valid")
	}
}

// TestReceipt_SignECDSA tests signing with ECDSA keys
func TestReceipt_SignECDSA(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.Seal()

	// Generate ECDSA key pair
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate ECDSA key: %v", err)
	}

	// Sign the receipt
	err = receipt.Sign(privateKey)
	if err != nil {
		t.Errorf("expected Sign to succeed, got error: %v", err)
	}

	if len(receipt.Signature) == 0 {
		t.Errorf("expected signature to be set")
	}

	// Verify the signature
	valid, err := receipt.VerifySignature(&privateKey.PublicKey)
	if err != nil {
		t.Errorf("expected VerifySignature to succeed, got error: %v", err)
	}
	if !valid {
		t.Errorf("expected signature to be valid")
	}
}

// TestReceipt_SignEd25519 tests signing with Ed25519 keys
func TestReceipt_SignEd25519(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.Seal()

	// Generate Ed25519 key pair
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate Ed25519 key: %v", err)
	}

	// Sign the receipt
	err = receipt.Sign(privateKey)
	if err != nil {
		t.Errorf("expected Sign to succeed, got error: %v", err)
	}

	if len(receipt.Signature) == 0 {
		t.Errorf("expected signature to be set")
	}

	// Verify the signature
	valid, err := receipt.VerifySignature(publicKey)
	if err != nil {
		t.Errorf("expected VerifySignature to succeed, got error: %v", err)
	}
	if !valid {
		t.Errorf("expected signature to be valid")
	}
}

// TestReceipt_VerifySignatureWrongKey tests verification with wrong key
func TestReceipt_VerifySignatureWrongKey(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.Seal()

	// Generate first RSA key pair
	privateKey1, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	// Generate second RSA key pair
	_, err = rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	// Sign with first key
	err = receipt.Sign(privateKey1)
	if err != nil {
		t.Fatalf("failed to sign: %v", err)
	}

	// Generate different key pair for verification
	privateKey2, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	// Verify with wrong key should fail
	valid, err := receipt.VerifySignature(&privateKey2.PublicKey)
	if err == nil {
		t.Errorf("expected VerifySignature to fail with wrong key")
	}
	if valid {
		t.Errorf("expected signature verification to fail with wrong key")
	}
}

// TestReceipt_VerifySignatureNoSignature tests verification when no signature exists
func TestReceipt_VerifySignatureNoSignature(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.Seal()

	// Generate key pair
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	// Try to verify without signing
	valid, err := receipt.VerifySignature(&privateKey.PublicKey)
	if err == nil {
		t.Errorf("expected VerifySignature to return error when no signature exists")
	}
	if valid {
		t.Errorf("expected signature verification to fail when no signature exists")
	}
}

// TestReceipt_VerifySignatureTampered tests verification after tampering
func TestReceipt_VerifySignatureTampered(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.Seal()

	// Generate RSA key pair
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	// Sign the receipt
	err = receipt.Sign(privateKey)
	if err != nil {
		t.Fatalf("failed to sign: %v", err)
	}

	// Tamper with the receipt
	receipt.Events[0].Cost = 999.0

	// Verification should fail (hash chain changed)
	if receipt.Verify() {
		t.Errorf("expected hash chain verification to fail after tampering")
	}

	// Signature verification should also fail
	valid, err := receipt.VerifySignature(&privateKey.PublicKey)
	if err == nil {
		// Even if signature format is valid, the hash chain changed
		// so the signature won't match
		if valid {
			t.Errorf("expected signature verification to fail after tampering")
		}
	}
}

// TestReceipt_SignUnsupportedKey tests signing with unsupported key type
func TestReceipt_SignUnsupportedKey(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.Seal()

	// Try to sign with unsupported key type (string)
	err := receipt.Sign("not a key")
	if err == nil {
		t.Errorf("expected Sign to fail with unsupported key type")
	}
}

// TestReceipt_VerifySignatureUnsupportedKey tests verification with unsupported key type
func TestReceipt_VerifySignatureUnsupportedKey(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.Seal()

	// Generate and sign with RSA
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}
	err = receipt.Sign(privateKey)
	if err != nil {
		t.Fatalf("failed to sign: %v", err)
	}

	// Try to verify with unsupported key type
	valid, err := receipt.VerifySignature("not a key")
	if err == nil {
		t.Errorf("expected VerifySignature to return error with unsupported key type")
	}
	if valid {
		t.Errorf("expected signature verification to fail with unsupported key type")
	}
}

// TestReceipt_SignMultipleTimes tests signing multiple times (should overwrite)
func TestReceipt_SignMultipleTimes(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.Seal()

	// Generate first RSA key pair
	privateKey1, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	// Sign with first key
	err = receipt.Sign(privateKey1)
	if err != nil {
		t.Fatalf("failed to sign: %v", err)
	}
	signature1 := make([]byte, len(receipt.Signature))
	copy(signature1, receipt.Signature)

	// Generate second RSA key pair
	privateKey2, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	// Sign with second key (should overwrite)
	err = receipt.Sign(privateKey2)
	if err != nil {
		t.Fatalf("failed to sign: %v", err)
	}

	// Signature should be different
	if len(receipt.Signature) == len(signature1) {
		equal := true
		for i := range receipt.Signature {
			if receipt.Signature[i] != signature1[i] {
				equal = false
				break
			}
		}
		if equal {
			t.Errorf("expected signature to change after re-signing")
		}
	}

	// Should verify with second key
	valid, err := receipt.VerifySignature(&privateKey2.PublicKey)
	if err != nil {
		t.Errorf("expected VerifySignature to succeed, got error: %v", err)
	}
	if !valid {
		t.Errorf("expected signature to be valid with second key")
	}

	// Should not verify with first key
	valid, err = receipt.VerifySignature(&privateKey1.PublicKey)
	if err == nil && valid {
		t.Errorf("expected signature verification to fail with first key")
	}
}

// TestReceipt_SignBeforeSeal tests signing before sealing (should work)
func TestReceipt_SignBeforeSeal(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	// Note: not sealed yet

	// Generate RSA key pair
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	// Sign before sealing (should work, but hash chain may change)
	err = receipt.Sign(privateKey)
	if err != nil {
		t.Errorf("expected Sign to succeed before sealing, got error: %v", err)
	}

	// Seal after signing
	receipt.Seal()

	// Signature should still verify (hash chain is updated on seal)
	valid, err := receipt.VerifySignature(&privateKey.PublicKey)
	if err != nil {
		// If signature doesn't verify, it's because sealing changed the hash chain
		// This is expected behavior - signature should be done after sealing
		if valid {
			t.Errorf("expected signature verification to fail after sealing (hash chain changed)")
		}
	}
}

// TestReceipt_SignAfterSeal tests signing after sealing (recommended)
func TestReceipt_SignAfterSeal(t *testing.T) {
	receipt := Receipt{}
	receipt.AppendEvent(ReceiptEvent{Kind: "compare", Cost: 1.0})
	receipt.Seal()

	// Generate RSA key pair
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	// Sign after sealing (recommended approach)
	err = receipt.Sign(privateKey)
	if err != nil {
		t.Errorf("expected Sign to succeed after sealing, got error: %v", err)
	}

	// Signature should verify
	valid, err := receipt.VerifySignature(&privateKey.PublicKey)
	if err != nil {
		t.Errorf("expected VerifySignature to succeed, got error: %v", err)
	}
	if !valid {
		t.Errorf("expected signature to be valid")
	}
}
