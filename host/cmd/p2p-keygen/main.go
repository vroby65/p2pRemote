// SPDX-License-Identifier: AGPL-3.0
package main

import (
	"flag"
	"github.com/vroby65/p2pRemote/host/internal/identity"
	"log"
)

func main() {
	cert := flag.String("cert", "identity.pem", "public certificate output")
	key := flag.String("key", "identity.key", "private key output")
	flag.Parse()
	if err := identity.Generate(*cert, *key); err != nil {
		log.Fatal(err)
	}
	log.Printf("identity created; share only %s via a trusted channel", *cert)
}
