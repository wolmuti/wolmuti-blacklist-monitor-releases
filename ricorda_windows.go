package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// systemKeys cifra con DPAPI: il file si apre solo con l'utente di Windows che l'ha creato.
type systemKeys struct{}

func keysPath() string { return filepath.Join(dataDir, "password.json") }

func (systemKeys) ready() bool { return true }

func (systemKeys) load() map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(keysPath()); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func (systemKeys) save(m map[string]string) error {
	if len(m) == 0 {
		if err := os.Remove(keysPath()); !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return writeAtomic(keysPath(), b)
}

func blob(b []byte) *windows.DataBlob {
	return &windows.DataBlob{Size: uint32(len(b)), Data: unsafe.SliceData(b)}
}

func (k systemKeys) set(id, secret string) error {
	var out windows.DataBlob
	if err := windows.CryptProtectData(blob([]byte(secret)), nil, blob([]byte(keyService)), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	m := k.load()
	m[id] = base64.StdEncoding.EncodeToString(unsafe.Slice(out.Data, out.Size))
	return k.save(m)
}

func (k systemKeys) get(id string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(k.load()[id])
	if err != nil || len(b) == 0 {
		return "", errNoKeys
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(blob(b), nil, blob([]byte(keyService)), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return string(unsafe.Slice(out.Data, out.Size)), nil
}

func (k systemKeys) del(id string) error {
	m := k.load()
	if _, ok := m[id]; !ok {
		return nil
	}
	delete(m, id)
	return k.save(m)
}
