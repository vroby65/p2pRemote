# p2pRemote

[English](README.en.md) · [Sorgente](https://github.com/vroby65/p2pRemote) · [Download Linux](https://github.com/vroby65/p2pRemote/releases/tag/v0.2.0-rc.1)

Accesso remoto Linux da **browser puro**, anche su telefono/tablet, con Pion WebRTC per Go. Fork indipendente di [TailRemoteX11](https://github.com/iamcheyan/tailremotex11) e [TailRemote](https://github.com/LewisOrton/tailremote), con interfaccia e cattura/input/audio/clipboard/file riutilizzati. Licenza **AGPL-3.0**, storia e copyright originali conservati.

**Versione sperimentale 0.2.0.** Connessione ICE/STUN senza VPN né port forwarding; TURN opzionale per i NAT/firewall che impediscono il percorso diretto. MiroTalk P2P serve solo per il signaling. Nessuna modifica alla sua configurazione di produzione. La stanza non autorizza l’accesso: host e browser verificano reciprocamente chiavi Ed25519 abbinate fuori banda.

La prova IPv4 WAN Go↔Go è riuscita fra due reti reali diverse, con candidati srflx e nessun TURN. L’integrazione browser è collaudata separatamente in ambiente locale: non equivale a una prova desktop WAN o su tutti i telefoni. Vedere [esiti e limiti](docs/p2premote/VALIDATION.md).

## Avvio

Usare il pacchetto della propria architettura Linux AMD64/ARM64 oppure [compilare dai sorgenti](#compilazione). Conservare insieme `p2pRemote`, `p2premote-native`, `libpion-tailrtc.so` e `web/`. Avviare nella sessione grafica dell’utente, senza root. Il backend conserva i requisiti nativi TailRemote: X11 è il percorso collaudato, audio PipeWire/PulseAudio e codec di sistema. Non viene installato alcun servizio automaticamente.

```sh
./p2pRemote init -signal https://mirotalk.example.org -viewer https://viewer.example.org/p2pRemote/
./p2pRemote start
```

Il server MiroTalk deve essere autorizzato e compatibile con il [protocollo documentato](docs/p2premote/SIGNALING.md). Il viewer è la cartella `web/` pubblicata su un origin HTTPS fidato; funziona anche sotto un percorso. Non servono API o processi Go sul telefono. Per sviluppo è ammesso HTTP su localhost. Il viewer pubblico predefinito è [vroby65.github.io/p2pRemote](https://vroby65.github.io/p2pRemote/); è possibile indicare il proprio hosting statico.

1. Aprire nel browser il collegamento stampato dall’host, ricevuto tramite un canale fidato: contiene il pin pubblico dell’host nel frammento URL.
2. Il browser mostra il proprio codice pubblico. Controllarlo sul dispositivo desiderato e autorizzarlo dal terminale dell’host:

   ```sh
   ./p2pRemote pair CODICE_PUBBLICO_DEL_BROWSER
   ```

3. Premere **Riprova**, oppure attendere la riconnessione. Il codice non è una password: autorizzare soltanto browser conosciuti, mai un codice fornito da uno sconosciuto nella stanza.

Il profilo browser conserva una chiave privata non esportabile in IndexedDB. Ogni telefono/browser/profilo va abbinato separatamente. La navigazione privata o la cancellazione dei dati del sito richiedono un nuovo abbinamento. Servono WebRTC, Web Crypto Ed25519 e contesto sicuro; i browser meno recenti possono non supportarli. Il download in streaming richiede Service Worker e autorizzazione del browser al download.

La configurazione privata è in `~/.config/p2pRemote/`: `config.json`, `identity.pem`, `identity.key`, `authorized.json`, `runtime/`. Per cambiarla usare `-config-dir DIR` **prima** del sottocomando. `link` ristampa l’invito. Per revocare un browser rimuovere il suo codice da `authorized.json`: le richieste sono ricontrollate e il keepalive chiude anche le sessioni media entro circa 5 secondi. Tenere l’orologio sincronizzato. Una sola sessione viewer è attiva per host; un nuovo browser autorizzato sostituisce il precedente.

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

## Compilazione

Richiede Go 1.26, compilatore C, CMake, pkg-config e dipendenze native. Su Ubuntu 24.04 la lista esatta è nel [workflow desktop](.github/workflows/desktop.yml). Compilare nativamente su ciascuna architettura: il ponte `c-shared` richiede CGO e le librerie della destinazione; il solo prototipo può essere cross compilato senza C.

```sh
(cd poc && go test -race -timeout=90s ./... && go vet ./...)
node --test tests/*.test.mjs
scripts/build-p2premote.sh
```

Il comando esegue anche CTest e crea `dist/p2pRemote-linux-<arch>.tar.gz`, con binari, viewer, licenze, revisione sorgente e checksum. La CI costruisce AMD64 e ARM64. Nessuna dipendenza JavaScript aggiuntiva né servizio signaling dedicato. Il piccolo client Socket.IO gestisce soltanto il sottoinsieme MiroTalk necessario.

## Documentazione e licenza

- [Architettura e autenticazione](docs/p2premote/ARCHITECTURE.md), [sicurezza](SECURITY.md).
- [Protocollo MiroTalk](docs/p2premote/SIGNALING.md), [collaudi](docs/p2premote/VALIDATION.md).
- [Prototipo Go↔Go e prova WAN](docs/p2premote/POC.md).
- [README originale](docs/p2premote/TAILREMOTE-X11-README.md), [licenza](LICENSE), [dipendenze](docs/p2premote/DEPENDENCIES.md).

Le funzioni native ereditate non sono tutte ricollaudate sul nuovo trasporto. Aggiornamento automatico e listener diretto/VPN originali sono disabilitati nel percorso p2pRemote. macOS/Windows conservano i sorgenti storici e non sono distribuzioni Pion supportate. Il collegamento **Source · AGPL-3.0** nella UI permette di ottenere il sorgente: chi modifica e offre il servizio deve rispettare gli obblighi della licenza.
