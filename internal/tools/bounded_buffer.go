package tools

import (
	"fmt"
	"sync"
)

// BoundedHeadTailBuffer implements an O(1)-memory io.Writer that retains at most
// headCap + tailCap bytes regardless of how much output a child process emits,
// discarding middle bytes in flight so runaway commands can never exhaust heap RAM.
type BoundedHeadTailBuffer struct {
	mu      sync.Mutex
	limit   int
	headCap int
	tailCap int
	head    []byte
	tail    []byte
	tailPos int
	tailLen int
	total   int64
}

func NewBoundedHeadTailBuffer(limit int) *BoundedHeadTailBuffer {
	if limit < 64 {
		limit = 64
	}
	headCap := limit * 2 / 3
	tailCap := limit - headCap
	return &BoundedHeadTailBuffer{
		limit:   limit,
		headCap: headCap,
		tailCap: tailCap,
		head:    make([]byte, 0, headCap),
		tail:    make([]byte, tailCap),
	}
}

func (b *BoundedHeadTailBuffer) Write(p []byte) (int, error) {
	origLen := len(p)
	if origLen == 0 {
		return 0, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	b.total += int64(origLen)

	if len(b.head) < b.headCap {
		need := b.headCap - len(b.head)
		if len(p) <= need {
			b.head = append(b.head, p...)
			return origLen, nil
		}
		b.head = append(b.head, p[:need]...)
		p = p[need:]
	}

	if b.tailCap <= 0 || len(p) == 0 {
		return origLen, nil
	}

	if len(p) >= b.tailCap {
		copy(b.tail, p[len(p)-b.tailCap:])
		b.tailPos = 0
		b.tailLen = b.tailCap
		return origLen, nil
	}

	first := b.tailCap - b.tailPos
	if len(p) <= first {
		copy(b.tail[b.tailPos:], p)
		b.tailPos = (b.tailPos + len(p)) % b.tailCap
	} else {
		copy(b.tail[b.tailPos:], p[:first])
		rem := len(p) - first
		copy(b.tail[0:], p[first:])
		b.tailPos = rem
	}
	b.tailLen += len(p)
	if b.tailLen > b.tailCap {
		b.tailLen = b.tailCap
	}
	return origLen, nil
}

func (b *BoundedHeadTailBuffer) TotalBytes() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.total
}

func (b *BoundedHeadTailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.total == 0 {
		return ""
	}
	tailBytes := b.orderedTailLocked()
	if b.total <= int64(b.limit) {
		out := make([]byte, 0, len(b.head)+len(tailBytes))
		out = append(out, b.head...)
		out = append(out, tailBytes...)
		return string(out)
	}
	omitted := b.total - int64(len(b.head)+len(tailBytes))
	return string(b.head) + fmt.Sprintf("\n... [%d bytes omitted to preserve KV cache] ...\n", omitted) + string(tailBytes)
}

func (b *BoundedHeadTailBuffer) orderedTailLocked() []byte {
	if b.tailLen == 0 {
		return nil
	}
	if b.tailLen < b.tailCap {
		start := (b.tailPos - b.tailLen + b.tailCap) % b.tailCap
		if start+b.tailLen <= b.tailCap {
			out := make([]byte, b.tailLen)
			copy(out, b.tail[start:start+b.tailLen])
			return out
		}
	}
	out := make([]byte, b.tailLen)
	start := (b.tailPos - b.tailLen + b.tailCap) % b.tailCap
	first := b.tailCap - start
	if first >= b.tailLen {
		copy(out, b.tail[start:start+b.tailLen])
		return out
	}
	copy(out, b.tail[start:])
	copy(out[first:], b.tail[:b.tailLen-first])
	return out
}
