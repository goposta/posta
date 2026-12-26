// Copyright (c) 2026 Jonas Kaninda.
//
// This file is part of Posta.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package blob

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type fsStore struct {
	basePath string
}

func newFSStore(cfg Config) (*fsStore, error) {
	base := cfg.FSBasePath
	if base == "" {
		base = "data/attachments"
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create blob directory %q: %w", base, err)
	}
	return &fsStore{basePath: base}, nil
}

func (f *fsStore) resolve(key string) (string, error) {
	if !filepath.IsLocal(key) {
		return "", fmt.Errorf("fs: key %q is outside the blob directory", key)
	}
	return filepath.Join(f.basePath, key), nil
}

func (f *fsStore) Put(_ context.Context, key string, r io.Reader, _ string) error {
	path, err := f.resolve(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("fs mkdir %q: %w", filepath.Dir(path), err)
	}
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("fs create %q: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	if _, err := io.Copy(file, r); err != nil {
		return fmt.Errorf("fs write %q: %w", path, err)
	}
	return nil
}

func (f *fsStore) Get(_ context.Context, key string) (io.ReadCloser, error) {
	path, err := f.resolve(key)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("fs open %q: %w", path, err)
	}
	return file, nil
}

func (f *fsStore) Delete(_ context.Context, key string) error {
	path, err := f.resolve(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("fs delete %q: %w", path, err)
	}
	return nil
}
