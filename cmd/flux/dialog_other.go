//go:build !windows

package main

import "errors"

func chooseCircuit(bool, string, string) (string, error) {
	return "", errors.New("native file dialogs require Windows")
}
