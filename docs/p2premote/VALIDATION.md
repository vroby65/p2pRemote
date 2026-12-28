# Registro di validazione

Non dichiarare conclusa la fase 1 sulla base della sola compilazione o di una prova LAN.

| Verifica | Stato iniziale |
|---|---|
| Analisi sorgente TailRemoteX11 e licenza | Completata; base e confini in ARCHITECTURE.md |
| WSS Engine.IO 4 + Socket.IO CONNECT su MiroTalk reale | Riuscito il 28 dicembre 2026 |
| Test Go, race detector, vet | Riusciti il 28 dicembre 2026 |
| Compilazione prototipo Linux AMD64/ARM64 | Riuscita il 28 dicembre 2026 |
| Due client Go con signaling MiroTalk reale | Eco autenticata locale IPv4 e uscita 0 di entrambi riuscite il 28 dicembre 2026; non valida ancora la prova WAN |
| Computer su reti diverse, senza VPN e port forwarding | In attesa del passaggio del secondo computer all'hotspot |
| Percorso diretto senza TURN | Da verificare con coppia ICE selezionata e nessun TURN configurato |
| Hole punching IPv4 fra NAT distinti | Da verificare separatamente da un eventuale percorso IPv6 |
| TURN con credenziali autorizzate | Non provato; nessuna credenziale inclusa |
| Riconnessione dopo perdita rete | Implementata, da provare con cambio rete reale |
| Desktop, input, audio, clipboard e file | Non integrati: fase 2 subordinata al gate |

Per ogni prova registrare revisione, versioni, data UTC, architetture, tipo delle due reti, assenza di VPN/port forwarding, URL signaling (se pubblicabile), flag ICE, esito di entrambi i programmi e `authenticated_path` anonimizzato. Conservare log grezzi e identità fuori dal repository. In caso di timeout distinguere errore WSS, gathering ICE, connessione ICE e mTLS. Un NAT simmetrico o un firewall restrittivo può richiedere TURN.

Non inserire IP dei dispositivi, certificati o chiavi personali nel resoconto pubblico.
