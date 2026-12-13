//go:build wangshu_p3

package memadapter

import (
	"testing"

	"github.com/tetratelabs/wazero/api"
)

// Only model page accounting: the last wasm32 page must be testable without
// reserving 4 GiB. Like wazero, Size reports the low 32 bits of the byte size.
type pageCountMemory struct {
	api.Memory
	pages uint32
	grows []uint32
}

func (m *pageCountMemory) Size() uint32 { return m.pages * wasmPageBytes }

func (m *pageCountMemory) Grow(delta uint32) (uint32, bool) {
	prev := m.pages
	if delta != 0 {
		m.grows = append(m.grows, delta)
	}
	if delta > wazero32MaxPages-prev {
		return prev, false
	}
	m.pages += delta
	return prev, true
}

func TestEnsureBytesLastWasm32Page(t *testing.T) {
	const lastWord = 1<<32 - 8
	for _, start := range []uint32{0, wazero32MaxPages - 1, wazero32MaxPages} {
		m := &pageCountMemory{pages: start}
		h := MemoryHolder{memory: m, maxPage: wazero32MaxPages}
		h.ensureBytes(lastWord)
		h.ensureBytes(lastWord)
		h.ensureBytes(wasmPageBytes)
		if m.pages != wazero32MaxPages {
			t.Fatalf("start %d: got %d pages, want %d", start, m.pages, wazero32MaxPages)
		}
		if start == wazero32MaxPages {
			if len(m.grows) != 0 {
				t.Errorf("full memory: unexpected growth %v", m.grows)
			}
		} else if len(m.grows) != 1 || m.grows[0] != wazero32MaxPages-start {
			t.Errorf("start %d: got growth %v, want one growth of %d pages", start, m.grows, wazero32MaxPages-start)
		}
	}
}
