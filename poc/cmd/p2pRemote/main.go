// SPDX-License-Identifier: AGPL-3.0
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/vroby65/p2pRemote/poc/internal/browserhost"
	"github.com/vroby65/p2pRemote/poc/internal/identity"
	"github.com/vroby65/p2pRemote/poc/internal/webauth"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"syscall"
)

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	dir = filepath.Join(dir, "p2pRemote")
	root := flag.NewFlagSet("p2pRemote", flag.ExitOnError)
	root.StringVar(&dir, "config-dir", dir, "private configuration directory")
	root.Parse(os.Args[1:])
	args := root.Args()
	if len(args) == 0 {
		log.Fatal("usage: p2pRemote [-config-dir DIR] init|pair|link|start")
	}
	switch args[0] {
	case "init":
		f := flag.NewFlagSet("init", flag.ExitOnError)
		signal := f.String("signal", "", "MiroTalk HTTPS origin (required)")
		room := f.String("room", "", "room (random by default)")
		viewer := f.String("viewer", "https://vroby65.github.io/p2pRemote/", "HTTPS viewer URL")
		f.Parse(args[1:])
		if *signal == "" {
			log.Fatal("-signal is required")
		}
		if *room == "" {
			*room = "p2premote-" + webauth.Nonce()[:22]
		}
		config := browserhost.Config{Signal: *signal, Room: *room, ViewerURL: *viewer, STUN: "stun:stun.l.google.com:19302"}
		if err = config.Validate(); err != nil {
			log.Fatal(err)
		}
		if err = os.MkdirAll(dir, 0700); err != nil {
			log.Fatal(err)
		}
		if err = identity.Generate(filepath.Join(dir, "identity.pem"), filepath.Join(dir, "identity.key")); err != nil {
			log.Fatal(err)
		}
		raw, _ := json.MarshalIndent(config, "", "  ")
		if err = os.WriteFile(filepath.Join(dir, "config.json"), raw, 0600); err != nil {
			log.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "authorized.json"), []byte("[]\n"), 0600); err != nil {
			log.Fatal(err)
		}
		if _, err = browserhost.Load(dir); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Identity created. Open the link, then authorize the browser's public pairing code with 'pair'.")
		printLink(dir)
	case "pair":
		if len(args) != 2 {
			log.Fatal("pair requires the browser's public pairing code")
		}
		pub, e := base64.RawURLEncoding.DecodeString(args[1])
		if e != nil || len(pub) != ed25519.PublicKeySize {
			log.Fatal("invalid Ed25519 public pairing code")
		}
		path := filepath.Join(dir, "authorized.json")
		raw, e := os.ReadFile(path)
		if e != nil {
			log.Fatal(e)
		}
		var keys []string
		if e = json.Unmarshal(raw, &keys); e != nil {
			log.Fatal(e)
		}
		for _, key := range keys {
			if key == args[1] {
				fmt.Println("Browser already authorized")
				return
			}
		}
		keys = append(keys, args[1])
		raw, _ = json.MarshalIndent(keys, "", "  ")
		if e = os.WriteFile(path, raw, 0600); e != nil {
			log.Fatal(e)
		}
		fmt.Println("Authorized browser:", webauth.KeyID(pub))
	case "link":
		printLink(dir)
	case "start":
		if _, err = browserhost.Load(dir); err != nil {
			log.Fatal(err)
		}
		executable, err := os.Executable()
		if err != nil {
			log.Fatal(err)
		}
		base := filepath.Dir(executable)
		native := filepath.Join(base, "p2premote-native")
		web := filepath.Join(base, "web")
		if _, err = os.Stat(native); err != nil {
			log.Fatal("p2premote-native must be next to the launcher")
		}
		runtime := filepath.Join(dir, "runtime")
		if err = os.MkdirAll(runtime, 0700); err != nil {
			log.Fatal(err)
		}
		env := append(os.Environ(), "P2PREMOTE_CONFIG_DIR="+dir, "TAILREMOTE_SETTINGS_PATH="+filepath.Join(runtime, "settings.json"))
		printLink(dir)
		if err = syscall.Exec(native, []string{native, "up", "--port", "7446", "--no-serve", "--allow-local", "--web-dir", web}, env); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatal("unknown command")
	}
}
func printLink(dir string) {
	h, err := browserhost.Load(dir)
	if err != nil {
		log.Fatal(err)
	}
	u, err := url.Parse(h.Config.ViewerURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"))) {
		log.Fatal("viewer needs HTTPS or localhost")
	}
	fragment := url.Values{"signal": {h.Config.Signal}, "room": {h.Config.Room}, "host": {base64.RawURLEncoding.EncodeToString(h.Key.Public().(ed25519.PublicKey))}, "stun": {h.Config.STUN}}
	u.Fragment = ""
	u.RawFragment = ""
	fmt.Println(u.String() + "#" + fragment.Encode())
}
