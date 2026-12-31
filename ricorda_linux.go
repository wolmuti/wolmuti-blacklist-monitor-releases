package main

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"strings"
	"time"
)

// systemKeys usa il portachiavi del desktop con secret-tool. La password passa da stdin.
type systemKeys struct{}

func (systemKeys) ready() bool {
	_, err := exec.LookPath("secret-tool")
	return err == nil && os.Getenv("DBUS_SESSION_BUS_ADDRESS") != ""
}

func secretTool(in string, args ...string) (string, error) {
	ctx, stop := context.WithTimeout(context.Background(), time.Minute) // può chiedere di sbloccare il portachiavi
	defer stop()
	c := exec.CommandContext(ctx, "secret-tool", args...)
	c.Stdin = strings.NewReader(in)
	b, err := c.Output()
	return strings.TrimSpace(string(b)), err
}

func (systemKeys) set(id, secret string) error {
	_, err := secretTool(base64.StdEncoding.EncodeToString([]byte(secret)), "store", "--label="+keyService, "app", "wolmuti-blacklist-monitor", "id", id)
	return err
}

func (systemKeys) get(id string) (string, error) {
	s, err := secretTool("", "lookup", "app", "wolmuti-blacklist-monitor", "id", id)
	if err != nil || s == "" {
		return "", errNoKeys
	}
	b, err := base64.StdEncoding.DecodeString(s)
	return string(b), err
}

func (k systemKeys) del(id string) error {
	if k.ready() {
		secretTool("", "clear", "app", "wolmuti-blacklist-monitor", "id", id)
	}
	return nil
}
