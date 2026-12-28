# p2pRemote

[English](README.en.md) · [Sorgente](https://github.com/vroby65/p2pRemote) · [Download Linux](https://github.com/vroby65/p2pRemote/releases/tag/v0.2.1-rc.1)

Accesso remoto Linux da **browser puro**, anche su telefono/tablet, con Pion WebRTC per Go. Fork indipendente di [TailRemoteX11](https://github.com/iamcheyan/tailremotex11) e [TailRemote](https://github.com/LewisOrton/tailremote), con interfaccia e cattura/input/audio/clipboard/file riutilizzati. Licenza **AGPL-3.0**, storia e copyright originali conservati.

**Versione sperimentale 0.2.1.** Connessione ICE/STUN senza VPN né port forwarding; TURN opzionale per i NAT/firewall che impediscono il percorso diretto. MiroTalk P2P serve solo per il signaling. Nessuna modifica alla sua configurazione di produzione. La stanza non autorizza l’accesso: host e destinatario verificano reciprocamente le firme Ed25519: il link privato conferisce l’accesso senza esporre la credenziale al signaling.

La prova IPv4 WAN Go↔Go è riuscita fra due reti reali diverse, con candidati srflx e nessun TURN. L’integrazione browser è collaudata separatamente in ambiente locale: non equivale a una prova desktop WAN o su tutti i telefoni. Vedere [esiti e limiti](docs/p2premote/VALIDATION.md).

## Installazione e utilizzo

Estrarre il pacchetto Linux AMD64/ARM64 della propria architettura e, dalla cartella estratta, eseguire:

```sh
./install.sh
p2pRemote
```

L’installazione è per il proprio utente. Si può anche lanciare `p2premote` in minuscolo oppure scegliere **p2pRemote** nel menu applicazioni. Senza parametri il programma avvia il proprio servizio in background e apre una finestra con l’indirizzo per controllare questo PC.

1. Premere **Copia link**.
2. Inviarlo alla persona desiderata tramite Telegram, posta, WhatsApp o un altro canale fidato.
3. Il destinatario apre il link nel browser e si collega al desktop, anche da telefono o tablet compatibile.

**Chi possiede il link può controllare il PC.** Il link include una credenziale privata nel frammento URL, separata dall’identificativo della stanza. **Nuovo link** revoca il precedente; **Ferma servizio** interrompe l’accesso e revoca il link. Chiudere la finestra lascia il servizio attivo. L’avvio automatico al login resta disattivato.

Il programma apre soltanto la propria finestra. Non apre il browser sul PC controllato e non avvia TailRemote o Tailscale. Usa il signaling MiroTalk già configurato senza aprirne il sito, installarlo o modificarne la configurazione. Il viewer pubblico è [vroby65.github.io/p2pRemote](https://vroby65.github.io/p2pRemote/); il collegamento completo da condividere è quello mostrato nella finestra.

La configurazione privata è in `~/.config/p2pRemote/`: `config.json`, identità host, `invitation.json`, `authorized.json` e `runtime/`. `invitation.json` è una chiave privata: non va pubblicato o inserito nel repository. La cache file usa `~/.cache/p2pRemote/`, separata da TailRemote. Il link viene mantenuto riaprendo la finestra mentre il servizio è attivo; dopo un arresto, il nuovo avvio dalla finestra genera un link nuovo. I riavvii automatici del servizio dopo un errore conservano il link per consentire la riconnessione.

Comandi avanzati: `start` avvia in primo piano, `link` stampa il link privato, `renew-link` lo rinnova; `pair` rimane disponibile per chiavi browser approvate manualmente. Il servizio non stampa il link privato nei log. `-config-dir DIR` precede il sottocomando. Per configurare un altro server o hosting statico usare `init -signal https://mirotalk.example.org -viewer https://viewer.example.org/project/` su un nuovo profilo.

Il dialogo Linux usa Python 3 e GTK3 (`python3-gi`, `gir1.2-gtk-3.0`); cattura e codec mantengono le dipendenze native del progetto. Avviare nella sessione grafica dell’utente. Il viewer richiede WebRTC, Web Crypto Ed25519 e contesto HTTPS sicuro. Il download in streaming richiede Service Worker e autorizzazione del browser al download. Una sola connessione viewer è attiva per host.

## Trasporto e stato

Le API e i file passano su DataChannel affidabili e cifrati; input/clipboard riusano i canali originali, video H264/H265 e audio Opus usano tracce WebRTC. L’SDP iniziale è firmato JWS EdDSA e verificato prima di aprire il trasporto. Le successive offerte media viaggiano solo nelle API autenticate. Il listener C è sul solo loopback `127.0.0.1:7446`, protetto da una capacità privata; non va pubblicato con un proxy.

L’indicatore distingue **API** e **Desktop**, ciascuno con `LAN`, `P2P diretta`, `TURN relay` o attesa ICE. LAN è un’euristica basata su indirizzi privati, non una prova topologica. Keepalive ogni 5 secondi, timeout 15 secondi e riconnessione automatica; i file interrotti non vengono ripresi automaticamente. La perdita del signaling non interrompe da sola un canale dati funzionante.

## TURN opzionale

L’host usa solo credenziali autorizzate fornite tramite ambiente:

```text
P2PREMOTE_TURN_URL
P2PREMOTE_TURN_USERNAME
P2PREMOTE_TURN_PASSWORD
```

Per esempio URL `turns:relay.example.org:443?transport=tcp`, secondo il provider. Il browser può inserire le proprie credenziali nella sezione TURN dell’abbinamento; restano in memoria. Dopo l’autenticazione, le impostazioni ICE dell’host sono usate per la connessione media. Non vengono usate le credenziali proposte da MiroTalk. Non inserire segreti nel repository o nel collegamento. La porta 443 da sola non significa TLS. Il fallback TURN non è ancora collaudato con credenziali di produzione.

## Struttura del progetto

- `host/` — servizio Go, WebRTC/Pion e autenticazione.
- `linux/` — cattura del desktop, audio, input e codec nativi.
- `desktop/` — dialogo GTK per condividere il link.
- `web/` — viewer utilizzabile nel browser.
- `shared/`, `tailrtc/` — codice condiviso e ABI nativa ereditata.
- `scripts/`, `tests/`, `docs/` — build, test e documentazione.

## Compilazione

Richiede Go 1.26, compilatore C, CMake, pkg-config e dipendenze native. Su Ubuntu 24.04 la lista esatta è nel [workflow desktop](.github/workflows/desktop.yml). Compilare nativamente su ciascuna architettura: il ponte `c-shared` richiede CGO e le librerie della destinazione; il solo prototipo può essere cross compilato senza C.

```sh
(cd host && go test -race -timeout=90s ./... && go vet ./...)
node --test tests/*.test.mjs
scripts/build-p2premote.sh
```

Il comando esegue anche CTest e crea `dist/p2pRemote-linux-<arch>.tar.gz`, con binari, viewer, licenze, revisione sorgente e checksum. La CI costruisce AMD64 e ARM64. Nessuna dipendenza JavaScript aggiuntiva né servizio signaling dedicato. Il piccolo client Socket.IO gestisce soltanto il sottoinsieme MiroTalk necessario.

## Documentazione e licenza

- [Architettura e autenticazione](docs/p2premote/ARCHITECTURE.md), [sicurezza](SECURITY.md).
- [Protocollo MiroTalk](docs/p2premote/SIGNALING.md), [collaudi](docs/p2premote/VALIDATION.md).
- [Prototipo Go↔Go e prova WAN](docs/p2premote/POC.md).
- [README originale](https://github.com/vroby65/p2pRemote/tree/1aa2cf03cb71f5a2d273ef9e03dedeab66056b88/docs/p2premote/TAILREMOTE-X11-README.md), [licenza](LICENSE), [dipendenze](docs/p2premote/DEPENDENCIES.md).

Le funzioni native ereditate non sono tutte ricollaudate sul nuovo trasporto. Aggiornamento automatico e listener diretto/VPN originali sono disabilitati nel percorso p2pRemote. I sorgenti non supportati di macOS/Windows e il sito originale restano nella cronologia Git, non nella struttura attiva. Il collegamento **Source · AGPL-3.0** nella UI permette di ottenere il sorgente: chi modifica e offre il servizio deve rispettare gli obblighi della licenza.
