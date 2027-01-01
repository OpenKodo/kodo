//go:build !windows

package config

import "errors"

type windowsDPAPIStore struct{}

func (windowsDPAPIStore) Available() bool            { return false }
func (windowsDPAPIStore) Put(string, string) error   { return errors.New("windows dpapi unavailable") }
func (windowsDPAPIStore) Get(string) (string, error) { return "", errors.New("windows dpapi unavailable") }
func (windowsDPAPIStore) Delete(string) error        { return nil }
