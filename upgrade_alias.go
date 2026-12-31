package main

import (
	"bytes"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Installers use a Unix symlink, or a Windows hard link (copy fallback).
// An unpacked pair of identical executables also counts as a paired install.
// Never replace an unrelated file merely because it has the old name.
func pairedUpgradePaths(exe string) (target, alias string) {
	dir := filepath.Dir(exe)
	canonical, legacy := "dir-serve", "swipe"
	if runtime.GOOS == "windows" {
		canonical += ".exe"
		legacy += ".exe"
	}
	base := filepath.Base(exe)
	if runtime.GOOS == "windows" {
		base = strings.ToLower(base)
	}
	if base != canonical && base != legacy {
		return exe, ""
	}
	a, b := filepath.Join(dir, canonical), filepath.Join(dir, legacy)
	ai, ae := os.Lstat(a)
	bi, be := os.Lstat(b)
	if ae != nil || be != nil || !ai.Mode().IsRegular() || !bi.Mode().IsRegular() {
		return exe, ""
	}
	if os.SameFile(ai, bi) {
		return a, b
	}
	if ai.Size() != bi.Size() || ai.Size() <= 0 || ai.Size() > maxUpgradePackage {
		return exe, ""
	}
	hashFile := func(p string) ([]byte, error) {
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		h := sha256.New()
		_, err = io.Copy(h, io.LimitReader(f, maxUpgradePackage+1))
		return h.Sum(nil), err
	}
	ah, ae := hashFile(a)
	bh, be := hashFile(b)
	if ae == nil && be == nil && bytes.Equal(ah, bh) {
		return a, b
	}
	return exe, ""
}

func prepareUpgradeAlias(stage, alias string) (string, error) {
	pattern := ".dir-serve-alias-*"
	if runtime.GOOS == "windows" {
		pattern += ".exe"
	}
	f, err := os.CreateTemp(filepath.Dir(alias), pattern)
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err = f.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	if err = os.Remove(name); err != nil {
		return "", err
	}
	if err = os.Link(stage, name); err == nil {
		return name, nil
	}
	src, err := os.Open(stage)
	if err != nil {
		return "", err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return "", err
	}
	dst, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil {
		os.Remove(name)
		return "", copyErr
	}
	if closeErr != nil {
		os.Remove(name)
		return "", closeErr
	}
	return name, nil
}
