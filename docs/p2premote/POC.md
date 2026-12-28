> Documento storico del prototipo Go↔Go; per l’integrazione browser vedere il README principale. I comandi assumono la radice del repository.

# p2pRemote

[English](../../README.en.md)

Progetto indipendente derivato da [TailRemoteX11](https://github.com/iamcheyan/tailremotex11), a sua volta basato su [TailRemote](https://github.com/LewisOrton/tailremote). Licenza **AGPL-3.0**, avvisi e storia originali conservati.

**Stato: fase 1, proof of concept.** I programmi Go in `host/` scambiano testo su un WebRTC DataChannel Pion, tramite il signaling Socket.IO di un server MiroTalk P2P esistente. Non forniscono ancora accesso al desktop. I sorgenti C e il viewer originali sono conservati per la fase successiva; eseguirli avvia il prodotto originale, ancora dipendente dal suo modello di rete e autenticazione.

**Prova WAN IPv4 riuscita il 28 dicembre 2026:** due reti reali diverse, candidati srflx, dati diretti senza TURN, autenticazione reciproca e uscita 0 su entrambi i peer. La fase 2 può ora procedere verso il viewer da browser puro. L’integrazione desktop non è ancora implementata. Una prova locale o due namespace di rete non bastano a validare il NAT traversal su Internet. Esiti e limiti devono essere registrati in [VALIDATION.md](VALIDATION.md).

## Compilazione e test

Richiede Go 1.26 e accesso al proxy dei moduli al primo avvio. Nessuna dipendenza C per il prototipo.

```sh
cd host
go test -race -timeout=90s ./...
go vet ./...
mkdir -p bin
for name in p2p-keygen p2p-listen p2p-send; do
  CGO_ENABLED=0 go build -trimpath -o "bin/$name" "./cmd/$name"
done
```

Il controllo di regressione `host/scripts/check-mirotalk.sh https://mirotalk.example.org` usa due processi locali con un server autorizzato; richiede i binari in `host/bin/linux-<arch>/` e verifica anche la chiusura ordinata dei due peer. Non dimostra il NAT traversal WAN.

Per ARM64 usare `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ...`; per AMD64 `GOARCH=amd64`. Le compilazioni riguardano il prototipo, non l'host grafico originale.

## Prova fra due computer

Sul computer A e sul computer B, generare identità **distinte**:

```sh
umask 077
./bin/p2p-keygen -cert identity.pem -key identity.key
```

Scambiare i soli `identity.pem` tramite un canale fidato (per esempio SSH verificato), salvando quello dell'altro computer come `peer.pem`. Non ottenere questo certificato dalla stanza MiroTalk. La chiave `.key` resta privata e non va inviata a terzi. I certificati durano un anno; il rinnovo richiede un nuovo scambio fidato.

Scegliere una stanza dedicata e lo stesso origin HTTPS. Su B:

```sh
./bin/p2p-listen -signal https://mirotalk.example.org -room p2premote-test \
  -cert identity.pem -key identity.key -peer-cert peer.pem \
  -once -duration 15m -require-wan -ipv4
```

Su A, collegato a una **rete Internet diversa**:

```sh
./bin/p2p-send -signal https://mirotalk.example.org -room p2premote-test \
  -cert identity.pem -key identity.key -peer-cert peer.pem \
  -once -duration 15m -require-wan -ipv4 -message 'prova p2pRemote'
```

`-require-wan` implica `-require-direct`: occorrono una mappatura pubblica locale/STUN e un candidato remoto pubblico distinti, senza candidati relay. Un candidato locale host privato è ammesso solo se lo stesso socket ha una mappatura STUN pubblica registrata. È una verifica volutamente restrittiva, che può rifiutare connessioni dirette valide; non è una dimostrazione universale della topologia. Documentare separatamente le due reti usate e l'assenza di VPN/port forwarding. `-ipv4` limita i candidati a UDP/IPv4 per verificare il NAT traversal IPv4. Per una prova LAN usare `-require-direct` al posto di `-require-wan`.

Il log `authenticated_path` riporta modalità, tipi, indirizzi, porte e protocollo della coppia ICE selezionata dopo mTLS. `proof_complete` e codice di uscita 0 su entrambi attestano l'eco autenticata. Senza TURN configurato non viene contattato alcun relay, anche se MiroTalk ne propone uno. I log contengono indirizzi IP: conservarli privatamente e pubblicare soltanto un resoconto anonimizzato.

In background usare un gestore di processi, per esempio `systemd-run --user`, con log persistente e notifica desktop basata sul reale codice di uscita. Durante il cambio rete il programma riprova il signaling e ricrea la PeerConnection; l'attesa complessiva è limitata da `-duration`.

## TURN opzionale

Le credenziali autorizzate devono essere fornite **su ciascun peer** tramite ambiente; non salvarle nel repository o negli argomenti della riga di comando:

```text
P2PREMOTE_TURN_URL
P2PREMOTE_TURN_USERNAME
P2PREMOTE_TURN_PASSWORD
```

URL secondo lo standard, per esempio `turn:relay.example.org:443?transport=tcp` o `turns:relay.example.org:443?transport=tcp`, secondo il servizio autorizzato. La sola porta 443 non implica TLS. Con credenziali esplicite, il criterio predefinito `all` consente la selezione ICE diretta o relay. `-ice-policy relay` forza una prova TURN separata e non è compatibile con `-require-direct`/`-require-wan`. Una connessione P2P non è garantita con tutti i NAT/firewall; TURN è necessario in alcuni casi.

## Documentazione

- [Architettura, sicurezza e punti di integrazione](ARCHITECTURE.md)
- [Protocollo MiroTalk verificato](SIGNALING.md)
- [Piano e registro di validazione](VALIDATION.md)
- [README originale TailRemoteX11](https://github.com/vroby65/p2pRemote/tree/1aa2cf03cb71f5a2d273ef9e03dedeab66056b88/docs/p2premote/TAILREMOTE-X11-README.md)
- [Licenza](../../LICENSE), [dipendenze originali](../../THIRD_PARTY_LICENSES.md), [dipendenze Go](DEPENDENCIES.md)

I workflow originali sono archiviati come documentazione per evitare sincronizzazioni o distribuzioni del prodotto TailRemote nel nuovo repository. Il solo workflow attivo verifica e compila il prototipo. Il repository originale, i servizi installati e la configurazione MiroTalk di produzione restano separati da questo progetto.
