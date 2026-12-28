# Registro di validazione

Non dichiarare conclusa la fase 1 sulla base della sola compilazione o di una prova LAN.

| Verifica | Stato iniziale |
|---|---|
| Analisi sorgente TailRemoteX11 e licenza | Completata; base e confini in ARCHITECTURE.md |
| WSS Engine.IO 4 + Socket.IO CONNECT su MiroTalk reale | Riuscito il 28 dicembre 2026 |
| Test Go, race detector, vet | Riusciti il 28 dicembre 2026 |
| Compilazione prototipo Linux AMD64/ARM64 | Riuscita il 28 dicembre 2026 |
| Due client Go con signaling MiroTalk reale | Eco autenticata locale IPv4 e uscita 0 di entrambi riuscite il 28 dicembre 2026; non valida ancora la prova WAN |
| Computer su reti diverse, senza VPN e port forwarding | Riuscita il 28 dicembre 2026: desktop su rete domestica, portatile su hotspot con soli dati mobili |
| Percorso diretto senza TURN | Riuscito: UDP/IPv4, srflx ↔ srflx, indirizzi pubblici distinti, TURN non configurato |
| Hole punching IPv4 fra NAT distinti | Riuscito con -ipv4 su entrambi i programmi |
| TURN con credenziali autorizzate | Non provato; nessuna credenziale inclusa |
| Riconnessione dopo perdita rete | Osservati tentativi automatici durante i cambi Wi-Fi/hotspot; connessione finale riuscita |
| Desktop, input, audio, clipboard e file | Non integrati: fase 2 subordinata al gate |

Per ogni prova registrare revisione, versioni, data UTC, architetture, tipo delle due reti, assenza di VPN/port forwarding, URL signaling (se pubblicabile), flag ICE, esito di entrambi i programmi e `authenticated_path` anonimizzato. Conservare log grezzi e identità fuori dal repository. In caso di timeout distinguere errore WSS, gathering ICE, connessione ICE e mTLS. Un NAT simmetrico o un firewall restrittivo può richiedere TURN.

Non inserire IP dei dispositivi, certificati o chiavi personali nel resoconto pubblico.

## Collaudo WAN finale — 28 dicembre 2026

**Fase 1 validata.** Il desktop Linux AMD64 è rimasto sulla rete domestica; il portatile Linux AMD64 è stato collegato a un hotspot cellulare, dopo aver disattivato la Wi-Fi del telefono. Nessuna VPN NetworkManager attiva rilevata durante la preparazione, nessun port forwarding aggiunto o configurazione MiroTalk modificata. Entrambi i runner rimuovevano dall'ambiente tutte le variabili TURN.

Alle **12:42:04 UTC** entrambi i peer hanno registrato un percorso `P2P direct`, `protocol=udp`, `local_type=srflx`, `remote_type=srflx`, con indirizzi IPv4 pubblici distinti e autenticazione `mutual_tls=true`. Messaggio ed eco: 34 byte. Il mittente ha registrato `proof_complete` alle 12:42:05 UTC; il ricevente alle 12:42:10 UTC. **Entrambi i processi hanno terminato con codice 0**, entrambi i file di risultato riportano `COMPLETATO`. Log acquisiti da entrambi i dispositivi via SSH noto dopo il rientro del portatile in LAN; indirizzi e certificati esclusi da questo resoconto pubblico.

Le prove precedenti hanno evidenziato due casi corretti prima del collaudo finale: rifiuto di LAN/hairpin con medesimo indirizzo pubblico, e chiusura prematura dopo l'ultimo messaggio. La versione finale usa ricevuta applicativa e chiusura TLS riconoscibile. Una mappatura STUN dello stesso socket locale può essere usata per validare un candidato host locale privato; non basta conoscere il tipo di candidato per stabilire la topologia.

Il server notifiche del portatile ha restituito un errore D-Bus al termine: il popup non è stato mostrato, ma esito su disco e codice di uscita sono stati verificati direttamente. Questo problema del desktop non altera il collaudo del trasporto.

SHA-256 delle evidenze private (i file grezzi non sono pubblicati):

```text
8f755cd377c87ce6892d41653e44544c72b79a463a63e82362bd40d892d18c25  sender log
ca372d51c6318b1cbc5e085a841ea643839e5d2da2f73e3b8fb2c97a2261d6f5  receiver log
2ea4cdd0e567ca9a76883de7e774482c4c527c11bc7f70d6f9535690a536f7c5  p2p-send linux-amd64
a7cbcef609b7f6e15d89ea08093f0c7a29464efdfbedbe53a2deb9bc94cf8ba6  p2p-listen linux-amd64
```

Il collaudo dimostra la fattibilità per le due reti provate; non garantisce connessioni dirette con ogni NAT/firewall. TURN rimane un fallback configurabile ma non ancora collaudato con credenziali autorizzate. La scelta confermata per la fase 2 è un viewer da browser puro, anche mobile, senza client Go sul dispositivo del viewer.

## Integrazione browser — ambiente isolato, 28 dicembre 2026

Il gate Go↔Go precedente è stato completato prima dell’integrazione. Questi controlli desktop usano un host Linux X11/Xvfb isolato e Chrome su localhost sicuro, con signaling MiroTalk reale invariato. Non sono una seconda prova WAN desktop.

| Controllo eseguito | Esito |
|---|---|
| Browser con chiave non autorizzata nella stanza | Offerta rifiutata, nessun accesso alle API |
| Autorizzazione fuori banda del codice pubblico | Connessione browser riuscita, pin host verificato |
| Video nativo H264 | Riproduzione effettiva 1280×720, media readyState 4 |
| Mouse e tastiera WebRTC | Spostamento cursore e testo `abc` ricevuti nel terminale del desktop virtuale |
| File sintetico, upload 1 MiB | 1.048.576 byte, SHA256 identico alla sorgente |
| Staging clipboard file | Upload riuscito, clipboard nativa text/uri-list e notifica Download nel viewer |
| Contenuto download tramite API DataChannel | HTTP 200, 1.048.576 byte, SHA256 `fbbab289f7f94b25736c58be46a994c441fd02552cc6022352e3d86d2fab7c83` |
| Destinazione upload nascosta non ammessa | HTTP 403, protezione nativa conservata |
| Audio nativo → Opus → browser | Campioni reali ricevuti, AUDIO PASS, RMS massimo 0,386897; uscita di test isolata e silenziosa |
| Worker download | Registrato/attivo e viewer controllato; instradamento al peer autenticato |

Il controllo dell’hash del download usa una copia della risposta nel solo harness di test da 1 MiB; il prodotto mantiene il flusso con crediti, senza bufferizzare l’intero file. Il salvataggio finale nel gestore download del browser non è ancora confermato dall’automazione: nessun evento download osservato. Non equiparare il controllo dei byte ricevuti al collaudo del file salvato.

Da completare separatamente: desktop browser fra reti WAN differenti, dispositivi mobili fisici, combinazioni NAT/firewall diverse, TURN con credenziali autorizzate e tutte le funzioni native ereditate. Nessun test può garantire il percorso diretto per ogni NAT.

La revoca di un browser attivo è stata provata rimuovendo temporaneamente la sua chiave dal profilo isolato: chiusura del trasporto e del desktop, ritorno al pannello di autorizzazione. L’elenco è stato ripristinato dal test. Le suite native originali per CLI e updater non si applicano al companion Pion (comandi intenzionalmente disabilitati): un test dedicato verifica invece il rifiuto di gestione VPN/updater e listener diretto.

Controlli aggiuntivi dell’integrazione:

- Ripristinata l’autorizzazione, il viewer ha ristabilito automaticamente API e desktop. Anche il riavvio del solo host di test ha consentito la riconnessione senza nuovo abbinamento.
- Layout browser con viewport interna 390 px: larghezza contenuto/scroll entrambe 390 px, video 1280×720, readyState 4. È un controllo responsive, non un test su telefono fisico.
- Build locale AMD64 completa: race detector/vet Go, suite Node e tutti i 37 CTest nativi passati. I test Xvfb sono isolati dai temi del cursore dell’utente; ambiente DISPLAY/sessione reale escluso. Una precedente asserzione temporale del test peers ereditato è fallita sotto carico ed è passata nella successiva esecuzione completa, senza modifiche al test.
- Test automatici del worker download: byte range corretti, percorso di hosting non radice, limite del buffer/crediti, rifiuto senza viewer attivo. Corretto un doppio invio di credito quando il pull dello stream avveniva durante enqueue.
- Le prime build GitHub AMD64/ARM64 hanno compilato l’host e superato i test media/input/cattura disponibili, ma il controllo del companion è fallito per la ricerca della libreria condivisa nella directory di build. Corretto mantenendo `$ORIGIN` nel pacchetto e un collegamento di test nella directory di compilazione; build successive da registrare dopo l’esito effettivo.

Il controllo temporale ereditato `test_peers_auth` è risultato instabile sotto carico (soglia di 10 ms comprendente scheduling e serializzazione JSON). La soglia è stata portata a 200 ms, ancora inferiore ai 250 ms del probe simulato; gli assert sul numero di probe, sulla cache e sui risultati restano presenti. Nessuna modifica al comportamento del prodotto o alla logica di autorizzazione.


## Distribuzione sperimentale completata

- Codice distribuito: `d00142a4d507a4f9847113ede75260298ed7959a`, tag [v0.2.0-rc.1](https://github.com/vroby65/p2pRemote/releases/tag/v0.2.0-rc.1).
- [CI AMD64/ARM64 riuscita](https://github.com/vroby65/p2pRemote/actions/runs/52319652342): entrambi i job conclusi con successo, Go race/vet, suite Node e test nativi. I controlli hardware non disponibili sul runner sono segnalati come skipped, senza affermare un collaudo delle GPU fisiche.
- Due archivi Linux pubblicati con licenze, revisione sorgente e checksum. Nessuna chiave o credenziale inclusa.
- Viewer statico HTTPS [pubblicato su GitHub Pages](https://vroby65.github.io/p2pRemote/). Prova reale dal sito pubblico contro il pacchetto Linux: nuova chiave browser abbinata, autenticazione riuscita, API operative e video 1280×720 con readyState 4. Questo prova anche il routing sotto `/p2pRemote/`, senza agente locale sul viewer.
- Pacchetto locale verificato: checksum binari corretti; API loopback senza capacità privata HTTP 403; CLI rifiuta origin invalido senza creare un’identità parziale, preserva l’identità esistente, chiave privata 0600, codice pairing invalido rifiutato, URL HTTPS sotto un percorso conservato.

Restano i limiti manuali indicati sopra, incluso il salvataggio finale del file nel gestore download. La pubblicazione è una prerelease sperimentale e non estende la prova WAN Go↔Go a un collaudo desktop WAN o mobile non eseguito.

## Correzione del flusso di condivisione — 0.2.1

Su richiesta dell’utente, il comando senza parametri e la voce menu devono aprire una finestra con il link da inviare, avviando soltanto il servizio p2pRemote. Nessun browser aperto sul mittente, nessun comando di pairing per il destinatario. MiroTalk rimane solo il signaling già autorizzato; sito, configurazione e servizio MiroTalk non vengono aperti o modificati. TailRemote installato rimane indipendente.

Controlli eseguiti prima della distribuzione:

- Test del vero comando Go senza argomenti: invoca il dialogo adiacente con la configurazione utente.
- Test GTK su Xvfb: finestra, Copia link, Nuovo link, Ferma servizio; nessuna apertura di browser nel controller.
- Test Go: JWK privata0600, riapertura con link invariato, invito autorizzato, firma JWS valida, stanza insufficiente, vecchio link revocato dopo rotazione.
- Test Web Crypto: import non esportabile della chiave d’invito, firma/verifica SDP; inviti invalidi o pubblici senza chiave privata rifiutati.
- Test di isolamento: ambiente ereditato non devia le impostazioni nei file TailRemote; directory di stato/cache p2pRemote distinte; il servizio non stampa il link privato.
- Build locale: Go race/vet, 58 test Node, test Python/GTK e 37 CTest tutti riusciti.
- Browser reale con host su Xvfb, signaling MiroTalk esistente e `authorized.json` vuoto: apertura del link, video1280×720 readyState4, pannello pairing non visibile. Nessun comando pair eseguito.
- Secondo browser con stesso host/stanza ma senza credenziale del link: nessun accesso, videoWidth0. Rotazione dell’invito: vecchio browser disconnesso e ritorno al pannello di connessione. Apertura del nuovo invito: collegamento ristabilito, video1280×720 readyState4 senza pairing.

Una vecchia istanza p2pRemote avviata manualmente occupava il listener; arrestata soltanto quella per svolgere il collaudo. Il dialogo ora controlla che il proprio backend risponda prima di presentare il servizio come attivo.
