package main

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"strings"

	"wolmuti-blacklist-monitor/motore"
)

// cli: controllo da riga di comando, es. "wbm 203.0.113.25" oppure "wbm example.com".
// Esce con 0 se è libero, 1 se è in lista, 2 se il dato è sbagliato, 3 se nessuna lista ha risposto.
func cli(args []string) int {
	var ips []netip.Addr
	domain := ""
	if a, err := netip.ParseAddr(args[0]); err == nil && a.Is4() {
		ips = append(ips, a)
	} else if _, d, err := motore.SplitEmail(args[0]); err == nil {
		domain = d
	} else if d, err := motore.CleanDomain(args[0]); err == nil {
		domain = d
	} else {
		fmt.Fprintln(os.Stderr, T("cli_bad"))
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	findDataDir()
	cfg := defaultConfig()
	if c, err := loadConfig(configPath()); err == nil {
		cfg = c
		langSetting.Store(c.Settings.Lang)
	}
	res := motore.CheckLists(ctx, net.DefaultResolver, activeLists(cfg.Settings), ips, domain)
	if len(res) == 0 {
		fmt.Println(T("cli_nolists"))
		return 3
	}
	code := 0
	for _, r := range res {
		var names []string
		for _, f := range r.Findings {
			names = append(names, f.Name)
		}
		for _, l := range motore.Lists {
			if l.ID == r.List && len(names) == 0 {
				names = []string{l.Name}
			}
		}
		fmt.Printf("%-24s %s\n", strings.Join(names, ", "), T("rs_"+r.State))
		if r.State == motore.Listed {
			code = 1
		}
	}
	if !online(res) {
		return 3
	}
	return code
}
