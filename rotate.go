package main

import (
	"fmt"
	"os"
)

// rotatingFile limite l'espace disque : le journal et une seule archive.
// slog sérialise déjà les écritures, aucun verrou n'est nécessaire ici.
type rotatingFile struct {
	path      string
	size, max int64
	f         *os.File
}

func openLog(path string, max int64) (*rotatingFile, error) {
	r := &rotatingFile{path: path, max: max}
	return r, r.open()
}

func (r *rotatingFile) open() error {
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	r.f, r.size = f, info.Size()
	return nil
}

func (r *rotatingFile) Write(p []byte) (int, error) {
	if r.size > 0 && r.size+int64(len(p)) > r.max {
		r.f.Close()
		renameErr := os.Rename(r.path, r.path+".1")
		if err := r.open(); err != nil {
			return 0, err
		}
		if renameErr != nil {
			// Archivage impossible : garder l'événement et réessayer plus tard.
			fmt.Fprintln(os.Stderr, "rotation du journal :", renameErr)
			r.size = 0
		}
	}
	n, err := r.f.Write(p)
	r.size += int64(n)
	return n, err
}

func (r *rotatingFile) Close() error { return r.f.Close() }
