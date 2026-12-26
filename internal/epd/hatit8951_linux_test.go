//go:build linux

package epd

import (
	"testing"
	"unsafe"
)

// The kernel gets the buffers of an SPI message as plain numbers, which Go does not
// update when it moves a stack. They must stay where they are until the message is sent.
func TestSPIMessageBuffersStayPut(t *testing.T) {
	done := make(chan struct{})
	go func() { // a new goroutine has a small stack, which grows by moving
		defer close(done)
		var tx, rx [4]byte
		err := spiMessage(0x1000, tx[:], rx[:], func(m *[2]spiIocTransfer) error {
			growStack(1000)
			if at := uint64(uintptr(unsafe.Pointer(&tx[0]))); m[1].txBuf != at {
				t.Errorf("tx is at %#x, the kernel would read %#x", at, m[1].txBuf)
			}
			if at := uint64(uintptr(unsafe.Pointer(&rx[0]))); m[1].rxBuf != at {
				t.Errorf("rx is at %#x, the kernel would write %#x", at, m[1].rxBuf)
			}
			return nil
		})
		if err != nil {
			t.Error(err)
		}
	}()
	<-done
}

//go:noinline
func growStack(n int) byte {
	var pad [256]byte
	pad[n%len(pad)] = byte(n)
	if n > 0 {
		pad[0] += growStack(n - 1)
	}
	return pad[0]
}
