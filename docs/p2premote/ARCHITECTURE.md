# Architettura p2pRemote

Il gate del prototipo è stato superato con una prova IPv4 diretta fra reti reali diverse, documentata in [VALIDATION.md](VALIDATION.md). L’implementazione desktop sperimentale usa un viewer da browser puro. Il repository originale TailRemoteX11 e MiroTalk in produzione non vengono modificati.

```mermaid
flowchart LR
    V[Browser HTTPS: UI TailRemote + Web Crypto] <-->|WSS Socket.IO: SDP firmato JWS| M[MiroTalk P2P esistente]
    H[Go: gateway + Pion] <-->|WSS Socket.IO| M
    V <-->|ICE + STUN: scoperta NAT| S[STUN]
    H <-->|ICE + STUN| S
    V <-->|DTLS / SCTP: controllo e API/file| H
    V <-->|DTLS-SRTP: H264/H265 + Opus| H
    H <-->|ABI TailRTC c-shared| C[Host C: cattura, input, clipboard, file]
    H <-->|HTTP loopback con capacità privata| C
    V <-.->|fallback cifrato, credenziali autorizzate| T[TURN opzionale]
    T <-.-> H
```

## Componenti e riuso

Base: TailRemoteX11 commit `4f7dee6e76e13d3cbb41169e024362f6627f4889`, prevalentemente C/C11. La cattura, l’encoding e le funzioni native rimangono nel codice originale. Il viewer mantiene layout, pannelli, controlli, tastiera touch e coda dei trasferimenti. Nessun framework JavaScript aggiunto.

| Percorso | Responsabilità |
|---|---|
| `host/cmd/p2pRemote` | Identità/configurazione, abbinamento pubblico, invito, avvio companion |
| `host/internal/browserhost` | MiroTalk, verifica offerte autorizzate, DataChannel RPC, keepalive, revoca e cleanup media |
| `host/internal/webauth` | JWS EdDSA standard con Go JOSE; verifiche del contesto e della freschezza |
| `host/internal/native` | Pion media/input, packetizzazione H264/H265, Opus, RTCP, NACK e congestione GCC |
| `host/cmd/pion-tailrtc` | Ponte C/Go compatibile con `tailrtc/include/tailrtc.h` |
| `linux/src/capture`, `host`, `transfer` | Cattura/codec/input/audio/clipboard/file riutilizzati |
| `web/p2p` | Bootstrap firmato, Socket.IO minimo, API HTTP su DataChannel, abbinamento, stato |
| `web/p2p-sw.js` | Download in streaming verso il gestore del browser |

Il launcher esegue `p2premote-native`; il companion carica `libpion-tailrtc.so`. La libreria conserva lo stesso ABI del motore C, sostituendone il trasporto con Pion. Il listener nativo usa solo loopback TCP 7446 e una capacità casuale privata `runtime/local.key`, iniettata dal gateway. Non esiste un listener LAN pubblico. Updater e modalità diretta/VPN originali sono disabilitati nel percorso Pion; gli endpoint RPC corrispondenti sono bloccati.

## Mutua autenticazione browser↔host

Il browser non espone mTLS su DataChannel. L’integrazione usa **JWS compatto EdDSA/Ed25519** tramite Web Crypto e Go JOSE; il prototipo Go↔Go conserva invece mTLS 1.3. Non vengono introdotti algoritmi crittografici propri.

1. L’host genera una chiave Ed25519 privata e un certificato locale; il link ricevuto fuori banda contiene soltanto la chiave pubblica dell’host, oltre a stanza/signaling/STUN.
2. Il browser genera una chiave non esportabile, persistita in IndexedDB. Il suo codice pubblico deve essere approvato sull’host attraverso un canale fidato.
3. L’offerta SDP completa, con fingerprint DTLS e candidati raccolti, viene firmata JWS dal browser. La busta comprende versione, tipo, stanza, mittente, destinatario, nonce casuale e timestamp.
4. L’host cerca la chiave autorizzata, verifica firma/tipo/audience/stanza/freschezza e rifiuta i replay prima di creare la PeerConnection. L’answer è firmata dall’host, indirizzata al browser e vincolata al nonce dell’offerta. Il browser ne verifica il pin prima di applicare l’SDP.
5. Il fingerprint verificato lega quindi il trasporto DTLS alle identità abbinate. Le API vengono inviate soltanto dopo l’apertura di questa connessione. L’SDP della seconda PeerConnection media passa nel canale API autenticato, mantenendo lo stesso vincolo anche per video/audio/input.

`typ=p2pRemote-sdp+jws`, `kid=base64url(SHA256(pubkey))`; finestra temporale ±120 secondi, nonce 32 byte, SDP massimo 256 KiB. Cache replay limitata a 256 elementi e durata coerente con la finestra. Richiede orologi sincronizzati. Il processo di abbinamento è un confine di fiducia: controllare link e codice tramite un canale indipendente dalla stanza. Il codice pubblico non è un segreto e non dimostra da solo l’identità della persona.

L’host rilegge l’elenco autorizzato per ogni API e ogni ping. La revoca chiude il bootstrap e cancella le sessioni media associate. Un solo viewer attivo per host; non è un sistema multiutente con permessi differenziati. Un browser autorizzato ha i privilegi di controllo remoto dell’utente grafico.

## Trasporto, limiti e ciclo di vita

ICE prova candidati host/srflx/prflx e relay solo se configurato; STUN scopre le mappature e i controlli ICE mantengono le aperture UDP. Nessuna garanzia che tutti i NAT consentano una connessione diretta. Il signaling trasporta SDP e metadati, non file o desktop. Le credenziali TURN proposte da MiroTalk sono ignorate. Solo configurazione esplicita autorizzata; il TURN vede metadati del relay ma non il contenuto cifrato.

Bootstrap: DataChannel `p2p-control`, ping ogni 5 s, timeout 15 s. Ogni richiesta HTTP usa un `p2p-http` affidabile ordinato separato, massimo 8 simultanei. I pacchetti hanno byte di tipo, metadati JSON ≤64 KiB, chunk ≤16 KiB, crediti upload/download e fine esplicita. Il corpo non viene bufferizzato per intero; limite dichiarato 1 TiB, timeout inattività 2 minuti. Le API inoltrate sono solo `/api/`, metodi GET/POST/DELETE; header di autenticazione/cookie e hop-by-hop non vengono inoltrati. Il gateway inserisce la propria capacità loopback. Il worker trasferisce i byte al gestore download con backpressure. Un trasferimento interrotto va ricominciato.

Media: tracce WebRTC H264/H265 e Opus, canali `input` affidabile e `mouse` secondo il viewer originale. NACK/PLI/FIR, RTCP e feedback TWCC/GCC usano gli interceptor Pion. Non è stato reimplementato tutto il pannello statistico del motore C: alcune metriche legacy restano a zero. Il codice nativo mantiene controllo delle risoluzioni/codec e cattura; compatibilità e prestazioni dipendono anche dai driver.

ICE: disconnected 5 s / failed 20 s / keepalive 2 s, raccolta 20 s, apertura browser 30 s. Il gateway riconnette il signaling dopo 3 s, il browser riprova il peer dopo 2 s. I peer con trasporto funzionante sopravvivono alla sola perdita del signaling; quando il canale fallisce viene ricreata la sessione, senza ripresa dei file. Il viewer originale gestisce la riconnessione media. Le sessioni native vengono eliminate alla chiusura del peer. Lo stop attende i cleanup prima di distruggere l’host C.

Lo stato mostra separatamente la coppia ICE di API e desktop, perché possono avere percorsi diversi. Un candidato relay prevale; indirizzi privati/loopback su entrambi sono indicati come LAN, gli altri non-relay come P2P diretto. È un’euristica, non una prova di rete fisica comune; il collaudo WAN documenta anche la topologia separatamente.

## Confini e distribuzione

Il codice del viewer HTTPS è fidato: un hosting compromesso può usare la chiave non esportabile dall’interno del browser. MiroTalk compromesso può vedere SDP/IP e impedire il collegamento, ma non firmare come un peer autorizzato. Denial of service, dispositivi compromessi e furto delle chiavi host non sono risolti dall’autenticazione di trasporto. Proteggere account Linux, configurazione privata e origin del viewer. Non esporre il backend loopback.

Le distribuzioni supportate sono pacchetti Linux AMD64/ARM64 con Go c-shared e librerie native di sistema. macOS/Windows sono solo sorgenti ereditati. La CI costruisce e verifica entrambi gli host; il prototipo mantiene anche compilazioni senza CGO. Il sorgente corrispondente è collegato dalla UI, come richiesto dalla AGPL. Originale TailRemote, servizi installati e configurazione MiroTalk restano indipendenti.


## Avvio senza parametri e invito privato

Il percorso predefinito apre il dialogo GTK e avvia soltanto `p2premote.service`. Non apre siti o altri programmi di accesso remoto. Il link viene letto attraverso una pipe privata dal comando locale, mai passato negli argomenti di processo o stampato nei log del servizio.

`invitation.json` contiene una JWK Ed25519 generata con la libreria standard e serializzata da Go JOSE, con permessi0600. Il link include questa credenziale nel frammento URL insieme al pin host. Il destinatario importa la chiave tramite Web Crypto, firma l’SDP con il protocollo JWS già presente e verifica l’answer dell’host. Il signaling riceve soltanto l’SDP firmato, non la chiave privata del link. La conoscenza della stanza rimane insufficiente. L’autorizzazione normale è quindi il possesso dell’invito, non un comando di pairing eseguito dall’utente.

La rotazione atomica del file revoca la vecchia identità; le API e il keepalive ricontrollano la chiave. Il dialogo conserva il link se il servizio è già attivo, lo rinnova all’avvio dopo un arresto e permette Copia/Nuovo link/Ferma. Chiudere la finestra non ferma il servizio. Le identità browser individuali restano un’opzione avanzata separata.

Impostazioni native in `<config>/runtime`, staging in `~/.cache/p2pRemote`, variabili di configurazione sostituite prima dell’exec: il fork non usa i file di configurazione/cache dell’applicazione TailRemote installata.
