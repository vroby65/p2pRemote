# Architettura e integrazione

## Proof of concept

```mermaid
flowchart LR
    A[Peer Go A / Pion] <-->|HTTPS WebSocket: join e SDP| M[MiroTalk P2P esistente]
    B[Peer Go B / Pion] <-->|HTTPS WebSocket: join e SDP| M
    A <-->|ICE / STUN: scoperta e controlli UDP| S[Server STUN]
    B <-->|ICE / STUN: scoperta e controlli UDP| S
    A <-->|SCTP / DTLS: DataChannel, mTLS 1.3, frame testo| B
    A <-.->|solo con credenziali esplicite| T[TURN opzionale]
    T <-.-> B
```

ICE prova i candidati host, server-reflexive e peer-reflexive; STUN scopre le mappature NAT, i controlli ICE mantengono le aperture UDP. Il signaling trasporta SDP e candidati, non il testo applicativo. TURN, se abilitato dall'utente, inoltra pacchetti cifrati; la modalità effettiva dipende dalla coppia selezionata, non dalla semplice presenza di un server TURN nella configurazione.

La libreria Pion implementa ICE/STUN/DTLS/SCTP. Gorilla WebSocket fornisce il trasporto TLS del signaling. Il piccolo client Socket.IO gestisce solo Engine.IO 4 e Socket.IO 4 sul namespace predefinito, con `join`, `addPeer` e `relaySDP`. Non è un client Socket.IO generale.

## Confine di sicurezza

Il DataChannel usa DTLS, ma il certificato DTLS annunciato via signaling, da solo, non è un'identità autorizzata. Ogni peer apre TLS 1.3 **dentro il DataChannel** con `crypto/tls`, richiedendo il certificato dell'altro e verificandolo tramite il trust store dedicato e un confronto esatto del certificato autorizzato. Nessuna crittografia applicativa progettata su misura, nessun accesso prima dell'handshake reciproco.

Il certificato viene scambiato attraverso un canale fidato esterno alla stanza. Il nome della stanza non è una credenziale; MiroTalk può osservare metadati, inserire partecipanti o impedire il collegamento, ma non può autenticarsi al posto di un peer. Un intermediario che inoltra il flusso TLS opaco non acquisisce i dati applicativi. L'autenticazione non garantisce disponibilità: un intruso nella stanza può disturbare l'esperimento. Il PoC limita a una PeerConnection per sessione e applica scadenze; non offre gestione multiutente.

I frame applicativi hanno prefisso di lunghezza a 32 bit e limite 8192 byte prima dell'allocazione; testo massimo 4096 byte. L'adattatore trasforma i messaggi SCTP in un flusso senza perdere i resti delle letture. Ogni scrittura è spezzata a 16 KiB, con backpressure SCTP e scadenza attive. Prima della chiusura si attende lo svuotamento dei dati affidabili in uscita, con limite di 5 s; messaggi ed errore di chiusura vengono consegnati nello stesso ordine. TLS fornisce autenticità, cifratura e protezione dai replay della sessione tramite il protocollo standard.

Timeout: apertura signaling 10 s; scritture 5 s; raccolta ICE 20 s; attesa peer/connessione 45 s; handshake mTLS 12 s; keepalive applicativo 5 s e scadenza lettura 15 s; ICE disconnected 5 s / failed 20 s / keepalive 2 s. Riconnessione completa con ritardi da 1 a 15 s, limitata dalla durata globale. Dopo l’autenticazione, una perdita del signaling o un evento `removePeer` non interrompe anticipatamente il DataChannel: il trasporto continua finché funziona, poi i timeout del canale provocano la riconnessione. Nessun ICE restart nella stessa PeerConnection; lo stato applicativo non viene ripreso automaticamente.

Il log distingue `LAN`, `P2P direct`, `TURN relay`. LAN è un'euristica per candidati host entrambi privati/loopback, non una prova di appartenenza allo stesso segmento. `-require-wan` esige un indirizzo pubblico locale (anche tramite la mappatura STUN dello stesso socket host) diverso dall’indirizzo pubblico del candidato remoto selezionato. Un host locale privato può essere il candidato selezionato durante una connessione NAT valida; il controllo non deve rifiutarlo solo per questo. Occorre confermare anche la topologia reale. Un percorso IPv6 diretto valida l'accesso remoto senza relay, ma non prova da solo il NAT traversal IPv4.

## Analisi TailRemote

Base conservata: TailRemoteX11 commit `4f7dee6e76e13d3cbb41169e024362f6627f4889`, release `v2.5.1-x11.1`; fork di TailRemote, base upstream `v2.5.1`. Il progetto originale è prevalentemente C/C11, non Go.

| Componente | Evidenza e riuso previsto dopo il gate |
|---|---|
| `web/session.js` | Crea `RTCPeerConnection({iceServers: []})`, DataChannel `input` e `mouse`, invia SDP a `/api/offer`. Conservare layout, pannelli e controlli; introdurre signaling/autenticazione del nuovo trasporto. |
| `web/api.js` | API HTTP per stato e sessioni. Prima di conservarle da remoto, definire un canale RPC autenticato o un bootstrap HTTPS; non esporre direttamente le API locali. |
| `linux/src/capture/` | Backend X11 MIT-SHM/XGetImage e percorsi Wayland. Riutilizzabili attraverso un confine host/trasporto definito. |
| `linux/src/host/`, `linux/src/transfer/` | Stato, input, clipboard e file. Tutte le operazioni devono essere subordinate all'identità del nuovo peer; rivedere il confine con l'autenticazione precedente. |
| `tailrtc/` | Motore C con vincoli Tailscale/LAN, non supporta TURN secondo il README originale. Serve un ponte verso Pion o la sostituzione del trasporto, mantenendo codec/cattura. |

Nessun ponte implementato nella fase 1. Un tunnel generico HTTP non risolve da solo i vincoli del WebRTC originale. Video e audio andranno trasportati come tracce WebRTC Pion, separati dal DataChannel per comandi, clipboard e file; una politica di autenticazione dovrà bloccare anche la pubblicazione delle tracce fino al completamento dell'autenticazione. Il browser non offre `crypto/tls` su DataChannel: l'attuale PoC Go↔Go non dimostra l'autenticazione browser↔host. Prima dell'integrazione scegliere e documentare un protocollo standard disponibile anche nel browser, oppure un client/ponte locale autenticato. Non riutilizzare implicitamente il modello di fiducia del server MiroTalk.

## Gate della fase 2 — superato per le reti collaudate

Occorrono log completi di entrambi i peer su reti diverse, eco autenticata riuscita, candidati selezionati senza relay e configurazione senza TURN. Per dimostrare hole punching IPv4 serve anche una prova con percorso IPv4 `srflx`/`prflx`; IPv6 da solo non basta. Registrare limiti del NAT e del firewall; nessun successo deve essere esteso a combinazioni di NAT non testate.

Solo dopo questo esito si procede all'integrazione con l'interfaccia TailRemote. Il collaudo desktop, le build dell'host grafico e la distribuzione finale appartengono alle fasi 2 e 3.


## Decisione per il viewer

L'utente ha scelto il browser puro, anche da telefono/tablet. Non richiedere un agente Go sul viewer. Il mTLS dentro il DataChannel validato tra due programmi Go non è disponibile nelle API WebRTC dei browser: non dichiararlo riutilizzabile senza un adattamento. Prima di abilitare API, input o pubblicazione di tracce, definire e verificare una mutua autenticazione web che vincoli le identità autorizzate ai fingerprint DTLS effettivi. La stanza rimane solo un punto d'incontro.
