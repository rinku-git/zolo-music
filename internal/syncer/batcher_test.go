package syncer

import (
	"context"
	"errors"
	"sort"
	"sync"
	"testing"

	"github.com/fredyaranmx/musicapp/internal/apiclient"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

type batchAPI struct {
	mu       sync.Mutex
	calls    [][]string
	existing map[string]bool
	err      error
}

func (b *batchAPI) Check(_ context.Context, hashes []string) ([]string, []string, error) {
	b.mu.Lock()
	b.calls = append(b.calls, append([]string(nil), hashes...))
	b.mu.Unlock()
	if b.err != nil {
		return nil, nil, b.err
	}
	var existing, missing []string
	for _, h := range hashes {
		if b.existing[h] {
			existing = append(existing, h)
		} else {
			missing = append(missing, h)
		}
	}
	return existing, missing, nil
}

func (b *batchAPI) PresignAudio(context.Context, string, int64) (*apiclient.Presign, error) {
	return &apiclient.Presign{}, nil
}

func (b *batchAPI) PresignArt(context.Context, string, string, string, int64) (*apiclient.Presign, error) {
	return &apiclient.Presign{}, nil
}

func (b *batchAPI) Upload(context.Context, string, []byte, string) error { return nil }

func (b *batchAPI) Complete(context.Context, manifest.Track) (apiclient.IngestResult, int, error) {
	return apiclient.IngestResult{}, 0, nil
}

func TestCheckBatcherMergesHashesAndDeduplicates(t *testing.T) {
	api := &batchAPI{existing: map[string]bool{"a": true, "c": true}}
	b := newCheckBatcher(api)

	chA := make(chan checkResult, 1)
	chB := make(chan checkResult, 1)
	chC := make(chan checkResult, 1)
	b.mu.Lock()
	b.pending = map[string][]chan checkResult{
		"a": {chA},
		"b": {chB},
		"c": {chC, make(chan checkResult, 1)},
	}
	b.running = true
	b.mu.Unlock()

	b.flush()

	if len(api.calls) != 1 {
		t.Fatalf("llamadas a Check = %d, esperaba 1", len(api.calls))
	}
	got := append([]string(nil), api.calls[0]...)
	sort.Strings(got)
	if len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Fatalf("hashes consultados = %v", got)
	}
	if res := <-chA; res.err != nil || !res.existing {
		t.Fatalf("resultado a = %+v", res)
	}
	if res := <-chB; res.err != nil || res.existing {
		t.Fatalf("resultado b = %+v", res)
	}
	if res := <-chC; res.err != nil || !res.existing {
		t.Fatalf("resultado c = %+v", res)
	}
}

func TestCheckBatcherPropagatesError(t *testing.T) {
	api := &batchAPI{err: errors.New("api caída")}
	b := newCheckBatcher(api)
	ch := make(chan checkResult, 1)
	b.mu.Lock()
	b.pending = map[string][]chan checkResult{"x": {ch}}
	b.running = true
	b.mu.Unlock()
	b.flush()
	if res := <-ch; res.err == nil {
		t.Fatal("el error de Check no se propagó")
	}
}

func TestCheckBatcherCheckReturnsResult(t *testing.T) {
	api := &batchAPI{existing: map[string]bool{"h": true}}
	b := newCheckBatcher(api)
	got, err := b.check(context.Background(), "h")
	if err != nil {
		t.Fatal(err)
	}
	if !got {
		t.Fatal("hash existente devolvió false")
	}
}
