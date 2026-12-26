package transport

import (
	"crypto/sha256"

	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/protobuf/proto"
)

type preflightKey struct {
	slot    int // Identical batch entries each need their own single-use preview.
	owner   int64
	digest  [32]byte
	single  [32]byte
	grouped bool
}

func previewKey(owner int64, q *bt.ResearchPreview) preflightKey {
	// Client ID, grant ID, frozen strategy version, quality and fees are all in q.
	wire, err := (proto.MarshalOptions{Deterministic: true}).Marshal(q)
	if err != nil {
		return preflightKey{}
	}
	key := preflightKey{owner: owner, digest: sha256.Sum256(wire)}
	key.single = key.digest
	if len(q.WarmupPeers) > 0 {
		single := proto.Clone(q).(*bt.ResearchPreview)
		single.WarmupPeers = nil
		key.single = previewKey(owner, single).digest
		key.grouped = true
	}
	return key
}
