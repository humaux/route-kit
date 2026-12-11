package claudeclean

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

var ErrNotEnoughSpace = errors.New("claudeclean: not enough free space for a cross-volume move")

type Mover struct{}

func (Mover) SameVolume(a, b string) (bool, error) { return sameVolume(a, b) }

func (Mover) FreeBytes(path string) (int64, error) { return freeBytes(path) }

func (Mover) Move(ctx context.Context, src, dst string) error {
	return movePath(ctx, src, dst)
}

func (Mover) Restore(ctx context.Context, src, dst string) error {
	return movePath(ctx, src, dst)
}

func movePath(ctx context.Context, src, dst string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("claudeclean: %s already exists", dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return fmt.Errorf("claudeclean: %s: %w", filepath.Dir(dst), err)
	}
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	if !isCrossDevice(err) {
		return fmt.Errorf("claudeclean: move %s: %w", src, err)
	}
	if err := copyTree(ctx, src, dst); err != nil {
		return err
	}
	if err := os.RemoveAll(src); err != nil {
		return fmt.Errorf("claudeclean: remove %s after copy: %w", src, err)
	}
	return nil
}

func copyTree(ctx context.Context, src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", src, err)
	}
	if !info.IsDir() {
		return copyFile(src, dst)
	}
	return filepath.Walk(src, func(path string, st os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if st.IsDir() {
			return os.MkdirAll(target, st.Mode().Perm())
		}
		if !st.Mode().IsRegular() {
			return fmt.Errorf("claudeclean: %s is not a regular file", path)
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", src, err)
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return fmt.Errorf("claudeclean: %s: %w", filepath.Dir(dst), err)
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("claudeclean: %s: %w", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("claudeclean: copy %s: %w", src, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("claudeclean: close %s: %w", dst, err)
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}
