//go:build darwin || linux

package pcsc

import (
	"errors"
	"slices"
	"testing"
	"unsafe"
)

func TestParseMultiString(t *testing.T) {
	got := parseMultiString([]byte("Reader A\x00Reader B\x00\x00junk"))

	want := []string{"Reader A", "Reader B"}
	if !slices.Equal(got, want) {
		t.Fatalf("parseMultiString() = %#v, want %#v", got, want)
	}
}

func TestUnixRawProtocolValue(t *testing.T) {
	if ProtocolRaw != 0x0004 {
		t.Fatalf("ProtocolRaw = 0x%x, want 0x0004", ProtocolRaw)
	}

	if ProtocolAny != ProtocolT0|ProtocolT1 {
		t.Fatalf("ProtocolAny = 0x%x, want T=0 | T=1", ProtocolAny)
	}
}

func TestUnixProtocolAttributeValues(t *testing.T) {
	if AttributeAsyncProtocolTypes != 0x00030120 {
		t.Fatalf("AttributeAsyncProtocolTypes = 0x%x, want 0x00030120", AttributeAsyncProtocolTypes)
	}

	if AttributeSyncProtocolTypes != 0x00030126 {
		t.Fatalf("AttributeSyncProtocolTypes = 0x%x, want 0x00030126", AttributeSyncProtocolTypes)
	}
}

func TestUnixControlSymbolIsConfigured(t *testing.T) {
	if scardControlSymbol == "" {
		t.Fatal("SCardControl symbol is empty")
	}
}

func TestUnixCardOperationCancellationDoesNotCallSCardCancel(t *testing.T) {
	original := scardCancel

	t.Cleanup(func() { scardCancel = original })

	called := false
	scardCancel = func(scardContext) scardResult {
		called = true
		return 0
	}

	if err := cancelNativeCardOperation(scardContext(1)); err != nil {
		t.Fatalf("cancelNativeCardOperation: %v", err)
	}

	if called {
		t.Fatal("card operation cancellation called SCardCancel on Unix")
	}
}

// stubReaderList answers the nth read with reads[n] and repeats the last one.
func stubReaderList(t *testing.T, reads ...uint32) *int {
	t.Helper()

	original := scardListReaders

	t.Cleanup(func() { scardListReaders = original })

	const names = "Reader A\x00\x00"

	calls := 0
	scardListReaders = func(_ scardContext, _, buffer uintptr, size *scardDWORD) scardResult {
		if buffer == 0 {
			*size = scardDWORD(len(names))
			return 0
		}

		code := reads[min(calls, len(reads)-1)]
		calls++

		if code == 0 {
			copy(unsafe.Slice(*(**byte)(unsafe.Pointer(&buffer)), *size), names)
		}

		return scardResultFromCodeForTest(code)
	}

	return &calls
}

func TestListReadersRetriesWhenAReaderAppears(t *testing.T) {
	stubReaderList(t, scardEInsufficientBuf, 0)

	got, err := listReaders(0)
	if err != nil {
		t.Fatalf("listReaders: %v", err)
	}

	if want := []string{"Reader A"}; !slices.Equal(got, want) {
		t.Fatalf("readers = %q, want %q", got, want)
	}
}

func TestListReadersStopsRetrying(t *testing.T) {
	calls := stubReaderList(t, scardEInsufficientBuf)

	if _, err := listReaders(0); !errors.Is(err, ErrInsufficientBuffer) {
		t.Fatalf("error = %v, want ErrInsufficientBuffer", err)
	}

	if *calls != 5 {
		t.Fatalf("reads = %d, want 5", *calls)
	}
}

func TestListReadersReportsRemovedReadersAsNone(t *testing.T) {
	stubReaderList(t, 0x8010002e) // SCARD_E_NO_READERS_AVAILABLE

	got, err := listReaders(0)
	if err != nil || len(got) != 0 {
		t.Fatalf("listReaders() = %q, %v, want no readers", got, err)
	}
}
