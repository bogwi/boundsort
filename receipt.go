package boundsort

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"math"
	"sync"
)

// costBytesPool is a pool for reusing 8-byte buffers used in hash chain computation.
var costBytesPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 8)
		return &buf
	},
}

// sha256Pool is a pool for reusing SHA256 hash state in the receipt hashing hot path.
// This reduces allocations significantly when receipts contain many events.
var sha256Pool = sync.Pool{
	New: func() any {
		return sha256.New()
	},
}

var (
	receiptStrCompare = []byte("compare")
	receiptStrSwap    = []byte("swap")

	receiptStrCompleted       = []byte("completed")
	receiptStrBudgetExhausted = []byte("budget_exhausted")
	receiptStrError           = []byte("error")

	receiptNoteCompareInf  = []byte("budget exhausted during comparison (Inf cost not charged)")
	receiptNoteCompareNoCh = []byte("budget exhausted during comparison (cost not charged)")
	receiptNoteSwapInf     = []byte("budget exhausted during swap (Inf swap cost not charged)")
	receiptNoteSwapNoCh    = []byte("budget exhausted during swap (swap cost not charged)")
)

// ReceiptEvent records a single charged operation.
type ReceiptEvent struct {
	Kind string // "compare", "swap", "cache_miss", ...
	Cost float64
	Note string // optional human/debug note; avoid sensitive payloads
}

// Receipt is an audit trail of the ordering operation.
// It is append-only and optionally tamper-evident.
type Receipt struct {
	TotalCost float64
	Events    []ReceiptEvent
	Stop      string // "completed", "budget_exhausted", "error"

	// Tamper-evident fields (optional)
	// HashChain semantics:
	// - When Sealed == false: HashChain is the head of the incremental event-chain: H_n.
	// - When Sealed == true:  HashChain is the sealed digest: SHA256(H_n || encode(Stop) || ...).
	//
	// Rule of thumb:
	// - Verify() on an unsealed receipt validates event integrity only.
	// - Seal() is required to cryptographically bind Stop into the receipt.
	HashChain []byte
	Signature []byte // optional signature of the receipt
	Sealed    bool   // true if receipt has been sealed (no more events can be added)
}

// AppendEvent appends an event to the receipt and updates the hash chain.
// Returns error if receipt is sealed.
func (r *Receipt) AppendEvent(event ReceiptEvent) error {
	if r.Sealed {
		return &ReceiptSealedError{}
	}

	r.Events = append(r.Events, event)

	// Update the incremental event-chain with just this event.
	r.updateHashChainWithEvent(event)

	return nil
}

func (r *Receipt) updateHashChainWithEvent(event ReceiptEvent) {
	h := sha256Pool.Get().(hash.Hash)
	h.Reset()
	defer sha256Pool.Put(h)
	if len(r.HashChain) > 0 {
		h.Write(r.HashChain)
	}
	writeReceiptEventHash(h, event)
	// Reuse HashChain backing storage to avoid allocating a new []byte per event.
	if cap(r.HashChain) < sha256.Size {
		r.HashChain = make([]byte, 0, sha256.Size)
	} else {
		r.HashChain = r.HashChain[:0]
	}
	r.HashChain = h.Sum(r.HashChain)
}

// Seal seals the receipt, preventing further modifications.
// After sealing, AppendEvent will return an error.
// Multiple calls to Seal() are idempotent and will not change the hash.
func (r *Receipt) Seal() {
	if r.Sealed {
		return
	}
	// Compute the sealed digest that binds the event-chain head and Stop.
	// (Stop integrity is enforced only when sealed.)
	h := sha256Pool.Get().(hash.Hash)
	h.Reset()
	defer sha256Pool.Put(h)
	if len(r.HashChain) > 0 {
		h.Write(r.HashChain)
	}
	writeLenPrefixedString(h, r.Stop)
	// Reuse HashChain backing storage to avoid allocating on seal.
	if cap(r.HashChain) < sha256.Size {
		r.HashChain = make([]byte, 0, sha256.Size)
	} else {
		r.HashChain = r.HashChain[:0]
	}
	r.HashChain = h.Sum(r.HashChain)
	r.Sealed = true
}

// Verify verifies the integrity of the receipt by recomputing the hash chain.
// Returns true if the receipt is valid (not tampered with).
//
// Note: Verify() has two modes:
// - Unsealed receipts: Verify() checks event-chain integrity only (Stop is NOT bound).
// - Sealed receipts:   Verify() checks event-chain integrity AND binds Stop via the sealed digest.
func (r *Receipt) Verify() bool {
	// Recompute event-chain head H_n from Events.
	computedChain := computeEventChain(r.Events)

	if len(r.Events) == 0 && !r.Sealed {
		return len(r.HashChain) == 0
	}

	if !r.Sealed {
		return bytes.Equal(r.HashChain, computedChain)
	}

	// Sealed receipts bind Stop (and optionally other terminal metadata in the future).
	h := sha256.New()
	if len(computedChain) > 0 {
		h.Write(computedChain)
	}
	writeLenPrefixedString(h, r.Stop)
	final := h.Sum(nil)
	return bytes.Equal(r.HashChain, final)
}

func computeEventChain(events []ReceiptEvent) []byte {
	var chain []byte
	for _, e := range events {
		h := sha256Pool.Get().(hash.Hash)
		h.Reset()
		if len(chain) > 0 {
			h.Write(chain)
		}
		writeReceiptEventHash(h, e)
		if cap(chain) < sha256.Size {
			chain = make([]byte, 0, sha256.Size)
		} else {
			chain = chain[:0]
		}
		chain = h.Sum(chain)
		sha256Pool.Put(h)
	}
	return chain
}

// writeReceiptEventHash writes a length-delimited encoding of ReceiptEvent to the hash.
func writeReceiptEventHash(h hashWriter, e ReceiptEvent) {
	writeLenPrefixedString(h, e.Kind)
	// Reuse buffer from pool to reduce allocations
	costBytesPtr := costBytesPool.Get().(*[]byte)
	costBytes := *costBytesPtr
	binary.LittleEndian.PutUint64(costBytes, math.Float64bits(e.Cost))
	h.Write(costBytes)
	costBytesPool.Put(costBytesPtr)
	writeLenPrefixedString(h, e.Note)
}

type hashWriter interface {
	Write(p []byte) (n int, err error)
}

func writeLenPrefixedString(h hashWriter, s string) {
	var lenBuf [4]byte
	binary.LittleEndian.PutUint32(lenBuf[:], uint32(len(s)))
	h.Write(lenBuf[:])
	if len(s) > 0 {
		// Avoid allocating []byte(s) in the hot path by writing precomputed byte
		// constants for the known strings used throughout the framework.
		switch s {
		case "compare":
			h.Write(receiptStrCompare)
		case "swap":
			h.Write(receiptStrSwap)

		case "completed":
			h.Write(receiptStrCompleted)
		case "budget_exhausted":
			h.Write(receiptStrBudgetExhausted)
		case "error":
			h.Write(receiptStrError)

		case "budget exhausted during comparison (Inf cost not charged)":
			h.Write(receiptNoteCompareInf)
		case "budget exhausted during comparison (cost not charged)":
			h.Write(receiptNoteCompareNoCh)
		case "budget exhausted during swap (Inf swap cost not charged)":
			h.Write(receiptNoteSwapInf)
		case "budget exhausted during swap (swap cost not charged)":
			h.Write(receiptNoteSwapNoCh)

		default:
			// Fallback: unavoidable allocation when hashing arbitrary strings.
			// (Notes/kinds are expected to be from the known set above in normal use.)
			b := make([]byte, len(s))
			copy(b, s)
			h.Write(b)
		}
	}
}

// Sign signs the receipt's hash chain using the provided private key.
// The signature is stored in the receipt's Signature field.
// The receipt should be sealed before signing to ensure the hash chain is final.
// Supports RSA, ECDSA, and Ed25519 private keys.
func (r *Receipt) Sign(privateKey crypto.PrivateKey) error {
	// Ensure receipt has a hash chain (should be computed by Seal() or AppendEvent())
	if len(r.HashChain) == 0 && len(r.Events) > 0 {
		// Hash chain should exist if there are events
		// This shouldn't happen in normal usage, but handle it gracefully
		chain := computeEventChain(r.Events)
		if !r.Sealed {
			r.HashChain = chain
		} else {
			h := sha256.New()
			if len(chain) > 0 {
				h.Write(chain)
			}
			writeLenPrefixedString(h, r.Stop)
			r.HashChain = h.Sum(nil)
		}
	}

	// Handle Ed25519 separately (it's a byte slice, not a crypto.Signer)
	if ed25519Key, ok := privateKey.(ed25519.PrivateKey); ok {
		if len(ed25519Key) != ed25519.PrivateKeySize {
			return errors.New("invalid Ed25519 private key size")
		}
		signature := ed25519.Sign(ed25519Key, r.HashChain)
		r.Signature = signature
		return nil
	}

	// For RSA and ECDSA, use crypto.Signer interface
	signer, ok := privateKey.(crypto.Signer)
	if !ok {
		return errors.New("private key does not implement crypto.Signer and is not Ed25519")
	}

	// Determine hash function based on key type
	var hashFunc crypto.Hash
	switch privateKey.(type) {
	case *rsa.PrivateKey:
		// RSA typically uses SHA256
		hashFunc = crypto.SHA256
	case *ecdsa.PrivateKey:
		// ECDSA uses SHA256 for P-256, SHA384 for P-384, SHA512 for P-521
		// Default to SHA256 for common P-256 curve
		hashFunc = crypto.SHA256
	default:
		return errors.New("unsupported private key type")
	}

	// Sign the hash of the hash chain
	hasher := hashFunc.New()
	hasher.Write(r.HashChain)
	hashed := hasher.Sum(nil)
	signature, err := signer.Sign(rand.Reader, hashed, hashFunc)
	if err != nil {
		return fmt.Errorf("failed to sign receipt: %w", err)
	}

	r.Signature = signature
	return nil
}

// VerifySignature verifies the receipt's signature using the provided public key.
// Returns true if the signature is valid, false otherwise.
// Returns an error if verification cannot be performed (e.g., no signature, unsupported key type).
// Supports RSA, ECDSA, and Ed25519 public keys.
func (r *Receipt) VerifySignature(publicKey crypto.PublicKey) (bool, error) {
	// Check if signature exists
	if len(r.Signature) == 0 {
		return false, errors.New("receipt has no signature to verify")
	}

	// Ensure receipt has a hash chain
	if len(r.HashChain) == 0 && len(r.Events) > 0 {
		// Hash chain should exist if there are events
		// This shouldn't happen in normal usage, but handle it gracefully
		chain := computeEventChain(r.Events)
		if !r.Sealed {
			r.HashChain = chain
		} else {
			h := sha256.New()
			if len(chain) > 0 {
				h.Write(chain)
			}
			writeLenPrefixedString(h, r.Stop)
			r.HashChain = h.Sum(nil)
		}
	}

	// First, verify that the hash chain is valid (detects tampering)
	// This ensures the receipt hasn't been tampered with before verifying the signature
	if !r.Verify() {
		// Hash chain is invalid (receipt was tampered with)
		return false, errors.New("receipt hash chain verification failed (receipt may have been tampered with)")
	}

	// Hash chain is valid, now verify signature
	// Determine verification method based on key type
	switch key := publicKey.(type) {
	case *rsa.PublicKey:
		// RSA: verify SHA256 hash of hash chain
		hasher := sha256.New()
		hasher.Write(r.HashChain)
		hashed := hasher.Sum(nil)
		err := rsa.VerifyPKCS1v15(key, crypto.SHA256, hashed, r.Signature)
		return err == nil, err

	case *ecdsa.PublicKey:
		// ECDSA: verify SHA256 hash of hash chain
		hasher := sha256.New()
		hasher.Write(r.HashChain)
		hashed := hasher.Sum(nil)
		// ECDSA signatures are typically 64 bytes (32 bytes r + 32 bytes s for P-256)
		// or 96 bytes for P-384, 132 bytes for P-521
		// We'll use the standard verification which handles the format
		valid := ecdsa.VerifyASN1(key, hashed, r.Signature)
		return valid, nil

	case ed25519.PublicKey:
		// Ed25519: verify hash chain directly
		valid := ed25519.Verify(key, r.HashChain, r.Signature)
		return valid, nil

	default:
		return false, fmt.Errorf("unsupported public key type: %T", publicKey)
	}
}

// ReceiptSealedError is returned when attempting to modify a sealed receipt.
type ReceiptSealedError struct{}

func (e *ReceiptSealedError) Error() string {
	return "receipt is sealed and cannot be modified"
}
