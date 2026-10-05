package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalObjectStoreLifecycle(t *testing.T) {
	store := NewLocalObjectStore(t.TempDir())
	ctx := context.Background()

	info, err := store.Put(ctx, "units/example/lesson.txt", strings.NewReader("curriculum"))
	if err != nil {
		t.Fatal(err)
	}
	if info.StorageKey != "units/example/lesson.txt" || info.SizeBytes != 10 {
		t.Fatalf("unexpected object info: %+v", info)
	}

	object, err := store.Get(ctx, info.StorageKey)
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(object)
	if closeErr := object.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "curriculum" || object.Info.SizeBytes != 10 {
		t.Fatalf("unexpected stored object: info=%+v content=%q", object.Info, content)
	}

	if err := store.Delete(ctx, info.StorageKey); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, info.StorageKey); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Get() after Delete() error = %v, want os.ErrNotExist", err)
	}
	if err := store.Delete(ctx, info.StorageKey); err != nil {
		t.Fatalf("repeated Delete() error = %v", err)
	}
}

func TestLocalObjectStoreRejectsInvalidKeys(t *testing.T) {
	store := NewLocalObjectStore(t.TempDir())
	for _, key := range []string{"", ".", "../outside", "nested/../../outside"} {
		if _, err := store.Put(context.Background(), key, strings.NewReader("content")); err == nil {
			t.Errorf("Put(%q) unexpectedly succeeded", key)
		}
	}
}

func TestLocalObjectStoreDoesNotOverwriteObjects(t *testing.T) {
	store := NewLocalObjectStore(t.TempDir())
	if _, err := store.Put(context.Background(), "same-key", strings.NewReader("first")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put(context.Background(), "same-key", strings.NewReader("second")); err == nil {
		t.Fatal("second Put() unexpectedly succeeded")
	}
}

func TestLocalObjectStoreHonoursCancellation(t *testing.T) {
	store := NewLocalObjectStore(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := store.Put(ctx, "cancelled", strings.NewReader("content")); !errors.Is(err, context.Canceled) {
		t.Fatalf("Put() error = %v, want context.Canceled", err)
	}
	if _, err := store.Get(ctx, "cancelled"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Get() error = %v, want context.Canceled", err)
	}
}

type failingObjectFile struct {
	bytes.Buffer
	syncErr, closeErr error
	closed            bool
}

func (f *failingObjectFile) Sync() error  { return f.syncErr }
func (f *failingObjectFile) Close() error { f.closed = true; return f.closeErr }

func TestLocalObjectWriteReportsFlushAndCloseFailures(t *testing.T) {
	for _, stage := range []string{"sync", "close"} {
		t.Run(stage, func(t *testing.T) {
			failure := errors.New(stage + " failure")
			file := &failingObjectFile{}
			if stage == "sync" {
				file.syncErr = failure
			} else {
				file.closeErr = failure
			}
			if _, err := writeLocalObject(context.Background(), file, strings.NewReader("payload")); !errors.Is(err, failure) {
				t.Fatalf("write error=%v", err)
			}
			if !file.closed {
				t.Fatal("file was not closed")
			}
		})
	}
}

type brokenObjectReader struct{}

func (brokenObjectReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestLocalObjectStoreRemovesPartialWriteAndReturnsSavedBytes(t *testing.T) {
	store := NewLocalObjectStore(t.TempDir())
	if _, err := store.Put(context.Background(), "failed.bin", io.MultiReader(strings.NewReader("partial"), brokenObjectReader{})); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("put error=%v", err)
	}
	if _, err := store.Get(context.Background(), "failed.bin"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial object exists: %v", err)
	}
	info, err := store.Put(context.Background(), "good.bin", strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := store.Get(context.Background(), "good.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer object.Close()
	content, err := io.ReadAll(object)
	if err != nil || string(content) != "payload" || info.SizeBytes != 7 {
		t.Fatalf("stored content=%q info=%+v error=%v", content, info, err)
	}
}

func TestCancelledPutDoesNotCreateFilesystemEntries(t *testing.T) {
	root := t.TempDir()
	store := NewLocalObjectStore(root)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := store.Put(ctx, "new-directory/file.bin", strings.NewReader("payload")); !errors.Is(err, context.Canceled) {
		t.Fatalf("Put() error = %v, want context.Canceled", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("cancelled write created entries: %v", entries)
	}
}

func TestLocalObjectStoreConfinesSymlinks(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	store := NewLocalObjectStore(root)
	if object, err := store.Get(context.Background(), "escape/secret"); err == nil {
		object.Close()
		t.Fatal("read escaped root")
	}
	if _, err := store.Put(context.Background(), "escape/new", strings.NewReader("payload")); err == nil {
		t.Fatal("write escaped root")
	}
	if err := store.Delete(context.Background(), "escape/secret"); err == nil {
		t.Fatal("delete escaped root")
	}
	content, err := os.ReadFile(filepath.Join(outside, "secret"))
	if err != nil || string(content) != "outside" {
		t.Fatalf("outside file changed: %q, %v", content, err)
	}
	if _, err := os.Stat(filepath.Join(outside, "new")); !os.IsNotExist(err) {
		t.Fatalf("outside file created: %v", err)
	}
}
func TestLocalObjectStoreRelativeRoot(t *testing.T) {
	t.Chdir(t.TempDir())
	store := NewLocalObjectStore(".")
	if _, err := store.Put(context.Background(), "nested/lesson", strings.NewReader("payload")); err != nil {
		t.Fatal(err)
	}
	object, err := store.Get(context.Background(), "nested/lesson")
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(object)
	closeErr := object.Close()
	if err != nil || closeErr != nil || string(content) != "payload" {
		t.Fatalf("read: %q, %v, %v", content, err, closeErr)
	}
	if err := store.Delete(context.Background(), "nested/lesson"); err != nil {
		t.Fatal(err)
	}
}
