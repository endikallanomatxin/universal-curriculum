package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type ObjectInfo struct {
	StorageKey string
	SizeBytes  int64
	ETag       *string
}

type StoredObject struct {
	io.ReadCloser
	Info ObjectInfo
}

type ObjectStore interface {
	Put(ctx context.Context, storageKey string, content io.Reader) (ObjectInfo, error)
	Get(ctx context.Context, storageKey string) (*StoredObject, error)
	Delete(ctx context.Context, storageKey string) error
}

type LocalObjectStore struct {
	root string
}

func NewLocalObjectStore(root string) *LocalObjectStore {
	return &LocalObjectStore{root: root}
}

func (store *LocalObjectStore) Put(ctx context.Context, storageKey string, content io.Reader) (ObjectInfo, error) {
	if err := ctx.Err(); err != nil {
		return ObjectInfo{}, err
	}
	name, err := localObjectName(storageKey)
	if err != nil {
		return ObjectInfo{}, err
	}
	root, err := openObjectRoot(store.root, true)
	if err != nil {
		return ObjectInfo{}, err
	}
	defer root.Close()
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return ObjectInfo{}, fmt.Errorf("create object directory: %w", err)
	}

	destination, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return ObjectInfo{}, fmt.Errorf("create object: %w", err)
	}
	sizeBytes, err := writeLocalObject(ctx, destination, content)
	if err != nil {
		removeErr := root.Remove(name)
		return ObjectInfo{}, fmt.Errorf("write object: %w", errors.Join(err, removeErr))
	}
	return ObjectInfo{StorageKey: storageKey, SizeBytes: sizeBytes}, nil
}

func (store *LocalObjectStore) Get(ctx context.Context, storageKey string) (*StoredObject, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name, err := localObjectName(storageKey)
	if err != nil {
		return nil, err
	}
	root, err := openObjectRoot(store.root, false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.Open(name)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, os.ErrNotExist
		}
		return nil, fmt.Errorf("open object: %w", err)
	}
	stat, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("stat object: %w", err)
	}
	return &StoredObject{
		ReadCloser: file,
		Info:       ObjectInfo{StorageKey: storageKey, SizeBytes: stat.Size()},
	}, nil
}

func (store *LocalObjectStore) Delete(ctx context.Context, storageKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name, err := localObjectName(storageKey)
	if err != nil {
		return err
	}
	root, err := openObjectRoot(store.root, false)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Remove(name); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("delete object: %w", err)
	}
	return nil
}

func copyWithContext(ctx context.Context, destination io.Writer, source io.Reader) (int64, error) {
	buffer := make([]byte, 32*1024)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		read, readErr := source.Read(buffer)
		if read > 0 {
			count, writeErr := destination.Write(buffer[:read])
			written += int64(count)
			if writeErr != nil {
				return written, writeErr
			}
			if count != read {
				return written, io.ErrShortWrite
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				return written, nil
			}
			return written, readErr
		}
	}
}

func localObjectName(key string) (string, error) {
	name := filepath.FromSlash(key)
	if !filepath.IsLocal(name) || filepath.Clean(name) == "." {
		return "", fmt.Errorf("invalid object storage key")
	}
	return name, nil
}

func openObjectRoot(path string, create bool) (*os.Root, error) {
	if create {
		if err := os.MkdirAll(path, 0755); err != nil {
			return nil, fmt.Errorf("create storage root: %w", err)
		}
	}
	return os.OpenRoot(path)
}

func writeLocalObject(ctx context.Context, destination interface {
	io.Writer
	Sync() error
	Close() error
}, source io.Reader) (size int64, err error) {
	defer func() { err = errors.Join(err, destination.Close()) }()
	size, err = copyWithContext(ctx, destination, source)
	if err == nil {
		err = destination.Sync()
	}
	return size, err
}
