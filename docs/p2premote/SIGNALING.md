# Compatibilità MiroTalk P2P

Verifica iniziale: 28 dicembre 2026. Sorgente realmente in esecuzione letto via SSH, senza modifiche: `app/src/server.js`, working directory del servizio MiroTalk. Dipendenza Socket.IO dichiarata `^4.7.5`. Il deploy attivo non è un checkout Git: nessun hash upstream attribuito per deduzione. Non confonderlo con un altro checkout presente sul server.

Confermati sull'endpoint HTTPS di produzione:

- Engine.IO 4, `transport=websocket`; `transports: ['websocket']` nel sorgente attivo.
- Il polling HTTP restituisce `400 Transport unknown`: comportamento previsto, non incompatibilità.
- Upgrade WSS, pacchetto OPEN e CONNECT Socket.IO riusciti.
- OPEN annuncia ping ogni 25 s e timeout 20 s.

La validazione di due client completi è registrata separatamente in [VALIDATION.md](VALIDATION.md).

## Wire protocol usato

1. `GET /socket.io/?EIO=4&transport=websocket` tramite WSS verificato.
2. Server invia `0{...}` (Engine.IO OPEN); client invia `40`; server risponde `40{...}` (Socket.IO CONNECT).
3. Eventi JSON: `42["nome",{...}]`. Ping Engine.IO `2...` riceve pong `3...` con lo stesso payload.
4. `join`: `channel`, `channel_password`, `peer_uuid`, `peer_name`, oggetto `peer_info` e flag audio/video/stati. Il server destruttura `peer_info`: va fornito anche per un peer senza media.
5. `addPeer`: `peer_id`, `should_create_offer`, `peers`, `iceServers`. Il nuovo partecipante crea l'offerta; quello già presente attende. Il prototipo usa solo i primi due campi e ignora deliberatamente i server ICE annunciati.
6. `relaySDP`: `peer_id`, `session_description` con `type` e `sdp`. Il destinatario riceve `sessionDescription` con gli stessi campi; l'identificativo è sostituito dal server con quello del mittente.
7. Il server offre anche `relayICE` → `iceCandidate`. Il prototipo usa **non-trickle ICE**: aspetta la raccolta completa e trasmette i candidati dentro SDP, quindi non richiede questo evento.
8. `removePeer` provoca la ricostruzione della sessione; `unauthorized` e `roomIsLocked` impediscono l'ingresso. Un server con autenticazione MiroTalk obbligatoria richiederebbe un ulteriore token autorizzato: il prototipo non aggira tali controlli.

Non servono modifiche al server. Non sono usati stanze reali, webcam, microfono, chat, whiteboard o configurazione amministrativa. Il server può comunque registrare nei propri log i metadati della stanza di prova, gli IP e l'SDP, come per i client ordinari.

## Vincoli e alternativa da valutare solo se necessario

Il protocollo applicativo MiroTalk non è un'API standard di signaling WebRTC e può cambiare; limitare le versioni supportate a quelle provate. Le restrizioni geografiche della produzione si applicano anche al WSS: un hotspot con uscita fuori dall'area ammessa può essere rifiutato, senza relazione con ICE.

Qualora gli eventi o le politiche di ammissione rendessero il prototipo non utilizzabile, fermare l'integrazione e documentare l'errore effettivo. Alternativa proposta, **non installata**: un piccolo servizio HTTPS/WebSocket separato che abbini due peer per stanza e inoltri solo offerte/risposte/candidati con limiti di dimensione e timeout. L'autenticazione reciproca rimarrebbe fuori dalla fiducia del signaling. Non modificare la produzione MiroTalk per adattarla al client.

Riferimenti: [MiroTalk P2P](https://github.com/miroslavpejic85/mirotalk), [Engine.IO protocol](https://socket.io/docs/v4/engine-io-protocol/), [Socket.IO protocol](https://socket.io/docs/v4/socket-io-protocol/), [Pion WebRTC](https://pkg.go.dev/github.com/pion/webrtc/v4).

## Integrazione browser

Il server inoltra integralmente l’oggetto `session_description`, senza limitarlo a `type`/`sdp`. Il bootstrap browser usa `{type:"offer",sdp:"",p2pRemote:"<JWS compatto>"}` e l’host risponde nello stesso formato con `type:"answer"`. L’SDP effettivo è nella busta JWS firmata. Il browser assume il ruolo offerer indipendentemente da `should_create_offer`; l’host attende soltanto offerte autorizzate. Non richiede nuovi eventi o modifiche al server. Usare una stanza dedicata: i client MiroTalk standard non interpretano questo payload applicativo.

La firma include gli identificativi delle chiavi abbinate, non gli ID Socket.IO temporanei. Gli ID del signaling servono solo per instradare i messaggi; non costituiscono identità fidate. L’SDP della connessione media successiva passa nell’API su DataChannel autenticato, senza ulteriori messaggi MiroTalk.
