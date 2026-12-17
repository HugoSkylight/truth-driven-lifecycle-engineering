package skillinstall

import (
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

func InstallSelf(binDir string) (dst string, changed bool, err error) {
	name := "ssotctl"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dst = filepath.Join(binDir, name)
	exe, err := os.Executable()
	if err != nil {
		return dst, false, err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return dst, false, err
	}
	src, err := os.Open(exe)
	if err != nil {
		return dst, false, err
	}
	defer src.Close()
	srcInfo, err := src.Stat()
	if err != nil {
		return dst, false, err
	}
	dstInfo, err := os.Stat(dst)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return dst, false, err
	}
	if err == nil && os.SameFile(srcInfo, dstInfo) {
		return dst, false, nil
	}
	if err == nil && dstInfo.Mode().IsRegular() && dstInfo.Size() == srcInfo.Size() {
		target, err := os.Open(dst)
		if err != nil {
			return dst, false, err
		}
		dstHash, err := streamHash(target)
		target.Close()
		if err != nil {
			return dst, false, err
		}
		srcHash, err := streamHash(src)
		if err != nil {
			return dst, false, err
		}
		if srcHash == dstHash {
			return dst, false, nil
		}
		if _, err := src.Seek(0, io.SeekStart); err != nil {
			return dst, false, err
		}
	}
	if err := os.MkdirAll(binDir, 0755); err != nil {
		return dst, false, err
	}
	root, err := os.OpenRoot(binDir)
	if err != nil {
		return dst, false, err
	}
	defer root.Close()
	if err := writeAtomic(root, name, 0755, src); err != nil {
		return dst, false, err
	}
	return dst, true, nil
}

func OnPath(dir string) bool {
	dir = filepath.Clean(dir)
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.Clean(entry) == dir {
			return true
		}
	}
	return false
}

func writeAtomic(root *os.Root, name string, mode fs.FileMode, data io.Reader) error {
	dir := filepath.Dir(name)
	if err := root.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmpName := filepath.Join(dir, ".tdle-install-"+rand.Text())
	tmp, err := root.OpenFile(tmpName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmpName)
	_, writeErr := io.Copy(tmp, data)
	if writeErr == nil {
		writeErr = tmp.Chmod(mode)
	}
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return root.Rename(tmpName, name)
}
