package main

import (
	"encoding/base64"
	"fmt"
	"os/exec"
	"strings"
)

// systemKeys usa il Portachiavi. I comandi passano da stdin: la password non compare fra i processi del computer.
type systemKeys struct{}

func (systemKeys) ready() bool { return true }

func (systemKeys) run(line string) (string, error) {
	c := exec.Command("/usr/bin/security", "-i")
	c.Stdin = strings.NewReader(line + "\n")
	b, err := c.Output()
	return strings.TrimSpace(string(b)), err
}

func (k systemKeys) set(id, secret string) error {
	if _, err := k.run(fmt.Sprintf(`add-generic-password -U -a %s -s "%s" -w %s`, id, keyService, base64.StdEncoding.EncodeToString([]byte(secret)))); err != nil {
		return err
	}
	if s, err := k.get(id); err != nil || s != secret { // «security -i» non sempre segnala un comando non riuscito
		return errNoKeys
	}
	return nil
}

func (systemKeys) get(id string) (string, error) {
	o, err := exec.Command("/usr/bin/security", "find-generic-password", "-a", id, "-s", keyService, "-w").Output()
	if err != nil {
		return "", errNoKeys
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(o)))
	return string(b), err
}

func (systemKeys) del(id string) error {
	exec.Command("/usr/bin/security", "delete-generic-password", "-a", id, "-s", keyService).Run()
	return nil
}
